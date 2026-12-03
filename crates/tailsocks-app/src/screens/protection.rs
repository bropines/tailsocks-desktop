//! The password of an account's proxies and the kill switch: their groups in
//! the settings, and the addresses with the password on the accounts page.

use std::collections::HashMap;
use std::fmt::Write;

use eframe::egui::text_edit::TextEditState;
use eframe::egui::{Button, Context, Id, Label, RichText, TextEdit, Ui};
use serde_json::Value;
use tailsocks_backend::protocol::{Options, ProxyAuth, ProxyAuthAction};
use tailsocks_backend::{Account, Call, Error, Link, Process};

use super::page;
use super::settings::rows::{self, Unsaved, Words};
use crate::design::Tone;
use crate::design::parts::Group;
use crate::errors::Failure;
use crate::ui::{Cx, Job};

/// The code of tailscaled's warning that the kill switch blocks.
pub const GUARD: &str = "tailsocks-exit-guard";

/// Its state and tailscaled's warning are two sources, and for a moment only
/// one of them may say that it blocks. Then it must not look as if all were
/// well.
pub fn is_blocking(account: &Account) -> bool {
    account.kill_switch.is_some_and(|state| state.blocking) || account.health.iter().any(|h| h.code == GUARD)
}

/// What is true about the kill switch now. The warnings come first. Nothing
/// here may claim more than tailscaled reports.
pub fn kill_switch(account: &Account, connected: bool) -> Vec<(&'static str, bool)> {
    let (warn, note) = (true, false);
    if !account.options.kill_switch {
        return vec![];
    }
    let (Some(state), Some(_)) = (account.kill_switch, &account.prefs) else {
        return match account.process {
            Process::Stopped | Process::Waiting if connected => vec![("protection-kill-not-running", warn)],
            _ => vec![("protection-kill-unknown", warn)],
        };
    };
    match account.process {
        Process::Running if connected => {}
        Process::Stopped | Process::Waiting if connected => return vec![("protection-kill-not-running", warn)],
        _ => return vec![("protection-kill-unknown", warn)], // also if the start or the stop failed
    }
    let mut out = vec![];
    if is_blocking(account) {
        out.push(("protection-kill-blocking", warn));
    }
    if state.direct_dns {
        out.push(("protection-kill-direct-dns", warn));
    }
    if account.exit_node.is_empty() {
        out.push(("protection-kill-no-exit", note));
    } else if out.is_empty() {
        out.push(("protection-kill-ready", note));
    }
    out
}

/// The worst of [`kill_switch`] as a message for one short line. Only "off" is
/// shown without it.
pub fn short(account: &Account, connected: bool) -> (Tone, &'static str) {
    match kill_switch(account, connected).first().map(|(id, _)| *id) {
        None => (Tone::Idle, "protection-short-off"),
        Some("protection-kill-ready") => (Tone::Good, "protection-short-ready"),
        Some("protection-kill-no-exit") => (Tone::Warn, "protection-short-no-exit"),
        Some("protection-kill-blocking") => (Tone::Warn, "protection-short-blocking"),
        Some("protection-kill-direct-dns") => (Tone::Warn, "protection-short-direct-dns"),
        Some("protection-kill-not-running") => (Tone::Warn, "protection-short-not-running"),
        Some(_) => (Tone::Unknown, "protection-short-unknown"),
    }
}

/// Only what differs from the account's options, or `None`.
pub(crate) fn options_call(account: &Account, new: &Options) -> Option<Call> {
    let old = &account.options;
    let changed = |old: bool, new: bool| (old != new).then_some(new);
    let kill_switch = changed(old.kill_switch, new.kill_switch);
    let kill_switch_dns = changed(old.kill_switch_dns, new.kill_switch_dns);
    let kill_switch_cgnat = changed(old.kill_switch_cgnat, new.kill_switch_cgnat);
    let kill_switch_search = changed(old.kill_switch_search, new.kill_switch_search);
    kill_switch.or(kill_switch_dns).or(kill_switch_cgnat).or(kill_switch_search)?;
    Some(Call::Options {
        id: account.id.clone(),
        kill_switch,
        kill_switch_dns,
        kill_switch_cgnat,
        control_port_80: None,
        kill_switch_search,
        taildrop_watch: None,
        lan_auth_delay_off: None,
        http_off: None,
    })
}

fn password_call(account: &Account, action: ProxyAuthAction) -> Call {
    Call::ProxyAuth { id: account.id.clone(), action, user: String::new(), password: String::new() }
}

/// The password from an answer, or why there is none. The reason never holds
/// a part of the answer.
fn password(answer: Result<Value, Error>, unclear: String) -> Result<ProxyAuth, Failure> {
    let auth = serde_json::from_value::<ProxyAuth>(answer?);
    auth.ok().filter(|a| !a.password.is_empty()).ok_or(unclear.into())
}

