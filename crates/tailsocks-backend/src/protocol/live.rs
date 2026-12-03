//! What an account does right now. See `go/internal/protocol/live.go`.

use serde::{Deserialize, Serialize};

use super::Process;

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Live {
    /// Unix time.
    pub at: i64,
    /// The user wants it to run. A crash does not change it.
    pub wanted: bool,
    pub process: Process,
    /// As in [`super::Account`].
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub state: String,
    /// The start of the process of tailscaled as a Unix time. 0 is not known,
    /// or there is none.
    #[serde(default, skip_serializing_if = "super::is_zero_i64")]
    pub started: i64,
    /// Only while the account is connected. `problem` is why it is missing
    /// then.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub network: Option<LiveNetwork>,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem: String,
}

/// The devices that something was sent to lately, by the way to them.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct LiveNetwork {
    /// The code of the relay through which others reach this device. Empty is
    /// none. There may be no connection to it, and then there is a warning.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub relay: String,
    pub direct: u32,
    pub relayed: u32,
    pub peer_relay: u32,
    pub unknown: u32,
    /// Bytes from and to all devices. They can go back to zero.
    pub rx: i64,
    pub tx: i64,
    /// Of `relay`, as in [`super::DeviceTraffic`].
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub relay_name: String,
}
