//! "Check routing": where this computer really sends traffic and DNS. The
//! layer runs the system's read-only tools when this opens and after a click.
//! This only shows the facts and the verdicts that the layer made of them.
//! What is not known stays "not known"; it is never shown as fine.

use eframe::egui::Ui;
use tailsocks_backend::protocol::{RouteCheck, RouteHop, RouteProxy, RouteSource, RouteVerdict};
use tailsocks_backend::{Call, Link};

use super::diagnostics::Answer;
use super::ping::short;
use crate::design::parts::{self, Row};
use crate::design::{Tokens, Tone};
use crate::i18n::I18n;
use crate::ui::Cx;

/// More rows of a kind are only counted.
const MOST: usize = 24;

#[derive(Default)]
pub struct Section {
    answer: Answer<RouteCheck>,
    /// The last frame with this page. After a gap it has just opened again.
    drawn: Option<u64>,
}

/// The message of a verdict, or `None` for a code that this app does not know.
fn verdict_message(code: &str) -> Option<&'static str> {
    Some(match code {
        "all_tun" => "routes-v-all-tun",
        "part_tun" => "routes-v-part-tun",
        "tailnet_only" => "routes-v-tailnet-only",
        "proxy_only" => "routes-v-proxy-only",
        "other_vpn" => "routes-v-other-vpn",
        "no_route" => "routes-v-no-route",
        "routes_unknown" => "routes-v-routes-unknown",
        "dns_leak" => "routes-v-dns-leak",
        "dns_tailnet" => "routes-v-dns-tailnet",
        "dns_system" => "routes-v-dns-system",
        "dns_unknown" => "routes-v-dns-unknown",
        _ => return None,
    })
}

/// Only what is known to be good looks good: all the rest is a fact, a
/// warning, or not known.
fn verdict_tone(code: &str) -> Tone {
    match code {
        "all_tun" | "dns_tailnet" => Tone::Good,
        "tailnet_only" | "proxy_only" | "dns_system" => Tone::Plain,
        "no_route" => Tone::Idle,
        "part_tun" | "other_vpn" => Tone::Warn,
        "dns_leak" => Tone::Bad,
        _ => Tone::Unknown,
    }
}

fn verdict(i18n: &I18n, v: &RouteVerdict) -> (Tone, String) {
    let Some(message) = verdict_message(&v.code) else {
        return (Tone::Unknown, i18n.tf("routes-v-new", &[("code", short(&v.code).into())]));
    };
    (verdict_tone(&v.code), i18n.tf(message, &[("subject", short(&v.subject).into())]))
}

fn family(i18n: &I18n, dest: &str) -> String {
    i18n.t(if dest.contains(':') { "net-ipv6" } else { "net-ipv4" })
}

fn title(i18n: &I18n, hop: &RouteHop) -> String {
    let (key, args) = match hop.kind.as_str() {
        "default" => ("routes-default", vec![("family", family(i18n, &hop.dest))]),
        "public" => ("routes-public", vec![("family", family(i18n, &hop.dest))]),
        "range" => ("routes-range", vec![("range", short(&hop.dest))]),
        "peer" => ("routes-peer", vec![("address", short(&hop.dest))]),
        "magicdns" => ("routes-magicdns", vec![]),
        "resolver" => ("routes-resolver", vec![("address", short(&hop.dest))]),
        _ => return short(&hop.dest),
    };
    let args: Vec<_> = args.into_iter().map(|(k, v)| (k, v.into())).collect();
    i18n.tf(key, &args)
}

