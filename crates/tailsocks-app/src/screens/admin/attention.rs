//! What waits for a person. Without a click on "Refresh" it only knows the
//! lists that the layer already has, and always says what it does not know.

use std::time::Duration;

use eframe::egui::Ui;
use tailsocks_backend::Call;
use tailsocks_backend::protocol::admin::Profile;
use tailsocks_backend::protocol::admin_pages::{Attention, Item, Part};

use super::super::device::now;
use super::super::settings::rows::{self, Words};
use super::asked::Asked;
use super::text;
use crate::design::parts::{self, Row};
use crate::design::{Icon, Tokens, Tone};
use crate::i18n::I18n;
use crate::ui::Cx;

#[derive(Default)]
pub struct Screen {
    answer: Asked<Attention>,
    /// Other pages may have read or changed something.
    look: bool,
    /// When a list becomes too old, or 0.
    until: i64,
}

/// Where an entry leads to: one of the lists and the ID in it.
#[derive(Clone, Debug, PartialEq)]
pub struct Goal {
    pub part: String,
    pub id: String,
}

/// The name of an item, and what is the matter with it.
fn words(i18n: &I18n, profile: &str, item: &Item, now: i64) -> (String, Tone, String) {
    let name = if item.name.is_empty() { profile } else { &item.name };
    let tone = match item.kind.as_str() {
        "credential_refused" | "lock_error" => Tone::Bad,
        "update" => Tone::Info,
        _ => Tone::Warn,
    };
    let mut line = text::known(i18n, "wait", &item.kind);
    if item.at != 0 {
        line = format!("{line}: {}", text::expiry(i18n, item.at, now).1);
    }
    if !item.routes.is_empty() {
        line = format!("{line}: {}", item.routes.join(", "));
    }
    (name.to_owned(), tone, line)
}

/// How old a part is, and all that is not known about it.
fn part_words(cx: &Cx, part: &Part, now: i64) -> Words {
    let title = text::known(cx.i18n, "part", &part.name);
    let read = cx.i18n.tf("admin-read", &[("ago", text::ago(cx.i18n, part.at, now).into())]);
    let reasons: Vec<_> = part.unknown.iter().map(|code| text::known(cx.i18n, "unsure", code)).collect();
    let (tone, line) = match (reasons.first(), part.at) {
        (Some(first), 0) => (Tone::Unknown, first.clone()),
        (Some(first), _) => (Tone::Unknown, format!("{first}. {read}")),
        (None, 0) => (Tone::Good, cx.t("apages-known")),
        (None, _) => (Tone::Good, read),
    };
    let words = Words::named(title).state(tone, line);
    reasons.iter().fold(words, |words, reason| words.more(reason)).more(&part.error)
}

impl Screen {
    /// Looks again at what the layer knows by now, the next time it is shown.
    /// That asks no server.
    pub fn look(&mut self) {
        self.look = true;
    }

    /// `again` becomes true if the profile has to be looked at again.
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, profile: &Profile, again: &mut bool) -> Option<Goal> {
        let now = now();
        if let Some(about_profile) = self.answer.update() {
            *again |= about_profile;
            let parts = self.answer.data.iter().flat_map(|data| &data.parts);
            self.until = parts.map(|part| part.until).filter(|until| *until > now).min().unwrap_or_default();
        }
        let is_old = self.until != 0 && now >= self.until;
        if (self.look || is_old || self.answer.is_new())
            && self.answer.ask(ui, cx, Call::AdminAttention { profile: profile.id.clone(), refresh: false })
        {
            (self.look, self.until) = (false, 0);
        } else if self.until > now {
            ui.ctx().request_repaint_after(Duration::from_secs((self.until - now) as u64));
        }

        let t = Tokens::new(cx.theme);
        let clicked = rows::group(ui, cx, "", false, |group| {
            let line = if self.answer.is_busy() { "admin-loading" } else { "apages-attention-line" };
            let words = Words::new(cx, "apages-attention-read", &["apages-attention-info"]).line(cx.t(line));
            let words = words.blocked(rows::offline(cx));
            group.button_if(self.answer.can_ask(cx), words.row(), &cx.t("admin-refresh")).clicked()
        });
        if clicked {
            self.answer.ask(ui, cx, Call::AdminAttention { profile: profile.id.clone(), refresh: true });
        }
        self.answer.show_error(ui, &t, cx);
        let data = self.answer.data.as_ref()?;
        let goal = items(ui, &t, cx, profile, data, now);
        parts::setting_group(ui, &t, cx.i18n, &cx.t("apages-parts"), |group| {
            for part in &data.parts {
                group.fact(part_words(cx, part, now).row());
            }
        });
        goal
    }
}

