//! One device of the admin console: what is known about it, and what can be
//! changed.

use eframe::egui::Ui;
use tailsocks_backend::protocol::admin::{Change, Device};

use super::super::device::now;
use super::super::nodes;
use super::super::settings::rows::{self, Unsaved, Words};
use super::find::short_name;
use super::lists::{At, tags};
use super::{text, web};
use crate::design::parts::{self, Group, Row};
use crate::design::{Icon, Tokens, Tone};
use crate::i18n::I18n;
use crate::ui::Cx;

/// The most important state of a device, for its row.
pub fn state(i18n: &I18n, d: &Device, now: i64) -> (Tone, String) {
    let (tone, id) = match d.online {
        _ if d.authorized == Some(false) => (Tone::Warn, "admin-waiting"),
        _ if d.key_expiry != 0 && d.key_expiry <= now => (Tone::Warn, "admin-expired"),
        Some(true) => (Tone::Good, "admin-online"),
        Some(false) => (Tone::Idle, "admin-offline"),
        None => (Tone::Unknown, "admin-unknown"),
    };
    (tone, i18n.t(id))
}

/// All that [`state`] can say.
pub fn state_ids() -> [&'static str; 5] {
    ["admin-waiting", "admin-expired", "admin-online", "admin-offline", "admin-unknown"]
}

fn is_exit(route: &str) -> bool {
    matches!(route, "0.0.0.0/0" | "::/0")
}

/// What can be switched for a device: first the exit node, which has two
/// routes, then each network. A route that is enabled but not offered any more
/// can still be turned off.
fn switches(d: &Device) -> Vec<String> {
    let (advertised, enabled) = (d.advertised.iter().flatten(), d.enabled.iter().flatten());
    let mut out: Vec<String> = Vec::new();
    for route in advertised.chain(enabled) {
        let route = if is_exit(route) { "0.0.0.0/0" } else { route.as_str() };
        if !out.iter().any(|known| known == route) {
            out.push(route.to_owned());
        }
    }
    out.sort_by_key(|route| !is_exit(route));
    out
}

/// The routes with one of them turned on or off.
fn turned(enabled: &[String], route: &str, on: bool) -> Vec<String> {
    let is_it = |other: &String| other == route || is_exit(route) && is_exit(other);
    let mut out: Vec<String> = enabled.iter().filter(|other| !is_it(other)).cloned().collect();
    if on {
        out.push(route.to_owned());
        if is_exit(route) {
            out.push("::/0".into());
        }
    }
    out
}

/// Whether both are the same routes in any order.
fn same(a: &[String], b: &[String]) -> bool {
    a.iter().all(|route| b.contains(route)) && b.iter().all(|route| a.contains(route))
}

/// Everything that is known, and nothing else.
fn facts(i18n: &I18n, d: &Device, now: i64) -> Vec<(&'static str, Tone, String)> {
    let mut out = Vec::new();
    let mut add = |id, tone, text: String| {
        if !text.trim().is_empty() {
            out.push((id, tone, text.trim().to_owned()));
        }
    };
    if !d.own.is_empty() {
        add("admin-own", Tone::Info, i18n.tf("admin-own-account", &[("name", d.own.as_str().into())]));
    }
    if !d.exit.is_empty() {
        add("admin-exit", Tone::Info, i18n.tf("admin-exit-account", &[("name", d.exit.as_str().into())]));
    }
    let (tone, text) = state(i18n, d, now);
    add("admin-state", tone, text);
    if d.external {
        add("admin-external", Tone::Info, i18n.t("admin-external-line"));
    }
    if d.copied {
        add("admin-copied", Tone::Warn, i18n.t("admin-copied-line"));
    }
    add("admin-lock", Tone::Bad, d.lock_error.clone());
    add("admin-full-name", Tone::Plain, d.name.clone());
    add("admin-hostname", Tone::Plain, d.hostname.clone());
    add("admin-address", Tone::Plain, d.ips.join(", "));
    add("admin-owner", Tone::Plain, d.user.clone());
    add("admin-tags", Tone::Plain, d.tags.join(", "));
    add("admin-system", Tone::Plain, nodes::os_name(&d.os).to_owned());
    let update = if d.update { i18n.t("admin-update") } else { String::new() };
    add("admin-version", Tone::Plain, nodes::join(&[d.version.clone(), update]));
    if d.last_seen != 0 && d.online != Some(true) {
        add("admin-seen", Tone::Plain, text::ago(i18n, d.last_seen, now));
    }
    if d.created != 0 {
        add("admin-created", Tone::Plain, text::ago(i18n, d.created, now));
    }
    if d.never_expires {
        add("admin-key", Tone::Plain, i18n.t("admin-never-expires"));
    } else if d.key_expiry != 0 {
        let (tone, text) = text::expiry(i18n, d.key_expiry, now);
        add("admin-key", tone, text);
    }
    if d.ephemeral {
        add("admin-kind", Tone::Plain, i18n.t("admin-ephemeral"));
    }
    out
}

