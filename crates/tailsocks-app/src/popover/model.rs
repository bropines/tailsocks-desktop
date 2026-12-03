//! What the popover shows: the same as the tray menu, see [`tray::describe`],
//! and a search of the devices.

use tailsocks_backend::{Account, Link, Process, View};

use crate::design::{OsIcon, Tone, os_icons};
use crate::i18n::I18n;
use crate::icon::State;
use crate::tray::{self, AccountMenu, Action, Busy, Command, MAX_NAME};

#[derive(Clone, Debug, PartialEq)]
pub struct Model {
    /// The state of everything, next to the name of the app.
    pub tone: Tone,
    /// The same in words: how many accounts are connected, or what is wrong
    /// with the layer.
    pub summary: String,
    pub open: Action,
    /// Tries the layer again, if it is not connected and that can help.
    pub retry: Option<Action>,
    /// Only while the layer is connected.
    pub accounts: Vec<Card>,
    pub quit: Action,
    pub stop_all: Action,
    /// What goes through Tailscale.
    pub scope: String,
}

/// One account.
#[derive(Clone, Debug, PartialEq)]
pub struct Card {
    pub menu: AccountMenu,
    pub switch: Switch,
}

/// How the action of an account looks.
#[derive(Clone, Copy, Debug, PartialEq)]
pub enum Switch {
    /// A switch that is on: the action turns it off or disconnects.
    On,
    Off,
    /// No switch, but a button, as for the login.
    Button,
}

/// The switch shows what its action undoes, so it never says "off" for what
/// is not known: an unknown state is still connected, as the menu offers to
/// disconnect it.
fn switch(command: &Command) -> Switch {
    match command {
        Command::Start(_) | Command::Connect(_, true) => Switch::Off,
        Command::Stop(_) | Command::Connect(_, false) => Switch::On,
        _ => Switch::Button,
    }
}

fn icon_tone(state: State) -> Tone {
    match state {
        State::Off => Tone::Idle,
        State::Connected => Tone::Good,
        State::Problem => Tone::Warn,
    }
}

pub fn build(view: &View, i18n: &I18n, busy: &Busy) -> Model {
    let [quit, stop_all] = tray::quitting(view, i18n, busy);
    let open = Action { text: i18n.t("traypop-open"), command: Command::Show, enabled: true };
    let scope = i18n.t("apps-scope-tray");
    if let Some((state, text, button)) = tray::broken(&view.link) {
        // Nothing is known about the accounts now.
        let tone = match (&view.link, state) {
            (Link::Connecting, _) => Tone::Busy,
            (_, State::Problem) => Tone::Warn,
            _ => Tone::Unknown,
        };
        let retry =
            (!button.is_empty()).then(|| Action { text: i18n.t(button), command: Command::Reconnect, enabled: true });
        return Model { tone, summary: i18n.t(text), open, retry, accounts: Vec::new(), quit, stop_all, scope };
    }
    let all = &view.snapshot.accounts;
    let (state, connected, problems) = tray::overall(all);
    let summary = match all.len() {
        0 => i18n.t("traypop-no-accounts"),
        total => i18n.tf(
            "traypop-summary",
            &[("connected", connected.into()), ("total", total.into()), ("problems", problems.into())],
        ),
    };
    let card = |a: &Account| {
        let menu = tray::account_menu(a, i18n, busy);
        Card { switch: switch(&menu.button.command), menu }
    };
    let accounts = all.iter().map(card).collect();
    Model { tone: icon_tone(state), summary, open, retry: None, accounts, quit, stop_all, scope }
}

/// Every command that the popover can send, and whether it is enabled.
#[cfg(test)]
pub fn commands(model: &Model) -> Vec<(Command, bool)> {
    let action = |a: &Action| (a.command.clone(), a.enabled);
    let mut all = vec![action(&model.open)];
    all.extend(model.retry.iter().map(action));
    for card in &model.accounts {
        all.push(action(&card.menu.button));
        if let Some(exit) = &card.menu.exit {
            all.extend(exit.choices.iter().map(|(_, command, _)| (command.clone(), exit.enabled)));
            all.extend(exit.all.iter().map(action));
        }
    }
    all.extend([action(&model.quit), action(&model.stop_all)]);
    all
}

