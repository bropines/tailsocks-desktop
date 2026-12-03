use serde::{Deserialize, Serialize};

/// What a node said to a request for a Wake-on-LAN packet. See
/// `go/internal/protocol/wake.go`.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Wake {
    /// `sent`, `not_sent`, `refused`, `unsupported` or `unknown`. Another
    /// word is unknown.
    pub state: String,
    /// The node's interfaces that sent the packet.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub sent_to: Vec<String>,
    /// Those that did not.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub errors: Vec<String>,
    /// A word from the node, or why there was no answer. Not to be trusted.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub detail: String,
}
