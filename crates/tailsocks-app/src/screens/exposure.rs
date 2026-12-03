//! What an account makes reachable, and for whom: Serve and Funnel, which can
//! be changed here, and everything else with a link to where it is changed.
//! The diagnostics open this page. tailscaled is asked only while somebody
//! sees it, because other programs can change the same things.

use std::cell::RefCell;
use std::collections::HashMap;
use std::time::Duration;

use eframe::egui::Ui;
use tailsocks_backend::protocol::{Exposure, Serve, ServeChange, ServeEntry};
use tailsocks_backend::{Account, Call, Link, Process};

use super::admin::hosted;
use super::qr::show::{self, Shown};
use super::settings::rows::{self, Words};
use super::{nodes, page};
use crate::design::layout;
use crate::design::parts::{self, Row};
use crate::design::{Icon, Tokens, Tone};
use crate::errors::Failure;
use crate::experimental::{self, Feature};
use crate::system::System;
use crate::ui::{Cx, Job, Page};
use entry::Click;
use facts::{Fact, To};
use ports::OnPort;

mod add;
mod ask;
mod cert;
mod entry;
mod facts;
mod listeners;
mod paused;
mod ports;
mod services;
mod summary;

/// Seconds between an answer and the next question.
const PAUSE: f64 = 5.0;

/// An answer is only shown as long as none of this changes.
type Basis = (String, u32, String, Option<bool>);

fn basis(a: &Account) -> Basis {
    (a.id.clone(), a.pid, a.state.clone(), a.prefs.as_ref().map(|prefs| prefs.shields_up))
}

#[derive(Default)]
struct Source {
    basis: Basis,
    job: Option<Job>,
    /// A time of egui.
    next: f64,
    value: Option<Result<Exposure, Failure>>,
}

impl Source {
    /// Call it in each frame that shows something of this, and nowhere else.
    fn update(&mut self, ui: &Ui, cx: &Cx, account: &Account) {
        let basis = basis(account);
        if self.basis != basis || cx.view.link != Link::Connected {
            *self = Source { basis, ..Source::default() };
        }
        let (now, visible) = ui.input(|i| (i.time, i.viewport().visible() != Some(false)));
        if let Some(answer) = self.job.as_ref().and_then(Job::take) {
            (self.job, self.next) = (None, now + PAUSE);
            let answer = answer.map_err(Failure::from);
            let read = |value| serde_json::from_value(value).map_err(|_| cx.t("serve-unclear").into());
            self.value = Some(answer.and_then(read));
        }
        if !visible || self.job.is_some() || !nodes::is_current(cx, account) {
            return; // and this asks for no frame
        }
        if now >= self.next {
            self.job = Some(cx.call(ui, Call::Exposure { id: account.id.clone() }));
        } else {
            ui.ctx().request_repaint_after(Duration::from_secs_f64(self.next - now));
        }
    }

    /// Something was changed, so what is known may be old.
    fn again(&mut self) {
        (self.job, self.value, self.next) = (None, None, 0.0);
    }
}

#[derive(Clone, Default, PartialEq)]
enum View {
    #[default]
    Overview,
    /// The form, for something new or for a change.
    Add,
    Entry(Box<ServeEntry>),
    /// Its ID.
    Paused(String),
    /// Its name.
    Service(String),
}

/// What was clicked.
enum Act {
    Show(View),
    Change(ServeChange),
    Go(To),
    Edit(add::Form),
    /// What it says about the Services.
    AskAdmin,
    /// The name.
    Cert(String),
    Qr(show::Choice),
}

/// On the page of a group, whose first one gives the address.
fn clicked<T: OnPort>(cx: &Cx, click: Click, group: &[&T]) -> Option<Act> {
    let e = group.first()?.entry();
    Some(match click {
        Click::Change(change) => Act::Change(*change),
        Click::Edit => Act::Edit(add::Form::edit_all(group)?),
        Click::Cert => Act::Cert(e.cert.clone()),
        Click::Qr => Act::Qr(show::shared(cx.i18n, e)?),
    })
}

