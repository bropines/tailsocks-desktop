//! Managing other devices that run TailSocks for Android. Texts in all of
//! these can be from the device, so they are not to be trusted. See
//! `go/internal/protocol/remote.go` for the codes.

use serde::{Deserialize, Serialize};

/// A pairing that the layer has stored. Its token never leaves the layer.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct RemoteDevice {
    /// Its stable node ID.
    pub node: String,
    /// What it called itself when it was paired.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub name: String,
    /// "owner", "guest", or something else that is not known.
    pub class: String,
    /// "tv", "phone", "tablet", or not known.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub kind: String,
    /// Unix time, or 0.
    #[serde(default, skip_serializing_if = "super::is_zero_i64")]
    pub since: i64,
    /// When a guest's pairing ends by this computer's clock, or 0.
    #[serde(default, skip_serializing_if = "super::is_zero_i64")]
    pub until: i64,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct RemoteList {
    pub devices: Vec<RemoteDevice>,
    /// Why some could not be read, or empty.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem: String,
}

/// Why a device did not do it, or could not be asked.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct RemoteRefusal {
    /// A client must accept others than it knows.
    pub code: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub message: String,
    /// In how many seconds it may be tried again, or 0.
    #[serde(default, skip_serializing_if = "super::is_zero_i64")]
    pub after: i64,
    /// The device may have done it. Only the user may ask for it again.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub unknown: bool,
}

/// What a device says to everybody, or `refused`.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct RemoteProbe {
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub name: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub kind: String,
    /// It shows a code now.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub pairing: bool,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub refused: Option<RemoteRefusal>,
}

/// Either `device` or `refused`.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct RemotePair {
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub device: Option<RemoteDevice>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub refused: Option<RemoteRefusal>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub attempts_left: Option<u32>,
}

/// The token is deleted in any case.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct RemoteForget {
    /// Why the device did not confirm it. Then it may still list this computer.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub unconfirmed: Option<RemoteRefusal>,
}

/// Either `status` or `refused`.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct RemoteState {
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub status: Option<RemoteStatus>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub refused: Option<RemoteRefusal>,
}

/// An empty text is not known.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct RemoteStatus {
    /// Of its tailscaled, such as "Running".
    pub state: String,
    /// Of its tailscaled.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub version: String,
    /// Of its TailSocks.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub app_version: String,
    /// The one in use.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub exit_node: Option<RemoteExitNode>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub health: Vec<String>,
    /// What this computer acts as now. A guest that was given all rights for a
    /// while is an owner for `rights_left` seconds.
    pub class: String,
    #[serde(default, skip_serializing_if = "super::is_zero_i64")]
    pub rights_left: i64,
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub rights_full: bool,
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub rights_no_files: bool,
    /// Seconds of the pairing, or -1 until it is removed.
    pub left: i64,
    /// "basic" or "full".
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub level: String,
    /// "open" or "closed".
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub files: String,
    /// Only what the device can do. Nothing else may be shown.
    pub ops: Vec<RemoteOp>,
    /// What this build announced, filtered to known capabilities.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub caps: Vec<String>,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub model: String,
    /// The version of Android.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub android: String,
    /// "proxy", "tun" or "root".
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub mode: String,
    /// Unix time, or 0 for never or not known.
    #[serde(default, skip_serializing_if = "super::is_zero_i64")]
    pub key_expiry: i64,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub advertise: Option<RemoteAdvertise>,
    /// A change by this computer that is not confirmed yet.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub guard: Option<super::RemoteGuard>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub permissions: Vec<RemotePermission>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub asked: Option<RemoteAsked>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub receive: Option<RemoteReceive>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub saved: Vec<RemoteSavedFile>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub folders: Vec<RemoteFolder>,
    #[serde(default, skip_serializing_if = "super::is_zero")]
    pub folder_count: u32,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub fetch: Option<RemoteFetch>,
}

/// One permission of Android's app as the device reports it.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct RemotePermission {
    pub id: String,
    /// "granted", "missing", "unknown" or "na".
    pub state: String,
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub ask: bool,
}

/// A permission request that still waits at the device.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct RemoteAsked {
    pub id: String,
    /// "notified" or "waiting".
    pub result: String,
    #[serde(default, skip_serializing_if = "super::is_zero_i64")]
    pub age: i64,
}

/// Where received Taildrop files go on the device.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct RemoteReceive {
    /// "ready", "needs_access", "unavailable", "inbox" or "unknown".
    pub state: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub folder: String,
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub reset: bool,
    /// Bytes free where received files land, or -1 when unknown.
    pub free: i64,
    #[serde(default, skip_serializing_if = "super::is_zero")]
    pub waiting: u32,
}

/// A received file that moved into the device's receive folder.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct RemoteSavedFile {
    pub name: String,
    pub size: i64,
    #[serde(default, skip_serializing_if = "super::is_zero_i64")]
    pub time: i64,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub folder: String,
}

/// A folder the device shares with the tailnet (Taildrive).
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct RemoteFolder {
    pub name: String,
    pub path: String,
}

/// A file the device is sending to this computer via Taildrop.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct RemoteFetch {
    pub id: String,
    pub name: String,
    pub size: i64,
    /// "sending", "sent", "failed" or "unknown".
    pub state: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub error: String,
    #[serde(default, skip_serializing_if = "super::is_zero_i64")]
    pub age: i64,
}

/// A received Taildrop file waiting inside the device's app.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct RemoteFile {
    pub name: String,
    pub size: i64,
    #[serde(default, skip_serializing_if = "super::is_zero_i64")]
    pub mod_time: i64,
}

/// Either `files` or `refused`.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct RemoteFiles {
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub files: Vec<RemoteFile>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub refused: Option<RemoteRefusal>,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct RemoteStorageRoot {
    /// "primary", "removable" or "volume".
    pub kind: String,
    pub name: String,
    pub path: String,
    pub free: i64,
    pub total: i64,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct RemoteStorageEntry {
    pub name: String,
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub dir: bool,
    pub size: i64,
    #[serde(default, skip_serializing_if = "super::is_zero_i64")]
    pub time: i64,
}

/// Either `roots`/`entries` or `refused`.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct RemoteStorage {
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub path: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub parent: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub roots: Vec<RemoteStorageRoot>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub entries: Vec<RemoteStorageEntry>,
    #[serde(default, skip_serializing_if = "super::is_zero")]
    pub offset: u32,
    #[serde(default, skip_serializing_if = "super::is_zero")]
    pub next_offset: u32,
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub truncated: bool,
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub limited: bool,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub refused: Option<RemoteRefusal>,
}

/// `denied` is a [`RemoteRefusal::code`], or empty if it is possible now.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct RemoteOp {
    pub op: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub denied: String,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct RemoteExitNode {
    pub id: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub name: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub place: String,
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub online: bool,
}

/// What a device offers to the tailnet. Only what was approved can be used.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct RemoteAdvertise {
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub exit_node: bool,
    /// The exit node.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub approved: bool,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub routes: Vec<RemoteRoute>,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct RemoteRoute {
    pub network: String,
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub approved: bool,
}

/// Either `lines` or `refused`.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct RemoteText {
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub lines: Vec<String>,
    /// In how many places of its log the device hid something.
    #[serde(default, skip_serializing_if = "super::is_zero")]
    pub hidden: u32,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub refused: Option<RemoteRefusal>,
}
