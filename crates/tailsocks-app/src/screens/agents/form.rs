//! What a token is for: its name, accounts and end.

use std::collections::BTreeSet;

use eframe::egui::Ui;
use tailsocks_backend::Call;
use tailsocks_backend::protocol::AgentToken;

use super::super::settings::rows::{self, FIELD, Words};
use super::{same, text_field, words};
use crate::design::Tone;
use crate::ui::Cx;

/// In the order of the layer: each one allows more.
pub const LEVELS: [&str; 4] = ["read", "ask", "normal", "full"];
const DAY: i64 = 24 * 60 * 60;
/// In seconds, and 0 is no end.
pub const LIFETIMES: [i64; 5] = [0, DAY, 7 * DAY, 30 * DAY, 90 * DAY];

pub struct Form {
    /// The token that changes, as it was when the form was opened.
    old: Option<AgentToken>,
    name: String,
    level: String,
    all: bool,
    accounts: BTreeSet<String>,
    /// `None` leaves the end as it is.
    lifetime: Option<i64>,
}

impl Default for Form {
    fn default() -> Form {
        let (name, level) = (String::new(), LEVELS[0].to_owned());
        Form { old: None, name, level, all: true, accounts: BTreeSet::new(), lifetime: Some(0) }
    }
}

pub enum Answer {
    Cancel,
    Send(Call),
    /// The token could do more, or for longer.
    Ask(Call),
}

impl Form {
    pub fn change(token: &AgentToken) -> Form {
        Form {
            old: Some(token.clone()),
            name: token.name.clone(),
            level: token.level.clone(),
            all: token.accounts.is_empty(),
            accounts: token.accounts.iter().cloned().collect(),
            lifetime: None,
        }
    }

    /// As if the user typed or chose it.
    #[cfg(test)]
    pub fn set_name(&mut self, name: &str) {
        self.name = name.to_owned();
    }

    #[cfg(test)]
    pub fn set_level(&mut self, level: &str) {
        self.level = level.to_owned();
    }

    #[cfg(test)]
    pub fn set_lifetime(&mut self, lifetime: Option<i64>) {
        self.lifetime = lifetime;
    }

    #[cfg(test)]
    pub fn choose(&mut self, accounts: &[&str]) {
        (self.all, self.accounts) = (false, accounts.iter().map(|id| (*id).to_owned()).collect());
    }

    pub fn is_about(&self, id: &str) -> bool {
        self.old.as_ref().is_some_and(|old| old.id == id)
    }

    pub fn name(&self) -> &str {
        self.old.as_ref().map_or(&self.name, |old| &old.name)
    }

    /// What it would send. `None` if nothing can be sent. An empty list means
    /// all accounts, so it is only there if the user has chosen that.
    pub fn call(&self) -> Option<Call> {
        let name = self.name.trim().to_owned();
        if name.is_empty() || (!self.all && self.accounts.is_empty()) {
            return None;
        }
        let accounts: Vec<_> = if self.all { vec![] } else { self.accounts.iter().cloned().collect() };
        let Some(old) = &self.old else {
            let (level, lifetime) = (self.level.clone(), self.lifetime.unwrap_or(0));
            let allow = level != LEVELS[0];
            return Some(Call::AgentsCreate { name, level, accounts, lifetime, allow });
        };
        let name = (name != old.name).then_some(name);
        let level = (self.level != old.level).then(|| self.level.clone());
        let mut before = old.accounts.clone();
        before.sort();
        let accounts = (accounts != before).then_some(accounts);
        let lifetime = self.lifetime;
        if name.is_none() && level.is_none() && accounts.is_none() && lifetime.is_none() {
            return None;
        }
        let allow = words::wider(old, level.as_deref(), accounts.as_deref(), lifetime);
        Some(Call::AgentsChange { id: old.id.clone(), rev: old.rev, name, level, accounts, lifetime, allow })
    }

