//! Tailnet Lock as this device sees it. The only thing that can be done here
//! is to sign a device that waits for it. Everything else is only shown as the
//! command for it, and no secret can be entered anywhere.

use eframe::egui::{Label, RichText, Ui};
use tailsocks_backend::protocol::{Lock, LockDevice, LockKey};
use tailsocks_backend::{Account, Call, Process};

use super::super::page;
use super::Screen;
use super::edit::Action;
use super::rows::{self, Words};
use crate::design::Tone;
use crate::design::parts::{self, Group};
use crate::errors::Failure;
use crate::experimental::{self, Feature};
use crate::ui::{Cx, Job};

/// A longer name is cut off in a title. All of it is behind the "i" and in the
/// question.
const NAME: usize = 40;

#[derive(Default)]
pub struct Form {
    /// When it was drawn last. After another page it asks again.
    seen: Option<u64>,
    /// An answer is only shown as long as this stays the same: the process,
    /// its state and the ID of this device.
    basis: (u32, String, String),
    /// A device that was signed joins the others, so this asks again.
    peers: usize,
    again: bool,
    asked: Option<Job>,
    known: Option<Result<Lock, Failure>>,
    sign: Action,
    /// The device that is being signed, or was signed last.
    name: String,
    /// Asks whether to sign this one.
    asking: Option<LockDevice>,
}

pub fn ui(screen: &mut Screen, ui: &mut Ui, cx: &mut Cx, account: &Account) {
    screen.locks.entry(account.id.clone()).or_default().ui(ui, cx, account);
}

/// Why nothing can be known now.
fn unknown(cx: &Cx, account: &Account) -> Option<String> {
    let connected = account.process == Process::Running && account.state == "Running";
    rows::offline(cx).or_else(|| (!connected).then(|| cx.t("lock-connect")))
}

fn short(name: &str) -> String {
    let mut short: String = name.chars().take(NAME).collect();
    if short.len() < name.len() {
        short.push('…');
    }
    short
}

/// What signs a device, where the key is trusted. The second key is only known
/// for this device.
fn sign_command(node_key: &str, key: &str) -> String {
    format!("tailscale lock sign {node_key} {key}").trim_end().to_owned()
}

/// What is not possible here, as messages with their commands. They have
/// placeholders where a secret would be.
fn commands(lock: &Lock) -> Vec<(&'static str, String)> {
    let add = if lock.trusted || lock.key.is_empty() { "<trusted-key>" } else { lock.key.as_str() };
    match lock.state.as_str() {
        "on" => vec![
            ("lock-add", format!("tailscale lock add {add}")),
            ("lock-remove", "tailscale lock remove <trusted-key>".into()),
            ("lock-disable", "tailscale lock disable <disablement-secret>".into()),
        ],
        "off" => vec![("lock-init", "tailscale lock init --gen-disablements 10 <trusted-key>".into())],
        _ => vec![],
    }
}

/// The state, and the message that says more about it.
fn state(cx: &Cx, known: Option<&Result<Lock, Failure>>) -> (Tone, String, &'static str) {
    let (tone, line, more) = match known {
        None => return (Tone::Busy, cx.t("app-working"), ""),
        Some(Err(why)) => return (Tone::Unknown, why.reason(cx.i18n), ""),
        Some(Ok(lock)) => match lock.state.as_str() {
            "on" => (Tone::Good, "lock-on", ""),
            "off" => (Tone::Idle, "lock-off", "lock-off-hint"),
            "unavailable" => (Tone::Idle, "lock-unavailable", "lock-unavailable-hint"),
            _ => (Tone::Unknown, "lock-unclear", ""),
        },
    };
    (tone, cx.t(line), more)
}

/// Something with a button that copies it.
fn copy(group: &mut Group, cx: &Cx, words: &Words, text: &str) -> Option<String> {
    group.button(words.row(), &cx.t("devices-copy")).clicked().then(|| text.to_owned())
}

/// A device that is not let in. Its number makes the title another one for
/// each, also if several have the same name.
fn device(n: usize, device: &LockDevice) -> Words {
    let ips = device.ips.join(", ");
    let line = if ips.is_empty() { device.key.clone() } else { ips.clone() };
    let words = Words::named(format!("{}. {}", n + 1, short(&device.name))).line(line);
    words.more(&device.name).more(&ips).more(&device.key)
}

