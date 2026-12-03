//! Choosing the files and the device.

use std::path::Path;

use eframe::egui::{self, Button, Label, RichText, Ui};
use tailsocks_backend::{Account, Call};

use super::{Form, Problem, SHOWN_FILES, Sending, receiver, refusal, size, target};
use crate::design::{Tokens, Tone, parts};
use crate::screens::{nodes, page};
use crate::system::Pick;
use crate::ui::Cx;

impl Form {
    /// Also takes the answers for [`Sending`].
    pub fn ui(&mut self, ui: &mut Ui, cx: &mut Cx, sending: &mut Sending) {
        sending.poll();
        let t = Tokens::new(cx.theme);
        problems(ui, cx, &t, sending);
        parts::card(ui, &t, |ui| self.files(ui, cx, &t, sending));
        // Also without files: another page may have chosen the device.
        parts::gap(ui);
        parts::title(ui, &t, &cx.t("files-device"));
        // Says itself what is wrong with the account.
        if let Some(account) = nodes::ready(ui, cx) {
            parts::card(ui, &t, |ui| self.devices(ui, cx, account, sending));
            ui.add_space(4.0);
            send_button(ui, cx, &t, account, sending);
        }
        sending.error.show(ui, cx);
    }

    fn files(&self, ui: &mut Ui, cx: &Cx, t: &Tokens, sending: &mut Sending) {
        let enabled = !sending.waits();
        let choose = |ui: &mut Ui| {
            let (text, title) = (cx.t("files-choose"), cx.t("files-send-title"));
            let button = parts::button(t, &text, sending.chosen.is_empty());
            let clicked = ui.add_enabled(enabled, button).clicked();
            let about = cx.i18n.tf("files-choose-hint", &[("os", std::env::consts::OS.into())]);
            parts::info(ui, t, cx.i18n, &title, &about);
            clicked
        };
        if ui.horizontal(choose).inner {
            sending.problems.clear();
            sending.picking = Some((self.system.pick)(ui.ctx(), Pick::Files));
            sending.version += 1;
        }
        if sending.chosen.is_empty() {
            return;
        }
        let mut remove = None;
        // First what must be removed.
        let mut order: Vec<usize> = (0..sending.chosen.len()).collect();
        order.sort_by_key(|&n| sending.chosen[n].size.is_ok());
        for &n in order.iter().take(SHOWN_FILES) {
            let file = &sending.chosen[n];
            let button = |ui: &mut Ui| {
                if ui.add_enabled(enabled, Button::new(cx.t("files-remove")).small()).clicked() {
                    remove = Some(n);
                }
                if let Ok(bytes) = file.size {
                    parts::hint(ui, t, &size(cx.i18n, bytes as i64));
                }
            };
            let text = |ui: &mut Ui| {
                let name = Path::new(&file.path).file_name().unwrap_or_default().to_string_lossy();
                let name = if name.is_empty() { &*file.path } else { &*name };
                ui.add(Label::new(RichText::new(name).color(t.text)).truncate()).on_hover_text(&file.path);
                if let Err(why) = file.size {
                    page::words(ui, t, Tone::Bad, &cx.t(why));
                }
            };
            ui.push_id(&file.path, |ui| page::row(ui, button, text));
        }
        if sending.chosen.len() > SHOWN_FILES {
            let more = sending.chosen.len() - SHOWN_FILES;
            parts::hint(ui, t, &cx.i18n.tf("files-more", &[("count", more.into())]));
        }
        if let Some(n) = remove {
            sending.chosen.remove(n);
            sending.version += 1;
        }
        if sending.chosen.len() > 1 {
            ui.horizontal_wrapped(|ui| {
                let total: u64 = sending.chosen.iter().filter_map(|f| f.size.ok()).sum();
                let args = [("count", sending.chosen.len().into()), ("size", size(cx.i18n, total as i64).into())];
                ui.label(cx.i18n.tf("files-chosen", &args));
                if ui.add_enabled(enabled, Button::new(cx.t("files-remove-all")).small()).clicked() {
                    sending.chosen.clear();
                    sending.version += 1;
                }
            });
        }
    }

