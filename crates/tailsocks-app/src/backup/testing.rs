//! What the tests of a file with settings need.

use tailsocks_backend::protocol::{DriveProxy, Prefs, Settings};
use tailsocks_backend::{Account, Process};

use super::fields::{ACCOUNT, APP, Field};
use crate::general::{General, Given};
use crate::home::layout::portable::Here;

/// There are no accounts, and nothing is in use.
pub const NOTHING: Here = Here { accounts: &[], in_use: &|_| false };

pub fn general() -> General {
    General::pretended(Given::default())
}

/// It runs, and everything about it is known.
pub fn account(id: &str, name: &str) -> Account {
    Account {
        id: id.into(),
        name: name.into(),
        process: Process::Running,
        state: "Running".into(),
        prefs: Some(Prefs::default()),
        settings: Some(Settings {
            restart_limit: 5,
            open_udp: Some(false),
            stop_if_open: Some(false),
            ..Settings::default()
        }),
        drive_proxy: Some(DriveProxy { state: "off".into(), ..DriveProxy::default() }),
        ..Account::default()
    }
}

pub fn field(key: &str) -> &'static Field {
    APP.iter().chain(ACCOUNT).find(|field| field.key == key).unwrap_or_else(|| panic!("there is no {key:?}"))
}
