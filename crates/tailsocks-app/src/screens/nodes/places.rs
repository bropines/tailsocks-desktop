//! Exit nodes by country and city. Only plain functions: [`Tree::set`] runs
//! when the devices or the search change, never in a frame.
//!
//! What a node says about its place comes from the tailnet, so it is only
//! text: it is cleaned, cut to a length, and never used for anything else than
//! showing and sorting.

use std::cmp::Ordering;
use std::collections::{HashMap, HashSet};
use std::iter::Peekable;
use std::str::Chars;

use tailsocks_backend::Node;

/// The longest name of a country or a city that is kept.
const LONGEST: usize = 40;

/// One country, or the nodes that say none.
#[derive(Debug, Default, PartialEq)]
pub struct Country {
    /// The same for a country however it is spelled: its code, or its name
    /// in lower case. Empty for the nodes without a country.
    pub key: String,
    /// Empty for the nodes without a country.
    pub name: String,
    pub online: usize,
    pub total: usize,
    pub cities: Vec<City>,
    /// See [`best`]. An index in the account's peers.
    pub best: Option<usize>,
}

#[derive(Debug, Default, PartialEq)]
pub struct City {
    /// Empty for the nodes without a city.
    pub key: String,
    pub name: String,
    pub online: usize,
    pub total: usize,
    /// Indexes in the account's peers: online ones first, then the highest
    /// priority.
    pub nodes: Vec<usize>,
}

/// What a row of the list is: a country, the best node of a country, a city
/// (country, city) or a node (its index in the account's peers).
#[derive(Clone, Copy, Debug, PartialEq)]
pub enum Line {
    Country(usize),
    Best(usize),
    City(usize, usize),
    Node(usize),
}

/// The node with the highest priority, as tailscaled compares them, of those
/// that can be used now. The first of several, so that it stays the same. If
/// none has a priority, or there is only one node, there is no best one.
fn best(peers: &[Node], country: &Country) -> Option<usize> {
    let all = country.cities.iter().flat_map(|city| &city.nodes).copied();
    let can_use = |i: &usize| {
        let node = &peers[*i];
        node.online && !node.expired && node.exit_node_option && !node.id.is_empty()
    };
    let first = |a: usize, b: usize| if peers[b].priority > peers[a].priority { b } else { a };
    let found = all.filter(can_use).reduce(first);
    found.filter(|i| peers[*i].priority > 0 && country.total > 1 && !country.key.is_empty())
}

/// Without control characters and those that turn the text around or hide
/// something, and not too long. Only about showing.
fn clean(text: &str) -> String {
    let hidden = |c: char| {
        c.is_control()
            || matches!(c, '\u{200b}'..='\u{200f}' | '\u{202a}'..='\u{202e}' | '\u{2066}'..='\u{2069}' | '\u{feff}')
    };
    let text: String = text.chars().filter(|c| !hidden(*c)).collect();
    text.trim().chars().take(LONGEST).collect()
}

/// The region of a relay, such as "Frankfurt (fra)". Both texts come from the
/// control server. Without a name it is only the code.
pub fn region(code: &str, name: &str) -> String {
    let (code, name) = (clean(code), clean(name));
    if name.is_empty() || name == code || code.is_empty() { code } else { format!("{name} ({code})") }
}

/// Looks only at the letters, not at the case or the accents, so that
/// "Åre" is next to "Aachen" and not after "Zurich". It is not the order of
/// any one language.
fn fold(name: &str) -> String {
    let fold = |c: char| match c {
        'á' | 'à' | 'â' | 'ä' | 'ã' | 'å' | 'ā' => 'a',
        'ç' | 'ć' | 'č' => 'c',
        'é' | 'è' | 'ê' | 'ë' | 'ē' | 'ě' => 'e',
        'í' | 'î' | 'ï' | 'ì' => 'i',
        'ł' => 'l',
        'ñ' | 'ń' | 'ň' => 'n',
        'ó' | 'ò' | 'ô' | 'ö' | 'õ' | 'ø' | 'ő' => 'o',
        'š' | 'ś' | 'ş' => 's',
        'ú' | 'ù' | 'û' | 'ü' | 'ū' | 'ů' | 'ű' => 'u',
        'ý' | 'ÿ' => 'y',
        'ž' | 'ź' | 'ż' => 'z',
        'ё' => 'е',
        other => other,
    };
    name.chars().flat_map(char::to_lowercase).map(fold).collect()
}

