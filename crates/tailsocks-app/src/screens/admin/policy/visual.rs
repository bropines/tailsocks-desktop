//! The visual editor (F136): the text of the draft as forms. Each edit is one
//! step of the same draft, and saving it is the same as for any other text.
//! What the forms don't know stays in the text, and the page names it.

use eframe::egui::{Id, TextEdit, Ui};
use tailsocks_backend::protocol::admin_policy::{Note, Review};
use tailsocks_backend::protocol::admin_policy_derp::SECTION;
use tailsocks_backend::protocol::admin_policy_model::{
    CONVERT, DOWN, DUPLICATE, EditParams, Edited, Field, Form, Item, Model, RELAYS, REMOVE, SPLIT, TEST, UP,
};
use tailsocks_backend::protocol::admin_policy_reach::Names;
use tailsocks_backend::{Call, Error};

use super::super::super::nodes;
use super::super::super::settings::rows::{self, Words};
use super::super::lists::{Entry, state_width};
use super::super::text;
use super::asked::Asked;
use super::draft::Draft;
use super::form::{self, Open};
use super::items::Items;
use super::posture::Parts;
use super::{covers, derp, pick, review, words};
use crate::backup::file::short;
use crate::design::parts::{self, Row};
use crate::design::{Tokens, Tone};
use crate::ui::Cx;

#[derive(Default)]
pub struct Page {
    /// For an edit of the text.
    model: Asked<u64, Model>,
    /// The section that is shown.
    section: String,
    open: Option<Open>,
    /// For the edit of the text that it was made from.
    edited: Asked<u64, Edited>,
    last: Last,
    /// The path of the item to open again in the text of this edit.
    reopen: Option<(u64, String)>,
    /// The ID of a template whose page was clicked. Nothing else happens here.
    pub template: Option<String>,
    covers: covers::Page,
    derp: derp::Page,
}

/// What became of the last edit.
#[derive(Default)]
enum Last {
    #[default]
    Nothing,
    /// With the edit that it has made, and what it has changed.
    Changed(u64, Box<Review>),
    /// With the edit of the text that stayed.
    Same(u64),
    Refused(u64, Note),
    Failed(u64, Error),
}

/// What the forms are for.
pub struct About<'a> {
    pub profile: &'a str,
    pub draft: &'a Draft,
    pub names: Option<&'a Names>,
    /// Nothing else is going on.
    pub idle: bool,
}

impl Page {
    /// Nothing that was said before is certain. What was typed stays.
    pub fn forget(&mut self) {
        self.model.forget();
        self.covers.forget();
        self.derp.forget();
    }

    /// While it makes an edit, nothing else may change the text.
    pub fn is_busy(&self) -> bool {
        self.edited.is_waiting()
    }

    /// Call it in each frame. Returns whether the profile has to be looked at
    /// again.
    pub fn update(&mut self) -> bool {
        self.model.update() | self.edited.update() | self.covers.update() | self.derp.update()
    }

    /// The new text of an edit that has just arrived, only for exactly the text
    /// that it was made from. Call [`Page::taken`] after taking it.
    pub fn arrived(&mut self, edit: u64) -> Option<Edited> {
        if self.edited.is_other(&edit) {
            // The text has changed meanwhile, so this is about another one.
            self.edited.forget();
            self.last = Last::Refused(edit, Note { code: "outdated".into(), ..Note::default() });
            return None;
        }
        let edited = self.edited.get(&edit)?.clone();
        self.edited.forget();
        let edited = edited.map_err(|error| self.last = Last::Failed(edit, error)).ok()?;
        if let Some(note) = edited.refused {
            self.last = Last::Refused(edit, note);
            return None;
        }
        // A text without its difference is never taken.
        let ok = !edited.text.is_empty() && edited.diff.is_some();
        if !ok {
            let note = Note { code: "failed".into(), ..Note::default() };
            self.last = Last::Refused(edit, note);
        }
        ok.then_some(edited)
    }

