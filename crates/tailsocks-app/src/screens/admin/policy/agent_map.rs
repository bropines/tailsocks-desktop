//! The policy and a map of the tailnet as a text for an AI agent (F138). It
//! goes nowhere by itself: the person reads exactly this text, and then copies
//! it or saves it as a file. What is shown for one tailnet is never shown for
//! another one, because each has its own page.

use std::path::PathBuf;

use eframe::egui::{Context, ScrollArea, TextEdit, TextStyle, Ui};
use tailsocks_backend::Call;
use tailsocks_backend::protocol::admin::Profile;
use tailsocks_backend::protocol::admin_policy::{Policy, fits};
use tailsocks_backend::protocol::admin_policy_reach::{Map, MapParams};

use super::super::super::settings::rows::{self, Words};
use super::super::text;
use super::asked::Asked;
use super::pick;
use crate::backup::file;
use crate::design::{Tokens, Tone, parts};
use crate::system::{Pick, Picked, System, Task};
use crate::ui::Cx;

const NAME: &str = "tailnet-map.md";

/// How logins and addresses are written. The first one hides them.
const SHOW: [(&str, &str); 3] = [("", "agentmap-hide"), ("replace", "agentmap-replace"), ("real", "agentmap-real")];

enum Saving {
    Choosing(Task<Picked>, String),
    Writing(Task<Result<PathBuf, String>>),
}

enum Saved {
    Yes(PathBuf),
    NoDialog,
    No(String),
}

#[derive(Default)]
pub struct Page {
    pub system: System,
    /// Without the profile and its policy, which are added when it is sent.
    choices: MapParams,
    /// What an answer is about: the version of the policy, and the choices.
    map: Asked<(String, MapParams), Map>,
    saving: Option<Saving>,
    saved: Option<Saved>,
}

impl Page {
    /// Nothing that was read before is certain. The choices stay.
    pub fn forget(&mut self) {
        self.map.forget();
        self.saved = None;
    }

    /// Call it in each frame. Returns whether the profile has to be looked at
    /// again.
    pub fn update(&mut self, ctx: &Context) -> bool {
        match self.saving.take() {
            None => {}
            Some(Saving::Choosing(task, content)) => match task.take() {
                None => self.saving = Some(Saving::Choosing(task, content)),
                Some(Picked::Canceled) => {}
                Some(Picked::NoDialog) => self.saved = Some(Saved::NoDialog),
                Some(Picked::Paths(paths)) => {
                    let write = |path: PathBuf| {
                        move || file::save(&path, content).map_err(|e| format!("{}: {e}", path.display()))
                    };
                    self.saving = paths.into_iter().next().map(|path| Saving::Writing(Task::run(ctx, write(path))));
                }
            },
            Some(Saving::Writing(task)) => match task.take() {
                None => self.saving = Some(Saving::Writing(task)),
                Some(Ok(path)) => self.saved = Some(Saved::Yes(path)),
                Some(Err(why)) => self.saved = Some(Saved::No(why)),
            },
        }
        self.map.update()
    }

