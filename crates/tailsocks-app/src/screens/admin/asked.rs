//! An answer that a page asks for by itself, and not as a [`super::loaded`]
//! list: it is only read when somebody wants it.

use eframe::egui::Ui;
use serde::de::DeserializeOwned;
use tailsocks_backend::{Call, Error};

use super::loaded::parse;
use super::text;
use crate::design::Tokens;
use crate::ui::{Cx, Job};

pub struct Asked<T> {
    pub data: Option<T>,
    error: Option<Error>,
    job: Option<Job>,
}

impl<T> Default for Asked<T> {
    fn default() -> Asked<T> {
        Asked { data: None, error: None, job: None }
    }
}

impl<T: DeserializeOwned> Asked<T> {
    pub fn can_ask(&self, cx: &Cx) -> bool {
        self.job.is_none() && !text::offline(cx)
    }

    pub fn is_busy(&self) -> bool {
        self.job.is_some()
    }

    /// The last answer was an error, so the data is an older one.
    pub fn has_failed(&self) -> bool {
        self.error.is_some()
    }

    /// Nothing was asked for yet, or it was forgotten.
    pub fn is_new(&self) -> bool {
        self.data.is_none() && self.error.is_none() && self.job.is_none()
    }

    /// Only if [`Asked::can_ask`]. The old answer stays until there is a new
    /// one. Returns whether it was sent.
    pub fn ask(&mut self, ui: &Ui, cx: &Cx, call: Call) -> bool {
        let can = self.can_ask(cx);
        if can {
            self.job = Some(cx.call(ui, call));
        }
        can
    }

    /// Looks for the answer. If there is one, returns whether the profile has
    /// to be looked at again. An error keeps the old answer.
    pub fn update(&mut self) -> Option<bool> {
        let answer = self.job.as_ref()?.take()?;
        self.job = None;
        match answer.and_then(parse::<T>) {
            Ok(data) => {
                (self.data, self.error) = (Some(data), None);
                Some(false)
            }
            Err(e) => {
                let about_profile = text::is_about_profile(&e);
                self.error = Some(e);
                Some(about_profile)
            }
        }
    }

    pub fn show_error(&self, ui: &mut Ui, t: &Tokens, cx: &Cx) {
        if let Some(error) = &self.error {
            text::error(ui, t, cx, error);
        }
    }
}
