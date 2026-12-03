//! The DNS of an account's network, what its proxies do with names, and a
//! lookup with tailscaled's resolver. The layer says when the user must be
//! asked first, and then it has looked nothing up.

use eframe::egui::{Key, Label, TextEdit, Ui};
use tailsocks_backend::protocol::{Dns, DnsAnswer, DnsRecord, DnsServer};
use tailsocks_backend::{Account, Call};

use super::diagnostics::Answer;
use super::ping::{ago, millis, short};
use super::{nodes, page};
use crate::design::parts::{self, Group, Row};
use crate::design::{Icon, Tokens, Tone};
use crate::i18n::I18n;
use crate::ui::{Cx, Page};

/// More routes are only counted.
const MOST: usize = 50;
const FIELD: f32 = 220.0;
/// The layer knows some more.
const KINDS: [&str; 6] = ["A", "AAAA", "CNAME", "MX", "NS", "TXT"];

#[derive(Default)]
pub struct Section {
    /// The account, its tailscaled, and what changes what the layer says.
    key: (String, u32, String, bool, bool),
    /// The last frame with this page. A gap means that it has just opened.
    drawn: Option<u64>,
    info: Answer<Dns>,
    name: String,
    kind: usize,
    lookup: Answer<DnsAnswer>,
    /// What was looked up: its name and type.
    asked: (String, String),
    /// The reasons that the user has accepted while this page is open, and
    /// those of the open question.
    accepted: Vec<String>,
    question: Vec<String>,
    /// The settings were asked for.
    pub settings: bool,
}

fn servers(i18n: &I18n, all: &[DnsServer]) -> Vec<String> {
    let server = |server: &DnsServer| match server.with_exit_node {
        true => i18n.tf("net-dns-with-exit", &[("addr", server.addr.as_str().into())]),
        false => server.addr.clone(),
    };
    all.iter().map(server).collect()
}

/// A row for a list, with all of it behind the "i".
fn list(group: &mut Group, title: &str, all: &[String], none: &str, info: &str) {
    let line = if all.is_empty() { none.to_owned() } else { all.join(", ") };
    let info = if all.len() > 1 { format!("{info}\n{}", all.join("\n")) } else { info.to_owned() };
    group.fact(Row::new(title).line(&line).info(info.trim()));
}

/// Why the user is asked, as a message or in the layer's own word.
fn reason(i18n: &I18n, why: &str) -> String {
    let id = format!("net-dns-leaves-{why}");
    if i18n.has(&id) { i18n.t(&id) } else { i18n.tf("net-dns-leaves-other", &[("reason", why.into())]) }
}

/// What the proxies do with a name that is not the tailnet's.
fn proxies(i18n: &I18n, dns: &Dns) -> (Tone, String) {
    match dns.proxies.as_str() {
        "tailscaled" => {
            (Tone::Plain, i18n.tf("net-dns-proxies-tailscaled", &[("servers", dns.backup.join(", ").into())]))
        }
        "doh" => (Tone::Plain, i18n.tf("net-dns-proxies-doh", &[("server", dns.doh.as_str().into())])),
        "system" => (Tone::Plain, i18n.t("net-dns-proxies-system")),
        "exit" => (Tone::Plain, i18n.tf("net-dns-proxies-exit", &[("servers", dns.backup.join(", ").into())])),
        "exit_or_system" => (Tone::Warn, i18n.t("net-dns-proxies-either")),
        _ => (Tone::Unknown, i18n.t("net-not-understood")),
    }
}

fn result(i18n: &I18n, answer: &DnsAnswer) -> (Tone, String) {
    let tone = match answer.code.as_str() {
        "NOERROR" if !answer.records.is_empty() => Tone::Good,
        "NOERROR" | "NXDOMAIN" => Tone::Info,
        _ => Tone::Bad,
    };
    let text = match answer.code.as_str() {
        "NOERROR" if answer.records.is_empty() => i18n.t("net-dns-empty"),
        "NOERROR" => i18n.tf("net-dns-found", &[("count", answer.records.len().into())]),
        "NXDOMAIN" => i18n.t("net-dns-no-name"),
        code => i18n.tf("net-dns-error", &[("code", code.into())]),
    };
    (tone, nodes::join(&[text, millis(i18n, answer.latency_ms), ago(i18n, answer.at)]))
}

