//! The conditions of a posture in parts: an attribute, an operator and values.
//! The attributes are those of Android's `PostureAttrs.kt` (a9dae8cc), which
//! has whole conditions to start from instead. A condition can only be opened
//! in parts if they make exactly the same text again. Any other one stays as
//! it is, and can be changed as text.

use eframe::egui::{Label, RichText, Ui, vec2};

use super::super::super::settings::rows::{self, Words};
use super::items::Items;
use super::pick;
use crate::backup::file::short;
use crate::design::{Icon, Tokens, Tone, parts};
use crate::i18n::I18n;
use crate::ui::Cx;

/// What the value of an attribute is.
#[derive(Clone, Copy, Debug, PartialEq)]
enum Kind {
    /// Always in quotes, also a version.
    Text,
    /// `true` or `false`.
    Truth,
    /// Not known here, so the user says if it is in quotes.
    Any,
}

/// The attributes that have a name, with the end of its message's ID.
const NAMED: [(&str, &str, Kind); 8] = [
    ("node:os", "os", Kind::Text),
    ("node:osVersion", "os-version", Kind::Text),
    ("node:tsVersion", "ts-version", Kind::Text),
    ("node:tsReleaseTrack", "track", Kind::Text),
    ("node:tsAutoUpdate", "auto-update", Kind::Truth),
    ("node:tsStateEncrypted", "encrypted", Kind::Truth),
    ("ip:country", "country", Kind::Text),
    ("ip:publicAddress", "public-ip", Kind::Text),
];

/// Product names are not translated.
const INTEGRATIONS: [(&str, &str, &[&str]); 8] = [
    ("falcon:", "CrowdStrike Falcon", &["ztaScore"]),
    (
        "sentinelOne:",
        "SentinelOne",
        &["operationalState", "activeThreats", "agentVersion", "encryptedApplications", "firewallEnabled", "infected"],
    ),
    (
        "intune:",
        "Microsoft Intune",
        &[
            "complianceState",
            "azureADRegistered",
            "deviceRegistrationState",
            "isSupervised",
            "isEncrypted",
            "managedDeviceOwnerType",
        ],
    ),
    ("jamfPro:", "Jamf Pro", &["remoteManaged", "supervised", "firewallEnabled", "fileVaultStatus", "SIPEnabled"]),
    ("kandji:", "Iru (Kandji)", &["mdmEnabled", "agentInstalled"]),
    ("kolide:", "1Password XAM (Kolide)", &["authState"]),
    ("fleet:", "Fleet", &["present"]),
    ("huntress:", "Huntress", &["defenderStatus", "defenderPolicyStatus", "firewallStatus"]),
];

const CUSTOM: &str = "custom:";

/// Longer ones first, so that none is taken for the beginning of another one.
const OPERATORS: [&str; 10] = ["IS SET", "NOT SET", "NOT IN", "IN", "==", "!=", ">=", "<=", ">", "<"];

fn kind(key: &str) -> Kind {
    NAMED.iter().find(|(known, ..)| *known == key).map_or(Kind::Any, |(_, _, kind)| *kind)
}

/// The name of the attribute, if it is known.
fn name(i18n: &I18n, key: &str) -> Option<String> {
    if let Some((_, id, _)) = NAMED.iter().find(|(known, ..)| *known == key) {
        return Some(i18n.t(&format!("pposture-{id}")));
    }
    let of = |prefix: &str| key.strip_prefix(prefix).is_some_and(|rest| !rest.is_empty());
    let brand = INTEGRATIONS.iter().find(|(prefix, ..)| of(prefix)).map(|(_, brand, _)| (*brand).to_owned());
    brand.or_else(|| of(CUSTOM).then(|| i18n.t("pposture-custom")))
}

/// What the attribute holds, if it is known.
fn help(i18n: &I18n, key: &str) -> Option<String> {
    let name = name(i18n, key)?;
    Some(match NAMED.iter().find(|(known, ..)| *known == key) {
        Some((_, id, _)) => i18n.t(&format!("pposture-{id}-info")),
        None if key.starts_with(CUSTOM) => i18n.t("pposture-custom-info"),
        None => i18n.tf("pposture-integration-info", &[("name", name.into())]),
    })
}

