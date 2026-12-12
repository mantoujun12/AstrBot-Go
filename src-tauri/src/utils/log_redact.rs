//! Helpers for keeping local paths and credentials out of diagnostic logs.

use std::path::Path;

pub(crate) const DEFAULT_PASSWORD_LABEL: &str = "Initial password";

const UNKNOWN_PATH: &str = "<path>";
const INVALID_URL: &str = "<invalid-url>";

/// Return only the final path component, which is enough to identify a file
/// without exposing the user's directory layout.
pub(crate) fn path_name(path: &Path) -> String {
    path.file_name()
        .map(|name| name.to_string_lossy().into_owned())
        .filter(|name| !name.is_empty())
        .unwrap_or_else(|| UNKNOWN_PATH.to_string())
}

/// Return a URL with credentials, query parameters, and fragments removed.
///
/// Downloads and proxy settings may carry signed query strings or passwords, so
/// diagnostics keep only the scheme, host, port, and path.
pub(crate) fn url_for_log(raw: &str) -> String {
    let Ok(mut url) = reqwest::Url::parse(raw) else {
        return INVALID_URL.to_string();
    };

    let _ = url.set_username("");
    let _ = url.set_password(None);
    url.set_query(None);
    url.set_fragment(None);
    url.to_string()
}

/// Redact startup passwords and embedded URLs from log messages and files.
pub(crate) fn redact_text(text: &str) -> String {
    if !text.contains(DEFAULT_PASSWORD_LABEL) {
        return redact_urls(text);
    }

    let mut output = String::with_capacity(text.len());
    for line in text.split_inclusive('\n') {
        if let Some((prefix, _)) = line.split_once(DEFAULT_PASSWORD_LABEL) {
            // Drop the whole value, independently of whether the credential
            // detector saw a username or can parse the password.
            output.push_str(&redact_urls(prefix));
            output.push_str(DEFAULT_PASSWORD_LABEL);
            output.push_str(": [redacted]");
            output.push_str(&line[line.trim_end_matches(['\r', '\n']).len()..]);
        } else {
            output.push_str(&redact_urls(line));
        }
    }
    output
}

fn redact_urls(text: &str) -> String {
    let mut output = String::with_capacity(text.len());
    let mut remaining = text;

    while let Some(separator) = remaining.find("://") {
        let scheme_start = remaining[..separator]
            .char_indices()
            .rev()
            .find(|(_, ch)| !(ch.is_ascii_alphanumeric() || matches!(ch, '+' | '-' | '.')))
            .map(|(index, ch)| index + ch.len_utf8())
            .unwrap_or(0);

        output.push_str(&remaining[..scheme_start]);

        let candidate = &remaining[scheme_start..];
        let end = candidate
            .char_indices()
            .find(|(_, ch)| {
                ch.is_whitespace()
                    || matches!(ch, '"' | '\'' | '<' | '>' | ')' | ']' | '}' | ',' | ';')
            })
            .map(|(index, _)| index)
            .unwrap_or(candidate.len());

        if end == 0 {
            let mut chars = candidate.chars();
            if let Some(ch) = chars.next() {
                output.push(ch);
                remaining = chars.as_str();
                continue;
            }
            break;
        }

        output.push_str(&url_for_log(&candidate[..end]));
        remaining = &candidate[end..];
    }

    output.push_str(remaining);
    output
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn path_name_keeps_only_the_final_component() {
        assert_eq!(path_name(Path::new("/home/alice/secret.zip")), "secret.zip");
        assert_eq!(path_name(Path::new("relative/dir/file.txt")), "file.txt");
        assert_eq!(path_name(Path::new("")), UNKNOWN_PATH);
    }

    #[test]
    fn urls_drop_credentials_query_and_fragment() {
        assert_eq!(
            url_for_log("https://alice:secret@example.com/api/file.zip?token=abc#frag"),
            "https://example.com/api/file.zip"
        );
        assert_eq!(url_for_log("not a url"), INVALID_URL);
    }

    #[test]
    fn text_redaction_replaces_embedded_urls() {
        assert_eq!(
            redact_text(
                "request failed for https://alice:secret@example.com/a?token=x#frag (timeout)"
            ),
            "request failed for https://example.com/a (timeout)"
        );
        assert_eq!(redact_text("no urls here"), "no urls here");
    }

    #[test]
    fn masks_passwords_in_legacy_log_records_without_removing_neighboring_lines() {
        let text = concat!(
            "2026-01-01T00:00:00Z\tinfo\tInitial password： \"sample-secret with spaces\"\r\n",
            "[INFO] Initial username: astrbot\n",
            "request failed for https://alice:secret@example.com/a?token=x\n",
            "[INFO] Initial password another-secret",
        );
        let expected = concat!(
            "2026-01-01T00:00:00Z\tinfo\tInitial password: [redacted]\r\n",
            "[INFO] Initial username: astrbot\n",
            "request failed for https://example.com/a\n",
            "[INFO] Initial password: [redacted]",
        );
        assert_eq!(redact_text(text), expected);
        assert_eq!(redact_text(expected), expected);
    }

    #[test]
    fn redacts_each_embedded_url_and_stops_at_punctuation() {
        assert_eq!(
            redact_text("get https://a.example/x?sig=1 then https://bob:hunter@b.example/y, ok"),
            "get https://a.example/x then https://b.example/y, ok"
        );
    }
}
