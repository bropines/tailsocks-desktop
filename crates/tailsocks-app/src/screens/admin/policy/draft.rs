//! The text that is edited, and the server's version that it was made from.
//! Nothing here draws.

use std::mem::{replace, take};

use tailsocks_backend::protocol::admin_policy::{Lint, Merged, Policy, PolicyParams, Range, Review, fits};

/// How many steps can be undone, and how long all of their texts can be.
const STEPS: usize = 50;
const STEPS_SIZE: usize = 8 << 20;

#[derive(Default)]
pub struct Draft {
    /// What the text was made from.
    base: Option<Policy>,
    pub text: String,
    /// The server has this other version. The text must not replace it.
    newer: Option<Policy>,
    /// The lines of the base that both have changed, after a merge.
    pub conflicts: Vec<Range>,
    /// This and the review are only for exactly this text.
    pub lint: Option<Lint>,
    review: Option<Review>,
    too_large: bool,
    /// Another one for each text.
    pub edit: u64,
    /// The text has another base now, so an undo must not bring back one that
    /// was made from the old one.
    pub replaced: bool,
    /// The texts before and after this one, from any editor, and all made from
    /// the same base. Typing without another step in between is one step.
    undo: Vec<String>,
    redo: Vec<String>,
    typing: bool,
    /// The text of the last step, unless somebody is typing.
    last: String,
}

impl Draft {
    /// A whole new text from a form, as one step.
    pub fn step(&mut self, text: String) {
        if text != self.text && self.base.is_some() {
            self.undo.push(replace(&mut self.text, text));
            self.redo.clear();
            self.moved();
        }
    }

    /// Go one step back or forward. They can't if there is none.
    pub fn undo(&mut self) {
        if let Some(text) = self.undo.pop() {
            self.redo.push(replace(&mut self.text, text));
            self.moved();
        }
    }

    pub fn redo(&mut self) {
        if let Some(text) = self.redo.pop() {
            self.undo.push(replace(&mut self.text, text));
            self.moved();
        }
    }

    pub fn can_undo(&self) -> bool {
        !self.undo.is_empty()
    }

    pub fn can_redo(&self) -> bool {
        !self.redo.is_empty()
    }

    /// There is another text, but not from typing. The field's own undo knows
    /// nothing about it.
    fn moved(&mut self) {
        self.replaced = true;
        self.settle();
        self.changed();
    }

    /// What is typed after this is another step.
    pub fn settle(&mut self) {
        (self.typing, self.last) = (false, self.text.clone());
        let mut size = 0;
        let keep = |text: &&String| {
            size += text.len();
            size <= STEPS_SIZE
        };
        let kept = self.undo.iter().rev().take(STEPS).take_while(keep).count();
        self.undo.drain(..self.undo.len() - kept);
    }
    pub fn base(&self) -> Option<&Policy> {
        self.base.as_ref()
    }

    pub fn newer(&self) -> Option<&Policy> {
        self.newer.as_ref()
    }

    pub fn review(&self) -> Option<&Review> {
        self.review.as_ref()
    }

    pub fn too_large(&self) -> bool {
        self.too_large
    }

    pub fn is_changed(&self) -> bool {
        self.base.as_ref().is_some_and(|base| base.text != self.text)
    }

    /// Somebody has typed. Call it after each change of the text.
    pub fn edited(&mut self) {
        if !replace(&mut self.typing, true) && self.base.is_some() {
            self.undo.push(take(&mut self.last));
        }
        self.redo.clear();
        self.changed();
    }

    /// Nothing that was said about another text is true for this one.
    fn changed(&mut self) {
        self.edit += 1;
        self.too_large = !fits(&self.text);
        (self.lint, self.review) = (None, None);
        self.conflicts.clear();
    }

    /// What was reviewed may be different on the server now.
    pub fn forget_review(&mut self) {
        self.review = None;
    }

    fn adopt(&mut self, base: Policy, text: String) {
        (self.base, self.text, self.newer) = (Some(base), text, None);
        // A step back would lead to a text that was made from the old base.
        (self.undo, self.redo) = (Vec::new(), Vec::new());
        self.moved();
    }

    /// The server has this version. It never takes away a changed text, and a
    /// changed text never gets a base that it was not made from.
    pub fn arrived(&mut self, policy: Policy) {
        if self.base.as_ref().is_some_and(|base| base.rev == policy.rev) {
            (self.base, self.newer) = (Some(policy), None);
        } else if self.is_changed() && self.text != policy.text {
            self.review = None;
            self.conflicts.clear();
            self.newer = Some(policy);
        } else {
            let text = policy.text.clone();
            self.adopt(policy, text);
        }
    }

    pub fn reviewed(&mut self, mut review: Review) {
        match review.newer.take() {
            Some(newer) => self.arrived(newer),
            None => self.review = Some(review),
        }
    }