/// All attributes that are known, for a list.
fn known() -> Vec<String> {
    let integrations =
        INTEGRATIONS.iter().flat_map(|(prefix, _, keys)| keys.iter().map(move |key| format!("{prefix}{key}")));
    NAMED.iter().map(|(key, ..)| (*key).to_owned()).chain(integrations).chain([CUSTOM.to_owned()]).collect()
}

fn is_key(key: &str) -> bool {
    let word = |s: &str| !s.is_empty() && s.chars().all(|c| c.is_ascii_alphanumeric() || "_-.".contains(c));
    key.split_once(':').is_some_and(|(space, name)| word(space) && word(name))
}

fn is_plain(value: &str) -> bool {
    let number = !value.is_empty()
        && value.chars().all(|c| c.is_ascii_digit() || "-.".contains(c))
        && value.parse::<f64>().is_ok();
    number || ["true", "false"].contains(&value)
}

#[derive(Clone, Debug, PartialEq)]
struct Condition {
    key: String,
    operator: &'static str,
    /// Without quotes. Only the lists have several.
    values: Vec<String>,
    quoted: bool,
}

impl Condition {
    fn needs_value(&self) -> bool {
        !self.operator.ends_with("SET")
    }

    fn is_list(&self) -> bool {
        self.operator.ends_with("IN")
    }

    /// `None` if something is missing, or can't be written for sure.
    fn text(&self) -> Option<String> {
        if !is_key(&self.key) {
            return None;
        }
        if !self.needs_value() {
            return Some(format!("{} {}", self.key, self.operator));
        }
        let write = |value: &String| match self.quoted {
            // How quotes inside of quotes are written is not documented.
            true => {
                let ok = !value.is_empty() && !value.chars().any(|c| c.is_control() || "'\"\\".contains(c));
                ok.then(|| format!("'{value}'"))
            }
            false => is_plain(value).then(|| value.clone()),
        };
        let values: Vec<String> = self.values.iter().map(write).collect::<Option<_>>()?;
        let value = match (values.as_slice(), self.is_list()) {
            ([], _) => return None,
            (all, true) => format!("[{}]", all.join(", ")),
            ([only], false) => only.clone(),
            _ => return None,
        };
        Some(format!("{} {} {value}", self.key, self.operator))
    }

    /// Only if the parts make exactly this text again.
    fn read(text: &str) -> Option<Condition> {
        let (key, rest) = text.split_once(' ')?;
        let operator = OPERATORS.into_iter().find(|operator| rest.starts_with(operator))?;
        let mut found = Condition { key: key.to_owned(), operator, values: Vec::new(), quoted: false };
        if found.needs_value() {
            let mut value = rest[operator.len()..].trim();
            if found.is_list() {
                value = value.strip_prefix('[')?.strip_suffix(']')?;
            }
            found.quoted = value.starts_with('\'');
            let parts: Vec<&str> = if found.is_list() { value.split(", ").collect() } else { vec![value] };
            let bare = |part: &str| match found.quoted {
                true => part.strip_prefix('\'')?.strip_suffix('\'').map(str::to_owned),
                false => Some(part.to_owned()),
            };
            found.values = parts.into_iter().map(bare).collect::<Option<_>>()?;
        }
        (found.text().as_deref() == Some(text)).then_some(found)
    }
}

/// The parts of the condition that is made now. It only counts after a click.
#[derive(Clone)]
pub struct Parts {
    key: String,
    operator: &'static str,
    /// Several ones have commas between them.
    value: String,
    quoted: bool,
    /// The number of the condition that it replaces, and its text.
    replaces: Option<(usize, String)>,
}

impl Default for Parts {
    fn default() -> Parts {
        Parts { key: String::new(), operator: "==", value: String::new(), quoted: true, replaces: None }
    }
}

