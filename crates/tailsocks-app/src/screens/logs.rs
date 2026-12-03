//! The logs: reading them in parts, searching, copying and saving. Only the
//! layer reads the files, and it has already hidden keys and passwords.

use std::path::PathBuf;
use std::time::{Duration, Instant};

use eframe::egui::{self, Button, Label, RichText, ScrollArea, TextEdit, TextStyle, Ui};
use tailsocks_backend::diagnostics::LogPos;
use tailsocks_backend::{Call, Link};

use self::buffer::{Buffer, Filter, Least, Level, Selection, short};
use self::nothing::nothing;
use self::save::{Save, parse};
use super::page;
use crate::design::parts::{self, Row};
use crate::design::{Tokens, Tone};
use crate::errors::Failure;
use crate::ui::{Cx, Job};

mod buffer;
mod nothing;
mod save;

/// Of the list of lines, also in a window that is too low for it.
const LEAST_HEIGHT: f32 = 160.0;
/// The search of the logs is at most this wide.
const SEARCH: f32 = 320.0;
/// Between two readings of a log that grows all the time. Otherwise the layer
/// answers once there is something new.
const PAUSE: Duration = Duration::from_secs(1);
const PAUSE_AFTER_ERROR: Duration = Duration::from_secs(5);

enum Asked {
    Newest,
    Older,
    Newer,
}

pub struct Section {
    /// The account whose log is shown. Empty is the layer's.
    id: String,
    /// The user chose this log. Otherwise it is the one of the account that
    /// the app shows: that is where the reason is if it does not connect.
    chosen: bool,
    buffer: Option<Buffer>,
    job: Option<(Asked, Job)>,
    /// No question for something newer before.
    not_before: Option<Instant>,
    error: Failure,
    paused: bool,
    filter: Filter,
    /// Made from this filter, `hide` and version of the buffer.
    shown: Vec<usize>,
    shown_for: (Filter, bool, u64),
    selection: Selection,
    /// Without private data: here, in the search, and in copies and files.
    hide: bool,
    save: Option<Save>,
}

impl Default for Section {
    fn default() -> Section {
        Section {
            id: String::new(),
            chosen: false,
            buffer: None,
            job: None,
            not_before: None,
            error: Failure::default(),
            paused: false,
            filter: Filter::default(),
            shown: Vec::new(),
            shown_for: Default::default(),
            selection: Selection::default(),
            hide: true,
            save: None,
        }
    }
}

impl Section {
    /// Each time the page opens, what is shown and given away is safe again.
    pub fn opened(&mut self) {
        self.hide = true;
    }

    /// Shows the log of the chosen account, until the user chooses one.
    pub fn follow_account(&mut self) {
        self.chosen = false;
    }

    #[cfg(test)]
    pub fn choose_service(&mut self) {
        self.choose(String::new());
        self.chosen = true;
    }

    #[cfg(test)]
    pub fn id(&self) -> &str {
        &self.id
    }

    #[cfg(test)]
    pub fn show_private(&mut self) {
        self.hide = false;
    }

    #[cfg(test)]
    pub fn hides_private(&self) -> bool {
        self.hide
    }

    #[cfg(test)]
    pub fn search(&mut self, text: &str) {
        self.filter.search = text.into();
    }

    /// The first answer about this log never comes.
    #[cfg(test)]
    pub fn waiting(id: &str) -> Section {
        Section { id: id.into(), job: Some((Asked::Newest, Job::default())), ..Section::default() }
    }

    fn choose(&mut self, id: String) {
        // An answer that is still on its way is for the other log.
        let (chosen, filter) = (self.chosen, std::mem::take(&mut self.filter));
        *self = Section { id, chosen, filter, hide: self.hide, ..Section::default() };
    }

    /// Which log is shown, as long as the user has not chosen one that exists.
    fn follow(&mut self, cx: &Cx) {
        let accounts = &cx.view.snapshot.accounts;
        if !self.id.is_empty() && !accounts.iter().any(|a| a.id == self.id) {
            self.chosen = false; // it was removed
        }
        if !self.chosen {
            let id = cx.account().or(accounts.first()).map(|a| a.id.clone()).unwrap_or_default();
            if id != self.id {
                self.choose(id);
            }
        }
    }

