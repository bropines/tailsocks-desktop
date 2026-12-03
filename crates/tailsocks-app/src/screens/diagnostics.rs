//! What is wrong: the warnings of tailscaled, the checks of the setup and a
//! report to copy. The logs and what is reachable (Serve and Funnel) have pages
//! of their own in the navigation, but this screen keeps their state, so that
//! nothing is lost on the way between pages.

use eframe::egui::{Align2, Frame, Id, Label, Modal, ScrollArea, TextEdit, TextStyle, Ui};
use serde::de::DeserializeOwned;
use serde_json::Value;
use tailsocks_backend::diagnostics::{Check, Checks, Report};
use tailsocks_backend::{Call, Error, Link};

use super::goto::Goto;
use super::nettests::Tests;
use super::{exposure, logs, page};
use crate::design::layout;
use crate::design::parts::{self, Row};
use crate::design::{Tokens, Tone};
use crate::errors::Failure;
use crate::i18n::I18n;
use crate::ui::{Cx, Job, Page};

mod lines;

pub(super) fn version() -> String {
    env!("CARGO_PKG_VERSION").to_owned()
}

/// A question with its last answer.
pub(super) struct Answer<T> {
    job: Option<Job>,
    pub(super) value: Option<T>,
    error: Option<Error>,
}

impl<T> Default for Answer<T> {
    fn default() -> Answer<T> {
        Answer { job: None, value: None, error: None }
    }
}

impl<T: DeserializeOwned> Answer<T> {
    pub(super) fn ask(&mut self, ui: &Ui, cx: &Cx, call: Call) {
        // An old answer must not look like the new one.
        *self = Answer { job: Some(cx.call(ui, call)), ..Answer::default() };
    }

    /// There is an answer, or one will come.
    pub(super) fn asked(&self) -> bool {
        self.job.is_some() || self.value.is_some() || self.failed()
    }

    pub(super) fn failed(&self) -> bool {
        self.error.is_some()
    }

    pub(super) fn poll(&mut self) {
        let Some(result) = self.job.as_ref().and_then(Job::take) else { return };
        self.job = None;
        match result.and_then(|value: Value| {
            serde_json::from_value(value).map_err(|e| Error {
                reason_code: String::new(),
                code: "client".into(),
                message: e.to_string(),
            })
        }) {
            Ok(value) => self.value = Some(value),
            Err(e) => self.error = Some(e),
        }
    }

    pub(super) fn show_error(&self, ui: &mut Ui, cx: &Cx) {
        let Some(e) = &self.error else { return };
        // This is what a layer from before the checks says.
        if e.code == "bad_request" {
            ui.add(Label::new(cx.t("diag-old-service")).wrap());
            return page::words(ui, &Tokens::new(cx.theme), Tone::Bad, &e.message);
        }
        Failure::from(e.clone()).show(ui, cx);
    }

    pub(super) fn can_ask(&self, cx: &Cx) -> bool {
        cx.view.link == Link::Connected && self.job.is_none()
    }

    /// What is said instead of the answer: its tone, a short line, and what
    /// else there is to say. `None` with an answer, and before any question.
    pub(super) fn line(&self, cx: &Cx) -> Option<(Tone, String, String)> {
        if cx.view.link != Link::Connected {
            return Some((Tone::Unknown, cx.t("diag-no-service"), cx.t("diag-needs-service")));
        }
        if self.job.is_some() {
            return Some((Tone::Busy, cx.t("app-working"), String::new()));
        }
        let e = self.error.as_ref()?;
        // This is what a layer from before the checks says.
        let more = if e.code == "bad_request" { cx.t("diag-old-service") } else { String::new() };
        Some((Tone::Bad, Failure::from(e.clone()).reason(cx.i18n), more))
    }
}

/// Lower comes first. Something new is not ok.
fn rank(check: &Check) -> u8 {
    match check.state.as_str() {
        "ok" => 2,
        "unknown" => 1,
        _ => 0,
    }
}

fn sorted(checks: &[Check]) -> Vec<&Check> {
    let mut all: Vec<_> = checks.iter().collect();
    all.sort_by_key(|c| rank(c));
    all
}

