//! The hotkeys, see [`crate::hotkeys`]. The keys are chosen from lists, so
//! nothing here reads what is pressed. Each row says what the system has
//! answered, never what was chosen.

use std::collections::HashMap;

use eframe::egui::Ui;

use super::rows::{self, Words};
use crate::design::Tone;
use crate::design::look::Os;
use crate::design::parts::Group;
use crate::general::General;
use crate::hotkeys::{self, Key, Keys, Mods, State};
use crate::quick::{self, Quick};
use crate::ui::Cx;

/// The title of the first group.
pub const TITLE: &str = "hot-title";

#[derive(Default)]
pub struct Section {
    /// The first half of a choice, by the code of its action. Nothing is
    /// saved or registered before the second one.
    half: HashMap<String, Mods>,
    /// The shell has to look at the settings again.
    saved: bool,
}

/// What the system says about one that was chosen. `None` is that it was not
/// asked.
fn describe(cx: &Cx, state: Option<&State>) -> (Tone, String) {
    match state {
        None => (Tone::Unknown, cx.t("hot-not-asked")),
        Some(State::Asking) => (Tone::Busy, cx.t("hot-asking")),
        Some(State::On(keys)) => (Tone::Good, cx.i18n.tf("hot-on", &[("keys", keys.as_str().into())])),
        Some(State::Same) => (Tone::Bad, cx.t("hot-same")),
        Some(State::Taken) => (Tone::Bad, cx.t("hot-taken")),
        Some(State::Refused) => (Tone::Bad, cx.t("hot-refused")),
        Some(State::Failed(why)) => (Tone::Bad, why.clone()),
    }
}

/// What can work if it is tried once more.
fn can_try(state: Option<&State>) -> bool {
    matches!(state, Some(State::Taken | State::Refused | State::Failed(_)))
}

impl Section {
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, general: &General, os: Os) {
        let (accounts, here) = (&cx.view.snapshot.accounts, general.hotkeys.here());
        let mut again = false;
        let mut draw = |ui: &mut Ui, title: &str, actions: &[Quick]| {
            rows::group(ui, cx, title, false, |group| {
                for action in actions {
                    again |= self.row(group, cx, general, action, (os, here));
                }
            });
        };
        draw(ui, TITLE, &[hotkeys::show()]);
        for account in accounts {
            let actions: Vec<Quick> = hotkeys::actions(account).into_iter().map(|(action, _)| action).collect();
            if !actions.is_empty() {
                ui.add_space(8.0);
                ui.push_id(&account.id, |ui| draw(ui, "", &actions));
            }
        }
        let hints: &[&str] = match os {
            Os::Mac => &["hot-hint", "hot-hint-mac"],
            Os::Windows => &["hot-hint", "hot-hint-windows"],
            Os::Linux => &["hot-hint", "hot-hint-linux"],
        };
        ui.add_space(8.0);
        rows::group(ui, cx, "", false, |group| {
            let words = Words::new(cx, "hot-about", hints);
            if again {
                again = group.button(words.row(), &cx.t("hot-again")).clicked();
            } else {
                group.fact(words.row());
            }
        });
        if again {
            general.hotkeys.try_again();
        }
        if std::mem::take(&mut self.saved) || again {
            ui.ctx().request_repaint();
        }
    }

    /// Returns whether it is worth trying once more.
    fn row(&mut self, group: &mut Group, cx: &Cx, general: &General, action: &Quick, (os, here): (Os, bool)) -> bool {
        let chosen = general.settings().hotkeys.get(action);
        let state = general.hotkeys.of(action);
        let name = quick::name(cx.i18n, &cx.view.snapshot.accounts, action);
        let half = self.half.get(&action.code()).copied().filter(|_| chosen.is_none());
        let words = Words::named(name.clone());
        let words = match chosen {
            Some(_) => {
                let (tone, line) = describe(cx, state.as_ref());
                words.state(tone, line)
            }
            None if half.is_some() => words.line(cx.t("hot-half")),
            None => words,
        };
        let words = words.blocked((!here).then(|| cx.t("hot-not-here")));
        let mut all = vec![(None, cx.t("hot-off"))];
        all.extend(Mods::choices(os).iter().map(|mods| (Some(*mods), mods.name(os))));
        let mods = chosen.map(|keys| keys.mods).or(half);
        let mut save = None;
        match group.choice(words.row(), &mods, &all) {
            None => {}
            Some(None) => save = Some(None),
            Some(Some(mods)) => match chosen {
                Some(keys) => save = Some(Some(Keys { mods, ..keys })),
                None => _ = self.half.insert(action.code(), mods),
            },
        }
        if let Some(mods) = mods {
            let title = cx.i18n.tf("hot-key", &[("name", name.into())]);
            let all: Vec<_> = Key::choices().map(|key| (Some(key), key.to_string())).collect();
            let words = Words::named(title).blocked((!here).then(|| cx.t("hot-not-here")));
            if let Some(Some(key)) = group.choice(words.row(), &chosen.map(|keys| keys.key), &all) {
                save = Some(Some(Keys { mods, key }));
            }
        }
        if let Some(keys) = save {
            self.half.remove(&action.code());
            general.change(|s| s.hotkeys.set(action, keys));
            self.saved = true;
        }
        chosen.is_some() && can_try(state.as_ref())
    }
}

