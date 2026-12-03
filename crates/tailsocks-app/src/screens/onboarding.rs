//! The first start, while there is no account. "Not now" opens the other
//! pages instead. Then a message there says what is missing, and its button
//! leads back here.

use eframe::egui::{Id, Label, Ui};
use tailsocks_backend::diagnostics::{Check, Checks};
use tailsocks_backend::{Call, Link};

use super::account_form::{Form, Jobs};
use super::alerts;
use super::diagnostics::{Answer, texts, version};
use crate::design::parts::{self, Row};
use crate::design::{Icon, Tokens, Tone};
use crate::i18n::I18n;
use crate::ui::{Cx, Page};

const WIDTH: f32 = 560.0;

#[derive(Default)]
pub struct Screen {
    /// The user has chosen "Not now". It is not saved: without an account the
    /// next window begins with this page again.
    pub later: bool,
    /// The second step is shown, with the form for the account.
    started: bool,
    /// The line about another client whose details are shown.
    open: Option<usize>,
    form: Option<Form>,
    /// The checks of the setup, for another Tailscale client.
    checks: Answer<Checks>,
}

impl Screen {
    /// The title and what needs no account.
    pub fn header(&mut self, ui: &mut Ui, cx: &mut Cx, can_tun: bool) {
        let t = Tokens::new(cx.theme);
        parts::page_header(ui, &t, cx.i18n, &cx.t("app-onboarding"), |ui| {
            if ui.add(parts::button(&t, &cx.t("app-settings"), false)).clicked() {
                *cx.page = Page::Settings;
            }
            if can_tun && ui.add(parts::button(&t, &cx.t("tun-title"), false)).clicked() {
                *cx.page = Page::Tun;
            }
        });
    }

    /// Everything under the header, or only the message after "Not now", above
    /// another page.
    pub fn ui(&mut self, ui: &mut Ui, cx: &mut Cx) {
        if self.later {
            return self.missing(ui, cx);
        }
        if self.form.as_ref().is_some_and(|form| form.done(ui.ctx())) {
            self.form = None; // its account was added, and is not there now
        }
        self.look(ui, cx);
        let t = Tokens::new(cx.theme);
        parts::column(ui, WIDTH, |ui| {
            ui.spacing_mut().item_spacing.y = 12.0;
            Jobs::of(ui.ctx()).show_left(ui, cx);
            self.others(ui, &t, cx);
            let later = if self.started { self.account(ui, &t, cx) } else { self.welcome(ui, &t, cx) };
            if later {
                (self.form, self.later) = (None, true);
                *cx.page = Page::Home;
                ui.ctx().request_repaint();
            }
        });
    }

    /// The first step. Returns whether "Not now" was clicked, like the second.
    fn welcome(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx) -> bool {
        let (title, line) = (cx.t("onboarding-title"), cx.t("onboarding-line"));
        if parts::empty_state(ui, t, Icon::Plug, &title, &line, Some(&cx.t("onboarding-start"))) {
            self.started = true;
            ui.ctx().request_repaint();
        }
        let more = |ui: &mut Ui| {
            let about = ["onboarding-what", "onboarding-unchanged"].map(|id| cx.t(id)).join("\n");
            let later = ui.add(parts::button(t, &cx.t("onboarding-later"), false)).clicked();
            parts::info(ui, t, cx.i18n, &title, &about);
            later
        };
        ui.vertical_centered(more).inner
    }

    fn account(&mut self, ui: &mut Ui, t: &Tokens, cx: &mut Cx) -> bool {
        ui.horizontal(|ui| {
            let title = cx.t("onboarding-first-account");
            parts::title(ui, t, &title);
            parts::info(ui, t, cx.i18n, &title, &cx.t("onboarding-next"));
        });
        parts::card(ui, t, |ui| {
            ui.spacing_mut().item_spacing.y = 6.0;
            let form = self.form.get_or_insert_with(|| Form::named(cx.t("onboarding-account-name")));
            form.ui(ui, cx, "onboarding-later")
        })
    }

    fn missing(&mut self, ui: &mut Ui, cx: &mut Cx) {
        let t = Tokens::new(cx.theme);
        if *cx.page != Page::Accounts {
            Jobs::of(ui.ctx()).show_left(ui, cx); // that page does it too
        }
        let (title, line) = (cx.t("onboarding-missing"), cx.t("onboarding-missing-line"));
        let about = cx.t("onboarding-missing-text");
        let back = parts::setting_group(ui, &t, cx.i18n, "", |group| {
            let row = Row::new(&title).state(Tone::Info, &line).info(&about);
            group.button(row, &cx.t("onboarding-back")).clicked()
        });
        if back {
            (self.later, self.started) = (false, true);
            ui.ctx().request_repaint();
        }
        ui.add_space(12.0);
    }