/// The text and what to do. Without a translation they are the layer's own.
pub(super) fn texts(i18n: &I18n, check: &Check) -> (String, String) {
    let args: Vec<_> = check.args.iter().map(|(name, value)| (name.as_str(), value.as_str().into())).collect();
    let translate = |id: String, own: &str| {
        if i18n.has(&id) { i18n.tf(&id, &args) } else { own.to_owned() }
    };
    let id = format!("diag-check-{}", check.code);
    (translate(id.clone(), &check.text), translate(id + "-advice", &check.advice))
}

#[derive(Clone, Copy, Debug, Default, PartialEq)]
pub enum Tab {
    #[default]
    State,
    Report,
}

#[derive(Default)]
pub struct Screen {
    pub tab: Tab,
    /// On the tab with the state.
    open: lines::Open,
    /// The last frame with this page. A gap means that it has just opened.
    drawn: Option<u64>,
    /// Run the checks as soon as it is possible.
    wanted: bool,
    checks: Answer<Checks>,
    report: Answer<Report>,
    logs: logs::Section,
    /// What is reachable, for [`Page::Serve`].
    exposure: exposure::Screen,
    /// The row of the state asked for [`Page::Serve`].
    to_serve: bool,
    /// The last frame with the page of the log, as `drawn`.
    logs_drawn: Option<u64>,
    tests: Tests,
}

impl Screen {
    /// Whether the settings of DNS were asked for. It is said once.
    pub fn take_settings(&mut self) -> bool {
        std::mem::take(&mut self.tests.dns.settings)
    }

    /// The log of the chosen account, also if the user has chosen another
    /// log before. See [`Page::Logs`].
    pub fn show_log_of_account(&mut self) {
        self.logs.follow_account();
    }

    /// Shows one of the pages of [`Tests`]. Nothing else is lost, as for the
    /// log.
    pub fn show_test(&mut self, to: Goto) {
        self.tests.show(to);
    }