    /// The draft has this text now. `before` is its edit from before.
    pub fn taken(&mut self, before: u64, now: u64, edited: Edited) {
        if before == now {
            self.last = Last::Same(now);
            return;
        }
        self.open = None;
        self.reopen = (!edited.path.is_empty()).then_some((now, edited.path));
        self.last = edited.diff.map_or(Last::Nothing, |diff| Last::Changed(now, Box::new(diff)));
    }

    /// Returns a place in the text that was clicked.
    pub fn ui(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, about: &About) -> Option<(i64, i64)> {
        let edit = about.draft.edit;
        if !self.model.has(&edit)
            && !self.model.is_waiting()
            && !text::offline(cx)
            && let Some(params) = about.draft.for_lint(about.profile)
        {
            self.model.send(edit, cx.call(ui, Call::AdminPolicyModel(params)));
        }
        if let Some((_, path)) = self.reopen.take_if(|(wanted, _)| *wanted != edit || self.model.get(&edit).is_some())
            && let Some(model) = self.model.value(&edit)
        {
            let find = |form: &Form| Some((form.clone(), form.items.iter().find(|item| item.path == path)?.clone()));
            // A new test is in another section than its rule. But a grant for
            // relays is in two, so this one comes first.
            let here = model.forms.iter().filter(|form| form.section == self.section);
            let found = here.chain(&model.forms).find_map(find);
            if let Some((form, _)) = &found {
                self.section = form.section.clone();
            }
            self.open = found.map(|(form, item)| Open::new(&form, Some(&item), edit));
        }
        parts::hint(ui, t, &cx.t("prules-intro"));
        let mut go = None;
        if self.open.is_some() {
            go = self.open_ui(ui, t, cx, about);
        } else {
            match self.model.get(&edit) {
                Some(Ok(_)) => go = self.list_ui(ui, t, cx, about),
                Some(Err(error)) => text::error(ui, t, cx, error),
                None if about.draft.too_large() => {} // it is said below
                None => parts::waiting(ui, &cx.t("admin-loading")),
            }
        }
        if self.is_busy() {
            parts::waiting(ui, &cx.t("prules-working"));
        }
        self.last_ui(ui, t, cx, edit);
        go
    }

    fn last_ui(&self, ui: &mut Ui, t: &Tokens, cx: &Cx, edit: u64) {
        match &self.last {
            Last::Changed(at, diff) if *at == edit => {
                parts::gap(ui);
                parts::status(ui, t, Tone::Info, &cx.t("prules-changed"));
                review::risks(ui, t, cx, diff);
                review::changes(ui, t, cx, diff);
            }
            Last::Failed(at, error) if *at == edit => text::error(ui, t, cx, error),
            Last::Same(at) if *at == edit => parts::status(ui, t, Tone::Info, &cx.t("prules-same")),
            Last::Refused(at, note) if *at == edit => {
                let why = words::code(cx.i18n, "prules-refused", &note.code);
                let line = if note.detail.is_empty() { why } else { format!("{why}: {}", note.detail) };
                parts::status(ui, t, Tone::Bad, &short(&line, 2 * pick::LONGEST));
            }
            _ => {}
        }
    }

