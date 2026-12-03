//! What waits for a person, the logs of a tailnet and its services in the admin
//! console. See `go/internal/protocol/adminpages.go`, also for the codes.

use serde::{Deserialize, Serialize};

use super::admin::Listed;
use super::is_zero_i64;

fn is_zero(n: &u32) -> bool {
    *n == 0
}

fn is_zero_u64(n: &u64) -> bool {
    *n == 0
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Attention {
    pub parts: Vec<Part>,
    /// The most urgent one first.
    pub items: Vec<Item>,
    /// Items that are too many.
    #[serde(default, skip_serializing_if = "is_zero")]
    pub cut: u32,
}

/// One of the lists. No items only mean that nothing waits if `unknown` is
/// empty.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Part {
    pub name: String,
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub at: i64,
    /// When it becomes too old.
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub until: i64,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub unknown: Vec<String>,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub code: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub error: String,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Item {
    pub kind: String,
    pub part: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub id: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub name: String,
    /// When something ends or has ended.
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub at: i64,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub routes: Vec<String>,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct LogParams {
    pub profile: String,
    pub from: i64,
    /// 0 is now.
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub until: i64,
    /// This and the next ones are only for the audit log.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub actor: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub target: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub event: String,
}

/// The part of a log that was read. If `from` is later than the one that was
/// asked for, the next call can go on with it as its `until`.
#[derive(Clone, Copy, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Logged {
    pub from: i64,
    pub until: i64,
    #[serde(default, skip_serializing_if = "is_zero")]
    pub unread: u32,
    /// Entries that are too many, the oldest ones.
    #[serde(default, skip_serializing_if = "is_zero")]
    pub cut: u32,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct AuditLog {
    pub log: Logged,
    pub entries: Vec<Event>,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Event {
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub at: i64,
    /// The same time, in this computer's time zone.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub local: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub origin: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub actor: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub actor_type: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub action: String,
    /// Of the target.
    #[serde(default, rename = "type", skip_serializing_if = "String::is_empty")]
    pub kind: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub target: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub property: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub details: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub error: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub changes: Vec<EventChange>,
    /// Changes that are too many.
    #[serde(default, skip_serializing_if = "is_zero")]
    pub cut: u32,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct EventChange {
    /// Empty for the whole value.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub path: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub before: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub after: String,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct FlowLog {
    pub log: Logged,
    pub flows: Vec<Flow>,
    /// Whether Tailscale collects flows now, if it is known. Unless it does, no
    /// flows do not mean that there was no traffic.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub collecting: Option<bool>,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Flow {
    pub at: i64,
    pub local: String,
    pub device: String,
    pub kind: String,
    /// The number of the IP protocol.
    #[serde(default, skip_serializing_if = "is_zero")]
    pub proto: u32,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub src: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub dst: String,
    /// Bytes.
    #[serde(default, skip_serializing_if = "is_zero_u64")]
    pub sent: u64,
    #[serde(default, skip_serializing_if = "is_zero_u64")]
    pub got: u64,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Services {
    pub list: Listed,
    pub services: Vec<Service>,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Service {
    pub name: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub display: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub comment: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub ips: Vec<String>,
    pub ports: Vec<String>,
    pub tags: Vec<String>,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct ServiceParams {
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub display: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub comment: String,
    pub ports: Vec<String>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub tags: Vec<String>,
    /// Only of a new one.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub ip: String,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct ServiceHosts {
    pub at: i64,
    #[serde(default, skip_serializing_if = "is_zero")]
    pub unread: u32,
    pub hosts: Vec<ServiceHost>,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct ServiceHost {
    pub id: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub name: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub approval: String,
    /// Missing if it is not known.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub approved: Option<bool>,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub configured: String,
}