    /// See [`Tests::part`].
    pub fn open_part(&self) -> &'static str {
        self.tests.part()
    }

    /// See [`exposure::Screen::open_part`]. For [`Page::Serve`].
    pub fn serve_part(&self) -> &'static str {
        self.exposure.open_part()
    }

    /// See [`Page::Logs`]: the page opens, or it is another page again.
    fn logs_update(&mut self, ui: &Ui) {
        let frame = ui.ctx().cumulative_frame_nr();
        if self.logs_drawn.is_none_or(|last| frame > last + 1) {
            self.logs.opened();
        }
        self.logs_drawn = Some(frame);
    }

    #[cfg(test)]
    pub fn logs_mut(&mut self) -> &mut logs::Section {
        &mut self.logs
    }

    #[cfg(test)]
    pub fn exposure_mut(&mut self) -> &mut exposure::Screen {
        &mut self.exposure
    }

    /// The setting that the settings should show, once.
    pub fn setting(&mut self) -> Option<&'static str> {
        self.exposure.setting.take()
    }

    fn update(&mut self, ui: &Ui, cx: &Cx) {
        let frame = ui.ctx().cumulative_frame_nr();
        if self.drawn.is_none_or(|last| frame > last + 1) {
            self.wanted = true;
        }
        self.drawn = Some(frame);
        self.checks.poll();
        self.report.poll();
        if cx.view.link != Link::Connected {
            self.checks = Answer::default(); // who knows what it is like now
            self.wanted = true;
        } else if self.wanted && self.checks.job.is_none() {
            self.wanted = false;
            self.checks.ask(ui, cx, Call::Check { client_version: version() });
        }
    }

    /// The header of [`Page::Serve`].
    pub fn serve_header(&mut self, ui: &mut Ui, cx: &mut Cx) {
        self.exposure.header(ui, cx);
    }

    pub fn serve_ui(&mut self, ui: &mut Ui, cx: &mut Cx) {
        self.exposure.ui(ui, cx);
    }

    /// The header of [`Page::Logs`]. The log is about one account, which it
    /// chooses itself, so there is no choice of an account here.
    pub fn logs_header(&mut self, ui: &mut Ui, cx: &mut Cx) {
        page::header(ui, cx, "diag-tab-logs", false, |_| {});
    }

    pub fn logs_ui(&mut self, ui: &mut Ui, cx: &mut Cx) {
        self.logs_update(ui);
        self.logs.ui(ui, cx);
    }

    pub fn header(&mut self, ui: &mut Ui, cx: &mut Cx) {
        if self.tests.header(ui, cx) {
            return;
        }
        // It is about all accounts.
        page::header(ui, cx, "diag-title", false, |_| {});
    }

    pub fn ui(&mut self, ui: &mut Ui, cx: &mut Cx) {
        if self.tests.ui(ui, cx) {
            return;
        }
        self.update(ui, cx);
        let t = Tokens::new(cx.theme);
        let titles = [(Tab::State, "diag-tab-state"), (Tab::Report, "diag-tab-report")];
        let titles = titles.map(|(page, title)| (page, cx.t(title)));
        let tabs = titles.each_ref().map(|(page, title)| parts::Tab { page: *page, title, count: None });
        self.tab = parts::tabs(ui, &t, "diagnostics", self.tab, &tabs).unwrap_or(self.tab);
        match self.tab {
            Tab::State => layout::page(ui, |ui| self.state(ui, cx, &t)),
            Tab::Report => layout::page(ui, |ui| layout::measure(ui, page::MEASURE, |ui| self.report_row(ui, cx, &t))),
        }
        self.report_window(ui, cx, &t);
        if std::mem::take(&mut self.to_serve) {
            *cx.page = Page::Serve;
            ui.ctx().request_repaint();
        }
    }

    /// The warnings and the checks, all of them as lines. From a wide page on,
    /// what is wrong is at the left and the checks, a long list of their own,
    /// are at the right. They do not depend on each other.
    fn state(&mut self, ui: &mut Ui, cx: &Cx, t: &Tokens) {
        let (accounts, connected) = (&cx.view.snapshot.accounts, cx.view.link == Link::Connected);
        let wrong = |me: &mut Screen, ui: &mut Ui| {
            let warnings = lines::warnings(cx.i18n, accounts, connected);
            if warnings.is_empty() {
                // Only a running tailscaled that answers can have any.
                let some_run = accounts.iter().any(|a| !a.state.is_empty());
                let line = cx.t(if some_run { "diag-warnings-none" } else { "diag-warnings-unknown" });
                let tone = if some_run && connected { Tone::Good } else { Tone::Unknown };
                parts::setting_group(ui, t, cx.i18n, "", |group| {
                    group.fact(Row::new(&cx.t("diag-warnings")).state(tone, &line));
                });
            } else {
                let title = if connected { "diag-warnings" } else { "diag-health-last-known" };
                parts::title(ui, t, &cx.t(title));
                me.open.draw(ui, t, cx.i18n, &warnings);
                ui.ctx().request_repaint_after_secs(60.0); // they say since when
            }
            parts::gap(ui);
            if parts::setting_group(ui, t, cx.i18n, "", |group| exposure::link(group, cx)) {
                me.to_serve = true;
            }
        };
        let checks = |me: &mut Screen, ui: &mut Ui| {
            me.checks_row(ui, cx, t);
            if let Some(Checks { checks }) = &me.checks.value {
                me.open.draw(ui, t, cx.i18n, &lines::checks(cx.i18n, accounts, checks));
            }
        };
        page::two(ui, self, wrong, checks);
        parts::gap(ui);
        self.tests.links(ui, t, cx);
    }

    fn checks_row(&mut self, ui: &mut Ui, cx: &Cx, t: &Tokens) {
        let found = || {
            let checks = self.checks.value.as_ref().map(|Checks { checks }| lines::summary(cx.i18n, checks));
            let (tone, line) = checks.unwrap_or_default();
            (tone, line, String::new())
        };
        let ((tone, line, more), mut again) = (self.checks.line(cx).unwrap_or_else(found), false);
        let info = [cx.t("diag-checks-hint"), more].join("\n");
        parts::setting_group(ui, t, cx.i18n, "", |group| {
            let title = cx.t("diag-checks");
            let row = Row::new(&title).state(tone, &line).info(&info);
            again = group.button_if(self.checks.can_ask(cx), row, &cx.t("diag-checks-again")).clicked();
        });
        if again {
            self.wanted = true;
            ui.ctx().request_repaint();
        }
    }

    fn report_row(&mut self, ui: &mut Ui, cx: &Cx, t: &Tokens) {
        let sent = || (Tone::Plain, cx.t("diag-report-line"), String::new());
        let ((tone, line, more), mut make) = (self.report.line(cx).unwrap_or_else(sent), false);
        let info = [cx.t("diag-report-hint"), more].join("\n");
        parts::setting_group(ui, t, cx.i18n, "", |group| {
            let title = cx.t("diag-report");
            let row = Row::new(&title).state(tone, &line).info(&info);
            make = group.button_if(self.report.can_ask(cx), row, &cx.t("diag-report-make")).clicked();
        });
        if make {
            self.report.ask(ui, cx, Call::Report { client_version: version() });
        }
    }

    /// Shows the whole report. Exactly this text is copied, and nothing else
    /// happens with it.
    fn report_window(&mut self, ui: &Ui, cx: &Cx, t: &Tokens) {
        let Some(Report { text }) = &self.report.value else { return };
        let mut close = false;
        let frame = Frame::popup(ui.style()).inner_margin(16.0);
        let screen = ui.ctx().content_rect().size();
        let modal = Modal::new(Id::unique("report")).frame(frame).show(ui.ctx(), |ui| {
            ui.set_width((screen.x - 80.0).min(800.0));
            ui.heading(cx.t("diag-report"));
            ui.add(Label::new(cx.t("diag-report-read")).wrap());
            ui.add_space(8.0);
            ScrollArea::vertical().max_height((screen.y - 220.0).max(100.0)).show(ui, |ui| {
                let mut shown = text.as_str(); // it cannot be edited
                let text = TextEdit::multiline(&mut shown).font(TextStyle::Monospace);
                ui.add(text.desired_width(f32::INFINITY).align(Align2::LEFT_TOP));
            });
            ui.add_space(8.0);
            match parts::answers(ui, t, &cx.t("diag-report-copy"), &cx.t("diag-close"), false) {
                Some(true) => ui.ctx().copy_text(text.clone()),
                Some(false) => close = true,
                None => {}
            }
        });
        if close || modal.should_close() {
            self.report = Answer::default();
        }
    }
}

