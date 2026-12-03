//! The networks that are reached directly although the kill switch is on: a
//! part of the settings.

use std::collections::HashMap;

use eframe::egui::{Context, Id, TextEdit, Ui};
use tailsocks_backend::networks::{Network, Networks};
use tailsocks_backend::{Account, Call, Link};

use super::settings::rows::{self, Unsaved, Words};
use crate::design::Tone;
use crate::design::parts::{self, Group};
use crate::errors::Failure;
use crate::i18n::I18n;
use crate::ui::{Cx, Job};

fn entries(list: &str) -> impl Iterator<Item = &str> {
    list.split(',').filter(|n| !n.is_empty())
}

/// The list with what the person typed or chose. The layer checks it.
fn with(list: &str, more: &str) -> String {
    entries(list).chain([more.trim()]).collect::<Vec<_>>().join(",")
}

fn without(list: &str, network: &str) -> String {
    entries(list).filter(|n| *n != network).collect::<Vec<_>>().join(",")
}

/// Those that the list does not have yet.
fn offered<'a>(found: &'a [Network], list: &str) -> Vec<&'a Network> {
    found.iter().filter(|n| !entries(list).any(|e| e == n.network)).collect()
}

/// Where a network was found, with as much as is known.
fn place(i18n: &I18n, n: &Network) -> Option<String> {
    let args = [("program", n.program.as_str().into()), ("interface", n.interface.as_str().into())];
    match (n.program.is_empty(), n.interface.is_empty()) {
        (_, true) => None,
        (true, _) => Some(i18n.tf("networks-interface", &args)),
        _ => Some(i18n.tf("networks-program", &args)),
    }
}

/// What the person should know before a network is allowed, and after: each
/// in a few words and as a whole.
fn warnings(i18n: &I18n, n: &Network, tailnet_unknown: bool) -> Vec<(String, String)> {
    let mut out = vec![];
    if !n.tailnet.is_empty() {
        let all = i18n.tf("networks-tailnet", &[("what", n.tailnet.join(", ").into())]);
        out.push((i18n.t("networks-tailnet-short"), all));
    } else if tailnet_unknown {
        out.push((i18n.t("networks-tailnet-unknown-short"), i18n.t("networks-tailnet-unknown")));
    }
    if n.public {
        out.push((i18n.t("networks-public-short"), i18n.t("networks-public")));
    }
    if !n.dns.is_empty() {
        let all = i18n.tf("networks-dns", &[("servers", n.dns.join(", ").into())]);
        out.push((i18n.t("networks-dns-short"), all));
    }
    out
}

/// What its row says. A warning comes before where it was found, and all of
/// both is behind the "i".
fn describe(i18n: &I18n, n: &Network, tailnet_unknown: bool) -> Words {
    let words = Words::named(n.network.clone());
    let place = place(i18n, n).unwrap_or_default();
    let warnings = warnings(i18n, n, tailnet_unknown);
    if warnings.is_empty() {
        return words.line(place);
    }
    let line = warnings.iter().map(|(short, _)| short.as_str()).collect::<Vec<_>>().join("; ");
    let words = words.state(Tone::Warn, line).more(&place);
    warnings.iter().fold(words, |words, (_, all)| words.more(all))
}

/// The list in one line. What it allows goes past the kill switch.
fn count(cx: &Cx, account: &Account, title: &str) -> Words {
    let words = Words::new(cx, title, &[]);
    match entries(&account.options.kill_switch_allow).count() as i64 {
        0 => words.line(cx.t("networks-none")),
        count => words.state(Tone::Warn, cx.i18n.tf("networks-count", &[("count", count.into())])),
    }
}

/// For where the kill switch is, which leads here.
pub fn summary(cx: &Cx, account: &Account) -> Words {
    count(cx, account, "networks-allowed")
}

#[derive(Default)]
pub struct Section(HashMap<String, Form>);

impl Section {
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        self.0.retain(|id, _| cx.view.snapshot.accounts.iter().any(|a| a.id == *id));
        if !account.options.kill_switch {
            self.0.remove(&account.id); // the list does nothing then
            let words = Words::new(cx, "networks", &["networks-hint"]).blocked(Some(cx.t("protection-needs")));
            return rows::group(ui, cx, "", false, |group| group.fact(words.row()));
        }
        self.0.entry(account.id.clone()).or_default().ui(ui, cx, account);
    }
}

