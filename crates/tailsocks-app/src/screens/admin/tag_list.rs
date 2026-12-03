//! The tags of the policy to choose from, below a field for tags, like
//! Android's `TagPicker` (`DeviceDialogs.kt`, a9dae8cc). The policy is only
//! read when the list is opened. A tag can always be typed as well.

use eframe::egui::{ScrollArea, Ui};
use tailsocks_backend::Call;
use tailsocks_backend::protocol::admin_policy_tags::Tags;

use super::super::device::now;
use super::super::settings::rows::{self, Words};
use super::asked::Asked;
use super::lists::tags;
use super::{policy, text};
use crate::design::{Tokens, Tone, parts};
use crate::ui::Cx;

/// How high the list is at most.
const HEIGHT: f32 = 160.0;

#[derive(Default)]
pub struct Picker {
    answer: Asked<Tags>,
    is_open: bool,
}

/// "server" and "tag:server" are the same.
fn whole(tag: &str) -> String {
    if tag.starts_with("tag:") { tag.to_owned() } else { format!("tag:{tag}") }
}

fn has(text: &str, tag: &str) -> bool {
    tags(text).iter().any(|typed| whole(typed) == tag)
}

/// The text with this tag or without it. Everything else that was typed stays.
fn turned(text: &str, tag: &str, on: bool) -> String {
    let mut all = tags(text);
    all.retain(|typed| whole(typed) != tag);
    if on {
        all.push(tag.to_owned());
    }
    all.join(", ")
}

impl Picker {
    /// Returns the text of the field after a click. `id` is another one for
    /// each field.
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, profile: &str, id: &str, typed: &str) -> Option<String> {
        let t = Tokens::new(cx.theme);
        self.answer.update(); // the list of the page notices errors about the profile
        let title = if self.is_open { "atags-close" } else { "atags-open" };
        // It can be closed at any time, but only opened with the layer.
        let blocked = rows::offline(cx).filter(|_| !self.is_open);
        let words = Words::new(cx, title, &["atags-info"]).blocked(blocked);
        let clicked = ui.push_id(("tags", id), |ui| rows::group(ui, cx, "", false, |group| group.link(words.row())));
        if clicked.inner.clicked() {
            *self = Picker { is_open: !self.is_open, ..Picker::default() };
            ui.ctx().request_repaint();
            return None;
        }
        if !self.is_open {
            return None;
        }
        if self.answer.is_new() {
            self.answer.ask(ui, cx, Call::AdminPolicyTags { profile: profile.to_owned() });
        }
        if self.answer.is_busy() {
            parts::waiting(ui, &cx.t("admin-loading"));
        }
        if self.answer.has_failed() {
            parts::status(ui, &t, Tone::Unknown, &cx.t("atags-unknown"));
        }
        self.answer.show_error(ui, &t, cx);
        let found = self.answer.data.as_ref()?;
        let ago = text::ago(cx.i18n, found.at, now());
        parts::hint(ui, &t, &cx.i18n.tf("atags-read", &[("ago", ago.into())]));
        if let Some(issue) = &found.issue {
            let words = policy::issue_text(cx.i18n, issue);
            parts::notice(ui, &t, Tone::Unknown, &cx.t("atags-unknown"), |ui| parts::hint(ui, &t, &words));
            return None;
        }
        if found.unclear {
            parts::status(ui, &t, Tone::Warn, &cx.t("atags-unclear"));
        } else if found.tags.is_empty() {
            parts::hint(ui, &t, &cx.t("atags-none"));
        }
        let mut new = None;
        let area = ScrollArea::vertical().id_salt(("tag list", id)).max_height(HEIGHT);
        area.auto_shrink([false, true]).show(ui, |ui| {
            ui.horizontal_wrapped(|ui| {
                for tag in &found.tags {
                    let mut on = has(typed, tag);
                    if ui.add(parts::checkbox(&t, &mut on, &text::short(tag))).changed() {
                        new = Some(turned(typed, tag, on));
                    }
                }
            });
        });
        if found.more > 0 {
            parts::hint(ui, &t, &cx.i18n.tf("atags-more", &[("count", found.more.into())]));
        }
        new
    }
}

#[cfg(test)]
mod tests {
    use serde_json::{Value, json, to_value};
    use tailsocks_backend::Error;