impl Parts {
    fn of(condition: Condition, place: usize, text: &str) -> Parts {
        Parts {
            key: condition.key,
            operator: condition.operator,
            value: condition.values.join(", "),
            quoted: condition.quoted,
            replaces: Some((place, text.to_owned())),
        }
    }

    fn condition(&self) -> Condition {
        let key = self.key.trim().to_owned();
        let quoted = match kind(&key) {
            Kind::Text => true,
            Kind::Truth => false,
            Kind::Any => self.quoted,
        };
        let mut found = Condition { key, operator: self.operator, values: Vec::new(), quoted };
        found.quoted &= found.needs_value();
        if found.is_list() {
            found.values = self.value.split(',').map(|value| value.trim().to_owned()).collect();
        } else if found.needs_value() {
            found.values = vec![self.value.trim().to_owned()];
        }
        found
    }

    /// What it would write. A condition that can't be read back the same way
    /// is never written. Truth values are only the two.
    fn text(&self) -> Option<String> {
        let found = self.condition();
        let truth = kind(&found.key) != Kind::Truth || found.values.iter().all(|v| v == "true" || v == "false");
        found.text().filter(|text| truth && Condition::read(text).as_ref() == Some(&found))
    }

    /// Puts it into the list. If the condition that it would replace is not
    /// there any more, nothing happens.
    fn put(&self, items: &mut Items) -> bool {
        let Some(text) = self.text() else { return false };
        match &self.replaces {
            Some((place, old)) => items.replace(*place, old, text),
            None => items.push(text),
        }
    }

    /// Instead of [`Items::list`]: the same list with the parts of each one.
    pub fn ui(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, title: &str, items: &mut Items) {
        let mut removed = None;
        for (n, condition) in items.all().iter().enumerate() {
            let found = Condition::read(condition);
            ui.push_id(("condition", n), |ui| {
                ui.horizontal_wrapped(|ui| {
                    ui.spacing_mut().item_spacing = vec2(6.0, 4.0);
                    let words = short(condition, 30);
                    let remove = format!("{}: {words}", cx.t("ptpl-remove"));
                    if parts::icon_button(ui, t, Icon::Minus, &remove, true).clicked() {
                        removed = Some(n);
                    }
                    if let Some(found) = &found {
                        let button = ui.add(parts::button(t, &cx.t("pposture-open"), false));
                        let button = button.accessible_name(format!("{}: {words}", cx.t("pposture-open")));
                        if button.clicked() {
                            *self = Parts::of(found.clone(), n, condition);
                        }
                    }
                });
                ui.add(Label::new(RichText::new(short(condition, 2 * pick::LONGEST)).monospace()).wrap());
                let key = condition.split([' ', '=', '!', '<', '>']).next().unwrap_or_default();
                let name = name(cx.i18n, key);
                let only_text = found.is_none().then(|| cx.t("pposture-text"));
                let line: Vec<String> = name.into_iter().chain(only_text).collect();
                if !line.is_empty() {
                    parts::hint(ui, t, &line.join(". "));
                }
            });
        }
        if let Some(n) = removed {
            items.remove(n);
            *self = Parts::default(); // the others have another place now
            ui.ctx().request_repaint();
        }
        parts::gap(ui);
        parts::title(ui, t, &cx.t("pposture-as-text"));
        items.typing(ui, t, cx, title);
        self.parts_ui(ui, t, cx, items);
    }

