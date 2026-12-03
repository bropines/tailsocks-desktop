//! What an OAuth client may do. See `go/internal/protocol/adminscopes.go`, also
//! for the codes: there may be new ones.

use serde::{Deserialize, Serialize};

/// The same as `AdminScopes` in Go, and whether one can only be read.
pub const SCOPES: [(&str, bool); 19] = [
    ("devices:core", false),
    ("devices:routes", false),
    ("devices:posture_attributes", false),
    ("device_invites", false),
    ("auth_keys", false),
    ("oauth_keys", false),
    ("api_access_tokens", false),
    ("federated_keys", false),
    ("dns", false),
    ("policy_file", false),
    ("users", false),
    ("webhooks", false),
    ("logs:configuration", true),
    ("logs:network", false),
    ("log_streaming", false),
    ("feature_settings", false),
    ("networking_settings", false),
    ("account_settings", false),
    ("services", false),
];

/// All of them together.
pub const ALL: &str = "all";
/// At the end of a scope that can change nothing.
pub const READ: &str = ":read";

/// Makes an OAuth client. [`super::admin::Planned::after`] has everything that
/// will be sent: first each scope, and then each tag.
pub const CREATE: &str = "client.create";

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct NewClient {
    pub description: String,
    pub scopes: Vec<String>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub tags: Vec<String>,
}

/// The server decides about each request, whatever this says. With `why` the
/// rights are not known, and that does not mean that there are none.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Rights {
    pub at: i64,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub why: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub areas: Vec<Right>,
    /// Scopes that the layer does not know.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub other: Vec<String>,
    /// New auth keys of the client need some of them.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub tags: Vec<String>,
}

/// An `access` that is not known here must be taken for "unknown".
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Right {
    pub scope: String,
    pub access: String,
}
