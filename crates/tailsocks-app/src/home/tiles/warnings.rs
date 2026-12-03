//! What the user must know about an account. No layout can hide it.

use tailsocks_backend::diagnostics::Health;
use tailsocks_backend::protocol::ControlProblem;
use tailsocks_backend::{Account, Link, Process};

use super::{Command, Home, Kill, exit_name, kill};
use crate::design::Tone;
use crate::screens::exit_nodes::{self, Selected};
use crate::screens::managed::words as managed;
use crate::screens::protection::GUARD;
use crate::screens::{control, health, lan, nodes, protection, reach};
use crate::ui::Page;

/// Something that the user must know. No layout can hide it.
#[derive(Clone, Debug, PartialEq)]
pub struct Warning {
    pub tone: Tone,
    pub title: String,
    pub text: String,
    /// In the words of the layer or of tailscaled.
    pub reason: String,
    pub button: Option<(String, Command)>,
    /// How many others it stands for.
    pub more: usize,
}

/// Lower is worse. What is not known may be bad.
pub fn rank(tone: Tone) -> u8 {
    match tone {
        Tone::Bad => 0,
        Tone::Warn => 1,
        Tone::Unknown => 2,
        _ => 3,
    }
}

/// Everything that is wrong with an account, in one line until it is opened.
#[derive(Clone, Debug, PartialEq)]
pub struct Alert<'a> {
    pub account: &'a Account,
    /// Never empty, the worst first.
    pub warnings: Vec<Warning>,
}

impl Alert<'_> {
    pub fn worst(&self) -> &Warning {
        &self.warnings[0]
    }

    /// How many there are besides the worst one.
    pub fn more(&self) -> usize {
        self.warnings.len() - 1 + self.warnings.iter().map(|warning| warning.more).sum::<usize>()
    }
}

/// What the one line above the page says until it is opened.
#[derive(Debug, PartialEq)]
pub struct Summary<'a> {
    pub tone: Tone,
    /// The account's, or `None` for what is about none.
    pub account: Option<&'a Account>,
    pub title: &'a str,
    /// How many there are besides this one.
    pub more: usize,
}

/// The worst of everything. `alerts` are those of [`Home::alerts`], and
/// `others` are about no account. Between equal ones, those come first.
pub fn summary<'a>(alerts: &'a [Alert], others: &'a [(Tone, String)]) -> Option<Summary<'a>> {
    let count = alerts.iter().map(|alert| alert.more() + 1).sum::<usize>() + others.len();
    let alerts = alerts.iter().map(|alert| (alert.worst().tone, Some(alert.account), alert.worst().title.as_str()));
    let others = others.iter().map(|(tone, title)| (*tone, None, title.as_str()));
    let (tone, account, title) = alerts.chain(others).min_by_key(|(tone, ..)| rank(*tone))?;
    Some(Summary { tone, account, title, more: count - 1 })
}

/// tailscaled's warnings that the kill switch blocks, and that it has asked for
/// names directly.
const GUARD_DNS: &str = "tailsocks-exit-guard-dns";

/// The layer has made this problem from the warning, so only one of them is
/// needed. Without a reason the warning says more. One about the login would
/// even say that the user is logged out, see `controlstate.go`.
fn is_same(health: &Health, problem: &ControlProblem) -> bool {
    let codes = ["not-in-map-poll", "mapresponse-timeout", "login-state", "tailsocks-login-unconfirmed"];
    !problem.reason.is_empty() && codes.contains(&health.code.as_str())
}

/// Those that are not empty, below each other.
fn rows(texts: &[&str]) -> String {
    texts.iter().filter(|text| !text.is_empty()).copied().collect::<Vec<_>>().join("\n")
}

/// An older problem that the first one of `protection` would hide.
fn has_direct_dns(account: &Account) -> bool {
    protection::kill_switch(account, true).iter().any(|(id, _)| *id == "protection-kill-direct-dns")
}

impl<'a> Home<'a> {
    /// There is more to say than the state.
    pub fn needs_attention(&self, account: &Account) -> bool {
        self.warnings(account).iter().any(|warning| warning.tone != Tone::Info)
    }

