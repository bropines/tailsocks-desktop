//! The network test. The account's tailscaled measures, and only after a
//! click. What it does not say is shown as not known.

use std::collections::HashSet;

use eframe::egui::Ui;
use tailsocks_backend::protocol::{Netcheck, Relay};
use tailsocks_backend::{Account, Call};

use super::diagnostics::Answer;
use super::nodes;
use super::ping::{ago, millis, short};
use crate::design::parts::{self, Row};
use crate::design::{Tokens, Tone};
use crate::i18n::I18n;
use crate::ui::Cx;

/// More relays are only counted.
const MOST: usize = 100;

#[derive(Default)]
pub struct Section {
    /// The account and its tailscaled, which the answer is about.
    key: (String, u32),
    answer: Answer<Netcheck>,
}

/// One line about the network.
struct Fact {
    title: &'static str,
    tone: Tone,
    line: String,
    /// A message, or empty.
    info: &'static str,
}

fn facts(i18n: &I18n, check: &Netcheck) -> Vec<Fact> {
    let unknown = || (Tone::Unknown, i18n.t("net-unknown"));
    // The words for yes and no.
    let choose = |value: Option<bool>, yes: (Tone, &str), no: (Tone, &str)| match value {
        Some(true) => (yes.0, i18n.t(yes.1)),
        Some(false) => (no.0, i18n.t(no.1)),
        None => unknown(),
    };
    let with = |(tone, text): (Tone, String), more: &str| (tone, nodes::join(&[text, more.to_owned()]));
    let works = (Tone::Good, "net-works");
    let no_ipv6 = if check.ipv6_os == Some(false) { "net-ipv6-off" } else { "net-works-not" };
    let mapping = match check.port_mapping.as_str() {
        "" => unknown(),
        "none" => (Tone::Idle, i18n.t("net-mapping-none")),
        found => (Tone::Good, found.to_owned()),
    };
    let args = [("mtu", i64::from(check.mtu).into()), ("needed", i64::from(check.mtu_needed).into())];
    let mtu = match check.mtu {
        0 => unknown(),
        mtu if mtu < check.mtu_needed => (Tone::Warn, i18n.tf("net-mtu-small", &args)),
        _ => (Tone::Good, i18n.tf("net-mtu-fine", &args)),
    };
    let all = [
        ("net-udp", choose(check.udp, works, (Tone::Warn, "net-udp-blocked")), "net-udp-hint"),
        ("net-ipv4", with(choose(check.ipv4, works, (Tone::Warn, "net-works-not")), &check.public_v4), "net-ip-hint"),
        ("net-ipv6", with(choose(check.ipv6, works, (Tone::Idle, no_ipv6)), &check.public_v6), "net-ip-hint"),
        ("net-nat", choose(check.hard_nat, (Tone::Warn, "net-nat-hard"), (Tone::Good, "net-nat-easy")), "net-nat-hint"),
        ("net-mapping", mapping, "net-mapping-hint"),
        ("net-mtu", with(mtu, &check.interface), "net-mtu-hint"),
        ("net-portal", (Tone::Idle, i18n.t("net-portal-off")), "net-portal-hint"),
    ];
    all.map(|(title, (tone, line), info)| Fact { title, tone, line, info }).into()
}

/// The title of each relay, which no other one has, and its line.
fn relays(i18n: &I18n, all: &[Relay]) -> Vec<(String, Tone, String)> {
    let mut used = HashSet::new();
    let relay = |relay: &Relay| {
        let code = if relay.code.is_empty() { relay.id.to_string() } else { short(&relay.code) };
        let mut title = if relay.name.is_empty() { code } else { format!("{} ({code})", short(&relay.name)) };
        if !used.insert(title.clone()) {
            title = format!("{title} {}", relay.id);
        }
        let home = if relay.home { i18n.t("net-relay-home") } else { String::new() };
        let (tone, time) = match relay.latency_ms {
            Some(ms) => (if relay.home { Tone::Good } else { Tone::Plain }, millis(i18n, ms)),
            None => (Tone::Unknown, i18n.t("net-relay-unmeasured")),
        };
        (title, tone, nodes::join(&[time, home]))
    };
    all.iter().take(MOST).map(relay).collect()
}

