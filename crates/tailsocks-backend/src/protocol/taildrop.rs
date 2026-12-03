//! Sending and receiving files. See `go/internal/protocol/taildrop.go`.

use serde::{Deserialize, Serialize};

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Taildrop {
    /// Where received files go. Empty if it is not known.
    pub folder: String,
    /// It is the account's own one, and not one that the user chose.
    pub own_folder: bool,
    /// Why received files wait.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem: String,
    #[serde(default, skip_serializing_if = "is_zero")]
    pub waiting: u64,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub incoming: Vec<IncomingFile>,
    /// The newest first.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub received: Vec<ReceivedFile>,
    /// The oldest first.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub sends: Vec<Send>,
    /// For `problem`, see `reasons.go`. Others may come.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem_code: String,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct IncomingFile {
    pub name: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub from: String,
    /// -1 if it is not known. After a break it is only the rest.
    pub size: i64,
    pub received: i64,
    /// Bytes per second.
    pub speed: i64,
    /// Nothing arrives.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub stalled: bool,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct ReceivedFile {
    pub id: String,
    /// As it was sent. The saved file may have another name.
    pub name: String,
    /// Empty if it was not received. The user may have moved it.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub path: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub from: String,
    pub size: i64,
    /// Seconds since 1970.
    pub at: i64,
    /// Why it is not marked as a file from another computer.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub note: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub error: String,
    /// For `error`, as in [`Taildrop::problem_code`].
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub reason: String,
}

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq, Deserialize, Serialize)]
#[serde(rename_all = "lowercase")]
pub enum SendState {
    Queued,
    Sending,
    Done,
    Failed,
    Canceled,
    /// One that only a newer layer knows.
    #[default]
    #[serde(other)]
    Unknown,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Send {
    pub id: String,
    pub node: String,
    pub node_name: String,
    pub name: String,
    pub size: i64,
    pub sent: i64,
    /// Bytes per second.
    pub speed: i64,
    pub state: SendState,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub error: String,
    /// While it is sending: the device is still busy with an earlier transfer
    /// of this name, and the layer tries it again by itself.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub busy: bool,
    /// Why it has failed: "busy", "maybe_there", or one that only a newer
    /// layer knows. Then `error` says it.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub reason: String,
    /// When it ended, seconds since 1970. 0 while it goes on, and for entries
    /// that an older layer saved: they have no date.
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub at: i64,
    /// It is failed or canceled, but the device may have the whole file.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub unsure: bool,
}

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq, Deserialize, Serialize)]
#[serde(rename_all = "lowercase")]
pub enum Direction {
    Sent,
    Received,
    /// One that only a newer layer knows.
    #[default]
    #[serde(other)]
    Unknown,
}

/// What is over, also what failed.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct TaildropHistory {
    /// The newest first.
    pub entries: Vec<TaildropEntry>,
    /// How many there can be. Older ones are forgotten.
    pub limit: u64,
    /// Why the layer cannot read it. Then there are no entries.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem: String,
}

/// Its texts may come from other devices.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct TaildropEntry {
    /// That of the [`Send`] or the [`ReceivedFile`], also once that is gone.
    /// An attempt that was tried again has one of its own.
    pub id: String,
    pub direction: Direction,
    pub name: String,
    /// Empty if it is not known.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub device: String,
    /// -1 if it is not known.
    pub size: i64,
    /// As in [`Send`].
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub at: i64,
    /// [`SendState::Unknown`] if nobody knows how it ended.
    pub state: SendState,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub error: String,
    /// As in [`Send`].
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub reason: String,
}

fn is_zero_i64(n: &i64) -> bool {
    *n == 0
}

fn is_zero(n: &u64) -> bool {
    *n == 0
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn a_new_state_can_be_read() {
        assert_eq!(serde_json::from_str::<SendState>("\"paused\"").unwrap(), SendState::Unknown);
        assert_eq!(serde_json::from_str::<SendState>("\"canceled\"").unwrap(), SendState::Canceled);
    }
}
