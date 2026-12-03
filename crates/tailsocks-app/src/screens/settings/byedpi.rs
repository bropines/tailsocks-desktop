//! ByeDPI for the connection to the control server: whether it is on, its
//! program, and its flags. What is changed is saved together, because each
//! change restarts the account.

use eframe::egui::{Context, TextEdit, Ui};
use tailsocks_backend::protocol::Options;
use tailsocks_backend::{Account, Call, Link};

use super::super::page;
use super::edit::Action;
use super::rows::{self, Unsaved, Words};
use crate::design::Tone;
use crate::design::parts::Group;
use crate::i18n::I18n;
use crate::ui::Cx;

/// The built-in profile, which is Android's. The layer has it too.
const FLAGS: &str = "-o1 -a1 -r-5+se";

#[derive(Clone, PartialEq)]
struct Draft {
    on: bool,
    program: String,
    flags: String,
    no_ipv6: bool,
}

impl Draft {
    fn saved(o: &Options) -> Draft {
        Draft {
            on: o.byedpi,
            program: o.byedpi_program.clone(),
            flags: o.byedpi_flags.clone(),
            no_ipv6: o.byedpi_no_ipv6,
        }
    }

    /// What there is to save.
    fn change(&self, id: &str, saved: &Options) -> Option<Call> {
        let old = Draft::saved(saved);
        let text = |new: &str, old: &str| (new.trim() != old).then(|| new.trim().to_owned());
        let on = (self.on != old.on).then_some(self.on);
        let (program, flags) = (text(&self.program, &old.program), text(&self.flags, &old.flags));
        let no_ipv6 = (self.no_ipv6 != old.no_ipv6).then_some(self.no_ipv6);
        (on.is_some() || program.is_some() || flags.is_some() || no_ipv6.is_some()).then(|| Call::ByeDpi {
            id: id.into(),
            on,
            flags,
            no_ipv6,
            program,
        })
    }

    /// It has nothing to start.
    fn has_no_program(&self, bundled: bool) -> bool {
        !bundled && self.program.trim().is_empty()
    }

    /// Saving starts a program that only the user knows, and that did not run
    /// before.
    fn starts_unknown(&self, saved: &Options) -> bool {
        let program = self.program.trim();
        self.on && !program.is_empty() && (!saved.byedpi || program != saved.byedpi_program)
    }
}

/// What runs now, as the layer says it, and any original words for behind "i".
pub(crate) fn state(i18n: &I18n, account: &Account) -> (Tone, String, String) {
    let Some(now) = &account.byedpi else { return (Tone::Unknown, i18n.t("byedpi-old-layer"), String::new()) };
    let with = |tone, text, name, value: &str| (tone, i18n.tf(text, &[(name, value.into())]), String::new());
    let failed = |tone, text| {
        let (reason, more) = crate::reasons::texts(i18n, &now.problem_code, &now.problem);
        (tone, i18n.tf(text, &[("reason", reason.into())]), more)
    };
    match now.state.as_str() {
        "running" if now.ignored.is_empty() => with(Tone::Good, "byedpi-running", "address", &now.addr),
        "running" if now.built_in => with(Tone::Warn, "byedpi-built-in", "flags", &now.ignored.join(" ")),
        "running" => with(Tone::Warn, "byedpi-ignored", "flags", &now.ignored.join(" ")),
        "waiting" => failed(Tone::Bad, "byedpi-waiting"),
        "failed" => failed(Tone::Bad, "byedpi-failed"),
        "stopped" if account.options.byedpi => (Tone::Idle, i18n.t("byedpi-stopped"), String::new()),
        "stopped" => (Tone::Idle, i18n.t("byedpi-off"), String::new()),
        _ => failed(Tone::Unknown, "byedpi-unknown"),
    }
}

/// The call of the switch alone, as the page sends it when nothing else has
/// changed: `None` where the page has to be used, because turning it on
/// starts a program that only the user knows (it asks first) or there is no
/// program at all.
pub(crate) fn switch_call(account: &Account, on: bool) -> Option<Call> {
    let saved = &account.options;
    let bundled = account.byedpi.as_ref().is_some_and(|now| now.bundled);
    let new = Draft { on, ..Draft::saved(saved) };
    if on && (new.starts_unknown(saved) || new.has_no_program(bundled)) {
        return None;
    }
    new.change(&account.id, saved)
}

#[derive(Default)]
pub struct Form {
    /// `None` shows what the layer has.
    draft: Option<Draft>,
    save: Action,
    /// What the question is about.
    asking: Option<Draft>,
    /// The last frame with this since a change, until the user has left it.
    changed: Option<u64>,
}