    pub fn ui(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, profile: &Profile, policy: &Policy) {
        parts::status(ui, t, Tone::Info, &cx.t("agentmap-local"));
        self.choices_ui(ui, cx);
        let choices = MapParams { russian: cx.i18n.is("ru"), ..self.choices.clone() };
        let any = [choices.tailnet, choices.users, choices.groups, choices.devices, choices.policy].contains(&true);
        let can = any && !self.map.is_waiting() && !text::offline(cx) && fits(&policy.text);
        let key = (policy.rev.clone(), choices);
        if ui.add_enabled(can, parts::button(t, &cx.t("agentmap-make"), !self.map.has(&key))).clicked() {
            self.saved = None;
            let params = MapParams {
                profile: profile.id.clone(),
                text: policy.text.clone(),
                place: policy.place.clone(),
                ..key.1.clone()
            };
            self.map.send(key.clone(), cx.call(ui, Call::AdminPolicyMap(params)));
        }
        if !any {
            parts::hint(ui, t, &cx.t("agentmap-nothing"));
        } else if !fits(&policy.text) {
            parts::status(ui, t, Tone::Bad, &cx.t("policy-too-large"));
        }
        match self.map.get(&key) {
            Some(Ok(map)) => {
                let save = map_ui(ui, t, cx, map, self.saving.is_some());
                if save {
                    self.saved = None;
                    let task = (self.system.pick)(ui.ctx(), Pick::Save(NAME));
                    self.saving = Some(Saving::Choosing(task, map.text.clone()));
                }
            }
            Some(Err(error)) => text::error(ui, t, cx, error),
            None if self.map.is_waiting() => parts::waiting(ui, &cx.t("agentmap-making")),
            None => {}
        }
        let (tone, words) = match &self.saved {
            None => return,
            Some(Saved::Yes(path)) => {
                let path = path.display().to_string();
                (Tone::Good, cx.i18n.tf("agentmap-saved", &[("path", path.into())]))
            }
            Some(Saved::NoDialog) => (Tone::Bad, cx.t("backup-no-dialog")),
            Some(Saved::No(why)) => (Tone::Bad, why.clone()),
        };
        parts::status(ui, t, tone, &words);
    }

    fn choices_ui(&mut self, ui: &mut Ui, cx: &Cx) {
        let c = &mut self.choices;
        rows::group(ui, cx, "agentmap-parts", false, |group| {
            for (id, on) in [
                ("agentmap-policy", &mut c.policy),
                ("agentmap-groups", &mut c.groups),
                ("agentmap-devices", &mut c.devices),
                ("agentmap-users", &mut c.users),
                ("agentmap-tailnet", &mut c.tailnet),
            ] {
                group.switch(Words::new(cx, id, &[&format!("{id}-info")]).row(), on);
            }
            let why = (!c.policy).then(|| cx.t("agentmap-needs-policy"));
            group.switch(
                Words::new(cx, "agentmap-comments", &["agentmap-comments-info"]).blocked(why).row(),
                &mut c.comments,
            );
        });
        rows::group(ui, cx, "agentmap-private", false, |group| {
            let all = SHOW.map(|(show, id)| (show.to_owned(), cx.t(id)));
            for (id, show) in [("agentmap-logins", &mut c.logins), ("agentmap-addresses", &mut c.addresses)] {
                let words = Words::new(cx, id, &[&format!("{id}-info"), "agentmap-show-info"]);
                if let Some(new) = group.choice(words.row(), show, &all) {
                    *show = new;
                }
            }
        });
    }
}

/// Exactly the text that is copied or saved. Returns whether to save it.
fn map_ui(ui: &mut Ui, t: &Tokens, cx: &Cx, map: &Map, busy: bool) -> bool {
    pick::missing(ui, t, cx, &map.missing);
    parts::status(ui, t, Tone::Warn, &cx.t("agentmap-read"));
    let (mut copy, mut save) = (false, false);
    ui.horizontal_wrapped(|ui| {
        copy = ui.add(parts::button(t, &cx.t("agentmap-copy"), true)).clicked();
        save = ui.add_enabled(!busy, parts::button(t, &cx.t("agentmap-save"), false)).clicked();
    });
    if copy {
        ui.ctx().copy_text(map.text.clone());
    }
    ScrollArea::vertical().id_salt("agent map").max_height(360.0).show(ui, |ui| {
        let mut shown = map.text.as_str(); // it cannot be edited
        let edit = TextEdit::multiline(&mut shown).font(TextStyle::Monospace);
        ui.add(edit.desired_width(f32::INFINITY)).accessible_name(cx.t("agentmap-text"));
    });
    save
}

#[cfg(test)]
impl Page {
    pub fn choose(&mut self, choices: MapParams) {
        self.choices = choices;
    }
}
