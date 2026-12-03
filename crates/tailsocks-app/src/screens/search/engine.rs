//! Searches entries that have several texts each, in all languages.
//!
//! Each typed word has to be in an entry, in any order and in any of its
//! texts. The little words of a question only count if they are found. If
//! nothing is found, the same keys in the other keyboard layout are tried.
//!
//! A title comes before a keyword, then the place and the description, and all
//! of them before a typo. Among equals, the text that has the fewest other
//! words comes first, and then the first entry.
//!
//! The rules, the numbers and the cases of the tests are those of the Android
//! app: search/SearchEngine.kt at c2224f4b. That one also marks what was found
//! and prefers what was opened before. Nothing is remembered here.

use std::collections::{HashMap, HashSet};

use super::text;

/// What a text of an entry is.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Field {
    Title,
    Keyword,
    /// The category.
    Place,
    Description,
}

impl Field {
    /// What a word in it is worth, and what a word with a typo is.
    fn worth(self) -> (u32, u32) {
        match self {
            Field::Title => (1000, 260),
            Field::Keyword => (700, 230),
            Field::Place => (500, 200),
            Field::Description => (400, 170),
        }
    }

    fn score(self, grade: u32) -> u32 {
        let (sure, slip) = self.worth();
        if grade >= SOLID { sure * grade / 1000 } else { slip * grade / SLIP }
    }
}

/// The texts of an entry.
pub type Entry = Vec<(Field, String)>;

#[derive(Debug, PartialEq)]
pub struct Hit {
    /// The number of the entry.
    pub entry: usize,
    score: u32,
    /// The text that fits best.
    pub field: Field,
    pub text: String,
    /// No word was only found as a typo.
    pub solid: bool,
}

#[derive(Debug, Default)]
pub struct Found {
    /// The best one comes first.
    pub hits: Vec<Hit>,
    /// Nothing has all words, so these have the most of them.
    pub closest: bool,
    /// The query in the other keyboard layout, if that was searched for.
    pub read_as: Option<String>,
}

// How well a typed word fits a word of a text. Less than SOLID is a typo.
const EXACT: u32 = 1000;
/// Another form of the word is as good as the word itself.
const STEM_EXACT: u32 = 999;
/// The word begins with it. Up to 79 more for how much of the word it is.
const PREFIX: u32 = 900;
/// The word sounds like it in the other alphabet.
const SOUND_EXACT: u32 = 850;
const STEM_PREFIX: u32 = 800;
const SOUND_PREFIX: u32 = 750;
/// The word contains it: "MagicDNS" for "dns", but also "import" for "port".
const INSIDE: u32 = 450;
const SOLID: u32 = 100;
/// One typo, the next one, and one in a word that is still being typed or in
/// the other alphabet.
const SLIP: u32 = 60;
const SLIP_MORE: u32 = 15;
const SLIP_BEGINNING: u32 = 40;
const SLIP_SOUND: u32 = 35;

/// For a text that has all words.
const TOGETHER: u32 = 60;
/// For words that are the whole text, and less if they are a part of it.
const SPECIFIC: u32 = 40;
/// For each of the little words that was found too.
const ASIDE: u32 = 10;
/// With so many certain hits, those with typos are left out.
const ENOUGH: usize = 5;
const MOST_HITS: usize = 40;
/// So many typed words are remembered with what they were found in. Most keys
/// only change the last word.
const REMEMBERED: usize = 64;

/// A word with everything that it is compared by.
struct Word {
    word: String,
    stem: String,
    skeleton: String,
}

impl Word {
    fn new(word: String) -> Word {
        Word { stem: text::stem(&word), skeleton: text::skeleton(&word), word }
    }
}

struct Term {
    word: Word,
    letters: Vec<char>,
    sound: Vec<char>,
    /// It is a little word.
    optional: bool,
}

struct Text {
    field: Field,
    text: String,
    /// How many there are in its words.
    letters: usize,
}

pub struct Engine {
    texts: Vec<Text>,
    /// The texts of each entry.
    entries: Vec<std::ops::Range<usize>>,
    /// Each different word, and the texts that have it.
    words: Vec<(Word, Vec<usize>)>,
    little: HashSet<String>,
    /// For a typed word, the numbers of the words that fit, and how well.
    matched: HashMap<String, Vec<(usize, u32)>>,
}

