//! What every screen gets, and small parts that several screens use.

use std::sync::{Arc, Mutex};

use eframe::egui::{self, RichText, Ui};
use pinus_egui_kit::style::color32;
use pinus_egui_kit::theme::{Theme, WidgetState};
use serde_json::Value;
use tailsocks_backend::{Account, Backend, Build, Call, Error, Reply, View};

use crate::design::{Tone, parts, widgets};
use crate::i18n::I18n;

pub struct Cx<'a> {
    pub backend: &'a Arc<dyn Backend>,
    pub view: &'a View,
    pub i18n: &'a I18n,
    pub theme: &'a Theme,
    /// The ID of the account that the screens show.
    pub account: &'a mut Option<String>,
    pub page: &'a mut Page,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Page {
    Home,
    /// Where the user arranges the home page.
    HomeEdit,
    Accounts,
    Devices,
    ExitNodes,
    Settings,
    Files,
    /// What this computer shares with others (Serve and Funnel).
    Serve,
    /// The log of tailscaled.
    Logs,
    Diagnostics,
    /// The admin console of the tailnet. It is there while its experiment is
    /// off too, with the switch of that.
    Admin,
    /// AI agents (MCP), same as the category of the settings.
    Agents,
    Apps,
    /// Only with [`crate::screens::tun::available`].
    Tun,
    /// Only in a demo, see [`crate::screens::parts_demo`].
    Parts,
    /// Only in a demo: what the popover at the tray icon shows, see
    /// [`crate::popover::demo`].
    TrayPopover,
}

impl Cx<'_> {
    pub fn t(&self, id: &str) -> String {
        self.i18n.t(id)
    }

    pub fn account(&self) -> Option<&Account> {
        let id = self.account.as_deref()?;
        self.view.snapshot.accounts.iter().find(|a| a.id == id)
    }

    /// Sends a call. Keep the result and ask it in later frames.
    pub fn call(&self, ui: &Ui, call: Call) -> Job {
        let (job, reply) = Job::with_reply(ui);
        self.backend.call(call, reply);
        job
    }

    /// Only after a click, see [`Backend::replace`].
    pub fn replace(&self, ui: &Ui, old: Build) -> Job {
        let (job, reply) = Job::with_reply(ui);
        self.backend.replace(old, reply);
        job
    }
}

/// A call that was sent. While it runs, the buttons that sent it are disabled.
#[derive(Clone, Default)]
pub struct Job(Arc<Mutex<Option<Result<Value, Error>>>>);

impl Job {
    pub fn with_reply(ui: &Ui) -> (Job, Reply) {
        let job = Job::default();
        let (slot, ctx) = (job.0.clone(), ui.ctx().clone());
        let reply = move |result| {
            *slot.lock().unwrap() = Some(result);
            ctx.request_repaint();
        };
        (job, Box::new(reply))
    }

    /// The answer, once.
    pub fn take(&self) -> Option<Result<Value, Error>> {
        self.0.lock().unwrap().take()
    }
}

pub fn primary_button(ui: &mut Ui, theme: &Theme, text: &str) -> egui::Response {
    let look = theme.primary_button(WidgetState::Normal);
    ui.add(egui::Button::new(RichText::new(text).color(color32(look.text))).fill(color32(look.back)))
}

/// An error that the user must see, in the words of who reported it.
pub fn error(ui: &mut Ui, theme: &Theme, text: &str) {
    let color = widgets::tokens(ui.ctx()).map_or(color32(theme.error), |t| t.tone(Tone::Bad));
    ui.add(egui::Label::new(RichText::new(text).color(color)).wrap());
}

/// [`parts::card`] for what has no tokens.
pub fn card<R>(ui: &mut Ui, content: impl FnOnce(&mut Ui) -> R) -> R {
    if let Some(t) = widgets::tokens(ui.ctx()) {
        return parts::card(ui, &t, content);
    }
    let frame = egui::Frame::group(ui.style()).fill(ui.visuals().faint_bg_color).inner_margin(12.0);
    frame
        .show(ui, |ui| {
            ui.set_width(ui.available_width());
            content(ui)
        })
        .inner
}