/// The title of a record, which no other one has.
fn record_title(all: &[DnsRecord], n: usize) -> String {
    let kind = &all[n].kind;
    let same = |record: &&DnsRecord| record.kind == *kind;
    match all.iter().filter(same).count() {
        1 => kind.clone(),
        _ => format!("{kind} {}", all[..=n].iter().filter(same).count()),
    }
}

impl Section {
    pub fn ui(&mut self, ui: &mut Ui, t: &Tokens, cx: &mut Cx, account: &Account) {
        self.update(ui, cx, account);
        // What the network has at the left, a lookup at the right: neither
        // needs the other.
        let mut both = (&mut *self, &mut *cx);
        let network = |(me, cx): &mut (&mut Section, &mut Cx), ui: &mut Ui| me.network(ui, t, cx);
        let lookup = |(me, cx): &mut (&mut Section, &mut Cx), ui: &mut Ui| {
            me.form(ui, t, cx, account);
            me.ask(ui, t, cx, account);
        };
        page::two(ui, &mut both, network, lookup);
    }

    fn update(&mut self, ui: &Ui, cx: &Cx, account: &Account) {
        let off = account.prefs.as_ref().is_some_and(|prefs| prefs.tailnet_dns_off);
        let (id, exit) = (account.id.clone(), account.exit_node.clone());
        let key = (id, account.pid, exit, off, account.options.kill_switch);
        if self.key != key {
            // What the user has typed stays.
            let name = std::mem::take(&mut self.name);
            *self = Section { key, name, kind: self.kind, drawn: self.drawn, ..Section::default() };
        }
        let frame = ui.ctx().cumulative_frame_nr();
        if self.drawn.is_none_or(|last| frame > last + 1) {
            (self.info, self.lookup) = Default::default();
            self.accepted.clear();
            self.question.clear();
        }
        self.drawn = Some(frame);
        self.info.poll();
        self.lookup.poll();
        if nodes::is_current(cx, account) && !self.info.asked() {
            self.info.ask(ui, cx, Call::Dns { id: account.id.clone() });
        }
        if let Some(answer) = self.lookup.value.take_if(|answer| !answer.ask.is_empty()) {
            self.question = answer.ask;
        }
    }

    /// What tailscaled has, and what the proxies do.
    fn network(&mut self, ui: &mut Ui, t: &Tokens, cx: &mut Cx) {
        let i18n = cx.i18n;
        let mut open = false;
        parts::setting_group(ui, t, i18n, &i18n.t("net-dns-network"), |group| {
            if let Some((tone, line, more)) = self.info.line(cx) {
                group.fact(Row::new(&i18n.t("net-dns-state")).state(tone, &line).info(&more));
            } else if let Some(dns) = &self.info.value {
                network_rows(group, i18n, dns);
            }
            let title = i18n.t("net-dns-settings");
            open = group.link(Row::new(&title).icon(Icon::Settings)).clicked();
        });
        if let Some(dns) = &self.info.value {
            self.routes(ui, t, i18n, dns);
            if dns.cut {
                parts::hint(ui, t, &i18n.t("net-cut"));
            }
            parts::setting_group(ui, t, i18n, &i18n.t("net-dns-proxies"), |group| {
                let (tone, line) = proxies(i18n, dns);
                let (title, info) = (i18n.t("net-dns-proxies-row"), i18n.t("net-dns-proxies-hint"));
                group.fact(Row::new(&title).state(tone, &line).info(&info));
            });
        }
        if open {
            self.settings = true;
            *cx.page = Page::Settings;
        }
    }

