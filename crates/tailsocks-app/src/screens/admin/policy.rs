//! The editor of the policy. A text can only be saved after a review of exactly
//! this text, and through [`super::change::Flow`] like any other change. If the
//! server has another version, the text has to be put together with it first.

use std::collections::BTreeMap;
use std::time::Duration;

use eframe::egui::text::{CCursor, CCursorRange};
use eframe::egui::text_edit::TextEditState;
use eframe::egui::{Align, CollapsingHeader, Context, Id, ScrollArea, TextBuffer, TextEdit, TextStyle, Ui};
use tailsocks_backend::protocol::admin::{Change, Profile};
use tailsocks_backend::protocol::admin_policy::{Lint, Merged, Policy, Review, SAVE, TARGET};
use tailsocks_backend::protocol::admin_policy_reach::Names;
use tailsocks_backend::{Call, Error};

use super::loaded::parse;
use super::text;
use crate::design::parts::{self, Dialog, Look};
use crate::design::{Tokens, Tone};
use crate::ui::{Cx, Job};
use asked::Asked;
use draft::Draft;
use templates::Said;

mod agent_map;
mod asked;
mod covers;
mod derp;
mod draft;
mod form;
mod highlight;
mod items;
mod pick;
mod posture;
mod reach;
mod review;
mod server;
mod templates;
mod visual;
mod words;

pub use words::issue as issue_text;

/// What is shown of the policy. All that change it change the same [`Draft`],
/// and have the same review and save under them.
#[derive(Clone, Copy, Debug, Default, PartialEq, Eq)]
enum View {
    #[default]
    Text,
    Forms,
    Templates,
    Reach,
    Map,
}

const VIEWS: [(View, &str); 5] = [
    (View::Text, "policy-view-text"),
    (View::Forms, "prules-title"),
    (View::Templates, "ptpl-title"),
    (View::Reach, "whocan-title"),
    (View::Map, "agentmap-title"),
];

/// The text is checked after such a pause in typing, in seconds.
const PAUSE: f64 = 0.6;

/// The texts of all profiles, for as long as the console is open. They do not
/// go away with the lists of a profile.
#[derive(Default)]
pub struct Screens(BTreeMap<String, Screen>);

/// Another one for each tailnet, and not for another name or secret.
fn key(p: &Profile) -> String {
    [&p.id, &p.kind, &p.url, &p.tailnet, &p.client_id].map(String::as_str).join("\n")
}

impl Screens {
    /// Reads every policy again when its page is shown. The texts stay.
    pub fn refresh(&mut self) {
        for screen in self.0.values_mut() {
            screen.refresh();
        }
    }

    /// Whether there is a text that closing the console would lose.
    pub fn has_changes(&self) -> bool {
        self.0.values().any(|screen| screen.draft.is_changed())
    }

    /// The save of this profile that the user was asked about is done. Call it
    /// after [`Screens::refresh`].
    pub fn saved(&mut self, profile: &str) {
        for (_, screen) in self.0.iter_mut().filter(|(key, _)| key.split('\n').next() == Some(profile)) {
            screen.after.saved();
        }
    }

    /// Shows the form of a template. The text stays as it is.
    pub fn open_template(&mut self, profile: &Profile, id: &str) {
        let screen = self.0.entry(key(profile)).or_default();
        screen.view = View::Templates;
        screen.draft.settle();
        screen.templates.open(id);
    }

    /// As if the user typed this text for the profile with this ID.
    #[cfg(test)]
    pub fn write(&mut self, profile: &str, text: &str) {
        let screen = self.0.iter_mut().find(|(key, _)| key.split('\n').next() == Some(profile));
        let draft = &mut screen.expect("it was shown").1.draft;
        draft.text = text.into();
        draft.edited();
    }

    /// Returns a change to ask about. `again`: look at the profile again.
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, profile: &Profile, again: &mut bool) -> Option<Change> {
        let key = key(profile);
        let field = Id::unique(("policy", &key));
        self.0.entry(key).or_default().ui(ui, cx, (profile, field), again)
    }
}

/// Asks whether the texts may be lost. Returns the answer.
pub fn ask_to_leave(ctx: &Context, t: &Tokens, cx: &Cx) -> Option<bool> {
    ask(ctx, t, cx, ("policy leave", "policy-leave", "policy-leave-info", "policy-leave-yes"))
}

