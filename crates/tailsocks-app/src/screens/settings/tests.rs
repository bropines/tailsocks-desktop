//! Draws the settings as the window does, with their header and next to the
//! navigation.

use std::sync::Arc;
use std::time::Duration;

use eframe::egui::{CentralPanel, Event, Frame, Id, Margin, Panel, Pos2, Vec2, pos2, vec2};
use pinus_egui_kit::theme::{Preset, Theme};
use tailsocks_backend::{Account, Backend, Link, Snapshot, View};

use super::*;
use crate::design::navigation::{self, Item};
use crate::design::parts::testing::{self, SMALLEST, USUAL, key, middle, press};

mod experimental;

const LARGE: Vec2 = vec2(1300.0, 800.0);
/// So high that nothing has to be scrolled to.
const HIGH: f32 = 2600.0;

/// Accounts like those of the demo, and everything else that the pages need.
struct Window {
    window: testing::Window,
    theme: Theme,
    backend: Arc<dyn Backend>,
    view: View,
    account: Option<String>,
    page: Page,
    screen: Screen,
}

impl Window {
    fn new(preset: Preset, language: &str, size: Vec2, accounts: usize) -> Window {
        let backend: Arc<dyn Backend> = crate::demo::backend(false);
        let demo = backend.view();
        let accounts: Vec<Account> = demo.snapshot.accounts[..accounts].to_vec();
        let account = accounts.first().map(|account| account.id.clone());
        let agents = demo.snapshot.agents.clone(); // an older layer has no rows for them
        let snapshot = Arc::new(Snapshot { seq: 1, accounts, agents, ..Snapshot::default() });
        let view = View { link: Link::Connected, snapshot };
        let window = testing::Window::new(preset, language, size);
        crate::experimental::show_all(&window.ctx);
        // The pages and the parts need exactly the same colours.
        let theme = crate::design::apply(&window.ctx, preset.theme(true), Default::default());
        window.ctx.all_styles_mut(|style| style.animation_time = 0.0);
        Window { window, theme, backend, view, account, page: Page::Settings, screen: Screen::default() }
    }

    fn frame(&mut self, events: Vec<Event>) {
        let (backend, view, theme) = (&self.backend, &self.view, &self.theme);
        let (account, page, screen) = (&mut self.account, &mut self.page, &mut self.screen);
        self.window.frame(events, |ui, t, i18n| {
            let items = [Item { page: Page::Settings, icon: Icon::Settings, text: i18n.t("app-settings") }];
            navigation::show(ui, t, i18n, &items, Page::Settings);
            let side = t.side(parts::is_narrow(ui.ctx()));
            let mut cx = Cx { backend, view, i18n, theme, account, page };
            let bar = Panel::top("header").frame(Frame::new().inner_margin(Margin::symmetric(side, 0)));
            bar.show(ui, |ui| screen.header(ui, &mut cx));
            let central = CentralPanel::default().frame(Frame::new().inner_margin(Margin::symmetric(side, 8)));
            let area = ScrollArea::vertical().id_salt(("page", screen.open_part())).auto_shrink(false);
            central.show(ui, |ui| {
                area.show(ui, |ui| {
                    ui.set_max_width(ui.available_width() - SCROLL_BAR);
                    screen.ui(ui, &mut cx);
                });
            });
        });
    }

    fn settle(&mut self) {
        (0..5).for_each(|_| self.frame(vec![]));
    }

    /// Opens a page, or the list, as if nothing else had been done.
    fn open(&mut self, category: Option<&'static Category>) {
        self.screen = Screen { open: category.map(|category| category.title), ..Screen::default() };
        self.settle();
        // The start at login and confirmation capability are looked up on other threads.
        for _ in 0..400 {
            if !self.window.shows(&self.t("general-login-checking")) {
                return;
            }
            std::thread::sleep(Duration::from_millis(5));
            self.settle();
        }
        panic!("the settings checks never finished");
    }

    /// Clicks what a screen reader calls so.
    fn click(&mut self, name: &str) {
        self.settle();
        let pos = middle(self.window.named(name));
        press(pos).into_iter().for_each(|event| self.frame(vec![event]));
        self.frame(vec![Event::PointerMoved(pos2(1.0, 1.0))]);
        self.settle();
    }

