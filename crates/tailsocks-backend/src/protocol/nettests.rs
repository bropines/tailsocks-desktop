//! Pings, the test of the network and DNS. See
//! `go/internal/protocol/nettests.go`.

use serde::{Deserialize, Serialize};

/// What happened to one ping.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Ping {
    /// "answered", "no_answer", "impossible" (it has another WireGuard),
    /// "refused" (tailscaled did not send it), or something else that is not
    /// known.
    pub status: String,
    /// How this answer came, as in [`super::DeviceTraffic`].
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub path: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub addr: String,
    #[serde(default, skip_serializing_if = "is_zero_f64")]
    pub latency_ms: f64,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub error: String,
    /// Of a "relay", as in [`super::DeviceTraffic`].
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub relay_name: String,
}

/// What tailscaled has measured. `None` and empty are not known.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Netcheck {
    /// "done", "no_relays", "no_report", or something else that is not known.
    pub status: String,
    /// Unix time.
    pub at: i64,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub udp: Option<bool>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub ipv4: Option<bool>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub ipv6: Option<bool>,
    /// Only if IPv6 does not work: the system has it.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub ipv6_os: Option<bool>,
    /// The NAT uses another port for each destination.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub hard_nat: Option<bool>,
    /// The router's protocols for it, or "none".
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub port_mapping: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub public_v4: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub public_v6: String,
    /// All of them. The nearest come first, and those that were not measured
    /// this time last.
    pub relays: Vec<Relay>,
    /// It has the default route of this computer.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub interface: String,
    /// 0 is not known. Direct connections need `mtu_needed`.
    #[serde(default, skip_serializing_if = "super::is_zero")]
    pub mtu: u32,
    #[serde(default, skip_serializing_if = "super::is_zero")]
    pub mtu_needed: u32,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Relay {
    pub id: i64,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub code: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub name: String,
    /// `None` was not measured this time.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub latency_ms: Option<f64>,
    /// Other devices reach this one through it.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub home: bool,
}

/// What tailscaled got for `100.100.100.100`, and what the proxies do.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Dns {
    /// The user does not use the rest here, except for `proxies`.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub off: bool,
    /// It knows the names of the devices.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub magic_dns: bool,
    /// Of those names.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub suffix: String,
    /// For all other names.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub servers: Vec<DnsServer>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub routes: Vec<DnsRoute>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub search: Vec<String>,
    /// How many more names the control server gave.
    #[serde(default, skip_serializing_if = "super::is_zero")]
    pub records: u32,
    /// Something is missing from the lists.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub cut: bool,
    /// Who is asked for names that are not the tailnet's: "tailscaled" (its
    /// own resolver, `backup` if there are no other servers), "doh" (the
    /// server in `doh`), from older layers "system", "exit" (or `backup`
    /// through it) and "exit_or_system", or something else that is not known.
    pub proxies: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub backup: Vec<String>,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub doh: String,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct DnsServer {
    /// An IP address or a URL.
    pub addr: String,
    /// It is also asked while there is an exit node.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub with_exit_node: bool,
}

/// Without servers tailscaled only answers with the names that it knows.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct DnsRoute {
    pub domain: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub servers: Vec<DnsServer>,
}

/// The answer to [`super::Call::DnsQuery`]. The records can have any text.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct DnsAnswer {
    /// Why the user must be asked first. Nothing was looked up then, and the
    /// rest is empty. These are "no_exit_node", "no_kill_switch",
    /// "direct_dns", "networks", or something else that is not known.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub ask: Vec<String>,
    /// Such as "NOERROR" and "NXDOMAIN".
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub code: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub records: Vec<DnsRecord>,
    /// There are more, or a value is longer.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub cut: bool,
    /// Those for this name. It is not known which one has answered, or if
    /// tailscaled knows the name itself.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub servers: Vec<DnsServer>,
    #[serde(default, skip_serializing_if = "is_zero_f64")]
    pub latency_ms: f64,
    /// Unix time.
    #[serde(default, skip_serializing_if = "super::is_zero_i64")]
    pub at: i64,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct DnsRecord {
    pub name: String,
    #[serde(rename = "type")]
    pub kind: String,
    /// In seconds.
    pub ttl: u32,
    pub value: String,
}

fn is_zero_f64(n: &f64) -> bool {
    *n == 0.0
}
