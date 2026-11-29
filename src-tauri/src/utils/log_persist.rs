//! Persistent instance and launcher logs.
//!
//! Every entry dispatched through [`crate::utils::log_bus`] is mirrored to
//! `<data_dir>/logs/{source}.log` by a single writer task, so logging never
//! blocks emitters and a crash still leaves its output on disk. Files rotate
//! by size (`source.log` → `source.1.log` → `source.2.log`, three generations
//! total) to bound disk usage. Messages are redacted once in
//! [`crate::utils::log_bus::dispatch_entry`]; the ring, the persisted file,
//! and the webview broadcast all receive the already-redacted line.
//!
//! One line per entry: `{timestamp}\t{level}\t{message}`. Timestamps are RFC
//! 3339 and levels are a fixed token set, so only the first two tabs are
//! structural and messages may contain tabs.

use std::collections::{HashMap, VecDeque};
use std::fs::{self, File, OpenOptions};
use std::io::{self, BufWriter, Write as _};
use std::path::{Path, PathBuf};
use std::sync::{Arc, Mutex, RwLock};
use std::time::{Duration, Instant};

use once_cell::sync::Lazy;
use tokio::sync::broadcast;

use crate::utils::log_bus::LogEntry;
use crate::utils::log_redact;
use crate::utils::paths::get_data_dir;
use crate::utils::sync::{lock_mutex_recover, read_lock_recover, write_lock_recover};

/// Rotate the current file once it grows past this size.
const MAX_LOG_FILE_BYTES: u64 = 5 * 1024 * 1024;
/// Rotated generations kept next to the current file (`source.1.log`, ...).
const MAX_ROTATED_GENERATIONS: u32 = 2;
/// Entries written per blocking batch before the writer yields.
const MAX_BATCH: usize = 128;
/// Persisted lines are truncated to keep single entries bounded.
const MAX_PERSISTED_LINE_CHARS: usize = 8192;
/// Repeated write failures are logged at most this often; the log call itself
/// re-enters the bus, so an unthrottled warning would loop through the writer.
const ERROR_LOG_INTERVAL: Duration = Duration::from_secs(30);
/// Recent lines kept per source for failure diagnostics.
const RECENT_CAP_PER_SOURCE: usize = 100;
/// Tail lines are truncated to keep error payloads and event payloads small.
const TAIL_MAX_LINE_CHARS: usize = 300;
/// Lines attached to startup-failure errors and instance-restart events.
pub(crate) const DIAGNOSTIC_TAIL_LINES: usize = 20;

/// Validate a log source before it is used as a file name. Only nanoid/uuid
/// instance ids and the fixed `system` source pass; anything else (separators,
/// dots, whitespace) is rejected so a source can never traverse directories.
pub(crate) fn sanitize_source(source: &str) -> Option<String> {
    let trimmed = source.trim();
    if trimmed.is_empty() || trimmed.len() > 64 {
        return None;
    }
    if trimmed
        .chars()
        .all(|ch| ch.is_ascii_alphanumeric() || ch == '-' || ch == '_')
    {
        Some(trimmed.to_string())
    } else {
        None
    }
}

fn logs_dir() -> PathBuf {
    get_data_dir().join("logs")
}

fn current_log_path(logs_dir: &Path, source: &str) -> PathBuf {
    logs_dir.join(format!("{source}.log"))
}

fn rotated_log_path(logs_dir: &Path, source: &str, generation: u32) -> PathBuf {
    logs_dir.join(format!("{source}.{generation}.log"))
}

fn format_line(entry: &LogEntry) -> String {
    // Entries arrive pre-redacted from `dispatch_entry`; redacting again on
    // the write path keeps direct `append_entry` callers safe too.
    let redacted = log_redact::redact_text(&entry.message);
    // Lines arrive from `BufRead::lines` and never contain newlines; other
    // emitters might, and an embedded newline would corrupt the line format.
    let message = redacted.replace(['\n', '\r'], " ");
    let message: String = if message.chars().count() > MAX_PERSISTED_LINE_CHARS {
        message.chars().take(MAX_PERSISTED_LINE_CHARS).collect()
    } else {
        message
    };
    format!("{}\t{}\t{}", entry.timestamp, entry.level, message)
}

