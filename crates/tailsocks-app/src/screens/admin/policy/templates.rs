//! Templates of the policy (F137, F118). A template only gives a new text for
//! the draft, after its plan and its whole difference were shown. Saving is
//! the same as for any other text, and there is no other way.

use eframe::egui::Ui;
use tailsocks_backend::Call;
use tailsocks_backend::protocol::admin_policy_reach::Names;
use tailsocks_backend::protocol::admin_policy_template::{
    Noted, Param, ParamValue, Plan, PlanParams, Problem, Template, Templates, Update,
};

use super::super::super::settings::rows::{self, Words};
use super::super::goal::TEMPLATE as TAILDRIVE;
use super::super::text;
use super::asked::Asked;
use super::draft::Draft;
use super::items::Items;
use super::{pick, review, words};
use crate::backup::file::short;
use crate::design::parts::{self, Row};
use crate::design::{Tokens, Tone};
use crate::i18n::I18n;
use crate::ui::Cx;

/// What a plan is about: this edit of the text, the template and its values.
type Key = (u64, String, Vec<ParamValue>);

struct Form {
    template: Template,
    /// In the order of the parameters.
    values: Vec<(Items, bool)>,
}

impl Form {
    fn new(template: &Template) -> Form {
        let value = |p: &Param| match p.items.as_slice() {
            [only] if !p.multi => (Items::one(only), p.on),
            items => (Items::new(items), p.on),
        };
        Form { values: template.params.iter().map(value).collect(), template: template.clone() }
    }

    fn values(&self) -> Vec<ParamValue> {
        let value = |(param, (items, on)): (&Param, &(Items, bool))| match param.kind.as_str() {
            "bool" => ParamValue { param: param.id.clone(), items: Vec::new(), on: *on },
            _ => ParamValue { param: param.id.clone(), items: items.values(), on: false },
        };
        self.template.params.iter().zip(&self.values).map(value).collect()
    }
}

#[derive(Default)]
pub struct Page {
    /// For a language.
    list: Asked<bool, Templates>,
    form: Option<Form>,
    plan: Asked<Key, Plan>,
    /// The edit that the last template has made.
    added: Option<u64>,
    /// The ID of the template whose form shall be opened, and whether the
    /// layer does not have it.
    wanted: Option<(String, bool)>,
    /// A download of newer templates, only after a click.
    download: Asked<(), Update>,
}

pub enum Said {
    /// A place in the text.
    Go(i64, i64),
    /// The whole new text of the draft.
    Text(String),
}

/// What a template is for.
pub struct About<'a> {
    pub draft: &'a Draft,
    pub names: Option<&'a Names>,
    /// Nothing else is going on.
    pub idle: bool,
}

impl Page {
    /// Nothing that was said before is certain. What was typed stays.
    pub fn forget(&mut self) {
        self.list.forget();
        self.plan.forget();
    }

    /// Opens the form of a template, as a click on it does. If it is open
    /// already, what was typed stays.
    pub fn open(&mut self, id: &str) {
        self.wanted = None;
        if self.form.as_ref().is_none_or(|form| form.template.id != id) {
            (self.form, self.wanted) = (None, Some((id.to_owned(), false)));
            self.plan.forget();
        }
    }

    /// Call it in each frame. Returns whether the profile has to be looked at
    /// again.
    pub fn update(&mut self) -> bool {
        let waiting = self.download.is_waiting();
        let again = self.list.update() | self.plan.update() | self.download.update();
        if waiting && !self.download.is_waiting() {
            // What was downloaded, or why not, is in the list.
            self.list.forget();
        }
        again
    }

    /// The text was taken, and this is its edit.
    pub fn taken(&mut self, edit: u64) {
        (self.form, self.added) = (None, Some(edit));
        self.plan.forget();
    }