impl Form {
    fn update(&mut self, ui: &Ui, cx: &Cx, account: &Account) {
        let frame = ui.ctx().cumulative_frame_nr();
        let away = self.seen.replace(frame).is_some_and(|last| frame > last + 1);
        let id = account.node.as_ref().map_or_else(String::new, |node| node.id.clone());
        let basis = (account.pid, account.state.clone(), id);
        let ready = unknown(cx, account).is_none();
        if away || !ready || basis != self.basis {
            (self.asked, self.known, self.asking) = (None, None, None);
            self.basis = basis;
        }
        if self.sign.job.is_some() && !self.sign.busy() {
            // Also after an error: it may have been signed in spite of it.
            (self.asked, self.again) = (None, true);
        }
        if let Some(answer) = self.asked.as_ref().and_then(Job::take) {
            self.asked = None;
            let answer = answer.map_err(Failure::from);
            let read = |value| serde_json::from_value::<Lock>(value).map_err(|e| Failure::from(e.to_string()));
            self.known = Some(answer.and_then(read));
        }
        self.again |= std::mem::replace(&mut self.peers, account.peers.len()) != account.peers.len();
        if ready && self.asked.is_none() && (self.known.is_none() || self.again) {
            self.again = false;
            self.asked = Some(cx.call(ui, Call::Lock { id: account.id.clone() }));
        }
    }

    fn ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        self.update(ui, cx, account);
        let why = unknown(cx, account);
        let (tone, line, more) = match &why {
            Some(why) => (Tone::Unknown, why.clone(), ""),
            None => state(cx, self.known.as_ref()),
        };
        let mut words = Words::new(cx, "lock-state", &["lock-state-hint"]).state(tone, line);
        if !more.is_empty() {
            words = words.more(&cx.t(more));
        }
        let can = why.is_none() && self.asked.is_none();
        let again = cx.t("lock-again");
        if rows::group(ui, cx, "", false, |group| group.button_if(can, words.row(), &again).clicked()) {
            self.again = true;
            ui.ctx().request_repaint();
        }

        let busy = self.sign.busy();
        rows::result(ui, cx, "lock", busy.then_some("lock-signing"), &self.sign.error);
        if self.sign.answer.is_some() {
            let name = [("name", short(&self.name).into())];
            let words = Words::named(cx.i18n.tf("lock-signed", &name)).line(cx.t("lock-signed-line"));
            rows::problem(ui, cx, "signed", &words);
        }
        if let Some(Ok(lock)) = self.known.clone() {
            let mut copied = this_device(ui, cx, &lock);
            if lock.state == "on" {
                copied = copied.or(keys(ui, cx, &lock.keys));
                copied = copied.or(self.waiting(ui, cx, &lock, busy));
                copied = copied.or(refused(ui, cx, &lock));
            }
            copied = copied.or(commands_ui(ui, cx, &lock));
            if let Some(text) = copied {
                ui.copy_text(text);
            }
            self.question(ui, cx, account, &lock, busy);
        }
    }

    /// Those that can be signed. Returns what to copy.
    fn waiting(&mut self, ui: &mut Ui, cx: &Cx, lock: &Lock, busy: bool) -> Option<String> {
        parts::gap(ui);
        let (mut copied, mut asking) = (None, None);
        // Otherwise there is the command, as without a trusted key.
        let signs = lock.trusted && experimental::shown(ui, cx, Feature::LockSign, false);
        rows::group(ui, cx, "lock-waiting", false, |group| {
            if lock.waiting.is_empty() {
                group.fact(Words::new(cx, "lock-waiting-none", &[]).row());
            } else if !lock.trusted {
                group.fact(Words::new(cx, "lock-not-signer", &["lock-not-signer-hint"]).row());
            }
            for (n, waits) in lock.waiting.iter().enumerate() {
                let words = device(n, waits);
                if !signs {
                    copied = copied.take().or(copy(group, cx, &words, &sign_command(&waits.key, "")));
                } else if group.button_if(!busy, words.row(), &cx.t("lock-ask")).clicked() {
                    asking = Some(waits.clone());
                }
            }
        });
        if asking.is_some() {
            self.asking = asking;
        }
        copied
    }

    fn question(&mut self, ui: &Ui, cx: &Cx, account: &Account, lock: &Lock, busy: bool) {
        let Some(device) = self.asking.clone() else { return };
        // The list may have changed since the click.
        let waits = lock.trusted && lock.waiting.contains(&device);
        let question = page::Question {
            id: &format!("lock-sign {}", account.id),
            title: &cx.i18n.tf("lock-question", &[("name", short(&device.name).into())]),
            yes: &cx.t("lock-sign"),
            cancel: &cx.t("settings-cancel"),
            can: waits && !busy,
        };
        let answer = question.ask(ui.ctx(), &page::tokens(ui.ctx(), cx), |ui| {
            if !waits {
                page::bad(ui, cx, &cx.t("lock-question-changed"));
            }
            for text in [device.name.clone(), device.ips.join(", ")] {
                ui.add(Label::new(text).wrap());
            }
            ui.add(Label::new(RichText::new(&device.key).monospace()).wrap());
            for text in ["lock-question-means", "lock-question-check"] {
                ui.add_space(4.0);
                ui.add(Label::new(cx.t(text)).wrap());
            }
        });
        if let Some(yes) = answer {
            self.asking = None;
            if yes {
                self.name = device.name;
                self.sign.send(ui, cx, Call::LockSign { id: account.id.clone(), node: device.id, key: device.key });
            }
        }
    }
}