fn parse_line(source: &str, line: &str) -> Option<LogEntry> {
    let mut parts = line.splitn(3, '\t');
    let timestamp = parts.next()?;
    let level = parts.next()?;
    let message = parts.next()?;
    if timestamp.is_empty() || !matches!(level, "debug" | "info" | "warn" | "error") {
        return None;
    }
    Some(LogEntry {
        source: source.to_string(),
        level: level.to_string(),
        // Files written by this build are already redacted; redacting again on
        // read keeps hand-placed or foreign files safe to display and export.
        message: log_redact::redact_text(message),
        timestamp: timestamp.to_string(),
    })
}

/// Shift `source.log` → `source.1.log` → `source.2.log`, dropping the oldest
/// generation, so at most `MAX_ROTATED_GENERATIONS + 1` files exist per source.
fn rotate(logs_dir: &Path, source: &str) -> io::Result<()> {
    let oldest = rotated_log_path(logs_dir, source, MAX_ROTATED_GENERATIONS);
    match fs::remove_file(&oldest) {
        Ok(()) => {}
        Err(error) if error.kind() == io::ErrorKind::NotFound => {}
        Err(error) => return Err(error),
    }
    for generation in (1..MAX_ROTATED_GENERATIONS).rev() {
        let from = rotated_log_path(logs_dir, source, generation);
        if from.exists() {
            fs::rename(&from, rotated_log_path(logs_dir, source, generation + 1))?;
        }
    }
    fs::rename(
        current_log_path(logs_dir, source),
        rotated_log_path(logs_dir, source, 1),
    )
}

struct SourceFile {
    writer: BufWriter<File>,
    size: u64,
    /// Logs directory the file was opened in; a data-dir change reopens it.
    dir: PathBuf,
}

#[derive(Default)]
struct WriterState {
    handles: HashMap<String, SourceFile>,
    failed_writes: u64,
    last_error_log: Option<Instant>,
}

fn open_source_file(logs_dir: &Path, source: &str) -> io::Result<SourceFile> {
    fs::create_dir_all(logs_dir)?;
    let path = current_log_path(logs_dir, source);
    let file = OpenOptions::new().create(true).append(true).open(&path)?;
    let size = file.metadata().map(|meta| meta.len()).unwrap_or(0);
    Ok(SourceFile {
        writer: BufWriter::new(file),
        size,
        dir: logs_dir.to_path_buf(),
    })
}

impl WriterState {
    fn note_failure(&mut self, context: &str, error: &io::Error) {
        self.failed_writes += 1;
        let throttled = self
            .last_error_log
            .is_some_and(|at| at.elapsed() < ERROR_LOG_INTERVAL);
        if !throttled {
            self.last_error_log = Some(Instant::now());
            log::warn!(
                "Log persistence write failed ({context}): {error}; \
                 further failures are logged at most every {}s",
                ERROR_LOG_INTERVAL.as_secs()
            );
        }
    }

    fn handle_for(&mut self, logs_dir: &Path, source: &str) -> io::Result<&mut SourceFile> {
        let stale = self
            .handles
            .get(source)
            .is_some_and(|handle| handle.dir != logs_dir);
        if stale {
            if let Some(mut handle) = self.handles.remove(source) {
                let _ = handle.writer.flush();
            }
        }
        let prepared = if self.handles.contains_key(source) {
            None
        } else {
            Some(open_source_file(logs_dir, source)?)
        };
        if let Some(handle) = prepared {
            self.handles.insert(source.to_string(), handle);
        }
        self.handles
            .get_mut(source)
            .ok_or_else(|| io::Error::other("log handle missing after insert"))
    }
}

fn append_entry(state: &mut WriterState, logs_dir: &Path, entry: &LogEntry) {
    let Some(source) = sanitize_source(&entry.source) else {
        state.note_failure(
            "invalid source",
            &io::Error::new(io::ErrorKind::InvalidInput, "invalid log source"),
        );
        return;
    };

    let line = format_line(entry);
    let result = (|| -> io::Result<()> {
        let needs_rotation = {
            let handle = state.handle_for(logs_dir, &source)?;
            handle.size >= MAX_LOG_FILE_BYTES
        };
        if needs_rotation {
            if let Some(mut handle) = state.handles.remove(&source) {
                let _ = handle.writer.flush();
            }
            rotate(logs_dir, &source)?;
        }
        let handle = state.handle_for(logs_dir, &source)?;
        handle.writer.write_all(line.as_bytes())?;
        handle.writer.write_all(b"\n")?;
        handle.size += line.len() as u64 + 1;
        Ok(())
    })();

    if let Err(error) = result {
        // Drop the handle so the next entry retries with a fresh open.
        if let Some(mut handle) = state.handles.remove(&source) {
            let _ = handle.writer.flush();
        }
        state.note_failure("append", &error);
    }
}

