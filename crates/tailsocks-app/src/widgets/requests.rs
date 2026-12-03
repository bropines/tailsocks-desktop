//! What the widgets and Shortcuts ask for: each request is a small JSON file
//! in `widget/requests`, which the extension writes and the app takes. Other
//! processes of the user may write there too, as they may start the program
//! with `--do`, see [`crate::quick`]. So a request is only one of these, and
//! the app does it only if the tray menu offers it at that moment.
//!
//! Requests that the app did not see while it ran are never done: an app that
//! starts removes them, and one that is older than [`MAX_AGE`] is removed
//! without being done.

use std::path::{Path, PathBuf};
use std::time::{Duration, SystemTime};

use serde::Deserialize;

use crate::quick::Quick;
use crate::tray::Command;

/// A widget waits for the answer at most a few seconds.
pub const MAX_AGE: Duration = Duration::from_secs(30);
/// Of a file. A request is much shorter, files for sending too.
const MAX_SIZE: u64 = 64 << 10;
/// Files for sending in one request, as on the command line.
const MAX_FILES: usize = 100;
/// Requests taken at once. Others wait for the next notification.
const MAX_REQUESTS: usize = 16;

#[derive(Clone, Debug, PartialEq)]
pub enum Action {
    /// What the Jump List or a hotkey may do.
    Quick(Quick),
    /// An exit node of an account, "" for none. Only one that the tray menu
    /// offers now.
    ExitNode(Command),
    /// Files that the user may send. Only the window for sending opens.
    Send(Vec<PathBuf>),
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct File {
    #[serde(rename = "do")]
    quick: Option<String>,
    exit: Option<Exit>,
    send: Option<Vec<String>>,
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct Exit {
    account: String,
    node: String,
}

/// A node's stable ID, such as "nXYZ123CNTRL", or "" for none.
fn is_node(node: &str) -> bool {
    node.len() <= 64 && node.bytes().all(|c| c.is_ascii_alphanumeric() || c == b'-' || c == b'_')
}

/// One of the requests above, or `None` for anything else.
pub fn parse(text: &str) -> Option<Action> {
    let file: File = serde_json::from_str(text).ok()?;
    match file {
        File { quick: Some(code), exit: None, send: None } => Quick::parse(&code).map(Action::Quick),
        File { quick: None, exit: Some(Exit { account, node }), send: None } => {
            // The same account IDs as those of the Jump List.
            Quick::of(&Command::Start(account.clone()))?;
            is_node(&node).then_some(Action::ExitNode(Command::ExitNode(account, node)))
        }
        File { quick: None, exit: None, send: Some(paths) } => {
            let full =
                paths.len() <= MAX_FILES && !paths.is_empty() && paths.iter().all(|p| Path::new(p).is_absolute());
            full.then(|| Action::Send(paths.into_iter().map(PathBuf::from).collect()))
        }
        _ => None,
    }
}

/// Takes the requests in `dir`, oldest first, and removes their files. What
/// is not a request, or is too old, is removed and skipped. A missing folder
/// has none.
pub fn take(dir: &Path, now: SystemTime) -> Vec<Action> {
    let Ok(entries) = std::fs::read_dir(dir) else { return Vec::new() };
    let mut found: Vec<(SystemTime, PathBuf)> = entries
        .filter_map(Result::ok)
        .filter(|entry| {
            let name = entry.file_name();
            let name = name.to_string_lossy();
            name.ends_with(".json") && !name.starts_with('.') // others are being written
        })
        .filter_map(|entry| {
            let meta = entry.metadata().ok()?;
            meta.is_file().then(|| (meta.modified().unwrap_or(SystemTime::UNIX_EPOCH), entry.path()))
        })
        .collect();
    found.sort();
    let mut actions = Vec::new();
    for (modified, path) in found.into_iter().take(MAX_REQUESTS) {
        let fresh = now.duration_since(modified).unwrap_or_default() <= MAX_AGE;
        let small = std::fs::metadata(&path).is_ok_and(|meta| meta.len() <= MAX_SIZE);
        let text = if fresh && small { std::fs::read_to_string(&path).ok() } else { None };
        // If it cannot be removed, it would be done again with every notification.
        if std::fs::remove_file(&path).is_ok() {
            actions.extend(text.as_deref().and_then(parse));
        }
    }
    actions
}

/// Removes all requests, when the app starts: nobody waits for them now.
pub fn clear(dir: &Path) {
    let Ok(entries) = std::fs::read_dir(dir) else { return };
    for entry in entries.filter_map(Result::ok) {
        if entry.file_type().is_ok_and(|t| t.is_file()) {
            let _ = std::fs::remove_file(entry.path());
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    const A: &str = "0123456789ab";

    #[test]
    fn only_these_requests_are_known() {
        let quick = |code: &str| Some(Action::Quick(Quick::parse(code).unwrap()));
        assert_eq!(parse(r#"{"do":"connect:0123456789ab"}"#), quick("connect:0123456789ab"));
        assert_eq!(parse(r#"{"do":"show"}"#), quick("show"));
        let exit = |node: &str| Some(Action::ExitNode(Command::ExitNode(A.into(), node.into())));
        assert_eq!(parse(r#"{"exit":{"account":"0123456789ab","node":"nABC123CNTRL"}}"#), exit("nABC123CNTRL"));
        assert_eq!(parse(r#"{"exit":{"account":"0123456789ab","node":""}}"#), exit(""));
        // Absolute on this system: /a b/c.txt is not on Windows.
        let file = if cfg!(windows) { r"C:\a b\c.txt" } else { "/a b/c.txt" };
        let send = format!(r#"{{"send":[{}]}}"#, serde_json::to_string(file).unwrap());
        assert_eq!(parse(&send), Some(Action::Send(vec![file.into()])));
    }

    #[test]
    fn everything_else_is_nothing() {
        let many = format!(r#"{{"send":[{}]}}"#, vec![r#""/a""#; MAX_FILES + 1].join(","));
        for text in [
            "",
            "{}",
            "null",
            r#"{"do":"quit"}"#,
            r#"{"do":"stop-all"}"#,
            r#"{"do":"start:0123456789AB"}"#,
            r#"{"do":"connect:0123456789ab","x":1}"#,
            r#"{"do":"connect:0123456789ab","send":["/a"]}"#,
            r#"{"exit":{"account":"../x","node":"n1"}}"#,
            r#"{"exit":{"account":"0123456789ab","node":"n1;rm"}}"#,
            r#"{"exit":{"account":"0123456789ab","node":"n1 n2"}}"#,
            r#"{"exit":{"account":"0123456789ab"}}"#,
            r#"{"send":[]}"#,
            r#"{"send":["relative.txt"]}"#,
            &many,
        ] {
            assert_eq!(parse(text), None, "{text}");
        }
    }

    #[test]
    fn requests_are_taken_once_and_old_ones_never() {
        let dir = std::env::temp_dir().join(format!("tailsocks-widget-test-{}", std::process::id()));
        let _ = std::fs::remove_dir_all(&dir);
        std::fs::create_dir_all(&dir).unwrap();
        std::fs::write(dir.join("1.json"), r#"{"do":"show"}"#).unwrap();
        std::fs::write(dir.join("2.json"), "not json").unwrap();
        std::fs::write(dir.join(".3.json"), r#"{"do":"show"}"#).unwrap(); // being written
        std::fs::write(dir.join("4.txt"), r#"{"do":"show"}"#).unwrap();
        let now = SystemTime::now();
        assert_eq!(take(&dir, now), [Action::Quick(Quick::parse("show").unwrap())]);
        assert!(!dir.join("1.json").exists() && !dir.join("2.json").exists(), "both are removed");
        assert_eq!(take(&dir, now), [], "none twice");

        std::fs::write(dir.join("5.json"), r#"{"do":"show"}"#).unwrap();
        assert_eq!(take(&dir, now + MAX_AGE + Duration::from_secs(5)), [], "too old");
        assert!(!dir.join("5.json").exists());

        std::fs::write(dir.join("6.json"), r#"{"do":"show"}"#).unwrap();
        clear(&dir);
        assert_eq!(std::fs::read_dir(&dir).unwrap().count(), 0, "a start removes all");
        assert_eq!(take(&dir.join("missing"), now), []);
        std::fs::remove_dir_all(&dir).unwrap();
    }
}
