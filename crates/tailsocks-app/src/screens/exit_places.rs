//! The Mullvad tab of the exit nodes: countries, then cities, then nodes. The
//! grouping is in [`nodes::Tree`]; this draws it, and only the rows that can
//! be seen.

use eframe::egui::{Id, RichText, TextStyle, TextWrapMode, Ui, vec2};
use tailsocks_backend::{Account, Link, Node};

use super::nodes::{self, Country, Found, Kind, Line, Place, Tree};
use crate::design::{Icon, Tokens, parts};
use crate::ui::Cx;

#[derive(Default)]
pub struct Places {
    tree: Tree,
    /// The account whose selected node was shown once. After that, the user
    /// decides what is open.
    seeded: Option<String>,
    /// The devices or the search changed since the last grouping.
    stale: bool,
}

impl Places {
    /// Groups what was found, when it is shown. `again` is that the devices
    /// or the search changed. Says if the list is grouped: without a country
    /// in any node it is flat, as the other tab.
    pub fn update(&mut self, account: &Account, found: &Found, again: bool, search: &str) -> bool {
        self.stale |= again;
        if found.kind != Kind::Mullvad {
            return false;
        }
        if self.stale {
            self.stale = false;
            self.tree.set(&account.peers, &found.peers, search, &account.exit_node);
            if self.tree.grouped() && self.seeded.as_deref() != Some(account.id.as_str()) {
                self.seeded = Some(account.id.clone());
                self.tree.reveal_selected();
            }
        }
        self.tree.grouped()
    }

    /// The rows; `node` draws one node by its index in the account's peers.
    /// Returns the index of the best node of a country, if its row was clicked.
    /// Select it only if it can still be used: see [`best`].
    pub fn list(
        &mut self,
        ui: &mut Ui,
        t: &Tokens,
        cx: &Cx,
        account: &Account,
        can_choose: bool,
        mut node: impl FnMut(&mut Ui, usize, Place),
    ) -> Option<usize> {
        let (mut clicked, mut chosen) = (None, None);
        let tree = &self.tree;
        // From a wide page on, the countries are in two columns.
        let cut = nodes::cut(tree.lines());
        nodes::columns_of(ui, t, tree.lines().len(), cut, |ui, n, place| match tree.lines()[n] {
            Line::Node(i) => node(ui, i, place),
            Line::Best(c) => {
                let found = tree.country(c).best.and_then(|i| Some((i, account.peers.get(i)?)));
                let Some((i, node)) = found else { return };
                let row = |ui: &mut Ui| best(ui, t, cx, account, (tree.country(c), node), place);
                if ui.add_enabled_ui(can_choose, row).inner {
                    chosen = Some(i);
                }
            }
            line => {
                if header(ui, t, cx, account, (tree, line), place) {
                    clicked = Some(line);
                }
            }
        });
        if let Some(line) = clicked {
            self.tree.toggle(line);
        }
        chosen
    }
}

/// The row that selects the best node of a country, with the name of that
/// node. Says if it was clicked: nothing is selected here.
fn best(ui: &mut Ui, t: &Tokens, cx: &Cx, account: &Account, (country, node): (&Country, &Node), place: Place) -> bool {
    let title = cx.i18n.tf("best-title", &[("country", country.name.as_str().into())]);
    let here = !node.id.is_empty() && node.id == account.exit_node && nodes::is_current(cx, account);
    let mark = if here { cx.t("places-selected") } else { String::new() };
    let name = nodes::short_name(node, nodes::domain(account)).to_owned();
    let id = Id::unique(("exit-group", account.id.as_str(), "best", country.key.as_str()));
    let right = |ui: &mut Ui| {
        parts::info(ui, t, cx.i18n, &title, &cx.t("best-info"));
        nodes::line(ui, RichText::new(nodes::join(&[name.clone(), mark])).small().color(t.weak));
    };
    let left = |ui: &mut Ui| {
        ui.add_space(16.0);
        nodes::line(ui, RichText::new(&title).color(t.text));
    };
    let heard = format!("{title}, {name}");
    nodes::row(ui, t, (id, place), Some(&heard), right, left).clicked()
}

