//! Managing this computer from the devices of an account's tailnet, see
//! docs/REMOTE.md: a category of the settings. Only the layer says what is on
//! and who is paired. Turning it off needs no question, and never waits for
//! anything else.

use std::collections::HashMap;

use eframe::egui::{Label, Ui};
use tailsocks_backend::protocol::{Managed, ManagedPage};
use tailsocks_backend::{Account, Call, Process};

use self::ask::Ask;
use self::change::Open;
use self::code::Code;
use self::elevate::Elevate;
use super::page;
use super::settings::edit::Action;
use super::settings::rows::{self, Words};
use super::tun::poll::{PAUSE, Poll};
use crate::design::{Tone, parts};
use crate::ui::Cx;

mod ask;
mod change;
mod code;
mod elevate;
#[cfg(test)]
mod tests;
pub mod words;

/// Seconds between two looks at a code or an open change that is shown.
const CODE_PAUSE: f64 = 2.0;
/// So many lines of the journal are shown at first.
const FEW: usize = 8;

#[derive(Default)]
pub struct Section {
    forms: HashMap<String, Form>,
    /// It is about all accounts.
    end: Action,
    asks_end: bool,
}

impl Section {
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        self.forms.retain(|id, _| cx.view.snapshot.accounts.iter().any(|a| a.id == *id));
        // Nobody sees the code of another account.
        for (id, form) in self.forms.iter_mut().filter(|(id, _)| **id != account.id) {
            form.code.hide(ui, cx, id);
            form.asking = None;
        }
        let form = self.forms.entry(account.id.clone()).or_default();
        form.ui(ui, cx, account);
        if account.managed.is_some() {
            parts::gap(ui);
            self.end_ui(ui, cx, account);
        }
    }

    /// A question, a code, a call that runs, or its error.
    pub fn holds(&self, id: &str) -> bool {
        let held = |action: &Action| action.job.is_some() || !action.error.is_empty();
        self.asks_end || held(&self.end) || self.forms.get(id).is_some_and(Form::holds)
    }

    fn end_ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        let busy = self.end.busy();
        rows::group(ui, cx, "", busy, |group| {
            let words = Words::new(cx, "managed-end", &["managed-end-hint"]).blocked(rows::offline(cx));
            if group.button(words.row(), &cx.t("managed-end-button")).clicked() {
                self.asks_end = true;
            }
        });
        rows::result(ui, cx, "managed end", busy.then_some("app-working"), &self.end.error);
        if self.asks_end {
            let (open, call) = Ask::End.ui(ui, cx, account, None, !busy);
            self.asks_end = open;
            if let Some(call) = call {
                self.end.send(ui, cx, call);
                // The page has other devices now.
                self.forms.values_mut().for_each(|form| form.poll.renew());
            }
        }
    }
}

#[derive(Default)]
struct Form {
    poll: Poll<ManagedPage>,
    asking: Option<Ask>,
    code: Code,
    on: Action,
    /// Its own, so it never waits for the others.
    off: Action,
    /// Ends a pairing, or notes that the user has seen something.
    other: Action,
    /// Allows paired devices more or less.
    access: Action,
    port: Action,
    /// Their change that is not confirmed yet.
    open: Open,
    /// Their requests for the rights of an owner, and those rights.
    elevate: Elevate,
    /// All of the journal is shown.
    all: bool,
    /// The last frame in which this was drawn.
    drawn: u64,
}

impl Form {
    fn holds(&self) -> bool {
        let held = |action: &Action| action.job.is_some() || !action.error.is_empty();
        let code = self.code.busy() || !self.code.id().is_empty() || !self.code.error.is_empty();
        let actions =
            [&self.on, &self.off, &self.other, &self.access, &self.port, &self.open.action, &self.elevate.action];
        self.asking.is_some() || code || actions.into_iter().any(held)
    }

