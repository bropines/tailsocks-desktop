//! The order of the entries of one page. Folders always come first.

use std::cmp::Ordering;

use tailsocks_backend::protocol::DriveEntry;

#[derive(Clone, Copy, Debug, Default, PartialEq)]
pub(in super::super) enum Key {
    #[default]
    Name,
    Size,
    Date,
}

#[derive(Clone, Copy, Debug, Default, PartialEq)]
pub(in super::super) struct Sort {
    pub key: Key,
    /// The largest, newest or last name first.
    pub down: bool,
}

/// All orders, with the IDs of their texts.
pub(super) const ALL: [(Sort, &str); 6] = [
    (Sort { key: Key::Name, down: false }, "dbrowse-sort-name-up"),
    (Sort { key: Key::Name, down: true }, "dbrowse-sort-name-down"),
    (Sort { key: Key::Size, down: false }, "dbrowse-sort-size-up"),
    (Sort { key: Key::Size, down: true }, "dbrowse-sort-size-down"),
    (Sort { key: Key::Date, down: false }, "dbrowse-sort-date-up"),
    (Sort { key: Key::Date, down: true }, "dbrowse-sort-date-down"),
];

fn by_name(a: &DriveEntry, b: &DriveEntry) -> Ordering {
    a.name.to_lowercase().cmp(&b.name.to_lowercase()).then_with(|| a.name.cmp(&b.name))
}

/// The entries in this order. An unknown size or date is the smallest.
pub(in super::super) fn sorted(entries: &[DriveEntry], sort: Sort) -> Vec<&DriveEntry> {
    let mut all: Vec<&DriveEntry> = entries.iter().collect();
    all.sort_by(|a, b| {
        let key = match sort.key {
            Key::Name => by_name(a, b),
            Key::Size => a.size.max(-1).cmp(&b.size.max(-1)).then_with(|| by_name(a, b)),
            Key::Date => a.modified.cmp(&b.modified).then_with(|| by_name(a, b)),
        };
        b.folder.cmp(&a.folder).then(if sort.down { key.reverse() } else { key })
    });
    all
}

#[cfg(test)]
mod tests {
    use super::*;

    fn entry(name: &str, folder: bool, size: i64, modified: i64) -> DriveEntry {
        DriveEntry { name: name.into(), folder, size, modified }
    }

    fn names(entries: &[DriveEntry], key: Key, down: bool) -> Vec<&str> {
        sorted(entries, Sort { key, down }).into_iter().map(|e| e.name.as_str()).collect()
    }

    #[test]
    fn folders_come_first_in_every_order() {
        let all = [
            entry("b.txt", false, 30, 300),
            entry("Zeta", true, -1, 100),
            entry("a.txt", false, 10, 0),
            entry("alpha", true, -1, 200),
            entry("C.txt", false, -1, 500),
            entry("B.txt", false, 20, 400),
        ];
        assert_eq!(names(&all, Key::Name, false), ["alpha", "Zeta", "a.txt", "B.txt", "b.txt", "C.txt"]);
        assert_eq!(names(&all, Key::Name, true), ["Zeta", "alpha", "C.txt", "b.txt", "B.txt", "a.txt"]);
        assert_eq!(names(&all, Key::Size, false), ["alpha", "Zeta", "C.txt", "a.txt", "B.txt", "b.txt"]);
        assert_eq!(names(&all, Key::Size, true), ["Zeta", "alpha", "b.txt", "B.txt", "a.txt", "C.txt"]);
        assert_eq!(names(&all, Key::Date, false), ["Zeta", "alpha", "a.txt", "b.txt", "B.txt", "C.txt"]);
        assert_eq!(names(&all, Key::Date, true), ["alpha", "Zeta", "C.txt", "B.txt", "b.txt", "a.txt"]);
        assert!(sorted(&[], Sort::default()).is_empty());
    }
}