fn items(ui: &mut Ui, t: &Tokens, cx: &Cx, profile: &Profile, data: &Attention, now: i64) -> Option<Goal> {
    if data.parts.iter().any(|part| !part.unknown.is_empty()) {
        parts::status(ui, t, Tone::Unknown, &cx.t("apages-not-all"));
    } else if data.items.is_empty() {
        parts::empty_state(ui, t, Icon::Check, &cx.t("apages-nothing"), "", None);
    }
    if data.items.is_empty() {
        return None;
    }
    let mut goal = None;
    parts::setting_group(ui, t, cx.i18n, &cx.t("apages-attention"), |group| {
        for item in &data.items {
            let (name, tone, line) = words(cx.i18n, &profile.name, item, now);
            let info = format!("{name}\n{line}");
            if group.link(Row::new(&text::short(&name)).state(tone, &line).info(&info)).clicked() {
                goal = Some(Goal { part: item.part.clone(), id: item.id.clone() });
            }
        }
    });
    if data.cut > 0 {
        parts::status(ui, t, Tone::Warn, &cx.i18n.tf("admin-cut", &[("count", i64::from(data.cut).into())]));
    }
    goal
}

#[cfg(test)]
mod tests {
    use serde_json::{Value, json};

    use super::super::super::nodes::testing::{Window, account};
    use super::*;

    fn profile() -> Profile {
        Profile { id: "p1".into(), name: "Work".into(), ..Profile::default() }
    }

    fn run(window: &mut Window, screen: &mut Screen, click: Option<&str>) -> Option<Goal> {
        let (profile, mut goal) = (profile(), None);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| goal = screen.ui(ui, cx, &profile, &mut false).or(goal.take());
        match click {
            Some(name) => window.click_named(name, &mut draw),
            None => window.settle(&mut draw),
        }
        goal
    }

    fn shown(answer: Value) -> (Window, Screen) {
        let mut window = Window::new(vec![account(0)]);
        window.size = eframe::egui::vec2(700.0, 1400.0);
        *window.fake.answers.lock().unwrap() = vec![Ok(answer)];
        let mut screen = Screen::default();
        run(&mut window, &mut screen, None);
        (window, screen)
    }

    fn part(name: &str, unknown: &[&str]) -> Value {
        json!({"name": name, "at": now() - 120, "until": now() + 600, "unknown": unknown, "error": "the reason"})
    }

    fn refreshes(window: &Window) -> Vec<bool> {
        let calls = window.fake.calls.lock().unwrap();
        let refresh = |call: &Call| match call {
            Call::AdminAttention { profile, refresh } if profile == "p1" => *refresh,
            _ => panic!("another call"),
        };
        calls.iter().map(refresh).collect()
    }