    fn press(&mut self, pressed: Key) {
        self.frame(vec![key(pressed)]);
        self.settle();
    }

    fn t(&self, id: &str) -> String {
        self.window.i18n.t(id)
    }

    fn texts(&self) -> Vec<&str> {
        self.window.texts.iter().map(|(text, _)| text.as_str()).collect()
    }

    /// Exactly this text.
    fn has(&self, text: &str) -> bool {
        self.window.texts.iter().any(|(shown, _)| shown == text)
    }

    /// Where something is marked.
    fn marks(&self) -> Vec<Rect> {
        let fill = self.window.t.focus.gamma_multiply(0.12);
        self.window.fills.iter().filter(|(_, color)| *color == fill).map(|(rect, _)| *rect).collect()
    }

    /// No text is over another one or cut off, none is a long paragraph, and
    /// no two widgets have the same ID, which egui would write over them.
    fn assert_fits(&self, at: &str) {
        self.window.assert_fits(at);
        assert!(!self.window.shows("use of widget ID"), "{at}: {:?}", self.texts());
        for ((text, _), rows) in self.window.texts.iter().zip(&self.window.rows) {
            assert!(*rows <= 2, "{at}: {rows} rows: {text:?}");
        }
        let texts: Vec<_> = self.window.texts.iter().filter(|(text, _)| !text.is_empty()).collect();
        for (n, (text, rect)) in texts.iter().enumerate() {
            for (other, place) in &texts[n + 1..] {
                let over = rect.shrink(1.0).intersects(place.shrink(1.0));
                assert!(!over, "{at}: {text:?} {rect:?} is over {other:?} {place:?}");
            }
        }
    }
}

/// Those with a page of their own here.
fn pages() -> impl Iterator<Item = &'static Category> {
    table::all().filter(|category| !matches!(category.opens, Opens::Page(_)))
}

/// What this system has, with the page where it is.
fn settings() -> impl Iterator<Item = (&'static Category, &'static table::Setting)> {
    let all = pages().flat_map(|category| category.settings.iter().map(move |setting| (category, setting)));
    all.filter(|(_, setting)| (setting.here)(Os::THIS))
}

#[test]
fn everything_fits_on_every_page() {
    for (preset, size) in [(Preset::Adwaita, SMALLEST), (Preset::Mac, USUAL), (Preset::Fluent, LARGE)] {
        for (language, accounts) in ["en", "ru"].into_iter().flat_map(|language| [0, 1, 3].map(|n| (language, n))) {
            let mut window = Window::new(preset, language, size, accounts);
            for category in std::iter::once(None).chain(pages().map(Some)) {
                // As it is, and then so high that nothing has to be scrolled.
                for height in [size.y, HIGH] {
                    window.window.size.y = height;
                    window.open(category);
                    let title = category.map_or("app-settings", |category| category.title);
                    let at = format!("{title}, {preset:?}, {language}, {size:?}, {accounts} accounts, {height}");
                    assert!(window.has(&window.t(title)), "{at}: {:?}", window.texts());
                    window.assert_fits(&at);
                }
            }
        }
    }
}

/// What the table, and with it the search, says about a page is on it and on
/// no other one.
#[test]
fn every_setting_is_on_the_page_of_its_category_and_on_no_other() {
    for language in ["en", "ru"] {
        let mut window = Window::new(Preset::Mac, language, vec2(SMALLEST.x, HIGH), 1);
        for category in pages() {
            window.open(Some(category));
            for (other, setting) in settings() {
                let at = format!("{language}, {} on {}", setting.title, category.title);
                let shown = window.has(&window.t(setting.title));
                assert_eq!(shown, other.title == category.title, "{at}: {:?}", window.texts());
            }
        }
    }
}

