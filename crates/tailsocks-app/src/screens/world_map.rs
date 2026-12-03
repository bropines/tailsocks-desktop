//! The world map of exit nodes (F054), which the page of exit nodes opens with
//! one row. A mark for each place that has exit nodes, grouped where they are
//! close, with their number. A click on a mark lists its exit nodes under the
//! map, and choosing one there is the choosing of the page of exit nodes: the
//! same row, the same call and the same failure. An exit node that says no
//! place is not on the map: it stays in the list of exit nodes, and the map
//! says how many there are.
//!
//! The outline of the land is a few kilometres of text in the program (see
//! `land_data.rs` and its licence), and the places are what the exit nodes say
//! about themselves, from [`super::places`]. Nothing is loaded from the
//! internet, and nothing runs while the map is not shown.

use std::sync::Arc;

use eframe::egui::{Id, RichText, Ui};
use tailsocks_backend::{Account, Snapshot};

use super::exit_nodes::{self, Changes};
use super::map_input::ZOOM_STEP;
use super::nodes;
use super::places::{self, Asker};
use crate::design::{Icon, Tokens, Tone, parts};
use crate::ui::Cx;
use canvas::{Canvas, Scene};
use placement::{Placement, place_nodes};

mod canvas;
mod geo;
mod land;
mod land_data;
mod placement;

/// What decides whether the places are still right. The snapshot and the
/// answer are compared by their address, and held, so that it cannot be used
/// again.
struct Basis {
    snapshot: Arc<Snapshot>,
    account: String,
    places: Option<Arc<places::Data>>,
}

impl Basis {
    fn same(&self, other: &Basis) -> bool {
        let places = match (&self.places, &other.places) {
            (None, None) => true,
            (Some(a), Some(b)) => Arc::ptr_eq(a, b),
            _ => false,
        };
        places && self.account == other.account && Arc::ptr_eq(&self.snapshot, &other.snapshot)
    }
}

#[derive(Default)]
pub struct Screen {
    open: bool,
    /// The account that the rest is about. Another one starts again.
    account: String,
    asker: Asker,
    canvas: Canvas,
    /// The keys of the places that are listed under the map.
    opened: Vec<String>,
    basis: Option<Basis>,
    placement: Placement,
    /// The place of the exit node in use was listed once, at the beginning.
    started: bool,
    /// A click listed places: the list is brought into view once.
    reveal: bool,
}

/// A line of what is listed under the map.
enum Item {
    /// A number in [`Placement::places`].
    Place(usize),
    /// A number in [`Account::peers`].
    Node(usize),
}

impl Screen {
    pub fn is_open(&self) -> bool {
        self.open
    }

    pub fn open(&mut self) {
        self.open = true;
    }

    /// The title with the way back, and why the last change of the exit node
    /// failed. They do not scroll away.
    pub fn header(&mut self, ui: &mut Ui, cx: &mut Cx) {
        let t = Tokens::new(cx.theme);
        if parts::sub_header(ui, &t, cx.i18n, &cx.t("wmap-title"), |_| {}) {
            self.open = false;
            ui.ctx().request_repaint();
        }
        Changes::of(ui.ctx()).failure(ui, cx);
    }