/// The overview is two columns of about [`page::MEASURE`] each at most.
const OVERVIEW: f32 = 2.0 * page::MEASURE;

#[derive(Default)]
pub struct Screen {
    /// The ID of the account that the rest is about.
    account: String,
    view: View,
    source: Source,
    form: add::Form,
    /// By the account's ID, also of other accounts: a call goes on without
    /// this page, and its error must still be seen.
    flows: HashMap<String, ask::Flow>,
    /// The same, for saving a certificate.
    certs: HashMap<String, cert::Flow>,
    /// The same, for what the admin console says about the Services.
    admins: HashMap<String, hosted::Section>,
    system: System,
    /// The code of the entry that is shown.
    qr: Option<Shown>,
    listeners: listeners::Section,
    /// The setting that the settings should show.
    pub setting: Option<&'static str>,
}

/// The row that opens this page.
pub fn link(group: &mut parts::Group, cx: &Cx) -> bool {
    let words = Words::new(cx, "serve-title", &["serve-title-hint"]).line(cx.t("serve-title-line"));
    group.link(words.row().icon(Icon::Widen)).clicked()
}

impl Screen {
    /// What is open. Each has its own place to which it is scrolled.
    pub fn open_part(&self) -> &'static str {
        match self.view {
            View::Overview => "exposure",
            View::Add => "share",
            View::Entry(_) => "shared",
            View::Paused(_) => "paused",
            View::Service(_) => "service",
        }
    }

    /// The overview is a page of the navigation, and the others begin with
    /// "Back" to it.
    pub fn header(&mut self, ui: &mut Ui, cx: &mut Cx) {
        let (t, i18n) = (Tokens::new(cx.theme), cx.i18n);
        let title = match self.view {
            View::Overview => "app-serve",
            View::Add if self.form.is_edit() => "serve-edit",
            View::Add => "serve-add",
            View::Entry(_) => "serve-entry",
            View::Paused(_) => "serve-paused",
            View::Service(_) => "svc-title",
        };
        // Nothing leaves while a call could still fail.
        let id = cx.account.as_ref();
        let flow = id.and_then(|id| self.flows.get(id)).is_some_and(ask::Flow::busy);
        let busy = flow || id.and_then(|id| self.certs.get(id)).is_some_and(cert::Flow::busy);
        let choose = self.view == View::Overview && !busy;
        let right = |ui: &mut Ui| {
            if choose {
                nodes::picker(ui, cx);
            }
        };
        if self.view == View::Overview {
            return parts::page_header(ui, &t, i18n, &i18n.t(title), right);
        }
        if parts::sub_header(ui, &t, i18n, &i18n.t(title), right) && !busy {
            self.view = View::Overview;
        }
    }

    pub fn ui(&mut self, ui: &mut Ui, cx: &mut Cx) {
        // The overview has two columns that do not depend on each other; the
        // other views are one form each.
        let two = self.view == View::Overview && layout::Class::of_ui(ui) >= layout::Class::Wide;
        let most = if two { OVERVIEW } else { page::MEASURE };
        layout::page(ui, |ui| layout::measure(ui, most, |ui| self.page(ui, cx)));
    }

    fn page(&mut self, ui: &mut Ui, cx: &mut Cx) {
        let snapshot = cx.view;
        let account = snapshot.snapshot.accounts.iter().find(|a| Some(&a.id) == cx.account.as_ref());
        let Some(account) = account else {
            return rows::group(ui, cx, "", false, |group| {
                group.fact(Words::new(cx, "serve-title", &[]).state(Tone::Unknown, cx.t("serve-no-account")).row());
            });
        };
        if self.account != account.id {
            let (flows, certs) = (std::mem::take(&mut self.flows), std::mem::take(&mut self.certs));
            let (account, admins) = (account.id.clone(), std::mem::take(&mut self.admins));
            *self = Screen { account, flows, certs, admins, system: self.system, ..Screen::default() };
        }
        let is_there = |id: &String| snapshot.snapshot.accounts.iter().any(|a| a.id == *id);
        self.flows.retain(|id, _| is_there(id));
        self.certs.retain(|id, _| is_there(id));
        self.admins.retain(|id, _| is_there(id));
        let admin = self.admins.entry(account.id.clone()).or_default();
        let shows_admin = experimental::shown(ui, cx, Feature::Admin, admin.known().is_some());
        let flow = self.flows.entry(account.id.clone()).or_default();
        let cert = self.certs.entry(account.id.clone()).or_insert_with(|| cert::Flow::with(self.system));
        let changed = flow.update(ui, cx);
        if changed.is_some() {
            self.source.again();
        }
        if let Some(Some(change)) = changed {
            let stays = matches!(change.action.as_str(), "funnel_on" | "funnel_off" | "service_on" | "service_off");
            self.view = if stays { self.view.clone() } else { View::Overview };
            if matches!(change.action.as_str(), "add" | "change") {
                self.form = add::Form::default();
            }
        }
        self.source.update(ui, cx, account);
        let busy = flow.busy() || cert.busy();
        let exposure = self.source.value.as_ref().and_then(|value| value.as_ref().ok());
        let serve = exposure.and_then(|exposure| exposure.serve.as_ref());
        let hosted = serve.and_then(|serve| serve.services.as_ref());
        admin.update(ui, cx, account, hosted.map(|all| all.list.iter().map(|one| one.name.clone()).collect()));
        let act = match (&self.view, serve) {
            (View::Add, Some(serve)) => {
                let own = hosted.iter().flat_map(|all| &all.list).map(|one| one.name.as_str());
                let others = admin.known().iter().flat_map(|known| &known.all).map(String::as_str).collect::<Vec<_>>();
                let known: Vec<_> = own.chain(others).collect();
                self.form.ui(ui, cx, &account.id, serve, &known, busy).map(Act::Change)
            }
            (View::Entry(shown), Some(serve)) => match serve.entries.iter().find(|e| entry::same(e, shown)) {
                Some(e) => {
                    let all = ports::group(&serve.entries, e);
                    entry::ui(ui, cx, &account.id, serve, &all, busy).and_then(|click| clicked(cx, click, &all))
                }
                None => {
                    let words = Words::new(cx, "serve-entry", &[]).state(Tone::Info, cx.t("serve-gone"));
                    rows::group(ui, cx, "", false, |group| group.fact(words.row()));
                    None
                }
            },
            (View::Paused(id), Some(serve)) => match serve.paused.iter().find(|paused| paused.id == *id) {
                Some(paused) => {
                    let all = ports::group(&serve.paused, paused);
                    paused::ui(ui, cx, &account.id, serve, &all, busy).and_then(|click| clicked(cx, click, &all))
                }
                None => {
                    let words = Words::new(cx, "serve-paused", &[]).state(Tone::Info, cx.t("serve-paused-gone"));
                    rows::group(ui, cx, "", false, |group| group.fact(words.row()));
                    None
                }
            },
            (View::Service(name), Some(serve)) => {
                let found = serve.services.as_ref().and_then(|services| {
                    let service = services.list.iter().find(|service| service.name == *name)?;
                    Some((services, service))
                });
                match found {
                    Some(both) => {
                        let act = services::ui(ui, cx, &account.id, serve, both, admin.service(name), busy);
                        if shows_admin && both.0.blocked != "server" {
                            admin.ui(ui, cx, &account.id, name, &services::ports(serve, name));
                        }
                        act.map(Act::Change)
                    }
                    None => {
                        let words = Words::new(cx, "svc-title", &[]).state(Tone::Info, cx.t("svc-gone"));
                        rows::group(ui, cx, "", false, |group| group.fact(words.row()));
                        None
                    }
                }
            }
            (View::Overview, _) => {
                let admin = shows_admin.then_some(&*admin);
                overview(ui, cx, account, (&self.source, &mut self.listeners), admin, busy)
            }
            (_, None) => {
                rows::group(ui, cx, "", false, |group| group.fact(unknown(cx, account, &self.source).row()));
                None
            }
        };
        // A code stays only as long as exactly its address is open, and for
        // exactly the same devices.
        let now = match (&self.view, serve) {
            (View::Entry(shown), Some(serve)) => serve.entries.iter().find(|e| entry::same(e, shown)),
            _ => None,
        };
        let now = now.and_then(|e| show::shared(cx.i18n, e));
        let is_current = |qr: &Shown| now.as_ref().is_some_and(|now| qr.is(now));
        if self.qr.as_ref().is_some_and(|qr| !is_current(qr) || !qr.ui(ui.ctx(), cx)) {
            self.qr = None;
        }
        let working = flow.busy().then_some("app-working");
        rows::result(ui, cx, "serve", working, &flow.error);
        cert.ui(ui, cx);
        parts::gap(ui);
        match act {
            Some(Act::Show(view)) => {
                if view == View::Add && self.form.is_edit() {
                    self.form = add::Form::default(); // this is for something new
                }
                self.view = view;
                flow.error.clear();
                ui.ctx().request_repaint();
            }
            Some(Act::Edit(form)) => {
                (self.form, self.view) = (form, View::Add);
                flow.error.clear();
                ui.ctx().request_repaint();
            }
            Some(Act::AskAdmin) => admin.ask(ui, cx, &account.id),
            Some(Act::Cert(name)) => cert.start(ui, &account.id, &name),
            Some(Act::Qr(choice)) => {
                self.qr = Some(Shown::new(choice));
                ui.ctx().request_repaint();
            }
            Some(Act::Change(change)) => flow.start(ui, cx, change),
            Some(Act::Go(To::Files)) => *cx.page = Page::Files,
            Some(Act::Go(To::Setting(title))) => {
                self.setting = Some(title);
                *cx.page = Page::Settings;
            }
            None => {}
        }
        flow.ask(ui, cx);
    }
}

