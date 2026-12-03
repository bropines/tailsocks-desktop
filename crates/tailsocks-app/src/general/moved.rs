//! Whether the start at login starts another copy of the app. After an update
//! to another folder that is the old one, or nothing. It is looked up once
//! after the start of the app, and only a click changes the entry.

use std::sync::Arc;

use eframe::egui::Context;

use super::login_item::{Item, LoginItem, State};
use crate::system::Task;

#[derive(Default)]
pub enum Moved {
    /// There is nothing to look up or to say.
    #[default]
    Quiet,
    /// It is looked up as soon as there is a window to say it in.
    Ask,
    Looking(Task<Option<String>>),
    /// This is started instead.
    Other(String),
}

/// What is started instead of this app, if something is.
fn other(item: &Item) -> Option<String> {
    match item.state {
        State::Off | State::SwitchedOff => None,
        State::On | State::NotSeen | State::NeedsApproval => item.other.clone(),
    }
}

/// What is not known is not said. From a place that soon disappears, this copy
/// would be no better, so that is no update.
fn look(login_item: &LoginItem) -> Option<String> {
    if login_item.place().is_some() {
        return None;
    }
    login_item.read().ok().as_ref().and_then(other)
}

impl Moved {
    /// Call it once per frame. It asks the system on another thread.
    pub fn update(&mut self, ctx: &Context, login_item: Option<&Arc<LoginItem>>) {
        let next = match self {
            Moved::Ask => login_item
                .cloned()
                .map_or(Moved::Quiet, |login_item| Moved::Looking(Task::run(ctx, move || look(&login_item)))),
            Moved::Looking(task) => match task.take() {
                Some(found) => found.map_or(Moved::Quiet, Moved::Other),
                None => return,
            },
            Moved::Quiet | Moved::Other(_) => return,
        };
        *self = next;
    }

    /// What the system has now, for example after a click. What the user has
    /// already dismissed does not come back.
    pub fn found(&mut self, item: &Item) {
        if let Moved::Other(_) = self {
            *self = other(item).map_or(Moved::Quiet, Moved::Other);
        }
    }
}

#[cfg(test)]
mod tests {
    use std::time::{Duration, Instant};

    use super::*;

    fn item(state: State, other: Option<&str>) -> Item {
        Item { state, other: other.map(Into::into) }
    }

    #[test]
    fn only_an_entry_that_starts_something_else_counts() {
        for state in [State::On, State::NotSeen, State::NeedsApproval] {
            assert_eq!(other(&item(state, Some("/old"))).as_deref(), Some("/old"), "{state:?}");
            assert_eq!(other(&item(state, None)), None);
        }
        for state in [State::Off, State::SwitchedOff] {
            assert_eq!(other(&item(state, Some("/old"))), None, "{state:?} starts nothing");
        }
    }

    #[test]
    fn it_is_looked_up_once() {
        let (ctx, login_item) = (Context::default(), Arc::new(LoginItem::pretended()));
        let mut moved = Moved::Quiet;
        moved.update(&ctx, Some(&login_item));
        assert!(matches!(moved, Moved::Quiet), "for example in a demo");
        moved = Moved::Ask;
        moved.update(&ctx, None);
        assert!(matches!(moved, Moved::Quiet), "with another data folder there is no entry");

        moved = Moved::Ask;
        moved.update(&ctx, Some(&login_item));
        assert!(matches!(moved, Moved::Looking(_)));
        let limit = Instant::now() + Duration::from_secs(10);
        while matches!(moved, Moved::Looking(_)) {
            assert!(Instant::now() < limit, "it never came");
            std::thread::sleep(Duration::from_millis(5));
            moved.update(&ctx, Some(&login_item));
        }
        assert!(matches!(moved, Moved::Quiet), "there is no entry");

        moved = Moved::Looking(Task::done(Some("/old".into())));
        for _ in 0..2 {
            moved.update(&ctx, Some(&login_item));
            assert!(matches!(&moved, Moved::Other(old) if old == "/old"), "until something changes");
        }
    }

    #[test]
    fn it_goes_when_it_is_solved_and_does_not_come_back() {
        let mut moved = Moved::Other("/old".into());
        moved.found(&item(State::On, Some("/older")));
        assert!(matches!(&moved, Moved::Other(old) if old == "/older"));
        moved.found(&item(State::On, None));
        assert!(matches!(moved, Moved::Quiet));
        moved.found(&item(State::On, Some("/old")));
        assert!(matches!(moved, Moved::Quiet));
    }
}