    fn routes(&self, ui: &mut Ui, t: &Tokens, i18n: &I18n, dns: &Dns) {
        if dns.routes.is_empty() {
            return;
        }
        let (none, info) = (i18n.t("net-dns-route-none"), i18n.t("net-dns-routes-hint"));
        parts::setting_group(ui, t, i18n, &i18n.t("net-dns-routes"), |group| {
            for route in dns.routes.iter().take(MOST) {
                let info = format!("{}\n{info}", route.domain);
                list(group, &short(&route.domain), &servers(i18n, &route.servers), &none, &info);
            }
        });
        if dns.routes.len() > MOST {
            parts::hint(ui, t, &i18n.tf("net-more", &[("count", (dns.routes.len() - MOST).into())]));
        }
    }

    fn look_up(&mut self, ui: &Ui, cx: &Cx, account: &Account) {
        let ((name, kind), accept) = (self.asked.clone(), self.accepted.clone());
        self.lookup.ask(ui, cx, Call::DnsQuery { id: account.id.clone(), name, kind, accept });
        ui.ctx().request_repaint();
    }

    /// The field, and the last answer.
    fn form(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, account: &Account) {
        let i18n = cx.i18n;
        let (mut entered, mut clicked) = (false, false);
        let can = nodes::is_current(cx, account) && self.lookup.can_ask(cx) && !self.name.trim().is_empty();
        parts::setting_group(ui, t, i18n, &i18n.t("net-dns-lookup"), |group| {
            let title = i18n.t("net-dns-name");
            let field = TextEdit::singleline(&mut self.name).char_limit(253).desired_width(FIELD);
            group.custom(Row::new(&title), FIELD, |ui| {
                let response = ui.add(field).accessible_name(&title);
                entered = response.lost_focus() && ui.input(|i| i.key_pressed(Key::Enter));
            });
            let kinds: Vec<_> = KINDS.iter().enumerate().map(|(n, kind)| (n, (*kind).to_owned())).collect();
            if let Some(kind) = group.choice(Row::new(&i18n.t("net-dns-kind")), &self.kind, &kinds) {
                self.kind = kind;
            }
            let answer = || match &self.lookup.value {
                Some(answer) => {
                    let (tone, line) = result(i18n, answer);
                    (tone, nodes::join(&[line, format!("{} {}", self.asked.0, self.asked.1)]))
                }
                None => Default::default(),
            };
            let line = self.lookup.line(cx).map(|(tone, line, _)| (tone, line));
            let (tone, line) = line.unwrap_or_else(answer);
            let title = i18n.t("net-dns-result");
            let info = [i18n.t("net-dns-lookup-hint"), i18n.t("net-tun")].join("\n");
            let row = Row::new(&title).state(tone, &line).info(&info);
            clicked = group.button_if(can, row, &i18n.t("net-dns-look-up")).clicked();
        });
        if let Some(answer) = &self.lookup.value {
            ui.ctx().request_repaint_after_secs(60.0); // it says how old it is
            parts::setting_group(ui, t, i18n, &i18n.t("net-dns-answer"), |group| {
                for (n, record) in answer.records.iter().enumerate() {
                    let ttl = i18n.tf("net-dns-ttl", &[("seconds", i64::from(record.ttl).into())]);
                    let (title, info) = (record_title(&answer.records, n), format!("{}\n{ttl}", record.name));
                    group.fact(Row::new(&title).line(&record.value).info(&info));
                }
                let (title, all) = (i18n.t("net-dns-asked"), servers(i18n, &answer.servers));
                list(group, &title, &all, &i18n.t("net-dns-none"), &i18n.t("net-dns-asked-hint"));
            });
            if answer.cut {
                parts::hint(ui, t, &i18n.t("net-cut"));
            }
        }
        if can && (clicked || entered) {
            self.asked = (self.name.trim().to_owned(), KINDS[self.kind].to_owned());
            self.look_up(ui, cx, account);
        }
    }

