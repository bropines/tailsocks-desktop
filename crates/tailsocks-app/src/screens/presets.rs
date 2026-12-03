//! Saved proxies for control servers: the list in the settings, and the choice
//! for a new account. The passwords stay in the layer.

use std::sync::{Arc, Mutex, MutexGuard};

use eframe::egui::{Button, Context, Id, TextEdit, Ui};
use serde_json::Value;
use tailsocks_backend::protocol::{ProxyPreset, ProxyPresets};
use tailsocks_backend::{Account, Call, Error, Link};

use super::control::has_address;
use super::page;
use super::settings::rows::{self, Words};
use crate::design::parts::Group;
use crate::design::{Tokens, Tone, parts};
use crate::errors::Failure;
use crate::ui::{Cx, Job};

/// The list. It is the same for all accounts, so it is kept in egui's memory.
/// It is only asked for where it is shown.
#[derive(Clone, Default)]
pub struct Presets(Arc<Mutex<State>>);

#[derive(Default)]
struct State {
    job: Option<Job>,
    list: Option<ProxyPresets>,
    error: Failure,
}

impl State {
    /// Every call answers with the whole list. An error keeps the old one.
    fn answered(&mut self, answer: Result<Value, Error>) {
        self.job = None;
        match answer.map_err(Failure::from).and_then(|v| serde_json::from_value(v).map_err(|e| e.to_string().into())) {
            Ok(list) => {
                self.list = Some(list);
                self.error.clear();
            }
            Err(e) => self.error = e,
        }
    }
}

impl Presets {
    pub fn of(ctx: &Context) -> Presets {
        ctx.data_mut(|d| d.get_temp_mut_or_default::<Presets>(Id::unique("proxy presets")).clone())
    }

    fn lock(&self) -> MutexGuard<'_, State> {
        self.0.lock().unwrap()
    }

    /// Looks for an answer and asks for the list if there is none. Returns the
    /// presets and whether a call runs.
    fn update(&self, ui: &Ui, cx: &Cx) -> (Vec<ProxyPreset>, bool) {
        let mut state = self.lock();
        if let Some(answer) = state.job.as_ref().and_then(Job::take) {
            state.answered(answer);
        }
        let connected = cx.view.link == Link::Connected;
        if connected && state.job.is_none() && state.list.is_none() && state.error.is_empty() {
            state.job = Some(cx.call(ui, Call::ProxyPresets {}));
        }
        let presets = state.list.as_ref().map(|list| list.presets.clone()).unwrap_or_default();
        (presets, state.job.is_some())
    }

    fn send(&self, ui: &Ui, cx: &Cx, call: Call) {
        let mut state = self.lock();
        state.error.clear();
        state.job = Some(cx.call(ui, call));
    }

    /// What went wrong, and a way to try again.
    fn errors(&self, ui: &mut Ui, cx: &Cx) {
        let mut state = self.lock();
        if let Some(list) = state.list.as_ref().filter(|list| !list.problem.is_empty()) {
            page::bad(ui, cx, &cx.t("setup-presets-problem"));
            page::hint(ui, cx, &list.problem);
        }
        state.error.show(ui, cx);
        if state.error.is_empty() && state.list.as_ref().is_none_or(|list| list.problem.is_empty()) {
            return;
        }
        if ui.add_enabled(state.job.is_none(), Button::new(cx.t("setup-presets-again"))).clicked() {
            state.list = None;
            state.error.clear();
        }
    }

    /// Lets the user choose one for a new account, or `None` to enter the
    /// proxy. Without presets there is nothing to choose. One that is gone
    /// stays chosen: the layer refuses it, and only the user takes something
    /// else. Otherwise the account would be added without a proxy.
    pub fn choose(&self, ui: &mut Ui, cx: &Cx, chosen: &mut Option<String>) {
        let (presets, _) = self.update(ui, cx);
        self.errors(ui, cx);
        if presets.is_empty() && chosen.is_none() {
            return;
        }
        let all = presets.iter().map(|preset| (Some(preset.id.clone()), title(preset)));
        let all: Vec<_> = std::iter::once((None, cx.t("setup-proxy-enter"))).chain(all).collect();
        if let Some(clicked) = parts::radios(ui, &Tokens::new(cx.theme), chosen, &all) {
            *chosen = clicked;
        }
    }
}

/// Two may have the same name, so the address is always there.
fn title(preset: &ProxyPreset) -> String {
    format!("{} ({})", preset.name, preset.proxy)
}

/// The list in the settings of an account.
#[derive(Default)]
pub struct Section {
    /// Only then the layer is asked for the list.
    open: bool,
    name: String,
    /// The ID of the preset that the user is asked about.
    deleting: Option<String>,
}

/// What was clicked in the list.
enum Clicked {
    Use(String),
    Remove(String),
    Save,
}

