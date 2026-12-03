//! How fast the traffic with each device is: an average between two answers.
//! It has no clock and asks nothing.
//!
//! In the other app this is core/PeerTraffic.kt (a9dae8cc). There the counters
//! come every two seconds, and one that got smaller is a new start. But one
//! that began again can be past its old number by then. So here the layer also
//! says which WireGuard session counts, and the time must be certain too.

use std::collections::HashMap;

use tailsocks_backend::protocol::{DeviceTraffic, SpeedReading};

use crate::screens::speed::elapsed;

/// An average over more time says too little, in microseconds. The questions
/// come at least every 5 seconds, and later if the answers take long.
const LONGEST: i64 = 30_000_000;

/// In bytes per second.
#[derive(Clone, Copy, Debug, Default, PartialEq)]
pub enum Flow {
    /// Not known. It is not zero.
    #[default]
    Unknown,
    Known {
        rx: f64,
        tx: f64,
    },
}

impl Flow {
    /// It is known that there is none.
    pub fn is_quiet(self) -> bool {
        matches!(self, Flow::Known { rx, tx } if rx + tx <= 0.0)
    }

    pub fn total(self) -> Option<f64> {
        match self {
            Flow::Unknown => None,
            Flow::Known { rx, tx } => Some(rx + tx),
        }
    }
}

/// The flows between two answers. `None` if the time between them is not
/// certain: then nothing is known about any device.
#[derive(Clone, Debug, Default, PartialEq)]
pub struct Flows {
    /// How long it was, in microseconds.
    pub time: i64,
    all: HashMap<String, Flow>,
}

pub type Devices = HashMap<String, DeviceTraffic>;

fn flow(from: &DeviceTraffic, to: &DeviceTraffic, time: i64) -> Flow {
    let (rx, tx) = (to.rx.saturating_sub(from.rx), to.tx.saturating_sub(from.tx));
    if to.session == 0 || from.session != to.session || rx < 0 || tx < 0 {
        return Flow::Unknown;
    }
    let speed = |bytes: i64| bytes as f64 * 1e6 / time as f64;
    Flow::Known { rx: speed(rx), tx: speed(tx) }
}

impl Flows {
    pub fn between(from: (&SpeedReading, &Devices), to: (&SpeedReading, &Devices)) -> Option<Flows> {
        let named = |read: &SpeedReading| read.problem.is_empty() && !read.clock.is_empty() && !read.run.is_empty();
        if !named(from.0) || !named(to.0) || from.0.clock != to.0.clock {
            return None;
        }
        let (time, _) = elapsed(from.0, to.0, LONGEST).ok()?;
        let mut all: HashMap<String, Flow> = HashMap::with_capacity(to.1.len());
        for (id, now) in to.1 {
            all.insert(id.clone(), from.1.get(id).map_or(Flow::Unknown, |before| flow(before, now, time)));
        }
        // They are not counted any more, and nobody knows since when.
        all.extend(from.1.keys().filter(|id| !to.1.contains_key(*id)).map(|id| (id.clone(), Flow::Unknown)));
        Some(Flows { time, all })
    }

    /// Devices that are in neither answer are idle, and had no traffic.
    pub fn get(&self, id: &str) -> Flow {
        self.all.get(id).copied().unwrap_or(Flow::Known { rx: 0.0, tx: 0.0 })
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn read(at: i64) -> SpeedReading {
        let (clock, run) = ("c".into(), "r".into());
        SpeedReading { clock, run, at: at * 1_000_000, unix: at * 1_000_000, within: 1000, ..SpeedReading::default() }
    }

    fn devices(all: &[(&str, i64, i64, i64)]) -> Devices {
        let one = |(id, rx, tx, session): &(&str, i64, i64, i64)| {
            let device = DeviceTraffic { rx: *rx, tx: *tx, session: *session, ..DeviceTraffic::default() };
            ((*id).to_owned(), device)
        };
        all.iter().map(one).collect()
    }

    #[test]
    fn it_is_the_difference_over_the_time_that_passed() {
        let (from, to) =
            (devices(&[("a", 1000, 5, 7), ("b", 9, 9, 7)]), devices(&[("a", 5000, 25, 7), ("b", 9, 9, 7)]));
        let flows = Flows::between((&read(10), &from), (&read(14), &to)).unwrap();
        assert_eq!((flows.time, flows.get("a")), (4_000_000, Flow::Known { rx: 1000.0, tx: 5.0 }));
        assert!(flows.get("b").is_quiet() && flows.get("idle").is_quiet() && !flows.get("a").is_quiet());
        assert_eq!(flows.get("a").total(), Some(1005.0));
    }

    #[test]
    fn counters_that_may_have_begun_again_say_nothing() {
        for (what, from, to) in [
            ("smaller", (1000, 50, 7), (900, 60, 7)),
            ("smaller in the other direction", (1000, 50, 7), (1100, 40, 7)),
            ("another session, and already larger", (1000, 50, 7), (9000, 60, 8)),
            ("no session", (1000, 50, 0), (1100, 60, 0)),
            ("a session that ended", (1000, 50, 7), (1100, 60, 0)),
        ] {
            let one = |(rx, tx, session)| devices(&[("a", rx, tx, session)]);
            let flows = Flows::between((&read(1), &one(from)), (&read(5), &one(to))).unwrap();
            assert_eq!(flows.get("a"), Flow::Unknown, "{what}");
            assert!(!flows.get("a").is_quiet() && flows.get("a").total().is_none(), "{what}");
        }
        let (one, none) = (devices(&[("a", 1000, 50, 7)]), devices(&[]));
        for (from, to) in [(&one, &none), (&none, &one)] {
            let flows = Flows::between((&read(1), from), (&read(5), to)).unwrap();
            assert_eq!(flows.get("a"), Flow::Unknown, "it is only in one answer");
        }
    }

    #[test]
    fn without_a_certain_time_there_is_nothing() {
        let all = devices(&[("a", 1, 1, 7)]);
        let known = |from: &SpeedReading, to: &SpeedReading| Flows::between((from, &all), (to, &all)).is_some();
        assert!(known(&read(1), &read(6)) && known(&read(1), &read(31)), "CONTROL");
        type Change = fn(&mut SpeedReading);
        let changes: [(&str, Change); 8] = [
            ("an older layer", |r| *r = SpeedReading::default()),
            ("another layer", |r| r.clock = "other".into()),
            ("another process", |r| r.run = "other".into()),
            ("no name of the process", |r| r.run.clear()),
            ("a sleep", |r| r.sleeps = 1),
            ("a change of the clock", |r| r.unix += 10_000_000),
            ("a slow answer", |r| r.within = 2_000_000),
            ("a problem", |r| r.problem = "clock".into()),
        ];
        for (what, change) in changes {
            let (from, mut to) = (read(1), read(6));
            change(&mut to);
            assert!(!known(&from, &to), "{what}");
        }
        assert!(!known(&read(1), &read(32)), "too long");
        assert!(!known(&read(6), &read(6)) && !known(&read(6), &read(1)), "no time, or back");
        assert!(!known(&SpeedReading::default(), &SpeedReading::default()));
    }
}
