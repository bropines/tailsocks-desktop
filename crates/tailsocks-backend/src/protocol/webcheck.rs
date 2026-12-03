use serde::{Deserialize, Serialize};

/// What happened when the layer opened a device's page through the proxy. It
/// may have text from the device, which is not to be trusted.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct WebCheck {
    pub url: String,
    /// "answered", "refused", "timeout", "not_http", "failed", "no_proxy", or
    /// something else that is not known. See `Web*` in Go.
    pub result: String,
    /// Of HTTP, or 0 if there was no answer.
    #[serde(default, skip_serializing_if = "super::is_zero")]
    pub status: u32,
    /// It was not followed.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub redirect: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub error: String,
}
