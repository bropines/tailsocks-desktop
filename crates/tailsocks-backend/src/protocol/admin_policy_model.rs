//! The visual editor of the policy. See
//! `go/internal/protocol/adminpolicymodel.go`. An edit only makes another
//! text. The one way to save it is a review, as for any text.

use serde::{Deserialize, Serialize};

use super::admin_policy::{Issue, Note, Review, is_false};
use super::is_zero_i64;

/// What [`EditParams::op`] can be.
pub const ADD: &str = "add";
pub const CHANGE: &str = "change";
pub const REMOVE: &str = "remove";
pub const DUPLICATE: &str = "duplicate";
pub const UP: &str = "up";
pub const DOWN: &str = "down";
pub const CONVERT: &str = "convert";
pub const TEST: &str = "test";
/// Only in [`RELAYS`].
pub const SPLIT: &str = "split";

/// The section of the grants for peer relays. They are also in `grants`, with
/// the same paths.
pub const RELAYS: &str = "grants/relay";

/// A text as forms. With `issue` there is nothing else.
#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Model {
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub issue: Option<Issue>,
    /// Until these sections are corrected in the text, every edit is refused.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub unclear: Vec<String>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub forms: Vec<Form>,
    /// They can only be changed as text.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub rest: Vec<Other>,
}

#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Other {
    pub key: String,
    pub line: i64,
}

/// One section.
#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Form {
    pub section: String,
    /// Each item has a name, which begins with `prefix`.
    #[serde(default, skip_serializing_if = "is_false")]
    pub named: bool,
    /// Items can be moved and duplicated.
    #[serde(default, skip_serializing_if = "is_false")]
    pub rules: bool,
    /// There is one item or none.
    #[serde(default, skip_serializing_if = "is_false")]
    pub single: bool,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub prefix: String,
    pub fields: Vec<Field>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub items: Vec<Item>,
    /// More items, which can only be changed as text.
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub others: i64,
    /// Templates, only for links to their pages.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub suggested: Vec<Suggested>,
}

/// A template that fits before the items, or after them.
#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Suggested {
    pub id: String,
    #[serde(default, skip_serializing_if = "is_false")]
    pub before: bool,
    pub title: String,
    pub russian: String,
}

#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Field {
    pub key: String,
    #[serde(default, skip_serializing_if = "is_false")]
    pub list: bool,
    #[serde(default, skip_serializing_if = "is_false")]
    pub required: bool,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub takes: Vec<String>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub autogroups: Vec<String>,
    /// Others can be typed, too.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub options: Vec<String>,
}

#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Item {
    /// Only for an edit of the same text.
    pub path: String,
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub line: i64,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub name: String,
    /// The comment above it.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub note: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub values: Vec<FieldValue>,
    /// Fields that are in no form. They stay as they are.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub extra: Vec<String>,
    /// Codes. With one of them it can only be removed, or changed as text.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub issues: Vec<String>,
    /// How often its name is used elsewhere.
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub uses: i64,
    /// What else a grant of [`RELAYS`] has. With any of it, its values can't
    /// be changed there.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub also: Vec<String>,
}

/// Without items the field is not there.
#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct FieldValue {
    pub key: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub items: Vec<String>,
}

/// Has no `Debug` on purpose, like everything here with the text.
#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct EditParams {
    pub profile: String,
    /// The one of the model that the path comes from.
    pub text: String,
    pub op: String,
    pub section: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub path: String,
    /// A change renames it, also where it is used.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub name: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub comment: Option<String>,
    /// Only those that change. All of them for a new item.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub values: Vec<FieldValue>,
}

/// Which devices a rule names, only from the text. See
/// `go/internal/protocol/adminpolicycovers.go`.
#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Covers {
    /// Nothing can be said. It does not mean "none".
    #[serde(default, skip_serializing_if = "is_false")]
    pub unknown: bool,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub sides: Vec<Cover>,
    /// With one of them, it can be fewer devices.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub conditions: Vec<String>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub missing: Vec<Note>,
    /// Only for peer relays: devices that certainly take no part, and why.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub out: Vec<Note>,
    /// How many of them are not listed.
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub out_more: i64,
    /// Sources that stand for too many devices.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub broad: Vec<String>,
}

#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Cover {
    pub key: String,
    pub count: i64,
    /// Only the first ones.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub names: Vec<String>,
    /// They can name more devices.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub unresolved: Vec<String>,
    /// How many of them are not listed.
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub more: i64,
}

/// There is a text only if nothing was refused. It can be the same one.
#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Edited {
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub text: String,
    /// Where the item is now, if it is still there.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub path: String,
    /// What this edit has changed. It has no token, so it can't be saved.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub diff: Option<Review>,
    /// Nothing was changed, and why.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub refused: Option<Note>,
}