/// Why it is not known what the account shares.
fn unknown(cx: &Cx, account: &Account, source: &Source) -> Words {
    let words = Words::new(cx, "serve-shared", &["serve-shared-hint"]);
    if cx.view.link == Link::Connected && account.process == Process::Stopped {
        return words.state(Tone::Idle, cx.t("serve-stopped")).more(&cx.t("serve-stopped-hint"));
    }
    if !nodes::is_current(cx, account) {
        return words.state(Tone::Unknown, cx.t("serve-not-connected"));
    }
    match &source.value {
        None => words.state(Tone::Busy, cx.t("app-working")),
        Some(Err(error)) => words.state(Tone::Bad, error.reason(cx.i18n)),
        Some(Ok(exposure)) => {
            let args = [("reason", exposure.serve_problem.as_str().into())];
            words.state(Tone::Unknown, cx.i18n.tf("serve-unknown-reason", &args))
        }
    }
}

fn overview(
    ui: &mut Ui,
    cx: &Cx,
    account: &Account,
    (source, listeners): (&Source, &mut listeners::Section),
    admin: Option<&hosted::Section>,
    busy: bool,
) -> Option<Act> {
    let exposure = source.value.as_ref().and_then(|value| value.as_ref().ok());
    let act = RefCell::new(None);
    let serve = exposure.and_then(|exposure| exposure.serve.as_ref());
    // At the left what is shared, at the right what can be reached anyway.
    let shares = |ui: &mut Ui| {
        let mut act = act.borrow_mut();
        if nodes::is_current(cx, account) {
            let (tone, line) = summary::summary(account, exposure).line(cx.i18n);
            let words = Words::new(cx, "exposed-title", &["exposed-hint"]).state(tone, line);
            ui.push_id("exposed", |ui| rows::group(ui, cx, "", false, |group| group.fact(words.row())));
            parts::gap(ui);
        }
        // All that exists is always here, and can be removed.
        let adds = experimental::shown(ui, cx, Feature::Share, false);
        rows::group(ui, cx, "", busy, |group| match serve {
            Some(serve) => *act = shared(group, cx, account, serve, adds),
            None => group.fact(unknown(cx, account, source).row()),
        });
        if let Some(id) = serve.and_then(|serve| paused::group(ui, cx, serve)) {
            *act = Some(Act::Show(View::Paused(id)));
        }
        let services = serve.and_then(|serve| serve.services.as_ref());
        let mut asks = false;
        if let Some(name) = services.and_then(|all| services::group(ui, cx, all, adds, (admin, &mut asks))) {
            *act = Some(Act::Show(View::Service(name)));
        } else if asks {
            *act = Some(Act::AskAdmin);
        }
    };
    let reach = |ui: &mut Ui| {
        let mut act = act.borrow_mut();
        let node = exposure.and_then(|exposure| exposure.node.as_ref());
        if let Some(problem) = exposure.map(|e| e.node_problem.as_str()).filter(|problem| !problem.is_empty()) {
            let line = cx.i18n.tf("serve-unknown-reason", &[("reason", problem.into())]);
            rows::problem(ui, cx, "node", &Words::new(cx, "serve-node", &[]).state(Tone::Unknown, line));
        }
        for (heading, facts) in facts::groups(cx.i18n, account, node) {
            rows::group(ui, cx, heading, false, |group| {
                for Fact { title, tone, line, info, to } in &facts {
                    let row = Row::new(title).state(*tone, line).info(info);
                    match to {
                        Some(to) if group.link(row).clicked() => *act = Some(Act::Go(*to)),
                        Some(_) => {}
                        None => group.fact(row),
                    }
                }
            });
            parts::gap(ui);
        }
        listeners.ui(ui, cx, account);
    };
    layout::two(ui, layout::GAP, shares, reach);
    act.into_inner()
}