#[cfg(test)]
mod tests {
    use std::sync::{Arc, Mutex};

    use serde_json::{json, to_value};
    use tailsocks_backend::{Backend, Fake, View};

    use super::super::nodes::testing::{Window as TestWindow, account as node_account};
    use super::*;
    use crate::ui::Page;

    fn check(state: &str, code: &str) -> Check {
        let args = [("port".to_owned(), "1055".to_owned()), ("process".to_owned(), "curl {$x}".to_owned())];
        let (text, advice) = ("Own text".into(), "Own advice".into());
        Check { state: state.into(), code: code.into(), args: args.into(), text, advice, ..Check::default() }
    }

    #[test]
    fn what_is_wrong_comes_first() {
        let checks =
            [check("ok", "a"), check("unknown", "b"), check("new", "c"), check("problem", "d"), check("ok", "e")];
        let codes: Vec<_> = sorted(&checks).iter().map(|c| c.code.as_str()).collect();
        assert_eq!(codes, ["c", "d", "b", "a", "e"]);
    }

    #[test]
    fn checks_are_translated_if_possible() {
        let i18n = I18n::new(Some("ru"));
        let (text, advice) = texts(&i18n, &check("problem", "port-busy"));
        assert!(text.contains("1055") && text.contains("curl {$x}") && !text.contains("Own"), "{text}");
        assert!(!advice.is_empty() && advice != "Own advice");
        for code in ["", "something-new", "a b"] {
            assert_eq!(texts(&i18n, &check("problem", code)), ("Own text".into(), "Own advice".into()));
        }
    }

