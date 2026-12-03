//! Received files, storage browsing, "send me this file", and shared folders
//! on a paired Android device. Listings are asked only after a click; file
//! changes on the device ask the user first and are sent once.

use std::path::Path;

use eframe::egui::Ui;
use tailsocks_backend::protocol::{RemoteFile, RemoteRefusal, RemoteStatus, RemoteStorage};
use tailsocks_backend::{Account, Call, Link};

use super::changes::Changes;
use super::question::Change;
use super::{parse, problem, why};
use crate::design::parts::{self, Row};
use crate::design::{Icon, Tokens, Tone};
use crate::errors::Failure;
use crate::i18n::I18n;
use crate::screens::device;
use crate::system::{Pick, Picked, Show, System, Task};
use crate::ui::{Cx, Job};

#[derive(Clone, Debug, PartialEq)]
enum ListAsked {
    Files,
    Storage { path: String, offset: u32 },
}

struct StorageView {
    listing: RemoteStorage,
    next_offset: u32,
}

#[derive(Default)]
pub struct Files {
    pub system: System,
    picking: Option<Task<Picked>>,
    showing: Option<Task<Result<(), String>>>,
    folder_job: Option<Job>,
    folder_error: Failure,
    list_job: Option<(ListAsked, Job)>,
    waiting_files: Option<Vec<RemoteFile>>,
    storage: Option<StorageView>,
    error: String,
}

impl Files {
    pub fn is_free(&self) -> bool {
        self.list_job.is_none() && self.folder_job.is_none()
    }

    pub fn clear(&mut self) {
        self.waiting_files = None;
        self.storage = None;
        self.error.clear();
    }

    fn op(status: &RemoteStatus, name: &str, i18n: &I18n) -> (bool, bool, Option<String>) {
        let Some(found) = status.ops.iter().find(|o| o.op == name) else {
            return (false, false, None);
        };
        if found.denied.is_empty() {
            return (true, true, None);
        }
        let reason = why(i18n, &RemoteRefusal { code: found.denied.clone(), ..RemoteRefusal::default() });
        (true, false, Some(reason))
    }

    fn poll(&mut self, ui: &Ui, cx: &Cx, account_id: &str) {
        if let Some(result) = self.showing.as_ref().and_then(Task::take) {
            self.showing = None;
            if let Err(reason) = result {
                self.error = reason;
            }
        }
        if let Some(result) = self.folder_job.as_ref().and_then(Job::take) {
            self.folder_job = None;
            if let Err(err) = parse::<serde_json::Value>(result) {
                self.folder_error = err;
            }
        }
        if let Some(picked) = self.picking.as_ref().and_then(Task::take) {
            self.picking = None;
            match picked {
                Picked::Canceled => {}
                Picked::NoDialog => self.error = cx.t("files-no-dialog"),
                Picked::Paths(paths) => {
                    if let Some(folder) = paths.into_iter().find_map(|p| p.to_str().map(str::to_owned)) {
                        self.folder_error = Failure::default();
                        self.folder_job = Some(cx.call(ui, Call::TaildropFolder { id: account_id.to_owned(), folder }));
                    }
                }
            }
        }
        let Some((asked, result)) = self.list_job.as_ref().and_then(|(a, j)| Some((a.clone(), j.take()?))) else {
            return;
        };
        self.list_job = None;
        let failed = |e: Failure| e.reason(cx.i18n);
        match asked {
            ListAsked::Files => match parse::<tailsocks_backend::protocol::RemoteFiles>(result) {
                Ok(got) if got.refused.is_none() => self.waiting_files = Some(got.files),
                Ok(got) => self.error = why(cx.i18n, got.refused.as_ref().unwrap()),
                Err(e) => self.error = failed(e),
            },
            ListAsked::Storage { offset, .. } => match parse::<RemoteStorage>(result) {
                Ok(got) if got.refused.is_none() => {
                    let next_offset = got.next_offset;
                    if offset > 0
                        && let Some(prev) = self.storage.as_mut().filter(|s| s.listing.path == got.path)
                    {
                        prev.listing.entries.extend(got.entries);
                        prev.listing.truncated = got.truncated;
                        prev.listing.limited |= got.limited;
                        prev.next_offset = next_offset;
                    } else {
                        self.storage = Some(StorageView { listing: got, next_offset });
                    }
                }
                Ok(got) => self.error = why(cx.i18n, got.refused.as_ref().unwrap()),
                Err(e) => self.error = failed(e),
            },
        }
    }

