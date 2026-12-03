//! What an account makes reachable. See `go/internal/protocol/serve.go`.

use serde::{Deserialize, Serialize};

/// A part that is `None` is not known, and never "nothing".
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Exposure {
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub serve: Option<Serve>,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub serve_problem: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub node: Option<ExposedNode>,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub node_problem: String,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct ExposedNode {
    pub shields_up: bool,
    /// The subnets that it offers.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub routes: Vec<String>,
    /// Those of them that nobody can use yet.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub routes_waiting: Vec<String>,
    pub exit_node: bool,
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub exit_node_waiting: bool,
    pub ssh: bool,
    /// The network allows sending files.
    pub taildrop: bool,
    /// "web_client", "app_connector", "peer_relay", "services", or something
    /// new, which must be shown too.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub more: Vec<String>,
}

/// Addresses and targets may come from any program: they are only texts.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Serve {
    /// The device's full name. Without one nothing can be shared.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub host: String,
    pub https: bool,
    pub entries: Vec<ServeEntry>,
    pub funnel: ServeFunnel,
    /// Why nothing can be changed, or empty.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub fixed: String,
    /// Only the layer still knows these. They come back only with "resume".
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub paused: Vec<PausedServe>,
    /// Why it is not known what is paused, or empty.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub paused_problem: String,
    /// `None` from a layer that takes no notice of `service` in a change.
    /// Never send it one.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub services: Option<HostedServices>,
    /// Without it, never send `ports` or `also`: an old layer would do only a
    /// part of the change.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub several_ports: bool,
}

/// The Tailscale Services of this device.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct HostedServices {
    /// Why nothing can be added: "server", "untagged", or something new.
    /// Empty if it can.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub blocked: String,
    pub list: Vec<HostedService>,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct HostedService {
    /// Such as "svc:web". Any program may have written it.
    pub name: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub host: String,
    /// Something is set up for it.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub configured: bool,
    /// The device offers to host it.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub advertised: bool,
    /// The network has this device as a host. If not, it may also not have
    /// the Service. `None` is not known.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub approved: Option<bool>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub ips: Vec<String>,
}

/// `entry` says what it would be now, without Funnel.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct PausedServe {
    pub id: String,
    pub entry: ServeEntry,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct ServeEntry {
    pub address: String,
    /// "https", "http", "tcp", "tls", or something else that is not known.
    pub listen: String,
    /// "proxy", "forward", "text", "file", "redirect", "nothing", "tun", or
    /// something else that is not known.
    pub kind: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub target: String,
    /// These three name it in a [`ServeChange`].
    pub port: u16,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub host: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub path: String,
    /// Funnel is on for its port.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub internet: bool,
    /// Nothing answers there now.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub unused: bool,
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub other_name: bool,
    /// It leads to a proxy of ours, whatever the settings of the proxies say.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub own_proxy: bool,
    /// Why it cannot be changed here: "foreground", "service", or something
    /// else that is not known. Empty if it can. With `service`, "service" can
    /// be changed too.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub fixed: String,
    /// The version of the PROXY protocol, or 0.
    #[serde(default, skip_serializing_if = "is_zero")]
    pub proxy_protocol: u16,
    /// `target` is not exactly what is shared.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub short: bool,
    /// The name whose certificate it uses, if the network offers one.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub cert: String,
    /// Names it too, if it is of a Service.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub service: String,
    /// Those of one list with the same number, other than 0, differ only in
    /// their port. The next answer can have other numbers.
    #[serde(default, skip_serializing_if = "is_zero")]
    pub group: u32,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct ServeFunnel {
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub ports: Vec<u16>,
    /// Why Funnel is not possible, or empty. A new reason counts too.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub blocked: String,
}

/// All other entries stay as they are.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct ServeChange {
    pub id: String,
    /// "add", "change", "remove", "remove_all", "funnel_on", "funnel_off",
    /// "pause", "resume", "forget", which deletes what is paused, or for all
    /// of `service` "service_on", "service_off" or "service_remove".
    pub action: String,
    #[serde(default, skip_serializing_if = "is_zero")]
    pub port: u16,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub host: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub path: String,
    /// "https", "http", "tcp" or "tls".
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub listen: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub target: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub text: String,
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub funnel: bool,
    /// Where browsers are sent instead. "301:" or so may be before it.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub redirect: String,
    /// 1 or 2, only for "tcp" and "tls".
    #[serde(default, skip_serializing_if = "is_zero")]
    pub proxy_protocol: u16,
    /// What a "change" replaces. Without `target`, `text` and `redirect` it
    /// keeps what that leads to.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub from: Option<ServeRef>,
    /// What to resume or forget.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub paused: String,
    /// Empty for the device's own name. See [`Serve::services`].
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub service: String,
    /// More ports than `port`, for "add" and "change".
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub ports: Vec<u16>,
    /// More entries that the change is about, not for "add". For Funnel they
    /// only have a port, and paused ones only `paused`. It is all or nothing.
    /// See [`Serve::several_ports`].
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub also: Vec<ServeRef>,
}

/// Names an entry, or with `paused` alone one that is paused.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct ServeRef {
    #[serde(default, skip_serializing_if = "is_zero")]
    pub port: u16,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub host: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub path: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub paused: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub service: String,
}

fn is_zero<T: Default + PartialEq>(n: &T) -> bool {
    *n == T::default()
}

/// What a change would do.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct ServePlan {
    pub etag: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub opens: Vec<ServeEntry>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub closes: Vec<ServeEntry>,
    /// What the user has to agree to: "internet", "tailnet", "elsewhere",
    /// "proxy", "certificate", "replaces", "service", "service_certificate".
    /// With one that the app does not know it must not apply the plan.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub risks: Vec<String>,
    /// Only with the risk "proxy".
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub proxy: String,
    /// The Services that the device begins to offer to host.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub advertises: Vec<String>,
    /// Those that it no longer offers.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub withdraws: Vec<String>,
}