    pub fn ui(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, profile: &str, about: &About) -> Option<Said> {
        if self.form.is_some() {
            return self.form_ui(ui, t, cx, profile, about);
        }
        let russian = cx.i18n.is("ru");
        if !self.list.has(&russian) && !text::offline(cx) {
            let call = Call::AdminPolicyTemplates { profile: profile.to_owned(), russian };
            self.list.send(russian, cx.call(ui, call));
        }
        if self.added == Some(about.draft.edit) {
            parts::status(ui, t, Tone::Info, &cx.t("ptpl-added"));
        }
        parts::hint(ui, t, &cx.t("ptpl-intro"));
        match self.list.get(&russian) {
            Some(Ok(found)) => {
                let mut wanted = None;
                if let Some((id, missing)) = &mut self.wanted {
                    wanted = found.templates.iter().find(|template| template.id == *id);
                    *missing = wanted.is_none();
                }
                if let Some((id, true)) = &self.wanted {
                    let text = if id == TAILDRIVE { "xfer-policy-missing" } else { "ptpl-missing" };
                    parts::status(ui, t, Tone::Warn, &cx.t(text));
                }
                download_ui(&mut self.download, ui, t, cx, profile, found);
                if let Some(template) = list_ui(ui, t, cx, found).or(wanted) {
                    self.form = Some(Form::new(template));
                    self.wanted = None;
                    self.added = None;
                    ui.ctx().request_repaint();
                }
            }
            Some(Err(error)) => text::error(ui, t, cx, error),
            None if self.list.is_waiting() => parts::waiting(ui, &cx.t("admin-loading")),
            None => {}
        }
        None
    }

    fn form_ui(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, profile: &str, about: &About) -> Option<Said> {
        if ui.add(parts::button(t, &cx.t("ptpl-back"), false)).clicked() {
            self.form = None;
            self.plan.forget();
            ui.ctx().request_repaint();
            return None;
        }
        let form = self.form.as_mut()?;
        head_ui(ui, cx, &form.template);
        for (param, (items, on)) in form.template.params.iter().zip(&mut form.values) {
            ui.push_id(&param.id, |ui| param_ui(ui, t, cx, param, (items, on), about.names));
        }
        let key = (about.draft.edit, form.template.id.clone(), form.values());
        let text = about.draft.sendable();
        let can = about.idle && text.is_some() && !self.plan.is_waiting() && !text::offline(cx);
        let words = cx.t("ptpl-plan");
        if ui.add_enabled(can, parts::button(t, &words, !self.plan.has(&key))).clicked()
            && let Some(text) = text.map(str::to_owned)
        {
            let (_, template, values) = key.clone();
            let profile = profile.to_owned();
            let params = PlanParams { profile, text, template, values, russian: cx.i18n.is("ru") };
            self.plan.send(key.clone(), cx.call(ui, Call::AdminPolicyPlan(params)));
        }
        match self.plan.get(&key) {
            Some(Ok(plan)) => plan_ui(ui, t, cx, &form.template, plan, about.idle),
            Some(Err(error)) => {
                text::error(ui, t, cx, error);
                None
            }
            None => {
                if self.plan.is_waiting() {
                    parts::waiting(ui, &cx.t("ptpl-planning"));
                }
                None
            }
        }
    }
}

/// Returns the one that was clicked.
fn list_ui<'a>(ui: &mut Ui, t: &Tokens, cx: &Cx, found: &'a Templates) -> Option<&'a Template> {
    let mut clicked = None;
    let mut categories: Vec<&str> = Vec::new();
    for template in &found.templates {
        if !categories.contains(&template.category.as_str()) {
            categories.push(&template.category);
        }
    }
    for category in categories {
        let heading = words::code(cx.i18n, "ptpl-category", category);
        parts::setting_group(ui, t, cx.i18n, &heading, |group| {
            for template in found.templates.iter().filter(|template| template.category == category) {
                let (tone, line) = match template {
                    t if t.partial => (Tone::Info, cx.t("ptpl-partial")),
                    t if t.downloaded => (Tone::Info, cx.i18n.tf("ptpl-downloaded", &[("version", t.version.into())])),
                    _ => (Tone::Plain, String::new()),
                };
                if group.link(Row::new(&template.title).state(tone, &line)).clicked() {
                    clicked = Some(template);
                }
            }
        });
    }
    if found.unusable > 0 {
        parts::hint(ui, t, &cx.i18n.tf("ptpl-unusable", &[("count", found.unusable.into())]));
    }
    clicked
}

