//! The admin console. See `go/internal/protocol/admin.go`, also for the codes
//! that are only texts here: there may be new ones.

use serde::{Deserialize, Serialize};

use super::is_zero_i64;

fn is_false(b: &bool) -> bool {
    !b
}

fn is_zero(n: &u32) -> bool {
    *n == 0
}

pub const TOKEN: &str = "tailscale_token";
pub const OAUTH: &str = "tailscale_oauth";
pub const HEADSCALE: &str = "headscale";

/// A `via` that is no account: the profile's own SOCKS5 proxy.
pub const VIA_SOCKS: &str = "socks5";

/// Makes a profile, or replaces the one with this ID. Without `writable` the
/// layer sends no change.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct ProfileParams {
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub profile: String,
    pub name: String,
    pub kind: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub url: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub tailnet: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub client_id: String,
    #[serde(default, skip_serializing_if = "is_false")]
    pub writable: bool,
    /// The account whose proxy is used, or [`VIA_SOCKS`]. Empty is a direct
    /// connection.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub via: String,
    /// host:port, and the name for it. Both are only for [`VIA_SOCKS`].
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub socks_address: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub socks_user: String,
    /// Keep the token and the proxy password in the system's password store.
    /// Missing changes nothing; false deletes what the store holds.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub keep_secret: Option<bool>,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Profiles {
    pub profiles: Vec<Profile>,
    /// Secrets stay when the layer ends.
    #[serde(default, skip_serializing_if = "is_false")]
    pub lasting: bool,
    /// A warning, only in the answer to a removal or a change of the setting:
    /// a stored secret could not be deleted, and what to delete by hand.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub left: String,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Profile {
    pub id: String,
    pub name: String,
    pub kind: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub url: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub tailnet: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub client_id: String,
    #[serde(default, skip_serializing_if = "is_false")]
    pub writable: bool,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub via: String,
    /// The layer has its token or key.
    #[serde(default, skip_serializing_if = "is_false")]
    pub secret: bool,
    /// Its own, or of a direct connection. It has no name or password.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub proxy: String,
    /// Why no request can be sent.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem: String,
    /// No request is sent before the answer, see [`super::Call::AdminAllow`].
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub ask: Option<Ask>,
    /// Missing if the checks in the background are off.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub checks: Option<super::admin_checks::Checks>,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub socks_address: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub socks_user: String,
    /// The layer has the password for this name.
    #[serde(default, skip_serializing_if = "is_false")]
    pub socks_password: bool,
    /// The secrets are also in the system's password store.
    #[serde(default, skip_serializing_if = "is_false")]
    pub keep_secret: bool,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Ask {
    pub key: String,
    /// Accounts whose kill switch may protect an exit node. The requests would
    /// go through none of them.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub guards: Vec<Guard>,
    /// The secret would cross the internet without encryption.
    #[serde(default, skip_serializing_if = "is_false")]
    pub plain: bool,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Guard {
    pub id: String,
    pub name: String,
}

/// About a list. All texts in a list come from the server and are only shown.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Listed {
    pub at: i64,
    /// Entries that could not be understood.
    #[serde(default, skip_serializing_if = "is_zero")]
    pub unread: u32,
    /// Entries that are too many.
    #[serde(default, skip_serializing_if = "is_zero")]
    pub cut: u32,
    /// The version of a Headscale.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub server: String,
    /// The changes that the server knows.
    pub actions: Vec<String>,
    /// A new key without tags needs a user.
    #[serde(default, skip_serializing_if = "is_false")]
    pub key_owner: bool,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Devices {
    pub list: Listed,
    pub devices: Vec<Device>,
}

/// `None` and 0 are not known.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Device {
    pub id: String,
    pub name: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub hostname: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub ips: Vec<String>,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub user: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub os: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub version: String,
    #[serde(default, skip_serializing_if = "is_false")]
    pub update: bool,
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub created: i64,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub online: Option<bool>,
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub last_seen: i64,
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub key_expiry: i64,
    #[serde(default, skip_serializing_if = "is_false")]
    pub never_expires: bool,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub authorized: Option<bool>,
    /// It belongs to another tailnet.
    #[serde(default, skip_serializing_if = "is_false")]
    pub external: bool,
    #[serde(default, skip_serializing_if = "is_false")]
    pub ephemeral: bool,
    /// Several computers use its key.
    #[serde(default, skip_serializing_if = "is_false")]
    pub copied: bool,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub lock_error: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub tags: Vec<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub advertised: Option<Vec<String>>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub enabled: Option<Vec<String>>,
    /// The account that is this device.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub own: String,
    /// The account that has selected it as its exit node.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub exit: String,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Users {
    pub list: Listed,
    pub users: Vec<User>,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct User {
    pub id: String,
    pub login: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub name: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub role: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub status: String,
    #[serde(default, rename = "type", skip_serializing_if = "String::is_empty")]
    pub kind: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub devices: Option<i64>,
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub last_seen: i64,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub online: Option<bool>,
    /// The credential acts as this user, or an account is logged in as it.
    #[serde(default, skip_serializing_if = "is_false")]
    pub own: bool,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Keys {
    pub list: Listed,
    pub keys: Vec<Key>,
}

/// It never has the key itself.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Key {
    pub id: String,
    #[serde(default, rename = "type", skip_serializing_if = "String::is_empty")]
    pub kind: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub description: String,
    /// An ID or a name.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub user: String,
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub created: i64,
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub expires: i64,
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub revoked: i64,
    #[serde(default, skip_serializing_if = "is_false")]
    pub invalid: bool,
    #[serde(default, skip_serializing_if = "is_false")]
    pub reusable: bool,
    #[serde(default, skip_serializing_if = "is_false")]
    pub ephemeral: bool,
    #[serde(default, skip_serializing_if = "is_false")]
    pub preauthorized: bool,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub tags: Vec<String>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub scopes: Vec<String>,
    /// The profile itself uses it.
    #[serde(default, skip_serializing_if = "is_false")]
    pub own: bool,
}

/// A change to ask the user about. The actions and what each one needs are in
/// Go.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Change {
    pub profile: String,
    pub action: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub targets: Vec<String>,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub value: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub values: Vec<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub key: Option<NewKey>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub resolvers: Vec<super::admin_tailnet::Resolver>,
    /// Of a new webhook.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub provider: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub service: Option<super::admin_pages::ServiceParams>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub posture: Option<super::admin_access::PostureParams>,
    /// Of `posture`. Nobody may keep it after the question.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub secret: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub client: Option<super::admin_scopes::NewClient>,
    /// Only for "service.…": the device of this account must be in the
    /// profile's tailnet, and only that device can be approved.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub account: String,
    /// Nobody may keep it after the question either.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub register: Option<super::admin_server::Register>,
    /// How long a new key of a Headscale itself is valid.
    #[serde(default, skip_serializing_if = "is_zero")]
    pub days: u32,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct NewKey {
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub description: String,
    pub days: u32,
    #[serde(default, skip_serializing_if = "is_false")]
    pub reusable: bool,
    #[serde(default, skip_serializing_if = "is_false")]
    pub ephemeral: bool,
    #[serde(default, skip_serializing_if = "is_false")]
    pub preauthorized: bool,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub tags: Vec<String>,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub user: String,
}

/// What would change. Ask the user about exactly this.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Preview {
    /// Empty if nothing would change.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub plan: String,
    pub action: String,
    pub targets: Vec<Planned>,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Planned {
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub id: String,
    pub name: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub before: Vec<String>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub after: Vec<String>,
    /// Why it is left alone.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub skip: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub warnings: Vec<Warning>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub register: Option<super::admin_server::Registering>,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Warning {
    pub code: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub account: String,
    #[serde(default, skip_serializing_if = "is_zero")]
    pub count: u32,
}

/// Has no `Debug` on purpose: it may have a new key.
#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct Applied {
    pub results: Vec<Outcome>,
    /// How many targets wait for another [`super::Call::AdminApply`].
    #[serde(default, skip_serializing_if = "is_zero")]
    pub left: u32,
    /// The new key. No other answer has it.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub secret: String,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Outcome {
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub id: String,
    pub name: String,
    /// "done", "failed", "not_sent" or "unknown", and so is every other one.
    pub result: String,
    /// The server also shows the new state.
    #[serde(default, skip_serializing_if = "is_false")]
    pub checked: bool,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub code: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub error: String,
    /// One that was let in, as the server says.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub device: String,
}

/// The newest change comes first.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Journal {
    pub entries: Vec<Entry>,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem: String,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Entry {
    pub at: i64,
    /// The name of the profile.
    pub profile: String,
    pub action: String,
    pub target: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub id: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub before: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub after: String,
    /// See [`Outcome::result`].
    pub result: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub error: String,
    /// The server's ID for the request.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub request: String,
}

/// All empty if it is not known.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Version {
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub version: String,
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub at: i64,
    /// The name of the profile.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub profile: String,
}
