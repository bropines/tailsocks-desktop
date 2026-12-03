//! What the restore of each account in a backup would do, with its choices,
//! the question before it, and what became of it.

use eframe::egui::{Label, RichText, Ui};
use serde_json::Value;
use tailsocks_backend::Account;
use tailsocks_backend::protocol::backup::BackupChange;

use super::super::super::super::page;
use super::super::super::rows::{self, Words};
use super::super::NAME;
use crate::backup::copy::restore::{self, Choice, Opened, Outcome};
use crate::backup::file::short;
use crate::design::parts::{self, Group};
use crate::design::{Icon, Tone};
use crate::general::General;
use crate::ui::Cx;

/// The longest text from a file in a row, in characters.
pub const TEXT: usize = 200;

/// The account of the file and the choice that the question is about.
pub struct Asked(usize, Choice);

pub enum Click {
    Close,
    /// Look at the plans again, perhaps with another target for one account.
    Look(Option<(usize, String)>),
}

/// Whether the last restore was the last one in this file. Only one of a file
/// that is open counts, and only once.
pub fn was_restored(general: &General, opened: Option<&mut Opened>) -> bool {
    let (Some(opened), Some(last)) = (opened, general.restores.last()) else { return false };
    let done = matches!(last.outcome, Outcome::Done(_)) && opened.has_started(&last);
    done && !opened.is_done(last.account) && opened.set_done(last.account)
}

/// What became of the last restore. Only what is certain is said to be so.
pub fn result(ui: &mut Ui, cx: &Cx, general: &General) {
    let Some(last) = general.restores.last() else { return };
    let title = if last.is_new { "enc-result-new" } else { "enc-result-into" };
    let words = Words::named(match last.presets {
        true => cx.t("enc-presets"),
        false => cx.i18n.tf(title, &[("name", short(&last.name, NAME).into())]),
    });
    let with = |message: &str, reason: String| cx.i18n.tf(message, &[("reason", reason.into())]);
    let words = match &last.outcome {
        Outcome::Running => return parts::waiting(ui, &cx.t("enc-restoring")),
        Outcome::Done(warning) if last.presets && !warning.is_empty() => {
            words.state(Tone::Warn, with("enc-presets-warning", warning.clone()))
        }
        Outcome::Done(_) if last.presets => words.state(Tone::Good, cx.t("enc-presets-done")),
        Outcome::Unknown(e) if last.presets => {
            words.state(Tone::Unknown, with("enc-presets-result-unknown", e.reason(cx.i18n)))
        }
        Outcome::Done(warning) if !warning.is_empty() => words.state(Tone::Warn, with("enc-warning", warning.clone())),
        Outcome::Done(_) if last.is_new => words.state(Tone::Good, cx.t("enc-done-new")),
        Outcome::Done(_) => words.state(Tone::Good, cx.t("enc-done-into")),
        Outcome::Failed(e) => words.state(Tone::Bad, with("enc-nothing-done", e.reason(cx.i18n))),
        Outcome::Unknown(e) => words.state(Tone::Unknown, with("enc-result-unknown", e.reason(cx.i18n))),
    };
    parts::gap(ui);
    let seen = rows::group(ui, cx, "", false, |group| group.button(words.row(), &cx.t("app-dismiss")).clicked());
    if seen {
        general.restores.forget();
    }
}

pub fn ui(
    ui: &mut Ui,
    cx: &Cx,
    general: &General,
    opened: &mut Opened,
    asking: &mut Option<Asked>,
    busy: bool,
) -> Option<Click> {
    parts::gap(ui);
    let mut click = rows::group(ui, cx, "", busy, |group| {
        let version = short(&opened.contents.app_version, NAME);
        let line = cx.i18n.tf("enc-opened-line", &[("version", version.into())]);
        let words = Words::new(cx, "enc-opened", &[]).line(line).more(&opened.path().display().to_string());
        let close = group.button(words.row().icon(Icon::File), &cx.t("backup-file-close")).clicked();
        if opened.contents.accounts.is_empty() {
            group.fact(Words::new(cx, "enc-no-accounts", &[]).row());
        }
        close.then_some(Click::Close)
    });
    for n in 0..opened.contents.accounts.len() {
        if !opened.is_done(n) {
            parts::gap(ui);
            let clicked = ui.push_id(("account", n), |ui| account_ui(ui, cx, general, opened, n, asking, busy));
            click = click.or(clicked.inner);
        }
    }
    click
}

