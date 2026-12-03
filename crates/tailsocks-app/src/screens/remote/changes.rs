//! Changing a paired device: its exit node and its settings. Each change asks
//! first and is sent once. One that could cut the device off is taken back by
//! the device itself, unless the user keeps it in time. Nothing here asks the
//! device anything without a click.

use std::time::Duration;

use eframe::egui::{Label, TextEdit, Ui};
use serde_json::Value;
use tailsocks_backend::protocol::{
    RemoteChanged, RemoteChoices, RemoteConfirmed, RemoteExitNode, RemoteGuard, RemoteRefusal, RemoteSetting,
    RemoteStatus,
};
use tailsocks_backend::{Account, Call, Error};

use super::question::{Change, elevate_lengths, share_name_ok, title};
use super::{parse, problem, why};
use crate::design::parts::{self, Dialog, Group, Look, Row};
use crate::design::{Icon, Tokens, Tone};
use crate::i18n::I18n;
use crate::screens::device;
use crate::ui::{Cx, Job};

#[derive(Clone, Copy, Debug, PartialEq)]
enum Asked {
    Choices,
    Change(&'static str),
    Confirm,
}

/// A change that the device takes back unless it is kept. The times are those
/// of egui, in seconds. The device's own clock decides.
struct Waiting {
    id: String,
    key: String,
    until: f64,
    from: f64,
}

impl Waiting {
    fn new(guard: RemoteGuard, now: f64) -> Waiting {
        let RemoteGuard { id, key, left, after } = guard;
        Waiting { id, key, until: now + left as f64, from: now + after as f64 }
    }
}

#[derive(Default)]
pub struct Changes {
    job: Option<(Asked, Job)>,
    choices: Option<RemoteChoices>,
    /// The change that the user is asked about.
    asks: Option<Change>,
    /// Selected duration in seconds while asking for full rights.
    elevate_pick: Option<i64>,
    waiting: Option<Waiting>,
    /// What the last change did, as a mark, a title and more words.
    note: Option<(Tone, String, String)>,
    /// Of the networks that the device offers.
    draft: Option<String>,
    /// The device may be different from what is shown: it has to be read again.
    pub stale: bool,
    /// Why the pairing has ended.
    pub ended: Option<String>,
}

fn now(ui: &Ui) -> f64 {
    ui.input(|input| input.time)
}

fn node_name(i18n: &I18n, node: Option<&RemoteExitNode>) -> String {
    let Some(node) = node else { return i18n.t("remote-exit-none") };
    let name = if node.name.is_empty() { &node.id } else { &node.name };
    let offline = if node.online { String::new() } else { i18n.t("remote-exit-offline") };
    let all = [name.clone(), node.place.clone(), offline];
    all.into_iter().filter(|part| !part.is_empty()).collect::<Vec<_>>().join(" · ")
}

/// A value of a setting in words.
fn words(i18n: &I18n, kind: &str, value: &str) -> String {
    match (kind, value) {
        ("bool", "true") => i18n.t("remote-on"),
        ("bool", _) => i18n.t("remote-off"),
        (_, "") => i18n.t("remote-empty"),
        _ => value.to_owned(),
    }
}

/// Why a setting can't be changed.
fn lock(i18n: &I18n, lock: &str) -> Option<String> {
    let id = format!("remote-lock-{lock}");
    let known = if i18n.has(&id) { id.as_str() } else { "remote-lock-other" };
    (!lock.is_empty()).then(|| i18n.t(known))
}

fn change(i18n: &I18n, setting: &RemoteSetting, value: String) -> Change {
    Change {
        what: "setting",
        key: setting.key.clone(),
        from: words(i18n, &setting.kind, &setting.value),
        to: words(i18n, &setting.kind, &value),
        value,
        was: setting.value.clone(),
        guarded: setting.guarded,
        one_way: setting.one_way,
    }
}

impl Changes {
    pub fn is_free(&self) -> bool {
        self.job.is_none()
    }

    pub fn ask_change(&mut self, change: Change) {
        self.asks = Some(change);
    }

    /// After a new status. It is the only place where a change that was made
    /// before this page was opened comes from.
    pub fn read(&mut self, cx: &Cx, status: &RemoteStatus, now: f64) {
        (self.choices, self.draft, self.note) = (None, None, None);
        (self.asks, self.elevate_pick, self.stale) = (None, None, false); // the question was about what it was before
        let waited = self.waiting.take().is_some();
        self.waiting = status.guard.clone().filter(|guard| guard.left > 0).map(|guard| Waiting::new(guard, now));
        if waited && self.waiting.is_none() {
            self.note = Some((Tone::Info, cx.t("remote-guard-gone"), cx.t("remote-guard-gone-info")));
        }
    }

