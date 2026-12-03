//! The texts of the interface, from `i18n/<language>/*.ftl`.
//!
//! Every file has its own prefix, such as `devices-` in `devices.ftl`. A test
//! checks that all languages have the same messages with the same variables.

use fluent_bundle::concurrent::FluentBundle;
use fluent_bundle::{FluentArgs, FluentResource};

macro_rules! language {
    ($lang:literal) => {
        files!($lang: ["app", "accounts", "devices", "onboarding", "settings", "tray", "protection", "general", "nodes", "files", "control", "diagnostics", "apps", "networks", "errors", "updates", "more", "setup", "share", "layer", "reach", "ports", "tun", "home", "parts", "look", "places", "guard", "fhist", "lock", "device", "drive", "serve", "byedpi", "net", "offers", "cache", "extra", "backup", "links", "tmap", "wmap", "find", "live", "filter", "sysnet", "routes", "remote", "admin", "services", "tailcat", "console", "tnet", "listen", "exposed", "policy", "exp", "scan", "tv", "own", "lan", "apages", "access", "checks", "whocan", "agentmap", "ptpl", "prules", "enc", "managed", "speed", "xfer", "dping", "best", "fbye", "why", "kde", "pserver", "pcover", "pposture", "prelay", "pderp", "cat", "code", "agents", "aweb", "anet", "afind", "atags", "arights", "asocks", "aclient", "sysi", "quick", "hot", "aserver", "wake", "confirm", "traypop", "disk", "dbrowse", "widget", "dnsb"])
    };
}

macro_rules! files {
    ($lang:literal: [$($file:literal),* $(,)?]) => {
        ($lang, &[$(include_str!(concat!("../../../i18n/", $lang, "/", $file, ".ftl"))),*] as &[&str])
    };
}

/// English comes first: it is used when a system language is not here. The
/// codes are the names of the folders: a language with a region (`zh-TW`) is
/// found before the plain one.
const LANGUAGES: &[(&str, &[&str])] =
    &[language!("en"), language!("ru"), language!("ja"), language!("ko"), language!("zh-CN"), language!("zh-TW")];

pub struct I18n(FluentBundle<FluentResource>, &'static str);

/// The language of `LANGUAGES` for a tag such as "ru", "ru_RU.UTF-8" or
/// "zh-Hant-TW". Unknown is English.
fn pick(wanted: &str) -> &'static (&'static str, &'static [&'static str]) {
    let tag = wanted.split(['.', '@']).next().unwrap_or_default().replace('_', "-").to_ascii_lowercase();
    let find = |code: &str| LANGUAGES.iter().find(|(l, _)| l.eq_ignore_ascii_case(code));
    let primary = tag.split('-').next().unwrap_or_default();
    find(&tag)
        .or_else(|| {
            // Chinese has two of ours: the traditional script is for Taiwan, Hong Kong and Macau.
            let traditional = tag.split('-').skip(1).any(|part| ["hant", "tw", "hk", "mo"].contains(&part));
            match (primary, traditional) {
                ("zh", true) => find("zh-TW"),
                ("zh", false) => find("zh-CN"),
                _ => find(primary),
            }
        })
        .unwrap_or(&LANGUAGES[0])
}

/// The code of the language that a tag such as "zh-Hant" is shown in.
pub fn code_of(tag: &str) -> &'static str {
    pick(tag).0
}

impl I18n {
    /// `wanted` is a language such as "ru" or "ru-RU"; `None` is the system's.
    pub fn new(wanted: Option<&str>) -> I18n {
        let system = if wanted.is_none() { sys_locale::get_locale() } else { None };
        let wanted = wanted.map(str::to_owned).or(system).unwrap_or_default();
        let (lang, files) = pick(&wanted);
        let mut bundle = FluentBundle::new_concurrent(vec![lang.parse().expect("a language of ours")]);
        bundle.set_use_isolating(false); // egui would draw the marks
        for text in *files {
            let resource = FluentResource::try_new((*text).to_owned()).expect("the tests parse every file");
            bundle.add_resource(resource).expect("the tests find repeated messages");
        }
        I18n(bundle, lang)
    }

    /// Whether the texts are in this language, such as "ru". "zh" is both Chinese ones.
    pub fn is(&self, language: &str) -> bool {
        self.0.locales.first().is_some_and(|l| l.language.as_str() == language)
    }