fn account_ui(
    ui: &mut Ui,
    cx: &Cx,
    general: &General,
    opened: &mut Opened,
    n: usize,
    asking: &mut Option<Asked>,
    busy: bool,
) -> Option<Click> {
    let account = opened.account(n).clone();
    let is_new = account.target.is_empty();
    let choice = opened.choice(n);
    let (mut target, mut turned, mut click, mut asks) = (None, Vec::new(), None, false);
    rows::group(ui, cx, "", busy, |group| {
        target = target_row(group, cx, opened, n);
        about(group, cx, &account.control_url, is_new);
        if !account.problem.is_empty() {
            let words = Words::new(cx, "enc-cannot", &[]).state(Tone::Bad, account.problem.clone());
            if group.button(words.row(), &cx.t("enc-look")).clicked() {
                click = Some(Click::Look(None));
            }
            return;
        }
        for change in &account.changes {
            if let Some(yes) = change_row(group, cx, change, is_new, opened.is_allowed(n, change)) {
                turned.push((change.key.clone(), yes));
            }
        }
        let (allowed, count) = (choice.allow.len(), choice.allow.len() + choice.keep.len());
        let words = Words::new(cx, "enc-restore", &[]);
        let words = if account.changes.is_empty() {
            words.line(cx.t("backup-same"))
        } else {
            let args = [("allowed", (allowed as i64).into()), ("count", (count as i64).into())];
            words.line(cx.i18n.tf("enc-restore-line", &args))
        };
        let nothing = (!is_new && account.changes.is_empty()).then(|| cx.t("backup-same"));
        let unknown = general.restores.is_unknown().then(|| cx.t("backup-look-first"));
        let words = words.blocked(rows::offline(cx).or(unknown).or(nothing));
        asks = group.button(words.row(), &cx.t("enc-restore-button")).clicked();
    });
    if let Some(target) = target {
        click = Some(Click::Look(Some((n, target))));
    }
    if asks && turned.is_empty() {
        *asking = Some(Asked(n, choice));
    }
    for (key, yes) in turned {
        opened.allow(n, &key, yes);
    }
    if asking.as_ref().is_some_and(|asked| asked.0 == n) {
        question(ui, cx, general, opened, n, asking, busy);
    }
    click
}

/// Returns another target. Each account here gets one of the file at most.
fn target_row(group: &mut Group, cx: &Cx, opened: &Opened, n: usize) -> Option<String> {
    let all = &opened.contents.accounts;
    let others = |id: &str| all.iter().enumerate().any(|(m, other)| m != n && other.target == id);
    let free = cx.view.snapshot.accounts.iter().filter(|account: &&Account| !others(&account.id));
    let free = free.map(|account| (account.id.clone(), short(&account.name, NAME)));
    let choices: Vec<_> = std::iter::once((String::new(), cx.t("enc-target-new"))).chain(free).collect();
    let name = cx.i18n.tf("backup-from", &[("name", short(&all[n].name, NAME).into())]);
    let words = Words::named(name).line(cx.t("enc-target")).blocked(rows::offline(cx));
    group.choice(words.row(), &all[n].target, &choices)
}

/// What is true whatever the settings are.
fn about(group: &mut Group, cx: &Cx, server: &str, is_new: bool) {
    if !is_new {
        let words = Words::new(cx, "enc-into", &["enc-into-hint"]);
        return group.fact(words.state(Tone::Info, cx.t("enc-into-line")).row());
    }
    let words = Words::new(cx, "enc-new", &["enc-new-hint"]);
    group.fact(words.state(Tone::Warn, cx.t("enc-new-line")).row());
    let server = if server.is_empty() { cx.t("enc-server-default") } else { short(server, TEXT) };
    group.fact(Words::new(cx, "enc-server", &["enc-server-hint"]).line(server).row());
}

/// The title of a setting, its values, and what it does to the protection.
fn texts(cx: &Cx, change: &BackupChange, is_new: bool) -> (String, String, String) {
    let field = restore::field(change);
    let show = |value: &Value| match field {
        Some(field) => field.show(cx.i18n, value),
        None => short(&value.to_string(), TEXT),
    };
    let new = ("new", show(&change.new).into());
    let mut line = match &change.now {
        Some(now) if is_new => cx.i18n.tf("enc-change-new", &[("now", show(now).into()), new]),
        Some(now) => cx.i18n.tf("backup-change", &[("now", show(now).into()), new]),
        None => cx.i18n.tf("backup-change-unknown", &[new]),
    };
    for (says, message) in [(change.login, "enc-other-login"), (change.closes_lan, "enc-closes-lan")] {
        if says {
            line = format!("{line}. {}", cx.t(message));
        }
    }
    let why = match field {
        Some(field) if !field.why.is_empty() => cx.t(field.why),
        _ if change.weaker => cx.t("enc-risk-unknown"),
        _ => String::new(),
    };
    match field {
        Some(field) => (cx.t(field.title), line, why),
        None => (short(&change.key, NAME), line, format!("{}\n{why}", cx.t("enc-new-setting"))),
    }
}

