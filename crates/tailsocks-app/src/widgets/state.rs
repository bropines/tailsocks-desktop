//! What the widgets show: a small JSON file that the app writes and the
//! widget extension only reads. It has what the tray menu shows and offers,
//! in the app's language, so a widget can never offer more than the menu.

use serde::{Deserialize, Serialize};
use tailsocks_backend::{Link, View};

use crate::design::Tone;
use crate::i18n::I18n;
use crate::quick::Quick;
use crate::tray::{self, Busy, Command};

/// Of the file. A widget that does not know it shows that TailSocks must be
/// updated, see `State.swift`.
pub const VERSION: u32 = 1;

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
pub struct State {
    pub version: u32,
    /// `false` after the app has quit. After a crash it stays `true`, so the
    /// widgets also show `updated`.
    pub running: bool,
    /// Unix seconds of the last change.
    pub updated: u64,
    /// `None` while the layer is connected. Otherwise what the tray says
    /// instead of the accounts, which are then not known.
    pub problem: Option<String>,
    pub accounts: Vec<AccountState>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
pub struct AccountState {
    pub id: String,
    pub name: String,
    /// In words, as in the tray.
    pub state: String,
    pub tone: ToneName,
    /// Its tailscaled runs, or it is connected: the switch of a widget is on.
    pub on: bool,
    /// What the button of the tray menu does now, if a widget may do it. It
    /// is `None` while that is not possible, such as during another call.
    pub action: Option<ActionState>,
    /// The chosen exit node by name, empty for none.
    pub exit_node: String,
    /// The choice of the tray menu, if it has one now.
    pub exit: Option<ExitState>,
    /// The setting. `None` is not known.
    pub kill_switch: Option<bool>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
pub struct ActionState {
    /// "Connect", "Turn off", …
    pub title: String,
    /// See [`Quick::code`]. A widget writes it back, see [`super::requests`].
    pub code: String,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
pub struct ExitState {
    pub title: String,
    /// The first is "None", whose node is "".
    pub choices: Vec<Choice>,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
pub struct Choice {
    pub name: String,
    pub node: String,
    pub chosen: bool,
}

#[derive(Clone, Copy, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub enum ToneName {
    Good,
    Idle,
    Busy,
    Info,
    Warn,
    Bad,
    #[default]
    Unknown,
}

impl From<Tone> for ToneName {
    fn from(tone: Tone) -> ToneName {
        match tone {
            Tone::Good => ToneName::Good,
            Tone::Idle | Tone::Plain => ToneName::Idle,
            Tone::Busy => ToneName::Busy,
            Tone::Info => ToneName::Info,
            Tone::Warn => ToneName::Warn,
            Tone::Bad => ToneName::Bad,
            Tone::Unknown => ToneName::Unknown,
        }
    }
}

/// What the widgets show now. `updated` is 0: [`super::Widgets`] sets it
/// when something has changed.
pub fn state(view: &View, i18n: &I18n, busy: &Busy) -> State {
    let mut state = State { version: VERSION, running: true, ..State::default() };
    if let Some((_, text, _)) = tray::broken(&view.link) {
        state.problem = Some(i18n.t(text));
        return state;
    }
    debug_assert_eq!(view.link, Link::Connected);
    for account in &view.snapshot.accounts {
        let menu = tray::account_menu(account, i18n, busy);
        let on = matches!(menu.button.command, Command::Stop(_) | Command::Connect(_, false));
        let action = Quick::of(&menu.button.command)
            .filter(|_| menu.button.enabled)
            .map(|quick| ActionState { title: menu.button.text.clone(), code: quick.code() });
        let exit = menu.exit.filter(|exit| exit.enabled).map(|exit| ExitState {
            title: exit.title,
            choices: exit
                .choices
                .into_iter()
                .filter_map(|(name, command, chosen)| match command {
                    Command::ExitNode(_, node) => Some(Choice { name, node, chosen }),
                    _ => None,
                })
                .collect(),
        });
        let exit_node = match &exit {
            Some(exit) => exit.choices.iter().find(|c| c.chosen && !c.node.is_empty()).map(|c| c.name.clone()),
            None => account.peers.iter().find(|p| p.id == account.exit_node).map(|p| p.name.clone()),
        };
        state.accounts.push(AccountState {
            id: menu.id,
            name: menu.name,
            state: menu.state,
            tone: menu.tone.into(),
            on,
            action,
            exit_node: exit_node.unwrap_or_default(),
            exit,
            kill_switch: account.settings.is_some().then_some(account.options.kill_switch),
        });
    }
    state
}

#[cfg(test)]
mod tests {
    use std::sync::Arc;

