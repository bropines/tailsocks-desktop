//! Files and folders of this computer that go to a share. The layer uploads
//! them, also after the window is closed, and never replaces a name that is
//! there. What it says about them is shown as it says it.

use std::collections::HashMap;

use eframe::egui::Ui;
use serde_json::Value;
use tailsocks_backend::protocol::{DownloadState, DriveUpload, DriveUploadsBegun};
use tailsocks_backend::{Account, Call, Link};

use super::super::super::super::page;
use super::super::super::{fraction, more, name, progress_text, short, size, texts};
use super::super::{problem, small, whole};
use super::ops::{MOST, Why};
use crate::design::{Icon, Tokens, Tone, parts};
use crate::errors::Failure;
use crate::i18n::I18n;
use crate::system::{Pick, Picked, System, Task};
use crate::ui::{Cx, Job};

/// More than these are only counted.
const SHOWN: usize = super::super::super::SHOWN_FILES;

#[derive(Default)]
pub(in super::super) struct Uploads {
    account: String,
    /// For this folder.
    picking: Option<(Vec<String>, Task<Picked>)>,
    /// Dropped on the window while this folder was open.
    dropped: Option<(Vec<String>, Vec<String>)>,
    /// The local paths that the layer was asked for.
    asked: Option<(Vec<String>, Job)>,
    /// A cancel. Its result is the next snapshot, or an error.
    canceling: Option<Job>,
    /// The names and the reasons of those that are not in the queue.
    failed: Vec<(String, String)>,
    error: Option<Why>,
    /// Those that were running, by their ID, with their folder.
    watched: HashMap<String, Vec<String>>,
}

/// What the only button of an upload does.
pub(super) enum Action {
    Call(Box<Call>),
    /// The folder that it went to.
    Open(Vec<String>),
}

/// The state in words.
pub(super) fn state(state: DownloadState) -> &'static str {
    match state {
        DownloadState::Queued => "drive-queued",
        DownloadState::Loading => "dbrowse-uploading",
        DownloadState::Done => "dbrowse-uploaded",
        DownloadState::Failed => "dbrowse-not-uploaded",
        DownloadState::Canceled => "drive-canceled",
        DownloadState::Unknown => "files-unknown",
    }
}

fn folder_of(upload: &DriveUpload) -> Vec<String> {
    upload.path[..upload.path.len().saturating_sub(1)].to_vec()
}

pub(super) fn action(id: &str, upload: &DriveUpload) -> Option<(&'static str, Action)> {
    let id = id.to_owned();
    match upload.state {
        DownloadState::Queued | DownloadState::Loading => {
            Some(("files-cancel", Action::Call(Box::new(Call::DriveCancelUpload { id, upload: upload.id.clone() }))))
        }
        DownloadState::Failed | DownloadState::Canceled => {
            let call = Call::DriveUpload { id, folder: folder_of(upload), files: vec![upload.local.clone()] };
            Some(("files-retry", Action::Call(Box::new(call))))
        }
        DownloadState::Done => Some(("dbrowse-open-folder", Action::Open(folder_of(upload)))),
        DownloadState::Unknown => None,
    }
}

/// Those that are not in the queue, with their reasons. An answer that is not
/// about each one says nothing about any.
pub(super) fn begun(files: &[String], answer: Value) -> Result<Vec<(String, String)>, Failure> {
    let begun = serde_json::from_value::<DriveUploadsBegun>(answer).map_err(|e| Failure::from(e.to_string()))?.items;
    if begun.len() != files.len() || begun.iter().any(|one| one.upload.is_empty() == one.error.is_empty()) {
        return Err(format!("the layer's answer is about {} of {} files", begun.len(), files.len()).into());
    }
    let failed = files.iter().zip(begun).filter(|(_, one)| !one.error.is_empty());
    Ok(failed.map(|(file, one)| (file.clone(), one.error)).collect())
}