    /// Takes an answer and asks for more if it is time.
    fn update(&mut self, ui: &Ui, cx: &Cx, now: Instant) {
        if let Some((asked, result)) = self.job.as_ref().and_then(|(asked, job)| Some((asked, job.take()?))) {
            match (asked, parse(result), &mut self.buffer) {
                (_, Err(e), _) => {
                    self.error = e;
                    self.not_before = Some(now + PAUSE_AFTER_ERROR);
                }
                (Asked::Older, Ok(part), Some(buffer)) => {
                    self.error.clear();
                    buffer.prepend(part);
                }
                // Reading goes on from the same place when the pause ends.
                (Asked::Newer, Ok(_), Some(_)) if self.paused => {}
                (Asked::Newer, Ok(part), Some(buffer)) => {
                    self.error.clear();
                    self.not_before = if part.more && !part.gap { None } else { Some(now + PAUSE) };
                    buffer.newer(part);
                }
                (_, Ok(part), _) => {
                    self.error.clear();
                    let version = self.buffer.as_ref().map_or(0, |b| b.version);
                    self.buffer = Some(Buffer::newest(part, false, version));
                }
            }
            self.job = None;
        }
        if self.job.is_some() || cx.view.link != Link::Connected || (self.paused && self.buffer.is_some()) {
            return;
        }
        if let Some(wait) = self.not_before.and_then(|t| t.checked_duration_since(now)).filter(|w| !w.is_zero()) {
            ui.ctx().request_repaint_after(wait);
            return;
        }
        match &self.buffer {
            None => self.ask(ui, cx, Asked::Newest, None, None),
            Some(buffer) => {
                let end = buffer.end.clone();
                self.ask(ui, cx, Asked::Newer, None, Some(end));
            }
        }
    }

    fn ask(&mut self, ui: &Ui, cx: &Cx, asked: Asked, before: Option<LogPos>, after: Option<LogPos>) {
        let wait = after.is_some();
        self.job = Some((asked, cx.call(ui, Call::Logs { id: self.id.clone(), before, after, wait })));
    }

