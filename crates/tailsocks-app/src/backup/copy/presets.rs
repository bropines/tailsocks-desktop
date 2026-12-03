//! The saved proxies in a backup. Their passwords never get here: the layer
//! shows none, and imports all of them in one step or none.

use tailsocks_backend::protocol::backup::{BackupPreset, BackupPresets};

use super::restore::Opened;

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Action {
    Add,
    /// Only if the user wants that. Otherwise the one that is here stays.
    Replace,
    /// It is here already, perhaps with another name.
    Same,
    /// It is not clear which one it would replace.
    Several,
    /// Not known, or something that only a newer layer knows.
    Unknown,
}

pub fn action(preset: &BackupPreset) -> Action {
    match preset.action.as_str() {
        "add" => Action::Add,
        "replace" => Action::Replace,
        "same" => Action::Same,
        "several" => Action::Several,
        _ => Action::Unknown,
    }
}

/// What the question is about. If anything of it changes, it closes.
#[derive(Clone, Debug, PartialEq)]
pub struct Choice {
    plan: String,
    /// Places in the file.
    pub replace: Vec<usize>,
    /// How many there are that need no answer.
    pub add: usize,
}

impl Choice {
    /// There is no plan, or nothing would change.
    pub fn is_empty(&self) -> bool {
        self.plan.is_empty() || self.replace.is_empty() && self.add == 0
    }

    /// The file is added when it is read again.
    pub fn call(self, opened: &Opened) -> BackupPresets {
        BackupPresets {
            data: String::new(),
            password: opened.password().to_owned(),
            hash: opened.contents.hash.clone(),
            plan: self.plan,
            replace: self.replace,
        }
    }
}

impl Opened {
    /// They are restored like the accounts, and have the place after them.
    pub fn presets_place(&self) -> usize {
        self.contents.accounts.len()
    }

    /// Something of them can be imported, or that is not known.
    pub fn has_presets_to_import(&self) -> bool {
        let presets = &self.contents.proxy_presets;
        presets.iter().any(|preset| !matches!(action(preset), Action::Same | Action::Several))
    }

    pub fn replaces(&self, n: usize) -> bool {
        self.is_allowed_in(&self.contents.proxy_presets_plan, &n.to_string())
    }

    pub fn replace(&mut self, n: usize, yes: bool) {
        self.allow_in(self.contents.proxy_presets_plan.clone(), &n.to_string(), yes);
    }

    pub fn presets_choice(&self) -> Choice {
        let presets = self.contents.proxy_presets.iter().enumerate();
        let replace = presets.filter(|(n, preset)| action(preset) == Action::Replace && self.replaces(*n));
        let add = self.contents.proxy_presets.iter().filter(|preset| action(preset) == Action::Add).count();
        let plan = self.contents.proxy_presets_plan.clone();
        Choice { plan, replace: replace.map(|(n, _)| n).collect(), add }
    }
}

#[cfg(test)]
mod tests {
    use serde_json::json;

    use super::super::restore::testing::opened;
    use super::*;

    /// A yes is only for its plan, and nothing else can be replaced.
    #[test]
    fn only_what_was_chosen_is_replaced() {
        let preset = |action: &str| json!({ "name": "a", "proxy": "socks5://a.lan:1", "action": action });
        let all = ["add", "replace", "same", "several", "later", "replace"].map(preset);
        let contents = |plan: &str| {
            json!({ "hash": "h", "app_version": "1", "app": {}, "accounts": [], "proxy_presets": all,
                "proxy_presets_plan": plan })
        };
        let mut opened = opened("f".into(), contents("p1"));
        let choice = |plan: &str, replace: &[usize]| Choice { plan: plan.into(), replace: replace.into(), add: 1 };
        assert_eq!(opened.presets_choice(), choice("p1", &[]));
        for n in 0..all.len() {
            opened.replace(n, true);
        }
        assert_eq!(opened.presets_choice(), choice("p1", &[1, 5]));
        opened.replace(5, false);
        assert_eq!(opened.presets_choice().call(&opened).replace, [1]);
        opened.contents = serde_json::from_value(contents("p2")).unwrap();
        assert_eq!(opened.presets_choice(), choice("p2", &[]));
        opened.contents = serde_json::from_value(contents("")).unwrap();
        assert!(opened.presets_choice().is_empty(), "there is no plan");
        assert!(!choice("p", &[]).is_empty() && Choice { add: 0, ..choice("p", &[]) }.is_empty());
    }

    /// The file stays open for them, and only for what can still be done.
    #[test]
    fn the_file_is_done_only_with_its_presets() {
        for (action, waits) in [("add", true), ("replace", true), ("", true), ("same", false), ("several", false)] {
            let mut opened = opened(
                "f".into(),
                json!({ "hash": "h", "app_version": "1", "app": {},
                    "accounts": [{ "name": "Home", "plan": "p", "changes": [] }],
                    "proxy_presets": [{ "name": "a", "proxy": "socks5://a.lan:1", "action": action }] }),
            );
            assert_eq!((opened.presets_place(), opened.set_done(0)), (1, !waits), "{action:?}");
            assert!(opened.set_done(1), "{action:?}");
        }
    }
}
