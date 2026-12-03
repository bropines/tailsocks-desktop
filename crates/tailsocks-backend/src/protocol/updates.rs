//! Asking GitHub for a newer version. See `go/internal/protocol/updates.go`.

use serde::{Deserialize, Serialize};

/// How the user wants a check to reach GitHub. A route that cannot be used is
/// an error of the layer, never a direct question instead.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct UpdateRoute {
    /// "auto" (or empty), "system", "account", "direct" or "custom".
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub mode: String,
    /// The ID of the account, with "account".
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub account: String,
    /// With "custom": http, https, socks5 or socks5h.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub address: String,
}

/// How the next check would reach GitHub.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct UpdateProxy {
    /// Without its name and password. Empty is no proxy.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub proxy: String,
    /// Where it came from: "env", "system", "account", "custom" or "direct".
    /// Others may come.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub source: String,
    /// Why a check would ask nobody.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub error: String,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct UpdateCheck {
    /// "available", "current", "none", "limited", "refused", "broken",
    /// "failed", or something else that is not known. See `Update*` in Go.
    pub result: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub release: Option<Release>,
    /// Of HTTP, or 0.
    #[serde(default, skip_serializing_if = "super::is_zero")]
    pub status: u32,
    /// Seconds since 1970, or 0 if it is not known.
    #[serde(default, skip_serializing_if = "super::is_zero_i64")]
    pub retry_at: i64,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub error: String,
    /// The one that was used, as in [`UpdateProxy::proxy`].
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub proxy: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub source: String,
}

/// Its texts are from GitHub and not to be trusted.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Release {
    pub tag: String,
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub beta: bool,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub title: String,
    /// Markdown, to be shown as plain text.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub notes: String,
    /// The release on github.com. The layer makes it from the tag.
    pub page: String,
}