    /// `tokens` are those of the layer now.
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, busy: bool, tokens: &[AgentToken]) -> Option<Answer> {
        let heading = if self.old.is_some() { "agents-change-title" } else { "agents-new" };
        rows::group(ui, cx, heading, busy, |group| {
            let words = Words::new(cx, "agents-name", &["agents-name-hint"]);
            group.custom(words.row(), FIELD, |ui| text_field(ui, cx, "agents-name", &mut self.name));
            let mut levels: Vec<_> = LEVELS.map(|id| (id.to_owned(), words::level(cx.i18n, id))).into();
            if !LEVELS.contains(&self.level.as_str()) {
                levels.insert(0, (self.level.clone(), words::level(cx.i18n, &self.level)));
            }
            let words = Words::new(
                cx,
                "agents-level",
                &[
                    "agents-level-read-hint",
                    "agents-level-ask-hint",
                    "agents-level-normal-hint",
                    "agents-level-full-hint",
                ],
            );
            if let Some(level) = group.choice(words.row(), &self.level, &levels) {
                self.level = level;
            }
            let mut all: Vec<_> =
                LIFETIMES.iter().map(|seconds| (Some(*seconds), words::lifetime(cx.i18n, *seconds))).collect();
            if self.old.is_some() {
                all.insert(0, (None, cx.t("agents-lifetime-same")));
            }
            let words = Words::new(cx, "agents-lifetime", &["agents-lifetime-hint"]);
            if let Some(lifetime) = group.choice(words.row(), &self.lifetime, &all) {
                self.lifetime = lifetime;
            }
            let words = Words::new(cx, "agents-all", &["agents-all-hint"]);
            group.switch(words.row(), &mut self.all);
        });
        if !self.all {
            self.accounts_ui(ui, cx, busy);
        }
        let changed = self.old.as_ref().is_some_and(|old| !tokens.iter().any(|now| same(now, &old.id, old.rev)));
        let call = self.call().filter(|_| !changed && rows::offline(cx).is_none());
        let mut answer = None;
        rows::group(ui, cx, "", busy, |group| {
            let (tone, line) = match () {
                () if changed => (Tone::Warn, cx.t("agents-changed")),
                () if !self.all && self.accounts.is_empty() => (Tone::Info, cx.t("agents-choose")),
                () => (Tone::Plain, String::new()),
            };
            let (title, save) = match self.old {
                Some(_) => ("agents-save", "settings-save"),
                None => ("agents-create", "agents-create-button"),
            };
            let words = Words::new(cx, title, &[]).state(tone, line);
            let cancel = cx.t("settings-cancel");
            match rows::two_buttons(group, cx, words.row(), (&cx.t(save), call.is_some()), (&cancel, true)) {
                Some(true) => {
                    answer = call.map(|call| match call {
                        Call::AgentsChange { allow: true, .. } | Call::AgentsCreate { allow: true, .. } => {
                            Answer::Ask(call)
                        }
                        call => Answer::Send(call),
                    });
                }
                Some(false) => answer = Some(Answer::Cancel),
                None => {}
            }
        });
        answer
    }

    fn accounts_ui(&mut self, ui: &mut Ui, cx: &Cx, busy: bool) {
        rows::group(ui, cx, "agents-accounts", busy, |group| {
            let mut titles: Vec<String> = Vec::new();
            for account in &cx.view.snapshot.accounts {
                // Two can have the same name, but each row needs its own.
                let twice = titles.contains(&account.name);
                let title = if twice { format!("{} ({})", account.name, account.id) } else { account.name.clone() };
                let mut on = self.accounts.contains(&account.id);
                if group.switch(Words::named(title).row(), &mut on).clicked() {
                    match on {
                        true => self.accounts.insert(account.id.clone()),
                        false => self.accounts.remove(&account.id),
                    };
                }
                titles.push(account.name.clone());
            }
        });
    }
}