/// An answer is only shown as long as none of this changes.
type Basis = (String, String, u32, String, bool);

fn basis(a: &Account) -> Basis {
    let routes = a.prefs.as_ref().is_some_and(|p| p.accept_routes);
    (a.options.kill_switch_allow.clone(), a.options.dns_servers.clone(), a.pid, a.state.clone(), routes)
}

#[derive(Default)]
struct Form {
    /// When it was drawn last. VPNs come and go, so after another page it
    /// looks again.
    seen: Option<u64>,
    looking: Option<(Basis, Job)>,
    looked: Option<(Basis, Result<Networks, Failure>)>,
    draft: String,
    change: Option<Job>,
    /// The change is of the typed networks.
    typed: bool,
    error: Failure,
}

impl Form {
    fn update(&mut self, ctx: &Context, cx: &Cx, account: &Account) {
        let frame = ctx.cumulative_frame_nr();
        let away = self.seen.replace(frame).is_some_and(|last| frame > last + 1);
        if away || cx.view.link != Link::Connected {
            (self.looking, self.looked) = (None, None);
        }
        let basis = basis(account);
        if self.looking.as_ref().is_some_and(|(b, _)| *b != basis) {
            self.looking = None;
        }
        if self.looked.as_ref().is_some_and(|(b, _)| *b != basis) {
            self.looked = None;
        }
        if let Some(answer) = self.looking.as_ref().and_then(|(_, job)| job.take()) {
            self.looking = None;
            let answer = answer.map_err(Failure::from);
            let answer = answer.and_then(|v| serde_json::from_value(v).map_err(|_| cx.t("networks-unclear").into()));
            self.looked = Some((basis, answer));
        }
        if let Some(answer) = self.change.as_ref().and_then(Job::take) {
            self.change = None;
            match answer {
                Ok(_) if self.typed => self.draft.clear(),
                Ok(_) => {}
                Err(e) => self.error = e.into(),
            }
        }
    }