/// In a narrow window with "Back", and in a wide one next to the list.
#[test]
fn the_list_leads_to_every_page_and_back_leads_to_the_list() {
    for (width, narrow) in [(SMALLEST.x, true), (LARGE.x, false)] {
        let mut window = Window::new(Preset::Mac, "en", vec2(width, HIGH), 3);
        for category in pages() {
            window.open(None);
            let (title, search) = (window.t(category.title), window.t("more-search"));
            window.click(&title);
            let at = format!("{title}, {width}: {:?}", window.texts());
            assert_eq!(window.screen.open, Some(category.title), "{at}");
            for (_, setting) in settings().filter(|(other, _)| other.title == category.title) {
                assert!(window.has(&window.t(setting.title)), "{at}");
            }
            assert_eq!(window.has(&search), !narrow, "{at}");
            if narrow {
                window.click("Back");
                assert!(window.screen.open.is_none() && window.has(&search), "{:?}", window.texts());
            } else {
                assert_eq!(window.window.named(&title).is_selected(), Some(true), "{at}");
            }
        }
    }
}

/// The open page is still open after other pages, but it is not saved.
#[test]
fn the_open_page_stays_open() {
    let mut window = Window::new(Preset::Mac, "en", SMALLEST, 1);
    let before = window.screen.general.general.settings();
    window.click("Protection");
    let screen = std::mem::take(&mut window.screen);
    window.settle(); // as if it was another page
    window.screen = screen;
    window.settle();
    assert_eq!(window.screen.open, Some("settings-protection"));
    assert!(window.has("Kill switch") && window.screen.general.general.settings() == before);
}

#[test]
fn keys_go_back_only_if_nothing_else_needs_them() {
    let (none, alt) = (Modifiers::NONE, Modifiers::ALT);
    for mac in [true, false] {
        assert!(goes_back(Key::Escape, none, mac) && goes_back(Key::BrowserBack, none, mac));
        assert!(!goes_back(Key::Escape, alt, mac) && !goes_back(Key::ArrowLeft, none, mac));
        assert!(!goes_back(Key::OpenBracket, none, mac) && !goes_back(Key::A, none, mac));
        assert_eq!(goes_back(Key::ArrowLeft, alt, mac), !mac);
        assert_eq!(goes_back(Key::OpenBracket, Modifiers::COMMAND, mac), mac);
    }

    let mut window = Window::new(Preset::Mac, "en", SMALLEST, 1);
    let is_open = |window: &Window| window.screen.open.is_some();
    window.click("Protection");
    window.click("More about “Kill switch”");
    window.press(Key::Escape);
    assert!(is_open(&window), "it only closes the description");
    window.press(Key::Escape);
    assert!(!is_open(&window), "now it goes back");

    window.click("Account");
    let field = Id::unique((window.account.as_ref().unwrap(), "name"));
    window.window.ctx.memory_mut(|memory| memory.request_focus(field));
    window.settle();
    assert_eq!(window.window.ctx.memory(|memory| memory.focused()), Some(field));
    window.press(Key::Escape);
    assert!(is_open(&window), "it only leaves the field");
    window.press(Key::Escape);
    assert!(!is_open(&window));
    window.press(Key::Escape);
    assert!(!is_open(&window) && window.page == Page::Settings, "there is nothing to go back to");
}

#[test]
fn every_result_leads_to_its_setting() {
    let mut window = Window::new(Preset::Mac, "ru", vec2(SMALLEST.x, HIGH), 3);
    for (category, setting) in settings() {
        window.open(None);
        let title = window.t(setting.title);
        window.screen.query = title.clone();
        window.settle();
        let category_title = window.t(category.title);
        assert!(window.has(&title) && window.has(&category_title), "{title}: {:?}", window.texts());
        window.click(&title);
        assert_eq!(window.screen.open, Some(category.title), "{title}");
        assert_eq!(window.screen.mark.as_ref().map(|mark| mark.title), Some(setting.title));
        assert_eq!(window.screen.query, title, "Back leads to the results");
    }
}