/// Whether one that was running has gone into `folder`. Then the folder is
/// asked for again.
pub(super) fn finished(watched: &mut HashMap<String, Vec<String>>, uploads: &[DriveUpload], folder: &[String]) -> bool {
    let mut refresh = false;
    for upload in uploads {
        match upload.state {
            DownloadState::Queued | DownloadState::Loading => {
                watched.insert(upload.id.clone(), folder_of(upload));
            }
            state => {
                let was = watched.remove(&upload.id);
                refresh |= state == DownloadState::Done && was.as_deref() == Some(folder);
            }
        }
    }
    watched.retain(|id, _| uploads.iter().any(|upload| upload.id == *id));
    refresh
}

/// Why it failed: in the user's language if that is known, and then the layer's words.
fn failure(i18n: &I18n, upload: &DriveUpload) -> (String, String) {
    let words = [upload.reason.as_str(), upload.error.as_str()].join("\n").trim().to_owned();
    if upload.problem.is_empty() {
        return (words, String::new());
    }
    let (title, help) = problem(i18n, &upload.problem);
    (title, [help, words].join("\n").trim().to_owned())
}

impl Uploads {
    fn at(&mut self, account: &Account) {
        if self.account != account.id {
            *self = Uploads { account: account.id.clone(), ..Uploads::default() };
        }
    }

    pub(super) fn busy(&self) -> bool {
        self.picking.is_some() || self.asked.is_some()
    }

    pub(super) fn pick(&mut self, ui: &Ui, system: &System, account: &Account, folder: &[String], what: Pick) {
        self.at(account);
        (self.error, self.failed) = (None, Vec::new());
        self.picking = Some((folder.to_vec(), (system.pick)(ui.ctx(), what)));
    }

    /// They are sent in the next frame.
    pub(super) fn drop(&mut self, folder: Vec<String>, files: Vec<String>) {
        self.dropped = Some((folder, files));
    }

    /// Call it in each frame. Returns whether `folder` has changed.
    pub(in super::super) fn tick(&mut self, ui: &Ui, cx: &Cx, account: &Account, folder: &[String]) -> bool {
        self.at(account);
        if let Some(picked) = self.picking.as_ref().and_then(|(_, task)| task.take()) {
            let (to, _) = self.picking.take().expect("it has just answered");
            match picked {
                Picked::Canceled => {}
                Picked::NoDialog => self.error = Some(Why { title: cx.t("files-no-dialog"), reason: String::new() }),
                Picked::Paths(paths) => self.send(ui, cx, to, texts(paths).collect()),
            }
        }
        if let Some((to, files)) = self.dropped.take() {
            self.send(ui, cx, to, files);
        }
        if let Some(result) = self.asked.as_ref().and_then(|(_, job)| job.take()) {
            let (files, _) = self.asked.take().expect("it has just answered");
            match result.map_err(Failure::from).and_then(|answer| begun(&files, answer)) {
                Ok(failed) => self.failed = failed,
                Err(why) => self.error = Some(Why::of_failure(cx.i18n, &why)),
            }
        }
        if let Some(result) = self.canceling.as_ref().and_then(Job::take) {
            self.canceling = None;
            if let Err(why) = result {
                self.error = Some(Why::of_failure(cx.i18n, &why.into()));
            }
        }
        let uploads = account.drive.as_ref().map_or(&[][..], |drive| &drive.uploads);
        finished(&mut self.watched, uploads, folder)
    }

    fn send(&mut self, ui: &Ui, cx: &Cx, folder: Vec<String>, files: Vec<String>) {
        (self.error, self.failed) = (None, Vec::new());
        if files.is_empty() {
            return;
        }
        if files.len() > MOST {
            let title = cx.i18n.tf("dbrowse-too-many", &[("count", MOST.into())]);
            self.error = Some(Why { title, reason: String::new() });
            return;
        }
        let call = Call::DriveUpload { id: self.account.clone(), folder, files: files.clone() };
        self.asked = Some((files, cx.call(ui, call)));
    }

