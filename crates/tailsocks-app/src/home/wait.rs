//! What an account waits for, and when to say that this takes long.
//!
//! Only what the snapshot can tell apart is told apart:
//! - That the control server does not answer is only said by the layer, with
//!   [`Account::control_problem`]. It has waited itself before, see
//!   `controlstate.go`. It never says it while there is a link for a login.
//! - With a link, the user has to log in, or has done so and the answer is on
//!   its way. Both look the same: tailscaled only gets one answer, at the end.
//! - Without a link, "NeedsLogin" can be a login that was just asked for, one
//!   that the server has just accepted, or nothing at all. So it is no waiting
//!   here. If the server does not answer a login, the layer says so.
//!
//! There is no button to try again. The layer's login drops the link, and its
//! `Start` replaces tailscaled's control client. Only that client has the key
//! that the old link is for (`tryingNewKey` in `direct.go`). Somebody who then
//! finishes the login in the browser would not be logged in here.

use tailsocks_backend::{Account, Process};

use crate::screens::control;

/// After so many seconds, waiting takes long. The layer waits as long for the
/// first answer of the control server.
pub const LONG: f64 = 20.0;

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Wait {
    /// For tailscaled, which has not said what it does.
    Start,
    /// tailscaled connects. Nothing says what it waits for.
    Connect,
    /// For the login in the browser, or for its answer.
    Browser,
    /// The layer says that the control server does not answer.
    Server,
}

impl Wait {
    /// As if the account were current.
    pub fn of(account: &Account) -> Option<Wait> {
        if control::state_text(account).is_some() {
            return Some(Wait::Server);
        }
        match (account.process, account.state.as_str()) {
            (Process::Starting, _) | (Process::Running, "") => Some(Wait::Start),
            (Process::Running, "NoState" | "NeedsLogin") if !account.login_url.is_empty() => Some(Wait::Browser),
            (Process::Running, "NoState" | "Starting") => Some(Wait::Connect),
            _ => None,
        }
    }

    /// What is said when it takes long, and what is behind its "i".
    pub fn texts(self) -> (&'static str, &'static str) {
        match self {
            Wait::Start => ("home-wait-start", "home-wait-start-info"),
            Wait::Connect => ("home-wait-connect", "home-wait-info"),
            Wait::Browser => ("home-wait-browser", "home-wait-browser-info"),
            Wait::Server => ("home-wait-server", "home-wait-info"),
        }
    }
}

/// If one of these changes, another waiting begins.
#[derive(PartialEq)]
struct Waiting {
    account: String,
    process: Process,
    state: String,
    login_url: String,
    wait: Wait,
}

/// What the chosen account waits for, and since when.
#[derive(Default)]
pub struct Timer(Option<(Waiting, f64)>);

impl Timer {
    /// `now` is in seconds and never goes back. `account` is `None` if there
    /// is none, or if it is not current. Returns in how many seconds its
    /// waiting takes long, which is 0 if it already does.
    pub fn update(&mut self, now: f64, account: Option<&Account>) -> Option<(Wait, f64)> {
        let Some((account, wait)) = account.and_then(|account| Some((account, Wait::of(account)?))) else {
            self.0 = None;
            return None;
        };
        let new = Waiting {
            account: account.id.clone(),
            process: account.process,
            state: account.state.clone(),
            login_url: account.login_url.clone(),
            wait,
        };
        let since = match &self.0 {
            Some((old, since)) if *old == new => *since,
            _ => now,
        };
        self.0 = Some((new, since));
        // The layer has already waited before it says this.
        let left = if wait == Wait::Server { 0.0 } else { (since + LONG - now).max(0.0) };
        Some((wait, left))
    }
}

#[cfg(test)]
mod tests {
    use tailsocks_backend::protocol::ControlProblem;

    use super::*;
    use crate::i18n::I18n;

    fn account(id: &str, process: Process, state: &str, link: &str) -> Account {
        Account { id: id.into(), process, state: state.into(), login_url: link.into(), ..Account::default() }
    }

    const LINK: &str = "https://login.example/a/1";

