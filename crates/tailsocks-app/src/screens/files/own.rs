//! The folders of this computer that others in the network can use
//! (Taildrive).
//!
//! The list is asked for while the page is open: when it opens, when the layer
//! says that something has changed, and after a click. It also asks tailscaled
//! about every device, so it does not repeat that by itself.

use std::collections::HashMap;

use eframe::egui::{TextEdit, Ui};
use serde_json::Value;
use tailsocks_backend::protocol::{DriveShare, DriveShareChange, DriveShares, Sharing};
use tailsocks_backend::{Account, Call, Error, Link};

use super::super::nodes;
use super::super::settings::rows::{self, Words};
use crate::design::parts::{self, Row};
use crate::design::{Icon, Tokens, Tone};
use crate::errors::Failure;
use crate::experimental::{self, Feature};
use crate::i18n::I18n;
use crate::system::{Pick, Picked, System, Task};
use crate::ui::{Cx, Job};

mod ask;

/// An answer is only shown as long as none of this changes: the account, its
/// process and state, and what it shares.
type Basis = (String, u32, String, Option<Sharing>);

#[derive(Default)]
enum Answer {
    #[default]
    None,
    Asked(Job),
    Came(DriveShares),
    Failed(Failure),
}

#[derive(Clone, Debug, Default, PartialEq)]
enum View {
    #[default]
    List,
    Add,
    /// Its name.
    Share(String),
}

/// What was clicked.
enum Act {
    Show(View),
    Change(DriveShareChange),
    /// To turn it off although it is not known what is agreed to.
    Forget,
    Again,
    Pick,
}

/// A new folder, or a new name.
#[derive(Default)]
struct Form {
    folder: String,
    name: String,
}

#[derive(Default)]
pub struct Screen {
    system: System,
    open: bool,
    view: View,
    basis: Basis,
    answer: Answer,
    form: Form,
    picking: Option<Task<Picked>>,
    /// Why no folder could be chosen.
    error: Failure,
    /// By the account's ID: a call goes on without this page, and its error
    /// must still be seen.
    flows: HashMap<String, ask::Flow>,
}

fn basis(account: &Account) -> Basis {
    (account.id.clone(), account.pid, account.state.clone(), account.sharing.clone())
}

fn read(result: Result<Value, Error>) -> Answer {
    let list = result.map_err(Failure::from);
    match list.and_then(|value| serde_json::from_value(value).map_err(|e| e.to_string().into())) {
        Ok(list) => Answer::Came(list),
        Err(why) => Answer::Failed(why),
    }
}

/// A name that the network accepts for a folder, or nothing.
fn name_for(folder: &str) -> String {
    let last = folder.trim_end_matches(['/', '\\']).rsplit(['/', '\\']).next().unwrap_or_default();
    let allowed = |c: char| match c.to_ascii_lowercase() {
        c @ ('a'..='z' | '0'..='9' | '_' | ' ' | '(' | ')') => Some(c),
        '-' | '.' => Some('_'),
        _ => None,
    };
    last.chars().filter_map(allowed).collect::<String>().trim().to_owned()
}

/// The state of a share, as far as it is known here.
fn state(i18n: &I18n, share: &DriveShare) -> (Tone, String) {
    let (tone, id) = match share.state.as_str() {
        "served" if share.home || share.system => (Tone::Bad, "own-served"),
        "served" => (Tone::Warn, "own-served"),
        "off" => (Tone::Idle, "own-off"),
        "new" => (Tone::Warn, "own-new"),
        "gone" => (Tone::Bad, "own-gone"),
        "denied" => (Tone::Bad, "own-denied"),
        "ours" => (Tone::Bad, "own-ours"),
        "silent" => (Tone::Unknown, "own-silent"),
        _ => (Tone::Unknown, "own-unknown"),
    };
    (tone, i18n.t(id))
}

/// The problem that what the user wants is not known. It is neither on nor
/// off, and only turning it off helps. That forgets something, so it asks.
const CONSENT: &str = "share_consent";

/// A problem that does not say why nothing can be shared, but what may still
/// happen.
fn is_note(problem: &str) -> bool {
    matches!(problem, "share_running" | UNSAVED)
}

/// The only problem with which folders can be shared.
const UNSAVED: &str = "share_unsaved";