    fn refused(&mut self, cx: &Cx, title: &str, refused: &RemoteRefusal) {
        let reason = why(cx.i18n, refused);
        if matches!(refused.code.as_str(), "unauthorized" | "expired" | "not_paired") {
            self.ended = Some(reason.clone());
        }
        // What is shown is old. Only the user reads it again.
        self.stale |= refused.unknown || matches!(refused.code.as_str(), "stale" | "no_guard" | "not_found");
        self.note = Some((Tone::Bad, cx.t(title), reason));
    }

    /// Nothing is sent again after any answer.
    fn answered(&mut self, cx: &Cx, asked: Asked, result: Result<Value, Error>, now: f64) {
        // If the layer does not answer, nobody knows what the device has done.
        let lost = |reason: String| RemoteRefusal { code: "layer".into(), message: reason, after: 0, unknown: true };
        match asked {
            Asked::Choices => match parse::<RemoteChoices>(result) {
                Ok(RemoteChoices { refused: Some(refused), .. }) => {
                    self.refused(cx, "remote-choices-failed", &refused);
                }
                Ok(choices) => (self.choices, self.draft, self.note) = (Some(choices), None, None),
                Err(e) => self.note = Some((Tone::Bad, cx.t("remote-choices-failed"), e.reason(cx.i18n))),
            },
            Asked::Change(what) => {
                let failed = |e: crate::errors::Failure| lost(e.reason(cx.i18n));
                let changed = parse::<RemoteChanged>(result)
                    .unwrap_or_else(|e| RemoteChanged { refused: Some(failed(e)), ..RemoteChanged::default() });
                if let Some(refused) = &changed.refused {
                    self.refused(cx, "remote-change-failed", refused);
                } else if !changed.shown.is_empty() {
                    let prefix = match what {
                        "permission" => "remote-perm-shown",
                        "elevate" => "remote-elevate-shown",
                        _ => "remote-shown",
                    };
                    let shown = format!("{prefix}-{}", changed.shown);
                    let shown = if cx.i18n.has(&shown) { cx.t(&shown) } else { cx.t("remote-unknown") };
                    self.note = Some((Tone::Info, shown, String::new()));
                    return;
                } else if let Some(fetch) = &changed.fetch {
                    self.stale = true;
                    let sz = device::size(cx.i18n, fetch.size);
                    let info = cx
                        .i18n
                        .tf("remote-fetch-started-info", &[("name", fetch.name.as_str().into()), ("size", sz.into())]);
                    self.note = Some((Tone::Info, cx.t("remote-fetch-started"), info));
                } else {
                    self.stale = true;
                    self.note = Some(if changed.unguarded {
                        (Tone::Warn, cx.t("remote-unguarded"), cx.t("remote-unguarded-info"))
                    } else {
                        (Tone::Info, cx.t("remote-changed"), cx.t("remote-changed-info"))
                    });
                }
                if let Some(guard) = changed.guard {
                    (self.waiting, self.stale) = (Some(Waiting::new(guard, now)), true);
                }
            }
            Asked::Confirm => {
                let failed = |e: crate::errors::Failure| lost(e.reason(cx.i18n));
                let refused = parse::<RemoteConfirmed>(result).map_or_else(|e| Some(failed(e)), |c| c.refused);
                let Some(refused) = refused else {
                    (self.waiting, self.stale) = (None, true);
                    self.note = Some((Tone::Good, cx.t("remote-kept"), cx.t("remote-changed-info")));
                    return;
                };
                self.refused(cx, "remote-keep-failed", &refused);
                if refused.unknown || refused.code == "no_guard" {
                    self.waiting = None; // a new status says whether the device still waits
                } else if let Some(waiting) = self.waiting.as_mut().filter(|_| refused.code == "too_early") {
                    waiting.from = now + refused.after as f64;
                }
            }
        }
    }

