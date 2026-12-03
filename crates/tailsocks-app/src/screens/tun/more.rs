//! The proxy accounts beside TUN, and the commands for an administrator.

use eframe::egui::{CollapsingHeader, Label, RichText, Ui};
use tailsocks_backend::Link;
use tailsocks_backend::protocol::Tun;

use super::state::{lines, needed, status, text};
use super::{Screen, confirmed_first};
use crate::design::Tokens;
use crate::design::parts;
use crate::ui::Cx;

impl Screen {
    pub(super) fn more_ui(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, tun: Option<&Tun>) {
        parts::title(ui, t, &self.t(cx, "tun-more"));
        parts::card(ui, t, |ui| {
            if let Some(tun) = tun.filter(|tun| status(Some(tun)).is_some()) {
                ui.collapsing(self.t(cx, "tun-details"), |ui| self.details_ui(ui, cx, tun));
            }
            ui.collapsing(self.t(cx, "tun-accounts"), |ui| self.accounts_ui(ui, cx));
            if let Some(tun) = tun.filter(|t| !t.commands.is_empty()) {
                let open = tun.commands.iter().any(|command| needed(tun, command));
                let header = CollapsingHeader::new(self.t(cx, "tun-admin"));
                let header = header.id_salt(("tun commands", open)).default_open(open);
                header.show(ui, |ui| self.commands_ui(ui, t, cx, tun));
            }
        });
    }

    /// All that the service says, in our words.
    fn details_ui(&self, ui: &mut Ui, cx: &Cx, tun: &Tun) {
        for line in lines(tun) {
            ui.add(Label::new(line.text(cx.i18n, self.os)).wrap());
        }
        if let Some(s) = status(Some(tun)).filter(|_| self.os != "windows") {
            ui.add(Label::new(self.t(cx, if s.ssh { "tun-ssh-on" } else { "tun-ssh-off" })).wrap());
        }
    }

    fn accounts_ui(&self, ui: &mut Ui, cx: &Cx) {
        for id in ["tun-accounts-login", "tun-accounts-ports", "tun-accounts-traffic"] {
            ui.add(Label::new(self.t(cx, id)).wrap());
        }
        let accounts = &cx.view.snapshot.accounts;
        for a in accounts {
            let off = cx.t("apps-http-off");
            let http = if a.http_addr.is_empty() { off.as_str() } else { a.http_addr.as_str() };
            let args = [("name", a.name.as_str()), ("socks", a.socks_addr.as_str()), ("http", http)];
            ui.add(Label::new(format!("•  {}", text(cx.i18n, self.os, "tun-account", &args))).wrap());
        }
        if accounts.is_empty() && cx.view.link == Link::Connected {
            ui.label(self.t(cx, "tun-accounts-none"));
        }
    }

    fn commands_ui(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, tun: &Tun) {
        parts::hint(ui, t, &self.t(cx, "tun-admin-hint"));
        for command in &tun.commands {
            let id = format!("tun-command-{}", command.name);
            let title = if cx.i18n.has(&id) { self.t(cx, &id) } else { command.name.clone() };
            let open = needed(tun, command);
            let header = CollapsingHeader::new(title).id_salt(("tun", &command.name, open)).default_open(open);
            header.show(ui, |ui| {
                let hint = format!("{id}-hint");
                if cx.i18n.has(&hint) {
                    ui.add(Label::new(self.t(cx, &hint)).wrap());
                }
                let action = confirmed_first(&command.name).filter(|_| !self.revealed.contains(&command.name));
                if let Some(action) = action {
                    // The system confirms the user first, see confirm.
                    let waiting = self.revealing.is_some();
                    if ui.add_enabled(!waiting, parts::button(t, &self.t(cx, "tun-reveal"), false)).clicked() {
                        self.reveal(ui, &command.name, action);
                    }
                    if self.revealing.as_ref().is_some_and(|(name, _)| *name == command.name) {
                        parts::waiting(ui, &self.t(cx, "tun-confirming"));
                    }
                    return;
                }
                for line in &command.lines {
                    ui.add(Label::new(RichText::new(line).monospace()).wrap());
                }
                if ui.add(parts::button(t, &self.t(cx, "tun-copy"), false)).clicked() {
                    ui.ctx().copy_text(command.lines.join("\n"));
                }
            });
        }
    }
}