    fn devices(&mut self, ui: &mut Ui, cx: &Cx, account: &Account, sending: &mut Sending) {
        let domain = nodes::domain(account);
        if account.peers.len() > 8 {
            nodes::search(ui, cx, &mut self.filter);
        } else {
            self.filter.search.clear();
        }
        if self.cache.update(&cx.view.snapshot, account, &self.filter) {
            self.cache.found.peers.sort_by_key(|&n| refusal(&account.peers[n]).is_some());
        }
        let found = &self.cache.found;
        if found.peers.is_empty() {
            let none = if account.peers.is_empty() { "devices-empty" } else { "devices-not-found" };
            ui.label(cx.t(none));
        }
        let chosen = sending.device.as_ref().filter(|(id, _)| *id == account.id).map(|(_, node)| node.clone());
        let (t, mut click) = (&Tokens::new(cx.theme), None);
        let height = ui.spacing().interact_size.y;
        let list = egui::ScrollArea::vertical().id_salt("devices").max_height(6.0 * height).auto_shrink([false, true]);
        list.show_rows(ui, height, found.peers.len(), |ui, rows| {
            for node in found.peers[rows].iter().map(|&n| &account.peers[n]) {
                ui.push_id(&node.id, |ui| {
                    ui.horizontal(|ui| {
                        let why = refusal(node);
                        let mut text = nodes::short_name(node, domain).to_owned();
                        if let Some(why) = why {
                            text = format!("{text}: {}", cx.t(why));
                        }
                        let enabled = why.is_none() && sending.asked.is_none();
                        let radio = parts::radio(t, chosen.as_ref() == Some(&node.id), "");
                        let radio = ui.add_enabled(enabled, radio);
                        let label = Label::new(text).truncate().selectable(false).sense(egui::Sense::click());
                        let label = ui.add_enabled(enabled, label);
                        if radio.clicked() || label.clicked() {
                            click = Some(node.id.clone());
                        }
                    });
                });
            }
        });
        if let Some(node) = click {
            sending.send_to(account.id.clone(), node);
        }
    }
}

fn problems(ui: &mut Ui, cx: &Cx, t: &Tokens, sending: &mut Sending) {
    if sending.problems.is_empty() {
        return;
    }
    let text = |problem: &Problem| match problem {
        Problem::NoDialog => cx.t("files-no-dialog"),
        Problem::TooMany(count) => cx.i18n.tf("files-too-many", &[("count", (*count).into())]),
        Problem::NoWindow => cx.t("files-no-window"),
    };
    let texts: Vec<String> = sending.problems.iter().map(text).collect();
    let dismissed = parts::notice(ui, t, Tone::Warn, &texts.join("\n\n"), |ui| {
        ui.add(parts::button(t, &cx.t("app-dismiss"), false)).clicked()
    });
    ui.add_space(8.0);
    if dismissed {
        sending.problems.clear();
        sending.version += 1;
    }
}

/// Only a click on it sends something.
fn send_button(ui: &mut Ui, cx: &Cx, t: &Tokens, account: &Account, sending: &mut Sending) {
    let target = target(nodes::is_current(cx, account), account, &sending.chosen, &sending.device);
    // In a long list the chosen device may be out of sight.
    let text = match receiver(account, &sending.device) {
        Ok(node) => {
            let name = nodes::short_name(node, nodes::domain(account));
            cx.i18n.tf("files-send-to", &[("name", name.into())])
        }
        Err(_) => cx.t("files-send"),
    };
    let enabled = target.is_ok() && sending.asked.is_none();
    let clicked = ui.add_enabled(enabled, parts::button(t, &text, true).truncate()).clicked();
    match target {
        Ok(node) if clicked => {
            let files: Vec<String> = sending.chosen.iter().map(|f| f.path.clone()).collect();
            let (id, node) = (account.id.clone(), node.id.clone());
            let job = cx.call(ui, Call::TaildropSend { id, node, files: files.clone() });
            sending.error.clear();
            sending.asked = Some((files, job));
            sending.version += 1;
        }
        Ok(_) => {}
        Err(why) => parts::hint(ui, t, &cx.t(why)),
    }
}