impl Form {
    /// Something of it is open. It also stays after a change, such as when it
    /// was turned off, until the user leaves the page.
    pub fn holds(&self, ctx: &Context) -> bool {
        let seen = self.changed.is_some_and(|last| ctx.cumulative_frame_nr() <= last + 1);
        seen || self.draft.is_some() || self.asking.is_some() || self.save.job.is_some() || !self.save.error.is_empty()
    }

    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        let saved = &account.options;
        let frame = ui.ctx().cumulative_frame_nr();
        self.changed = self.changed.filter(|last| frame <= last + 1).map(|_| frame);
        let busy = self.save.busy();
        if self.save.answer.take().is_some() {
            (self.draft, self.changed) = (None, Some(frame));
        }
        let old = self.draft.clone().unwrap_or_else(|| Draft::saved(saved));
        let bundled = account.byedpi.as_ref().is_some_and(|now| now.bundled);
        let (mut new, mut clicked) = (old.clone(), None);
        rows::group(ui, cx, "", busy, |group| {
            fields(group, cx, account, &mut new, bundled);
            let change = new.change(&account.id, saved);
            if change.is_some() || self.draft.is_some() {
                clicked = unsaved(group, cx, &new, saved, change.is_some(), bundled);
            }
        });
        let change = new.change(&account.id, saved);
        if new != old {
            self.draft = Some(new.clone());
        } else if change.is_none() && !busy && self.save.error.is_empty() {
            self.draft = None;
        }
        match clicked {
            Some(true) if new.starts_unknown(saved) => self.asking = Some(new),
            Some(true) => {
                if let Some(call) = change {
                    self.save.send(ui, cx, call);
                }
            }
            Some(false) => {
                self.draft = None;
                self.save.error.clear();
            }
            None => {}
        }
        let running = self.save.job.is_some().then_some("settings-saving-restart");
        rows::result(ui, cx, "byedpi", running, &self.save.error);
        if let Some(draft) = self.asking.clone() {
            self.question(ui, cx, account, &draft);
        }
    }

    fn question(&mut self, ui: &mut Ui, cx: &Cx, account: &Account, draft: &Draft) {
        let question = page::Question {
            id: &format!("byedpi {}", account.id),
            title: &cx.t("byedpi-question"),
            yes: &cx.t("byedpi-start"),
            cancel: &cx.t("app-cancel"),
            can: cx.view.link == Link::Connected && self.save.job.is_none(),
        };
        let answer = question.ask(ui.ctx(), &page::tokens(ui.ctx(), cx), |ui| {
            let program = cx.i18n.tf("byedpi-question-program", &[("path", draft.program.trim().into())]);
            for text in [program, cx.t("byedpi-question-rights"), cx.t("byedpi-question-local")] {
                ui.add_space(6.0);
                ui.label(text);
            }
        });
        if answer == Some(true)
            && let Some(call) = draft.change(&account.id, &account.options)
        {
            self.save.send(ui, cx, call);
        }
        if answer.is_some() {
            self.asking = None;
        }
    }
}

fn fields(group: &mut Group, cx: &Cx, account: &Account, new: &mut Draft, bundled: bool) {
    let (tone, line, more) = state(cx.i18n, account);
    let info = ["byedpi-hint", "byedpi-proxy-hint", "byedpi-local-hint", "byedpi-kill-hint", "byedpi-tun-hint"];
    let missing = (!new.on && new.has_no_program(bundled)).then(|| cx.t("byedpi-missing"));
    let words = Words::new(cx, "byedpi", &info).more(&more).state(tone, line);
    let on = account.byedpi.is_some().then_some(new.on);
    let words = words.blocked(rows::offline(cx).or(missing.filter(|_| on.is_some())));
    new.on = rows::switch(group, &words, on).unwrap_or(new.on);
    if on.is_none() {
        return; // the layer would not understand the rest
    }
    let words = Words::new(cx, "byedpi-program", &["byedpi-program-hint", "byedpi-program-rights"]);
    let words = words.line(cx.t(if bundled { "byedpi-program-bundled" } else { "byedpi-program-none" }));
    group.custom(words.row(), rows::FIELD, |ui| {
        rows::field(ui, cx, "byedpi-program", TextEdit::singleline(&mut new.program));
    });
    if !new.on {
        return;
    }
    let info = ["byedpi-flags-hint", "byedpi-flags-changed", "byedpi-flags-system"];
    let words = Words::new(cx, "byedpi-flags", &info);
    group.custom(words.row(), rows::FIELD, |ui| {
        rows::field(ui, cx, "byedpi-flags", TextEdit::singleline(&mut new.flags).hint_text(FLAGS));
    });
    let words = Words::new(cx, "byedpi-no-ipv6", &["byedpi-no-ipv6-hint"]);
    new.no_ipv6 = rows::switch(group, &words, Some(new.no_ipv6)).unwrap_or(new.no_ipv6);
}

