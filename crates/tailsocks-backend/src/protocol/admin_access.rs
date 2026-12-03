//! Invitations, shared devices and device posture in the admin console. See
//! `go/internal/protocol/adminaccess.go`, also for the codes.

use serde::{Deserialize, Serialize};

use super::admin::Listed;
use super::is_zero_i64;

/// Values of `share.create`.
pub const ALLOW_MANY: &str = "multi_use";
pub const ALLOW_EXIT: &str = "exit_node";

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Invites {
    pub list: Listed,
    pub invites: Vec<Invite>,
}

/// It never has the link.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Invite {
    pub id: String,
    /// Empty if there is only a link.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub email: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub role: String,
    /// The last email.
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub sent: i64,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Shares {
    pub at: i64,
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub unread: i64,
    pub shares: Vec<Share>,
}

/// An invitation to one device. It never has the link. A bool that is missing
/// is not known.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Share {
    pub id: String,
    /// Empty if there is only a link.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub email: String,
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub created: i64,
    /// The last email.
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub sent: i64,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub accepted: Option<bool>,
    /// Who has accepted it.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub by: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub multi: Option<bool>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub exit: Option<bool>,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Posture {
    pub list: Listed,
    pub integrations: Vec<Integration>,
}

/// It never has the secret.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Integration {
    pub id: String,
    #[serde(flatten)]
    pub params: PostureParams,
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub updated: i64,
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub synced: i64,
    /// Of the last time.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub error: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub hosts: Option<i64>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub matched: Option<i64>,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct PostureParams {
    /// Only of a new one.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub provider: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub cloud: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub client: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub tenant: String,
}