/// Who can use the proxies. Only a layer with settings is known to close them
/// to the tailnet.
fn who(account: &Account) -> &'static str {
    match (account.options.proxy_auth, &account.settings) {
        (true, _) => "protection-password-on",
        (false, Some(_)) => "protection-password-off",
        (false, None) => "protection-password-off-old",
    }
}

/// The same in one short line. Nobody but this computer's users can use
/// proxies that are closed, but with an older layer they may be open.
fn who_short(account: &Account) -> (Tone, &'static str) {
    match who(account) {
        "protection-password-on" => (Tone::Good, "protection-password-set"),
        "protection-password-off" => (Tone::Idle, "protection-password-none"),
        _ => (Tone::Warn, "protection-password-none-old"),
    }
}

/// What protects UDP through SOCKS5, and whether that is a warning. A layer
/// that does not send the setting promises nothing.
fn udp(account: &Account) -> Option<(&'static str, bool)> {
    let settings = account.settings.as_ref()?;
    Some(match settings.open_udp? {
        true if settings.open_socks => ("protection-password-udp-off", true),
        _ => ("protection-password-udp", false),
    })
}

/// A proxy's address with the user name and the password.
fn url(scheme: &str, auth: &ProxyAuth, addr: &str) -> String {
    let mut out = format!("{scheme}://");
    for (text, end) in [(&auth.user, ':'), (&auth.password, '@')] {
        for b in text.bytes() {
            if b.is_ascii_alphanumeric() || b"-._~".contains(&b) {
                out.push(b.into());
            } else {
                write!(out, "%{b:02X}").unwrap();
            }
        }
        out.push(end);
    }
    out + addr
}

/// Says whether something was not drawn for a while, so that a password is not
/// still shown, or copied, when the person comes back.
#[derive(Default)]
pub(super) struct Seen(Option<u64>);

impl Seen {
    pub(super) fn was_away(&mut self, ctx: &Context) -> bool {
        let now = ctx.cumulative_frame_nr();
        self.0.replace(now).is_some_and(|last| now > last + 1)
    }
}

/// The part of the settings.
#[derive(Default)]
pub struct Section(HashMap<String, Form>);

impl Section {
    /// Call it before the form of the account is drawn. It looks for the
    /// answers, and forgets a password that was not shown for a while.
    pub fn of(&mut self, ui: &Ui, cx: &Cx, account: &Account) -> &mut Form {
        self.0.retain(|id, _| cx.view.snapshot.accounts.iter().any(|a| a.id == *id));
        let form = self.0.entry(account.id.clone()).or_default();
        form.update(ui, cx, account);
        form
    }
}

#[derive(Default)]
pub struct Form {
    seen: Seen,
    /// What the person types, while the fields are open.
    draft: Option<ProxyAuth>,
    /// The password was asked for, to show it.
    asked: Option<Job>,
    /// The process that had it, and the password, while it is shown.
    shown: Option<(u32, ProxyAuth)>,
    change: Option<Job>,
    password_error: Failure,
    options: Option<Job>,
    /// The group where they were changed last.
    options_place: &'static str,
    options_error: Failure,
}

fn secret_field(account: &Account) -> Id {
    Id::unique(("proxy password", &account.id))
}

impl Form {
    /// Forgets every password, also what Undo would bring back.
    fn forget(&mut self, ctx: &Context, account: &Account) {
        (self.asked, self.shown) = (None, None);
        if self.draft.take().is_some()
            && let Some(mut state) = TextEditState::load(ctx, secret_field(account))
        {
            state.clear_undoer();
            state.store(ctx, secret_field(account));
        }
    }

    /// Looks for the answers.
    fn update(&mut self, ui: &Ui, cx: &Cx, account: &Account) {
        if self.seen.was_away(ui.ctx()) {
            self.forget(ui.ctx(), account);
        }
        if let Some(answer) = self.change.as_ref().and_then(Job::take) {
            self.change = None;
            self.password_error = answer.err().map(Failure::from).unwrap_or_default();
        }
        if let Some(answer) = self.options.as_ref().and_then(Job::take) {
            self.options = None;
            self.options_error = answer.err().map(Failure::from).unwrap_or_default();
        }
        if let Some(answer) = self.asked.as_ref().and_then(Job::take) {
            self.asked = None;
            match password(answer, cx.t("protection-unclear")) {
                Ok(auth) => self.shown = Some((account.pid, auth)),
                Err(why) => self.password_error = why,
            }
        }
        // Another client may have changed it. Then tailscaled was restarted.
        if !account.options.proxy_auth || self.shown.as_ref().is_some_and(|(pid, _)| *pid != account.pid) {
            (self.asked, self.shown) = (None, None);
        }
    }

