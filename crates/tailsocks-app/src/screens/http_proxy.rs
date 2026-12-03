//! The HTTP proxy of an account: on or off. SOCKS5 is the main way and cannot
//! be turned off. Turning this off restarts a running tailscaled, which then
//! starts without the proxy. The port stays with the account.

use eframe::egui::Ui;
use tailsocks_backend::{Account, Call};

use super::settings::edit::Actions;
use super::settings::rows::{self, Words};
use crate::design::Tone;
use crate::ui::Cx;

#[derive(Default)]
pub struct Section(Actions);

/// The call that turns the HTTP proxy on or off, and nothing else.
pub fn call(id: &str, on: bool) -> Call {
    Call::Options {
        id: id.to_owned(),
        kill_switch: None,
        kill_switch_dns: None,
        kill_switch_cgnat: None,
        control_port_80: None,
        kill_switch_search: None,
        taildrop_watch: None,
        lan_auth_delay_off: None,
        http_off: Some(!on),
    }
}

/// What the row says about it.
fn line(cx: &Cx, account: &Account, on: bool) -> (Tone, String) {
    let port = i64::from(account.http_port);
    match (on, port) {
        (true, 0) => (Tone::Good, cx.t("backup-on")),
        (true, _) => (Tone::Good, cx.i18n.tf("http-line-on", &[("port", port.into())])),
        (false, 0) => (Tone::Info, cx.t("http-line-off-new")),
        (false, _) => (Tone::Info, cx.i18n.tf("http-line-off", &[("port", port.into())])),
    }
}

impl Section {
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        let action = self.0.of(&account.id);
        let busy = action.busy();
        let on = !account.options.http_off;
        let mut new = None;
        rows::group(ui, cx, "http-title", busy, |group| {
            let (tone, text) = line(cx, account, on);
            let words = Words::new(cx, "http-use", &["http-use-hint", "protection-restarts"]).state(tone, text);
            new = rows::switch(group, &words.blocked(rows::offline(cx)), Some(on));
        });
        if let Some(on) = new {
            action.send(ui, cx, call(&account.id, on));
        }
        rows::result(ui, cx, "http", busy.then_some("settings-saving-restart"), &action.error);
    }
}

#[cfg(test)]
mod tests {
    use serde_json::{Value, json, to_value};

    use super::super::nodes::testing::{Window, account};
    use super::*;

    fn changes(window: &Window) -> Vec<Value> {
        let calls = window.fake.calls.lock().unwrap();
        calls.iter().map(|call| to_value(call).unwrap()).collect()
    }

    #[test]
    fn only_a_click_turns_it_off_and_on() {
        let (mut window, mut section) = (Window::new(vec![account(0)]), Section::default());
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            let account = cx.account().unwrap().clone();
            section.ui(ui, cx, &account);
        };
        window.settle(&mut draw);
        assert!(changes(&window).is_empty());
        window.click_last("HTTP proxy", &mut draw);
        let off = json!({"method": "account.options", "params": {"id": "a1", "http_off": true}});
        assert_eq!(changes(&window), std::slice::from_ref(&off));
        window.change(|a| {
            a.options.http_off = true;
            a.http_addr.clear();
            a.http_port = 1056;
        });
        window.settle(&mut draw);
        assert!(window.shows(&window.i18n.tf("http-line-off", &[("port", 1056.into())])), "{:?}", window.texts());
        window.click_last("HTTP proxy", &mut draw);
        let on = json!({"method": "account.options", "params": {"id": "a1", "http_off": false}});
        assert_eq!(changes(&window), [off, on]);
    }
}