    use tailsocks_backend::protocol::Settings;
    use tailsocks_backend::{Account, Node, Process, Snapshot};

    use super::*;

    fn view(link: Link, accounts: Vec<Account>) -> View {
        View { link, snapshot: Arc::new(Snapshot { seq: 1, accounts, ..Snapshot::default() }) }
    }

    fn account(n: usize, process: Process, state: &str) -> Account {
        Account { id: format!("{n:012x}"), name: format!("A{n}"), process, state: state.into(), ..Account::default() }
    }

    #[test]
    fn it_has_what_the_tray_menu_offers() {
        let i18n = I18n::new(Some("en"));
        let mut on = account(1, Process::Running, "Running");
        on.peers = vec![Node {
            id: "n1".into(),
            name: "exit.ts.net".into(),
            online: true,
            exit_node_option: true,
            ..Node::default()
        }];
        on.exit_node = "n1".into();
        on.settings = Some(Settings::default());
        on.options.kill_switch = true;
        let off = account(2, Process::Stopped, "");
        let login = account(3, Process::Running, "NeedsLogin");
        let state = state(&view(Link::Connected, vec![on, off, login]), &i18n, &Busy::default());
        assert_eq!((state.version, state.running, state.problem.as_deref()), (VERSION, true, None));
        let [on, off, login] = &state.accounts[..] else { panic!("{state:?}") };

        assert_eq!((on.on, on.tone, on.state.as_str()), (true, ToneName::Good, "connected"));
        assert_eq!(on.action, Some(ActionState { title: "Disconnect".into(), code: "disconnect:000000000001".into() }));
        assert_eq!((on.exit_node.as_str(), on.kill_switch), ("exit", Some(true)));
        let choices = &on.exit.as_ref().unwrap().choices;
        assert_eq!(
            choices.iter().map(|c| (c.node.as_str(), c.chosen)).collect::<Vec<_>>(),
            [("", false), ("n1", true)]
        );

        assert_eq!((off.on, off.tone, off.exit.is_none()), (false, ToneName::Idle, true));
        assert_eq!(off.action.as_ref().unwrap().code, "start:000000000002");
        assert_eq!(off.kill_switch, None, "not known without the account's settings");

        assert_eq!((login.on, login.tone), (false, ToneName::Info));
        assert_eq!(login.action.as_ref().unwrap().code, "login:000000000003");
    }

    /// Unknown is not off, and nothing is offered then.
    #[test]
    fn without_the_layer_no_account_is_known() {
        let i18n = I18n::new(Some("en"));
        for link in [Link::Connecting, Link::Stopped, Link::Failed("x".into()), Link::WrongVersion("x".into())] {
            let state =
                state(&view(link.clone(), vec![account(1, Process::Running, "Running")]), &i18n, &Busy::default());
            assert!(state.accounts.is_empty() && state.problem.as_ref().is_some_and(|p| !p.is_empty()), "{link:?}");
        }
    }

    #[test]
    fn nothing_is_offered_during_a_call() {
        let i18n = I18n::new(Some("en"));
        let mut a = account(1, Process::Running, "Running");
        a.peers =
            vec![Node { id: "n1".into(), name: "e".into(), online: true, exit_node_option: true, ..Node::default() }];
        let view = view(Link::Connected, vec![a]);
        for busy in [
            Busy { accounts: ["000000000001".to_owned()].into(), stopping: false },
            Busy { stopping: true, ..Busy::default() },
        ] {
            let state = state(&view, &i18n, &busy);
            assert!(state.accounts[0].action.is_none() && state.accounts[0].exit.is_none());
            assert!(state.accounts[0].on, "it is still on");
        }
    }

    #[test]
    fn the_json_is_what_the_widget_reads() {
        let i18n = I18n::new(Some("en"));
        let state = state(&view(Link::Connected, vec![account(1, Process::Stopped, "")]), &i18n, &Busy::default());
        let json: serde_json::Value = serde_json::to_value(&state).unwrap();
        // The names that State.swift has.
        for key in ["version", "running", "updated", "problem", "accounts"] {
            assert!(json.get(key).is_some(), "{key}");
        }
        let account = &json["accounts"][0];
        for key in ["id", "name", "state", "tone", "on", "action", "exit_node", "exit", "kill_switch"] {
            assert!(account.get(key).is_some(), "{key}");
        }
        assert_eq!(account["tone"], "idle");
        assert_eq!(serde_json::from_value::<State>(json).unwrap(), state);
    }
}