fn append_batch(state: &mut WriterState, logs_dir: &Path, entries: &[LogEntry]) {
    for entry in entries {
        append_entry(state, logs_dir, entry);
    }
    // Short-interval flush: once per drained batch, never per line fsync.
    let mut failed_flush: Option<io::Error> = None;
    for handle in state.handles.values_mut() {
        if let Err(error) = handle.writer.flush() {
            failed_flush = Some(error);
        }
    }
    if let Some(error) = failed_flush {
        state.note_failure("flush", &error);
    }
}

fn write_batch(state: &Mutex<WriterState>, entries: &[LogEntry]) {
    let dir = logs_dir();
    let mut guard = lock_mutex_recover(state, "LOG_WRITER");
    append_batch(&mut guard, &dir, entries);
}

/// Writer task: drains the broadcast channel and appends batches on a blocking
/// thread. I/O errors are logged (rate-limited) and never stop the loop or the
/// in-memory broadcast.
pub(crate) async fn run_persister(mut rx: broadcast::Receiver<LogEntry>) {
    let state = Arc::new(Mutex::new(WriterState::default()));
    loop {
        let first = match rx.recv().await {
            Ok(entry) => entry,
            Err(broadcast::error::RecvError::Lagged(skipped)) => {
                log::warn!("Log persistence lagged behind, skipped {skipped} entries");
                continue;
            }
            Err(broadcast::error::RecvError::Closed) => break,
        };
        let mut batch = vec![first];
        while batch.len() < MAX_BATCH {
            match rx.try_recv() {
                Ok(entry) => batch.push(entry),
                Err(_) => break,
            }
        }
        let state = Arc::clone(&state);
        let joined = tokio::task::spawn_blocking(move || write_batch(&state, &batch)).await;
        if let Err(error) = joined {
            log::error!("Log persistence task failed: {error}");
        }
    }
}

#[derive(Clone)]
struct RecentLine {
    timestamp: String,
    level: String,
    message: String,
}

static RECENT: Lazy<RwLock<HashMap<String, VecDeque<RecentLine>>>> =
    Lazy::new(|| RwLock::new(HashMap::new()));

/// Mirror one dispatched entry into the per-source diagnostic ring. Called
/// synchronously from `log_bus` so the tail is fresh when a startup failure is
/// reported moments later. The message arrives already redacted by
/// `dispatch_entry` and is stored as-is.
pub(crate) fn record_recent(entry: &LogEntry) {
    let Some(source) = sanitize_source(&entry.source) else {
        return;
    };
    let line = RecentLine {
        timestamp: entry.timestamp.clone(),
        level: entry.level.clone(),
        message: entry.message.clone(),
    };
    let mut guard = write_lock_recover(&RECENT, "RECENT_LOGS");
    let queue = guard.entry(source).or_default();
    while queue.len() >= RECENT_CAP_PER_SOURCE {
        queue.pop_front();
    }
    queue.push_back(line);
    drop(guard);
}

fn format_tail_line(line: &RecentLine) -> String {
    let message: String = if line.message.chars().count() > TAIL_MAX_LINE_CHARS {
        let truncated: String = line.message.chars().take(TAIL_MAX_LINE_CHARS).collect();
        format!("{truncated}…")
    } else {
        line.message.clone()
    };
    format!(
        "{} [{}] {}",
        line.timestamp,
        line.level.to_uppercase(),
        message
    )
}

/// The most recent `max_lines` redacted lines for `source`, oldest first,
/// formatted for display in error payloads and restart events.
pub(crate) fn recent_tail(source: &str, max_lines: usize) -> Vec<String> {
    let Some(source) = sanitize_source(source) else {
        return Vec::new();
    };
    let guard = read_lock_recover(&RECENT, "RECENT_LOGS");
    let Some(queue) = guard.get(&source) else {
        return Vec::new();
    };
    let skip = queue.len().saturating_sub(max_lines);
    let tail = queue
        .iter()
        .skip(skip)
        .map(format_tail_line)
        .collect::<Vec<_>>();
    drop(guard);
    tail
}