fn head_ui(ui: &mut Ui, cx: &Cx, template: &Template) {
    let category = words::code(cx.i18n, "ptpl-category", &template.category);
    rows::group(ui, cx, "", false, |group| {
        group.fact(Words::named(template.title.clone()).line(category).more(&template.description).row());
        if template.partial {
            let words = Words::new(cx, "ptpl-partial", &[]).state(Tone::Warn, cx.t("ptpl-partial-line"));
            group.fact(words.more(&template.note).row());
        }
        // What it is good for on this computer, if that is not clear.
        let here = format!("ptpl-here-{}", template.id);
        if cx.i18n.has(&here) {
            let info = cx.t(&format!("{here}-info"));
            group.fact(Words::new(cx, "ptpl-here", &[]).state(Tone::Info, cx.t(&here)).more(&info).row());
        }
    });
}

fn param_ui(
    ui: &mut Ui,
    t: &Tokens,
    cx: &Cx,
    param: &Param,
    (items, on): (&mut Items, &mut bool),
    names: Option<&Names>,
) {
    let words = Words::named(param.label.clone()).more(&param.help);
    let line = if param.required { cx.t("ptpl-required") } else { cx.t("ptpl-optional") };
    if param.kind == "bool" {
        rows::group(ui, cx, "", false, |group| _ = group.switch(words.row(), on));
    } else if param.kind == "choice" && !param.multi {
        let all: Vec<_> = param.options.iter().map(|one| (one.value.clone(), one.label.clone())).collect();
        let current = items.values().pop().unwrap_or_default();
        rows::group(ui, cx, "", false, |group| {
            if let Some(value) = group.choice(words.row(), &current, &all) {
                *items = Items::one(&value);
            }
        });
    } else {
        rows::group(ui, cx, "", false, |group| group.fact(words.line(line).row()));
        let known = match param.options.as_slice() {
            [] => pick::of(&param.takes, &param.autogroups, names),
            options => options.iter().map(|one| one.value.as_str()).collect(),
        };
        if param.multi {
            items.list(ui, t, cx, &param.label, &known);
        } else {
            items.field(ui, t, cx, &param.label, &known);
        }
    }
}

/// Where it is, what it is about, and what is wrong.
fn problem(i18n: &I18n, template: &Template, problem: &Problem) -> String {
    let param = template.params.iter().find(|param| param.id == problem.param);
    let what = param.map_or(problem.param.as_str(), |param| &param.label);
    let mut parts = vec![words::code(i18n, "ptpl-problem", &problem.code)];
    if !what.is_empty() {
        parts.insert(0, what.to_owned());
    }
    if !problem.value.is_empty() {
        parts.push(short(&problem.value, pick::LONGEST));
    }
    if !problem.existing.is_empty() {
        parts.push(i18n.tf("ptpl-existing", &[("value", short(&problem.existing, pick::LONGEST).into())]));
    }
    parts.join(": ")
}

/// Returns a line that was clicked.
fn noted(ui: &mut Ui, t: &Tokens, cx: &Cx, noted: &Noted) -> Option<Said> {
    let mut said = None;
    if !noted.text.is_empty() {
        rows::group(ui, cx, "", false, |group| {
            group.fact(Words::new(cx, "ptpl-noted", &[]).state(Tone::Info, noted.text.clone()).row());
        });
    }
    ui.horizontal_wrapped(|ui| {
        for line in &noted.lines {
            let words = cx.i18n.tf("whocan-line", &[("line", (*line).into())]);
            if ui.add(parts::button(t, &words, false)).clicked() {
                said = Some(Said::Go(*line, 1));
            }
        }
    });
    for device in &noted.devices {
        let why = words::code(cx.i18n, "ptpl-relay", &device.code);
        parts::status(ui, t, Tone::Warn, &format!("{}: {why}", short(&device.detail, pick::LONGEST)));
    }
    if !noted.broad.is_empty() {
        let names = short(&noted.broad.join(", "), pick::LONGEST);
        parts::status(ui, t, Tone::Warn, &cx.i18n.tf("ptpl-broad", &[("names", names.into())]));
    }
    said
}

