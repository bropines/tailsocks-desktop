//! Changes in a share: a new folder, another name, deleting, and moving. The
//! layer checks every name and says why it did not work. Nothing is shown as
//! done before the folder is asked for again.

use eframe::egui::{Label, RichText, TextEdit, Ui};
use serde::de::DeserializeOwned;
use serde_json::Value;
use tailsocks_backend::protocol::{DriveChange, DriveDeleted};
use tailsocks_backend::{Account, Call, Error, Link};

use super::super::{inside, problem};
use crate::design::parts::{self, Dialog, Look};
use crate::design::{Tokens, Tone};
use crate::errors::Failure;
use crate::i18n::I18n;
use crate::ui::{Cx, Job};

/// The layer takes no more in one call.
pub(super) const MOST: usize = 1000;
/// More names are only counted in the question.
const NAMED: usize = 8;

/// Why something did not work: in the user's words, and in the layer's.
#[derive(Clone, Debug, Default, PartialEq)]
pub(in super::super) struct Why {
    pub title: String,
    pub reason: String,
}

impl Why {
    pub(super) fn of_failure(i18n: &I18n, failure: &Failure) -> Why {
        let (title, reason) = failure.texts(i18n);
        Why { title, reason }
    }

    fn of_problem(i18n: &I18n, code: &str, reason: &str) -> Why {
        Why { title: problem(i18n, code).0, reason: reason.to_owned() }
    }

    pub(super) fn show(&self, ui: &mut Ui, t: &Tokens) {
        parts::status(ui, t, Tone::Bad, &self.title);
        if !self.reason.is_empty() {
            ui.add(Label::new(RichText::new(&self.reason).color(t.weak)).wrap());
        }
    }
}

fn answer<T: DeserializeOwned>(i18n: &I18n, result: Result<Value, Error>) -> Result<T, Why> {
    let value = result.map_err(|e| Why::of_failure(i18n, &e.into()))?;
    serde_json::from_value(value).map_err(|e| Why::of_failure(i18n, &e.to_string().into()))
}

/// The answer to a new folder or another name.
pub(super) fn change(i18n: &I18n, result: Result<Value, Error>) -> Result<(), Why> {
    let change: DriveChange = answer(i18n, result)?;
    if change.problem.is_empty() { Ok(()) } else { Err(Why::of_problem(i18n, &change.problem, &change.reason)) }
}

/// The names that were not deleted, with their reasons. An answer that is not
/// about each one says nothing about any.
pub(super) fn deleted(
    i18n: &I18n,
    paths: &[Vec<String>],
    result: Result<Value, Error>,
) -> Result<Vec<(String, Why)>, Why> {
    let deleted: DriveDeleted = answer(i18n, result)?;
    if deleted.items.len() != paths.len() {
        let text = format!("the layer's answer is about {} of {}", deleted.items.len(), paths.len());
        return Err(Why::of_failure(i18n, &text.into()));
    }
    let failed = deleted.items.iter().filter(|item| !item.problem.is_empty());
    let name = |path: &[String]| path.last().cloned().unwrap_or_default();
    Ok(failed.map(|item| (name(&item.path), Why::of_problem(i18n, &item.problem, &item.reason))).collect())
}

/// A name that cannot be one, before the layer is asked.
pub(super) fn bad_name(name: &str) -> Option<&'static str> {
    match name {
        "" => Some(""),
        "." | ".." => Some("dbrowse-name-dots"),
        _ if name.contains(['/', '\\']) => Some("dbrowse-name-slash"),
        _ => None,
    }
}

/// The names of what goes, as the question says it.
pub(super) fn names(paths: &[Vec<String>]) -> (Vec<&str>, usize) {
    let all: Vec<&str> = paths.iter().filter_map(|path| path.last().map(String::as_str)).collect();
    let rest = all.len().saturating_sub(NAMED);
    (all.into_iter().take(NAMED).collect(), rest)
}

enum Ask {
    /// In this folder.
    NewFolder {
        folder: Vec<String>,
        text: String,
        why: Option<Why>,
    },
    Rename {
        path: Vec<String>,
        text: String,
        why: Option<Why>,
    },
    Delete {
        paths: Vec<Vec<String>>,
    },
}

enum Kind {
    /// The question stays open until the answer.
    Change,
    Delete(Vec<Vec<String>>),
    /// The name that is moved now, and those after it with where they go.
    Move {
        name: String,
        rest: Vec<(Vec<String>, Vec<String>)>,
        any: bool,
    },
}

