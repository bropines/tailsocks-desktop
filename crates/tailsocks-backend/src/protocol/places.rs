//! Where devices are and what they route. See `go/internal/protocol/places.go`.
//! Everything in it is the word of a device or of the control server, so a
//! client only draws it as text.

use serde::{Deserialize, Serialize};

/// Only the devices that say something.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Places {
    #[serde(default)]
    pub devices: Vec<DevicePlace>,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct DevicePlace {
    /// Stable node ID.
    pub id: String,
    /// Subnets that it may route, sorted. Not the routes of an exit node.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub routes: Vec<String>,
    /// How many more routes there are than `routes` has.
    #[serde(default, skip_serializing_if = "super::is_zero")]
    pub routes_more: u32,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub location: Option<Location>,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Location {
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub country: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub country_code: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub city: String,
    /// Tells two cities of one name apart.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub city_code: String,
    /// Both 0 is no place.
    #[serde(default, skip_serializing_if = "no_degrees")]
    pub lat: f64,
    #[serde(default, skip_serializing_if = "no_degrees")]
    pub lon: f64,
    #[serde(default, skip_serializing_if = "no_priority")]
    pub priority: i32,
}

fn no_degrees(n: &f64) -> bool {
    *n == 0.0
}

fn no_priority(n: &i32) -> bool {
    *n == 0
}

impl Location {
    /// Where it is, if it says so.
    pub fn point(&self) -> Option<(f64, f64)> {
        let valid = self.lat.abs() <= 90.0 && self.lon.abs() <= 180.0 && (self.lat != 0.0 || self.lon != 0.0);
        valid.then_some((self.lat, self.lon))
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn a_place_is_only_a_point_on_the_earth() {
        let at = |lat, lon| Location { lat, lon, ..Location::default() }.point();
        assert_eq!(at(52.5, 13.4), Some((52.5, 13.4)));
        assert_eq!(at(0.0, 13.4), Some((0.0, 13.4)));
        assert_eq!(at(0.0, 0.0), None);
        assert_eq!(at(95.0, 1.0), None);
        assert_eq!(at(1.0, -181.0), None);
        assert_eq!(at(f64::NAN, 1.0), None);
    }

    #[test]
    fn reads_what_go_writes_and_ignores_the_rest() {
        let json = r#"{"devices":[{"id":"n1","routes":["10.0.0.0/8"],"routes_more":2,"new":1},
            {"id":"n2","location":{"city":"Berlin","lat":52.5,"lon":13.4,"priority":100,"another":true}}]}"#;
        let places: Places = serde_json::from_str(json).unwrap();
        assert_eq!(places.devices[0].routes, ["10.0.0.0/8"]);
        assert_eq!(places.devices[0].routes_more, 2);
        let berlin = places.devices[1].location.as_ref().unwrap();
        assert_eq!((berlin.city.as_str(), berlin.priority), ("Berlin", 100));
        assert_eq!(serde_json::from_str::<Places>("{}").unwrap(), Places::default());
    }
}
