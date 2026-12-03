//! "Check routing": where this computer really sends traffic and DNS. See
//! `go/internal/protocol/routecheck.go`. These are only facts, and what the
//! layer could not read is "unknown", never fine.

use serde::{Deserialize, Serialize};

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct RouteCheck {
    /// "darwin", "linux" or "windows".
    pub os: String,
    /// The default routes, then what the system chooses for each tested
    /// destination.
    pub routes: Vec<RouteHop>,
    /// The interfaces that have a Tailscale address.
    pub tailscale: Vec<String>,
    /// Linux only: the custom rules that choose a route table.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub rules: Vec<String>,
    pub dns: RouteDns,
    pub proxy: Vec<RouteProxy>,
    /// One line about the way of traffic, one about DNS.
    pub verdicts: Vec<RouteVerdict>,
    /// What was read and what failed.
    pub sources: Vec<RouteSource>,
    /// All of it as English text for copying, with private data hidden.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub text: String,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct RouteHop {
    /// "default", "public", "range", "peer", "magicdns" or "resolver". Others
    /// are shown as a plain destination.
    pub kind: String,
    pub dest: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub probe: String,
    /// "ok", "none" (no route) or "unknown". Others are not known either.
    pub state: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub interface: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub gateway: String,
    /// The interface has a Tailscale address.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub tailscale: bool,
    /// It looks like the interface of another VPN.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub vpn: bool,
    /// macOS: only for programs that choose an interface.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub scoped: bool,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem: String,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct RouteDns {
    /// The servers for all names, in the order that the system uses.
    pub resolvers: Vec<RouteResolver>,
    /// Servers for single domains (split DNS, NRPT).
    pub rules: Vec<RouteDnsRule>,
    pub search: Vec<String>,
    /// "default", "split", "no" or "unknown".
    pub magicdns: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem: String,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct RouteResolver {
    pub address: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub interface: String,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct RouteDnsRule {
    pub domain: String,
    pub servers: Vec<String>,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub interface: String,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct RouteProxy {
    /// "system", "env" or "winhttp".
    pub source: String,
    /// "http", "https", "socks", "ftp", "pac", "all", or another one.
    pub kind: String,
    pub value: String,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct RouteVerdict {
    /// A code that is not known is shown as not known.
    pub code: String,
    /// An interface, or DNS servers.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub subject: String,
    /// How it was found, in English.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub reason: String,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct RouteSource {
    pub name: String,
    /// "ok", "missing" (nothing to read) or "failed".
    pub state: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem: String,
}