    fn change(&mut self, ui: &Ui, cx: &Cx, account: &Account, call: Call) {
        self.forget(ui.ctx(), account);
        self.password_error.clear();
        self.change = Some(cx.call(ui, call));
    }

    fn is_busy(&self) -> bool {
        self.change.is_some() || self.options.is_some()
    }

    /// Call it after [`Self::update`]. A password is never in a row: what a
    /// row cuts off would be in its description too.
    pub fn password_ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        use ProxyAuthAction::*;
        let (set, why) = (account.options.proxy_auth, rows::offline(cx));
        let (mut send, mut get, mut cancelled) = (None, false, false);
        rows::group(ui, cx, "", self.is_busy(), |group| {
            let (tone, text) = who_short(account);
            let words = Words::new(cx, "protection-password", &[who(account)]).state(tone, cx.t(text));
            let words = match udp(account) {
                Some((text, false)) => words.more(&cx.t(text)),
                _ => words, // a warning has its own row
            };
            let more = ["protection-password-limits", "protection-password-visible", "protection-restarts"];
            let words = more.iter().fold(words, |words, text| words.more(&cx.t(text)));
            let generate = if set { "protection-password-regenerate" } else { "protection-password-generate" };
            if group.button(words.blocked(why.clone()).row(), &cx.t(generate)).clicked() {
                send = Some(password_call(account, Generate));
            }
            if let Some((text, true)) = udp(account) {
                let words = Words::new(cx, "protection-password-udp-title", &[text]);
                group.fact(words.state(Tone::Bad, cx.t("protection-password-udp-short")).row());
            }
            if self.draft.is_none() {
                let words = Words::new(cx, "protection-password-own", &[]).blocked(why.clone());
                if group.button(words.row(), &cx.t("protection-password-enter")).clicked() {
                    self.draft = Some(ProxyAuth { user: "tailsocks".into(), password: String::new() });
                }
            } else {
                match self.draft_rows(group, cx, account) {
                    Some(true) => send = self.draft.clone().map(|auth| set_call(account, auth)),
                    Some(false) => cancelled = true,
                    None => {}
                }
            }
            if !set {
                return;
            }
            let words = Words::new(cx, "protection-password-see", &[]);
            if self.shown.is_some() {
                if group.button(words.row(), &cx.t("protection-password-hide")).clicked() {
                    self.shown = None;
                }
            } else {
                let asked = self.asked.is_some().then(|| cx.t("app-working"));
                let words = words.blocked(why.clone().or(asked));
                get = group.button(words.row(), &cx.t("protection-password-show")).clicked();
            }
            let words = Words::new(cx, "protection-password-without", &[]);
            let words = match account.lan {
                Some(_) => words.state(Tone::Warn, cx.t("lan-without-password")),
                None => words,
            };
            let words = words.blocked(why.clone());
            if group.button(words.row(), &cx.t("protection-password-remove")).clicked() {
                send = Some(password_call(account, Clear));
            }
        });
        if let Some((_, auth)) = &self.shown {
            ui.add_space(4.0);
            page::card(ui, cx, |ui| {
                for (name, text) in [("protection-user", &auth.user), ("protection-secret", &auth.password)] {
                    ui.weak(cx.t(name));
                    ui.add(Label::new(RichText::new(text).monospace()).wrap());
                }
            });
        }
        if get {
            self.password_error.clear();
            self.asked = Some(cx.call(ui, password_call(account, Get)));
        }
        if cancelled {
            self.forget(ui.ctx(), account);
        }
        if let Some(call) = send {
            self.change(ui, cx, account, call);
        }
        let running = self.change.is_some().then_some("settings-saving-restart");
        rows::result(ui, cx, "password", running, &self.password_error);
    }

    /// The fields for a password of the user's own. Returns whether to save it
    /// or to forget it.
    fn draft_rows(&mut self, group: &mut Group, cx: &Cx, account: &Account) -> Option<bool> {
        let draft = self.draft.as_mut()?;
        let words = Words::new(cx, "protection-user", &[]);
        group.custom(words.row(), rows::FIELD, |ui| {
            rows::field(ui, cx, "protection-user", TextEdit::singleline(&mut draft.user));
        });
        let words = Words::new(cx, "protection-secret", &[]);
        group.custom(words.row(), rows::FIELD, |ui| {
            let edit = TextEdit::singleline(&mut draft.password).id(secret_field(account));
            rows::field(ui, cx, "protection-secret", edit.password(true));
        });
        let line = rows::offline(cx).unwrap_or_default();
        let unsaved = Unsaved {
            title: "protection-password-own",
            save: "settings-save",
            tone: if line.is_empty() { Tone::Plain } else { Tone::Info },
            line: &line,
            can: line.is_empty() && !draft.user.is_empty() && !draft.password.is_empty(),
        };
        unsaved.show(group, cx)
    }

    /// Call it below a group. It sends what that has changed, and says what
    /// became of the last change if it was from there.
    fn change_options(&mut self, ui: &mut Ui, cx: &Cx, account: &Account, place: &'static str, new: &Options) {
        if let Some(call) = options_call(account, new) {
            self.options_error.clear();
            self.options_place = place;
            self.options = Some(cx.call(ui, call));
        }
        if self.options_place == place {
            let running = self.options.is_some().then_some("settings-saving-restart");
            rows::result(ui, cx, place, running, &self.options_error);
        }
    }

    /// The kill switch, with its state in its line. The switch always shows
    /// what the layer has recorded. A click only sends a call.
    pub fn kill_switch_ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        let connected = cx.view.link == Link::Connected;
        let (tone, text) = short(account, connected);
        let words = Words::new(cx, "protection-kill-switch", &[]).state(tone, cx.t(text));
        let now: Vec<&str> = kill_switch(account, connected).into_iter().map(|(text, _)| text).collect();
        let texts = now.into_iter().chain(["protection-kill-hint", "protection-kill-limits", "protection-restarts"]);
        let words = texts.fold(words, |words, text| words.more(&cx.t(text))).blocked(rows::offline(cx));
        let mut new = account.options.clone();
        rows::group(ui, cx, "", self.is_busy(), |group| {
            new.kill_switch = rows::switch(group, &words, Some(new.kill_switch)).unwrap_or(new.kill_switch);
        });
        self.change_options(ui, cx, account, "kill switch", &new);
    }

    /// What may go around the exit node although the kill switch is on. `more`
    /// draws the rows that are not from here, and `waits` is for their change.
    pub fn around_ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account, waits: bool, more: impl FnOnce(&mut Group)) {
        let on = account.options.kill_switch;
        let why = rows::offline(cx).or_else(|| (!on).then(|| cx.t("protection-needs")));
        let connected = cx.view.link == Link::Connected;
        let direct = kill_switch(account, connected).iter().any(|(id, _)| *id == "protection-kill-direct-dns");
        let mut new = account.options.clone();
        rows::group(ui, cx, "protection-around", self.is_busy() || waits, |group| {
            for (value, direct, title, info) in [
                (&mut new.kill_switch_dns, direct, "protection-kill-dns", "protection-kill-dns-hint"),
                (&mut new.kill_switch_cgnat, false, "protection-kill-cgnat", "protection-kill-cgnat-hint"),
                (&mut new.kill_switch_search, false, "protection-kill-search", "protection-kill-search-hint"),
            ] {
                let words = Words::new(cx, title, &[info, "protection-restarts"]);
                let words = match *value && on {
                    _ if direct => words.state(Tone::Warn, cx.t("protection-short-direct-dns")),
                    true => words.state(Tone::Warn, cx.t("protection-around-on")),
                    false => words,
                };
                *value = rows::switch(group, &words.blocked(why.clone()), Some(*value)).unwrap_or(*value);
            }
            more(group);
        });
        self.change_options(ui, cx, account, "around", &new);
    }
}