/// Returns what to copy, like the next ones.
fn this_device(ui: &mut Ui, cx: &Cx, lock: &Lock) -> Option<String> {
    parts::gap(ui);
    let mut copied = None;
    rows::group(ui, cx, "lock-device", false, |group| {
        if lock.state == "on" {
            let (tone, line) = match (lock.signed, lock.trusted) {
                (false, _) => (Tone::Bad, "lock-locked-out"),
                (true, true) => (Tone::Good, "lock-can-sign"),
                (true, false) => (Tone::Good, "lock-is-signed"),
            };
            group.fact(Words::new(cx, "lock-self", &[]).state(tone, cx.t(line)).row());
        }
        if lock.key.is_empty() {
            group.fact(Words::new(cx, "lock-key", &["lock-key-hint"]).line(cx.t("lock-no-key")).row());
        } else {
            let words = Words::new(cx, "lock-key", &["lock-key-hint"]).line(lock.key.clone());
            copied = copy(group, cx, &words, &lock.key);
        }
        if lock.state == "on" && !lock.signed && !lock.key.is_empty() && !lock.node_key.is_empty() {
            let command = sign_command(&lock.node_key, &lock.key);
            let words = Words::new(cx, "lock-sign-me", &["lock-sign-me-hint"]).line(command.clone());
            copied = copied.take().or(copy(group, cx, &words, &command));
        }
    });
    copied
}

fn keys(ui: &mut Ui, cx: &Cx, all: &[LockKey]) -> Option<String> {
    parts::gap(ui);
    let mut copied = None;
    rows::group(ui, cx, "lock-keys", false, |group| {
        for (n, key) in all.iter().enumerate() {
            let number = |id: &str, n: usize| cx.i18n.tf(id, &[("count", (n as i64).into())]);
            let whose = match (key.own, key.auth) {
                (true, _) => "lock-keys-own",
                (false, true) => "lock-keys-auth",
                (false, false) => "lock-keys-device",
            };
            let words = Words::named(number("lock-keys-title", n + 1)).line(cx.t(whose));
            let words = words.more(&key.key).more(&number("lock-keys-votes", key.votes as usize));
            copied = copied.take().or(copy(group, cx, &words, &key.key));
        }
    });
    copied
}

