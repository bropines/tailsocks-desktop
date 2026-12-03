//! Text as the search compares it: in folded words. And how else a typed word
//! can be read: as the same keys in the other keyboard layout, as the same
//! sounds in the other alphabet, as another form, or with a typo.
//!
//! The rules and the cases of the tests are those of the Android app:
//! search/SearchText.kt at c2224f4b. It also drops the accents of Latin
//! letters, which neither English nor Russian needs.

/// Lower case, and "ё" as "е".
fn fold(c: char) -> char {
    match c.to_lowercase().next().unwrap_or(c) {
        'ё' => 'е',
        lower => lower,
    }
}

/// Runs of letters and digits, folded. With `compounds`, two words with a
/// hyphen between them are also one, so "wifi" finds "Wi-Fi".
pub fn words(text: &str, compounds: bool) -> Vec<String> {
    let (mut out, mut word) = (Vec::new(), String::new());
    let mut before: Option<String> = None;
    // Only a hyphen is between the word before and what comes next.
    let mut joined = false;
    for c in text.chars().chain([' ']) {
        if c.is_alphanumeric() {
            word.push(fold(c));
            continue;
        }
        if word.is_empty() {
            joined = false;
            continue;
        }
        let current = std::mem::take(&mut word);
        let both = before.take().filter(|_| compounds && joined).map(|before| before + &current);
        before = Some(current.clone());
        out.push(current);
        out.extend(both);
        joined = c == '-';
    }
    out
}

/// The keys of both layouts, first without Shift and then with it.
const LATIN_KEYS: &str = "qwertyuiop[]asdfghjkl;'zxcvbnm,.`{}:\"<>~";
const CYRILLIC_KEYS: &str = "йцукенгшщзхъфывапролджэячсмитьбюёхъжэбюё";

fn same_keys(text: &str, from: &str, to: &str) -> String {
    let key = |c: char| {
        let lower = c.to_lowercase().next()?;
        to.chars().nth(from.chars().position(|key| key == lower)?)
    };
    text.chars().map(|c| key(c).unwrap_or(c)).collect()
}

/// As the same keys give it in the Russian layout: "ghjrcb" is "прокси".
/// `None` without a Latin letter.
pub fn in_cyrillic_layout(text: &str) -> Option<String> {
    text.contains(|c: char| c.is_ascii_alphabetic()).then(|| same_keys(text, LATIN_KEYS, CYRILLIC_KEYS))
}

/// As the same keys give it in the Latin layout: "мзт" is "vpn". `None`
/// without a Russian letter.
pub fn in_latin_layout(text: &str) -> Option<String> {
    let russian = |c: char| matches!(c, 'а'..='я' | 'А'..='Я' | 'ё' | 'Ё');
    text.contains(russian).then(|| same_keys(text, CYRILLIC_KEYS, LATIN_KEYS))
}

/// How a Cyrillic letter sounds.
fn sound(c: char) -> Option<&'static str> {
    Some(match c {
        'а' => "a",
        'б' => "b",
        'в' => "v",
        'г' | 'ґ' => "g",
        'д' => "d",
        'е' | 'э' | 'є' => "e",
        'ж' => "j",
        'з' => "z",
        'и' | 'й' | 'ы' | 'і' | 'ї' => "i",
        'к' => "k",
        'л' => "l",
        'м' => "m",
        'н' => "n",
        'о' => "o",
        'п' => "p",
        'р' => "r",
        'с' => "s",
        'т' => "t",
        'у' => "u",
        'ф' => "f",
        'х' => "h",
        'ц' => "ts",
        'ч' => "ch",
        'ш' => "sh",
        'щ' => "sch",
        'ъ' | 'ь' => "",
        'ю' => "iu",
        'я' => "ia",
        _ => return None,
    })
}

/// How a folded word sounds, in Latin letters, so that a word and its
/// transliteration are the same: "прокси", "proksi" and "proxy" are all
/// "proksi". It is only compared. Different spellings of a sound are one here:
/// y and i, x and ks, zh and j, kh and h, w and v. Double letters are single.
pub fn skeleton(word: &str) -> String {
    let mut latin = Vec::with_capacity(word.len());
    for c in word.chars() {
        match sound(c) {
            Some(sound) => latin.extend(sound.chars()),
            None => latin.push(c),
        }
    }
    let mut out = String::with_capacity(latin.len());
    let mut rest = &latin[..];
    while let Some(first) = rest.first() {
        let mut one = [0; 4];
        let (sound, taken) = match rest {
            ['s', 'h', 'c', 'h', ..] => ("sch", 4),
            ['z', 'h', ..] => ("j", 2),
            ['k', 'h', ..] => ("h", 2),
            ['p', 'h', ..] => ("f", 2),
            ['c', 'k', ..] => ("k", 2),
            ['c', 'h', ..] => ("ch", 2),
            ['c', 'e' | 'i' | 'y', ..] => ("s", 1),
            ['c' | 'q', ..] => ("k", 1),
            ['x', ..] => ("ks", 1),
            ['w', ..] => ("v", 1),
            ['y', ..] => ("i", 1),
            _ => (&*first.encode_utf8(&mut one), 1),
        };
        for c in sound.chars() {
            if !out.ends_with(c) {
                out.push(c);
            }
        }
        rest = &rest[taken..];
    }
    out
}