/// The digits that come next, without their leading zeros.
fn number(text: &mut Peekable<Chars>) -> (usize, String) {
    let mut digits = String::new();
    while let Some(c) = text.next_if(char::is_ascii_digit) {
        digits.push(c);
    }
    let digits = digits.trim_start_matches('0').to_owned();
    (digits.len(), digits)
}

/// "se-got-wg-9" before "se-got-wg-10".
fn natural(a: &str, b: &str) -> Ordering {
    let (mut x, mut y) = (a.chars().peekable(), b.chars().peekable());
    loop {
        let order = match (x.peek().copied(), y.peek().copied()) {
            (None, None) => return a.cmp(b),
            (None, Some(_)) => return Ordering::Less,
            (Some(_), None) => return Ordering::Greater,
            (Some(p), Some(q)) if p.is_ascii_digit() && q.is_ascii_digit() => number(&mut x).cmp(&number(&mut y)),
            (Some(p), Some(q)) => {
                x.next();
                y.next();
                p.cmp(&q)
            }
        };
        if order != Ordering::Equal {
            return order;
        }
    }
}

/// Names first, then the group without a name. Each is a key and a name.
fn by_name(a: (&String, &String), b: (&String, &String)) -> Ordering {
    let (empty, other) = (a.0.is_empty(), b.0.is_empty());
    empty.cmp(&other).then_with(|| fold(a.1).cmp(&fold(b.1))).then_with(|| a.1.cmp(b.1))
}

/// The nodes `found` (indexes in `peers`) by country and city, in the order of
/// the names. A country without cities has one city without a name.
pub fn group(peers: &[Node], found: &[usize]) -> Vec<Country> {
    let mut countries: Vec<Country> = Vec::new();
    let mut at: HashMap<String, usize> = HashMap::new();
    let mut cities: HashMap<(usize, String), usize> = HashMap::new();
    for &i in found {
        let Some(node) = peers.get(i) else { continue };
        let (code, name) = (clean(&node.country_code).to_uppercase(), clean(&node.country));
        let key = match () {
            _ if !code.is_empty() => code.clone(),
            _ if !name.is_empty() => format!("~{}", name.to_lowercase()),
            _ => String::new(),
        };
        let c = *at.entry(key.clone()).or_insert_with(|| {
            let shown = if name.is_empty() { code } else { name };
            countries.push(Country { key, name: shown, ..Country::default() });
            countries.len() - 1
        });
        let (code, name) = (clean(&node.city_code).to_uppercase(), clean(&node.city));
        let key = if !code.is_empty() { code } else { name.to_lowercase() };
        let k = *cities.entry((c, key.clone())).or_insert_with(|| {
            countries[c].cities.push(City { key, name, ..City::default() });
            countries[c].cities.len() - 1
        });
        let (country, city) = (&mut countries[c], k);
        country.total += 1;
        country.online += usize::from(node.online);
        let city = &mut country.cities[city];
        city.total += 1;
        city.online += usize::from(node.online);
        city.nodes.push(i);
    }
    for country in &mut countries {
        country.cities.sort_by(|a, b| by_name((&a.key, &a.name), (&b.key, &b.name)));
        for city in &mut country.cities {
            let name = |i: &usize| peers[*i].name.to_lowercase();
            let rank = |i: &usize| (!peers[*i].online, -peers[*i].priority.max(0));
            city.nodes.sort_by(|a, b| rank(a).cmp(&rank(b)).then_with(|| natural(&name(a), &name(b))));
        }
        country.best = best(peers, country);
    }
    countries.sort_by(|a, b| by_name((&a.key, &a.name), (&b.key, &b.name)));
    countries
}

fn country_key(country: &Country) -> String {
    format!("c:{}", country.key)
}

fn city_key(country: &Country, city: &City) -> String {
    format!("t:{}/{}", country.key, city.key)
}

