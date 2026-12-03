//! What [`HomeView::Phone`](super::layout::HomeView::Phone) says next to its
//! tiles: at the big button, and about the exit node.

use tailsocks_backend::Account;

use super::layout::Kind;
use super::tiles::{Button, Command, Content, Home};
use super::wait::Wait;
use crate::apps::browser::is_connected;
use crate::design::Tone;
use crate::design::parts::Power;
use crate::reasons;
use crate::screens::control;

/// The one line under the state.
#[derive(Clone, Debug, PartialEq)]
pub enum Under {
    Nothing,
    /// A click was sent. It does not say what it will do.
    Sent,
    /// The account's own IP address, which can be copied.
    Address(String),
    Text(String),
}

/// The big button with what belongs to it.
#[derive(Clone, Debug, PartialEq)]
pub struct Connection {
    pub power: Power,
    pub state: String,
    /// What a click on the big button does: always the same as the main button
    /// of the other views. `None` if there is nothing to do, or while a call
    /// for this account runs.
    pub action: Option<Button>,
    pub under: Under,
    /// Only opens the page where the user can log in.
    pub login: Option<Button>,
    /// Why it is not connected, or empty. See [`crate::reasons`] for the rest.
    pub reason: String,
    pub reason_info: String,
}

/// `running` means that a call for the account has no answer yet. It changes
/// neither the state nor how the button looks.
pub fn connection(home: &Home, account: &Account, running: bool) -> Connection {
    let (power, button) = (home.power(account), home.main_button(account));
    let opens = |button: &&Button| power == Power::NeedsLogin && matches!(button.command, Command::Open { .. });
    // Otherwise it may be old.
    let (reason, reason_info) = if home.is_current() { reason(home, account) } else { Default::default() };
    Connection {
        power,
        state: home.state(account).1,
        login: button.as_ref().filter(opens).cloned(),
        action: button.filter(|_| !running),
        under: if running { Under::Sent } else { under(home, account, power) },
        reason,
        reason_info,
    }
}

fn under(home: &Home, account: &Account, power: Power) -> Under {
    if !home.is_current() {
        return Under::Text(home.who(account));
    }
    let ip = account.node.as_ref().and_then(|node| node.ips.first());
    match power {
        Power::Connected | Power::Blocked => ip.cloned().map_or(Under::Nothing, Under::Address),
        Power::NeedsLogin if Wait::of(account) == Some(Wait::Browser) => Under::Text(home.i18n.t("home-browser")),
        Power::NeedsLogin if account.state == "NeedsMachineAuth" => Under::Text(home.i18n.t("home-approval")),
        _ => Under::Nothing,
    }
}

/// The problems of a connected account are in the line at the top.
fn reason(home: &Home, account: &Account) -> (String, String) {
    let own = if is_connected(account) { "" } else { account.problem.as_str() };
    let (own, info) = reasons::texts(home.i18n, &account.problem_code, own);
    let control = account.control_problem.as_ref().filter(|_| control::state_text(account).is_some());
    let control = control.map_or("", |problem| problem.reason.as_str());
    ([own.as_str(), control].into_iter().filter(|part| !part.is_empty()).collect::<Vec<_>>().join("\n"), info)
}

/// A row under the big button, which opens what it is about.
#[derive(Clone, Debug, PartialEq)]
pub struct Safety {
    pub kind: Kind,
    pub tone: Tone,
    /// With a warning it also says what that means.
    pub line: String,
    pub info: String,
    pub open: Command,
}

/// The exit node and the kill switch. They say the same as their tiles.
pub fn safety(home: &Home, account: &Account) -> Vec<Safety> {
    let row = |kind: Kind| {
        let Content { tone, value, detail, open, .. } = home.content(kind, Some(account))?;
        let (line, info) = match (tone, kind) {
            // The other row says whether something protects it.
            (Tone::Plain, Kind::Exit) if !account.exit_node.is_empty() => (value, String::new()),
            (Tone::Plain, Kind::Kill) if !account.options.kill_switch => (value, home.i18n.t("home-kill-off-info")),
            (Tone::Plain, Kind::Kill) => (value, detail),
            _ if detail.is_empty() => (value, String::new()),
            _ => (format!("{value} · {detail}"), String::new()),
        };
        Some(Safety { kind, tone, line, info, open })
    };
    [Kind::Exit, Kind::Kill].into_iter().filter_map(row).collect()
}

