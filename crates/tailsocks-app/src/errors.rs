//! Why something failed, in the user's language and in the original words.
//!
//! The protocol has stable codes, and only they have a text here. The words of
//! the layer and of tailscaled say more, so they are always shown too, as they
//! are. They are only drawn as text: names from the tailnet can be in them.

use eframe::egui::{Label, RichText, Ui};
use pinus_egui_kit::theme::Theme;
use tailsocks_backend::Error;

use crate::i18n::I18n;
use crate::ui::{Cx, error};

/// An empty one is no failure. It keeps the code, not its text, so it follows
/// a change of the language.
#[derive(Clone, Debug, Default, PartialEq)]
pub struct Failure {
    /// Empty for the app's own words, which need no other text.
    code: String,
    pub text: String,
    reason_code: String,
}

impl From<Error> for Failure {
    fn from(e: Error) -> Failure {
        Failure { code: e.code, text: e.message, reason_code: e.reason_code }
    }
}

impl From<String> for Failure {
    fn from(text: String) -> Failure {
        Failure { code: String::new(), text, reason_code: String::new() }
    }
}

impl Failure {
    pub fn is_empty(&self) -> bool {
        self.code.is_empty() && self.text.is_empty()
    }

    /// Whether it has this code.
    pub fn is(&self, code: &str) -> bool {
        self.code == code
    }

    pub fn clear(&mut self) {
        *self = Failure::default();
    }

    /// The text for the code, if it is known here.
    fn title(&self, i18n: &I18n) -> Option<String> {
        let managed = format!("managed-reason-{}", self.reason_code);
        if !self.reason_code.is_empty() {
            return i18n.has(&managed).then(|| i18n.t(&managed));
        }
        let id = format!("errors-{}", self.code);
        i18n.has(&id).then(|| i18n.t(&id))
    }

    /// For the end of a sentence that says what has failed. So it does not say
    /// again only that it failed.
    pub fn reason(&self, i18n: &I18n) -> String {
        match self.title(i18n) {
            Some(title) if self.text.is_empty() => title,
            Some(_) if self.code == "failed" && self.reason_code.is_empty() => self.text.clone(),
            Some(title) => format!("{title}\n{}", self.text),
            None if self.text.is_empty() => self.code.clone(),
            None => self.text.clone(),
        }
    }

    /// The text for the code, or else the original words, and then the original
    /// words if they say more. For places that draw them in their own way.
    pub fn texts(&self, i18n: &I18n) -> (String, String) {
        match self.title(i18n) {
            Some(title) => (title, self.text.clone()),
            None => (self.reason(i18n), String::new()),
        }
    }

    /// Shows nothing if there is no failure.
    pub fn show(&self, ui: &mut Ui, cx: &Cx) {
        self.draw(ui, cx.theme, cx.i18n);
    }

    /// The same without a screen.
    pub fn draw(&self, ui: &mut Ui, theme: &Theme, i18n: &I18n) {
        if self.is_empty() {
            return;
        }
        let Some(title) = self.title(i18n) else {
            return error(ui, theme, &self.reason(i18n));
        };
        error(ui, theme, &title);
        if !self.text.is_empty() {
            ui.add(Label::new(RichText::new(&self.text).weak()).wrap());
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn failure(code: &str, message: &str) -> Failure {
        Error { reason_code: String::new(), code: code.into(), message: message.into() }.into()
    }

    #[test]
    fn every_code_of_the_protocol_has_a_text() {
        let go = include_str!("../../../go/internal/protocol/protocol.go");
        let mut codes: Vec<_> = go
            .lines()
            .filter_map(|line| line.trim().strip_prefix("Code")?.split_once("= \"")?.1.split('"').next())
            .collect();
        assert_eq!(codes, ["bad_request", "protocol_mismatch", "not_found", "wrong_state", "failed"]);
        codes.push("client"); // the client's own
        for language in ["en", "ru"] {
            let i18n = I18n::new(Some(language));
            for code in &codes {
                let failure = failure(code, "tailscaled: the reason");
                let title = failure.title(&i18n).unwrap_or_else(|| panic!("{language}: {code}"));
                let first = if *code == "failed" { String::new() } else { format!("{title}\n") };
                assert_eq!(failure.reason(&i18n), first + "tailscaled: the reason");
            }
        }
    }

    #[test]
    fn what_is_not_known_keeps_its_own_words() {
        let i18n = I18n::new(Some("ru"));
        for code in ["", "new_code", "bad_request.x", "с пробелом", "failed\n"] {
            assert_eq!(failure(code, "the reason").reason(&i18n), "the reason", "{code:?}");
        }
        assert_eq!(failure("new_code", "").reason(&i18n), "new_code");
        assert_eq!(Failure::from("own words".to_owned()).reason(&i18n), "own words");
        assert!(Failure::default().is_empty() && Failure::default().reason(&i18n).is_empty());
        assert!(!failure("failed", "").is_empty() && !failure("", "x").is_empty());
    }

    /// What is really drawn, in order.
    #[test]
    fn shows_the_text_and_below_it_the_reason() {
        use eframe::egui::{Context, RawInput, Shape};

        let theme = pinus_egui_kit::platform::appearance::native_preset().theme(true);
        let drawn = |language: &str, failure: &Failure| -> Vec<String> {
            let i18n = I18n::new(Some(language));
            let mut out = Context::default().run_ui(RawInput::default(), |ui| failure.draw(ui, &theme, &i18n));
            out.textures_delta.clear(); // nothing is painted
            let text = |shape| if let Shape::Text(t) = shape { Some(t.galley.text().to_owned()) } else { None };
            out.shapes.into_iter().filter_map(|s| text(s.shape)).collect()
        };
        let known = failure("wrong_state", "not possible now: the reason");
        for language in ["en", "ru"] {
            let title = known.title(&I18n::new(Some(language))).unwrap();
            assert_eq!(drawn(language, &known), [title.as_str(), "not possible now: the reason"]);
            let texts = known.texts(&I18n::new(Some(language)));
            assert_eq!(texts, (title, "not possible now: the reason".into()));
        }
        let own = failure("new_code", "the reason").texts(&I18n::new(Some("ru")));
        assert_eq!(own, ("the reason".into(), String::new()));
        assert_eq!(drawn("ru", &failure("new_code", "the reason")), ["the reason"]);
        assert!(drawn("ru", &Failure::default()).is_empty());
    }
}
