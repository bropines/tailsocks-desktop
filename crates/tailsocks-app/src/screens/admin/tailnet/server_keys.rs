//! The API keys of a Headscale itself, like those in Android's
//! `HeadscaleTab.kt` (a9dae8cc). The layer knows which one the profile uses,
//! and never ends that one. A new key is only in the dialog of `change.rs`.

use eframe::egui::Ui;
use tailsocks_backend::protocol::admin::{Change, Profile};
use tailsocks_backend::protocol::admin_server::{KEY_CREATE, KEY_END, ServerKey, ServerKeys};

use super::super::super::device::now;
use super::super::super::settings::rows::{self, Words};
use super::super::lists::At;
use super::super::loaded::Loaded;
use super::super::text;
use crate::design::parts::{self, Row};
use crate::design::{Tokens, Tone};
use crate::ui::Cx;

/// How long a new key can be valid, in days, as in Android.
const DAYS: [u32; 4] = [30, 90, 180, 365];

pub struct Screen {
    pub list: Loaded<ServerKeys>,
    days: u32,
}

impl Default for Screen {
    fn default() -> Screen {
        Screen { list: Loaded::default(), days: DAYS[0] }
    }
}

/// When it ends. The server may not say it, and that is not "never".
fn end(cx: &Cx, key: &ServerKey, now: i64) -> (Tone, String) {
    if key.expires == 0 { (Tone::Unknown, cx.t("aserver-key-no-end")) } else { text::expiry(cx.i18n, key.expires, now) }
}

/// Why this key cannot be ended here.
fn stays(key: &ServerKey, keys: &ServerKeys) -> Option<&'static str> {
    match () {
        _ if key.own => Some("admin-own-key"),
        _ if !keys.own_known => Some("aserver-key-unsure"),
        _ => None,
    }
}

impl Screen {
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, profile: &Profile, again: &mut bool) -> Option<Change> {
        *again |= self.list.update(ui, cx, &profile.id);
        let t = Tokens::new(cx.theme);
        parts::title(ui, &t, &cx.t("aserver-keys"));
        self.list.status(ui, &t, cx, |_| {});
        let keys = self.list.data.as_ref()?;
        let at = At { profile, about: &keys.list };
        let ended = list(ui, cx, &at, keys);
        ended.or(create(ui, cx, &at, &mut self.days))
    }
}

fn list(ui: &mut Ui, cx: &Cx, at: &At, keys: &ServerKeys) -> Option<Change> {
    let (now, mut clicked) = (now(), None);
    if keys.keys.is_empty() {
        parts::hint(ui, &Tokens::new(cx.theme), &cx.t("aserver-no-keys"));
        return None;
    }
    rows::group(ui, cx, "", false, |group| {
        for key in &keys.keys {
            let (tone, line) = end(cx, key, now);
            if key.expires != 0 && key.expires <= now {
                group.fact(Row::new(&key.prefix).state(tone, &line));
                continue;
            }
            let why = stays(key, keys).map(|id| cx.t(id)).or_else(|| at.blocked(cx));
            // When it ends is also important if it cannot be ended here.
            if let Some(why) = why {
                group.fact(Row::new(&key.prefix).state(tone, &format!("{line}. {why}")));
            } else if at.knows(KEY_END) {
                let words = Words::named(key.prefix.clone()).state(tone, line);
                if group.button(words.row(), &cx.t("admin-ask-change")).clicked() {
                    clicked = Some(at.change(KEY_END, &key.prefix));
                }
            }
        }
    });
    clicked
}

fn create(ui: &mut Ui, cx: &Cx, at: &At, days: &mut u32) -> Option<Change> {
    if !at.knows(KEY_CREATE) {
        return None;
    }
    let clicked = rows::group(ui, cx, "aserver-key-create", false, |group| {
        let all = DAYS.map(|n| (n, cx.i18n.tf("admin-days", &[("count", i64::from(n).into())])));
        let words = Words::new(cx, "admin-key-days", &["aserver-key-days-info"]);
        if let Some(chosen) = group.choice(words.row(), days, &all) {
            *days = chosen;
        }
        let blocked = at.blocked(cx);
        let can = blocked.is_none();
        let words = Words::new(cx, "aserver-key-create", &["aserver-key-create-info"]).blocked(blocked);
        group.button_if(can, words.row(), &cx.t("admin-ask-change")).clicked()
    });
    clicked.then(|| Change { days: *days, ..at.change(KEY_CREATE, "") })
}

#[cfg(test)]
mod tests {
    use serde_json::{Value, json};

    use super::super::super::super::nodes::testing::Window;
    use super::super::testing::{about, run};
    use super::*;

    const OWN: &str = "AbCd-EfGh123";
    const OTHER: &str = "ZyXwVuTs9876";

    /// How many buttons ask about a change. One is for a new key.
    fn asks(window: &Window) -> usize {
        window.texts().iter().filter(|text| **text == "Look…").count()
    }

    fn shown(keys: Value, own_known: bool, writable: bool, clicks: &[&str]) -> (Vec<Value>, Window) {
        let mut screen = Screen::default();
        let answer = json!({"list": about(&[KEY_CREATE, KEY_END]), "keys": keys, "own_known": own_known});
        run(answer, writable, clicks, &mut |ui, cx, profile| screen.ui(ui, cx, profile, &mut false))
    }

    fn keys() -> Value {
        json!([{"prefix": OWN, "expires": now() + 86400 * 60, "own": true}, {"prefix": OTHER}])
    }

    #[test]
    fn only_another_key_can_be_ended() {
        let (changes, window) = shown(keys(), true, true, &[&format!("Look…: {OTHER}")]);
        assert_eq!(changes, [json!({"profile": "p1", "action": KEY_END, "targets": [OTHER]})]);
        assert!(window.shows("This profile uses it") && window.shows("doesn't say when"), "{:?}", window.texts());
        assert_eq!(asks(&window), 2, "not for its own");
        assert!(shown(keys(), true, false, &[]).1.shows("doesn't say when"));
        let mut unsure = keys();
        unsure[0]["own"] = json!(false);
        let (_, window) = shown(unsure, false, true, &[]);
        assert!(window.shows("can't tell which") && asks(&window) == 1, "{:?}", window.texts());
    }

    #[test]
    fn a_new_key_has_the_chosen_days() {
        let (changes, window) = shown(json!([]), false, true, &["Look…: New API key"]);
        assert_eq!(changes, [json!({"profile": "p1", "action": KEY_CREATE, "days": 30})]);
        assert_eq!(window.fake.calls.lock().unwrap().len(), 1, "nothing else was asked");
        assert!(shown(json!([]), false, false, &["Look…: New API key"]).0.is_empty());
    }

    #[test]
    fn one_that_has_ended_has_no_button() {
        let (_, window) = shown(json!([{"prefix": OTHER, "expires": now() - 5}]), true, true, &[]);
        assert!(window.shows("Expired") && !window.shows("can't tell"), "{:?}", window.texts());
        assert_eq!(asks(&window), 1, "only for a new one");
    }
}