fn unsaved(group: &mut Group, cx: &Cx, new: &Draft, saved: &Options, changed: bool, bundled: bool) -> Option<bool> {
    let missing = (new.on && new.has_no_program(bundled)).then(|| cx.t("byedpi-missing"));
    let why_not = rows::offline(cx).or(missing);
    let can = changed && why_not.is_none();
    let line = why_not.unwrap_or_else(|| cx.t("control-restart-short"));
    let save = if new.starts_unknown(saved) { "byedpi-save-ask" } else { "settings-save" };
    Unsaved { title: "byedpi", save, tone: Tone::Info, line: &line, can }.show(group, cx)
}

#[cfg(test)]
mod tests {
    use serde_json::{Value, json, to_value};
    use tailsocks_backend::Error;
    use tailsocks_backend::protocol::ByeDpi;

    use super::super::super::nodes::testing::{Window, account};
    use super::*;

    fn now(state: &str) -> ByeDpi {
        ByeDpi { state: state.into(), addr: "127.0.0.1:20001".into(), ..ByeDpi::default() }
    }

    fn with(options: Options, now: Option<ByeDpi>) -> Account {
        Account { options, byedpi: now, ..account(0) }
    }

    fn sent(window: &Window) -> Vec<Value> {
        window.fake.calls.lock().unwrap().iter().map(|call| to_value(call).unwrap()).collect()
    }

    macro_rules! draw {
        ($form:expr) => {
            &mut |ui: &mut Ui, cx: &mut Cx| {
                let account = cx.account().unwrap().clone();
                $form.ui(ui, cx, &account);
            }
        };
    }

    #[test]
    fn sends_only_what_changed_and_asks_about_another_program() {
        let saved = Options { byedpi: true, byedpi_program: "/a/ciadpi".into(), ..Options::default() };
        let old = Draft::saved(&saved);
        assert!(old.change("a1", &saved).is_none() && !old.starts_unknown(&saved));
        let flags = Draft { flags: " -s1 ".into(), ..old.clone() };
        let call = to_value(flags.change("a1", &saved).unwrap()).unwrap();
        assert_eq!(call, json!({"method": "account.byedpi", "params": {"id": "a1", "flags": "-s1"}}));
        assert!(!flags.starts_unknown(&saved), "it is the same program");
        let other = Draft { program: "/b/ciadpi".into(), ..old.clone() };
        assert!(other.starts_unknown(&saved));
        assert!(!Draft { on: false, ..other.clone() }.starts_unknown(&saved));
        assert!(!Draft { program: " ".into(), ..other }.starts_unknown(&saved), "it is the package's");
        let off = Options { byedpi: false, ..saved };
        assert!(old.starts_unknown(&off), "it was chosen, but never ran");
    }

    /// The program of the package needs no question, and shows its state only
    /// when the layer has it.
    #[test]
    fn the_program_of_the_package_is_turned_on_with_save() {
        let bundled = ByeDpi { bundled: true, ..now("stopped") };
        let mut window = Window::new(vec![with(Options::default(), Some(bundled.clone()))]);
        window.size.y = 900.0;
        let mut form = Form::default();
        window.click("ByeDPI", draw!(form));
        assert!(sent(&window).is_empty() && window.shows("The account restarts"), "{:?}", window.texts());
        assert!(!window.shows("127.0.0.1:20001"), "it does not run yet");
        window.click("Save", draw!(form));
        assert_eq!(sent(&window), [json!({"method": "account.byedpi", "params": {"id": "a1", "on": true}})]);
        window.change(|a| {
            a.options.byedpi = true;
            a.byedpi = Some(ByeDpi { state: "running".into(), ..bundled });
        });
        window.settle(draw!(form));
        assert!(window.shows("127.0.0.1:20001") && !window.shows("The account restarts"), "{:?}", window.texts());
    }

    #[test]
    fn an_own_program_runs_only_after_the_question() {
        let options = Options { byedpi_program: "/opt/my-ciadpi".into(), ..Options::default() };
        let mut window = Window::new(vec![with(options, Some(now("stopped")))]);
        window.size.y = 900.0;
        let mut form = Form::default();
        window.click("ByeDPI", draw!(form));
        window.click("Save…", draw!(form));
        assert!(window.shows("/opt/my-ciadpi") && window.shows("with your rights"), "{:?}", window.texts());
        form.asking = None; // as after "Cancel"
        window.settle(draw!(form));
        assert!(sent(&window).is_empty(), "it was only asked");

        // An error keeps the draft and is shown.
        let refused =
            Error { reason_code: String::new(), code: "state".into(), message: "/opt/my-ciadpi is not a file".into() };
        window.fake.answers.lock().unwrap().push(Err(refused));
        window.click("Save…", draw!(form));
        window.click("Start it", draw!(form));
        assert_eq!(sent(&window), [json!({"method": "account.byedpi", "params": {"id": "a1", "on": true}})]);
        assert!(window.shows("is not a file") && form.draft.as_ref().is_some_and(|draft| draft.on));
    }

