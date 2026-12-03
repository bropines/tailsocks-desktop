//! Asks for the history of an account when it is shown, and again only if
//! something in it may have changed.

use std::borrow::Cow;
use std::hash::{DefaultHasher, Hash, Hasher};

use eframe::egui::Ui;
use tailsocks_backend::protocol::{Direction, Send, SendState, Taildrop, TaildropEntry, TaildropHistory};
use tailsocks_backend::{Account, Call, Link};

use crate::errors::Failure;
use crate::ui::{Cx, Job};

/// Of one account. Another one begins again, so nothing of two is mixed.
#[derive(Default)]
pub struct Record {
    account: String,
    /// What the last question was about, see [`stamp`].
    asked: Option<u64>,
    job: Option<Job>,
    came: Option<TaildropHistory>,
    error: Failure,
}

/// What there is to show.
pub struct Shown<'a> {
    pub entries: Cow<'a, [TaildropEntry]>,
    /// Why these are not all entries, as far as that is known.
    pub error: Option<&'a Failure>,
    /// The first answer is on its way.
    pub waits: bool,
    /// Why the layer cannot read the history.
    pub problem: &'a str,
}

fn is_over(send: &Send) -> bool {
    matches!(send.state, SendState::Done | SendState::Failed | SendState::Canceled)
}

/// It changes with everything of the history that is in the snapshot. All
/// that is new is there first.
fn stamp(taildrop: &Taildrop) -> u64 {
    let mut hash = DefaultHasher::new();
    for send in taildrop.sends.iter().filter(|send| is_over(send)) {
        (&send.id, send.at, send.state as u8, send.unsure).hash(&mut hash);
    }
    for file in &taildrop.received {
        (&file.id, &file.from, file.at).hash(&mut hash);
    }
    taildrop.problem.hash(&mut hash);
    hash.finish()
}

/// What a layer without the call has. It never says more than the layer does.
fn newest(taildrop: &Taildrop) -> Vec<TaildropEntry> {
    let sent = |send: &Send| TaildropEntry {
        id: send.id.clone(),
        direction: Direction::Sent,
        name: send.name.clone(),
        device: send.node_name.clone(),
        size: send.size,
        at: send.at,
        state: if send.unsure { SendState::Unknown } else { send.state },
        error: send.error.clone(),
        reason: send.reason.clone(),
    };
    let received = taildrop.received.iter().map(|file| TaildropEntry {
        id: file.id.clone(),
        direction: Direction::Received,
        name: file.name.clone(),
        device: file.from.clone(),
        size: file.size,
        at: file.at,
        state: match (file.error.is_empty(), file.path.is_empty()) {
            (false, _) => SendState::Failed,
            (true, false) => SendState::Done,
            (true, true) => SendState::Unknown,
        },
        error: file.error.clone(),
        reason: String::new(),
    });
    let mut all: Vec<_> = taildrop.sends.iter().rev().filter(|send| is_over(send)).map(sent).chain(received).collect();
    all.sort_by_key(|entry| std::cmp::Reverse(entry.at));
    all
}

impl Record {
    /// Call it in each frame in which the history is shown.
    pub fn update(&mut self, ui: &Ui, cx: &Cx, account: &Account, taildrop: &Taildrop) -> Shown<'_> {
        if self.account != account.id {
            *self = Record { account: account.id.clone(), ..Record::default() };
        }
        if let Some(answer) = self.job.as_ref().and_then(Job::take) {
            self.job = None;
            let read = answer.map_err(Failure::from);
            match read.and_then(|value| serde_json::from_value(value).map_err(|e| e.to_string().into())) {
                Ok(history) => (self.came, self.error) = (Some(history), Failure::default()),
                // What came before may not be true any more.
                Err(why) => (self.came, self.error) = (None, why),
            }
        }
        let connected = cx.view.link == Link::Connected;
        if !connected {
            (self.asked, self.job) = (None, None); // the next layer may be another one
        } else if self.job.is_none() {
            let now = stamp(taildrop);
            if self.asked != Some(now) {
                self.asked = Some(now);
                self.job = Some(cx.call(ui, Call::TaildropHistory { id: account.id.clone() }));
                ui.ctx().request_repaint(); // the answer may be there at once
            }
        }
        let waits = connected && self.came.is_none() && self.job.is_some();
        let problem = self.came.as_ref().map_or("", |history| history.problem.as_str());
        let entries = match &self.came {
            Some(history) => Cow::Borrowed(history.entries.as_slice()),
            None if waits => Cow::default(),
            None => Cow::Owned(newest(taildrop)),
        };
        let error = Some(&self.error).filter(|error| !error.is_empty() && !waits);
        Shown { entries, error, waits, problem }
    }

    /// Asks again, after a click.
    pub fn again(&mut self) {
        (self.asked, self.error) = (None, Failure::default());
    }
}

#[cfg(test)]
mod tests {
    use tailsocks_backend::protocol::ReceivedFile;

    use super::*;

    #[test]
    fn all_that_ends_changes_the_stamp() {
        let send = |state| Send { id: "S1".into(), state, ..Send::default() };
        let with = |send: Send| Taildrop { sends: vec![send], ..Taildrop::default() };
        let none = stamp(&Taildrop::default());
        assert_eq!(stamp(&with(send(SendState::Sending))), none, "it is not over");
        let moved = Send { sent: 5, speed: 9, ..send(SendState::Sending) };
        assert_eq!(stamp(&with(moved)), none, "only its progress");
        let mut seen = vec![none];
        let mut new = |taildrop: Taildrop| {
            let stamp = stamp(&taildrop);
            assert!(!seen.contains(&stamp), "{taildrop:?}");
            seen.push(stamp);
        };
        new(with(send(SendState::Done)));
        new(with(send(SendState::Failed)));
        new(with(Send { at: 5, ..send(SendState::Failed) }));
        new(with(Send { unsure: true, ..send(SendState::Failed) }));
        let file = ReceivedFile { id: "R1".into(), ..ReceivedFile::default() };
        new(Taildrop { received: vec![file.clone()], ..Taildrop::default() });
        new(Taildrop { received: vec![ReceivedFile { from: "phone".into(), ..file }], ..Taildrop::default() });
        new(Taildrop { problem: "it is broken".into(), ..Taildrop::default() });
    }

    #[test]
    fn the_newest_never_say_more_than_the_layer() {
        let send = |id: &str, state, at| Send { id: id.into(), state, at, ..Send::default() };
        let file = |id: &str, path: &str, error: &str| ReceivedFile {
            id: id.into(),
            path: path.into(),
            error: error.into(),
            at: 2,
            ..ReceivedFile::default()
        };
        let taildrop = Taildrop {
            sends: vec![
                send("old", SendState::Done, 0),
                send("failed", SendState::Failed, 1),
                Send { unsure: true, ..send("unsure", SendState::Canceled, 3) },
                send("goes on", SendState::Sending, 0),
                send("new kind", SendState::Unknown, 0),
            ],
            received: vec![file("saved", "/a", ""), file("lost", "", "why"), file("nowhere", "", "")],
            ..Taildrop::default()
        };
        let all = newest(&taildrop);
        let all: Vec<_> = all.iter().map(|entry| (entry.id.as_str(), entry.state)).collect();
        let expected = [
            ("unsure", SendState::Unknown),
            ("saved", SendState::Done),
            ("lost", SendState::Failed),
            ("nowhere", SendState::Unknown),
            ("failed", SendState::Failed),
            ("old", SendState::Done),
        ];
        assert_eq!(all, expected);
    }
}