    fn list_ui(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, about: &About) -> Option<(i64, i64)> {
        let edit = about.draft.edit;
        let model = self.model.value(&edit)?;
        if let Some(issue) = &model.issue {
            parts::status(ui, t, Tone::Bad, &cx.t("prules-broken"));
            let clicked = parts::status_button(ui, t, Tone::Bad, &words::issue(cx.i18n, issue)).clicked();
            return clicked.then_some((issue.line, issue.column));
        }
        if !model.unclear.is_empty() {
            let names = short(&model.unclear.join(", "), pick::LONGEST);
            parts::status(ui, t, Tone::Bad, &cx.i18n.tf("prules-unclear", &[("names", names.into())]));
        }
        let current = model.forms.iter().find(|form| form.section == self.section).or(model.forms.first());
        let form = current?;
        if self.section != form.section {
            self.section = form.section.clone();
        }
        let (mut go, mut open, mut section, mut template) = (None, None, None, None);
        rows::group(ui, cx, "", false, |group| {
            let name = |form: &Form| {
                let title = words::code(cx.i18n, "prules-section", &form.section.replace('/', "-"));
                let count = form.items.len() as i64 + form.others;
                if form.single || count == 0 { title } else { format!("{title} ({count})") }
            };
            let all: Vec<_> = model.forms.iter().map(|form| (form.section.clone(), name(form))).collect();
            section = group.choice(Words::new(cx, "prules-section", &[]).row(), &form.section, &all);
        });
        if form.others > 0 {
            parts::status(ui, t, Tone::Info, &cx.i18n.tf("prules-others", &[("count", form.others.into())]));
        }
        let can = about.idle && model.unclear.is_empty();
        if form.section == RELAYS {
            for id in ["prelay-intro", "prelay-device", "prelay-cut-off"] {
                parts::hint(ui, t, &cx.t(id));
            }
        }
        if form.section == SECTION {
            match self.derp.ui(ui, t, cx, about, can && about.draft.sendable().is_some()) {
                Some(derp::Said::Go(line)) => go = Some((line, 1)),
                Some(derp::Said::Change(id, exclude)) if can => {
                    if let Some(text) = about.draft.sendable().map(str::to_owned) {
                        let call = Call::AdminPolicyRegion { profile: about.profile.to_owned(), text, id, exclude };
                        self.last = Last::Nothing;
                        self.edited.send(edit, cx.call(ui, call));
                    }
                }
                _ => {}
            }
        } else if form.single {
            let title = cx.t(if form.items.is_empty() { "prules-not-set" } else { "prules-set" });
            let line =
                form.items.first().map_or(String::new(), |item| short(&form::summary(form, item), pick::LONGEST));
            parts::setting_group(ui, t, cx.i18n, "", |group| {
                if group.button_if(can, Row::new(&title).line(&line), &cx.t("prules-edit")).clicked() {
                    open = Some(Open::new(form, form.items.first(), edit));
                }
            });
        } else {
            template = suggested_ui(ui, t, cx, form, true);
            if ui.add_enabled(can, parts::button(t, &cx.t("prules-add"), true)).clicked() {
                open = Some(Open::new(form, None, edit));
            }
            if form.items.is_empty() {
                parts::hint(ui, t, &cx.t("prules-none"));
            }
            let width = state_width(ui, cx, &["prules-as-text"]);
            nodes::rows(ui, t, form.items.len(), |ui, n, place| {
                let item = &form.items[n];
                let as_text = cx.t("prules-as-text");
                let state = if item.issues.is_empty() { (Tone::Plain, "") } else { (Tone::Info, as_text.as_str()) };
                let entry = Entry {
                    id: Id::unique(("policy item", about.profile, &item.path)),
                    name: &short(&form::title(form, item), 2 * pick::LONGEST),
                    columns: &[short(&form::summary(form, item), 2 * pick::LONGEST)],
                    state,
                    state_width: width,
                    chosen: None,
                };
                if entry.show(ui, t, place) {
                    open = Some(Open::new(form, Some(item), edit));
                }
            });
            template = suggested_ui(ui, t, cx, form, false).or(template);
        }
        if !model.rest.is_empty() {
            parts::gap(ui);
            parts::title(ui, t, &cx.t("prules-rest"));
            parts::hint(ui, t, &cx.t("prules-rest-info"));
            ui.horizontal_wrapped(|ui| {
                for other in &model.rest {
                    let args = [("name", short(&other.key, pick::LONGEST).into()), ("line", other.line.into())];
                    if parts::status_button(ui, t, Tone::Plain, &cx.i18n.tf("prules-at", &args)).clicked() {
                        go = Some((other.line, 1));
                    }
                }
            });
        }
        self.template = template;
        if let Some(section) = section {
            self.section = section;
            ui.ctx().request_repaint();
        }
        if open.is_some() {
            (self.open, self.last) = (open, Last::Nothing);
            ui.ctx().request_repaint();
        }
        go
    }