fn ask(ctx: &Context, t: &Tokens, cx: &Cx, (id, title, info, yes): (&str, &str, &str, &str)) -> Option<bool> {
    let (title, yes, no) = (cx.t(title), cx.t(yes), cx.t("app-cancel"));
    let buttons = [(yes.as_str(), Look::Danger, true), (no.as_str(), Look::Plain, true)];
    let (clicked, left) = Dialog::new(ctx, id, &title, 460.0).show(
        ctx,
        t,
        |ui| parts::status(ui, t, Tone::Warn, &cx.t(info)),
        |ui, opened| parts::choices(ui, t, &buttons, opened),
    );
    clicked.map(|n| n == 0).or(left.then_some(false))
}

enum Step {
    Read,
    Review,
    Merge,
}

struct Screen {
    draft: Draft,
    /// The policy has to be read.
    read: bool,
    /// While it runs, the text cannot be changed.
    job: Option<(Step, Job)>,
    error: Option<Error>,
    /// With the text that it is about.
    lint: Option<(u64, Job)>,
    /// When the text has to be checked.
    lint_at: Option<f64>,
    /// What [`Screen::lint_at`] was set for.
    seen: u64,
    lint_error: Option<Error>,
    /// Where the cursor has to go.
    go: Option<(i64, i64)>,
    /// The user is asked whether to drop their text.
    dropping: bool,
    view: View,
    /// For the forms, and for this edit.
    names: Asked<u64, Names>,
    visual: visual::Page,
    templates: templates::Page,
    reach: reach::Page,
    map: agent_map::Page,
    after: server::After,
}

impl Default for Screen {
    fn default() -> Screen {
        Screen {
            draft: Draft::default(),
            read: true,
            job: None,
            error: None,
            lint: None,
            lint_at: None,
            seen: 0,
            lint_error: None,
            go: None,
            dropping: false,
            view: View::default(),
            names: Asked::default(),
            visual: visual::Page::default(),
            templates: templates::Page::default(),
            reach: reach::Page::default(),
            map: agent_map::Page::default(),
            after: server::After::default(),
        }
    }
}

impl Screen {
    /// Reads the policy again. Nothing that was said before is certain.
    fn refresh(&mut self) {
        self.draft.forget_review();
        (self.read, self.error) = (true, None);
        self.names.forget();
        self.visual.forget();
        self.templates.forget();
        self.reach.forget();
        self.map.forget();
        self.after.forget();
    }

    fn send(&mut self, ui: &Ui, cx: &Cx, step: Step, call: Call) {
        self.error = None;
        self.job = Some((step, cx.call(ui, call)));
    }

    /// Returns whether the profile has to be looked at again.
    fn update(&mut self, ui: &Ui, cx: &Cx, profile: &str) -> bool {
        let mut about_profile = false;
        if let Some(answer) = self.job.as_ref().and_then(|(_, job)| job.take())
            && let Some((step, _)) = self.job.take()
        {
            let done = answer.and_then(|answer| {
                match step {
                    Step::Read => self.draft.arrived(parse::<Policy>(answer)?),
                    Step::Review => self.draft.reviewed(parse::<Review>(answer)?),
                    Step::Merge => self.draft.merged(parse::<Merged>(answer)?),
                }
                Ok(())
            });
            if let Err(e) = done {
                about_profile = text::is_about_profile(&e);
                self.error = Some(e);
            }
        }
        if !self.is_busy() && !text::offline(cx) && std::mem::take(&mut self.read) {
            self.send(ui, cx, Step::Read, Call::AdminPolicy { profile: profile.to_owned() });
        }
        self.update_lint(ui, cx, profile);
        about_profile |= self.names.update()
            | self.visual.update()
            | self.templates.update()
            | self.reach.update()
            | self.map.update(ui.ctx())
            | self.after.update(ui, cx, profile);
        self.take_edit();
        about_profile
    }

    /// While it is so, the text can't be changed.
    fn is_busy(&self) -> bool {
        self.job.is_some() || self.visual.is_busy()
    }

    /// An edit of the forms only comes into the draft, as one step.
    fn take_edit(&mut self) {
        if let Some(edited) = self.visual.arrived(self.draft.edit) {
            let before = self.draft.edit;
            self.draft.step(edited.text.clone());
            self.visual.taken(before, self.draft.edit, edited);
        }
    }

    /// Asks for the names that a form offers, once for each text.
    fn ask_names(&mut self, ui: &Ui, cx: &Cx, profile: &str) {
        let edit = self.draft.edit;
        if !self.names.has(&edit)
            && !self.names.is_waiting()
            && !text::offline(cx)
            && let Some(params) = self.draft.for_lint(profile)
        {
            self.names.send(edit, cx.call(ui, Call::AdminPolicyNames(params)));
        }
    }

