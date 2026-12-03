//! The logs of a tailnet: who has changed what, and which connections there
//! were. They are only read after a click, and only the last answer is kept.

use eframe::egui::{Id, Label, RichText, TextEdit, Ui};
use serde::de::DeserializeOwned;
use tailsocks_backend::Call;
use tailsocks_backend::protocol::admin::Profile;
use tailsocks_backend::protocol::admin_pages::{AuditLog, Event, Flow, FlowLog, LogParams, Logged};

use super::super::device::{now, size};
use super::super::nodes;
use super::super::settings::rows::{self, Words};
use super::asked::Asked;
use super::lists::{Entry, text_width};
use super::text;
use crate::design::parts::{self, Row};
use crate::design::{Icon, Tokens, Tone};
use crate::i18n::I18n;
use crate::ui::Cx;

mod words;

use words::{change_line, event_name, flow_kind, protocol, word};

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq)]
enum Page {
    #[default]
    Audit,
    Flows,
}

const HOUR: i64 = 3600;
/// What can be chosen, in seconds. The last one is the layer's limit.
const AUDIT: [i64; 4] = [HOUR, 24 * HOUR, 7 * 24 * HOUR, 30 * 24 * HOUR];
const FLOWS: [i64; 4] = [300, HOUR, 6 * HOUR, 24 * HOUR];

pub struct Screen {
    page: Page,
    audit: Log<AuditLog>,
    flows: Log<FlowLog>,
    actor: String,
    target: String,
    event: String,
}

impl Default for Screen {
    fn default() -> Screen {
        Screen {
            page: Page::Audit,
            audit: Log::new(AUDIT[1]),
            flows: Log::new(FLOWS[0]),
            actor: String::new(),
            target: String::new(),
            event: String::new(),
        }
    }
}

trait Answer: DeserializeOwned {
    fn log(&self) -> Logged;
    fn call(params: LogParams) -> Call;
}

impl Answer for AuditLog {
    fn log(&self) -> Logged {
        self.log
    }

    fn call(params: LogParams) -> Call {
        Call::AdminAuditLog(params)
    }
}

impl Answer for FlowLog {
    fn log(&self) -> Logged {
        self.log
    }

    fn call(params: LogParams) -> Call {
        Call::AdminFlowLog(params)
    }
}

struct Log<T> {
    seconds: i64,
    answer: Asked<T>,
    /// What was asked for, also if the answer has only a part of it.
    asked: LogParams,
    /// The question of the answer that is shown.
    shown: LogParams,
    /// The number of the entry that is shown.
    open: Option<usize>,
}

impl<T: Answer> Log<T> {
    fn new(seconds: i64) -> Log<T> {
        let (asked, shown) = (LogParams::default(), LogParams::default());
        Log { seconds, answer: Asked::default(), asked, shown, open: None }
    }

    fn ask(&mut self, ui: &Ui, cx: &Cx, params: LogParams) {
        if self.answer.ask(ui, cx, T::call(params.clone())) {
            self.asked = params;
        }
    }

    /// What can still be read of the range that the answer is a part of.
    fn rest(&self) -> Option<LogParams> {
        let from = self.answer.data.as_ref()?.log().from;
        (from > self.shown.from).then(|| LogParams { until: from, ..self.shown.clone() })
    }

