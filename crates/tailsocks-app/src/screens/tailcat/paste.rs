//! Takes an address or a command for the form out of the clipboard. It is only
//! data, see [`crate::scan::tailcat`].

use std::time::Duration;

use eframe::egui::{Event, Id, Ui, ViewportCommand};

use crate::design::parts::{Group, Row};
use crate::design::{Icon, Tone};
use crate::i18n::I18n;
use crate::scan::tailcat::{self, Found};

/// How many seconds the clipboard may take. An empty one gives no answer.
const WAIT: f64 = 1.0;

/// The field for the address.
pub fn address_id() -> Id {
    Id::unique("TailCat address")
}

/// Nothing that was pasted is kept here.
#[derive(Default)]
pub struct Paste {
    /// When the button was clicked.
    asked: Option<f64>,
    /// What came of the last one, or the message that says why not.
    result: Option<Result<(), &'static str>>,
}

impl Paste {
    /// Call it before the fields are drawn, or one of them gets the text.
    /// Besides the answer to the button, it takes a command that is pasted
    /// into the field for the address, whose one line would join its lines.
    pub fn take(&mut self, ui: &Ui) -> Option<Found> {
        let (now, asked) = (ui.input(|i| i.time), self.asked);
        let focused = ui.memory(|memory| memory.has_focus(address_id()));
        let takes = |text: &str| asked.is_some() || focused && text.split_whitespace().nth(1).is_some();
        let text = ui.input_mut(|i| {
            let n = i.events.iter().position(|event| matches!(event, Event::Paste(text) if takes(text)))?;
            match i.events.remove(n) {
                Event::Paste(text) => Some(text),
                _ => None,
            }
        });
        if let Some(text) = text {
            self.asked = None;
            let found = tailcat::read(&text);
            self.result = Some(found.as_ref().map(|_| ()).map_err(|why| *why));
            return found.ok();
        }
        if let Some(at) = asked {
            if now - at >= WAIT {
                (self.asked, self.result) = (None, Some(Err("cat-paste-empty")));
            } else {
                ui.ctx().request_repaint_after(Duration::from_secs_f64(WAIT - (now - at)));
            }
        }
        None
    }

    #[cfg(test)]
    pub fn set(&mut self, result: Result<(), &'static str>) {
        self.result = Some(result);
    }

    pub fn row(&mut self, group: &mut Group, i18n: &I18n, can: bool) {
        let (title, info) = (i18n.t("cat-paste"), i18n.t("cat-paste-info"));
        let (tone, line) = match self.result {
            _ if self.asked.is_some() => (Tone::Plain, String::new()),
            None => (Tone::Plain, String::new()),
            Some(Ok(())) => (Tone::Info, i18n.t("cat-paste-done")),
            Some(Err(why)) => (Tone::Bad, i18n.t(why)),
        };
        let row = Row::new(&title).icon(Icon::Copy).state(tone, &line).info(&info);
        let button = group.button_if(can, row, &i18n.t("cat-paste-do"));
        if button.clicked() {
            (self.asked, self.result) = (Some(button.ctx.input(|i| i.time)), None);
            button.ctx.send_viewport_cmd(ViewportCommand::RequestPaste);
            button.ctx.request_repaint();
        }
    }
}

#[cfg(test)]
pub mod testing {
    /// Every reason that can be shown.
    pub const ALL: [&str; 11] = [
        "cat-paste-empty",
        "cat-paste-long",
        "cat-paste-none",
        "cat-paste-other",
        "cat-paste-option",
        "cat-paste-lan",
        "cat-paste-program",
        "cat-paste-ports",
        "cat-paste-any-port",
        "cat-paste-two",
        "cat-paste-two-proxies",
    ];
}