/// Exactly as typed: a space may be a part of it.
fn set_call(account: &Account, ProxyAuth { user, password }: ProxyAuth) -> Call {
    Call::ProxyAuth { id: account.id.clone(), action: ProxyAuthAction::Set, user, password }
}

/// The buttons on the accounts page that copy an address with the password.
#[derive(Default)]
pub struct Urls(HashMap<String, UrlCopy>);

#[derive(Default)]
struct UrlCopy {
    seen: Seen,
    /// The button that was clicked, until the password is there.
    asked: Option<(&'static str, Job)>,
    /// The button that has copied, and when.
    copied: Option<(&'static str, f64)>,
    error: Failure,
}

impl Urls {
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        if !account.options.proxy_auth {
            self.0.remove(&account.id);
            return;
        }
        self.0.entry(account.id.clone()).or_default().ui(ui, cx, account);
    }
}

impl UrlCopy {
    fn ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        const SHOWN: f64 = 2.0;
        let buttons = [
            ("protection-url-socks", "socks5h", &account.socks_addr),
            ("protection-url-http", "http", &account.http_addr),
        ];
        let now = ui.input(|i| i.time);
        if self.seen.was_away(ui.ctx()) {
            self.asked = None; // nobody expects that something is copied now
        }
        if let Some((button, answer)) = self.asked.as_ref().and_then(|(b, job)| Some((*b, job.take()?))) {
            self.asked = None;
            match password(answer, cx.t("protection-unclear")) {
                Ok(auth) => {
                    for (_, scheme, addr) in buttons.iter().filter(|(b, ..)| *b == button) {
                        ui.ctx().copy_text(url(scheme, &auth, addr));
                    }
                    self.copied = Some((button, now));
                    ui.ctx().request_repaint_after_secs(SHOWN as f32);
                }
                Err(why) => self.error = why,
            }
        }
        page::hint(ui, cx, &cx.t("protection-urls"));
        ui.horizontal_wrapped(|ui| {
            for (button, _, addr) in buttons {
                if addr.is_empty() {
                    continue; // the HTTP proxy is off: no address to copy
                }
                let copied = self.copied.is_some_and(|(b, at)| b == button && now < at + SHOWN);
                let text = cx.t(if copied { "protection-url-copied" } else { button });
                let free = cx.view.link == Link::Connected && self.asked.is_none();
                if ui.add_enabled(free, Button::new(text)).clicked() {
                    self.error.clear();
                    self.asked = Some((button, cx.call(ui, password_call(account, ProxyAuthAction::Get))));
                }
            }
        });
        self.error.show(ui, cx);
    }
}

