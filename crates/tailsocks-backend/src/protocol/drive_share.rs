//! The folders of this computer that others can use. See
//! `go/internal/protocol/driveshare.go`.

use serde::{Deserialize, Serialize};

/// What the layer does now.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Sharing {
    /// What the user wants.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub on: bool,
    /// How many folders others can use now.
    #[serde(default, skip_serializing_if = "is_zero")]
    pub served: u64,
    /// Why there are none although it is on, or what else is wrong, as in
    /// [`DriveShares::problem`].
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem: String,
    /// The same in words.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub reason: String,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct DriveShares {
    pub on: bool,
    /// `shares` is what tailscaled has. Otherwise nothing is known about it.
    pub known: bool,
    pub shares: Vec<DriveShare>,
    /// Why nothing can be shared now: "not_connected", "share_not_allowed",
    /// "share_root", "share_core", "share_failed", "share_consent" (then `on`
    /// is not known), "share_running", or one that only a newer layer knows.
    /// Only with "share_unsaved" folders can still be shared.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub reason: String,
    /// The account refuses incoming connections, so nobody gets to them.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub shields_up: bool,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct DriveShare {
    pub name: String,
    pub path: String,
    /// Where it is, if it is reached through a link.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub real: String,
    /// "served", "off", "new", "gone", "denied", "ours", "silent", or one that
    /// only a newer layer knows.
    pub state: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub reason: String,
    /// This user cannot change the folder itself.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub read_only: bool,
    /// Whether this share is restricted by the user. None means an older layer.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub share_read_only: Option<bool>,
    /// The data folder of TailSocks is in it, and is left out.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub data: bool,
    /// The user's home folder is it, or is in it.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub home: bool,
    /// A folder of the system is it, in it or around it.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub system: bool,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub access: Option<DriveAccess>,
}

/// What the network's rules let the devices that are known now do.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct DriveAccess {
    /// Why it is not known. Then there is nothing else.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem: String,
    /// How many may only read.
    #[serde(default, skip_serializing_if = "is_zero")]
    pub read: u64,
    /// How many may also change and delete.
    #[serde(default, skip_serializing_if = "is_zero")]
    pub write: u64,
    /// How many were not looked at.
    #[serde(default, skip_serializing_if = "is_zero")]
    pub unchecked: u64,
    /// Some of them, those that may write first.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub devices: Vec<DriveAccessDevice>,
}

/// The texts come from the network.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct DriveAccessDevice {
    pub name: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub user: String,
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub write: bool,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct DriveShareChange {
    /// Of the account.
    pub id: String,
    /// "on", "add" and "rename" need a plan, "off" and "remove" do not.
    pub action: String,
    /// For "add", "rename" and "remove".
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub name: String,
    /// For "add": a full path.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub folder: String,
    /// For "rename".
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub new_name: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub read_only: Option<bool>,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct DriveSharePlan {
    pub token: String,
    /// The new name as it will be.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub name: String,
    /// All folders that others can use after it, and could not before.
    pub opens: Vec<DriveShare>,
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub shields_up: bool,
}

fn is_zero(n: &u64) -> bool {
    *n == 0
}
