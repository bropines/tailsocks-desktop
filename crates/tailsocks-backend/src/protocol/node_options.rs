//! What this computer offers to the tailnet, the extra arguments, and the
//! saved network map. See `nodeoptions.go`, `extraargs.go` and
//! `netmapcache.go` in `go/internal/protocol`.

use std::ops::Not;

use serde::{Deserialize, Serialize};

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct NodeOptions {
    /// tailscaled can save changes. The login may have expired.
    pub profile: bool,
    pub exit_node: bool,
    /// The offered subnets.
    pub routes: Vec<String>,
    /// So many single addresses are not in `routes`, because the app connector
    /// is on, which adds them.
    #[serde(default, skip_serializing_if = "super::is_zero")]
    pub learned: u32,
    pub app_connector: bool,
    /// What this device asks for.
    pub tags: Vec<String>,
    /// The UDP port, 0 for any free one, or `None` if it is off.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub relay: Option<u16>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub relay_addresses: Vec<String>,
    pub posture: bool,
    pub ssh: bool,

    /// Otherwise it can only be turned off on this system.
    pub can_ssh: bool,
    /// Others can only log in as this user. Empty is not known.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub ssh_user: String,
    pub can_posture: bool,

    /// Only then the rest means something.
    pub known: bool,
    #[serde(default, skip_serializing_if = "Not::not")]
    pub exit_node_waiting: bool,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub routes_waiting: Vec<String>,
    /// What this device has.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub tags_now: Vec<String>,
    #[serde(default, skip_serializing_if = "Not::not")]
    pub relay_refused: bool,
    /// If SSH is on nevertheless, no other setting can be changed.
    #[serde(default, skip_serializing_if = "Not::not")]
    pub ssh_refused: bool,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct ExtraArgs {
    pub applied: Vec<String>,
    pub problems: Vec<ExtraArgProblem>,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct ExtraArgProblem {
    /// Empty if it has no name.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub arg: String,
    /// See `Extra*` in Go. If it is not known, show `detail`.
    pub code: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub detail: String,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct NetmapCache {
    /// Only then the next two mean something.
    pub known: bool,
    #[serde(default, skip_serializing_if = "Not::not")]
    pub allowed: bool,
    #[serde(default, skip_serializing_if = "Not::not")]
    pub without_control: bool,
    /// Why the old map may still be there although it is turned off.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem: String,
}
