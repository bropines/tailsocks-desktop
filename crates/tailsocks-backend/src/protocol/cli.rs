//! The `tailscale` program for an account. See `go/internal/protocol/cli.go`.

use serde::{Deserialize, Serialize};

/// Full paths of the program and of what its `--socket` needs. They are only
/// there without a problem.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct CoreCli {
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub program: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub socket: String,
    /// "windows", "missing", or something that only a newer layer knows.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem: String,
}
