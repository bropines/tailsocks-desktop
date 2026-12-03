//! The DERP regions of a policy. See `go/internal/protocol/adminpolicyderp.go`,
//! also for the codes that are only texts here: there may be new ones.

use serde::{Deserialize, Serialize};

use super::admin_policy::{Issue, Note, is_false};
use super::is_zero_i64;

/// The section of the form that stands for this.
pub const SECTION: &str = "derpMap";

/// With `issue` there is nothing else.
#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Derp {
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub issue: Option<Issue>,
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub line: i64,
    /// Why no edit is possible.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub lock: String,
    /// None of Tailscale's regions are used, so none are listed.
    #[serde(default, skip_serializing_if = "is_false")]
    pub omit: bool,
    /// Why Tailscale's regions are not known. Only those that the text
    /// excludes are listed then.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub why: Option<Note>,
    /// The account that they are known from.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub account: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub regions: Vec<Region>,
    /// Those of the text itself, which can only be changed as text.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub own: Vec<Region>,
}

#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Region {
    pub id: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub code: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub name: String,
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub servers: i64,
    #[serde(default, skip_serializing_if = "is_false")]
    pub known: bool,
    #[serde(default, skip_serializing_if = "is_false")]
    pub excluded: bool,
    /// The text has something for it that is not known here.
    #[serde(default, skip_serializing_if = "is_false")]
    pub odd: bool,
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub line: i64,
    /// What is left without it: empty is others of Tailscale's, "own" only
    /// those of the text. With anything else it can't be excluded.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub left: String,
    /// Devices for which it is the home region. There can be others, which the
    /// account does not see.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub homes: Vec<String>,
    /// How many more than these the account sees.
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub homes_more: i64,
}