    /// This may replace a question for something newer, which then comes again.
    fn load_older(&mut self, ui: &Ui, cx: &Cx) {
        let start = self.buffer.as_ref().and_then(Buffer::start);
        self.ask(ui, cx, Asked::Older, start, None);
    }

    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx) {
        self.follow(cx);
        self.update(ui, cx, Instant::now());
        if crate::design::layout::Class::of_ui(ui) >= crate::design::layout::Class::Wide {
            // One toolbar: which lines at the left, what to do with them next.
            ui.horizontal(|ui| {
                self.filters(ui, cx);
                ui.add_space(8.0);
                self.controls(ui, cx);
            });
        } else {
            self.filters(ui, cx);
            self.controls(ui, cx);
        }
        self.save_ui(ui, cx);
        self.problems(ui, cx);
        self.refilter();
        self.lines(ui, cx);
    }

    /// After another search or level, what was selected may not be in the
    /// list any more, so then nothing is.
    fn refilter(&mut self) {
        let Some(buffer) = &self.buffer else { return self.shown.clear() };
        // Without a search, `hide` changes only the texts.
        let searches = !self.filter.search.trim().is_empty();
        let same = self.shown_for.0 == self.filter && (self.shown_for.1 == self.hide || !searches);
        if self.shown_for.2 != buffer.version || !same {
            self.shown = self.filter.find(&buffer.rows, self.hide);
            self.shown_for = (self.filter.clone(), self.hide, buffer.version);
        }
        if !same {
            self.selection = Selection::default();
        }
    }

    /// Which log and which lines, in one row. The search is not wider than
    /// [`SEARCH`], so the buttons after it stay close.
    fn filters(&mut self, ui: &mut Ui, cx: &Cx) {
        let (t, accounts) = (&Tokens::new(cx.theme), &cx.view.snapshot.accounts);
        let mut id = self.id.clone();
        let width = (ui.available_width() * 0.28).clamp(90.0, 170.0);
        ui.horizontal(|ui| {
            let name = accounts.iter().find(|a| a.id == id).map(|a| a.name.clone());
            let name = name.unwrap_or_else(|| cx.t("diag-log-service"));
            let list = parts::combo(t, "log", width).selected_text(&name).show_ui(ui, |ui| {
                ui.selectable_value(&mut id, String::new(), cx.t("diag-log-service"));
                for a in accounts {
                    ui.selectable_value(&mut id, a.id.clone(), &a.name);
                }
            });
            list.response.accessible_name(&name);
            let least = Least::ALL.iter().find(|(l, _)| *l == self.filter.least).map_or("", |(_, text)| text);
            let least = cx.t(least);
            let list = parts::combo(t, "level", width).selected_text(&least).show_ui(ui, |ui| {
                for (least, text) in Least::ALL {
                    ui.selectable_value(&mut self.filter.least, least, cx.t(text));
                }
            });
            list.response.accessible_name(&least);
            let search = TextEdit::singleline(&mut self.filter.search).hint_text(cx.t("diag-log-search"));
            ui.add(search.desired_width(ui.available_width().min(SEARCH)));
        });
        if id != self.id {
            self.chosen = true;
            self.choose(id);
        }
    }

    /// What can be done with the lines.
    fn controls(&mut self, ui: &mut Ui, cx: &Cx) {
        let t = &Tokens::new(cx.theme);
        ui.horizontal_wrapped(|ui| {
            let copy = if self.selection.0.is_some() { "diag-log-copy" } else { "diag-log-copy-all" };
            let some = self.buffer.as_ref().filter(|_| !self.shown.is_empty());
            let clicked = ui.add_enabled(some.is_some(), Button::new(cx.t(copy))).clicked();
            if let Some(buffer) = some.filter(|_| clicked) {
                ui.ctx().copy_text(self.selection.text(&buffer.rows, &self.shown, self.hide));
            }
            if ui.add_enabled(self.save.is_none(), Button::new(cx.t("diag-log-save"))).clicked() {
                self.save = Some(Save::new(&self.id));
            }
            let pause = if self.paused { "diag-log-continue" } else { "diag-log-pause" };
            if ui.add(parts::button(t, &cx.t(pause), self.paused)).clicked() {
                self.paused = !self.paused;
            }
            ui.add(parts::checkbox(t, &mut self.hide, &cx.t("diag-log-hide")));
            let about = ["diag-log-hide-hint", "diag-log-copy-hint", "diag-level-hint", "diag-log-many"];
            parts::info(ui, t, cx.i18n, &cx.t("diag-log-about"), &about.map(|id| cx.t(id)).join("\n"));
        });
        if !self.hide {
            page::words(ui, t, Tone::Warn, &cx.t("diag-log-not-hidden"));
        }
    }

    /// Whatever is shown may be incomplete or old.
    fn problems(&self, ui: &mut Ui, cx: &Cx) {
        let t = &Tokens::new(cx.theme);
        if !self.error.is_empty() {
            parts::setting_group(ui, t, cx.i18n, "", |group| {
                let (title, reason) = (cx.t("diag-log-failed"), self.error.reason(cx.i18n));
                group.fact(Row::new(&title).state(Tone::Bad, &reason).info(&cx.t("diag-log-again")));
            });
        }
        if self.buffer.as_ref().is_some_and(|buffer| buffer.gap) {
            page::words(ui, t, Tone::Warn, &cx.t("diag-log-gap"));
        }
        if self.buffer.is_some() && cx.view.link != Link::Connected {
            page::words(ui, t, Tone::Warn, &cx.t("diag-log-old"));
        }
    }

    fn save_ui(&mut self, ui: &mut Ui, cx: &Cx) {
        let Some(save) = &mut self.save else { return };
        save.poll();
        let (t, mut close) = (&Tokens::new(cx.theme), false);
        parts::card(ui, t, |ui| {
            ui.add(Label::new(cx.t("diag-save-path")).wrap());
            let path = TextEdit::singleline(&mut save.path).desired_width(f32::INFINITY);
            ui.add_enabled(save.running.is_none(), path);
            let path = PathBuf::from(save.path.trim());
            let exists = path.exists();
            if exists && save.result.is_none() {
                ui.add(parts::checkbox(t, &mut save.replace, &cx.t("diag-save-replace")));
            }
            ui.horizontal_wrapped(|ui| {
                let ready = path.is_absolute() && (!exists || save.replace) && save.running.is_none();
                let usable = ready && cx.view.link == Link::Connected && !matches!(save.result, Some(Ok(_)));
                if ui.add_enabled(usable, parts::button(t, &cx.t("diag-save"), true)).clicked() {
                    save.start(cx.backend, ui.ctx(), &self.id, self.hide, cx.t("diag-log-gap"));
                }
                close = ui.add_enabled(save.running.is_none(), Button::new(cx.t("diag-close"))).clicked();
                if save.running.is_some() {
                    ui.spinner();
                }
            });
            match &save.result {
                Some(Ok(path)) => {
                    let text = cx.i18n.tf("diag-saved", &[("path", path.as_str().into())]);
                    ui.add(Label::new(text).wrap());
                }
                Some(Err(e)) => e.show(ui, cx),
                None => {}
            }
        });
        if close {
            self.save = None;
        }
    }

    fn lines(&mut self, ui: &mut Ui, cx: &Cx) {
        let (t, connected) = (Tokens::new(cx.theme), cx.view.link == Link::Connected);
        let buffer = self.buffer.as_ref();
        let (loaded, older) = (buffer.map(|b| b.rows.len()), buffer.is_some_and(|b| b.older));
        let unfinished = buffer.is_some_and(|b| b.unfinished.is_some());
        let can_load = connected && !matches!(self.job, Some((Asked::Older, _)));
        let nothing = nothing(connected, !self.error.is_empty(), loaded, self.shown.len(), unfinished);
        if let Some(nothing) = nothing {
            if nothing.ui(ui, &t, cx) {
                self.filter = Filter::default();
            }
            let load = |ui: &mut Ui| ui.add_enabled(can_load, Button::new(cx.t("diag-log-older"))).clicked();
            if older && ui.vertical_centered(load).inner {
                self.load_older(ui, cx);
            }
            return;
        }
        let Some(buffer) = buffer else { return };
        let mut load = false;
        // The page around it scrolls too, but only in a very low window.
        let room = page::rest(ui, LEAST_HEIGHT);
        // show_rows needs exactly the height that each row then has.
        let height = row_height(ui);
        let spacing = ui.spacing_mut();
        spacing.item_spacing.y = 0.0;
        spacing.button_padding = egui::vec2(4.0, 0.0);
        spacing.interact_size.y = height;
        // Long lines have a bar too. Over the lines, it would cover the last
        // one, so here both bars take their own space on every system.
        spacing.scroll.floating = false;
        let bar = spacing.scroll.allocated_width();
        let mut clicked = None;
        let area = ScrollArea::both().id_salt(&self.id).auto_shrink(false).max_height(room);
        // This is without the bar, which is then still inside of `room`.
        let area = area.min_scrolled_height(room - bar).stick_to_bottom(!self.paused);
        let unfinished = buffer.unfinished.as_ref().map(|line| line.get(self.hide));
        // The first row may be the button for older ones.
        let first = usize::from(older);
        let count = first + self.shown.len() + usize::from(unfinished.is_some());
        area.show_rows(ui, height, count, |ui, visible| {
            for n in visible {
                let Some(n) = n.checked_sub(first) else {
                    let button = Button::new(cx.t("diag-log-older")).small().min_size([0.0, height].into());
                    load = ui.add_enabled(can_load, button).clicked();
                    continue;
                };
                let Some(row) = self.shown.get(n).and_then(|n| buffer.rows.get(*n)) else {
                    // It is not a line yet, so it cannot be selected.
                    let text = RichText::new(short(unfinished.unwrap_or_default())).monospace().weak();
                    ui.add_sized([0.0, height], Label::new(text).extend());
                    continue;
                };
                let mut text = RichText::new(short(row.line.get(self.hide))).monospace();
                match row.level {
                    Level::Error => text = text.color(t.tone(Tone::Bad)),
                    Level::Warning => text = text.color(t.tone(Tone::Warn)),
                    Level::Detail | Level::Other => {}
                }
                let button = Button::selectable(self.selection.has(row.id), text)
                    .wrap_mode(egui::TextWrapMode::Extend)
                    .min_size([0.0, height].into());
                if ui.add(button).clicked() {
                    clicked = Some((row.id, ui.input(|i| i.modifiers.shift)));
                }
            }
        });
        if let Some((id, extend)) = clicked {
            self.selection.click(id, extend);
        }
        if load {
            self.load_older(ui, cx);
        }
    }
}

