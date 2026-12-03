//! The cases of Android's SearchEngineTest.kt at c2224f4b.

use super::*;

/// Its ID, the titles in both languages, the keywords, the place, and what it
/// does.
type Sample = (&'static str, [&'static str; 2], &'static str, &'static str, &'static str);

const SAMPLES: &[Sample] = &[
    (
        "tunnel",
        ["Tunnel mode", "Режим туннеля"],
        "vpn, tun, kill switch, always-on, whole device, впн, тун, весь трафик",
        "",
        "Proxy, VPN (TUN) or Root — how traffic leaves this device",
    ),
    ("proxies", ["Proxies", "Прокси"], "socks, http, listener, сокс, порт прокси", "", ""),
    ("socks_address", ["SOCKS5 Address", "Адрес SOCKS5"], "bind, listen, port, порт", "Local proxies", ""),
    (
        "bypass",
        ["Censorship bypass", "Обход блокировок"],
        "dpi, blocked, unblock, rkn, блокировки, цензура, ркн, dpi",
        "",
        "Control plane proxy and ByeByeDPI",
    ),
    ("exit_node", ["Exit Node", "Выходной узел"], "vpn country, location, экзит нода, страна", "", ""),
    ("dns", ["DNS", "DNS"], "resolver, names, днс, резолвер, имена", "", ""),
    ("dns_proxy", ["DNS Proxy Address", "Адрес DNS-прокси"], "", "DNS", ""),
    ("magicdns", ["Use MagicDNS", "Использовать MagicDNS"], "", "DNS", ""),
    ("autostart", ["Auto-start on Boot", "Автозапуск при загрузке"], "startup, launch at boot, автостарт", "", ""),
    ("theme", ["Interface Theme", "Тема оформления"], "dark, light, night, тёмная, светлая, ночная", "", ""),
    ("language", ["App Language", "Язык приложения"], "locale, translation, перевод, локаль", "", ""),
    (
        "backup",
        ["Backup & restore", "Резервные копии"],
        "export, import, save settings, бэкап, экспорт, импорт",
        "",
        "",
    ),
    ("logs", ["Logs", "Логи"], "journal, журнал", "", ""),
    ("auth_key", ["Auth Key", "Ключ авторизации"], "authkey, pre-auth, ключ", "", ""),
    (
        "keep_awake",
        ["Keep the connection awake", "Держать соединение активным"],
        "battery, wake lock, doze, sleep, батарея, сон",
        "",
        "",
    ),
    ("control_port", ["Port 443 only", "Только порт 443"], "tls, https", "Censorship bypass", ""),
    ("tun_engine", ["TUN engine", "Движок TUN"], "", "Настройки режима TUN", ""),
    (
        "wifi",
        ["Expose proxies to local network", "Открыть прокси в локальную сеть"],
        "wi-fi, lan, hotspot, вай-фай, локалка",
        "",
        "",
    ),
];

const LITTLE: &str = "how,do,i,to,the,a,change,set,enable,turn,on,off,where,is,\
    как,где,включить,выключить,поменять,изменить,настроить,мне,в,на";

fn little() -> Vec<String> {
    LITTLE.split(',').map(str::to_owned).collect()
}

fn entry((_, titles, keywords, place, does): &Sample) -> Entry {
    let mut entry: Entry = titles.iter().map(|title| (Field::Title, (*title).to_owned())).collect();
    entry.extend(keywords.split(", ").map(|keyword| (Field::Keyword, keyword.to_owned())));
    entry.push((Field::Place, (*place).to_owned()));
    entry.push((Field::Description, (*does).to_owned()));
    entry
}

fn engine() -> Engine {
    Engine::new(SAMPLES.iter().map(entry), &little())
}

/// The IDs of what is found.
fn ids(engine: &mut Engine, query: &str) -> Vec<&'static str> {
    engine.search(query).hits.iter().map(|hit| SAMPLES[hit.entry].0).collect()
}

/// Each query finds its entry first.
fn finds(cases: &[(&str, &str)]) {
    let mut engine = engine();
    for (query, id) in cases {
        let found = ids(&mut engine, query);
        assert_eq!(found.first(), Some(id), "{query}: {found:?}");
    }
}