impl Engine {
    pub fn new(entries: impl IntoIterator<Item = Entry>, little: &[String]) -> Engine {
        let (mut texts, mut ranges) = (Vec::new(), Vec::new());
        let mut words: Vec<(Word, Vec<usize>)> = Vec::new();
        let mut known: HashMap<String, usize> = HashMap::new();
        for entry in entries {
            let first = texts.len();
            for (n, (field, text)) in entry.iter().enumerate() {
                // A title can be the same in both languages.
                if entry[..n].contains(&(*field, text.clone())) {
                    continue;
                }
                let letters: usize = text::words(text, false).iter().map(|word| word.chars().count()).sum();
                if letters == 0 {
                    continue;
                }
                for word in text::words(text, true) {
                    let place = *known.entry(word.clone()).or_insert_with(|| {
                        words.push((Word::new(word), Vec::new()));
                        words.len() - 1
                    });
                    let places = &mut words[place].1;
                    if places.last() != Some(&texts.len()) {
                        places.push(texts.len());
                    }
                }
                texts.push(Text { field: *field, text: text.clone(), letters });
            }
            ranges.push(first..texts.len());
        }
        let little = little.iter().flat_map(|word| text::words(word, false)).collect();
        Engine { texts, entries: ranges, words, little, matched: HashMap::new() }
    }

    pub fn search(&mut self, query: &str) -> Found {
        let sure = |found: &Found| !found.closest && found.hits.iter().any(|hit| hit.solid);
        let typed = self.run(query);
        if sure(&typed) {
            return typed;
        }
        let layouts = [text::in_cyrillic_layout(query), text::in_latin_layout(query)];
        let mut other: Vec<Found> = Vec::new();
        for query in layouts.into_iter().flatten() {
            let found = Found { read_as: Some(query.trim().to_owned()), ..self.run(&query) };
            if sure(&found) {
                return found;
            }
            if !found.hits.is_empty() {
                other.push(found);
            }
        }
        if !typed.hits.is_empty() && !typed.closest {
            return typed;
        }
        if let Some(full) = other.iter().position(|found| !found.closest) {
            return other.swap_remove(full);
        }
        if !typed.hits.is_empty() || other.is_empty() { typed } else { other.swap_remove(0) }
    }

    fn terms(&self, query: &str) -> Vec<Term> {
        let mut words: Vec<String> = Vec::new();
        for word in text::words(query, false) {
            if !words.contains(&word) {
                words.push(word);
            }
        }
        // Without other words, the little ones are searched for.
        let all_little = words.iter().all(|word| self.little.contains(word));
        let term = |word: String| {
            let optional = !all_little && self.little.contains(&word);
            let word = Word::new(word);
            let (letters, sound) = (word.word.chars().collect(), word.skeleton.chars().collect());
            Term { word, letters, sound, optional }
        };
        words.into_iter().map(term).collect()
    }

    /// As it was typed.
    fn run(&mut self, query: &str) -> Found {
        let terms = self.terms(query);
        if terms.is_empty() {
            return Found::default();
        }
        // How well each term fits each text: a row for each text.
        let count = terms.len();
        let mut grades = vec![0_u32; self.texts.len() * count];
        for (t, term) in terms.iter().enumerate() {
            let typed = &term.word.word;
            if !self.matched.contains_key(typed) {
                if self.matched.len() >= REMEMBERED {
                    self.matched.clear();
                }
                let all = self.words.iter().enumerate().map(|(n, (word, _))| (n, grade(term, word)));
                let found = all.filter(|(_, grade)| *grade > 0).collect();
                self.matched.insert(typed.clone(), found);
            }
            for (word, grade) in &self.matched[typed] {
                for text in &self.words[*word].1 {
                    // Too many words of a description begin with one or two letters.
                    if term.letters.len() <= 2 && self.texts[*text].field == Field::Description {
                        continue;
                    }
                    let cell = &mut grades[text * count + t];
                    *cell = (*grade).max(*cell);
                }
            }
        }

        let all = (0..self.entries.len()).filter_map(|entry| self.hit(entry, &terms, &grades));
        let (full, part): (Vec<_>, Vec<_>) = all.partition(|(_, full)| *full);
        let closest = full.is_empty() && !part.is_empty();
        let hits = if closest { part } else { full };
        let mut hits: Vec<Hit> = hits.into_iter().map(|(hit, _)| hit).collect();
        // This keeps the order of equals.
        hits.sort_by_key(|hit| std::cmp::Reverse(hit.score));
        if hits.iter().filter(|hit| hit.solid).count() >= ENOUGH {
            hits.retain(|hit| hit.solid);
        }
        hits.truncate(MOST_HITS);
        Found { hits, closest, read_as: None }
    }