/// Why nothing can be shared, with what to do, or another problem.
fn problem(cx: &Cx, account: &Account, code: &str, reason: &str) -> Words {
    let id = format!("own-problem-{code}");
    let id = if cx.i18n.has(&id) { id } else { "own-problem-other".into() };
    let title = if is_note(code) { "own-warning" } else { "own-problem" };
    let mut words = Words::new(cx, title, &[]).state(Tone::Bad, cx.t(&id));
    let help = format!("own-help-{code}");
    if cx.i18n.has(&help) {
        words = words.more(&cx.t(&help));
    }
    if code == "share_not_allowed" && !account.control_url.is_empty() {
        words = words.more(&cx.t("drive-own-server"));
    }
    words.more(reason)
}

impl Screen {
    pub fn is_open(&self) -> bool {
        self.open
    }

    /// A change goes on, and its error stays until it was seen.
    pub fn close(&mut self) {
        (self.open, self.view, self.answer) = (false, View::List, Answer::None);
        self.form = Form::default();
    }

    /// The row that opens the page. This is the only way to it.
    pub fn link(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        let Some(sharing) = &account.sharing else { return }; // an older layer
        let holds = self.flows.get(&account.id).is_some_and(|flow| flow.busy() || !flow.error.is_empty());
        if !experimental::shown(ui, cx, Feature::Folders, holds) {
            return;
        }
        let (tone, line) = match sharing {
            Sharing { problem, .. } if problem == CONSENT => (Tone::Unknown, cx.t("own-line-unknown")),
            Sharing { problem, .. } if is_note(problem) => (Tone::Bad, cx.t(&format!("own-problem-{problem}"))),
            Sharing { problem, .. } if !problem.is_empty() && problem != "not_connected" => {
                (Tone::Bad, cx.t("own-line-problem"))
            }
            Sharing { served: 1.., .. } => (Tone::Warn, cx.t("own-line-on")),
            Sharing { on: true, .. } => (Tone::Info, cx.t("own-line-none")),
            _ => (Tone::Idle, cx.t("own-line-off")),
        };
        let words = Words::new(cx, "own-title", &["own-info"]).state(tone, line);
        self.open |= rows::group(ui, cx, "", false, |group| group.link(words.row().icon(Icon::Widen)).clicked());
        parts::gap(ui);
    }

    pub fn header(&mut self, ui: &mut Ui, cx: &mut Cx) {
        let (t, i18n) = (Tokens::new(cx.theme), cx.i18n);
        let busy = self.busy(cx);
        let (choose, title) = match &self.view {
            View::List => (!busy, "own-title"),
            View::Add => (false, "own-add"),
            View::Share(_) => (false, "own-share"),
        };
        let right = |ui: &mut Ui| {
            if choose {
                nodes::picker(ui, cx);
            }
        };
        if !parts::sub_header(ui, &t, i18n, &i18n.t(title), right) || busy {
            return; // nothing leaves while a call could still fail
        }
        if self.view == View::List {
            self.close();
        }
        self.view = View::List;
        ui.ctx().request_repaint();
    }

    fn busy(&self, cx: &Cx) -> bool {
        cx.account.as_ref().and_then(|id| self.flows.get(id)).is_some_and(ask::Flow::busy)
    }

    /// Takes the answers, and asks for the list if it is not known.
    fn update(&mut self, ui: &Ui, cx: &Cx, account: &Account) {
        let basis = basis(account);
        if self.basis != basis || cx.view.link != Link::Connected {
            if self.basis.0 != account.id {
                (self.view, self.form) = (View::List, Form::default());
                self.picking = None; // it was for the other one
                self.error.clear();
            }
            (self.basis, self.answer) = (basis, Answer::None);
        }
        if let Answer::Asked(job) = &self.answer
            && let Some(result) = job.take()
        {
            self.answer = read(result);
        }
        if matches!(self.answer, Answer::None) && cx.view.link == Link::Connected {
            self.answer = Answer::Asked(cx.call(ui, Call::DriveShares { id: account.id.clone() }));
        }
        let Some(picked) = self.picking.as_ref().and_then(Task::take) else { return };
        self.picking = None;
        match picked {
            Picked::Canceled => {}
            Picked::NoDialog => self.error = cx.t("files-no-dialog").into(),
            Picked::Paths(paths) => match paths.into_iter().next().map(|path| path.into_os_string().into_string()) {
                Some(Ok(folder)) => {
                    // A name that the person has typed stays.
                    if self.form.name.is_empty() || self.form.name == name_for(&self.form.folder) {
                        self.form.name = name_for(&folder);
                    }
                    self.form.folder = folder;
                }
                // Another path than the chosen one would be wrong.
                Some(Err(_)) => self.error = cx.t("own-bad-path").into(),
                None => {}
            },
        }
    }