impl Section {
    pub fn ui(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, account: &Account) {
        let key = (account.id.clone(), account.pid);
        if self.key != key {
            *self = Section { key, ..Section::default() };
        }
        let had = self.answer.value.is_some();
        self.answer.poll();
        if let Some(check) = self.answer.value.as_ref().filter(|_| !had) {
            super::home::remember_netcheck(ui.ctx(), account, check.clone()); // for its tile
        }
        let i18n = cx.i18n;
        let (tone, line, more) = self.answer.line(cx).unwrap_or_else(|| {
            let (tone, line) = match &self.answer.value {
                None => return Default::default(),
                Some(check) => match check.status.as_str() {
                    "done" => (Tone::Good, i18n.tf("net-measured", &[("ago", ago(i18n, check.at).into())])),
                    "no_relays" => (Tone::Warn, i18n.t("net-no-relays")),
                    "no_report" => (Tone::Warn, i18n.t("net-no-report")),
                    _ => (Tone::Unknown, i18n.t("net-not-understood")),
                },
            };
            (tone, line, String::new())
        });
        let info = [i18n.t("net-check-hint"), i18n.t("net-tun"), more].join("\n");
        let mut measure = false;
        ui.push_id("measure", |ui| {
            parts::setting_group(ui, t, i18n, "", |group| {
                let title = i18n.t("net-check");
                let row = Row::new(&title).state(tone, &line).info(info.trim_end());
                let can = self.answer.can_ask(cx) && nodes::is_current(cx, account);
                let button = if self.answer.asked() { "net-again" } else { "net-measure" };
                measure = group.button_if(can, row, &i18n.t(button)).clicked();
            });
        });
        if measure {
            self.answer.ask(ui, cx, Call::Netcheck { id: account.id.clone() });
            return ui.ctx().request_repaint();
        }
        let Some(check) = self.answer.value.as_ref().filter(|check| check.status == "done") else { return };
        ui.ctx().request_repaint_after_secs(60.0); // it says how old it is
        parts::setting_group(ui, t, i18n, &i18n.t("net-connection"), |group| {
            for fact in facts(i18n, check) {
                let info = i18n.t(fact.info);
                group.fact(Row::new(&i18n.t(fact.title)).state(fact.tone, &fact.line).info(&info));
            }
        });
        let heading = i18n.tf("net-relays", &[("count", check.relays.len().into())]);
        parts::setting_group(ui, t, i18n, &heading, |group| {
            for (title, tone, line) in relays(i18n, &check.relays) {
                group.fact(Row::new(&title).state(tone, &line));
            }
        });
        parts::hint(ui, t, &i18n.t("net-relays-hint"));
        if check.relays.len() > MOST {
            parts::hint(ui, t, &i18n.tf("net-more", &[("count", (check.relays.len() - MOST).into())]));
        }
    }
}

#[cfg(test)]
mod tests {
    use serde_json::{Value, json};
    use tailsocks_backend::{Error, Link};

    use super::super::nodes::testing::{Window, account};
    use super::*;

    fn report() -> Value {
        json!({
            "status": "done", "at": super::super::device::now(), "udp": true, "ipv4": true, "ipv6": false,
            "ipv6_os": true, "hard_nat": true, "port_mapping": "UPnP, PCP", "public_v4": "192.0.2.7", "new": 1,
            "interface": "wg0", "mtu": 1280, "mtu_needed": 1340,
            "relays": [
                { "id": 4, "code": "fra", "name": "Frankfurt", "latency_ms": 12.4, "home": true },
                { "id": 9, "code": "dfw", "name": "Dallas" },
            ],
        })
    }

    fn draw(section: &mut Section) -> impl FnMut(&mut Ui, &mut Cx) {
        move |ui, cx| {
            let account = cx.account().unwrap().clone();
            section.ui(ui, &Tokens::new(cx.theme), cx, &account);
        }
    }

    fn calls(window: &Window) -> usize {
        window.fake.calls.lock().unwrap().len()
    }