    /// Everything under the header. Call it only while it is open.
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        if self.account.is_empty() {
            // The first frame: what was chosen before it stays.
            self.account = account.id.clone();
        } else if self.account != account.id {
            *self = Screen { open: self.open, account: account.id.clone(), ..Screen::default() };
        }
        let t = Tokens::new(cx.theme);
        self.asker.update(ui, cx, account);
        self.refresh(cx, account);
        self.problem(ui, &t, cx);
        if self.placement.places.is_empty() {
            return self.nothing(ui, &t, cx);
        }
        let (places_count, nodes_count) = (self.placement.places.len(), self.placement.nodes());
        ui.horizontal_wrapped(|ui| {
            for (icon, name, factor) in
                [(Icon::Plus, "tmap-zoom-in", ZOOM_STEP), (Icon::Minus, "tmap-zoom-out", 1.0 / ZOOM_STEP)]
            {
                if parts::icon_button(ui, &t, icon, &cx.t(name), true).clicked() {
                    self.canvas.zoom(factor);
                }
            }
            if parts::icon_button(ui, &t, Icon::Home, &cx.t("tmap-zoom-home"), true).clicked() {
                self.canvas.home();
            }
            parts::info(ui, &t, cx.i18n, &cx.t("wmap-title"), &cx.t("wmap-info"));
            parts::hint(
                ui,
                &t,
                &cx.i18n.tf("wmap-count", &[("places", places_count.into()), ("nodes", nodes_count.into())]),
            );
        });
        let name = cx.i18n.tf("wmap-name", &[("places", places_count.into()), ("nodes", nodes_count.into())]);
        let scene =
            Scene { account, placement: &self.placement, selected: &account.exit_node, opened: &self.opened, name };
        if let Some(members) = self.canvas.show(ui, &t, cx, &scene) {
            self.opened = members.iter().map(|m| self.placement.places[*m].key.clone()).collect();
            self.reveal = true;
        }
        self.unplaced(ui, &t, cx);
        self.listed(ui, &t, cx, account);
    }

    /// Works out the places again, if what they come from is not the same.
    fn refresh(&mut self, cx: &Cx, account: &Account) {
        let basis = Basis {
            snapshot: cx.view.snapshot.clone(),
            account: account.id.clone(),
            places: self.asker.data().cloned(),
        };
        if self.basis.as_ref().is_some_and(|old| old.same(&basis)) {
            return;
        }
        self.placement = place_nodes(account, basis.places.as_deref());
        self.canvas.changed();
        let exists = |key: &String| self.placement.places.iter().any(|p| p.key == *key);
        self.opened.retain(exists);
        if !self.started && !self.placement.places.is_empty() {
            self.started = true;
            let using =
                |place: &placement::Place| place.nodes.iter().any(|n| account.peers[*n].id == account.exit_node);
            let in_use = self.placement.places.iter().find(|place| using(place));
            self.opened = in_use.map(|place| vec![place.key.clone()]).unwrap_or_default();
        }
        self.basis = Some(basis);
    }

    /// Why the places are not known, with a way to ask again.
    fn problem(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx) {
        let Some(problem) = self.asker.problem.as_ref() else { return };
        let text = cx.i18n.tf("wmap-places-failed", &[("reason", problem.reason(cx.i18n).into())]);
        let retry = |ui: &mut Ui| ui.add(parts::button(t, &cx.t("tmap-retry"), false)).clicked();
        if parts::notice(ui, t, Tone::Warn, &text, retry) {
            self.asker.retry();
        }
    }

    /// There is no map to draw: says why, and leads to the list.
    fn nothing(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx) {
        if self.asker.data().is_some() {
            let (title, line, list) = (cx.t("wmap-none"), cx.t("wmap-none-line"), cx.t("wmap-show-list"));
            if parts::empty_state(ui, t, Icon::Exit, &title, &line, Some(&list)) {
                self.open = false;
            }
        } else if self.asker.is_asking() {
            parts::waiting(ui, &cx.t("wmap-asking"));
        } else if self.asker.problem.is_none() {
            parts::hint(ui, t, &cx.t("wmap-unknown"));
        }
    }

    /// How many exit nodes have no place, and the way to them.
    fn unplaced(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx) {
        let count = self.placement.unplaced.len();
        if count == 0 {
            return;
        }
        ui.horizontal_wrapped(|ui| {
            parts::hint(ui, t, &cx.i18n.tf("wmap-unplaced", &[("count", count.into())]));
            if ui.add(parts::button(t, &cx.t("wmap-show-list"), false)).clicked() {
                self.open = false;
            }
        });
    }

    /// The exit nodes of the places that were clicked. They are the rows of the
    /// page of exit nodes: a click is a choice, and its answer is that page's.
    fn listed(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, account: &Account) {
        // Under a map that fills the window the list is out of sight.
        if std::mem::take(&mut self.reveal) {
            ui.scroll_to_cursor(Some(eframe::egui::Align::TOP));
        }
        let places = &self.placement.places;
        let items: Vec<Item> = places
            .iter()
            .enumerate()
            .filter(|(_, place)| self.opened.contains(&place.key))
            .flat_map(|(n, place)| std::iter::once(Item::Place(n)).chain(place.nodes.iter().map(|n| Item::Node(*n))))
            .collect();
        if items.is_empty() {
            return parts::hint(ui, t, &cx.t("wmap-hint"));
        }
        let changes = Changes::of(ui.ctx());
        let pending = changes.pending(account);
        let can_choose = pending.is_none() && nodes::is_current(cx, account);
        let width = nodes::state_width(ui, cx);
        let mut chosen = None;
        ui.add_enabled_ui(can_choose, |ui| {
            nodes::rows(ui, t, items.len(), |ui, n, place| match items[n] {
                Item::Place(at) => {
                    let (place_title, count) = (canvas::title(account, &places[at]), places[at].nodes.len());
                    let id = Id::unique(("world map place", &account.id, &places[at].key));
                    let right = |ui: &mut Ui| nodes::line(ui, RichText::new(count.to_string()).color(t.weak));
                    let _ = nodes::row(ui, t, (id, place), None, right, |ui| {
                        nodes::line(ui, RichText::new(place_title).strong());
                    });
                }
                Item::Node(peer) => {
                    let node = &account.peers[peer];
                    let wanted = pending.as_deref() == Some(node.id.as_str());
                    // With an empty ID it would turn the exit node off.
                    let ping = Default::default(); // only the page of exit nodes sends any
                    let clicked = exit_nodes::choice(ui, t, cx, account, (node, place, width), wanted, ping);
                    if clicked && !node.id.is_empty() {
                        chosen = Some(node.id.clone());
                    }
                }
            });
        });
        if let Some(id) = chosen {
            changes.select(ui, cx, account, &id);
        }
    }
}