    /// What has happened, and what the device will take back. It is there
    /// whether or not the status was read. `free` is whether nothing is asked.
    pub fn result_ui(
        &mut self,
        ui: &mut Ui,
        t: &Tokens,
        cx: &Cx,
        (account, node): (&Account, &str),
        (free, blocked): (bool, Option<&str>),
    ) {
        let now = now(ui);
        if let Some((asked, result)) = self.job.as_ref().and_then(|(asked, job)| Some((*asked, job.take()?))) {
            self.job = None;
            self.answered(cx, asked, result, now);
        }
        match &self.note {
            Some((Tone::Bad, title, text)) => problem_text(ui, t, cx.i18n, title, text),
            Some((tone, title, text)) => parts::setting_group(ui, t, cx.i18n, &cx.t("remote-result"), |group| {
                group.fact(Row::new(title).state(*tone, text));
            }),
            None => {}
        }
        if self.waiting.as_ref().is_some_and(|waiting| waiting.until <= now) {
            (self.waiting, self.stale) = (None, true);
            self.note = Some((Tone::Warn, cx.t("remote-guard-over"), cx.t("remote-guard-over-info")));
            ui.ctx().request_repaint();
        }
        let mut keep = None;
        if let Some(waiting) = &self.waiting {
            ui.ctx().request_repaint_after(Duration::from_secs(1)); // only the numbers
            let name = title(&waiting.key).map_or_else(|| cx.t("remote-unknown"), |title| cx.t(title));
            let left = (waiting.until - now).ceil() as i64;
            let early = (waiting.from - now).ceil() as i64;
            parts::setting_group(ui, t, cx.i18n, &cx.t("remote-guard"), |group| {
                let line = cx.i18n.tf("remote-guard-left", &[("count", left.into())]);
                group.fact(Row::new(&name).state(Tone::Warn, &line).info(&cx.t("remote-guard-info")));
                let (title, info) = (cx.t("remote-keep"), cx.t("remote-keep-info"));
                let line = match early {
                    1.. => cx.i18n.tf("remote-keep-early", &[("count", early.into())]),
                    _ => cx.t("remote-keep-line"),
                };
                let row = Row::new(&title).line(&line).info(&info).blocked(blocked);
                if group.button_if(free && early <= 0, row, &cx.t("remote-keep-now")).clicked() {
                    keep = Some(waiting.id.clone());
                }
            });
        }
        if let Some(guard) = keep {
            let call = Call::RemoteConfirm { id: account.id.clone(), node: node.to_owned(), guard };
            self.ask(ui, cx, Asked::Confirm, call);
        }
        if let Some((asked, _)) = &self.job {
            parts::waiting(
                ui,
                &cx.t(match asked {
                    Asked::Choices => "remote-probing",
                    Asked::Change(_) => "remote-changing",
                    Asked::Confirm => "remote-keeping",
                }),
            );
        }
    }

    fn ask(&mut self, ui: &Ui, cx: &Cx, asked: Asked, call: Call) {
        self.note = None;
        self.job = Some((asked, cx.call(ui, call)));
    }

    /// What can be changed. Only for a status that is current, with the name
    /// that the tailnet has for the device.
    pub fn ui(
        &mut self,
        ui: &mut Ui,
        t: &Tokens,
        cx: &Cx,
        (account, node, name): (&Account, &str, &str),
        status: &RemoteStatus,
        (free, blocked): (bool, Option<&str>),
    ) {
        // Another change would hide what is to be kept.
        let pending = self.waiting.is_some().then(|| cx.t("remote-guard-first"));
        let blocked = blocked.or(pending.as_deref());
        let denied = |op: &str| {
            let op = status.ops.iter().find(|o| o.op == op)?;
            let refused = RemoteRefusal { code: op.denied.clone(), ..RemoteRefusal::default() };
            Some((!op.denied.is_empty()).then(|| why(cx.i18n, &refused)))
        };
        let mut read = false;
        let mut asks = None;
        parts::setting_group(ui, t, cx.i18n, &cx.t("remote-changes"), |group| {
            let (title, info) = (cx.t("remote-choices"), cx.t("remote-choices-info"));
            let line = cx.t(if self.choices.is_some() { "remote-status-then" } else { "remote-status-never" });
            let row = Row::new(&title).icon(Icon::Settings).line(&line).info(&info).blocked(blocked);
            read = group.button_if(free, row, &cx.t("remote-choices-now")).clicked();
            for (op, what, title, info, button, cap) in [
                ("identify", "identify", "remote-identify", "remote-identify-info", "remote-identify-now", None),
                ("action", "reconnect", "remote-reconnect", "remote-warn-reconnect", "remote-reconnect-now", None),
                (
                    "action",
                    "reconnect_relays",
                    "remote-reconnect-relays",
                    "remote-reconnect-relays-info",
                    "remote-reconnect-relays-now",
                    Some("relays"),
                ),
            ] {
                if let Some(cap) = cap
                    && !status.caps.iter().any(|c| c == cap)
                {
                    continue;
                }
                let Some(denied) = denied(op) else { continue };
                let (title, info) = (cx.t(title), cx.t(info));
                let row = Row::new(&title).info(&info).blocked(denied.as_deref().or(blocked));
                if group.button_if(free, row, &cx.t(button)).clicked() {
                    asks = Some(Change { what, ..Change::default() });
                }
            }
            if let Some(denied) = denied("elevate.request") {
                let (title, info) = (cx.t("remote-elevate"), cx.t("remote-elevate-info"));
                let row = Row::new(&title).info(&info).blocked(denied.as_deref().or(blocked));
                if group.button_if(free, row, &cx.t("remote-elevate-now")).clicked() {
                    let lengths = elevate_lengths(status.left);
                    let default = lengths.iter().find(|(s, _)| *s == 3600).unwrap_or(&lengths[0]).0;
                    self.elevate_pick = Some(default);
                }
            }
        });
        let mut draft = self.draft.take();
        if let Some(choices) = &self.choices {
            ui.add_enabled_ui(free, |ui| {
                parts::setting_group(ui, t, cx.i18n, &cx.t("remote-settings"), |group| {
                    if let Some(denied) = denied("exit_node.set") {
                        let why_not = denied.as_deref().or(blocked);
                        asks = exit_node(group, cx.i18n, choices, why_not).or(asks.take());
                    }
                    for setting in &choices.settings {
                        let why_not = lock(cx.i18n, &setting.lock).or(blocked.map(str::to_owned));
                        let changed = match setting.kind.as_str() {
                            "cidrs" => networks(group, cx.i18n, setting, why_not.as_deref(), &mut draft),
                            _ => switch(group, cx.i18n, setting, why_not.as_deref()),
                        };
                        asks = changed.or(asks.take());
                    }
                });
            });
        }
        self.draft = draft;
        if read {
            let call = Call::RemoteChoices { id: account.id.clone(), node: node.to_owned() };
            self.ask(ui, cx, Asked::Choices, call);
        }
        if asks.is_some() {
            self.asks = asks;
        }
        self.question_ui(ui, t, cx, (account, node, name), free && blocked.is_none());
        self.elevate_ui(ui, t, cx, (account, node, name), status.left, free && blocked.is_none());
    }