    #[test]
    fn without_a_program_or_the_layer_it_cannot_be_turned_on() {
        let mut window = Window::new(vec![with(Options::default(), Some(now("stopped")))]);
        window.size.y = 900.0;
        let mut form = Form::default();
        window.click("ByeDPI", draw!(form));
        assert!(form.draft.is_none() && window.shows("not in this package"), "{:?}", window.texts());

        window.change(|a| a.byedpi = None);
        window.click("ByeDPI", draw!(form));
        assert!(form.draft.is_none() && !window.shows("ByeDPI program"), "{:?}", window.texts());

        window.change(|a| a.byedpi = Some(ByeDpi { bundled: true, ..now("stopped") }));
        window.fake.view.lock().unwrap().link = Link::Connecting;
        window.click("ByeDPI", draw!(form));
        assert!(form.draft.is_none() && sent(&window).is_empty());
    }

    #[test]
    fn the_state_is_what_the_layer_says() {
        let on = Options { byedpi: true, ..Options::default() };
        let ignored = vec!["-i".to_owned(), "0.0.0.0".to_owned()];
        let problem = "it ended by itself".to_owned();
        for (now, tone, text) in [
            (now("running"), Tone::Good, "127.0.0.1:20001"),
            (ByeDpi { ignored: ignored.clone(), ..now("running") }, Tone::Warn, "-i 0.0.0.0"),
            (ByeDpi { ignored, built_in: true, ..now("running") }, Tone::Warn, "-i 0.0.0.0"),
            (ByeDpi { problem: problem.clone(), ..now("waiting") }, Tone::Bad, "it ended by itself"),
            (ByeDpi { problem: problem.clone(), ..now("failed") }, Tone::Bad, "it ended by itself"),
            (ByeDpi { problem: problem.clone(), ..now("unknown") }, Tone::Unknown, "it ended by itself"),
            (ByeDpi { problem: problem.clone(), ..now("a new state") }, Tone::Unknown, "it ended by itself"),
        ] {
            let account = with(on.clone(), Some(now));
            let mut window = Window::new(vec![account.clone()]);
            window.settle(&mut |_, cx| {
                let (got, line, more) = state(cx.i18n, &account);
                assert!(got == tone && line.contains(text) && more.is_empty(), "{:?}: {line}", account.byedpi);
            });
        }

        let coded = ByeDpi { problem: problem.clone(), problem_code: "byedpi_ended".into(), ..now("failed") };
        let account = with(on, Some(coded));
        let mut window = Window::new(vec![account.clone()]);
        window.i18n = crate::i18n::I18n::new(Some("ru"));
        window.settle(&mut |_, cx| {
            let (got, line, more) = state(cx.i18n, &account);
            assert_eq!(got, Tone::Bad);
            assert!(line.contains("ByeDPI завершился сам") && more == problem, "{line:?} / {more:?}");
        });

        let unknown = ByeDpi { problem: problem.clone(), problem_code: "new_code".into(), ..now("waiting") };
        let account = with(Options { byedpi: true, ..Options::default() }, Some(unknown));
        let mut window = Window::new(vec![account.clone()]);
        window.i18n = crate::i18n::I18n::new(Some("ru"));
        window.settle(&mut |_, cx| {
            let (_, line, more) = state(cx.i18n, &account);
            assert!(line.contains(&problem) && more.is_empty(), "{line:?} / {more:?}");
        });
    }

    #[test]
    fn it_can_be_read_in_every_window() {
        let options = Options {
            byedpi: true,
            byedpi_program: "/opt/ciadpi".into(), // a field scrolls what is longer
            byedpi_flags: "-s1 -d3+s".into(),
            ..Options::default()
        };
        let long = ByeDpi { problem: "a long reason ".repeat(12).trim().into(), ..now("failed") };
        for (at, mut window) in Window::all(&[with(options, Some(long))]) {
            let mut form = Form::default();
            let flags = window.i18n.t("byedpi-flags");
            let seen = window.walk(&at, draw!(form));
            assert!(seen.contains(&flags), "{at}: {seen:?}");
            assert!(sent(&window).is_empty(), "{at}: drawing sends nothing");
        }
    }
}
