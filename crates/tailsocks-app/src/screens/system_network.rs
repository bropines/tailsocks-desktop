//! How this computer itself gets to the internet, and its DNS servers. The
//! layer reads it when this opens and after a click. It only shows facts with
//! their source: it does not guess why something does not work.

use std::collections::HashSet;

use eframe::egui::Ui;
use tailsocks_backend::protocol::{SystemDns, SystemNetwork, SystemRoute};
use tailsocks_backend::{Call, Link};

use super::diagnostics::Answer;
use super::ping::short;
use crate::design::parts::{self, Row};
use crate::design::{Tokens, Tone};
use crate::i18n::I18n;
use crate::ui::Cx;

/// More places with DNS servers are only counted.
const MOST: usize = 30;
/// The same for the servers of each.
const MOST_SERVERS: usize = 8;

#[derive(Default)]
pub struct Section {
    answer: Answer<SystemNetwork>,
    /// The last frame with this page. After a gap it has just opened again.
    drawn: Option<u64>,
}

fn way(i18n: &I18n, route: &SystemRoute) -> (Tone, String) {
    let names = route.interfaces.iter().map(|name| short(name)).collect::<Vec<_>>().join(", ");
    let (tone, text) = match route.state.as_str() {
        "tunnel" => (Tone::Info, "sysnet-tunnel"),
        "normal" => (Tone::Plain, "sysnet-normal"),
        "mixed" => (Tone::Info, "sysnet-mixed"),
        "none" => return (Tone::Idle, i18n.t("sysnet-none")),
        _ if route.problem.is_empty() => return (Tone::Unknown, i18n.t("net-unknown")),
        _ => return (Tone::Unknown, i18n.tf("sysnet-unknown", &[("reason", route.problem.as_str().into())])),
    };
    (tone, i18n.tf(text, &[("names", names.into())]))
}

/// The title of each place, which no other one has, and its line.
fn places(i18n: &I18n, all: &[SystemDns]) -> Vec<(String, Tone, String)> {
    let mut used = HashSet::new();
    let place = |(n, place): (usize, &SystemDns)| {
        let mut title = short(&place.source);
        if !used.insert(title.clone()) {
            title = format!("{title} ({})", n + 1);
        }
        let mut line = place.servers.iter().take(MOST_SERVERS).map(|s| short(s)).collect::<Vec<_>>().join(", ");
        if place.servers.len() > MOST_SERVERS {
            line += " …";
        }
        if line.is_empty() { (title, Tone::Idle, i18n.t("sysnet-no-servers")) } else { (title, Tone::Plain, line) }
    };
    all.iter().take(MOST).enumerate().map(place).collect()
}

/// What the place cannot say, as a message.
fn limits(from: &str) -> &'static str {
    match from {
        "file" => "sysnet-dns-file",
        "mac_file" => "sysnet-dns-mac",
        "adapters" => "sysnet-dns-adapters",
        _ => "sysnet-dns-other",
    }
}

impl Section {
    pub fn ui(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx) {
        let (i18n, frame) = (cx.i18n, ui.ctx().cumulative_frame_nr());
        let opened = self.drawn.replace(frame).is_some_and(|last| frame > last + 1);
        if opened || cx.view.link != Link::Connected {
            self.answer = Answer::default(); // who knows what it is like now
        }
        self.answer.poll();
        if !self.answer.asked() && self.answer.can_ask(cx) {
            self.answer.ask(ui, cx, Call::SystemNetwork {});
            self.answer.poll(); // a backend in a test answers at once
        }
        let (tone, line, more) = self.answer.line(cx).unwrap_or_default();
        let info = [i18n.t("sysnet-hint"), more].join("\n");
        let mut again = false;
        ui.push_id("again", |ui| {
            parts::setting_group(ui, t, i18n, "", |group| {
                let title = i18n.t("sysnet-title");
                let row = Row::new(&title).state(tone, &line).info(info.trim_end());
                again = group.button_if(self.answer.can_ask(cx), row, &i18n.t("diag-checks-again")).clicked();
            });
        });
        if again {
            self.answer.ask(ui, cx, Call::SystemNetwork {});
            return ui.ctx().request_repaint();
        }
        let Some(network) = self.answer.value.as_ref() else { return };
        parts::setting_group(ui, t, i18n, &i18n.t("sysnet-ways"), |group| {
            let info = i18n.t("sysnet-ways-hint");
            for (family, title) in [("ipv4", "net-ipv4"), ("ipv6", "net-ipv6")] {
                let route = network.routes.iter().find(|route| route.family == family);
                let (tone, line) = way(i18n, route.unwrap_or(&SystemRoute::default()));
                group.fact(Row::new(&i18n.t(title)).state(tone, &line).info(&info));
            }
        });
        let info = i18n.t(limits(&network.dns_from));
        parts::setting_group(ui, t, i18n, &i18n.t("sysnet-dns"), |group| {
            if !network.dns_problem.is_empty() || network.dns.is_empty() {
                let reason = network.dns_problem.as_str();
                let line = if reason.is_empty() { i18n.t("sysnet-no-servers") } else { reason.to_owned() };
                let (tone, title) = if reason.is_empty() {
                    (Tone::Idle, i18n.t("sysnet-dns-nothing"))
                } else {
                    (Tone::Unknown, i18n.t("sysnet-dns-missing"))
                };
                group.fact(Row::new(&title).state(tone, &line).info(&info));
            }
            for (title, tone, line) in places(i18n, &network.dns) {
                group.fact(Row::new(&title).state(tone, &line).info(&info));
            }
        });
        if network.dns.len() > MOST {
            parts::hint(ui, t, &i18n.tf("net-more", &[("count", (network.dns.len() - MOST).into())]));
        }
    }
}

