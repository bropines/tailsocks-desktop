use std::collections::BTreeSet;

use super::*;

/// What the search has to know, each of which has to be somewhere. A new row
/// also needs its words in `find.ftl`.
const SETTINGS: &[&str] = &[
    "exp-share",
    "exp-offer",
    "exp-tailcat",
    "exp-admin",
    "exp-remote",
    "exp-byedpi",
    "exp-lock",
    "exp-extra",
    "exp-webdav",
    "exp-tv",
    "exp-folders",
    "exp-lan",
    "exp-managed",
    "exp-agents",
    "exp-tun",
    "agents-state",
    "agents-new",
    "agents-end",
    "agents-snippet",
    "managed-on",
    "managed-guests",
    "managed-full",
    "managed-port",
    "managed-end",
    "general-language",
    "general-theme",
    "general-scale",
    "general-show-news",
    "general-login",
    "general-login-hidden",
    "general-notifications",
    "updates-on-launch",
    "updates-betas",
    "updates-route",
    "general-about",
    "settings-name",
    "settings-hostname",
    "settings-routes",
    "settings-shields",
    "control-proxy",
    "setup-presets",
    "control-dns",
    "settings-logout-title",
    "protection-password",
    "drive-guard-redirects",
    "drive-guard-pages",
    "protection-kill-switch",
    "protection-kill-dns",
    "protection-kill-cgnat",
    "protection-kill-search",
    "networks",
    "more-lan",
    "more-exit-auto",
    "more-open-socks",
    "more-open-http",
    "more-strict",
    "more-ports",
    "ports-title",
    "more-udp",
    "more-stop",
    "more-dns",
    "more-port",
    "more-watch",
    "more-restarts",
    "home-view",
    "home-edit-title",
    "home-mac-style",
    "home-transparency",
    "home-back",
    "home-tint",
    "home-titlebar",
    "control-rescue",
    "control-dns-direct",
    "control-doh",
    "control-no-system-proxy",
    "look-icon",
    "lock-state",
    "tray-stop-all",
    "byedpi",
    "byedpi-program",
    "backup-export",
    "backup-import",
    "enc-create",
    "enc-open",
    "offers-exit",
    "offers-routes",
    "offers-connector",
    "offers-ssh",
    "offers-tags",
    "offers-posture",
    "offers-relay",
    "cache-use",
    "cache-clear",
    "extra-title",
    "filter-title",
    "console-title",
    "lan-title",
    "lan-auth-delay",
    "sysi-links",
    "sysi-menu",
    "sysi-send-to",
    "sysi-finder",
    "sysi-linux",
    "traypop-quick",
    "hot-title",
    "dnsb-on",
    "dnsb-account",
    "dnsb-address",
    "dnsb-port",
];

fn languages() -> [I18n; 2] {
    ["en", "ru"].map(|language| I18n::new(Some(language)))
}

/// Each one has exactly one place, and none is missing.
#[test]
fn every_setting_has_one_category() {
    let all: Vec<&str> = table::all().flat_map(|category| category.settings).map(|s| s.title).collect();
    let unique: BTreeSet<&str> = all.iter().copied().collect();
    assert_eq!(all.len(), unique.len(), "one is there twice");
    assert_eq!(unique, SETTINGS.iter().copied().collect::<BTreeSet<&str>>());
    for i18n in languages() {
        let mut shown: Vec<String> = everything().map(|place| i18n.t(title(place))).collect();
        let count = shown.len();
        shown.sort();
        shown.dedup();
        assert_eq!(shown.len(), count, "two have the same title: {shown:?}");
    }
    for title in SETTINGS {
        let category = table::category_of(title).unwrap();
        assert!(category.settings.iter().any(|setting| setting.title == *title), "{title}");
    }
    assert!(table::category_of("settings-look").is_none(), "a category is no setting");
}

/// Every text is there: a missing one would show as its ID. And every list of
/// words belongs to something.
#[test]
fn everything_has_its_texts_and_words_in_all_languages() {
    let mut known = BTreeSet::from(["find-read-as", "find-closest", "find-little-words"].map(str::to_owned));
    for i18n in languages() {
        for place in everything() {
            let words = format!("find-{}", title(place));
            assert!(i18n.has(title(place)) && i18n.has(&words), "{words}");
            assert!(parts(&i18n.t(&words)).next().is_some(), "{words}");
            assert!(place.1.is_none_or(|setting| i18n.has(setting.info)), "{words}");
            known.insert(words);
        }
        assert!(little_words(&i18n).len() > 20);
    }
    let file = include_str!("../../../../../i18n/en/find.ftl").lines();
    let ids = file.filter(|line| !line.starts_with('#')).filter_map(|line| line.split_once(" ="));
    assert_eq!(ids.map(|(id, _)| id.to_owned()).collect::<BTreeSet<_>>(), known);
}

