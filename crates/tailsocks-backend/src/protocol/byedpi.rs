//! An account's ByeDPI. See `go/internal/protocol/byedpi.go`.

use serde::{Deserialize, Serialize};

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct ByeDpi {
    /// "stopped", "running", "waiting" for its next start, "failed", or
    /// "unknown". Any other value must be taken for "unknown".
    pub state: String,
    /// Why it does not run, or may not run.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem: String,
    /// A code for [`Self::problem`], or empty.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem_code: String,
    /// Where it listens or will listen. Empty if it is off.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub addr: String,
    /// It runs with the built-in profile.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub built_in: bool,
    /// The user's flags that are not in effect.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub ignored: Vec<String>,
    /// The package has the program.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub bundled: bool,
}