/// A country or a city. Says if it was clicked.
fn header(ui: &mut Ui, t: &Tokens, cx: &Cx, account: &Account, (tree, line): (&Tree, Line), place: Place) -> bool {
    let (name, online, total, id, indent) = match line {
        Line::Country(c) => {
            let country = tree.country(c);
            let id = Id::unique(("exit-group", account.id.as_str(), "country", country.key.as_str(), ""));
            (country.name.as_str(), country.online, country.total, id, 0.0)
        }
        Line::City(c, k) => {
            let (country, city) = (tree.country(c), tree.city(c, k));
            let id = Id::unique(("exit-group", account.id.as_str(), "city", country.key.as_str(), city.key.as_str()));
            (city.name.as_str(), city.online, city.total, id, 16.0)
        }
        Line::Node(_) | Line::Best(_) => return false,
    };
    let unknown = if matches!(line, Line::Country(_)) { "places-unknown-country" } else { "places-unknown-city" };
    let name = if name.is_empty() { cx.t(unknown) } else { name.to_owned() };
    // Without the layer nobody knows which are online.
    let count = if cx.view.link == Link::Connected {
        cx.i18n.tf("places-online", &[("online", online.into()), ("total", total.into())])
    } else {
        cx.i18n.tf("places-total", &[("total", total.into())])
    };
    let here = tree.holds_selected(line) && nodes::is_current(cx, account);
    let mark = if here { cx.t("places-selected") } else { String::new() };
    let open = tree.is_open(line);
    let right = |ui: &mut Ui| nodes::line(ui, RichText::new(nodes::join(&[count, mark])).small().color(t.weak));
    let left = |ui: &mut Ui| {
        ui.add_space(indent);
        let side = ui.text_style_height(&TextStyle::Body);
        let (_, rect) = ui.allocate_space(vec2(side, side));
        let icon = if open { Icon::Up } else { Icon::Down };
        icon.paint(ui.painter(), rect, t.text);
        ui.style_mut().wrap_mode = Some(TextWrapMode::Truncate);
        let text = RichText::new(&name).color(t.text);
        nodes::line(ui, if matches!(line, Line::Country(_)) { text.strong() } else { text });
    };
    nodes::row(ui, t, (id, place), Some(name.as_str()), right, left).clicked()
}

#[cfg(test)]
mod tests {
    use eframe::egui::{Event, Ui};
    use tailsocks_backend::{Call, Error, Node};

    use super::super::exit_nodes::Screen;
    use super::super::nodes::testing::{Window, account, node};
    use super::*;

    const SE: (&str, &str, &str, &str) = ("SE", "Sweden", "GOT", "Gothenburg");
    const SE_STO: (&str, &str, &str, &str) = ("SE", "Sweden", "STO", "Stockholm");
    const DE: (&str, &str, &str, &str) = ("DE", "Germany", "BER", "Berlin");
    const GOT_1: &str = "se-got-wg-001.mullvad.ts.net";

    fn mullvad_node(id: &str, name: &str, place: (&str, &str, &str, &str), online: bool) -> Node {
        let (country_code, country, city_code, city) = place;
        Node {
            name: format!("{name}.mullvad.ts.net"),
            exit_node_option: true,
            country_code: country_code.into(),
            country: country.into(),
            city_code: city_code.into(),
            city: city.into(),
            ..node(id, name, "linux", 7, online)
        }
    }

    /// An own exit node, and five of Mullvad's: four with a place.
    fn mullvad() -> Account {
        let own = Node { exit_node_option: true, ..node("own", "home-exit", "linux", 1, true) };
        let nowhere = mullvad_node("m5", "xx-wg-001", ("", "", "", ""), true);
        let peers = vec![
            own,
            mullvad_node("m1", "se-got-wg-001", SE, true),
            mullvad_node("m2", "se-got-wg-002", SE, false),
            mullvad_node("m3", "se-sto-wg-001", SE_STO, true),
            mullvad_node("m4", "de-ber-wg-001", DE, true),
            nowhere,
        ];
        Account { peers, ..account(0) }
    }

    fn tall(account: Account) -> Window {
        let mut window = Window::new(vec![account]);
        window.size.y = 1600.0;
        window
    }

    /// The exit nodes of all sent calls.
    fn sent(window: &Window) -> Vec<String> {
        let calls = window.fake.calls.lock().unwrap();
        let node = |call: &Call| match call {
            Call::Set { exit_node: Some(node), .. } => node.clone(),
            _ => panic!("another call"),
        };
        calls.iter().map(node).collect()
    }

    #[test]
    fn countries_open_into_cities_and_cities_into_nodes_that_can_be_chosen() {
        let mut screen = Screen::default();
        let mut window = tall(mullvad());
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.page(ui, cx);
        window.choose_kind("Mullvad", &mut draw);
        for text in ["Germany", "Sweden", "No country given", "Online: 2 of 3", "Online: 1 of 1"] {
            assert!(window.shows(text), "{text}: {:?}", window.texts());
        }
        assert!(!window.shows("Gothenburg") && !window.shows("mullvad.ts.net"), "{:?}", window.texts());
        window.click("Sweden", &mut draw);
        assert!(window.shows("Gothenburg") && window.shows("Stockholm") && !window.shows(GOT_1));
        window.click("Gothenburg", &mut draw);
        assert!(window.texts().contains(&GOT_1) && window.shows("se-got-wg-002"));
        assert!(!window.shows("se-sto-wg-001"), "its city is closed");
        window.click(GOT_1, &mut draw);
        assert_eq!(sent(&window), ["m1"], "the same call as in the flat list");
        window.click("Sweden", &mut draw);
        assert!(!window.shows("Gothenburg"), "it closes again");
    }