    fn ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        self.look(ui, cx, account);
        self.list_ui(ui, cx, account);
        parts::gap(ui);
        self.found_ui(ui, cx, account);
    }

    /// Takes the answers, and looks for networks if nothing is known.
    fn look(&mut self, ui: &Ui, cx: &Cx, account: &Account) {
        self.update(ui.ctx(), cx, account);
        if cx.view.link == Link::Connected && self.looking.is_none() && self.looked.is_none() {
            self.looking = Some((basis(account), cx.call(ui, Call::Networks { id: account.id.clone() })));
        }
    }

    fn send(&mut self, ui: &Ui, cx: &Cx, account: &Account, networks: String, typed: bool) {
        self.error.clear();
        self.typed = typed;
        self.change = Some(cx.call(ui, Call::AllowNetworks { id: account.id.clone(), networks }));
    }

    /// Always what the layer has recorded, and a field for one more.
    fn list_ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        let list = &account.options.kill_switch_allow;
        let hints = ["networks-hint", "networks-off-hint", "networks-first-hint", "networks-dns-hint"];
        let mut about = count(cx, account, "networks");
        if account.options.kill_switch_cgnat {
            about = about.state(Tone::Warn, cx.t("networks-cgnat-short")).more(&cx.t("networks-cgnat"));
        }
        let hints = hints.into_iter().chain(["protection-restarts"]);
        let about = hints.fold(about, |words, text| words.more(&cx.t(text)));
        let (mut new, mut typed) = (None, None);
        rows::group(ui, cx, "", self.change.is_some(), |group| {
            group.fact(about.row());
            let known = self.looked.as_ref().and_then(|(_, r)| r.as_ref().ok());
            for network in entries(list) {
                let found = known.and_then(|all| Some((all, all.allowed.iter().find(|n| n.network == network)?)));
                let words = match found {
                    Some((all, n)) => describe(cx.i18n, n, all.tailnet_unknown),
                    None => Words::named(network.to_owned()),
                };
                let words = words.blocked(rows::offline(cx));
                if group.button(words.row(), &cx.t("networks-remove")).clicked() {
                    new = Some(without(list, network));
                }
            }
            typed = self.add_row(group, cx, account);
        });
        match (new, typed) {
            (Some(networks), _) => self.send(ui, cx, account, networks, false),
            (None, Some(true)) => {
                let networks = with(list, &self.draft);
                self.send(ui, cx, account, networks, true);
            }
            (None, Some(false)) => {
                self.draft.clear();
                self.error.clear();
            }
            (None, None) => {}
        }
        let running = self.change.is_some().then_some("settings-saving-restart");
        rows::result(ui, cx, "networks", running, &self.error);
    }

    /// Returns whether to save what was typed or to drop it.
    fn add_row(&mut self, group: &mut Group, cx: &Cx, account: &Account) -> Option<bool> {
        let words = Words::new(cx, "networks-add", &["networks-add-hint"]).blocked(rows::offline(cx));
        group.custom(words.row(), rows::FIELD, |ui| {
            let edit = TextEdit::singleline(&mut self.draft).id(draft_field(account));
            rows::field(ui, cx, "networks-add", edit.hint_text("192.168.1.0/24"));
        });
        if self.draft.trim().is_empty() {
            return None;
        }
        let line = rows::offline(cx).unwrap_or_default();
        let unsaved = Unsaved {
            title: "networks-add",
            save: "networks-allow",
            tone: if line.is_empty() { Tone::Plain } else { Tone::Info },
            line: &line,
            can: line.is_empty(),
        };
        unsaved.show(group, cx)
    }

    fn found_ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        let list = &account.options.kill_switch_allow;
        let (mut new, mut again) = (None, false);
        rows::group(ui, cx, "networks-found", self.change.is_some(), |group| {
            let search = Words::new(cx, "networks-search", &["networks-search-hint"]);
            let search = match &self.looked {
                _ if cx.view.link != Link::Connected => search, // see below
                None => search,
                Some((_, Err(why))) => search.state(Tone::Bad, why.reason(cx.i18n)),
                Some((_, Ok(all))) => {
                    let offered = offered(&all.found, list);
                    for n in &offered {
                        let words = describe(cx.i18n, n, all.tailnet_unknown);
                        if group.button(words.row(), &cx.t("networks-allow")).clicked() {
                            new = Some(with(list, &n.network));
                        }
                    }
                    let error = [("reason", all.found_error.as_str().into())];
                    match () {
                        _ if !all.found_error.is_empty() => {
                            search.state(Tone::Bad, cx.i18n.tf("networks-found-error", &error))
                        }
                        _ if offered.is_empty() => search.line(cx.t("networks-found-none")),
                        _ => search,
                    }
                }
            };
            let waits = self.looking.is_some().then(|| cx.t("app-working"));
            let search = search.blocked(rows::offline(cx).map(|_| cx.t("networks-not-connected")).or(waits));
            again = group.button(search.row(), &cx.t("networks-again")).clicked();
        });
        if again {
            self.looked = None; // the next frame looks
            ui.ctx().request_repaint();
        }
        if let Some(networks) = new {
            self.send(ui, cx, account, networks, false);
        }
    }
}

fn draft_field(account: &Account) -> Id {
    Id::unique(("allowed network", &account.id))
}

#[cfg(test)]
mod tests {
    use eframe::egui::Event;
    use serde_json::{Value, json, to_value};
    use tailsocks_backend::Error;
    use tailsocks_backend::protocol::Options;

    use super::super::nodes::testing::{Window, account as node_account};
    use super::*;

    fn account(list: &str) -> Account {
        let options = Options { kill_switch: true, kill_switch_allow: list.into(), ..Options::default() };
        Account { options, ..node_account(0) }
    }

    fn netbird() -> Value {
        json!({"network": "100.90.0.0/16", "interface": "wt0", "program": "NetBird"})
    }

    fn answer(window: &Window, answer: Value) {
        window.fake.answers.lock().unwrap().push(Ok(answer));
    }