/// All that is shared, and what can be done with it. `adds` is whether there
/// is a way to something new.
fn shared(group: &mut parts::Group, cx: &Cx, account: &Account, serve: &Serve, adds: bool) -> Option<Act> {
    let mut act = None;
    if !serve.fixed.is_empty() {
        let words = Words::new(cx, "serve-fixed", &["serve-fixed-hint"]);
        group.fact(words.state(Tone::Warn, cx.t("serve-fixed-config")).row());
    }
    if serve.entries.is_empty() {
        let none = if serve.fixed.is_empty() { "serve-none" } else { "serve-unknown" };
        let words = Words::new(cx, "serve-shared", &["serve-shared-hint"]);
        group.fact(words.state(Tone::Idle, cx.t(none)).row());
    }
    let shown = ports::rows(&serve.entries);
    let entries: Vec<_> = shown.iter().map(|e| (*e).clone()).collect();
    for (e, title) in shown.into_iter().zip(entry::titles(&entries)) {
        let title = ports::title(title, ports::group(&serve.entries, e).len());
        let (tone, line) = entry::state(cx.i18n, e);
        if group.link(Row::new(&title).state(tone, &line)).clicked() {
            act = Some(Act::Show(View::Entry(e.clone().into())));
        }
    }
    let why = match () {
        _ if !serve.fixed.is_empty() => Some("serve-fixed-config"),
        _ if serve.host.is_empty() => Some("serve-no-host"),
        _ => None,
    };
    let why = why.map(|why| cx.t(why));
    let add = Words::new(cx, "serve-add", &["serve-add-hint"]).line(cx.t("serve-add-line")).blocked(why);
    if adds && group.link(add.row().icon(Icon::Plus)).clicked() {
        act = Some(Act::Show(View::Add));
    }
    let can_end = serve.fixed.is_empty() && serve.entries.iter().filter(|e| e.fixed.is_empty()).count() > 1;
    if can_end {
        let words = Words::new(cx, "serve-remove-all", &["serve-remove-all-hint"]);
        if group.button(words.row(), &cx.t("serve-remove-yes")).clicked() {
            let (id, action) = (account.id.clone(), "remove_all".to_owned());
            act = Some(Act::Change(ServeChange { id, action, ..ServeChange::default() }));
        }
    }
    act
}

#[cfg(test)]
mod tests;
