//! How fast the traffic is, and what happened to the connection. See
//! `go/internal/protocol/speed.go`, also for what the counters count.

use serde::{Deserialize, Serialize};

use super::is_zero_i64;

/// All counters, read once. Only the difference of two of them says something,
/// and only if they have the same `clock` and `run`. With a `problem` nothing
/// else is there.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct SpeedReading {
    /// "not_connected", "unavailable", "changed", "clock", or another one.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem: String,
    /// The clock of `at`, which is another one in each layer.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub clock: String,
    /// The process of tailscaled.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub run: String,
    /// The middle of the reading in microseconds. It never goes back. The
    /// counters were read at most `within` microseconds before or after it.
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub at: i64,
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub within: i64,
    /// The same moment as a Unix time in microseconds, which can jump.
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub unix: i64,
    /// It changes when the layer notices sleep of the computer, or a change of
    /// its clock.
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub sleeps: i64,
    #[serde(default, skip_serializing_if = "none")]
    pub rx: SpeedBytes,
    #[serde(default, skip_serializing_if = "none")]
    pub tx: SpeedBytes,
}

impl SpeedReading {
    /// There is nothing in it.
    pub(super) fn is_none(&self) -> bool {
        *self == SpeedReading::default()
    }
}

/// Bytes since tailscaled was started, by the way of the packets.
#[derive(Clone, Copy, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct SpeedBytes {
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub direct: i64,
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub relay: i64,
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub peer_relay: i64,
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub other: i64,
}

fn none(bytes: &SpeedBytes) -> bool {
    *bytes == SpeedBytes::default()
}

/// Nobody knows what was before the first event.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct History {
    /// A Unix time in milliseconds, like those of the events.
    pub now: i64,
    /// The oldest one is first.
    pub events: Vec<HistoryEvent>,
}

/// What is so from `at` until the next event.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct HistoryEvent {
    pub at: i64,
    /// See `History*` in Go. Others may come.
    pub kind: String,
    /// It may have been so before, when nobody watched.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub seen: bool,
    /// The stable ID of the selected exit node, only while connected.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub exit_node: String,
}
