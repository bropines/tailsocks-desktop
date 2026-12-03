//! What the server says about this computer's access. See
//! `go/internal/protocol/adminpolicyserver.go`, also for the codes that are
//! only texts here: there may be new ones.

use serde::{Deserialize, Serialize};

use super::admin_policy::{Note, is_false};
use super::is_zero_i64;

/// A `result` that is not known here must be taken for "unknown", and so must
/// an answer that is not there.
#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Server {
    pub result: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub reasons: Vec<Note>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub asks: Vec<Ask>,
    /// The version that was asked about after a save, if it could be read.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub rev: String,
}

/// One question, and what is different between its two answers.
#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Ask {
    pub account: String,
    pub ask: String,
    /// The login or address that was sent. It is empty if there was none.
    #[serde(rename = "for", default, skip_serializing_if = "String::is_empty")]
    pub subject: String,
    pub result: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub error: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub lost: Option<Reach>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub gained: Option<Reach>,
    #[serde(default, skip_serializing_if = "is_false")]
    pub rewritten: bool,
}

/// What only one of the two answers has.
#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Reach {
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub devices: Vec<Device>,
    /// It is not known which devices these words of the policy mean.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub words: Vec<String>,
    /// Ports of `*`.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub wildcard: String,
    /// Not listed here.
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub more: i64,
}

#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Device {
    pub name: String,
    pub ports: String,
    /// The ports that both answers have.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub both: String,
}
