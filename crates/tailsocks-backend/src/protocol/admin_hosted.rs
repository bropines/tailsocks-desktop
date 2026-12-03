//! What the tailnet knows about the services of an account's device. See
//! `go/internal/protocol/adminhosted.go`.

use serde::{Deserialize, Serialize};

use super::admin_pages::Service;

/// Without `profile` nothing is known. `problems` are then why, and if there
/// are none, no profile is for this tailnet.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Hosted {
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub profile: String,
    /// Of the profile.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub name: String,
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub writable: bool,
    #[serde(default, skip_serializing_if = "is_zero")]
    pub at: i64,
    /// The ID of the device.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub node: String,
    /// The names in the tailnet. There may be others.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub all: Vec<String>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub services: Vec<HostedService>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub problems: Vec<HostedProblem>,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct HostedService {
    pub name: String,
    /// "missing", "unlisted", "waiting" or "approved". Anything else is not
    /// known.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub state: String,
    /// A rule of the tailnet has approved it.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub auto: bool,
    /// Only if it is in the tailnet.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub service: Option<Service>,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub error: String,
}

/// A profile that could not be asked.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct HostedProblem {
    pub name: String,
    pub error: String,
}

fn is_zero(n: &i64) -> bool {
    *n == 0
}
