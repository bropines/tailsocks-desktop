//! The tab "History": what was sent and received and what failed, with a
//! search and an export as CSV. The layer keeps it, see [`record`]. What it
//! holds and where is in `fhist-info`.

use eframe::egui::{TextEdit, Ui};
use tailsocks_backend::protocol::{Direction, Send, SendState, Taildrop, TaildropEntry};
use tailsocks_backend::{Account, Call, Link};

use super::{SHOWN_FILES, ago, csv, more, name, now, reason_of, short, size};
use crate::backup::file::short as plain;
use crate::design::{Icon, Tokens, Tone, parts};
use crate::export::{Export, Exports, What};
use crate::i18n::I18n;
use crate::screens::{page, ping};
use crate::system::{Pick, System};
use crate::ui::Cx;

mod record;

/// Of a name or a reason, in characters.
const LONGEST: usize = 300;

/// Every word must be in the name, the device or the date (as in the file:
/// "2026-09", "2026-09-21", "14:13").
pub fn filter<'a>(entries: &'a [TaildropEntry], search: &str) -> Vec<&'a TaildropEntry> {
    let search = search.to_lowercase();
    let words: Vec<&str> = search.split_whitespace().collect();
    let matches = |entry: &TaildropEntry| {
        let date = csv::iso(entry.at).unwrap_or_default();
        let text = format!("{} {} {date}", entry.name, entry.device).to_lowercase();
        words.iter().all(|word| text.contains(word))
    };
    entries.iter().filter(|entry| words.is_empty() || matches(entry)).collect()
}

/// How it ended, in words. Only the layer's "done" is a success.
fn state(entry: &TaildropEntry) -> (Tone, &'static str) {
    match (entry.direction, entry.state) {
        (Direction::Sent, SendState::Done) => (Tone::Good, "files-done"),
        (Direction::Sent, SendState::Failed) => (Tone::Bad, "files-failed"),
        (Direction::Sent, SendState::Unknown) => (Tone::Unknown, "fhist-unsure"),
        (Direction::Received, SendState::Done) => (Tone::Good, "fhist-received"),
        (Direction::Received, SendState::Failed) => (Tone::Bad, "files-not-received"),
        (Direction::Sent | Direction::Received, SendState::Canceled) => (Tone::Plain, "files-canceled"),
        _ => (Tone::Unknown, "files-unknown"),
    }
}

/// All that is known about an entry in one line.
fn line(i18n: &I18n, entry: &TaildropEntry, now: i64) -> String {
    let mut all = vec![i18n.t(state(entry).1)];
    let device = plain(&ping::short(&entry.device), LONGEST);
    let to_or_from = match entry.direction {
        Direction::Sent => Some("files-to"),
        Direction::Received => Some("files-from"),
        Direction::Unknown => None,
    };
    if let Some(id) = to_or_from.filter(|_| !device.is_empty()) {
        all.push(i18n.tf(id, &[("name", device.into())]));
    }
    if entry.size >= 0 {
        all.push(size(i18n, entry.size));
    }
    if entry.at > 0 {
        all.push(ago(i18n, now - entry.at));
    }
    all.join(" · ")
}

/// Sends it again, if the layer still has its file.
fn retry(entry: &TaildropEntry, account: &Account, sends: &[Send]) -> Option<Call> {
    let failed = |send: &&Send| matches!(send.state, SendState::Failed | SendState::Canceled);
    let send = sends.iter().find(|send| send.id == entry.id).filter(failed)?;
    (entry.direction == Direction::Sent).then(|| Call::TaildropRetry { id: account.id.clone(), send: send.id.clone() })
}

#[derive(Default)]
pub struct History {
    search: String,
    record: record::Record,
}

impl History {
    /// Returns a call that was clicked. `can` says whether it may be sent now.
    /// `exports` is not from here, so what became of an export is not lost
    /// with this page.
    pub fn ui(
        &mut self,
        ui: &mut Ui,
        cx: &Cx,
        (system, exports): (&System, &Exports),
        (account, taildrop): (&Account, &Taildrop),
        can: bool,
    ) -> Option<Call> {
        let t = Tokens::new(cx.theme);
        report(ui, &t, cx, exports); // also if another account is chosen now
        let connected = cx.view.link == Link::Connected;
        let shown = self.record.update(ui, cx, account, taildrop);
        let mut again = false;
        if !shown.problem.is_empty() {
            parts::notice(ui, &t, Tone::Bad, &cx.t("fhist-problem"), |ui| {
                short(ui, &t, cx.i18n, (&cx.t("fhist-info-title"), Tone::Bad), shown.problem, &cx.t("fhist-kept"));
            });
        } else if let Some(error) = shown.error {
            parts::notice(ui, &t, Tone::Warn, &cx.t("fhist-only-newest"), |ui| {
                error.show(ui, cx);
                again = ui.add_enabled(connected, parts::button(&t, &cx.t("files-retry"), false)).clicked();
            });
        } else if shown.waits {
            parts::waiting(ui, &cx.t("app-working"));
        } else if !connected {
            parts::status(ui, &t, Tone::Unknown, &cx.t("fhist-last-known"));
        }
        let entries = shown.entries;
        let mut call = None;
        if entries.is_empty() {
            if shown.problem.is_empty() && !shown.waits {
                parts::empty_state(ui, &t, Icon::File, &cx.t("fhist-none"), "", None);
            }
        } else {
            let found = search(&mut self.search, ui, &t, cx, (system, exports), &entries);
            if !found.is_empty() {
                let sends = &taildrop.sends;
                call = list(ui, &t, cx, &found, |entry| retry(entry, account, sends), can && connected);
            }
        }
        if again {
            self.record.again();
            ui.ctx().request_repaint();
        }
        call
    }
}

