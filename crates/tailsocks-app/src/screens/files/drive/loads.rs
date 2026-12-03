//! Where downloads are saved and how many run at once, which the layer
//! remembers for each account, and what became of the calls for downloads.
//!
//! If the folder is gone or cannot be written to, the layer begins nothing.
//! The call is kept with the reason until the user has chosen another folder
//! for it, or drops it. It is never sent again by itself.

use std::collections::HashMap;

use eframe::egui::Ui;
use tailsocks_backend::protocol::{Drive, DriveDownloadsBegun};
use tailsocks_backend::{Account, Call, Link};

use super::super::super::settings::edit::Actions;
use super::super::{short, texts};
use super::small;
use crate::design::parts::{self, Row};
use crate::design::{Icon, Tokens, Tone};
use crate::errors::Failure;
use crate::system::{Pick, Picked, System, Task};
use crate::ui::Cx;

/// Nothing has begun, because files cannot be saved in the folder.
const NO_FOLDER: &str = "drive_save";

/// The same as on Android.
const AT_ONCE: [u64; 4] = [1, 2, 3, 4];

/// A call for downloads, and this device when it was clicked. With another
/// login the same path is another file.
struct Sent {
    node: String,
    call: Call,
}

#[derive(Default)]
struct Load {
    sent: Option<Sent>,
    refused: Option<(Sent, Failure)>,
    /// The folder that the user has just chosen for `refused`.
    resume: Option<String>,
    /// The names and the reasons of those that are not in the queue.
    failed: Vec<(String, String)>,
}

#[derive(Default)]
pub(super) struct Loads {
    pub(super) settings: Actions,
    /// By the account's ID.
    all: HashMap<String, Load>,
    /// The account, and whether its refused call shall go on.
    picking: Option<(String, bool, Task<Picked>)>,
    /// For an older layer, which remembers none.
    folder: String,
}

fn node(account: &Account) -> &str {
    account.node.as_ref().map_or("", |node| node.id.as_str())
}

/// The layer knows the calls that are newer than single downloads.
pub(super) fn can_choose(drive: &Drive) -> bool {
    drive.at_once > 0
}

/// The names of what it downloads.
fn names(call: &Call) -> Vec<String> {
    let last = |path: &[String]| path.last().cloned().unwrap_or_default();
    match call {
        Call::DriveDownload { path, .. } => vec![last(path)],
        Call::DriveDownloadAll { items, .. } => items.iter().map(|item| last(&item.path)).collect(),
        _ => Vec::new(),
    }
}

fn folder_of(call: &mut Call) -> Option<&mut String> {
    match call {
        Call::DriveDownload { folder, .. } | Call::DriveDownloadAll { folder, .. } => Some(folder),
        _ => None,
    }
}

impl Loads {
    /// Where the next download of the account is saved. Empty is the folder
    /// of Taildrop.
    pub(super) fn folder(&self, account: &Account) -> String {
        match &account.drive {
            Some(drive) if can_choose(drive) => drive.folder.clone(),
            _ => self.folder.clone(),
        }
    }

    /// Call it with every call that is sent, so that its answer is understood.
    pub(super) fn sending(&mut self, cx: &Cx, account: &str, call: &Call) {
        if !matches!(call, Call::DriveDownload { .. } | Call::DriveDownloadAll { .. }) {
            return;
        }
        let of = cx.view.snapshot.accounts.iter().find(|a| a.id == account);
        let sent = Sent { node: of.map_or(String::new(), |a| node(a).to_owned()), call: call.clone() };
        self.all.entry(account.to_owned()).or_default().sent = Some(sent);
    }