/// The setting is in sight and marked. After a while the mark is gone, and
/// nothing has moved.
#[test]
fn a_found_setting_is_in_sight_and_marked_for_a_moment() {
    for size in [SMALLEST, LARGE] {
        let mut window = Window::new(Preset::Mac, "ru", size, 3);
        for (category, setting) in settings() {
            window.open(Some(category)); // so that everything on it is known
            let general = window.screen.general.general.clone();
            window.screen.show(setting.title);
            window.settle();
            let (title, found) = (window.t(setting.title), window.marks());
            let at = format!("{title}, {size:?}");
            assert_eq!(found.len(), 1, "{at}: {found:?}");
            let screen = Rect::from_min_size(Pos2::ZERO, size).expand(1.0);
            assert!(screen.contains_rect(found[0]), "{at}: {found:?} cannot be seen");
            let inside = |(text, rect): &&(String, Rect)| *text == title && found[0].expand(1.0).contains_rect(*rect);
            assert_eq!(window.window.texts.iter().filter(inside).count(), 1, "{at}: another row is marked");

            let before = window.window.texts.clone();
            window.screen.mark.as_mut().unwrap().until = Some(f64::MIN);
            window.settle();
            assert!(window.screen.mark.is_none() && window.marks().is_empty(), "{at}");
            assert_eq!(window.window.texts, before, "{at}: something has moved");
            assert!(Arc::ptr_eq(&general, &window.screen.general.general));
        }
    }
}

/// The search keeps what was typed, and says if there is nothing.
#[test]
fn the_search_stays_and_says_if_nothing_is_found() {
    let mut window = Window::new(Preset::Mac, "en", SMALLEST, 1);
    window.screen.query = "zzzzqqq".into();
    window.settle();
    assert!(window.has(&window.t("more-search-none")) && !window.has("Protection"));
    window.screen.query = "magicdns".into();
    window.click("DNS of the tailnet (MagicDNS)");
    assert_eq!(window.screen.open, Some("settings-dns"));
    window.click("Back");
    assert!(window.screen.query == "magicdns" && window.has("DNS of the tailnet (MagicDNS)"));

    // Another page can lead here too, also while something else is open.
    window.screen.show("protection-kill-switch");
    window.settle();
    assert!(window.screen.open == Some("settings-protection") && window.has("Kill switch"));
    window.screen.show("no such setting");
    assert!(window.screen.open.is_none() && window.screen.mark.is_none());
}

/// It says how it has understood the query, and a category is a result too.
#[test]
fn enter_opens_the_first_result() {
    let mut window = Window::new(Preset::Mac, "en", SMALLEST, 1);
    let search = window.t("more-search");
    window.click(&search);
    window.frame(vec![Event::Text("ghjrcb".into())]);
    window.settle();
    assert!(window.has("Results for “прокси”"), "{:?}", window.texts());
    window.assert_fits("the results");
    window.press(Key::Enter);
    assert_eq!(window.screen.open, Some("settings-proxies"), "{:?}", window.texts());
    assert!(window.screen.mark.is_some());

    window.click("Back");
    window.screen.query = "censorship".into();
    window.settle();
    assert!(window.has("censorship"), "the word that is not shown: {:?}", window.texts());
    window.click("Getting past blocks");
    assert!(window.screen.open == Some("settings-bypass") && window.screen.mark.is_none());

    window.click("Back");
    window.screen.query = "killswitch banana".into();
    window.settle();
    assert!(window.has(&window.t("find-closest")) && window.has("Kill switch"), "{:?}", window.texts());
}

/// What goes past the kill switch is visible where that is, and leads to its
/// own setting.
#[test]
fn the_kill_switch_leads_to_the_networks_past_it() {
    let mut window = Window::new(Preset::Mac, "en", vec2(SMALLEST.x, HIGH), 1);
    let mut accounts = window.view.snapshot.accounts.clone();
    accounts[0].options.kill_switch_allow = "10.0.0.0/8".into();
    window.view.snapshot = Arc::new(Snapshot { seq: 2, accounts, ..Snapshot::default() });
    window.screen.show("protection-kill-switch");
    window.settle();
    assert!(window.window.shows("Past the kill switch: 1"), "{:?}", window.texts());
    window.click("Allowed networks");
    assert_eq!(window.screen.open, Some("settings-connection"));
    assert_eq!(window.screen.mark.as_ref().map(|mark| mark.title), Some("networks"));
    assert!(window.has("10.0.0.0/8"));
}