    fn elevate_ui(
        &mut self,
        ui: &mut Ui,
        t: &Tokens,
        cx: &Cx,
        (account, node, name): (&Account, &str, &str),
        left: i64,
        can: bool,
    ) {
        let Some(mut chosen) = self.elevate_pick else { return };
        let lengths = elevate_lengths(left);
        if !lengths.iter().any(|(secs, _)| *secs == chosen) {
            chosen = lengths[0].0;
        }
        let change = Change { what: "elevate", value: chosen.to_string(), ..Change::default() };
        let (heading, text) = change.question(cx.i18n, name);
        let (yes, no) = (cx.t(change.button()), cx.t("settings-cancel"));
        let dialog = Dialog::new(ui.ctx(), "remote elevate", &heading, 460.0);
        let content = |ui: &mut Ui| {
            for line in &text {
                ui.add(Label::new(line).wrap());
            }
            for (secs, key) in &lengths {
                ui.radio_value(&mut chosen, *secs, cx.t(key));
            }
        };
        let (clicked, left_dialog) = dialog.show(ui.ctx(), t, content, |ui, opened| {
            let all = [(yes.as_str(), Look::Primary, can), (no.as_str(), Look::Plain, true)];
            parts::choices(ui, t, &all, opened)
        });
        if clicked.is_none() && !left_dialog {
            self.elevate_pick = Some(chosen);
            return;
        }
        self.elevate_pick = None;
        if clicked == Some(0) {
            let change = Change { what: "elevate", value: chosen.to_string(), ..Change::default() };
            let call = change.call(account.id.clone(), node.to_owned());
            self.ask(ui, cx, Asked::Change("elevate"), call);
        }
    }

