//! Saving settings in a file, and taking them from one. The logic is in
//! [`crate::backup`].

use eframe::egui::{Context, Ui};

use super::Screen;
use super::rows::{self, Words};
use crate::backup::apply::{Outcome, Part};
use crate::backup::fields::{self, Private};
use crate::backup::file::{self, File, Wrong, short};
use crate::design::{Tone, parts};
use crate::export::{Export, What};
use crate::general::General;
use crate::general::store::NotSaved;
use crate::system::{Pick, Picked, System, Task};
use crate::ui::Cx;
use import::Import;

mod copy;
mod import;

/// The longest name of an account in a row, in characters.
const NAME: usize = 40;

pub fn ui(screen: &mut Screen, ui: &mut Ui, cx: &mut Cx) {
    let general = screen.general.general.clone();
    screen.backup.ui(ui, cx, &general);
    parts::gap(ui);
    screen.backup.copy.ui(ui, cx, &general);
}

/// What runs for an import. Meanwhile nothing is exported, and the other way
/// round.
enum Work {
    Choose(Task<Picked>),
    Read(Task<Result<File, Wrong>>),
}

enum Problem {
    NoDialog,
    Wrong(Wrong),
}

#[derive(Default)]
pub struct Section {
    system: System,
    /// The private kinds of data that will be in the file. Never saved.
    wanted: Vec<Private>,
    work: Option<Work>,
    problem: Option<Problem>,
    import: Option<Import>,
    copy: copy::Section,
}

impl Section {
    fn ui(&mut self, ui: &mut Ui, cx: &Cx, general: &General) {
        self.update(ui.ctx(), cx);
        self.export_ui(ui, cx, general);
        parts::gap(ui);
        self.import_ui(ui, cx, general);
    }

    /// Looks for answers.
    fn update(&mut self, ctx: &Context, cx: &Cx) {
        match self.work.take() {
            None => {}
            Some(Work::Choose(task)) => match task.take() {
                None => self.work = Some(Work::Choose(task)),
                Some(Picked::Canceled) => {}
                Some(Picked::NoDialog) => self.problem = Some(Problem::NoDialog),
                Some(Picked::Paths(paths)) => {
                    let task = paths.into_iter().next().map(|path| Task::run(ctx, move || file::read(&path)));
                    self.work = task.map(Work::Read);
                }
            },
            Some(Work::Read(task)) => match task.take() {
                None => self.work = Some(Work::Read(task)),
                Some(Ok(file)) => self.import = Some(Import::new(file, &cx.view.snapshot.accounts)),
                Some(Err(wrong)) => self.problem = Some(Problem::Wrong(wrong)),
            },
        }
    }

    fn export_ui(&mut self, ui: &mut Ui, cx: &Cx, general: &General) {
        let accounts = &cx.view.snapshot.accounts;
        let busy = self.is_busy(general);
        let mut save = false;
        rows::group(ui, cx, "", busy, |group| {
            let words = Words::new(cx, "backup-export", &["backup-export-hint", "backup-export-left-out"]);
            let words = words.line(cx.t("backup-export-line")).blocked(rows::offline(cx));
            save = group.button(words.row(), &cx.t("backup-export-button")).clicked();
            let mut names = Vec::new();
            let broken: Vec<_> = fields::broken(general).iter().map(|field| cx.t(field.title)).collect();
            if !broken.is_empty() {
                let words = Words::new(cx, "backup-broken-here", &["backup-layout-broken"]);
                group.fact(words.state(Tone::Warn, broken.join(", ")).row());
            }
            let mut missing = Words::new(cx, "backup-missing", &["backup-missing-hint"]);
            for account in accounts {
                let fields = file::missing(account);
                if !fields.is_empty() {
                    let name = short(&account.name, NAME);
                    let titles: Vec<_> = fields.iter().map(|field| cx.t(field.title)).collect();
                    missing = missing.more(&format!("{name}: {}", titles.join(", ")));
                    names.push(name);
                }
            }
            if !names.is_empty() {
                group.fact(missing.state(Tone::Unknown, names.join(", ")).row());
            }
        });
        parts::gap(ui);
        rows::group(ui, cx, "backup-also", busy, |group| {
            for (private, title, line, info) in [
                (Private::Names, "backup-names", "backup-names-line", "backup-names-hint"),
                (Private::Networks, "backup-networks", "backup-networks-line", "backup-networks-hint"),
                (Private::Dns, "backup-dns", "backup-dns-line", "backup-dns-hint"),
                (Private::Proxy, "backup-proxy", "backup-proxy-line", "backup-proxy-hint"),
            ] {
                let words = Words::new(cx, title, &[info]).line(cx.t(line));
                match rows::switch(group, &words, Some(self.wanted.contains(&private))) {
                    Some(true) => self.wanted.push(private),
                    Some(false) => self.wanted.retain(|wanted| *wanted != private),
                    None => {}
                }
            }
        });
        let failed = |why: String| Words::new(cx, "backup-not-saved", &[]).state(Tone::Bad, why);
        let result = match general.exports.of(What::Settings) {
            None | Some(Export::Choosing | Export::Writing | Export::Backup(..) | Export::Refused(_)) => None,
            Some(Export::Saved(path, _)) => Some(Words::new(cx, "backup-saved", &[]).line(path.display().to_string())),
            Some(Export::NoDialog) => Some(failed(cx.t("backup-no-dialog"))),
            Some(Export::Failed(why)) => Some(failed(why)),
        };
        if let Some(words) = result {
            rows::problem(ui, cx, "saved", &words);
        }
        if save {
            let text = file::write(general, accounts, &self.wanted);
            let place = (self.system.pick)(ui.ctx(), Pick::Save(file::NAME));
            general.exports.start(What::Settings, place, text.into_bytes(), 0);
        }
    }