    /// Whether it has all terms that have to be found, or `None` if it has
    /// none of them.
    fn hit(&self, entry: usize, terms: &[Term], grades: &[u32]) -> Option<(Hit, bool)> {
        let count = terms.len();
        let grade = |text: usize, t: usize| grades[text * count + t];
        let required: Vec<usize> = (0..count).filter(|t| !terms[*t].optional).collect();
        // For each term its best score, with its grade and its text.
        let mut best: Vec<(u32, u32, usize)> = vec![(0, 0, 0); count];
        // The text that has all terms and fits best, with the sum of the scores.
        let mut whole: Option<(usize, u32)> = None;
        for text in self.entries[entry].clone() {
            let score = |t: usize| self.texts[text].field.score(grade(text, t));
            for (t, best) in best.iter_mut().enumerate() {
                if score(t) > best.0 {
                    *best = (score(t), grade(text, t), text);
                }
            }
            if required.iter().all(|t| grade(text, *t) > 0) {
                let sum: u32 = required.iter().map(|t| score(*t)).sum();
                if whole.is_none_or(|(_, most)| sum > most) {
                    whole = Some((text, sum));
                }
            }
        }
        let found = required.iter().filter(|t| best[**t].0 > 0).count();
        if found == 0 {
            return None;
        }
        let mean = |sum: u32| sum / required.len() as u32;
        let apart = mean(required.iter().map(|t| best[*t].0).sum());
        // "exit node" in one title is better than one word here and one there.
        let together = whole.filter(|_| required.len() > 1).map_or(0, |(_, sum)| mean(sum) + TOGETHER);
        // The first one of the best: max_by_key returns the last one.
        let strongest = || required.iter().rev().max_by_key(|t| best[**t].0).map_or(0, |t| best[*t].2);
        let lead = whole.filter(|_| together >= apart).map_or_else(strongest, |(text, _)| text);
        // "DNS" comes before "DNS proxy address". The little words count here:
        // "kill switch" is all of the keyword "kill switch".
        let in_lead = (0..count).filter(|t| grade(lead, *t) > 0);
        let covered: usize = in_lead.map(|t| terms[t].letters.len()).sum();
        let letters = self.texts[lead].letters;
        let specific = SPECIFIC * covered.min(letters) as u32 / letters as u32;
        let asides = (0..count).filter(|t| terms[*t].optional && best[*t].1 >= SOLID).count();
        let solid = required.iter().all(|t| best[*t].0 == 0 || best[*t].1 >= SOLID);
        let mut score = apart.max(together) + specific + asides as u32 * ASIDE;
        let full = found == required.len();
        if !full {
            score = score * found as u32 / required.len() as u32;
        }
        let Text { field, text, .. } = &self.texts[lead];
        Some((Hit { entry, score, field: *field, text: text.clone(), solid }, full))
    }
}

/// How well a typed word fits a word of a text. 0 is not at all.
fn grade(term: &Term, other: &Word) -> u32 {
    let (typed, word) = (term.word.word.as_str(), other.word.as_str());
    let count = term.letters.len();
    if word == typed {
        return EXACT;
    }
    if count >= 3 && other.stem == term.word.stem {
        return STEM_EXACT;
    }
    if word.starts_with(typed) {
        return PREFIX + 79 * count as u32 / word.chars().count() as u32;
    }
    if count < 3 {
        return 0;
    }
    // Only signs have no sound, and two letters of it say little.
    let sound = (term.sound.len() >= 3).then_some(term.word.skeleton.as_str());
    if sound.is_some_and(|sound| other.skeleton == sound) {
        return SOUND_EXACT;
    }
    if term.word.stem != typed && word.starts_with(&term.word.stem) {
        return STEM_PREFIX;
    }
    if sound.is_some_and(|sound| other.skeleton.starts_with(sound)) {
        return SOUND_PREFIX;
    }
    if word.contains(typed) {
        return INSIDE;
    }
    // Another digit is no typo: IPv4 is not IPv6.
    let digits = |word: &str| word.chars().filter(|c| c.is_numeric()).collect::<String>();
    if count < 4 || digits(typed) != digits(word) {
        return 0;
    }
    let most = |letters: usize| if letters >= 8 { 2 } else { 1 };
    let cost = |first: u32, slips: usize| first - SLIP_MORE * (slips.max(1) as u32 - 1);
    let letters: Vec<char> = word.chars().collect();
    let (whole, beginning) = text::slips(&term.letters, &letters, most(count));
    // A short word with another first letter is another word.
    if let Some(slips) = whole.filter(|_| count >= 6 || term.letters[0] == letters[0]) {
        return cost(SLIP, slips);
    }
    if let Some(slips) = beginning.filter(|_| count >= 5 && letters.len() > count) {
        return cost(SLIP_BEGINNING, slips);
    }
    // A typo in the other alphabet: "blokirowki".
    let heard: Vec<char> = other.skeleton.chars().collect();
    let differs = term.word.skeleton != typed || other.skeleton != word;
    if term.sound.len() >= 4 && heard.first() == term.sound.first() && differs {
        let slips = text::slips(&term.sound, &heard, most(term.sound.len())).0;
        return slips.map_or(0, |slips| cost(SLIP_SOUND, slips));
    }
    0
}

#[cfg(test)]
mod tests;