fn parse_log_file(path: &Path, source: &str) -> Vec<LogEntry> {
    let bytes = match fs::read(path) {
        Ok(bytes) => bytes,
        Err(error) if error.kind() == io::ErrorKind::NotFound => return Vec::new(),
        Err(error) => {
            log::warn!("Failed to read persisted log: {error}");
            return Vec::new();
        }
    };
    String::from_utf8_lossy(&bytes)
        .lines()
        .filter_map(|line| parse_line(source, line))
        .collect()
}

fn read_history_from(logs_dir: &Path, source: &str, tail_lines: usize) -> Vec<LogEntry> {
    // Newest file first; older generations are only opened while more lines
    // are needed, so the common case reads a single file.
    let mut paths = vec![current_log_path(logs_dir, source)];
    for generation in 1..=MAX_ROTATED_GENERATIONS {
        paths.push(rotated_log_path(logs_dir, source, generation));
    }
    let mut collected: Vec<LogEntry> = Vec::new();
    for path in paths {
        if collected.len() >= tail_lines {
            break;
        }
        let mut older = parse_log_file(&path, source);
        if older.is_empty() {
            continue;
        }
        older.append(&mut collected);
        collected = older;
    }
    if collected.len() > tail_lines {
        collected.drain(..collected.len() - tail_lines);
    }
    collected
}