    /// Only after the user's yes: the changed text is gone then.
    pub fn take_server(&mut self) {
        if let Some(policy) = self.newer.take().or_else(|| self.base.clone()) {
            let text = policy.text.clone();
            self.adopt(policy, text);
        }
    }

    pub fn merged(&mut self, merged: Merged) {
        if !merged.conflicts.is_empty() {
            self.conflicts = merged.conflicts;
        } else if let Some(newer) = self.newer.take() {
            self.adopt(newer, merged.text);
        }
    }

    fn params(&self, profile: &str) -> PolicyParams {
        PolicyParams { profile: profile.to_owned(), text: self.text.clone(), ..PolicyParams::default() }
    }

    /// The text, if it is there and can be sent.
    pub fn sendable(&self) -> Option<&str> {
        self.base.as_ref().filter(|_| !self.too_large).map(|_| self.text.as_str())
    }

    /// This and the next two are only there if they can be sent.
    pub fn for_lint(&self, profile: &str) -> Option<PolicyParams> {
        (self.base.is_some() && !self.too_large).then(|| self.params(profile))
    }

    pub fn for_review(&self, profile: &str) -> Option<PolicyParams> {
        let base = self.base.as_ref().filter(|_| self.can_review())?;
        Some(PolicyParams { rev: base.rev.clone(), ..self.params(profile) })
    }

    pub fn can_review(&self) -> bool {
        self.is_changed() && !self.too_large && self.newer.is_none()
    }

    pub fn for_merge(&self, profile: &str) -> Option<PolicyParams> {
        let (base, newer) = (self.base.as_ref()?, self.newer.as_ref().filter(|_| !self.too_large)?);
        Some(PolicyParams { rev: base.rev.clone(), new: newer.rev.clone(), ..self.params(profile) })
    }

    /// What can be saved: the review of exactly this text.
    pub fn to_save(&self) -> Option<&str> {
        let review = self.review.as_ref().filter(|_| self.newer.is_none())?;
        Some(review.review.as_str()).filter(|token| !token.is_empty())
    }
}

/// The index of the character at a line and column, which start at 1.
pub fn position(text: &str, line: i64, column: i64) -> usize {
    let (line, column) = (usize::try_from(line).unwrap_or(1).max(1), usize::try_from(column).unwrap_or(1).max(1));
    let mut lines = text.split_inclusive('\n');
    let before: usize = lines.by_ref().take(line - 1).map(|line| line.chars().count()).sum();
    let length = lines.next().map_or(0, |line| line.trim_end_matches(['\n', '\r']).chars().count());
    before + (column - 1).min(length)
}

#[cfg(test)]
mod tests {
    use tailsocks_backend::protocol::admin_policy::MAX;

    use super::*;

    fn version(text: &str, rev: &str) -> Policy {
        Policy { text: text.into(), rev: rev.into(), ..Policy::default() }
    }

    fn changed() -> Draft {
        let mut draft = Draft::default();
        draft.arrived(version("{}", "r1"));
        draft.text = "{ }".into();
        draft.edited();
        draft
    }

    fn token(token: &str) -> Review {
        Review { review: token.into(), ..Review::default() }
    }

    #[test]
    fn a_changed_text_is_kept_and_never_replaces_a_newer_version() {
        let mut draft = changed();
        draft.reviewed(token("t"));
        assert_eq!(draft.to_save(), Some("t"));
        draft.reviewed(Review { newer: Some(version("[]", "r2")), ..Review::default() });
        assert!(draft.text == "{ }" && draft.newer().is_some_and(|newer| newer.text == "[]"));
        assert!(draft.to_save().is_none() && draft.for_review("p").is_none(), "only its own base counts");
        draft.reviewed(token("late"));
        assert!(draft.to_save().is_none(), "a late review is for the old version");
        let merge = draft.for_merge("p").unwrap();
        assert_eq!((merge.rev.as_str(), merge.new.as_str()), ("r1", "r2"));

        draft.merged(Merged { conflicts: vec![Range { first: 1, last: 2 }], ..Merged::default() });
        assert!(draft.text == "{ }" && draft.conflicts.len() == 1 && draft.for_review("p").is_none());
        draft.replaced = false;
        draft.merged(Merged { text: "both".into(), ..Merged::default() });
        assert!(draft.replaced && draft.newer().is_none() && draft.text == "both");
        assert!(draft.to_save().is_none() && draft.for_review("p").is_some_and(|p| p.rev == "r2"));
    }