/// Only such an account knows its devices now.
pub fn connected(account: &Account) -> bool {
    account.process == Process::Running && account.state == "Running"
}

/// A device that the search found.
#[derive(Clone, Debug, PartialEq)]
pub struct Found {
    pub name: String,
    /// The name of its account.
    pub account: String,
    pub online: bool,
    pub os: OsIcon,
    /// The first one, which a click copies.
    pub address: Option<String>,
}

/// So many fit into the popover.
pub const MAX_FOUND: usize = 8;

/// The devices of connected accounts whose name or address has `query`, the
/// online ones first. Others are not known now. Nothing for an empty query.
pub fn search(accounts: &[Account], query: &str) -> Vec<Found> {
    let query = query.trim().to_lowercase();
    if query.is_empty() {
        return Vec::new();
    }
    let peers = accounts.iter().filter(|a| connected(a)).flat_map(|a| a.peers.iter().map(move |peer| (a, peer)));
    let matches = |peer: &&tailsocks_backend::Node| {
        peer.name.to_lowercase().contains(&query) || peer.ips.iter().any(|ip| ip.to_lowercase().contains(&query))
    };
    let mut found: Vec<Found> = peers
        .filter(|(_, peer)| matches(peer))
        .map(|(a, peer)| Found {
            name: tray::short(peer.name.split('.').next().unwrap_or_default(), MAX_NAME),
            account: tray::short(&a.name, MAX_NAME),
            online: peer.online,
            os: os_icons::of(&peer.os, ""),
            address: peer.ips.first().cloned(),
        })
        .collect();
    found.sort_by_key(|found| !found.online); // stable: in the order of the tailnet
    found.truncate(MAX_FOUND);
    found
}

#[cfg(test)]
mod tests {
    use std::sync::Arc;

    use tailsocks_backend::{Node, Snapshot};

    use super::*;
    use crate::quick;
    use crate::screens::nodes::testing::{account, node};

    fn view(link: Link, accounts: Vec<Account>) -> View {
        View { link, snapshot: Arc::new(Snapshot { seq: 1, accounts, ..Snapshot::default() }) }
    }

    fn en() -> I18n {
        I18n::new(Some("en"))
    }

    fn several() -> Vec<Account> {
        let first = account(20); // connected, with exit nodes
        let second = Account { id: "a2".into(), name: "Work".into(), process: Process::Stopped, ..Account::default() };
        let login = Account {
            id: "a3".into(),
            name: "School".into(),
            process: Process::Running,
            state: "NeedsLogin".into(),
            ..Account::default()
        };
        vec![first, second, login]
    }

    #[test]
    fn without_the_layer_nothing_old_is_shown() {
        let cases = [
            (Link::Connecting, Tone::Busy, None),
            (Link::Stopped, Tone::Unknown, Some("Turn on")),
            (Link::WrongVersion("old".into()), Tone::Warn, None),
            (Link::Failed("refused".into()), Tone::Warn, Some("Try now")),
        ];
        for (link, tone, retry) in cases {
            let model = build(&view(link.clone(), several()), &en(), &Busy::default());
            assert!(model.accounts.is_empty(), "{link:?}");
            assert_eq!(model.tone, tone, "{link:?}: unknown is never off");
            assert_ne!(model.tone, Tone::Idle);
            assert_eq!(model.retry.as_ref().map(|a| a.text.as_str()), retry, "{link:?}");
            assert!(!model.stop_all.enabled && model.quit.enabled && model.open.enabled);
        }
    }

    #[test]
    fn several_accounts() {
        let model = build(&view(Link::Connected, several()), &en(), &Busy::default());
        assert_eq!((model.tone, model.summary.as_str()), (Tone::Good, "1 of 3 connected"));
        let cards: Vec<_> =
            model.accounts.iter().map(|c| (c.menu.name.as_str(), c.menu.state.as_str(), c.switch)).collect();
        let want = [
            ("Personal", "connected", Switch::On),
            ("Work", "off", Switch::Off),
            ("School", "you need to log in", Switch::Button),
        ];
        assert_eq!(cards, want);
        let exit = model.accounts[0].menu.exit.as_ref().unwrap();
        assert_eq!(exit.choices.len(), 3, "none and the two exit nodes");
        assert!(model.accounts[1].menu.exit.is_none() && model.accounts[2].menu.exit.is_none());
        assert!(model.stop_all.enabled && model.quit.enabled);

        let none = build(&view(Link::Connected, vec![]), &en(), &Busy::default());
        assert_eq!((none.tone, none.summary.as_str()), (Tone::Idle, "No accounts"));
    }