/// The longest come first, because the first one that fits is cut off.
const RUSSIAN_ENDINGS: &[&str] = &[
    "иями", "ями", "ами", "ией", "иям", "ием", "иях", "ого", "его", "ому", "ему", "ов", "ев", "ей", "ой", "ий", "ый",
    "ая", "яя", "ое", "ее", "ые", "ие", "ом", "ем", "ам", "ям", "ах", "ях", "ую", "юю", "ть", "а", "я", "ы", "и", "е",
    "о", "у", "ю", "ь",
];

/// Without its ending, as far as a few rules can tell: "блокировку" and
/// "блокировки" both begin with "блокировк", and "proxies" is "proxy". The word
/// itself, if too little of it would be left. Only beginnings are compared
/// with it, so one letter too few does no harm.
pub fn stem(word: &str) -> String {
    let count = word.chars().count();
    let without = |ending: &str| word.strip_suffix(ending).map(str::to_owned);
    let cut = match word.chars().next_back() {
        Some('а'..='я') => {
            let mut cut = RUSSIAN_ENDINGS.iter().filter_map(|ending| without(ending));
            cut.find(|rest| rest.chars().count() >= 3)
        }
        Some('a'..='z') => {
            if count >= 5 && word.ends_with("ies") {
                without("ies").map(|rest| rest + "y")
            } else if count >= 6 && word.ends_with("ing") {
                without("ing")
            } else if count >= 5 && word.ends_with("ed") {
                without("ed")
            } else if count >= 5 && word.ends_with("es") {
                without("es")
            } else if count >= 4 && !word.ends_with("ss") {
                without("s")
            } else {
                None
            }
        }
        _ => None,
    };
    cut.unwrap_or_else(|| word.to_owned())
}

