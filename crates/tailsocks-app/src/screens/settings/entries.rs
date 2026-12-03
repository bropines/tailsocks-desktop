//! What the menus of the system have of the app, and who opens its links. On
//! Windows it is added and removed here, see [`crate::entries`]. On macOS the
//! bundle brings it, and on Linux the script in the package, so there it is
//! only explained.

use std::sync::Arc;
use std::time::{Duration, Instant};

use eframe::egui::{Context, Ui};

use super::super::page as common;
use super::rows::{self, Words};
use crate::design::Tone;
use crate::design::look::Os;
use crate::design::parts::{self, Group};
use crate::entries::{Entries, Entry, Found};
use crate::general::General;
use crate::program;
use crate::system::Task;
use crate::ui::Cx;

/// How often to look again, because something else may have changed them.
const LOOK_AGAIN: Duration = Duration::from_secs(5);
/// Of what someone else has written there, in characters.
const MOST: usize = 160;

/// The titles of their settings, with their descriptions.
pub const TITLES: [(Entry, &str, &str); 3] = [
    (Entry::Links, "sysi-links", "sysi-links-hint"),
    (Entry::Menu, "sysi-menu", "sysi-menu-hint"),
    (Entry::SendTo, "sysi-send-to", "sysi-send-to-hint"),
];

type Answer = Result<Found, String>;

/// A click, with what the user saw then.
#[derive(Clone)]
struct Wish {
    entry: Entry,
    on: bool,
    seen: Found,
}

/// It shows what the system has, never what was clicked.
#[derive(Default)]
pub struct Section {
    found: Option<[Answer; 3]>,
    looked: Option<Instant>,
    looking: Option<Task<[Answer; 3]>>,
    setting: Option<(Entry, Task<Answer>)>,
    /// Why the last change failed.
    failed: Option<(Entry, String)>,
    question: Option<Wish>,
}

fn look(entries: &Entries) -> [Answer; 3] {
    Entry::ALL.map(|entry| entries.find(entry))
}