fn way(i18n: &I18n, hop: &RouteHop) -> (Tone, String) {
    match hop.state.as_str() {
        "none" => return (Tone::Idle, i18n.t("routes-none")),
        "ok" => {}
        _ if hop.problem.is_empty() => return (Tone::Unknown, i18n.t("net-unknown")),
        _ => return (Tone::Unknown, i18n.tf("sysnet-unknown", &[("reason", short(&hop.problem).into())])),
    }
    let mut line = short(&hop.interface);
    if !hop.gateway.is_empty() {
        line += &format!(" {}", i18n.tf("routes-via", &[("gateway", short(&hop.gateway).into())]));
    }
    let marks: Vec<_> =
        [(hop.tailscale, "routes-mark-tailscale"), (hop.vpn, "routes-mark-vpn"), (hop.scoped, "routes-mark-scoped")]
            .into_iter()
            .filter(|(on, _)| *on)
            .map(|(_, key)| i18n.t(key))
            .collect();
    if !marks.is_empty() {
        line += &format!(" ({})", marks.join(", "));
    }
    let tone = match (hop.tailscale, hop.vpn) {
        (true, _) => Tone::Info,
        (_, true) => Tone::Warn,
        _ => Tone::Plain,
    };
    (tone, line)
}

fn proxy_line(p: &RouteProxy) -> String {
    format!("{}: {}", short(&p.kind), short(&p.value))
}

fn magic(i18n: &I18n, state: &str) -> (Tone, String) {
    match state {
        "default" => (Tone::Info, i18n.t("routes-magic-default")),
        "split" => (Tone::Info, i18n.t("routes-magic-split")),
        "no" => (Tone::Plain, i18n.t("routes-magic-no")),
        _ => (Tone::Unknown, i18n.t("net-unknown")),
    }
}

