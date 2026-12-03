//! What the TUN service says. See `go/internal/protocol/tun.go`.

use serde::{Deserialize, Serialize};

/// The capability of a layer that may talk to the service, see
/// [`crate::Backend::can`]. Nothing about TUN is shown without it. TUN is an
/// experimental feature now; the name stays from the time of the preview.
pub const TUN_PREVIEW: &str = "tun_preview";

/// It is already old when it arrives.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Tun {
    /// "answers" with `status`, "absent", or anything else, which is
    /// "unknown". A block of an absent service may still be there.
    pub service: String,
    /// Why there is no `status`.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem: String,
    /// The user whom the service sees, or empty if that is not known.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub you: String,
    /// "none", "you", "other", or anything else, which is "unknown".
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub owner: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub status: Option<TunStatus>,
    /// Only without an answer of the service: whether it is installed all
    /// the same, such as one that is stopped. `None` is not known, also from
    /// an older layer.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub installed: Option<bool>,
    /// For an administrator. They are only shown, and nothing runs them.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub commands: Vec<TunCommand>,
}

/// The service's own status, see `Status` in `go/internal/tunservice`.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct TunStatus {
    /// "stopped", "starting", "running", "waiting", "failed", "conflict", or
    /// something else that is shown as it is. "running" is only the process.
    pub state: String,
    /// What the owner wants.
    pub enabled: bool,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub owner: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub owner_note: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub warning: String,
    /// "exit_node_lost" if an exit node must be selected again. Others are
    /// ignored, and the words are still there.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub warning_code: String,
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub ssh: bool,
    pub kill_switch: bool,
    /// "block", "direct", or something else that is shown as it is.
    pub on_failure: String,
    /// "on", "off", or anything else, which is not known.
    pub block: String,
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub block_lan: bool,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub block_note: String,
    /// "other_program" if one has ended the block. Others are ignored.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub block_code: String,
    /// Codes. Without any it is not known that there are no limits.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub limits: Vec<String>,
    /// tailscaled's own connections that belong in the tunnel may go out
    /// directly until the system has their route. `None` where there is no
    /// such choice.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub before_routes: Option<bool>,
    /// As a last resort the current network's DNS is asked for the control
    /// server, and learns its name. `None` where there is no such choice.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub control_lookup: Option<bool>,
    /// When that was tried last, and how it ended, in the service's words.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub lookup_note: String,
    /// It is not tried again before this time.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub lookup_after: String,
    /// TUN via hev, only from a service that has it.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub hev: Option<TunHev>,
}

/// TUN via hev: hev-socks5-tunnel sends the whole computer into one proxy
/// account's SOCKS5 port. See `TUNHev` in `go/internal/protocol/tun.go`.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct TunHev {
    /// What the owner wants. While it is true and `state` is not "running",
    /// the guard lets nothing out.
    pub enabled: bool,
    /// The account's ID.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub account: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub name: String,
    #[serde(default)]
    pub port: u16,
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub lan: bool,
    /// The states of [`TunStatus::state`].
    pub state: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub warning: String,
    /// "on", "off", or anything else, which is not known.
    pub guard: String,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct TunCommand {
    pub name: String,
    /// One after the other.
    pub lines: Vec<String>,
}
