//! Managing this computer from an account's tailnet. The names of devices come
//! from the tailnet. See `go/internal/protocol/managed.go`.

use serde::{Deserialize, Serialize};

use super::{is_zero, is_zero_i64};

/// Nothing of it depends on whether the app shows the feature.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Managed {
    /// What the user wants.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub on: bool,
    /// "off", "waiting", "starting", "open" or "failed". Others may come.
    pub state: String,
    /// Why it failed, or why it would be on again after a restart.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem: String,
    #[serde(default, skip_serializing_if = "is_zero")]
    pub paired: u32,
    /// A code can be used now.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub code: bool,
    /// Why the pairings are not saved as they are.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub unsaved: String,
    /// The newest first, until they were seen. Others may come then.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub notices: Vec<ManagedEvent>,
    /// The only one that is not confirmed yet, also while it is off.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub change: Option<ManagedChange>,
    /// What is wrong with the record of a change.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub change_lost: String,
    /// Guests may choose the exit node.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub guest_exit: bool,
    /// Owners have full control.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub full: bool,
    /// How many guests wait for an answer to their request for owner rights.
    #[serde(default, skip_serializing_if = "is_zero")]
    pub elevate_asks: u32,
}

/// A guest that asks for the rights of an owner for a while. Its name comes
/// from the tailnet.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct ManagedElevateAsk {
    pub node: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub name: String,
    /// What it asks for. 0 is until its pairing ends.
    pub seconds: i64,
    /// Seconds that the request waits.
    pub left: i64,
}

/// A change by a device. It is undone unless the device confirms it in time.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct ManagedChange {
    pub id: String,
    /// "exit_node", or the key of a setting.
    pub key: String,
    /// "true", "false", networks with "," between them, or an exit node: its
    /// ID or IP, or "auto:any" if `tailscaled` chooses one. Empty is none.
    pub old: String,
    pub new: String,
    pub node: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub name: String,
    pub class: String,
    /// Seconds. 0 if it is being undone.
    pub left: i64,
    /// It is undone once the account runs and is connected.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub waits: bool,
    /// Why it could not be undone yet, also while it waits.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem_code: String,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct ManagedPage {
    pub managed: Managed,
    pub devices: Vec<ManagedDevice>,
    /// The newest first.
    pub events: Vec<ManagedEvent>,
    /// The code that was asked about, if it can still be used.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub window: Option<ManagedWindow>,
    /// How the last code has ended.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub ended: Option<ManagedEnded>,
    /// Why no device gets here although it is open.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub unreachable: String,
    /// What paired devices may do now.
    pub rights: ManagedRights,
    /// `None` is a layer of the first version.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub offers: Option<ManagedOffers>,
    /// Guests that ask for the rights of an owner.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub elevate_asks: Vec<ManagedElevateAsk>,
}

/// What paired devices would be allowed to do after a "yes" of the user, also
/// those that are already paired. The layer takes a "yes" only together with
/// what the question has shown.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct ManagedOffers {
    /// With the choices as they are.
    pub same: ManagedRights,
    /// If guests may choose the exit node.
    pub guest_exit: ManagedRights,
    /// `same` is more than they may do now.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub more: bool,
    /// With full control.
    #[serde(default)]
    pub full: ManagedRights,
}

/// What each class may do. Others may come.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct ManagedRights {
    pub owner: Vec<String>,
    pub guest: Vec<String>,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct ManagedDevice {
    pub node: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub name: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub login: String,
    /// "owner" or "guest".
    pub class: String,
    pub created: i64,
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub last_used: i64,
    /// Seconds, or -1 until it is removed.
    pub left: i64,
    /// Seconds that this guest has the rights of an owner. 0 if it has none.
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub elevated_left: i64,
}

/// Has no `Debug` on purpose: it lets a device in.
#[derive(Clone, Default, PartialEq, Deserialize, Serialize)]
pub struct ManagedCode {
    pub id: String,
    /// Six digits.
    pub code: String,
    /// For TailSocks on Android. It has the code too.
    pub qr: String,
    /// Seconds.
    pub left: i64,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct ManagedWindow {
    /// Seconds.
    pub left: i64,
    pub attempts_left: i64,
    /// The device with the last wrong code.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub last_wrong: String,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct ManagedEnded {
    /// "paired", "expired", "locked" or "cancelled".
    pub result: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub name: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub class: String,
}

/// A line of the journal.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct ManagedEvent {
    /// It grows.
    pub id: i64,
    /// Unix time.
    pub time: i64,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub node: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub name: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub class: String,
    pub op: String,
    /// A reason, and after ": " what it is about.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub detail: String,
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub ok: bool,
    /// How often, if more than once. The rest is about the last time.
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub count: i64,
}