    /// What could not begin, until the user closes it.
    pub(in super::super) fn notices(&mut self, ui: &mut Ui, cx: &Cx, t: &Tokens) {
        let mut seen = false;
        if let Some(why) = &self.error {
            parts::card(ui, t, |ui| {
                why.show(ui, t);
                seen = ui.add(parts::button(t, &cx.t("app-dismiss"), false)).clicked();
            });
            parts::gap(ui);
        }
        if !self.failed.is_empty() {
            let title = cx.i18n.tf("dbrowse-not-begun", &[("count", self.failed.len().into())]);
            parts::notice(ui, t, Tone::Bad, &title, |ui| {
                for (n, (file, why)) in self.failed.iter().enumerate() {
                    ui.push_id(n, |ui| {
                        small(ui, t, file);
                        short(ui, t, cx.i18n, (file, Tone::Bad), why, "");
                    });
                }
                seen |= ui.add(parts::button(t, &cx.t("app-dismiss"), false)).clicked();
            });
            parts::gap(ui);
        }
        if seen {
            (self.error, self.failed) = (None, Vec::new());
        }
    }

    /// All that the layer knows. Returns a folder to open.
    pub(in super::super) fn list(
        &mut self,
        ui: &mut Ui,
        cx: &Cx,
        t: &Tokens,
        account: &Account,
    ) -> Option<Vec<String>> {
        let uploads = account.drive.as_ref().map_or(&[][..], |drive| &drive.uploads);
        if uploads.is_empty() {
            parts::empty_state(ui, t, Icon::Up, &cx.t("dbrowse-no-uploads"), "", None);
            return None;
        }
        let can = cx.view.link == Link::Connected && self.asked.is_none() && self.canceling.is_none();
        let mut clicked = None;
        parts::card(ui, t, |ui| {
            let over = |u: &&DriveUpload| !matches!(u.state, DownloadState::Queued | DownloadState::Loading);
            let order = uploads.iter().filter(|u| !over(u)).chain(uploads.iter().rev().filter(over));
            for (n, upload) in order.take(SHOWN).enumerate() {
                if n > 0 {
                    ui.separator();
                }
                let action = action(&account.id, upload);
                let mut pressed = false;
                let button = |ui: &mut Ui| {
                    if let Some((text, action)) = &action {
                        let can = can || matches!(action, Action::Open(_));
                        let text = cx.t(text);
                        let name = upload.path.last().map_or(String::new(), |n| format!("{text}: {n}"));
                        pressed = ui.add_enabled(can, parts::button(t, &text, false)).accessible_name(name).clicked();
                    }
                };
                ui.push_id(&upload.id, |ui| page::row(ui, button, |ui| one(ui, cx, t, upload)));
                if pressed {
                    clicked = action.map(|(_, action)| action);
                }
            }
            more(ui, cx, t, uploads.len());
        });
        match clicked? {
            Action::Call(call) => {
                if let Call::DriveUpload { folder, files, .. } = *call {
                    self.send(ui, cx, folder, files);
                } else {
                    self.error = None;
                    self.canceling = Some(cx.call(ui, *call));
                }
                None
            }
            Action::Open(folder) => Some(folder),
        }
    }
}

fn one(ui: &mut Ui, cx: &Cx, t: &Tokens, upload: &DriveUpload) {
    let Some((file, folders)) = upload.path.split_last() else { return };
    name(ui, t, file);
    small(ui, t, &folders.join(" / "));
    small(ui, t, &upload.local);
    let connected = cx.view.link == Link::Connected;
    let tone = match upload.state {
        _ if !connected => Tone::Unknown,
        DownloadState::Queued => Tone::Idle,
        DownloadState::Loading => Tone::Busy,
        DownloadState::Done => Tone::Good,
        DownloadState::Failed => Tone::Bad,
        DownloadState::Canceled => Tone::Plain,
        DownloadState::Unknown => Tone::Unknown,
    };
    let mut text = cx.t(state(upload.state));
    if upload.size >= 0 {
        text = format!("{text} · {}", size(cx.i18n, upload.size));
    }
    if !connected {
        text = format!("{} {text}", cx.t("files-last-known"));
    }
    parts::status(ui, t, tone, &text);
    if upload.state == DownloadState::Loading {
        page::progress(ui, t, fraction(upload.loaded, upload.size), file);
        parts::hint(ui, t, &progress_text(cx.i18n, upload.loaded, upload.size, upload.speed));
    }
    if let Some(tree) = &upload.tree
        && upload.state != DownloadState::Queued
    {
        let over = !matches!(upload.state, DownloadState::Loading);
        whole::show(ui, cx, t, file, &whole::progress(cx.i18n, tree, upload.loaded, over), "");
    }
    if !upload.problem.is_empty() || !upload.error.is_empty() || !upload.reason.is_empty() {
        let (line, info) = failure(cx.i18n, upload);
        short(ui, t, cx.i18n, (file, Tone::Bad), &line, &info);
    }
}