    struct Window {
        ctx: egui::Context,
        fake: Arc<Fake>,
        screen: Screen,
        /// The page of the log is drawn instead of this one.
        logs: bool,
    }

    impl Window {
        fn new() -> Window {
            let view = Mutex::new(View { link: Link::Connected, ..View::default() });
            Window {
                ctx: egui::Context::default(),
                fake: Arc::new(Fake { view, ..Fake::default() }),
                screen: Screen::default(),
                logs: false,
            }
        }

        /// Draws this page or another one, and returns the calls so far.
        fn frame(&mut self, here: bool) -> Vec<Value> {
            let backend: Arc<dyn Backend> = self.fake.clone();
            let (view, i18n) = (backend.view(), I18n::new(Some("en")));
            let theme = pinus_egui_kit::platform::appearance::native_preset().theme(true);
            let mut out = self.ctx.run_ui(egui::RawInput::default(), |ui| {
                let (mut account, mut page) = (None, Page::Diagnostics);
                let (account, page) = (&mut account, &mut page);
                let mut cx = Cx { backend: &backend, view: &view, i18n: &i18n, theme: &theme, account, page };
                match (here, self.logs) {
                    (false, _) => {}
                    (true, false) => self.screen.ui(ui, &mut cx),
                    (true, true) => self.screen.logs_ui(ui, &mut cx),
                }
            });
            out.textures_delta.clear(); // nothing is painted
            self.fake.calls.lock().unwrap().iter().map(|c| to_value(c).unwrap()).collect()
        }
    }

    #[test]
    fn checks_run_when_the_page_opens_and_not_all_the_time() {
        let mut w = Window::new();
        let call = json!({"method": "diagnostics.check", "params": {"client_version": version()}});
        assert!(w.frame(false).is_empty());
        let answer = to_value(Checks { checks: vec![check("ok", "new")] }).unwrap();
        w.fake.answers.lock().unwrap().push(Ok(answer));
        for _ in 0..5 {
            assert_eq!(w.frame(true), std::slice::from_ref(&call));
        }
        assert_eq!(w.screen.checks.value.as_ref().unwrap().checks.len(), 1);

        // After a look at another page they run again.
        w.frame(false);
        let failed = Error { reason_code: String::new(), code: "bad_request".into(), message: "unknown method".into() };
        w.fake.answers.lock().unwrap().push(Err(failed));
        assert_eq!(w.frame(true), [call.clone(), call.clone()]);
        w.frame(true);
        assert!(w.screen.checks.value.is_none() && w.screen.checks.error.is_some(), "no old answer");

        // Without the layer nothing is known. Later they run again.
        w.fake.view.lock().unwrap().link = Link::Stopped;
        assert_eq!(w.frame(true).len(), 2);
        assert!(w.screen.checks.error.is_none());
        w.fake.view.lock().unwrap().link = Link::Connected;
        assert_eq!(w.frame(true).len(), 3);
    }

    /// The page of the log is its own: each time it opens, copies are again
    /// without private data.
    #[test]
    fn the_log_hides_private_data_again_when_its_page_opens() {
        let mut w = Window::new();
        w.logs = true;
        w.frame(true);
        w.screen.logs.show_private();
        w.frame(true);
        assert!(!w.screen.logs.hides_private(), "while it stays open");
        w.frame(false);
        w.frame(true);
        assert!(w.screen.logs.hides_private());
    }