    #[test]
    fn a_running_call_and_stopping_disable_what_they_change() {
        let view = view(Link::Connected, several());
        let busy = Busy { accounts: ["a1".to_owned()].into(), stopping: false };
        let model = build(&view, &en(), &busy);
        assert!(!model.accounts[0].menu.button.enabled && !model.accounts[0].menu.exit.as_ref().unwrap().enabled);
        assert!(model.accounts[1].menu.button.enabled && model.stop_all.enabled);

        let model = build(&view, &en(), &Busy { stopping: true, ..Busy::default() });
        assert!(model.accounts.iter().all(|card| !card.menu.button.enabled));
        assert!(!model.quit.enabled && !model.stop_all.enabled);
        assert_eq!(model.stop_all.text, "Stopping all accounts…");
    }

    /// The popover is another look at the menu: everything that it lets the
    /// user do, the menu offers now, and nothing that the menu has disabled.
    #[test]
    fn only_what_the_menu_offers_can_be_done() {
        let mut long = account(300); // more exit nodes than the menu shows
        long.id = "a4".into();
        let views = [
            view(Link::Connected, several()),
            view(Link::Connected, vec![long]),
            view(Link::Stopped, several()),
            view(Link::Failed("x".into()), several()),
        ];
        let busies = [
            Busy::default(),
            Busy { accounts: ["a1".to_owned()].into(), stopping: false },
            Busy { stopping: true, ..Busy::default() },
        ];
        let i18n = en();
        for view in &views {
            for busy in &busies {
                let menu = tray::describe(view, &i18n, busy).menu;
                let model = build(view, &i18n, busy);
                for (command, enabled) in commands(&model) {
                    assert_eq!(quick::offers(&menu, &command), enabled, "{command:?} in {:?}", view.link);
                }
            }
        }
        let model = build(&views[1], &i18n, &Busy::default());
        let all = model.accounts[0].menu.exit.as_ref().unwrap();
        assert!(all.all.is_some(), "\"All exit nodes…\" as in the menu");
    }

    fn named(name: &str, n: usize, online: bool) -> Node {
        node(&format!("n{n}"), name, "linux", n, online)
    }

    #[test]
    fn the_search_finds_devices_of_connected_accounts() {
        let mut home = account(0);
        home.peers = vec![
            named("phone-old", 1, false),
            named("phone", 2, true),
            named("laptop", 3, true),
            named("nas", 4, false),
        ];
        let mut off = Account { id: "a2".into(), name: "Off".into(), process: Process::Stopped, ..home.clone() };
        off.peers = vec![named("nas-two", 9, true)];
        let mut disconnected = Account { id: "a3".into(), state: "Stopped".into(), ..home.clone() };
        disconnected.peers = vec![named("nas-three", 10, true)];
        let accounts = [home, off, disconnected];

        let names = |query| search(&accounts, query).into_iter().map(|found| found.name).collect::<Vec<_>>();
        assert_eq!(names("NAS"), ["nas"], "only connected accounts");
        assert_eq!(names("100.64.0.2"), ["phone"], "by address");
        assert_eq!(names("fd7a:115c:a1e0::3"), ["laptop"]);
        assert_eq!(names("phone"), ["phone", "phone-old"], "online first");
        assert!(names("").is_empty() && names("  ").is_empty() && names("printer").is_empty());

        let found = search(&accounts, "phone").remove(0);
        let want = Found {
            name: "phone".into(),
            account: "Personal".into(),
            online: true,
            os: OsIcon::Linux,
            address: Some("100.64.0.2".into()),
        };
        assert_eq!(found, want);
    }

    #[test]
    fn the_search_shows_at_most_eight() {
        let many = account(50);
        assert_eq!(search(std::slice::from_ref(&many), "host").len(), MAX_FOUND);
        assert!(search(&[many], "host").iter().all(|found| found.online));
    }
}