    /// Nothing is looked up before the user has accepted all reasons.
    fn ask(&mut self, ui: &Ui, t: &Tokens, cx: &Cx, account: &Account) {
        if self.question.is_empty() {
            return;
        }
        let i18n = cx.i18n;
        let title = i18n.t("net-dns-question");
        let (yes, cancel) = (i18n.t("net-dns-question-yes"), i18n.t("net-dns-question-no"));
        let can = nodes::is_current(cx, account);
        let id = format!("dns lookup {}", account.id);
        let question = page::Question { id: &id, title: &title, yes: &yes, cancel: &cancel, can };
        let answer = question.ask(ui.ctx(), t, |ui| {
            let name = self.asked.0.as_str();
            ui.add(Label::new(i18n.tf("net-dns-question-text", &[("name", name.into())])).wrap());
            for why in &self.question {
                ui.add(Label::new(format!("• {}", reason(i18n, why))).wrap());
            }
            ui.add(Label::new(i18n.t("net-dns-question-long")).wrap());
        });
        match answer {
            Some(true) => {
                self.accepted = std::mem::take(&mut self.question);
                self.look_up(ui, cx, account);
            }
            Some(false) => self.question.clear(),
            None => {}
        }
    }
}

fn network_rows(group: &mut Group, i18n: &I18n, dns: &Dns) {
    if dns.off {
        let (title, info) = (i18n.t("net-dns-off"), i18n.t("net-dns-off-hint"));
        group.fact(Row::new(&title).state(Tone::Idle, &i18n.t("net-dns-off-line")).info(&info));
    }
    let magic = match (dns.magic_dns, dns.suffix.as_str()) {
        (true, suffix) => (Tone::Good, nodes::join(&[i18n.t("net-dns-on"), suffix.to_owned()])),
        (false, _) => (Tone::Idle, i18n.t("net-dns-magic-off")),
    };
    let (title, info) = (i18n.t("net-dns-magic"), i18n.t("net-dns-magic-hint"));
    group.fact(Row::new(&title).state(magic.0, &magic.1).info(&info));
    let none = i18n.t("net-dns-none");
    let info = i18n.t("net-dns-servers-hint");
    list(group, &i18n.t("net-dns-servers"), &servers(i18n, &dns.servers), &none, &info);
    list(group, &i18n.t("net-dns-search"), &dns.search, &none, "");
    if dns.records > 0 {
        group.fact(Row::new(&i18n.t("net-dns-records")).line(&dns.records.to_string()));
    }
}

#[cfg(test)]
mod tests {
    use serde_json::{Value, json};
    use tailsocks_backend::{Error, Link};

    use super::super::nodes::testing::{Window, account};
    use super::*;

    fn info() -> Value {
        json!({
            "magic_dns": true, "suffix": "example.ts.net", "search": ["example.ts.net", "corp.example"], "records": 2,
            "servers": [{ "addr": "192.0.2.53", "with_exit_node": true }, { "addr": "https://dns.example/dns-query" }],
            "routes": [{ "domain": "corp.example", "servers": [{ "addr": "10.0.0.53" }] }, { "domain": "a.example" }],
            "proxies": "exit", "backup": ["1.1.1.1", "8.8.8.8"], "new": 1,
        })
    }

    fn answer() -> Value {
        json!({
            "code": "NOERROR", "latency_ms": 12.4, "at": super::super::device::now(),
            "records": [
                { "name": "site.example.", "type": "A", "ttl": 60, "value": "192.0.2.7" },
                { "name": "site.example.", "type": "A", "ttl": 60, "value": "192.0.2.8" },
            ],
            "servers": [{ "addr": "192.0.2.53" }],
        })
    }

    /// The whole page fits. The first answer is about the network.
    fn window(answers: Vec<Result<Value, Error>>) -> Window {
        let mut window = Window::new(vec![account(0)]);
        window.size.y = 1600.0;
        let mut all = vec![Ok(info())];
        all.extend(answers);
        *window.fake.answers.lock().unwrap() = all;
        window
    }

