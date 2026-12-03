//! TailCat tunnels. See `go/internal/protocol/tailcat.go` for the rules. The
//! kinds and states stay text: a newer layer may have others.

use serde::{Deserialize, Serialize};

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Tailcat {
    pub tunnels: Vec<TailcatTunnel>,
    /// Why none can be started.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem: String,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct TailcatTunnel {
    pub id: String,
    pub name: String,
    /// "client" or "server".
    pub kind: String,
    /// "stopped", "starting", "connected", "no_answer", "serving", "waiting",
    /// "ask" or "failed". Another one is not known.
    pub state: String,
    /// Also beside a good state.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem: String,
    /// "direct", "relay", or empty if it is not known.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub path: String,
    /// Belongs to the path.
    #[serde(default, skip_serializing_if = "super::is_zero")]
    pub latency_ms: u32,
    /// Open connections.
    #[serde(default, skip_serializing_if = "super::is_zero")]
    pub active: u32,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub forwards: Vec<TailcatForward>,
    /// An address here, or empty.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub socks: String,
    /// Empty until the relay is known.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub relays: Vec<String>,
    /// The relay can be forgotten, so that the next start looks for it again.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub looked_up: bool,
    /// Of a server: the addresses of this computer that it leads to.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub targets: Vec<String>,
    /// Of a server: those in UDP. A layer without UDP has none.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub udp_targets: Vec<String>,
    /// Of a server: only "listed" means that the keys count. Take everything
    /// else for "anyone".
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub access: String,
    /// How many are listed.
    #[serde(default, skip_serializing_if = "super::is_zero")]
    pub keys: u32,
    /// There is one, which a server needs to start.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub address: bool,
    /// Connections so far.
    #[serde(default, skip_serializing_if = "super::is_zero")]
    pub served: u32,
    /// Of a server: the clients that have connections open now. If it is 0
    /// and `active` is not, it is not known.
    #[serde(default, skip_serializing_if = "super::is_zero")]
    pub clients: u32,
}

/// What this layer has seen of a tunnel, the latest last.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct TailcatLog {
    pub events: Vec<TailcatEvent>,
}

/// The state, problem and path are those of [`TailcatTunnel`].
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct TailcatEvent {
    /// Unix time.
    pub at: i64,
    pub state: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub path: String,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct TailcatForward {
    pub from: String,
    pub to: String,
    /// One of UDP. Whether the server takes it cannot be known.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub udp: bool,
}

/// What is saved. Has no `Debug` on purpose: the address is a secret. The
/// layer never sends it back.
#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct TailcatSettings {
    /// Empty adds a new one.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub id: String,
    pub name: String,
    pub kind: String,
    /// Empty keeps the old one.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub address: String,
    /// Like "8080, 18080:80".
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub forwards: String,
    /// The same in UDP. SOCKS5 always takes UDP too.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub udp_forwards: String,
    /// A port, or 0 for no proxy.
    #[serde(default, skip_serializing_if = "super::is_zero")]
    pub socks: u32,
    /// Of a server, like "22, 8080".
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub ports: String,
    /// The same in UDP. A server needs one of the two.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub udp_ports: String,
    /// "listed" or "anyone". Ask the user about the second one.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub access: String,
    /// Public keys of clients. It must be empty for "anyone".
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub allow: String,
}

/// What a start does now. Show all of it before [`super::Call::TailcatStart`].
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct TailcatPlan {
    pub id: String,
    /// Stands for all of this.
    pub token: String,
    pub name: String,
    pub kind: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub forwards: Vec<TailcatForward>,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub socks: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub relays: Vec<String>,
    /// Is asked for the relay first, or empty.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub site: String,
    /// TLS does not check who the relay is.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub insecure: bool,
    /// The accounts whose kill switch is on, or of which that is not known.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub protected: Vec<String>,
    /// The system's, without its name and password.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub proxy: String,
    /// These four are those of [`TailcatTunnel`].
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub targets: Vec<String>,
    /// Of a server: those in UDP. A layer without UDP has none.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub udp_targets: Vec<String>,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub access: String,
    #[serde(default, skip_serializing_if = "super::is_zero")]
    pub keys: u32,
}

/// Only for the clipboard, and has no `Debug`.
#[derive(Clone, Default, Deserialize, Serialize)]
pub struct TailcatText {
    pub text: String,
}