    #[test]
    fn without_changes_the_new_version_is_taken() {
        let mut draft = Draft::default();
        assert!(draft.for_lint("p").is_none() && draft.for_review("p").is_none());
        draft.arrived(version("{}", "r1"));
        assert!(draft.for_lint("p").is_some() && draft.for_review("p").is_none(), "there is no change");
        draft.arrived(version("[]", "r2"));
        assert!(draft.text == "[]" && draft.newer().is_none());

        // After a save the server has this text.
        let mut draft = changed();
        draft.arrived(version("{ }", "r2"));
        assert!(!draft.is_changed() && draft.newer().is_none());
        // Somebody else has undone their change.
        let mut draft = changed();
        draft.arrived(version("[]", "r2"));
        draft.arrived(version("{}", "r1"));
        assert!(draft.is_changed() && draft.newer().is_none() && draft.for_review("p").is_some());

        let mut draft = changed();
        draft.take_server();
        assert_eq!(draft.text, "{}");
        let mut draft = changed();
        draft.arrived(version("[]", "r2"));
        draft.take_server();
        assert!(draft.text == "[]" && draft.newer().is_none() && draft.replaced);
    }

    #[test]
    fn any_edit_ends_the_review() {
        let mut draft = changed();
        draft.lint = Some(Lint::default());
        draft.reviewed(token("t"));
        let edit = draft.edit;
        draft.edited();
        assert!(draft.to_save().is_none() && draft.lint.is_none() && draft.edit != edit);
        draft.reviewed(token(""));
        assert!(draft.review().is_some() && draft.to_save().is_none());
    }

    #[test]
    fn a_text_that_is_too_large_is_never_sent() {
        let mut draft = changed();
        draft.text = "\n".repeat(MAX / 2);
        draft.edited();
        assert!(draft.too_large() && draft.for_lint("p").is_none() && draft.for_review("p").is_none());
        draft.arrived(version("[]", "r2"));
        assert!(draft.newer().is_some() && draft.for_merge("p").is_none());
    }

    #[test]
    fn all_editors_have_the_same_steps() {
        let mut draft = Draft::default();
        draft.step("nothing".into());
        assert!(draft.text.is_empty() && !draft.can_undo(), "there is no base");
        draft.arrived(version("0", "r1"));
        assert!(!draft.can_undo() && !draft.can_redo());
        for typed in ["01", "012"] {
            draft.text = typed.into();
            draft.edited();
        }
        draft.reviewed(token("t"));
        draft.replaced = false;
        let edit = draft.edit;
        draft.step("form".into());
        assert!(draft.to_save().is_none() && draft.edit != edit && draft.replaced, "it needs another review");
        draft.step("form".into()); // the same is no step
        draft.text = "form!".into();
        draft.edited();
        let mut seen = Vec::new();
        while draft.can_undo() {
            let edit = draft.edit;
            draft.undo();
            assert!(draft.edit != edit);
            seen.push(draft.text.clone());
        }
        assert_eq!(seen, ["form", "012", "0"]);
        assert!(!draft.is_changed());
        draft.undo();
        assert_eq!(draft.text, "0");
        draft.redo();
        draft.redo();
        assert_eq!(draft.text, "form");
        draft.undo();
        draft.text = "other".into();
        draft.edited();
        assert!(!draft.can_redo(), "it would lose what was typed");
        draft.undo();
        assert_eq!(draft.text, "012");
        draft.redo();
        assert_eq!(draft.text, "other");
    }

    #[test]
    fn no_step_leads_back_to_another_base() {
        let mut draft = changed();
        draft.step("mine".into());
        draft.undo();
        draft.arrived(version("{}", "r1"));
        assert!(draft.can_undo() && draft.can_redo(), "it is the same version");
        draft.arrived(version("[]", "r2"));
        draft.merged(Merged { text: "both".into(), ..Merged::default() });
        assert!(draft.text == "both" && !draft.can_undo() && !draft.can_redo());
        draft.step("mine".into());
        draft.take_server();
        assert!(draft.text == "[]" && !draft.can_undo() && !draft.can_redo());
    }

    #[test]
    fn old_steps_are_forgotten() {
        let mut draft = changed();
        for n in 0..2 * STEPS {
            draft.step(n.to_string());
        }
        assert_eq!(draft.undo.len(), STEPS);
        for n in 0..4 {
            draft.step(n.to_string().repeat(STEPS_SIZE / 2 - 100));
        }
        assert_eq!(draft.undo.len(), 2, "together they are too long");
    }

    #[test]
    fn finds_a_place_by_characters() {
        let text = "яб\r\nвг\n";
        let places = [(1, 1, 0), (1, 2, 1), (1, 99, 2), (2, 1, 4), (2, 2, 5), (2, 9, 6), (3, 1, 7), (99, 9, 7)];
        for (line, column, index) in places.into_iter().chain([(0, 0, 0), (-5, -5, 0)]) {
            assert_eq!(position(text, line, column), index, "{line}:{column}");
        }
    }
}