impl Section {
    /// `saved` is whether the fields show what the account has stored: a new
    /// preset is a copy of that. `usable` is for what changes the account.
    /// Returns the ID of the preset that it should use.
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account, saved: bool, usable: bool) -> Option<String> {
        let all = Presets::of(ui.ctx());
        let (presets, busy) = if self.open { all.update(ui, cx) } else { (Vec::new(), false) };
        if self.open {
            all.errors(ui, cx);
        }
        let clicked = rows::group(ui, cx, "", busy, |group| {
            let words = Words::new(cx, "setup-presets", &["setup-presets-hint", "control-restart-hint"]);
            let toggle = cx.t(if self.open { "control-presets-hide" } else { "control-presets-show" });
            if group.button(words.row(), &toggle).clicked() {
                (self.open, self.deleting) = (!self.open, None);
            }
            let mut clicked = None;
            for (n, preset) in presets.iter().enumerate() {
                // Two can be the same, but each row needs its own title.
                let name = title(preset);
                let again = presets[..n].iter().filter(|before| title(before) == name).count();
                let name = if again == 0 { name } else { format!("{name}, {}", again + 1) };
                clicked = self.row(group, cx, preset, name, usable).or(clicked);
            }
            if self.open && self.save_row(group, cx, saved && has_address(&account.options), usable) {
                clicked = Some(Clicked::Save);
            }
            clicked
        });
        match clicked? {
            Clicked::Use(preset) => return Some(preset),
            Clicked::Remove(preset) => {
                self.deleting = None;
                all.send(ui, cx, Call::RemoveProxyPreset { preset });
            }
            Clicked::Save => {
                let name = std::mem::take(&mut self.name).trim().to_owned();
                all.send(ui, cx, Call::SaveProxyPreset { id: account.id.clone(), name });
            }
        }
        None
    }

    /// A preset with its buttons. To delete it, the same row asks first.
    fn row(&mut self, group: &mut Group, cx: &Cx, preset: &ProxyPreset, name: String, usable: bool) -> Option<Clicked> {
        let (words, free) = (Words::named(name), cx.view.link == Link::Connected);
        if self.deleting.as_ref() == Some(&preset.id) {
            let words = words.state(Tone::Warn, cx.t("setup-preset-delete-ask"));
            let delete = cx.t("setup-preset-delete-now");
            let cancel = cx.t("settings-cancel");
            match rows::two_buttons(group, cx, words.row(), (&delete, free), (&cancel, true)) {
                Some(true) => return Some(Clicked::Remove(preset.id.clone())),
                Some(false) => self.deleting = None,
                None => {}
            }
            return None;
        }
        let (take, delete) = (cx.t("setup-preset-use"), cx.t("setup-preset-delete"));
        match rows::two_buttons(group, cx, words.row(), (&take, free && usable), (&delete, free)) {
            Some(true) => return Some(Clicked::Use(preset.id.clone())),
            Some(false) => self.deleting = Some(preset.id.clone()),
            None => {}
        }
        None
    }

    /// `can_copy` is whether there is something to copy. Returns whether to
    /// save it as a preset.
    fn save_row(&mut self, group: &mut Group, cx: &Cx, can_copy: bool, usable: bool) -> bool {
        let words = Words::new(cx, "control-presets-add", &["setup-preset-name"]);
        let why = (!can_copy).then(|| cx.t("setup-preset-save-first"));
        let words = words.blocked(rows::offline(cx).or(why));
        group.custom(words.row(), rows::FIELD, |ui| {
            rows::field(ui, cx, "control-presets-add", TextEdit::singleline(&mut self.name));
        });
        if !can_copy {
            return false;
        }
        let words = Words::new(cx, "control-presets-copy", &[]);
        let words = words.blocked(rows::offline(cx).or_else(|| (!usable).then(|| cx.t("app-working"))));
        group.button(words.row(), &cx.t("setup-preset-save")).clicked()
    }
}

#[cfg(test)]
mod tests {
    use serde_json::json;

    use super::*;

    #[test]
    fn an_error_keeps_the_list() {
        let mut state = State::default();
        state.answered(Ok(json!({"presets": [{"id": "p1", "name": "Work", "proxy": "http://me@proxy.lan:3128"}]})));
        let list = state.list.clone();
        assert_eq!(title(&list.as_ref().unwrap().presets[0]), "Work (http://me@proxy.lan:3128)");
        state.answered(Err(Error {
            reason_code: String::new(),
            code: "not_found".into(),
            message: "it is gone".into(),
        }));
        assert_eq!((&state.list, state.error.text.as_str()), (&list, "it is gone"));
        state.answered(Ok(json!({"presets": 1}))); // it cannot be read
        assert!(state.list == list && !state.error.is_empty());
        state.answered(Ok(json!({"presets": []})));
        assert!(state.list == Some(ProxyPresets::default()) && state.error.is_empty());
    }
}
