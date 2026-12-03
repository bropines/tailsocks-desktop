//! The code of a pairing. It is only here while its page is drawn: the layer
//! ends it when nobody asks for the page with its ID any more.

use eframe::egui::{Label, RichText, Ui};
use tailsocks_backend::Call;
use tailsocks_backend::protocol::{ManagedCode, ManagedPage, ManagedWindow};

use super::super::page;
use super::super::qr::Pairing;
use super::super::settings::edit::Action;
use super::words;
use crate::design::{Tone, parts};
use crate::errors::Failure;
use crate::ui::{Cx, Job};

/// Has no `Debug` on purpose, like [`ManagedCode`].
#[derive(Default)]
pub struct Code {
    job: Option<Job>,
    shown: Option<(ManagedCode, Pairing)>,
    pub error: Failure,
    /// How the last one that was shown here has ended.
    pub ended: Option<(Tone, String)>,
}

impl Code {
    pub fn ask(&mut self, ui: &Ui, cx: &Cx, call: Call) {
        *self = Code { job: Some(cx.call(ui, call)), ..Code::default() };
    }

    pub fn busy(&self) -> bool {
        self.job.is_some()
    }

    /// What the page is asked with, or an empty text.
    pub fn id(&self) -> &str {
        self.shown.as_ref().map_or("", |(code, _)| &code.id)
    }

    /// Says whether a new one has come. An answer about the page that is still
    /// on its way does not know it.
    pub fn take(&mut self) -> bool {
        let Some(result) = self.job.as_ref().and_then(Job::take) else { return false };
        self.job = None;
        let code = result.map_err(Failure::from);
        match code.and_then(|v| serde_json::from_value::<ManagedCode>(v).map_err(|e| e.to_string().into())) {
            Ok(code) => {
                let qr = Pairing::new(&code.qr);
                self.shown = Some((code, qr));
                true
            }
            Err(e) => {
                self.error = e;
                false
            }
        }
    }

    /// Takes a page that was asked for with [`Code::id`].
    pub fn update(&mut self, cx: &Cx, page: &ManagedPage) {
        if self.shown.is_some() && page.window.is_none() {
            self.shown = None;
            self.ended = page.ended.as_ref().and_then(|ended| words::ended(cx.i18n, ended));
        }
    }

    /// The user has left the page, or wants to see it no longer. One that is
    /// still on its way ends by itself.
    pub fn hide(&mut self, ui: &Ui, cx: &Cx, account: &str) {
        self.job = None;
        if let Some((code, _)) = self.shown.take() {
            // If it fails, nobody keeps the code any more, so it ends too.
            Action::default().send(ui, cx, Call::ManagedHide { id: account.to_owned(), code: code.id });
        }
    }

    /// Says whether the user hides it. Without `window` nothing is known about
    /// it yet.
    pub fn ui(&self, ui: &mut Ui, cx: &Cx, window: Option<&ManagedWindow>) -> bool {
        let Some((code, qr)) = &self.shown else { return false };
        let mut hide = false;
        page::card(ui, cx, |ui| {
            let (first, second) = code.code.split_at_checked(3).unwrap_or((&code.code, ""));
            ui.add(Label::new(RichText::new(format!("{first} {second}")).monospace().size(32.0)).selectable(false));
            page::hint(ui, cx, &cx.t("managed-code-enter"));
            let left = window.map_or(code.left, |window| window.left).max(0);
            let time = format!("{}:{:02}", left / 60, left % 60);
            ui.add(Label::new(cx.i18n.tf("managed-code-left", &[("time", time.into())])).wrap());
            if let Some(window) = window.filter(|window| !window.last_wrong.is_empty()) {
                let args =
                    [("name", words::short(&window.last_wrong).into()), ("count", window.attempts_left.max(0).into())];
                page::bad(ui, cx, &cx.i18n.tf("managed-code-wrong", &args));
            }
            ui.add_space(6.0);
            if !qr.ui(ui) {
                page::hint(ui, cx, &cx.t("managed-code-no-qr"));
            }
            ui.add_space(6.0);
            let t = page::tokens(ui.ctx(), cx);
            hide = ui.add(parts::button(&t, &cx.t("managed-code-hide"), false)).clicked();
        });
        hide
    }
}
