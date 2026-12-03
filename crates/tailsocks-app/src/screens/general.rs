//! The settings of the app itself that need more than a row: its own file, the
//! start at login, notifications, and what this version is. What's new and the
//! licences take the place of all settings.

use std::path::PathBuf;
use std::sync::{Arc, Mutex};
use std::time::{Duration, Instant};

use eframe::egui::{self, ScrollArea, Ui};
use pinus_egui_kit::theme::Theme as Look;
use tailsocks_backend::Link;

use super::page as common;
use super::settings::about::{Licenses, news};
use super::settings::rows::{self, Words};
use crate::design::{Tokens, Tone, parts};
use crate::general::about;
use crate::general::login_item::{Item, Place, State};
use crate::general::moved::Moved;
use crate::general::notify::Kind;
use crate::general::sender::Refused;
use crate::general::store::NotSaved;
use crate::general::{General, Given};
use crate::i18n::I18n;
use crate::ui::Cx;

/// How often to look at the login item, which may change outside of the app.
const LOOK_AGAIN: Duration = Duration::from_secs(5);

pub struct Section {
    pub general: Arc<General>,
    login: Login,
    asking: Option<Task<Result<(), Refused>>>,
    refused: Option<Refused>,
    replaced: Option<Result<Option<PathBuf>, NotSaved>>,
    page: Option<Page>,
    /// A click on "Back" in the header.
    back: bool,
}

impl Default for Section {
    fn default() -> Section {
        Section::new(Arc::new(General::pretended(Given::default())))
    }
}

enum Page {
    News,
    Licenses(Licenses),
}

/// Something that takes a while, on its own thread.
struct Task<T>(Arc<Mutex<Option<T>>>);

impl<T: Send + 'static> Task<T> {
    fn start(ctx: &egui::Context, f: impl FnOnce() -> T + Send + 'static) -> Task<T> {
        let task = Task(Arc::default());
        let (slot, ctx) = (task.0.clone(), ctx.clone());
        std::thread::spawn(move || {
            let result = f();
            *slot.lock().unwrap() = Some(result);
            ctx.request_repaint();
        });
        task
    }

    fn take(&self) -> Option<T> {
        self.0.lock().unwrap().take()
    }
}

/// The start at login. It shows what the system has, never what was clicked.
#[derive(Default)]
struct Login {
    /// What the system had when we looked last.
    found: Option<Result<Item, String>>,
    looked: Option<Instant>,
    looking: Option<Task<Result<Item, String>>>,
    setting: Option<Task<Result<Item, String>>>,
    /// Why the last change failed.
    failed: Option<String>,
    /// Turning it on waits for the user to accept this.
    warning: Option<Place>,
}

impl Login {
    /// Takes the answers that have come.
    fn take(&mut self) {
        if let Some(result) = self.setting.as_ref().and_then(Task::take) {
            (self.setting, self.looked) = (None, Some(Instant::now()));
            match result {
                Ok(found) => self.found = Some(Ok(found)),
                // What the system has now is not known.
                Err(e) => (self.failed, self.looked) = (Some(e), None),
            }
        }
        if let Some(result) = self.looking.as_ref().and_then(Task::take) {
            self.looking = None;
            self.found = Some(result);
        }
    }

    /// Call it once per frame. Looks at the system from time to time.
    fn update(&mut self, ctx: &egui::Context, general: &General) {
        let Some(item) = &general.login_item else { return };
        self.take();
        let old = self.looked.is_none_or(|at| at.elapsed() >= LOOK_AGAIN);
        if old && self.looking.is_none() && self.setting.is_none() {
            let item = item.clone();
            self.looked = Some(Instant::now());
            self.looking = Some(Task::start(ctx, move || item.read()));
        }
        ctx.request_repaint_after(LOOK_AGAIN);
    }

    /// `sure` means that the user has accepted the warning.
    fn set(&mut self, ctx: &egui::Context, general: &General, on: bool, sure: bool) {
        let Some(item) = general.login_item.clone() else { return };
        self.warning = if on && !sure { item.place() } else { None };
        if self.warning.is_none() && self.setting.is_none() {
            self.failed = None;
            self.looking = None; // it may have looked before the change
            self.setting = Some(Task::start(ctx, move || item.set(on)));
        }
    }
}

