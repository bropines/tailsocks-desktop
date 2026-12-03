//! A list that the layer reads from the server of a profile.

use eframe::egui::{Align, Layout, Ui, vec2};
use serde::de::DeserializeOwned;
use serde_json::Value;
use tailsocks_backend::protocol::admin::{Devices, Keys, Listed, Users};
use tailsocks_backend::{Call, Error};

use super::super::device::now;
use super::text;
use crate::design::{Tokens, Tone, parts};
use crate::ui::{Cx, Job};

/// A list that is older when a page opens is read again at once, and the old
/// one is shown until then.
const FRESH: i64 = 60;

/// The error never has the answer, which could be a new key.
pub fn parse<T: DeserializeOwned>(answer: Value) -> Result<T, Error> {
    let unclear =
        |_| Error { reason_code: String::new(), code: "client".into(), message: "the answer could not be read".into() };
    serde_json::from_value(answer).map_err(unclear)
}

pub trait List: DeserializeOwned {
    fn call(profile: String, refresh: bool) -> Call;
    fn about(&self) -> &Listed;
}

impl List for Devices {
    fn call(profile: String, refresh: bool) -> Call {
        Call::AdminDevices { profile, refresh }
    }

    fn about(&self) -> &Listed {
        &self.list
    }
}

impl List for Users {
    fn call(profile: String, refresh: bool) -> Call {
        Call::AdminUsers { profile, refresh }
    }

    fn about(&self) -> &Listed {
        &self.list
    }
}

impl List for Keys {
    fn call(profile: String, refresh: bool) -> Call {
        Call::AdminKeys { profile, refresh }
    }

    fn about(&self) -> &Listed {
        &self.list
    }
}

pub struct Loaded<T> {
    pub data: Option<T>,
    /// Another one for each list that has arrived.
    pub version: u64,
    error: Option<Error>,
    /// With whether it is a new list in any case.
    job: Option<(bool, Job)>,
    wanted: Option<bool>,
}

impl<T> Default for Loaded<T> {
    fn default() -> Loaded<T> {
        Loaded { data: None, version: 0, error: None, job: None, wanted: Some(false) }
    }
}

impl<T: List> Loaded<T> {
    /// Asks for a new list with the next frame.
    pub fn refresh(&mut self) {
        self.wanted = Some(true);
    }

    /// Looks for the answer and asks. Call it only while the list is shown.
    /// Returns whether the profile has to be looked at again.
    pub fn update(&mut self, ui: &Ui, cx: &Cx, profile: &str) -> bool {
        let mut about_profile = false;
        let answer = self.job.as_ref().and_then(|(refresh, job)| Some((*refresh, job.take()?)));
        if let Some((refresh, answer)) = answer {
            self.job = None;
            match answer.and_then(parse::<T>) {
                Ok(data) => {
                    if !refresh && now() - data.about().at >= FRESH {
                        self.wanted = Some(true);
                    }
                    (self.data, self.error) = (Some(data), None);
                    self.version += 1;
                }
                Err(e) => {
                    about_profile = text::is_about_profile(&e);
                    self.error = Some(e);
                }
            }
        }
        if !text::offline(cx)
            && self.job.is_none()
            && let Some(refresh) = self.wanted.take()
        {
            self.job = Some((refresh, cx.call(ui, T::call(profile.to_owned(), refresh))));
        }
        about_profile
    }

    /// How old the list is, what is missing from it, and the button for a new
    /// one. `right` draws from right to left, next to that button.
    pub fn status(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, right: impl FnOnce(&mut Ui)) {
        let size = vec2(ui.available_width(), t.control.max(24.0));
        ui.allocate_ui_with_layout(size, Layout::right_to_left(Align::Center), |ui| {
            let can = self.job.is_none() && !text::offline(cx);
            if ui.add_enabled(can, parts::button(t, &cx.t("admin-refresh"), false)).clicked() {
                self.refresh();
                ui.ctx().request_repaint();
            }
            right(ui);
            ui.with_layout(Layout::left_to_right(Align::Center), |ui| {
                let words = match &self.data {
                    _ if self.job.is_some() => cx.t("admin-loading"),
                    Some(data) => {
                        let ago = text::ago(cx.i18n, data.about().at, now());
                        cx.i18n.tf("admin-read", &[("ago", ago.into())])
                    }
                    None => String::new(),
                };
                let words = eframe::egui::RichText::new(words).small().color(t.weak);
                ui.add(eframe::egui::Label::new(words).truncate());
            });
        });
        if let Some(error) = &self.error {
            text::error(ui, t, cx, error);
        }
        if text::offline(cx) {
            parts::hint(ui, t, &cx.t("settings-offline"));
        }
        let Some(about) = self.data.as_ref().map(|data| data.about()) else { return };
        for (id, count) in [("admin-unread", about.unread), ("admin-cut", about.cut)] {
            if count > 0 {
                let words = cx.i18n.tf(id, &[("count", i64::from(count).into())]);
                parts::status(ui, t, Tone::Warn, &words);
            }
        }
    }
}
