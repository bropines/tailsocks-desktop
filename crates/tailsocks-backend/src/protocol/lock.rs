use serde::{Deserialize, Serialize};

/// Tailnet Lock as tailscaled sees it. Names are not to be trusted, and all
/// keys are public ones.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Lock {
    /// "on", "off", "unavailable", or something else that is not known. "off"
    /// only means that this device checks no signatures. With "unavailable"
    /// the control server does not offer the lock either.
    pub state: String,
    /// This device's own key for signing, also without the lock.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub key: String,
    /// The one of this device that others sign.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub node_key: String,
    /// This and the rest are only there if it is on. This device may connect
    /// to others.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub signed: bool,
    /// This device can sign others.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub trusted: bool,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub keys: Vec<LockKey>,
    /// Those without a signature. Only these can be signed.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub waiting: Vec<LockDevice>,
    /// Those with a signature that is not accepted.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub refused: Vec<LockDevice>,
    /// How many devices are left out of the two lists.
    #[serde(default, skip_serializing_if = "super::is_zero")]
    pub more: u32,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct LockKey {
    pub key: String,
    pub votes: u32,
    /// Of this device.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub own: bool,
    /// It belongs to an auth key, not to a device.
    #[serde(default, rename = "auth_key", skip_serializing_if = "std::ops::Not::not")]
    pub auth: bool,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct LockDevice {
    pub id: String,
    pub name: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub ips: Vec<String>,
    pub key: String,
}
