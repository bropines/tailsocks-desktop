//! When sends and Taildrive downloads have ended, for one notification when
//! nothing goes on any more, as on Android (`core/TaildropOutbox.kt`,
//! a9dae8cc). It has only numbers: the lock screen shows it.
//!
//! What was stopped on purpose is no news. A state that is not known here
//! counts as nothing, so it is never a success and never holds one back.

use std::collections::BTreeSet;

use tailsocks_backend::Account;
use tailsocks_backend::protocol::{DownloadState, DriveDownload, Send, SendState};

use crate::i18n::I18n;

/// How many ended, and how.
#[derive(Clone, Copy, Debug, Default, PartialEq, Eq)]
pub struct Ended {
    pub done: usize,
    pub failed: usize,
    /// Sends that may have arrived, and downloads that left something out.
    pub unsure: usize,
}

impl Ended {
    /// `kind` is "sent" or "loaded", for the messages.
    pub fn body(&self, i18n: &I18n, kind: &str) -> String {
        let all = [("done", self.done), ("failed", self.failed), ("unsure", self.unsure)];
        let some = all.into_iter().filter(|(_, count)| *count > 0);
        let texts = some.map(|(how, count)| i18n.tf(&format!("xfer-{kind}-{how}"), &[("count", count.into())]));
        texts.collect::<Vec<_>>().join(" ")
    }
}

#[derive(Clone, Copy, PartialEq)]
enum State {
    GoesOn,
    Done,
    Failed,
    Unsure,
    Canceled,
    Unknown,
}

/// One end: its ID, and when it was. With another time it was tried again.
type End = (String, i64);

fn send(send: &Send) -> (End, State) {
    let state = match send.state {
        SendState::Queued | SendState::Sending => State::GoesOn,
        SendState::Done => State::Done,
        SendState::Failed if send.unsure => State::Unsure,
        SendState::Failed => State::Failed,
        SendState::Canceled => State::Canceled,
        SendState::Unknown => State::Unknown,
    };
    ((send.id.clone(), send.at), state)
}

/// A download that is tried again has another ID, and none has a time.
fn download(one: &DriveDownload) -> (End, State) {
    let left_out = one.tree.as_ref().is_some_and(|tree| tree.skipped + tree.failed + tree.unlisted > 0);
    let state = match one.state {
        DownloadState::Queued | DownloadState::Loading => State::GoesOn,
        DownloadState::Done if left_out => State::Unsure,
        DownloadState::Done => State::Done,
        DownloadState::Failed => State::Failed,
        DownloadState::Canceled => State::Canceled,
        DownloadState::Unknown => State::Unknown,
    };
    ((one.id.clone(), 0), state)
}

/// What is known about one kind of transfers of an account.
#[derive(Default)]
struct Followed {
    /// The ends that are in the list. `None` is not known yet. What leaves the
    /// list does not come again.
    ends: Option<BTreeSet<End>>,
    /// Those that were not told yet.
    sum: Ended,
}

impl Followed {
    /// Returns what there is to tell. While it is not `wanted`, nothing is
    /// kept for later.
    fn step(&mut self, all: impl Iterator<Item = (End, State)>, wanted: bool) -> Option<Ended> {
        let (mut ends, mut go_on) = (BTreeSet::new(), false);
        for (end, state) in all {
            match state {
                State::GoesOn => go_on = true,
                State::Unknown => {}
                _ => {
                    let new = self.ends.as_ref().is_some_and(|before| !before.contains(&end));
                    let count = usize::from(new && wanted);
                    match state {
                        State::Done => self.sum.done += count,
                        State::Failed => self.sum.failed += count,
                        State::Unsure => self.sum.unsure += count,
                        _ => {}
                    }
                    ends.insert(end);
                }
            }
        }
        self.ends = Some(ends);
        if !wanted {
            self.sum = Ended::default();
        }
        let some = !go_on && self.sum != Ended::default();
        some.then(|| std::mem::take(&mut self.sum))
    }
}

#[derive(Default)]
pub struct Transfers {
    sends: Followed,
    downloads: Followed,
}

impl Transfers {
    /// The sends and the downloads that there is something to tell about.
    pub fn step(&mut self, account: &Account, wanted: bool) -> (Option<Ended>, Option<Ended>) {
        let sends = account.taildrop.as_ref().map(|taildrop| taildrop.sends.iter().map(send));
        let downloads = account.drive.as_ref().map(|drive| drive.downloads.iter().map(download));
        (sends.and_then(|all| self.sends.step(all, wanted)), downloads.and_then(|all| self.downloads.step(all, wanted)))
    }
}

#[cfg(test)]
mod tests {
    use tailsocks_backend::protocol::{Drive, DriveSaved, Taildrop};

    use super::*;

    const WANTED: bool = true;

    fn ended(done: usize, failed: usize, unsure: usize) -> Option<Ended> {
        Some(Ended { done, failed, unsure })
    }

    fn one(id: &str, state: SendState, at: i64) -> Send {
        Send { id: id.into(), state, at, name: "secret.txt".into(), ..Send::default() }
    }

    fn sending(sends: Vec<Send>) -> Account {
        Account { taildrop: Some(Taildrop { sends, ..Taildrop::default() }), ..Account::default() }
    }

    fn loading(all: &[(&str, DownloadState)]) -> Account {
        let one = |(id, state): &(&str, DownloadState)| DriveDownload {
            id: (*id).into(),
            state: *state,
            ..DriveDownload::default()
        };
        let downloads = all.iter().map(one).collect();
        Account { drive: Some(Drive { downloads, ..Drive::default() }), ..Account::default() }
    }