#[cfg(test)]
mod tests {
    use eframe::egui::{Event, Key, Modifiers};
    use serde_json::{json, to_value};
    use tailsocks_backend::protocol::{KillSwitch, Prefs, Settings};

    use super::super::nodes::testing::{Window, account as node_account};
    use super::*;

    fn on() -> Options {
        Options { kill_switch: true, ..Options::default() }
    }

    fn account(options: Options) -> Account {
        Account { http_addr: "127.0.0.1:1056".into(), pid: 42, options, ..node_account(0) }
    }

    fn with_password() -> Account {
        account(Options { proxy_auth: true, ..Options::default() })
    }

    #[test]
    fn claims_only_what_is_known() {
        let fine = Account {
            exit_node: "nExit".into(),
            prefs: Some(Prefs::default()),
            kill_switch: Some(KillSwitch::default()),
            ..account(on())
        };
        let texts = |a: &Account, connected| kill_switch(a, connected).into_iter().map(|t| t.0).collect::<Vec<_>>();
        assert_eq!(kill_switch(&fine, true), [("protection-kill-ready", false)]);
        assert_eq!(texts(&Account { exit_node: "".into(), ..fine.clone() }, true), ["protection-kill-no-exit"]);
        let state =
            |blocking, direct_dns| Account { kill_switch: Some(KillSwitch { blocking, direct_dns }), ..fine.clone() };
        assert_eq!(kill_switch(&state(true, false), true), [("protection-kill-blocking", true)]);
        assert_eq!(kill_switch(&state(false, true), true), [("protection-kill-direct-dns", true)]);
        assert_eq!(texts(&state(true, true), true), ["protection-kill-blocking", "protection-kill-direct-dns"]);

        // Unknown is not "ready", and it is not "nothing is blocked" either.
        let unknown = ["protection-kill-unknown"];
        assert_eq!(texts(&fine, false), unknown);
        assert_eq!(texts(&Account { kill_switch: None, ..fine.clone() }, true), unknown);
        assert_eq!(texts(&Account { prefs: None, ..fine.clone() }, true), unknown);
        for (process, want) in [
            (Process::Stopped, "protection-kill-not-running"),
            (Process::Waiting, "protection-kill-not-running"),
            (Process::Starting, "protection-kill-unknown"),
            (Process::Failed, "protection-kill-unknown"),
        ] {
            // An old state of tailscaled must not matter.
            let old = Account { process, ..state(true, true) };
            let new = Account { kill_switch: None, prefs: None, ..old.clone() };
            assert_eq!((texts(&old, true), texts(&new, true)), (vec![want], vec![want]), "{process:?}");
            assert_eq!((texts(&old, false), texts(&new, false)), (unknown.into(), unknown.into()));
        }
        assert!(kill_switch(&Account { options: Options::default(), ..fine }, true).is_empty());
    }

    #[test]
    fn the_password_card_fits_the_access_from_the_tailnet() {
        let (known, warn) = (("protection-password-udp", false), ("protection-password-udp-off", true));
        for (open_socks, open_udp, want) in [
            (false, Some(false), Some(known)),
            (true, Some(false), Some(known)),
            (false, Some(true), Some(known)), // it does nothing while SOCKS5 is closed
            (true, Some(true), Some(warn)),
            (true, None, None),
        ] {
            let settings = Some(Settings { open_socks, open_udp, ..Settings::default() });
            let a = Account { settings, ..account(Options::default()) };
            assert_eq!((udp(&a), who(&a)), (want, "protection-password-off"), "{open_socks} {open_udp:?}");
        }
        let old = account(Options::default());
        assert_eq!((udp(&old), who(&old)), (None, "protection-password-off-old"));
        assert_eq!(who(&with_password()), "protection-password-on");
    }

