//! The block: what to do if TUN does not work, and what the block cannot do.

use eframe::egui::{Label, Ui};
use tailsocks_backend::protocol::{Tun, TunStatus};

use super::Screen;
use super::ask::{Ask, before_routes, control_lookup, settings};
use super::state::{limits, may_change, status, text};
use crate::design::Tokens;
use crate::design::parts::{self, Row};
use crate::ui::{Cx, error};

impl Screen {
    /// The controls always show what the service says, and a click only sends
    /// a call or asks.
    pub(super) fn settings_ui(&mut self, ui: &mut Ui, cx: &Cx, tun: Option<&Tun>) {
        let t = Tokens::new(cx.theme);
        let title = self.t(cx, "tun-protection-title");
        let Some(s) = status(tun) else {
            parts::title(ui, &t, &title);
            parts::hint(ui, &t, &self.t(cx, "tun-value-unknown"));
            return;
        };
        let can = self.can(cx, tun);
        let why = match () {
            _ if !may_change(tun) => Some(self.t(cx, "tun-only-owner")),
            _ if !can => Some(self.t(cx, "tun-wait")),
            _ => None,
        };
        let why = why.as_deref();
        let [protection, routes, lookup] = ["tun-protection", "tun-routes", "tun-lookup"].map(|id| self.t(cx, id));
        let about = ["tun-protection-hint", "tun-lan", "tun-restarts"].map(|id| self.t(cx, id)).join("\n");
        let mut call = None;
        parts::setting_group(ui, &t, cx.i18n, &title, |group| {
            let mut protect = s.kill_switch;
            group.switch(Row::new(&protection).info(&about).blocked(why), &mut protect);
            if protect && !s.kill_switch {
                call = Some(settings(Some(true), None));
            } else if s.kill_switch && !protect {
                self.asking = Some(Ask::Unprotect);
            }
            if !s.kill_switch {
                return;
            }
            if let Some(allowed) = s.before_routes {
                let mut allow = allowed;
                let hint = self.t(cx, "tun-routes-hint");
                group.switch(Row::new(&routes).info(&hint).blocked(why), &mut allow);
                if allow && !allowed {
                    self.asking = Some(Ask::BeforeRoutes);
                } else if allowed && !allow {
                    call = Some(before_routes(false));
                }
            }
            if let Some(allowed) = s.control_lookup {
                let mut allow = allowed;
                let hint = self.t(cx, "tun-lookup-hint");
                // The service's words about the last try.
                let row = Row::new(&lookup).line(&s.lookup_note).info(&hint).blocked(why);
                group.switch(row, &mut allow);
                if allow && !allowed {
                    self.asking = Some(Ask::ControlLookup);
                } else if allowed && !allow {
                    call = Some(control_lookup(false));
                }
            }
        });
        if s.kill_switch {
            let choice = parts::card(ui, &t, |ui| self.failure_ui(ui, &t, cx, s, can));
            match choice.as_deref() {
                Some("block") => call = Some(settings(None, Some("block"))),
                Some(_) => self.asking = Some(Ask::Direct),
                None => {}
            }
        }
        if let Some(call) = call {
            self.send(ui, cx, call);
        }
        self.limits_ui(ui, &t, cx, s);
    }

    /// Returns another choice if it was clicked.
    fn failure_ui(&self, ui: &mut Ui, t: &Tokens, cx: &Cx, s: &TunStatus, can: bool) -> Option<String> {
        ui.label(self.t(cx, "tun-failure"));
        let all = [("block", "tun-failure-block"), ("direct", "tun-failure-direct")];
        let all = all.map(|(value, id)| (value.to_owned(), self.t(cx, id)));
        let clicked = ui.add_enabled_ui(can, |ui| parts::radios(ui, t, &s.on_failure, &all)).inner;
        if !all.iter().any(|(value, _)| *value == s.on_failure) {
            let other = [("value", s.on_failure.as_str())];
            error(ui, cx.theme, &text(cx.i18n, self.os, "tun-failure-other", &other));
        }
        clicked.filter(|value| *value != s.on_failure)
    }

    fn limits_ui(&self, ui: &mut Ui, t: &Tokens, cx: &Cx, s: &TunStatus) {
        parts::card(ui, t, |ui| ui.collapsing(self.t(cx, "tun-limits"), |ui| self.limit_list(ui, cx, Some(s))));
    }

    /// All limits. The question before turning TUN on has them too.
    pub(super) fn limit_list(&self, ui: &mut Ui, cx: &Cx, s: Option<&TunStatus>) {
        let Some(s) = s else {
            ui.label(self.t(cx, "tun-limits-unknown"));
            return;
        };
        let limits = limits(cx.i18n, self.os, s);
        if limits.is_empty() {
            ui.label(self.t(cx, "tun-limits-none"));
        }
        for limit in limits {
            ui.add(Label::new(format!("•  {limit}")).wrap());
        }
    }
}
