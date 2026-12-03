//! Where the exit nodes go on the map: by the place that each of them says it
//! is in. Nodes of one city are one place. The other app also puts a node
//! that says nothing at its relay; here it does not, because that is a guess,
//! and a node is either where it says or in the list. What a node says is only
//! text, and a device of another user may say what it likes.

use std::collections::HashMap;

use tailsocks_backend::Account;

use super::geo;
use crate::screens::{nodes, places};

#[derive(Clone, Debug, PartialEq)]
pub struct Place {
    /// Tells it from the others: its city code, or else where it is.
    pub key: String,
    pub city: String,
    pub country: String,
    /// Numbers in [`Account::peers`], in the order of their names.
    pub nodes: Vec<usize>,
    /// On the map, see [`geo`].
    pub x: f32,
    pub y: f32,
}

impl Place {
    /// "Berlin, Germany", or what is known of it. Empty if nothing is.
    pub fn title(&self) -> String {
        let known: Vec<&str> =
            [self.city.as_str(), self.country.as_str()].into_iter().filter(|s| !s.is_empty()).collect();
        known.join(", ")
    }
}

#[derive(Debug, Default, PartialEq)]
pub struct Placement {
    /// The largest first, so that the picture does not depend on the order
    /// that the devices come in.
    pub places: Vec<Place>,
    /// Exit nodes that say no place, in the order of their names. The list
    /// of exit nodes has them.
    pub unplaced: Vec<usize>,
}

impl Placement {
    pub fn nodes(&self) -> usize {
        self.places.iter().map(|p| p.nodes.len()).sum::<usize>() + self.unplaced.len()
    }
}

/// Sorts the exit nodes of the account onto the map. Without `data` nobody
/// knows any place, so all are unplaced.
pub fn place_nodes(account: &Account, data: Option<&places::Data>) -> Placement {
    let domain = nodes::domain(account);
    let mut exits: Vec<(String, usize)> = (0..account.peers.len())
        .filter(|n| account.peers[*n].exit_node_option)
        .map(|n| (nodes::short_name(&account.peers[n], domain).to_lowercase(), n))
        .collect();
    exits.sort_by(|a, b| (&a.0, &account.peers[a.1].id).cmp(&(&b.0, &account.peers[b.1].id)));

    let (mut places, mut by_key): (Vec<Place>, HashMap<String, usize>) = Default::default();
    let mut unplaced = Vec::new();
    for (_, n) in exits {
        let place = data.and_then(|d| d.get(&account.peers[n].id)).and_then(|d| d.location.as_ref());
        let Some((location, (lat, lon))) = place.and_then(|l| l.point().map(|point| (l, point))) else {
            unplaced.push(n);
            continue;
        };
        // The code of a city tells two cities of one name apart. Without it
        // the coordinates do, rounded so that the noise of a provider is one
        // city.
        let key = match location.city_code.as_str() {
            "" => format!("at:{lat:.1},{lon:.1}"),
            code => format!("city:{}/{code}", location.country_code),
        };
        let at = *by_key.entry(key.clone()).or_insert_with(|| {
            let (city, country) = (location.city.clone(), location.country.clone());
            places.push(Place { key, city, country, nodes: Vec::new(), x: geo::x(lon), y: geo::y(lat) });
            places.len() - 1
        });
        places[at].nodes.push(n);
    }
    places.sort_by(|a, b| (std::cmp::Reverse(a.nodes.len()), &a.key).cmp(&(std::cmp::Reverse(b.nodes.len()), &b.key)));
    Placement { places, unplaced }
}

#[cfg(test)]
mod tests {
    use tailsocks_backend::Node;
    use tailsocks_backend::protocol::{DevicePlace, Location, Places};

    use super::*;
    use crate::screens::nodes::testing::{account, node};

    fn located(id: &str, code: &str, city: &str, lat: f64, lon: f64) -> DevicePlace {
        let location = Location {
            country: "Country".into(),
            country_code: "CC".into(),
            city: city.into(),
            city_code: code.into(),
            lat,
            lon,
            ..Location::default()
        };
        DevicePlace { id: id.into(), location: Some(location), ..DevicePlace::default() }
    }