    fn open_ui(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, about: &About) -> Option<(i64, i64)> {
        let edit = about.draft.edit;
        let open = self.open.as_mut()?;
        if ui.add(parts::button(t, &cx.t("prules-back"), false)).clicked() {
            (self.open, self.last) = (None, Last::Nothing);
            ui.ctx().request_repaint();
            return None;
        }
        let current = open.is_current(edit);
        if !current {
            parts::status(ui, t, Tone::Warn, &cx.t("prules-outdated"));
        }
        let mut go = None;
        let title = words::code(cx.i18n, "prules-section", &open.form.section.replace('/', "-"));
        rows::group(ui, cx, "", false, |group| {
            let line = open.item.as_ref().filter(|item| item.line > 0).map(|item| item.line);
            let place = line.map_or(cx.t("prules-new"), |line| cx.i18n.tf("whocan-line", &[("line", line.into())]));
            if group.button_if(line.is_some() && current, Row::new(&title).line(&place), &cx.t("prules-show")).clicked()
            {
                go = line.map(|line| (line, 1));
            }
        });
        if let Some(item) = &open.item {
            about_item(ui, t, cx, item);
            let (section, path) = (open.form.section.as_str(), item.path.as_str());
            if current && item.issues.is_empty() {
                let text = about.draft.sendable();
                self.covers.ui(ui, t, cx, &covers::Rule { profile: about.profile, section, path, edit, text });
            }
        }
        if open.form.section == RELAYS {
            parts::hint(ui, t, &cx.t("prelay-clients"));
        }
        if open.can_change() {
            ui.add_enabled_ui(current && about.idle, |ui| fields_ui(ui, t, cx, open, about.names));
        }
        let can = current && about.idle && about.draft.sendable().is_some() && !text::offline(cx);
        let mut send = None;
        ui.horizontal_wrapped(|ui| {
            let change = open.change();
            let mixed = open.is_editable() && !open.can_change();
            if open.can_change() {
                let id = if open.item.is_some() { "prules-apply" } else { "prules-add-this" };
                let clicked = ui.add_enabled(can && change.is_some(), parts::button(t, &cx.t(id), true)).clicked();
                send = change.filter(|_| clicked);
            }
            let rule = open.is_editable() && open.form.rules;
            let acl = rule && open.form.section == "acls" && open.item.as_ref().is_some_and(|i| i.extra.is_empty());
            // It is refused, with the reason, if a test can't check the rule.
            let access = rule && ["acls", "grants"].contains(&open.form.section.as_str());
            for (op, id, shown) in [
                (TEST, "prules-test", access),
                (UP, "prules-up", rule),
                (DOWN, "prules-down", rule),
                (DUPLICATE, "prules-duplicate", rule),
                (CONVERT, "prules-convert", acl),
                (SPLIT, "prelay-split", mixed),
                (REMOVE, if mixed { "prelay-remove" } else { "prules-remove" }, true),
            ] {
                let Some(params) = open.just(op).filter(|_| shown) else { continue };
                if ui.add_enabled(can, parts::button(t, &cx.t(id), false)).clicked() {
                    send = Some(params);
                }
            }
        });
        if let Some(text) = about.draft.sendable().filter(|_| send.is_some()).map(str::to_owned)
            && let Some(params) = send
        {
            let params = EditParams { profile: about.profile.to_owned(), text, ..params };
            self.last = Last::Nothing;
            self.edited.send(edit, cx.call(ui, Call::AdminPolicyEdit(params)));
        }
        go
    }
}

/// Links to the pages of templates. Returns the ID of the one that was clicked.
fn suggested_ui(ui: &mut Ui, t: &Tokens, cx: &Cx, form: &Form, before: bool) -> Option<String> {
    let mut clicked = None;
    if form.suggested.iter().any(|one| one.before == before) {
        parts::setting_group(ui, t, cx.i18n, &cx.t("prules-suggested"), |group| {
            for one in form.suggested.iter().filter(|one| one.before == before) {
                let title = if cx.i18n.is("ru") { &one.russian } else { &one.title };
                if group.link(Row::new(title)).clicked() {
                    clicked = Some(one.id.clone());
                }
            }
        });
    }
    clicked
}

