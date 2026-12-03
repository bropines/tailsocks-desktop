//! The checks of the admin console in the background. See
//! `go/internal/protocol/adminchecks.go`.

use serde::{Deserialize, Serialize};

use super::is_zero_i64;

/// What the checks of a profile do. It is missing if they are off.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Checks {
    /// Why there are none.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub stopped: String,
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub next: i64,
    /// The last one that got an answer.
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub at: i64,
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub waiting: i64,
    /// The parts that the last answer lacks.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub unknown: Vec<String>,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub error: String,
}

/// For notifications, which may be on the lock screen.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Found {
    /// The ID of the profile.
    pub profile: String,
    pub name: String,
    /// Grows whenever a check finds something that was not there before.
    pub news: i64,
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub waiting: i64,
}
