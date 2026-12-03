use serde::{Deserialize, Serialize};

/// Whose an address is. Names are from the tailnet and not to be trusted. The
/// last entry of a list that is too long says how many are missing.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct WhoIs {
    /// The rest is only there if it was found.
    pub found: bool,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub node: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub name: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub ips: Vec<String>,
    /// Empty for a device with tags.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub user: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub tags: Vec<String>,
    /// The names of what the tailnet's rules let the device do here.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub grants: Vec<String>,
}

/// A TCP port of a device that may have a web page, as the device says.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Service {
    pub port: u16,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub name: String,
}