/// What can't be seen in the fields.
fn about_item(ui: &mut Ui, t: &Tokens, cx: &Cx, item: &Item) {
    for issue in &item.issues {
        parts::status(ui, t, Tone::Warn, &words::code(cx.i18n, "prules-issue", issue));
    }
    if !item.issues.is_empty() {
        parts::hint(ui, t, &cx.t("prules-only-text"));
    }
    if !item.extra.is_empty() {
        let names = short(&item.extra.join(", "), pick::LONGEST);
        parts::status(ui, t, Tone::Info, &cx.i18n.tf("prules-extra", &[("names", names.into())]));
    }
    if !item.also.is_empty() {
        let names = short(&item.also.join(", "), pick::LONGEST);
        parts::status(ui, t, Tone::Info, &cx.i18n.tf("prelay-mixed", &[("names", names.into())]));
        parts::hint(ui, t, &cx.t("prelay-mixed-info"));
    }
    if item.uses > 0 {
        parts::status(ui, t, Tone::Info, &cx.i18n.tf("prules-uses", &[("count", item.uses.into())]));
    }
}

fn fields_ui(ui: &mut Ui, t: &Tokens, cx: &Cx, open: &mut Open, names: Option<&Names>) {
    let (can_rename, has_note) = (open.can_rename(), open.has_note());
    rows::group(ui, cx, "", false, |group| {
        if can_rename {
            let words = Words::new(cx, "prules-name", &["prules-name-info"]);
            group.custom(words.row(), pick::WIDTH, |ui| {
                rows::field(ui, cx, "prules-name", TextEdit::singleline(&mut open.name));
            });
        } else if open.form.named {
            let name = short(&open.name, pick::LONGEST);
            group.fact(Words::new(cx, "prules-name", &[]).line(name).row());
        }
        if has_note {
            let words = Words::new(cx, "prules-note", &["prules-note-info"]);
            group.custom(words.row(), pick::WIDTH, |ui| {
                let edit = TextEdit::multiline(&mut open.note).desired_rows(1);
                rows::field(ui, cx, "prules-note", edit);
            });
        }
    });
    let posture = open.form.section == "postures";
    for (field, items) in open.form.fields.iter().zip(&mut open.values) {
        let parts = (posture && field.list).then_some(&mut open.parts);
        let title = words::field(cx.i18n, &open.form.section, &field.key);
        ui.push_id(&field.key, |ui| field_ui(ui, t, cx, (field, &title), (items, parts), names));
    }
}

fn field_ui(
    ui: &mut Ui,
    t: &Tokens,
    cx: &Cx,
    (field, title): (&Field, &str),
    (items, condition): (&mut Items, Option<&mut Parts>),
    names: Option<&Names>,
) {
    let line = cx.t(if field.required { "ptpl-required" } else { "ptpl-optional" });
    let info = format!("prules-field-{}-info", field.key);
    let info = if cx.i18n.has(&info) { cx.t(&info) } else { String::new() };
    rows::group(ui, cx, "", false, |group| group.fact(Words::named(title.to_owned()).line(line).more(&info).row()));
    let mut known = pick::of(&field.takes, &field.autogroups, names);
    known.extend(pick::all(&field.options));
    if let Some(condition) = condition {
        condition.ui(ui, t, cx, title, items);
    } else if field.list {
        items.list(ui, t, cx, title, &known);
    } else {
        items.field(ui, t, cx, title, &known);
    }
}

#[cfg(test)]
impl Page {
    /// Types into a field of the open form.
    pub fn type_in(&mut self, field: usize, text: &str) {
        self.open.as_mut().expect("a form is open").values[field].type_in(text);
    }

    pub fn ask_about_region(&mut self, edit: u64, region: tailsocks_backend::protocol::admin_policy_derp::Region) {
        self.derp.open(edit, region);
    }

    pub fn parts(&mut self) -> &mut Parts {
        &mut self.open.as_mut().expect("a form is open").parts
    }

    /// As if an edit of this text was sent.
    pub fn wait(&mut self, edit: u64, job: crate::ui::Job) {
        self.edited.send(edit, job);
    }

    pub fn open_first(&mut self, edit: u64) {
        let form = &self.model.value(&edit).expect("it was shown").forms[0];
        self.open = Some(Open::new(form, form.items.first(), edit));
    }
}
