//! The devices of a tailnet: the list, and changes for several of them. The
//! page of one device is in `device.rs`.

use std::collections::BTreeSet;

use eframe::egui::{Id, Ui};
use tailsocks_backend::protocol::admin::{Change, Device, Devices, Profile};

use super::super::device::now;
use super::super::nodes;
use super::super::settings::rows::{self, Words};
use super::device::{Details, state, state_ids};
use super::filters;
use super::find::{self, Found, Query};
use super::lists::{At, Entry, empty, headings, search, state_width, tags};
use super::loaded::Loaded;
use crate::design::{Tokens, parts};
use crate::ui::Cx;

/// For several devices at a time, with their messages.
const BULK: [(&str, &str); 6] = [
    ("device.add_tags", "admin-add-tags"),
    ("device.remove_tags", "admin-remove-tags"),
    ("device.set_tags", "admin-set-tags"),
    ("device.approve", "admin-approve"),
    ("device.expire", "admin-expire"),
    ("device.delete", "admin-delete"),
];

#[derive(Default)]
pub struct Screen {
    pub list: Loaded<Devices>,
    query: Query,
    /// Of this list, query and hour, so that a long list is not searched in
    /// each frame.
    found: Option<(u64, Query, i64, Found)>,
    details: Option<Details>,
    /// The chosen devices, while several can be chosen.
    chosen: Option<BTreeSet<String>>,
    action: &'static str,
    tags: String,
    tag_list: super::tag_list::Picker,
}

impl Screen {
    /// Opens the details of a device, also if the list has not arrived yet.
    pub fn show(&mut self, id: String) {
        (self.details, self.chosen) = (Some(Details::new(id)), None);
    }

    pub fn refresh_shares(&mut self) {
        if let Some(details) = &mut self.details {
            details.shares.refresh();
            details.network.refresh();
        }
    }

    /// Returns a change to ask about. `again` becomes true if the profile has
    /// to be looked at again.
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, profile: &Profile, again: &mut bool) -> Option<Change> {
        *again |= self.list.update(ui, cx, &profile.id);
        let t = Tokens::new(cx.theme);
        let is_list = self.details.is_none();
        let (mut back, mut choosing) = (false, self.chosen.is_some());
        self.list.status(ui, &t, cx, |ui| {
            if !is_list {
                back = ui.add(parts::button(&t, &cx.t("admin-back"), false)).clicked();
            } else if profile.writable {
                ui.add(parts::checkbox(&t, &mut choosing, &cx.t("admin-choose")));
            }
        });
        if back {
            self.details = None;
            ui.ctx().request_repaint();
        }
        if choosing != self.chosen.is_some() {
            self.chosen = choosing.then(BTreeSet::new);
        }
        let data = self.list.data.as_ref()?;
        let at = At { profile, about: &data.list };
        if let Some(details) = &mut self.details {
            let device = data.devices.iter().find(|d| d.id == details.id);
            return details.ui(ui, cx, &at, device);
        }
        // Those that are gone are no targets any more.
        if let Some(chosen) = &mut self.chosen {
            chosen.retain(|id| data.devices.iter().any(|d| d.id == *id));
        }

        search(ui, cx, &mut self.query.search);
        let hour = now() / 3600;
        let known = self
            .found
            .take()
            .filter(|(version, query, at, _)| (*version, query, *at) == (self.list.version, &self.query, hour));
        let (.., found) = self.found.insert(known.unwrap_or_else(|| {
            let found = find::find(&data.devices, &self.query, now());
            (self.list.version, self.query.clone(), hour, found)
        }));
        filters::ui(ui, &t, cx, &mut self.query, found, data.devices.len());
        let mut change = None;
        if let Some(chosen) = &self.chosen {
            change = bulk(ui, cx, &at, chosen, (&mut self.action, &mut self.tags));
            if self.action.ends_with("_tags")
                && at.blocked(cx).is_none()
                && let Some(new) = self.tag_list.ui(ui, cx, &profile.id, "devices", &self.tags)
            {
                self.tags = new;
            }
        }

        let (now, mut opened) = (now(), None);
        let width = state_width(ui, cx, &state_ids());
        headings(ui, &t, cx, "admin-name", &["admin-owner", "admin-address", "admin-system"], width);
        nodes::rows(ui, &t, found.devices.len(), |ui, n, place| {
            let d = &data.devices[found.devices[n]];
            let (tone, state) = state(cx.i18n, d, now);
            let entry = Entry {
                id: Id::unique(("admin device", &profile.id, &d.id)),
                name: find::short_name(&d.name),
                columns: &columns(d),
                state: (tone, &state),
                state_width: width,
                chosen: self.chosen.as_ref().map(|chosen| chosen.contains(&d.id)),
            };
            if entry.show(ui, &t, place) {
                opened = Some(d.id.clone());
            }
        });
        if found.devices.is_empty() {
            empty(ui, &t, cx, !data.devices.is_empty());
        }
        match (opened, &mut self.chosen) {
            (Some(id), Some(chosen)) => {
                if !chosen.remove(&id) {
                    chosen.insert(id);
                }
            }
            (Some(id), None) => self.details = Some(Details::new(id)),
            (None, _) => {}
        }
        change
    }
}