    #[test]
    fn sends_only_the_changed_option() {
        let a = account(on());
        assert!(options_call(&a, &on()).is_none());
        let call = |new: Options| to_value(options_call(&a, &new).unwrap()).unwrap();
        let params = |p: Value| json!({"method": "account.options", "params": p});
        assert_eq!(call(Options::default()), params(json!({"id": "a1", "kill_switch": false})));
        assert_eq!(
            call(Options { kill_switch_dns: true, ..on() }),
            params(json!({"id": "a1", "kill_switch_dns": true}))
        );
        let cgnat = Options { kill_switch_cgnat: true, ..on() };
        assert_eq!(call(cgnat), params(json!({"id": "a1", "kill_switch_cgnat": true})));
        let search = Options { kill_switch_search: true, ..on() };
        assert_eq!(call(search), params(json!({"id": "a1", "kill_switch_search": true})));
    }

    #[test]
    fn urls_are_encoded() {
        let url = |user: &str, password: &str| {
            url("socks5h", &ProxyAuth { user: user.into(), password: password.into() }, "127.0.0.1:1055")
        };
        assert_eq!(url("tailsocks", "ABC234-._~"), "socks5h://tailsocks:ABC234-._~@127.0.0.1:1055");
        assert_eq!(url("a b", "p:@/?#%€"), "socks5h://a%20b:p%3A%40%2F%3F%23%25%E2%82%AC@127.0.0.1:1055");
    }

    fn answer(window: &Window, answer: Result<Value, Error>) {
        window.fake.answers.lock().unwrap().push(answer);
    }

    fn calls(window: &Window) -> Vec<Value> {
        window.fake.calls.lock().unwrap().iter().map(|c| to_value(c).unwrap()).collect()
    }

    fn auth(params: Value) -> Value {
        json!({"method": "account.proxy_auth", "params": params})
    }

    /// So high that nothing has to be scrolled to.
    fn high(account: Account) -> Window {
        let mut window = Window::new(vec![account]);
        window.size.y = 1000.0;
        window
    }

    fn password(section: &mut Section, ui: &mut Ui, cx: &mut Cx) {
        let account = cx.account().unwrap().clone();
        section.of(ui, cx, &account).password_ui(ui, cx, &account);
    }

    fn switches(section: &mut Section, ui: &mut Ui, cx: &mut Cx) {
        let account = cx.account().unwrap().clone();
        let form = section.of(ui, cx, &account);
        form.kill_switch_ui(ui, cx, &account);
        form.around_ui(ui, cx, &account, false, |_| {});
    }

    #[test]
    fn the_password_is_shown_only_after_a_click() {
        let mut screen = Section::default();
        let mut window = high(with_password());
        let mut draw = |ui: &mut Ui, cx: &mut Cx| password(&mut screen, ui, cx);
        let secret = || Ok(json!({"user": "me", "password": "the-secret"}));
        window.settle(&mut draw);
        assert!(calls(&window).is_empty() && !window.shows("the-secret"));
        answer(&window, secret());
        window.click("Show", &mut draw);
        assert_eq!(calls(&window), [auth(json!({"id": "a1", "action": "get"}))]);
        assert!(window.shows("the-secret"));
        window.click("Hide", &mut draw);
        assert!(!window.shows("the-secret"));

        // It is hidden again after another page, and when tailscaled was
        // restarted, as it may be another one then.
        answer(&window, secret());
        window.click("Show", &mut draw);
        assert!(window.shows("the-secret"));
        window.settle(&mut |_, _| {});
        window.settle(&mut draw);
        assert!(!window.shows("the-secret"));
        answer(&window, secret());
        window.click("Show", &mut draw);
        assert!(window.shows("the-secret"));
        window.change(|a| a.pid = 43);
        window.settle(&mut draw);
        assert!(!window.shows("the-secret") && calls(&window).len() == 3);

        // A wrong answer is an error that does not repeat it.
        answer(&window, Ok(json!({"password": ["the-secret"]})));
        window.click("Show", &mut draw);
        assert!(window.shows("could not be read") && !window.shows("the-secret"));
        answer(
            &window,
            Err(Error { reason_code: String::new(), code: "failed".into(), message: "the file is damaged".into() }),
        );
        window.click("Show", &mut draw);
        assert!(window.shows("the file is damaged"));
    }

