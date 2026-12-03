//! How this computer itself gets to the internet, and its DNS servers. See
//! `go/internal/protocol/systemnet.go`. These are only facts.

use serde::{Deserialize, Serialize};

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct SystemNetwork {
    /// For IPv4 and for IPv6.
    pub routes: Vec<SystemRoute>,
    /// The servers by the place that names them.
    pub dns: Vec<SystemDns>,
    /// What is read, and so what can be missing: "file" (Linux), "mac_file",
    /// "adapters" (Windows), or something else that is not known.
    pub dns_from: String,
    /// Why something that is usually read is missing, or empty.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub dns_problem: String,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct SystemRoute {
    /// "ipv4" or "ipv6".
    pub family: String,
    /// "tunnel" (like those of VPNs), "normal", "mixed" (parts of the internet
    /// differ), "none" (no way), or "unknown". Others are not known either.
    pub state: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub interfaces: Vec<String>,
    /// Why it is not known.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem: String,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct SystemDns {
    /// A path, or the name of an adapter.
    pub source: String,
    /// None means that this place names none.
    pub servers: Vec<String>,
}
