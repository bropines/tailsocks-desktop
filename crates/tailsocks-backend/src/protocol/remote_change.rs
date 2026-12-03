//! Changing other devices. See `go/internal/protocol/remotechange.go` for the
//! rules and the values. Texts can be from the device, so they are not to be
//! trusted.

use serde::{Deserialize, Serialize};

use super::{RemoteExitNode, RemoteFetch, RemoteRefusal};

/// Either `refused` or the rest.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct RemoteChoices {
    /// The exit node in use. One that is gone is not in `exit_nodes`.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub current: Option<RemoteExitNode>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub exit_nodes: Vec<RemoteChoice>,
    /// Only those that this version knows.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub settings: Vec<RemoteSetting>,
    /// The device takes back another exit node unless it is confirmed.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub guarded: bool,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub refused: Option<RemoteRefusal>,
}

/// An exit node that the device can use.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct RemoteChoice {
    #[serde(flatten)]
    pub node: RemoteExitNode,
    /// By the device's own tailscaled.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub suggested: bool,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct RemoteSetting {
    pub key: String,
    /// "bool", with "true" and "false", or "cidrs", networks with commas.
    pub kind: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub value: String,
    /// Why it can't be changed, or empty. With "unknown" there is no value.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub lock: String,
    /// It can't be changed back from here.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub one_way: bool,
    /// The list can only be made empty.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub clear_only: bool,
    /// The device takes the change back unless it is confirmed.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub guarded: bool,
}

/// A change that the device takes back in `left` seconds unless it is
/// confirmed. It can be confirmed after `after` seconds.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct RemoteGuard {
    pub id: String,
    /// Of a setting, or "exit_node".
    pub key: String,
    pub left: i64,
    #[serde(default, skip_serializing_if = "super::is_zero_i64")]
    pub after: i64,
}

/// With `refused`, there may be a `guard` too: then the device may still make
/// the change, and takes it back like any other.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct RemoteChanged {
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub guard: Option<RemoteGuard>,
    /// It should have a guard, but the device did not send one. So it won't
    /// take the change back.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub unguarded: bool,
    /// How showing this computer's name there ended: "shown", "notified", or
    /// "waiting" if nobody sees it.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub shown: String,
    /// The transfer started by `storage_send`.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub fetch: Option<RemoteFetch>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub refused: Option<RemoteRefusal>,
}

/// The device keeps the change, unless `refused`.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct RemoteConfirmed {
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub refused: Option<RemoteRefusal>,
}