pub struct Details {
    pub id: String,
    name: Option<String>,
    ipv4: Option<String>,
    tags: Option<String>,
    tag_list: super::tag_list::Picker,
    /// The routes that the user wants, until they are asked about.
    routes: Option<Vec<String>>,
    pub shares: super::invites::Section,
    pub network: super::network::Section,
}

impl Details {
    pub fn new(id: String) -> Details {
        Details {
            id,
            name: None,
            ipv4: None,
            tags: None,
            tag_list: Default::default(),
            routes: None,
            shares: Default::default(),
            network: Default::default(),
        }
    }

    /// `None` is a device that is not there any more.
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, at: &At, device: Option<&Device>) -> Option<Change> {
        let t = Tokens::new(cx.theme);
        let Some(d) = device else {
            parts::empty_state(ui, &t, Icon::Devices, &cx.t("admin-gone"), "", None);
            return None;
        };
        let ctx = ui.ctx().clone();
        parts::setting_group(ui, &t, cx.i18n, short_name(&d.name), |group| {
            for (id, tone, text) in facts(cx.i18n, d, now()) {
                group.fact(Row::new(&cx.t(id)).state(tone, &text));
            }
            web::update(group, &ctx, cx, at.profile, d);
        });
        self.network.ui(ui, cx, at, &d.id, now());
        if d.external {
            return None; // only its own tailnet can change it
        }
        let mut change = None;
        rows::group(ui, cx, "admin-changes", false, |group| change = self.rows(group, cx, at, d));
        if at.knows("device.set_tags") && at.blocked(cx).is_none() {
            let current = d.tags.join(", ");
            let typed = self.tags.as_deref().unwrap_or(&current);
            if let Some(new) = self.tag_list.ui(ui, cx, &at.profile.id, "device", typed) {
                self.tags = (new != current).then_some(new);
            }
        }
        let routes = self.routes(ui, cx, at, d);
        let share = self.shares.ui(ui, cx, at, &d.id);
        change.or(routes).or(share)
    }

    fn rows(&mut self, group: &mut Group, cx: &Cx, at: &At, d: &Device) -> Option<Change> {
        let target = d.id.as_str();
        let mut buttons = Vec::new();
        match d.authorized {
            Some(true) => buttons.push(("admin-unapprove", "device.unapprove")),
            Some(false) | None => buttons.push(("admin-approve", "device.approve")),
        }
        if d.never_expires {
            buttons.push(("admin-expiry", "device.expiry"));
        } else {
            buttons.push(("admin-no-expiry", "device.no_expiry"));
        }
        buttons.extend([("admin-expire", "device.expire"), ("admin-delete", "device.delete")]);

        let words = ("admin-name", "admin-name-info", "device.rename");
        let mut change = at.text(group, cx, words, (&mut self.name, short_name(&d.name)), target);
        change = at.button(group, cx, ("apages-reset-name", "device.reset_name"), target).or(change);
        let words = ("apages-ipv4", "apages-ipv4-info", "device.ipv4");
        let current = d.ips.iter().find(|ip| ip.contains('.')).map_or("", String::as_str);
        change = at.text(group, cx, words, (&mut self.ipv4, current), target).or(change);
        let (words, current) = (("admin-tags", "admin-tags-info", "device.set_tags"), d.tags.join(", "));
        if let Some(new) = at.text(group, cx, words, (&mut self.tags, &current), target) {
            change = Some(Change { values: tags(&new.value), value: String::new(), ..new });
        }
        for button in buttons {
            change = at.button(group, cx, button, target).or(change);
        }
        change
    }

    /// A switch for each route. Nothing happens before the question about all
    /// of them.
    fn routes(&mut self, ui: &mut Ui, cx: &Cx, at: &At, d: &Device) -> Option<Change> {
        if !at.knows("device.routes") {
            return None;
        }
        let Some(current) = &d.enabled else {
            rows::group(ui, cx, "admin-routes", false, |group| {
                group.fact(Row::new(&cx.t("admin-routes")).state(Tone::Unknown, &cx.t("admin-routes-unknown")));
            });
            // The question reads the device itself, but there is nothing to
            // choose from before that.
            return None;
        };
        let all = switches(d);
        if all.is_empty() {
            return None;
        }
        let mut clicked = None;
        rows::group(ui, cx, "admin-routes", false, |group| {
            let mut wanted = self.routes.clone().unwrap_or_else(|| current.clone());
            for route in &all {
                let on = wanted.iter().any(|other| other == route || is_exit(route) && is_exit(other));
                let title = if is_exit(route) { cx.t("admin-exit-routes") } else { route.clone() };
                let words = Words::named(title).more(&cx.t("admin-routes-info")).blocked(at.blocked(cx));
                if let Some(on) = rows::switch(group, &words, Some(on)) {
                    wanted = turned(&wanted, route, on);
                }
            }
            self.routes = (!same(&wanted, current)).then_some(wanted);
            if self.routes.is_some() {
                let can = at.blocked(cx).is_none();
                let (title, save) = ("admin-routes", "admin-ask-change");
                clicked = Unsaved { title, save, tone: Tone::Info, line: "", can }.show(group, cx);
            }
        });
        let values = self.routes.take_if(|_| clicked.is_some())?;
        (clicked == Some(true)).then(|| Change { values, ..at.change("device.routes", &d.id) })
    }
}