    #[test]
    fn tells_once_and_never_about_old_ones() {
        use SendState::{Done, Failed, Queued, Sending};
        let mut t = Transfers::default();
        let mut sent = |sends: Vec<Send>| t.step(&sending(sends), WANTED).0;
        assert_eq!(sent(vec![one("1", Done, 5), one("2", Failed, 6)]), None, "what is there at the start");
        assert_eq!(sent(vec![one("1", Done, 5), one("2", Failed, 6), one("3", Sending, 0)]), None);
        assert_eq!(sent(vec![one("2", Failed, 6), one("3", Done, 9)]), ended(1, 0, 0));
        assert_eq!(sent(vec![one("2", Failed, 6), one("3", Done, 9)]), None, "once");
        assert_eq!(sent(vec![one("3", Done, 9)]), None, "an old one is forgotten");
        assert_eq!(sent(vec![one("3", Done, 9), one("4", Failed, 10)]), ended(0, 1, 0), "nobody saw it begin");
        assert_eq!(sent(vec![one("3", Done, 9), one("4", Failed, 12)]), ended(0, 1, 0), "it was tried again");
        assert_eq!(sent(vec![one("3", Done, 9), one("4", Queued, 0)]), None);
        assert_eq!(sent(vec![one("3", Done, 9), one("4", Done, 13)]), ended(1, 0, 0));
        assert_eq!(t.step(&Account::default(), WANTED), (None, None), "nothing is known for a moment");
        assert_eq!(t.step(&sending(vec![one("3", Done, 9), one("4", Done, 13)]), WANTED), (None, None));
    }

    #[test]
    fn many_that_end_together_are_one_notification() {
        use SendState::{Done, Failed, Queued, Sending};
        let mut t = Transfers::default();
        let mut sent = |states: [SendState; 4]| {
            let at = |state| if matches!(state, Queued | Sending) { 0 } else { 5 };
            let sends = states.iter().enumerate().map(|(n, state)| one(&n.to_string(), *state, at(*state)));
            t.step(&sending(sends.collect()), WANTED).0
        };
        assert_eq!(sent([Sending, Queued, Queued, Queued]), None);
        assert_eq!(sent([Done, Sending, Queued, Queued]), None, "others go on");
        assert_eq!(sent([Done, Failed, Sending, Queued]), None);
        assert_eq!(sent([Done, Failed, Done, Sending]), None);
        assert_eq!(sent([Done, Failed, Done, Done]), ended(3, 1, 0));
        assert_eq!(sent([Done, Failed, Done, Done]), None);
    }

    #[test]
    fn what_is_not_known_is_never_a_success_and_a_stop_is_no_news() {
        let mut t = Transfers::default();
        let mut sent = |send: Send| t.step(&sending(vec![send]), WANTED).0;
        assert_eq!(sent(one("0", SendState::Sending, 0)), None);
        assert_eq!(sent(Send { unsure: true, ..one("0", SendState::Failed, 1) }), ended(0, 0, 1));
        for (id, state) in [("1", SendState::Canceled), ("2", SendState::Unknown)] {
            assert_eq!(sent(one(id, SendState::Sending, 0)), None);
            assert_eq!(sent(one(id, state, 1)), None, "{state:?}");
        }

        use DownloadState::{Canceled, Done, Failed, Loading, Unknown};
        let mut loaded = |all: &[(&str, DownloadState)]| t.step(&loading(all), WANTED).1;
        assert_eq!(loaded(&[]), None);
        let all = [("1", Done), ("2", Failed), ("3", Canceled), ("4", Unknown)];
        assert_eq!(loaded(&[all[0], all[1], all[2], all[3], ("5", Loading)]), None);
        assert_eq!(loaded(&all), ended(1, 1, 0));
        let tree = |saved: DriveSaved| {
            let tree = Some(saved);
            download(&DriveDownload { state: Done, tree, ..DriveDownload::default() }).1
        };
        assert!(tree(DriveSaved::default()) == State::Done);
        for saved in [
            DriveSaved { skipped: 1, ..DriveSaved::default() },
            DriveSaved { failed: 1, ..DriveSaved::default() },
            DriveSaved { unlisted: 1, ..DriveSaved::default() },
        ] {
            assert!(tree(saved) == State::Unsure, "a part is missing");
        }
    }

    #[test]
    fn turning_it_on_tells_nothing_about_before() {
        use SendState::{Done, Sending};
        let mut t = Transfers::default();
        let before = sending(vec![one("1", Sending, 0), one("2", Sending, 0)]);
        assert_eq!(t.step(&before, WANTED), (None, None));
        assert_eq!(t.step(&sending(vec![one("1", Done, 1), one("2", Sending, 0)]), WANTED), (None, None));
        assert_eq!(t.step(&sending(vec![one("1", Done, 1), one("2", Sending, 0)]), false), (None, None));
        assert_eq!(t.step(&sending(vec![one("1", Done, 1), one("2", Done, 2)]), WANTED).0, ended(1, 0, 0));
    }

    #[test]
    fn the_texts_say_only_how_many() {
        for language in ["en", "ru"] {
            let i18n = I18n::new(Some(language));
            for kind in ["sent", "loaded"] {
                let body = |done, failed, unsure| Ended { done, failed, unsure }.body(&i18n, kind);
                let alone = [body(7, 0, 0), body(0, 8, 0), body(0, 0, 9)];
                for (text, count) in alone.iter().zip(["7", "8", "9"]) {
                    assert!(text.contains(count) && text.len() < 160, "{language} {kind}: {text}");
                }
                assert_eq!(body(7, 8, 9), alone.join(" "));
            }
        }
    }
}
