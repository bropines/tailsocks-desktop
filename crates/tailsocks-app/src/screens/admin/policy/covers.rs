//! Which devices the open rule names, by the text. It says what is not known,
//! and never takes that for "none".

use eframe::egui::Ui;
use tailsocks_backend::protocol::admin_policy_model::{Cover, Covers, RELAYS};
use tailsocks_backend::{Call, Error};

use super::super::text;
use super::asked::Asked;
use super::{pick, words};
use crate::backup::file::short;
use crate::design::{Tokens, Tone, parts};
use crate::i18n::I18n;
use crate::ui::Cx;

/// The sections for which the layer can say it.
const SECTIONS: [&str; 5] = ["acls", "grants", "ssh", "nodeAttrs", RELAYS];

/// This edit of the text, and the path of the rule.
type Key = (u64, String);

/// A rule of the text with this edit.
pub struct Rule<'a> {
    pub profile: &'a str,
    pub section: &'a str,
    pub path: &'a str,
    pub edit: u64,
    /// Nothing can be sent without it.
    pub text: Option<&'a str>,
}

#[derive(Default)]
pub struct Page(Asked<Key, Covers>);

impl Page {
    pub fn forget(&mut self) {
        self.0.forget();
    }

    pub fn update(&mut self) -> bool {
        self.0.update()
    }

    /// Asks once for each rule and text, and draws the answer.
    pub fn ui(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, rule: &Rule) {
        if !SECTIONS.contains(&rule.section) {
            return;
        }
        let key = (rule.edit, rule.path.to_owned());
        if let Some(text) = rule.text.filter(|_| !self.0.has(&key) && !self.0.is_waiting() && !text::offline(cx)) {
            let (profile, text, path) = (rule.profile.to_owned(), text.to_owned(), rule.path.to_owned());
            self.0.send(key.clone(), cx.call(ui, Call::AdminPolicyCovers { profile, text, path }));
        }
        parts::title(ui, t, &cx.t("pcover-title"));
        match self.0.get(&key) {
            Some(answer) => answer_ui(ui, t, cx, rule.section, answer),
            None if self.0.is_waiting() => parts::waiting(ui, &cx.t("whocan-working")),
            None => parts::status(ui, t, Tone::Unknown, &cx.t("pcover-unknown")),
        }
    }
}

fn answer_ui(ui: &mut Ui, t: &Tokens, cx: &Cx, section: &str, answer: &Result<Covers, Error>) {
    let covers = match answer {
        Ok(covers) => covers,
        Err(error) => return text::error(ui, t, cx, error),
    };
    pick::missing(ui, t, cx, &covers.missing);
    if covers.unknown || covers.sides.is_empty() {
        parts::status(ui, t, Tone::Unknown, &cx.t("pcover-unknown"));
        return;
    }
    for (tone, line) in covers.sides.iter().flat_map(|side| lines(cx.i18n, section, side)) {
        parts::status(ui, t, tone, &line);
    }
    for device in &covers.out {
        let why = words::code(cx.i18n, "ptpl-relay", &device.code);
        parts::status(ui, t, Tone::Warn, &format!("{}: {why}", short(&device.detail, pick::LONGEST)));
    }
    if covers.out_more > 0 {
        let words = cx.i18n.tf("prelay-more", &[("count", covers.out_more.into())]);
        parts::status(ui, t, Tone::Warn, &words);
    }
    if !covers.broad.is_empty() {
        let names = short(&covers.broad.join(", "), pick::LONGEST);
        parts::status(ui, t, Tone::Warn, &cx.i18n.tf("ptpl-broad", &[("names", names.into())]));
    }
    if section == RELAYS {
        parts::hint(ui, t, &cx.t("prelay-setting"));
    }
    if !covers.conditions.is_empty() {
        let names = short(&covers.conditions.join(", "), pick::LONGEST);
        parts::status(ui, t, Tone::Unknown, &cx.i18n.tf("pcover-conditions", &[("names", names.into())]));
    }
    parts::hint(ui, t, &cx.t("pcover-not"));
}

/// How many devices it certainly is, and what else it can be.
fn lines(i18n: &I18n, section: &str, side: &Cover) -> Vec<(Tone, String)> {
    let field = words::field(i18n, section, &side.key);
    let least = !side.unresolved.is_empty() || side.more > 0;
    let id = if least { "pcover-least" } else { "pcover-count" };
    let mut out = vec![(Tone::Info, i18n.tf(id, &[("field", field.into()), ("count", side.count.into())]))];
    if !side.names.is_empty() {
        let rest = side.count - side.names.len() as i64;
        let more = if rest > 0 { i18n.tf("pcover-more", &[("count", rest.into())]) } else { String::new() };
        out.push((Tone::Plain, format!("{}{more}", short(&side.names.join(", "), pick::LONGEST))));
    }
    if least {
        let more = if side.more > 0 { i18n.tf("pcover-more", &[("count", side.more.into())]) } else { String::new() };
        let names = format!("{}{more}", short(&side.unresolved.join(", "), pick::LONGEST));
        out.push((Tone::Unknown, i18n.tf("pcover-unresolved", &[("names", names.into())])));
    }
    out
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn what_is_not_known_is_never_left_out() {
        let i18n = I18n::new(Some("en"));
        let names = |all: &[&str]| all.iter().map(|name| (*name).to_owned()).collect::<Vec<_>>();
        let mut side = Cover { key: "src".into(), count: 3, names: names(&["nas", "pc"]), ..Cover::default() };
        let all = lines(&i18n, "acls", &side);
        assert!(all.len() == 2 && all[0].1.ends_with("devices: 3") && all[1].1 == "nas, pc, and 1 more");
        (side.count, side.names) = (0, Vec::new());
        side.unresolved = names(&["autogroup:admin"]);
        let all = lines(&i18n, "acls", &side);
        assert!(all[0].1.contains("at least 0"), "{all:?}", all = all.iter().map(|one| &one.1).collect::<Vec<_>>());
        assert!(all[1].0 == Tone::Unknown && all[1].1.contains("autogroup:admin"));
        side.unresolved = Vec::new();
        side.more = 4;
        assert!(
            lines(&i18n, "acls", &side)[0].1.contains("at least 0")
                && lines(&i18n, "acls", &side)[1].1.contains("and 4 more")
        );
    }
}
