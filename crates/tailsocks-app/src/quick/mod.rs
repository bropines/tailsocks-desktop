//! The actions of the tray menu in other places.
//!
//! - The Dock menu of macOS is the whole tray menu. It is made when the user
//!   opens it, so it fits the state as well as that one, and a click does the
//!   same.
//! - The Jump List of Windows stays in the system, also when the app does not
//!   run, and its items start the program with `--do` and a short code. So it
//!   has only a few actions, which need no question. Other programs of the
//!   user can send them too.
//! - A hotkey is pressed without seeing any menu.
//!
//! An item of the Jump List and a hotkey always mean one fixed action for one
//! account: none is a switch, whose meaning would change with the state. They
//! are only done if the tray menu offers the same action at that moment, see
//! [`Shell`]. So they have its limits, and an old item does nothing but say
//! so. In an app that has just been started nothing is known yet, so nothing
//! is done, and the layer is not started.
//!
//! [`Shell`]: crate::shell::Shell

use tailsocks_backend::{Account, View};

use crate::i18n::I18n;
use crate::tray::{Command, Item};

#[cfg(target_os = "macos")]
pub mod dock;
pub mod jump;

/// The length of an account's ID, see `account.NewID` in Go.
const ID: usize = 12;

/// An action that may come from another process. Only [`Quick::of`] and
/// [`Quick::parse`] make one.
#[derive(Clone, Debug, PartialEq)]
pub struct Quick(Command);

impl Quick {
    /// `None` for those that can need a question, that end something for all
    /// accounts, or that choose an exit node.
    pub fn of(command: &Command) -> Option<Quick> {
        let id = match command {
            Command::Show => return Some(Quick(command.clone())),
            Command::ShowLogin(id) | Command::Start(id) | Command::Stop(id) | Command::Connect(id, _) => id,
            Command::ShowExitNodes(_)
            | Command::Reconnect
            | Command::ExitNode(..)
            | Command::Quit
            | Command::StopAllAndQuit => return None,
        };
        let hex = |c: u8| c.is_ascii_digit() || (b'a'..=b'f').contains(&c);
        (id.len() == ID && id.bytes().all(hex)).then(|| Quick(command.clone()))
    }

    pub fn command(self) -> Command {
        self.0
    }

    /// One word without spaces or quotes, so it stays one argument.
    pub fn code(&self) -> String {
        match &self.0 {
            Command::ShowLogin(id) => format!("login:{id}"),
            Command::Start(id) => format!("start:{id}"),
            Command::Stop(id) => format!("stop:{id}"),
            Command::Connect(id, true) => format!("connect:{id}"),
            Command::Connect(id, false) => format!("disconnect:{id}"),
            _ => "show".into(),
        }
    }

    /// Exactly what [`Quick::code`] makes, and nothing else.
    pub fn parse(code: &str) -> Option<Quick> {
        if code == "show" {
            return Some(Quick(Command::Show));
        }
        let (action, id) = code.split_once(':')?;
        let id = id.to_owned();
        Quick::of(&match action {
            "login" => Command::ShowLogin(id),
            "start" => Command::Start(id),
            "stop" => Command::Stop(id),
            "connect" => Command::Connect(id, true),
            "disconnect" => Command::Connect(id, false),
            _ => return None,
        })
    }
}

/// Whether a menu has this action now, and it can be clicked.
pub fn offers(menu: &[Item], wanted: &Command) -> bool {
    menu.iter().any(|item| match item {
        Item::Action { command, enabled, .. } | Item::Choice { command, enabled, .. } => *enabled && command == wanted,
        Item::Submenu(_, items) => offers(items, wanted),
        Item::Text(_) | Item::Separator => false,
    })
}

/// What an action does, with the account: "Home: turn off".
pub fn title(i18n: &I18n, account: &Account, action: &str) -> String {
    let name = crate::program::short(&account.name, crate::tray::MAX_NAME);
    i18n.tf("quick-title", &[("name", name.into()), ("action", action.into())])
}

/// The same for an action that may not be in the menu now. `accounts` are
/// those that are known.
pub fn name(i18n: &I18n, accounts: &[Account], action: &Quick) -> String {
    let (id, text) = match &action.0 {
        Command::Start(id) => (id, "tray-turn-on"),
        Command::Stop(id) => (id, "tray-turn-off"),
        Command::Connect(id, true) => (id, "tray-connect"),
        Command::Connect(id, false) => (id, "tray-disconnect"),
        Command::ShowLogin(id) => (id, "tray-login"),
        _ => return i18n.t("tray-show"),
    };
    let account = accounts.iter().find(|account| account.id == *id);
    account.map_or_else(|| action.code(), |account| title(i18n, account, &i18n.t(text)))
}

/// Windows shows about so many without scrolling.
const MAX_TASKS: usize = 10;

/// The titles of the Jump List with their actions. An item whose call runs
/// stays: the list is slow to change, and the action is checked anyway.
pub fn tasks(menu: &[Item], view: &View, i18n: &I18n) -> Vec<(String, Quick)> {
    let named = |item: &Item| {
        let Item::Action { text, command, .. } = item else { return None };
        let quick = Quick::of(command)?;
        let id = match command {
            Command::ShowLogin(id) | Command::Start(id) | Command::Stop(id) | Command::Connect(id, _) => id,
            _ => return Some((text.clone(), quick)),
        };
        let account = view.snapshot.accounts.iter().find(|account| account.id == *id)?;
        Some((title(i18n, account, text), quick))
    };
    menu.iter().filter_map(named).take(MAX_TASKS).collect()
}

