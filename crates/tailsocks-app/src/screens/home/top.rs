//! What is above the home page: warnings, and why something failed.

use eframe::egui::{Label, Ui};
use tailsocks_backend::{Account, Link};

use super::{Act, Dialog, Draw};
use crate::design::{Tone, layout as page_layout, parts};
use crate::general::store::NotSaved;
use crate::home::layout::{self, HomeView};
use crate::home::tiles::{self, Alert, Command, Warning};
use crate::screens::alerts;
use crate::ui::Page;

/// Something that is wrong with the saved layout, or a question of an agent.
/// The settings say more.
struct Problem {
    tone: Tone,
    title: String,
    text: String,
    reason: String,
    button: String,
    act: Act,
}

impl<'a> Draw<'a> {
    fn problems(&self) -> Vec<Problem> {
        let (damaged, not_saved) = {
            let store = self.general.store();
            (layout::damaged(&store.settings().home, self.view), store.not_saved().cloned())
        };
        let damaged = damaged.then(|| Problem {
            tone: Tone::Warn,
            title: self.text("home-damaged"),
            text: self.text("home-damaged-text"),
            reason: String::new(),
            button: self.text("home-reset"),
            act: Act::Ask(Dialog::Reset),
        });
        let not_saved = not_saved.map(|why| {
            let (text, reason) = match why {
                NotSaved::NotFirst => ("general-not-first", String::new()),
                NotSaved::Broken => ("general-broken-hint", String::new()),
                NotSaved::Failed(why) => ("general-not-saved", why),
            };
            Problem {
                tone: Tone::Bad,
                title: self.text("home-not-saved"),
                text: self.text(text),
                reason,
                button: self.text("home-open-settings"),
                act: Act::Do(Command::Open { page: Page::Settings, account: None }),
            }
        });
        self.agents().into_iter().chain(damaged).chain(not_saved).collect()
    }

    /// An agent waits for an answer, which is only given on its page. What it
    /// wants is not here.
    fn agents(&self) -> Option<Problem> {
        let agents = self.home.view.snapshot.agents.as_ref()?;
        if self.home.view.link != Link::Connected || agents.questions.is_empty() {
            return None;
        }
        // It is about no account, so the chosen one stays.
        let account = self.selected.map(|account| account.id.clone()).unwrap_or_default();
        Some(Problem {
            tone: Tone::Warn,
            title: self.text("agents-waits"),
            text: self.text("agents-waits-text"),
            reason: String::new(),
            button: self.text("agents-waits-open"),
            act: Act::Do(Command::FindSetting { title: "agents-state", account }),
        })
    }

