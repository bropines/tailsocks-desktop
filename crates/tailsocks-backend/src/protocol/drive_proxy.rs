//! Taildrive for other programs. See `go/internal/protocol/driveproxy.go`.

use serde::{Deserialize, Serialize};

/// The WebDAV proxy, without its password.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct DriveProxy {
    /// What the user wants, and not what is so.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub on: bool,
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub read_only: bool,
    /// "off", "starting", "open", "failed", or one that only a newer layer
    /// knows. An open one only works while the account is connected.
    pub state: String,
    /// Once it has a port, also while it is off.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub addr: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem: String,
    /// A device may send a program to another address. For this one and the
    /// next one, a missing value means that the protection is on.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub allow_redirects: bool,
    /// Pages from a device get no policy for browsers from the proxy.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub allow_any_pages: bool,
}