    fn calls(window: &Window) -> Vec<Value> {
        window.fake.calls.lock().unwrap().iter().map(|c| to_value(c).unwrap()).collect()
    }

    fn look() -> Value {
        json!({"method": "account.networks", "params": {"id": "a1"}})
    }

    fn allow(networks: &str) -> Value {
        json!({"method": "account.allow_networks", "params": {"id": "a1", "networks": networks}})
    }

    #[test]
    fn changes_only_one_entry() {
        assert_eq!(with("", "10.0.0.0/8"), "10.0.0.0/8");
        assert_eq!(with("10.0.0.0/8,fd00::/8", " 192.0.2.1 "), "10.0.0.0/8,fd00::/8,192.0.2.1");
        assert_eq!(without("10.0.0.0/8,10.0.0.0/16,fd00::/8", "10.0.0.0/8"), "10.0.0.0/16,fd00::/8");
        assert_eq!(without("10.0.0.0/8", "10.0.0.0/8"), "");
        let found = ["10.0.0.0/8", "10.0.0.0/16"].map(|n| Network { network: n.into(), ..Network::default() });
        let names = |list| offered(&found, list).iter().map(|n| n.network.clone()).collect::<Vec<_>>();
        assert_eq!(names(""), ["10.0.0.0/8", "10.0.0.0/16"]);
        assert_eq!(names("10.0.0.0/16"), ["10.0.0.0/8"]);
    }

    #[test]
    fn warns_of_what_is_known() {
        let i18n = I18n::new(Some("en"));
        let n = Network { network: "10.0.0.0/8".into(), ..Network::default() };
        assert_eq!(place(&i18n, &n), None);
        assert!(warnings(&i18n, &n, false).is_empty());
        let unknown = (i18n.t("networks-tailnet-unknown-short"), i18n.t("networks-tailnet-unknown"));
        assert_eq!(warnings(&i18n, &n, true), [unknown]);
        let all = Network {
            interface: "wg0".into(),
            tailnet: vec!["nas".into(), "10.1.0.0/16".into()],
            public: true,
            dns: vec!["10.0.0.53".into()],
            ..n.clone()
        };
        let texts = warnings(&i18n, &all, false);
        assert!(texts.len() == 3 && texts[0].1.contains("nas, 10.1.0.0/16") && texts[2].1.contains("10.0.0.53"));
        assert_eq!(place(&i18n, &all), Some("On the interface wg0.".into()));
        // All short warnings are in the line, and everything is behind the "i".
        let words = describe(&i18n, &all, false);
        let (line, info) = words.texts();
        assert!(texts.iter().all(|(short, all)| line.contains(short) && info.contains(all)), "{line}, {info}");
        assert!(info.contains("wg0") && !line.contains("wg0"));
        assert_eq!(describe(&i18n, &n, false).texts(), ("", ""));
        let found = Network { interface: "wg0".into(), ..n.clone() };
        assert_eq!(describe(&i18n, &found, false).texts(), ("On the interface wg0.", ""));
        let program = place(&i18n, &Network { program: "NetBird".into(), ..all }).unwrap();
        assert!(program.contains("NetBird") && program.contains("wg0"));
    }

    /// Looking allows nothing. Only a click does, and only that network.
    #[test]
    fn only_a_click_allows_a_network() {
        let mut form = Form::default();
        let mut window = Window::new(vec![account("10.5.0.0/16")]);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            let account = cx.account().unwrap().clone();
            form.look(ui, cx, &account);
            form.found_ui(ui, cx, &account);
        };
        let found = || json!({"found": [netbird()], "allowed": []});
        answer(&window, found());
        window.settle(&mut draw);
        assert_eq!(calls(&window), [look()]);
        assert!(window.shows("NetBird") && window.shows("wt0"));
        assert!(window.shows("100.90.0.0/16"));
        window.click("Allow", &mut draw);
        assert_eq!(calls(&window), [look(), allow("10.5.0.0/16,100.90.0.0/16")]);

        // With another list it looks again, and does not offer the network.
        answer(&window, found());
        window.change(|a| a.options.kill_switch_allow = "10.5.0.0/16,100.90.0.0/16".into());
        window.settle(&mut draw);
        assert_eq!(calls(&window)[2..], [look()]);
        assert!(window.shows("No other network") && !window.shows("Allow"));

