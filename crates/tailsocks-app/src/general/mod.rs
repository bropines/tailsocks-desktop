//! What belongs to the app itself and not to an account: its settings, the
//! start at login, notifications, and what it says about itself.

pub mod about;
pub mod login_item;
pub mod moved;
pub mod notify;
pub mod route;
pub mod sender;
pub mod store;
pub mod transfers;
pub mod updates;

use std::path::Path;
use std::sync::{Arc, Mutex, MutexGuard};

use crate::confirm::Guard;
use about::VERSION;
use login_item::LoginItem;
use moved::Moved;
use sender::Sender;
use serde_json::Value;
use store::{Language, Settings, Store, Theme};

use crate::design::look::{self, Look, Os, System};
use crate::entries::Entries;
use crate::home::layout::{self, Change, HomeView};

/// The shell and the screens share it. Nothing in it waits for anything but
/// small files.
pub struct General {
    store: Mutex<Store>,
    /// From the command line, until the user chooses another one.
    given: Mutex<Given>,
    /// The version whose news the user has seen. `None` if there is nothing
    /// to show by itself.
    news_since: Mutex<Option<String>>,
    /// What [`General::apply_scale`] has set, if it has.
    applied_scale: Mutex<Option<u32>>,
    /// `None` with another data folder than the default one.
    pub login_item: Option<Arc<LoginItem>>,
    pub moved: Mutex<Moved>,
    pub sender: Arc<dyn Sender>,
    pub updates: Mutex<updates::Updates>,
    /// Like `given`, but for the home page.
    given_home: Mutex<Option<HomeView>>,
    /// Why there is no material behind the window, see [`look::Behind`].
    pub no_material: Mutex<Option<String>>,
    /// How the open window was made, if there is one, see [`look::Made`].
    pub made: Mutex<Option<look::Made>>,
    /// Why the system cannot help with the app's own title bar.
    pub frame_problem: Mutex<Option<String>>,
    demo: bool,
    /// Both stay also without a window.
    pub imported: crate::backup::apply::Results,
    pub exports: crate::export::Exports,
    /// The same.
    pub restores: crate::backup::copy::restore::Restores,
    /// Only on Windows, and like `login_item`. A demo and the tests have a
    /// pretended one on each system.
    pub entries: Option<Arc<Entries>>,
    /// What the system says about the hotkeys. The shell asks it.
    pub hotkeys: Arc<crate::hotkeys::States>,
    /// The confirmation of important actions. The shell's backend uses the
    /// same one, see [`crate::shell::Shell::with`].
    pub confirm: Arc<crate::confirm::Guard>,
}

/// What the command line says.
#[derive(Clone, Default)]
pub struct Given {
    pub language: Option<String>,
    pub dark: Option<bool>,
}

impl General {
    /// For demos and tests. Nothing in the system is read or changed.
    pub fn pretended(given: Given) -> General {
        let general = General::new(Store::memory(), given, Some(LoginItem::pretended()), Arc::new(sender::Pretended));
        General { demo: true, entries: Some(Arc::new(Entries::pretended())), ..general }
    }

    /// Shows this view until the user chooses one.
    pub fn showing(self, home: Option<HomeView>) -> General {
        General { given_home: Mutex::new(home), ..self }
    }

    /// `first` means that this is the first app with this data folder, see
    /// [`Store::open`]. `default_root` means that it is the default one.
    pub fn open(root: &Path, first: bool, default_root: bool, given: Given) -> General {
        let login_item = if default_root { LoginItem::real() } else { None };
        let entries = if default_root { Entries::real().map(Arc::new) } else { None };
        let general = General::new(Store::open(root, first), given, login_item, sender::system());
        let general = General { entries, ..general };
        // The user may have turned it off in a file that cannot be read.
        let can_check = first && default_root && general.store().broken().is_none();
        *general.updates.lock().unwrap() = updates::Updates::new(can_check);
        if first {
            *general.moved.lock().unwrap() = Moved::Ask;
        }
        general
    }