    #[test]
    fn measures_only_after_a_click_and_shows_what_is_known() {
        let mut section = Section::default();
        let mut draw = draw(&mut section);
        let mut window = Window::new(vec![account(0)]);
        window.size.y = 1600.0;
        window.settle(&mut draw);
        assert_eq!(calls(&window), 0);
        window.fake.answers.lock().unwrap().push(Ok(report()));
        window.click("Measure now", &mut draw);
        window.time += 300.0;
        window.settle(&mut draw);
        assert_eq!(calls(&window), 1, "it is not repeated");
        for text in
            ["Measured: just now", "Works · 192.0.2.7", "Hard: ", "UPnP, PCP", "1280 is too small, 1340 is needed"]
        {
            assert!(window.shows(text), "{text}: {:?}", window.texts());
        }
        assert!(window.shows("Frankfurt (fra)") && window.shows("12 ms · home"), "{:?}", window.texts());
        assert!(window.shows("Dallas (dfw)") && window.shows("Not measured this time"));

        // Without the layer, and for another tailscaled, it is gone.
        window.change(|a| a.pid += 1);
        window.settle(&mut draw);
        assert!(!window.shows("Frankfurt") && window.shows("Measure now"));
        window.fake.view.lock().unwrap().link = Link::Connecting;
        window.click("Measure now", &mut draw);
        assert_eq!(calls(&window), 1);
    }

    #[test]
    fn says_why_there_is_no_result() {
        let error =
            |code: &str| Err(Error { reason_code: String::new(), code: code.into(), message: "the reason".into() });
        for (answer, text) in [
            (Ok(json!({ "status": "no_relays", "at": 1, "relays": [] })), "The control server gives no relays"),
            (Ok(json!({ "status": "no_report", "at": 1, "relays": [] })), "tailscaled has reported nothing"),
            (Ok(json!({ "status": "new", "at": 1, "relays": [] })), "does not understand"),
            (Ok(json!({})), "missing field"),
            (error("failed"), "the reason"),
        ] {
            let mut section = Section::default();
            let mut draw = draw(&mut section);
            let mut window = Window::new(vec![account(0)]);
            window.size.y = 900.0;
            window.fake.answers.lock().unwrap().push(answer);
            window.click("Measure now", &mut draw);
            assert!(window.shows(text) && !window.shows("UDP"), "{text}: {:?}", window.texts());
        }
    }

    #[test]
    fn what_is_missing_is_not_known_and_not_bad() {
        let i18n = I18n::new(Some("en"));
        let all = facts(&i18n, &Netcheck::default());
        let unknown = all.iter().filter(|fact| fact.tone == Tone::Unknown && fact.line == "Not known").count();
        assert_eq!((unknown, all.len()), (6, 7), "only the captive portal is known");
        let tone = |check: Netcheck, title: &str| facts(&i18n, &check).iter().find(|f| f.title == title).unwrap().tone;
        assert_eq!(tone(Netcheck { udp: Some(false), ..Netcheck::default() }, "net-udp"), Tone::Warn);
        assert_eq!(tone(Netcheck { hard_nat: Some(false), ..Netcheck::default() }, "net-nat"), Tone::Good);
        let mtu = |mtu| Netcheck { mtu, mtu_needed: 1340, ..Netcheck::default() };
        assert_eq!(tone(mtu(1339), "net-mtu"), Tone::Warn);
        assert_eq!(tone(mtu(1340), "net-mtu"), Tone::Good);
    }

    #[test]
    fn all_titles_are_different_and_the_list_is_cut() {
        let relay = |id| Relay { id, code: "own".into(), name: "A relay".into(), ..Relay::default() };
        let all: Vec<_> = (0..300).map(relay).collect();
        let shown = relays(&I18n::new(Some("en")), &all);
        let titles: HashSet<_> = shown.iter().map(|(title, ..)| title).collect();
        assert_eq!((shown.len(), titles.len()), (MOST, MOST));
        assert_eq!(relays(&I18n::new(Some("en")), &[Relay { id: 900, ..Relay::default() }])[0].0, "900");
    }

    #[test]
    fn it_fits_into_every_window() {
        for (at, mut window) in Window::all(&[account(0)]) {
            let mut check = report();
            check["relays"][1]["name"] = json!("a very long name of a relay ".repeat(9));
            check["public_v6"] = json!("2001:db8:1234:5678:9abc:def0:1234:5678");
            check["interface"] = json!("a long name of an interface ".repeat(4));
            let mut section = Section { key: ("a1".into(), 0), ..Section::default() };
            section.answer.value = Some(serde_json::from_value(check).unwrap());
            let seen = window.walk(&at, &mut draw(&mut section));
            for id in ["net-again", "net-udp", "net-mtu", "net-portal", "net-relays-hint"] {
                let text = window.i18n.t(id);
                assert!(seen.contains(&text), "{at}: no {text:?} in {seen:?}");
            }
        }
    }
}
