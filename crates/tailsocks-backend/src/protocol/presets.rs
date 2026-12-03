//! Saved proxies for control servers. See `go/internal/protocol/presets.go`.

use serde::{Deserialize, Serialize};

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct ProxyPresets {
    pub presets: Vec<ProxyPreset>,
    /// Why some could not be read. The others can be used.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem: String,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct ProxyPreset {
    pub id: String,
    pub name: String,
    /// An address without its password.
    pub proxy: String,
    /// There is a password. It never leaves the layer.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub password: bool,
}
