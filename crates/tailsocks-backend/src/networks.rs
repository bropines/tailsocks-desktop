//! The types of `go/internal/protocol/networks.go`; read the rules there. The
//! test in `protocol.rs` compares both sides.

use serde::{Deserialize, Serialize};

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Networks {
    /// Those of other VPNs. Nothing is allowed by itself.
    pub found: Vec<Network>,
    /// Why some may be missing from `found`.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub found_error: String,
    /// Those that the account's options allow.
    pub allowed: Vec<Network>,
    /// [`Network::tailnet`] could not be filled in.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub tailnet_unknown: bool,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Network {
    pub network: String,
    /// The VPN's, if it is known.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub interface: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub program: String,
    /// Some of what the tailnet has in it. Names are not to be trusted.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub tailnet: Vec<String>,
    /// It has addresses that are on the internet.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub public: bool,
    /// The account's DNS servers in it.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub dns: Vec<String>,
}