    #[test]
    fn nothing_only_waits_if_everything_is_known() {
        let (window, _) = shown(json!({"parts": [part("devices", &[]), {"name": "credential"}], "items": []}));
        assert!(window.shows("Nothing waits"), "{:?}", window.texts());
        assert!(window.shows("Read 2 min ago") && !window.shows("not everything"));
        for (unknown, text) in [
            ("missing", "Not read yet"),
            ("old", "Too old"),
            ("partial", "Entries are missing"),
            ("failed", "could not be read"),
            ("approval", "approved"),
            ("routes", "routes"),
            ("server", "never says"),
            ("a_new_one", "a_new_one"),
        ] {
            let (window, _) = shown(json!({"parts": [part("devices", &[unknown]), part("keys", &[])], "items": []}));
            assert!(window.shows(text), "{unknown}: {:?}", window.texts());
            assert!(window.shows("may wait") && !window.shows("Nothing waits"), "{unknown}: {:?}", window.texts());
        }
    }

    #[test]
    fn only_a_click_asks_the_server() {
        let empty = json!({"parts": [part("devices", &["missing"])], "items": []});
        let (mut window, mut screen) = shown(empty.clone());
        run(&mut window, &mut screen, None);
        assert_eq!(refreshes(&window), [false]);
        *window.fake.answers.lock().unwrap() = vec![Ok(empty.clone()), Ok(empty.clone()), Ok(empty)];
        run(&mut window, &mut screen, Some("Refresh: Read everything"));
        assert_eq!(refreshes(&window), [false, true]);
        screen.look();
        run(&mut window, &mut screen, None);
        assert_eq!(refreshes(&window), [false, true, false]);
        // A list has become too old.
        screen.until = now() - 1;
        run(&mut window, &mut screen, None);
        assert_eq!(refreshes(&window), [false, true, false, false]);
    }

    #[test]
    fn each_entry_says_what_it_is_and_leads_there() {
        let at = now();
        let items = json!([
            {"kind": "device_approval", "part": "devices", "id": "nA", "name": "phone"},
            {"kind": "user_approval", "part": "users", "id": "uB", "name": "bob@example.com"},
            {"kind": "credential_refused", "part": "credential"},
            {"kind": "key_expiry", "part": "keys", "id": "kC", "name": "ci", "at": at - 60},
            {"kind": "device_expiry", "part": "devices", "id": "nD", "name": "nas", "at": at + 3 * 86400 + 60},
            {"kind": "routes", "part": "devices", "id": "nE", "name": "router", "routes": ["0.0.0.0/0", "::/0"]},
            {"kind": "a_new_one", "part": "devices", "id": "nF", "name": "other"},
        ]);
        let (mut window, mut screen) = shown(json!({"parts": [part("devices", &[])], "items": items, "cut": 4}));
        for text in ["expires in 3 d", "Expired", "0.0.0.0/0, ::/0", "a_new_one", "Not shown: 4"] {
            assert!(window.shows(text), "{text}: {:?}", window.texts());
        }
        for (name, part, id) in [
            ("phone", "devices", "nA"),
            ("bob@example.com", "users", "uB"),
            ("Work", "credential", ""),
            ("ci", "keys", "kC"),
        ] {
            let goal = run(&mut window, &mut screen, Some(name));
            assert_eq!(goal, Some(Goal { part: part.into(), id: id.into() }), "{name}");
        }
        assert_eq!(refreshes(&window), [false]);
    }

    #[test]
    fn it_fits() {
        let item = json!({"kind": "routes", "part": "devices", "id": "nA", "name": "long-name-".repeat(20),
            "routes": vec!["192.168.100.0/24"; 30]});
        let all = [part("devices", &["failed", "routes"]), part("a new list", &[])];
        let profile = profile();
        for (at, mut window) in Window::all(&[account(0)]) {
            *window.fake.answers.lock().unwrap() = vec![Ok(json!({"parts": all, "items": [item]}))];
            let mut screen = Screen::default();
            let mut draw = |ui: &mut Ui, cx: &mut Cx| _ = screen.ui(ui, cx, &profile, &mut false);
            window.settle(&mut draw);
            window.assert_readable(&at);
            window.walk(&at, &mut draw);
        }
    }
}