#[cfg(test)]
mod tests {
    use serde_json::{Value, json};
    use tailsocks_backend::Error;

    use super::super::nodes::testing::{Window, account};
    use super::*;

    fn answer() -> Value {
        json!({
            "routes": [
                {"family": "ipv4", "state": "tunnel", "interfaces": ["utun4"], "new": 1},
                {"family": "ipv6", "state": "unknown", "problem": "the reason"},
            ],
            "dns": [
                {"source": "/etc/resolv.conf", "servers": ["127.0.0.53"]},
                {"source": "Ethernet", "servers": []},
            ],
            "dns_from": "mac_file", "dns_problem": "no such file",
        })
    }

    fn draw(section: &mut Section) -> impl FnMut(&mut Ui, &mut Cx) {
        move |ui, cx| section.ui(ui, &Tokens::new(cx.theme), cx)
    }

    fn calls(window: &Window) -> usize {
        window.fake.calls.lock().unwrap().len()
    }

    /// Also without an account: it is about the computer.
    #[test]
    fn it_reads_when_it_opens_and_after_a_click_and_not_all_the_time() {
        let mut section = Section::default();
        let mut window = Window::new(vec![]);
        window.size.y = 1200.0;
        window.fake.answers.lock().unwrap().push(Ok(answer()));
        window.settle(&mut draw(&mut section));
        for text in ["Like a VPN: utun4", "Not known: the reason", "127.0.0.53", "no such file", "It names none"] {
            assert!(window.shows(text), "{text}: {:?}", window.texts());
        }
        window.time += 300.0;
        window.settle(&mut draw(&mut section));
        assert_eq!(calls(&window), 1);

        let failed = Error { reason_code: String::new(), code: "failed".into(), message: "another reason".into() };
        window.fake.answers.lock().unwrap().push(Err(failed));
        window.click("Check again", &mut draw(&mut section));
        assert!(calls(&window) == 2 && window.shows("another reason"), "{:?}", window.texts());
        assert!(!window.shows("utun4"), "an old answer must not look like the new one");

        window.settle(&mut |_, _| {}); // another page
        window.fake.answers.lock().unwrap().push(Ok(answer()));
        window.settle(&mut draw(&mut section));
        assert!(calls(&window) == 3 && window.shows("utun4"));
        window.fake.view.lock().unwrap().link = Link::Connecting;
        window.settle(&mut draw(&mut section));
        assert!(calls(&window) == 3 && !window.shows("utun4") && window.shows("No connection"));
    }

    #[test]
    fn what_is_not_known_is_not_a_normal_network() {
        let i18n = I18n::new(Some("en"));
        let route = |state: &str| SystemRoute { state: state.into(), ..SystemRoute::default() };
        for (state, tone) in [
            ("tunnel", Tone::Info),
            ("mixed", Tone::Info),
            ("normal", Tone::Plain),
            ("none", Tone::Idle),
            ("unknown", Tone::Unknown),
            ("new", Tone::Unknown),
            ("", Tone::Unknown),
        ] {
            assert_eq!(way(&i18n, &route(state)).0, tone, "{state}");
        }
        for i18n in [i18n, I18n::new(Some("ru"))] {
            for from in ["file", "mac_file", "adapters", "new"] {
                assert!(i18n.has(limits(from)), "{from}");
            }
        }
    }

    #[test]
    fn all_titles_are_different_and_the_lists_are_cut() {
        let i18n = I18n::new(Some("en"));
        let servers = vec!["2001:db8::1".to_owned(); 50];
        let all = vec![SystemDns { source: "a long name ".repeat(20), servers }; 100];
        let shown = places(&i18n, &all);
        let titles: HashSet<_> = shown.iter().map(|(title, ..)| title).collect();
        assert_eq!((shown.len(), titles.len()), (MOST, MOST));
        assert!(shown[0].2.len() < 200 && shown[0].2.ends_with('…'));
    }

    #[test]
    fn it_fits_into_every_window() {
        for (at, mut window) in Window::all(&[account(0)]) {
            let mut value = answer();
            value["routes"][0]["interfaces"] = json!(["a long name of an adapter ".repeat(6), "another one"]);
            value["routes"][1]["problem"] = json!("a long reason ".repeat(12));
            value["dns"][0]["servers"] = json!(vec!["2001:db8:1234:5678:9abc:def0:1234:5678"; 20]);
            let mut section = Section::default();
            section.answer.value = Some(serde_json::from_value(value).unwrap());
            let seen = window.walk(&at, &mut draw(&mut section));
            for id in ["sysnet-title", "net-ipv6", "sysnet-dns-missing"] {
                let text = window.i18n.t(id);
                assert!(seen.contains(&text), "{at}: no {text:?} in {seen:?}");
            }
        }
    }
}