#[cfg(test)]
mod tests {
    use serde_json::{Value, json};
    use tailsocks_backend::{Call, Error, Link, Node};

    use super::super::nodes::testing::{Window, account, node};
    use super::*;

    fn exit(id: &str, name: &str, n: usize) -> Node {
        Node { exit_node_option: true, ..node(id, name, "linux", n, true) }
    }

    /// Two exit nodes in Berlin and one in Sydney, one that says no place,
    /// and a phone.
    fn world() -> Account {
        let peers = vec![
            exit("nB1", "berlin-1", 1),
            exit("nB2", "berlin-2", 2),
            exit("nS", "sydney", 3),
            exit("nX", "nowhere", 4),
            node("nP", "phone", "android", 5, true),
        ];
        Account { peers, ..account(0) }
    }

    fn place(id: &str, code: &str, city: &str, lat: f64, lon: f64) -> Value {
        let location =
            json!({ "country": "Land", "country_code": "LL", "city": city, "city_code": code, "lat": lat, "lon": lon });
        json!({ "id": id, "location": location })
    }

    fn answer() -> Value {
        let (berlin, sydney) = (("BER", "Berlin", 52.52, 13.4), ("SYD", "Sydney", -33.87, 151.21));
        let at = |id, (code, city, lat, lon)| place(id, code, city, lat, lon);
        json!({ "devices": [at("nB1", berlin), at("nB2", berlin), at("nS", sydney)] })
    }

    fn asked(window: &Window) -> usize {
        let calls = window.fake.calls.lock().unwrap();
        calls.iter().filter(|c| matches!(c, Call::Places { .. })).count()
    }

    /// The exit nodes that were chosen. No other call changes one.
    fn chosen(window: &Window) -> Vec<String> {
        let calls = window.fake.calls.lock().unwrap();
        let choice = |call: &Call| match call {
            Call::Set { id, connected: None, exit_node: Some(node) } if id == "a1" => Some(node.clone()),
            Call::Places { .. } => None,
            _ => panic!("another call"),
        };
        calls.iter().filter_map(choice).collect()
    }

    fn page(screen: &mut Screen, ui: &mut Ui, cx: &mut Cx) {
        screen.header(ui, cx);
        let account = cx.account().unwrap().clone();
        screen.ui(ui, cx, &account);
    }

    fn open(answers: Vec<Result<Value, Error>>, account: Account) -> (Screen, Window) {
        let mut window = Window::new(vec![account]);
        window.size.y = 900.0;
        window.fake.answers.lock().unwrap().extend(answers);
        (Screen { open: true, ..Screen::default() }, window)
    }

    #[test]
    fn marks_the_places_that_exit_nodes_say_and_counts_those_that_say_none() {
        let (mut screen, mut window) = open(vec![Ok(answer())], world());
        let mut draw = |ui: &mut Ui, cx: &mut Cx| page(&mut screen, ui, cx);
        window.settle(&mut draw);
        assert_eq!(asked(&window), 1);
        assert!(
            window.hears("Berlin, Land, exit nodes: 2") && window.hears("Sydney, Land, exit nodes: 1"),
            "{:?}",
            window.texts()
        );
        assert!(window.shows("Exit nodes without a place: 1"), "{:?}", window.texts());
        assert!(window.shows("Choose a place"), "nothing is listed before a place is chosen");
        assert!(!window.shows("berlin-1") && !window.shows("phone") && !window.shows("nowhere"));
        // That one is in the list of exit nodes, which this leads to.
        window.click("Show the list", &mut draw);
        assert!(!screen.is_open());
    }