    /// Asks once. The checks only look, see `go/internal/doctor`.
    fn look(&mut self, ui: &Ui, cx: &Cx) {
        self.checks.poll();
        if cx.view.link != Link::Connected {
            self.checks = Answer::default();
        } else if !self.checks.asked() {
            self.checks.ask(ui, cx, Call::Check { client_version: version() });
        }
    }

    /// What is said about another Tailscale client: one line for each, and all
    /// of it after a click.
    fn others(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx) {
        let failed = self.checks.failed().then(|| (Tone::Unknown, cx.t("onboarding-other-unknown"), Vec::new()));
        let found = self.checks.value.iter().flat_map(|Checks { checks }| checks);
        let found = found.filter(|check| matters(check)).map(|check| other(cx.i18n, check));
        let all: Vec<_> = failed.into_iter().chain(found).collect();
        for (n, (tone, title, details)) in all.iter().enumerate() {
            let (id, open) = (Id::unique(("another client", n)), self.open == Some(n));
            let clicked = alerts::line(ui, t, cx.i18n, (id, *tone, open), ["", title, ""], |ui| {
                for text in details {
                    ui.add(Label::new(text).wrap());
                }
                if details.is_empty() {
                    self.checks.show_error(ui, cx);
                }
            });
            if clicked {
                self.open = (!open).then_some(n);
            }
        }
    }
}

/// The line about another client, and its details.
fn other(i18n: &I18n, check: &Check) -> (Tone, String, Vec<String>) {
    let (text, advice) = texts(i18n, check);
    if check.code != RUNNING {
        return (Tone::Unknown, text.clone(), vec![text]);
    }
    (Tone::Info, i18n.t("onboarding-other"), vec![text, advice, i18n.t("onboarding-other-name")])
}

const RUNNING: &str = "tailscale-running";

/// Another client that only is installed changes nothing. What is not known,
/// or is new here, is shown.
fn matters(check: &Check) -> bool {
    check.name == "tailscale" && !matches!(check.code.as_str(), "tailscale-none" | "tailscale-installed")
}

#[cfg(test)]
mod tests {
    use std::sync::{Arc, Mutex};

    use eframe::egui::{Context, RawInput, Rect, Shape, pos2, vec2};
    use pinus_egui_kit::theme::Preset;
    use serde_json::{Value, json};
    use tailsocks_backend::{Backend, Error, Fake, View};

    use super::super::nodes::testing::Window;
    use super::*;

    #[test]
    fn only_another_client_that_may_run_matters() {
        for (name, code, want) in [
            ("tailscale", "tailscale-none", false),
            ("tailscale", "tailscale-installed", false),
            ("tailscale", "tailscale-running", true),
            ("tailscale", "tailscale-unclear", true),
            ("tailscale", "tailscale-unknown", true),
            ("tailscale", "check-not-finished", true),
            ("netbird", "netbird-running", false),
            ("space", "space-low", false),
        ] {
            let check = Check { name: name.into(), code: code.into(), ..Check::default() };
            assert_eq!(matters(&check), want, "{code}");
        }
    }

    /// The texts of the first start with this answer to the checks, and how
    /// many calls it sent. `open` is the line that shows its details.
    fn shown(link: Link, answer: Result<Value, Error>, open: Option<usize>) -> (String, usize) {
        fn add(shape: &Shape, out: &mut String) {
            match shape {
                Shape::Text(t) => *out += &format!("{}\n", t.galley.text()),
                Shape::Vec(all) => all.iter().for_each(|s| add(s, out)),
                _ => {}
            }
        }
        let fake = Arc::new(Fake { view: Mutex::new(View { link, ..View::default() }), ..Fake::default() });
        fake.answers.lock().unwrap().push(answer);
        let backend: Arc<dyn Backend> = fake.clone();
        let (view, i18n, theme) = (backend.view(), I18n::new(Some("en")), Preset::Fluent.theme(true));
        let (ctx, mut all) = (Context::default(), String::new());
        let mut screen = Screen { open, ..Screen::default() };
        for _ in 0..3 {
            all.clear();
            let screen_rect = Some(Rect::from_min_size(pos2(0.0, 0.0), vec2(700.0, 1200.0)));
            let mut output = ctx.run_ui(RawInput { screen_rect, ..RawInput::default() }, |ui| {
                let (mut account, mut page) = (None, Page::Accounts);
                let mut cx = Cx {
                    backend: &backend,
                    view: &view,
                    i18n: &i18n,
                    theme: &theme,
                    account: &mut account,
                    page: &mut page,
                };
                screen.ui(ui, &mut cx);
            });
            output.textures_delta.clear();
            output.shapes.iter().for_each(|s| add(&s.shape, &mut all));
        }
        let calls = fake.calls.lock().unwrap().len();
        (all, calls)
    }

