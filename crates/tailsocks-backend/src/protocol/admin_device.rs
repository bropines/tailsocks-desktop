//! One device of the admin console. See `go/internal/protocol/admindevice.go`.

use serde::{Deserialize, Serialize};

use super::admin_policy::is_false;
use super::is_zero_i64;

/// What the device itself has last told its server. What is missing was not
/// reported, and that never means "no".
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Network {
    pub at: i64,
    /// Without it the server sent nothing about the network.
    #[serde(default, skip_serializing_if = "is_false")]
    pub reported: bool,
    /// Something could not be understood. It is missing too.
    #[serde(default, skip_serializing_if = "is_false")]
    pub unread: bool,
    /// A DERP region: the home region, or only the `fastest` one.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub relay: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub milliseconds: Option<i64>,
    #[serde(default, skip_serializing_if = "is_false")]
    pub fastest: bool,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub udp: Option<bool>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub ipv6: Option<bool>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub upnp: Option<bool>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub pmp: Option<bool>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub pcp: Option<bool>,
    /// Its NAT gives it another address for each destination.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub varies: Option<bool>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub endpoints: Vec<String>,
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub endpoints_more: i64,
    /// It lets no incoming connections in.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub blocks: Option<bool>,
}
