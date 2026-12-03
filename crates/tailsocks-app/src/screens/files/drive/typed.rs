//! A path that the user types. It begins at the share that is open, and only
//! goes down from there. Android's `core/TaildrivePath.kt` (a9dae8cc) also
//! takes addresses, other devices and paths of Explorer.

use eframe::egui::{Key, TextEdit, Ui};

use super::super::super::page;
use crate::design::{Tokens, Tone, parts};
use crate::ui::Cx;

/// The same as in `go/internal/taildrive/names.go`, which checks it again.
const LONGEST: usize = 1024;

#[derive(Default)]
pub(super) struct Typed {
    text: String,
    /// The path that is open. With another one the field begins again.
    of: Vec<String>,
    problem: Option<&'static str>,
}

/// The names in a path, or the message that says why it cannot be opened.
/// Nothing in it is changed or left out but the "/" at its end.
fn parse(text: &str) -> Result<Vec<String>, &'static str> {
    let drive = |text: &str| {
        let mut chars = text.chars();
        chars.next().is_some_and(|c| c.is_ascii_alphabetic())
            && chars.next() == Some(':')
            && matches!(chars.next(), None | Some('/' | '\\'))
    };
    if text.starts_with(['/', '\\']) || text == "~" || text.starts_with("~/") || drive(text) {
        return Err("xfer-path-local");
    }
    let text = text.strip_suffix('/').unwrap_or(text);
    let first = text.split('/').next().unwrap_or_default();
    if text.contains("://") || first.ends_with(':') {
        return Err("xfer-path-url");
    }
    if text.is_empty() {
        return Ok(Vec::new());
    }
    let names: Vec<String> = text.split('/').map(str::to_owned).collect();
    if names.iter().any(|name| name == "." || name == "..") {
        return Err("xfer-path-up");
    }
    let usable = |name: &String| {
        !name.is_empty() && name.len() <= LONGEST && !name.ends_with('.') && !name.contains(char::is_control)
    };
    if names.iter().all(usable) { Ok(names) } else { Err("xfer-path-name") }
}

impl Typed {
    /// The next network may be another one.
    pub(super) fn forget(&mut self) {
        *self = Typed::default();
    }

    /// `path` is open, and at least a share. Returns the path to open.
    pub(super) fn ui(&mut self, ui: &mut Ui, cx: &Cx, t: &Tokens, path: &[String], can: bool) -> Option<Vec<String>> {
        let share = path.get(..2)?;
        if self.of != path {
            *self = Typed { text: path[2..].join("/"), of: path.to_vec(), problem: None };
        }
        let (label, go) = (cx.t("xfer-path"), cx.t("xfer-path-go"));
        let mut asked = false;
        let button = |ui: &mut Ui| {
            parts::info(ui, t, cx.i18n, &label, &cx.t("xfer-path-info"));
            asked = ui.add_enabled(can, parts::button(t, &go, false)).clicked();
        };
        let mut entered = false;
        page::row(ui, button, |ui| {
            let field = TextEdit::singleline(&mut self.text).hint_text(label.as_str());
            let field = ui.add(field.desired_width(f32::INFINITY)).accessible_name(label.as_str());
            if field.changed() {
                self.problem = None;
            }
            entered = field.lost_focus() && ui.input(|i| i.key_pressed(Key::Enter));
        });
        let mut found = None;
        if (asked || entered) && can {
            match parse(&self.text) {
                Ok(names) => found = Some(share.iter().cloned().chain(names).collect()),
                Err(why) => self.problem = Some(why),
            }
        }
        if let Some(why) = self.problem {
            parts::status(ui, t, Tone::Bad, &cx.t(why));
        }
        found
    }
}

#[cfg(test)]
mod tests {
    use eframe::egui::{Event, Modifiers};
    use serde_json::{Value, json};
    use tailsocks_backend::Account;
    use tailsocks_backend::protocol::Drive;

    use super::super::super::super::nodes::testing::{Window, account};
    use super::super::{Place, Screen};
    use super::*;

