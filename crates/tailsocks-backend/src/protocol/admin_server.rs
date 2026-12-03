//! What only a Headscale has. See `go/internal/protocol/adminserver.go`.

use serde::{Deserialize, Serialize};

/// The actions.
pub const REGISTER: &str = "device.register";
pub const REFUSE: &str = "device.refuse";
pub const KEY_CREATE: &str = "server_key.create";
pub const KEY_END: &str = "server_key.end";

/// The API keys of a Headscale itself. Each of them can do everything there.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct ServerKeys {
    pub list: super::admin::Listed,
    pub keys: Vec<ServerKey>,
    /// Without it, nobody knows which one is the profile's, and none can be
    /// ended.
    #[serde(default, skip_serializing_if = "super::admin_policy::is_false")]
    pub own_known: bool,
}

/// Never the key itself. A time of 0 is not known.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct ServerKey {
    /// Its ID, which is no secret.
    pub prefix: String,
    #[serde(default, skip_serializing_if = "super::is_zero_i64")]
    pub created: i64,
    #[serde(default, skip_serializing_if = "super::is_zero_i64")]
    pub expires: i64,
    #[serde(default, skip_serializing_if = "super::is_zero_i64")]
    pub last_seen: i64,
    /// The profile uses it.
    #[serde(default, skip_serializing_if = "super::admin_policy::is_false")]
    pub own: bool,
}

/// A device that waits. Nobody may open the link, or keep it after the
/// question. Has no real `Debug` on purpose.
#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Register {
    pub link: String,
    /// The ID of its owner, only for [`REGISTER`].
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub user: String,
}

impl std::fmt::Debug for Register {
    fn fmt(&self, f: &mut std::fmt::Formatter) -> std::fmt::Result {
        f.write_str("Register")
    }
}

/// What the question is about.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Registering {
    /// The one of the profile.
    pub server: String,
    /// The server in the link, if there is a link.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub link: String,
    /// Only the end of the key.
    pub key: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub user: String,
}