    #[test]
    fn tells_apart_only_what_the_layer_says() {
        use Process::{Failed, Running, Starting, Stopped, Waiting};
        for (process, state, without, with) in [
            (Stopped, "Starting", None, None),
            (Waiting, "NoState", None, None),
            (Failed, "NeedsLogin", None, None),
            (Starting, "Running", Some(Wait::Start), Some(Wait::Start)),
            (Running, "", Some(Wait::Start), Some(Wait::Start)),
            (Running, "NoState", Some(Wait::Connect), Some(Wait::Browser)),
            (Running, "Starting", Some(Wait::Connect), Some(Wait::Connect)),
            // Nobody may have asked for a login, so nothing waits.
            (Running, "NeedsLogin", None, Some(Wait::Browser)),
            (Running, "NeedsMachineAuth", None, None),
            (Running, "Stopped", None, None),
            (Running, "Running", None, None),
            (Running, "InUseOtherUser", None, None),
            (Running, "Something new", None, None),
        ] {
            for (link, expected) in [("", without), (LINK, with)] {
                let mut account = account("a1", process, state, link);
                assert_eq!(Wait::of(&account), expected, "{process:?} {state} {link}");
                // Nothing but this says that the server does not answer.
                assert_ne!(expected, Some(Wait::Server));
                account.control_problem = Some(ControlProblem::default());
                let is_server = Wait::of(&account) == Some(Wait::Server);
                let waits = process == Running && matches!(state, "" | "NoState" | "NeedsLogin" | "Starting");
                assert_eq!(is_server, waits, "{process:?} {state} {link}");
            }
        }
    }

    #[test]
    fn only_the_layer_lets_us_say_that_the_server_does_not_answer() {
        for (language, server) in [("en", "server"), ("ru", "ервер")] {
            let i18n = I18n::new(Some(language));
            for wait in [Wait::Start, Wait::Connect, Wait::Browser, Wait::Server] {
                let (title, info) = wait.texts();
                let title = i18n.t(title);
                assert_eq!(title.contains(server), wait == Wait::Server, "{title}");
                assert!(title.chars().count() <= 60 && !title.ends_with('.'), "{title}");
                assert!(i18n.t(info).chars().count() > 60, "{title}");
            }
            for wait in [Wait::Connect, Wait::Browser, Wait::Server] {
                let info = i18n.t(wait.texts().1);
                assert!(["zapret", "VPN", "tailscaled"].iter().all(|word| info.contains(word)), "{info}");
            }
        }
    }

    #[test]
    fn takes_long_after_a_while() {
        let mut timer = Timer::default();
        let connecting = account("a1", Process::Running, "Starting", "");
        assert_eq!(timer.update(100.0, Some(&connecting)), Some((Wait::Connect, LONG)));
        assert_eq!(timer.update(105.0, Some(&connecting)), Some((Wait::Connect, LONG - 5.0)));
        assert_eq!(timer.update(100.0 + LONG, Some(&connecting)), Some((Wait::Connect, 0.0)));
        assert_eq!(timer.update(500.0, Some(&connecting)), Some((Wait::Connect, 0.0)));
        // Something else about the same account changes nothing.
        let same = Account { problem: "why".into(), name: "New name".into(), ..connecting };
        assert_eq!(timer.update(501.0, Some(&same)), Some((Wait::Connect, 0.0)));
        // The layer has waited before it says this.
        let server = Account { control_problem: Some(ControlProblem::default()), ..same };
        assert_eq!(timer.update(502.0, Some(&server)), Some((Wait::Server, 0.0)));
        assert_eq!(Timer::default().update(1.0, Some(&server)), Some((Wait::Server, 0.0)));
    }

    #[test]
    fn begins_again_if_the_state_or_the_account_changes() {
        let connecting = account("a1", Process::Running, "Starting", "");
        let browser = account("a1", Process::Running, "NeedsLogin", LINK);
        let connected = account("a1", Process::Running, "Running", "");
        for between in [
            None, // the layer is gone
            Some(&connected),
            Some(&account("a2", Process::Running, "Starting", "")),
            Some(&account("a1", Process::Running, "NoState", "")),
            Some(&browser),
        ] {
            let mut timer = Timer::default();
            timer.update(0.0, Some(&connecting));
            let other = timer.update(30.0, between);
            assert!(other.is_none_or(|(_, left)| left == LONG), "{between:?}: {other:?}");
            assert_eq!(timer.update(31.0, Some(&connecting)), Some((Wait::Connect, LONG)), "{between:?}");
        }
        // Another link is another login.
        let mut timer = Timer::default();
        timer.update(0.0, Some(&browser));
        let other = account("a1", Process::Running, "NeedsLogin", "https://login.example/a/2");
        assert_eq!(timer.update(30.0, Some(&other)), Some((Wait::Browser, LONG)));
        assert_eq!(timer.update(60.0, Some(&other)), Some((Wait::Browser, 0.0)));
    }
}
