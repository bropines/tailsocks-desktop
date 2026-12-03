//! Templates of the policy. See `go/internal/protocol/adminpolicytemplate.go`.
//! A plan is only a text. The one way to save it is a review, as for any text.

use serde::{Deserialize, Serialize};

use super::admin_policy::{Note, Review, is_false};
use super::is_zero_i64;

#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Templates {
    /// Those that this server can use.
    pub templates: Vec<Template>,
    /// How many others there are.
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub unusable: i64,
    /// How the last download went. Missing if there was none.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub remote: Option<Remote>,
}

/// Where downloaded templates come from, and how the last try went (Unix
/// seconds).
#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Remote {
    pub url: String,
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub checked_at: i64,
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub updated_at: i64,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub error: String,
    /// How many templates of the list are downloaded ones.
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub used: i64,
}

/// The result of a download.
#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Update {
    pub added: i64,
    /// Those that replace a built-in one of a lower version.
    pub newer: i64,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub skipped: Vec<Skipped>,
    /// Why the set could not be written to disk, if so.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub not_kept: String,
}

/// A file of the published set that is not used.
#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Skipped {
    pub file: String,
    pub reason: String,
}

#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Template {
    pub id: String,
    pub category: String,
    pub title: String,
    pub description: String,
    /// It is from the published set, not from this program.
    #[serde(default, skip_serializing_if = "is_false")]
    pub downloaded: bool,
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub version: i64,
    /// This server only takes a part of it.
    #[serde(default, skip_serializing_if = "is_false")]
    pub partial: bool,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub note: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub params: Vec<Param>,
}

/// A `kind` that is not known here has a text field.
#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Param {
    pub id: String,
    pub kind: String,
    pub label: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub help: String,
    #[serde(default, skip_serializing_if = "is_false")]
    pub required: bool,
    #[serde(default, skip_serializing_if = "is_false")]
    pub multi: bool,
    /// This and `on` are what the form begins with.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub items: Vec<String>,
    #[serde(default, skip_serializing_if = "is_false")]
    pub on: bool,
    /// Kinds of selectors, such as `user`, or `any` for *.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub takes: Vec<String>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub autogroups: Vec<String>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub options: Vec<Choice>,
}

#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Choice {
    pub value: String,
    pub label: String,
}

/// What the form has for a parameter.
#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct ParamValue {
    pub param: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub items: Vec<String>,
    #[serde(default, skip_serializing_if = "is_false")]
    pub on: bool,
}

/// Has no `Debug` on purpose, like everything here with the text.
#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct PlanParams {
    pub profile: String,
    pub text: String,
    pub template: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub values: Vec<ParamValue>,
    #[serde(default, skip_serializing_if = "is_false")]
    pub russian: bool,
}

/// About a parameter, or about the text if there is none.
#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Problem {
    pub code: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub param: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub value: String,
    /// What the policy has instead of the value.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub existing: String,
}

/// Something that is so in the text already.
#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Noted {
    pub text: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub lines: Vec<i64>,
    /// They take no part in it. The code says why.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub devices: Vec<Note>,
    /// They stand for too many devices.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub broad: Vec<String>,
}

/// There is a text only if there are no problems.
#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Plan {
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub problems: Vec<Problem>,
    /// They stop nothing.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub hints: Vec<Problem>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub noted: Vec<Noted>,
    /// How many things are there already.
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub kept: i64,
    /// The whole new text.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub text: String,
    /// All that the new text changes. It has no token, so it can't be saved.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub diff: Option<Review>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub missing: Vec<Note>,
}
