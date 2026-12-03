//! The rows for the way to GitHub in the settings of the check for a new
//! version. The layer decides and checks the way, see
//! `go/internal/update/route.go`: here it is chosen, and a way that does not
//! work is shown with its reason by the line "used now".

use eframe::egui::TextEdit;

use super::settings::rows::{self, FIELD, Unsaved, Words};
use crate::design::Tone;
use crate::design::parts::Group;
use crate::general::General;
use crate::general::route::{Route, Way};
use crate::general::updates::Updates;
use crate::ui::Cx;

/// The account that a switch to the way "through an account" takes: the one
/// that was chosen before, even if it is gone (the layer then says so), else
/// the first.
pub fn pick_account(current: &str, ids: &[&str]) -> String {
    if current.is_empty() { ids.first().copied().unwrap_or_default().to_owned() } else { current.to_owned() }
}

pub fn rows(group: &mut Group, cx: &Cx, general: &General, updates: &mut Updates, route: &Route) {
    let accounts: Vec<(String, String)> =
        cx.view.snapshot.accounts.iter().map(|a| (a.id.clone(), a.name.clone())).collect();
    let ways: Vec<(Way, String)> = Way::ALL.iter().map(|way| (*way, cx.t(way.title()))).collect();
    let words = Words::new(cx, "updates-route", &["updates-route-hint"]);
    if let Some(way) = group.choice(words.row(), &route.way, &ways) {
        let ids: Vec<&str> = accounts.iter().map(|(id, _)| id.as_str()).collect();
        let account = pick_account(&route.account, &ids);
        general.change(|s| {
            s.updates.route.way = way;
            if way == Way::Account {
                s.updates.route.account = account;
            }
        });
        updates.route_draft = None;
    }
    match route.way {
        Way::Account if accounts.is_empty() => {
            let words =
                Words::new(cx, "updates-route-account", &[]).state(Tone::Info, cx.t("updates-route-no-accounts"));
            group.fact(words.row());
        }
        Way::Account => {
            let words = Words::new(cx, "updates-route-account", &["updates-route-account-hint"]);
            if let Some(id) = group.choice(words.row(), &route.account, &accounts) {
                general.change(|s| s.updates.route.account = id);
            }
        }
        Way::Custom => address(group, cx, general, updates, route),
        Way::Auto | Way::System | Way::Direct => {}
    }
}

fn address(group: &mut Group, cx: &Cx, general: &General, updates: &mut Updates, route: &Route) {
    let words = Words::new(cx, "updates-route-address", &["updates-route-address-hint"]);
    let draft = &mut updates.route_draft;
    group.custom(words.row(), FIELD, |ui| {
        let mut text = draft.clone().unwrap_or_else(|| route.address.clone());
        let edit = TextEdit::singleline(&mut text).hint_text("http://127.0.0.1:8080");
        if rows::field(ui, cx, "updates-route-address", edit).changed() {
            *draft = (text != route.address).then_some(text);
        }
    });
    let Some(text) = draft.clone() else { return };
    let row = Unsaved { title: "updates-route-address", save: "settings-save", tone: Tone::Plain, line: "", can: true };
    match row.show(group, cx) {
        Some(true) => {
            general.change(|s| s.updates.route.address = text.trim().to_owned());
            *draft = None;
        }
        Some(false) => *draft = None,
        None => {}
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn a_switch_to_an_account_picks_one() {
        assert_eq!(pick_account("", &["a1", "a2"]), "a1");
        assert_eq!(pick_account("", &[]), "");
        assert_eq!(pick_account("a2", &["a1", "a2"]), "a2");
        assert_eq!(pick_account("gone", &["a1"]), "gone", "the layer says that it is gone");
    }
}
