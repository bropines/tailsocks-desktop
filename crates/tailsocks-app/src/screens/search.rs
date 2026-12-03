//! The search of the settings. It knows all settings and categories of the
//! table in English and in Russian, whatever the language of the app is. For
//! each of them, `find.ftl` has the words that people type to find it.
//!
//! The index is made when somebody begins to type, which takes a few
//! milliseconds. It is dropped when they leave the field. It is only searched
//! when the query changes, and not in each frame.

use super::settings::table::{self, Category, Setting};
use crate::design::look::Os;
use crate::i18n::I18n;
use engine::{Engine, Field};

mod engine;
mod text;

/// A query cannot be longer, so that no key takes long.
pub const LONGEST: usize = 100;

/// A category, or one of its settings.
pub type Place = (&'static Category, Option<&'static Setting>);

/// What "find-" and this are the message of, and what a click shows.
fn title((category, setting): Place) -> &'static str {
    setting.map_or(category.title, |setting| setting.title)
}

pub struct Found {
    pub category: &'static Category,
    /// `None` is the category itself.
    pub setting: Option<&'static Setting>,
    /// The word that it was found by, if that is no word of what is shown.
    pub word: Option<String>,
    /// No word was only found as a typo.
    solid: bool,
}

/// What can be shown of `all`, where the best one is first. If that one is not
/// there, the query was about it. Then a typo, or only a part of the query, is
/// no answer: the rest has nothing to do with it.
fn shown<T>(all: Vec<T>, closest: bool, is_there: impl Fn(&T) -> bool, solid: impl Fn(&T) -> bool) -> Vec<T> {
    let best_is_there = all.first().is_none_or(&is_there);
    let fits = |found: &T| is_there(found) && (best_is_there || (!closest && solid(found)));
    all.into_iter().filter(fits).collect()
}

impl Answer {
    /// What is available now, see [`shown`].
    pub fn available(&self, is_there: impl Fn(&Found) -> bool) -> Vec<&Found> {
        shown(self.found.iter().collect(), self.closest, |found| is_there(found), |found| found.solid)
    }
}

impl Found {
    pub fn title(&self) -> &'static str {
        title(self.place())
    }

    pub fn place(&self) -> Place {
        (self.category, self.setting)
    }
}

pub struct Answer {
    pub found: Vec<Found>,
    /// Nothing has all words of the query.
    pub closest: bool,
    /// The query in the other keyboard layout, if that was searched for.
    pub read_as: Option<String>,
}

/// Everything that some system has, in the order of the list.
fn everything() -> impl Iterator<Item = Place> {
    let settings = |category: &'static Category| category.settings.iter().map(move |s| (category, Some(s)));
    table::all().flat_map(move |category| std::iter::once((category, None)).chain(settings(category)))
}

fn is_here((_, setting): Place, os: Os) -> bool {
    setting.is_none_or(|setting| (setting.here)(os))
}

/// The parts of a list with commas.
fn parts(list: &str) -> impl Iterator<Item = String> {
    list.split(',').map(|part| part.trim().to_owned()).filter(|part| !part.is_empty())
}

struct Index {
    /// It also knows what is not on this system, and so what a query is about.
    engine: Engine,
    /// For each entry of the engine.
    places: Vec<Place>,
    os: Os,
}

impl Index {
    /// The language of the app comes first, so among equal texts, one that can
    /// be seen is taken.
    fn new(i18n: &I18n, os: Os) -> Index {
        let other = I18n::new(Some(if i18n.is("ru") { "en" } else { "ru" }));
        let languages = [i18n, &other];
        let places: Vec<Place> = everything().collect();
        let entry = |place: &Place| {
            let ((category, setting), mut texts) = (*place, Vec::new());
            for i18n in languages {
                let name = title(*place);
                texts.push((Field::Title, i18n.t(name)));
                let keywords = format!("find-{name}");
                if i18n.has(&keywords) {
                    texts.extend(parts(&i18n.t(&keywords)).map(|keyword| (Field::Keyword, keyword)));
                }
                if let Some(setting) = setting {
                    texts.push((Field::Place, i18n.t(category.title)));
                    texts.push((Field::Description, i18n.t(setting.info)));
                }
            }
            texts
        };
        let little: Vec<String> = languages.iter().flat_map(|i18n| little_words(i18n)).collect();
        Index { engine: Engine::new(places.iter().map(entry), &little), places, os }
    }

    fn find(&mut self, i18n: &I18n, query: &str) -> Answer {
        let result = self.engine.search(query);
        let is_there = |hit: &engine::Hit| is_here(self.places[hit.entry], self.os);
        let hits = shown(result.hits, result.closest, is_there, |hit| hit.solid);
        let found = hits.into_iter().map(|hit| {
            let (category, setting) = self.places[hit.entry];
            let shown = i18n.t(title((category, setting)));
            // A whole sentence does not fit in the row of a result.
            let named = matches!(hit.field, Field::Title | Field::Keyword) && hit.text != shown;
            Found { category, setting, word: named.then_some(hit.text), solid: hit.solid }
        });
        Answer { found: found.collect(), closest: result.closest, read_as: result.read_as }
    }
}

fn little_words(i18n: &I18n) -> Vec<String> {
    parts(&i18n.t("find-little-words")).collect()
}

#[derive(Default)]
pub struct Search {
    index: Option<Index>,
    /// The query and whether the app is in Russian, and what was found.
    last: Option<(String, bool, Answer)>,
}

impl Search {
    /// Call it in each frame. `typing` says whether the field has the focus.
    pub fn update(&mut self, i18n: &I18n, query: &str, typing: bool) {
        let russian = i18n.is("ru");
        if query.trim().is_empty() {
            self.last = None;
        } else if self.last.as_ref().is_none_or(|(last, language, _)| last != query || *language != russian) {
            let index = self.index.get_or_insert_with(|| Index::new(i18n, Os::THIS));
            self.last = Some((query.to_owned(), russian, index.find(i18n, query)));
        }
        if !typing {
            self.index = None;
        } else if self.index.is_none() {
            self.index = Some(Index::new(i18n, Os::THIS));
        }
    }

    /// `None` if nothing is searched for.
    pub fn answer(&self) -> Option<&Answer> {
        self.last.as_ref().map(|(_, _, answer)| answer)
    }
}

#[cfg(test)]
mod tests;