/// For the list. The spacing of the rows must fit to it.
pub fn row_height(ui: &Ui) -> f32 {
    ui.text_style_height(&TextStyle::Monospace).ceil() + 4.0
}

#[cfg(test)]
mod tests {
    use std::sync::{Arc, Mutex};

    use serde_json::to_value;
    use tailsocks_backend::diagnostics::{LogLine, Logs};
    use tailsocks_backend::{Backend, Error, Fake, View};

    use super::buffer::tests::{line, part, pos, texts};
    use super::*;
    use crate::design::parts::testing::{self, SMALLEST, USUAL};
    use crate::i18n::I18n;
    use crate::ui::Page;

    /// Draws frames, at made-up times, and counts the questions.
    struct Window {
        ctx: egui::Context,
        fake: Arc<Fake>,
        section: Section,
        now: Instant,
        /// What the last frame drew, and what a screen reader got.
        seen: (String, String),
    }

    impl Window {
        fn frame(&mut self) -> usize {
            let backend: Arc<dyn Backend> = self.fake.clone();
            let (view, i18n) = (backend.view(), I18n::new(Some("en")));
            let theme = pinus_egui_kit::platform::appearance::native_preset().theme(true);
            let mut out = self.ctx.run_ui(egui::RawInput::default(), |ui| {
                let (mut account, mut page) = (None, Page::Diagnostics);
                let (account, page) = (&mut account, &mut page);
                let cx = Cx { backend: &backend, view: &view, i18n: &i18n, theme: &theme, account, page };
                self.section.update(ui, &cx, self.now);
                self.section.controls(ui, &cx);
                self.section.refilter();
                self.section.lines(ui, &cx);
            });
            out.textures_delta.clear(); // nothing is painted
            let drawn = |shape: &egui::Shape| match shape {
                egui::Shape::Text(text) => Some(text.galley.text().to_owned() + "\n"),
                _ => None,
            };
            let painted = out.shapes.iter().filter_map(|shape| drawn(&shape.shape)).collect();
            let heard = out.platform_output.accesskit_update.map(|update| format!("{:?}", update.nodes));
            self.seen = (painted, heard.unwrap_or_default());
            self.fake.calls.lock().unwrap().len()
        }

