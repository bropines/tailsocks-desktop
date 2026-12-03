//! A call with its state, and a text with a draft, for the settings.

use std::collections::HashMap;

use eframe::egui::Ui;
use serde_json::Value;
use tailsocks_backend::Call;

use crate::errors::Failure;
use crate::ui::{Cx, Job};

/// A call with its state for the screen.
#[derive(Default)]
pub struct Action {
    pub job: Option<Job>,
    pub error: Failure,
    /// Of the last call that worked.
    pub answer: Option<Value>,
}

impl Action {
    pub fn send(&mut self, ui: &Ui, cx: &Cx, call: Call) {
        self.error.clear();
        self.answer = None;
        self.job = Some(cx.call(ui, call));
    }

    /// Looks for the answer and says whether the call still runs.
    pub fn busy(&mut self) -> bool {
        if let Some(result) = self.job.as_ref().and_then(Job::take) {
            self.job = None;
            (self.answer, self.error) = match result {
                Ok(answer) => (Some(answer), Failure::default()),
                Err(error) => (None, Failure::from(error)),
            };
        }
        self.job.is_some()
    }
}

/// An [`Action`] for each account, by its ID. The account of a page can change
/// while a call runs, and then its answer is not about the new one.
#[derive(Default)]
pub struct Actions(HashMap<String, Action>);

impl Actions {
    pub fn of(&mut self, id: &str) -> &mut Action {
        self.0.entry(id.to_owned()).or_default()
    }

    /// Looks for the answers of all accounts. Call it once per frame.
    pub fn update(&mut self, cx: &Cx) {
        self.0.retain(|id, _| cx.view.snapshot.accounts.iter().any(|a| a.id == *id));
        self.0.values_mut().for_each(|action| _ = action.busy());
    }

    /// An answer will come for one of them.
    pub fn wait(&self) -> bool {
        self.0.values().any(|action| action.job.is_some())
    }
}

/// A text with a value from the snapshot. While the person edits it, a new
/// snapshot does not change it.
#[derive(Default)]
pub struct Field(Option<Draft>);

struct Draft {
    text: String,
    /// The value when the editing began.
    base: String,
}

impl Field {
    pub fn text<'a>(&'a self, current: &'a str) -> &'a str {
        self.0.as_ref().map_or(current, |d| &d.text)
    }

    pub fn typed(&mut self, current: &str, text: String) {
        let base = self.0.take().map_or_else(|| current.to_owned(), |d| d.base);
        self.0 = Some(Draft { text, base });
    }

    /// Call it once per frame. A draft ends when the person has left the field
    /// and has changed nothing, or when the snapshot has the new value.
    pub fn update(&mut self, current: &str, focused: bool) {
        if focused {
            let text = self.text(current).to_owned();
            self.typed(current, text);
        } else if self.0.as_ref().is_some_and(|d| d.text == d.base || d.text == current) {
            self.0 = None;
        }
    }

    /// What there is to save.
    pub fn change(&self, current: &str) -> Option<String> {
        let draft = self.0.as_ref()?;
        let text = draft.text.trim();
        (text != current && text != draft.base).then(|| text.to_owned())
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn a_snapshot_does_not_change_what_is_typed() {
        let mut f = Field::default();
        f.update("old", false);
        assert_eq!((f.text("other"), f.change("other")), ("other", None));

        // In the field, but nothing is typed yet.
        f.update("old", true);
        f.update("other", true);
        assert_eq!((f.text("other"), f.change("other")), ("old", None));
        f.update("other", false);
        assert_eq!(f.text("other"), "other");

        // Typed, also after leaving the field.
        f.update("old", true);
        f.typed("old", " new ".into());
        f.update("other", true);
        f.update("other", false);
        assert_eq!((f.text("other"), f.change("other")), (" new ", Some("new".into())));
        // Once the snapshot has it, the field follows the snapshots again.
        f.typed("other", "new".into());
        f.update("new", false);
        assert_eq!((f.text("later"), f.change("later")), ("later", None));

        // An empty text is a change.
        f.typed("old", String::new());
        assert_eq!(f.change("old"), Some(String::new()));
    }
}