    /// All alerts in the order of the view, the worst first. The page where the
    /// tiles are arranged has none.
    fn alerts(&self) -> Vec<Alert<'a>> {
        match self.view {
            HomeView::Accounts => self.home.alerts(&self.layout.order(&self.ids)),
            HomeView::Phone | HomeView::One | HomeView::All => self.home.alerts(&self.ids),
        }
    }

    /// The account whose warning is in the line at the top.
    pub(super) fn account_on_top(&self) -> Option<&'a Account> {
        let worst = self.alerts().first().map(|alert| (alert.account, tiles::rank(alert.worst().tone)));
        let (account, rank) = worst?;
        self.problems().iter().all(|problem| tiles::rank(problem.tone) >= rank).then_some(account)
    }

    /// One line in every view: the worst of everything, and how many others
    /// there are. A click shows all of them.
    pub(super) fn top(&mut self, ui: &mut Ui) {
        let (all, problems) = (self.alerts(), self.problems());
        let titles: Vec<_> = problems.iter().map(|problem| (problem.tone, problem.title.clone())).collect();
        let Some(worst) = tiles::summary(&all, &titles) else { return };
        let several = self.ids.len() > 1;
        let owner = worst.account.filter(|_| several).map_or("", |account| account.name.as_str());
        let more = if worst.more > 0 { self.count("home-alert-more", worst.more) } else { String::new() };
        page_layout::page(ui, |ui| {
            self.line(ui, self.root.with("top"), worst.tone, [owner, worst.title, &more], |draw, ui| {
                for alert in &all {
                    if several {
                        parts::title(ui, &draw.t, &alert.account.name);
                    }
                    let warnings = |ui: &mut Ui| alerts::warnings(ui, &draw.t, &alert.warnings);
                    let command = ui.push_id(&alert.account.id, warnings).inner;
                    draw.acts.extend(command.map(Act::Do));
                }
                for (n, problem) in problems.iter().enumerate() {
                    ui.push_id(("problem", n), |ui| draw.problem(ui, problem));
                }
            });
        });
        ui.add_space(6.0);
    }

    fn problem(&mut self, ui: &mut Ui, problem: &Problem) {
        parts::status(ui, &self.t, problem.tone, &problem.title);
        ui.add(Label::new(&problem.text).wrap());
        if !problem.reason.is_empty() {
            parts::hint(ui, &self.t, &problem.reason);
        }
        self.button(ui, &problem.button, false, problem.act.clone());
    }

    /// In a place that says whose it is.
    pub(super) fn alert(&mut self, ui: &mut Ui, alert: &Alert) {
        let more = alerts::more(self.i18n(), alert);
        let (id, worst) = (self.root.with(("alert", &alert.account.id)), alert.worst());
        self.line(ui, id, worst.tone, ["", &worst.title, &more], |draw, ui| {
            let command = alerts::warnings(ui, &draw.t, &alert.warnings);
            draw.acts.extend(command.map(Act::Do));
        });
    }

    /// Why the last click on a button of this account failed, next to its
    /// tiles. It has its own line, so it is seen whatever else is wrong.
    pub(super) fn failure(&mut self, ui: &mut Ui, account: &Account) {
        let job = self.jobs.get(&account.id);
        if job.error.is_empty() {
            return;
        }
        let title = self.named("home-failed", &account.name);
        let (text, reason) = job.error.texts(self.i18n());
        let id = self.root.with(("failed", &account.id));
        self.line(ui, id, Tone::Bad, ["", &title, ""], |draw, ui| {
            let (tone, button, more) = (Tone::Bad, None, 0);
            let title = title.clone();
            alerts::warning(ui, &draw.t, &Warning { tone, title, text, reason, button, more });
        });
    }
}

#[cfg(test)]
mod tests {
    use eframe::egui::vec2;
    use pinus_egui_kit::theme::Preset;
    use serde_json::Value;

    use super::super::grid::cell_id;
    use super::super::testing::{Window, account, two};
    use super::*;
    use crate::home::layout::{Change, List};
    use crate::i18n::I18n;

    #[test]
    fn warnings_cannot_be_hidden() {
        for view in HomeView::ALL {
            let mut accounts = two();
            accounts[0].problem = "the port is in use".into();
            let mut window = Window::new(view, accounts);
            for list in view.lists() {
                for id in window.tiles(*list) {
                    window.screen.general.change_home(view, &["a1", "a2"], &Change::Hide(*list, id));
                }
            }
            window.screen.general.change_home(view, &["a1", "a2"], &Change::Fold("a1".into()));
            // With another account chosen too. Then its button says it as well.
            for chosen in ["a1", "a2"] {
                window.account = Some(chosen.into());
                let line = "Alpha: There is a problem";
                assert!(window.shows(line) && !window.shows("the port is in use"), "{view:?}: {:?}", window.texts);
                // The details are there on demand, and only they can be closed.
                window.click(line);
                assert!(window.shows("the port is in use") && window.shows("Open accounts"), "{view:?}");
                assert!(window.shows(line));
                window.click(line);
                assert!(window.shows(line) && !window.shows("the port is in use"), "{view:?}");
            }
            let in_button = window.shows("Alpha: Connected, with warnings");
            assert_eq!(in_button, view == HomeView::One, "{view:?}: {:?}", window.texts);
            assert_eq!((window.calls(), window.page), (0, Page::Home));
        }
    }