    fn parts_ui(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, items: &mut Items) {
        let id = if self.replaces.is_some() { "pposture-change" } else { "pposture-new" };
        rows::group(ui, cx, id, false, |group| {
            let known = known();
            group.custom(Words::new(cx, "pposture-key", &["pposture-key-info"]).row(), pick::WIDTH, |ui| {
                pick::field(ui, t, cx, &cx.t("pposture-key"), &mut self.key, &pick::all(&known));
            });
            let all = OPERATORS.map(|operator| (operator, operator.to_owned()));
            let words = Words::new(cx, "pposture-operator", &["pposture-operator-info"]);
            if let Some(operator) = group.choice(words.row(), &self.operator, &all) {
                self.operator = operator;
            }
            let found = self.condition();
            if !found.needs_value() {
                return;
            }
            let known: &[&str] = if kind(&found.key) == Kind::Truth { &["true", "false"] } else { &[] };
            let (id, info) = match found.is_list() {
                true => ("pposture-values", "pposture-values-info"),
                false => ("pposture-value", "pposture-value-info"),
            };
            group.custom(Words::new(cx, id, &[info]).row(), pick::WIDTH, |ui| {
                pick::field(ui, t, cx, &cx.t(id), &mut self.value, known);
            });
            if kind(&found.key) == Kind::Any {
                group.switch(Words::new(cx, "pposture-quoted", &["pposture-quoted-info"]).row(), &mut self.quoted);
            }
        });
        if let Some(help) = help(cx.i18n, self.key.trim()) {
            parts::hint(ui, t, &help);
        }
        let text = self.text();
        match &text {
            Some(text) => ui.add(Label::new(RichText::new(short(text, 2 * pick::LONGEST)).monospace()).wrap()),
            None => ui.add(Label::new(RichText::new(cx.t("pposture-incomplete")).color(t.weak).small()).wrap()),
        };
        let fits = self.put(&mut items.clone());
        if text.is_some() && !fits {
            parts::status(ui, t, Tone::Warn, &cx.t("pposture-same"));
        }
        ui.horizontal_wrapped(|ui| {
            let id = if self.replaces.is_some() { "pposture-replace" } else { "pposture-add" };
            if ui.add_enabled(fits, parts::button(t, &cx.t(id), false)).clicked() && self.put(items) {
                *self = Parts::default();
                ui.ctx().request_repaint();
            }
            if self.replaces.is_some() && ui.add(parts::button(t, &cx.t("pposture-cancel"), false)).clicked() {
                *self = Parts::default();
                ui.ctx().request_repaint();
            }
        });
    }
}

#[cfg(test)]
impl Parts {
    pub fn type_value(&mut self, value: &str) {
        self.value = value.into();
    }

