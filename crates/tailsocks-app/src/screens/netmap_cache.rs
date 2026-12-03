//! The network map that tailscaled keeps on the disk: a part of the settings.

use std::collections::HashMap;

use eframe::egui::Ui;
use tailsocks_backend::protocol::NetmapCache;
use tailsocks_backend::{Account, Call, Process};

use super::settings::edit::Action;
use super::settings::rows::{self, Words};
use super::tun::poll::{PAUSE, Poll};
use crate::design::Tone;
use crate::ui::Cx;

#[derive(Default)]
pub struct Section(HashMap<String, Form>);

impl Section {
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        self.0.retain(|id, _| cx.view.snapshot.accounts.iter().any(|a| a.id == *id));
        self.0.entry(account.id.clone()).or_default().ui(ui, cx, account);
    }
}

#[derive(Default)]
struct Form {
    pid: u32,
    poll: Poll<NetmapCache>,
    change: Action,
    clear: Action,
}

/// What the layer has recorded, and what tailscaled says about it now.
fn state(cx: &Cx, words: Words, on: bool, cache: Option<&NetmapCache>, why: &str) -> Words {
    match cache {
        _ if !on && cache.is_none_or(|cache| cache.problem.is_empty()) => words,
        Some(cache) if !on => words.state(Tone::Bad, cx.t("cache-not-deleted")).more(&cache.problem),
        _ if !why.is_empty() => words.state(Tone::Unknown, why.to_owned()),
        Some(cache) if cache.known && !cache.allowed => words.state(Tone::Info, cx.t("cache-refused")),
        Some(cache) if cache.known && cache.without_control => words.state(Tone::Warn, cx.t("cache-offline")),
        Some(cache) if cache.known => words.state(Tone::Good, cx.t("cache-allowed")),
        _ => words.state(Tone::Unknown, cx.t("cache-unknown")),
    }
}

impl Form {
    fn ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        let running = account.process == Process::Running;
        if self.pid != account.pid || !running {
            self.pid = account.pid;
            self.poll.renew();
            self.clear.answer = None; // it was about another tailscaled
        }
        if running {
            self.poll.update(ui, cx, || Call::NetmapCache { id: account.id.clone() }, PAUSE);
        }
        let (changing, clearing) = (self.change.busy(), self.clear.busy());
        let why = self.poll.problem.reason(cx.i18n);
        let on = !account.options.netmap_cache_off;
        let (mut new, mut clear) = (None, false);
        rows::group(ui, cx, "cache-title", changing || clearing, |group| {
            let words = Words::new(cx, "cache-use", &["cache-use-hint", "cache-old-hint", "protection-restarts"]);
            let words = state(cx, words, on, self.poll.value.as_ref(), &why).blocked(rows::offline(cx));
            new = rows::switch(group, &words, Some(on));
            let words = Words::new(cx, "cache-clear", &["cache-clear-hint"]);
            let words = match self.clear.answer {
                Some(_) => words.state(Tone::Info, cx.t("cache-asked")),
                None => words,
            };
            let why = rows::offline(cx).or_else(|| (!running).then(|| cx.t("settings-not-running")));
            clear = group.button(words.blocked(why).row(), &cx.t("cache-clear-button")).clicked();
        });
        if let Some(on) = new {
            self.change.send(ui, cx, Call::SetNetmapCache { id: account.id.clone(), off: !on });
        } else if clear {
            self.clear.send(ui, cx, Call::ClearNetmapCache { id: account.id.clone() });
        }
        rows::result(ui, cx, "cache", changing.then_some("settings-saving-restart"), &self.change.error);
        rows::result(ui, cx, "cache-clear", clearing.then_some("app-working"), &self.clear.error);
    }
}

#[cfg(test)]
mod tests {
    use serde_json::{Value, json, to_value};

    use super::super::nodes::testing::{Window, account};
    use super::*;

    fn changes(window: &Window) -> Vec<Value> {
        let calls = window.fake.calls.lock().unwrap();
        let calls = calls.iter().filter(|call| !matches!(call, Call::NetmapCache { .. }));
        calls.map(|call| to_value(call).unwrap()).collect()
    }

    fn says(window: &Window, id: &str) -> bool {
        window.shows(&window.i18n.t(id))
    }

    #[test]
    fn says_what_tailscaled_says_and_changes_only_after_a_click() {
        for (answer, text) in [
            (json!({"known": false}), "cache-unknown"),
            (json!({"known": true}), "cache-refused"),
            (json!({"known": true, "allowed": true}), "cache-allowed"),
            (json!({"known": true, "allowed": true, "without_control": true}), "cache-offline"),
        ] {
            let (mut window, mut section) = (Window::new(vec![account(0)]), Section::default());
            let mut draw = |ui: &mut Ui, cx: &mut Cx| {
                let account = cx.account().unwrap().clone();
                section.ui(ui, cx, &account);
            };
            window.fake.answers.lock().unwrap().push(Ok(answer));
            window.settle(&mut draw);
            assert!(says(&window, text), "{text}: {:?}", window.texts());
            assert!(changes(&window).is_empty());
        }
    }

    #[test]
    fn sends_its_changes_and_shows_what_failed() {
        let (mut window, mut section) = (Window::new(vec![account(0)]), Section::default());
        window.size.y = 700.0;
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            let account = cx.account().unwrap().clone();
            section.ui(ui, cx, &account);
        };
        window.click("Start from the saved network map", &mut draw);
        let off = json!({"method": "account.set_netmap_cache", "params": {"id": "a1", "off": true}});
        assert_eq!(changes(&window), std::slice::from_ref(&off));
        window.click("Delete", &mut draw);
        let clear = json!({"method": "account.clear_netmap_cache", "params": {"id": "a1"}});
        assert_eq!(changes(&window), [off, clear]);
        assert!(says(&window, "cache-asked"), "{:?}", window.texts());

        // Turned off, but the old one may still be there.
        let answer = json!({"known": true, "problem": "the reason"});
        window.fake.answers.lock().unwrap().push(Ok(answer));
        window.change(|a| (a.pid, a.options.netmap_cache_off) = (7, true));
        window.settle(&mut draw);
        assert!(says(&window, "cache-not-deleted") && !says(&window, "cache-asked"), "{:?}", window.texts());

        window.change(|a| a.process = Process::Stopped);
        window.settle(&mut draw);
        assert!(window.shows("Start the account first") && !says(&window, "cache-not-deleted"));
        let sent = changes(&window).len();
        window.click("Delete", &mut draw);
        assert_eq!(changes(&window).len(), sent, "a stopped tailscaled cannot be asked");
    }
}