    /// It is in every view, says nothing of what the agent wants, and answers
    /// nothing. Its button leads to the page and keeps the chosen account.
    #[test]
    fn a_question_of_an_agent_waits_on_home() {
        use tailsocks_backend::protocol::{AgentQuestion, Agents};

        for view in HomeView::ALL {
            let mut window = Window::new(view, two());
            window.account = Some("a2".into());
            assert!(!window.shows("An AI agent is waiting"), "CONTROL: {view:?}");
            let question =
                AgentQuestion { agent: "evil agent".into(), tool: "stop_account".into(), ..Default::default() };
            let set = |window: &Window, questions| {
                let mut view = window.fake.view.lock().unwrap();
                let mut snapshot = (*view.snapshot).clone();
                snapshot.agents = Some(Agents { tokens: 1, questions, ..Agents::default() });
                view.snapshot = std::sync::Arc::new(snapshot);
            };
            set(&window, vec![question]);
            assert!(window.shows("An AI agent is waiting") && !window.shows("evil"), "{view:?}: {:?}", window.texts);
            window.click("An AI agent is waiting for your answer");
            assert!(window.shows("two minutes") && !window.shows("evil"), "{view:?}: {:?}", window.texts);
            window.click("Open");
            assert_eq!((window.page, window.account.as_deref()), (Page::Settings, Some("a2")), "{view:?}");
            assert_eq!(window.calls(), 0, "{view:?}");
            window.page = Page::Home;
            set(&window, vec![]);
            assert!(!window.shows("An AI agent is waiting"), "{view:?}: it has ended");
        }
    }

    fn many_warnings(id: &str, name: &str) -> Account {
        let health = |severity: &str| tailsocks_backend::diagnostics::Health {
            severity: severity.into(),
            title: format!("{name} is {severity}, and this title is much too long for one line of a small window"),
            ..Default::default()
        };
        Account {
            problem: "a reason\n".repeat(20),
            control_problem: Some(Default::default()),
            health: vec![health("high"), health("medium"), health("low")],
            ..account(id, name, "Running")
        }
    }

    /// Also with many accounts, each with many warnings, in the smallest
    /// window: the worst one can be seen without scrolling, and so can tiles or
    /// the big button.
    #[test]
    fn warnings_do_not_push_the_tiles_away() {
        let demo = crate::demo::backend(false).view().snapshot.accounts.clone();
        let mut many: Vec<_> = (0..8).map(|n| many_warnings(&format!("w{n}"), &format!("Warned {n}"))).collect();
        many.insert(0, account("a1", "Alpha", "Running"));
        for (accounts, worst) in [(demo, ""), (many, "Warned 0: There is a problem")] {
            for view in HomeView::ALL {
                for (language, preset) in [("en", Preset::Fluent), ("ru", Preset::Mac), ("en", Preset::Adwaita)] {
                    let mut window = Window::new(view, accounts.clone());
                    (window.language, window.preset) = (language, preset);
                    window.account = accounts.first().map(|account| account.id.clone());
                    window.size = vec2(560.0, 392.0); // without the line at the bottom
                    window.settle();
                    let at = format!("{view:?} {preset:?}: {:?}", window.texts);
                    if language == "en" && !worst.is_empty() {
                        assert!(window.place(worst).bottom() < 120.0, "{at}");
                    }
                    let top = match view {
                        HomeView::Phone => {
                            let demo = worst.is_empty(); // its kill switch blocks
                            let id = if demo { "home-connected-blocked" } else { "accounts-state-connected" };
                            let state = I18n::new(Some(language)).t(id);
                            window.place(&state).bottom() // it is under the button
                        }
                        HomeView::Accounts => {
                            window.rect(cell_id(window.root(), List::Account, "exit", &accounts[0].id)).top()
                        }
                        HomeView::One => window.rect(window.id(List::One, "exit")).top(),
                        HomeView::All => window.rect(window.id(List::All, &format!("status@{}", accounts[0].id))).top(),
                    };
                    assert!(top < 392.0 - 40.0, "{top}, {at}");
                    let wide = window.texts.iter().find(|(_, rect)| rect.right() > 561.0 || rect.left() < -1.0);
                    assert_eq!(wide, None, "{at}");
                }
            }
        }
    }