/// The search field and the export. Returns what was found.
fn search<'a>(
    search: &mut String,
    ui: &mut Ui,
    t: &Tokens,
    cx: &Cx,
    (system, exports): (&System, &Exports),
    entries: &'a [TaildropEntry],
) -> Vec<&'a TaildropEntry> {
    let field = TextEdit::singleline(search).hint_text(cx.t("fhist-search"));
    ui.add(field.desired_width(f32::INFINITY));
    let found = filter(entries, search);
    ui.add_space(4.0);
    let mut export = false;
    let info = ["fhist-info", "fhist-store", "fhist-export-info"].map(|id| cx.t(id)).join("\n");
    ui.horizontal(|ui| {
        let can = !found.is_empty() && !exports.is_running(What::History);
        export = ui.add_enabled(can, parts::button(t, &cx.t("fhist-export"), false)).clicked();
        parts::info(ui, t, cx.i18n, &cx.t("fhist-info-title"), &info);
    });
    if export {
        // All that is found, and not only the first rows.
        let bytes = csv::file(found.iter().copied());
        exports.start(What::History, (system.pick)(ui.ctx(), Pick::SaveCsv), bytes, found.len());
    }
    if found.is_empty() {
        let (title, clear) = (cx.t("devices-not-found"), cx.t("devices-clear"));
        if parts::empty_state(ui, t, Icon::File, &title, "", Some(clear.as_str())) {
            search.clear();
        }
    }
    found
}

/// Returns the call of the button that was clicked.
fn list(
    ui: &mut Ui,
    t: &Tokens,
    cx: &Cx,
    found: &[&TaildropEntry],
    retry: impl Fn(&TaildropEntry) -> Option<Call>,
    can: bool,
) -> Option<Call> {
    let (now, mut clicked) = (now(), None);
    parts::gap(ui);
    parts::card(ui, t, |ui| {
        for (n, entry) in found.iter().take(SHOWN_FILES).enumerate() {
            if n > 0 {
                ui.separator();
            }
            let button = |ui: &mut Ui| {
                if let Some(call) = retry(entry)
                    && ui.add_enabled(can, parts::button(t, &cx.t("files-retry"), false)).clicked()
                {
                    clicked = Some(call);
                }
            };
            let words = |ui: &mut Ui| {
                let file = plain(&entry.name, LONGEST);
                name(ui, t, &file);
                parts::status(ui, t, state(entry).0, &line(cx.i18n, entry, now));
                if !entry.error.is_empty() {
                    let (line, info) = reason_of(cx.i18n, &entry.reason, &entry.error);
                    short(ui, t, cx.i18n, (&file, Tone::Plain), &line, &info);
                }
            };
            ui.push_id((n, &entry.id), |ui| page::row(ui, button, words));
        }
        more(ui, cx, t, found.len());
    });
    clicked
}

/// What became of the last export. It stays until it is closed.
fn report(ui: &mut Ui, t: &Tokens, cx: &Cx, exports: &Exports) {
    let failed = |why: String| (Tone::Bad, cx.i18n.tf("fhist-failed", &[("reason", why.into())]));
    let (tone, text) = match exports.of(What::History) {
        None | Some(Export::Choosing | Export::Writing | Export::Backup(..) | Export::Refused(_)) => return,
        Some(Export::Saved(path, rows)) => {
            let args = [("count", rows.into()), ("path", path.display().to_string().into())];
            (Tone::Good, cx.i18n.tf("fhist-saved", &args))
        }
        Some(Export::NoDialog) => failed(cx.t("files-no-dialog")),
        Some(Export::Failed(why)) => failed(why),
    };
    let close = |ui: &mut Ui| ui.add(parts::button(t, &cx.t("app-dismiss"), false)).clicked();
    if parts::notice(ui, t, tone, &text, close) {
        exports.forget(What::History);
    }
    ui.add_space(8.0);
}

#[cfg(test)]
mod tests;