    /// All warnings of an account. `None` if there are none.
    pub fn alert(&self, account: &'a Account) -> Option<Alert<'a>> {
        let mut warnings = self.warnings(account);
        warnings.sort_by_key(|warning| rank(warning.tone));
        (!warnings.is_empty()).then_some(Alert { account, warnings })
    }

    /// Those of all accounts, the one with the worst warning first. Equal ones
    /// keep their `order`, which is of the IDs.
    pub fn alerts(&self, order: &[&str]) -> Vec<Alert<'a>> {
        let mut all: Vec<_> = order.iter().filter_map(|id| self.alert(self.account(id)?)).collect();
        all.sort_by_key(|alert| rank(alert.worst().tone));
        all
    }

    /// Without the layer there are none: they may be old, and the page already
    /// says that nothing is known.
    pub fn warnings(&self, account: &Account) -> Vec<Warning> {
        if self.is_current() { self.known(account, false) } else { Vec::new() }
    }

    /// The same for the page of the accounts, with everything that is known:
    /// no warning stands for others, and no button leads to that page. Without
    /// the layer they say what was, and whether it still is, is unknown.
    pub fn details(&self, account: &'a Account) -> Option<Alert<'a>> {
        let mut warnings = self.known(account, true);
        warnings.sort_by_key(|warning| rank(warning.tone));
        if !self.is_current() {
            for warning in &mut warnings {
                (warning.tone, warning.button) = (Tone::Unknown, None);
                warning.title = self.named("home-was", &warning.title);
            }
        }
        (!warnings.is_empty()).then_some(Alert { account, warnings })
    }

    /// As if the snapshot were current. `every` is for [`Home::details`].
    fn known(&self, a: &Account, every: bool) -> Vec<Warning> {
        let mut all = Vec::new();
        let open = |id: &str, page| Some((self.t(id), Command::Open { page, account: Some(a.id.clone()) }));
        let to_exit = || open("home-choose-exit", Page::ExitNodes);
        let to_accounts = || open("home-open-accounts", Page::Accounts).filter(|_| !every);
        // What tailscaled says about the same as a warning of ours.
        let same = |code: &str| a.health.iter().find(|h| every && h.code == code);
        let lasts = |h: &Health| health::lasts(self.i18n, h.since).unwrap_or_default();
        let warn = |title: String, text: &str, button| Warning {
            tone: Tone::Warn,
            title,
            text: self.t(text),
            reason: String::new(),
            button,
            more: 0,
        };
        let (kill, ready, exit) = (kill(a), nodes::not_ready(a).is_none(), exit_nodes::selected(a));
        let gone = matches!(exit, Selected::Offline(_) | Selected::NotOffered(_) | Selected::Missing(_));
        if kill == Kill::Blocking {
            let title = match exit {
                Selected::None => self.t("home-kill-no-route"),
                _ => self.named("home-warn-blocked", exit_name(a)),
            };
            let mut blocked = warn(title, "home-warn-blocked-text", to_exit());
            if every {
                blocked.text = rows(&[&blocked.text, &self.t("home-warn-blocked-advice")]);
                blocked.reason = same(GUARD).map_or_else(String::new, lasts);
            }
            all.push(blocked);
        } else if ready && gone {
            let text = if kill == Kill::Off { "home-warn-gone-open" } else { "home-warn-gone-kill" };
            all.push(warn(self.named("home-exit-gone", exit_name(a)), text, to_exit()));
        } else if ready && kill == Kill::NoExit {
            all.push(warn(self.t("home-warn-no-exit"), "protection-kill-no-exit", to_exit()));
        }
        if let Some(direct) = &a.exit_direct {
            // None is selected, so nothing above says that it goes direct.
            let name = if direct.name.is_empty() { &direct.node } else { &direct.name };
            let mut waits = warn(self.named("home-exit-waits", name), "home-exit-waits-text", to_exit());
            waits.reason = direct.problem.clone();
            all.push(waits);
        }
        let direct_dns = has_direct_dns(a);
        if direct_dns {
            let mut dns = warn(self.t("home-kill-dns"), "protection-kill-direct-dns", to_exit());
            if let Some(health) = same(GUARD_DNS) {
                dns.text = rows(&[&dns.text, &health::texts(self.i18n, health).1]);
                dns.reason = lasts(health);
            }
            all.push(dns);
        }
        if kill == Kill::Unknown && (ready || a.process == Process::Failed) {
            let unknown = warn(self.t("home-kill-unknown"), "protection-kill-unknown", None);
            all.push(Warning { tone: Tone::Unknown, ..unknown });
        }
        if !a.problem.is_empty() || matches!(a.process, Process::Waiting | Process::Failed) {
            // The state can still be a good one, for example "Connected".
            let (tone, state) = self.last_state(a);
            // With all details it is right below the state.
            let title = if tone == Tone::Bad && !every { state } else { self.t("home-warn-problem") };
            let full = Some(self.state_text(a, false).1).filter(|full| tone == Tone::Bad && *full != title);
            let text = full.unwrap_or_default();
            let reason = crate::reasons::all(self.i18n, &a.problem_code, &a.problem);
            all.push(Warning { tone: Tone::Bad, title, text, reason, button: to_accounts(), more: 0 });
        }
        let unreachable = a.control_problem.as_ref().filter(|_| control::unreachable(&Link::Connected, a));
        if let Some(problem) = unreachable {
            let text = if problem.network_works { "control-network-works" } else { "control-network-down" };
            let mut warning = warn(self.t("control-state-unreachable"), text, to_accounts());
            warning.reason = problem.reason.clone();
            // It also stands for what tailscaled says about this.
            let others = a.health.iter().filter(|h| is_same(h, problem)).map(health::tone);
            warning.tone = others.chain([Tone::Warn]).min_by_key(|tone| rank(*tone)).unwrap_or(Tone::Warn);
            if every {
                let lasts = control::lasts(self.i18n, problem);
                warning.text = rows(&[&lasts, &warning.text, &self.t("control-try")]);
                warning.button = open("control-open-settings", Page::Settings);
                if !problem.reason.is_empty() {
                    let reason = [("reason", problem.reason.as_str().into())];
                    warning.reason = self.i18n.tf("control-reason", &reason);
                }
            }
            all.push(warning);
        }
        if let Some(stopped) = &a.reach_stopped {
            let warning = warn(self.t("reach-stopped"), "reach-stopped-start", to_accounts());
            let reason = crate::reasons::all(self.i18n, &stopped.reason_code, &stopped.reason);
            all.push(Warning { tone: Tone::Bad, reason, ..warning });
            if !stopped.not_saved.is_empty() {
                let warning = warn(self.t("home-warn-stop-not-saved"), "reach-stopped-not-saved", to_accounts());
                let reason = crate::reasons::all(self.i18n, &stopped.not_saved_code, &stopped.not_saved);
                all.push(Warning { tone: Tone::Bad, reason, ..warning });
            }
        }
        if let (Some(id), Some(reach)) = (reach::message(a), &a.reach) {
            let text = match id {
                "reach-not-applied" => "home-reach-not-applied",
                "reach-all-closed" => "home-reach-all-closed",
                _ => "home-reach-may-be-open",
            };
            let warning = warn(self.t("reach-title"), text, open("home-open-settings", Page::Settings));
            let reason = crate::reasons::all(self.i18n, &reach.reason_code, &reach.reason);
            all.push(Warning { tone: Tone::Bad, reason, ..warning });
        }
        let lan_closed = lan::closed(self.i18n, a);
        if let Some((text, reason)) = &lan_closed {
            let setting = Command::FindSetting { title: "lan-title", account: a.id.clone() };
            let warning =
                warn(self.t("lan-warning"), "lan-warning-text", Some((self.t("home-open-settings"), setting)));
            all.push(Warning { text: rows(&[text, &warning.text]), reason: reason.clone(), ..warning });
        }
        if let Some((tone, [title, text, reason])) = managed::warning(self.i18n, a) {
            let setting = Command::FindSetting { title: managed::TITLE, account: a.id.clone() };
            let button = Some((self.t("home-open-settings"), setting));
            all.push(Warning { tone, title, text, reason, button, more: 0 });
        }
        // Those above already say what tailscaled says about the same.
        let others = a.health.iter().filter(|health| match health.code.as_str() {
            GUARD => kill != Kill::Blocking,
            GUARD_DNS => !direct_dns,
            lan::CLOSED => lan_closed.is_none(),
            _ => unreachable.is_none_or(|problem| !is_same(health, problem)),
        });
        let others: Vec<_> = others.collect();
        if every {
            all.extend(others.into_iter().map(|health| {
                let (title, text) = health::texts(self.i18n, health);
                let (tone, reason) = (health::tone(health), lasts(health));
                Warning { tone, title, text, reason, button: None, more: 0 }
            }));
        } else if let Some(worst) = others.first() {
            let (title, reason) = health::texts(self.i18n, worst);
            let tone = health::tone(worst);
            let more = others.len() - 1;
            let text = if more > 0 { self.count("home-warn-more", more) } else { String::new() };
            let button = open("home-open-diagnostics", Page::Diagnostics);
            all.push(Warning { tone, title, text, reason, button, more });
        }
        all
    }
}

#[cfg(test)]
mod tests {
    use std::slice::from_ref;

