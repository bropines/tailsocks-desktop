//! The policy of a tailnet. See `go/internal/protocol/adminpolicy.go`, also for
//! the codes that are only texts here: there may be new ones.

use serde::{Deserialize, Serialize};

use super::is_zero_i64;

pub(super) fn is_false(b: &bool) -> bool {
    !b
}

/// The action of a save, and its only target. See [`Review::review`].
pub const SAVE: &str = "policy.save";
pub const TARGET: &str = "policy";

/// How long an edited text can be, as a JSON string in UTF-8. The layer ends
/// the connection after a longer request, so never send one.
pub const MAX: usize = 900 << 10;

/// Whether a text can be sent.
pub fn fits(text: &str) -> bool {
    // Go's encoder also writes some other characters as \u...., so that the
    // layer can find it longer. It then says so.
    text.len() <= MAX && serde_json::to_string(text).is_ok_and(|json| json.len() <= MAX)
}

/// Has no `Debug` on purpose, like everything here with the text.
#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct PolicyParams {
    pub profile: String,
    pub text: String,
    /// The version that the text was made from, see [`Policy::rev`].
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub rev: String,
    /// The server's newer version, only for a merge.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub new: String,
}

#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Policy {
    pub text: String,
    /// Another one for each version.
    pub rev: String,
    pub at: i64,
    /// Where the server keeps it.
    pub place: String,
    /// Why it cannot be saved here, if it cannot.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub locked: String,
    /// The server has none, and allows everything.
    #[serde(default, skip_serializing_if = "is_false")]
    pub default: bool,
    /// Someone else's change at the same moment could be lost.
    #[serde(default, skip_serializing_if = "is_false")]
    pub unguarded: bool,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub server: String,
}

/// Why a text is no policy. Lines and columns start at 1.
#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Issue {
    pub kind: String,
    pub line: i64,
    pub column: i64,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub text: String,
}

/// Something to look at. `detail` has words from the policy.
#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Note {
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub level: String,
    pub code: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub detail: String,
    /// 0 if there is none.
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub line: i64,
}

/// No findings do not mean that the server accepts the text.
#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Lint {
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub issue: Option<Issue>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub findings: Vec<Note>,
    #[serde(default, skip_serializing_if = "is_false")]
    pub more: bool,
}

/// Without `wider` it can still allow more than before.
#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Changed {
    pub kind: String,
    pub section: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub name: String,
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub line: i64,
    #[serde(default, skip_serializing_if = "is_false")]
    pub wider: bool,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub details: Vec<String>,
}

#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Line {
    pub kind: String,
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub old: i64,
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub new: i64,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub text: String,
    /// So many lines that are the same.
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub skipped: i64,
}

/// A connection that this computer may need. An `outcome` that is not known
/// here must be taken for "unknown".
#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Way {
    pub account: String,
    pub kind: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub target: String,
    pub outcome: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub reasons: Vec<Note>,
}

#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Lockout {
    pub outcome: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub ways: Vec<Way>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub reasons: Vec<Note>,
}

/// What the server's own check said.
#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Check {
    pub result: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub messages: Vec<String>,
}

/// With `newer` or `issue` there is nothing else.
#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Review {
    /// The value of a [`SAVE`]. Without it the text cannot be saved.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub review: String,
    /// The server has another version than the one of the text.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub newer: Option<Policy>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub issue: Option<Issue>,
    /// It is the same policy, maybe with other comments.
    #[serde(default, skip_serializing_if = "is_false")]
    pub same: bool,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub risks: Vec<Note>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub changes: Vec<Changed>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub unclear: Vec<Note>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub not_evaluated: Vec<String>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub lines: Vec<Line>,
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub added: i64,
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub removed: i64,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub lint: Option<Lint>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub lockout: Option<Lockout>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub check: Option<Check>,
    /// Without it, what the server says about this computer is not known.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub server: Option<super::admin_policy_server::Server>,
}

/// The text, or the lines of the old version that both have changed.
#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Merged {
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub text: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub conflicts: Vec<Range>,
}

#[derive(Clone, Copy, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Range {
    pub first: i64,
    pub last: i64,
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn a_text_that_would_end_the_connection_does_not_fit() {
        assert!(fits("{}") && fits(&"a".repeat(MAX - 2)));
        assert!(!fits(&"a".repeat(MAX - 1)));
        assert!(!fits(&"\n".repeat(MAX / 2)), "each one has two characters in JSON");
    }
}
