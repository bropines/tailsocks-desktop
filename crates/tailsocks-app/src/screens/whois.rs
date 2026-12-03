//! Finds the device of an address or of a connection. Only tailscaled is
//! asked, and only after a click.

use eframe::egui::{Key, TextEdit, Ui};
use tailsocks_backend::protocol::WhoIs;
use tailsocks_backend::{Account, Call};

use super::nodes;
use super::settings::rows::{self, Words};
use crate::design::parts;
use crate::design::{Tokens, Tone};
use crate::errors::Failure;
use crate::i18n::I18n;
use crate::ui::{Cx, Job};

pub struct Page {
    /// The ID.
    account: String,
    addr: String,
    /// The address that was asked for, which may not be the typed one any more.
    asked: String,
    job: Option<Job>,
    answer: Option<Result<WhoIs, Failure>>,
}

/// What to say about the last question.
fn state(i18n: &I18n, waits: bool, answer: Option<&Result<WhoIs, Failure>>) -> (Tone, String) {
    match answer {
        _ if waits => (Tone::Busy, i18n.t("app-working")),
        None => (Tone::Plain, String::new()),
        Some(Err(why)) => (Tone::Bad, why.reason(i18n)),
        Some(Ok(who)) if who.found => (Tone::Good, i18n.t("device-who-found")),
        Some(Ok(_)) => (Tone::Idle, i18n.t("device-who-nobody")),
    }
}

impl Page {
    pub fn new(account: &Account) -> Page {
        let (account, addr, asked) = (account.id.clone(), String::new(), String::new());
        Page { account, addr, asked, job: None, answer: None }
    }

    pub fn is_of(&self, account: &Account) -> bool {
        self.account == account.id
    }

    /// Returns the ID of the device whose page is to be opened.
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) -> Option<String> {
        if let Some(answer) = self.job.as_ref().and_then(Job::take) {
            self.job = None;
            let answer = answer.map_err(Failure::from);
            let read = |value| serde_json::from_value::<WhoIs>(value).map_err(|e| Failure::from(e.to_string()));
            self.answer = Some(answer.and_then(read));
        }
        if !nodes::is_current(cx, account) {
            (self.job, self.answer) = (None, None);
        }
        let can = nodes::is_current(cx, account) && self.job.is_none() && !self.addr.trim().is_empty();
        let (tone, line) = state(cx.i18n, self.job.is_some(), self.answer.as_ref());
        let ask = rows::group(ui, cx, "", false, |group| {
            let words = Words::new(cx, "device-who-address", &["device-who-address-hint"]);
            let enter = group.custom(words.row(), rows::FIELD, |ui| {
                let edit = TextEdit::singleline(&mut self.addr).hint_text("127.0.0.1:50123");
                let response = rows::field(ui, cx, "device-who-address", edit);
                response.lost_focus() && ui.input(|i| i.key_pressed(Key::Enter))
            });
            let words = Words::new(cx, "device-who-result", &[]).state(tone, line).blocked(rows::offline(cx));
            group.button_if(can, words.row(), &cx.t("device-who-ask")).clicked() || (enter && can)
        });
        if ask {
            self.answer = None;
            self.asked = self.addr.trim().to_owned();
            let call = Call::WhoIs { id: account.id.clone(), addr: self.asked.clone() };
            self.job = Some(cx.call(ui, call));
        }
        match &self.answer {
            Some(Ok(who)) if who.found => found(ui, cx, account, &self.asked, who),
            _ => None,
        }
    }
}

fn found(ui: &mut Ui, cx: &Cx, account: &Account, asked: &str, who: &WhoIs) -> Option<String> {
    let t = Tokens::new(cx.theme);
    let all = [
        ("nodes-name", who.name.clone()),
        ("nodes-addresses", who.ips.join(", ")),
        ("device-user", who.user.clone()),
        ("nodes-tags", who.tags.join(", ")),
        ("device-grants", who.grants.join(", ")),
    ];
    let known = account.node.iter().chain(&account.peers).any(|node| node.id == who.node);
    let (mut copied, mut open) = (None, None);
    parts::gap(ui);
    parts::setting_group(ui, &t, cx.i18n, asked, |group| {
        for (title, text) in all.into_iter().filter(|(_, text)| !text.is_empty()) {
            let info: &[&str] = if title == "device-grants" { &["device-grants-hint"] } else { &[] };
            let words = Words::new(cx, title, info).line(text.clone());
            if group.button(words.row(), &cx.t("devices-copy")).clicked() {
                copied = Some(text);
            }
        }
        if known && group.link(Words::new(cx, "device-who-open", &[]).row()).clicked() {
            open = Some(who.node.clone());
        }
    });
    if let Some(text) = copied {
        ui.copy_text(text);
    }
    open
}