    /// Takes the answers that have come. `calls` has those for the downloads.
    /// Returns an error about no account.
    pub(super) fn poll(&mut self, ui: &Ui, cx: &Cx, calls: &mut Actions) -> Option<Failure> {
        self.settings.update(cx);
        let accounts = &cx.view.snapshot.accounts;
        self.all.retain(|id, _| accounts.iter().any(|a| a.id == *id));
        for (id, load) in &mut self.all {
            let action = calls.of(id);
            if action.busy() {
                continue;
            }
            if let Some(sent) = load.sent.take() {
                if action.error.is(NO_FOLDER) {
                    load.refused = Some((sent, std::mem::take(&mut action.error)));
                } else if action.error.is_empty() && matches!(sent.call, Call::DriveDownloadAll { .. }) {
                    match begun(&sent.call, action.answer.take()) {
                        Ok(failed) => load.failed.extend(failed),
                        Err(why) => action.error = why,
                    }
                }
            }
            if load.resume.is_none() || self.settings.of(id).busy() {
                continue;
            }
            let Some(chosen) = load.resume.take() else { continue };
            let saved = std::mem::take(&mut self.settings.of(id).error);
            let Some((mut sent, why)) = load.refused.take() else { continue };
            let same = accounts.iter().any(|a| a.id == *id && node(a) == sent.node);
            if !saved.is_empty() || !same || cx.view.link != Link::Connected {
                load.refused = Some((sent, if saved.is_empty() { why } else { saved }));
                continue;
            }
            if let Some(folder) = folder_of(&mut sent.call) {
                *folder = chosen;
                action.send(ui, cx, sent.call.clone());
                load.sent = Some(sent);
            }
        }
        let picked = self.picking.as_ref().and_then(|(_, _, task)| task.take())?;
        let (id, resume, _) = self.picking.take().expect("it has just answered");
        let folder = match picked {
            Picked::Canceled => return None,
            Picked::NoDialog => return Some(cx.t("files-no-dialog").into()),
            Picked::Paths(folder) => texts(folder).next()?,
        };
        let account = accounts.iter().find(|a| a.id == id)?;
        if !account.drive.as_ref().is_some_and(can_choose) {
            self.folder = folder;
            return None;
        }
        if let Some(load) = self.all.get_mut(&id).filter(|load| resume && load.refused.is_some()) {
            load.resume = Some(folder.clone());
        }
        self.settings.of(&id).send(ui, cx, Call::DriveSettings { id: id.clone(), folder: Some(folder), at_once: 0 });
        ui.ctx().request_repaint(); // the answer may be there at once
        None
    }

    fn pick(&mut self, ui: &Ui, system: &System, account: &Account, resume: bool) {
        self.picking = Some((account.id.clone(), resume, (system.pick)(ui.ctx(), Pick::Folder)));
    }

    fn can_set(&mut self, cx: &Cx, account: &Account) -> bool {
        cx.view.link == Link::Connected && self.picking.is_none() && !self.settings.of(&account.id).busy()
    }

    /// Where the next download is saved, and what else is about it.
    pub(super) fn destination(
        &mut self,
        ui: &mut Ui,
        cx: &Cx,
        t: &Tokens,
        (system, account): (&System, &Account),
        more: impl FnOnce(&mut parts::Group),
    ) {
        let taildrop = account.taildrop.as_ref().map_or("", |taildrop| taildrop.folder.as_str());
        let folder = self.folder(account);
        let path = if folder.is_empty() { taildrop } else { folder.as_str() };
        let path = if path.is_empty() { cx.t("files-folder-unknown") } else { path.to_owned() };
        let can = self.can_set(cx, account);
        let remembers = account.drive.as_ref().is_some_and(can_choose);
        let (mut change, mut own) = (false, false);
        parts::setting_group(ui, t, cx.i18n, "", |group| {
            let info = ["drive-save-info", if remembers { "xfer-folder-kept" } else { "xfer-folder-old" }];
            let (title, info) = (cx.t("drive-save-to"), info.map(|id| cx.t(id)).join("\n"));
            let row = Row::new(&title).icon(Icon::File).line(&path).info(&info);
            change = group.button_if(can, row, &cx.t("files-folder-change")).clicked();
            if !folder.is_empty() {
                let title = cx.t("drive-taildrop-folder");
                let row = Row::new(&title).icon(Icon::Undo).line(taildrop);
                own = group.button_if(can, row, &cx.t("drive-use")).clicked();
            }
            more(group);
        });
        if change {
            self.pick(ui, system, account, false);
        } else if own && remembers {
            let call = Call::DriveSettings { id: account.id.clone(), folder: Some(String::new()), at_once: 0 };
            self.settings.of(&account.id).send(ui, cx, call);
        } else if own {
            self.folder.clear();
        }
    }