/// The most recent `tail_lines` persisted entries for `source` (across
/// rotations), oldest first. Returns an empty list for invalid sources.
pub(crate) fn read_history(source: &str, tail_lines: usize) -> Vec<LogEntry> {
    let Some(source) = sanitize_source(source) else {
        return Vec::new();
    };
    read_history_from(&logs_dir(), &source, tail_lines)
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::result::Result as StdResult;

    struct TestDir(PathBuf);

    impl TestDir {
        fn new(label: &str) -> StdResult<Self, io::Error> {
            let path = std::env::temp_dir().join(format!(
                "astrbot-launcher-log-persist-{}-{}",
                label,
                uuid::Uuid::new_v4()
            ));
            fs::create_dir_all(&path)?;
            Ok(Self(path))
        }

        fn path(&self) -> &Path {
            &self.0
        }
    }

    impl Drop for TestDir {
        fn drop(&mut self) {
            let _ = fs::remove_dir_all(&self.0);
        }
    }

    fn entry(source: &str, level: &str, message: &str) -> LogEntry {
        LogEntry {
            source: source.to_string(),
            level: level.to_string(),
            message: message.to_string(),
            timestamp: "2026-11-28T12:00:00+08:00".to_string(),
        }
    }

    #[test]
    fn sanitize_source_rejects_traversal_and_separators() {
        assert_eq!(sanitize_source("system").as_deref(), Some("system"));
        assert_eq!(sanitize_source("abc123_X-y").as_deref(), Some("abc123_X-y"));
        assert_eq!(sanitize_source(""), None);
        assert_eq!(sanitize_source("   "), None);
        assert_eq!(sanitize_source(".."), None);
        assert_eq!(sanitize_source("../etc/passwd"), None);
        assert_eq!(sanitize_source("a/b"), None);
        assert_eq!(sanitize_source("a\\b"), None);
        assert_eq!(sanitize_source("a.b"), None);
        assert_eq!(sanitize_source("a b"), None);
        assert_eq!(sanitize_source(&"x".repeat(65)), None);
    }

    #[test]
    fn rotation_keeps_generations_bounded_and_newest_content() -> StdResult<(), io::Error> {
        let dir = TestDir::new("rotate")?;
        let mut state = WriterState::default();
        // Large lines keep the entry count low while still crossing the size
        // cap: about `MAX_LOG_FILE_BYTES / line_len` entries per generation.
        let big = "x".repeat(64 * 1024);
        let line_len = format_line(&entry("inst", "info", &big)).len() as u64 + 1;
        let lines_per_generation = (MAX_LOG_FILE_BYTES / line_len) as usize + 1;
        // Three rotations drop the oldest generation; one more rotation would
        // be needed to overflow the cap again.
        let total = lines_per_generation * 3 + 8;
        for index in 0..total {
            let message = if index == 0 {
                "first-marker".to_string()
            } else if index == total - 1 {
                "last-marker".to_string()
            } else {
                big.clone()
            };
            append_entry(&mut state, dir.path(), &entry("inst", "info", &message));
        }
        for handle in state.handles.values_mut() {
            let _ = handle.writer.flush();
        }

        let current_path = current_log_path(dir.path(), "inst");
        let gen1_path = rotated_log_path(dir.path(), "inst", 1);
        let gen2_path = rotated_log_path(dir.path(), "inst", 2);
        assert!(current_path.exists());
        assert!(gen1_path.exists());
        assert!(gen2_path.exists());
        assert!(!rotated_log_path(dir.path(), "inst", 3).exists());

        // The oldest generation was dropped: the very first line is gone from
        // every surviving file, and the newest content is in the current file.
        let mut surviving = fs::read_to_string(&current_path)?;
        surviving.push_str(&fs::read_to_string(&gen1_path)?);
        surviving.push_str(&fs::read_to_string(&gen2_path)?);
        assert!(!surviving.contains("first-marker"));
        let current = fs::read_to_string(&current_path)?;
        assert!(current.contains("last-marker"));
        Ok(())
    }

    #[test]
    fn redaction_is_applied_before_persisting() -> StdResult<(), io::Error> {
        let dir = TestDir::new("redact")?;
        let mut state = WriterState::default();
        append_entry(
            &mut state,
            dir.path(),
            &entry(
                "inst",
                "error",
                "request failed for https://alice:secret@example.com/a?token=x",
            ),
        );
        for handle in state.handles.values_mut() {
            let _ = handle.writer.flush();
        }

        let content = fs::read_to_string(current_log_path(dir.path(), "inst"))?;
        assert!(!content.contains("secret"));
        assert!(!content.contains("token=x"));
        assert!(content.contains("https://example.com/a"));
        Ok(())
    }

    #[test]
    fn tail_reader_crosses_a_rotation_boundary() -> StdResult<(), io::Error> {
        let dir = TestDir::new("tail")?;
        let source = "inst";
        // Current generation holds the newest lines; generation 1 holds older
        // ones. A tail larger than the current file must reach into gen 1.
        fs::write(
            rotated_log_path(dir.path(), source, 1),
            "2026-11-28T10:00:00+08:00\tinfo\told-1\n2026-11-28T10:00:01+08:00\twarn\told-2\n",
        )?;
        fs::write(
            current_log_path(dir.path(), source),
            "2026-11-28T11:00:00+08:00\tinfo\tnew-1\n2026-11-28T11:00:01+08:00\terror\tnew-2\n",
        )?;

        let all = read_history_from(dir.path(), source, 10);
        let messages: Vec<&str> = all.iter().map(|entry| entry.message.as_str()).collect();
        assert_eq!(messages, vec!["old-1", "old-2", "new-1", "new-2"]);
        assert_eq!(all[3].level, "error");

        let tail = read_history_from(dir.path(), source, 3);
        let messages: Vec<&str> = tail.iter().map(|entry| entry.message.as_str()).collect();
        assert_eq!(messages, vec!["old-2", "new-1", "new-2"]);
        Ok(())
    }

    #[test]
    fn parse_line_skips_corrupt_lines_and_keeps_tabs_in_messages() {
        assert!(parse_line("s", "not a log line").is_none());
        assert!(parse_line("s", "2026-11-28T12:00:00+08:00\tloud\thello").is_none());
        let parsed = parse_line("s", "2026-11-28T12:00:00+08:00\tinfo\thello\tworld")
            .map(|entry| entry.message);
        assert_eq!(parsed.as_deref(), Some("hello\tworld"));
    }

    #[test]
    fn recent_tail_is_bounded_and_chronological() {
        let source = format!("tailtest{}", uuid::Uuid::new_v4().simple());
        for index in 0..(RECENT_CAP_PER_SOURCE + 5) {
            record_recent(&entry(&source, "info", &format!("msg-{index}")));
        }
        // `record_recent` stores what it is given; `dispatch_entry` redacts.
        record_recent(&entry(&source, "error", "see https://example.com/x"));

        let tail = recent_tail(&source, 3);
        assert_eq!(tail.len(), 3);
        assert!(tail[0].contains("msg-103"));
        assert!(tail[2].contains("[ERROR]"));
        assert!(tail[2].contains("https://example.com/x"));

        let all = recent_tail(&source, 1000);
        assert_eq!(all.len(), RECENT_CAP_PER_SOURCE);
        assert!(recent_tail("../escape", 5).is_empty());
    }
}