/// The owner or the tags, the first address, and the system.
fn columns(d: &Device) -> [String; 3] {
    let owner = if d.tags.is_empty() { d.user.clone() } else { d.tags.join(", ") };
    let system = format!("{} {}", nodes::os_name(&d.os), d.version);
    [owner, d.ips.first().cloned().unwrap_or_default(), system.trim().to_owned()]
}

/// What to do with the chosen devices. The question comes with what would
/// happen to each of them.
fn bulk(
    ui: &mut Ui,
    cx: &Cx,
    at: &At,
    chosen: &BTreeSet<String>,
    (action, text): (&mut &'static str, &mut String),
) -> Option<Change> {
    let all = BULK.iter().filter(|(action, _)| at.knows(action));
    let all: Vec<(&'static str, String)> = all.map(|(action, title)| (*action, cx.t(title))).collect();
    if all.iter().all(|(known, _)| *known != *action) {
        *action = all.first()?.0;
    }
    let needs_tags = action.ends_with("_tags");
    let mut clicked = false;
    rows::group(ui, cx, "", false, |group| {
        let count = cx.i18n.tf("admin-chosen", &[("count", (chosen.len() as i64).into())]);
        let words = Words::new(cx, "admin-do", &["admin-bulk-info"]).line(count).blocked(at.blocked(cx));
        if let Some(other) = group.choice(words.row(), action, &all) {
            *action = other;
        }
        if needs_tags {
            let words = Words::new(cx, "admin-tags", &["admin-tags-info"]);
            group.custom(words.row(), rows::FIELD, |ui| {
                let edit = eframe::egui::TextEdit::singleline(text).hint_text("tag:server, tag:web");
                rows::field(ui, cx, "admin-tags", edit);
            });
        }
        let can = !chosen.is_empty() && at.blocked(cx).is_none();
        let words = Words::new(cx, "admin-look", &[]);
        clicked = group.button_if(can, words.row(), &cx.t("admin-ask-change")).clicked();
    });
    clicked.then(|| Change {
        targets: chosen.iter().cloned().collect(),
        values: if needs_tags { tags(text) } else { vec![] },
        ..at.change(action, "")
    })
}

#[cfg(test)]
mod tests {
    use serde_json::{Value, json, to_value};

    use super::super::super::nodes::testing::{Window, account};
    use super::*;

    fn answer(devices: Value) -> Result<Value, tailsocks_backend::Error> {
        let actions = ["device.add_tags", "device.delete", "device.rename"];
        Ok(json!({"list": {"at": now(), "actions": actions}, "devices": devices}))
    }

    fn profile(writable: bool) -> Profile {
        Profile { id: "p1".into(), name: "Work".into(), secret: true, writable, ..Profile::default() }
    }

    /// The changes that the page wants to ask about.
    fn run(window: &mut Window, screen: &mut Screen, profile: &Profile, clicks: &[&str]) -> Vec<Change> {
        let mut changes = Vec::new();
        let mut draw = |ui: &mut Ui, cx: &mut Cx| changes.extend(screen.ui(ui, cx, profile, &mut false));
        window.settle(&mut draw);
        for click in clicks {
            window.click(click, &mut draw);
        }
        changes
    }

    #[test]
    fn several_devices_make_one_change() {
        let mut window = Window::new(vec![account(0)]);
        window.size = eframe::egui::vec2(900.0, 800.0);
        let devices = json!([{"id": "nB", "name": "b.x"}, {"id": "nA", "name": "a.x"}, {"id": "nC", "name": "c.x"}]);
        window.fake.answers.lock().unwrap().push(answer(devices));
        let (mut screen, writable) = (Screen::default(), profile(true));
        screen.tags = "web, tag:db".into();
        let changes = run(&mut window, &mut screen, &writable, &["Choose several", "b", "c", "a", "a", "Look…"]);
        let expected =
            json!({"profile": "p1", "action": "device.add_tags", "targets": ["nB", "nC"], "values": ["web", "tag:db"]});
        assert_eq!(changes.iter().map(|c| to_value(c).unwrap()).collect::<Vec<_>>(), [expected]);
        assert_eq!(window.fake.calls.lock().unwrap().len(), 1, "only the list was asked for");

        let mut window = Window::new(vec![account(0)]);
        window.fake.answers.lock().unwrap().push(answer(json!([{"id": "nB", "name": "b.x"}])));
        run(&mut window, &mut Screen::default(), &profile(false), &[]);
        assert!(window.shows("b") && !window.shows("Choose several"), "it is read-only");
    }

    /// The filters ask nobody, and what is chosen stays chosen.
    #[test]
    fn filters_that_fit_no_device_show_none() {
        let mut window = Window::new(vec![account(0)]);
        window.size = eframe::egui::vec2(900.0, 800.0);
        let devices =
            json!([{"id": "nB", "name": "b.x", "update": true}, {"id": "nA", "name": "a.x", "external": true}]);
        window.fake.answers.lock().unwrap().push(answer(devices));
        let (mut screen, writable) = (Screen::default(), profile(true));
        run(&mut window, &mut screen, &writable, &["Choose several", "b", "Updates: 1"]);
        assert!(window.shows("b") && !window.shows("From others"), "{:?}", window.texts());
        screen.query.turn(find::Filter::Shared, true);
        run(&mut window, &mut screen, &writable, &[]);
        assert!(window.shows("Nothing was found") && window.shows("Shown: 0 of 2"), "{:?}", window.texts());
        assert_eq!(screen.chosen.as_ref().unwrap().len(), 1);
        run(&mut window, &mut screen, &writable, &["Clear the filters"]);
        assert!(window.shows("Shown: 2 of 2"));
        assert_eq!(window.fake.calls.lock().unwrap().len(), 1, "only the list was asked for");
    }

    #[test]
    fn an_old_list_is_shown_and_read_again() {
        let mut window = Window::new(vec![account(0)]);
        let old = json!({"list": {"at": now() - 600, "actions": []}, "devices": [{"id": "nA", "name": "old.x"}]});
        let refused = tailsocks_backend::Error {
            reason_code: String::new(),
            code: "admin_limited".into(),
            message: "try again in 42s".into(),
        };
        *window.fake.answers.lock().unwrap() = vec![Ok(old), Err(refused)];
        run(&mut window, &mut Screen::default(), &profile(false), &[]);
        let calls: Vec<_> = window.fake.calls.lock().unwrap().iter().map(|c| to_value(c).unwrap()).collect();
        assert_eq!(calls.len(), 2, "and nothing is asked again by itself");
        assert_eq!((&calls[0]["params"]["refresh"], &calls[1]["params"]["refresh"]), (&Value::Null, &json!(true)));
        for text in ["old", "10 min ago", "try again in 42s", "allows no more requests"] {
            assert!(window.shows(text), "{text}: {:?}", window.texts());
        }
    }

    #[test]
    fn everything_fits_with_many_devices_and_with_none() {
        let long = "very-long-name-".repeat(9);
        let one = |n: usize| {
            json!({"id": format!("n{n}"), "name": format!("{long}{n}"), "user": long, "ips": [long],
            "authorized": n.is_multiple_of(2), "tags": if n.is_multiple_of(3) { vec![long.clone()] } else { vec![] }})
        };
        for count in [1500, 0] {
            let devices = Value::Array((0..count).map(one).collect());
            for (at, mut window) in Window::all(&[account(0)]) {
                window.fake.answers.lock().unwrap().push(answer(devices.clone()));
                let mut screen = Screen { chosen: Some(BTreeSet::new()), ..Screen::default() };
                run(&mut window, &mut screen, &profile(true), &[]);
                window.assert_readable(&at);
                let all = [("shown", count.into()), ("count", count.into())];
                assert!(window.shows(&window.i18n.tf("afind-count", &all)), "{at}");
                let empty = window.i18n.t("admin-empty");
                if count > 0 {
                    assert!(!window.shows(&empty), "{at}");
                    continue;
                }
                // In the smallest window it is below what can be seen first.
                let profile = profile(true);
                let seen = window.walk(&at, &mut |ui, cx| _ = screen.ui(ui, cx, &profile, &mut false));
                assert!(seen.contains(&empty), "{at}: {seen:?}");
            }
        }
    }
}
