//! The state of the system's proxy, and the question before it is turned on.

use std::net::SocketAddr;
use std::time::Instant;

use eframe::egui::{self, Label, RichText, Ui};
use tailsocks_backend::Account;

use super::{LOOK_AGAIN, System, waiting};
use crate::apps::system_proxy::{Now, Problem, Proxy, SystemProxy};
use crate::design::{Tokens, Tone};
use crate::screens::page;
use crate::system::Task;
use crate::ui::Cx;

pub(super) fn problem(ui: &mut Ui, cx: &Cx, why: &Problem) {
    let (text, reason) = match why {
        Problem::NotFirst => ("apps-problem-not-first", ""),
        Problem::AlreadyOn => ("apps-problem-already-on", ""),
        Problem::AlreadyThere => ("apps-problem-already-there", ""),
        Problem::Password(name) => {
            let name = if name.is_empty() { String::new() } else { format!("({name})") };
            ui.label(cx.i18n.tf("apps-problem-password", &[("name", name.into())]));
            return;
        }
        Problem::NoNetwork => ("apps-problem-no-network", ""),
        Problem::Broken(why) => ("apps-problem-broken", why.as_str()),
        Problem::NotTaken => ("apps-problem-not-taken", ""),
        Problem::Failed(why) => ("apps-problem-failed", why.as_str()),
        Problem::LeftHalf(why) => {
            problem(ui, cx, why);
            ("apps-problem-left-half", "")
        }
    };
    ui.label(cx.t(text));
    if !reason.is_empty() {
        page::words(ui, &Tokens::new(cx.theme), Tone::Bad, reason);
    }
}

impl System {
    /// Call it once per frame.
    pub(super) fn update(&mut self, ctx: &egui::Context, proxy: &std::sync::Arc<SystemProxy>) {
        if let Some(result) = self.changing.as_ref().and_then(Task::take) {
            self.changing = None;
            self.failed = result.err();
            (self.found, self.looked) = (None, None);
        }
        if let Some(found) = self.looking.as_ref().and_then(Task::take) {
            (self.looking, self.found) = (None, Some(found));
        }
        let on = matches!(proxy.account(), Ok(Some(_)));
        let old = self.looked.is_none_or(|at| at.elapsed() >= LOOK_AGAIN);
        if on && old && self.looking.is_none() && self.changing.is_none() {
            let proxy = proxy.clone();
            self.looked = Some(Instant::now());
            self.looking = Some(Task::run(ctx, move || proxy.look()));
        }
        if on {
            ctx.request_repaint_after(LOOK_AGAIN);
        }
    }

    pub(super) fn change(&mut self, ctx: &egui::Context, work: impl FnOnce() -> Result<(), Problem> + Send + 'static) {
        (self.failed, self.asking) = (None, None);
        self.looking = None; // it may have looked before the change
        self.changing = Some(Task::run(ctx, work));
    }

    /// Returns whether the user may want to keep what is there.
    pub(super) fn state(&self, ui: &mut Ui, cx: &Cx, name: &str, proxy: SocketAddr) -> bool {
        let looked = match &self.found {
            Some(Ok(Some(looked))) => looked,
            Some(Err(why)) => {
                problem(ui, cx, why);
                return false;
            }
            _ => {
                waiting(ui, &cx.t("apps-system-checking"));
                return false;
            }
        };
        let args = [("name", name.into()), ("proxy", proxy.to_string().into())];
        if looked.all(Now::Ours) {
            ui.label(cx.i18n.tf("apps-system-on", &args));
        } else if looked.all(Now::Old) {
            let button = cx.t("apps-system-restore");
            ui.label(cx.i18n.tf("apps-system-old", &[("button", button.into())]));
        } else if looked.any(Now::Ours) || looked.any(Now::Partly) {
            ui.label(cx.i18n.tf("apps-system-partly", &args));
        }
        for (group, now, values) in &looked.groups {
            let text = match now {
                Now::Changed => "apps-system-changed",
                Now::Missing => "apps-system-missing",
                Now::Ours | Now::Partly | Now::Old => continue,
            };
            ui.add_space(4.0);
            if !group.is_empty() {
                ui.strong(group);
            }
            ui.label(cx.t(text));
            if !values.is_empty() {
                ui.add(Label::new(RichText::new(values).monospace()).wrap());
            }
        }
        looked.any(Now::Changed) || looked.any(Now::Missing)
    }

    pub(super) fn question(
        &mut self,
        ui: &mut Ui,
        cx: &Cx,
        proxy: &std::sync::Arc<SystemProxy>,
        account: &Account,
        address: Proxy,
        enabled: bool,
    ) {
        let question = page::Question {
            id: &format!("apps-system {}", account.id),
            title: &cx.i18n.tf("apps-system-question", &[("name", account.name.as_str().into())]),
            yes: &cx.t("apps-system-confirm"),
            cancel: &cx.t("app-cancel"),
            can: enabled,
        };
        let answer = question.ask(ui.ctx(), &Tokens::new(cx.theme), |ui| {
            let args = [("os", proxy.settings().into()), ("proxy", address.addr().to_string().into())];
            let changes = if proxy.settings() == "kde" { "kde-changes" } else { "apps-system-changes" };
            let mut texts = vec![cx.i18n.tf(changes, &args)];
            if account.options.proxy_auth {
                texts.push(cx.t("apps-system-has-password"));
            }
            if matches!(address, Proxy::Socks(_)) {
                texts.push(cx.t("apps-system-socks-note"));
            }
            texts.extend(["apps-system-saved", "apps-system-effects", "apps-system-may-fail"].map(|id| cx.t(id)));
            for text in texts {
                ui.add_space(6.0);
                ui.label(text);
            }
        });
        match answer {
            Some(true) => {
                let (proxy, id) = (proxy.clone(), account.id.clone());
                self.change(ui.ctx(), move || proxy.turn_on(&id, address));
            }
            Some(false) => self.asking = None,
            None => {}
        }
    }
}
