//! The switches of [`crate::experimental`]. They are always shown as they are
//! stored, also in the demo, which shows all features.

use eframe::egui::Ui;

use super::Screen;
use super::rows::{self, Words};
use crate::design::{Icon, Tone, parts};
use crate::experimental::{self, GROUPS, Group, There};
use crate::ui::Cx;

/// What the group does comes last, so a narrow window cuts that off. All of it
/// is behind the "i".
fn words(cx: &Cx, group: &Group, there: There) -> Words {
    let line = cx.t(&format!("{}-line", group.title));
    let words = Words::new(cx, group.title, &[group.info]);
    let (tone, state, stays) = match there {
        There::No => return words.line(line),
        There::Yes => (Tone::Info, "exp-used", "exp-used-hint"),
        // It says nothing about what can always be seen elsewhere.
        There::Unknown if group.only_new => return words.line(line),
        There::Unknown => (Tone::Unknown, "exp-unknown", "exp-unknown-hint"),
    };
    let words = if group.only_new { words } else { words.more(&cx.t(stays)) };
    words.state(tone, format!("{} · {line}", cx.t(state)))
}

pub fn ui(screen: &mut Screen, ui: &mut Ui, cx: &mut Cx) {
    let general = &screen.general.general;
    let switches = general.settings().experimental;
    rows::group(ui, cx, "", false, |group| {
        group.fact(Words::new(cx, "exp-line", &["exp-hint"]).row().icon(Icon::Sun));
    });
    let mut clicked = None;
    for (heading, opens) in [("exp-group-open", true), ("exp-group-more", false)] {
        let all = GROUPS.iter().filter(|group| group.ready && group.opens == opens);
        let all: Vec<_> =
            all.map(|group| (group, words(cx, group, experimental::in_use(ui, cx, group.feature)))).collect();
        parts::gap(ui);
        rows::group(ui, cx, heading, false, |rows| {
            for (group, words) in &all {
                if let Some(on) = rows::switch(rows, words, Some(switches.is_on(group.feature))) {
                    clicked = Some((group.feature, on));
                }
            }
        });
    }
    if let Some((feature, on)) = clicked {
        general.change(|settings| settings.experimental.set(feature, on));
    }
}