    fn new(mut store: Store, given: Given, login_item: Option<LoginItem>, sender: Arc<dyn Sender>) -> General {
        let seen = store.settings().seen.version.clone();
        // In a new installation everything is new, so nothing is. After a
        // broken file it is not known what the user has seen.
        let mut news_since = None;
        let quiet = !store.settings().show_news && store.broken().is_none() && about::is_newer(VERSION, &seen);
        if store.is_new() || quiet {
            store.change(|s| s.seen.version = VERSION.into());
        } else if store.broken().is_none() && about::is_newer(VERSION, &seen) {
            news_since = Some(seen);
        }
        General {
            store: Mutex::new(store),
            given: Mutex::new(given),
            news_since: Mutex::new(news_since),
            applied_scale: Mutex::new(None),
            login_item: login_item.map(Arc::new),
            moved: Mutex::default(),
            sender,
            updates: Mutex::new(updates::Updates::new(false)),
            given_home: Mutex::new(None),
            no_material: Mutex::new(None),
            made: Mutex::new(None),
            frame_problem: Mutex::new(None),
            demo: false,
            imported: Default::default(),
            exports: Default::default(),
            restores: Default::default(),
            entries: None,
            hotkeys: Default::default(),
            confirm: Guard::new(crate::confirm::system()),
        }
    }

    #[cfg(test)]
    pub fn with_entries(self, entries: Option<Entries>) -> General {
        General { entries: entries.map(Arc::new), ..self }
    }

    #[cfg(test)]
    pub fn with_sender(self, sender: Arc<dyn Sender>) -> General {
        General { sender, ..self }
    }