    use super::super::super::nodes::testing::{Window, account};
    use super::*;

    fn run(picker: &mut Picker, typed: &mut String, window: &mut Window, clicks: &[&str]) {
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            if let Some(new) = picker.ui(ui, cx, "p1", "test", typed) {
                *typed = new;
            }
        };
        window.settle(&mut draw);
        for click in clicks {
            window.click(click, &mut draw);
        }
    }

    fn window(answers: Vec<Result<Value, Error>>) -> Window {
        let mut window = Window::new(vec![account(0)]);
        window.size = eframe::egui::vec2(670.0, 600.0);
        *window.fake.answers.lock().unwrap() = answers;
        window
    }

    #[test]
    fn a_click_changes_only_this_tag_in_the_text() {
        assert!(has("web, tag:db", "tag:web") && !has("web2", "tag:web"));
        assert_eq!(turned("", "tag:web", true), "tag:web");
        assert_eq!(turned("my new, web", "tag:web", false), "my, new");
        assert_eq!(turned("web", "tag:web", true), "tag:web", "it is there once");
        assert_eq!(turned("odd!, x", "tag:web", true), "odd!, x, tag:web", "the layer checks what was typed");
    }

    #[test]
    fn the_policy_is_only_read_when_the_list_is_opened() {
        let answer = json!({"at": now(), "tags": ["tag:db", "tag:web"]});
        let mut window = window(vec![Ok(answer.clone()), Ok(answer)]);
        let (mut picker, mut typed) = (Picker::default(), "mine, web".to_owned());
        run(&mut picker, &mut typed, &mut window, &[]);
        assert!(window.fake.calls.lock().unwrap().is_empty());
        run(&mut picker, &mut typed, &mut window, &["Choose from the policy", "tag:db", "tag:web"]);
        assert_eq!(typed, "mine, tag:db");
        let calls: Vec<_> = window.fake.calls.lock().unwrap().iter().map(|c| to_value(c).unwrap()).collect();
        assert_eq!(calls, [json!({"method": "admin.policy_tags", "params": {"profile": "p1"}})]);
        run(&mut picker, &mut typed, &mut window, &["Close the list"]);
        assert!(!window.shows("tag:db") && typed == "mine, tag:db");
        run(&mut picker, &mut typed, &mut window, &["Choose from the policy"]);
        assert_eq!(window.fake.calls.lock().unwrap().len(), 2, "it is read again");
    }

    #[test]
    fn tags_that_are_not_known_are_not_no_tags() {
        let failed = Error { reason_code: String::new(), code: "admin_forbidden".into(), message: "status 403".into() };
        let issue = json!({"kind": "unclosed", "line": 3, "column": 1});
        for (answer, text) in [
            (Err(failed), "status 403"),
            (Ok(json!({"at": now(), "issue": issue})), "This bracket is not closed"),
            (Ok(json!({"at": now(), "unclear": true})), "Tags may be missing"),
        ] {
            let (mut window, mut typed) = (window(vec![answer]), String::new());
            run(&mut Picker { is_open: true, ..Picker::default() }, &mut typed, &mut window, &[]);
            assert!(window.shows(text) && !window.shows("defines no tags"), "{text}: {:?}", window.texts());
            assert_eq!(window.fake.calls.lock().unwrap().len(), 1, "{text}: it is not read again by itself");
        }
        let (mut none, mut typed) = (window(vec![Ok(json!({"at": now()}))]), String::new());
        run(&mut Picker { is_open: true, ..Picker::default() }, &mut typed, &mut none, &[]);
        assert!(none.shows("defines no tags"));
    }

    #[test]
    fn everything_fits() {
        let many: Vec<String> = (0..200).map(|n| format!("tag:{}{n}", "long-name-".repeat(9))).collect();
        let many = json!({"at": now(), "unclear": true, "tags": many, "more": 1234});
        let issue = json!({"at": now(), "issue": {"kind": "unclosed", "line": 3, "column": 1}});
        for answer in [many, issue] {
            for (at, mut window) in Window::all(&[account(0)]) {
                *window.fake.answers.lock().unwrap() = vec![Ok(answer.clone())];
                let mut picker = Picker { is_open: true, ..Picker::default() };
                window.walk(&at, &mut |ui, cx| _ = picker.ui(ui, cx, "p1", "test", ""));
            }
        }
    }
}