/// How many sources did not give what they should, and a line for each.
fn sources(all: &[RouteSource]) -> (usize, String) {
    let bad = |s: &&RouteSource| s.state != "ok";
    let lines: Vec<_> =
        all.iter()
            .filter(bad)
            .map(|s| {
                if s.problem.is_empty() { short(&s.name) } else { format!("{}: {}", short(&s.name), short(&s.problem)) }
            })
            .collect();
    (lines.len(), lines.join("\n"))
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
            self.answer.ask(ui, cx, Call::RouteCheck {});
            self.answer.poll(); // a backend in a test answers at once
        }
        let (tone, line, more) = self.answer.line(cx).unwrap_or_default();
        let info = [i18n.t("routes-hint"), more].join("\n");
        let (mut again, mut copy) = (false, false);
        let text = self.answer.value.as_ref().map(|c| c.text.clone()).unwrap_or_default();
        ui.push_id("again", |ui| {
            parts::setting_group(ui, t, i18n, "", |group| {
                let title = i18n.t("routes-title");
                let row = Row::new(&title).state(tone, &line).info(info.trim_end());
                again = group.button_if(self.answer.can_ask(cx), row, &i18n.t("diag-checks-again")).clicked();
                if !text.is_empty() {
                    let (title, info) = (i18n.t("routes-copy"), i18n.t("routes-copy-hint"));
                    let row = Row::new(&title).info(&info);
                    copy = group.button(row, &i18n.t("routes-copy-button")).clicked();
                }
            });
        });
        if copy {
            ui.ctx().copy_text(text);
        }
        if again {
            self.answer.ask(ui, cx, Call::RouteCheck {});
            return ui.ctx().request_repaint();
        }
        let Some(check) = self.answer.value.as_ref() else { return };
        parts::setting_group(ui, t, i18n, &i18n.t("routes-verdicts"), |group| {
            for v in &check.verdicts {
                let (tone, line) = verdict(i18n, v);
                let info = if v.reason.is_empty() { i18n.t("routes-verdict-hint") } else { short_text(&v.reason) };
                group.fact(Row::new(&line).state(tone, "").info(&info));
            }
            if check.verdicts.is_empty() {
                group.fact(Row::new(&i18n.t("net-unknown")).state(Tone::Unknown, ""));
            }
        });
        let info = i18n.t("routes-ways-hint");
        parts::setting_group(ui, t, i18n, &i18n.t("routes-ways"), |group| {
            for hop in check.routes.iter().take(MOST) {
                let (tone, line) = way(i18n, hop);
                group.fact(Row::new(&title(i18n, hop)).state(tone, &line).info(&info));
            }
        });
        self.dns_groups(ui, t, cx, check);
        if !check.proxy.is_empty() || !check.rules.is_empty() {
            parts::setting_group(ui, t, i18n, &i18n.t("routes-proxy"), |group| {
                for p in check.proxy.iter().take(MOST) {
                    group.fact(
                        Row::new(&short(&p.source))
                            .state(Tone::Info, &proxy_line(p))
                            .info(&i18n.t("routes-proxy-hint")),
                    );
                }
                for rule in check.rules.iter().take(MOST) {
                    group.fact(
                        Row::new(&i18n.t("routes-rule"))
                            .state(Tone::Plain, &short(rule))
                            .info(&i18n.t("routes-rule-hint")),
                    );
                }
            });
        } else {
            parts::setting_group(ui, t, i18n, &i18n.t("routes-proxy"), |group| {
                group.fact(
                    Row::new(&i18n.t("routes-proxy-none")).state(Tone::Idle, "").info(&i18n.t("routes-proxy-hint")),
                );
            });
        }
        let (bad, details) = sources(&check.sources);
        parts::setting_group(ui, t, i18n, &i18n.t("routes-read"), |group| {
            let (tone, line) = if bad == 0 {
                (Tone::Plain, i18n.tf("routes-read-ok", &[("count", check.sources.len().into())]))
            } else {
                (Tone::Unknown, i18n.tf("routes-read-bad", &[("count", bad.into())]))
            };
            let info = [i18n.t("routes-read-hint"), details].join("\n");
            group.fact(Row::new(&i18n.t("routes-read-title")).state(tone, &line).info(info.trim_end()));
        });
    }

    fn dns_groups(&self, ui: &mut Ui, t: &Tokens, cx: &Cx, check: &RouteCheck) {
        let i18n = cx.i18n;
        let dns = &check.dns;
        let info = i18n.t("routes-dns-hint");
        parts::setting_group(ui, t, i18n, &i18n.t("routes-dns"), |group| {
            if !dns.problem.is_empty() || dns.resolvers.is_empty() {
                let (tone, line) = if dns.problem.is_empty() {
                    (Tone::Idle, i18n.t("sysnet-no-servers"))
                } else {
                    (Tone::Unknown, short(&dns.problem))
                };
                group.fact(Row::new(&i18n.t("routes-dns-all")).state(tone, &line).info(&info));
            }
            for (n, r) in dns.resolvers.iter().take(MOST).enumerate() {
                let at = if r.interface.is_empty() { String::new() } else { format!(" ({})", short(&r.interface)) };
                let title = i18n.tf("routes-resolver-n", &[("n", (n + 1).into())]);
                group.fact(Row::new(&title).state(Tone::Plain, &format!("{}{at}", short(&r.address))).info(&info));
            }
            let (tone, line) = magic(i18n, &dns.magicdns);
            group.fact(Row::new(&i18n.t("routes-magic")).state(tone, &line).info(&i18n.t("routes-magic-hint")));
            if !dns.search.is_empty() {
                let line = dns.search.iter().take(8).map(|s| short(s)).collect::<Vec<_>>().join(", ");
                group.fact(Row::new(&i18n.t("routes-search")).state(Tone::Plain, &line).info(&info));
            }
        });
        if dns.rules.is_empty() {
            return;
        }
        parts::setting_group(ui, t, i18n, &i18n.t("routes-rules"), |group| {
            for rule in dns.rules.iter().take(MOST) {
                let servers = if rule.servers.is_empty() {
                    i18n.t("sysnet-no-servers")
                } else {
                    rule.servers.iter().take(4).map(|s| short(s)).collect::<Vec<_>>().join(", ")
                };
                let at =
                    if rule.interface.is_empty() { String::new() } else { format!(" ({})", short(&rule.interface)) };
                group.fact(
                    Row::new(&short(&rule.domain))
                        .state(Tone::Plain, &format!("{servers}{at}"))
                        .info(&i18n.t("routes-rules-hint")),
                );
            }
        });
        if dns.rules.len() > MOST {
            parts::hint(ui, t, &i18n.tf("net-more", &[("count", (dns.rules.len() - MOST).into())]));
        }
    }
}