/// Whether the start at login is on, and what else to say about it: in a few
/// words, and as a whole.
fn describe(item: &Item) -> (bool, Option<[&'static str; 2]>) {
    match item.state {
        State::Off => (false, None),
        State::On => (true, None),
        State::NotSeen => (true, Some(["general-login-unseen-short", "general-login-unseen"])),
        State::NeedsApproval => (true, Some(["general-login-approval-short", "general-login-approval"])),
        State::SwitchedOff => (false, Some(["general-login-off-in-system-short", "general-login-off-in-system"])),
    }
}

/// The switch of the start at login: whether it is on, if that is known, and
/// its words. `can` is whether there is an entry for this data folder.
fn login_words(cx: &Cx, can: bool, found: Option<&Result<Item, String>>) -> (Option<bool>, Words) {
    let words = Words::new(cx, "general-login", &["general-login-hint"]);
    if !can {
        let words = words.more(&cx.t("general-login-only-default"));
        return (Some(false), words.blocked(Some(cx.t("general-login-only-default-short"))));
    }
    match found {
        None => (None, words.line(cx.t("general-login-checking"))),
        Some(Err(why)) => (None, words.line(why.clone()).more(&cx.t("general-login-error"))),
        Some(Ok(found)) => match describe(found) {
            (on, Some([short, all])) => (Some(on), words.state(Tone::Warn, cx.t(short)).more(&cx.t(all))),
            (on, None) => (Some(on), words),
        },
    }
}

fn kind_text(kind: Kind) -> &'static str {
    match kind {
        Kind::Login => "general-kind-login",
        Kind::KeyExpiry => "general-kind-key-expiry",
        Kind::Stopped => "general-kind-stopped",
        Kind::ExitNode => "general-kind-exit-node",
        Kind::KillSwitch => "general-kind-kill-switch",
        Kind::Files => "general-kind-files",
        Kind::Admin => "general-kind-admin",
        Kind::ManagedChange => "general-kind-managed-changes",
        Kind::Managed => "exp-managed", // it has no switch
        Kind::Agent => "exp-agents",    // the same
    }
}

impl Section {
    pub fn new(general: Arc<General>) -> Section {
        let login = Login::default();
        Section { general, login, asking: None, refused: None, replaced: None, page: None, back: false }
    }

    pub fn close_page(&mut self) {
        (self.page, self.back) = (None, false);
    }

    pub fn open_licenses(&mut self) {
        (self.page, self.back) = (Some(Page::Licenses(Licenses::open())), false);
    }