fn refused(ui: &mut Ui, cx: &Cx, lock: &Lock) -> Option<String> {
    let mut copied = None;
    if !lock.refused.is_empty() {
        parts::gap(ui);
        rows::group(ui, cx, "lock-refused", false, |group| {
            group.fact(Words::new(cx, "lock-refused-why", &["lock-refused-hint"]).row());
            for (n, other) in lock.refused.iter().enumerate() {
                copied = copied.take().or(copy(group, cx, &device(n, other), &other.key));
            }
        });
    }
    if lock.more > 0 {
        let more = cx.i18n.tf("lock-more", &[("count", i64::from(lock.more).into())]);
        rows::problem(ui, cx, "more", &Words::named(more));
    }
    copied
}

fn commands_ui(ui: &mut Ui, cx: &Cx, lock: &Lock) -> Option<String> {
    let all = commands(lock);
    if all.is_empty() {
        return None;
    }
    parts::gap(ui);
    let mut copied = None;
    rows::group(ui, cx, "lock-commands", false, |group| {
        group.fact(Words::new(cx, "lock-commands-where", &["lock-commands-hint"]).row());
        for (title, command) in &all {
            let words = Words::new(cx, title, &[]).line(command.clone());
            copied = copied.take().or(copy(group, cx, &words, command));
        }
    });
    copied
}

#[cfg(test)]
mod tests {
    use serde_json::{Value, json, to_value};
    use tailsocks_backend::{Error, Link};

    use super::super::super::nodes::testing::{Window, account};
    use super::*;

    fn node_key(end: &str) -> String {
        format!("nodekey:{}{end}", "12".repeat(31))
    }

    fn on(trusted: bool) -> Value {
        json!({
            "state": "on", "key": format!("tlpub:{}", "ab".repeat(32)), "node_key": node_key("00"),
            "signed": true, "trusted": trusted,
            "keys": [{"key": "tlpub:01", "votes": 1, "own": trusted}, {"key": "tlpub:02", "votes": 2, "auth_key": true}],
            "waiting": [
                {"id": "nNew", "name": "new.example.ts.net", "ips": ["100.64.0.7"], "key": node_key("01")},
                {"id": "nSame", "name": "new.example.ts.net", "key": node_key("02")},
            ],
            "refused": [{"id": "nOld", "name": "old.example.ts.net", "key": node_key("03")}],
        })
    }

    fn window(answers: Vec<Result<Value, Error>>) -> Window {
        let mut window = Window::new(vec![account(1)]);
        window.size = eframe::egui::vec2(536.0, 2000.0);
        *window.fake.answers.lock().unwrap() = answers;
        window
    }

    fn calls(window: &Window) -> Vec<Value> {
        window.fake.calls.lock().unwrap().iter().map(|call| to_value(call).unwrap()).collect()
    }

    fn asks(window: &Window) -> usize {
        calls(window).iter().filter(|call| call["method"] == "account.lock").count()
    }

    fn signs(window: &Window) -> Vec<Value> {
        calls(window).into_iter().filter(|call| call["method"] == "account.lock_sign").collect()
    }

    fn draw(form: &mut Form) -> impl FnMut(&mut Ui, &mut Cx) {
        move |ui: &mut Ui, cx: &mut Cx| {
            let view = cx.view;
            form.ui(ui, cx, &view.snapshot.accounts[0]);
        }
    }

    #[test]
    fn signing_asks_first_with_the_whole_key() {
        let (mut form, mut window) = (Form::default(), window(vec![Ok(on(true))]));
        let mut draw = draw(&mut form);
        window.click_named("Sign…: 2. new.example.ts.net", &mut draw);
        assert!(window.shows("Sign “new.example.ts.net”?") && window.shows(&node_key("02")), "{:?}", window.texts());
        assert!(window.shows(&window.i18n.t("lock-question-means")) && signs(&window).is_empty());
        window.click("Cancel", &mut draw);
        assert!(!window.shows("Sign “new") && signs(&window).is_empty());

        window.fake.answers.lock().unwrap().extend([Ok(json!({})), Ok(on(true))]);
        window.click_named("Sign…: 1. new.example.ts.net", &mut draw);
        window.click("Sign", &mut draw);
        let params = json!({"id": "a1", "node": "nNew", "key": node_key("01")});
        assert_eq!(signs(&window), [json!({"method": "account.lock_sign", "params": params})]);
        // The list is still what tailscaled says.
        assert!(window.shows("“new.example.ts.net”") && window.shows("1. new.example.ts.net"));
        assert_eq!(asks(&window), 2);
    }