    pub fn ui(&mut self, ui: &mut Ui, cx: &mut Cx) {
        let (t, view) = (Tokens::new(cx.theme), cx.view);
        let account = view.snapshot.accounts.iter().find(|a| Some(&a.id) == cx.account.as_ref());
        let Some((account, sharing)) = account.and_then(|a| Some((a, a.sharing.as_ref()?))) else {
            parts::empty_state(ui, &t, Icon::Info, &cx.t("own-none-here"), "", None);
            return;
        };
        self.flows.retain(|id, _| view.snapshot.accounts.iter().any(|a| a.id == *id));
        let done = self.flows.entry(account.id.clone()).or_default().update(ui, cx);
        if let Some(change) = done {
            self.answer = Answer::None;
            if change.is_some_and(|change| matches!(change.action.as_str(), "add" | "rename" | "remove")) {
                (self.view, self.form) = (View::List, Form::default());
            }
        }
        self.update(ui, cx, account);
        let busy = self.busy(cx);
        let mut act = None;
        let list = match &self.answer {
            Answer::Came(list) => Some(list),
            Answer::Failed(why) => {
                parts::card(ui, &t, |ui| why.show(ui, cx));
                parts::gap(ui);
                None
            }
            Answer::None | Answer::Asked(_) => None,
        };
        match (&self.view, list) {
            (View::Add, _) => act = add(ui, cx, account, &mut self.form, (busy, self.picking.is_some())),
            (View::Share(name), Some(list)) => match list.shares.iter().find(|share| share.name == *name) {
                Some(share) => act = details(ui, cx, account, share, (&mut self.form, busy)),
                None => {
                    let words = Words::new(cx, "own-share", &[]).state(Tone::Info, cx.t("own-removed"));
                    rows::group(ui, cx, "", false, |group| group.fact(words.row()));
                }
            },
            (_, list) => act = overview(ui, cx, account, (sharing, list), busy),
        }
        let flow = self.flows.entry(account.id.clone()).or_default();
        rows::result(ui, cx, "own", flow.busy().then_some("app-working"), &flow.error);
        if !self.error.is_empty() {
            rows::result(ui, cx, "own folder", None, &self.error);
        }
        match act {
            None => {}
            Some(Act::Show(view)) => {
                self.form = Form::default();
                if let View::Share(name) = &view {
                    self.form.name.clone_from(name);
                }
                self.view = view;
                flow.error.clear();
                ui.ctx().request_repaint();
            }
            Some(Act::Change(change)) => flow.start(ui, cx, change),
            Some(Act::Forget) => flow.forget(ui, change(account, "off")),
            Some(Act::Again) => {
                self.answer = Answer::None;
                ui.ctx().request_repaint(); // it is asked for in the next frame
            }
            Some(Act::Pick) => {
                self.error.clear();
                self.picking = Some((self.system.pick)(ui.ctx(), Pick::Folder));
            }
        }
        flow.ask(ui, cx);
    }
}

fn change(account: &Account, action: &str) -> DriveShareChange {
    DriveShareChange { id: account.id.clone(), action: action.into(), ..DriveShareChange::default() }
}