    /// The title of its page that is open, as a message.
    pub fn open_page(&self) -> Option<&'static str> {
        self.page.as_ref().map(|page| match page {
            Page::News => "general-news",
            Page::Licenses(_) => "general-licenses",
        })
    }

    /// As with a click on "Back".
    pub fn leave_page(&mut self) {
        self.back = self.page.is_some();
    }

    /// Draws one of its pages instead of the settings, if one is open.
    pub fn page(&mut self, ui: &mut Ui, cx: &Cx) -> bool {
        let mut back = std::mem::take(&mut self.back);
        let Some(page) = &mut self.page else { return false };
        match page {
            Page::News => news(ui, cx.i18n, &about::changes(cx.i18n.is("ru"))),
            // First it goes back from a text to the list.
            Page::Licenses(licenses) => back = licenses.ui(ui, cx, back),
        }
        if back {
            self.page = None;
        }
        true
    }

    /// Says what is wrong with the file of the settings, with the space below.
    pub fn problems(&mut self, ui: &mut Ui, cx: &Cx) {
        let (broken, not_saved) = {
            let store = self.general.store();
            (store.broken().map(str::to_owned), store.not_saved().cloned())
        };
        let mut replace = false;
        let mut problems = Vec::new();
        if let Some(Ok(Some(file))) = &self.replaced {
            let file = cx.i18n.tf("general-broken-kept", &[("file", file.display().to_string().into())]);
            problems.push(Words::new(cx, "general-broken-done", &[]).line(file));
        }
        let not_replaced = self.replaced.as_ref().and_then(|replaced| replaced.clone().err());
        for (title, problem) in [("general-not-saved-title", not_saved), ("general-not-replaced", not_replaced)] {
            let (line, info) = match problem {
                None | Some(NotSaved::Broken) => continue, // it says so anyway
                Some(NotSaved::NotFirst) => (cx.t("general-not-first-short"), "general-not-first"),
                Some(NotSaved::Failed(why)) => (why, "general-not-saved"),
            };
            problems.push(Words::new(cx, title, &[info]).state(Tone::Bad, line));
        }
        if broken.is_none() && problems.is_empty() {
            return;
        }
        rows::group(ui, cx, "", false, |group| {
            if let Some(why) = broken {
                let words = Words::new(cx, "general-broken-title", &["general-broken", "general-broken-hint"]);
                let words = words.state(Tone::Bad, why);
                replace = group.button(words.row(), &cx.t("general-broken-replace")).clicked();
            }
            problems.iter().for_each(|words| group.fact(words.row()));
        });
        if replace {
            self.replaced = Some(self.general.store().replace());
        }
        parts::gap(ui);
    }

    /// Above every page: the start at login starts another copy, for example
    /// the old one after an update. Returns the setting that has a question
    /// after a click.
    pub fn moved_ui(&mut self, ui: &mut Ui, cx: &Cx) -> Option<&'static str> {
        let general = self.general.clone();
        let mut moved = general.moved.lock().unwrap();
        moved.update(ui.ctx(), general.login_item.as_ref());
        self.login.take();
        if let Some(Ok(found)) = &self.login.found {
            moved.found(found);
        }
        let Moved::Other(other) = &*moved else { return None };
        let words = Words::new(cx, "general-login-moved", &["general-login-moved-hint"]);
        let words = words.state(Tone::Warn, other.clone());
        let (waits, failed) = (self.login.setting.is_some(), self.login.failed.clone());
        let draw = |ui: &mut Ui| {
            rows::group(ui, cx, "", waits, |group| {
                let (repair, dismiss) = (cx.t("general-login-repair"), cx.t("app-dismiss"));
                let clicked = rows::two_buttons(group, cx, words.row(), (&repair, true), (&dismiss, true));
                if let Some(why) = failed {
                    group.fact(Words::new(cx, "general-login-error", &[]).state(Tone::Bad, why).row());
                }
                clicked
            })
        };
        let clicked = ui.push_id("the app has moved", draw).inner;
        ui.add_space(8.0);
        match clicked {
            Some(true) => self.login.set(ui.ctx(), &general, true, false),
            Some(false) => *moved = Moved::Quiet,
            None => {}
        }
        (clicked == Some(true) && self.login.warning.is_some()).then_some("general-login")
    }

    pub fn login_ui(&mut self, ui: &mut Ui, cx: &Cx) {
        let item = self.general.login_item.clone();
        self.login.update(ui.ctx(), &self.general);
        let (on, words) = login_words(cx, item.is_some(), self.login.found.as_ref());
        let other = self.login.found.as_ref().and_then(|found| found.as_ref().ok()?.other.clone());
        let mut wish = None;
        rows::group(ui, cx, "", self.login.setting.is_some(), |group| {
            wish = rows::switch(group, &words, on);
            if let Some(other) = other {
                let words = Words::new(cx, "general-login-other", &[]).state(Tone::Bad, other);
                if group.button(words.row(), &cx.t("general-login-repair")).clicked() {
                    wish = Some(true);
                }
            }
            let words = Words::new(cx, "general-login-hidden", &["general-login-hidden-hint"]);
            let words = words.blocked(item.is_none().then(|| cx.t("general-login-only-default-short")));
            if let Some(hidden) = rows::switch(group, &words, Some(self.general.settings().start_hidden)) {
                self.general.change(|s| s.start_hidden = hidden);
            }
        });
        if let Some(why) = &self.login.failed {
            let words = Words::new(cx, "general-login-error", &[]).state(Tone::Bad, why.clone());
            rows::problem(ui, cx, "login", &words);
        }
        if let Some(on) = wish {
            self.login.set(ui.ctx(), &self.general, on, false);
        }
        if let (Some(place), Some(item)) = (self.login.warning, item) {
            self.warning(ui, cx, place, &item.program().display().to_string());
        }
    }

    fn warning(&mut self, ui: &mut Ui, cx: &Cx, place: Place, program: &str) {
        let question = common::Question {
            id: "general-place",
            title: &cx.t("general-place-title"),
            yes: &cx.t("general-place-anyway"),
            cancel: &cx.t("app-cancel"),
            can: true,
        };
        let answer = question.ask(ui.ctx(), &common::tokens(ui.ctx(), cx), |ui| {
            ui.label(cx.t(place.text()));
            ui.label(program);
        });
        match answer {
            Some(true) => self.login.set(ui.ctx(), &self.general, true, true),
            Some(false) => self.login.warning = None,
            None => {}
        }
    }

    /// Turning them on first asks the system, which may ask the user.
    fn turn_notifications(&mut self, ctx: &egui::Context, on: bool) {
        self.refused = None;
        if on {
            let sender = self.general.sender.clone();
            self.asking = Some(Task::start(ctx, move || sender.allow()));
        } else {
            self.general.change(|s| s.notifications.on = false);
        }
    }

    fn update_notifications(&mut self) {
        if let Some(result) = self.asking.as_ref().and_then(Task::take) {
            self.asking = None;
            match result {
                Ok(()) => self.general.change(|s| s.notifications.on = true),
                Err(refused) => self.refused = Some(refused),
            }
        }
    }

    pub fn notifications_ui(&mut self, ui: &mut Ui, cx: &Cx) {
        self.update_notifications();
        let mut settings = self.general.settings().notifications;
        let words = Words::new(cx, "general-notifications", &["general-notifications-hint"]);
        let words = match &self.refused {
            _ if self.asking.is_some() => words.state(Tone::Busy, cx.t("general-notifications-asking")),
            None => words,
            Some(Refused::Denied) => {
                let words = words.state(Tone::Warn, cx.t("general-notifications-denied-short"));
                words.more(&cx.t("general-notifications-denied"))
            }
            Some(Refused::Failed(why)) => {
                words.state(Tone::Bad, why.clone()).more(&cx.t("general-notifications-error"))
            }
        };
        let (asking, on) = (self.asking.is_some(), Some(settings.on));
        let turned = rows::group(ui, cx, "", asking, |group| rows::switch(group, &words, on));
        if let Some(on) = turned {
            self.turn_notifications(ui.ctx(), on);
        }
        parts::gap(ui);
        rows::group(ui, cx, "general-kinds", !settings.on, |group| {
            for kind in Kind::USED.iter().copied() {
                let value = *kind.setting(&mut settings);
                if let Some(value) = rows::switch(group, &Words::new(cx, kind_text(kind), &[]), Some(value)) {
                    self.general.change(|s| *kind.setting(&mut s.notifications) = value);
                }
            }
        });
    }

    pub fn about_ui(&mut self, ui: &mut Ui, cx: &Cx) {
        let ctx = ui.ctx().clone();
        let layer = cx.backend.layer().filter(|_| cx.view.link == Link::Connected);
        let mut replace = None;
        rows::group(ui, cx, "general-about", false, |group| {
            let app = Words::named("TailSocks".into()).line(about::build().to_string());
            group.fact(app.row());
            let words = Words::new(cx, "general-about-layer", &[]);
            let words = match layer {
                Some(layer) => words.line(layer.to_string()),
                None => words.state(Tone::Unknown, cx.t("general-about-layer-unknown")),
            };
            group.fact(words.row());
            replace = super::layer::unknown(&ctx, group, cx);
            let version = [("version", about::core("ANDROID_VERSION").into())];
            let commit = [("commit", about::core("ANDROID_COMMIT").into())];
            let words = Words::new(cx, "general-about-core", &[]);
            let words = words.line(cx.i18n.tf("general-about-core-line", &version));
            group.fact(words.more(&cx.i18n.tf("general-about-commit", &commit)).row());
        });
        if let Some(layer) = replace {
            super::layer::replace(ui, cx, layer);
        }
        common::hint(ui, cx, &cx.t("general-about-trademark"));
        parts::gap(ui);
        rows::group(ui, cx, "", false, |group| {
            let words = Words::new(cx, "general-show-news", &["general-show-news-hint"]);
            if let Some(news) = rows::switch(group, &words, Some(self.general.settings().show_news)) {
                self.general.change(|s| s.show_news = news);
            }
            if group.link(Words::new(cx, "general-news", &[]).row()).clicked() {
                self.page = Some(Page::News);
            }
            if group.link(Words::new(cx, "general-licenses", &[]).row()).clicked() {
                self.page = Some(Page::Licenses(Licenses::open()));
            }
        });
    }

    /// What's new, over the window, once after an update.
    pub fn news_once(&mut self, ctx: &egui::Context, i18n: &I18n, look: &Look) {
        let Some(since) = self.general.news_since() else { return };
        let frame = egui::Frame::popup(&ctx.global_style()).inner_margin(16.0);
        let modal = egui::Modal::new(egui::Id::unique("general-news")).frame(frame).show(ctx, |ui| {
            ui.set_width(460.0);
            ui.heading(i18n.t("general-news"));
            ui.add_space(8.0);
            let height = (ctx.content_rect().height() - 180.0).clamp(120.0, 420.0);
            ScrollArea::vertical().max_height(height).show(ui, |ui| {
                news(ui, i18n, &about::changes_since(&since, i18n.is("ru")));
            });
            ui.add_space(12.0);
            ui.add(parts::button(&Tokens::new(look), &i18n.t("general-news-close"), true)).clicked()
        });
        if modal.inner || modal.should_close() {
            self.general.news_seen();
        }
    }
}

