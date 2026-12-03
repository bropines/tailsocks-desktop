//! What a device has told Tailscale about its network, like the section in
//! Android's `DeviceDetailSheet.kt` (a9dae8cc). It is only read after a click.
//! What was not reported is never shown as "no".

use eframe::egui::Ui;
use tailsocks_backend::Call;
use tailsocks_backend::protocol::admin_device::Network;

use super::super::settings::rows::{self, Words};
use super::asked::Asked;
use super::lists::At;
use super::{text, web};
use crate::design::parts::{self, Row};
use crate::design::{Tokens, Tone};
use crate::i18n::I18n;
use crate::ui::Cx;

#[derive(Default)]
pub struct Section {
    answer: Asked<Network>,
    is_open: bool,
}

/// A row: its title, and what is known.
type Fact = (&'static str, Tone, String);

fn facts(i18n: &I18n, n: &Network) -> Vec<Fact> {
    let missing = || (Tone::Unknown, i18n.t("anet-missing"));
    let known = |value: Option<bool>, yes: &str, no: &str| match value {
        Some(value) => (Tone::Plain, i18n.t(if value { yes } else { no })),
        None => missing(),
    };
    let relay = match (n.relay.is_empty(), n.milliseconds) {
        (true, _) => missing(),
        (false, None) => (Tone::Plain, n.relay.clone()),
        (false, Some(ms)) => {
            let args = [("name", n.relay.as_str().into()), ("ms", ms.into())];
            (Tone::Plain, i18n.tf("anet-relay-ms", &args))
        }
    };
    let endpoints = if n.endpoints.is_empty() {
        missing()
    } else {
        let more = if n.endpoints_more > 0 {
            i18n.tf("anet-more", &[("count", n.endpoints_more.into())])
        } else {
            String::new()
        };
        (
            Tone::Plain,
            n.endpoints.iter().cloned().chain(Some(more).filter(|s| !s.is_empty())).collect::<Vec<_>>().join(", "),
        )
    };
    [
        (if n.fastest { "anet-fastest" } else { "anet-relay" }, relay),
        ("anet-udp", known(n.udp, "anet-yes", "anet-no")),
        ("anet-ipv6", known(n.ipv6, "anet-yes", "anet-no")),
        ("anet-upnp", known(n.upnp, "anet-yes", "anet-no")),
        ("anet-pmp", known(n.pmp, "anet-yes", "anet-no")),
        ("anet-pcp", known(n.pcp, "anet-yes", "anet-no")),
        ("anet-nat", known(n.varies, "anet-nat-varies", "anet-nat-same")),
        ("anet-incoming", known(n.blocks, "anet-blocked", "anet-not-blocked")),
        ("anet-endpoints", endpoints),
    ]
    .map(|(id, (tone, text))| (id, tone, text))
    .into()
}

impl Section {
    /// After a change. What is open is read again.
    pub fn refresh(&mut self) {
        *self = Section { is_open: self.is_open, ..Section::default() };
    }

    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, at: &At, device: &str, now: i64) {
        if !web::has(at.profile) {
            return; // Headscale does not have it
        }
        let t = Tokens::new(cx.theme);
        self.answer.update(); // the list of devices notices errors about the profile
        if !self.is_open {
            let words = Words::new(cx, "anet-title", &["anet-info"]).blocked(rows::offline(cx));
            if rows::group(ui, cx, "", false, |group| group.link(words.row()).clicked()) {
                self.is_open = true;
                ui.ctx().request_repaint();
            }
            return;
        }
        if self.answer.is_new() {
            let call = Call::AdminDeviceNetwork { profile: at.profile.id.clone(), id: device.to_owned() };
            self.answer.ask(ui, cx, call);
        }
        parts::title(ui, &t, &cx.t("anet-title"));
        if self.answer.is_busy() {
            parts::waiting(ui, &cx.t("admin-loading"));
        }
        self.answer.show_error(ui, &t, cx);
        let Some(network) = &self.answer.data else {
            if self.answer.has_failed() && ui.add(parts::button(&t, &cx.t("admin-refresh"), false)).clicked() {
                self.refresh();
                ui.ctx().request_repaint();
            }
            return;
        };
        let read = text::ago(cx.i18n, network.at, now);
        parts::hint(ui, &t, &cx.i18n.tf("anet-read", &[("ago", read.into())]));
        if network.unread {
            parts::status(ui, &t, Tone::Warn, &cx.t("anet-unread"));
        }
        if !network.reported {
            parts::status(ui, &t, Tone::Unknown, &cx.t("anet-nothing"));
        }
        let all = facts(cx.i18n, network);
        let shown = all.iter().filter(|(id, ..)| network.reported || *id == "anet-incoming");
        rows::group(ui, cx, "", false, |group| {
            for (id, tone, line) in shown {
                group.fact(Row::new(&cx.t(id)).state(*tone, line));
            }
        });
    }
}

#[cfg(test)]
mod tests {
    use serde_json::{Value, json, to_value};
    use tailsocks_backend::Error;
    use tailsocks_backend::protocol::admin::{HEADSCALE, Listed, Profile, TOKEN};

    use super::super::super::nodes::testing::{Window, account};
    use super::*;

