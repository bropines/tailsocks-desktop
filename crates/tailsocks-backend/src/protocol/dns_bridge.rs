//! The DNS bridge of the whole app, run by the layer. See
//! `go/internal/protocol/dnsbridge.go`.

use serde::{Deserialize, Serialize};

/// `state` of [`DnsBridge`]. Any other value must be taken for "unknown".
pub const OFF: &str = "off";
pub const STARTING: &str = "starting";
pub const ON: &str = "on";
pub const ERROR: &str = "error";

/// The port until the user chooses another one.
pub const DEFAULT_PORT: u16 = 1053;

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct DnsBridge {
    pub on: bool,
    /// The ID of the account, or empty if none is chosen.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub account: String,
    pub address: String,
    pub port: u16,
    pub state: String,
    /// `host:port`, only while `state` is "on".
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub listen: String,
    /// Why it does not listen, or while it is on, why the newest query failed.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem: String,
    /// The address is not on this computer alone, so devices of the network
    /// can use the bridge, which has no password.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub outside: bool,
    #[serde(default)]
    pub queries: u64,
    #[serde(default)]
    pub failures: u64,
}