#[cfg(test)]
mod tests {
    use eframe::egui::Event;
    use serde_json::{Value, json, to_value};
    use tailsocks_backend::{Error, Link};

    use super::super::nodes::testing::{Window, account};
    use super::*;

    fn calls(window: &Window) -> Vec<Value> {
        window.fake.calls.lock().unwrap().iter().map(|call| to_value(call).unwrap()).collect()
    }

    fn phone() -> Value {
        json!({
            "found": true, "node": "n1", "name": "phone.example.ts.net", "ips": ["100.64.0.1"],
            "user": "bob@example.com", "grants": ["example.com/cap/x"],
        })
    }

    #[test]
    fn asks_only_after_a_click_and_leads_to_the_device() {
        let a = account(1);
        let (mut page, mut open) = (Page::new(&a), None);
        page.addr = " 127.0.0.1:5 ".into();
        let mut window = Window::new(vec![a.clone()]);
        window.size.y = 900.0;
        window.fake.answers.lock().unwrap().push(Ok(phone()));
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            if let Some(node) = page.ui(ui, cx, &a) {
                open = Some(node);
            }
        };
        window.settle(&mut draw);
        assert!(calls(&window).is_empty());
        window.click("Find", &mut draw);
        let params = json!({"id": "a1", "addr": "127.0.0.1:5"});
        assert_eq!(calls(&window), [json!({"method": "account.whois", "params": params})]);
        for text in ["127.0.0.1:5", "phone.example.ts.net", "bob@example.com", "example.com/cap/x"] {
            assert!(window.shows(text), "{text}: {:?}", window.texts());
        }
        window.click_named("Copy: Full name", &mut draw);
        assert_eq!(window.copied.as_deref(), Some("phone.example.ts.net"));
        window.click("Open the device", &mut draw);
        assert_eq!(open.as_deref(), Some("n1"));
    }

    #[test]
    fn a_device_that_is_not_in_the_list_cannot_be_opened() {
        let a = account(0);
        let mut page = Page::new(&a);
        page.answer = Some(serde_json::from_value(phone()).map_err(|e| Failure::from(e.to_string())));
        let mut window = Window::new(vec![a.clone()]);
        window.size.y = 900.0;
        window.settle(&mut |ui, cx| _ = page.ui(ui, cx, &a));
        assert!(window.shows("phone.example.ts.net") && !window.shows("Open the device"));
    }

    /// Nobody, an error and nothing asked are different things.
    #[test]
    fn nobody_is_no_error() {
        let error = Error { reason_code: String::new(), code: "failed".into(), message: "the reason".into() };
        for (answer, nobody) in [(Ok(json!({"found": false})), true), (Err(error), false)] {
            let a = account(1);
            let mut page = Page::new(&a);
            page.addr = "192.0.2.1".into();
            let mut window = Window::new(vec![a.clone()]);
            window.fake.answers.lock().unwrap().push(answer);
            let mut draw = |ui: &mut Ui, cx: &mut Cx| _ = page.ui(ui, cx, &a);
            window.click("Find", &mut draw);
            let text = window.i18n.t("device-who-nobody");
            assert_eq!((window.shows(&text), window.shows("the reason")), (nobody, !nobody));
            // Without the layer the answer is gone, and nothing can be asked.
            window.fake.view.lock().unwrap().link = Link::Connecting;
            window.click("Find", &mut draw);
            assert!(!window.shows(&text) && !window.shows("the reason"));
            assert_eq!(calls(&window).len(), 1);
        }
    }

    #[test]
    fn an_empty_address_is_not_asked_for() {
        let a = account(0);
        let mut page = Page::new(&a);
        let mut window = Window::new(vec![a.clone()]);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| _ = page.ui(ui, cx, &a);
        window.click("Find", &mut draw);
        window.frame(vec![Event::PointerGone], &mut draw);
        assert!(calls(&window).is_empty());
    }

    #[test]
    fn everything_fits() {
        let mut who = phone();
        who["name"] = json!("a-very-long-name-".repeat(17));
        who["grants"] = json!(vec!["example.com/cap/something-long"; 50]);
        let a = account(1);
        for (at, mut window) in Window::all(std::slice::from_ref(&a)) {
            let mut page = Page::new(&a);
            page.asked = "[fd7a:115c:a1e0::1234:5678]:50123".into();
            page.answer = Some(serde_json::from_value(who.clone()).map_err(|e| Failure::from(e.to_string())));
            let seen = window.walk(&at, &mut |ui, cx| _ = page.ui(ui, cx, &a));
            for text in ["device-who-ask", "device-who-open"].map(|id| window.i18n.t(id)) {
                assert!(seen.contains(&text), "{at}: no {text:?} in {seen:?}");
            }
        }
    }
}