    #[test]
    fn only_goes_down_from_the_share() {
        let names = |text: &str| parse(text).map(|names| names.join("|"));
        for (text, all) in [
            ("", ""),
            ("a", "a"),
            ("a/b c/", "a|b c"),
            ("2026/Фото 👋/a:b", "2026|Фото 👋|a:b"),
            (" a ", " a "),
            (r"a\b", r"a\b"),
            (".hidden/..a/~", ".hidden|..a|~"),
            ("50%2F..%2F", "50%2F..%2F"), // it is not decoded
        ] {
            assert_eq!(names(text).as_deref(), Ok(all), "{text:?}");
        }
        for (why, all) in [
            ("xfer-path-up", &["..", "../secret", "a/../b", "a/..", ".", "a/./b", "a/../../.."][..]),
            ("xfer-path-local", &["/etc/passwd", "/", "~", "~/a", r"C:\a", "C:/a", "c:", r"\\server\a", "//server/a"]),
            (
                "xfer-path-url",
                &["http://100.100.100.100:8080/a", "file:/etc", "file:///a", "smb://b", "dav:", "x/ftp://a"],
            ),
            ("xfer-path-name", &["a//b", "a/b//", "a.", "a/...", "a\n", "a\0b", "a/\u{7f}"]),
        ] {
            for text in all {
                assert_eq!(names(text), Err(why), "{text:?}");
            }
        }
        assert_eq!(names(&"a".repeat(LONGEST + 1)), Err("xfer-path-name"));
        assert!(parse(&"a".repeat(LONGEST)).is_ok());
    }

    /// What was asked for since the last time.
    fn paths(window: &Window) -> Vec<Value> {
        let calls = window.fake.calls.lock().unwrap().drain(..).collect::<Vec<_>>();
        calls.iter().map(|call| serde_json::to_value(call).unwrap()["params"]["path"].take()).collect()
    }

    #[test]
    fn opens_what_is_typed_only_after_a_click_or_enter_and_says_why_not() {
        let mut window = Window::new(vec![Account { drive: Some(Drive::default()), ..account(0) }]);
        window.size = eframe::egui::vec2(500.0, 1200.0);
        let path = ["nas", "docs", "old"].map(str::to_owned).to_vec();
        let place = Place { account: "a1".into(), node: "self".into(), path, after: None };
        let mut screen = Screen { open: true, place, ..Screen::default() };
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
        let answer = |list: Value| window.fake.answers.lock().unwrap().push(Ok(list));
        answer(json!({"entries": []}));
        window.settle(&mut draw);
        paths(&window);
        assert!(window.shows("old"), "{:?}", window.texts());

        let write = |window: &mut Window, text: &str, draw: &mut dyn FnMut(&mut Ui, &mut Cx)| {
            window.click_named("Path in this shared folder", draw);
            let key = |key, modifiers| Event::Key { key, physical_key: None, pressed: true, repeat: false, modifiers };
            window.frame(vec![key(Key::A, Modifiers::COMMAND)], draw);
            window.frame(vec![Event::Text(text.into())], draw);
            window.settle(draw);
        };
        write(&mut window, "../secret", &mut draw);
        assert!(paths(&window).is_empty(), "nothing is asked while typing");
        window.click("Go", &mut draw);
        assert!(paths(&window).is_empty() && window.shows("cannot lead up"), "{:?}", window.texts());

        write(&mut window, "2026/a b", &mut draw);
        assert!(!window.shows("cannot lead up"), "{:?}", window.texts());
        let problem = json!({"entries": [], "problem": "not_folder", "reason": "this is a file"});
        window.fake.answers.lock().unwrap().push(Ok(problem));
        window.click("Go", &mut draw);
        assert_eq!(paths(&window), [json!(["nas", "docs", "2026", "a b"])], "from the share, not from the folder");
        assert!(window.shows("This is a file, not a folder") && !window.shows("empty"), "{:?}", window.texts());

        write(&mut window, "new", &mut draw);
        window.fake.answers.lock().unwrap().push(Ok(json!({"entries": []})));
        let key = Event::Key {
            key: Key::Enter,
            physical_key: None,
            pressed: true,
            repeat: false,
            modifiers: Modifiers::NONE,
        };
        window.frame(vec![key], &mut draw);
        window.settle(&mut draw);
        assert_eq!(paths(&window), [json!(["nas", "docs", "new"])]);
    }

    #[test]
    fn there_is_no_field_outside_a_share() {
        for path in [&[][..], &["nas".to_owned()]] {
            let mut window = Window::new(vec![Account { drive: Some(Drive::default()), ..account(0) }]);
            let place = Place { account: "a1".into(), node: "self".into(), path: path.to_vec(), after: None };
            let mut screen = Screen { open: true, place, ..Screen::default() };
            let list = json!({"entries": [{"name": "nas", "folder": true, "size": -1}]});
            window.fake.answers.lock().unwrap().push(Ok(list));
            window.settle(&mut |ui, cx| screen.ui(ui, cx));
            assert!(window.shows("nas") && !window.hears("Path in this shared folder"), "{path:?}");
        }
    }
}