/// The grouped list, and which groups are open.
#[derive(Default)]
pub struct Tree {
    countries: Vec<Country>,
    /// Keys of the open countries and cities.
    open: HashSet<String>,
    /// A search shows everything that it finds, open.
    everything: bool,
    /// Country and city of the selected node, if it is in the list.
    selected_at: Option<(usize, usize)>,
    lines: Vec<Line>,
}

impl Tree {
    /// Groups again. `selected` is the ID of the account's exit node.
    pub fn set(&mut self, peers: &[Node], found: &[usize], search: &str, selected: &str) {
        self.countries = group(peers, found);
        self.everything = !search.trim().is_empty();
        self.selected_at = None;
        for (c, country) in self.countries.iter().enumerate() {
            for (k, city) in country.cities.iter().enumerate() {
                if !selected.is_empty() && city.nodes.iter().any(|&i| peers[i].id == selected) {
                    self.selected_at = Some((c, k));
                }
            }
        }
        // What was open stays so when the group is gone for a while, for
        // example during a search. There are as many keys as groups.
        self.lines = self.make_lines();
    }

    /// Whether there is anything to group: at least one node says its country.
    pub fn grouped(&self) -> bool {
        self.countries.iter().any(|c| !c.key.is_empty())
    }

    /// Opens what holds the selected node, so that it is seen.
    pub fn reveal_selected(&mut self) {
        if let Some((c, k)) = self.selected_at {
            let (country, city) = (&self.countries[c], &self.countries[c].cities[k]);
            let keys = [country_key(country), city_key(country, city)];
            self.open.extend(keys);
            self.lines = self.make_lines();
        }
    }

    pub fn lines(&self) -> &[Line] {
        &self.lines
    }

    pub fn country(&self, c: usize) -> &Country {
        &self.countries[c]
    }

    pub fn city(&self, c: usize, k: usize) -> &City {
        &self.countries[c].cities[k]
    }

    /// A country with one city has no row for the city.
    fn skips_city(country: &Country) -> bool {
        country.cities.len() == 1
    }

    pub fn is_open(&self, line: Line) -> bool {
        match line {
            Line::Node(_) | Line::Best(_) => false,
            _ if self.everything => true,
            Line::Country(c) => self.open.contains(&country_key(&self.countries[c])),
            Line::City(c, k) => self.open.contains(&city_key(&self.countries[c], &self.countries[c].cities[k])),
        }
    }

    /// Whether the selected node is in this group.
    pub fn holds_selected(&self, line: Line) -> bool {
        match (line, self.selected_at) {
            (Line::Country(c), Some((s, _))) => c == s,
            (Line::City(c, k), Some((s, t))) => (c, k) == (s, t),
            _ => false,
        }
    }

    /// Opens a closed group and closes an open one. During a search all are
    /// open and stay so.
    pub fn toggle(&mut self, line: Line) {
        if self.everything {
            return;
        }
        let key = match line {
            Line::Node(_) | Line::Best(_) => return,
            Line::Country(c) => country_key(&self.countries[c]),
            Line::City(c, k) => city_key(&self.countries[c], &self.countries[c].cities[k]),
        };
        if !self.open.remove(&key) {
            self.open.insert(key);
        }
        self.lines = self.make_lines();
    }

    fn make_lines(&self) -> Vec<Line> {
        let mut lines = Vec::new();
        for (c, country) in self.countries.iter().enumerate() {
            lines.push(Line::Country(c));
            if !self.is_open(Line::Country(c)) {
                continue;
            }
            if country.best.is_some() {
                lines.push(Line::Best(c));
            }
            for (k, city) in country.cities.iter().enumerate() {
                if !Self::skips_city(country) {
                    lines.push(Line::City(c, k));
                }
                if Self::skips_city(country) || self.is_open(Line::City(c, k)) {
                    lines.extend(city.nodes.iter().map(|&i| Line::Node(i)));
                }
            }
        }
        lines
    }
}