#[cfg(test)]
mod tests {
    use std::slice::from_ref;

    use tailsocks_backend::protocol::{ControlProblem, KillSwitch};
    use tailsocks_backend::{Link, Process};

    use super::super::tiles::SystemProxy;
    use super::super::tiles::testing::{LOST, account, in_state, protected, states, with};
    use super::*;
    use crate::screens::accounts::Action;
    use crate::ui::Page;

    fn shown(link: Link, account: &Account, running: bool) -> Connection {
        with(link, from_ref(account), &SystemProxy::Off, |home| connection(home, account, running))
    }

    fn command(account: &Account) -> Option<Command> {
        shown(Link::Connected, account, false).action.map(|button| button.command)
    }

    /// Whatever goes on, so all of its rules are those of that button.
    #[test]
    fn a_click_does_only_what_the_main_button_does() {
        let links = LOST.into_iter().chain([Link::Connected]);
        for (link, account) in links.flat_map(|link| states().into_iter().map(move |a| (link.clone(), a))) {
            with(link, from_ref(&account), &SystemProxy::Off, |home| {
                let idle = connection(home, &account, false);
                assert_eq!(idle.action, home.main_button(&account));
                assert_eq!((idle.power, &idle.state), (home.power(&account), &home.state(&account).1));
                // A call changes what can be done, but not what is so.
                let busy = connection(home, &account, true);
                assert_eq!((&busy.action, &busy.under), (&None, &Under::Sent));
                assert_eq!((busy.power, busy.state, busy.login), (idle.power, idle.state, idle.login));
            });
        }
        let act = |action| Some(Command::Do(action, "a1".into()));
        let login = Some(Command::Open { page: Page::Accounts, account: Some("a1".into()) });
        for (process, state, expected) in [
            (Process::Stopped, "", act(Action::Start)),
            (Process::Failed, "", act(Action::Start)),
            (Process::Running, "Stopped", act(Action::Connect)),
            (Process::Running, "Running", act(Action::Disconnect)),
            (Process::Running, "Starting", act(Action::Disconnect)),
            (Process::Running, "NeedsMachineAuth", act(Action::Disconnect)),
            // It only opens a page: the layer is not asked for anything.
            (Process::Running, "NeedsLogin", login.clone()),
            (Process::Running, "NoState", login),
            // Only stopping is possible, and that is in the menu.
            (Process::Starting, "", None),
            (Process::Waiting, "", None),
            (Process::Running, "", None),
            (Process::Running, "InUseOtherUser", None),
            (Process::Running, "Something new", None),
        ] {
            assert_eq!(command(&in_state(process, state)), expected, "{process:?} {state}");
        }
        let blocked = protected(KillSwitch { blocking: true, direct_dns: false });
        assert_eq!(command(&blocked), act(Action::Disconnect));
    }

    #[test]
    fn without_the_layer_nothing_can_be_done_and_all_of_it_is_old() {
        for link in LOST {
            let old = Account { problem: "why".into(), ..in_state(Process::Failed, "") };
            let Connection { power, state, action, under, login, reason, .. } = shown(link, &old, false);
            assert_eq!((power, state.as_str(), action, login), (Power::Unknown, "Unknown", None, None));
            assert_eq!((under, reason.as_str()), (Under::Text("Last known state: Does not work".into()), ""));
        }
    }

    #[test]
    fn says_one_thing_under_the_state() {
        let under = |account: &Account| shown(Link::Connected, account, false).under;
        let address = Under::Address("100.64.0.1".into());
        assert_eq!(under(&account()), address);
        assert_eq!(under(&protected(KillSwitch { blocking: true, direct_dns: false })), address);
        assert_eq!(under(&Account { node: None, ..account() }), Under::Nothing);
        for (process, state) in
            [(Process::Stopped, "Running"), (Process::Running, "Stopped"), (Process::Running, "Starting")]
        {
            assert_eq!(under(&in_state(process, state)), Under::Nothing, "an old address is not shown");
        }
        let approval = Under::Text("An administrator of the tailnet approves it".into());
        assert_eq!(under(&in_state(Process::Running, "NeedsMachineAuth")), approval);

        // Only with a link somebody can be in the browser.
        let login = in_state(Process::Running, "NeedsLogin");
        let browser = Account { login_url: "https://login.example/a/1".into(), ..login.clone() };
        assert_eq!(under(&login), Under::Nothing);
        assert_eq!(under(&browser), Under::Text("Waiting for the login in the browser…".into()));
        for account in [&login, &browser] {
            let shown = shown(Link::Connected, account, false);
            assert!(shown.login.is_some() && shown.login == shown.action, "{shown:?}");
        }
        for account in [account(), in_state(Process::Running, "NoState"), in_state(Process::Stopped, "")] {
            assert_eq!(shown(Link::Connected, &account, false).login, None, "{:?}", account.state);
        }
        let problem = Some(ControlProblem { reason: "refused".into(), ..ControlProblem::default() });
        let unreachable = shown(Link::Connected, &Account { control_problem: problem, ..browser }, false);
        assert_eq!((unreachable.under, unreachable.login), (Under::Nothing, None), "it is not possible now");
    }