    /// As if the parts of this condition were opened.
    pub fn open(&mut self, condition: &str) {
        *self = Parts::of(Condition::read(condition).expect("it has parts"), 0, condition);
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn a_condition_is_only_read_if_it_is_written_the_same_way() {
        // Those of Android, whole.
        for text in [
            "node:os IN ['macos', 'windows', 'linux']",
            "node:osVersion >= '14.0'",
            "node:tsVersion >= '1.86'",
            "node:tsReleaseTrack == 'stable'",
            "node:tsAutoUpdate == true",
            "node:tsStateEncrypted == true",
            "ip:country IN ['US', 'CA']",
            "ip:publicAddress IN ['203.0.113.0/24']",
            "falcon:ztaScore >= 70",
            "sentinelOne:infected == false",
            "intune:complianceState == 'compliant'",
            "custom:tier == 'prod'",
            "custom:tier IS SET",
            "custom:tier NOT SET",
            "ip:country NOT IN ['US']",
            "custom:n IN [1, -2.5]",
            "custom:n < 5",
            "custom:n <= 5",
        ] {
            let found = Condition::read(text).unwrap_or_else(|| panic!("{text}"));
            assert_eq!(found.text().as_deref(), Some(text));
            let parts = Parts::of(found, 0, text);
            assert_eq!(parts.text().as_deref(), Some(text), "unchanged parts make the same condition");
        }
        // The rest can mean the same, but is written in another way or is not
        // known here.
        for text in [
            "",
            "node:os",
            "node:os==  'macos'",
            "node:os  == 'macos'",
            "node:os == \"macos\"",
            " node:os == 'macos'",
            "node:os == 'macos' ",
            "node:os == 'macos' || node:os == 'linux'",
            "node:os == 'mac\\'os'",
            "node:os IN ['a','b']",
            "node:os IN ['a', 1]",
            "node:os IN ['a, b']x",
            "node:os IN []",
            "node:os IN 'a'",
            "node:os == ['a']",
            "node:os == macos",
            "node:os == ''",
            "node:os LIKE 'a'",
            "node:os IS SETTLED",
            "node:os IS SET ",
            "custom:n == 1e5",
            "custom: == 1",
            "os == 'macos'",
            "custom:n == +1",
        ] {
            assert_eq!(Condition::read(text), None, "{text:?}");
        }
        // A comma inside of quotes would be another value.
        assert_eq!(Condition::read("custom:a IN ['x, y']"), None);
    }

    fn parts(key: &str, operator: &'static str, value: &str, quoted: bool) -> Option<String> {
        Parts { key: key.into(), operator, value: value.into(), quoted, replaces: None }.text()
    }

    #[test]
    fn only_what_is_certain_is_written() {
        let written = |text: &str| Some(text.to_owned());
        // For the attributes that are known, the switch for quotes does not count.
        assert_eq!(parts("node:os", "==", " macos ", false), written("node:os == 'macos'"));
        assert_eq!(parts("node:tsVersion", ">=", "1.86", false), written("node:tsVersion >= '1.86'"));
        assert_eq!(parts("node:tsAutoUpdate", "==", "true", true), written("node:tsAutoUpdate == true"));
        assert_eq!(parts("falcon:ztaScore", ">=", "70", false), written("falcon:ztaScore >= 70"));
        assert_eq!(parts("custom:n", "==", "70", true), written("custom:n == '70'"));
        assert_eq!(parts("ip:country", "NOT IN", "US, CA", false), written("ip:country NOT IN ['US', 'CA']"));
        assert_eq!(parts("custom:n", "IS SET", "ignored'", true), written("custom:n IS SET"));
        for (key, operator, value, quoted) in [
            ("", "==", "x", true),
            ("custom:", "==", "x", true),
            ("custom:a b", "==", "x", true),
            ("custom:a", "==", "", true),
            ("custom:a", "==", "it's", true),
            ("custom:a", "==", "a\\", true),
            ("custom:a", "==", "a\nb", true),
            ("custom:a", "==", "x", false),
            ("custom:a", "==", "1 || 2", false),
            ("custom:a", "IN", "a,,b", true),
            ("custom:a", "IN", "", true),
            ("node:tsAutoUpdate", "==", "1", false),
        ] {
            assert_eq!(parts(key, operator, value, quoted), None, "{key} {operator} {value:?}");
        }
    }

    #[test]
    fn only_the_condition_that_was_opened_is_replaced() {
        let old = "node:os == 'macos'";
        let mut items = Items::new(&["other || 1".into(), old.into()]);
        let mut open = Parts::of(Condition::read(old).unwrap(), 1, old);
        open.value = "linux".into();
        // The list has changed meanwhile.
        let mut moved = Items::new(&[old.into(), "other || 1".into()]);
        assert!(!open.put(&mut moved));
        assert_eq!(moved.values(), [old, "other || 1"]);
        assert!(open.put(&mut items));
        assert_eq!(items.values(), ["other || 1", "node:os == 'linux'"]);
        // One that is there already is not added again.
        let same = Parts { replaces: None, ..open };
        assert!(!same.put(&mut items));
        assert_eq!(items.values().len(), 2);
    }

    #[test]
    fn every_known_attribute_has_a_name_and_an_explanation() {
        for language in ["en", "ru"] {
            let i18n = I18n::new(Some(language));
            for key in known().into_iter().filter(|key| key != CUSTOM).chain(["custom:tier".into()]) {
                assert!(
                    is_key(&key) && name(&i18n, &key).is_some() && help(&i18n, &key).is_some(),
                    "{language}: {key}"
                );
            }
        }
        let i18n = I18n::new(Some("en"));
        for key in ["", "custom:", "falcon:", "node:osversion", "new:x"] {
            assert!(name(&i18n, key).is_none() && help(&i18n, key).is_none(), "{key}");
        }
    }
}