    /// The period, the fields of `more`, the button, and what was read.
    /// Returns whether the profile has to be looked at again.
    fn ui(&mut self, ui: &mut Ui, cx: &Cx, all: [i64; 4], more: impl FnOnce(&mut parts::Group) -> LogParams) -> bool {
        let t = Tokens::new(cx.theme);
        let about_profile = self.answer.update();
        if about_profile.is_some() && !self.answer.has_failed() {
            (self.shown, self.open) = (self.asked.clone(), None);
        }
        let params = rows::group(ui, cx, "", false, |group| {
            let all = all.map(|seconds| (seconds, text::span_text(cx.i18n, seconds)));
            let words = Words::new(cx, "apages-log-period", &[]);
            if let Some(seconds) = group.choice(words.row(), &self.seconds, &all) {
                self.seconds = seconds;
            }
            let params = more(group);
            let line = if self.answer.is_busy() { cx.t("admin-loading") } else { String::new() };
            let words = Words::new(cx, "apages-log-read", &["apages-log-info"]).line(line);
            let words = words.blocked(rows::offline(cx));
            let clicked = group.button_if(self.answer.can_ask(cx), words.row(), &cx.t("apages-read")).clicked();
            clicked.then_some(params)
        });
        if let Some(params) = params {
            self.ask(ui, cx, LogParams { from: now() - self.seconds, ..params });
        }
        self.answer.show_error(ui, &t, cx);
        if let Some(data) = &self.answer.data {
            let log = data.log();
            let ago = |at: i64| text::ago(cx.i18n, at, now()).into();
            parts::hint(ui, &t, &cx.i18n.tf("apages-log-range", &[("from", ago(log.from)), ("until", ago(log.until))]));
            for (id, count) in [("admin-unread", log.unread), ("admin-cut", log.cut)] {
                if count > 0 {
                    let words = cx.i18n.tf(id, &[("count", i64::from(count).into())]);
                    parts::status(ui, &t, Tone::Warn, &words);
                }
            }
        }
        if let Some(rest) = self.rest() {
            parts::status(ui, &t, Tone::Info, &cx.t("apages-log-rest"));
            let older = cx.t("apages-log-older");
            if ui.add_enabled(self.answer.can_ask(cx), parts::button(&t, &older, false)).clicked() {
                self.ask(ui, cx, rest);
            }
        }
        about_profile == Some(true)
    }
}

impl Screen {
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, profile: &Profile, again: &mut bool) {
        let titles = [(Page::Audit, cx.t("apages-audit")), (Page::Flows, cx.t("apages-flows"))];
        let tabs =
            titles.each_ref().map(|(page, title)| parts::Tab { page: *page, title: title.as_str(), count: None });
        if let Some(page) = parts::tabs(ui, &Tokens::new(cx.theme), "admin logs", self.page, &tabs) {
            self.page = page;
            ui.ctx().request_repaint();
        }
        let params = LogParams { profile: profile.id.clone(), ..LogParams::default() };
        let Screen { actor, target, event, .. } = self;
        match self.page {
            Page::Audit => {
                *again |= self.audit.ui(ui, cx, AUDIT, |group| {
                    for (id, text) in [
                        ("apages-log-actor", &mut *actor),
                        ("apages-log-target", &mut *target),
                        ("apages-log-event", &mut *event),
                    ] {
                        let words = Words::new(cx, id, &[format!("{id}-info").as_str()]);
                        group.custom(words.row(), rows::FIELD, |ui| {
                            rows::field(ui, cx, id, TextEdit::singleline(text));
                        });
                    }
                    let [actor, target, event] = [&*actor, &*target, &*event].map(|text| text.trim().to_owned());
                    LogParams { actor, target, event, ..params }
                });
                let was = &self.audit.shown;
                let same = actor.trim() == was.actor && target.trim() == was.target && event.trim() == was.event;
                if self.audit.answer.data.is_some() && !same {
                    parts::status(ui, &Tokens::new(cx.theme), Tone::Info, &cx.t("apages-log-other"));
                }
                audit(ui, cx, &mut self.audit);
            }
            Page::Flows => {
                *again |= self.flows.ui(ui, cx, FLOWS, |_| params);
                flows(ui, cx, &mut self.flows);
            }
        }
    }
}