#[cfg(test)]
mod tests {
    use tailsocks_backend::{Backend, Fake, View};

    use super::*;

    /// Draws in the smallest window, next to the navigation.
    fn run(look: &Look, mut f: impl FnMut(&mut Ui)) {
        let ctx = egui::Context::default();
        pinus_egui_kit::style::apply(&ctx, look, &Default::default());
        let screen = egui::Rect::from_min_size(egui::Pos2::ZERO, egui::vec2(560.0, 420.0));
        let input = egui::RawInput { screen_rect: Some(screen), ..Default::default() };
        let mut out = ctx.run_ui(input, |ui| {
            let width = 560.0 - 180.0 - 32.0;
            let drawn = ui.scope(|ui| {
                ui.set_max_width(width);
                f(ui);
            });
            assert!(drawn.response.rect.width() <= width + 0.5, "{} is cut off", drawn.response.rect.width());
        });
        out.textures_delta.clear(); // nothing is painted
    }

    fn until(mut done: impl FnMut() -> bool) {
        let limit = Instant::now() + Duration::from_secs(10);
        while !done() {
            assert!(Instant::now() < limit, "it never came");
            std::thread::sleep(Duration::from_millis(5));
        }
    }

    /// Drawing changes nothing and fits, in both languages and on all pages.
    #[test]
    fn drawing_changes_nothing() {
        let backend: Arc<dyn Backend> = Arc::new(Fake::default());
        let (view, look) = (View::default(), pinus_egui_kit::platform::appearance::native_preset().theme(true));
        for language in ["en", "ru"] {
            let i18n = I18n::new(Some(language));
            let mut section = Section::default();
            let before = section.general.settings();
            let login = section.general.login_item.clone().unwrap();
            let found = |state, other| Some(Ok(Item { state, other }));
            for (found, warning) in [
                (None, None),
                (found(State::NotSeen, None), Some(Place::Temporary)),
                (found(State::NeedsApproval, None), Some(Place::Translocated)),
                (found(State::SwitchedOff, None), Some(Place::Mounted)),
                (found(State::On, Some("/old".into())), Some(Place::Build)),
                (Some(Err("no permission".into())), None),
            ] {
                (section.login.found, section.login.warning) = (found, warning);
                section.login.looked = Some(Instant::now());
                section.refused = Some(Refused::Denied);
                run(&look, |ui| {
                    let (mut account, mut page) = (None, crate::ui::Page::Settings);
                    let cx = Cx {
                        backend: &backend,
                        view: &view,
                        i18n: &i18n,
                        theme: &look,
                        account: &mut account,
                        page: &mut page,
                    };
                    section.page = None;
                    assert!(!section.page(ui, &cx) && section.open_page().is_none());
                    section.problems(ui, &cx);
                    section.login_ui(ui, &cx);
                    section.notifications_ui(ui, &cx);
                    section.about_ui(ui, &cx);
                    for page in [Page::News, Page::Licenses(Licenses::open())] {
                        section.page = Some(page);
                        assert!(section.page(ui, &cx) && i18n.has(section.open_page().unwrap()));
                    }
                });
            }
            assert_eq!(section.general.settings(), before);
            assert_eq!(login.read().unwrap().state, State::Off);
        }
    }