    fn update_lint(&mut self, ui: &Ui, cx: &Cx, profile: &str) {
        if let Some((edit, answer)) = self.lint.as_ref().and_then(|(edit, job)| Some((*edit, job.take()?))) {
            self.lint = None;
            if edit == self.draft.edit {
                match answer.and_then(parse::<Lint>) {
                    Ok(lint) => self.draft.lint = Some(lint),
                    Err(e) => self.lint_error = Some(e),
                }
            }
        }
        let now = ui.input(|i| i.time);
        if self.seen != self.draft.edit {
            (self.seen, self.lint_error) = (self.draft.edit, None);
            self.lint_at = Some(now + PAUSE);
        }
        let Some(at) = self.lint_at.filter(|_| self.lint.is_none() && !text::offline(cx)) else { return };
        if now < at {
            ui.ctx().request_repaint_after(Duration::from_secs_f64(at - now));
            return;
        }
        self.lint_at = None;
        if let Some(params) = self.draft.for_lint(profile) {
            self.lint = Some((self.draft.edit, cx.call(ui, Call::AdminPolicyLint(params))));
        }
    }

    fn ui(&mut self, ui: &mut Ui, cx: &Cx, (profile, field): (&Profile, Id), again: &mut bool) -> Option<Change> {
        let t = Tokens::new(cx.theme);
        *again |= self.update(ui, cx, &profile.id);
        let idle = !self.is_busy() && !text::offline(cx);
        if text::offline(cx) {
            parts::hint(ui, &t, &cx.t("settings-offline"));
        }
        self.top(ui, &t, cx, idle);
        if let Some((step, _)) = &self.job {
            let id = if matches!(step, Step::Review) { "policy-reviewing" } else { "admin-loading" };
            parts::waiting(ui, &cx.t(id));
        }
        if let Some(error) = &self.error {
            text::error(ui, &t, cx, error);
        }
        let reading = self.read || matches!(self.job, Some((Step::Read, _)));
        self.after.ui(ui, &t, cx, self.draft.newer().or(self.draft.base()).filter(|_| !reading));
        about(ui, &t, cx, self.draft.base()?);
        self.newer(ui, &t, cx, &profile.id, idle);
        self.views(ui, &t, cx);
        if ![View::Text, View::Map].contains(&self.view) {
            self.ask_names(ui, cx, &profile.id);
        }
        let edits = match self.view {
            View::Text | View::Forms | View::Templates => true,
            View::Reach | View::Map => false,
        };
        let clicked = match self.view {
            View::Text => {
                self.editor(ui, &t, cx, field);
                None
            }
            View::Forms => {
                let names = self.names.get(&self.draft.edit);
                pick::problems(ui, &t, cx, names);
                let names = names.and_then(|names| names.as_ref().ok());
                let about = visual::About { profile: &profile.id, draft: &self.draft, names, idle };
                let clicked = self.visual.ui(ui, &t, cx, &about);
                if let Some(id) = self.visual.template.take() {
                    self.templates.open(&id);
                    self.view = View::Templates;
                    ui.ctx().request_repaint();
                }
                clicked
            }
            View::Templates => self.templates_ui(ui, &t, cx, &profile.id, idle),
            View::Reach => self.reach_ui(ui, &t, cx, profile),
            View::Map => {
                if let Some(policy) = self.draft.newer().or(self.draft.base()) {
                    self.map.ui(ui, &t, cx, profile, policy);
                }
                None
            }
        };
        self.go = clicked.or(self.go);
        if edits {
            self.below(ui, &t, cx, profile, idle);
            let clicked = self.draft.review().and_then(|found| review::draw(ui, &t, cx, found));
            self.go = clicked.or(self.go);
        }
        if self.go.is_some() {
            self.view = View::Text;
            ui.ctx().request_repaint();
        }
        if self.dropping {
            let words = ("policy drop", "policy-drop", "policy-drop-info", "policy-drop-yes");
            if let Some(yes) = ask(ui.ctx(), &t, cx, words) {
                self.dropping = false;
                if yes && !self.is_busy() {
                    self.draft.take_server();
                    ui.ctx().request_repaint();
                }
            }
        }
        if edits { self.save(ui, &t, cx, profile, idle) } else { None }
    }

    /// The steps are for all editors. They are always there, so that the
    /// first one moves nothing.
    fn top(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, idle: bool) {
        ui.horizontal_wrapped(|ui| {
            let mut button = |id: &str, can: bool| ui.add_enabled(can, parts::button(t, &cx.t(id), false)).clicked();
            let clicked = [
                button("admin-refresh", idle),
                button("policy-undo", idle && self.draft.can_undo()),
                button("policy-redo", idle && self.draft.can_redo()),
            ];
            match clicked {
                [true, ..] => self.refresh(),
                [_, true, _] => self.draft.undo(),
                [.., true] => self.draft.redo(),
                _ => return,
            }
            ui.ctx().request_repaint();
        });
    }

