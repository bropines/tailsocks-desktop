//! How a new account reaches its control server, from its first start on. See
//! `go/internal/protocol/firstway.go`.

use serde::{Deserialize, Serialize};

/// Exactly one of `byedpi`, `proxy` and `preset`. It is recorded in one step
/// with the account. Has no `Debug` on purpose: it may hold a password.
#[derive(Clone, Default, PartialEq, Serialize)]
#[cfg_attr(test, derive(Deserialize))]
pub struct FirstWay {
    /// The program of the package.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub byedpi: bool,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub proxy: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub password: String,
    /// The ID of a saved proxy.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub preset: String,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct ByeDpiAvailable {
    /// The package has the program.
    pub bundled: bool,
}