    /// The right end of each text, and each row of the log, in the smallest
    /// window. The navigation takes 180 points of its 560.
    fn small(lang: &str, logs: bool, answer: Value) -> (Vec<(String, egui::Rect)>, f32) {
        fn add(shape: &egui::Shape, out: &mut Vec<(String, egui::Rect)>) {
            match shape {
                egui::Shape::Text(t) => out.push((t.galley.text().to_owned(), t.visual_bounding_rect())),
                egui::Shape::Vec(all) => all.iter().for_each(|s| add(s, out)),
                _ => {}
            }
        }
        let view = Mutex::new(View { link: Link::Connected, ..View::default() });
        let reply = move |call: &Call| match call {
            Call::Logs { after: Some(at), .. } => Some(Ok(json!({"lines": [], "start": at, "end": at}))),
            _ => Some(Ok(answer.clone())),
        };
        let fake = Arc::new(Fake { view, answer: Some(Box::new(reply)), ..Fake::default() });
        let backend: Arc<dyn Backend> = fake;
        let (view, i18n) = (backend.view(), I18n::new(Some(lang)));
        let theme = pinus_egui_kit::platform::appearance::native_preset().theme(true);
        let (ctx, mut screen) = (egui::Context::default(), Screen::default());
        // The app's own style, because its buttons are higher than egui's.
        pinus_egui_kit::style::apply(&ctx, &theme, &pinus_egui_kit::style::Options::default());
        let (mut texts, mut height) = (Vec::new(), 0.0);
        for _ in 0..4 {
            let screen_rect = Some(egui::Rect::from_min_size(egui::Pos2::ZERO, egui::vec2(364.0, 420.0)));
            let mut out = ctx.run_ui(egui::RawInput { screen_rect, ..Default::default() }, |ui| {
                let (mut account, mut page) = (None, Page::Diagnostics);
                let (account, page) = (&mut account, &mut page);
                height = logs::row_height(ui);
                let mut cx = Cx { backend: &backend, view: &view, i18n: &i18n, theme: &theme, account, page };
                if logs { screen.logs_ui(ui, &mut cx) } else { screen.ui(ui, &mut cx) }
            });
            out.textures_delta.clear(); // nothing is painted
            texts.clear();
            out.shapes.iter().for_each(|s| add(&s.shape, &mut texts));
        }
        (texts, height)
    }

    /// Long problems, many warnings and all checks, and then none of them.
    #[test]
    fn the_state_and_the_report_fit_and_have_no_long_texts() {
        let mut bad = node_account(2);
        (bad.name, bad.problem) = ("A very long name of an account ".repeat(4), "a long reason ".repeat(12));
        let health = |n: usize| tailsocks_backend::diagnostics::Health {
            code: format!("new-{n}"),
            title: format!("{n}. {}", "A long title ".repeat(9)),
            text: "And much more to say about it. ".repeat(9),
            ..Default::default()
        };
        bad.health = (0..12).map(health).collect();
        let checks: Vec<_> = ["ok", "problem", "unknown"].iter().map(|state| check(state, "port-busy")).collect();
        for (account, checks) in [(bad, checks), (node_account(0), vec![])] {
            for (at, mut window) in TestWindow::all(std::slice::from_ref(&account)) {
                let answer = to_value(Checks { checks: checks.clone() }).unwrap();
                window.fake.answers.lock().unwrap().push(Ok(answer));
                let mut screen = Screen::default();
                let seen = window.walk(&at, &mut |ui, cx| screen.ui(ui, cx));
                for text in ["diag-tab-report", "diag-checks", "diag-checks-again"].map(|id| window.i18n.t(id)) {
                    assert!(seen.contains(&text), "{at}: no {text:?} in {seen:?}");
                }
                assert!(seen.iter().any(|text| text.contains(&account.problem)), "{at}: {seen:?}");
                assert!(!seen.iter().any(|text| text.contains("much more")), "{at}: it is in the details");
                screen.tab = Tab::Report;
                let seen = window.walk(&at, &mut |ui, cx| screen.ui(ui, cx));
                assert!(seen.contains(&window.i18n.t("diag-report-make")), "{at}: {seen:?}");
            }
        }
    }

    #[test]
    fn a_click_shows_all_of_a_warning() {
        let mut window = TestWindow::new(vec![node_account(0)]);
        window.change(|a| a.problem = "the port is busy".into());
        let mut screen = Screen::default();
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
        window.settle(&mut draw);
        assert!(window.shows("Personal: the port is busy") && !window.texts().contains(&"the port is busy"));
        window.click("Personal: the port is busy", &mut draw);
        assert!(window.texts().contains(&"the port is busy"), "{:?}", window.texts());
    }