    use tailsocks_backend::protocol::{ExitDirect, KillSwitch, Lan, LanState, Reach, ReachStopped};

    use super::super::SystemProxy;
    use super::super::testing::{LOST, account, in_state, protected, warnings, with};
    use super::*;
    use crate::home::layout::Kind;

    #[test]
    fn warns_about_everything_that_the_user_must_know() {
        assert!(warnings(&account()).is_empty());
        let titles = |account: &Account| warnings(account).into_iter().map(|w| w.title).collect::<Vec<_>>();
        let exit = |account: &Account| warnings(account).remove(0).button.unwrap().1;
        let to_exit = Command::Open { page: Page::ExitNodes, account: Some("a1".into()) };

        let guard = Health { code: "tailsocks-exit-guard".into(), severity: "high".into(), ..Health::default() };
        let blocking = KillSwitch { blocking: true, direct_dns: true };
        let blocked = Account { health: vec![guard.clone()], ..protected(blocking) };
        assert_eq!(titles(&blocked), ["There is no route through berlin", "Names were looked up directly"]);
        assert_eq!(exit(&blocked), to_exit);
        let (tone, state) = with(Link::Connected, &[], &SystemProxy::Off, |home| home.state(&blocked));
        assert_eq!((tone, state.as_str()), (Tone::Warn, "Kill switch is blocking"));

        let mut gone = account();
        gone.peers[0].online = false;
        assert_eq!((titles(&gone), exit(&gone)), (vec!["berlin is not available".to_owned()], to_exit.clone()));
        let direct = ExitDirect {
            node: "nB".into(),
            name: "berlin".into(),
            problem: "no answer".into(),
            ..ExitDirect::default()
        };
        let waits = Account { exit_node: String::new(), exit_direct: Some(direct), ..account() };
        assert_eq!((titles(&waits), exit(&waits)), (vec!["Direct until berlin is back".to_owned()], to_exit.clone()));
        assert_eq!(warnings(&waits)[0].reason, "no answer");
        let no_exit = Account { exit_node: String::new(), ..protected(KillSwitch::default()) };
        assert_eq!((titles(&no_exit).len(), exit(&no_exit)), (1, to_exit));
        let unknown = warnings(&Account { kill_switch: None, ..protected(KillSwitch::default()) });
        assert_eq!(unknown.iter().map(|w| w.tone).collect::<Vec<_>>(), [Tone::Unknown]);

        for (account, reason) in [
            (Account { problem: "the port is in use".into(), ..in_state(Process::Waiting, "") }, "the port is in use"),
            (
                Account {
                    control_problem: Some(ControlProblem { reason: "refused".into(), ..ControlProblem::default() }),
                    ..account()
                },
                "refused",
            ),
            (
                Account {
                    reach_stopped: Some(ReachStopped {
                        reason: "no space".into(),
                        not_saved: "still none".into(),
                        ..ReachStopped::default()
                    }),
                    ..in_state(Process::Stopped, "")
                },
                "no space",
            ),
            (
                Account {
                    reach: Some(Reach { state: "new".into(), reason: "read-only".into(), ..Reach::default() }),
                    ..account()
                },
                "read-only",
            ),
        ] {
            let all = warnings(&account);
            assert!(all.iter().any(|w| w.reason == reason && w.button.is_some()), "{reason}: {all:?}");
            assert!(all.iter().all(|w| !w.title.is_empty()), "{all:?}");
        }
        let ru = crate::i18n::I18n::new(Some("ru"));
        let coded = Account {
            reach_stopped: Some(ReachStopped {
                reason: "reach failed".into(),
                reason_code: "reach_write".into(),
                not_saved: "save failed".into(),
                not_saved_code: "stop_save".into(),
            }),
            reach: Some(Reach { state: "may_be_open".into(), reason: "disk full".into(), reason_code: "disk".into() }),
            ..in_state(Process::Stopped, "")
        };
        let view = tailsocks_backend::View { link: Link::Connected, ..tailsocks_backend::View::default() };
        let home = Home { view: &view, i18n: &ru, system_proxy: &SystemProxy::Off };
        let all = home.details(&coded).unwrap().warnings;
        for want in [
            "Не удаётся записать файл настроек доступа для tailnet\nreach failed",
            "Не удалось сохранить остановку аккаунта\nsave failed",
            "На диске нет места\ndisk full",
        ] {
            assert!(all.iter().any(|w| w.reason == want), "{want:?}: {all:?}");
        }
        assert_eq!(warnings(&in_state(Process::Failed, ""))[0].tone, Tone::Bad, "also without a reason");
    }

