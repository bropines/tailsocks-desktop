//! The warnings of tailscaled, for several screens.

use tailsocks_backend::Account;
use tailsocks_backend::diagnostics::Health;

use super::device::now;
use crate::design::Tone;
use crate::i18n::I18n;

/// Lower is worse. An unknown severity may be bad, so it comes early.
pub fn rank(health: &Health) -> u8 {
    match health.severity.as_str() {
        "high" => 0,
        "medium" => 2,
        "low" => 3,
        _ => 1,
    }
}

/// The warnings of all accounts, the most severe first. The layer has already
/// sorted those of each one.
pub fn all(accounts: &[Account]) -> Vec<(&Account, &Health)> {
    let mut all: Vec<_> = accounts.iter().flat_map(|a| a.health.iter().map(move |h| (a, h))).collect();
    all.sort_by_key(|(_, h)| (rank(h), !h.connectivity));
    all
}

/// The title and the text. Without a translation they are tailscaled's own.
/// Only some translations, as on Android, have a text too, because most of
/// tailscaled's texts hold details such as the name of a relay.
pub fn texts(i18n: &I18n, health: &Health) -> (String, String) {
    let title = format!("diag-health-{}", health.code);
    let text = format!("{title}-text");
    (
        if i18n.has(&title) { i18n.t(&title) } else { health.title.clone() },
        if i18n.has(&text) { i18n.t(&text) } else { health.text.clone() },
    )
}

/// How long it has been there, or nothing if that is not known. With a wrong
/// clock it may even begin in the future.
fn since(i18n: &I18n, since: i64, now: i64) -> Option<String> {
    let minutes = now.checked_sub(since).filter(|seconds| since > 0 && *seconds >= 0)? / 60;
    Some(match minutes {
        0 => i18n.t("diag-since-now"),
        1..60 => i18n.tf("diag-since-minutes", &[("count", minutes.into())]),
        60..2880 => i18n.tf("diag-since-hours", &[("count", (minutes / 60).into())]),
        _ => i18n.tf("diag-since-days", &[("count", (minutes / 1440).into())]),
    })
}

/// The same until now.
pub fn lasts(i18n: &I18n, from: i64) -> Option<String> {
    since(i18n, from, now())
}

/// What it means while the layer is connected.
pub fn tone(health: &Health) -> Tone {
    match rank(health) {
        0 | 1 => Tone::Bad,
        2 => Tone::Warn,
        _ => Tone::Info,
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn health(code: &str, severity: &str, connectivity: bool) -> Health {
        Health { code: code.into(), severity: severity.into(), connectivity, ..Health::default() }
    }

    #[test]
    fn the_worst_of_all_accounts_comes_first() {
        let one =
            Account { health: vec![health("a", "medium", false), health("b", "low", true)], ..Account::default() };
        let two = Account {
            health: vec![health("c", "high", false), health("d", "new", false), health("e", "medium", true)],
            ..Account::default()
        };
        let accounts = [one, two, Account::default()];
        let codes: Vec<_> = all(&accounts).iter().map(|(_, h)| h.code.as_str()).collect();
        assert_eq!(codes, ["c", "d", "e", "a", "b"]);
    }

    #[test]
    fn unknown_warnings_keep_their_own_words() {
        let own = |code: &str| Health { title: "Title".into(), text: "Text".into(), ..health(code, "low", false) };
        for (lang, title) in [("en", "No network"), ("ru", "Нет сети")] {
            let i18n = I18n::new(Some(lang));
            assert_eq!(texts(&i18n, &own("network-status")), (title.into(), "Text".into()));
            for code in ["", "new", "control-health.1", "last-known x", "network-status.text"] {
                assert_eq!(texts(&i18n, &own(code)), ("Title".into(), "Text".into()), "{code:?}");
            }
            let guard = texts(&i18n, &own("tailsocks-exit-guard"));
            assert!(guard.0 != "Title" && guard.1 != "Text");
        }
    }

    #[test]
    fn says_since_when_only_if_it_is_known() {
        let i18n = I18n::new(Some("en"));
        let at = |s, now| since(&i18n, s, now).unwrap_or_default();
        assert_eq!(at(0, 1000), "");
        assert_eq!(at(2000, 1000), "");
        assert_eq!(at(1, i64::MAX / 2).split(' ').next_back(), Some("days"));
        assert_eq!(at(1000, 1059), "For less than a minute");
        assert_eq!(at(1000, 1060), "For 1 minute");
        assert_eq!(at(1000, 4599), "For 59 minutes");
        assert_eq!(at(1000, 4600), "For 1 hour");
        assert_eq!(at(1000, 1000 + 2 * 86400), "For 2 days");
    }
}
