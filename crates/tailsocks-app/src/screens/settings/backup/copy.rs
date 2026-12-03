//! Encrypted backups: making one and opening one. What it would change is in
//! [`plan`]. The logic is in [`crate::backup::copy`].

use std::path::PathBuf;

use eframe::egui::text_edit::TextEditState;
use eframe::egui::{Context, Id, TextEdit, Ui};

use super::import::Import;
use super::{NAME, Words, rows};
use crate::backup::copy::create;
use crate::backup::copy::presets::Choice;
use crate::backup::copy::restore::{self, Opened};
use crate::backup::file::short;
use crate::design::parts::{self, Group};
use crate::design::{Icon, Tone};
use crate::errors::Failure;
use crate::export::{Export, What};
use crate::general::General;
use crate::system::{Pick, Picked, System, Task};
use crate::ui::Cx;

mod plan;
mod presets;

/// The fields with a password: two for a new backup, and one to open one.
const FIELDS: [&str; 3] = ["first", "second", "open"];

fn field(name: &str) -> Id {
    Id::unique(("backup password", name))
}

/// What Undo would bring back must be gone too.
fn clear(ctx: &Context, name: &str) {
    if let Some(mut state) = TextEditState::load(ctx, field(name)) {
        state.clear_undoer();
        state.store(ctx, field(name));
    }
}

/// What runs for a restore. A new one, or closing the file, drops it, and
/// then nobody gets its answer.
enum Work {
    Choose(Task<Picked>),
    Open(Task<Result<Opened, Failure>>),
}

enum Problem {
    NoDialog,
    Failed(Failure),
}

#[derive(Default)]
pub struct Section {
    pub system: System,
    /// What is typed, in the order of [`FIELDS`], until it is used.
    passwords: [String; 3],
    work: Option<Work>,
    problem: Option<Problem>,
    /// The chosen file, until it is open.
    file: Option<PathBuf>,
    opened: Option<Opened>,
    /// The app's own settings in it, which need no password any more.
    app: Option<Import>,
    asking: Option<plan::Asked>,
    asking_presets: Option<Choice>,
}

