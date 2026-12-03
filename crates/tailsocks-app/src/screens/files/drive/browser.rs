//! The browser of the shared folders: a list or a grid, an order, a choice of
//! entries and what can be done with them in a share. All state comes from
//! the layer: after a change that worked, the folder is asked for again.

use eframe::egui::Ui;
use tailsocks_backend::Account;
use tailsocks_backend::protocol::{DriveDownload, DriveList};

use super::{Click, Place};
use crate::design::Tokens;
use crate::system::System;
use crate::ui::Cx;

mod bar;
mod nav;
mod ops;
mod preview;
mod select;
mod sort;
mod upload;
mod view;

#[derive(Clone, Copy, Debug, Default, PartialEq)]
pub(super) enum Look {
    #[default]
    List,
    Grid,
}

/// What is dragged onto a folder: full paths.
#[derive(Clone, Debug, PartialEq)]
struct Moving(Vec<Vec<String>>);

#[derive(Default)]
pub(super) struct Browser {
    /// The account and this device. With another login the same path is
    /// another folder, so nothing that was asked or begun stays.
    of: (String, String),
    look: Look,
    sort: sort::Sort,
    pub(super) select: select::Selection,
    ops: ops::Ops,
    preview: preview::Preview,
    pub(super) uploads: upload::Uploads,
}

/// What the page around it allows.
#[derive(Clone, Copy)]
pub(super) struct Can {
    /// The layer is there and no call of the account runs.
    pub now: bool,
    /// The layer can download several at once.
    pub many: bool,
}

impl Browser {
    /// Call it in each frame of the folders. Draws the open question and
    /// returns what it asks of the page.
    pub(super) fn tick(&mut self, ui: &Ui, cx: &Cx, t: &Tokens, account: &Account, place: &Place) -> Option<Click> {
        let of = (place.account.clone(), place.node.clone());
        if self.of != of {
            (self.ops, self.preview, self.uploads) = Default::default();
            self.of = of;
        }
        self.select.at(place);
        let done = self.ops.tick(ui, cx, t, account);
        if done.forget_choice {
            self.select.clear();
        }
        let clicked = self.preview.ui(ui, cx, t, account);
        if done.refresh { Some(Click::Again) } else { clicked }
    }

    /// Files that were dropped on the window go into this folder.
    pub(super) fn drop(&mut self, folder: Vec<String>, files: Vec<String>) {
        self.uploads.drop(folder, files);
    }

    /// The way here, with the folders above as buttons and places to drop on.
    pub(super) fn way(
        &mut self,
        ui: &mut Ui,
        cx: &Cx,
        t: &Tokens,
        account: &Account,
        path: &[String],
    ) -> Option<Click> {
        let connected = cx.view.link == tailsocks_backend::Link::Connected;
        let (click, dropped) = bar::way(ui, cx, t, path, connected);
        if let Some((folder, moving)) = dropped {
            self.move_into(ui, cx, account, &folder, &moving);
        }
        click
    }

    /// What did not work, until the user has seen it.
    pub(super) fn notices(&mut self, ui: &mut Ui, cx: &Cx, t: &Tokens) {
        self.ops.notices(ui, cx, t);
        self.uploads.notices(ui, cx, t);
    }

    /// The look, the order and, in a share, uploads and a new folder.
    pub(super) fn tools(
        &mut self,
        ui: &mut Ui,
        cx: &Cx,
        t: &Tokens,
        (system, account): (&System, &Account),
        place: &Place,
        can: bool,
    ) {
        let can = can && !self.ops.busy() && !self.uploads.busy();
        let in_share = place.path.len() >= 2;
        match bar::tools(ui, cx, t, (self.look, self.sort), in_share, can) {
            Some(bar::Tool::Look(look)) => self.look = look,
            Some(bar::Tool::Sort(sort)) => self.sort = sort,
            Some(bar::Tool::Upload(what)) => self.uploads.pick(ui, system, account, &place.path, what),
            Some(bar::Tool::NewFolder) => self.ops.new_folder(account, &place.path),
            None => {}
        }
    }

    /// One page of a folder, with what can be done with the chosen entries.
    #[allow(clippy::too_many_arguments)]
    pub(super) fn entries(
        &mut self,
        ui: &mut Ui,
        cx: &Cx,
        t: &Tokens,
        account: &Account,
        place: &Place,
        list: &DriveList,
        downloads: &[DriveDownload],
        can: Can,
    ) -> Option<Click> {
        let in_share = place.path.len() >= 2;
        let entries = sort::sorted(&list.entries, self.sort);
        let order: Vec<(&str, bool)> = entries.iter().map(|e| (e.name.as_str(), e.folder)).collect();
        let mut click = None;
        if in_share && !entries.is_empty() {
            let free = can.now && !self.ops.busy();
            match bar::chosen(ui, cx, t, &self.select, can.many, free) {
                Some(bar::Chosen::All) => self.select.all(&order),
                Some(bar::Chosen::Clear) => self.select.clear(),
                Some(bar::Chosen::Preview(name)) => self.preview.open(ui, cx, account, inside(&place.path, &name)),
                Some(bar::Chosen::Rename(name)) => self.ops.rename(account, inside(&place.path, &name)),
                Some(bar::Chosen::Delete) => self.ops.delete(account, self.select.every()),
                Some(bar::Chosen::Download) => {
                    let (files, folders) = (self.select.paths(false), self.select.paths(true));
                    click = Some(Click::DownloadChosen { files, folders });
                }
                None => {}
            }
        }
        let drawn = view::Drawn { place, list, downloads, entries: &entries, can: can.now, in_share };
        let did = match self.look {
            Look::List => view::list(ui, cx, t, &drawn, &self.select),
            Look::Grid => view::grid(ui, cx, t, &drawn, &self.select),
        };
        match did {
            Some(view::Did::Click(at, how)) => self.select.click(&order, at, how),
            Some(view::Did::Toggle(at)) => self.select.click(&order, at, select::How::Toggle),
            Some(view::Did::Open(path)) => click = Some(Click::Open(path)),
            Some(view::Did::Download(path)) => click = Some(Click::Download(path)),
            Some(view::Did::Preview(path)) => self.preview.open(ui, cx, account, path),
            Some(view::Did::Drop(folder, moving)) => self.move_into(ui, cx, account, &folder, &moving),
            Some(view::Did::Page(after)) => click = Some(Click::Page(after)),
            None => {}
        }
        if in_share && !entries.is_empty() && bar::select_all_pressed(ui) {
            self.select.all(&order);
        }
        click
    }

    fn move_into(&mut self, ui: &Ui, cx: &Cx, account: &Account, folder: &[String], moving: &Moving) {
        let (mut all, mut refused) = (Vec::new(), Vec::new());
        for from in &moving.0 {
            match nav::moved(from, folder) {
                Ok(Some(to)) => all.push((from.clone(), to)),
                Ok(None) => {}
                Err(why) => {
                    let name = from.last().cloned().unwrap_or_default();
                    refused.push((name, ops::Why { title: cx.t(why), reason: String::new() }));
                }
            }
        }
        self.ops.move_all(ui, cx, account, all, refused);
    }
}

fn inside(path: &[String], name: &str) -> Vec<String> {
    super::inside(path, name)
}

#[cfg(test)]
mod tests;