#[cfg(test)]
mod tests {
    use std::sync::{Arc, Mutex};

    use tailsocks_backend::Account;

    use super::super::super::nodes::testing::{Window, account};
    use super::*;
    use crate::general::Given;
    use crate::hotkeys::{Hotkeys, Sink, System, Wanted};

    /// Says this to everything, and keeps how often it was asked.
    struct Fake(State, Arc<Mutex<Vec<usize>>>);

    impl System for Fake {
        fn register(&mut self, wanted: &Wanted, _: Vec<String>, sink: Sink) {
            self.1.lock().unwrap().push(wanted.len());
            wanted.iter().for_each(|(action, _)| sink.set(action, self.0.clone()));
        }
    }

    struct All {
        window: Window,
        section: Section,
        general: General,
        hotkeys: Hotkeys,
        asked: Arc<Mutex<Vec<usize>>>,
    }

    impl All {
        fn new(state: State) -> All {
            let asked = Arc::<Mutex<Vec<usize>>>::default();
            let mut window = Window::new(vec![Account { id: "0123456789ab".into(), ..account(0) }]);
            window.size = eframe::egui::vec2(670.0, 1400.0);
            let hotkeys = Hotkeys::new(Some(Box::new(Fake(state, asked.clone()))));
            let general = General::pretended(Given::default());
            let mut all = All { window, section: Section::default(), general, hotkeys, asked };
            all.shell();
            all
        }

        /// What the shell does with each frame.
        fn shell(&mut self) {
            let (chosen, view) = (self.general.settings().hotkeys, self.window.fake.view.lock().unwrap().clone());
            self.hotkeys.update((&chosen, &view), &self.general.hotkeys, Quick::code, |_| ());
        }

        /// Chooses in the list that has this name.
        fn choose(&mut self, list: &str, value: &str) {
            let (section, general) = (&mut self.section, &self.general);
            self.window.click_named(list, &mut |ui, cx| section.ui(ui, cx, general, Os::THIS));
            self.window.click_named(value, &mut |ui, cx| section.ui(ui, cx, general, Os::THIS));
            self.shell();
            self.settle();
        }

        fn settle(&mut self) {
            let (section, general) = (&mut self.section, &self.general);
            self.window.settle(&mut |ui, cx| section.ui(ui, cx, general, Os::THIS));
        }
    }

    fn ctrl_alt() -> String {
        Mods::choices(Os::THIS)[0].name(Os::THIS)
    }

