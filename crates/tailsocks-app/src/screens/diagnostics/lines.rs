//! Warnings and checks as one line each. A click shows all of it.

use std::collections::HashSet;

use eframe::egui::{Id, Label, Ui};
use tailsocks_backend::Account;
use tailsocks_backend::diagnostics::Check;

use super::{rank, sorted, texts};
use crate::design::{Tokens, Tone};
use crate::i18n::I18n;
use crate::screens::{alerts, health};

#[derive(Debug, PartialEq)]
pub struct Line {
    /// No other line has it.
    id: String,
    /// The name of an account, or empty.
    owner: String,
    tone: Tone,
    title: String,
    /// With the title, because the line may have no room for all of it.
    details: Vec<String>,
}

/// What the layer and tailscaled warn about. Without a connection to the layer
/// it is the last known.
pub fn warnings(i18n: &I18n, accounts: &[Account], connected: bool) -> Vec<Line> {
    let line = |account: &Account, id: &str, tone, mut details: Vec<String>| Line {
        id: format!("{} {id}", account.id),
        owner: account.name.clone(),
        tone: if connected { tone } else { Tone::Unknown },
        title: details[0].clone(),
        details: {
            details.retain(|text| !text.is_empty());
            details
        },
    };
    // The layer's own words about an account come first, as on its page.
    let problems = accounts.iter().filter(|a| !a.problem.is_empty());
    let problems = problems.map(|a| line(a, "", Tone::Bad, vec![a.problem.clone()]));
    let health = health::all(accounts).into_iter().map(|(account, health)| {
        let (title, text) = health::texts(i18n, health);
        let lasts = health::lasts(i18n, health.since).unwrap_or_default();
        line(account, &format!("{} {}", health.code, health.title), health::tone(health), vec![title, text, lasts])
    });
    problems.chain(health).collect()
}

/// How the checks went, for one line.
pub fn summary(i18n: &I18n, checks: &[Check]) -> (Tone, String) {
    let count = |wanted| checks.iter().filter(|check| rank(check) == wanted).count();
    match (count(0), count(1)) {
        _ if checks.is_empty() => Default::default(), // nothing was checked
        (0, 0) => (Tone::Good, i18n.t("diag-checks-fine")),
        (0, unknown) => (Tone::Unknown, i18n.tf("diag-checks-unknown", &[("count", unknown.into())])),
        (problems, _) => (Tone::Bad, i18n.tf("diag-checks-problems", &[("count", problems.into())])),
    }
}

/// What is wrong or not known comes first, each in its own line. Everything
/// that is fine is in one line.
pub fn checks(i18n: &I18n, accounts: &[Account], checks: &[Check]) -> Vec<Line> {
    let (mut lines, mut fine) = (Vec::new(), Vec::new());
    for (n, check) in sorted(checks).into_iter().enumerate() {
        let owner = accounts.iter().find(|a| a.id == check.account).map(|a| a.name.clone()).unwrap_or_default();
        let (title, advice) = texts(i18n, check);
        let tone = match rank(check) {
            0 => Tone::Bad,
            1 => Tone::Unknown,
            _ => {
                fine.push(if owner.is_empty() { title } else { format!("{owner}: {title}") });
                continue;
            }
        };
        let details = [title.clone(), advice].into_iter().filter(|text| !text.is_empty()).collect();
        lines.push(Line { id: format!("check {n} {}", check.code), owner, tone, title, details });
    }
    if !fine.is_empty() {
        let title = i18n.tf("diag-checks-fine-count", &[("count", fine.len().into())]);
        lines.push(Line { id: "fine".into(), owner: String::new(), tone: Tone::Good, title, details: fine });
    }
    lines
}

/// The lines whose details are shown.
#[derive(Default)]
pub struct Open(HashSet<String>);

impl Open {
    pub fn draw(&mut self, ui: &mut Ui, t: &Tokens, i18n: &I18n, lines: &[Line]) {
        for line in lines {
            let (id, open) = (Id::unique(("diagnostics", &line.id)), self.0.contains(&line.id));
            let texts = [line.owner.as_str(), line.title.as_str(), ""];
            let clicked = alerts::line(ui, t, i18n, (id, line.tone, open), texts, |ui| {
                for text in &line.details {
                    ui.add(Label::new(text).wrap());
                }
            });
            if clicked && !self.0.remove(&line.id) {
                self.0.insert(line.id.clone());
            }
        }
    }
}

#[cfg(test)]
mod tests {
    use tailsocks_backend::diagnostics::Health;

    use super::*;

    #[test]
    fn each_warning_is_one_line_with_everything_in_its_details() {
        let i18n = I18n::new(Some("en"));
        let guard = Health { code: "tailsocks-exit-guard".into(), severity: "high".into(), ..Health::default() };
        let other = Health { code: "new".into(), severity: "low".into(), title: "Title".into(), ..Health::default() };
        let one = Account { id: "a1".into(), name: "One".into(), health: vec![other, guard], ..Account::default() };
        let two =
            Account { id: "a2".into(), name: "Two".into(), problem: "the port is busy".into(), ..Account::default() };
        let accounts = [one, two];
        let all = warnings(&i18n, &accounts, true);
        let short: Vec<_> = all.iter().map(|line| (line.owner.as_str(), line.tone, line.title.as_str())).collect();
        let expected = [
            ("Two", Tone::Bad, "the port is busy"),
            ("One", Tone::Bad, "Kill switch is blocking traffic"),
            ("One", Tone::Info, "Title"),
        ];
        assert_eq!(short, expected);
        assert_eq!(all[1].details[0], "Kill switch is blocking traffic");
        assert!(all[1].details[1].contains("would go around it"), "nothing is lost: {:?}", all[1]);
        assert_eq!(all[2].details, ["Title"], "no empty texts");
        assert!(warnings(&i18n, &accounts, false).iter().all(|line| line.tone == Tone::Unknown));
        let ids: HashSet<_> = all.iter().map(|line| &line.id).collect();
        assert_eq!(ids.len(), all.len());
    }

    #[test]
    fn checks_that_are_fine_share_one_line_and_the_others_do_not() {
        let i18n = I18n::new(Some("en"));
        let check = |state: &str, code: &str| Check {
            state: state.into(),
            code: code.into(),
            text: format!("About {code}"),
            advice: format!("Do {code}"),
            account: if code == "x2" { "a1".into() } else { String::new() },
            ..Check::default()
        };
        let all = [check("ok", "x1"), check("ok", "x2"), check("unknown", "x3"), check("new", "x4")];
        let account = Account { id: "a1".into(), name: "One".into(), ..Account::default() };
        let lines = checks(&i18n, &[account], &all);
        let short: Vec<_> = lines.iter().map(|line| (line.tone, line.title.as_str())).collect();
        let expected = [(Tone::Bad, "About x4"), (Tone::Unknown, "About x3"), (Tone::Good, "Fine: 2")];
        assert_eq!(short, expected, "something new is not fine");
        assert_eq!(lines[0].details, ["About x4", "Do x4"]);
        assert_eq!(lines[2].details, ["About x1", "One: About x2"]);

        assert_eq!(summary(&i18n, &all), (Tone::Bad, "Problems: 1".into()));
        assert_eq!(summary(&i18n, &all[..3]), (Tone::Unknown, "Not known: 1".into()));
        assert_eq!(summary(&i18n, &all[..2]).0, Tone::Good);
    }
}
