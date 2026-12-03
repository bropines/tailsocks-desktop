//! Speeds from readings of counters. It has no clock and asks nothing.
//!
//! It follows Android's core/PeerTraffic.kt (a9dae8cc) with its tests: the
//! difference over the time that really passed, nothing for a counter that got
//! smaller or for readings that are too far apart, and the same scale. Android
//! adds up the devices and draws a line. Here the counters are tailscaled's
//! own, there are more reasons for a gap, and each gap is a part of the time.

use std::collections::VecDeque;

use tailsocks_backend::protocol::{SpeedBytes, SpeedReading};

/// What the graph shows, in microseconds like all times here.
pub const WINDOW: i64 = 60_000_000;
/// The average over more time is not the speed at any time in it. The next
/// question comes 2 seconds after an answer.
pub const LONGEST: i64 = 5_000_000;
/// How far the computer's clock may be off between two readings. More is a
/// sleep or a change of the clock. NTP's corrections while it runs are smaller.
const SLIP: i64 = 250_000;
/// How wrong a speed can be at most, because it is not certain when its
/// counters were read.
const INEXACT: f64 = 0.1;
/// More spans would be a mistake of who asks: one minute has about 30.
const MOST: usize = 64;

/// Why nothing is known about some time.
#[derive(Clone, Copy, Debug, PartialEq)]
pub enum Gap {
    /// There was no reading for too long.
    Missed,
    /// A reading failed.
    Failed,
    NotConnected,
    /// The connection to the layer was lost.
    Layer,
    Restarted,
    /// The computer slept, or its clock was changed.
    Clock,
    Inexact,
    /// A counter got smaller.
    Reset,
}

impl Gap {
    /// Its message.
    pub fn text(self) -> &'static str {
        match self {
            Gap::Missed => "speed-gap-missed",
            Gap::Failed => "speed-gap-failed",
            Gap::NotConnected => "speed-gap-connection",
            Gap::Layer => "speed-gap-layer",
            Gap::Restarted => "speed-gap-restarted",
            Gap::Clock => "speed-gap-clock",
            Gap::Inexact => "speed-gap-inexact",
            Gap::Reset => "speed-gap-reset",
        }
    }
}

/// The average between two readings, in bytes per second.
#[derive(Clone, Copy, Debug, PartialEq)]
pub struct Speed {
    pub rx: f64,
    pub tx: f64,
    /// How much of them it can be more or less at most.
    pub error: f64,
    /// The bytes of both directions together, by their way.
    pub ways: SpeedBytes,
}

#[derive(Clone, Copy, Debug, PartialEq)]
pub struct Span {
    pub from: i64,
    pub to: i64,
    pub speed: Result<Speed, Gap>,
}

#[derive(Debug, Default)]
pub struct Series {
    last: Option<SpeedReading>,
    /// Why nothing is known since the last reading.
    lost: Option<Gap>,
    spans: VecDeque<Span>,
}

fn ways(bytes: &SpeedBytes) -> [i64; 4] {
    [bytes.direct, bytes.relay, bytes.peer_relay, bytes.other]
}

/// How much more `to` is in each way. `None` if one of them is less.
fn more(from: &SpeedBytes, to: &SpeedBytes) -> Option<[i64; 4]> {
    let (from, to) = (ways(from), ways(to));
    let more = std::array::from_fn(|n| to[n].saturating_sub(from[n]));
    more.iter().all(|bytes| *bytes >= 0).then_some(more)
}

/// How long it was between two readings of one clock, and how much of that it
/// can be more or less at most. Whoever reads counters needs both.
pub fn elapsed(from: &SpeedReading, to: &SpeedReading, longest: i64) -> Result<(i64, f64), Gap> {
    if from.run != to.run {
        return Err(Gap::Restarted);
    }
    let time = to.at.saturating_sub(from.at);
    let slip = to.unix.saturating_sub(from.unix).saturating_sub(time);
    if time <= 0 || from.sleeps != to.sleeps || slip.saturating_abs() > SLIP {
        return Err(Gap::Clock);
    }
    if time > longest {
        return Err(Gap::Missed);
    }
    // The real time is between time - within and time + within.
    let within = from.within.max(0).saturating_add(to.within.max(0));
    let error = within as f64 / time.saturating_sub(within) as f64;
    if within >= time || error > INEXACT {
        return Err(Gap::Inexact);
    }
    Ok((time, error))
}