impl Section {
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, general: &General, os: Os) {
        match os {
            Os::Windows => self.windows(ui, cx, general),
            Os::Mac => explained(ui, cx, "sysi-finder", "sysi-finder-line", "sysi-finder-hint"),
            _ => explained(ui, cx, "sysi-linux", "sysi-linux-line", "sysi-linux-hint"),
        }
    }

    fn windows(&mut self, ui: &mut Ui, cx: &Cx, general: &General) {
        let entries = general.entries.clone();
        if let Some(entries) = &entries {
            self.update(ui.ctx(), entries);
        }
        let mut wish = None;
        rows::group(ui, cx, "", self.setting.is_some(), |group| {
            for (n, (entry, title, hint)) in TITLES.into_iter().enumerate() {
                let words = Words::new(cx, title, &[hint]);
                if entries.is_none() {
                    let words = words.more(&cx.t("general-login-only-default"));
                    rows::switch(group, &words.blocked(Some(cx.t("general-login-only-default-short"))), Some(false));
                    continue;
                }
                let found = self.found.as_ref().map(|all| &all[n]);
                let clicked = row(group, cx, words, found);
                if let (Some(on), Some(Ok(seen))) = (clicked, found) {
                    wish = Some(Wish { entry, on, seen: seen.clone() });
                }
            }
        });
        for (entry, title, _) in TITLES {
            if let Some((_, why)) = self.failed.as_ref().filter(|(failed, _)| *failed == entry) {
                rows::problem(ui, cx, title, &Words::new(cx, "sysi-failed", &[]).state(Tone::Bad, why.clone()));
            }
        }
        let Some(entries) = entries else { return };
        if let Some(wish) = wish {
            let replaces = matches!(wish.seen, Found::Copy(_));
            if wish.on && (replaces || entries.place().is_some()) {
                self.question = Some(wish);
            } else {
                self.set(ui.ctx(), cx, &entries, wish);
            }
        }
        self.ask(ui, cx, &entries);
    }

    /// Takes the answers, and looks at the system from time to time.
    fn update(&mut self, ctx: &Context, entries: &Arc<Entries>) {
        if let Some(result) = self.setting.as_ref().and_then(|(_, task)| task.take()) {
            let (entry, _) = self.setting.take().expect("it has just answered");
            // Also after an error: some of it may be there now.
            self.looked = None;
            if let (Ok(found), Some(all)) = (&result, &mut self.found) {
                all[entry as usize] = Ok(found.clone());
            } else {
                self.found = None;
            }
            self.failed = result.err().map(|why| (entry, why));
        }
        if let Some(found) = self.looking.as_ref().and_then(Task::take) {
            (self.looking, self.found) = (None, Some(found));
        }
        let old = self.looked.is_none_or(|at| at.elapsed() >= LOOK_AGAIN);
        if old && self.looking.is_none() && self.setting.is_none() {
            let entries = entries.clone();
            self.looked = Some(Instant::now());
            self.looking = Some(Task::run(ctx, move || look(&entries)));
        }
        ctx.request_repaint_after(LOOK_AGAIN);
    }

    fn set(&mut self, ctx: &Context, cx: &Cx, entries: &Arc<Entries>, wish: Wish) {
        if self.setting.is_some() {
            return;
        }
        (self.failed, self.looking) = (None, None); // it may have looked before the change
        let (entries, name, entry) = (entries.clone(), cx.t("sysi-send"), wish.entry);
        let name = if entry == Entry::Links { "URL:TailSocks".to_owned() } else { name };
        let task = Task::run(ctx, move || entries.set(wish.entry, wish.on, &name, &wish.seen));
        self.setting = Some((entry, task));
    }

    fn ask(&mut self, ui: &mut Ui, cx: &Cx, entries: &Arc<Entries>) {
        let Some(wish) = self.question.clone() else { return };
        let title = TITLES[wish.entry as usize].1;
        let question = common::Question {
            id: "sysi-question",
            title: &cx.t(title),
            yes: &cx.t("sysi-add"),
            cancel: &cx.t("app-cancel"),
            can: true,
        };
        let answer = question.ask(ui.ctx(), &common::tokens(ui.ctx(), cx), |ui| {
            if let Found::Copy(program) = &wish.seen {
                let program = program::short(program, MOST);
                ui.label(cx.i18n.tf("sysi-replaces", &[("program", program.into())]));
            }
            if let Some(place) = entries.place() {
                ui.label(cx.t(place.text()));
            }
            ui.label(entries.program());
        });
        match answer {
            Some(true) => {
                self.question = None;
                self.set(ui.ctx(), cx, entries, wish);
            }
            Some(false) => self.question = None,
            None => {}
        }
    }
}

/// Returns whether to add or to remove it, after a click. Only what is
/// certain has a switch.
fn row(group: &mut Group, cx: &Cx, words: Words, found: Option<&Answer>) -> Option<bool> {
    let say = |id: &str, name: &'static str, value: &str| cx.i18n.tf(id, &[(name, program::short(value, MOST).into())]);
    let choose = |group: &mut Group, words: &Words, add: &str| {
        rows::two_buttons(group, cx, words.row(), (&cx.t(add), true), (&cx.t("sysi-remove"), true))
    };
    match found {
        None => rows::switch(group, &words.line(cx.t("sysi-checking")), None),
        Some(Err(why)) => rows::switch(group, &words.line(why.clone()), None),
        Some(Ok(found @ (Found::Nothing | Found::Ours))) => rows::switch(group, &words, Some(found.is_on())),
        Some(Ok(Found::Part)) => {
            let words = words.state(Tone::Warn, cx.t("sysi-part")).more(&cx.t("sysi-part-hint"));
            choose(group, &words, "sysi-repair")
        }
        Some(Ok(Found::Copy(program))) => {
            let line = say("sysi-copy", "program", program);
            choose(group, &words.state(Tone::Warn, line), "sysi-use-this")
        }
        Some(Ok(Found::Other(what))) => {
            let words = words.state(Tone::Warn, say("sysi-other", "what", what)).more(&cx.t("sysi-other-hint"));
            group.fact(words.row());
            None
        }
        Some(Ok(Found::NotChosen(what))) => {
            let words = words.state(Tone::Warn, say("sysi-not-chosen", "what", what));
            let words = words.more(&cx.t("sysi-not-chosen-hint"));
            group.button(words.row(), &cx.t("sysi-remove")).clicked().then_some(false)
        }
    }
}

