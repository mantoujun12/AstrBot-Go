//! Classify the severity of a raw process output line.
//!
//! AstrBot logs through loguru (`... | INFO | ...`) and its dependencies use
//! Python logging (`[INFO]`, `INFO: message`), so the level is parsed from the
//! line content instead of trusting the stream it arrived on: Python writes
//! routine INFO logging to stderr, and a blanket `stderr => error` mapping
//! makes the log view cry wolf. When no level marker is found, stderr falls
//! back to `warn` and stdout to `info`.

fn level_from_token(token: &str) -> Option<&'static str> {
    match token {
        "TRACE" | "DEBUG" => Some("debug"),
        "INFO" | "SUCCESS" => Some("info"),
        "WARNING" | "WARN" => Some("warn"),
        "ERROR" | "CRITICAL" => Some("error"),
        _ => None,
    }
}

/// loguru format: `2026-11-28 12:00:00.000 | INFO     | module:func:42 - msg`.
/// The level is the first pipe-delimited field; padding is trimmed.
fn loguru_level(line: &str) -> Option<&'static str> {
    let first_pipe = line.find('|')?;
    let rest = &line[first_pipe + 1..];
    let field_end = rest.find('|').unwrap_or(rest.len());
    level_from_token(rest[..field_end].trim())
}

/// Python logging bracketed form: `[INFO] message` or
/// `[2026-11-28 12:00:00] [ERROR] message`. A bracket only counts when
/// everything before it is timestamp-like punctuation, so a message that
/// merely mentions `[DEBUG]` mid-sentence keeps its fallback.
fn bracketed_level(line: &str) -> Option<&'static str> {
    let mut offset = 0;
    while let Some(open_rel) = line[offset..].find('[') {
        let open = offset + open_rel;
        let prefix_is_structural = line[..open].chars().all(|ch| {
            ch.is_ascii_digit() || matches!(ch, '[' | ']' | ' ' | '-' | ':' | '.' | ',' | '/' | '_')
        });
        if !prefix_is_structural {
            return None;
        }
        let close_rel = line[open + 1..].find(']')?;
        let close = open + 1 + close_rel;
        if let Some(level) = level_from_token(line[open + 1..close].trim()) {
            return Some(level);
        }
        offset = close + 1;
    }
    None
}

/// Python logging default form: `INFO: message` or `WARNING:root: message`.
/// Only trusted at the start of the line.
fn prefixed_level(line: &str) -> Option<&'static str> {
    let trimmed = line.trim_start();
    let colon = trimmed.find(':')?;
    level_from_token(trimmed[..colon].trim())
}

/// Traceback structure lines map to `error` even without a level marker.
fn is_traceback_line(line: &str) -> bool {
    let trimmed = line.trim_start();
    if trimmed.starts_with("Traceback (most recent call last)") {
        return true;
    }
    if trimmed.starts_with("File \"") && trimmed.contains("\", line ") {
        return true;
    }
    // The exception line itself: `ValueError: boom`,
    // `requests.exceptions.ConnectionError: boom`. Indented lines are
    // traceback context, not the exception.
    if line.len() != trimmed.len() {
        return false;
    }
    let token = trimmed
        .split(|ch: char| ch == ':' || ch.is_whitespace())
        .next()
        .unwrap_or_default();
    token
        .rsplit('.')
        .next()
        .is_some_and(|name| name.ends_with("Error") || name.ends_with("Exception"))
}

/// Classify one raw output line into `debug` | `info` | `warn` | `error`.
pub(crate) fn classify_log_line(line: &str, from_stderr: bool) -> &'static str {
    if let Some(level) = loguru_level(line) {
        return level;
    }
    if let Some(level) = bracketed_level(line) {
        return level;
    }
    if let Some(level) = prefixed_level(line) {
        return level;
    }
    if is_traceback_line(line) {
        return "error";
    }
    if from_stderr {
        "warn"
    } else {
        "info"
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn loguru_levels_are_parsed_with_padding() {
        assert_eq!(
            classify_log_line(
                "2026-11-28 12:00:00.000 | INFO     | astrbot.core:run:10 - ready",
                true
            ),
            "info"
        );
        assert_eq!(
            classify_log_line("2026-11-28 12:00:00.000 | DEBUG | m:f:1 - x", true),
            "debug"
        );
        assert_eq!(
            classify_log_line("2026-11-28 12:00:00.000 | WARNING | m:f:1 - x", true),
            "warn"
        );
        assert_eq!(
            classify_log_line("2026-11-28 12:00:00.000 | ERROR | m:f:1 - x", false),
            "error"
        );
        assert_eq!(
            classify_log_line("2026-11-28 12:00:00.000 | CRITICAL | m:f:1 - x", true),
            "error"
        );
        assert_eq!(
            classify_log_line("2026-11-28 12:00:00.000 | TRACE | m:f:1 - x", true),
            "debug"
        );
        assert_eq!(
            classify_log_line("2026-11-28 12:00:00.000 | SUCCESS | m:f:1 - x", true),
            "info"
        );
    }

    #[test]
    fn bracketed_and_prefixed_python_levels_are_parsed() {
        assert_eq!(classify_log_line("[INFO] started", true), "info");
        assert_eq!(
            classify_log_line("[2026-11-28 12:00:00] [ERROR] broken", true),
            "error"
        );
        assert_eq!(
            classify_log_line("INFO:     Started server process [1234]", true),
            "info"
        );
        assert_eq!(classify_log_line("WARNING:root:watch out", true), "warn");
        assert_eq!(classify_log_line("CRITICAL: dying", false), "error");
    }

    #[test]
    fn traceback_lines_map_to_error() {
        assert_eq!(
            classify_log_line("Traceback (most recent call last):", true),
            "error"
        );
        assert_eq!(
            classify_log_line("  File \"/app/main.py\", line 42, in run", true),
            "error"
        );
        assert_eq!(classify_log_line("ValueError: bad config", true), "error");
        assert_eq!(
            classify_log_line("requests.exceptions.ConnectionError: refused", true),
            "error"
        );
    }

    #[test]
    fn plain_lines_fall_back_to_the_stream_default() {
        assert_eq!(classify_log_line("just some text", true), "warn");
        assert_eq!(classify_log_line("just some text", false), "info");
        // Pipes without a level field must not be mistaken for loguru.
        assert_eq!(classify_log_line("a | b | c", true), "warn");
        // A level mention deep inside a sentence keeps the fallback.
        assert_eq!(
            classify_log_line(
                "please rerun with the [DEBUG] flag to see more detail here",
                false
            ),
            "info"
        );
    }
}