        fn answer(&self, part: Logs) {
            self.fake.answers.lock().unwrap().push(Ok(to_value(part).unwrap()));
        }
    }

    #[test]
    fn follows_without_asking_all_the_time_and_can_pause() {
        let view = Mutex::new(View { link: Link::Connected, ..View::default() });
        let fake = Arc::new(Fake { view, ..Fake::default() });
        let mut w = Window {
            ctx: egui::Context::default(),
            fake,
            section: Section::default(),
            now: Instant::now(),
            seen: Default::default(),
        };
        w.answer(part(0, 2));
        assert_eq!(w.frame(), 1);
        assert!(matches!(w.fake.calls.lock().unwrap()[0], Call::Logs { before: None, after: None, wait: false, .. }));
        w.answer(part(2, 3));
        assert_eq!(w.frame(), 2);
        {
            let calls = w.fake.calls.lock().unwrap();
            assert!(matches!(&calls[1], Call::Logs { after: Some(p), wait: true, .. } if *p == pos(2)));
        }
        for _ in 0..50 {
            assert_eq!(w.frame(), 2, "not again at once");
        }
        assert_eq!(texts(w.section.buffer.as_ref().unwrap()), ["0", "1", "2"]);

        // A pause also counts for an answer that is on its way.
        w.now += PAUSE;
        w.answer(part(3, 4));
        assert_eq!(w.frame(), 3);
        w.section.paused = true;
        w.now += PAUSE;
        for _ in 0..5 {
            assert_eq!(w.frame(), 3);
        }
        assert_eq!(w.section.buffer.as_ref().unwrap().end, pos(3));
        w.section.paused = false;
        w.answer(part(3, 5));
        assert_eq!(w.frame(), 4);
        w.frame();
        assert_eq!(texts(w.section.buffer.as_ref().unwrap()), ["0", "1", "2", "3", "4"]);

        // Another log begins anew. Without the layer nothing is asked.
        w.section.choose("a1".into());
        assert!(w.section.buffer.is_none() && w.section.hide);
        w.fake.view.lock().unwrap().link = Link::Stopped;
        assert_eq!(w.frame(), 4);
    }