fn plan_ui(ui: &mut Ui, t: &Tokens, cx: &Cx, template: &Template, plan: &Plan, idle: bool) -> Option<Said> {
    let mut said = None;
    pick::missing(ui, t, cx, &plan.missing);
    for (tone, all) in [(Tone::Bad, &plan.problems), (Tone::Warn, &plan.hints)] {
        for one in all {
            parts::status(ui, t, tone, &problem(cx.i18n, template, one));
        }
    }
    for (n, one) in plan.noted.iter().enumerate() {
        said = ui.push_id(("noted", n), |ui| noted(ui, t, cx, one)).inner.or(said);
    }
    if plan.kept > 0 {
        parts::hint(ui, t, &cx.i18n.tf("ptpl-kept", &[("count", plan.kept.into())]));
    }
    // Both or nothing: a text whose difference was not shown is never taken.
    let Some(diff) = plan.diff.as_ref().filter(|_| plan.problems.is_empty() && !plan.text.is_empty()) else {
        return said;
    };
    review::risks(ui, t, cx, diff);
    review::changes(ui, t, cx, diff);
    parts::hint(ui, t, &cx.t("ptpl-add-info"));
    if ui.add_enabled(idle, parts::button(t, &cx.t("ptpl-add"), true)).clicked() {
        said = Some(Said::Text(plan.text.clone()));
    }
    said
}

#[cfg(test)]
impl Page {
    /// As if the plan of the open form was asked for.
    pub fn wait(&mut self, edit: u64, job: crate::ui::Job) {
        let form = self.form.as_ref().expect("a template is open");
        self.plan.send((edit, form.template.id.clone(), form.values()), job);
    }
}

/// Where the published templates are, as the layer has them: shown before the
/// first download.
const TEMPLATES_URL: &str = "https://bropines.github.io/tailsocks/templates/index.json";

/// The row that downloads newer templates, and what came of it.
fn download_ui(download: &mut Asked<(), Update>, ui: &mut Ui, t: &Tokens, cx: &Cx, profile: &str, found: &Templates) {
    let busy = download.is_waiting();
    let remote = found.remote.as_ref();
    let now = super::super::super::device::now();
    let (tone, line) = match remote {
        _ if busy => (Tone::Info, cx.t("ptpl-downloading")),
        Some(r) if !r.error.is_empty() => {
            (Tone::Warn, cx.i18n.tf("ptpl-download-failed", &[("error", r.error.clone().into())]))
        }
        Some(r) if r.updated_at > 0 => {
            let ago = text::ago(cx.i18n, r.updated_at, now);
            (Tone::Plain, cx.i18n.tf("ptpl-download-when", &[("ago", ago.into()), ("count", r.used.into())]))
        }
        _ => (Tone::Plain, String::new()),
    };
    let source = remote.map_or(TEMPLATES_URL, |r| r.url.as_str());
    let words = Words::new(cx, "ptpl-download", &[])
        .more(&cx.i18n.tf("ptpl-download-info", &[("url", source.into())]))
        .state(tone, line)
        .blocked(rows::offline(cx));
    let clicked = rows::group(ui, cx, "", busy, |group| group.link(words.row()).clicked());
    if clicked && !busy && !text::offline(cx) {
        let call = Call::AdminPolicyTemplatesUpdate { profile: profile.to_owned(), russian: cx.i18n.is("ru") };
        download.send((), cx.call(ui, call));
    }
    match download.get(&()) {
        Some(Ok(done)) => {
            let text = cx.i18n.tf("ptpl-download-done", &[("added", done.added.into()), ("newer", done.newer.into())]);
            parts::status(ui, t, Tone::Info, &text);
            if !done.not_kept.is_empty() {
                let text = cx.i18n.tf("ptpl-download-not-kept", &[("error", done.not_kept.clone().into())]);
                parts::status(ui, t, Tone::Warn, &text);
            }
            for skipped in &done.skipped {
                let args = [("file", text::short(&skipped.file).into()), ("reason", skipped.reason.clone().into())];
                parts::hint(ui, t, &cx.i18n.tf("ptpl-download-skipped", &args));
            }
        }
        Some(Err(error)) => text::error(ui, t, cx, error),
        None => {}
    }
}

