//! What the tests of several pages need.

use std::sync::Arc;

use eframe::egui::{self, Ui};
use serde_json::{Value, to_value};
use tailsocks_backend::{Backend, Fake, View};

use crate::i18n::I18n;
use crate::ui::{Cx, Page};

/// Runs `f` inside a frame and returns the calls that were sent.
pub fn calls(fake: &Arc<Fake>, f: impl Fn(&mut Ui, &mut Cx)) -> Vec<Value> {
    let backend: Arc<dyn Backend> = fake.clone();
    let (view, i18n) = (View::default(), I18n::new(Some("en")));
    let theme = pinus_egui_kit::platform::appearance::native_preset().theme(true);
    let mut out = egui::Context::default().run_ui(egui::RawInput::default(), |ui| {
        fake.calls.lock().unwrap().clear();
        let (mut account, mut page) = (None, Page::Settings);
        f(
            ui,
            &mut Cx {
                backend: &backend,
                view: &view,
                i18n: &i18n,
                theme: &theme,
                account: &mut account,
                page: &mut page,
            },
        );
    });
    out.textures_delta.clear(); // nothing is painted
    fake.calls.lock().unwrap().iter().map(|c| to_value(c).unwrap()).collect()
}