/// A reason is the layer's own English text and may be long.
fn short_text(reason: &str) -> String {
    reason.chars().take(600).collect()
}

#[cfg(test)]
mod tests {
    use serde_json::{Value, json};
    use tailsocks_backend::Error;

    use super::super::nodes::testing::{Window, account};
    use super::*;

    pub fn answer() -> Value {
        json!({
            "os": "darwin",
            "routes": [
                {"kind": "default", "dest": "0.0.0.0/0", "state": "ok", "interface": "en0", "gateway": "192.168.1.1"},
                {"kind": "default", "dest": "0.0.0.0/0", "state": "ok", "interface": "utun4", "tailscale": true, "scoped": true},
                {"kind": "public", "dest": "1.1.1.1", "state": "ok", "interface": "tun0", "vpn": true},
                {"kind": "public", "dest": "2606:4700:4700::1111", "state": "none"},
                {"kind": "range", "dest": "100.64.0.0/10", "probe": "100.127.255.254", "state": "ok", "interface": "utun4", "tailscale": true},
                {"kind": "peer", "dest": "100.64.0.7", "state": "unknown", "problem": "the route reason"},
                {"kind": "new", "dest": "something", "state": "new"},
            ],
            "tailscale": ["utun4"],
            "dns": {
                "resolvers": [{"address": "192.0.2.53", "interface": "en0"}],
                "rules": [{"domain": "corp.example", "servers": ["10.1.0.2"], "interface": "utun4"}],
                "search": ["home.example"], "magicdns": "split",
            },
            "proxy": [{"source": "system", "kind": "http", "value": "proxy.example:8080"}],
            "verdicts": [
                {"code": "other_vpn", "subject": "tun0", "reason": "the reason of the verdict"},
                {"code": "dns_leak", "subject": "192.0.2.53"},
                {"code": "a_new_one"},
            ],
            "sources": [{"name": "scutil --dns", "state": "failed", "problem": "the source reason"}, {"name": "netstat", "state": "ok"}],
            "text": "Check routing (darwin)\n",
            "new": 1,
        })
    }

    fn draw(section: &mut Section) -> impl FnMut(&mut Ui, &mut Cx) {
        move |ui, cx| section.ui(ui, &Tokens::new(cx.theme), cx)
    }

    fn calls(window: &Window) -> usize {
        window.fake.calls.lock().unwrap().len()
    }

    #[test]
    fn it_reads_when_it_opens_and_after_a_click_and_not_all_the_time() {
        let mut section = Section::default();
        let mut window = Window::new(vec![]);
        window.size.y = 2400.0;
        window.fake.answers.lock().unwrap().push(Ok(answer()));
        window.settle(&mut draw(&mut section));
        for text in [
            "Another VPN owns the default route (tun0)",
            "DNS can leak to 192.0.2.53",
            "Not known: a_new_one",
            "en0 via 192.168.1.1",
            "utun4 (Tailscale, only for apps that choose an interface)",
            "tun0 (looks like another VPN)",
            "No route",
            "Not known: the route reason",
            "corp.example",
            "proxy.example:8080",
            "1 of the sources could not be read",
        ] {
            assert!(window.shows(text), "{text}: {:?}", window.texts());
        }
        window.time += 300.0;
        window.settle(&mut draw(&mut section));
        assert_eq!(calls(&window), 1);

        let failed = Error { reason_code: String::new(), code: "failed".into(), message: "another reason".into() };
        window.fake.answers.lock().unwrap().push(Err(failed));
        window.click("Check again", &mut draw(&mut section));
        assert!(calls(&window) == 2 && window.shows("another reason"), "{:?}", window.texts());
        assert!(!window.shows("tun0"), "an old answer must not look like the new one");

        window.settle(&mut |_, _| {}); // another page
        window.fake.answers.lock().unwrap().push(Ok(answer()));
        window.settle(&mut draw(&mut section));
        assert!(calls(&window) == 3 && window.shows("tun0"));
        window.fake.view.lock().unwrap().link = Link::Connecting;
        window.settle(&mut draw(&mut section));
        assert!(calls(&window) == 3 && !window.shows("tun0") && window.shows("No connection"));
    }