/// The rows of a log. A click opens one of them.
fn list(ui: &mut Ui, cx: &Cx, open: &mut Option<usize>, count: usize, row: impl Fn(usize) -> Line) {
    let t = Tokens::new(cx.theme);
    let now = now();
    let ago = |at: i64| text::ago(cx.i18n, at, now);
    // Two digits of any unit.
    let width = text_width(ui, &[ago(now - 59 * 60), ago(now - 23 * HOUR), ago(now - 30 * 24 * HOUR)]);
    nodes::rows(ui, &t, count, |ui, n, place| {
        let line = row(n);
        let state = ago(line.at);
        let entry = Entry {
            id: Id::unique(("admin log", n)),
            name: &line.name,
            columns: &line.columns,
            state: (if line.failed { Tone::Bad } else { Tone::Plain }, &state),
            state_width: width,
            chosen: None,
        };
        if entry.show(ui, &t, place) {
            *open = Some(n);
        }
    });
}

struct Line {
    name: String,
    columns: Vec<String>,
    at: i64,
    failed: bool,
}

/// The facts about one entry, and the button that closes it.
fn details(ui: &mut Ui, cx: &Cx, name: &str, facts: &[(&str, String)], open: &mut Option<usize>) {
    let t = Tokens::new(cx.theme);
    if ui.add(parts::button(&t, &cx.t("admin-back"), false)).clicked() {
        *open = None;
        ui.ctx().request_repaint();
    }
    parts::setting_group(ui, &t, cx.i18n, &text::short(name), |group| {
        for (id, line) in facts.iter().filter(|(_, line)| !line.is_empty()) {
            group.fact(Row::new(&cx.t(id)).state(Tone::Plain, line).info(line));
        }
    });
}

fn audit(ui: &mut Ui, cx: &Cx, log: &mut Log<AuditLog>) {
    let (t, i18n) = (Tokens::new(cx.theme), cx.i18n);
    let Some(data) = &log.answer.data else { return };
    if let Some(event) = log.open.and_then(|n| data.entries.get(n)) {
        let facts = [
            ("apages-log-time", event.local.clone()),
            ("apages-log-actor", with_kind(i18n, &event.actor, "actor", &event.actor_type)),
            ("apages-log-target", with_kind(i18n, &event.target, "target", &event.kind)),
            ("apages-log-property", word(i18n, "property", &event.property)),
            ("apages-log-origin", word(i18n, "origin", &event.origin)),
            ("apages-log-details", event.details.clone()),
        ];
        details(ui, cx, &event_name(i18n, event), &facts, &mut log.open);
        if !event.error.is_empty() {
            parts::status(ui, &t, Tone::Bad, &event.error);
        }
        changes(ui, &t, cx, event);
        return;
    }
    if data.entries.is_empty() {
        parts::empty_state(ui, &t, Icon::File, &cx.t("apages-audit-empty"), "", None);
    }
    list(ui, cx, &mut log.open, data.entries.len(), |n| {
        let event = &data.entries[n];
        let what = if event.target.is_empty() { word(i18n, "target", &event.kind) } else { event.target.clone() };
        let columns = vec![what, event.actor.clone(), event.local.clone()];
        Line { name: event_name(i18n, event), columns, at: event.at, failed: !event.error.is_empty() }
    });
}

fn with_kind(i18n: &I18n, name: &str, group: &str, kind: &str) -> String {
    nodes::join(&[name.to_owned(), word(i18n, group, kind)])
}

fn changes(ui: &mut Ui, t: &Tokens, cx: &Cx, event: &Event) {
    if event.changes.is_empty() && event.cut == 0 {
        return;
    }
    parts::card(ui, t, |ui| {
        parts::title(ui, t, &cx.t("apages-log-changes"));
        for change in &event.changes {
            ui.add(Label::new(RichText::new(change_line(change)).monospace()).wrap());
        }
        if event.cut > 0 {
            let words = cx.i18n.tf("admin-cut", &[("count", i64::from(event.cut).into())]);
            parts::status(ui, t, Tone::Warn, &words);
        }
    });
}

fn traffic(i18n: &I18n, flow: &Flow) -> String {
    let bytes = |count: u64| size(i18n, i64::try_from(count).unwrap_or(i64::MAX));
    format!("↑ {} ↓ {}", bytes(flow.sent), bytes(flow.got))
}