/// What is not shown on a system is not found there either.
#[test]
fn the_look_is_only_found_where_it_can_be_chosen() {
    for (os, style, transparency) in [(Os::Mac, true, true), (Os::Windows, false, true), (Os::Linux, false, false)] {
        let found: Vec<&str> = everything().filter(|place| is_here(*place, os)).map(title).collect();
        assert_eq!(found.contains(&"home-mac-style"), style, "{os:?}");
        assert_eq!(found.contains(&"home-transparency"), transparency, "{os:?}");
        assert_eq!(found.contains(&"home-back"), os == Os::Windows, "{os:?}");
        assert_eq!(found.contains(&"home-tint"), os == Os::Windows, "{os:?}");
        assert_eq!(found.contains(&"home-titlebar"), os == Os::Windows, "{os:?}");
        assert!(found.contains(&"home-view") && found.contains(&"settings-look"), "{os:?}");
    }
}

#[test]
fn everything_is_found_by_its_title_in_all_languages() {
    let languages = languages();
    for shown in &languages {
        let mut index = Index::new(shown, Os::THIS);
        for place in everything() {
            let expected = is_here(place, Os::THIS);
            for typed in &languages {
                let found = index.find(shown, &typed.t(title(place))).found;
                let first: Vec<&str> = found.iter().take(4).map(Found::title).collect();
                assert_eq!(first.contains(&title(place)), expected, "{}: {first:?}", typed.t(title(place)));
            }
        }
    }
}

/// In both languages of the app, each query finds its setting or category
/// among the first ones.
fn finds(within: usize, cases: &[(&str, &str)]) {
    for i18n in languages() {
        let mut index = Index::new(&i18n, Os::THIS);
        for (query, wanted) in cases {
            let found = index.find(&i18n, query).found;
            let first: Vec<&str> = found.iter().take(within).map(Found::title).collect();
            assert!(first.contains(wanted), "{query}: {first:?}, not {wanted}");
        }
    }
}

// What people type, as in Android's SettingsSearchQueriesTest.kt at c2224f4b,
// for what is here too. If one of these fails, a list in find.ftl has probably
// lost a word.

#[test]
fn names_in_both_languages() {
    finds(
        1,
        &[
            ("LANGUAGE", "general-language"),
            ("язык", "general-language"),
            ("obhod", "settings-bypass"),
            ("обход блокировок", "settings-bypass"),
            ("getting past blocks", "settings-bypass"),
            ("magicdns", "more-dns"),
            ("kill switch", "protection-kill-switch"),
            ("киллсвич", "protection-kill-switch"),
            ("ports of the proxies", "ports-title"),
            ("443 порт", "more-port"), // in any order
            ("tailnet lock", "lock-title"),
            ("вид главной", "home-view"),
            ("бета", "updates-betas"),
        ],
    );
}

#[test]
fn other_names_and_typical_values() {
    finds(
        1,
        &[
            ("vpn", "settings-tun"),
            ("впн", "settings-tun"),
            ("цензура", "settings-bypass"),
            ("censorship", "settings-bypass"),
            ("автозапуск", "general-login"),
            ("autostart", "general-login"),
            ("start on boot", "general-login"),
            ("dark mode", "general-theme"),
            ("тёмная тема", "general-theme"),
            ("font size", "general-scale"),
            ("размер шрифта", "general-scale"),
            ("hostname", "settings-hostname"),
            ("имя устройства", "settings-hostname"),
            ("logout", "settings-logout-title"),
            ("разлогиниться", "settings-logout-title"),
            ("8.8.8.8", "control-dns"),
            ("doh", "control-dns"),
            ("adguard", "filter-title"),
            ("pi-hole", "control-rescue"),
            ("zapret", "byedpi"),
            ("netbird", "networks"),
            ("printer", "more-lan"),
            ("netmap cache", "cache-use"),
            ("киллсвитч", "protection-kill-switch"),
        ],
    );
}

/// Where a setting is not there, its words lead to nothing else. "serial
/// number" had led to the home page, because of the number of its columns.
#[test]
fn what_is_not_on_this_system_is_not_answered_with_something_else() {
    for i18n in languages() {
        for os in [Os::Mac, Os::Windows, Os::Linux] {
            let mut index = Index::new(&i18n, os);
            for query in ["serial number", "серийный номер", "serial number banana", "serail number"] {
                let found = index.find(&i18n, query).found;
                let found: Vec<&str> = found.iter().map(Found::title).collect();
                match os {
                    Os::Windows => assert_eq!(found.first(), Some(&"offers-posture"), "{query}: {found:?}"),
                    _ => assert!(found.is_empty(), "{os:?}, {query}: {found:?}"),
                }
            }
            // What is there is found as before, also with a part of the query.
            let answer = index.find(&i18n, "киллсвич banana");
            assert!(answer.closest && answer.found[0].title() == "protection-kill-switch", "{os:?}");
        }
    }
}

