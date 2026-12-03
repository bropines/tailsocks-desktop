//! Asks for a state while it is drawn, and only then.

use std::sync::{Arc, Mutex};
use std::time::{Duration, Instant};

use eframe::egui::Ui;
use serde::de::DeserializeOwned;
use serde_json::Value;
use tailsocks_backend::{Call, Error, Link};

use crate::errors::Failure;
use crate::ui::Cx;

/// Seconds between an answer and the next question, as for the traffic.
pub const PAUSE: f64 = 5.0;
/// The same while a link for the login is expected.
pub const SOON: f64 = 1.0;
/// How long after an answer it is still shown.
const VALID: f64 = 10.0;

pub struct Answer {
    pub result: Result<Value, Error>,
    pub at: Instant,
}

/// Keeps no answer as certain: an old one, an error and a lost layer make the
/// state unknown.
#[derive(Default)]
pub struct Poll<T> {
    pub asked: Option<Arc<Mutex<Option<Answer>>>>,
    /// Times of egui, which go on while the window is hidden.
    pub next: f64,
    pub until: f64,
    pub value: Option<T>,
    /// Why the last question to the layer failed.
    pub problem: Failure,
}

impl<T: Default + DeserializeOwned> Poll<T> {
    pub fn update(&mut self, ui: &Ui, cx: &Cx, call: impl FnOnce() -> Call, pause: f64) {
        if cx.view.link != Link::Connected {
            self.renew(); // the next layer is another one
            return;
        }
        let (now, visible) = ui.input(|i| (i.time, i.viewport().visible() != Some(false)));
        self.take(now, pause);
        if now >= self.until {
            self.value = None;
        }
        if !visible {
            return; // and this asks for no frame
        }
        if self.asked.is_none() && now >= self.next {
            self.ask(ui, cx, call());
            self.take(now, pause); // a backend in a test answers at once
        }
        let wait = if self.asked.is_some() { self.until - now } else { self.next - now };
        if wait > 0.0 {
            ui.ctx().request_repaint_after(Duration::from_secs_f64(wait));
        }
    }

    fn ask(&mut self, ui: &Ui, cx: &Cx, call: Call) {
        let slot = Arc::new(Mutex::new(None));
        let (answer, ctx) = (slot.clone(), ui.ctx().clone());
        cx.backend.call(
            call,
            Box::new(move |result| {
                *answer.lock().unwrap() = Some(Answer { result, at: Instant::now() });
                ctx.request_repaint();
            }),
        );
        self.asked = Some(slot);
    }

    pub fn take(&mut self, now: f64, pause: f64) {
        let Some(answer) = self.asked.as_ref().and_then(|slot| slot.lock().unwrap().take()) else { return };
        self.asked = None;
        // It may have come long ago, while the page was not drawn.
        let came = now - answer.at.elapsed().as_secs_f64();
        (self.next, self.until) = (came + pause, came + VALID);
        let parsed = answer.result.map_err(Failure::from);
        match parsed.and_then(|v| serde_json::from_value(v).map_err(|e| e.to_string().into())) {
            Ok(value) => (self.value, self.problem) = (Some(value), Failure::default()),
            // What was true before may not be true any more.
            Err(e) => (self.value, self.problem) = (None, e),
        }
    }

    /// After a change. An answer that is still on its way may be older.
    pub fn renew(&mut self) {
        *self = Poll::default();
    }
}