fn between(from: &SpeedReading, to: &SpeedReading) -> Result<Speed, Gap> {
    let (time, error) = elapsed(from, to, LONGEST)?;
    let (Some(rx), Some(tx)) = (more(&from.rx, &to.rx), more(&from.tx, &to.tx)) else {
        return Err(Gap::Reset);
    };
    let speed = |bytes: [i64; 4]| bytes.iter().map(|bytes| *bytes as f64).sum::<f64>() * 1e6 / time as f64;
    let both = |n: usize| rx[n].saturating_add(tx[n]);
    let ways = SpeedBytes { direct: both(0), relay: both(1), peer_relay: both(2), other: both(3) };
    Ok(Speed { rx: speed(rx), tx: speed(tx), error, ways })
}

impl Series {
    pub fn add(&mut self, reading: SpeedReading) {
        let lost = self.lost.take();
        if let Some(last) = &self.last {
            if last.clock == reading.clock {
                let speed = lost.map_or_else(|| between(last, &reading), Err);
                // Only a mistake of the layer could make it go back.
                if reading.at > last.at {
                    self.spans.push_back(Span { from: last.at, to: reading.at, speed });
                } else {
                    self.spans.clear();
                }
            } else {
                self.spans.clear(); // their times are of another clock
            }
        }
        while self.spans.len() > MOST || self.spans.front().is_some_and(|span| span.to <= reading.at - WINDOW) {
            self.spans.pop_front();
        }
        self.last = Some(reading);
    }

    /// Nothing is known from the last reading until the next one. The first
    /// reason stays.
    pub fn miss(&mut self, why: Gap) {
        if self.last.is_some() {
            self.lost.get_or_insert(why);
        }
    }

    /// When the last reading was.
    pub fn end(&self) -> Option<i64> {
        self.last.as_ref().map(|last| last.at)
    }

    pub fn spans(&self) -> &VecDeque<Span> {
        &self.spans
    }

    /// The newest speed and how long it was measured, unless something is
    /// missing since then.
    pub fn current(&self) -> Option<(Speed, i64)> {
        let span = self.spans.back().filter(|_| self.lost.is_none())?;
        span.speed.ok().map(|speed| (speed, span.to - span.from))
    }

    /// Why the newest gap is there.
    pub fn gap(&self) -> Option<Gap> {
        self.lost.or_else(|| self.spans.iter().rev().find_map(|span| span.speed.err()))
    }
}

/// The time of the graph until `end`, without holes. `None` was not measured.
pub fn pieces(spans: &VecDeque<Span>, end: i64) -> Vec<(i64, i64, Option<Speed>)> {
    let (mut all, mut at): (Vec<(i64, i64, Option<Speed>)>, _) = (Vec::new(), end - WINDOW);
    let mut add = |from: i64, to: i64, speed: Option<Speed>| match all.last_mut() {
        _ if to <= from => {}
        Some((_, until, None)) if speed.is_none() => *until = to,
        _ => all.push((from, to, speed)),
    };
    for span in spans {
        let (from, to) = (span.from.max(at), span.to.min(end));
        if to > from {
            add(at, from, None);
            add(from, to, span.speed.ok());
            at = to;
        }
    }
    add(at, end, None);
    all
}

/// The top of the scale: 1, 2 or 5 and zeros, at least 10 kB per second.
/// Otherwise only the keepalives would fill the graph.
pub fn ceiling(most: f64) -> f64 {
    let mut step = 10_000.0;
    while step < 1e12 {
        if let Some(top) = [1.0, 2.0, 5.0].into_iter().map(|n| n * step).find(|top| *top >= most) {
            return top;
        }
        step *= 10.0;
    }
    most
}