fn flows(ui: &mut Ui, cx: &Cx, log: &mut Log<FlowLog>) {
    let (t, i18n) = (Tokens::new(cx.theme), cx.i18n);
    let Some(data) = &log.answer.data else { return };
    if data.collecting != Some(true) {
        let id = if data.collecting.is_none() { "apages-flows-unknown" } else { "apages-flows-off" };
        parts::status(ui, &t, Tone::Unknown, &cx.t(id));
    }
    let name = |flow: &Flow| format!("{} → {}", flow.src, flow.dst);
    if let Some(flow) = log.open.and_then(|n| data.flows.get(n)) {
        let facts = [
            ("apages-log-time", flow.local.clone()),
            ("apages-flow-from", flow.src.clone()),
            ("apages-flow-to", flow.dst.clone()),
            ("apages-flow-device", flow.device.clone()),
            ("apages-flow-kind", flow_kind(i18n, &flow.kind)),
            ("apages-flow-protocol", protocol(flow.proto)),
            ("apages-flow-traffic", traffic(i18n, flow)),
        ];
        details(ui, cx, &name(flow), &facts, &mut log.open);
        return;
    }
    if data.flows.is_empty() && data.collecting == Some(true) {
        parts::empty_state(ui, &t, Icon::File, &cx.t("apages-flows-empty"), "", None);
    } else if data.flows.is_empty() {
        parts::hint(ui, &t, &cx.t("apages-flows-none"));
    }
    list(ui, cx, &mut log.open, data.flows.len(), |n| {
        let flow = &data.flows[n];
        let columns = vec![flow.device.clone(), flow_kind(i18n, &flow.kind), traffic(i18n, flow)];
        Line { name: name(flow), columns, at: flow.at, failed: false }
    });
}

#[cfg(test)]
mod tests {
    use serde_json::{Value, json};

    use super::super::super::nodes::testing::{Window, account};
    use super::*;

