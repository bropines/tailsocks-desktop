//! The warning that an account's settings for the tailnet are not confirmed:
//! the layer could not give them to tailscaled yet. Until it can, no screen
//! may show a proxy as closed without it.

use eframe::egui::Ui;
use tailsocks_backend::Account;

use super::settings::rows::{self, Words};
use crate::design::{Tone, parts};
use crate::ui::Cx;

/// The message, or `None` while the settings are confirmed. A state that
/// this program does not know counts as the worst one.
pub fn message(account: &Account) -> Option<&'static str> {
    Some(match account.reach.as_ref()?.state.as_str() {
        "not_applied" => "reach-not-applied",
        "all_closed" => "reach-all-closed",
        _ => "reach-may-be-open",
    })
}

/// The same in a few words, which still say what is so.
pub fn short(account: &Account) -> Option<&'static str> {
    Some(match message(account)? {
        "reach-not-applied" => "reach-not-applied-short",
        "reach-all-closed" => "reach-all-closed-short",
        _ => "reach-may-be-open-short",
    })
}

/// What it means, and the layer's reason in the line. Everything else is
/// behind the "i".
fn words(cx: &Cx, account: &Account) -> Option<Words> {
    let (title, text, reach) = (short(account)?, message(account)?, account.reach.as_ref()?);
    let (reason, more) = crate::reasons::texts(cx.i18n, &reach.reason_code, &reach.reason);
    let words = Words::new(cx, title, &["reach-title", text]).more(&more);
    Some(words.state(Tone::Bad, reason))
}

/// Draws it above a page, with the space below it. Nothing is drawn without a
/// problem.
pub fn show(ui: &mut Ui, cx: &Cx, account: &Account) {
    if let Some(words) = words(cx, account) {
        rows::group(ui, cx, "", false, |group| group.fact(words.row()));
        parts::gap(ui);
    }
}

#[cfg(test)]
mod tests {
    use tailsocks_backend::protocol::Reach;

    use super::*;

    #[test]
    fn an_unknown_state_is_the_worst() {
        let with = |state: &str| Account {
            reach: Some(Reach { state: state.into(), reason: "the disk is full".into(), ..Reach::default() }),
            ..Account::default()
        };
        assert_eq!(message(&Account::default()), None);
        assert_eq!(message(&with("not_applied")), Some("reach-not-applied"));
        assert_eq!(message(&with("all_closed")), Some("reach-all-closed"));
        for state in ["may_be_open", "", "a state of a newer layer"] {
            assert_eq!(message(&with(state)), Some("reach-may-be-open"), "{state:?}");
            assert_eq!(short(&with(state)), Some("reach-may-be-open-short"), "{state:?}");
        }
        assert_eq!(short(&Account::default()), None);
        assert_eq!(short(&with("not_applied")), Some("reach-not-applied-short"));
        assert_eq!(short(&with("all_closed")), Some("reach-all-closed-short"));
    }

    /// The few words and the reason are always visible, and the rest is there.
    #[test]
    fn the_state_and_its_reason_are_visible() {
        use super::super::nodes::testing::{Window, account};

        for (state, shown) in [
            ("may_be_open", "Something closed may be open to the tailnet"),
            ("not_applied", "What you opened is not open yet"),
            ("all_closed", "Everything is closed to the tailnet now"),
        ] {
            let reach = Some(Reach { state: state.into(), reason: "the disk is full".into(), ..Reach::default() });
            let mut window = Window::new(vec![Account { reach, ..account(0) }]);
            window.settle(&mut |ui, cx| {
                let account = cx.account().unwrap().clone();
                show(ui, cx, &account);
                let words = words(cx, &account).unwrap();
                let all = cx.t(message(&account).unwrap());
                assert!(words.texts().0 == "the disk is full" && words.texts().1.contains(&all));
            });
            assert!(window.shows(shown) && window.shows("the disk is full"), "{:?}", window.texts());
            window.change(|a| a.reach = None);
            window.settle(&mut |ui, cx| show(ui, cx, cx.account().unwrap()));
            assert!(window.texts().is_empty());
        }

        let coded = Reach {
            state: "may_be_open".into(),
            reason: "/tmp/tailnet-reach cannot be written: permission denied".into(),
            reason_code: "reach_write".into(),
        };
        let mut window = Window::new(vec![Account { reach: Some(coded), ..account(0) }]);
        window.i18n = crate::i18n::I18n::new(Some("ru"));
        window.settle(&mut |ui, cx| {
            let account = cx.account().unwrap().clone();
            show(ui, cx, &account);
            let words = words(cx, &account).unwrap();
            assert_eq!(words.texts().0, "Не удаётся записать файл настроек доступа для tailnet");
            assert!(words.texts().1.contains("/tmp/tailnet-reach cannot be written: permission denied"));
        });
    }

    #[test]
    fn both_languages_have_every_message() {
        for language in ["en", "ru"] {
            let i18n = crate::i18n::I18n::new(Some(language));
            for id in ["reach-title", "reach-may-be-open", "reach-not-applied", "reach-all-closed"].into_iter().chain([
                "reach-stopped",
                "reach-stopped-start",
                "reach-stopped-not-saved",
                "reach-may-be-open-short",
                "reach-not-applied-short",
                "reach-all-closed-short",
            ]) {
                assert!(i18n.has(id), "{language}: {id}");
            }
        }
    }
}
