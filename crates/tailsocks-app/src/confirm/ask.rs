//! Which calls need the confirmation. A table, apart from the asking.

use tailsocks_backend::Call;

/// What the user is confirming. The number is the place of its reason.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Action {
    /// Tailnet Lock signs a device (F039).
    LockSign = 0,
    /// A change is applied in an admin console (F130).
    AdminApply = 1,
    /// A kill switch is turned off, also by a restore of settings.
    KillSwitchOff = 2,
    /// An admin token goes into the system's password store (F130).
    AdminStore = 3,
    /// An MCP token is made, or its level goes above "read" (F161).
    AgentToken = 4,
    /// An encrypted copy with passwords is exported (F175).
    BackupExport = 5,
    /// An encrypted copy with passwords is imported (F175).
    BackupImport = 6,
    /// A guest device gets the rights of an owner for a while (F115).
    ElevateGrant = 7,
    /// TUN is turned on (F005). It changes the network of the whole computer.
    TunOn = 8,
    /// The command that installs the TUN service is shown, to be copied.
    TunInstall = 9,
    /// The command that makes this user the owner of TUN is shown.
    TunTake = 10,
}

impl Action {
    pub const ALL: [Action; 11] = [
        Action::LockSign,
        Action::AdminApply,
        Action::KillSwitchOff,
        Action::AdminStore,
        Action::AgentToken,
        Action::BackupExport,
        Action::BackupImport,
        Action::ElevateGrant,
        Action::TunOn,
        Action::TunInstall,
        Action::TunTake,
    ];

    /// The message for the system's dialog.
    pub fn reason(self) -> &'static str {
        match self {
            Action::LockSign => "confirm-reason-lock",
            Action::AdminApply => "confirm-reason-admin",
            Action::KillSwitchOff => "confirm-reason-kill",
            Action::AdminStore => "confirm-reason-store",
            Action::AgentToken => "confirm-reason-token",
            Action::BackupExport => "confirm-reason-export",
            Action::BackupImport => "confirm-reason-import",
            Action::ElevateGrant => "confirm-reason-elevate",
            Action::TunOn => "confirm-reason-tun-on",
            Action::TunInstall => "confirm-reason-tun-install",
            Action::TunTake => "confirm-reason-tun-take",
        }
    }

    /// Where the system cannot ask, the other actions go on (with one note).
    /// Owner rights for another device are refused instead: nobody has said
    /// who is at this computer.
    pub fn refused_without_os(self) -> bool {
        self == Action::ElevateGrant
    }
}

/// `None` for a call that needs no confirmation. Add a new call here if it
/// signs, writes to a server of the tailnet, keeps a secret, hands out access
/// or lets traffic around a kill switch. Ordinary calls stay out of it.
pub fn needs(call: &Call) -> Option<Action> {
    match call {
        Call::LockSign { .. } => Some(Action::LockSign),
        Call::TunOn {} | Call::TunHevOn { .. } => Some(Action::TunOn),
        Call::AdminApply { .. } => Some(Action::AdminApply),
        Call::AdminSave(params) if params.keep_secret == Some(true) => Some(Action::AdminStore),
        Call::Options { kill_switch: Some(false), .. } | Call::TunSettings { kill_switch: Some(false), .. } => {
            Some(Action::KillSwitchOff)
        }
        // The user's yes to a weaker kill switch, see `Weaker` in the backup plan.
        Call::BackupRestore(restore) if restore.allow.iter().any(|key| key == "kill_switch") => {
            Some(Action::KillSwitchOff)
        }
        Call::ManagedElevate { .. } => Some(Action::ElevateGrant),
        Call::BackupRestore(_) | Call::BackupPresets(_) => Some(Action::BackupImport),
        Call::BackupCreate { .. } => Some(Action::BackupExport),
        Call::AgentsCreate { .. } => Some(Action::AgentToken),
        Call::AgentsChange { level: Some(level), .. } if level != "read" => Some(Action::AgentToken),
        _ => None,
    }
}