    #[allow(clippy::too_many_arguments)]
    pub fn ui(
        &mut self,
        ui: &mut Ui,
        t: &Tokens,
        cx: &Cx,
        (account, node): (&Account, &str),
        status: &RemoteStatus,
        changes: &mut Changes,
        (free, blocked): (bool, Option<&str>),
    ) {
        self.poll(ui, cx, &account.id);
        let free = free && self.is_free();
        if !self.error.is_empty() {
            problem(ui, t, cx.i18n, "remote-files-error", &self.error);
        }
        if !self.folder_error.is_empty() {
            let reason = self.folder_error.reason(cx.i18n);
            problem(ui, t, cx.i18n, "remote-folder-error", &reason);
        }
        let mut ask: Option<ListAsked> = None;
        self.receive_ui(ui, t, cx, status, changes, (free, blocked), &mut ask);
        self.storage_ui(ui, t, cx, account, status, changes, (free, blocked), &mut ask);
        self.shares_ui(ui, t, cx, status, changes, (free, blocked), &mut ask);
        if let Some(asked) = ask {
            let (id, node) = (account.id.clone(), node.to_owned());
            let call = match &asked {
                ListAsked::Files => Call::RemoteFiles { id, node },
                ListAsked::Storage { path, offset } => {
                    Call::RemoteStorage { id, node, path: path.clone(), offset: *offset }
                }
            };
            self.error.clear();
            self.list_job = Some((asked, cx.call(ui, call)));
        }
        if self.list_job.is_some() {
            parts::waiting(ui, &cx.t("remote-probing"));
        }
    }

    #[allow(clippy::too_many_arguments)]
    fn receive_ui(
        &mut self,
        ui: &mut Ui,
        t: &Tokens,
        cx: &Cx,
        status: &RemoteStatus,
        changes: &mut Changes,
        (free, blocked): (bool, Option<&str>),
        ask: &mut Option<ListAsked>,
    ) {
        let (has_files, files_ok, files_denied) = Self::op(status, "files", cx.i18n);
        let (_, delete_ok, _) = Self::op(status, "files.delete", cx.i18n);
        let (_, action_ok, action_denied) = Self::op(status, "action", cx.i18n);
        if status.receive.is_none() && status.saved.is_empty() && !has_files {
            return;
        }
        parts::setting_group(ui, t, cx.i18n, &cx.t("remote-receive-group"), |group| {
            if let Some(r) = &status.receive {
                let (tone, state_text) = match r.state.as_str() {
                    "ready" => (Tone::Good, cx.t("remote-receive-ready")),
                    "inbox" => (Tone::Info, cx.t("remote-receive-inbox")),
                    "needs_access" => (Tone::Warn, cx.t("remote-receive-needs-access")),
                    "unavailable" => (Tone::Warn, cx.t("remote-receive-unavailable")),
                    _ => (Tone::Unknown, cx.t("remote-unknown")),
                };
                let mut parts_text = vec![state_text];
                if !r.folder.is_empty() {
                    parts_text.push(r.folder.clone());
                }
                if r.free >= 0 {
                    parts_text
                        .push(cx.i18n.tf("remote-receive-free", &[("size", device::size(cx.i18n, r.free).into())]));
                }
                let (title, text, info) =
                    (cx.t("remote-receive-folder"), parts_text.join(" · "), cx.t("remote-receive-info"));
                let row = Row::new(&title).state(tone, &text).info(&info);
                if r.reset && action_ok {
                    if group.button_if(free, row.blocked(blocked), &cx.t("remote-receive-reset")).clicked() {
                        changes.ask_change(Change {
                            what: "receive_folder_default",
                            from: r.folder.clone(),
                            ..Change::default()
                        });
                    }
                } else {
                    group.fact(row);
                }
            }
            if has_files || status.receive.is_some() {
                let waiting_text = if let Some(files) = &self.waiting_files {
                    cx.i18n.tf("remote-waiting-count", &[("count", files.len().into())])
                } else if let Some(r) = &status.receive {
                    cx.i18n.tf("remote-waiting-count", &[("count", r.waiting.into())])
                } else {
                    cx.t("remote-unknown")
                };
                let (title, info) = (cx.t("remote-waiting"), cx.t("remote-waiting-info"));
                let row = Row::new(&title)
                    .state(Tone::Plain, &waiting_text)
                    .info(&info)
                    .blocked(files_denied.as_deref().or(blocked));
                if files_ok {
                    if group.button_if(free, row, &cx.t("remote-waiting-list")).clicked() {
                        *ask = Some(ListAsked::Files);
                    }
                } else {
                    group.fact(row);
                }
            }
            let waiting_count = self
                .waiting_files
                .as_ref()
                .map_or_else(|| status.receive.as_ref().map_or(0, |r| r.waiting as usize), Vec::len);
            if status.caps.iter().any(|c| c == "save")
                && waiting_count > 0
                && status.receive.as_ref().is_some_and(|r| r.state == "ready")
            {
                let dest = status.receive.as_ref().map(|r| r.folder.clone()).unwrap_or_default();
                let (title, info) = (cx.t("remote-save-received"), cx.t("remote-save-received-info"));
                let row = Row::new(&title).info(&info).blocked(action_denied.as_deref().or(blocked));
                if action_ok {
                    if group.button_if(free, row, &cx.t("remote-save-received-now")).clicked() {
                        changes.ask_change(Change { what: "save_received", value: dest, ..Change::default() });
                    }
                } else {
                    group.fact(row);
                }
            }
            if let Some(files) = &self.waiting_files {
                if files.is_empty() {
                    let none = cx.t("remote-waiting-none");
                    group.fact(Row::new(&none));
                } else {
                    for f in files {
                        let size_text = device::size(cx.i18n, f.size);
                        let row = Row::new(&f.name).state(Tone::Plain, &size_text).blocked(blocked);
                        if delete_ok {
                            if group.button_if(free, row, &cx.t("remote-file-delete")).clicked() {
                                changes.ask_change(Change {
                                    what: "file_delete",
                                    key: f.name.clone(),
                                    ..Change::default()
                                });
                            }
                        } else {
                            group.fact(row);
                        }
                    }
                }
            }
            for f in &status.saved {
                let sz = device::size(cx.i18n, f.size);
                let line = if f.folder.is_empty() { sz } else { format!("{sz} · {}", f.folder) };
                group.fact(Row::new(&f.name).state(Tone::Good, &line));
            }
        });
    }