/// How many typos turn `typed` into `word`, and into the beginning of it, for
/// a word that is still being typed. A typo is a wrong, missing or extra
/// letter, or two that are swapped. `None` is more than `most`, and then it
/// stops early. (This is the optimal string alignment distance.)
pub fn slips(typed: &[char], word: &[char], most: usize) -> (Option<usize>, Option<usize>) {
    if word.len() + most < typed.len() {
        return (None, None);
    }
    // A longer beginning cannot be nearer than a shorter one.
    let width = word.len().min(typed.len() + most);
    let mut before = vec![0; width + 1];
    let mut row: Vec<usize> = (0..=width).collect();
    let mut next = vec![0; width + 1];
    for i in 1..=typed.len() {
        next[0] = i;
        for j in 1..=width {
            let wrong = usize::from(typed[i - 1] != word[j - 1]);
            let mut count = (row[j] + 1).min(next[j - 1] + 1).min(row[j - 1] + wrong);
            if i > 1 && j > 1 && typed[i - 1] == word[j - 2] && typed[i - 2] == word[j - 1] {
                count = count.min(before[j - 2] + 1);
            }
            next[j] = count;
        }
        if next.iter().all(|count| *count > most) {
            return (None, None);
        }
        std::mem::swap(&mut before, &mut row);
        std::mem::swap(&mut row, &mut next);
    }
    let near = |count: usize| (count <= most).then_some(count);
    let whole = if width == word.len() { near(row[width]) } else { None };
    (whole, row[1..].iter().copied().filter_map(near).min())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn a_text_is_cut_into_folded_words() {
        let found = words("Use MagicDNS — Тёмная тема, v1.2", false);
        assert_eq!(found, ["use", "magicdns", "темная", "тема", "v1", "2"]);
        // "й" is a letter of its own.
        assert_eq!(words("Выходной", false), ["выходной"]);
        assert!(words(" …?! ", true).is_empty());
    }

    #[test]
    fn words_with_a_hyphen_are_also_one_word() {
        assert_eq!(words("Wi-Fi", true), ["wi", "fi", "wifi"]);
        assert_eq!(words("always-on VPN", true), ["always", "on", "alwayson", "vpn"]);
        // Only one hyphen joins, and what is typed stays as it is.
        assert_eq!(words("Wi-Fi", false), ["wi", "fi"]);
        assert_eq!(words("exit node", true), ["exit", "node"]);
        assert_eq!(words("exit - node", true), ["exit", "node"]);
        assert_eq!(words("exit--node", true), ["exit", "node"]);
    }

    #[test]
    fn latin_keys_are_read_in_the_russian_layout() {
        for (typed, meant) in [
            ("ghjrcb", "прокси"),
            ("j,[jl", "обход"),
            ("ntvf", "тема"),
            ("zpsr", "язык"),
            (",kjrbhjdrb", "блокировки"),
            ("GHJRCB", "прокси"),
            ("ds[jlyjq eptk", "выходной узел"),
            ("\"rcgjhn", "экспорт"),
        ] {
            assert_eq!(in_cyrillic_layout(typed).as_deref(), Some(meant), "{typed}");
        }
        assert_eq!(in_cyrillic_layout("прокси"), None);
        assert_eq!(in_cyrillic_layout("443"), None);
        assert_eq!(LATIN_KEYS.chars().count(), CYRILLIC_KEYS.chars().count());
    }

    #[test]
    fn cyrillic_keys_are_read_in_the_latin_layout() {
        for (typed, meant) in [
            ("мзт", "vpn"),
            ("вты", "dns"),
            ("зкщчн", "proxy"),
            ("учше тщву", "exit node"),
            ("ифслгз", "backup"),
            ("МЗТ", "vpn"),
        ] {
            assert_eq!(in_latin_layout(typed).as_deref(), Some(meant), "{typed}");
        }
        assert_eq!(in_latin_layout("vpn"), None);
    }

    #[test]
    fn a_word_and_its_transliteration_sound_the_same() {
        for (word, other) in [
            ("прокси", "proksi"),
            ("прокси", "proxy"),
            ("настройки", "nastroiki"),
            ("настройки", "nastroyki"),
            ("днс", "dns"),
            ("впн", "vpn"),
            ("порт", "port"),
            ("обход", "obhod"),
            ("обход", "obkhod"),
            ("автозапуск", "avtozapusk"),
            ("язык", "yazyk"),
            ("ключ", "klyuch"),
            ("журнал", "zhurnal"),
            ("режим", "rezhim"),
            ("режим", "rejim"),
            ("выходной", "vyhodnoi"),
            ("выходной", "vykhodnoy"),
            ("туннель", "tunnel"),
            ("сокс", "socks"),
            ("блокировка", "blokirovka"),
            ("тема", "tema"),
            ("логи", "logi"),
            ("бэкап", "bekap"),
            ("токен", "token"),
        ] {
            assert_eq!(skeleton(word), skeleton(other), "{word}, {other}");
        }
    }

    #[test]
    fn a_form_of_a_word_begins_with_its_stem() {
        for (typed, word) in [
            ("блокировку", "блокировки"),
            ("настройках", "настройки"),
            ("прокси", "прокси"),
            ("маршрутов", "маршруты"),
            ("разрешениями", "разрешения"),
            ("темы", "тема"),
            ("сети", "сеть"),
            ("ports", "port"),
            ("routes", "route"),
            ("logs", "logs"),
            ("excluded", "exclude"),
            ("routing", "route"),
        ] {
            assert!(word.starts_with(&stem(typed)), "{typed}: {} of {word}", stem(typed));
        }
        // The last three are too short, or there is nothing to cut off.
        for (word, stemmed) in [("proxies", "proxy"), ("dns", "dns"), ("узел", "узел"), ("address", "address")]
        {
            assert_eq!(stem(word), stemmed);
        }
        assert_eq!(stem(""), "");
    }

    #[test]
    fn typos_are_counted_up_to_the_limit() {
        let slips = |typed: &str, word: &str, most| {
            let letters = |text: &str| text.chars().collect::<Vec<_>>();
            slips(&letters(typed), &letters(word), most)
        };
        for (typed, word, count) in [
            ("proxy", "proxy", 0),
            ("prxy", "proxy", 1),   // a missing letter
            ("proxyy", "proxy", 1), // an extra one
            ("proxi", "proxy", 1),  // a wrong one
            ("porxy", "proxy", 1),  // two are swapped
            ("porxi", "proxy", 2),
            ("блкировки", "блокировки", 1),
        ] {
            assert_eq!(slips(typed, word, 2).0, Some(count), "{typed}");
        }
        assert_eq!(slips("tunnel", "proxy", 2).0, None);
        assert_eq!(slips("porxi", "proxy", 1).0, None);
        // Still being typed.
        assert_eq!(slips("cesnor", "censorship", 2), (None, Some(1)));
        assert_eq!(slips("cens", "censorship", 2).1, Some(0));
    }
}
