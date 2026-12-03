//! Draws everything that a review says about a text. What opens or breaks
//! something comes first, and the difference is always complete.

use eframe::egui::text::{LayoutJob, TextFormat};
use eframe::egui::{Label, RichText, TextStyle, Ui};
use tailsocks_backend::protocol::admin_policy::{Line, Lint, Lockout, Note, Review};

use super::{server, words};
use crate::design::{Tokens, Tone, parts};
use crate::ui::Cx;

/// Words of a server or a policy. They are only text.
fn quoted(ui: &mut Ui, t: &Tokens, text: &str) {
    ui.add(Label::new(RichText::new(text).monospace().color(t.weak)).wrap());
}

fn notes(ui: &mut Ui, t: &Tokens, cx: &Cx, (title, group, tone): (&str, &str, Tone), notes: &[Note]) {
    if !notes.is_empty() {
        parts::title(ui, t, &cx.t(title));
    }
    for note in notes {
        parts::status(ui, t, tone, &words::note(cx.i18n, group, note));
    }
}

/// Returns the place that was clicked.
pub fn lint(ui: &mut Ui, t: &Tokens, cx: &Cx, lint: &Lint) -> Option<(i64, i64)> {
    let mut clicked = None;
    if let Some(issue) = &lint.issue {
        if parts::status_button(ui, t, Tone::Bad, &words::issue(cx.i18n, issue)).clicked() {
            clicked = Some((issue.line, issue.column));
        }
    } else if lint.findings.is_empty() {
        parts::hint(ui, t, &cx.t("policy-lint-none"));
    }
    for found in &lint.findings {
        let text = words::note(cx.i18n, "lint", found);
        if parts::status_button(ui, t, words::level(&found.level), &text).clicked() && found.line > 0 {
            clicked = Some((found.line, 1));
        }
    }
    if lint.more {
        parts::hint(ui, t, &cx.t("policy-lint-more"));
    }
    clicked
}

fn lockout(ui: &mut Ui, t: &Tokens, cx: &Cx, lockout: &Lockout) {
    parts::title(ui, t, &cx.t("policy-lockout"));
    let (tone, id) = words::lockout(&lockout.outcome);
    parts::status(ui, t, tone, &cx.t(id));
    for way in &lockout.ways {
        let (tone, text) = words::way(cx.i18n, way);
        parts::status(ui, t, tone, &text);
        for reason in &way.reasons {
            parts::hint(ui, t, &words::note(cx.i18n, "why", reason));
        }
    }
    for reason in &lockout.reasons {
        parts::hint(ui, t, &words::note(cx.i18n, "why", reason));
    }
    parts::hint(ui, t, &cx.t("policy-lockout-not"));
}

/// The difference as one text, so that it can also be selected.
fn difference(t: &Tokens, cx: &Cx, ui: &Ui, lines: &[Line]) -> LayoutJob {
    let font = TextStyle::Monospace.resolve(ui.style());
    let mut job = LayoutJob::default();
    for line in lines {
        let (color, text) = match line.kind.as_str() {
            "added" => (t.tone(Tone::Good), format!("{:>4} + {}", line.new, line.text)),
            "removed" => (t.tone(Tone::Bad), format!("{:>4} - {}", line.old, line.text)),
            "skipped" => (t.weak, cx.i18n.tf("policy-skipped", &[("count", line.skipped.into())])),
            "equal" => (t.text, format!("{:>4}   {}", line.new, line.text)),
            other => (t.text, format!("{:>4} ? {} ({other})", line.new, line.text)),
        };
        job.append(&text, 0.0, TextFormat::simple(font.clone(), color));
        job.append("\n", 0.0, TextFormat::simple(font.clone(), color));
    }
    job
}

/// Returns the place that was clicked.
pub fn draw(ui: &mut Ui, t: &Tokens, cx: &Cx, review: &Review) -> Option<(i64, i64)> {
    if let Some(issue) = &review.issue {
        let found = Lint { issue: Some(issue.clone()), ..Lint::default() };
        return lint(ui, t, cx, &found);
    }
    let (result, messages) = review.check.as_ref().map_or(("", &[][..]), |c| (c.result.as_str(), &c.messages[..]));
    let (tone, id) = words::check(result);
    parts::status(ui, t, tone, &cx.t(id));
    messages.iter().for_each(|message| quoted(ui, t, message));
    if review.same {
        parts::status(ui, t, Tone::Info, &cx.t("policy-same"));
    }

    risks(ui, t, cx, review);
    match &review.lockout {
        Some(found) => lockout(ui, t, cx, found),
        None => lockout(ui, t, cx, &Lockout::default()), // which is "unknown"
    }
    server::before(ui, t, cx, review);
    changes(ui, t, cx, review);

    parts::title(ui, t, &cx.t("policy-lint"));
    review.lint.as_ref().and_then(|found| lint(ui, t, cx, found))
}

/// What is newly open.
pub fn risks(ui: &mut Ui, t: &Tokens, cx: &Cx, review: &Review) {
    notes(ui, t, cx, ("policy-risks", "risk", Tone::Warn), &review.risks);
}

/// Everything that changes, also by line.
pub fn changes(ui: &mut Ui, t: &Tokens, cx: &Cx, review: &Review) {
    notes(ui, t, cx, ("policy-unclear", "why", Tone::Unknown), &review.unclear);
    if !review.not_evaluated.is_empty() {
        let names = review.not_evaluated.join(", ");
        parts::status(ui, t, Tone::Unknown, &cx.i18n.tf("policy-not-evaluated", &[("names", names.into())]));
    }

    if !review.changes.is_empty() {
        parts::title(ui, t, &cx.t("policy-changes"));
    }
    for change in &review.changes {
        let mut text = words::change(cx.i18n, change);
        if change.wider {
            text = format!("{text}. {}", cx.t("policy-wider"));
        }
        parts::status(ui, t, if change.wider { Tone::Warn } else { Tone::Info }, &text);
        change.details.iter().for_each(|detail| quoted(ui, t, detail));
    }

    let args = [("added", review.added.into()), ("removed", review.removed.into())];
    parts::title(ui, t, &cx.i18n.tf("policy-difference", &args));
    let job = difference(t, cx, ui, &review.lines);
    parts::card(ui, t, |ui| ui.add(Label::new(job).wrap().selectable(true)));
}