#[derive(Default)]
pub(in super::super) struct Ops {
    account: String,
    ask: Option<Ask>,
    running: Option<(Kind, Job)>,
    /// What was not deleted or moved: the ID of its title, and the names.
    failed: Option<(&'static str, Vec<(String, Why)>)>,
    /// A whole call did not work, such as with an older layer.
    error: Option<Why>,
}

/// What the browser does after an answer.
#[derive(Debug, Default, PartialEq)]
pub(in super::super) struct Done {
    pub refresh: bool,
    pub forget_choice: bool,
}

impl Ops {
    pub(super) fn busy(&self) -> bool {
        self.running.is_some()
    }

    fn at(&mut self, account: &Account) {
        if self.account != account.id {
            *self = Ops { account: account.id.clone(), ..Ops::default() };
        }
    }

    pub(super) fn new_folder(&mut self, account: &Account, folder: &[String]) {
        self.at(account);
        self.ask = Some(Ask::NewFolder { folder: folder.to_vec(), text: String::new(), why: None });
    }

    pub(super) fn rename(&mut self, account: &Account, path: Vec<String>) {
        self.at(account);
        let text = path.last().cloned().unwrap_or_default();
        self.ask = Some(Ask::Rename { path, text, why: None });
    }

    pub(super) fn delete(&mut self, account: &Account, paths: Vec<Vec<String>>) {
        self.at(account);
        self.ask = Some(Ask::Delete { paths });
    }

    /// Moves one after another: each is a call of its own. `refused` cannot
    /// go where they were dragged.
    pub(super) fn move_all(
        &mut self,
        ui: &Ui,
        cx: &Cx,
        account: &Account,
        mut all: Vec<(Vec<String>, Vec<String>)>,
        refused: Vec<(String, Why)>,
    ) {
        self.at(account);
        if self.busy() {
            return;
        }
        self.error = None;
        self.failed = (!refused.is_empty()).then_some(("dbrowse-not-moved", refused));
        all.reverse();
        self.next_move(ui, cx, all, false);
    }

    fn next_move(&mut self, ui: &Ui, cx: &Cx, mut rest: Vec<(Vec<String>, Vec<String>)>, any: bool) {
        let Some((path, to)) = rest.pop() else { return };
        let name = path.last().cloned().unwrap_or_default();
        let job = cx.call(ui, Call::DriveRename { id: self.account.clone(), path, to });
        self.running = Some((Kind::Move { name, rest, any }, job));
    }

    /// Call it in each frame. It draws the open question over the window.
    pub(super) fn tick(&mut self, ui: &Ui, cx: &Cx, t: &Tokens, account: &Account) -> Done {
        if self.account != account.id {
            *self = Ops::default();
            return Done::default();
        }
        let done = self.poll(ui, cx);
        self.question(ui, cx, t);
        done
    }

    fn poll(&mut self, ui: &Ui, cx: &Cx) -> Done {
        let Some(result) = self.running.as_ref().and_then(|(_, job)| job.take()) else { return Done::default() };
        let (kind, _) = self.running.take().expect("it has just answered");
        let i18n = cx.i18n;
        match kind {
            Kind::Change => match change(i18n, result) {
                Ok(()) => {
                    self.ask = None;
                    Done { refresh: true, forget_choice: true }
                }
                Err(found) => {
                    if let Some(Ask::NewFolder { why, .. } | Ask::Rename { why, .. }) = &mut self.ask {
                        *why = Some(found);
                    }
                    Done::default()
                }
            },
            Kind::Delete(paths) => match deleted(i18n, &paths, result) {
                Ok(failed) => {
                    self.failed = (!failed.is_empty()).then_some(("dbrowse-not-deleted", failed));
                    Done { refresh: true, forget_choice: true }
                }
                Err(why) => {
                    self.error = Some(why);
                    Done::default()
                }
            },
            Kind::Move { name, rest, any } => {
                let moved = match change(i18n, result) {
                    Ok(()) => true,
                    Err(why) => {
                        let failed = &mut self.failed.get_or_insert(("dbrowse-not-moved", Vec::new())).1;
                        failed.push((name, why));
                        false
                    }
                };
                if !rest.is_empty() {
                    self.next_move(ui, cx, rest, any || moved);
                    return Done::default();
                }
                Done { refresh: any || moved, forget_choice: true }
            }
        }
    }

