//! What is paused: nobody can reach it, and it only comes back with a click
//! and the same question as something new.

use eframe::egui::Ui;
use tailsocks_backend::protocol::{PausedServe, Serve, ServeChange, ServeEntry, ServeRef};

use super::super::settings::rows::{self, Words};
use super::entry::{self, Click};
use super::ports;
use crate::design::Tone;
use crate::design::parts::{self, Row};
use crate::i18n::I18n;
use crate::ui::Cx;

fn line(i18n: &I18n, e: &ServeEntry) -> String {
    format!("{} · {}", i18n.t("serve-paused"), entry::target(i18n, e))
}

/// The group in the overview. Returns the one that was clicked.
pub fn group(ui: &mut Ui, cx: &Cx, serve: &Serve) -> Option<String> {
    if !serve.paused_problem.is_empty() {
        let words = Words::new(cx, "serve-paused", &[]);
        rows::problem(ui, cx, "paused", &words.state(Tone::Unknown, serve.paused_problem.clone()));
    }
    if serve.paused.is_empty() {
        return None;
    }
    parts::gap(ui);
    let shown = ports::rows(&serve.paused);
    let entries: Vec<_> = shown.iter().map(|paused| paused.entry.clone()).collect();
    let mut clicked = None;
    rows::group(ui, cx, "serve-group-paused", false, |group| {
        for (paused, title) in shown.into_iter().zip(entry::titles(&entries)) {
            let title = ports::title(title, ports::group(&serve.paused, paused).len());
            let line = line(cx.i18n, &paused.entry);
            let row = Row::new(&title).state(Tone::Idle, &line);
            if group.link(row).clicked() {
                clicked = Some(paused.id.clone());
            }
        }
    });
    clicked
}

/// `others` are the same on other ports.
fn change(id: &str, action: &str, paused: &PausedServe, others: &[&PausedServe]) -> ServeChange {
    let also = others.iter().map(|other| named(other)).collect();
    ServeChange { id: id.into(), action: action.into(), paused: paused.id.clone(), also, ..ServeChange::default() }
}

pub fn named(paused: &PausedServe) -> ServeRef {
    ServeRef { paused: paused.id.clone(), ..ServeRef::default() }
}

/// The page of `all`, which differ only in their port. `id` is the account's.
pub fn ui(ui: &mut Ui, cx: &Cx, id: &str, serve: &Serve, all: &[&PausedServe], busy: bool) -> Option<Click> {
    let (paused, others) = all.split_first()?;
    let e = &paused.entry;
    rows::group(ui, cx, "", false, |group| {
        group.fact(Words::new(cx, "serve-address", &["serve-paused-address-hint"]).line(e.address.clone()).row());
        if !others.is_empty() {
            group.fact(Words::new(cx, "serve-ports", &["serve-ports-hint"]).line(ports::text(all)).row());
        }
        group.fact(Words::new(cx, "serve-target", &["serve-target-hint"]).line(entry::target(cx.i18n, e)).row());
        let words = Words::new(cx, "serve-access", &["serve-paused-hint"]);
        group.fact(words.state(Tone::Idle, cx.t("serve-paused")).row());
    });
    parts::gap(ui);
    let offline = rows::offline(cx);
    let fixed = (!serve.fixed.is_empty()).then(|| cx.t("serve-fixed-config"));
    let own = e.own_proxy.then(|| cx.t("serve-paused-own-proxy"));
    let mut click = None;
    rows::group(ui, cx, "", busy, |group| {
        let why = offline.clone().or_else(|| fixed.clone());
        let words = Words::new(cx, "serve-resume", &["serve-resume-hint"]).blocked(why.clone().or(own));
        if group.button(words.row(), &cx.t("serve-resume-yes")).clicked() {
            click = Some(Click::Change(change(id, "resume", paused, others).into()));
        }
        let words = Words::new(cx, "serve-edit", &["serve-paused-edit-hint"]).blocked(why);
        if group.button(words.row(), &cx.t("serve-edit-open")).clicked() {
            click = Some(Click::Edit);
        }
        let words = Words::new(cx, "serve-forget", &["serve-forget-hint"]).blocked(offline);
        if group.button(words.row(), &cx.t("serve-forget-yes")).clicked() {
            click = Some(Click::Change(change(id, "forget", paused, others).into()));
        }
    });
    click
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn it_never_looks_as_if_it_was_shared() {
        let e = ServeEntry { kind: "proxy".into(), target: "http://localhost:3000".into(), ..ServeEntry::default() };
        for language in ["en", "ru"] {
            let i18n = I18n::new(Some(language));
            let line = line(&i18n, &e);
            assert!(line.starts_with(&i18n.t("serve-paused")) && line.ends_with("http://localhost:3000"), "{line}");
        }
        let paused = PausedServe { id: "P1".into(), entry: e };
        let other = PausedServe { id: "P2".into(), ..paused.clone() };
        let forget = change("a1", "forget", &paused, &[&other]);
        assert_eq!((forget.port, forget.paused.as_str(), forget.also), (0, "P1", vec![named(&other)]));
        assert_eq!(named(&paused), ServeRef { paused: "P1".into(), ..ServeRef::default() });
    }
}
