//! What the import of the saved proxies in a backup would do, and the question
//! before it. The logic is in [`crate::backup::copy::presets`].

use eframe::egui::{Label, RichText, Ui};
use tailsocks_backend::protocol::backup::BackupPreset;

use super::super::super::super::page;
use super::super::super::rows::{self, Words};
use super::super::NAME;
use super::plan::{Click, TEXT};
use crate::backup::copy::presets::{Action, Choice, action};
use crate::backup::copy::restore::{self, Opened};
use crate::backup::file::short;
use crate::design::Tone;
use crate::design::parts::{self, Group};
use crate::general::General;
use crate::ui::Cx;

pub fn ui(
    ui: &mut Ui,
    cx: &Cx,
    general: &General,
    opened: &mut Opened,
    asking: &mut Option<Choice>,
    busy: bool,
) -> Option<Click> {
    if opened.contents.proxy_presets.is_empty() || opened.is_done(opened.presets_place()) {
        *asking = None;
        return None;
    }
    let choice = opened.presets_choice();
    let (mut turned, mut look, mut asks) = (Vec::new(), false, false);
    parts::gap(ui);
    rows::group(ui, cx, "enc-presets", busy, |group| {
        for (n, preset) in opened.contents.proxy_presets.iter().enumerate() {
            if let Some(yes) = row(group, cx, preset, opened.replaces(n)) {
                turned.push((n, yes));
            }
        }
        let problem = &opened.contents.proxy_presets_problem;
        if !problem.is_empty() {
            let words = Words::new(cx, "enc-presets-cannot", &[]).state(Tone::Bad, problem.clone());
            look = group.button(words.row(), &cx.t("enc-look")).clicked();
            return;
        }
        let args = [("added", (choice.add as i64).into()), ("replaced", (choice.replace.len() as i64).into())];
        let words = Words::new(cx, "enc-presets-import", &["enc-presets-hint"]);
        let unknown = general.restores.is_unknown().then(|| cx.t("backup-look-first"));
        let nothing = choice.is_empty().then(|| cx.t("backup-same"));
        let words = words.line(cx.i18n.tf("enc-presets-line", &args));
        let words = words.blocked(rows::offline(cx).or(unknown).or(nothing));
        asks = group.button(words.row(), &cx.t("enc-presets-button")).clicked();
        // After a refusal there may be something else to see.
        if general.restores.last().is_some_and(|last| last.presets && opened.has_started(&last)) {
            look = group.button(Words::new(cx, "enc-presets-look", &[]).row(), &cx.t("enc-look")).clicked();
        }
    });
    if asks && turned.is_empty() {
        *asking = Some(choice);
    }
    for (n, yes) in turned {
        opened.replace(n, yes);
    }
    question(ui, cx, general, opened, asking, busy);
    look.then_some(Click::Look(None))
}

/// The address without its login, and what happens to it.
fn line(cx: &Cx, preset: &BackupPreset) -> String {
    let new = || ("new", short(&preset.proxy, TEXT).into());
    let here = || ("name", short(&preset.here, NAME).into());
    let line = match action(preset) {
        Action::Add if !preset.here.is_empty() => cx.i18n.tf("enc-presets-add-like", &[new(), here()]),
        Action::Add => cx.i18n.tf("enc-presets-add", &[new()]),
        Action::Replace if preset.now == preset.proxy => cx.i18n.tf("enc-presets-other-login", &[new()]),
        Action::Replace => cx.i18n.tf("enc-presets-replace", &[("now", short(&preset.now, TEXT).into()), new()]),
        Action::Same => cx.i18n.tf("enc-presets-same", &[new(), here()]),
        Action::Several => cx.i18n.tf("enc-presets-several", &[new()]),
        Action::Unknown => cx.i18n.tf("enc-presets-unknown", &[new()]),
    };
    if preset.login { format!("{line}. {}", cx.t("enc-presets-login")) } else { line }
}

/// Returns what the user turns the replacing to. The others are only shown.
fn row(group: &mut Group, cx: &Cx, preset: &BackupPreset, replaces: bool) -> Option<bool> {
    let (words, line) = (Words::named(short(&preset.name, NAME)), line(cx, preset));
    match action(preset) {
        Action::Replace => return rows::switch(group, &words.state(Tone::Warn, line), Some(replaces)),
        Action::Add | Action::Same => group.fact(words.line(line).row()),
        Action::Several | Action::Unknown => group.fact(words.state(Tone::Info, line).row()),
    }
    None
}

/// It says what is added, what is replaced, and what stays.
fn question(ui: &Ui, cx: &Cx, general: &General, opened: &mut Opened, asking: &mut Option<Choice>, busy: bool) {
    let choice = opened.presets_choice();
    if busy || choice.is_empty() || asking.as_ref() != Some(&choice) {
        *asking = None;
        return;
    }
    let question = page::Question {
        id: "import saved proxies",
        title: &cx.t("enc-presets-ask"),
        yes: &cx.t("enc-presets-yes"),
        cancel: &cx.t("app-cancel"),
        can: rows::offline(cx).is_none(),
    };
    let presets = || opened.contents.proxy_presets.iter().enumerate();
    let of = |wanted: &dyn Fn(usize, Action) -> bool| -> Vec<&BackupPreset> {
        presets().filter(|(n, preset)| wanted(*n, action(preset))).map(|(_, preset)| preset).collect()
    };
    let is_replaced = |n: usize| choice.replace.contains(&n);
    let added = of(&|_, action| action == Action::Add);
    let replaced = of(&|n, _| is_replaced(n));
    let kept = of(&|n, action| action != Action::Add && !is_replaced(n));
    let answer = question.ask(ui.ctx(), &page::tokens(ui.ctx(), cx), |ui| {
        let mut say = |text: RichText| _ = ui.add(Label::new(text).wrap());
        for (title, all) in [("enc-presets-added", added), ("enc-presets-replaced", replaced)] {
            if !all.is_empty() {
                say(RichText::new(cx.t(title)).strong());
                all.iter()
                    .for_each(|preset| say(format!("{}. {}", short(&preset.name, NAME), line(cx, preset)).into()));
            }
        }
        if !kept.is_empty() {
            let names: Vec<_> = kept.iter().map(|preset| short(&preset.name, NAME)).collect();
            say(cx.i18n.tf("enc-presets-kept", &[("names", names.join(", ").into())]).into());
        }
        say(cx.t("enc-presets-hint").into());
    });
    if answer == Some(true) {
        restore::start_presets(cx.backend, &general.restores, ui.ctx(), opened, choice);
    }
    if answer.is_some() {
        *asking = None;
    }
}
