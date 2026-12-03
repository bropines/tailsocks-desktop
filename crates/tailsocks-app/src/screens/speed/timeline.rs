//! What the connection did, as stretches of time and as numbers. It has no
//! clock and draws nothing.
//!
//! It follows `ConnectionLog.timeline` of Android (core/ConnectionHistory.kt
//! at a9dae8cc) with its tests. The layer already does what Android does when
//! it writes. There is one difference: time that nobody watched does not count
//! as an interruption, because nobody knows whether there was one.

use tailsocks_backend::protocol::HistoryEvent;

use crate::design::Tone;

#[derive(Clone, Copy, Debug, PartialEq)]
pub enum Kind {
    Connected,
    Blocked,
    Trouble,
    NoNetwork,
    Connecting,
    NeedsYou,
    Disconnected,
    Stopped,
    Failed,
    /// Nobody watched, or this app does not know the kind.
    Unknown,
}

impl Kind {
    pub fn of(kind: &str) -> Kind {
        match kind {
            "connected" => Kind::Connected,
            "blocked" => Kind::Blocked,
            "trouble" => Kind::Trouble,
            "no_network" => Kind::NoNetwork,
            "connecting" => Kind::Connecting,
            "needs_you" => Kind::NeedsYou,
            "disconnected" => Kind::Disconnected,
            "stopped" => Kind::Stopped,
            "failed" => Kind::Failed,
            _ => Kind::Unknown,
        }
    }

    /// Its message.
    pub fn text(self) -> &'static str {
        match self {
            Kind::Connected => "speed-kind-connected",
            Kind::Blocked => "speed-kind-blocked",
            Kind::Trouble => "speed-kind-trouble",
            Kind::NoNetwork => "speed-kind-network",
            Kind::Connecting => "speed-kind-connecting",
            Kind::NeedsYou => "speed-kind-you",
            Kind::Disconnected => "speed-kind-disconnected",
            Kind::Stopped => "speed-kind-stopped",
            Kind::Failed => "speed-kind-failed",
            Kind::Unknown => "speed-kind-unknown",
        }
    }

    pub fn tone(self) -> Tone {
        match self {
            Kind::Connected => Tone::Good,
            Kind::Blocked | Kind::Failed => Tone::Bad,
            Kind::Trouble | Kind::NoNetwork | Kind::NeedsYou => Tone::Warn,
            Kind::Connecting => Tone::Busy,
            Kind::Disconnected | Kind::Stopped => Tone::Idle,
            Kind::Unknown => Tone::Unknown,
        }
    }

    /// The user turned it off.
    fn off(self) -> bool {
        matches!(self, Kind::Disconnected | Kind::Stopped)
    }

    /// Whether an exit node is said with it.
    fn online(self) -> bool {
        matches!(self, Kind::Connected | Kind::Blocked | Kind::Trouble | Kind::NoNetwork)
    }
}

/// Times are Unix times in milliseconds.
#[derive(Clone, Copy, Debug, PartialEq)]
pub struct Stretch {
    pub kind: Kind,
    pub from: i64,
    pub to: i64,
}

#[derive(Clone, Copy, Debug, Default, PartialEq)]
pub struct Summary {
    pub connected: i64,
    /// Without what is off or not known.
    pub on: i64,
    /// How often it went from connected to something that is neither.
    pub interruptions: usize,
    /// Something is known.
    pub known: bool,
}

impl Summary {
    /// How much of the time that it was on it was connected, in percent. It is
    /// only 100 if it always was.
    pub fn percent(&self) -> Option<i64> {
        (self.on > 0).then(|| self.connected * 100 / self.on)
    }
}