    /// A line that is too long has a bar below all lines. With it, the list
    /// still follows the end and stays in the window.
    #[test]
    fn the_last_line_is_above_the_scroll_bar() {
        use pinus_egui_kit::theme::Preset;

        let backend: Arc<dyn Backend> = Arc::new(Fake::default());
        let view = View { link: Link::Connected, ..View::default() };
        // A part of the log that ends with a long line and then this one.
        let lines = |last: &str| {
            let short = (0..100).map(|n| line(&n.to_string()));
            let lines = short.chain([line(&"long ".repeat(100)), line(last)]).collect();
            Logs { lines, ..Logs::default() }
        };
        let presets = [Preset::Adwaita, Preset::Breeze, Preset::Fluent, Preset::Mac];
        for (preset, size) in presets.into_iter().flat_map(|preset| [SMALLEST, USUAL].map(|size| (preset, size))) {
            let mut window = testing::Window::new(preset, "en", size);
            let theme = preset.theme(true);
            let buffer = Some(Buffer::newest(lines("the first end"), false, 0));
            let mut section = Section { buffer, ..Section::default() };
            for last in ["the first end", "the second end"] {
                if last == "the second end" {
                    section.buffer.as_mut().unwrap().newer(lines(last));
                }
                for _ in 0..5 {
                    window.frame(vec![], |ui, _, i18n| {
                        let (mut account, mut page) = (None, Page::Diagnostics);
                        let (account, page) = (&mut account, &mut page);
                        let cx = Cx { backend: &backend, view: &view, i18n, theme: &theme, account, page };
                        // As in the app, the page around it scrolls too.
                        ScrollArea::vertical().id_salt("page").auto_shrink(false).show(ui, |ui| {
                            section.refilter();
                            section.lines(ui, &cx);
                        });
                    });
                }
                let at = format!("{preset:?}, {size:?}, {last}");
                let bars = window.heard.iter().filter(|node| node.role() == egui::Role::ScrollBar);
                let mut bars = bars.filter_map(|node| node.bounds());
                let bar = bars.find(|bar| bar.width() > bar.height()).unwrap_or_else(|| panic!("{at}: no bar"));
                let end = f64::from(window.place(last).bottom());
                assert!(end <= bar.y0 && bar.y0 - end < 12.0, "{at}: the line ends at {end}, the bar is {bar:?}");
                assert!(bar.y1 <= f64::from(size.y), "{at}: {bar:?}");
            }
        }
    }