#[cfg(test)]
mod tests {
    use std::sync::Arc;

    use tailsocks_backend::{Link, Process, Snapshot};

    use super::*;
    use crate::tray::{Busy, describe};

    const A: &str = "0123456789ab";

    fn all(id: &str) -> Vec<Command> {
        let id = || id.to_owned();
        vec![
            Command::ShowLogin(id()),
            Command::Start(id()),
            Command::Stop(id()),
            Command::Connect(id(), true),
            Command::Connect(id(), false),
        ]
    }

    #[test]
    fn a_code_is_one_word_and_means_one_action() {
        let mut codes = Vec::new();
        for command in all(A).into_iter().chain([Command::Show]) {
            let quick = Quick::of(&command).unwrap();
            let code = quick.code();
            assert!(code.chars().all(|c| c.is_ascii_alphanumeric() || c == ':'), "{code}");
            assert_eq!(Quick::parse(&code), Some(quick));
            codes.push(code);
        }
        codes.sort();
        codes.dedup();
        assert_eq!(codes.len(), 6);
    }

    /// Whatever another program writes there.
    #[test]
    fn no_other_action_can_come_from_outside() {
        let id = || A.to_owned();
        for command in [
            Command::Quit,
            Command::StopAllAndQuit,
            Command::Reconnect,
            Command::ExitNode(id(), String::new()),
            Command::ExitNode(id(), "n1".into()),
            Command::ShowExitNodes(id()),
        ] {
            assert_eq!(Quick::of(&command), None, "{command:?}");
        }
        for id in ["", "a1", "0123456789AB", "0123456789abc", "0123456789a ", "../../../../x", "0123456789a\n"] {
            assert!(all(id).iter().all(|command| Quick::of(command).is_none()), "{id:?}");
            assert_eq!(Quick::parse(&format!("start:{id}")), None, "{id:?}");
        }
        let json = serde_json::to_string(&Command::StopAllAndQuit).unwrap();
        for code in ["", "quit", "stop", "stop:", "stop-all", "exit:0123456789ab", "show:0123456789ab", " show", &json]
        {
            assert_eq!(Quick::parse(code), None, "{code:?}");
        }
        assert_eq!(Quick::parse("start:0123456789ab:0123456789ab"), None);
    }

    fn view(accounts: Vec<Account>) -> View {
        View { link: Link::Connected, snapshot: Arc::new(Snapshot { seq: 1, accounts, ..Snapshot::default() }) }
    }

    fn account(n: usize, process: Process, state: &str) -> Account {
        Account { id: format!("{n:012x}"), name: format!("A{n}"), process, state: state.into(), ..Account::default() }
    }

    /// Each item says what it does to which account.
    #[test]
    fn the_jump_list_has_the_safe_actions_of_the_tray_menu() {
        let i18n = I18n::new(Some("en"));
        let on = account(1, Process::Running, "Running");
        let off = Account { name: "R&D\nx".into(), ..account(2, Process::Stopped, "") };
        let mut view = view(vec![on, off]);
        let list = |view: &View, busy: &Busy| -> Vec<(String, String)> {
            let tasks = tasks(&describe(view, &i18n, busy).menu, view, &i18n);
            tasks.into_iter().map(|(title, quick)| (title, quick.code())).collect()
        };
        let want = [
            ("Open TailSocks", "show"),
            ("A1: Disconnect", "disconnect:000000000001"),
            ("R&D x: Turn on", "start:000000000002"),
        ]
        .map(|(title, code)| (title.to_owned(), code.to_owned()));
        assert_eq!(list(&view, &Busy::default()), want);
        let busy = Busy { accounts: ["000000000001".to_owned()].into(), stopping: false };
        assert_eq!(list(&view, &busy), want, "a short call does not change it");
        // What was last known may be wrong.
        for link in [Link::Connecting, Link::Stopped, Link::Failed("x".into()), Link::WrongVersion("x".into())] {
            view.link = link;
            assert_eq!(list(&view, &Busy::default()), want[..1]);
        }
        let many = self::view((1..50).map(|n| account(n, Process::Stopped, "")).collect());
        assert_eq!(list(&many, &Busy::default()).len(), MAX_TASKS);
    }

    #[test]
    fn only_what_can_be_clicked_is_offered() {
        let i18n = I18n::new(Some("en"));
        let mut a = account(1, Process::Running, "Running");
        a.exit_node = "n1".into();
        let id = a.id.clone();
        let view = view(vec![a]);
        let offered = |busy: &Busy, command: &Command| offers(&describe(&view, &i18n, busy).menu, command);
        let idle = Busy::default();
        let off = Command::Connect(id.clone(), false);
        assert!(offered(&idle, &off) && offered(&idle, &Command::Show));
        assert!(offered(&idle, &Command::ExitNode(id.clone(), String::new())), "in the submenu");
        for other in [
            Command::Connect(id.clone(), true),
            Command::Start(id.clone()),
            Command::Stop(id.clone()),
            Command::Connect("000000000002".into(), false),
        ] {
            assert!(!offered(&idle, &other), "{other:?}");
        }
        assert!(!offered(&Busy { accounts: [id].into(), stopping: false }, &off));
        assert!(!offered(&Busy { stopping: true, ..Busy::default() }, &off));
    }
}
