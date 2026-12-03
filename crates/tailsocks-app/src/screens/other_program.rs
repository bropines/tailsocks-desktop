//! Says above every page that another copy of the app was started, for
//! example a newer one. It could only show this window, because this app runs.
//! Nothing is quit or replaced here.

use eframe::egui::Ui;

use super::settings::rows::{self, Words};
use crate::design::Tone;
use crate::program::Program;
use crate::ui::Cx;

fn line(cx: &Cx, program: &Program) -> String {
    let (build, path) = program.shown();
    let build = if program.version.is_empty() { cx.t("app-other-unknown") } else { build };
    if path.is_empty() { build } else { format!("{build}, {path}") }
}

/// Returns whether to show how to quit, or to show this no more, after a
/// click.
pub fn notice(ui: &mut Ui, cx: &Cx, own: &Program, other: &Program) -> Option<bool> {
    let words = Words::new(cx, "app-other-title", &["app-other-hint"]);
    let words = words.state(Tone::Warn, cx.t("app-other-line"));
    let draw = |ui: &mut Ui| {
        rows::group(ui, cx, "", false, |group| {
            let (how, dismiss) = (cx.t("app-other-how"), cx.t("app-dismiss"));
            let clicked = rows::two_buttons(group, cx, words.row(), (&how, true), (&dismiss, true));
            for (title, program) in [("app-other-running", own), ("app-other-started", other)] {
                group.fact(Words::new(cx, title, &[]).line(line(cx, program)).row());
            }
            clicked
        })
    };
    let clicked = ui.push_id("another program", draw).inner;
    ui.add_space(8.0);
    clicked
}

#[cfg(test)]
mod tests {
    use super::super::nodes::testing::{Window, account};
    use super::*;

    fn program(version: &str, path: &str) -> Program {
        Program { version: version.into(), build: "20261201021800".into(), path: path.into() }
    }

    #[test]
    fn says_which_one_runs_and_only_a_click_does_something() {
        let (own, other) = (program("0.1.0", "/old/tailsocks-desktop"), program("0.2.0", "/new/tailsocks-desktop"));
        let mut window = Window::new(vec![account(0)]);
        let mut clicks = Vec::new();
        let mut draw = |ui: &mut Ui, cx: &mut Cx| clicks.extend(notice(ui, cx, &own, &other));
        window.settle(&mut draw);
        let shown = ["0.1.0 (20261201021800), /old/", "0.2.0 (20261201021800), /new/", "quit this one first"];
        assert!(shown.iter().all(|text| window.shows(text)), "{:?}", window.texts());
        window.click("How to quit", &mut draw);
        window.click("Got it", &mut draw);
        assert_eq!(clicks, [true, false]);
        assert!(window.fake.calls.lock().unwrap().is_empty());
    }

    /// Whatever the other program says about itself.
    #[test]
    fn long_and_missing_texts_fit() {
        let long = program(&"0".repeat(300), &format!("/{}\n/end", "a long folder ".repeat(90)));
        for (at, mut window) in Window::all(&[account(0)]) {
            for other in [&long, &Program::default()] {
                let seen = window.walk(&at, &mut |ui, cx| {
                    notice(ui, cx, &long, other);
                });
                let unknown = window.i18n.t("app-other-unknown");
                assert_eq!(seen.contains(&unknown), other.version.is_empty(), "{at}: {seen:?}");
            }
        }
    }
}