    /// On the page, for a screen reader and in the search.
    #[test]
    fn private_data_is_hidden_until_the_user_wants_it() {
        let view = Mutex::new(View { link: Link::Connected, ..View::default() });
        let fake = Arc::new(Fake { view, ..Fake::default() });
        let mut w = Window {
            ctx: egui::Context::default(),
            fake,
            section: Section::default(),
            now: Instant::now(),
            seen: Default::default(),
        };
        w.ctx.enable_accesskit();
        let line = |text: &str, hidden: &str| LogLine { text: text.into(), hidden: hidden.into() };
        let lines = vec![line("login of ann@example.com", "login of [email]"), line("nothing private", "")];
        let unfinished = Some(line("and ben@example.com", "and [email]"));
        w.answer(Logs { lines, unfinished, ..Logs::default() });
        w.frame();
        w.section.paused = true;
        let all = |w: &mut Window| {
            (0..3).for_each(|_| _ = w.frame());
            w.seen.clone()
        };
        w.frame();
        for (hide, search, shown, not) in [
            (true, "", &["login of [email]", "and [email]", "nothing private"][..], &["@example.com"][..]),
            (true, "ann@", &[], &["@example.com", "login of"]),
            (false, "ann@", &["login of ann@example.com"], &["nothing private"]),
            (true, "ann@", &[], &["@example.com", "login of"]),
            (false, "", &["login of ann@example.com", "and ben@example.com"], &["[email]"]),
        ] {
            (w.section.hide, w.section.filter.search) = (hide, search.into());
            let (painted, heard) = all(&mut w);
            for seen in [&painted, &heard] {
                let at = format!("hide: {hide}, {search:?}: {seen:?}");
                assert!(shown.iter().all(|text| seen.contains(text)), "{at}");
                assert!(not.iter().all(|text| !seen.contains(text)), "{at}");
            }
        }
        // A selection stays if only the texts change.
        w.section.selection.click(1, false);
        w.section.hide = true;
        w.frame();
        assert!(w.section.selection.has(1));
    }

    #[test]
    fn shows_the_log_of_the_account_until_the_user_chooses() {
        let account = |id: &str| tailsocks_backend::Account { id: id.into(), ..Default::default() };
        let mut section = Section::default();
        let follow = |section: &mut Section, ids: &[&str], selected: Option<&str>| {
            let snapshot = tailsocks_backend::Snapshot {
                accounts: ids.iter().map(|id| account(id)).collect(),
                ..Default::default()
            };
            let (view, i18n) = (View { snapshot: snapshot.into(), ..View::default() }, I18n::new(Some("en")));
            let backend: Arc<dyn Backend> = Arc::new(Fake::default());
            let theme = pinus_egui_kit::platform::appearance::native_preset().theme(true);
            let (mut account, mut page) = (selected.map(str::to_owned), Page::Diagnostics);
            let (account, page) = (&mut account, &mut page);
            section.follow(&Cx { backend: &backend, view: &view, i18n: &i18n, theme: &theme, account, page });
            section.id.clone()
        };
        assert_eq!(follow(&mut section, &[], None), "", "without accounts it is the layer's");
        assert_eq!(follow(&mut section, &["a1", "a2"], None), "a1");
        assert_eq!(follow(&mut section, &["a1", "a2"], Some("a2")), "a2");
        section.chosen = true;
        section.choose(String::new());
        assert_eq!(follow(&mut section, &["a1", "a2"], Some("a2")), "", "the user chose the layer's");
        section.choose("a1".into());
        assert_eq!(follow(&mut section, &["a1", "a2"], Some("a2")), "a1");
        assert_eq!(follow(&mut section, &["a2"], Some("a2")), "a2", "it was removed");
    }

    #[test]
    fn an_error_is_shown_and_tried_again_later() {
        let view = Mutex::new(View { link: Link::Connected, ..View::default() });
        let failed = Error { reason_code: String::new(), code: "failed".into(), message: "the reason".into() };
        let fake = Arc::new(Fake { view, answers: Mutex::new(vec![Err(failed)]), ..Fake::default() });
        let mut w = Window {
            ctx: egui::Context::default(),
            fake,
            section: Section::default(),
            now: Instant::now(),
            seen: Default::default(),
        };
        assert_eq!(w.frame(), 1);
        assert_eq!(w.frame(), 1);
        assert_eq!(w.section.error.text, "the reason");
        w.now += PAUSE_AFTER_ERROR;
        w.answer(part(0, 1));
        assert_eq!(w.frame(), 2);
        w.frame();
        assert!(w.section.error.is_empty() && w.section.buffer.is_some());
    }
}