    /// It closes by itself, so the user must see it without looking for it.
    #[test]
    fn says_that_the_proxies_are_closed_to_the_local_network() {
        let with = |state: &str, why: &str| {
            let state =
                LanState { state: state.into(), why: why.into(), reason: "words".into(), ..LanState::default() };
            let health = Health { code: lan::CLOSED.into(), title: "theirs".into(), ..Health::default() };
            let lan = Some(Lan { addresses: vec![state], ..Lan::default() });
            warnings(&Account { lan, health: vec![health], ..account() })
        };
        for why in ["sleep", "address", "restarted", "new"] {
            let all = with("closed", why);
            assert_eq!((all.len(), all[0].tone, all[0].reason.as_str()), (1, Tone::Warn, "words"), "{why}: {all:?}");
            assert!(matches!(&all[0].button, Some((_, Command::FindSetting { title: "lan-title", .. }))));
        }
        // Nothing of ours, so what tailscaled says is not hidden.
        for (state, why) in [("open", ""), ("unknown", ""), ("closed", "stopped")] {
            let all = with(state, why);
            assert_eq!(all.iter().map(|w| w.title.as_str()).collect::<Vec<_>>(), ["theirs"], "{state} {why}");
        }
    }

    /// Also if the account does not run, and if the feature is hidden.
    #[test]
    fn says_that_this_computer_can_be_managed() {
        use tailsocks_backend::protocol::Managed;

        for paired in [0, 2] {
            let managed = Some(Managed { state: "off".into(), paired, ..Managed::default() });
            for account in [account(), in_state(Process::Stopped, "")] {
                let all = warnings(&Account { managed: managed.clone(), ..account });
                let leads = |w: &Warning| matches!(&w.button, Some((_, Command::FindSetting { title, .. })) if *title == managed::TITLE);
                assert_eq!(all.iter().filter(|w| leads(w)).count(), usize::from(paired > 0), "{all:?}");
            }
        }
    }