    /// What did not work, until the user has seen it.
    pub(super) fn notices(&mut self, ui: &mut Ui, cx: &Cx, t: &Tokens) {
        let mut seen = false;
        if let Some(why) = &self.error {
            parts::card(ui, t, |ui| {
                why.show(ui, t);
                seen = ui.add(parts::button(t, &cx.t("app-dismiss"), false)).clicked();
            });
            parts::gap(ui);
        }
        if let Some((title, failed)) = &self.failed {
            let title = cx.i18n.tf(title, &[("count", failed.len().into())]);
            parts::notice(ui, t, Tone::Bad, &title, |ui| {
                for (n, (name, why)) in failed.iter().enumerate() {
                    ui.push_id(n, |ui| {
                        ui.add(Label::new(RichText::new(name).strong()).truncate());
                        why.show(ui, t);
                    });
                }
                seen |= ui.add(parts::button(t, &cx.t("app-dismiss"), false)).clicked();
            });
            parts::gap(ui);
        }
        if seen {
            (self.error, self.failed) = (None, None);
        }
    }

    fn question(&mut self, ui: &Ui, cx: &Cx, t: &Tokens) {
        let Some(ask) = &mut self.ask else { return };
        let busy = self.running.is_some();
        let can = cx.view.link == Link::Connected && !busy;
        let id = format!("drive change {}", self.account);
        let (answer, call) = match ask {
            Ask::NewFolder { folder, text, why } => {
                let (title, yes) = (cx.t("dbrowse-new-folder"), cx.t("dbrowse-create"));
                let answer = named(ui, cx, t, (&id, &title, &yes), text, why.as_ref(), can);
                let call = Call::DriveMkdir { id: self.account.clone(), path: inside(folder, text) };
                (answer, Some((Kind::Change, call)))
            }
            Ask::Rename { path, text, why } => {
                let (title, yes) = (cx.t("dbrowse-rename"), cx.t("dbrowse-rename-yes"));
                let answer = named(ui, cx, t, (&id, &title, &yes), text, why.as_ref(), can);
                let parent = &path[..path.len().saturating_sub(1)];
                let same = path.last() == Some(text);
                let call = Call::DriveRename { id: self.account.clone(), path: path.clone(), to: inside(parent, text) };
                (answer, (!same).then_some((Kind::Change, call)))
            }
            Ask::Delete { paths } => {
                let answer = delete_question(ui, cx, t, &id, paths, can);
                let call = Call::DriveDelete { id: self.account.clone(), paths: paths.clone() };
                (answer, Some((Kind::Delete(paths.clone()), call)))
            }
        };
        match (answer, call) {
            (Some(false), _) | (Some(true), None) => self.ask = None,
            (Some(true), Some((kind, call))) => {
                if !matches!(kind, Kind::Change) {
                    self.ask = None;
                }
                (self.failed, self.error) = (None, None);
                if let Some(Ask::NewFolder { why, .. } | Ask::Rename { why, .. }) = &mut self.ask {
                    *why = None;
                }
                self.running = Some((kind, cx.call(ui, call)));
            }
            (None, _) => {}
        }
    }
}

/// A question with a name field. Enter is "yes".
fn named(
    ui: &Ui,
    cx: &Cx,
    t: &Tokens,
    (id, title, yes): (&str, &str, &str),
    text: &mut String,
    why: Option<&Why>,
    can: bool,
) -> Option<bool> {
    let bad = bad_name(text);
    let can = can && bad.is_none();
    let cancel = cx.t("files-cancel");
    let all = [(yes, Look::Primary, can), (cancel.as_str(), Look::Plain, true)];
    let mut entered = false;
    let content = |ui: &mut Ui| {
        let label = cx.t("dbrowse-name");
        let field = TextEdit::singleline(text).hint_text(label.as_str()).desired_width(f32::INFINITY);
        let field = ui.add(field).accessible_name(label.as_str());
        entered = field.lost_focus() && ui.input(|i| i.key_pressed(eframe::egui::Key::Enter));
        if let Some(bad) = bad.filter(|bad| !bad.is_empty()) {
            parts::status(ui, t, Tone::Bad, &cx.t(bad));
        }
        if let Some(why) = why {
            why.show(ui, t);
        }
    };
    let (clicked, left) = Dialog::new(ui.ctx(), id, title, 420.0)
        .show(ui.ctx(), t, content, |ui, opened| parts::choices(ui, t, &all, opened));
    match clicked {
        Some(n) => Some(n == 0),
        None if entered && can => Some(true),
        None => left.then_some(false),
    }
}

fn delete_question(ui: &Ui, cx: &Cx, t: &Tokens, id: &str, paths: &[Vec<String>], can: bool) -> Option<bool> {
    let too_many = paths.len() > MOST;
    let title = cx.i18n.tf("dbrowse-delete-title", &[("count", paths.len().into())]);
    let (yes, cancel) = (cx.t("dbrowse-delete-yes"), cx.t("files-cancel"));
    let all = [(yes.as_str(), Look::Danger, can && !too_many), (cancel.as_str(), Look::Plain, true)];
    let device = paths.first().and_then(|path| path.first()).cloned().unwrap_or_default();
    let content = |ui: &mut Ui| {
        let (shown, rest) = names(paths);
        for name in shown {
            ui.add(Label::new(RichText::new(name).strong()).truncate());
        }
        if rest > 0 {
            parts::hint(ui, t, &cx.i18n.tf("files-more", &[("count", rest.into())]));
        }
        let text = cx.i18n.tf("dbrowse-delete-text", &[("device", device.as_str().into())]);
        ui.add(Label::new(text).wrap());
        if too_many {
            let text = cx.i18n.tf("dbrowse-too-many", &[("count", MOST.into())]);
            parts::status(ui, t, Tone::Bad, &text);
        }
    };
    let (clicked, left) = Dialog::new(ui.ctx(), id, &title, 480.0)
        .show(ui.ctx(), t, content, |ui, opened| parts::choices(ui, t, &all, opened));
    clicked.map(|n| n == 0).or(left.then_some(false))
}

#[cfg(test)]
mod tests {
    use serde_json::json;