#[cfg(test)]
mod tests {
    use super::*;

    const START: i64 = 1_790_000_000_000_000;

    /// At so many milliseconds, with so many bytes.
    fn reading(ms: i64, rx: i64, tx: i64) -> SpeedReading {
        SpeedReading {
            clock: "clock".into(),
            run: "run".into(),
            at: 7_000_000 + ms * 1000,
            unix: START + ms * 1000,
            within: 100,
            rx: SpeedBytes { direct: rx, ..SpeedBytes::default() },
            tx: SpeedBytes { relay: tx, ..SpeedBytes::default() },
            ..SpeedReading::default()
        }
    }

    fn series(all: impl IntoIterator<Item = SpeedReading>) -> Series {
        let mut series = Series::default();
        all.into_iter().for_each(|reading| series.add(reading));
        series
    }

    fn results(series: &Series) -> Vec<Result<(i64, i64), Gap>> {
        series.spans.iter().map(|span| span.speed.map(|s| (s.rx.round() as i64, s.tx.round() as i64))).collect()
    }

    #[test]
    fn it_is_the_average_over_the_time_that_passed() {
        let mut series = series([reading(0, 1000, 500)]);
        assert!(series.current().is_none() && series.gap().is_none(), "one reading says nothing");
        // 2, 3.5 and 0.5 seconds.
        for next in [reading(2000, 5000, 500), reading(5500, 8500, 4000), reading(6000, 8500, 5000)] {
            series.add(next);
        }
        assert_eq!(results(&series), [Ok((2000, 0)), Ok((1000, 1000)), Ok((0, 2000))]);
        let (speed, time) = series.current().unwrap();
        assert!(time == 500_000 && speed.error > 0.0004 && speed.error < 0.00041, "{speed:?}");
        assert_eq!(speed.ways, SpeedBytes { relay: 1000, ..SpeedBytes::default() });
    }

    /// What comes after a gap is measured from the reading at its end.
    #[test]
    fn each_of_these_is_a_gap_and_never_a_number() {
        let changed = |f: fn(&mut SpeedReading)| {
            let mut next = reading(4000, 1_000_000, 1_000_000);
            f(&mut next);
            next
        };
        for (next, why) in [
            (changed(|r| r.run = "another".into()), Gap::Restarted),
            // Also if it has the counters of before, or more.
            (reading(7001, 2000, 2000), Gap::Missed),
            (changed(|r| r.rx.direct = 1999), Gap::Reset),
            (changed(|r| r.tx.relay = 0), Gap::Reset),
            // A way that got smaller cannot hide behind another one.
            (changed(|r| r.rx = SpeedBytes { direct: 0, relay: 1_000_000, ..SpeedBytes::default() }), Gap::Reset),
            // A sleep that only the layer can notice, and one that stands out.
            (changed(|r| r.sleeps = 1), Gap::Clock),
            (changed(|r| r.unix += 3_600_000_000), Gap::Clock),
            (changed(|r| r.unix += 250_001), Gap::Clock),
            (changed(|r| r.unix -= 250_001), Gap::Clock),
            (changed(|r| r.unix = 0), Gap::Clock),
            // A slow answer: in which of its 400 ms it was is not known.
            (changed(|r| r.within = 200_000), Gap::Inexact),
            (changed(|r| r.within = i64::MAX), Gap::Inexact),
        ] {
            let mut series = series([reading(0, 0, 0), reading(2000, 2000, 2000)]);
            assert_eq!(results(&series), [Ok((1000, 1000))]);
            let mut after = next.clone();
            (after.at, after.unix) = (after.at + 1_000_000, after.unix + 1_000_000);
            (after.rx.direct, after.within) = (after.rx.direct + 3000, 100); // and as many sleeps
            let slow = next.within > 100_000;
            series.add(next);
            assert_eq!(results(&series)[1..], [Err(why)]);
            assert!(series.current().is_none() && series.gap() == Some(why), "{why:?}");
            series.add(after);
            let expected = if slow { Err(Gap::Inexact) } else { Ok((3000, 0)) };
            assert_eq!(results(&series)[2..], [expected], "after {why:?}");
        }
        let exact = changed(|r| (r.unix, r.within) = (r.unix + 250_000, 180_000));
        let mut series = series([reading(2000, 0, 0), exact]);
        assert!(series.current().is_some_and(|(speed, _)| speed.error <= INEXACT), "{series:?}");

        // Time that goes back is no time at all.
        series.add(reading(3000, 2_000_000, 2_000_000));
        assert!(series.spans.is_empty() && series.current().is_none());
    }