    fn views(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx) {
        let titles = VIEWS.map(|(view, id)| (view, cx.t(id)));
        let tabs =
            titles.each_ref().map(|(view, title)| parts::Tab { page: *view, title: title.as_str(), count: None });
        if let Some(view) = parts::tabs(ui, t, "policy views", self.view, &tabs) {
            self.view = view;
            self.draft.settle();
            ui.ctx().request_repaint();
        }
    }

    /// The text of a template only comes into the draft, as one step.
    fn templates_ui(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, profile: &str, idle: bool) -> Option<(i64, i64)> {
        let names = self.names.get(&self.draft.edit);
        pick::problems(ui, t, cx, names);
        let names = names.and_then(|names| names.as_ref().ok());
        let about = templates::About { draft: &self.draft, names, idle };
        match self.templates.ui(ui, t, cx, profile, &about)? {
            Said::Go(line, column) => Some((line, column)),
            Said::Text(text) => {
                self.draft.step(text);
                self.templates.taken(self.draft.edit);
                ui.ctx().request_repaint();
                None
            }
        }
    }

    fn reach_ui(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, profile: &Profile) -> Option<(i64, i64)> {
        let id = if self.draft.is_changed() { "whocan-about-mine" } else { "whocan-about-server" };
        parts::status(ui, t, Tone::Info, &cx.t(id));
        let edit = self.draft.edit;
        pick::problems(ui, t, cx, self.names.get(&edit));
        let about = reach::About { profile, text: self.draft.sendable(), edit, names: self.names.value(&edit) };
        self.reach.ui(ui, t, cx, &about)
    }

    /// The other version, and what can be done. Saving is not possible.
    fn newer(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, profile: &str, idle: bool) {
        let Some(newer) = self.draft.newer() else { return };
        let (mut merge, mut copy, mut take) = (false, false, false);
        parts::notice(ui, t, Tone::Warn, &cx.t("policy-newer"), |ui| {
            parts::hint(ui, t, &cx.t("policy-newer-info"));
            for range in &self.draft.conflicts {
                let args = [("first", range.first.into()), ("last", range.last.into())];
                parts::status(ui, t, Tone::Bad, &cx.i18n.tf("policy-conflict", &args));
            }
            ui.horizontal_wrapped(|ui| {
                let can = idle && !self.draft.too_large();
                merge = ui.add_enabled(can, parts::button(t, &cx.t("policy-merge"), true)).clicked();
                copy = ui.add(parts::button(t, &cx.t("policy-copy"), false)).clicked();
                take = ui.add_enabled(idle, parts::button(t, &cx.t("policy-take"), false)).clicked();
            });
            CollapsingHeader::new(cx.t("policy-newer-show")).id_salt("newer policy").show(ui, |ui| {
                ScrollArea::vertical().id_salt("newer policy text").max_height(260.0).show(ui, |ui| {
                    let mut shown = newer.text.as_str(); // it cannot be edited
                    let edit = TextEdit::multiline(&mut shown).font(TextStyle::Monospace);
                    ui.add(edit.desired_width(f32::INFINITY));
                });
            });
        });
        if copy {
            ui.ctx().copy_text(self.draft.text.clone());
        }
        self.dropping |= take;
        if let Some(params) = self.draft.for_merge(profile).filter(|_| merge) {
            self.send(ui, cx, Step::Merge, Call::AdminPolicyMerge(params));
        }
    }

