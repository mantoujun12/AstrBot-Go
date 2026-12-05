use serde::{Deserialize, Serialize};
use serde_json::Value;

/// Stream event forwarded to the webview while a chat message is processed.
/// Field names and the `type` tag are the pinned frontend contract.
#[derive(Debug, Clone, PartialEq, Serialize)]
#[serde(tag = "type", rename_all = "snake_case")]
pub enum ChatStreamEvent {
    Session {
        session_id: String,
    },
    /// `chain` is set for reasoning/tool-call output: `reasoning`,
    /// `tool_call` or `tool_call_result`; `None` is normal reply text.
    Delta {
        text: String,
        #[serde(skip_serializing_if = "Option::is_none")]
        chain: Option<String>,
    },
    /// Token/timing stats for the reply; the ChatUI's usage ring reads these.
    AgentStats {
        data: Value,
    },
    /// Snapshot of an active run when an existing stream is resumed.
    RunSnapshot {
        data: Value,
    },
    /// Final reply snapshot; the ChatUI fills in any delta the stream dropped.
    Complete {
        data: Value,
    },
    Done,
    Error {
        message: String,
    },
}

#[derive(Debug, Deserialize)]
struct SseEvent {
    #[serde(rename = "type", default)]
    kind: String,
    #[serde(default)]
    session_id: Option<String>,
    #[serde(default)]
    data: Value,
    #[serde(default)]
    chain_type: Option<String>,
}

/// Cap on one buffered event. A stalled or malicious endpoint that streams
/// without ever sending a separator must not grow the buffer without bound.
pub(super) const MAX_EVENT_BYTES: usize = 1 << 20;

/// Incremental `text/event-stream` parser. Works on bytes so a UTF-8 sequence
/// split across chunks is not corrupted.
#[derive(Default)]
pub(super) struct SseParser {
    pub(super) buffer: Vec<u8>,
    /// Set once the buffer exceeded `MAX_EVENT_BYTES`; the buffer is dropped
    /// and the caller aborts the stream.
    pub(super) overflowed: bool,
}

fn find_separator(buffer: &[u8]) -> Option<(usize, usize)> {
    (0..buffer.len()).find_map(|index| {
        if buffer[index..].starts_with(b"\r\n\r\n") {
            Some((index, 4))
        } else if buffer[index..].starts_with(b"\n\n") {
            Some((index, 2))
        } else {
            None
        }
    })
}

impl SseParser {
    /// Feed one chunk and return the `data:` payloads of all complete events.
    pub(super) fn push(&mut self, chunk: &[u8]) -> Vec<String> {
        self.buffer.extend_from_slice(chunk);
        let mut payloads = Vec::new();

        while let Some((index, separator_len)) = find_separator(&self.buffer) {
            let event: Vec<u8> = self.buffer.drain(..index + separator_len).collect();
            let mut data: Vec<u8> = Vec::new();
            for line in event[..index].split(|byte| *byte == b'\n') {
                // Tolerate a lone CRLF line ending inside the frame.
                let line = line.strip_suffix(b"\r").unwrap_or(line);
                // Comment lines such as ": heartbeat" keep the stream alive.
                if line.first() == Some(&b':') {
                    continue;
                }
                if let Some(rest) = line.strip_prefix(b"data:") {
                    if !data.is_empty() {
                        data.push(b'\n');
                    }
                    data.extend_from_slice(rest.strip_prefix(b" ").unwrap_or(rest));
                }
            }
            if !data.is_empty() {
                payloads.push(String::from_utf8_lossy(&data).into_owned());
            }
        }

        if self.buffer.len() > MAX_EVENT_BYTES {
            self.buffer.clear();
            self.overflowed = true;
        }

        payloads
    }
}

/// Map one SSE `data:` payload onto the pinned stream event. Unknown event
/// kinds are not forwarded; chain output (reasoning/tool calls) is forwarded
/// as deltas tagged with its chain type so the ChatUI can render it.
pub(super) fn map_sse_data(raw: &str) -> Option<ChatStreamEvent> {
    let event: SseEvent = serde_json::from_str(raw).ok()?;
    match event.kind.as_str() {
        "session_id" => event
            .session_id
            .map(|session_id| ChatStreamEvent::Session { session_id }),
        "plain" => {
            let text = event.data.as_str()?;
            Some(ChatStreamEvent::Delta {
                text: text.to_string(),
                chain: event.chain_type,
            })
        }
        // Forwarded verbatim: the ChatUI already knows these payload shapes.
        "agent_stats" => Some(ChatStreamEvent::AgentStats { data: event.data }),
        "run_snapshot" => Some(ChatStreamEvent::RunSnapshot { data: event.data }),
        "complete" => Some(ChatStreamEvent::Complete { data: event.data }),
        "error" => Some(ChatStreamEvent::Error {
            message: extract_error_message(&event.data).unwrap_or_default(),
        }),
        "end" => Some(ChatStreamEvent::Done),
        _ => None,
    }
}

fn extract_error_message(data: &Value) -> Option<String> {
    data.get("message")
        .and_then(Value::as_str)
        .map(String::from)
        .or_else(|| data.as_str().map(String::from))
}
