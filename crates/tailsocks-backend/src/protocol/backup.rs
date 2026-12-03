//! Encrypted backups of the settings. See `go/internal/protocol/backup.go`.

use serde::{Deserialize, Serialize};
use serde_json::{Map, Value};

/// The longest file, in bytes.
pub const MAX_BACKUP: u64 = 512 << 10;

pub const BACKUP_NEEDS_PASSWORD: &str = "needs_password";
pub const BACKUP_NEEDS_RUNNING: &str = "needs_running";

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct BackupFile {
    /// As base64.
    pub data: String,
    pub hash: String,
    /// The names of accounts that had to run for four of their settings.
    pub unknown: Vec<String>,
    /// All saved proxies are in it, also if there are none. An older layer
    /// leaves them out.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub has_proxy_presets: bool,
}

/// Has no password. All texts in it come from the file.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct BackupContents {
    pub hash: String,
    pub app_version: String,
    pub app: Map<String, Value>,
    pub accounts: Vec<BackupAccount>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub proxy_presets: Vec<BackupPreset>,
    /// Empty without saved proxies, and if they cannot be imported now.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub proxy_presets_plan: String,
    /// Why they cannot be.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub proxy_presets_problem: String,
}

/// A saved proxy of the file, and what its import would do.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct BackupPreset {
    pub name: String,
    /// Without its user name and password.
    pub proxy: String,
    /// It has a user name or a password.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub login: bool,
    /// "add", "replace", "same", "several", or one that only a newer layer
    /// knows. It is empty if that is not known.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub action: String,
    /// The name of one that is here with the same address. Only with "same" it
    /// has the same login too.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub here: String,
    /// The address of the one that would be replaced.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub now: String,
}

/// All of it was done in one step, and no account has changed.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct BackupPresetsImported {
    pub added: usize,
    pub replaced: usize,
    /// What did not work after that.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub warning: String,
}

/// Has no `Debug` on purpose, like [`BackupRestore`].
#[derive(Clone, Serialize)]
#[cfg_attr(test, derive(Deserialize))]
pub struct BackupPresets {
    pub data: String,
    pub password: String,
    pub hash: String,
    pub plan: String,
    /// The places in the file of those with "replace" that the user wants.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub replace: Vec<usize>,
}

/// An account of the file, and what its restore into `target` would do.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct BackupAccount {
    pub name: String,
    /// Only a new account gets it.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub control_url: String,
    /// Empty for a new account.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub target: String,
    /// Why it cannot be restored there now. Then there is no plan.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub plan: String,
    pub changes: Vec<BackupChange>,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct BackupChange {
    /// That of the export without secrets, or "proxy_password".
    pub key: String,
    /// Of a new account its default. `None` is not known.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub now: Option<Value>,
    pub new: Value,
    /// It needs its own yes, also if it just cannot be compared.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub weaker: bool,
    /// Why it stays as it is, or a code that only a newer layer knows.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub blocked: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub reason: String,
    /// There is another user name or password.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub login: bool,
    /// The proxies are closed to the local network too.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub closes_lan: bool,
}

/// Everything is saved, and nothing was started.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct BackupRestored {
    pub id: String,
    /// What did not work after that.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub warning: String,
}

/// Has no `Debug` on purpose: it holds the password. It must agree with what
/// was shown: each weaker change is in `allow` or in `keep`.
#[derive(Clone, Serialize)]
#[cfg_attr(test, derive(Deserialize))]
pub struct BackupRestore {
    pub data: String,
    pub password: String,
    pub hash: String,
    /// Its place in the file.
    pub account: usize,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub target: String,
    pub plan: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub allow: Vec<String>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub keep: Vec<String>,
}