/// Returns what the user turns a weaker change to. The others are only shown.
fn change_row(group: &mut Group, cx: &Cx, change: &BackupChange, is_new: bool, allowed: bool) -> Option<bool> {
    let (title, line, why) = texts(cx, change, is_new);
    let words = Words::named(title);
    if restore::is_asked(change) {
        let less_safe = cx.i18n.tf("backup-less-safe", &[("change", line.into())]);
        return rows::switch(group, &words.state(Tone::Warn, less_safe).more(&why), Some(allowed));
    }
    if change.blocked.is_empty() {
        group.fact(words.line(line).row());
        return None;
    }
    let reason = match restore::blocked(change) {
        Some(message) => cx.t(message),
        None => cx.i18n.tf("enc-needs-other", &[("reason", short(&change.blocked, NAME).into())]),
    };
    group.fact(words.state(Tone::Info, reason).more(&line).more(&short(&change.reason, TEXT)).row());
    None
}

/// It names the account, and everything that its yes would change.
fn question(
    ui: &Ui,
    cx: &Cx,
    general: &General,
    opened: &mut Opened,
    n: usize,
    asking: &mut Option<Asked>,
    busy: bool,
) {
    let choice = opened.choice(n);
    let account = opened.account(n).clone();
    let is_new = account.target.is_empty();
    let here = cx.view.snapshot.accounts.iter().find(|here| here.id == account.target);
    let name = if is_new { Some(&account.name) } else { here.map(|here| &here.name) };
    let same = asking.as_ref().is_some_and(|asked| asked.1 == choice) && !choice.is_empty() && !busy;
    let Some(name) = name.filter(|_| same) else {
        *asking = None;
        return;
    };
    let title = if is_new { "enc-ask-new" } else { "enc-ask-into" };
    let question = page::Question {
        id: &format!("restore {} {n}", account.target),
        title: &cx.i18n.tf(title, &[("name", short(name, NAME).into())]),
        yes: &cx.t("enc-ask-yes"),
        cancel: &cx.t("app-cancel"),
        can: rows::offline(cx).is_none(),
    };
    let (asked, others): (Vec<_>, Vec<_>) = account.changes.iter().partition(|change| restore::is_asked(change));
    let (allowed, kept): (Vec<_>, Vec<_>) = asked.into_iter().partition(|change| choice.allow.contains(&change.key));
    let (safe, blocked): (Vec<_>, Vec<_>) = others.into_iter().partition(|change| change.blocked.is_empty());
    let answer = question.ask(ui.ctx(), &page::tokens(ui.ctx(), cx), |ui| {
        let mut say = |text: RichText| _ = ui.add(Label::new(text).wrap());
        if is_new {
            say(format!("{}. {}", cx.t("enc-new"), cx.t("enc-new-line")).into());
        }
        if !allowed.is_empty() {
            say(RichText::new(cx.t("enc-ask-weaker")).strong());
            for change in &allowed {
                let (title, line, why) = texts(cx, change, is_new);
                say(RichText::new(title).strong());
                say(line.into());
                say(why.into());
            }
        }
        if !safe.is_empty() {
            say(RichText::new(cx.t("enc-ask-changes")).strong());
            for change in &safe {
                let (title, line, _) = texts(cx, change, is_new);
                say(format!("{title}. {line}").into());
            }
        }
        if allowed.is_empty() && safe.is_empty() && !is_new {
            say(cx.t("enc-ask-none").into());
        }
        let keeps: Vec<_> = kept.iter().chain(&blocked).map(|change| texts(cx, change, is_new).0).collect();
        if !keeps.is_empty() {
            say(cx.i18n.tf("enc-ask-keeps", &[("names", keeps.join(", ").into())]).into());
        }
    });
    if answer == Some(true) {
        restore::start(cx.backend, &general.restores, ui.ctx(), opened, n, name.clone(), choice);
    }
    if answer.is_some() {
        *asking = None;
    }
}