fn explained(ui: &mut Ui, cx: &Cx, title: &str, line: &str, hint: &str) {
    rows::group(ui, cx, "", false, |group| {
        group.fact(Words::new(cx, title, &[hint]).line(cx.t(line)).row());
    });
}

/// Draws the page.
pub fn ui(screen: &mut super::Screen, ui: &mut Ui, cx: &mut Cx) {
    let general = screen.general.general.clone();
    screen.entries.ui(ui, cx, &general, Os::THIS);
    parts::gap(ui);
    quick_toggles(ui, cx, &general);
    parts::gap(ui);
    screen.hotkeys.ui(ui, cx, &general, Os::THIS);
}

/// The title of the quick toggles of the popover.
pub const QUICK: &str = "traypop-quick";

/// Which quick toggles the popover at the tray icon has, as its own "Edit".
fn quick_toggles(ui: &mut Ui, cx: &Cx, general: &General) {
    rows::group(ui, cx, QUICK, false, |group| {
        group.fact(Words::new(cx, "traypop-quick-what", &["traypop-quick-hint"]).row());
    });
    let chosen = general.settings().quick_toggles;
    let t = common::tokens(ui.ctx(), cx);
    if let Some(kinds) = ui.push_id(QUICK, |ui| crate::popover::toggles::editor(ui, &t, cx.i18n, &chosen.kinds())).inner
    {
        general.change(|s| s.quick_toggles = s.quick_toggles.with(&kinds));
    }
}

#[cfg(test)]
mod tests {
    use super::super::super::nodes::testing::{Window, account};
    use super::*;
    use crate::entries::{Pretended, Shortcut, System};
    use crate::general::Given;

    const OLD: &str = r"D:\old\tailsocks-desktop.exe";
    const OWN: &str = r"C:\TailSocks\tailsocks-desktop.exe";

    fn general(system: &Pretended, program: &str) -> General {
        General::pretended(Given::default()).with_entries(Some(Entries::fake(system.clone(), program)))
    }

    /// Until everything that runs has answered.
    fn settle(window: &mut Window, section: &mut Section, general: &General) {
        for _ in 0..400 {
            window.settle(&mut |ui, cx| section.ui(ui, cx, general, Os::Windows));
            if section.found.is_some() && section.setting.is_none() && section.looking.is_none() {
                return window.settle(&mut |ui, cx| section.ui(ui, cx, general, Os::Windows));
            }
            std::thread::sleep(Duration::from_millis(5));
        }
        panic!("it was never known");
    }

    fn click(window: &mut Window, section: &mut Section, general: &General, name: &str) {
        window.click_named(name, &mut |ui, cx| section.ui(ui, cx, general, Os::Windows));
        settle(window, section, general);
    }

    #[test]
    fn nothing_is_registered_before_a_click_and_a_second_one_takes_it_back() {
        for (entry, title, _) in TITLES {
            let system = Pretended::default();
            let (general, mut section) = (general(&system, OWN), Section::default());
            let mut window = Window::new(vec![account(0)]);
            settle(&mut window, &mut section, &general);
            assert_eq!(look(general.entries.as_ref().unwrap()), Entry::ALL.map(|_| Ok(Found::Nothing)));
            let title = window.i18n.t(title);
            click(&mut window, &mut section, &general, &title);
            let now = |one: Entry| Ok(if one == entry { Found::Ours } else { Found::Nothing });
            assert_eq!(look(general.entries.as_ref().unwrap()), Entry::ALL.map(now), "only this one");
            click(&mut window, &mut section, &general, &title);
            assert_eq!(look(general.entries.as_ref().unwrap()), Entry::ALL.map(|_| Ok(Found::Nothing)));
        }
    }