    /// How many run at once. An older layer has no such choice.
    pub(super) fn at_once(&mut self, ui: &mut Ui, cx: &Cx, t: &Tokens, account: &Account) {
        let Some(drive) = account.drive.as_ref().filter(|drive| can_choose(drive)) else { return };
        let offline = cx.t("settings-offline");
        let blocked = (cx.view.link != Link::Connected).then_some(offline.as_str());
        let can = self.can_set(cx, account);
        let mut chosen = None;
        ui.add_enabled_ui(can || blocked.is_some(), |ui| {
            parts::setting_group(ui, t, cx.i18n, "", |group| {
                let (title, info) = (cx.t("xfer-at-once"), cx.t("xfer-at-once-info"));
                let all = AT_ONCE.map(|n| (n, n.to_string()));
                let row = Row::new(&title).icon(Icon::File).info(&info).blocked(blocked);
                chosen = group.choice(row, &drive.at_once, &all);
            });
        });
        if let Some(n) = chosen.and_then(|n| u32::try_from(n).ok()) {
            let call = Call::DriveSettings { id: account.id.clone(), folder: None, at_once: n };
            self.settings.of(&account.id).send(ui, cx, call);
        }
        parts::gap(ui);
    }

    /// What could not begin, until the user closes it.
    pub(super) fn problems(&mut self, ui: &mut Ui, cx: &Cx, t: &Tokens, (system, account): (&System, &Account)) {
        let can = self.can_set(cx, account) && cx.view.link == Link::Connected;
        let Some(load) = self.all.get_mut(&account.id) else { return };
        if load.refused.as_ref().is_some_and(|(sent, _)| sent.node != node(account)) {
            load.refused = None; // the same path may be another file there
        }
        let (mut choose, mut drop, mut seen) = (false, false, false);
        if let Some((sent, why)) = &mut load.refused {
            let can = can && load.resume.is_none();
            parts::notice(ui, t, Tone::Warn, &cx.t("xfer-folder-refused"), |ui| {
                small(ui, t, folder_of(&mut sent.call).map_or("", |folder| folder.as_str()));
                short(ui, t, cx.i18n, (&cx.t("drive-save-to"), Tone::Bad), &why.reason(cx.i18n), "");
                ui.horizontal_wrapped(|ui| {
                    let text = cx.t("xfer-folder-choose");
                    choose = ui.add_enabled(can, parts::button(t, &text, true)).clicked();
                    drop = ui.add(parts::button(t, &cx.t("files-cancel"), false)).clicked();
                });
            });
            parts::gap(ui);
        }
        if !load.failed.is_empty() {
            let title = cx.i18n.tf("xfer-not-begun", &[("count", load.failed.len().into())]);
            parts::notice(ui, t, Tone::Bad, &title, |ui| {
                for (n, (name, why)) in load.failed.iter().enumerate() {
                    ui.push_id(n, |ui| {
                        small(ui, t, name);
                        short(ui, t, cx.i18n, (name, Tone::Bad), why, "");
                    });
                }
                seen = ui.add(parts::button(t, &cx.t("app-dismiss"), false)).clicked();
            });
            parts::gap(ui);
        }
        if drop {
            (load.refused, load.resume) = (None, None);
        }
        if seen {
            load.failed.clear();
        }
        if choose {
            self.pick(ui, system, account, true);
        }
    }
}

/// Those that are not in the queue, with their reasons. An answer that is not
/// about each one says nothing about any.
fn begun(call: &Call, answer: Option<serde_json::Value>) -> Result<Vec<(String, String)>, Failure> {
    let read = serde_json::from_value::<DriveDownloadsBegun>(answer.unwrap_or_default());
    let begun = read.map_err(|e| Failure::from(e.to_string()))?.items;
    let names = names(call);
    if begun.len() != names.len() || begun.iter().any(|one| one.download.is_empty() == one.error.is_empty()) {
        return Err(format!("the layer's answer is about {} of {} files", begun.len(), names.len()).into());
    }
    let failed = names.into_iter().zip(begun).filter(|(_, one)| !one.error.is_empty());
    Ok(failed.map(|(name, one)| (name, one.error)).collect())
}
