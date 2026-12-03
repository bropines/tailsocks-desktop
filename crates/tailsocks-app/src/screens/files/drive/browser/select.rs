//! The entries of one folder that the user has chosen. Nothing begins with the
//! choice. It stays for all pages of that folder and ends with it.

use std::collections::BTreeMap;

use eframe::egui::Modifiers;

use super::super::{Place, inside};

/// How a click changes the choice.
#[derive(Clone, Copy, Debug, PartialEq)]
pub(in super::super) enum How {
    /// Only this one.
    Only,
    /// This one too, or no longer (Ctrl or Cmd).
    Toggle,
    /// All from the last one that was clicked (Shift), with those that were
    /// chosen before only with Ctrl or Cmd too.
    Range { add: bool },
}

impl How {
    pub(in super::super) fn of(modifiers: Modifiers) -> How {
        match (modifiers.shift, modifiers.command) {
            (true, add) => How::Range { add },
            (false, true) => How::Toggle,
            (false, false) => How::Only,
        }
    }
}

#[derive(Default)]
pub(in super::super) struct Selection {
    /// The folder that it is about, without its page.
    of: Place,
    /// By their names, and whether each is a folder.
    names: BTreeMap<String, bool>,
    /// Where a range begins.
    anchor: Option<String>,
}

impl Selection {
    /// Another folder begins without a choice.
    pub(in super::super) fn at(&mut self, place: &Place) {
        let of = Place { after: None, ..place.clone() };
        if self.of != of {
            *self = Selection { of, ..Selection::default() };
        }
    }

    pub(in super::super) fn has(&self, name: &str) -> bool {
        self.names.contains_key(name)
    }

    pub(in super::super) fn len(&self) -> usize {
        self.names.len()
    }

    pub(in super::super) fn is_empty(&self) -> bool {
        self.names.is_empty()
    }

    pub(in super::super) fn clear(&mut self) {
        (self.names, self.anchor) = (BTreeMap::new(), None);
    }

    /// `order` is the page as it is shown: names and whether each is a folder.
    pub(in super::super) fn click(&mut self, order: &[(&str, bool)], at: usize, how: How) {
        let Some(&(name, folder)) = order.get(at) else { return };
        let from = self.anchor.as_deref().and_then(|anchor| order.iter().position(|(n, _)| *n == anchor));
        match (how, from) {
            (How::Only, _) | (How::Range { .. }, None) => {
                self.names = BTreeMap::from([(name.to_owned(), folder)]);
                self.anchor = Some(name.to_owned());
            }
            (How::Toggle, _) => {
                if self.names.remove(name).is_none() {
                    self.names.insert(name.to_owned(), folder);
                }
                self.anchor = Some(name.to_owned());
            }
            (How::Range { add }, Some(from)) => {
                if !add {
                    self.names.clear();
                }
                let (low, high) = (from.min(at), from.max(at));
                self.names.extend(order[low..=high].iter().map(|(n, f)| ((*n).to_owned(), *f)));
            }
        }
    }

    pub(in super::super) fn all(&mut self, order: &[(&str, bool)]) {
        self.names.extend(order.iter().map(|(n, f)| ((*n).to_owned(), *f)));
    }

    /// The full paths, the folders or the files.
    pub(in super::super) fn paths(&self, folders: bool) -> Vec<Vec<String>> {
        let names = self.names.iter().filter(|(_, is)| **is == folders);
        names.map(|(name, _)| inside(&self.of.path, name)).collect()
    }

    /// All full paths, the folders first.
    pub(in super::super) fn every(&self) -> Vec<Vec<String>> {
        let mut all = self.paths(true);
        all.extend(self.paths(false));
        all
    }

    /// The only one, with whether it is a folder.
    pub(in super::super) fn single(&self) -> Option<(&str, bool)> {
        let mut all = self.names.iter();
        let first = all.next();
        first.filter(|_| all.next().is_none()).map(|(name, folder)| (name.as_str(), *folder))
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    const PAGE: [(&str, bool); 5] = [("d1", true), ("d2", true), ("a", false), ("b", false), ("c", false)];

    fn chosen(selection: &Selection) -> Vec<&str> {
        selection.names.keys().map(String::as_str).collect()
    }

    fn at(path: &[&str]) -> Place {
        Place { path: path.iter().map(|n| (*n).to_owned()).collect(), ..Place::default() }
    }

    #[test]
    fn clicks_with_ctrl_and_shift_choose_as_in_a_file_manager() {
        let mut s = Selection::default();
        s.at(&at(&["nas", "docs"]));
        s.click(&PAGE, 2, How::Only);
        assert_eq!(chosen(&s), ["a"]);
        s.click(&PAGE, 4, How::Range { add: false });
        assert_eq!(chosen(&s), ["a", "b", "c"]);
        s.click(&PAGE, 0, How::Range { add: false });
        assert_eq!(chosen(&s), ["a", "d1", "d2"], "from the same beginning, the rest is gone");
        s.click(&PAGE, 4, How::Toggle);
        assert_eq!(chosen(&s), ["a", "c", "d1", "d2"]);
        s.click(&PAGE, 0, How::Toggle);
        assert_eq!(chosen(&s), ["a", "c", "d2"]);
        s.click(&PAGE, 3, How::Range { add: true });
        assert_eq!(chosen(&s), ["a", "b", "c", "d1", "d2"], "from d1, which was clicked last");
        s.click(&PAGE, 3, How::Only);
        assert_eq!((chosen(&s), s.single()), (vec!["b"], Some(("b", false))));
        s.click(&PAGE, 9, How::Only);
        assert_eq!(chosen(&s), ["b"], "nothing is there");

        // A range from a name that is on another page begins here.
        s.anchor = Some("gone".into());
        s.click(&PAGE, 1, How::Range { add: false });
        assert_eq!(chosen(&s), ["d2"]);
        s.all(&PAGE);
        assert_eq!(s.len(), 5);
        assert_eq!(s.single(), None);
        assert_eq!(s.paths(true), [vec!["nas", "docs", "d1"], vec!["nas", "docs", "d2"]]);
        assert_eq!(s.every().len(), 5);
        assert_eq!(s.every()[0], ["nas", "docs", "d1"], "folders first");

        assert_eq!(How::of(Modifiers::NONE), How::Only);
        assert_eq!(How::of(Modifiers::COMMAND), How::Toggle);
        assert_eq!(How::of(Modifiers::SHIFT), How::Range { add: false });
        assert_eq!(How::of(Modifiers::SHIFT | Modifiers::COMMAND), How::Range { add: true });
    }

    #[test]
    fn another_folder_begins_without_a_choice_but_another_page_keeps_it() {
        let mut s = Selection::default();
        s.at(&at(&["nas", "docs"]));
        s.click(&PAGE, 2, How::Only);
        s.at(&Place { after: Some(Default::default()), ..at(&["nas", "docs"]) });
        assert_eq!(chosen(&s), ["a"]);
        s.at(&at(&["nas", "docs", "d1"]));
        assert!(s.is_empty());
        s.click(&PAGE, 2, How::Only);
        s.clear();
        assert!(s.is_empty() && s.anchor.is_none());
    }
}