    /// The question shows both programs, and "Cancel" changes nothing.
    #[test]
    fn another_copy_is_only_replaced_after_a_question() {
        let system = Pretended::default();
        let old = Entries::fake(system.clone(), OLD);
        old.set(Entry::SendTo, true, "", &Found::Nothing).unwrap();
        let (general, mut section) = (general(&system, OWN), Section::default());
        let mut window = Window::new(vec![account(0)]);
        window.size = eframe::egui::vec2(670.0, 520.0);
        settle(&mut window, &mut section, &general);
        for (answer, program) in [("Cancel", OLD), ("Add", OWN)] {
            click(&mut window, &mut section, &general, "Use this one");
            assert!(window.shows(OLD) && window.shows(OWN), "{:?}", window.texts());
            assert_eq!(system.shortcut().unwrap().unwrap().program, OLD, "before the answer");
            click(&mut window, &mut section, &general, answer);
            assert_eq!(system.shortcut().unwrap().unwrap().program, program, "{answer}");
        }
    }

    /// An entry of someone else has nothing to click, and looks neither on nor
    /// off.
    #[test]
    fn entries_of_others_are_only_shown() {
        let system = Pretended::default();
        let theirs = Shortcut { program: r"C:\other.exe".into(), arguments: "a\nb".repeat(200) };
        system.make_shortcut(&theirs).unwrap();
        let (general, mut section) = (general(&system, OWN), Section::default());
        let mut window = Window::new(vec![account(0)]);
        settle(&mut window, &mut section, &general);
        assert!(window.shows(r"C:\other.exe") && !window.shows("Remove"), "{:?}", window.texts());
        assert!(!window.hears("TailSocks in “Send to”"), "there is a switch");
        window.click("TailSocks in “Send to”", &mut |ui, cx| section.ui(ui, cx, &general, Os::Windows));
        settle(&mut window, &mut section, &general);
        assert_eq!(system.shortcut(), Ok(Some(theirs)));
    }

    #[test]
    fn a_failure_is_shown_and_the_switch_stays_as_the_system_is() {
        let system = Pretended::default();
        let (general, mut section) = (general(&system, "C:\\a%b\\tailsocks-desktop.exe"), Section::default());
        let mut window = Window::new(vec![account(0)]);
        settle(&mut window, &mut section, &general);
        click(&mut window, &mut section, &general, "Open tailsocks:// links");
        assert!(window.shows("has a character"), "{:?}", window.texts());
        assert_eq!(section.found.unwrap()[0], Ok(Found::Nothing));
    }

    #[test]
    fn everything_fits() {
        let all = [
            Ok(Found::Copy(format!(r"C:\{}\tailsocks-desktop.exe", "Загрузки".repeat(20)))),
            Ok(Found::Other("другая программа ".repeat(20))),
            Ok(Found::NotChosen("AppX".repeat(50))),
        ];
        let others = [Ok(Found::Part), Err("access denied".to_owned()), Ok(Found::Ours)];
        for (at, mut window) in Window::all(&[account(0)]) {
            for found in [&all, &others] {
                let general = General::pretended(Given::default()).with_entries(None);
                let mut draw = |ui: &mut Ui, cx: &mut Cx| {
                    rows::group(ui, cx, "", false, |group| {
                        for ((_, title, hint), found) in TITLES.into_iter().zip(found) {
                            row(group, cx, Words::new(cx, title, &[hint]), Some(found));
                        }
                    });
                    for os in [Os::Windows, Os::Mac, Os::Linux] {
                        ui.push_id(os as u8, |ui| Section::default().ui(ui, cx, &general, os));
                    }
                };
                assert!(!window.walk(&at, &mut draw).is_empty());
            }
        }
    }
}
