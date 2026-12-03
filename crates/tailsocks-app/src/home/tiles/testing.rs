//! Accounts for the tests of what the home page says.

use std::slice::from_ref;
use std::sync::Arc;

use tailsocks_backend::protocol::{KillSwitch, Options, Prefs, Taildrop};
use tailsocks_backend::{Account, Link, Node, Process, Snapshot, View};

use super::{Content, Home, SystemProxy, Warning};
use crate::design::Tone;
use crate::home::layout::Kind;
use crate::i18n::I18n;

pub(in crate::home) const LOST: [Link; 4] =
    [Link::Connecting, Link::Stopped, Link::WrongVersion(String::new()), Link::Failed(String::new())];

pub(in crate::home) fn node(id: &str, online: bool, exit_node_option: bool) -> Node {
    Node { id: id.into(), name: format!("{id}.ts.example"), online, exit_node_option, ..Node::default() }
}

/// It is connected, through "berlin".
pub(in crate::home) fn account() -> Account {
    Account {
        id: "a1".into(),
        name: "Home".into(),
        process: Process::Running,
        state: "Running".into(),
        user: "alice".into(),
        socks_addr: "127.0.0.1:1055".into(),
        http_addr: "127.0.0.1:1056".into(),
        node: Some(Node { ips: vec!["100.64.0.1".into()], ..node("self", true, false) }),
        exit_node: "berlin".into(),
        peers: vec![node("berlin", true, true), node("phone", false, false)],
        prefs: Some(Prefs::default()),
        taildrop: Some(Taildrop::default()),
        ..Account::default()
    }
}

pub(in crate::home) fn protected(state: KillSwitch) -> Account {
    let options = Options { kill_switch: true, ..Options::default() };
    Account { options, kill_switch: Some(state), ..account() }
}

pub(in crate::home) fn in_state(process: Process, state: &str) -> Account {
    Account { process, state: state.into(), ..account() }
}

pub(in crate::home) fn with<R>(link: Link, accounts: &[Account], proxy: &SystemProxy, f: impl FnOnce(&Home) -> R) -> R {
    let snapshot = Arc::new(Snapshot { seq: 1, accounts: accounts.to_vec(), ..Snapshot::default() });
    let view = View { link, snapshot };
    f(&Home { view: &view, i18n: &I18n::new(Some("en")), system_proxy: proxy })
}

pub(in crate::home) fn tile(link: Link, kind: Kind, account: &Account) -> Content {
    with(link, from_ref(account), &SystemProxy::Off, |home| home.content(kind, Some(account)).unwrap())
}

pub(in crate::home) fn texts(kind: Kind, account: &Account) -> (Tone, String, String) {
    let Content { tone, value, detail, .. } = tile(Link::Connected, kind, account);
    (tone, value, detail)
}

pub(in crate::home) fn warnings(account: &Account) -> Vec<Warning> {
    with(Link::Connected, &[], &SystemProxy::Off, |home| home.warnings(account))
}

/// Every state that the layer and tailscaled can report.
pub(in crate::home) fn states() -> Vec<Account> {
    let mut all: Vec<_> = [Process::Stopped, Process::Starting, Process::Waiting, Process::Failed]
        .into_iter()
        .flat_map(|process| ["", "Running"].map(|state| in_state(process, state)))
        .collect();
    let running = ["", "NoState", "NeedsLogin", "NeedsMachineAuth", "Stopped", "Starting", "Running", "New"];
    all.extend(running.map(|state| in_state(Process::Running, state)));
    let options = Options { kill_switch: true, ..Options::default() };
    all.extend(all.clone().into_iter().map(|a| Account { options: options.clone(), ..a }));
    all
}