    #[allow(clippy::too_many_arguments)]
    fn storage_ui(
        &mut self,
        ui: &mut Ui,
        t: &Tokens,
        cx: &Cx,
        account: &Account,
        status: &RemoteStatus,
        changes: &mut Changes,
        (free, blocked): (bool, Option<&str>),
        ask: &mut Option<ListAsked>,
    ) {
        let (has_list, list_ok, list_denied) = Self::op(status, "storage.list", cx.i18n);
        let (_, send_ok, send_denied) = Self::op(status, "storage.send", cx.i18n);
        let (_, add_ok, _) = Self::op(status, "shares.add", cx.i18n);
        if !has_list && status.fetch.is_none() {
            return;
        }
        let dest_folder = account.taildrop.as_ref().map(|td| td.folder.clone()).unwrap_or_default();
        let can_folder = cx.view.link == Link::Connected && free;
        let (mut open_folder, mut pick_folder, mut default_folder) = (false, false, false);
        parts::setting_group(ui, t, cx.i18n, &cx.t("remote-storage-group"), |group| {
            if let Some(td) = &account.taildrop {
                let shown_folder = if td.folder.is_empty() { cx.t("files-folder-unknown") } else { td.folder.clone() };
                let (folder_title, folder_info) = (cx.t("remote-computer-folder"), cx.t("remote-computer-folder-info"));
                let row = Row::new(&folder_title).state(Tone::Plain, &shown_folder).info(&folder_info);
                if !td.folder.is_empty() {
                    open_folder = group.button_if(true, row, &cx.t("files-folder-open")).clicked();
                } else {
                    group.fact(row);
                }
                let other_title = cx.t("files-folder-other");
                let change_row = Row::new(&other_title).icon(Icon::Edit);
                pick_folder = group
                    .button_if(can_folder && self.picking.is_none(), change_row, &cx.t("files-folder-change"))
                    .clicked();
                if !td.own_folder {
                    let def_title = cx.t("files-folder-default");
                    let def_row = Row::new(&def_title).icon(Icon::Undo);
                    default_folder = group.button_if(can_folder, def_row, &cx.t("files-folder-own")).clicked();
                }
                if !td.problem.is_empty() {
                    let prob_title = cx.t("files-problem");
                    group.fact(Row::new(&prob_title).state(Tone::Bad, &td.problem));
                }
                if let Some(inc) = td.incoming.first() {
                    let prog =
                        format!("{} / {}", device::size(cx.i18n, inc.received), device::size(cx.i18n, inc.size),);
                    group.fact(Row::new(&inc.name).state(Tone::Info, &prog));
                }
                if let Some(bad) = td.received.iter().find(|r| !r.error.is_empty()) {
                    group.fact(Row::new(&bad.name).state(Tone::Bad, &bad.error));
                }
            }
            if let Some(f) = &status.fetch {
                let (tone, state_text) = match f.state.as_str() {
                    "sending" => (Tone::Info, cx.t("remote-fetch-sending")),
                    "sent" => (Tone::Good, cx.t("remote-fetch-sent")),
                    "failed" => {
                        let base = cx.t("remote-fetch-failed");
                        let text = if f.error.is_empty() { base } else { format!("{base} · {}", f.error) };
                        (Tone::Bad, text)
                    }
                    _ => (Tone::Unknown, cx.t("remote-unknown")),
                };
                let text = format!("{} · {state_text}", device::size(cx.i18n, f.size));
                group.fact(Row::new(&f.name).state(tone, &text));
            }
            let (browse_title, browse_info) = (cx.t("remote-storage-browse"), cx.t("remote-storage-info"));
            let browse_row = Row::new(&browse_title).info(&browse_info).blocked(list_denied.as_deref().or(blocked));
            if list_ok {
                if group.button_if(free, browse_row, &cx.t("remote-storage-roots")).clicked() {
                    *ask = Some(ListAsked::Storage { path: String::new(), offset: 0 });
                }
            } else {
                group.fact(browse_row);
            }
            let Some(view) = &self.storage else { return };
            let st = &view.listing;
            if st.limited {
                let (lim_title, lim_text) = (cx.t("remote-storage-limited"), cx.t("remote-storage-limited-text"));
                group.fact(Row::new(&lim_title).state(Tone::Warn, &lim_text));
            }
            if st.path.is_empty() {
                for root in &st.roots {
                    let title = if root.kind == "primary" {
                        cx.t("remote-storage-primary")
                    } else if !root.name.is_empty() {
                        root.name.clone()
                    } else {
                        root.path.clone()
                    };
                    let info_line = if root.total > 0 {
                        cx.i18n.tf(
                            "remote-storage-space",
                            &[
                                ("free", device::size(cx.i18n, root.free).into()),
                                ("total", device::size(cx.i18n, root.total).into()),
                            ],
                        )
                    } else {
                        root.path.clone()
                    };
                    let row = Row::new(&title).state(Tone::Plain, &info_line).blocked(blocked);
                    if group.button_if(free && list_ok, row, &cx.t("remote-storage-open")).clicked() {
                        *ask = Some(ListAsked::Storage { path: root.path.clone(), offset: 0 });
                    }
                }
                return;
            }
            let folder_row = Row::new(&st.path).blocked(blocked);
            if group.button_if(free && list_ok, folder_row, &cx.t("remote-storage-up")).clicked() {
                *ask = Some(ListAsked::Storage { path: st.parent.clone(), offset: 0 });
            }
            if add_ok {
                let share_title = cx.t("remote-share-this");
                let share_row = Row::new(&share_title).blocked(blocked);
                if group.button_if(free, share_row, &cx.t("remote-share-now")).clicked() {
                    changes.ask_change(Change {
                        what: "share_add",
                        key: default_share_name(&st.path),
                        value: st.path.clone(),
                        ..Change::default()
                    });
                }
            }
            for entry in &st.entries {
                let full = join_remote_path(&st.path, &entry.name);
                if entry.dir {
                    let row = Row::new(&entry.name).blocked(blocked);
                    if group.button_if(free && list_ok, row, &cx.t("remote-storage-open")).clicked() {
                        *ask = Some(ListAsked::Storage { path: full, offset: 0 });
                    }
                } else {
                    let sz = device::size(cx.i18n, entry.size);
                    let row = Row::new(&entry.name).state(Tone::Plain, &sz).blocked(send_denied.as_deref().or(blocked));
                    if send_ok {
                        if group.button_if(free, row, &cx.t("remote-storage-fetch")).clicked() {
                            changes.ask_change(Change {
                                what: "storage_send",
                                key: full,
                                value: dest_folder.clone(),
                                from: sz,
                                to: entry.name.clone(),
                                ..Change::default()
                            });
                        }
                    } else {
                        group.fact(row);
                    }
                }
            }
            if st.truncated {
                let more_title = cx.t("remote-storage-more-row");
                let more_row = Row::new(&more_title).blocked(blocked);
                if group.button_if(free && list_ok, more_row, &cx.t("remote-storage-more")).clicked() {
                    *ask = Some(ListAsked::Storage { path: st.path.clone(), offset: view.next_offset });
                }
            }
        });
        if open_folder {
            let path = Path::new(&dest_folder);
            if path.exists() {
                self.showing = Some((self.system.show)(ui.ctx(), Show::Open, path));
            } else {
                self.error = cx.i18n.tf("files-no-folder-yet", &[("path", dest_folder.as_str().into())]);
            }
        } else if pick_folder {
            self.error.clear();
            self.picking = Some((self.system.pick)(ui.ctx(), Pick::Folder));
        } else if default_folder {
            self.folder_error = Failure::default();
            self.folder_job = Some(cx.call(ui, Call::TaildropFolder { id: account.id.clone(), folder: String::new() }));
        }
    }

