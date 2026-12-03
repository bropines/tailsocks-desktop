//! The DNS, the settings and the webhooks of a tailnet in the admin console.
//! See `go/internal/protocol/admintailnet.go`.

use serde::{Deserialize, Serialize};

use super::admin::Listed;
use super::is_zero_i64;

/// The target of a change that is for the whole tailnet.
pub const TAILNET: &str = "tailnet";

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Dns {
    pub list: Listed,
    pub dns: DnsAll,
}

/// A bool that is missing is not known.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct DnsAll {
    pub servers: Vec<Resolver>,
    pub split: Vec<Split>,
    pub search: Vec<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub magic: Option<bool>,
    /// The devices' own nameservers are not used.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub r#override: Option<bool>,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Split {
    pub domain: String,
    pub servers: Vec<Resolver>,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Resolver {
    pub address: String,
    /// It is also used with an exit node. In a change, a missing one stays.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub exit_node: Option<bool>,
}

/// Only what is known.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Settings {
    pub list: Listed,
    pub settings: Vec<Setting>,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Setting {
    pub name: String,
    pub value: String,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Webhooks {
    pub list: Listed,
    pub webhooks: Vec<Webhook>,
}

/// It has neither the secret nor the whole address.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Webhook {
    pub id: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub host: String,
    /// Empty for plain JSON.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub provider: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub creator: String,
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub created: i64,
    pub events: Vec<String>,
}