    /// With the switch off there is only the command, as without a trusted
    /// key. A question that is open stays.
    #[test]
    fn signing_here_needs_its_switch() {
        let (mut form, mut window) = (Form::default(), window(vec![Ok(on(true))]));
        let sign = "Sign…: 1. new.example.ts.net";
        let mut draw = draw(&mut form);
        let mut off = |ui: &mut Ui, cx: &mut Cx| {
            experimental::publish(ui.ctx(), Default::default(), false);
            draw(ui, cx);
        };
        window.settle(&mut off);
        assert!(window.shows("1. new.example.ts.net") && !window.hears(sign), "{:?}", window.texts());
        assert!(!window.shows(&window.i18n.t("lock-not-signer")), "its key is trusted");
        window.click_named(&format!("{}: 1. new.example.ts.net", window.i18n.t("devices-copy")), &mut off);
        assert_eq!(window.copied.as_deref(), Some(sign_command(&node_key("01"), "").as_str()));

        let mut switches = experimental::Switches::default();
        switches.set(Feature::LockSign, true);
        window.click_named(sign, &mut |ui: &mut Ui, cx: &mut Cx| {
            experimental::publish(ui.ctx(), switches, false);
            draw(ui, cx);
        });
        window.settle(&mut |ui: &mut Ui, cx: &mut Cx| {
            experimental::publish(ui.ctx(), Default::default(), false);
            draw(ui, cx);
        });
        assert!(window.shows("Sign “new.example.ts.net”?") && signs(&window).is_empty(), "{:?}", window.texts());
    }

    #[test]
    fn a_device_that_waits_no_longer_cannot_be_signed() {
        let (mut form, mut window) = (Form::default(), window(vec![Ok(on(true))]));
        let mut draw = draw(&mut form);
        window.click_named("Sign…: 1. new.example.ts.net", &mut draw);
        let mut other = on(true);
        other["waiting"][0]["key"] = json!(node_key("09"));
        window.fake.answers.lock().unwrap().push(Ok(other));
        window.change(|a| a.peers.clear()); // so it asks again
        window.settle(&mut draw);
        assert!(window.shows(&window.i18n.t("lock-question-changed")), "{:?}", window.texts());
        window.click("Sign", &mut draw);
        assert!(signs(&window).is_empty());
    }

    #[test]
    fn a_failure_is_shown_and_the_list_is_read_again() {
        let (mut form, mut window) = (Form::default(), window(vec![Ok(on(true))]));
        let mut draw = draw(&mut form);
        window.click_named("Sign…: 1. new.example.ts.net", &mut draw);
        let error = Error { reason_code: String::new(), code: "failed".into(), message: "it was refused".into() };
        window.fake.answers.lock().unwrap().extend([Err(error), Ok(on(true))]);
        window.click("Sign", &mut draw);
        assert!(window.shows("it was refused") && !window.shows(&window.i18n.t("lock-signed-line")));
        assert_eq!((signs(&window).len(), asks(&window)), (1, 2));
    }

    /// Without a trusted key there is only the command, and what has a
    /// signature can never be signed here.
    #[test]
    fn only_a_trusted_device_can_sign_and_never_a_refused_one() {
        let (mut form, mut window) = (Form::default(), window(vec![Ok(on(false))]));
        let mut draw = draw(&mut form);
        window.click_named("Copy: 1. new.example.ts.net", &mut draw);
        assert_eq!(window.copied, Some(format!("tailscale lock sign {}", node_key("01"))));
        assert!(!window.shows("Sign…") && window.shows(&window.i18n.t("lock-not-signer")));
        window.click_named("Copy: 1. old.example.ts.net", &mut draw);
        assert_eq!(window.copied, Some(node_key("03")));
        assert!(!window.hears("Sign…: 1. old.example.ts.net") && signs(&window).is_empty());
    }