        // Not found because of an error is not "there is none".
        answer(&window, json!({"found": [], "allowed": [], "found_error": "no routes"}));
        window.click("Look again", &mut draw);
        assert!(window.shows("no routes") && !window.shows("No other network"));
        answer(&window, json!({"found": "?"}));
        window.click("Look again", &mut draw);
        assert!(window.shows("could not be read") && !window.shows("No other network"));
        let sent = calls(&window).len();

        // Without the layer an old answer must not be shown or used.
        window.fake.view.lock().unwrap().link = Link::Connecting;
        window.settle(&mut draw);
        assert!(window.shows("no connection") && calls(&window).len() == sent);
    }

    #[test]
    fn removes_and_types_networks() {
        let mut form = Form::default();
        let mut window = Window::new(vec![account("10.5.0.0/16,fd00:1::/64")]);
        window.size.y = 1000.0;
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            let account = cx.account().unwrap().clone();
            form.look(ui, cx, &account);
            form.list_ui(ui, cx, &account);
        };
        answer(
            &window,
            json!({
                "found": [],
                "allowed": [{"network": "10.5.0.0/16", "tailnet": ["nas.example.ts.net"], "dns": ["10.5.0.1"]}],
            }),
        );
        window.settle(&mut draw);
        let i18n = I18n::new(Some("en"));
        for text in ["networks-tailnet-short", "networks-dns-short"] {
            assert!(window.shows(&i18n.t(text)), "{text}: {:?}", window.texts());
        }
        assert!(!window.shows("Allow"), "nothing is typed");
        assert_eq!(calls(&window), [look()]);
        window.click("Remove", &mut draw); // the first one
        assert_eq!(calls(&window)[1], allow("fd00:1::/64"));

        // What the layer refuses stays in the field, with the reason.
        let field = |ui: &mut Ui, cx: &mut Cx| ui.memory_mut(|m| m.request_focus(draft_field(cx.account().unwrap())));
        window.frame(vec![], &mut |ui, cx| {
            field(ui, cx);
            draw(ui, cx);
        });
        window.frame(vec![Event::Paste(" 10.0.0.1/8 ".into())], &mut draw);
        let refused = Error {
            reason_code: String::new(),
            code: "bad_request".into(),
            message: "did you mean 10.0.0.0/8?".into(),
        };
        window.fake.answers.lock().unwrap().push(Err(refused));
        window.click("Allow", &mut draw);
        let typed = allow("10.5.0.0/16,fd00:1::/64,10.0.0.1/8");
        assert_eq!(calls(&window)[2], typed);
        assert!(window.shows("did you mean") && window.shows("10.0.0.1/8"));
        window.click("Allow", &mut draw);
        assert_eq!(calls(&window)[3], typed);
        assert!(!window.shows("did you mean") && !window.shows("10.0.0.1/8"));
    }

    /// Without the kill switch the list does nothing, so only that is said and
    /// nothing is looked for.
    #[test]
    fn needs_the_kill_switch() {
        let mut section = Section::default();
        let mut window = Window::new(vec![Account { options: Options::default(), ..account("") }]);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            let account = cx.account().unwrap().clone();
            section.ui(ui, cx, &account);
        };
        window.settle(&mut draw);
        assert_eq!(window.texts(), ["Networks past the kill switch", "Turn on the kill switch first"]);
        assert!(calls(&window).is_empty());
        window.change(|a| a.options.kill_switch = true);
        window.settle(&mut draw);
        assert!(window.shows("Networks past the kill switch") && window.shows("No networks"));
        assert_eq!(calls(&window), [look()]);
        assert!(!window.shows("Turn on the kill switch first"));

        // The page with the kill switch says that something goes past it.
        window.settle(&mut |_, cx| {
            assert_eq!(summary(cx, &account("")).texts().0, "No networks");
            assert_eq!(summary(cx, &account("10.0.0.0/8,fd00::/8")).texts().0, "Past the kill switch: 2");
        });
    }
}