    #[test]
    fn choosing_in_the_list_under_the_map_is_choosing_on_the_page_of_exit_nodes() {
        let (mut screen, mut window) = open(vec![Ok(answer())], world());
        let mut draw = |ui: &mut Ui, cx: &mut Cx| page(&mut screen, ui, cx);
        window.click_named("Berlin, Land, exit nodes: 2", &mut draw);
        assert!(window.shows("berlin-1") && window.shows("berlin-2") && !window.shows("sydney"));
        assert!(chosen(&window).is_empty(), "a click on a place chooses nothing");
        window.click("berlin-2", &mut draw);
        assert_eq!(chosen(&window), ["nB2"]);
        // One change at a time, whatever the page.
        window.click("berlin-1", &mut draw);
        assert_eq!(chosen(&window), ["nB2"]);

        // The layer says that it is chosen: the row says so, and nothing is sent again.
        window.change(|a| a.exit_node = "nB2".into());
        window.settle(&mut draw);
        assert!(window.shows("berlin-2"));
    }

    #[test]
    fn a_refusal_is_shown_with_its_reason_at_the_top() {
        let (mut screen, mut window) = open(vec![Ok(answer())], world());
        let mut draw = |ui: &mut Ui, cx: &mut Cx| page(&mut screen, ui, cx);
        window.click_named("Sydney, Land, exit nodes: 1", &mut draw);
        let refused = Error { reason_code: String::new(), code: "failed".into(), message: "it was refused".into() };
        window.fake.answers.lock().unwrap().push(Err(refused));
        window.click("sydney", &mut draw);
        assert!(window.shows("Could not switch to sydney: it was refused"), "{:?}", window.texts());
    }

    #[test]
    fn the_place_of_the_exit_node_in_use_is_listed_at_the_start() {
        let mut a = world();
        a.exit_node = "nS".into();
        let (mut screen, mut window) = open(vec![Ok(answer())], a);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| page(&mut screen, ui, cx);
        window.settle(&mut draw);
        assert!(window.shows("sydney") && !window.shows("berlin-1") && !window.shows("Choose a place"));
    }

    #[test]
    fn says_why_there_is_no_map_and_asks_again_only_when_told() {
        let e = Error { reason_code: String::new(), code: "failed".into(), message: "no such method".into() };
        let (mut screen, mut window) = open(vec![Err(e)], world());
        let mut draw = |ui: &mut Ui, cx: &mut Cx| page(&mut screen, ui, cx);
        window.settle(&mut draw);
        assert!(window.shows("Places could not be asked for") && window.shows("no such method"));
        assert!(!window.hears("Berlin, Land, exit nodes: 2"));
        (0..20).for_each(|_| window.frame(vec![], &mut draw));
        assert_eq!(asked(&window), 1);
        window.fake.answers.lock().unwrap().push(Ok(answer()));
        window.click("Try again", &mut draw);
        assert_eq!(asked(&window), 2);
        assert!(window.hears("Berlin, Land, exit nodes: 2") && !window.shows("no such method"));
    }

    #[test]
    fn when_no_exit_node_says_where_it_is_the_list_is_the_way() {
        let (mut screen, mut window) = open(vec![Ok(json!({ "devices": [] }))], world());
        let mut draw = |ui: &mut Ui, cx: &mut Cx| page(&mut screen, ui, cx);
        window.settle(&mut draw);
        assert!(window.shows("No exit node says where it is"), "{:?}", window.texts());
        window.click("Show the list", &mut draw);
        assert!(!screen.is_open());
    }

    #[test]
    fn nothing_is_asked_or_claimed_without_current_devices() {
        let (mut screen, mut window) = open(vec![], world());
        window.fake.view.lock().unwrap().link = Link::Connecting;
        let mut draw = |ui: &mut Ui, cx: &mut Cx| page(&mut screen, ui, cx);
        window.settle(&mut draw);
        assert_eq!(asked(&window), 0);
        assert!(window.shows("Places are not known now"), "{:?}", window.texts());
        assert!(!window.shows("Exit nodes without a place"), "nobody knows that");
    }

