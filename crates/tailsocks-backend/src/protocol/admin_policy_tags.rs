//! The tags of a policy. See `go/internal/protocol/adminpolicytags.go`.

use serde::{Deserialize, Serialize};

use super::admin_policy::{Issue, is_false};
use super::is_zero_i64;

/// Others can still be typed.
#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Tags {
    pub at: i64,
    /// The text is no policy, so its tags are not known.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub issue: Option<Issue>,
    /// Tags may be missing.
    #[serde(default, skip_serializing_if = "is_false")]
    pub unclear: bool,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub tags: Vec<String>,
    /// How many are left out.
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub more: i64,
}