    fn editor(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, field: Id) {
        if std::mem::take(&mut self.draft.replaced)
            && let Some(mut state) = TextEditState::load(ui.ctx(), field)
        {
            state.clear_undoer();
            state.store(ui.ctx(), field);
        }
        let go = self.go.take().map(|(line, column)| CCursor::new(draft::position(&self.draft.text, line, column)));
        if let Some(cursor) = go {
            let mut state = TextEditState::load(ui.ctx(), field).unwrap_or_default();
            state.cursor.set_char_range(Some(CCursorRange::one(cursor)));
            state.store(ui.ctx(), field);
            ui.ctx().memory_mut(|memory| memory.request_focus(field));
        }
        let can = !self.is_busy();
        let area = ScrollArea::vertical().id_salt(field).max_height(360.0);
        let changed = area.show(ui, |ui| {
            let font = TextStyle::Monospace.resolve(ui.style());
            let mut layouter = |ui: &Ui, text: &dyn TextBuffer, width: f32| {
                highlight::layout(ui, t, field, &font, text.as_str(), width)
            };
            let edit = TextEdit::multiline(&mut self.draft.text).id(field).font(TextStyle::Monospace);
            // All the colours can be read on it.
            let edit = edit.layouter(&mut layouter).background_color(t.card);
            let shown = edit.desired_width(f32::INFINITY).desired_rows(12).interactive(can).show(ui);
            if let Some(cursor) = go {
                let place = shown.galley.pos_from_cursor(cursor).translate(shown.galley_pos.to_vec2());
                ui.scroll_to_rect(place, Some(Align::Center));
            }
            let changed = shown.response.response.changed();
            shown.response.response.accessible_name(cx.t("policy-text"));
            changed
        });
        if changed.inner {
            self.draft.edited();
        }
        if self.draft.text.len() > highlight::MOST {
            parts::hint(ui, t, &cx.t("policy-no-colors"));
        }
    }

    /// The buttons for the text, and what is wrong with it. That can arrive at
    /// any time, so it must not move a button while it is clicked.
    fn below(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, profile: &Profile, idle: bool) {
        if self.draft.too_large() {
            parts::status(ui, t, Tone::Bad, &cx.t("policy-too-large"));
        }
        if self.draft.is_changed() {
            self.buttons(ui, t, cx, profile, idle);
        }
        // The review has the same, and knows more.
        if self.draft.review().is_none() {
            if let Some(error) = &self.lint_error {
                text::error(ui, t, cx, error);
            }
            let clicked = self.draft.lint.as_ref().and_then(|found| review::lint(ui, t, cx, found));
            self.go = clicked.or(self.go);
        }
    }

    fn buttons(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, profile: &Profile, idle: bool) {
        let mut send = false;
        ui.horizontal_wrapped(|ui| {
            let can = idle && self.draft.can_review();
            send = ui.add_enabled(can, parts::button(t, &cx.t("policy-review"), true)).clicked();
            if self.draft.newer().is_none() {
                self.dropping |= ui.add_enabled(idle, parts::button(t, &cx.t("policy-drop-ask"), false)).clicked();
            }
        });
        parts::hint(ui, t, &cx.t("policy-review-info"));
        let headscale = profile.kind == "headscale";
        for id in if headscale { &["pserver-info-headscale"][..] } else { &["pserver-info", "pserver-info-who"] } {
            parts::hint(ui, t, &cx.t(id));
        }
        if let Some(params) = self.draft.for_review(&profile.id).filter(|_| send) {
            self.draft.forget_review();
            self.after = server::After::None;
            self.send(ui, cx, Step::Review, Call::AdminPolicyReview(params));
        }
    }

    /// Under the whole review, so that it is seen first.
    fn save(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, profile: &Profile, idle: bool) -> Option<Change> {
        self.draft.review()?;
        let Some(review) = self.draft.to_save().map(str::to_owned) else {
            parts::status(ui, t, Tone::Idle, &cx.t("policy-cannot-save"));
            return None;
        };
        if !profile.writable {
            parts::status(ui, t, Tone::Idle, &cx.t("admin-blocked-read-only"));
        }
        let can = idle && profile.writable;
        let clicked = ui.add_enabled(can, parts::button(t, &cx.t("policy-save"), true)).clicked();
        clicked.then(|| {
            self.after = server::After::Asked(review.clone());
            Change {
                profile: profile.id.clone(),
                action: SAVE.into(),
                targets: vec![TARGET.into()],
                value: review,
                ..Change::default()
            }
        })
    }
}

/// Where the policy is, and whether it can be saved.
fn about(ui: &mut Ui, t: &Tokens, cx: &Cx, policy: &Policy) {
    parts::status(ui, t, Tone::Info, &words::known(cx.i18n, "place", &policy.place));
    if !policy.locked.is_empty() {
        parts::status(ui, t, Tone::Warn, &words::known(cx.i18n, "locked", &policy.locked));
    }
    for (is, tone, id) in
        [(policy.default, Tone::Info, "policy-default"), (policy.unguarded, Tone::Warn, "policy-unguarded")]
    {
        if is {
            parts::status(ui, t, tone, &cx.t(id));
        }
    }
}

#[cfg(test)]
mod derp_tests;
#[cfg(test)]
mod reach_tests;
#[cfg(test)]
mod server_tests;
#[cfg(test)]
mod template_tests;
#[cfg(test)]
mod tests;
#[cfg(test)]
mod visual_tests;