#[cfg(test)]
mod tests {
    use serde_json::{json, to_value};
    use tailsocks_backend::protocol::admin::{Listed, Profile};

    use super::super::super::nodes::testing::{Window, account};
    use super::*;

    fn list(all: &[&str]) -> Vec<String> {
        all.iter().map(|s| (*s).to_owned()).collect()
    }

    fn device() -> Device {
        let advertised = Some(list(&["10.0.0.0/8", "::/0", "0.0.0.0/0"]));
        let (id, name, authorized) = ("nA".into(), "nas.example.ts.net".into(), Some(true));
        let enabled = Some(list(&["192.168.1.0/24"]));
        Device { id, name, authorized, advertised, enabled, tags: list(&["tag:a"]), ..Device::default() }
    }

    const ACTIONS: [&str; 7] = [
        "device.unapprove",
        "device.no_expiry",
        "device.expire",
        "device.delete",
        "device.rename",
        "device.set_tags",
        "device.routes",
    ];

    fn run(details: &mut Details, writable: bool, d: &Device, clicks: &[&str]) -> (Vec<serde_json::Value>, Window) {
        let profile = Profile { id: "p1".into(), writable, ..Profile::default() };
        let about = Listed { actions: list(&ACTIONS), ..Listed::default() };
        let mut window = Window::new(vec![account(0)]);
        window.size = eframe::egui::vec2(670.0, 1400.0);
        let mut changes = Vec::new();
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            let at = At { profile: &profile, about: &about };
            changes.extend(details.ui(ui, cx, &at, Some(d)).map(|change| to_value(change).unwrap()));
        };
        window.settle(&mut draw);
        for click in clicks {
            window.click(click, &mut draw);
        }
        (changes, window)
    }

    #[test]
    fn an_exit_node_is_one_switch_for_two_routes() {
        let d = device();
        assert_eq!(switches(&d), ["0.0.0.0/0", "10.0.0.0/8", "192.168.1.0/24"]);
        let on = turned(&list(&["10.0.0.0/8"]), "0.0.0.0/0", true);
        assert_eq!(on, ["10.0.0.0/8", "0.0.0.0/0", "::/0"]);
        assert_eq!(turned(&on, "0.0.0.0/0", false), ["10.0.0.0/8"]);
        assert!(same(&on, &list(&["::/0", "10.0.0.0/8", "0.0.0.0/0"])) && !same(&on, &[]));
    }

    #[test]
    fn routes_are_only_asked_about_after_the_button() {
        let mut details = Details::new("nA".into());
        let (changes, window) = run(&mut details, true, &device(), &["10.0.0.0/8"]);
        assert!(changes.is_empty() && window.shows("Not saved: Routes"), "{:?}", window.texts());
        let (changes, window) = run(&mut details, true, &device(), &["10.0.0.0/8"]);
        assert!(changes.is_empty() && !window.shows("Not saved"), "it is as before again");

        // Here it is the only button.
        let mut details = Details { routes: Some(list(&["10.0.0.0/8"])), ..Details::new("nA".into()) };
        let profile = Profile { id: "p1".into(), writable: true, ..Profile::default() };
        let about = Listed { actions: list(&["device.routes"]), ..Listed::default() };
        let mut window = Window::new(vec![account(0)]);
        window.size = eframe::egui::vec2(670.0, 1000.0);
        let (d, mut changes) = (device(), Vec::new());
        window.click("Look…", &mut |ui, cx| {
            let at = At { profile: &profile, about: &about };
            changes.extend(details.ui(ui, cx, &at, Some(&d)).map(|change| to_value(change).unwrap()));
        });
        let expected = json!({"profile": "p1", "action": "device.routes", "targets": ["nA"], "values": ["10.0.0.0/8"]});
        assert_eq!(changes, [expected]);
        assert!(details.routes.is_none());
    }

    #[test]
    fn a_draft_becomes_one_question() {
        let mut details = Details { name: Some("new".into()), ..Details::new("nA".into()) };
        let (changes, _) = run(&mut details, true, &device(), &["Save"]);
        assert_eq!(changes, [json!({"profile": "p1", "action": "device.rename", "targets": ["nA"], "value": "new"})]);
        let mut details = Details { tags: Some("tag:b, c".into()), ..Details::new("nA".into()) };
        let (changes, _) = run(&mut details, true, &device(), &["Save"]);
        let expected =
            json!({"profile": "p1", "action": "device.set_tags", "targets": ["nA"], "values": ["tag:b", "c"]});
        assert_eq!(changes, [expected]);
    }

    #[test]
    fn only_what_is_possible_is_offered() {
        let (_, window) = run(&mut Details::new("nA".into()), true, &device(), &[]);
        assert!(window.shows("Delete the device") && !window.shows("Approve the device"));
        let (changes, window) = run(&mut Details::new("nA".into()), false, &device(), &["10.0.0.0/8"]);
        assert!(changes.is_empty() && window.shows("The profile is read-only") && !window.shows("Not saved"));
        let external = Device { external: true, ..device() };
        let (_, window) = run(&mut Details::new("nA".into()), true, &external, &[]);
        assert!(window.shows("another tailnet") && !window.shows("Delete the device"));
        let unknown = Device { enabled: None, advertised: None, ..device() };
        let (_, window) = run(&mut Details::new("nA".into()), true, &unknown, &[]);
        assert!(window.shows("not known"), "{:?}", window.texts());
    }

    #[test]
    fn the_worst_state_comes_first_and_unknown_is_not_offline() {
        let i18n = I18n::new(Some("en"));
        let tone = |d: &Device| state(&i18n, d, 100).0;
        assert_eq!(tone(&device()), Tone::Unknown);
        assert_eq!(tone(&Device { online: Some(false), ..device() }), Tone::Idle);
        assert_eq!(tone(&Device { online: Some(true), ..device() }), Tone::Good);
        assert_eq!(tone(&Device { online: Some(true), key_expiry: 100, ..device() }), Tone::Warn);
        assert_eq!(tone(&Device { online: Some(true), authorized: Some(false), ..device() }), Tone::Warn);
        for (d, text) in [
            (Device { own: "Home".into(), ..device() }, "Home"),
            (Device { exit: "Work".into(), ..device() }, "Work"),
            (Device { lock_error: "not signed".into(), ..device() }, "not signed"),
        ] {
            assert!(facts(&i18n, &d, 100).iter().any(|(.., line)| line.contains(text)), "{text}");
        }
        assert!(facts(&i18n, &device(), 100).iter().all(|(id, ..)| *id != "admin-key"), "nothing is known");
    }

    #[test]
    fn everything_fits() {
        let long = "very-long-name-".repeat(6);
        // The first part is also in a field, which scrolls what it has no room for.
        let name = format!("nas.{long}");
        let d = Device { name, own: long.clone(), exit: long, copied: true, ..device() };
        let profile = Profile { id: "p1".into(), ..Profile::default() };
        let about = Listed { actions: list(&ACTIONS), ..Listed::default() };
        for (at, mut window) in Window::all(&[account(0)]) {
            let mut details = Details::new("nA".into());
            window.walk(&at, &mut |ui, cx| {
                _ = details.ui(ui, cx, &At { profile: &profile, about: &about }, Some(&d));
            });
        }
    }
}