    fn is_busy(&self, general: &General) -> bool {
        self.work.is_some() || general.exports.is_running(What::Settings)
    }

    fn import_ui(&mut self, ui: &mut Ui, cx: &Cx, general: &General) {
        let results = general.imported.all();
        let busy = self.is_busy(general) || results.iter().any(|part| part.running);
        let choose = rows::group(ui, cx, "", busy, |group| {
            let words = Words::new(cx, "backup-import", &["backup-import-hint", "backup-import-never"]);
            let words = words.line(cx.t("backup-import-line")).blocked(rows::offline(cx));
            group.button(words.row(), &cx.t("backup-import-button")).clicked()
        });
        if let Some(problem) = &self.problem {
            let why = match problem {
                Problem::NoDialog => cx.t("backup-no-dialog"),
                Problem::Wrong(wrong) => wrong.text(cx.i18n),
            };
            rows::problem(ui, cx, "file", &Words::new(cx, "backup-refused", &[]).state(Tone::Bad, why));
        }
        for (n, part) in results.iter().enumerate() {
            parts::gap(ui);
            if ui.push_id(("import result", n), |ui| result_ui(ui, cx, part)).inner {
                general.imported.forget(part.id());
            }
        }
        if self.import.as_mut().is_some_and(|import| import.ui(ui, cx, general)) {
            self.import = None;
        }
        if choose {
            (self.import, self.problem) = (None, None);
            self.work = Some(Work::Choose((self.system.pick)(ui.ctx(), Pick::File)));
        }
    }
}

/// What became of one setting.
fn outcome(cx: &Cx, outcome: &Outcome) -> (Tone, String) {
    match outcome {
        Outcome::Waiting => (Tone::Idle, cx.t("backup-waiting")),
        Outcome::Saved => (Tone::Good, cx.t("backup-done")),
        Outcome::Failed(why) => (Tone::Bad, why.reason(cx.i18n)),
        Outcome::Unknown(why) => {
            let reason = [("reason", why.reason(cx.i18n).into())];
            (Tone::Unknown, cx.i18n.tf("backup-unknown", &reason))
        }
        Outcome::NotTried => (Tone::Warn, cx.t("backup-not-tried")),
        Outcome::NotSaved(NotSaved::NotFirst) => (Tone::Bad, cx.t("general-not-first-short")),
        Outcome::NotSaved(NotSaved::Broken) => (Tone::Bad, cx.t("general-broken-title")),
        Outcome::NotSaved(NotSaved::Failed(why)) => (Tone::Bad, why.clone()),
    }
}

/// Only if all of them are saved, it says so. Returns whether the user has
/// seen it.
fn result_ui(ui: &mut Ui, cx: &Cx, part: &Part) -> bool {
    let name = part.account.as_ref().map_or_else(|| cx.t("backup-app"), |(_, name)| short(name, NAME));
    let (saved, all) = (part.saved(), part.items.len());
    let args = [("saved", (saved as i64).into()), ("count", (all as i64).into())];
    let words = Words::named(cx.i18n.tf("backup-result", &[("name", name.into())]));
    rows::group(ui, cx, "", false, |group| {
        let seen = if part.running {
            group.fact(words.state(Tone::Busy, cx.t("backup-running")).row());
            false
        } else if part.is_unknown() {
            let words = words.state(Tone::Unknown, cx.t("backup-result-unknown")).more(&cx.t("backup-look-hint"));
            group.button(words.blocked(rows::offline(cx)).row(), &cx.t("backup-look")).clicked()
        } else {
            let words = match saved == all {
                true => words.state(Tone::Good, cx.i18n.tf("backup-result-all", &args)),
                false => words.state(Tone::Bad, cx.i18n.tf("backup-result-some", &args)),
            };
            group.button(words.row(), &cx.t("app-dismiss")).clicked()
        };
        for (field, result) in &part.items {
            let (tone, line) = outcome(cx, result);
            let words = Words::new(cx, field.title, &[]).state(tone, line);
            let until_quit = matches!(result, Outcome::NotSaved(_)).then(|| cx.t("general-not-saved"));
            group.fact(words.more(&until_quit.unwrap_or_default()).row());
        }
        seen
    })
}

#[cfg(test)]
mod tests;
