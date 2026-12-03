//! The files that were received, and their folder.

use eframe::egui::Ui;
use tailsocks_backend::protocol::{IncomingFile, ReceivedFile, Taildrop};
use tailsocks_backend::{Account, Call, Link};

use super::{SHOWN_FILES, Screen, ago, fraction, more, name, now, other_name, progress_text, short, size};
use crate::design::parts::{self, Row};
use crate::design::{Icon, Tokens, Tone};
use crate::screens::page;
use crate::share::Item;
use crate::system::{self, Show};
use crate::ui::Cx;

impl Screen {
    pub(super) fn received(&mut self, ui: &mut Ui, cx: &Cx, t: &Tokens, account: &Account, taildrop: &Taildrop) {
        self.folder(ui, cx, t, account, taildrop);
        parts::gap(ui);
        if taildrop.received.is_empty() && taildrop.incoming.is_empty() {
            parts::empty_state(ui, t, Icon::File, &cx.t("files-none"), "", None);
            return;
        }
        parts::card(ui, t, |ui| self.list(ui, cx, t, taildrop));
    }

    /// Where the files go, and what can be done about it.
    fn folder(&mut self, ui: &mut Ui, cx: &Cx, t: &Tokens, account: &Account, taildrop: &Taildrop) {
        let can_change = cx.view.link == Link::Connected && !self.calls.of(&account.id).busy();
        let can_pick = can_change && self.picking.is_none();
        let known = !taildrop.folder.is_empty();
        let path = if known { taildrop.folder.clone() } else { cx.t("files-folder-unknown") };
        let (mut open, mut change, mut own) = (false, false, false);
        parts::setting_group(ui, t, cx.i18n, "", |group| {
            let (folder, other) = (cx.t("files-folder"), cx.t("files-folder-other"));
            let row = Row::new(&folder).icon(Icon::File).line(&path);
            open = group.button_if(known, row, &cx.t("files-folder-open")).clicked();
            let row = Row::new(&other).icon(Icon::Edit);
            change = group.button_if(can_pick, row, &cx.t("files-folder-change")).clicked();
            if !taildrop.own_folder {
                let default = cx.t("files-folder-default");
                let row = Row::new(&default).icon(Icon::Undo);
                own = group.button_if(can_change, row, &cx.t("files-folder-own")).clicked();
            }
        });
        if open {
            self.show(ui, cx, Show::Open, &taildrop.folder, "files-no-folder-yet");
        } else if change {
            self.pick_folder(ui, account.id.clone());
        } else if own {
            self.call(ui, cx, &account.id, Call::TaildropFolder { id: account.id.clone(), folder: String::new() });
        }
    }

    fn list(&mut self, ui: &mut Ui, cx: &Cx, t: &Tokens, taildrop: &Taildrop) {
        for (n, file) in taildrop.incoming.iter().enumerate() {
            if n > 0 {
                ui.separator();
            }
            ui.push_id(("incoming", n), |ui| incoming(ui, cx, t, file));
        }
        let now = now();
        for (n, file) in taildrop.received.iter().take(SHOWN_FILES).enumerate() {
            if n > 0 || !taildrop.incoming.is_empty() {
                ui.separator();
            }
            ui.push_id(&file.id, |ui| self.received_file(ui, cx, t, file, now));
        }
        more(ui, cx, t, taildrop.received.len());
    }

    fn received_file(&mut self, ui: &mut Ui, cx: &Cx, t: &Tokens, file: &ReceivedFile, now: i64) {
        name(ui, t, &file.name);
        let mut details = vec![ago(cx.i18n, now - file.at), size(cx.i18n, file.size)];
        if !file.from.is_empty() {
            details.insert(0, cx.i18n.tf("files-from", &[("name", file.from.as_str().into())]));
        }
        if !file.error.is_empty() {
            details.insert(0, cx.t("files-not-received"));
        }
        if let Some(other) = other_name(file) {
            details.push(cx.i18n.tf("files-saved-as", &[("name", other.into())]));
        }
        let (why, words) = crate::reasons::texts(cx.i18n, &file.reason, &file.error);
        let lines = [
            (Tone::Plain, details.join(" · "), String::new()),
            (Tone::Bad, why, words),
            (Tone::Info, file.note.clone(), String::new()),
        ];
        for (n, (tone, line, info)) in lines.iter().enumerate().filter(|(_, (_, line, _))| !line.is_empty()) {
            // Each of them can have an "i" with the same name.
            ui.push_id(n, |ui| short(ui, t, cx.i18n, (&file.name, *tone), line, info));
        }
        if file.path.is_empty() {
            return;
        }
        ui.horizontal_wrapped(|ui| {
            if system::can_open(&file.path) && ui.button(cx.t("files-open")).clicked() {
                self.show(ui, cx, Show::Open, &file.path, "files-moved");
            }
            if ui.button(cx.t("files-show")).clicked() {
                self.show(ui, cx, Show::InFolder, &file.path, "files-moved");
            }
            self.sharing.button(ui, cx, &Item::File(file.path.as_str().into()));
        });
    }
}

fn incoming(ui: &mut Ui, cx: &Cx, t: &Tokens, file: &IncomingFile) {
    name(ui, t, &file.name);
    if !file.from.is_empty() {
        name(ui, t, &cx.i18n.tf("files-from", &[("name", file.from.as_str().into())]));
    }
    let done = fraction(file.received, file.size);
    if done.is_some() {
        page::progress(ui, t, done, &file.name);
    }
    parts::hint(ui, t, &progress_text(cx.i18n, file.received, file.size, file.speed));
    if file.stalled {
        page::words(ui, t, Tone::Bad, &cx.t("files-stalled"));
    }
}