    #[test]
    fn says_why_it_is_not_connected() {
        let reason = |account: &Account| shown(Link::Connected, account, false).reason;
        let problem = || "port 1059 is in use".to_owned();
        assert_eq!(reason(&Account { problem: problem(), ..in_state(Process::Waiting, "") }), problem());
        assert_eq!(reason(&Account { problem: problem(), ..in_state(Process::Running, "NeedsLogin") }), problem());
        assert_eq!(reason(&Account { problem: problem(), ..account() }), "", "the line at the top says it");
        let control = || Some(ControlProblem { reason: "refused".into(), ..ControlProblem::default() });
        assert_eq!(reason(&Account { control_problem: control(), ..account() }), "", "it goes on working");
        let connecting = Account { control_problem: control(), ..in_state(Process::Running, "Starting") };
        assert_eq!(reason(&connecting), "refused");
        assert_eq!(reason(&Account { problem: problem(), ..connecting }), "port 1059 is in use\nrefused");
        assert_eq!(reason(&in_state(Process::Stopped, "")), "");

        // With a code there is a text for it, and the words of the layer.
        let coded = |code: &str| {
            let (problem, problem_code) = (problem(), code.into());
            shown(Link::Connected, &Account { problem, problem_code, ..in_state(Process::Failed, "") }, false)
        };
        let known = coded("port");
        assert!(known.reason.contains("in use or not allowed") && known.reason_info == problem(), "{known:?}");
        let new = coded("something new");
        assert_eq!((new.reason, new.reason_info), (problem(), String::new()));
    }

    #[test]
    fn the_rows_say_what_is_chosen_and_what_protects_it() {
        let rows = |link: Link, account: &Account| {
            with(link, from_ref(account), &SystemProxy::Off, |home| safety(home, account))
        };
        let lines = |account: &Account| -> Vec<(Tone, String)> {
            rows(Link::Connected, account).into_iter().map(|row| (row.tone, row.line)).collect()
        };
        let both = |exit: (Tone, &str), kill: (Tone, &str)| [exit, kill].map(|(tone, text)| (tone, text.to_owned()));
        let (plain, warn, unknown) = (Tone::Plain, Tone::Warn, Tone::Unknown);
        assert_eq!(lines(&account()), both((plain, "berlin"), (plain, "Off")));
        let ready = protected(KillSwitch::default());
        assert_eq!(lines(&ready), both((plain, "berlin"), (plain, "On")));
        let none = Account { exit_node: String::new(), ..account() };
        assert_eq!(lines(&none)[0], (plain, "Not selected · Websites are opened directly".into()));
        let blocking = protected(KillSwitch { blocking: true, direct_dns: false });
        let expected = both((warn, "berlin · The kill switch is blocking"), (warn, "Blocking · No route"));
        assert_eq!(lines(&blocking), expected);
        // It is on, but nobody knows whether it works.
        let unsure = lines(&Account { kill_switch: None, ..ready.clone() });
        assert_eq!(unsure[1], (unknown, "On · Whether it works now is not known".into()));
        for row in rows(Link::Stopped, &ready) {
            assert_eq!(row.tone, unknown);
            assert!(row.line.starts_with("Unknown · It was: "), "{row:?}");
        }

        let [exit, kill] = &rows(Link::Connected, &account())[..] else { panic!("there are two") };
        assert_eq!(exit.open, Command::Open { page: Page::ExitNodes, account: Some("a1".into()) });
        assert_eq!(kill.open, Command::FindSetting { title: "protection-kill-switch", account: "a1".into() });
        assert!(exit.info.is_empty() && kill.info.contains("directly"), "what it means that it is off");
    }
}