    #[test]
    fn the_worst_of_tailscaleds_warnings_is_enough() {
        let health = |code: &str, severity: &str| Health {
            code: code.into(),
            severity: severity.into(),
            title: code.into(),
            text: "why".into(),
            ..Health::default()
        };
        for (severity, tone, attention) in [
            ("high", Tone::Bad, true),
            ("new", Tone::Bad, true),
            ("medium", Tone::Warn, true),
            ("low", Tone::Info, false),
        ] {
            let account = Account { health: vec![health("x1", severity), health("x2", "low")], ..account() };
            let all = warnings(&account);
            assert_eq!((all.len(), all[0].tone), (1, tone));
            assert_eq!((all[0].title.as_str(), all[0].reason.as_str()), ("x1", "why"));
            assert!(all[0].text.contains('1'), "{}", all[0].text);
            with(Link::Connected, from_ref(&account), &SystemProxy::Off, |home| {
                assert_eq!(home.needs_attention(&account), attention);
                let diagnostics = home.content(Kind::Diagnostics, None).unwrap();
                let expected =
                    if attention { (Tone::Warn, "Home · x1") } else { (Tone::Plain, "Of the running accounts") };
                assert_eq!((diagnostics.tone, diagnostics.detail.as_str()), expected);
            });
        }
    }

