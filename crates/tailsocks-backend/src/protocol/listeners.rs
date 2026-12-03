//! The TCP ports that an account could pass on to its tailnet. See
//! `go/internal/protocol/listeners.go`.

use std::ops::Not;

use serde::{Deserialize, Serialize};

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Listeners {
    /// Sorted by their number. UDP is not looked for.
    pub ports: Vec<ListenerPort>,
    /// Those of other users may be missing.
    #[serde(default, skip_serializing_if = "Not::not")]
    pub incomplete: bool,
    /// So many more are left out.
    #[serde(default, skip_serializing_if = "super::is_zero")]
    pub more: u32,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct ListenerPort {
    pub port: u16,
    /// Empty is not known.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub process: String,
    /// "open" and "closed" are what the settings say. Anything else is not
    /// known.
    pub state: String,
    /// It belongs to TailSocks.
    #[serde(default, skip_serializing_if = "Not::not")]
    pub own: bool,
}