    #[test]
    fn what_is_missed_is_a_gap_even_if_the_next_reading_comes_soon() {
        let mut series = series([reading(0, 0, 0), reading(2000, 2000, 2000)]);
        series.miss(Gap::Failed);
        series.miss(Gap::Layer);
        assert!(series.current().is_none() && series.gap() == Some(Gap::Failed));
        series.add(reading(4000, 4000, 4000));
        series.add(reading(6000, 6000, 6000));
        assert_eq!(results(&series), [Ok((1000, 1000)), Err(Gap::Failed), Ok((1000, 1000))]);
        let mut empty = Series::default();
        empty.miss(Gap::Layer);
        empty.add(reading(0, 0, 0));
        assert!(empty.gap().is_none() && empty.spans.is_empty(), "nothing was measured before");
    }

    #[test]
    fn another_layer_starts_anew() {
        let mut series = series([reading(0, 0, 0), reading(2000, 2000, 2000)]);
        let mut other = reading(4000, 5000, 5000); // also if its time seems to fit
        other.clock = "another".into();
        series.add(other);
        assert!(series.spans.is_empty() && series.current().is_none());
    }

    #[test]
    fn it_keeps_only_the_last_minute_and_never_more_than_its_limit() {
        let mut slow = series((0..100).map(|n| reading(n * 2000, 0, 0)));
        assert_eq!(slow.spans.len(), 30);
        slow.add(reading(1_000_000, 0, 0));
        assert_eq!(results(&slow), [Err(Gap::Missed)], "the old ones are gone");
        let fast = series((0..10_000).map(|n| reading(n * 10, 0, 0)));
        assert!(fast.spans.len() == MOST && fast.spans.capacity() <= 2 * MOST, "{}", fast.spans.capacity());
    }

    #[test]
    fn the_pieces_fill_the_time() {
        let second = 1_000_000;
        let sizes = |series: &Series, end: i64| -> Vec<(i64, bool)> {
            let all = pieces(&series.spans, end);
            let joined = all.windows(2).all(|two| two[0].1 == two[1].0);
            assert!(joined && all[0].0 == end - WINDOW && all[all.len() - 1].1 == end, "{all:?}");
            all.into_iter().map(|(from, to, speed)| ((to - from) / second, speed.is_some())).collect()
        };
        assert_eq!(sizes(&Series::default(), 0), [(60, false)]);
        let mut series = series([reading(0, 0, 0), reading(2000, 1, 1), reading(5000, 0, 0), reading(9000, 1, 1)]);
        let end = series.end().unwrap();
        assert_eq!(sizes(&series, end), [(51, false), (2, true), (3, false), (4, true)]);
        // Time goes on without readings, and the old ones leave the graph.
        assert_eq!(sizes(&series, end + 10 * second), [(41, false), (2, true), (3, false), (4, true), (10, false)]);
        assert_eq!(sizes(&series, end + 58 * second), [(2, true), (58, false)]);
        series.add(reading(60_000, 2, 2));
        assert_eq!(sizes(&series, series.end().unwrap()), [(2, true), (3, false), (4, true), (51, false)]);
    }

    /// As in Android.
    #[test]
    fn the_scale_is_round_and_not_too_small() {
        for (most, top) in [
            (0.0, 10e3),
            (10e3, 10e3),
            (10_001.0, 20e3),
            (20_001.0, 50e3),
            (50_001.0, 100e3),
            (2_400_000.0, 5e6),
            (9e12, 9e12),
        ] {
            assert_eq!(ceiling(most), top, "{most}");
        }
    }
}