/// Where the second of two columns begins in `lines`: at the country that has
/// half of the countries before it. Nothing is cut (0) if there are fewer than
/// two countries, because then there is nothing to put in the other column.
pub fn cut(lines: &[Line]) -> usize {
    let starts: Vec<usize> =
        lines.iter().enumerate().filter(|(_, l)| matches!(l, Line::Country(_))).map(|(n, _)| n).collect();
    if starts.len() < 2 { 0 } else { starts[starts.len().div_ceil(2)] }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn two_columns_are_cut_between_countries() {
        use Line::{Best, City, Country, Node};
        assert_eq!(cut(&[]), 0);
        assert_eq!(cut(&[Country(0), City(0, 0), Node(1)]), 0, "one country is one column");
        let lines = [Country(0), Best(0), City(0, 0), Node(1), Country(1), Country(2), City(2, 0), Country(3)];
        assert_eq!(cut(&lines), 5, "two countries in each, and the second begins with a country");
        let three = &lines[..7];
        assert_eq!(cut(three), 5, "three: the first column has two");
        assert!(matches!(lines[cut(&lines)], Country(_)));
    }

    fn node(id: &str, name: &str, online: bool, place: (&str, &str, &str, &str)) -> Node {
        let (country_code, country, city_code, city) = place;
        Node {
            id: id.into(),
            name: format!("{name}.mullvad.ts.net"),
            online,
            exit_node_option: true,
            country_code: country_code.into(),
            country: country.into(),
            city_code: city_code.into(),
            city: city.into(),
            ..Node::default()
        }
    }

    const SE: (&str, &str, &str, &str) = ("SE", "Sweden", "GOT", "Gothenburg");
    const SE_STO: (&str, &str, &str, &str) = ("SE", "Sweden", "STO", "Stockholm");
    const DE: (&str, &str, &str, &str) = ("DE", "Germany", "BER", "Berlin");
    const NOWHERE: (&str, &str, &str, &str) = ("", "", "", "");

    fn peers() -> Vec<Node> {
        vec![
            node("n0", "se-got-wg-010", true, SE),
            node("n1", "se-got-wg-009", false, SE),
            node("n2", "de-ber-wg-001", true, DE),
            node("n3", "se-sto-wg-001", true, SE_STO),
            node("n4", "plain", true, NOWHERE),
            node("n5", "se-got-wg-002", true, SE),
        ]
    }

    fn all(peers: &[Node]) -> Vec<usize> {
        (0..peers.len()).collect()
    }

    #[test]
    fn groups_by_country_and_city_with_counts() {
        let peers = peers();
        let countries = group(&peers, &all(&peers));
        let names: Vec<_> = countries.iter().map(|c| (c.name.as_str(), c.online, c.total)).collect();
        assert_eq!(names, [("Germany", 1, 1), ("Sweden", 3, 4), ("", 1, 1)], "the group without a country is last");
        let sweden = &countries[1];
        let cities: Vec<_> = sweden.cities.iter().map(|c| (c.name.as_str(), c.online, c.total)).collect();
        assert_eq!(cities, [("Gothenburg", 2, 3), ("Stockholm", 1, 1)]);
        // Online first, then by the numbers in the names.
        assert_eq!(sweden.cities[0].nodes, [5, 0, 1]);
        assert_eq!(countries[2].cities[0].nodes, [4]);
        assert!(countries[2].key.is_empty() && countries[2].cities[0].key.is_empty());
    }

    #[test]
    fn a_relay_has_its_city_or_only_its_code() {
        let long = "x".repeat(200);
        for (code, name, text) in [
            ("fra", "Frankfurt", "Frankfurt (fra)"),
            ("fra", "", "fra"),
            ("own", "own", "own"),
            ("", "Frankfurt", ""),
            ("f\u{202e}ra\n", " Frank\u{200b}furt\t", "Frankfurt (fra)"),
        ] {
            assert_eq!(region(code, name), text);
        }
        assert_eq!(region(&long, &long[1..]).chars().count(), LONGEST, "they are the same when cut");
        assert_eq!(region(&long, "City").chars().count(), LONGEST + 7);
    }

    /// As in ExitNodeGroupsTest of Android, and tailscaled's order: the highest
    /// comes first, and 0 is no preference.
    #[test]
    fn the_best_has_the_highest_priority_of_those_that_can_be_used() {
        let mut peers = peers();
        let best = |peers: &[Node]| group(peers, &all(peers)).into_iter().map(|c| c.best).collect::<Vec<_>>();
        assert_eq!(best(&peers), [None, None, None], "nobody says which one is better");

        // n0, n1 (offline), n3 and n5 are in Sweden, and n2 is alone.
        for (i, priority) in [(0, 10), (1, 99), (2, 50), (3, 30), (4, 70), (5, 30)] {
            peers[i].priority = priority;
        }
        assert_eq!(best(&peers), [None, Some(5), None], "the first of two equal ones, not the offline one");
        let sweden = &group(&peers, &all(&peers))[1];
        assert_eq!(sweden.cities[0].nodes, [5, 0, 1], "the highest first, and offline ones last");
        peers[5].priority = -1;
        assert_eq!(best(&peers)[1], Some(3), "a negative one is no preference");
        for change in [|n: &mut Node| n.online = false, |n: &mut Node| n.expired = true, |n: &mut Node| n.id.clear()] {
            let mut peers = peers.clone();
            change(&mut peers[3]);
            assert_eq!(best(&peers)[1], Some(0), "it cannot be used now");
        }
        peers[3].exit_node_option = false;
        assert_eq!(best(&peers)[1], Some(0), "it is no exit node any more");
        peers.iter_mut().for_each(|n| n.online = false);
        assert_eq!(best(&peers), [None, None, None]);
    }

    #[test]
    fn only_what_was_found_is_grouped() {
        let peers = peers();
        let countries = group(&peers, &[3, 2, 99]);
        let all: Vec<_> = countries.iter().map(|c| (c.name.as_str(), c.total)).collect();
        assert_eq!(all, [("Germany", 1), ("Sweden", 1)], "a stale index is ignored");
        assert!(group(&peers, &[]).is_empty());
    }

    #[test]
    fn a_country_is_one_however_it_is_spelled() {
        let peers = vec![
            node("a", "a", true, ("SE", "Sweden", "GOT", "Gothenburg")),
            node("b", "b", true, ("se", "Sverige", "", "Göteborg")),
            node("c", "c", true, ("", "Norway", "", "")),
            node("d", "d", true, ("", "NORWAY", "", "")),
            node("e", "e", true, ("", "", "", "Oslo")),
        ];
        let countries = group(&peers, &all(&peers));
        let sizes: Vec<_> = countries.iter().map(|c| (c.name.as_str(), c.total, c.cities.len())).collect();
        assert_eq!(sizes, [("Norway", 2, 1), ("Sweden", 2, 2), ("", 1, 1)]);
        assert_eq!(countries[2].cities[0].name, "Oslo", "a city without a country is kept");
    }

    #[test]
    fn a_code_alone_is_shown_and_names_are_cleaned() {
        let long = "x".repeat(200);
        let peers = vec![
            node("a", "a", true, ("SE", "", "", "")),
            node("b", "b", true, ("", "  Fi\u{202e}nland\n\t", "", long.as_str())),
        ];
        let countries = group(&peers, &all(&peers));
        assert_eq!(countries[1].name, "SE");
        assert_eq!(countries[0].name, "Finland", "no control characters and no spaces at its ends");
        assert_eq!(countries[0].cities[0].name.chars().count(), LONGEST);
    }

    #[test]
    fn sorts_for_people() {
        let names = ["Zurich", "Åre", "aachen", "Östersund", "Ljubljana", "Łódź"];
        let peers: Vec<Node> = names.into_iter().map(|n| node(n, n, true, ("", n, "", ""))).collect();
        let countries = group(&peers, &all(&peers));
        let sorted: Vec<_> = countries.iter().map(|c| c.name.as_str()).collect();
        assert_eq!(sorted, ["aachen", "Åre", "Ljubljana", "Łódź", "Östersund", "Zurich"]);
        assert_eq!(natural("a9", "a10"), Ordering::Less);
        assert_eq!(natural("a010", "a10"), "a010".cmp("a10"), "equal numbers fall back to the text");
        assert_eq!(natural("a10b", "a10c"), Ordering::Less);
        assert_eq!(natural("a", "a1"), Ordering::Less);
        assert_eq!(natural("b1", "a2"), Ordering::Greater);
    }

    fn tree(search: &str, selected: &str) -> Tree {
        let peers = peers();
        let mut tree = Tree::default();
        tree.set(&peers, &all(&peers), search, selected);
        tree
    }

    #[test]
    fn closed_groups_show_only_their_rows_and_open_ones_their_nodes() {
        use Line::*;
        let mut tree = tree("", "");
        assert!(tree.grouped());
        assert_eq!(tree.lines(), [Country(0), Country(1), Country(2)]);
        tree.toggle(Country(0));
        // A country with one city has no row for it.
        assert_eq!(tree.lines(), [Country(0), Node(2), Country(1), Country(2)]);
        tree.toggle(Country(1));
        assert_eq!(&tree.lines()[2..5], [Country(1), City(1, 0), City(1, 1)]);
        tree.toggle(City(1, 0));
        assert_eq!(&tree.lines()[3..8], [City(1, 0), Node(5), Node(0), Node(1), City(1, 1)]);
        tree.toggle(City(1, 0));
        tree.toggle(Country(1));
        tree.toggle(Country(0));
        assert_eq!(tree.lines().len(), 3);
        assert!(!tree.is_open(Country(0)) && !tree.is_open(Node(2)));
    }

    #[test]
    fn a_search_shows_every_node_it_found_and_cannot_be_folded() {
        use Line::*;
        let mut tree = tree("e", "");
        assert_eq!(tree.lines().len(), 11, "everything is open: {:?}", tree.lines());
        let before = tree.lines().to_vec();
        tree.toggle(Country(0));
        assert_eq!(tree.lines(), before, "nothing closes while it is searched");
        assert!(before.contains(&Node(4)) && before.contains(&Node(1)), "even the one without a country");
    }

    #[test]
    fn the_selected_node_is_marked_and_can_be_revealed() {
        use Line::*;
        let mut tree = tree("", "n3");
        assert!(tree.holds_selected(Country(1)) && tree.holds_selected(City(1, 1)));
        assert!(!tree.holds_selected(City(1, 0)) && !tree.holds_selected(Country(0)));
        assert_eq!(tree.lines().len(), 3, "nothing is opened by itself");
        tree.reveal_selected();
        assert_eq!(&tree.lines()[1..5], [Country(1), City(1, 0), City(1, 1), Node(3)]);
        tree.toggle(Country(1));
        tree.set(&peers(), &all(&peers()), "", "n3");
        assert_eq!(tree.lines().len(), 3, "a closed country stays closed when the devices change");
        // Without an ID nothing is selected, and neither is a node that is not there.
        for id in ["", "gone"] {
            let tree = self::tree("", id);
            assert!(!tree.holds_selected(Country(0)) && !tree.holds_selected(Country(1)));
        }
    }

    #[test]
    fn the_open_ones_survive_new_data() {
        use Line::*;
        let mut peers = peers();
        let mut tree = Tree::default();
        tree.set(&peers, &all(&peers), "", "");
        tree.toggle(Country(0));
        tree.toggle(Country(1));
        peers.push(node("n6", "fr-par-wg-001", true, ("FR", "France", "PAR", "Paris")));
        tree.set(&peers, &all(&peers), "", "");
        // France is a new first country, then Germany and Sweden, still open.
        assert_eq!(tree.lines()[0], Country(0));
        assert!(tree.is_open(Country(1)) && tree.is_open(Country(2)) && !tree.is_open(Country(0)));
        peers.remove(2);
        tree.set(&peers, &all(&peers), "", "");
        assert_eq!(tree.country(1).name, "Sweden", "Germany is gone");
        assert!(tree.is_open(Country(1)));
    }

    #[test]
    fn nodes_that_say_nothing_are_not_grouped() {
        let peers = vec![node("a", "a", true, NOWHERE), node("b", "b", false, NOWHERE)];
        let mut tree = Tree::default();
        tree.set(&peers, &all(&peers), "", "");
        assert!(!tree.grouped(), "one group with no name helps nobody");
        tree.set(&[], &[], "", "");
        assert!(!tree.grouped() && tree.lines().is_empty());
    }
}