    fn exits(names: &[&str]) -> Account {
        let peers = names
            .iter()
            .enumerate()
            .map(|(n, name)| Node { exit_node_option: true, ..node(&format!("n-{name}"), name, "linux", n + 1, true) });
        Account { peers: peers.chain([node("phone", "phone", "android", 99, true)]).collect(), ..account(0) }
    }

    fn data(devices: Vec<DevicePlace>) -> places::Data {
        places::Data::new(Places { devices })
    }

    fn names(a: &Account, nodes: &[usize]) -> Vec<String> {
        nodes.iter().map(|n| a.peers[*n].id.clone()).collect()
    }

    #[test]
    fn nodes_of_one_city_are_one_place_and_the_largest_comes_first() {
        let a = exits(&["ams", "fra1", "fra2"]);
        let d = data(vec![
            located("n-ams", "AMS", "Amsterdam", 52.37, 4.90),
            located("n-fra1", "FRA", "Frankfurt", 50.11, 8.68),
            located("n-fra2", "FRA", "Frankfurt", 50.11, 8.68),
        ]);
        let found = place_nodes(&a, Some(&d));
        assert!(found.unplaced.is_empty());
        assert_eq!(
            found.places.iter().map(Place::title).collect::<Vec<_>>(),
            ["Frankfurt, Country", "Amsterdam, Country"]
        );
        assert_eq!(names(&a, &found.places[0].nodes), ["n-fra1", "n-fra2"]);
        assert_eq!(found.nodes(), 3, "the phone offers no exit node");
        // The same whatever the order of the devices.
        let mut reversed = a.clone();
        reversed.peers.reverse();
        let again = place_nodes(&reversed, Some(&d));
        let all =
            |a: &Account, p: &Placement| p.places.iter().map(|p| (p.title(), names(a, &p.nodes))).collect::<Vec<_>>();
        assert_eq!(all(&reversed, &again), all(&a, &found));
    }

    #[test]
    fn a_node_that_says_nothing_is_not_guessed_at() {
        let a = exits(&["ams", "none", "zero", "off-earth", "no-city"]);
        let d = data(vec![
            located("n-ams", "AMS", "Amsterdam", 52.37, 4.90),
            located("n-zero", "ZZZ", "Null Island", 0.0, 0.0),
            located("n-off-earth", "MARS", "Mars", 95.0, 1.0),
            DevicePlace { id: "n-no-city".into(), routes: vec!["10.0.0.0/8".into()], ..DevicePlace::default() },
        ]);
        let found = place_nodes(&a, Some(&d));
        assert_eq!(names(&a, &found.places[0].nodes), ["n-ams"]);
        assert_eq!(names(&a, &found.unplaced), ["n-no-city", "n-none", "n-off-earth", "n-zero"]);
        // Without any answer nothing is known about any of them.
        let none = place_nodes(&a, None);
        assert!(none.places.is_empty() && none.unplaced.len() == 5 && none.nodes() == 5);
    }

    #[test]
    fn cities_without_a_code_are_told_apart_by_where_they_are() {
        let a = exits(&["a", "b", "c"]);
        let d = data(vec![
            located("n-a", "", "Springfield", 39.80, -89.64),
            located("n-b", "", "Springfield", 37.21, -93.29),
            located("n-c", "", "Springfield", 39.80, -89.64),
        ]);
        let found = place_nodes(&a, Some(&d));
        let all: Vec<Vec<String>> = found.places.iter().map(|p| names(&a, &p.nodes)).collect();
        assert_eq!(all, [vec!["n-a", "n-c"], vec!["n-b"]]);
        // With a code, two cities of one name are two places, and one city is one place.
        let d = data(vec![
            located("n-a", "SPI", "Springfield", 39.80, -89.64),
            located("n-b", "SGF", "Springfield", 39.80, -89.64),
            located("n-c", "SPI", "Springfield", 39.81, -89.64),
        ]);
        assert_eq!(place_nodes(&a, Some(&d)).places.len(), 2);
    }
}