    #[allow(clippy::too_many_arguments)]
    fn shares_ui(
        &mut self,
        ui: &mut Ui,
        t: &Tokens,
        cx: &Cx,
        status: &RemoteStatus,
        changes: &mut Changes,
        (free, blocked): (bool, Option<&str>),
        ask: &mut Option<ListAsked>,
    ) {
        let (has_folders, folders_ok, folders_denied) = Self::op(status, "folders", cx.i18n);
        let (_, remove_ok, remove_denied) = Self::op(status, "shares.remove", cx.i18n);
        let (has_add, add_ok, add_denied) = Self::op(status, "shares.add", cx.i18n);
        let (_, list_ok, _) = Self::op(status, "storage.list", cx.i18n);
        if status.folder_count == 0 && !has_folders && !has_add {
            return;
        }
        parts::setting_group(ui, t, cx.i18n, &cx.t("remote-shares-group"), |group| {
            if !folders_ok {
                let (title, count) = (cx.t("remote-shares-count"), status.folder_count.to_string());
                group.fact(Row::new(&title).state(Tone::Plain, &count));
                if let Some(why) = folders_denied.as_deref() {
                    let details = cx.t("remote-shares-details");
                    group.fact(Row::new(&details).blocked(Some(why)));
                }
                return;
            }
            if status.folders.is_empty() {
                let none = cx.t("remote-shares-none");
                group.fact(Row::new(&none));
            }
            for f in &status.folders {
                let row = Row::new(&f.name).state(Tone::Plain, &f.path).blocked(remove_denied.as_deref().or(blocked));
                if remove_ok {
                    if group.button_if(free, row, &cx.t("remote-share-remove")).clicked() {
                        changes.ask_change(Change {
                            what: "share_remove",
                            key: f.name.clone(),
                            from: f.path.clone(),
                            ..Change::default()
                        });
                    }
                } else {
                    group.fact(row);
                }
            }
            if has_add {
                let (add_title, add_info) = (cx.t("remote-share-add"), cx.t("remote-share-add-info"));
                let row = Row::new(&add_title).info(&add_info).blocked(add_denied.as_deref().or(blocked));
                if add_ok && list_ok {
                    if group.button_if(free, row, &cx.t("remote-storage-roots")).clicked() {
                        *ask = Some(ListAsked::Storage { path: String::new(), offset: 0 });
                    }
                } else {
                    group.fact(row);
                }
            }
        });
    }
}

fn join_remote_path(dir: &str, name: &str) -> String {
    if dir == "/" { format!("/{name}") } else { format!("{dir}/{name}") }
}

fn default_share_name(path: &str) -> String {
    let base = path.rsplit('/').find(|s| !s.is_empty()).unwrap_or("folder");
    let clean: String =
        base.chars().map(|c| if c.is_ascii_alphanumeric() || c == '_' { c } else { '_' }).take(40).collect();
    let trimmed = clean.trim_matches('_');
    if trimmed.is_empty() { "folder".into() } else { trimmed.to_owned() }
}