#[cfg(test)]
mod tests {
    use super::super::words::tests::codes;
    use super::*;

    fn param(id: &str, kind: &str, multi: bool, items: &[&str]) -> Param {
        let items = items.iter().map(|item| (*item).to_owned()).collect();
        Param { id: id.into(), kind: kind.into(), label: id.to_uppercase(), multi, items, ..Param::default() }
    }

    #[test]
    fn the_form_begins_with_the_defaults() {
        let params = vec![
            param("one", "tag", false, &["tag:a"]),
            param("many", "selector", true, &["a", "b"]),
            param("new", "text", false, &[]),
            Param { on: true, ..param("on", "bool", false, &[]) },
        ];
        let mut form = Form::new(&Template { params, ..Template::default() });
        let values = |form: &Form| -> Vec<(String, String, bool)> {
            form.values().into_iter().map(|v| (v.param, v.items.join(","), v.on)).collect()
        };
        let value = |id: &str, items: &str, on| (id.to_owned(), items.to_owned(), on);
        let first = [value("one", "tag:a", false), value("many", "a,b", false), value("new", "", false)];
        assert_eq!(values(&form), [&first[..], &[value("on", "", true)]].concat());
        form.values[0].0.type_in("tag:b");
        assert_eq!(values(&form)[0].1, "tag:b", "one value is replaced");
    }

    #[test]
    fn every_code_has_a_text() {
        let mut problems =
            codes(include_str!("../../../../../../go/internal/policy/templateplan.go"), "TemplateIssueKind");
        problems.extend(codes(include_str!("../../../../../../go/internal/policy/selectors.go"), "Problem"));
        let relays = codes(include_str!("../../../../../../go/internal/policy/templateplan.go"), "RelayProblem");
        let index = include_str!("../../../../../../go/internal/policy/templates/index.json");
        assert!(problems.len() >= 16 && relays.len() == 3, "{problems:?} {relays:?}");
        assert!(index.contains("\"tailsocks-remote\""));
        for (language, device) in [("en", "phones and TVs"), ("ru", "телефонами и ТВ")] {
            let i18n = I18n::new(Some(language));
            let here = ["", "-info"].map(|end| i18n.t(&format!("ptpl-here-tailsocks-remote{end}"))).join(" ");
            assert!(here.contains(device) && here.contains("28115"), "{language}: {here}");
        }
        let categories = [
            "access",
            "baseline",
            "dns",
            "exit-nodes",
            "funnel",
            "guests",
            "k8s",
            "relays",
            "remote-management",
            "ssh",
            "subnets",
            "taildrive",
        ];
        for language in ["en", "ru"] {
            let i18n = I18n::new(Some(language));
            for (prefix, all) in [
                ("ptpl-problem", problems.as_slice()),
                ("ptpl-relay", relays.as_slice()),
                ("ptpl-category", &categories),
            ] {
                for code in all {
                    assert!(i18n.has(&format!("{prefix}-{}", code.replace('_', "-"))), "{language}: {prefix} {code}");
                }
            }
            let template = Template { params: vec![param("who", "user", false, &[])], ..Template::default() };
            let new =
                Problem { code: "a_new_one".into(), param: "who".into(), value: "V".into(), existing: "E".into() };
            let words = problem(&i18n, &template, &new);
            assert!(["a_new_one", "WHO", "V", "E"].iter().all(|part| words.contains(part)), "{words}");
        }
    }
}
