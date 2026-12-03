//! What a file would change, with the choice of it. Only a click on the button
//! of the app or of an account changes that one, and what is less safe needs
//! the answer to a question.

use std::collections::HashMap;

use eframe::egui::{Label, RichText, Ui};
use serde_json::Value;
use tailsocks_backend::{Account, Link, Process};

use super::super::super::page;
use super::super::rows::{self, Words};
use super::NAME;
use crate::backup::apply;
use crate::backup::fields::Kind as FieldKind;
use crate::backup::file::{File, short};
use crate::backup::plan::{self, Change};
use crate::design::parts::{self, Group};
use crate::design::{Icon, Tone};
use crate::experimental::{self, Feature, There};
use crate::general::General;
use crate::home::layout::Kind;
use crate::home::layout::portable::Here;
use crate::ui::Cx;

/// How many places that are not known are named, and how long each may be.
const MAX_UNKNOWN: usize = 10;
const MAX_PLACE: usize = 60;

pub struct Import {
    file: File,
    /// The ID of the account that gets the settings of each one in the file.
    targets: Vec<Option<String>>,
    /// What the user has turned on or off, by part and key. 0 is the app, and
    /// the accounts of the file come after it.
    choices: HashMap<(usize, &'static str), bool>,
    asking: Option<Asked>,
}

/// What the question is about. If anything of it changes, it closes.
#[derive(PartialEq)]
struct Asked {
    part: usize,
    account: Option<String>,
    changes: Vec<(&'static str, Option<Value>, Value)>,
}

/// What makes something less safe is only changed if the user turns it on.
fn is_on(choices: &HashMap<(usize, &'static str), bool>, part: usize, change: &Change) -> bool {
    let chosen = choices.get(&(part, change.field.key)).copied();
    change.blocked.is_none() && chosen.unwrap_or(!change.risky)
}

/// Whether what the tile shows is active or set up, or that is not known. No
/// import hides such a tile. The others show nothing that was turned on.
fn in_use(ui: &Ui, cx: &Cx, kind: Kind) -> bool {
    let feature = match kind {
        Kind::Kill => {
            let accounts = &cx.view.snapshot.accounts;
            return cx.view.link != Link::Connected || accounts.iter().any(|account| account.options.kill_switch);
        }
        Kind::SystemProxy => return true, // it is not known on this page
        Kind::Serve => Feature::Share,
        Kind::Drive => Feature::Folders,
        Kind::Managed => Feature::Remote,
        Kind::Tailcat => Feature::Tailcat,
        Kind::Admin => Feature::Admin,
        _ => return false,
    };
    experimental::in_use(ui, cx, feature) != There::No
}

/// Only if nothing else has the same name, here or in the file.
fn same_name(file: &File, name: &str, accounts: &[Account]) -> Option<String> {
    let mut same = accounts.iter().filter(|account| account.name == name);
    let account = same.next()?;
    let in_file = file.accounts.iter().filter(|saved| saved.name == name).count();
    (!name.is_empty() && same.next().is_none() && in_file == 1).then(|| account.id.clone())
}

impl Import {
    pub fn new(file: File, accounts: &[Account]) -> Import {
        let targets = file.accounts.iter().map(|saved| same_name(&file, &saved.name, accounts)).collect();
        Import { file, targets, choices: HashMap::new(), asking: None }
    }

    #[cfg(test)]
    pub fn targets(self) -> Vec<Option<String>> {
        self.targets
    }

    /// Returns whether the user has closed it.
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, general: &General) -> bool {
        parts::gap(ui);
        let close = rows::group(ui, cx, "", false, |group| self.file_rows(group, cx));
        if !self.file.app.is_empty() {
            parts::gap(ui);
            ui.push_id(("import", 0), |ui| self.part_ui(ui, cx, general, 0));
        }
        for n in 0..self.file.accounts.len() {
            parts::gap(ui);
            ui.push_id(("import", n + 1), |ui| self.part_ui(ui, cx, general, n + 1));
        }
        close
    }

    fn file_rows(&self, group: &mut Group, cx: &Cx) -> bool {
        let version = short(&self.file.version, NAME);
        let line = cx.i18n.tf("backup-file-line", &[("version", version.into())]);
        let words = Words::new(cx, "backup-file", &[]).line(line);
        let close = group.button(words.row().icon(Icon::File), &cx.t("backup-file-close")).clicked();
        let unknown = &self.file.unknown;
        if !unknown.is_empty() {
            let count = cx.i18n.tf("backup-left-out-line", &[("count", (unknown.len() as i64).into())]);
            let words = Words::new(cx, "backup-left-out", &["backup-left-out-hint"]).state(Tone::Warn, count);
            let mut places: Vec<_> = unknown.iter().take(MAX_UNKNOWN).map(|place| short(place, MAX_PLACE)).collect();
            if unknown.len() > MAX_UNKNOWN {
                places.push("…".into());
            }
            group.fact(words.more(&places.join(", ")).row());
        }
        if !self.file.broken.is_empty() {
            let titles: Vec<_> = self.file.broken.iter().map(|field| cx.t(field.title)).collect();
            let words = Words::new(cx, "backup-broken", &["backup-broken-hint"]);
            group.fact(words.state(Tone::Warn, titles.join(", ")).row());
        }
        if self.file.app.is_empty() && self.file.accounts.is_empty() {
            group.fact(Words::new(cx, "backup-nothing", &[]).row());
        }
        close
    }

    /// The app, or an account of the file with the one that gets its settings.
    fn part_ui(&mut self, ui: &mut Ui, cx: &Cx, general: &General, part: usize) {
        let accounts = &cx.view.snapshot.accounts;
        let target = part.checked_sub(1).and_then(|n| self.targets[n].as_deref());
        let account = accounts.iter().find(|account| Some(account.id.as_str()) == target);
        let is_on = |change: &Change| is_on(&self.choices, part, change);
        let changes = match (part.checked_sub(1), account) {
            (None, _) => {
                let ids: Vec<&str> = accounts.iter().map(|account| account.id.as_str()).collect();
                let here = Here { accounts: &ids, in_use: &|kind| in_use(ui, cx, kind) };
                plan::of_app(&self.file.app, general, &here)
            }
            (Some(n), Some(account)) => plan::of_account(&self.file.accounts[n].settings, account, is_on),
            (Some(_), None) => Vec::new(),
        };
        let chosen: Vec<Change> = changes.iter().filter(|change| is_on(change)).cloned().collect();
        let running = account.is_some_and(|account| account.process != Process::Stopped);
        let restarts = if running { plan::restarts(&chosen) } else { 0 };
        let id = account.map(|account| account.id.as_str());
        let (busy, unknown) = (general.imported.is_running(), general.imported.is_unknown(id));

        let heading = if part == 0 { "backup-app" } else { "" };
        let (mut target, mut turned, mut apply) = (None, Vec::new(), false);
        rows::group(ui, cx, heading, busy, |group| {
            if part > 0 {
                target = self.target_row(group, cx, part - 1, id);
            }
            for change in &changes {
                if let Some(on) = change_row(group, cx, change, is_on(change)) {
                    turned.push(((part, change.field.key), on));
                }
            }
            if !changes.is_empty() {
                apply = apply_row(group, cx, &chosen, restarts, account, unknown);
            } else if part == 0 || account.is_some() {
                group.fact(Words::new(cx, "backup-same", &[]).row());
            }
        });
        if apply {
            let changes = chosen.iter().map(Change::id).collect();
            let asked = Asked { part, account: id.map(str::to_owned), changes };
            if chosen.iter().any(|change| change.risky) {
                self.asking = Some(asked);
            } else {
                self.apply(ui, cx, general, part, account, &chosen);
            }
        }
        // Until the next frame, what is shown is what was chosen.
        if let Some(target) = target {
            self.targets[part - 1] = target;
            self.forget(part);
        }
        self.choices.extend(turned);
        if self.asking.as_ref().is_some_and(|asked| asked.part == part) {
            let restarts = (!busy && !unknown).then_some(restarts);
            self.question(ui, cx, general, (part, account), &chosen, restarts);
        }
    }

    fn forget(&mut self, part: usize) {
        self.choices.retain(|(of, _), _| *of != part);
    }

    fn apply(
        &mut self,
        ui: &Ui,
        cx: &Cx,
        general: &General,
        part: usize,
        account: Option<&Account>,
        changes: &[Change],
    ) {
        self.asking = None;
        self.forget(part);
        match account {
            Some(a) => apply::account(cx.backend, &general.imported, ui.ctx(), (&a.id, &a.name), changes),
            None => {
                let ids: Vec<&str> = cx.view.snapshot.accounts.iter().map(|account| account.id.as_str()).collect();
                apply::app(general, ui.ctx(), &ids, changes);
            }
        }
    }

    /// Each account gets the settings of one at most. Returns another choice.
    fn target_row(&self, group: &mut Group, cx: &Cx, n: usize, id: Option<&str>) -> Option<Option<String>> {
        let name = match short(&self.file.accounts[n].name, NAME) {
            name if name.trim().is_empty() => cx.i18n.tf("backup-from-number", &[("n", (n as i64 + 1).into())]),
            name => cx.i18n.tf("backup-from", &[("name", name.into())]),
        };
        let accounts = cx.view.snapshot.accounts.iter();
        let others = |id: &str| self.targets.iter().enumerate().any(|(m, t)| m != n && t.as_deref() == Some(id));
        let free = accounts.filter(|account| !others(&account.id));
        let free = free.map(|account| (Some(account.id.clone()), short(&account.name, NAME)));
        let all: Vec<_> = std::iter::once((None, cx.t("backup-nobody"))).chain(free).collect();
        let words = Words::named(name).line(cx.t("backup-target")).blocked(rows::offline(cx));
        group.choice(words.row(), &id.map(str::to_owned), &all)
    }

    /// `restarts` is `None` if nothing can be changed now.
    fn question(
        &mut self,
        ui: &Ui,
        cx: &Cx,
        general: &General,
        (part, account): (usize, Option<&Account>),
        chosen: &[Change],
        restarts: Option<usize>,
    ) {
        let changes = chosen.iter().map(Change::id).collect();
        let now = Asked { part, account: account.map(|account| account.id.clone()), changes };
        let Some(restarts) = restarts.filter(|_| self.asking.as_ref() == Some(&now)) else {
            self.asking = None;
            return;
        };
        let name = account.map_or_else(|| cx.t("backup-app"), |account| short(&account.name, NAME));
        let question = page::Question {
            id: "import",
            title: &cx.i18n.tf("backup-question", &[("name", name.into())]),
            yes: &cx.t("backup-question-yes"),
            cancel: &cx.t("app-cancel"),
            can: account.is_none() || rows::offline(cx).is_none(),
        };
        let open = account.is_some_and(|account| !account.options.proxy_auth);
        let answer = question.ask(ui.ctx(), &page::tokens(ui.ctx(), cx), |ui| {
            let mut say = |text: RichText| _ = ui.add(Label::new(text).wrap());
            if restarts > 0 {
                say(cx.i18n.tf("backup-restarts", &[("count", (restarts as i64).into())]).into());
            }
            for change in chosen.iter().filter(|change| change.risky) {
                say(RichText::new(cx.t(change.field.title)).strong());
                say(line(cx, change).into());
                say(cx.t(change.field.why).into());
                if open && matches!(change.field.key, "open_socks" | "open_http") {
                    say(RichText::new(cx.t("more-open-no-password")).strong());
                }
            }
        });
        match answer {
            Some(true) => self.apply(ui, cx, general, part, account, chosen),
            Some(false) => self.asking = None,
            None => {}
        }
    }
}

/// Both values, as the settings page shows them.
fn line(cx: &Cx, change: &Change) -> String {
    let show = |value: &Value| change.field.show(cx.i18n, value);
    let new = ("new", show(&change.new).into());
    match &change.now {
        Some(now) => cx.i18n.tf("backup-change", &[("now", show(now).into()), new]),
        None => cx.i18n.tf("backup-change-unknown", &[new]),
    }
}

/// Returns what the user turns the change to. What cannot be changed now says
/// why, and the values are behind its "i".
fn change_row(group: &mut Group, cx: &Cx, change: &Change, on: bool) -> Option<bool> {
    let (words, line) = (Words::new(cx, change.field.title, &[]), line(cx, change));
    if let Some(why) = change.blocked {
        return rows::switch(group, &words.more(&line).blocked(Some(cx.t(why))), None);
    }
    let words = if change.risky {
        let less_safe = cx.i18n.tf("backup-less-safe", &[("change", line.into())]);
        words.state(Tone::Warn, less_safe).more(&cx.t(change.field.why))
    } else {
        words.line(line)
    };
    let words = match change.field.details(cx.i18n, &change.new) {
        Some(tiles) => words.more(&cx.i18n.tf("backup-layout-new", &[("tiles", tiles.into())])),
        None => words,
    };
    let words = match change.field.kind {
        FieldKind::Layout(_) => words.more(&cx.t("backup-layout-hint")),
        _ => words,
    };
    rows::switch(group, &words, Some(on))
}

/// Returns whether it was clicked. The restarts are named before that.
fn apply_row(
    group: &mut Group,
    cx: &Cx,
    chosen: &[Change],
    restarts: usize,
    account: Option<&Account>,
    unknown: bool,
) -> bool {
    let words = Words::new(cx, "backup-apply", &[]);
    let words = match restarts as i64 {
        0 => words.line(cx.i18n.tf("backup-chosen", &[("count", (chosen.len() as i64).into())])),
        count => {
            let line = cx.i18n.tf("backup-restarts", &[("count", count.into())]);
            words.state(Tone::Warn, line).more(&cx.t("backup-restarts-hint"))
        }
    };
    // The app's own settings do not need the layer.
    let offline = account.and_then(|_| rows::offline(cx));
    let why = offline.or_else(|| unknown.then(|| cx.t("backup-look-first")));
    let why = why.or_else(|| chosen.is_empty().then(|| cx.t("backup-none")));
    group.button(words.blocked(why).row(), &cx.t("backup-apply-button")).clicked()
}
