//! The routes and the places of devices, for the two maps. They hardly ever
//! change, so this asks once when a map is first drawn, and again only when the
//! devices of the account change. It never asks while no map is drawn: call
//! [`Asker::update`] in the frames of a map and nowhere else.

use std::collections::HashMap;
use std::hash::{DefaultHasher, Hash, Hasher};
use std::sync::Arc;

use eframe::egui::Ui;
use tailsocks_backend::protocol::{DevicePlace, Places};
use tailsocks_backend::{Account, Call};

use super::nodes;
use crate::errors::Failure;
use crate::ui::{Cx, Job};

/// What the layer knows about the devices that say something.
#[derive(Debug, Default, PartialEq)]
pub struct Data(HashMap<String, DevicePlace>);

impl Data {
    pub fn new(places: Places) -> Data {
        Data(places.devices.into_iter().map(|d| (d.id.clone(), d)).collect())
    }

    /// `None` is a device that says nothing, which is not an error.
    pub fn get(&self, id: &str) -> Option<&DevicePlace> {
        self.0.get(id)
    }
}

/// Which account, which tailscaled and which devices an answer is about.
#[derive(Clone, Debug, PartialEq)]
struct Key {
    account: String,
    pid: u32,
    devices: u64,
}

fn key(account: &Account) -> Key {
    let mut hasher = DefaultHasher::new();
    for peer in &account.peers {
        (&peer.id, peer.exit_node_option).hash(&mut hasher);
    }
    Key { account: account.id.clone(), pid: account.pid, devices: hasher.finish() }
}

#[derive(Default)]
pub struct Asker {
    /// What was asked for last, or is being asked for.
    key: Option<Key>,
    job: Option<Job>,
    data: Option<Arc<Data>>,
    /// Why the last question failed. It is not asked again until something
    /// changes, or [`Asker::retry`].
    pub problem: Option<Failure>,
}

impl Asker {
    pub fn update(&mut self, ui: &Ui, cx: &Cx, account: &Account) {
        self.take();
        let now = key(account);
        let same_tailscaled = self.key.as_ref().is_some_and(|k| k.account == now.account && k.pid == now.pid);
        if !same_tailscaled {
            (self.data, self.problem, self.job) = (None, None, None);
        }
        if self.key.as_ref() == Some(&now) || self.job.is_some() || !nodes::is_current(cx, account) {
            return;
        }
        self.key = Some(now);
        self.job = Some(cx.call(ui, Call::Places { id: account.id.clone() }));
        self.take(); // a backend in a test answers at once
    }

    fn take(&mut self) {
        let Some(result) = self.job.as_ref().and_then(Job::take) else { return };
        self.job = None;
        let parsed = result.map_err(Failure::from);
        let parsed = parsed.and_then(|v| serde_json::from_value::<Places>(v).map_err(|e| e.to_string().into()));
        match parsed {
            Ok(places) => (self.data, self.problem) = (Some(Arc::new(Data::new(places))), None),
            Err(e) => self.problem = Some(e),
        }
    }

    /// Asks again at the next [`Asker::update`], after a failure.
    pub fn retry(&mut self) {
        if self.job.is_none() {
            self.key = None;
        }
    }

    /// `None` while nothing is known: a device that is not in it says nothing,
    /// but with no data nobody knows that.
    pub fn data(&self) -> Option<&Arc<Data>> {
        self.data.as_ref()
    }

    pub fn is_asking(&self) -> bool {
        self.job.is_some()
    }
}

#[cfg(test)]
mod tests {
    use serde_json::json;
    use tailsocks_backend::{Error, Link};

    use super::super::nodes::testing::{Window, account, node};
    use super::*;

    fn questions(window: &Window) -> usize {
        let calls = window.fake.calls.lock().unwrap();
        calls.iter().filter(|c| matches!(c, Call::Places { id } if id == "a1")).count()
    }

    fn frame(window: &mut Window, asker: &mut Asker) {
        window.frame(vec![], &mut |ui, cx| {
            let account = cx.account().unwrap().clone();
            asker.update(ui, cx, &account);
        });
    }

    #[test]
    fn asks_once_and_again_only_when_the_devices_change() {
        let mut window = Window::new(vec![account(2)]);
        let mut asker = Asker::default();
        let answer = json!({ "devices": [{ "id": "n1", "routes": ["10.0.0.0/8"] }] });
        window.fake.answers.lock().unwrap().push(Ok(answer));
        (0..30).for_each(|_| frame(&mut window, &mut asker));
        assert_eq!(questions(&window), 1);
        let data = asker.data().expect("the answer");
        assert_eq!(data.get("n1").unwrap().routes, ["10.0.0.0/8"]);
        assert!(data.get("n2").is_none() && asker.problem.is_none());

        window.fake.answers.lock().unwrap().push(Ok(json!({ "devices": [] })));
        window.change(|a| a.peers.push(node("n9", "new", "linux", 9, true)));
        frame(&mut window, &mut asker);
        assert_eq!(questions(&window), 2);
        assert!(asker.data().unwrap().get("n1").is_none());

        // A device that only went offline is the same device.
        window.change(|a| a.peers[0].online = false);
        (0..5).for_each(|_| frame(&mut window, &mut asker));
        assert_eq!(questions(&window), 2);
    }

    #[test]
    fn a_failure_is_shown_and_not_repeated_until_the_user_asks() {
        let mut window = Window::new(vec![account(2)]);
        let mut asker = Asker::default();
        let e = Error { reason_code: String::new(), code: "failed".into(), message: "no such method".into() };
        window.fake.answers.lock().unwrap().push(Err(e));
        (0..10).for_each(|_| frame(&mut window, &mut asker));
        assert_eq!((questions(&window), asker.data().is_none()), (1, true));
        assert!(asker.problem.as_ref().unwrap().text.contains("no such method"));

        window.fake.answers.lock().unwrap().push(Ok(json!({ "devices": [] })));
        asker.retry();
        frame(&mut window, &mut asker);
        assert_eq!(questions(&window), 2);
        assert!(asker.problem.is_none() && asker.data().is_some());
    }

    #[test]
    fn asks_nothing_without_current_devices_and_forgets_another_tailscaled() {
        let mut window = Window::new(vec![account(2)]);
        let mut asker = Asker::default();
        window.fake.view.lock().unwrap().link = Link::Connecting;
        frame(&mut window, &mut asker);
        assert_eq!(questions(&window), 0);

        window.fake.view.lock().unwrap().link = Link::Connected;
        window.fake.answers.lock().unwrap().push(Ok(json!({ "devices": [{ "id": "n1", "routes": ["10.0.0.0/8"] }] })));
        frame(&mut window, &mut asker);
        assert!(asker.data().is_some());
        window.change(|a| a.pid += 1);
        window.fake.view.lock().unwrap().link = Link::Connecting;
        frame(&mut window, &mut asker);
        assert!(asker.data().is_none(), "what another tailscaled said is not kept");
    }
}