#[test]
fn a_query_in_either_language_finds_the_entry() {
    finds(&[
        ("tunnel", "tunnel"),
        ("туннель", "tunnel"),
        ("proxies", "proxies"),
        ("прокси", "proxies"),
        ("exit node", "exit_node"),
        ("выходной узел", "exit_node"),
        ("language", "language"),
        ("язык", "language"),
        ("theme", "theme"),
        ("тема", "theme"),
        ("logs", "logs"),
        ("логи", "logs"),
    ]);
}

#[test]
fn typos_are_forgiven() {
    finds(&[
        ("tunel", "tunnel"),
        ("tunnle", "tunnel"),
        ("tunnell", "tunnel"),
        ("тунель", "tunnel"),
        ("тунннель", "tunnel"),
        ("censrship", "bypass"),
        ("cenzorship", "bypass"),
        ("блкировки", "bypass"),
        ("блокирвоки", "bypass"),
        ("автзапуск", "autostart"),
        ("автозапсук", "autostart"),
        ("bakcup", "backup"),
        ("bckup", "backup"),
        ("langauge", "language"),
        ("languag", "language"),
    ]);
}

#[test]
fn the_order_of_the_words_does_not_matter_and_a_part_is_enough() {
    finds(&[
        ("node exit", "exit_node"),
        ("узел выходной", "exit_node"),
        ("address socks5", "socks_address"),
        ("address dns proxy", "dns_proxy"),
        ("блокировок обход", "bypass"),
        ("cens", "bypass"),
        ("tunn", "tunnel"),
        ("lang", "language"),
        ("автоз", "autostart"),
        ("блок", "bypass"),
        ("выходн", "exit_node"),
        ("magic", "magicdns"),
        ("back", "backup"),
        // "ё" and "е" are one letter.
        ("темная", "theme"),
        ("тёмная", "theme"),
        ("держать соединёние", "keep_awake"),
    ]);
}

#[test]
fn the_wrong_keyboard_layout_is_read_as_the_other_one() {
    let mut engine = engine();
    for (typed, id, meant) in [
        ("ghjrcb", "proxies", "прокси"),
        ("мзт", "tunnel", "vpn"),
        ("j,[jl", "bypass", "обход"),
        ("ntvf", "theme", "тема"),
        ("вты", "dns", "dns"),
        ("ифслгз", "backup", "backup"),
        ("zpsr", "language", "язык"),
        ("учше тщву", "exit_node", "exit node"),
    ] {
        let found = engine.search(typed);
        assert_eq!(found.read_as.as_deref(), Some(meant), "{typed}");
        assert_eq!(SAMPLES[found.hits[0].entry].0, id, "{typed}");
    }
    for typed in ["proxy", "прокси"] {
        assert_eq!(engine.search(typed).read_as, None, "it is found as it is");
    }
}

#[test]
fn a_transliteration_finds_the_word() {
    finds(&[
        ("proksi", "proxies"),
        ("obhod", "bypass"),
        ("blokirovki", "bypass"),
        ("avtozapusk", "autostart"),
        ("yazyk", "language"),
        ("tema", "theme"),
        ("klyuch", "auth_key"),
        ("vyhodnoi uzel", "exit_node"),
        ("zhurnal", "logs"),
        ("bekap", "backup"),
        // English words in Russian letters.
        ("днс", "dns"),
        ("впн", "tunnel"),
        ("сокс", "socks_address"),
        ("порт 443", "control_port"),
        // By the name of its place.
        ("nastroiki tun", "tun_engine"),
    ]);
}

#[test]
fn other_names_are_keywords() {
    finds(&[
        ("vpn", "tunnel"),
        ("kill switch", "tunnel"),
        ("always-on", "tunnel"),
        ("always on", "tunnel"),
        ("ркн", "bypass"),
        ("цензура", "bypass"),
        ("dpi", "bypass"),
        ("blocked", "bypass"),
        ("battery", "keep_awake"),
        ("батарея", "keep_awake"),
        ("doze", "keep_awake"),
        ("бэкап", "backup"),
        ("export", "backup"),
        ("журнал", "logs"),
        ("wifi", "wifi"),
        ("wi-fi", "wifi"),
        ("вай фай", "wifi"),
    ]);
}

#[test]
fn the_little_words_of_a_question_do_no_harm() {
    finds(&[
        ("как включить впн", "tunnel"),
        ("how do i change the port", "control_port"),
        ("how to turn on the vpn", "tunnel"),
        ("где поменять язык", "language"),
        ("как настроить обход блокировок", "bypass"),
        ("where is the dark theme", "theme"),
        ("on boot", "autostart"),
    ]);
    // Alone, they are searched for.
    assert!(ids(&mut engine(), "on").contains(&"autostart"));
}