    /// Why nothing is saved is always visible, and what that means is there.
    #[test]
    fn a_problem_with_the_file_is_visible_and_can_be_solved() {
        use super::super::nodes::testing::{Window, account};

        let root = std::env::temp_dir().join(format!("tailsocks-settings-{}", std::process::id()));
        std::fs::create_dir_all(&root).unwrap();
        std::fs::write(root.join("app.json"), "{ no json").unwrap();
        let general = Arc::new(General::open(&root, true, false, Given::default()));
        let mut section = Section::new(general.clone());
        let mut window = Window::new(vec![account(0)]);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| section.problems(ui, cx);
        window.settle(&mut draw);
        assert!(window.shows("The settings file cannot be read"), "{:?}", window.texts());
        window.click("Start a new one", &mut draw);
        let replaced = general.store().broken().is_none();
        std::fs::remove_dir_all(&root).unwrap();
        assert!(replaced && window.shows("app.json.broken-1"), "{:?}", window.texts());
        assert!(!window.shows("cannot be read"));
    }

    /// The tests themselves run from a build folder.
    #[test]
    fn a_bad_place_needs_a_second_click() {
        let (ctx, mut section) = (egui::Context::default(), Section::default());
        let general = section.general.clone();
        let read = || general.login_item.as_ref().unwrap().read().unwrap().state;
        section.login.set(&ctx, &general, true, false);
        assert!(section.login.warning.is_some() && section.login.setting.is_none());
        assert_eq!(read(), State::Off);
        section.login.set(&ctx, &general, true, true);
        assert!(section.login.warning.is_none());
        until(|| {
            section.login.update(&ctx, &general);
            section.login.setting.is_none()
        });
        assert_eq!(read(), State::On);
        assert_eq!(section.login.found, Some(Ok(Item { state: State::On, other: None })));
        // Turning it off needs none.
        section.login.set(&ctx, &general, false, false);
        assert!(section.login.warning.is_none() && section.login.setting.is_some());
        until(|| read() == State::Off);
    }