    #[test]
    fn several_warnings_are_one_line_with_their_number() {
        let accounts = |count: usize| -> Vec<Account> {
            (0..count).map(|n| many_warnings(&format!("w{n}"), &format!("Warned {n}"))).collect()
        };
        // The state, the control server, and three of tailscaled.
        let mut window = Window::new(HomeView::All, accounts(1));
        assert!(window.shows("There is a problem") && window.shows("4 more"));
        assert!(!window.shows("is high"));
        window.click("There is a problem");
        for text in ["is high", "a reason", "And 2 more warnings", "Open diagnostics"] {
            assert!(window.shows(text), "{text}");
        }
        window.click("Open diagnostics");
        assert_eq!((window.page, window.account.as_deref()), (Page::Diagnostics, Some("w0")));
        assert_eq!((window.calls(), window.saved()), (0, Value::Null));

        // It stands for those of all accounts, whichever is chosen, and opens
        // all of them.
        let line = |n: usize| format!("Warned {n}: There is a problem");
        for view in HomeView::ALL {
            let mut window = Window::new(view, accounts(3));
            window.account = Some("w1".into());
            assert!(window.shows(&line(0)) && window.shows("14 more"), "{view:?}: {:?}", window.texts);
            assert!((1..3).all(|n| !window.shows(&line(n))) && !window.shows("is high"), "{view:?}");
            window.click(&line(0));
            assert!((0..3).all(|n| window.shows(&format!("Warned {n} is high"))), "{view:?}: {:?}", window.texts);
        }

        // The worst one is not repeated right below, but each block has its own.
        let mut window = Window::new(HomeView::Accounts, accounts(2));
        window.settle();
        let shown = |window: &Window, text: &str| window.texts.iter().filter(|(shown, _)| shown == text).count();
        assert_eq!((shown(&window, &line(0)), shown(&window, "There is a problem")), (1, 1));
        let change = Change::Account("w1".into(), "w0".into());
        window.screen.general.change_home(HomeView::Accounts, &["w0", "w1"], &change).unwrap();
        window.settle();
        assert_eq!((shown(&window, &line(1)), shown(&window, "There is a problem")), (1, 1), "the first one");
    }

    #[test]
    fn damage_is_said_until_it_is_replaced() {
        let mut window = Window::new(HomeView::All, two());
        assert!(!window.shows("could not be read"));
        window.screen.general.change(|s| s.home = serde_json::json!({"all": {"tiles": 5}}));
        assert!(window.shows("could not be read") && window.shows("Devices · Beta"));
        window.settle();
        assert_eq!(window.saved()["all"]["tiles"], 5, "it is still there");
        window.click("The arrangement of the home page could not be read completely");
        assert_eq!(window.saved()["all"]["tiles"], 5, "that only shows more");
        window.click("Reset…");
        window.click("Reset");
        assert!(!window.shows("could not be read"));
    }

    /// It is said where the tiles are arranged too. What is wrong with an
    /// account is only on the page itself, in the same line.
    #[test]
    fn a_problem_with_the_layout_shares_the_line() {
        let damaged = "The arrangement of the home page could not be read completely";
        for view in [HomeView::Phone, HomeView::Accounts] {
            let mut accounts = two();
            accounts[0].problem = "the port is in use".into();
            let mut window = Window::new(view, accounts);
            window.screen.general.change(|s| s.home = serde_json::json!([1]));
            let line = "Alpha: There is a problem";
            assert!(window.shows(line) && window.shows("1 more") && !window.shows(damaged), "{:?}", window.texts);
            window.click(line);
            assert!(window.shows(damaged) && window.shows("Reset…"));
            window.page = Page::HomeEdit;
            // Arranging shows what is shown, so the line stays.
            assert!(window.shows(line) && window.shows(damaged), "{:?}", window.texts);
        }
    }
}