#[cfg(test)]
mod tests {
    use serde_json::json;

    use super::*;

    fn upload(id: &str, path: &str, state: DownloadState) -> DriveUpload {
        let path = path.split('/').map(str::to_owned).collect();
        DriveUpload { id: id.into(), path, local: "/home/a.txt".into(), size: 10, state, ..DriveUpload::default() }
    }

    #[test]
    fn the_folder_is_asked_for_again_when_one_that_ran_has_gone_into_it() {
        let folder = ["nas", "docs"].map(str::to_owned);
        let mut watched = HashMap::new();
        let old = upload("U0", "nas/docs/old.txt", DownloadState::Done);
        assert!(!finished(&mut watched, std::slice::from_ref(&old), &folder), "it was done before");
        let running = [old.clone(), upload("U1", "nas/docs/a.txt", DownloadState::Loading)];
        assert!(!finished(&mut watched, &running, &folder));
        let other = upload("U2", "nas/photos/b.jpg", DownloadState::Queued);
        assert!(!finished(&mut watched, &[running[1].clone(), other.clone()], &folder));
        let done = [upload("U1", "nas/docs/a.txt", DownloadState::Done), other.clone()];
        assert!(finished(&mut watched, &done, &folder));
        assert!(!finished(&mut watched, &done, &folder), "once");
        let failed = upload("U2", "nas/photos/b.jpg", DownloadState::Done);
        assert!(!finished(&mut watched, &[failed], &folder), "another folder");
        assert!(watched.is_empty());
        finished(&mut watched, &[upload("U3", "nas/docs/c", DownloadState::Loading)], &folder);
        assert!(!finished(&mut watched, &[], &folder) && watched.is_empty(), "the layer forgot it");
    }

    #[test]
    fn those_that_did_not_begin_are_named() {
        let files = ["/a".to_owned(), "/b".to_owned()];
        let answer = json!({"items": [{"upload": "U1"}, {"error": "it is gone"}]});
        assert_eq!(begun(&files, answer), Ok(vec![("/b".into(), "it is gone".into())]));
        for odd in [json!({}), json!({"items": [{"upload": "U1"}]}), json!({"items": [{}, {"upload": "U1"}]})] {
            assert!(begun(&files, odd.clone()).is_err(), "{odd}");
        }
    }

    #[test]
    fn each_state_has_its_button() {
        let call = |state| action("a1", &upload("U1", "nas/docs/a.txt", state)).map(|(text, _)| text);
        assert_eq!(call(DownloadState::Loading), Some("files-cancel"));
        assert_eq!(call(DownloadState::Queued), Some("files-cancel"));
        assert_eq!(call(DownloadState::Failed), Some("files-retry"));
        assert_eq!(call(DownloadState::Done), Some("dbrowse-open-folder"));
        assert_eq!(call(DownloadState::Unknown), None);
        let Some((_, Action::Call(retry))) = action("a1", &upload("U1", "nas/docs/a.txt", DownloadState::Canceled))
        else {
            panic!()
        };
        let expected = json!({"method": "drive.upload", "params": {"id": "a1", "folder": ["nas", "docs"], "files": ["/home/a.txt"]}});
        assert_eq!(serde_json::to_value(*retry).unwrap(), expected);
        let i18n = I18n::new(Some("en"));
        let failed = DriveUpload {
            problem: "exists".into(),
            error: "409".into(),
            ..upload("U", "a/b/c", DownloadState::Failed)
        };
        let (line, info) = failure(&i18n, &failed);
        assert!(line.contains("already here") && info.ends_with("409"), "{line} {info}");
    }
}
