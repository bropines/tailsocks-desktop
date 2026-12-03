//! Who can reach whom, and the map for an AI agent. See
//! `go/internal/protocol/adminpolicyreach.go`. What the text of a policy says
//! ([`Reach`]) and what the server says ([`Preview`]) must never be mixed.

use serde::{Deserialize, Serialize};

use super::admin_policy::{Issue, Note, is_false};
use super::is_zero_i64;

/// Kinds of [`End`]. The last one is only for a destination.
pub const DEVICE: &str = "device";
pub const USER: &str = "user";
pub const TAG: &str = "tag";
pub const ADDRESS: &str = "address";
pub const INTERNET: &str = "internet";

/// What the server is asked, see [`ReachParams::ask`].
pub const ASK_USER: &str = "user";
pub const ASK_IP_PORT: &str = "ipport";

/// Names from a policy are unchanged, so shorten them to show them.
#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Names {
    /// The text is no policy, so it has no names.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub issue: Option<Issue>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub devices: Vec<Device>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub users: Vec<String>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub groups: Vec<String>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub tags: Vec<String>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub hosts: Vec<String>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub ipsets: Vec<String>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub postures: Vec<String>,
    /// These lists are not known, or only a part of them. They are not empty.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub missing: Vec<Note>,
    #[serde(default, skip_serializing_if = "is_false")]
    pub more: bool,
}

#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Device {
    pub id: String,
    pub name: String,
}

#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct End {
    pub kind: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub value: String,
}

/// Has no `Debug` on purpose, like everything here with the text.
#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct ReachParams {
    pub profile: String,
    pub text: String,
    /// Without it, each device of the tailnet is asked about.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub from: Option<End>,
    pub to: End,
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub port: i64,
    /// TCP if it is empty.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub proto: String,
    /// Also asks about Tailscale SSH as this user.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub ssh_user: String,
    /// What the server is asked, only for a [`Preview`].
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub ask: String,
}

/// A rule that allows it, or maybe does.
#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Rule {
    pub section: String,
    pub line: i64,
    pub answer: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub reasons: Vec<Note>,
}

/// An `answer` that is not known here must be taken for "unknown".
#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Answer {
    /// The one that was asked about, if it was each device.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub device: Option<Device>,
    pub answer: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub rules: Vec<Rule>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub reasons: Vec<Note>,
    #[serde(default, skip_serializing_if = "is_false")]
    pub ssh_check: bool,
    #[serde(default, skip_serializing_if = "is_false")]
    pub more: bool,
}

/// Only what the text says.
#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Reach {
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub answers: Vec<Answer>,
    /// More devices, with any answer.
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub unlisted: i64,
    /// The devices are not known. This does not mean "none".
    #[serde(default, skip_serializing_if = "is_false")]
    pub unknown: bool,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub missing: Vec<Note>,
    /// Codes. They also belong to a yes.
    pub not_evaluated: Vec<String>,
}

/// Only what the server said.
#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Preview {
    pub ask: String,
    #[serde(rename = "for")]
    pub subject: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub matches: Vec<Match>,
    #[serde(default, skip_serializing_if = "is_false")]
    pub more: bool,
}

#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Match {
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub users: Vec<String>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub ports: Vec<String>,
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub line: i64,
}

/// What is in the text for an AI agent. Nothing is unless it is set.
#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct MapParams {
    pub profile: String,
    /// This and the place are those of [`super::admin_policy::Policy`].
    pub text: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub place: String,
    #[serde(default, skip_serializing_if = "is_false")]
    pub tailnet: bool,
    #[serde(default, skip_serializing_if = "is_false")]
    pub users: bool,
    #[serde(default, skip_serializing_if = "is_false")]
    pub groups: bool,
    #[serde(default, skip_serializing_if = "is_false")]
    pub devices: bool,
    #[serde(default, skip_serializing_if = "is_false")]
    pub policy: bool,
    #[serde(default, skip_serializing_if = "is_false")]
    pub comments: bool,
    /// Empty hides them. The others are `replace` and `real`.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub logins: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub addresses: String,
    #[serde(default, skip_serializing_if = "is_false")]
    pub russian: bool,
}

/// A person has to read all of the text before it goes anywhere.
#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Map {
    pub text: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub missing: Vec<Note>,
}