    /// Two lists that do not depend on each other: opening a country moves only
    /// the countries of its own column.
    #[test]
    fn on_a_wide_page_the_countries_are_in_two_columns_that_open_on_their_own() {
        let mut screen = Screen::default();
        let mut window = tall(mullvad());
        window.size = eframe::egui::vec2(1200.0, 1600.0);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.page(ui, cx);
        window.choose_kind("Mullvad", &mut draw);
        let (germany, nowhere) = (window.place("Germany"), window.place("No country given"));
        assert!(nowhere.x > germany.x + 300.0, "{germany:?} {nowhere:?}");
        assert_eq!(nowhere.y, germany.y, "both columns begin at the same height");
        window.click("Sweden", &mut draw);
        assert!(window.shows("Gothenburg"));
        assert_eq!(window.place("No country given"), nowhere, "the other column does not move");
        window.click("No country given", &mut draw);
        assert!(window.shows("xx-wg-001.mullvad.ts.net"), "and a node there can still be reached");
        window.click("xx-wg-001.mullvad.ts.net", &mut draw);
        assert_eq!(sent(&window), ["m5"]);
    }

    /// Opened with Sweden, where m3 is the best one that is online.
    fn ranked(screen: &mut Screen) -> Window {
        let mut a = mullvad();
        for (i, priority) in [(1, 10), (2, 99), (3, 50), (4, 70)] {
            a.peers[i].priority = priority;
        }
        let mut window = tall(a);
        window.choose_kind("Mullvad", &mut |ui, cx| screen.page(ui, cx));
        window.click("Sweden", &mut |ui, cx| screen.page(ui, cx));
        window
    }

    /// The nodes that were chosen as the best. No other call is sent.
    fn offered(window: &Window) -> Vec<String> {
        let calls = window.fake.calls.lock().unwrap();
        let node = |call: &Call| match call {
            Call::UseExitNode { id, node } if id == "a1" => node.clone(),
            _ => panic!("another call"),
        };
        calls.iter().map(node).collect()
    }

    /// As everywhere, there is one change at a time, and only with a click. The
    /// layer asks tailscaled once more: the plain call would not do that.
    #[test]
    fn the_best_of_a_country_is_only_used_after_a_click_and_checked_again() {
        let mut screen = Screen::default();
        let mut window = ranked(&mut screen);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.page(ui, cx);
        assert!(window.hears("Best in Sweden, se-sto-wg-001.mullvad.ts.net"), "{:?}", window.texts());
        assert!(!window.shows("Best in Germany") && offered(&window).is_empty(), "it was only shown");
        let refused =
            Error { reason_code: String::new(), code: "state".into(), message: "the device is offline now".into() };
        window.fake.answers.lock().unwrap().push(Err(refused));
        window.click("Best in Sweden", &mut draw);
        assert_eq!(offered(&window), ["m3"]);
        assert!(window.shows("the device is offline now"), "{:?}", window.texts());

        // It is offline now, so the next one is the best.
        window.change(|a| a.peers[3].online = false);
        window.click("Best in Sweden", &mut draw);
        assert_eq!(offered(&window), ["m3", "m1"]);
        window.click("Best in Sweden", &mut draw);
        assert_eq!(offered(&window).len(), 2, "that change is still going on");
        window.change(|a| a.exit_node = "m1".into());
        window.click("Best in Sweden", &mut draw);
        assert!(window.shows("se-got-wg-001.mullvad.ts.net · chosen here"), "{:?}", window.texts());
        window.fake.view.lock().unwrap().link = Link::Connecting;
        window.change(|a| a.exit_node.clear());
        window.click("Best in Sweden", &mut draw);
        assert_eq!(offered(&window).len(), 2, "it is chosen already, and then nothing is known");
        window.fake.view.lock().unwrap().link = Link::Connected;
        window.change(|a| a.peers.iter_mut().for_each(|n| n.online = false));
        window.settle(&mut draw);
        assert!(!window.shows("Best in"), "nobody can be used");
    }