/// All of the time from `from` to `to`. Before the first event, nothing is
/// known.
pub fn stretches(events: &[HistoryEvent], from: i64, to: i64) -> Vec<Stretch> {
    let mut all: Vec<Stretch> = Vec::new();
    let mut add = |kind: Kind, start: i64, end: i64| {
        let (start, end) = (start.max(from), end.min(to));
        match all.last_mut() {
            _ if end <= start => {}
            Some(last) if last.kind == kind => last.to = end,
            _ => all.push(Stretch { kind, from: start, to: end }),
        }
    };
    add(Kind::Unknown, from, events.first().map_or(to, |first| first.at));
    for (n, event) in events.iter().enumerate() {
        add(Kind::of(&event.kind), event.at, events.get(n + 1).map_or(to, |next| next.at));
    }
    all
}

pub fn summary(stretches: &[Stretch]) -> Summary {
    let mut sum = Summary::default();
    for (n, stretch) in stretches.iter().enumerate() {
        if stretch.kind == Kind::Unknown {
            continue;
        }
        let time = stretch.to - stretch.from;
        sum.known = true;
        sum.on += if stretch.kind.off() { 0 } else { time };
        if stretch.kind == Kind::Connected {
            sum.connected += time;
            let next = stretches.get(n + 1).map(|next| next.kind);
            sum.interruptions += usize::from(next.is_some_and(|kind| !kind.off() && kind != Kind::Unknown));
        }
    }
    sum
}

/// What an event says that the one before did not.
#[derive(Clone, Copy, Debug, PartialEq)]
pub enum Change<'a> {
    /// The kind, and the exit node if there is one.
    Kind(Kind, &'a str),
    /// The kind is the same, and the exit node is another one, or none.
    ExitNode(&'a str),
}

pub fn change<'a>(before: Option<&HistoryEvent>, event: &'a HistoryEvent) -> Change<'a> {
    let kind = Kind::of(&event.kind);
    let exit_node = if kind.online() { event.exit_node.as_str() } else { "" };
    match before {
        Some(before) if kind.online() && Kind::of(&before.kind) == kind => Change::ExitNode(exit_node),
        _ => Change::Kind(kind, exit_node),
    }
}

#[cfg(test)]
mod tests {
    use super::Kind::*;
    use super::*;

    const MIN: i64 = 60_000;
    const T0: i64 = 24 * 60 * MIN;

    fn ev(minute: i64, kind: Kind) -> HistoryEvent {
        let name = match kind {
            NeedsYou => "needs_you".to_owned(),
            NoNetwork => "no_network".to_owned(),
            kind => format!("{kind:?}").to_lowercase(),
        };
        assert_eq!(Kind::of(&name), kind);
        HistoryEvent { at: T0 + minute * MIN, kind: name, ..HistoryEvent::default() }
    }

    /// In minutes.
    fn line(events: &[HistoryEvent], from: i64, to: i64) -> Vec<(Kind, i64, i64)> {
        let all = stretches(events, T0 + from * MIN, T0 + to * MIN);
        all.iter().map(|s| (s.kind, (s.from - T0) / MIN, (s.to - T0) / MIN)).collect()
    }

    fn sum(events: &[HistoryEvent], to: i64) -> Summary {
        let sum = summary(&stretches(events, T0, T0 + to * MIN));
        Summary { connected: sum.connected / MIN, on: sum.on / MIN, ..sum }
    }

    #[test]
    fn the_stretches_fill_the_time_and_are_cut_at_its_ends() {
        let events = [ev(-30, Connected), ev(10, NoNetwork), ev(17, Connected), ev(50, Trouble), ev(90, Connected)];
        let expected = [(Connected, 0, 10), (NoNetwork, 10, 17), (Connected, 17, 50), (Trouble, 50, 60)];
        assert_eq!(line(&events, 0, 60), expected);
        assert_eq!(line(&[ev(20, Connected)], 0, 60), [(Unknown, 0, 20), (Connected, 20, 60)]);
        assert_eq!(line(&[], 0, 60), [(Unknown, 0, 60)]);
        assert!(line(&events, 60, 60).is_empty() && line(&events, 60, 0).is_empty());
    }