    #[test]
    fn not_now_starts_nothing_and_says_how_to_go_on() {
        let mut screen = Screen::default();
        let mut window = Window::new(vec![]);
        window.size.y = 1600.0;
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
        window.click("Not now", &mut draw);
        assert_eq!(window.page, Page::Home);
        assert!(!window.shows("through a proxy") && !window.shows("Not now"), "{:?}", window.texts());
        assert!(window.shows("There is no account yet") && window.shows("Nothing was started"));
        window.click_named("More about “There is no account yet”", &mut draw);
        assert!(window.shows("on the Accounts page"), "{:?}", window.texts());
        window.click_named("More about “There is no account yet”", &mut draw);
        // Only the checks, which change nothing.
        assert!(matches!(&window.fake.calls.lock().unwrap()[..], [Call::Check { .. }]));
        window.click("Set up now", &mut draw);
        assert!(window.shows("Add your first account") && window.shows("Not now"));
        assert!(matches!(&window.fake.calls.lock().unwrap()[..], [Call::Check { .. }]));
    }

    /// TUN stays hidden unless the layer has it.
    #[test]
    fn the_first_start_leads_to_the_settings() {
        let mut screen = Screen::default();
        let mut window = Window::new(vec![]);
        window.settle(&mut |ui, cx| screen.header(ui, cx, false));
        assert!(window.shows("Settings") && !window.shows("TUN"));
        window.click("TUN", &mut |ui, cx| screen.header(ui, cx, true));
        assert_eq!(window.page, Page::Tun);
        window.click("Settings", &mut |ui, cx| screen.header(ui, cx, false));
        assert_eq!(window.page, Page::Settings);
    }

    #[test]
    fn says_what_another_client_means() {
        let checks = |code: &str| {
            let args = json!({"what": "Tailscale (PID 852)", "reason": "no rights"});
            Ok(json!({"checks": [{"name": "tailscale", "state": "ok", "code": code, "args": args, "text": "-"}]}))
        };
        // One line, and all of it after a click on it.
        let (text, calls) = shown(Link::Connected, checks("tailscale-running"), None);
        assert!(text.contains("You already use Tailscale") && text.contains("Set up"), "{text}");
        assert!(!text.contains("twice in one network") && calls == 1, "only once, and nothing else: {text}");
        let (text, _) = shown(Link::Connected, checks("tailscale-running"), Some(0));
        for want in ["Tailscale (PID 852)", "twice in one network", "-tailsocks", "Set up"] {
            assert!(text.contains(want), "no {want:?} in:\n{text}");
        }

        let (text, _) = shown(Link::Connected, checks("tailscale-none"), Some(0));
        assert!(!text.contains("nother Tailscale client"), "{text}");
        let (text, _) = shown(Link::Connected, checks("tailscale-unknown"), None);
        assert!(text.contains("It is not known whether another Tailscale client runs: no rights"), "{text}");

        let failed = || Err(Error { reason_code: String::new(), code: "failed".into(), message: "the reason".into() });
        let (text, _) = shown(Link::Connected, failed(), None);
        assert!(text.contains("Could not check") && text.contains("Set up"), "{text}");
        assert!(shown(Link::Connected, failed(), Some(0)).0.contains("the reason"));
        assert_eq!(shown(Link::Connecting, failed(), None).1, 0);
    }

    /// Each step has its heading, one line and its button.
    #[test]
    fn both_steps_fit_and_have_no_long_texts() {
        let running = json!({"checks": [{"name": "tailscale", "state": "ok", "code": RUNNING, "text": "-",
            "args": {"what": "Tailscale (PID 852) ".repeat(9)}}]});
        for (at, mut window) in Window::all(&[]) {
            window.fake.answers.lock().unwrap().push(Ok(running.clone()));
            let mut screen = Screen::default();
            for texts in [
                ["onboarding-title", "onboarding-line", "onboarding-start", "onboarding-later"],
                ["onboarding-first-account", "accounts-name", "accounts-add-start", "onboarding-later"],
            ] {
                let seen = window.walk(&at, &mut |ui, cx| screen.ui(ui, cx));
                for text in texts.map(|id| window.i18n.t(id)) {
                    assert!(seen.contains(&text), "{at}: no {text:?} in {seen:?}");
                }
                if !screen.started {
                    let start = window.i18n.t("onboarding-start");
                    window.click_named(&start, &mut |ui, cx| screen.ui(ui, cx));
                }
            }
            assert!(screen.started);
        }
    }
}
