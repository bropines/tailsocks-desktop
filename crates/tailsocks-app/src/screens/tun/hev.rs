//! TUN via hev: hev-socks5-tunnel sends the whole computer into one proxy
//! account's SOCKS5 port. A minimal control until the home screen chooses the
//! mode of each account. Only a service that has it shows it.

use eframe::egui::{ComboBox, Label, RichText, Ui};
use tailsocks_backend::Call;
use tailsocks_backend::protocol::{Tun, TunHev};

use super::Screen;
use super::state::{status, text};
use crate::design::parts;
use crate::design::{Tokens, Tone};
use crate::ui::Cx;

/// The tone and the message of the state. Unknown is never "off": a guard that
/// is not known to be there, or that holds traffic while hev does not run, is
/// a warning.
pub fn hev_state(h: &TunHev) -> (Tone, &'static str) {
    match (h.enabled, h.state.as_str()) {
        (false, "stopped") if h.guard == "off" => (Tone::Idle, "tun-hev-off"),
        (false, "stopped") => (Tone::Warn, "tun-hev-guard-unknown"),
        (false, _) => (Tone::Warn, "tun-hev-stopping"),
        (true, "running") if h.guard == "on" => (Tone::Good, "tun-hev-running"),
        (true, "running") => (Tone::Warn, "tun-hev-guard-unknown"),
        (true, "starting") => (Tone::Busy, "tun-hev-starting"),
        (true, _) => (Tone::Bad, "tun-hev-blocked"),
    }
}

/// Whether TUN via hev may be turned on now: the native mode is off.
pub fn hev_may_start(tun: Option<&Tun>) -> bool {
    status(tun).is_some_and(|s| !s.enabled && s.hev.as_ref().is_some_and(|h| !h.enabled))
}

impl Screen {
    pub(super) fn hev_ui(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, tun: Option<&Tun>) {
        let Some(h) = status(tun).and_then(|s| s.hev.clone()) else { return };
        let title = self.t(cx, "tun-hev-title");
        ui.horizontal(|ui| {
            parts::title(ui, t, &title);
            parts::info(ui, t, cx.i18n, &title, &self.t(cx, "tun-hev-about"));
        });
        parts::card(ui, t, |ui| {
            let (tone, id) = hev_state(&h);
            let name = if h.name.is_empty() { h.account.as_str() } else { h.name.as_str() };
            let port = h.port.to_string();
            parts::status(ui, t, tone, &text(cx.i18n, self.os, id, &[("name", name), ("port", &port)]));
            for line in [&h.problem, &h.warning].into_iter().filter(|line| !line.is_empty()) {
                ui.add(Label::new(RichText::new(line).weak()).wrap());
            }
            ui.add_space(4.0);
            if h.enabled || h.guard != "off" {
                let off = self.t(cx, "tun-hev-turn-off");
                if ui.add_enabled(self.can(cx, tun), parts::button(t, &off, false)).clicked() {
                    self.send(ui, cx, Call::TunHevOff {});
                }
                return;
            }
            let accounts = &cx.view.snapshot.accounts;
            if !accounts.iter().any(|a| a.id == self.hev_account) {
                self.hev_account = accounts.first().map(|a| a.id.clone()).unwrap_or_default();
            }
            let chosen = accounts.iter().find(|a| a.id == self.hev_account).map(|a| a.name.clone()).unwrap_or_default();
            ComboBox::from_id_salt("tun hev account").selected_text(chosen).show_ui(ui, |ui| {
                for a in accounts {
                    ui.selectable_value(&mut self.hev_account, a.id.clone(), &a.name);
                }
            });
            if self.os == "macos" {
                let lan = self.t(cx, "tun-hev-lan");
                ui.checkbox(&mut self.hev_lan, lan);
            }
            if !hev_may_start(tun) {
                parts::hint(ui, t, &self.t(cx, "tun-hev-native-on"));
            }
            let can = self.can(cx, tun) && hev_may_start(tun) && !self.hev_account.is_empty();
            let on = self.t(cx, "tun-hev-turn-on");
            if ui.add_enabled(can, parts::button(t, &on, true)).clicked() {
                // The system confirms the user first, as for TUN itself.
                self.send(ui, cx, Call::TunHevOn { id: self.hev_account.clone(), lan: self.hev_lan });
            }
        });
    }
}