    /// `can` is checked again here: it may have changed since the click.
    fn question_ui(
        &mut self,
        ui: &mut Ui,
        t: &Tokens,
        cx: &Cx,
        (account, node, name): (&Account, &str, &str),
        can: bool,
    ) {
        let Some(change) = &mut self.asks else { return };
        let (heading, text) = change.question(cx.i18n, name);
        let (yes, no) = (cx.t(change.button()), cx.t("settings-cancel"));
        let share_add = change.what == "share_add";
        let valid = !share_add || share_name_ok(change.key.trim());
        let dialog = Dialog::new(ui.ctx(), "remote change", &heading, 460.0);
        let content = |ui: &mut Ui| {
            for text in &text {
                ui.add(Label::new(text).wrap());
            }
            if share_add {
                let mut draft = change.key.clone();
                let label = cx.t("remote-share-name");
                ui.label(format!("{label}:"));
                if ui.add(TextEdit::singleline(&mut draft).desired_width(240.0)).accessible_name(&label).changed() {
                    change.key = draft;
                }
                if !share_name_ok(change.key.trim()) {
                    parts::hint(ui, t, &cx.t("remote-share-name-rule"));
                }
            }
        };
        let (clicked, left) = dialog.show(ui.ctx(), t, content, |ui, opened| {
            let all = [(yes.as_str(), Look::Primary, can && valid), (no.as_str(), Look::Plain, true)];
            parts::choices(ui, t, &all, opened)
        });
        if clicked.is_none() && !left {
            return;
        }
        let mut change = change.clone();
        if share_add {
            change.key = change.key.trim().to_owned();
        }
        let call = change.call(account.id.clone(), node.to_owned());
        let what = change.what;
        self.asks = None;
        if clicked == Some(0) {
            self.ask(ui, cx, Asked::Change(what), call);
        }
    }
}

/// Like [`problem`], for a title that is not a message.
fn problem_text(ui: &mut Ui, t: &Tokens, i18n: &I18n, title: &str, text: &str) {
    problem(ui, t, i18n, "remote-result", &format!("{title}\n{text}"));
}

fn exit_node(group: &mut Group, i18n: &I18n, choices: &RemoteChoices, blocked: Option<&str>) -> Option<Change> {
    let current = choices.current.as_ref();
    let was = current.map(|node| node.id.clone()).unwrap_or_default();
    let mut all = vec![(String::new(), node_name(i18n, None))];
    all.extend(choices.exit_nodes.iter().map(|choice| {
        let name = node_name(i18n, Some(&choice.node));
        let name = if choice.suggested { format!("{name} · {}", i18n.t("remote-suggested")) } else { name };
        (choice.node.id.clone(), name)
    }));
    if let Some(gone) = current.filter(|node| !all.iter().any(|(id, _)| *id == node.id)) {
        all.push((gone.id.clone(), node_name(i18n, Some(gone))));
    }
    let (title, info) = (i18n.t("remote-exit"), i18n.t("remote-set-info"));
    let row = Row::new(&title).info(&info).blocked(blocked);
    let value = group.choice(row, &was, &all)?;
    let to = all.into_iter().find(|(id, _)| *id == value).map(|(_, name)| name).unwrap_or_default();
    let from = node_name(i18n, current);
    Some(Change { what: "exit_node", value, was, from, to, guarded: choices.guarded, ..Change::default() })
}

/// It shows what the device has told, and not what was clicked.
fn switch(group: &mut Group, i18n: &I18n, setting: &RemoteSetting, blocked: Option<&str>) -> Option<Change> {
    let (title, info) = (i18n.t(title(&setting.key)?), i18n.t("remote-set-info"));
    let row = Row::new(&title).info(&info);
    if setting.value.is_empty() {
        // Not known is neither on nor off.
        group.fact(row.state(Tone::Unknown, blocked.unwrap_or(&i18n.t("remote-unknown"))));
        return None;
    }
    let old = setting.value == "true";
    let mut on = old;
    group.switch(row.blocked(blocked), &mut on);
    (on != old).then(|| change(i18n, setting, on.to_string()))
}

/// A list of networks. At some levels it can only be made empty.
fn networks(
    group: &mut Group,
    i18n: &I18n,
    setting: &RemoteSetting,
    blocked: Option<&str>,
    draft: &mut Option<String>,
) -> Option<Change> {
    let (title, info) = (i18n.t(title(&setting.key)?), i18n.t("remote-networks-info"));
    let line = words(i18n, &setting.kind, &setting.value);
    if setting.clear_only {
        let row = Row::new(&title).line(&line).info(&info).blocked(blocked);
        let clear = group.button_if(!setting.value.is_empty(), row, &i18n.t("remote-networks-clear"));
        return clear.clicked().then(|| change(i18n, setting, String::new()));
    }
    let mut text = draft.clone().unwrap_or_else(|| setting.value.clone());
    group.custom(Row::new(&title).info(&info).blocked(blocked), 220.0, |ui| {
        let edit = TextEdit::singleline(&mut text).desired_width(220.0).hint_text("192.168.1.0/24");
        if ui.add(edit).accessible_name(&title).changed() {
            *draft = Some(text.clone());
        }
    });
    let text = draft.as_deref().map(str::trim).filter(|text| *text != setting.value)?.to_owned();
    let (save, line) = (i18n.t("remote-networks-new"), words(i18n, &setting.kind, &text));
    let row = Row::new(&save).line(&line).blocked(blocked);
    let clicked = group.button(row, &i18n.t("remote-networks-change")).clicked();
    clicked.then(|| change(i18n, setting, text))
}