    #[test]
    fn the_worst_warning_comes_first_and_none_is_lost() {
        let health = |severity: &str| Health { severity: severity.into(), ..Health::default() };
        let unreachable = Some(ControlProblem::default());
        let account = |id: &str, a: Account| Account { id: id.into(), name: id.into(), ..a };
        let blocking = protected(KillSwitch { blocking: true, direct_dns: true });
        let many = Account { control_problem: unreachable.clone(), health: vec![health("high"); 3], ..blocking };
        let all = [
            account("fine", super::tests::account()),
            account("info", Account { health: vec![health("low")], ..super::tests::account() }),
            account("unknown", Account { kill_switch: None, ..protected(KillSwitch::default()) }),
            account("warn", Account { control_problem: unreachable, ..super::tests::account() }),
            account("many", many),
            account("failed", in_state(Process::Failed, "")),
        ];
        with(Link::Connected, &all, &SystemProxy::Off, |home| {
            let ids: Vec<&str> = all.iter().map(|a| a.id.as_str()).collect();
            let order = |ids: &[&str]| home.alerts(ids).iter().map(|a| a.account.name.clone()).collect::<Vec<_>>();
            assert_eq!(order(&ids), ["many", "failed", "warn", "unknown", "info"]);
            let turned: Vec<&str> = ids.iter().rev().copied().collect();
            assert_eq!(order(&turned), ["failed", "many", "warn", "unknown", "info"], "equal ones keep their order");
            assert!(order(&["fine"]).is_empty() && order(&["gone"]).is_empty());

            let many = home.alert(&all[4]).unwrap();
            let tones: Vec<_> = many.warnings.iter().map(|w| w.tone).collect();
            assert_eq!(tones, [Tone::Bad, Tone::Warn, Tone::Warn, Tone::Warn]);
            assert_eq!(many.warnings.len(), home.warnings(&all[4]).len());
            // The two other ones of tailscaled are counted too.
            assert_eq!((many.worst().tone, many.more()), (Tone::Bad, 5));
        });
    }

    #[test]
    fn one_line_stands_for_all_of_them() {
        let account = |id: &str, a: Account| Account { id: id.into(), ..a };
        let health = Health { severity: "low".into(), ..Health::default() };
        let many =
            Account { health: vec![health; 2], control_problem: Some(ControlProblem::default()), ..self::account() };
        let all = [account("many", many), account("failed", in_state(Process::Failed, ""))];
        with(Link::Connected, &all, &SystemProxy::Off, |home| {
            let alerts = home.alerts(&["many", "failed"]);
            // The control server, two of tailscaled, and the account that failed.
            let shown = |alerts: &[Alert], others: &[(Tone, String)]| {
                summary(alerts, others).map(|s| (s.tone, s.account.map(|a| a.id.clone()), s.title.to_owned(), s.more))
            };
            assert_eq!(shown(&[], &[]), None);
            let failed = || Some((Tone::Bad, Some("failed".to_owned()), "Does not work".to_owned(), 3));
            assert_eq!(shown(&alerts, &[]), failed());
            let other = |tone| [(tone, "Not saved".to_owned())];
            let (_, id, title, _) = shown(&alerts, &other(Tone::Bad)).unwrap();
            assert_eq!((id.as_deref(), title.as_str()), (Some("failed"), "Does not work"), "the account's is first");
            // The last one is about another account, and it is not as bad.
            let worse = shown(&alerts[1..], &other(Tone::Bad));
            assert_eq!(worse, Some((Tone::Bad, None, "Not saved".into(), 3)));
            assert_eq!(shown(&[], &other(Tone::Warn)), Some((Tone::Warn, None, "Not saved".into(), 0)));
        });
    }