    fn update(&mut self, ui: &Ui, cx: &Cx, account: &Account) {
        let frame = ui.ctx().cumulative_frame_nr();
        if std::mem::replace(&mut self.drawn, frame) + 1 < frame {
            self.code.hide(ui, cx, &account.id); // the page was left
        }
        for action in [
            &mut self.on,
            &mut self.off,
            &mut self.other,
            &mut self.access,
            &mut self.port,
            &mut self.open.action,
            &mut self.elevate.action,
        ] {
            let ran = action.job.is_some();
            if ran && !action.busy() {
                self.poll.renew();
            }
        }
        if self.code.take() {
            self.poll.renew();
        }
        let code = self.code.id().to_owned();
        let open = account.managed.as_ref().is_some_and(|m| m.change.is_some());
        let asked =
            account.managed.as_ref().is_some_and(|m| m.elevate_asks > 0) || Elevate::active(self.poll.value.as_ref());
        let pause = if code.is_empty() && !open && !asked { PAUSE } else { CODE_PAUSE };
        let call = || Call::ManagedPage { id: account.id.clone(), code };
        self.poll.update(ui, cx, call, pause);
        if let Some(page) = &self.poll.value {
            self.code.update(cx, page);
        }
    }

    fn ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        self.update(ui, cx, account);
        let Some(m) = &account.managed else {
            return rows::group(ui, cx, "", false, |group| {
                let words = Words::new(cx, words::TITLE, &["managed-on-hint"]);
                rows::switch(group, &words.state(Tone::Unknown, cx.t("managed-older")), None);
            });
        };
        // The account says what is there. Only the page counts the seconds.
        let counted = self.poll.value.as_ref().and_then(|page| page.managed.change.as_ref());
        let change = m.change.as_ref().map(|now| counted.filter(|c| c.id == now.id).unwrap_or(now));
        self.open.ui(ui, cx, account, change, &m.change_lost);
        self.elevate.ui(ui, cx, account, self.poll.value.as_ref());
        self.news(ui, cx, account, m);
        self.switch(ui, cx, account, m);
        self.port_setting(ui, cx, account);
        if m.on {
            self.pairing(ui, cx, account, m);
        }
        self.access(ui, cx, account, m);
        self.devices(ui, cx, account);
        self.journal(ui, cx);
        if let Some(ask) = self.asking {
            let can = self.on.job.is_none() && self.access.job.is_none() && !self.code.busy();
            let (open, call) = ask.ui(ui, cx, account, self.poll.value.as_ref(), can);
            self.asking = self.asking.filter(|_| open);
            match (call, ask) {
                (Some(call), Ask::Code) => self.code.ask(ui, cx, call),
                (Some(call), Ask::Agree | Ask::Guests | Ask::Full) => self.access.send(ui, cx, call),
                (Some(call), _) => self.on.send(ui, cx, call),
                (None, _) => {}
            }
        }
    }

    fn port_setting(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        let open = account.settings.as_ref().and_then(|s| s.managed_port_open);
        let why = if open.is_some() { rows::offline(cx) } else { Some(cx.t("managed-older")) };
        let mut changed = None;
        rows::group(ui, cx, "", self.port.busy(), |group| {
            let words = Words::new(cx, "managed-port", &["managed-port-hint"]).blocked(why);
            changed = rows::switch(group, &words, open.map(|v| !v));
        });
        if let Some(closed) = changed {
            self.port.send(
                ui,
                cx,
                Call::Settings {
                    id: account.id.clone(),
                    restart_limit: None,
                    open_socks: None,
                    open_http: None,
                    strict: None,
                    open_ports: None,
                    open_udp: None,
                    stop_if_open: None,
                    exit_direct_auto: None,
                    managed_port_open: Some(!closed),
                },
            );
        }
        rows::result(ui, cx, "managed port", self.port.busy().then_some("app-working"), &self.port.error);
    }

    /// What paired devices may do. More is only after a question, and less is
    /// at once, also while the page is not known.
    fn access(&mut self, ui: &mut Ui, cx: &Cx, account: &Account, m: &Managed) {
        let page = self.poll.value.as_ref();
        let offers = page.and_then(|page| page.offers.as_ref());
        // Otherwise the question before "on" asks about all of it.
        let more = offers.is_some_and(|offers| offers.more) && (m.on || m.paired > 0);
        parts::gap(ui);
        let (mut ask, mut less) = (None, None);
        rows::group(ui, cx, "managed-access", self.access.job.is_some(), |group| {
            if more {
                let words = Words::new(cx, "managed-more", &["managed-more-hint"]);
                let words = words.state(Tone::Info, cx.t("managed-more-line")).blocked(rows::offline(cx));
                if group.button(words.row(), &cx.t("managed-more-button")).clicked() {
                    ask = Some(Ask::Agree);
                }
            }
            for (title, hint, on, yes) in [
                ("managed-guests", "managed-guests-hint", m.guest_exit, Ask::Guests),
                ("managed-full", "managed-full-hint", m.full, Ask::Full),
            ] {
                let words = Words::new(cx, title, &[hint]);
                let known = on || offers.is_some();
                let words = match page {
                    _ if known => words.blocked(rows::offline(cx)),
                    Some(_) => words.state(Tone::Unknown, cx.t("managed-older")),
                    None => words.state(Tone::Unknown, cx.t("managed-state-unknown")),
                };
                match rows::switch(group, &words, known.then_some(on)) {
                    Some(true) => ask = Some(yes),
                    Some(false) => less = Some(yes.less(account)),
                    None => {}
                }
            }
        });
        if ask.is_some() {
            self.access.error.clear();
            self.asking = ask;
        }
        if let Some(call) = less {
            self.asking = None;
            self.access.send(ui, cx, call);
        }
        let running = self.access.job.is_some().then_some("app-working");
        rows::result(ui, cx, "managed access", running, &self.access.error);
    }

    /// What has happened, until the user says that it was seen.
    fn news(&mut self, ui: &mut Ui, cx: &Cx, account: &Account, m: &Managed) {
        let Some(last) = m.notices.iter().map(|notice| notice.id).max() else { return };
        let mut seen = false;
        page::card(ui, cx, |ui| {
            for notice in &m.notices {
                ui.add(Label::new(words::line(cx.i18n, notice)).wrap().selectable(false));
            }
            let t = page::tokens(ui.ctx(), cx);
            let can = self.other.job.is_none() && rows::offline(cx).is_none();
            seen = ui.add_enabled(can, parts::button(&t, &cx.t("managed-seen"), false)).clicked();
        });
        parts::gap(ui);
        if seen {
            let events = m.notices.iter().map(|notice| notice.id).collect();
            self.other.send(ui, cx, Call::ManagedSeen { id: account.id.clone(), last, events });
        }
    }

    fn switch(&mut self, ui: &mut Ui, cx: &Cx, account: &Account, m: &Managed) {
        let offline = rows::offline(cx);
        let blocked = match offline.clone() {
            None if m.on => None,
            None if self.on.job.is_some() => Some(cx.t("managed-state-starting")),
            None if account.process != Process::Running || account.state != "Running" => {
                Some(cx.t("managed-needs-account"))
            }
            why => why,
        };
        let (tone, line) = words::summary(cx.i18n, account, offline.is_none());
        let turning_on = self.on.job.is_some();
        // Also while it is being turned on, and if its end was not recorded.
        let end = !m.on && (turning_on || !m.problem.is_empty());
        let (mut clicked, mut off) = (None, false);
        rows::group(ui, cx, "", false, |group| {
            let words = Words::new(cx, words::TITLE, &["managed-on-hint", "managed-on-tun"]).state(tone, line);
            clicked = rows::switch(group, &words.more(&m.problem).blocked(blocked), Some(m.on));
            if end {
                let words = Words::new(cx, "managed-off", &["managed-off-hint"]).blocked(offline);
                off = group.button(words.row(), &cx.t("managed-off-button")).clicked();
            }
        });
        if !m.problem.is_empty() {
            let words = Words::new(cx, "managed-problem", &[]).state(Tone::Bad, m.problem.clone());
            rows::problem(ui, cx, "managed problem", &words);
        }
        if !m.unsaved.is_empty() {
            let words = Words::new(cx, "managed-unsaved", &["managed-unsaved-hint"]);
            rows::problem(ui, cx, "managed unsaved", &words.state(Tone::Bad, m.unsaved.clone()));
        }
        if clicked == Some(true) {
            self.on.error.clear();
            self.asking = Some(Ask::On);
        }
        if off || clicked == Some(false) {
            self.asking = None;
            self.code.hide(ui, cx, &account.id);
            let call = Call::ManagedSet { id: account.id.clone(), on: false, rights: None };
            self.off.send(ui, cx, call);
        }
        rows::result(ui, cx, "managed on", turning_on.then_some("managed-turning-on"), &self.on.error);
        let running = self.off.job.is_some().then_some("app-working");
        rows::result(ui, cx, "managed off", running, &self.off.error);
    }

    fn pairing(&mut self, ui: &mut Ui, cx: &Cx, account: &Account, m: &Managed) {
        parts::gap(ui);
        let page = self.poll.value.as_ref();
        let unreachable = page.map(|page| page.unreachable.as_str()).unwrap_or_default();
        if !unreachable.is_empty() {
            let words = Words::new(cx, "managed-unreachable", &[]).state(Tone::Bad, unreachable.to_owned());
            rows::problem(ui, cx, "managed unreachable", &words);
            parts::gap(ui);
        }
        if !self.code.id().is_empty() {
            parts::title(ui, &page::tokens(ui.ctx(), cx), &cx.t("managed-pair"));
            if self.code.ui(ui, cx, page.and_then(|page| page.window.as_ref())) {
                self.code.hide(ui, cx, &account.id);
            }
            return;
        }
        let blocked = match rows::offline(cx) {
            None if m.state != "open" => Some(cx.t("managed-pair-not-open")),
            None if !unreachable.is_empty() => Some(cx.t("managed-unreachable")),
            why => why,
        };
        rows::group(ui, cx, "", self.code.busy(), |group| {
            let words = Words::new(cx, "managed-pair", &["managed-pair-hint"]).blocked(blocked);
            if group.button(words.row(), &cx.t("managed-pair-button")).clicked() {
                (self.code.ended, self.asking) = (None, Some(Ask::Code));
                self.code.error.clear();
            }
        });
        if let Some((tone, text)) = &self.code.ended {
            let words = Words::new(cx, "managed-last-code", &[]).state(*tone, text.clone());
            rows::problem(ui, cx, "managed ended", &words);
        }
        rows::result(ui, cx, "managed code", self.code.busy().then_some("app-working"), &self.code.error);
    }

    fn devices(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        parts::gap(ui);
        let mut remove = None;
        let waits = self.other.job.is_some();
        rows::group(ui, cx, "managed-devices", waits, |group| {
            let Some(page) = &self.poll.value else {
                let why = self.poll.problem.reason(cx.i18n);
                let line = if why.is_empty() { cx.t("managed-state-unknown") } else { why };
                return group.fact(Words::new(cx, "managed-paired", &[]).state(Tone::Unknown, line).row());
            };
            if page.devices.is_empty() {
                return group.fact(Words::new(cx, "managed-none", &[]).row());
            }
            let mut titles: Vec<String> = Vec::new();
            for d in &page.devices {
                // Two can have the same name, but each row needs its own.
                let name = words::short(if d.name.is_empty() { &d.node } else { &d.name });
                let title = if titles.contains(&name) { format!("{name} ({})", words::short(&d.node)) } else { name };
                let words = Words::named(title.clone()).line(words::device(cx.i18n, d));
                let more = words::device_more(cx.i18n, d, &page.rights);
                let words = more.iter().fold(words, |words, text| words.more(text)).blocked(rows::offline(cx));
                if group.button(words.row(), &cx.t("managed-remove")).clicked() {
                    remove = Some(d.node.clone());
                }
                titles.push(title);
            }
        });
        if let Some(node) = remove {
            self.other.send(ui, cx, Call::ManagedRemove { id: account.id.clone(), node });
        }
        rows::result(ui, cx, "managed other", waits.then_some("app-working"), &self.other.error);
    }

    fn journal(&mut self, ui: &mut Ui, cx: &Cx) {
        let Some(page) = self.poll.value.as_ref().filter(|page| !page.events.is_empty()) else { return };
        parts::gap(ui);
        let t = page::tokens(ui.ctx(), cx);
        page::group(ui, &t, &cx.t("managed-journal"), |ui| {
            let most = if self.all { page.events.len() } else { FEW };
            for e in page.events.iter().take(most) {
                ui.add(Label::new(words::line(cx.i18n, e)).wrap().selectable(false));
            }
            if page.events.len() > most && ui.add(parts::button(&t, &cx.t("managed-journal-all"), false)).clicked() {
                self.all = true;
            }
        });
    }
}