    /// The log has all that is left of the window, and if there is no line, the
    /// page says why.
    #[test]
    fn the_log_shows_its_lines_or_says_why_there_are_none() {
        let place = json!({"file": "f", "offset": 1});
        let log = |count: usize| {
            let lines: Vec<_> = (0..count).map(|n| json!({"text": format!("row {n}")})).collect();
            Ok(json!({"lines": lines, "start": place, "end": place, "more": count > 0}))
        };
        let failed =
            Err(Error { reason_code: String::new(), code: "failed".into(), message: "the reason ".repeat(30) });
        let run = |window: &mut TestWindow, answer: Option<Result<Value, Error>>, link: Link, at: &str| {
            window.fake.view.lock().unwrap().link = link;
            let mut screen = Screen::default();
            if answer.is_none() {
                screen.logs = logs::Section::waiting("a1");
            }
            let reply = move |call: &Call| match call {
                Call::Logs { after: Some(at), .. } => Some(Ok(json!({"lines": [], "start": at, "end": at}))),
                Call::Logs { .. } => answer.clone(),
                _ => Some(Ok(json!({"checks": []}))),
            };
            Arc::get_mut(&mut window.fake).expect("it is new").answer = Some(Box::new(reply));
            window.settle(&mut |ui, cx| screen.logs_ui(ui, cx));
            window.assert_readable(at);
            screen
        };
        for (at, mut window) in TestWindow::all(&[node_account(0)]) {
            let mut screen = run(&mut window, Some(log(100)), Link::Connected, &at);
            let rows = window.texts().iter().filter(|text| text.starts_with("row ")).count();
            assert!(rows >= 8 && window.shows("row 99"), "{at}: {rows} rows");
            screen.logs.search("nothing like this");
            window.settle(&mut |ui, cx| screen.logs_ui(ui, cx));
            window.assert_readable(&at);
            let (hidden, reset) = (window.i18n.t("diag-log-filtered"), window.i18n.t("diag-log-reset"));
            assert!(window.shows(&hidden) && !window.shows("row 99"), "{at}: {:?}", window.texts());
            window.click(&reset, &mut |ui, cx| screen.logs_ui(ui, cx));
            assert!(window.shows("row 99"), "{at}: {:?}", window.texts());
        }
        for (answer, link, why) in [
            (Some(log(0)), Link::Connected, "diag-log-empty"),
            (None, Link::Connected, "diag-log-loading"),
            (None, Link::Stopped, "diag-log-no-layer"),
            (Some(failed), Link::Connected, "diag-log-failed"),
        ] {
            for (at, mut window) in TestWindow::all(&[node_account(0)]) {
                run(&mut window, answer.clone(), link.clone(), &at);
                assert!(window.shows(&window.i18n.t(why)), "{at}: no {why} in {:?}", window.texts());
                assert_eq!(window.shows("the reason"), why == "diag-log-failed", "{at}");
            }
        }
    }

    #[test]
    fn nothing_is_cut_off_in_the_smallest_window() {
        let busy = to_value(Checks { checks: vec![check("problem", "port-busy")] }).unwrap();
        let lines: Vec<_> = (0..100).map(|n| json!({"text": format!("row {n}")})).collect();
        let place = json!({"file": "f", "offset": 1});
        let log = json!({"lines": lines, "start": place, "end": place, "more": true});
        for lang in ["en", "ru"] {
            for (logs, answer) in [(false, &busy), (true, &log)] {
                let (texts, _) = small(lang, logs, answer.clone());
                assert!(texts.len() > 5, "{texts:?}");
                for (text, rect) in texts.into_iter().filter(|(text, _)| !text.trim().is_empty()) {
                    assert!(rect.right() <= 364.0, "{lang}: {text:?} ends at {}", rect.right());
                }
            }
            // show_rows calculates with this height, so the rows must have it.
            let (rows, height) = small(lang, true, log.clone());
            let rows: Vec<_> = rows.iter().filter(|(text, _)| text.starts_with("row ")).collect();
            assert!(rows.len() > 5 && rows.last().is_some_and(|(text, _)| text == "row 99"), "{rows:?}");
            for pair in rows.windows(2) {
                let step = pair[1].1.top() - pair[0].1.top();
                assert!((step - height).abs() < 1.0, "the rows are {step} high, not {height}");
            }
        }
    }
}