/// Whether it is on, why it may not work, and all folders.
fn overview(
    ui: &mut Ui,
    cx: &Cx,
    account: &Account,
    (sharing, list): (&Sharing, Option<&DriveShares>),
    busy: bool,
) -> Option<Act> {
    let mut act = None;
    let problem_now = match list {
        Some(list) => (list.problem.as_str(), list.reason.as_str()),
        None => (sharing.problem.as_str(), sharing.reason.as_str()),
    };
    let unknown = problem_now.0 == CONSENT;
    let impossible = !problem_now.0.is_empty() && problem_now.0 != UNSAVED;
    // Off always works, also if the list is not known.
    let on = list.map_or(sharing.on, |list| list.on);
    let blocked = match list {
        _ if rows::offline(cx).is_some() => rows::offline(cx),
        _ if on || unknown => None,
        None => Some(cx.t("own-asking")),
        Some(_) if impossible => Some(cx.t("own-impossible")),
        Some(list) if list.shares.is_empty() => Some(cx.t("own-add-first")),
        Some(_) => None,
    };
    rows::group(ui, cx, "", busy, |group| {
        let (tone, line) = match (on, sharing.served) {
            _ if unknown => (Tone::Unknown, cx.t("own-line-unknown")),
            (false, 0) => (Tone::Idle, cx.t("own-line-off")),
            (_, 0) => (Tone::Info, cx.t("own-line-none")),
            _ => (Tone::Warn, cx.t("own-line-on")),
        };
        let words = Words::new(cx, "own-switch", &["own-info", "own-info-when"]).state(tone, line).blocked(blocked);
        if let Some(on) = rows::switch(group, &words, (!unknown).then_some(on)) {
            act = Some(Act::Change(change(account, if on { "on" } else { "off" })));
        }
    });
    if !problem_now.0.is_empty() {
        rows::problem(ui, cx, "own problem", &problem(cx, account, problem_now.0, problem_now.1));
    }
    if unknown {
        parts::gap(ui);
        rows::group(ui, cx, "", busy, |group| {
            let words = Words::new(cx, "own-reset", &["own-reset-info"]).line(cx.t("own-ready-line"));
            if group.button(words.blocked(rows::offline(cx)).row(), &cx.t("own-reset-button")).clicked() {
                act = Some(Act::Forget);
            }
        });
    }
    if list.is_some_and(|list| list.shields_up) {
        let words = Words::new(cx, "own-shields", &["own-shields-info"]).state(Tone::Warn, cx.t("own-shields-line"));
        rows::problem(ui, cx, "own shields", &words);
    }
    if on && list.is_some_and(|list| list.shares.iter().any(|share| share.state == "new")) {
        parts::gap(ui);
        rows::group(ui, cx, "", busy, |group| {
            let words = Words::new(cx, "own-agree", &["own-agree-info"]).state(Tone::Warn, cx.t("own-agree-line"));
            let words = words.blocked(rows::offline(cx));
            if group.button(words.row(), &cx.t("own-agree-button")).clicked() {
                act = Some(Act::Change(change(account, "on")));
            }
        });
    }
    parts::gap(ui);
    rows::group(ui, cx, "own-folders", busy, |group| {
        match list {
            Some(list) if list.known && list.shares.is_empty() => {
                group.fact(Words::new(cx, "own-empty", &[]).state(Tone::Idle, cx.t("own-empty-line")).row());
            }
            Some(list) if list.known => {
                for share in &list.shares {
                    let (tone, line) = state(cx.i18n, share);
                    let line = if share.path.is_empty() { line } else { format!("{line} · {}", share.path) };
                    if group.link(Row::new(&share.name).icon(Icon::File).state(tone, &line)).clicked() {
                        act = Some(Act::Show(View::Share(share.name.clone())));
                    }
                }
            }
            Some(_) => group.fact(Words::new(cx, "own-empty", &[]).state(Tone::Unknown, cx.t("own-not-known")).row()),
            None => group.fact(Words::new(cx, "own-empty", &[]).state(Tone::Busy, cx.t("own-asking")).row()),
        }
        let why = (list.is_some() && impossible).then(|| cx.t("own-impossible"));
        let words = Words::new(cx, "own-add", &["own-add-info"]).line(cx.t("own-add-line"));
        let words = words.blocked(rows::offline(cx).or(why));
        if group.link(words.row().icon(Icon::Plus)).clicked() {
            act = Some(Act::Show(View::Add));
        }
        let again = Words::new(cx, "own-again", &["own-again-info"]).blocked(rows::offline(cx));
        if group.button(again.row(), &cx.t("drive-refresh")).clicked() {
            act = Some(Act::Again);
        }
    });
    act
}

fn name_field(group: &mut parts::Group, cx: &Cx, name: &mut String) {
    group.custom(Words::new(cx, "own-name", &["own-name-info"]).row(), rows::FIELD, |ui| {
        rows::field(ui, cx, "own-name", TextEdit::singleline(name));
    });
}