/// The same for a category that is not available now.
#[test]
fn what_is_not_available_now_is_not_answered_with_something_else() {
    let [en, _] = languages();
    let mut index = Index::new(&en, Os::THIS);
    let answer = index.find(&en, "vpn banana");
    let titles = |all: Vec<&Found>| all.into_iter().map(Found::title).collect::<Vec<_>>();
    assert!(answer.closest && titles(answer.available(|_| true)).first() == Some(&"settings-tun"));
    let left = titles(answer.available(|found| found.title() != "settings-tun"));
    assert!(left.is_empty(), "{left:?}");

    // Those that are certain, or come after one that is there, stay.
    let [all, some] = [vec![(1, true), (2, false), (3, true)], vec![(2, false), (3, true)]];
    let keep = |gone: i32, closest| shown(all.clone(), closest, |(n, _)| *n != gone, |(_, solid)| *solid);
    assert_eq!((keep(1, false), keep(1, true)), (some[1..].to_vec(), vec![]));
    assert_eq!(keep(3, false), all[..2]);
}

#[test]
fn words_that_several_settings_share() {
    finds(
        4,
        &[
            ("port", "ports-title"),
            ("порт", "ports-title"),
            ("proxy", "settings-proxies"),
            ("прокси", "settings-proxies"),
            ("dpi", "byedpi"),
            ("дпи", "byedpi"),
            ("бэкап", "backup-export"),
            ("backup", "backup-title"),
            ("dns", "settings-dns"),
            ("днс", "settings-dns"),
            ("headscale", "control-proxy"),
            // It also begins to sound like "login".
            ("логи", "settings-diagnostics"),
            ("выйти", "settings-logout-title"),
        ],
    );
}

#[test]
fn questions() {
    finds(
        3,
        &[
            ("как включить впн", "settings-tun"),
            ("how do i change the port", "ports-title"),
            ("where are the logs", "settings-diagnostics"),
            ("где поменять язык", "general-language"),
            ("как сменить тему", "general-theme"),
            ("как настроить обход блокировок", "settings-bypass"),
            ("как сделать бэкап", "backup-title"),
        ],
    );
}

#[test]
fn typos_other_layouts_and_transliterations() {
    finds(
        3,
        &[
            ("autostrat", "general-login"),
            ("автозапсук", "general-login"),
            ("censrship", "settings-bypass"),
            ("блкировки", "settings-bypass"),
            ("langauge", "general-language"),
            ("magicdsn", "more-dns"),
            ("мзт", "settings-tun"),
            ("вты", "settings-dns"),
            ("ntvf", "general-theme"),
            ("zpsr", "general-language"),
            ("fdnjpfgecr", "general-login"),
            ("j,[jl ,kjrbhjdjr", "settings-bypass"),
            ("ghjrcb", "settings-proxies"),
            ("obhod blokirovok", "settings-bypass"),
            ("avtozapusk", "general-login"),
            ("yazyk", "general-language"),
            ("tema", "general-theme"),
            ("proksi", "settings-proxies"),
            ("bekap", "backup-title"),
        ],
    );
    for i18n in languages() {
        let mut index = Index::new(&i18n, Os::THIS);
        for (typed, meant) in [("ghjrcb", Some("прокси")), ("мзт", Some("vpn")), ("прокси", None)] {
            assert_eq!(index.find(&i18n, typed).read_as.as_deref(), meant, "{typed}");
        }
        for nonsense in ["zzzzqqq", "qwfpgjluy", "ъъъъъ", "…?!"] {
            let answer = index.find(&i18n, nonsense);
            let found: Vec<&str> = answer.found.iter().map(Found::title).collect();
            assert!(found.is_empty() && !answer.closest, "{nonsense}: {found:?}");
        }
        assert!(index.find(&i18n, "киллсвич banana").closest);
    }
}

#[test]
fn a_word_that_is_not_shown_is_named() {
    for i18n in languages() {
        let mut index = Index::new(&i18n, Os::THIS);
        let mut word = |query: &str| index.find(&i18n, query).found.remove(0).word;
        assert_eq!(word("киллсвич").as_deref(), Some("киллсвич"));
        let language = word("язык");
        assert!(if i18n.is("ru") { language.is_none() } else { language.is_some() }, "{language:?}");
    }
}

/// Otherwise each frame would take long, and the index would stay forever.
#[test]
fn the_index_is_only_there_while_somebody_types() {
    let [en, ru] = languages();
    let mut search = Search::default();
    search.update(&en, "", false);
    assert!(search.index.is_none() && search.answer().is_none());
    search.update(&en, "", true);
    assert!(search.index.is_some(), "it is ready before the first letter");
    search.update(&en, "zzzzqqq", true);
    assert!(search.answer().unwrap().found.is_empty());
    search.update(&en, "language", true);
    let first = |search: &Search| search.answer().unwrap().found[0].title();
    assert_eq!(first(&search), "general-language");

    // The answer stays, and is not searched for again.
    search.update(&en, "language", false);
    assert!(search.index.is_none());
    search.last.as_mut().unwrap().2.found.clear();
    search.update(&en, "language", false);
    assert!(search.answer().unwrap().found.is_empty());
    // With another language of the app, other words are shown.
    search.update(&ru, "language", false);
    let word = search.answer().unwrap().found[0].word.as_deref();
    assert_eq!((first(&search), word), ("general-language", Some("Language")));
    search.update(&ru, "  ", false);
    assert!(search.answer().is_none() && search.index.is_none());
}