    #[test]
    fn a_device_that_is_locked_out_shows_the_command_for_another_one() {
        let mut lock = on(false);
        lock["signed"] = json!(false);
        let (mut form, mut window) = (Form::default(), window(vec![Ok(lock)]));
        let mut draw = draw(&mut form);
        window.click_named("Copy: Command for a trusted device", &mut draw);
        let key = format!("tlpub:{}", "ab".repeat(32));
        assert_eq!(window.copied, Some(format!("tailscale lock sign {} {key}", node_key("00"))));
        assert!(window.shows(&window.i18n.t("lock-locked-out")));
    }

    /// Off, missing and not known are three different things.
    #[test]
    fn says_what_is_known_and_nothing_else() {
        let error = Error { reason_code: String::new(), code: "failed".into(), message: "access denied".into() };
        for (answer, text) in [
            (Ok(json!({"state": "off", "key": "tlpub:01"})), "lock-off"),
            (Ok(json!({"state": "unavailable"})), "lock-unavailable"),
            (Ok(json!({"state": "something new"})), "lock-unclear"),
            (Err(error), ""),
        ] {
            let (mut form, mut window) = (Form::default(), window(vec![answer]));
            window.settle(&mut draw(&mut form));
            for other in ["lock-on", "lock-off", "lock-unavailable", "lock-unclear"] {
                let other_text = window.i18n.t(other);
                assert_eq!(window.texts().contains(&other_text.as_str()), other == text, "{other}, not {text}");
            }
            assert_eq!(window.shows("access denied"), text.is_empty());
            assert_eq!(asks(&window), 1, "an error is not asked for again and again");
        }
        // Nothing is asked, and the old answer is gone.
        let (mut form, mut window) = (Form::default(), window(vec![Ok(on(true))]));
        let mut draw = draw(&mut form);
        window.settle(&mut draw);
        assert!(window.shows(&window.i18n.t("lock-on")));
        window.change(|a| a.state = "Stopped".into());
        window.settle(&mut draw);
        assert!(window.shows(&window.i18n.t("lock-connect")) && !window.shows("new.example.ts.net"));
        window.change(|a| a.state = "Running".into());
        window.fake.view.lock().unwrap().link = Link::Connecting;
        window.settle(&mut draw);
        assert!(!window.shows(&window.i18n.t("lock-on")) && !window.shows(&window.i18n.t("lock-off")));
        assert_eq!(asks(&window), 1);
    }

    /// A secret is nowhere, only its placeholder.
    #[test]
    fn the_other_changes_are_only_commands() {
        let lock =
            |state: &str, trusted| Lock { state: state.into(), key: "tlpub:01".into(), trusted, ..Lock::default() };
        let all = |lock: &Lock| commands(lock).into_iter().map(|(_, command)| command).collect::<Vec<_>>();
        let disable = "tailscale lock disable <disablement-secret>";
        assert_eq!(all(&lock("on", false))[0], "tailscale lock add tlpub:01");
        assert_eq!(all(&lock("on", true))[0], "tailscale lock add <trusted-key>");
        assert_eq!(all(&lock("on", true))[2], disable);
        assert!(all(&lock("off", false))[0].starts_with("tailscale lock init "));
        assert!(all(&lock("unavailable", false)).is_empty() && all(&lock("new", false)).is_empty());
    }

    #[test]
    fn everything_fits_also_with_long_names() {
        let mut lock = on(true);
        lock["waiting"][0]["name"] = json!("a-very-long-name-".repeat(17));
        lock["waiting"][1]["ips"] = json!(vec!["fd7a:115c:a1e0::7"; 9]);
        lock["more"] = json!(1234);
        let mut locked_out = on(false);
        locked_out["signed"] = json!(false);
        for answer in [lock, locked_out, json!({"state": "off"}), json!({"state": "unavailable"})] {
            for (at, mut window) in Window::all(&[account(1)]) {
                let mut form = Form::default();
                window.fake.answers.lock().unwrap().push(Ok(answer.clone()));
                let seen = window.walk(&at, &mut draw(&mut form));
                for text in ["lock-state", "lock-key"].map(|id| window.i18n.t(id)) {
                    assert!(seen.contains(&text), "{at}: no {text:?} in {seen:?}");
                }
            }
        }
    }
}
