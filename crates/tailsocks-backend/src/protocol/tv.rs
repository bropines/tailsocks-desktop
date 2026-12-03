//! Signing in on a TV. See `go/internal/protocol/tvsignin.go` for the rules.
//! The states and outcomes stay text: a newer layer may have others.

use serde::{Deserialize, Serialize};

/// What a code says, without its secret.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct TvTarget {
    /// "not_a_setup_code", "unsupported_version" or "malformed". Then there is
    /// nothing else.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub error: String,
    /// The name that the TV shows too.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub id: String,
    /// In its local network.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub addresses: Vec<String>,
    /// A number in a list, or 0 for none.
    #[serde(default, skip_serializing_if = "super::is_zero")]
    pub relay: u32,
    /// Its servers, if they have been looked up.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub relays: Vec<String>,
}

/// Has no `Debug` on purpose: the code has a secret.
#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct TvAsk {
    pub code: String,
    /// The control server of the key. Empty keeps the TV's own one.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub server: String,
    /// Never uses the relay.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub lan_only: bool,
}

/// What one send does. Show all of it before [`super::Call::TvSend`].
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct TvPlan {
    /// Stands for all of this and for [`TvAsk`].
    pub token: String,
    pub id: String,
    /// Are tried first, without any proxy.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub addresses: Vec<String>,
    /// Are used if the TV has not answered there.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub relays: Vec<String>,
    /// TLS does not check who the relay is.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub insecure: bool,
    /// The system's, without its name and password, or empty. Only the relay
    /// may be reached through it.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub proxy: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub server: String,
    /// What the TV calls this computer.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub name: String,
    /// The accounts whose kill switch is on, or of which that is not known.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub protected: Vec<String>,
}

/// Has no `Debug` on purpose: it has the key.
#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct TvSend {
    #[serde(flatten)]
    pub ask: TvAsk,
    pub token: String,
    pub key: String,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct TvStatus {
    pub send: String,
    pub revision: u32,
    pub state: String,
    /// "accepted", "refused", "not_sent" or "unknown", or empty until the end.
    /// Take another one for "unknown".
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub outcome: String,
    /// "lan" or "relay": the way that is tried now, or the last one.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub path: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub address: String,
    /// Must be the same on the TV.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub digits: String,
    /// The layer ended it, because a kill switch is not as it was.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub changed: bool,
    /// Why the relay could not be used, if that is known.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem: String,
}