    fn draw(section: &mut Section) -> impl FnMut(&mut Ui, &mut Cx) {
        move |ui, cx| {
            let account = cx.account().unwrap().clone();
            section.ui(ui, &Tokens::new(cx.theme), cx, &account);
        }
    }

    /// The accepted reasons of each lookup.
    fn lookups(window: &Window) -> Vec<Vec<String>> {
        let calls = window.fake.calls.lock().unwrap();
        let lookup = |call: &Call| match call {
            Call::DnsQuery { id, name, kind, accept } => {
                assert_eq!((id.as_str(), name.as_str(), kind.as_str()), ("a1", "site.example", "A"));
                Some(accept.clone())
            }
            Call::Dns { .. } => None,
            _ => panic!("another call"),
        };
        calls.iter().filter_map(lookup).collect()
    }

    fn typed() -> Section {
        Section { name: " site.example ".into(), ..Section::default() }
    }

    #[test]
    fn shows_the_network_and_the_proxies_and_leads_to_the_settings() {
        let mut window = window(vec![]);
        let mut section = Section::default();
        let mut show = draw(&mut section);
        window.settle(&mut show);
        for text in [
            "On · example.ts.net",
            "192.0.2.53 (also with an exit node), https://dns.example/dns-query",
            "example.ts.net, corp.example",
            "10.0.0.53",
            "Only names that tailscaled knows",
            "1.1.1.1, 8.8.8.8",
        ] {
            assert!(window.shows(text), "{text}: {:?}", window.texts());
        }
        window.click("Look up", &mut show);
        assert_eq!(window.fake.calls.lock().unwrap().len(), 1, "without a name nothing is looked up");
        window.click("DNS settings", &mut show);
        assert_eq!(window.page, Page::Settings);
        drop(show);
        assert!(section.settings);
    }

    #[test]
    fn looks_nothing_up_before_all_reasons_are_accepted() {
        let ask = |why: &[&str]| Ok(json!({ "ask": why }));
        let mut window = window(vec![ask(&["no_exit_node"]), ask(&["no_exit_node"]), Ok(answer())]);
        let mut section = typed();
        let mut show = draw(&mut section);
        window.click("Look up", &mut show);
        assert_eq!(lookups(&window), [Vec::<String>::new()]);
        assert!(window.shows("No exit node is selected") && window.shows("“site.example”"), "{:?}", window.texts());
        window.click("Cancel", &mut show);
        assert!(!window.shows("No exit node is selected") && !window.shows("192.0.2.7"));
        assert_eq!(lookups(&window).len(), 1);

        window.click("Look up", &mut show);
        window.click("Look it up", &mut show);
        assert_eq!(lookups(&window), [vec![], vec![], vec!["no_exit_node"]]);
        assert!(window.shows("192.0.2.7") && window.shows("192.0.2.8") && window.shows("A 2"), "{:?}", window.texts());
        assert!(window.shows("Records: 2 · 12 ms · just now"), "{:?}", window.texts());
    }

    /// It asks once, as long as the page is open and nothing has changed.
    #[test]
    fn a_yes_is_only_for_this_page_and_this_protection() {
        let accepted_after = |change: fn(&mut Window)| {
            let mut window = window(vec![Ok(json!({ "ask": ["no_exit_node"] })), Ok(answer())]);
            let mut section = typed();
            let mut show = draw(&mut section);
            window.click("Look up", &mut show);
            window.click("Look it up", &mut show);
            assert!(window.shows("192.0.2.7"));
            change(&mut window);
            window.click("Look up", &mut show);
            lookups(&window).pop().unwrap()
        };
        assert_eq!(accepted_after(|_| {}), ["no_exit_node"]);
        let another_page: fn(&mut Window) = |window| window.frame(vec![], &mut |_, _| {});
        assert!(accepted_after(another_page).is_empty());
        assert!(accepted_after(|window| window.change(|a| a.exit_node = "n1".into())).is_empty());
        assert!(accepted_after(|window| window.change(|a| a.options.kill_switch = true)).is_empty());
        assert!(accepted_after(|window| window.change(|a| a.pid += 1)).is_empty());
    }

