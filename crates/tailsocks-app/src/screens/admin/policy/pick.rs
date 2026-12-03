//! A field for a name of the tailnet, with a list of those that are known.
//! Anything can be typed: not all names are known here.

use eframe::egui::{Label, TextEdit, Ui};
use tailsocks_backend::Error;
use tailsocks_backend::protocol::admin_policy::Note;
use tailsocks_backend::protocol::admin_policy_reach::Names;

use super::super::text;
use super::words;
use crate::backup::file::short;
use crate::design::{Tokens, Tone, parts};
use crate::ui::Cx;

/// How many are in the list at once. The others can be found by typing.
const MOST: usize = 100;
/// The longest name that is shown, in characters.
pub const LONGEST: usize = 60;
/// How wide a field and its list are together.
pub const WIDTH: f32 = 280.0;
const LIST: f32 = 100.0;

/// The known names with the typed text in them, and whether there are more. If
/// there is none, or it is one of them, all of them.
pub fn matching<'a>(all: &[&'a str], typed: &str) -> (Vec<&'a str>, bool) {
    let typed = typed.trim().to_lowercase();
    let has = |name: &&str| name.to_lowercase().contains(&typed);
    let filter = !all.iter().any(|name| name.to_lowercase() == typed) && all.iter().any(has);
    let mut found = all.iter().filter(|name| !filter || has(name)).copied();
    let first = found.by_ref().take(MOST).collect();
    (first, found.next().is_some())
}

/// Returns whether the text has changed. `name` is for a screen reader, and
/// another one for each field in this `Ui`.
pub fn field(ui: &mut Ui, t: &Tokens, cx: &Cx, name: &str, text: &mut String, known: &[&str]) -> bool {
    let mut changed = false;
    ui.push_id(name, |ui| {
        ui.horizontal(|ui| {
            let list = if known.is_empty() { 0.0 } else { LIST + ui.spacing().item_spacing.x };
            let width = (ui.available_width() - list).max(60.0);
            let edit = ui.add_sized([width, t.control], TextEdit::singleline(text));
            changed = edit.changed();
            edit.accessible_name(name);
            if known.is_empty() {
                return;
            }
            let combo = parts::combo(t, "known", LIST).selected_text(cx.t("whocan-choose"));
            let shown = combo.show_ui(ui, |ui| {
                let (found, more) = matching(known, text);
                for one in found {
                    if ui.selectable_label(one == text.as_str(), short(one, LONGEST)).clicked() {
                        (*text, changed) = (one.to_owned(), true);
                    }
                }
                if more {
                    ui.add(Label::new(cx.t("whocan-more")).wrap());
                }
            });
            shown.response.accessible_name(format!("{}: {name}", cx.t("whocan-choose")));
        });
    });
    changed
}

/// Why lists are not known. They are never shown as empty.
pub fn missing(ui: &mut Ui, t: &Tokens, cx: &Cx, lists: &[Note]) {
    for list in lists {
        let what = words::code(cx.i18n, "whocan-missing", &list.code);
        let why = if list.detail.is_empty() { cx.t("whocan-missing-part") } else { list.detail.clone() };
        parts::status(ui, t, Tone::Unknown, &format!("{what}: {why}"));
    }
}

/// The same if there can also be no answer at all.
pub fn problems(ui: &mut Ui, t: &Tokens, cx: &Cx, names: Option<&Result<Names, Error>>) {
    match names {
        Some(Ok(names)) => missing(ui, t, cx, &names.missing),
        Some(Err(error)) => text::error(ui, t, cx, error),
        None => {}
    }
}

/// All that a field can take of these kinds of selectors.
pub fn of<'a>(takes: &[String], autogroups: &'a [String], names: Option<&'a Names>) -> Vec<&'a str> {
    let mut out = Vec::new();
    for kind in takes {
        match (kind.as_str(), names) {
            ("any", _) => out.push("*"),
            ("autogroup", _) => out.extend(all(autogroups)),
            ("group", Some(names)) => out.extend(all(&names.groups)),
            ("tag", Some(names)) => out.extend(all(&names.tags)),
            ("user", Some(names)) => out.extend(all(&names.users)),
            ("host", Some(names)) => out.extend(all(&names.hosts)),
            ("ipset", Some(names)) => out.extend(all(&names.ipsets)),
            ("posture", Some(names)) => out.extend(all(&names.postures)),
            _ => {} // it can only be typed
        }
    }
    out
}

/// Pointers to all of them, for [`field`].
pub fn all(names: &[String]) -> Vec<&str> {
    names.iter().map(String::as_str).collect()
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn typing_finds_names_and_never_empties_the_list() {
        let all = ["group:Ops", "group:dev", "tag:web"];
        assert_eq!(matching(&all, "OPS"), (vec!["group:Ops"], false));
        assert_eq!(matching(&all, "group").0.len(), 2);
        for typed in ["", "nothing like it", "tag:web"] {
            assert_eq!(matching(&all, typed).0, all, "{typed}");
        }
        let many = vec!["name"; MOST + 1];
        let (found, more) = matching(&many, "");
        assert!(found.len() == MOST && more);
        assert!(!matching(&many[1..], "").1);
    }

    #[test]
    fn only_what_fits_is_offered() {
        let list = |name: &str| vec![name.to_owned()];
        let names = Names { groups: list("group:a"), tags: list("tag:a"), users: list("a@b"), ..Names::default() };
        let takes = ["any", "autogroup", "tag", "a_new_one"].map(str::to_owned);
        let autogroups = list("autogroup:self");
        assert_eq!(of(&takes, &autogroups, Some(&names)), ["*", "autogroup:self", "tag:a"]);
        assert_eq!(of(&takes, &autogroups, None), ["*", "autogroup:self"]);
    }
}