    #[test]
    fn nothing_without_length_parts_two_that_are_the_same() {
        let events = [ev(0, Connected), ev(10, Unknown), ev(10, Connecting), ev(11, Connected)];
        assert_eq!(line(&events, 0, 20), [(Connected, 0, 10), (Connecting, 10, 11), (Connected, 11, 20)]);
        assert_eq!(line(&[ev(0, Connected), ev(10, Unknown), ev(10, Connected)], 0, 20), [(Connected, 0, 20)]);
        // Another exit node is no other stretch.
        let other = HistoryEvent { exit_node: "n1".into(), ..ev(5, Connected) };
        assert_eq!(line(&[ev(0, Connected), other], 0, 20), [(Connected, 0, 20)]);
        // A kind that a newer layer may have is not known.
        let new = HistoryEvent { kind: "new".into(), ..ev(5, Connected) };
        assert_eq!(line(&[ev(0, Connected), new], 0, 20), [(Connected, 0, 5), (Unknown, 5, 20)]);
    }

    #[test]
    fn the_numbers_are_those_of_the_time_that_it_was_on() {
        // Six hours: off for three, then two interruptions of 6 and 3 minutes.
        let events = [
            ev(-60, Stopped),
            ev(180, Connecting),
            ev(181, Connected),
            ev(240, NoNetwork),
            ev(246, Connected),
            ev(300, Trouble),
            ev(302, Connecting),
            ev(303, Connected),
        ];
        let sum = |events: &[HistoryEvent], to| sum(events, to);
        assert_eq!(sum(&events, 360), Summary { connected: 170, on: 180, interruptions: 2, known: true });
        assert_eq!(sum(&events, 360).percent(), Some(94));
        let off = sum(&[ev(-10, Disconnected)], 60);
        assert!(off.percent().is_none() && off.known);
        let you = sum(&[ev(0, NeedsYou), ev(30, Connected)], 60);
        assert_eq!((you.percent(), you.interruptions), (Some(50), 0));
        assert_eq!(sum(&[ev(0, Connected), ev(50, Failed)], 60).interruptions, 1);
        assert_eq!(sum(&[ev(-50, Connected), ev(-40, Trouble), ev(-30, Connected)], 60).interruptions, 0);
        assert_eq!(sum(&[ev(0, Connected), ev(10, Stopped)], 120).interruptions, 0);
        assert!(!sum(&[], 60).known);
        // Almost always is not always.
        assert_eq!(Summary { connected: 999, on: 1000, ..Summary::default() }.percent(), Some(99));
    }

    /// Android would say that there was an interruption.
    #[test]
    fn what_nobody_watched_is_no_time_and_no_interruption() {
        let events = [ev(0, Connected), ev(30, Unknown), ev(330, Connected)];
        assert_eq!(line(&events, 0, 340), [(Connected, 0, 30), (Unknown, 30, 330), (Connected, 330, 340)]);
        assert_eq!(sum(&events, 340), Summary { connected: 40, on: 40, interruptions: 0, known: true });
        let events = [ev(0, Connected), ev(30, Unknown), ev(330, Trouble)];
        assert_eq!(sum(&events, 340), Summary { connected: 30, on: 40, interruptions: 0, known: true });
    }

    #[test]
    fn a_change_says_only_what_is_new() {
        let with = |kind, exit_node: &str| HistoryEvent { exit_node: exit_node.into(), ..ev(0, kind) };
        for (before, event, expected) in [
            (None, with(Connected, "n1"), Change::Kind(Connected, "n1")),
            (Some(with(Connected, "")), with(Connected, "n1"), Change::ExitNode("n1")),
            (Some(with(Connected, "n1")), with(Connected, ""), Change::ExitNode("")),
            (Some(with(Connected, "n1")), with(Trouble, "n1"), Change::Kind(Trouble, "n1")),
            (Some(with(Unknown, "")), with(Connected, ""), Change::Kind(Connected, "")),
            // Nobody says this while it is off.
            (Some(with(Stopped, "")), with(Stopped, "n1"), Change::Kind(Stopped, "")),
        ] {
            assert_eq!(change(before.as_ref(), &event), expected, "{before:?}");
        }
    }
}