    use super::*;

    fn path(text: &str) -> Vec<String> {
        text.split('/').map(str::to_owned).collect()
    }

    #[test]
    fn a_change_says_why_it_did_not_work() {
        let i18n = I18n::new(Some("en"));
        assert_eq!(change(&i18n, Ok(json!({}))), Ok(()));
        let exists = change(&i18n, Ok(json!({"problem": "exists", "reason": "MKCOL: 405"}))).unwrap_err();
        assert_eq!(
            (exists.title.as_str(), exists.reason.as_str()),
            ("Something with this name is already here", "MKCOL: 405")
        );
        let other = change(&i18n, Ok(json!({"problem": "new_one", "reason": "its words"}))).unwrap_err();
        assert_eq!((other.title, other.reason), (i18n.t("drive-problem-other"), "its words".into()));
        let old = Error { reason_code: String::new(), code: "bad_request".into(), message: "unknown method".into() };
        let why = change(&i18n, Err(old)).unwrap_err();
        assert!(format!("{} {}", why.title, why.reason).contains("unknown method"), "{why:?}");
        assert!(change(&i18n, Ok(json!("done"))).is_err(), "an answer that cannot be read is no success");
    }

    #[test]
    fn deleting_says_which_ones_are_still_there() {
        let i18n = I18n::new(Some("en"));
        let paths = [path("nas/docs/a.txt"), path("nas/docs/old")];
        let items = json!({"items": [
            {"path": ["nas", "docs", "a.txt"]},
            {"path": ["nas", "docs", "old"], "problem": "denied", "reason": "403"},
        ]});
        let failed = deleted(&i18n, &paths, Ok(items)).unwrap();
        assert_eq!(failed.len(), 1);
        assert_eq!((failed[0].0.as_str(), failed[0].1.reason.as_str()), ("old", "403"));
        let why = deleted(&i18n, &paths, Ok(json!({"items": []}))).unwrap_err();
        assert!(why.title.contains("about 0 of 2"), "{why:?}");
        let why = deleted(&i18n, &paths, Ok(json!({"items": [{"path": []}]}))).unwrap_err();
        assert!(why.title.contains("about 1 of 2"), "{why:?}");
    }

    #[test]
    fn names_are_checked_only_for_what_cannot_be_one() {
        for (name, bad) in [
            ("", Some("")),
            (".", Some("dbrowse-name-dots")),
            ("..", Some("dbrowse-name-dots")),
            ("a/b", Some("dbrowse-name-slash")),
            (r"a\b", Some("dbrowse-name-slash")),
            ("New folder", None),
            (".hidden", None),
            ("Фото 2026", None),
        ] {
            assert_eq!(bad_name(name), bad, "{name:?}");
        }
        let many: Vec<_> = (0..11).map(|n| path(&format!("nas/docs/{n}"))).collect();
        let (shown, rest) = names(&many);
        assert_eq!((shown.len(), shown[0], rest), (NAMED, "0", 3));
    }
}