    #[test]
    fn close_places_are_one_mark_with_their_number_and_zooming_in_parts_them() {
        let nearby = [
            ("nB1", "AMS", "Amsterdam", 52.37, 4.90),
            ("nB2", "BRU", "Brussels", 50.85, 4.35),
            ("nS", "FRA", "Frankfurt", 50.11, 8.68),
        ];
        let devices: Vec<Value> =
            nearby.iter().map(|(id, code, city, lat, lon)| place(id, code, city, *lat, *lon)).collect();
        let (mut screen, mut window) = open(vec![Ok(json!({ "devices": devices }))], world());
        window.settle(&mut |ui, cx| page(&mut screen, ui, cx));
        let marks = screen.canvas.marks();
        assert!(marks.len() < 3 && marks.iter().any(|m| m.len() > 1), "{marks:?}");
        let together: usize = marks.iter().filter(|m| m.len() > 1).map(|m| m.len()).sum();
        window.click_named(&format!("Exit nodes together: {together}"), &mut |ui, cx| page(&mut screen, ui, cx));
        assert!(screen.canvas.scale().is_some(), "it zoomed in");
        window.settle(&mut |ui, cx| page(&mut screen, ui, cx));
        assert_eq!(screen.canvas.marks().len(), 3, "now each place has its own mark");
        window.click_named("Brussels, Land, exit nodes: 1", &mut |ui, cx| page(&mut screen, ui, cx));
        assert!(window.shows("berlin-2"));
    }

    /// Otherwise it grows under the pointer, and its marks are grouped again.
    #[test]
    fn scrolling_changes_neither_the_size_nor_the_marks() {
        let (mut screen, mut window) = open(vec![Ok(answer())], world());
        window.size = eframe::egui::vec2(600.0, 560.0);
        let mut seen = Vec::new();
        for offset in [0.0, 30.0, 60.0, 0.0] {
            let mut top = 0.0;
            window.settle(&mut |ui, cx| {
                let area = eframe::egui::ScrollArea::vertical().auto_shrink(false).vertical_scroll_offset(offset);
                area.show(ui, |ui| {
                    top = ui.cursor().top();
                    crate::design::layout::measure(ui, 560.0, |ui| page(&mut screen, ui, cx));
                    ui.add_space(800.0);
                });
            });
            seen.push((top, screen.canvas.size(), screen.canvas.marks()));
        }
        assert!((seen[0].0 - seen[2].0 - 60.0).abs() < 1.0, "CONTROL: it was scrolled: {seen:?}");
        let (_, height) = seen[0].1.expect("it was drawn");
        assert!((210..320).contains(&height), "CONTROL: it is not at its limits: {height}");
        for (_, size, marks) in &seen {
            assert_eq!((size, marks), (&seen[0].1, &seen[0].2));
        }
    }

    #[test]
    fn everything_fits_in_both_languages_and_both_styles() {
        for (at, mut window) in Window::all(&[world()]) {
            window.fake.answers.lock().unwrap().push(Ok(answer()));
            let mut screen = Screen { open: true, ..Screen::default() };
            window.settle(&mut |ui, cx| page(&mut screen, ui, cx));
            window.click_named(
                &window.i18n.tf("wmap-marker", &[("place", "Berlin, Land".into()), ("count", 2.into())]),
                &mut |ui, cx| page(&mut screen, ui, cx),
            );
            // The list is below the map, and the click brings it into view.
            window.frame(vec![eframe::egui::Event::PointerGone], &mut |ui, cx| page(&mut screen, ui, cx));
            let seen = window.walk(&at, &mut |ui, cx| page(&mut screen, ui, cx));
            assert!(seen.iter().any(|text| text == "berlin-1"), "{at}: {seen:?}");
        }
    }

    /// In a small window the list is under the map. A click on a place shows it
    /// there, and not out of sight.
    #[test]
    fn a_click_on_a_place_brings_its_list_into_view_in_a_small_window() {
        let mut window = Window::new(vec![world()]);
        window.size = eframe::egui::vec2(536.0, 325.0);
        window.fake.answers.lock().unwrap().push(Ok(answer()));
        let mut screen = Screen { open: true, ..Screen::default() };
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            let area = eframe::egui::ScrollArea::vertical().auto_shrink(false);
            area.show(ui, |ui| page(&mut screen, ui, cx));
        };
        window.settle(&mut draw);
        assert!(!window.shows("berlin-1"));
        window.click_named("Berlin, Land, exit nodes: 2", &mut draw);
        window.settle(&mut draw);
        assert!(window.shows("berlin-1") && window.shows("berlin-2"), "{:?}", window.texts());
    }
}