    /// After an update to another folder. The tests themselves run from a
    /// build folder, so the click first asks.
    #[test]
    fn a_moved_app_is_only_repaired_after_a_click() {
        use super::super::nodes::testing::{Window, account};

        let mut section = Section::default();
        let general = section.general.clone();
        let set = |moved| *general.moved.lock().unwrap() = moved;
        let state = || general.login_item.as_ref().unwrap().read().unwrap().state;
        let mut window = Window::new(vec![account(0)]);
        let mut question = None;
        let mut draw = |ui: &mut Ui, cx: &mut Cx| question = question.or(section.moved_ui(ui, cx));
        window.settle(&mut draw);
        assert!(window.texts().is_empty(), "nothing was found");
        set(Moved::Other("/old/tailsocks-desktop".into()));
        window.settle(&mut draw);
        assert!(window.shows("At login, another copy starts") && window.shows("/old/tailsocks-desktop"));
        window.click("Got it", &mut draw);
        assert!(window.texts().is_empty(), "{:?}", window.texts());

        set(Moved::Other("/old/tailsocks-desktop".into()));
        window.click("Start this one", &mut draw);
        assert_eq!((question, state()), (Some("general-login"), State::Off));
        assert!(section.login.warning.is_some());
        section.login.set(&egui::Context::default(), &general, true, true);
        until(|| state() == State::On);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            section.moved_ui(ui, cx);
        };
        until(|| {
            window.settle(&mut draw);
            window.texts().is_empty()
        });
        assert!(matches!(*general.moved.lock().unwrap(), Moved::Quiet));
    }

    /// The reason stays, and the click can be repeated.
    #[test]
    fn a_failed_repair_is_visible_and_fits() {
        use super::super::nodes::testing::{Window, account};

        for (at, mut window) in Window::all(&[account(0)]) {
            let mut section = Section::default();
            *section.general.moved.lock().unwrap() = Moved::Other("\"C:\\a folder\\old.exe\" ".repeat(9));
            section.login.failed = Some("no permission".into());
            let seen = window.walk(&at, &mut |ui, cx| {
                section.moved_ui(ui, cx);
            });
            let button = window.i18n.t("general-login-repair");
            assert!(seen.contains(&"no permission".into()) && seen.contains(&button), "{at}: {seen:?}");
        }
    }

    #[test]
    fn the_switch_shows_what_the_system_has() {
        let on = |state| describe(&Item { state, other: None }).0;
        assert!(!on(State::Off) && !on(State::SwitchedOff));
        assert!(on(State::On) && on(State::NotSeen) && on(State::NeedsApproval));
        for state in [State::NotSeen, State::NeedsApproval, State::SwitchedOff] {
            assert!(describe(&Item { state, other: None }).1.is_some(), "{state:?} needs an explanation");
        }
    }

    /// What is not known is neither on nor off.
    #[test]
    fn an_unknown_start_at_login_has_no_switch() {
        use super::super::nodes::testing::{Window, account};

        let item = |state| Ok(Item { state, other: None });
        let (off, approval, error) = (item(State::Off), item(State::NeedsApproval), Err("no permission".to_owned()));
        let mut window = Window::new(vec![account(0)]);
        window.frame(vec![], &mut |_, cx| {
            let on = |can, found| login_words(cx, can, found).0;
            assert_eq!((on(true, None), on(true, Some(&error))), (None, None));
            assert_eq!((on(true, Some(&off)), on(true, Some(&approval))), (Some(false), Some(true)));
            assert_eq!(on(false, None), Some(false), "with another data folder there is none");
            assert_eq!(login_words(cx, true, Some(&error)).1.texts().0, "no permission");
            let (_, words) = login_words(cx, true, Some(&approval));
            let (line, info) = words.texts();
            assert!(line == cx.t("general-login-approval-short") && info.contains(&cx.t("general-login-approval")));
        });
    }

    #[test]
    fn notifications_are_only_on_if_the_system_allows_them() {
        struct Asks(Mutex<Vec<Result<(), Refused>>>);

        impl crate::general::sender::Sender for Asks {
            fn allow(&self) -> Result<(), Refused> {
                self.0.lock().unwrap().remove(0)
            }

            fn send(&self, _: &crate::general::sender::Message, _: Box<dyn Fn() + Send + Sync>) -> Result<(), String> {
                panic!("nothing is sent")
            }
        }

        let asks = Arc::new(Asks(Mutex::new(vec![Err(Refused::Denied), Ok(())])));
        let general = General::pretended(Given::default()).with_sender(asks.clone());
        let (ctx, mut section) = (egui::Context::default(), Section::new(Arc::new(general)));
        assert_eq!(asks.0.lock().unwrap().len(), 2, "it asks nothing before the click");
        for (on, refused) in [(false, Some(Refused::Denied)), (true, None)] {
            section.turn_notifications(&ctx, true);
            assert!(!section.general.settings().notifications.on);
            until(|| {
                section.update_notifications();
                section.asking.is_none()
            });
            assert_eq!((section.general.settings().notifications.on, section.refused.clone()), (on, refused));
        }
        section.turn_notifications(&ctx, false);
        assert!(!section.general.settings().notifications.on && section.asking.is_none());
    }
}