#[test]
fn the_pages_of_an_account_say_which_one_they_change() {
    let of_account: Vec<_> = pages().filter(|category| matches!(category.opens, Opens::Account(_))).collect();
    assert!(of_account.len() >= 6);
    for (accounts, link) in [(0, Link::Connected), (0, Link::Connecting), (1, Link::Connected)] {
        for category in &of_account {
            let mut window = Window::new(Preset::Fluent, "en", USUAL, accounts);
            window.view.link = link.clone();
            window.open(Some(*category));
            let at = format!("{}, {accounts}, {link:?}: {:?}", category.title, window.texts());
            let none = accounts == 0 && link == Link::Connected;
            assert_eq!(window.has("Personal"), accounts == 1, "{at}");
            assert_eq!(window.has("There is no account"), none, "{at}");
            if none {
                window.click("Open the accounts");
                assert_eq!(window.page, Page::Accounts);
            }
        }
    }
    // With several accounts, the page follows the choice.
    let mut window = Window::new(Preset::Fluent, "en", vec2(USUAL.x, HIGH), 3);
    window.account = window.view.snapshot.accounts.get(1).map(|account| account.id.clone());
    for category in of_account {
        window.open(Some(category));
        assert!(window.has("Home lab") && !window.has("Personal"), "{:?}", window.texts());
    }
}

/// What's new and the licences take the place of everything, and leaving them
/// leads back to the page that has opened them.
#[test]
fn the_long_texts_lead_back_to_their_page() {
    for width in [SMALLEST.x, LARGE.x] {
        let mut window = Window::new(Preset::Mac, "en", vec2(width, HIGH), 1);
        for name in ["What's new", "Licences of other software"] {
            window.open(table::category_of("updates-betas"));
            let part = window.screen.open_part();
            window.click(name);
            assert!(window.screen.open_part() != part && !window.has("Beta versions"), "{name}");
            window.click("Back");
            assert!(window.screen.open_part() == part && window.has("Beta versions"), "{name}");
            window.click(name);
            window.press(Key::Escape);
            assert!(window.screen.open_part() == part && window.has("Beta versions"), "{name}");
        }
    }
}

/// With room for it the list and a page are together. Without, there is one
/// of them, and the page has "Back".
#[test]
fn the_list_and_the_page_are_together_only_when_there_is_room() {
    for preset in [Preset::Mac, Preset::Fluent] {
        for (width, together) in [(1200.0, true), (700.0, false)] {
            let mut window = Window::new(preset, "en", vec2(width, HIGH), 1);
            window.open(table::category_of("protection-kill-switch"));
            let at = format!("{preset:?} {width}: {:?}", window.texts());
            assert!(window.has("Kill switch"), "the page: {at}");
            assert_eq!(window.has(&window.t("more-search")), together, "the list: {at}");
            assert_eq!(window.has("Account"), together, "its categories: {at}");
            let back = window.window.heard.iter().any(|node| node.label() == Some("Back"));
            assert_eq!(back, !together, "{at}");
            window.assert_fits(&at);
        }
    }
}

/// Next to the page, the categories of macOS are a source list: rows of 30
/// points, without the state, and the open one selected.
#[test]
fn on_macos_the_categories_next_to_a_page_are_a_source_list() {
    let mut window = Window::new(Preset::Mac, "en", vec2(1300.0, HIGH), 1);
    window.open(table::category_of("protection-kill-switch"));
    for category in pages() {
        let title = window.t(category.title);
        let bounds = window.window.named(&title).bounds().expect("a place");
        assert!((bounds.y1 - bounds.y0 - source::ROW as f64).abs() < 0.5, "{title}: {bounds:?}");
        let open = category.title == "settings-protection";
        assert_eq!(window.window.named(&title).is_selected(), Some(open), "{title}");
    }
    let stated = |text: &&str| text.starts_with("Theme: ") || text.starts_with("Version ");
    assert!(!window.texts().iter().any(stated), "the state is not in the list: {:?}", window.texts());
    // And a click opens another category.
    window.click("Updates");
    assert_eq!(window.screen.open, Some("settings-updates"), "{:?}", window.texts());
}