    #[test]
    fn the_best_fits_and_says_what_it_is() {
        let mut a = mullvad();
        a.peers[1..4].iter_mut().for_each(|n| (n.priority, n.country) = (5, "Country".repeat(9)));
        for (at, mut window) in Window::all(&[a]) {
            let mut screen = Screen::default();
            let title = ("country", "Country".repeat(9).chars().take(40).collect::<String>());
            window.size.y = 1600.0;
            window.choose_kind("Mullvad", &mut |ui, cx| screen.page(ui, cx));
            window.click_named(&title.1, &mut |ui, cx| screen.ui(ui, cx));
            window.assert_readable(&at);
            let title = window.i18n.tf("best-title", &[(title.0, title.1.into())]);
            let info = window.i18n.tf("parts-info", &[("name", title.into())]);
            window.click_named(&info, &mut |ui, cx| screen.ui(ui, cx));
            assert!(window.shows(&window.i18n.t("best-info")), "{at}: {:?}", window.texts());
            assert!(offered(&window).is_empty(), "the explanation selects nothing");
        }
    }

    #[test]
    fn the_node_without_a_country_has_its_own_group() {
        let mut screen = Screen::default();
        let mut window = tall(mullvad());
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.page(ui, cx);
        window.choose_kind("Mullvad", &mut draw);
        window.click("No country given", &mut draw);
        assert!(window.shows("xx-wg-001.mullvad.ts.net"), "{:?}", window.texts());
    }

    #[test]
    fn the_selected_node_is_shown_and_its_group_is_open_at_first() {
        let mut screen = Screen::default();
        let mut window = tall(Account { exit_node: "m3".into(), ..mullvad() });
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.page(ui, cx);
        window.choose_kind("Mullvad", &mut draw);
        assert!(window.texts().contains(&"se-sto-wg-001.mullvad.ts.net"), "{:?}", window.texts());
        assert!(window.shows("chosen here") && !window.shows("de-ber-wg-001"));
        window.click("Sweden", &mut draw);
        assert!(!window.shows("Stockholm"), "the user may close it");
        window.click("Germany", &mut draw);
        window.click("Sweden", &mut draw);
        assert!(window.texts().contains(&"se-sto-wg-001.mullvad.ts.net"), "and it stays as it is");
    }

    #[test]
    fn a_search_finds_nodes_in_closed_groups() {
        let mut screen = Screen::default();
        let mut window = tall(mullvad());
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.page(ui, cx);
        window.choose_kind("Mullvad", &mut draw);
        window.click("Search", &mut draw);
        window.frame(vec![Event::Text("sweden".into())], &mut draw);
        window.settle(&mut draw);
        for text in [GOT_1, "se-got-wg-002", "se-sto-wg-001", "Gothenburg", "Stockholm"] {
            assert!(window.shows(text), "{text}: {:?}", window.texts());
        }
        assert!(!window.shows("Germany") && !window.shows("de-ber-wg-001"));
        window.click("Sweden", &mut draw);
        assert!(window.shows("Gothenburg"), "nothing is folded while it is searched");
    }

    #[test]
    fn exit_nodes_without_places_stay_a_flat_list() {
        let mut a = mullvad();
        a.peers.iter_mut().for_each(|n| (n.country_code, n.country, n.city_code, n.city) = Default::default());
        let mut screen = Screen::default();
        let mut window = tall(a);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.page(ui, cx);
        window.choose_kind("Mullvad", &mut draw);
        assert!(window.shows(GOT_1) && !window.shows("No country given"), "{:?}", window.texts());
    }

    #[test]
    fn without_the_layer_the_counts_do_not_claim_who_is_online() {
        let mut screen = Screen::default();
        let mut window = tall(mullvad());
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.page(ui, cx);
        window.choose_kind("Mullvad", &mut draw);
        window.fake.view.lock().unwrap().link = Link::Connecting;
        window.settle(&mut draw);
        assert!(window.shows("Nodes: 3") && !window.shows("Online: 2 of 3"), "{:?}", window.texts());
    }

    /// Hundreds of nodes, long names, both languages, both sizes.
    #[test]
    fn it_fits_with_many_nodes_and_long_names() {
        let mut many = mullvad();
        for n in 0..300 {
            let name = format!("c{}-t{}-wg-{n:03}", n % 17, n % 5);
            let mut node = mullvad_node(&format!("x{n}"), &name, SE, n % 3 == 0);
            node.country_code = format!("C{}", n % 17);
            node.country = format!("{}{}", "Country".repeat(9), n % 17);
            node.city_code = format!("T{}", n % 5);
            node.city = format!("{}{}", "city".repeat(20), n % 5);
            many.peers.push(node);
        }
        for (at, mut window) in Window::all(&[many]) {
            window.size.y = 1600.0;
            let mut screen = Screen::default();
            window.choose_kind("Mullvad", &mut |ui, cx| screen.page(ui, cx));
            let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
            window.assert_readable(&at);
            window.click("Sweden", &mut draw);
            window.assert_readable(&at);
        }
    }
}
