//! What the TUN's own tailscaled says. See `go/internal/protocol/tunnode.go`.

use serde::{Deserialize, Serialize};

use super::Node;

/// Tailscale's own control server in [`super::Call::TunLogin`]. An empty
/// address never means it.
pub const TUN_TAILSCALE: &str = "tailscale";

/// `None` and "unknown" could not be read, and are never "none" or "no".
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct TunNode {
    /// tailscaled's state, or empty if it is not known.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub state: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub login_url: String,
    /// "none", "saved", or anything else, which is not known.
    pub profile: String,
    /// Empty for Tailscale itself. Without a profile it is the server of a
    /// login under way, or `None` if none was chosen.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub control_url: Option<String>,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub user: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub tailnet: String,
    #[serde(default, rename = "self", skip_serializing_if = "Option::is_none")]
    pub node: Option<Node>,
    pub exit: TunExit,
    /// Only while tailscaled is connected.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub exit_nodes: Option<Vec<TunExitNode>>,
    /// tailscaled's warnings, in its words.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub health: Option<Vec<String>>,
    /// Why something is missing.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem: String,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct TunExit {
    /// "none", "selected", or anything else, which is not known.
    pub status: String,
    /// Empty if it was selected in another way.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub id: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub name: String,
    /// "online", "offline", "gone", or anything else, which is not known.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub peer: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub allow_lan: Option<bool>,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct TunExitNode {
    pub id: String,
    pub name: String,
    pub online: bool,
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub suggested: bool,
}