    /// Between the question and the answer something has changed.
    #[test]
    fn a_new_reason_is_another_question() {
        let ask = |why: &[&str]| Ok(json!({ "ask": why }));
        let (first, second) = (ask(&["no_kill_switch"]), ask(&["direct_dns", "networks", "a_new_one"]));
        let mut window = window(vec![first, second, Ok(answer())]);
        let mut section = typed();
        let mut show = draw(&mut section);
        window.click("Look up", &mut show);
        assert!(window.shows("The kill switch is off"));
        window.click("Look it up", &mut show);
        assert!(!window.shows("The kill switch is off"));
        for text in ["public names directly", "allows some networks", "a_new_one"] {
            assert!(window.shows(text), "{text}: {:?}", window.texts());
        }
        window.click("Look it up", &mut show);
        assert_eq!(lookups(&window)[1..], [vec!["no_kill_switch"], vec!["direct_dns", "networks", "a_new_one"]]);
    }

    #[test]
    fn says_why_there_is_no_answer() {
        let error =
            |code: &str| Err(Error { reason_code: String::new(), code: code.into(), message: "the reason".into() });
        for (answer, text) in [
            (Ok(json!({ "code": "NXDOMAIN" })), "There is no such name"),
            (Ok(json!({ "code": "NOERROR" })), "No records of this type"),
            (Ok(json!({ "code": "SERVFAIL" })), "The answer is an error: SERVFAIL"),
            (error("bad_request"), "the reason"),
            (error("failed"), "the reason"),
        ] {
            let mut window = window(vec![answer]);
            let mut section = typed();
            window.click("Look up", &mut draw(&mut section));
            assert!(window.shows(text), "{text}: {:?}", window.texts());
        }
        let mut window = window(vec![]);
        window.fake.view.lock().unwrap().link = Link::Connecting;
        let mut section = typed();
        window.click("Look up", &mut draw(&mut section));
        assert!(window.fake.calls.lock().unwrap().is_empty());
    }

    #[test]
    fn says_what_the_proxies_do() {
        for language in ["en", "ru"] {
            let i18n = I18n::new(Some(language));
            let says = |proxies: &str| super::proxies(&i18n, &Dns { proxies: proxies.into(), ..Dns::default() });
            assert_eq!(says("system").0, Tone::Plain);
            assert_eq!(says("tailscaled").0, Tone::Plain);
            let doh = Dns { proxies: "doh".into(), doh: "https://dns.example/q".into(), ..Dns::default() };
            assert!(super::proxies(&i18n, &doh).1.contains("https://dns.example/q"));
            assert_eq!(says("exit_or_system").0, Tone::Warn, "it may go around the exit node");
            assert_eq!(says("a new one").0, Tone::Unknown);
        }
    }

    #[test]
    fn it_fits_into_every_window() {
        for (at, mut window) in Window::all(&[account(0)]) {
            let mut network = info();
            network["off"] = json!(true);
            network["routes"][0]["domain"] = json!("a-very-long-domain.".repeat(9));
            network["routes"][1]["servers"] = json!(vec![json!({ "addr": "2001:db8:1234:5678::53" }); 9]);
            let mut found = answer();
            found["records"][1]["value"] = json!("a very long text ".repeat(50));
            found["cut"] = json!(true);
            *window.fake.answers.lock().unwrap() = vec![Ok(network), Ok(found)];
            let mut section = typed();
            let mut show = draw(&mut section);
            let size = std::mem::replace(&mut window.size.y, 1600.0);
            let button = window.i18n.t("net-dns-look-up");
            window.click(&button, &mut show);
            window.size.y = size;
            let seen = window.walk(&at, &mut show);
            for id in ["net-dns-off", "net-dns-settings", "net-dns-proxies-row", "net-dns-look-up", "net-dns-asked"] {
                let text = window.i18n.t(id);
                assert!(seen.contains(&text), "{at}: no {text:?} in {seen:?}");
            }
        }
    }
}
