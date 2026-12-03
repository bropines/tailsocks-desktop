//! "Check paths". Tailscaled knows whether a device is reached directly or
//! through a relay only after traffic has gone to it, so the map sends a few
//! pings (the ones of [`super::super::ping_all`], a few devices at a time) and
//! then shows what the status says. Nothing here decides a path: it only says
//! which devices to ping and what the button and its line say.

use tailsocks_backend::Node;

use super::super::ping_all;
use super::model::{Plan, Ring};

/// The devices to ping: the numbers in `Account::peers` of those that the map
/// shows as online. Without current information that is nobody, since nobody
/// is known to be online. Those that cannot be pinged are left out by
/// [`ping_all::PingAll`].
pub fn testable(plan: &Plan) -> Vec<usize> {
    if !plan.current {
        return Vec::new();
    }
    plan.devs.iter().filter(|dev| dev.ring != Ring::Offline).map(|dev| dev.index).collect()
}

/// A single device can be pinged.
pub fn can_ping(node: &Node) -> bool {
    ping_all::can_test(node)
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum State {
    /// Nothing to ping, or nothing current is known.
    Blocked,
    Idle,
    Running {
        done: usize,
        count: usize,
    },
    /// A test has ended, or was stopped.
    Done {
        answered: usize,
        count: usize,
    },
}

impl State {
    pub fn of(runs: bool, done: usize, count: usize, answered: usize, can: bool) -> State {
        match () {
            _ if runs => State::Running { done, count },
            _ if count > 0 => State::Done { answered, count },
            _ if !can => State::Blocked,
            _ => State::Idle,
        }
    }

    /// The message of its line and the two numbers that it is about.
    pub fn words(self) -> Option<(&'static str, usize, usize)> {
        match self {
            State::Blocked => Some(("tmap-check-blocked", 0, 0)),
            State::Idle => None,
            State::Running { done, count } => Some(("tmap-check-progress", done, count)),
            State::Done { answered, count } => Some(("tmap-check-done", answered, count)),
        }
    }
}

#[cfg(test)]
mod tests {
    use super::super::super::nodes::testing::{account, node};
    use super::super::filter::Filter;
    use super::super::model::{Inputs, build};
    use super::*;

    #[test]
    fn only_devices_that_are_online_are_pinged_and_only_with_current_information() {
        let mut a = account(6);
        a.peers[1].online = false;
        let plan = build(&a, Inputs { current: true, ..Inputs::default() }, &Filter::default());
        let all = testable(&plan);
        assert!(!all.is_empty() && all.len() < a.peers.len());
        assert!(all.iter().all(|n| a.peers[*n].online), "{all:?}");
        let stale = build(&a, Inputs::default(), &Filter::default());
        assert!(testable(&stale).is_empty(), "nobody is known to be online without the layer's word");
    }

    #[test]
    fn the_button_and_its_line_follow_the_test() {
        assert_eq!(State::of(false, 0, 0, 0, true), State::Idle);
        assert_eq!(State::of(false, 0, 0, 0, false), State::Blocked);
        assert_eq!(State::of(true, 3, 20, 2, true), State::Running { done: 3, count: 20 });
        assert_eq!(State::of(false, 20, 20, 17, true), State::Done { answered: 17, count: 20 });
        assert_eq!(State::of(false, 7, 20, 6, false), State::Done { answered: 6, count: 20 }, "a stopped test says so");
        assert_eq!(State::Idle.words(), None);
        assert_eq!(State::Running { done: 3, count: 20 }.words(), Some(("tmap-check-progress", 3, 20)));
        assert!(can_ping(&node("n1", "host", "linux", 1, true)));
        assert!(!can_ping(&node("n2", "host", "linux", 2, false)), "offline");
    }
}