impl Section {
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, general: &General) {
        self.update(cx, general);
        ui.push_id("encrypted backup", |ui| {
            self.create_ui(ui, cx, general);
            parts::gap(ui);
            self.open_ui(ui, cx, general);
            plan::result(ui, cx, general);
            self.plan_ui(ui, cx, general);
        });
    }

    /// Takes what was typed. It stays nowhere in the fields.
    fn take(&mut self, ctx: &Context, n: usize) -> String {
        clear(ctx, FIELDS[n]);
        std::mem::take(&mut self.passwords[n])
    }

    /// Forgets the file and its password. The user may still want the app's
    /// settings from it.
    fn close(&mut self) {
        (self.work, self.file, self.opened) = (None, None, None);
        (self.asking, self.asking_presets) = (None, None);
    }

    /// Looks for answers.
    fn update(&mut self, cx: &Cx, general: &General) {
        match self.work.take() {
            None => {}
            Some(Work::Choose(task)) => match task.take() {
                None => self.work = Some(Work::Choose(task)),
                Some(Picked::Canceled) => {}
                Some(Picked::NoDialog) => self.problem = Some(Problem::NoDialog),
                Some(Picked::Paths(paths)) => self.file = paths.into_iter().next(),
            },
            Some(Work::Open(task)) => match task.take() {
                None => self.work = Some(Work::Open(task)),
                Some(Ok(opened)) => {
                    if self.file.take().is_some() {
                        let app = opened.app();
                        self.app = app.map(|file| Import::new(file, &cx.view.snapshot.accounts));
                    }
                    self.opened = Some(opened);
                }
                Some(Err(e)) => {
                    // The plan that was shown is no longer certain.
                    (self.opened, self.asking, self.asking_presets) = (None, None, None);
                    self.problem = Some(Problem::Failed(e));
                }
            },
        }
        if plan::was_restored(general, self.opened.as_mut()) {
            self.close();
        }
    }

    fn password(&mut self, group: &mut Group, cx: &Cx, n: usize, words: &Words, title: &str) {
        group.custom(words.row(), rows::FIELD, |ui| {
            let edit = TextEdit::singleline(&mut self.passwords[n]).password(true).id(field(FIELDS[n]));
            rows::field(ui, cx, title, edit);
        });
    }

    fn create_ui(&mut self, ui: &mut Ui, cx: &Cx, general: &General) {
        let busy = general.exports.is_running(What::Backup);
        let save = rows::group(ui, cx, "", busy, |group| {
            let words = Words::new(cx, "enc-create", &["enc-create-hint"]);
            group.fact(words.line(cx.t("enc-create-line")).row());
            group.fact(Words::new(cx, "enc-in", &["enc-in-hint"]).line(cx.t("enc-in-line")).row());
            let words = Words::new(cx, "enc-out", &["enc-out-hint"]);
            group.fact(words.state(Tone::Info, cx.t("enc-out-line")).row());
            let words = Words::new(cx, "enc-password", &["enc-password-hint"]);
            let words = words.state(Tone::Warn, cx.t("enc-password-line"));
            self.password(group, cx, 0, &words, "enc-password");
            self.password(group, cx, 1, &Words::new(cx, "enc-password-again", &[]), "enc-password-again");
            let wrong = create::wrong(&self.passwords[0], &self.passwords[1]).map(|why| cx.t(why));
            let words = Words::new(cx, "enc-save", &[]).blocked(rows::offline(cx).or(wrong));
            group.button(words.row(), &cx.t("enc-save-button")).clicked()
        });
        let failed = |why: String| Words::new(cx, "enc-not-saved", &[]).state(Tone::Bad, why);
        let result = match general.exports.of(What::Backup) {
            Some(Export::Backup(path, unknown, has_presets)) => {
                let words = Words::new(cx, "enc-saved", &[]).more(&path.display().to_string());
                let mut names: Vec<_> = unknown.iter().map(|name| short(name, NAME)).collect();
                let words = if has_presets { words } else { words.more(&cx.t("enc-presets-old-layer")) };
                if !has_presets {
                    names.push(cx.t("enc-presets"));
                }
                Some(match names.is_empty() {
                    true => words.state(Tone::Good, path.display().to_string()),
                    false => {
                        let line = cx.i18n.tf("enc-unknown", &[("names", names.join(", ").into())]);
                        let words = words.state(Tone::Unknown, line);
                        if unknown.is_empty() { words } else { words.more(&cx.t("enc-unknown-hint")) }
                    }
                })
            }
            Some(Export::Refused(e)) => Some(failed(e.reason(cx.i18n))),
            Some(Export::Failed(why)) => Some(failed(why)),
            Some(Export::NoDialog) => Some(failed(cx.t("backup-no-dialog"))),
            None | Some(Export::Choosing | Export::Writing | Export::Saved(..)) => None,
        };
        if let Some(words) = result {
            rows::problem(ui, cx, "created", &words);
        }
        if save {
            let password = self.take(ui.ctx(), 0);
            self.take(ui.ctx(), 1);
            let (backend, app) = (cx.backend.clone(), create::app(general));
            let place = (self.system.pick)(ui.ctx(), Pick::Save(create::NAME));
            let make = move |path: &std::path::Path| create::run(&backend, app, password, path);
            general.exports.start_with(What::Backup, place, make);
        }
    }

    fn open_ui(&mut self, ui: &mut Ui, cx: &Cx, general: &General) {
        let reading = matches!(self.work, Some(Work::Open(_)));
        let busy = self.work.is_some() || general.restores.is_running();
        let (mut choose, mut open, mut close) = (false, false, false);
        rows::group(ui, cx, "", busy, |group| {
            let words = Words::new(cx, "enc-open", &["enc-open-hint"]);
            let words = words.line(cx.t("enc-open-line")).blocked(rows::offline(cx));
            choose = group.button(words.row(), &cx.t("enc-choose")).clicked();
            if let Some(path) = &self.file {
                let name = path.file_name().unwrap_or_default().to_string_lossy();
                let name = Words::named(short(&name, NAME)).more(&path.display().to_string());
                close = group.button(name.row().icon(Icon::File), &cx.t("backup-file-close")).clicked();
                let words = Words::new(cx, "enc-password", &["enc-open-password-hint"]);
                self.password(group, cx, 2, &words, "enc-password");
                let empty = self.passwords[2].is_empty().then(|| cx.t("enc-password-empty"));
                let words = Words::new(cx, "enc-show", &[]).blocked(rows::offline(cx).or(empty));
                open = group.button(words.row(), &cx.t("enc-show-button")).clicked();
            }
        });
        if reading {
            parts::waiting(ui, &cx.t("enc-reading"));
        }
        if let Some(problem) = &self.problem {
            let why = match problem {
                Problem::NoDialog => cx.t("backup-no-dialog"),
                Problem::Failed(e) => e.reason(cx.i18n),
            };
            rows::problem(ui, cx, "opened", &Words::new(cx, "enc-refused", &[]).state(Tone::Bad, why));
        }
        if choose || close {
            self.take(ui.ctx(), 2);
            self.close();
            (self.app, self.problem) = (None, None);
        }
        if choose {
            self.work = Some(Work::Choose((self.system.pick)(ui.ctx(), Pick::File)));
        }
        if open && let Some(path) = self.file.clone() {
            self.problem = None;
            let (password, backend) = (self.take(ui.ctx(), 2), cx.backend.clone());
            let task = Task::run(ui.ctx(), move || restore::open(&backend, path, password));
            self.work = Some(Work::Open(task));
        }
    }

    fn plan_ui(&mut self, ui: &mut Ui, cx: &Cx, general: &General) {
        let busy = self.work.is_some() || general.restores.is_running();
        if self.app.as_mut().is_some_and(|app| ui.push_id("app", |ui| app.ui(ui, cx, general)).inner) {
            self.app = None;
        }
        let Some(opened) = &mut self.opened else { return };
        let click = plan::ui(ui, cx, general, opened, &mut self.asking, busy);
        match click.or(presets::ui(ui, cx, general, opened, &mut self.asking_presets, busy)) {
            None => {}
            Some(plan::Click::Close) => {
                self.close();
                self.app = None;
            }
            Some(plan::Click::Look(target)) => {
                (self.asking, self.asking_presets, self.problem) = (None, None, None);
                let task = Task::run(ui.ctx(), opened.look_again(cx.backend, target));
                self.work = Some(Work::Open(task));
            }
        }
    }
}

#[cfg(test)]
mod tests;