    /// The code of the texts that are used, such as "zh-TW".
    pub fn code(&self) -> &'static str {
        self.1
    }

    pub fn t(&self, id: &str) -> String {
        self.format(id, None)
    }

    /// For messages whose ID comes from the layer.
    pub fn has(&self, id: &str) -> bool {
        self.0.has_message(id)
    }

    /// With variables: `tf("devices-count", &[("count", 3.into())])`.
    pub fn tf(&self, id: &str, args: &[(&str, fluent_bundle::FluentValue)]) -> String {
        let mut all = FluentArgs::new();
        for (name, value) in args {
            all.set(*name, value.clone());
        }
        self.format(id, Some(&all))
    }

    /// A missing message shows as its ID, so it is seen and not empty.
    fn format(&self, id: &str, args: Option<&FluentArgs>) -> String {
        let Some(pattern) = self.0.get_message(id).and_then(|m| m.value()) else {
            debug_assert!(false, "no message {id:?}");
            return id.to_owned();
        };
        self.0.format_pattern(pattern, args, &mut Vec::new()).into_owned()
    }
}

#[cfg(test)]
mod tests {
    use std::collections::{BTreeMap, BTreeSet};

    use super::*;

    /// Message ID -> its variables. Crude, but a `$` is nothing else here.
    fn messages(files: &[&str]) -> BTreeMap<String, BTreeSet<String>> {
        let mut out = BTreeMap::new();
        for text in files {
            FluentResource::try_new((*text).to_owned()).unwrap_or_else(|(_, e)| panic!("{e:?}"));
            let mut id = String::new();
            for line in text.lines().filter(|l| !l.starts_with('#') && !l.trim().is_empty()) {
                let mut rest = line;
                if !line.starts_with([' ', '}', '*', '[']) {
                    let (name, value) = line.split_once('=').unwrap_or_else(|| panic!("no message: {line}"));
                    id = name.trim().to_owned();
                    assert!(out.insert(id.clone(), BTreeSet::new()).is_none(), "{id} is there twice");
                    rest = value;
                }
                for part in rest.split('$').skip(1) {
                    let end = part.find(|c: char| !c.is_alphanumeric() && c != '-' && c != '_').unwrap_or(part.len());
                    out.get_mut(&id).unwrap().insert(part[..end].to_owned());
                }
            }
        }
        out
    }

    #[test]
    fn languages_have_the_same_messages() {
        let english = messages(LANGUAGES[0].1);
        for (lang, files) in LANGUAGES {
            let ours = messages(files);
            for (id, vars) in &english {
                assert_eq!(ours.get(id), Some(vars), "{lang}: {id}");
            }
            assert_eq!(ours.len(), english.len(), "{lang} has messages that English does not have");
        }
    }

    #[test]
    fn chooses_the_language() {
        assert_eq!(I18n::new(Some("ru-RU")).t("app-devices"), "Устройства");
        assert_eq!(I18n::new(Some("xx")).t("app-devices"), "Devices");
        assert!(I18n::new(Some("ru-RU")).is("ru") && I18n::new(Some("xx")).is("en"));
        for (tag, code) in [
            ("ja", "ja"),
            ("ja_JP.UTF-8", "ja"),
            ("ko-KR", "ko"),
            ("zh", "zh-CN"),
            ("zh-CN", "zh-CN"),
            ("zh_CN", "zh-CN"),
            ("zh-Hans-CN", "zh-CN"),
            ("zh-SG", "zh-CN"),
            ("zh-TW", "zh-TW"),
            ("zh-Hant", "zh-TW"),
            ("zh-HK", "zh-TW"),
            ("zh-Hant-TW", "zh-TW"),
            ("en-US", "en"),
            ("", "en"),
            ("fr-FR", "en"),
        ] {
            assert_eq!(I18n::new(Some(tag)).code(), code, "{tag}");
        }
    }

    /// Every message of every language is made with the variables that it
    /// says, and Fluent finds nothing wrong: no missing reference, no missing
    /// variable, no selector without a default. A text is empty only where
    /// English is (a selector can end in nothing).
    #[test]
    fn every_message_of_every_language_is_made_without_errors() {
        let english = messages(LANGUAGES[0].1);
        let make = |i18n: &I18n, id: &str, vars: &BTreeSet<String>| {
            let mut args = FluentArgs::new();
            for var in vars {
                args.set(var.as_str(), 2);
            }
            let pattern = i18n.0.get_message(id).and_then(|m| m.value()).unwrap_or_else(|| panic!("no {id}"));
            let mut errors = Vec::new();
            let text = i18n.0.format_pattern(pattern, Some(&args), &mut errors).into_owned();
            assert!(errors.is_empty(), "{id}: {errors:?}");
            text
        };
        let base = I18n::new(Some("en"));
        for (lang, _) in LANGUAGES {
            let i18n = I18n::new(Some(lang));
            assert_eq!(i18n.code(), *lang);
            for (id, vars) in &english {
                let text = make(&i18n, id, vars);
                assert_eq!(text.trim().is_empty(), make(&base, id, vars).trim().is_empty(), "{lang}: {id}");
            }
        }
    }
}
