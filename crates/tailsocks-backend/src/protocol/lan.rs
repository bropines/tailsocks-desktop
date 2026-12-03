//! The proxies at addresses of the local network. See
//! `go/internal/protocol/lan.go`.

use serde::{Deserialize, Serialize};

/// An address, and the interface that it must be on. Both are only text here:
/// the layer and tailscaled check them.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct LanAddress {
    pub interface: String,
    pub address: String,
}

/// What the user has opened, and what tailscaled says about it.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Lan {
    #[serde(default)]
    pub addresses: Vec<LanState>,
    /// An address opens again by itself.
    #[serde(default, rename = "return", skip_serializing_if = "std::ops::Not::not")]
    pub reopens: bool,
    /// Devices of the network can reach the programs of this computer.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub this_computer: bool,
    /// What else is wrong.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem: String,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct LanState {
    #[serde(flatten)]
    pub at: LanAddress,
    /// "open" or "closed". Any other value must be taken for "unknown".
    pub state: String,
    /// A code, if it is closed. There can be new ones.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub why: String,
    /// The same in words.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub reason: String,
}

/// What could be opened now.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct LanAddresses {
    pub offers: Vec<LanOffer>,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct LanOffer {
    #[serde(flatten)]
    pub at: LanAddress,
    /// "physical" or "virtual".
    pub kind: String,
}