fn add(ui: &mut Ui, cx: &Cx, account: &Account, form: &mut Form, (busy, picking): (bool, bool)) -> Option<Act> {
    let mut act = None;
    rows::group(ui, cx, "", busy, |group| {
        let none = cx.t("own-folder-none");
        let folder = if form.folder.is_empty() { &none } else { &form.folder };
        let words = Words::new(cx, "own-folder", &["own-add-info"]).line(folder.clone());
        if group.button_if(!picking, words.row().icon(Icon::File), &cx.t("files-folder-change")).clicked() {
            act = Some(Act::Pick);
        }
        name_field(group, cx, &mut form.name);
    });
    parts::gap(ui);
    rows::group(ui, cx, "", busy, |group| {
        let missing = match () {
            _ if form.folder.is_empty() => Some("own-folder-none"),
            _ if form.name.trim().is_empty() => Some("own-name-missing"),
            _ => None,
        };
        let words = Words::new(cx, "own-ready", &[]).line(cx.t("own-ready-line"));
        let words = words.blocked(rows::offline(cx).or(missing.map(|id| cx.t(id))));
        if group.button(words.row(), &cx.t("own-ready-button")).clicked() {
            let (name, folder) = (form.name.trim().to_owned(), form.folder.clone());
            act = Some(Act::Change(DriveShareChange { name, folder, ..change(account, "add") }));
        }
    });
    act
}

/// One folder: what is true of it, who may use it, and what can be changed.
fn details(
    ui: &mut Ui,
    cx: &Cx,
    account: &Account,
    share: &DriveShare,
    (form, busy): (&mut Form, bool),
) -> Option<Act> {
    let mut act = None;
    let (tone, line) = state(cx.i18n, share);
    rows::group(ui, cx, "", busy, |group| {
        let words = Words::named(share.name.clone()).state(tone, line).more(&share.reason);
        let words = if share.state == "new" { words.more(&cx.t("own-agree-info")) } else { words };
        group.fact(words.row().icon(Icon::File));
        let real = match share.real.as_str() {
            "" => String::new(),
            real => cx.i18n.tf("own-real", &[("path", real.into())]),
        };
        let path = if share.path.is_empty() { cx.t("own-unknown") } else { share.path.clone() };
        group.fact(Words::new(cx, "own-folder", &[]).line(path).more(&share.path).more(&real).row());
        if let Some(access) = &share.access {
            let (tone, line) = ask::access(cx.i18n, access);
            let words = Words::new(cx, "own-access", &["own-access-info"]).state(tone, line);
            let words = ask::devices(cx.i18n, access).iter().fold(words, |words, device| words.more(device));
            group.fact(words.row());
        }
    });
    for warning in ask::warnings(share) {
        let words = Words::new(cx, warning, &[&format!("{warning}-info")]).state(Tone::Warn, cx.t("own-warning"));
        rows::problem(ui, cx, warning, &words);
    }
    parts::gap(ui);
    rows::group(ui, cx, "", busy, |group| {
        let why = if share.share_read_only.is_some() { rows::offline(cx) } else { Some(cx.t("own-unknown")) };
        let words = Words::new(cx, "own-read-only", &["own-read-only-hint"]).blocked(why);
        if let Some(read_only) = rows::switch(group, &words, share.share_read_only) {
            act = Some(Act::Change(DriveShareChange {
                name: share.name.clone(),
                read_only: Some(read_only),
                ..change(account, "read_only")
            }));
        }
    });
    parts::gap(ui);
    rows::group(ui, cx, "", busy, |group| {
        name_field(group, cx, &mut form.name);
        let name = form.name.trim();
        if name != share.name {
            let missing = name.is_empty().then(|| cx.t("own-name-missing"));
            let words = Words::new(cx, "own-rename", &["own-rename-info"]).blocked(rows::offline(cx).or(missing));
            if group.button(words.row(), &cx.t("own-rename-button")).clicked() {
                let (old, new_name) = (share.name.clone(), name.to_owned());
                let rename = DriveShareChange { name: old, new_name, ..change(account, "rename") };
                act = Some(Act::Change(rename));
            }
        }
        let words = Words::new(cx, "own-remove", &["own-remove-info"]).line(cx.t("own-remove-line"));
        if group.button(words.blocked(rows::offline(cx)).row(), &cx.t("own-remove-button")).clicked() {
            act = Some(Act::Change(DriveShareChange { name: share.name.clone(), ..change(account, "remove") }));
        }
    });
    act
}

#[cfg(test)]
mod tests;