    #[test]
    fn changes_the_password() {
        let mut screen = Section::default();
        let mut window = high(account(Options::default()));
        let mut draw = |ui: &mut Ui, cx: &mut Cx| password(&mut screen, ui, cx);
        window.settle(&mut draw);
        assert!(!window.shows("Show") && !window.shows("Remove"));
        window.click("Create", &mut draw);
        assert_eq!(calls(&window), [auth(json!({"id": "a1", "action": "generate"}))]);

        window.change(|a| a.options.proxy_auth = true);
        window.click("Remove", &mut draw);
        assert_eq!(calls(&window)[1], auth(json!({"id": "a1", "action": "clear"})));

        // Typed, exactly as it is. Nothing of it stays.
        window.click("Enter…", &mut draw);
        window.click("Save", &mut draw); // it is still empty
        assert_eq!(calls(&window).len(), 2);
        let field = |ui: &mut Ui, cx: &mut Cx| {
            ui.memory_mut(|m| m.request_focus(secret_field(cx.account().unwrap())));
        };
        window.frame(vec![], &mut |ui, cx| {
            field(ui, cx);
            draw(ui, cx);
        });
        window.frame(vec![Event::Paste(" my: secret ".into())], &mut draw);
        for _ in 0..30 {
            window.frame(vec![], &mut draw); // so long that Undo remembers it
        }
        assert!(!window.shows("my: secret"));
        answer(
            &window,
            Err(Error { reason_code: String::new(), code: "bad_request".into(), message: "it is too long".into() }),
        );
        window.click("Save", &mut draw);
        let params = json!({"id": "a1", "action": "set", "user": "tailsocks", "password": " my: secret "});
        assert_eq!(calls(&window)[2], auth(params));
        assert!(window.shows("it is too long") && !window.shows("Save"));
        window.click("Enter…", &mut draw);
        let undo =
            Event::Key { key: Key::Z, physical_key: None, pressed: true, repeat: false, modifiers: Modifiers::COMMAND };
        window.frame(vec![], &mut |ui, cx| {
            field(ui, cx);
            draw(ui, cx);
        });
        window.frame(vec![undo], &mut draw);
        window.click("Save", &mut draw);
        assert_eq!(calls(&window).len(), 3, "Undo brought the password back");
    }

    #[test]
    fn the_other_switches_need_the_first() {
        let mut section = Section::default();
        let mut window = high(account(Options::default()));
        let mut draw = |ui: &mut Ui, cx: &mut Cx| switches(&mut section, ui, cx);
        let (first, third) = ("Kill switch", "Other networks in 100.64.0.0/10");
        window.click(third, &mut draw);
        assert!(window.shows("The kill switch is off") && window.shows("Turn on the kill switch first"));
        assert!(calls(&window).is_empty());
        window.click(first, &mut draw);
        let call = |params: Value| json!({"method": "account.options", "params": params});
        assert_eq!(calls(&window), [call(json!({"id": "a1", "kill_switch": true}))]);
        // Until the snapshot says so, it is not on.
        window.click(third, &mut draw);
        assert_eq!(calls(&window).len(), 1);
        window.change(|a| a.options.kill_switch = true);
        window.click(third, &mut draw);
        assert_eq!(calls(&window)[1], call(json!({"id": "a1", "kill_switch_cgnat": true})));
        assert!(window.shows("It is not known whether"));
        assert!(!window.shows("It may go around the exit node"));
        window.change(|a| a.options.kill_switch_cgnat = true);
        window.settle(&mut draw);
        assert!(window.shows("It may go around the exit node"), "what is allowed is visible");
    }

    /// The state stays in the line, also if nothing can be changed. The whole
    /// text about it is behind the "i".
    #[test]
    fn what_the_kill_switch_does_is_one_visible_line() {
        let known = Account {
            exit_node: "nExit".into(),
            prefs: Some(Prefs::default()),
            kill_switch: Some(KillSwitch::default()),
            ..account(on())
        };
        let state =
            |blocking, direct_dns| Account { kill_switch: Some(KillSwitch { blocking, direct_dns }), ..known.clone() };
        let guard = tailsocks_backend::diagnostics::Health { code: GUARD.into(), ..Default::default() };
        let warned = Account { health: vec![guard], ..known.clone() };
        let off = Account { options: Options::default(), ..known.clone() };
        let off_but_warned = Account { options: Options::default(), ..warned.clone() };
        let stopped = Account { process: Process::Stopped, ..known.clone() };
        let no_exit = Account { exit_node: String::new(), ..known.clone() };
        let dns = "Names were asked past the exit node";
        let cases = [
            (&off, Link::Connected, Tone::Idle, vec!["The kill switch is off"]),
            (&known, Link::Connected, Tone::Good, vec!["On, and an exit node is selected"]),
            (&no_exit, Link::Connected, Tone::Warn, vec!["No exit node, so nothing is protected"]),
            (&state(true, false), Link::Connected, Tone::Warn, vec!["Blocking: there is no route"]),
            (&warned, Link::Connected, Tone::Warn, vec!["Blocking: there is no route"]),
            (&off_but_warned, Link::Connected, Tone::Idle, vec!["The kill switch is off"]),
            (&state(true, true), Link::Connected, Tone::Warn, vec!["Blocking: there is no route", dns]),
            (&state(false, true), Link::Connected, Tone::Warn, vec![dns]),
            (&stopped, Link::Connected, Tone::Warn, vec!["Nothing is protected: tailscaled does not run"]),
            (&known, Link::Connecting, Tone::Unknown, vec!["It is not known whether"]),
        ];
        for (account, link, tone, texts) in cases {
            assert_eq!(short(account, link == Link::Connected).0, tone, "{texts:?}");
            let (mut section, mut window) = (Section::default(), high(account.clone()));
            window.fake.view.lock().unwrap().link = link;
            window.settle(&mut |ui, cx| switches(&mut section, ui, cx));
            assert!(texts.iter().all(|text| window.shows(text)), "{texts:?}: {:?}", window.texts());
        }
        for language in ["en", "ru"] {
            let i18n = crate::i18n::I18n::new(Some(language));
            let short = ["off", "ready", "no-exit", "blocking", "direct-dns", "not-running", "unknown"];
            let short = short.map(|name| format!("protection-short-{name}"));
            let others = ["protection-password-set", "protection-password-none", "protection-password-none-old"];
            for id in short.iter().map(String::as_str).chain(others) {
                let text = i18n.t(id);
                assert!(i18n.has(id) && text.chars().count() <= 60, "{language}: {id}: {text}");
            }
        }
    }