/// Entries with one text each. An entry is its number.
fn simple(texts: &[(Field, &str)]) -> Engine {
    Engine::new(texts.iter().map(|(field, text)| vec![(*field, (*text).to_owned())]), &little())
}

fn order(engine: &mut Engine, query: &str) -> Vec<usize> {
    engine.search(query).hits.iter().map(|hit| hit.entry).collect()
}

#[test]
fn titles_come_before_keywords_places_descriptions_and_typos() {
    let mut engine = simple(&[
        (Field::Title, "Part of it"),
        (Field::Description, "Listens on a port of its own"),
        (Field::Keyword, "port"),
        (Field::Title, "Portal"),
        (Field::Title, "Relay port"),
    ]);
    assert_eq!(order(&mut engine, "port"), [4, 3, 2, 1, 0]);
    let solid: Vec<bool> = engine.search("port").hits.iter().map(|hit| hit.solid).collect();
    assert_eq!(solid, [true, true, true, true, false]);

    let mut engine =
        simple(&[(Field::Description, "Asks the DNS server"), (Field::Place, "DNS"), (Field::Keyword, "dns")]);
    assert_eq!(order(&mut engine, "dns"), [2, 1, 0]);
}

#[test]
fn the_shorter_text_comes_first_and_equals_keep_their_order() {
    let mut samples = engine();
    assert_eq!(ids(&mut samples, "dns")[..3], ["dns", "dns_proxy", "magicdns"]);
    // Both words in one title come before one here and one there.
    assert_eq!(ids(&mut samples, "dns proxy")[0], "dns_proxy");
    assert_eq!(ids(&mut samples, "socks address")[0], "socks_address");
    assert_eq!(order(&mut simple(&[(Field::Title, "Same title"); 6]), "same"), [0, 1, 2, 3, 4, 5]);
}

#[test]
fn typos_are_left_out_if_enough_is_certain() {
    let mut texts = vec![(Field::Title, "Port 1"); 5];
    texts.push((Field::Title, "Part"));
    assert_eq!(order(&mut simple(&texts), "port"), [0, 1, 2, 3, 4]);
    assert_eq!(order(&mut simple(&texts[4..]), "port"), [0, 1]);
    assert_eq!(order(&mut simple(&texts[5..]), "pary"), [0]);
}

#[test]
fn another_digit_is_no_typo() {
    let mut engine =
        simple(&[(Field::Title, "Force IPv4"), (Field::Title, "Route all IPv6"), (Field::Title, "Port 8080")]);
    assert_eq!(order(&mut engine, "ipv6"), [1]);
    assert_eq!(order(&mut engine, "ipv4"), [0]);
    // But these letters are.
    assert_eq!(order(&mut engine, "ivp6"), [1]);
    assert!(order(&mut engine, "8081").is_empty());
}

#[test]
fn nothing_and_nonsense_find_nothing() {
    let mut engine = engine();
    for query in ["", "   ", "…?!", "zzzzqqq", "ъъъъ", "qwfpgj", "xkcd1234"] {
        let found = engine.search(query);
        assert!(found.hits.is_empty() && !found.closest, "{query}: {found:?}");
    }
}

#[test]
fn the_closest_are_found_if_nothing_has_all_words() {
    let mut engine = engine();
    let found = engine.search("exit node banana");
    assert!(found.closest && SAMPLES[found.hits[0].entry].0 == "exit_node", "{found:?}");
    assert!(!engine.search("exit node").closest);
}

#[test]
fn a_hit_says_where_it_was_found() {
    let mut engine = engine();
    let keyword = engine.search("kill switch").hits.remove(0);
    assert_eq!((keyword.field, keyword.text.as_str()), (Field::Keyword, "kill switch"));
    assert_eq!(engine.search("tunnel").hits[0].field, Field::Title);
}

/// Other words were searched for in between, so nothing of them is mixed up
/// or stays forever.
#[test]
fn only_some_typed_words_are_remembered() {
    let mut engine = engine();
    let first = engine.search("tunnel");
    for n in 0..3 * REMEMBERED {
        engine.search(&format!("word{n}"));
        assert!(engine.matched.len() <= REMEMBERED);
    }
    assert_eq!(engine.search("tunnel").hits, first.hits);
}
