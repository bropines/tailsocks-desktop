//! Why something is wrong with an account or with Taildrop: a short text in
//! the user's language for the codes of `go/internal/protocol/reasons.go`, and
//! the layer's own words. Only the words have paths, ports and names, so they
//! are always shown too, as they are. For a code that is not known here there
//! are only the words.

use crate::i18n::I18n;

/// The line, and what else there is to say, for behind its "i". Without any
/// words there is no problem.
pub fn texts(i18n: &I18n, code: &str, words: &str) -> (String, String) {
    let id = format!("why-{code}");
    match !words.is_empty() && i18n.has(&id) {
        true => (i18n.t(&id), words.to_owned()),
        false => (words.to_owned(), String::new()),
    }
}

/// Both of them, for places that show all of it at once.
pub fn all(i18n: &I18n, code: &str, words: &str) -> String {
    let (line, more) = texts(i18n, code, words);
    if more.is_empty() { line } else { format!("{line}\n{more}") }
}

#[cfg(test)]
mod tests {
    use super::*;

    const GO: &str = include_str!("../../../go/internal/protocol/reasons.go");

    fn codes() -> Vec<&'static str> {
        let code = |line: &'static str| line.trim().strip_prefix("Reason")?.split_once("= \"")?.1.split('"').next();
        GO.lines().filter_map(code).collect()
    }

    #[test]
    fn every_code_has_a_text_in_every_language_and_no_text_is_without_one() {
        let codes = codes();
        let written = GO.lines().filter(|line| line.trim().starts_with("Reason")).count();
        assert!(codes.len() > 30 && codes.len() == written, "{codes:?}");
        let words = "open /home/me/a b/key.txt: port 1055, tskey-auth-kEXAMPLE";
        for (language, texts_of) in
            [("en", include_str!("../../../i18n/en/why.ftl")), ("ru", include_str!("../../../i18n/ru/why.ftl"))]
        {
            let i18n = I18n::new(Some(language));
            let has: Vec<_> = texts_of.lines().filter_map(|line| line.strip_prefix("why-")?.split_once(" =")).collect();
            assert_eq!(has.iter().map(|(code, _)| *code).collect::<Vec<_>>(), codes, "{language}: in the order of Go");
            for code in &codes {
                let (line, more) = texts(&i18n, code, words);
                assert!(!line.trim().is_empty() && line.chars().count() <= 90, "{language} {code}: {line}");
                // The words are whole, and only they have anything of them.
                assert_eq!(more, words, "{language} {code}");
                assert!(!line.contains(['/', '\\', '{', '$']) && !line.contains("tskey"), "{language} {code}: {line}");
                assert_eq!(all(&i18n, code, words), format!("{line}\n{words}"));
            }
        }
    }

    #[test]
    fn what_is_not_known_keeps_the_words_of_the_layer() {
        let i18n = I18n::new(Some("ru"));
        for code in ["", "a new one", "port.x", "Port", "с пробелом", "port\n"] {
            assert_eq!(texts(&i18n, code, "the reason"), ("the reason".into(), String::new()), "{code:?}");
            assert_eq!(all(&i18n, code, "the reason"), "the reason");
        }
        assert_eq!(texts(&i18n, "port", ""), Default::default(), "there is no problem");
    }
}