    pub fn store(&self) -> MutexGuard<'_, Store> {
        self.store.lock().unwrap()
    }

    pub fn settings(&self) -> Settings {
        self.store().settings().clone()
    }

    pub fn change(&self, f: impl FnOnce(&mut Settings)) {
        self.store().change(f);
    }

    /// For [`crate::i18n::I18n::new`].
    pub fn language(&self) -> Option<String> {
        let given = self.given.lock().unwrap().language.clone();
        given.or_else(|| match self.settings().language {
            Language::System => None,
            Language::Russian => Some("ru".into()),
            Language::English => Some("en".into()),
            Language::Japanese => Some("ja".into()),
            Language::Korean => Some("ko".into()),
            Language::ChineseSimplified => Some("zh-CN".into()),
            Language::ChineseTraditional => Some("zh-TW".into()),
        })
    }

    /// `None` follows the system.
    pub fn dark(&self) -> Option<bool> {
        let given = self.given.lock().unwrap().dark;
        given.or_else(|| match self.settings().theme {
            Theme::System => None,
            Theme::Light => Some(false),
            Theme::Dark => Some(true),
        })
    }

    pub fn choose_language(&self, language: Language) {
        self.given.lock().unwrap().language = None;
        self.change(|s| s.language = language);
    }

    pub fn choose_theme(&self, theme: Theme) {
        self.given.lock().unwrap().dark = None;
        self.change(|s| s.theme = theme);
    }

    pub fn home_view(&self) -> HomeView {
        let given = *self.given_home.lock().unwrap();
        given.unwrap_or_else(|| layout::view(&self.store().settings().home))
    }

    pub fn choose_home_view(&self, view: HomeView) {
        *self.given_home.lock().unwrap() = None;
        self.change(|s| layout::set_view(&mut s.home, view));
    }

    /// Saves only if something changes. Returns what [`General::undo_home`]
    /// needs.
    pub fn change_home(&self, view: HomeView, accounts: &[&str], change: &Change) -> Option<Value> {
        let mut home = self.store().settings().home.clone();
        let before = layout::change(&mut home, view, accounts, change)?;
        self.change(|s| s.home = home);
        Some(before)
    }

    /// Takes a layout from a file, see [`layout::portable`]. One that is broken
    /// here stays as it is.
    pub fn import_home(&self, view: HomeView, text: &str, accounts: &[&str]) {
        let mut home = self.store().settings().home.clone();
        if layout::portable::apply(&mut home, view, text, accounts) {
            self.change(|s| s.home = home);
        }
    }

    pub fn undo_home(&self, view: HomeView, before: Value) {
        self.change(|s| layout::undo(&mut s.home, view, before));
    }

    /// What the system and the user want. See [`look::Behind`] for what there
    /// is in the end.
    pub fn look(&self, system: System) -> Look {
        let store = self.store();
        let settings = store.settings();
        let look = look::choose_with(system, settings.mac_style, settings.transparency, settings.window_back);
        Look { tint: settings.panel_tint(), ..look }
    }

    pub fn is_demo(&self) -> bool {
        self.demo
    }

    /// Only there does it change something, and in the demo.
    pub fn has_mac_style(&self) -> bool {
        self.demo || Os::THIS == Os::Mac
    }

    /// Only a change sets it, so the zoom with the keyboard still works.
    pub fn apply_scale(&self, ctx: &eframe::egui::Context) {
        let scale = self.settings().scale();
        if self.applied_scale.lock().unwrap().replace(scale) != Some(scale) {
            ctx.set_zoom_factor(scale as f32 / 100.0);
        }
    }

    /// Call it in each frame, before any page.
    pub fn publish_experimental(&self, ctx: &eframe::egui::Context) {
        if let Some(feature) = crate::experimental::take_wanted(ctx) {
            self.change(|settings| settings.experimental.set(feature, true));
        }
        crate::experimental::publish(ctx, self.store().settings().experimental, self.demo);
    }

    /// The version since which there are news to show once, if any.
    pub fn news_since(&self) -> Option<String> {
        self.news_since.lock().unwrap().clone()
    }

    pub fn news_seen(&self) {
        if self.news_since.lock().unwrap().take().is_some() {
            self.change(|s| s.seen.version = VERSION.into());
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    /// Every language of the list is saved under a name that the texts know.
    #[test]
    fn every_language_of_the_setting_has_its_texts() {
        let general = General::pretended(Given::default());
        for (language, code) in [
            (Language::Russian, "ru"),
            (Language::English, "en"),
            (Language::Japanese, "ja"),
            (Language::Korean, "ko"),
            (Language::ChineseSimplified, "zh-CN"),
            (Language::ChineseTraditional, "zh-TW"),
        ] {
            general.choose_language(language);
            let chosen = general.language();
            assert_eq!(chosen.as_deref(), Some(code));
            assert_eq!(crate::i18n::I18n::new(chosen.as_deref()).code(), code);
            let saved = serde_json::to_string(&language).unwrap();
            assert_eq!(serde_json::from_str::<Language>(&saved).unwrap(), language);
            assert_eq!(saved, format!("\"{code}\""));
        }
    }

    #[test]
    fn a_choice_wins_over_the_command_line() {
        let general = General::pretended(Given { language: Some("ru".into()), dark: Some(true) });
        assert_eq!((general.language().as_deref(), general.dark()), (Some("ru"), Some(true)));
        general.choose_language(Language::English);
        assert_eq!((general.language().as_deref(), general.dark()), (Some("en"), Some(true)));
        general.choose_theme(Theme::System);
        general.choose_language(Language::System);
        assert_eq!((general.language(), general.dark()), (None, None));
        general.choose_theme(Theme::Light);
        assert_eq!(general.dark(), Some(false));
    }

    #[test]
    fn only_the_wanted_feature_is_turned_on_and_once() {
        use crate::experimental::{Feature, GROUPS, turn_on};
        let (general, ctx) = (General::pretended(Given::default()), eframe::egui::Context::default());
        let on = || {
            let switches = general.settings().experimental;
            GROUPS.iter().map(|group| group.feature).filter(|one| switches.is_on(*one)).collect::<Vec<_>>()
        };
        general.publish_experimental(&ctx);
        assert_eq!(on(), []);
        turn_on(&ctx, Feature::ByeDpi);
        general.publish_experimental(&ctx);
        assert_eq!(on(), [Feature::ByeDpi]);
        general.change(|settings| settings.experimental.set(Feature::ByeDpi, false));
        general.publish_experimental(&ctx);
        assert_eq!(on(), [], "the user has turned it off again");
    }

    /// Nothing is asked with a broken file, for another folder, in a demo, or
    /// by a second app.
    #[test]
    fn only_an_ordinary_start_checks_for_new_versions() {
        let root = std::env::temp_dir().join(format!("tailsocks-general-updates-{}", std::process::id()));
        std::fs::create_dir_all(&root).unwrap();
        let can = |general: General| general.updates.into_inner().unwrap().can_at_launch;
        let open = |first, default| can(General::open(&root, first, default, Given::default()));
        assert!(open(true, true));
        assert!(!open(false, true) && !open(true, false) && !can(General::pretended(Given::default())));
        std::fs::write(root.join("app.json"), "broken").unwrap();
        assert!(!open(true, true));
        std::fs::remove_dir_all(root).unwrap();
    }

    /// Not in a demo, for a screenshot, or by a second app.
    #[test]
    fn only_the_first_app_looks_whether_it_has_moved() {
        let root = std::env::temp_dir().join(format!("tailsocks-general-moved-{}", std::process::id()));
        std::fs::create_dir_all(&root).unwrap();
        let asks = |general: General| matches!(general.moved.into_inner().unwrap(), Moved::Ask);
        assert!(asks(General::open(&root, true, true, Given::default())));
        assert!(!asks(General::open(&root, false, true, Given::default())));
        assert!(!asks(General::pretended(Given::default())));
        std::fs::remove_dir_all(root).unwrap();
    }

    #[test]
    fn only_a_change_sets_the_scale() {
        let (general, ctx) = (General::pretended(Given::default()), eframe::egui::Context::default());
        let zoom = |keyboard: Option<f32>| {
            let mut zoom = 0.0;
            for _ in 0..2 {
                let mut out = ctx.run_ui(Default::default(), |ui| {
                    keyboard.inspect(|z| ui.ctx().set_zoom_factor(*z));
                    general.apply_scale(ui.ctx());
                });
                out.textures_delta.clear(); // nothing is painted
                zoom = ctx.zoom_factor();
            }
            zoom
        };
        assert_eq!(zoom(None), 1.0);
        general.change(|s| s.scale = 120);
        assert_eq!(zoom(None), 1.2);
        assert_eq!(zoom(Some(1.5)), 1.5, "from the keyboard");
    }

    #[test]
    fn news_are_shown_once_after_an_update() {
        let root = std::env::temp_dir().join(format!("tailsocks-general-{}", std::process::id()));
        std::fs::create_dir_all(&root).unwrap();
        let open = || General::open(&root, true, false, Given::default());
        assert_eq!(open().news_since(), None, "a new installation");
        assert_eq!(open().news_since(), None);

        open().change(|s| s.seen.version = "0.0.1".into());
        let general = open();
        assert_eq!(general.news_since().as_deref(), Some("0.0.1"));
        assert!(!about::changes_since("0.0.1", false).is_empty());
        assert_eq!(open().news_since().as_deref(), Some("0.0.1"), "until the user has seen them");
        general.news_seen();
        assert_eq!((general.news_since(), open().news_since()), (None, None));

        // Turned off they count as seen, so turning them on shows nothing old.
        open().change(|s| (s.seen.version, s.show_news) = ("0.0.1".into(), false));
        assert_eq!(open().news_since(), None);
        open().change(|s| s.show_news = true);
        assert_eq!(open().news_since(), None);

        // After going back to this version, and from before there were news.
        open().change(|s| s.seen.version = "99.0.0".into());
        assert_eq!(open().news_since(), None);
        open().change(|s| s.seen.version.clear());
        assert_eq!(open().news_since().as_deref(), Some(""));
        std::fs::write(root.join("app.json"), "broken").unwrap();
        assert_eq!(open().news_since(), None);
        assert!(open().login_item.is_none(), "it is only for the default folder");
        std::fs::remove_dir_all(root).unwrap();
    }
}