    /// On the page of the accounts each warning is there with its details, and
    /// what tailscaled says about the same is not there a second time.
    #[test]
    fn every_warning_has_its_details_and_is_there_once() {
        let health = |code: &str, severity: &str| Health {
            code: code.into(),
            severity: severity.into(),
            title: format!("title of {code}"),
            text: format!("text of {code}"),
            since: 1000,
            ..Health::default()
        };
        let codes = ["not-in-map-poll", "mapresponse-timeout", "login-state", "tailsocks-login-unconfirmed"];
        let mut all = vec![health(GUARD, "high"), health(GUARD_DNS, "medium"), health("other", "high")];
        all.extend(codes.map(|code| health(code, "medium")));
        all.push(health("new", "low"));
        let problem = |reason: &str| Some(ControlProblem { reason: reason.into(), ..ControlProblem::default() });
        let account = Account {
            health: all,
            control_problem: problem("connection refused"),
            problem: "the port is in use".into(),
            ..protected(KillSwitch { blocking: true, direct_dns: true })
        };
        with(Link::Connected, from_ref(&account), &SystemProxy::Off, |home| {
            let found = home.details(&account).unwrap().warnings;
            let titles: Vec<&str> = found.iter().map(|warning| warning.title.as_str()).collect();
            let expected = [
                "There is a problem",
                "title of other",
                "There is no route through berlin",
                "Names were looked up directly",
                "The control server cannot be reached",
                "title of new",
            ];
            assert_eq!(titles, expected, "the worst ones first, and none twice");
            let blocked = &found[2];
            for text in ["The kill switch refuses", "wait a little", "choose another exit node", "device's address"] {
                assert!(blocked.text.contains(text), "{text}: {}", blocked.text);
            }
            let exit = Command::Open { page: Page::ExitNodes, account: Some("a1".into()) };
            assert_eq!(blocked.button.as_ref().map(|(_, command)| command), Some(&exit));
            assert!(found[3].text.lines().count() > 1, "{}", found[3].text);
            let server = &found[4];
            assert!(server.text.contains("check the internet") && server.reason.contains("connection refused"));
            assert_eq!((found[1].text.as_str(), found[1].more), ("text of other", 0));
            assert!(!found[1].reason.is_empty(), "since when");
            let pages = found.iter().filter_map(|warning| match warning.button.as_ref()?.1 {
                Command::Open { page, .. } => Some(page),
                _ => None,
            });
            let pages: Vec<Page> = pages.collect();
            assert_eq!(pages, [Page::ExitNodes, Page::ExitNodes, Page::Settings], "none to the page that this is");
            assert_eq!(home.alert(&account).unwrap().more(), expected.len() - 1, "the home page counts the same");

            // Without our own warning, tailscaled's is needed. Without a reason it says more.
            for control_problem in [None, problem("")] {
                let health = codes.map(|code| health(code, "high")).into();
                let account = Account { control_problem, health, ..self::account() };
                let found = home.details(&account).unwrap().warnings;
                let shown = |code: &str| found.iter().any(|warning| warning.text.contains(code));
                assert!(codes.iter().all(|code| shown(code)), "{found:?}");
            }
            // What it stands for can be worse than it is alone.
            let health = vec![health("not-in-map-poll", "high")];
            let account = Account { control_problem: problem("refused"), health, ..self::account() };
            let found = home.details(&account).unwrap().warnings;
            assert_eq!((found.len(), found[0].tone), (1, Tone::Bad));
            assert!(home.details(&self::account()).is_none());
        });
        for link in LOST {
            with(link, from_ref(&account), &SystemProxy::Off, |home| {
                let found = home.details(&account).unwrap().warnings;
                assert_eq!(found.len(), 6);
                assert!(found.iter().all(|w| w.tone == Tone::Unknown && w.button.is_none()), "{found:?}");
                assert!(found.iter().all(|w| w.title.starts_with("It was: ")), "{found:?}");
            });
        }
    }

    #[test]
    fn a_problem_of_a_connected_account_is_not_called_connected() {
        let all = warnings(&Account { problem: "the folder is read-only".into(), ..account() });
        assert_eq!((all.len(), all[0].title.as_str()), (1, "There is a problem"));
        assert_eq!((all[0].tone, all[0].reason.as_str()), (Tone::Bad, "the folder is read-only"));
    }
}