    const NOW: i64 = 1_800_000_000;

    fn draw(section: &mut Section, kind: &str, window: &mut Window, clicks: &[&str]) {
        let profile = Profile { id: "p1".into(), kind: kind.into(), ..Profile::default() };
        let about = Listed::default();
        let at = At { profile: &profile, about: &about };
        let mut frame = |ui: &mut Ui, cx: &mut Cx| section.ui(ui, cx, &at, "nA", NOW);
        window.settle(&mut frame);
        for click in clicks {
            window.click(click, &mut frame);
        }
    }

    fn window(answers: Vec<Result<Value, Error>>) -> Window {
        let mut window = Window::new(vec![account(0)]);
        window.size = eframe::egui::vec2(670.0, 1200.0);
        *window.fake.answers.lock().unwrap() = answers;
        window
    }

    #[test]
    fn what_was_not_reported_is_never_no() {
        let i18n = I18n::new(Some("en"));
        let nothing = Network { reported: true, ..Network::default() };
        for (id, tone, text) in facts(&i18n, &nothing) {
            assert_eq!((tone, text.as_str()), (Tone::Unknown, "Not reported"), "{id}");
        }
        let no = Some(false);
        let all_no = Network { udp: no, ipv6: no, upnp: no, pmp: no, pcp: no, varies: no, blocks: no, ..nothing };
        let count = |text: &str| facts(&i18n, &all_no).iter().filter(|(.., line)| line == text).count();
        assert_eq!((count("No"), count("Not reported")), (5, 2), "the relay and the endpoints are missing");
        let relay = |fastest, milliseconds| {
            let n = Network { relay: "fra".into(), fastest, milliseconds, ..Network::default() };
            let (id, _, text) = facts(&i18n, &n).remove(0);
            (id, text)
        };
        assert_eq!(relay(false, Some(20)), ("anet-relay", "fra, 20 ms".into()));
        assert_eq!(relay(true, None), ("anet-fastest", "fra".into()), "it is not the home region");
    }

    #[test]
    fn it_is_only_read_after_a_click_and_for_tailscale() {
        let answer = json!({"at": NOW - 60, "reported": true, "udp": true});
        let mut tailscale = window(vec![Ok(answer)]);
        let mut section = Section::default();
        draw(&mut section, TOKEN, &mut tailscale, &[]);
        assert!(tailscale.fake.calls.lock().unwrap().is_empty());
        draw(&mut section, TOKEN, &mut tailscale, &["Its network"]);
        let calls: Vec<_> = tailscale.fake.calls.lock().unwrap().iter().map(|c| to_value(c).unwrap()).collect();
        assert_eq!(calls, [json!({"method": "admin.device_network", "params": {"profile": "p1", "id": "nA"}})]);
        assert!(tailscale.shows("Yes") && tailscale.shows("Not reported"), "{:?}", tailscale.texts());

        let mut headscale = window(vec![]);
        draw(&mut Section { is_open: true, ..Section::default() }, HEADSCALE, &mut headscale, &[]);
        assert!(headscale.texts().is_empty() && headscale.fake.calls.lock().unwrap().is_empty());
    }

    #[test]
    fn no_report_and_an_error_are_not_mixed_up() {
        let open = || Section { is_open: true, ..Section::default() };
        let mut empty = window(vec![Ok(json!({"at": NOW, "blocks": true}))]);
        draw(&mut open(), TOKEN, &mut empty, &[]);
        assert!(empty.shows("sent nothing about its network") && empty.shows("blocks them"), "{:?}", empty.texts());
        assert!(!empty.shows("UDP"));

        let failed = Error { reason_code: String::new(), code: "admin_server".into(), message: "status 500".into() };
        let mut broken = window(vec![Err(failed), Ok(json!({"at": NOW, "reported": true}))]);
        let mut section = open();
        draw(&mut section, TOKEN, &mut broken, &[]);
        assert!(broken.shows("status 500") && !broken.shows("Not reported"), "{:?}", broken.texts());
        assert_eq!(broken.fake.calls.lock().unwrap().len(), 1, "nothing is asked again by itself");
        draw(&mut section, TOKEN, &mut broken, &["Refresh"]);
        assert!(broken.shows("Not reported") && !broken.shows("status 500"));
    }

    #[test]
    fn everything_fits() {
        let long = "very-long-region-".repeat(6);
        let endpoints = vec!["[2001:db8:1111:2222:3333:4444:5555:6666]:41641"; 20];
        let answer = json!({"at": NOW, "reported": true, "unread": true, "relay": long, "milliseconds": 60000,
            "fastest": true, "varies": true, "blocks": false, "endpoints": endpoints, "endpoints_more": 7});
        for (at, mut window) in Window::all(&[account(0)]) {
            *window.fake.answers.lock().unwrap() = vec![Ok(answer.clone())];
            let profile = Profile { id: "p1".into(), kind: TOKEN.into(), ..Profile::default() };
            let (about, mut section) = (Listed::default(), Section { is_open: true, ..Section::default() });
            window.walk(&at, &mut |ui, cx| {
                section.ui(ui, cx, &At { profile: &profile, about: &about }, "nA", NOW);
            });
        }
    }
}