    /// No password, an older layer and the missing protection of UDP are
    /// always visible.
    #[test]
    fn what_the_password_does_not_protect_is_visible() {
        let with = |settings, account| Account { settings: Some(settings), ..account };
        let closed = with(Settings::default(), account(Options::default()));
        let open = Settings { open_socks: true, open_udp: Some(true), ..Settings::default() };
        let none = "Not set: all users here can use the proxies";
        let old = "Not set: the tailnet may reach the proxies too";
        let udp = "Not protected from the tailnet";
        for (account, shown, hidden) in [
            (closed, vec![none], vec![old, udp]),
            (account(Options::default()), vec![old], vec![none, udp]),
            (with(open, with_password()), vec!["Set for SOCKS5 and HTTP", udp], vec![none]),
        ] {
            let (mut section, mut window) = (Section::default(), high(account));
            window.settle(&mut |ui, cx| password(&mut section, ui, cx));
            let all = window.texts();
            assert!(shown.iter().all(|text| window.shows(text)), "{shown:?}: {all:?}");
            assert!(!hidden.iter().any(|text| window.shows(text)), "{hidden:?}: {all:?}");
        }
    }

    /// The layer turns both off in one step, so the user must know before.
    #[test]
    fn says_that_the_local_network_needs_the_password() {
        for lan in [None, Some(Default::default())] {
            let (mut section, mut window) = (Section::default(), high(Account { lan: lan.clone(), ..with_password() }));
            window.settle(&mut |ui, cx| password(&mut section, ui, cx));
            let shown = window.shows("This also turns off access from the local network");
            assert_eq!(shown, lan.is_some(), "{:?}", window.texts());
        }
    }

    #[test]
    fn copies_the_password_only_after_a_click() {
        let mut urls = Urls::default();
        let mut window = Window::new(vec![account(Options::default())]);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| urls.ui(ui, cx, cx.account().unwrap());
        window.settle(&mut draw);
        assert!(window.texts().is_empty(), "there is no password");

        window.change(|a| *a = with_password());
        let secret = || Ok(json!({"user": "me", "password": "s:1"}));
        window.settle(&mut draw);
        assert!(calls(&window).is_empty() && window.shows("it contains the password"));
        for (button, url) in [
            ("Copy the SOCKS5 URL with the password", "socks5h://me:s%3A1@127.0.0.1:1055"),
            ("Copy the HTTP URL with the password", "http://me:s%3A1@127.0.0.1:1056"),
        ] {
            answer(&window, secret());
            window.click(button, &mut draw);
            assert_eq!(window.copied.take().as_deref(), Some(url));
            assert!(window.shows("Copied with the password") && !window.shows("s:1") && !window.shows("s%3A1"));
        }
        answer(&window, Err(Error { reason_code: String::new(), code: "failed".into(), message: "no file".into() }));
        window.settle(&mut draw);
        window.time += 5.0;
        window.click("Copy the HTTP URL with the password", &mut draw);
        assert!(window.copied.is_none() && window.shows("no file"));
        assert_eq!(calls(&window), vec![auth(json!({"id": "a1", "action": "get"})); 3]);
    }

    /// Drawing alone sends nothing, and forgets accounts that are gone.
    #[test]
    fn drawing_sends_nothing() {
        let mut screen = Section::default();
        let all = |section: &mut Section, ui: &mut Ui, cx: &mut Cx| {
            switches(section, ui, cx);
            password(section, ui, cx);
        };
        for a in [account(Options::default()), account(on()), with_password()] {
            let mut window = high(a);
            window.settle(&mut |ui, cx| all(&mut screen, ui, cx));
            assert!(calls(&window).is_empty());
        }
        assert_eq!(screen.0.len(), 1);
        let mut other = high(Account { id: "a2".into(), ..with_password() });
        other.settle(&mut |ui, cx| all(&mut screen, ui, cx));
        assert_eq!(screen.0.keys().collect::<Vec<_>>(), ["a2"]);
    }
}