    fn run(window: &mut Window, screen: &mut Screen, clicks: &[&str]) {
        let profile = Profile { id: "p1".into(), ..Profile::default() };
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx, &profile, &mut false);
        window.settle(&mut draw);
        for click in clicks {
            window.click_named(click, &mut draw);
        }
    }

    fn opened(page: Page, answers: Vec<Value>) -> (Window, Screen) {
        let mut window = Window::new(vec![account(0)]);
        window.size = eframe::egui::vec2(900.0, 1400.0);
        *window.fake.answers.lock().unwrap() = answers.into_iter().map(Ok).collect();
        let mut screen = Screen { page, ..Screen::default() };
        run(&mut window, &mut screen, &[]);
        (window, screen)
    }

    fn asked(window: &Window) -> Vec<LogParams> {
        let calls = window.fake.calls.lock().unwrap();
        let params = |call: &Call| match call {
            Call::AdminAuditLog(params) | Call::AdminFlowLog(params) => params.clone(),
            _ => panic!("another call"),
        };
        calls.iter().map(params).collect()
    }

    fn event() -> Value {
        json!({"at": now() - 120, "local": "2026-01-02 03:04:05", "origin": "ADMIN_CONSOLE", "actor": "me@example.com",
            "actor_type": "USER", "action": "UPDATE", "type": "NODE", "target": "nas", "property": "MACHINE_NAME",
            "details": "the details", "error": "the reason", "cut": 3, "changes": [
                {"path": "a.b", "before": "1", "after": "2"}, {"after": "added"}, {"before": "gone"}]})
    }

    #[test]
    fn it_is_only_read_after_a_click_and_goes_on_where_it_stopped() {
        for page in [Page::Audit, Page::Flows] {
            let answer = |from: i64, until: i64| json!({"log": {"from": from, "until": until}, "entries": [], "flows": [], "collecting": true});
            let (first, second) = (now() - 100, now() - 200);
            let start = now() - Screen::default().flows.seconds; // the shorter one
            let answers = vec![answer(first, now()), answer(second, first), answer(start - 100_000, second)];
            let (mut window, mut screen) = opened(page, answers);
            assert!(asked(&window).is_empty(), "{page:?}");
            (screen.actor, screen.event) = (" bob ".into(), "NODE.UPDATE".into());
            run(&mut window, &mut screen, &["Read: Read the log"]);
            assert!(window.shows("Only a part"), "{page:?}: {:?}", window.texts());
            run(&mut window, &mut screen, &["Older entries"]);
            run(&mut window, &mut screen, &["Older entries"]);
            assert!(!window.shows("Older entries"), "{page:?}: {:?}", window.texts());
            let all = asked(&window);
            assert_eq!(all.iter().map(|p| p.until).collect::<Vec<_>>(), [0, first, second], "{page:?}");
            assert!(all.iter().all(|p| p.from == all[0].from && p.profile == "p1"), "{all:?}");
            let actor = if page == Page::Audit { "bob" } else { "" };
            assert!(all.iter().all(|p| p.actor.trim() == actor && p.event.is_empty() == actor.is_empty()), "{all:?}");
        }
    }

    #[test]
    fn an_event_shows_all_of_its_texts_and_says_what_is_missing() {
        let log = json!({"from": now() - 3600, "until": now(), "unread": 2, "cut": 5});
        let (mut window, mut screen) = opened(Page::Audit, vec![json!({"log": log, "entries": [event()]})]);
        run(&mut window, &mut screen, &["Read: Read the log"]);
        for text in ["nas", "me@example.com", "could not be read: 2", "Not shown: 5"] {
            assert!(window.shows(text), "{text}: {:?}", window.texts());
        }
        screen.audit.open = Some(0);
        run(&mut window, &mut screen, &[]);
        for text in ["2026-01-02", "the details", "the reason", "a.b: 1 → 2", "+ added", "− gone", "Not shown: 3"] {
            assert!(window.shows(text), "{text}: {:?}", window.texts());
        }
        run(&mut window, &mut screen, &["Back to the list"]);
        assert_eq!(screen.audit.open, None);
    }

    #[test]
    fn no_flows_are_not_no_traffic_unless_they_are_collected() {
        for (collecting, text) in
            [(json!(true), "No connections"), (json!(false), "is off now"), (Value::Null, "can't tell")]
        {
            let log = json!({"from": now() - 300, "until": now()});
            let answer = json!({"log": log, "flows": [], "collecting": collecting});
            let (mut window, mut screen) = opened(Page::Flows, vec![answer]);
            run(&mut window, &mut screen, &["Read: Read the log"]);
            assert!(window.shows(text), "{text}: {:?}", window.texts());
            assert_eq!(window.shows("No connections"), collecting == json!(true), "{:?}", window.texts());
        }
    }

    #[test]
    fn it_fits() {
        let long = "long-text-".repeat(30);
        let flow = json!({"at": now(), "local": "2026-01-02 03:04:05", "device": long, "kind": "virtual", "proto": 6,
            "src": "[ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff]:65535", "dst": long, "sent": u64::MAX});
        let mut event = event();
        (event["target"], event["changes"][0]["after"]) = (json!(long), json!(long));
        let log = json!({"from": now() - 100, "until": now()});
        let profile = Profile::default();
        for (page, answer) in [
            (Page::Audit, json!({"log": log, "entries": [event]})),
            (Page::Flows, json!({"log": log, "flows": [flow]})),
        ] {
            for open in [None, Some(0)] {
                for (at, mut window) in Window::all(&[account(0)]) {
                    let mut screen = Screen { page, ..Screen::default() };
                    screen.audit.answer.data = serde_json::from_value(answer.clone()).ok();
                    screen.flows.answer.data = serde_json::from_value(answer.clone()).ok();
                    (screen.audit.open, screen.flows.open) = (open, open);
                    let at = format!("{at}, {page:?}, {open:?}");
                    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx, &profile, &mut false);
                    window.settle(&mut draw);
                    window.assert_readable(&at);
                    window.walk(&at, &mut draw);
                }
            }
        }
    }
}