    #[test]
    fn nothing_is_registered_before_both_parts_are_chosen() {
        let mut all = All::new(State::On("those keys".into()));
        all.settle();
        assert!(all.window.shows("Open TailSocks") && all.window.shows("Personal: Disconnect"));
        assert!(!all.window.shows("those keys") && all.asked.lock().unwrap().is_empty());
        all.choose("Personal: Disconnect", &ctrl_alt());
        assert!(all.asked.lock().unwrap().is_empty() && all.general.settings().hotkeys == Default::default());
        all.choose("Personal: Disconnect: the key", "D");
        assert_eq!(*all.asked.lock().unwrap(), [1]);
        assert!(all.window.shows("those keys"), "{:?}", all.window.texts());
        all.choose("Personal: Disconnect", "Off");
        assert_eq!(*all.asked.lock().unwrap(), [1, 0], "it is removed");
        assert!(!all.window.shows("those keys"));
        assert!(all.window.fake.calls.lock().unwrap().is_empty(), "the layer does not know it");
    }

    /// Nothing that does not work looks as if it was on.
    #[test]
    fn a_reason_is_shown_instead_of_on() {
        for (state, shown, again) in [
            (State::Taken, "already uses", true),
            (State::Refused, "not allowed", true),
            (State::Failed("X11: no display".into()), "X11: no display", true),
            (State::Asking, "Asking", false),
        ] {
            let mut all = All::new(state.clone());
            all.choose("Open TailSocks", &ctrl_alt());
            all.choose("Open TailSocks: the key", "B"); // not below what the list shows
            assert!(all.window.shows(shown) && !all.window.shows("Works"), "{state:?}: {:?}", all.window.texts());
            assert_eq!(all.window.hears("Try again: About hotkeys"), again, "{state:?}");
            if again {
                let (section, general) = (&mut all.section, &all.general);
                all.window.click_named("Try again: About hotkeys", &mut |ui, cx| section.ui(ui, cx, general, Os::THIS));
                all.shell();
                assert_eq!(*all.asked.lock().unwrap(), [1, 1], "{state:?}");
            }
        }
        let (tone, _) = describe_with(None);
        assert_eq!(tone, Tone::Unknown, "not asked is not off");
        assert_eq!(describe_with(Some(State::On("x".into()))).0, Tone::Good);
    }

    fn describe_with(state: Option<State>) -> (Tone, String) {
        let (mut window, mut found) = (Window::new(vec![]), None);
        window.frame(vec![], &mut |_, cx| found = Some(describe(cx, state.as_ref())));
        found.unwrap()
    }

    /// Such as in another app with the same data folder.
    #[test]
    fn where_there_are_none_they_cannot_be_chosen() {
        let (mut window, mut section) = (Window::new(vec![account(0)]), Section::default());
        let general = General::pretended(Given::default());
        window.settle(&mut |ui, cx| section.ui(ui, cx, &general, Os::THIS));
        assert!(window.shows("Only the first"), "{:?}", window.texts());
    }

    #[test]
    fn everything_fits() {
        let long =
            Account { id: "0123456789ab".into(), name: "Очень длинное имя ".repeat(5), ..account(0) };
        for (at, mut window) in Window::all(&[long]) {
            for (n, os) in [Os::Mac, Os::Windows, Os::Linux].into_iter().enumerate() {
                let states = [State::Taken, State::Failed("a long reason ".repeat(10)), State::On("Ctrl+Alt+T".into())];
                let general = General::pretended(Given::default());
                let asked = Arc::default();
                let mut hotkeys = Hotkeys::new(Some(Box::new(Fake(states[n].clone(), asked))));
                let view = window.fake.view.lock().unwrap().clone();
                let action = hotkeys::actions(&view.snapshot.accounts[0]).remove(2).0;
                general.change(|s| s.hotkeys.set(&action, "Ctrl+Alt+Shift+F12".parse().ok()));
                let chosen = general.settings().hotkeys;
                hotkeys.update((&chosen, &view), &general.hotkeys, Quick::code, |_| ());
                let mut section = Section::default();
                let texts = window.walk(&at, &mut |ui, cx| section.ui(ui, cx, &general, os));
                assert!(texts.iter().any(|text| text.contains("F12")), "{at}: {texts:?}");
            }
        }
    }
}