    #[test]
    fn only_what_is_known_to_be_good_looks_good() {
        for (code, tone) in [
            ("all_tun", Tone::Good),
            ("dns_tailnet", Tone::Good),
            ("dns_leak", Tone::Bad),
            ("other_vpn", Tone::Warn),
            ("part_tun", Tone::Warn),
            ("routes_unknown", Tone::Unknown),
            ("dns_unknown", Tone::Unknown),
            ("new", Tone::Unknown),
            ("", Tone::Unknown),
        ] {
            assert_eq!(verdict_tone(code), tone, "{code}");
        }
        let i18n = I18n::new(Some("en"));
        let hop = |state: &str| RouteHop { state: state.into(), ..RouteHop::default() };
        for (state, tone) in
            [("none", Tone::Idle), ("unknown", Tone::Unknown), ("new", Tone::Unknown), ("", Tone::Unknown)]
        {
            assert_eq!(way(&i18n, &hop(state)).0, tone, "{state}");
        }
        assert_eq!(magic(&i18n, "new").0, Tone::Unknown);
        assert_eq!(magic(&i18n, "no").0, Tone::Plain);
    }

    #[test]
    fn every_language_has_every_code() {
        let codes = [
            "all_tun",
            "part_tun",
            "tailnet_only",
            "proxy_only",
            "other_vpn",
            "no_route",
            "routes_unknown",
            "dns_leak",
            "dns_tailnet",
            "dns_system",
            "dns_unknown",
        ];
        for lang in ["en", "ru", "ja", "ko", "zh-CN", "zh-TW"] {
            let i18n = I18n::new(Some(lang));
            for code in codes {
                assert!(i18n.has(verdict_message(code).unwrap()), "{lang}: {code}");
            }
        }
    }

    #[test]
    fn the_copy_button_copies_the_text_of_the_layer() {
        let mut section = Section::default();
        let mut window = Window::new(vec![]);
        window.size.y = 2400.0;
        window.fake.answers.lock().unwrap().push(Ok(answer()));
        window.settle(&mut draw(&mut section));
        assert!(window.shows("Copy as text"), "{:?}", window.texts());
        window.click("Copy", &mut draw(&mut section));
        assert_eq!(calls(&window), 1, "copying asks nothing");
    }

    #[test]
    fn it_fits_into_every_window() {
        for (at, mut window) in Window::all(&[account(0)]) {
            let mut value = answer();
            value["routes"][0]["interface"] = json!("a long name of an adapter ".repeat(6));
            value["dns"]["rules"] = json!(vec![
                json!({"domain": "long.example.".repeat(8), "servers": vec!["2001:db8:1234:5678:9abc:def0:1234:5678"; 9]});
                40
            ]);
            let mut section = Section::default();
            section.answer.value = Some(serde_json::from_value(value).unwrap());
            let seen = window.walk(&at, &mut draw(&mut section));
            for id in ["routes-title", "routes-verdicts", "routes-dns"] {
                let text = window.i18n.t(id);
                assert!(seen.contains(&text), "{at}: no {text:?} in {seen:?}");
            }
        }
    }
}
