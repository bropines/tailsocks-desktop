//! What is or was downloaded from other devices.

use std::path::Path;

use eframe::egui::Ui;
use tailsocks_backend::protocol::{DownloadState, DriveDownload};
use tailsocks_backend::{Account, Call, Link};

use super::super::super::page;
use super::super::{fraction, more, name, progress_text, short, size};
use super::{Screen, problem, small, whole};
use crate::design::{Icon, Tokens, Tone, parts};
use crate::i18n::I18n;
use crate::system::Show;
use crate::ui::Cx;

/// More than these are only counted.
const SHOWN: usize = super::super::SHOWN_FILES;

enum Action {
    Call(Call),
    Show(String),
    /// With the system's program for it.
    Open(String),
    /// A whole folder is counted and asked about again.
    Count(Vec<String>, String),
}

/// The state in words.
pub(super) fn state(state: DownloadState) -> &'static str {
    match state {
        DownloadState::Queued => "drive-queued",
        DownloadState::Loading => "drive-loading",
        DownloadState::Done => "drive-done",
        DownloadState::Failed => "drive-failed",
        DownloadState::Canceled => "drive-canceled",
        DownloadState::Unknown => "files-unknown",
    }
}

/// A file that is saved may be opened from here, unless it could start a
/// program. A folder is only shown.
fn opens(download: &DriveDownload) -> bool {
    download.state == DownloadState::Done
        && download.tree.is_none()
        && !download.saved.is_empty()
        && crate::system::can_open(&download.saved)
}

fn is_over(download: &DriveDownload) -> bool {
    !matches!(download.state, DownloadState::Queued | DownloadState::Loading)
}

/// What the only button does, and its text.
fn action(id: &str, download: &DriveDownload) -> Option<(&'static str, Action)> {
    let id = id.to_owned();
    match download.state {
        DownloadState::Queued | DownloadState::Loading => {
            Some(("files-cancel", Action::Call(Call::DriveCancel { id, download: download.id.clone() })))
        }
        DownloadState::Failed | DownloadState::Canceled => {
            let (path, folder) = (download.path.clone(), download.folder.clone());
            let action = match download.tree {
                Some(_) => Action::Count(path, folder),
                None => Action::Call(Call::DriveDownload { id, path, folder, tree: None }),
            };
            Some(("files-retry", action))
        }
        DownloadState::Done => Some(("files-show", Action::Show(download.saved.clone()))),
        DownloadState::Unknown => None,
    }
}

/// Why it has failed: in the user's language if that is known, and then the
/// layer's words.
fn failure(i18n: &I18n, download: &DriveDownload) -> (String, String) {
    if download.problem.is_empty() {
        return (download.error.clone(), String::new());
    }
    let (title, help) = problem(i18n, &download.problem);
    (title, [help.as_str(), download.error.as_str()].join("\n").trim().to_owned())
}

impl Screen {
    pub(super) fn downloads(
        &mut self,
        ui: &mut Ui,
        cx: &Cx,
        t: &Tokens,
        account: &Account,
        downloads: &[DriveDownload],
    ) {
        if downloads.is_empty() {
            parts::empty_state(ui, t, Icon::File, &cx.t("drive-no-downloads"), "", None);
            return;
        }
        let can = cx.view.link == Link::Connected && !self.calls.of(&account.id).busy();
        let mut clicked = None;
        parts::card(ui, t, |ui| {
            // What goes on is first, in its order. Then the newest.
            let order = downloads.iter().filter(|d| !is_over(d)).chain(downloads.iter().rev().filter(|d| is_over(d)));
            for (n, download) in order.take(SHOWN).enumerate() {
                if n > 0 {
                    ui.separator();
                }
                let action = action(&account.id, download);
                let (mut pressed, mut open) = (false, false);
                let button = |ui: &mut Ui| {
                    if let Some((text, action)) = &action {
                        let can = can || matches!(action, Action::Show(_));
                        pressed = ui.add_enabled(can, parts::button(t, &cx.t(text), false)).clicked();
                    }
                    if opens(download) {
                        open = ui.add(parts::button(t, &cx.t("dbrowse-open-file"), true)).clicked();
                    }
                };
                ui.push_id(&download.id, |ui| page::row(ui, button, |ui| one(ui, cx, t, download)));
                if pressed {
                    clicked = action.map(|(_, action)| action);
                } else if open {
                    clicked = Some(Action::Open(download.saved.clone()));
                }
            }
            more(ui, cx, t, downloads.len());
        });
        match clicked {
            Some(Action::Call(call)) => self.call(ui, cx, &account.id, call),
            Some(Action::Show(path)) => self.show(ui, cx, &path),
            Some(Action::Open(path)) => self.show_with(ui, cx, Show::Open, &path),
            Some(Action::Count(path, folder)) => self.count(ui, cx, account, path, folder),
            None => {}
        }
    }
}

fn one(ui: &mut Ui, cx: &Cx, t: &Tokens, download: &DriveDownload) {
    let Some((file, folders)) = download.path.split_last() else { return };
    name(ui, t, file);
    small(ui, t, &folders.join(" / "));
    let connected = cx.view.link == Link::Connected;
    let tone = match download.state {
        _ if !connected => Tone::Unknown,
        DownloadState::Queued => Tone::Idle,
        DownloadState::Loading => Tone::Busy,
        DownloadState::Done => Tone::Good,
        DownloadState::Failed => Tone::Bad,
        DownloadState::Canceled => Tone::Plain,
        DownloadState::Unknown => Tone::Unknown,
    };
    let mut text = cx.t(state(download.state));
    if download.size >= 0 {
        text = format!("{text} · {}", size(cx.i18n, download.size));
    }
    if !connected {
        text = format!("{} {text}", cx.t("files-last-known"));
    }
    parts::status(ui, t, tone, &text);
    if download.state == DownloadState::Loading {
        page::progress(ui, t, fraction(download.loaded, download.size), file);
        parts::hint(ui, t, &progress_text(cx.i18n, download.loaded, download.size, download.speed));
    }
    if let Some(tree) = &download.tree
        && download.state != DownloadState::Queued
    {
        let lines = whole::progress(cx.i18n, tree, download.loaded, is_over(download));
        whole::show(ui, cx, t, file, &lines, &download.saved);
    }
    let saved = Path::new(&download.saved).file_name().map(|name| name.to_string_lossy().into_owned());
    if let Some(saved) = saved.filter(|saved| download.tree.is_none() && saved != file) {
        small(ui, t, &cx.i18n.tf("files-saved-as", &[("name", saved.into())]));
    }
    if !download.error.is_empty() {
        let (line, info) = failure(cx.i18n, download);
        short(ui, t, cx.i18n, (file, Tone::Bad), &line, &info);
    }
    if !download.note.is_empty() {
        short(ui, t, cx.i18n, (file, Tone::Info), &download.note, "");
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn a_reason_is_said_in_the_users_language_and_in_its_own_words() {
        let i18n = I18n::new(Some("en"));
        let failed = |problem: &str| DriveDownload {
            problem: problem.into(),
            error: "its words".into(),
            ..DriveDownload::default()
        };
        assert_eq!(failure(&i18n, &failed("")), ("its words".into(), String::new()));
        let (line, info) = failure(&i18n, &failed("offline"));
        assert!(line.contains("offline") && info.ends_with("its words"), "{line} {info}");
        let (line, info) = failure(&i18n, &failed("something new"));
        assert_eq!((line, info.as_str()), (i18n.t("drive-problem-other"), "its words"));
    }
}
