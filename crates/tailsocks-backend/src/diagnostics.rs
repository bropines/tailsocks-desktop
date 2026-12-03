//! The types of `go/internal/protocol/diagnostics.go`; read the rules there.
//! The test in `protocol.rs` compares both sides.

use std::collections::BTreeMap;

use serde::{Deserialize, Serialize};

/// A warning of tailscaled, until it takes it back.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Health {
    /// Stays the same in all versions, for a translation.
    pub code: String,
    /// "high", "medium", "low", or something new.
    pub severity: String,
    pub title: String,
    pub text: String,
    /// A Unix time in seconds, or 0 if it is not known.
    #[serde(default, skip_serializing_if = "is_zero")]
    pub since: i64,
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub connectivity: bool,
}

/// A place in a log, only to be passed back. The default is the beginning of
/// everything that is kept.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct LogPos {
    pub file: String,
    pub offset: i64,
}

/// One part of a log, see `Call::Logs`.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Logs {
    /// In the order of the file.
    pub lines: Vec<LogLine>,
    /// A last line that is still being written. The next part has it again.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub unfinished: Option<LogLine>,
    pub start: LogPos,
    pub end: LogPos,
    /// There is more in the direction that was asked for, even if this part
    /// has no lines.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub more: bool,
    /// The given place is not kept any more. Going forward this is the newest
    /// part then.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub gap: bool,
}

/// It is safe to show. Keys and passwords are always hidden.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct LogLine {
    pub text: String,
    /// The text without private data, or empty if that is the same.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub hidden: String,
}

impl LogLine {
    /// The line without private data if `hide`.
    pub fn get(&self, hide: bool) -> &str {
        if hide && !self.hidden.is_empty() { &self.hidden } else { &self.text }
    }
}

/// The answer to `Call::Check`.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Checks {
    pub checks: Vec<Check>,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Check {
    /// What was checked.
    pub name: String,
    /// "ok", "problem" or "unknown". Something new is not ok either.
    pub state: String,
    /// An ID, if it is about one account.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub account: String,
    /// What was found, for a translation with `args`.
    pub code: String,
    #[serde(default, skip_serializing_if = "BTreeMap::is_empty")]
    pub args: BTreeMap<String, String>,
    /// The same in English.
    pub text: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub advice: String,
}

/// The answer to `Call::Report`. It never has private data.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Report {
    pub text: String,
}

fn is_zero(n: &i64) -> bool {
    *n == 0
}
