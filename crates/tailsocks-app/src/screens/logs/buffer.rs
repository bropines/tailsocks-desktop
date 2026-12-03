//! The part of a log that is loaded, and which of its lines are shown and
//! selected.

use std::collections::VecDeque;

use tailsocks_backend::diagnostics::{LogLine, LogPos, Logs};

/// What the page keeps. The rest is only in the files.
pub const MAX_LINES: usize = 20_000;
/// What is drawn of one line. Copies have all of it.
const MAX_SHOWN: usize = 2_000;

pub fn short(text: &str) -> String {
    match text.char_indices().nth(MAX_SHOWN) {
        Some((end, _)) => format!("{} …", &text[..end]),
        None => text.to_owned(),
    }
}

/// tailscaled's lines have no levels, so this only looks for words. Most lines
/// are `Other`: nothing is known about them, so no filter hides them.
#[derive(Clone, Copy, Debug, PartialEq)]
pub enum Level {
    Error,
    Warning,
    Detail,
    Other,
}

pub fn level(text: &str) -> Level {
    let lower = text.to_lowercase();
    let has = |words: &[&str]| words.iter().any(|w| lower.contains(w));
    if lower.contains("): ok") && lower.contains("health(warnable=") {
        Level::Detail // a warning that is over
    } else if has(&["error", "fail", "panic", "fatal", "refused", "denied", "gave up"]) {
        Level::Error
    } else if has(&["warn", "unhealthy", "timeout", "timed out", "[unexpected]"]) {
        Level::Warning
    } else if has(&["[v1]", "[v2]", "debug"]) {
        Level::Detail
    } else {
        Level::Other
    }
}

#[derive(Clone, Copy, Debug, Default, PartialEq)]
pub enum Least {
    #[default]
    All,
    Warnings,
    Errors,
}

impl Least {
    pub const ALL: [(Least, &str); 3] = [
        (Least::All, "diag-level-all"),
        (Least::Warnings, "diag-level-warnings"),
        (Least::Errors, "diag-level-errors"),
    ];

    pub fn shows(self, level: Level) -> bool {
        match level {
            Level::Error | Level::Other => true,
            Level::Warning => self != Least::Errors,
            Level::Detail => self == Least::All,
        }
    }
}

#[derive(Debug)]
pub struct Row {
    /// Stays the same when older or newer lines are added. Older ones have
    /// smaller numbers, also negative ones.
    pub id: i64,
    pub line: LogLine,
    pub level: Level,
}

/// The part of a log that is loaded, without holes.
#[derive(Debug, Default)]
pub struct Buffer {
    pub rows: VecDeque<Row>,
    /// Where each loaded part begins, and how many lines it has.
    pub parts: VecDeque<(LogPos, usize)>,
    pub end: LogPos,
    pub unfinished: Option<LogLine>,
    /// There are older lines in the files.
    pub older: bool,
    /// Some lines are missing, because they were removed too soon.
    pub gap: bool,
    /// Grows with every change.
    pub version: u64,
}

impl Buffer {
    pub fn newest(part: Logs, gap: bool, version: u64) -> Buffer {
        let mut buffer = Buffer { older: part.more, gap, version, ..Buffer::default() };
        buffer.append(part);
        buffer
    }

    pub fn append(&mut self, part: Logs) {
        let next = self.rows.back().map_or(0, |r| r.id + 1);
        self.version += 1;
        self.end = part.end;
        self.unfinished = part.unfinished;
        if part.lines.is_empty() && !self.parts.is_empty() {
            return;
        }
        self.parts.push_back((part.start, part.lines.len()));
        let rows = (next..).zip(part.lines).map(|(id, line)| Row { id, level: level(&line.text), line });
        self.rows.extend(rows);
        // A part at a time, so that it is known where the next older one ends.
        while self.rows.len() > MAX_LINES && self.parts.len() > 1 {
            let (_, count) = self.parts.pop_front().expect("there are two");
            self.rows.drain(..count);
            self.older = true;
        }
    }

    /// An answer to a question for what comes after `end`.
    pub fn newer(&mut self, part: Logs) {
        if part.gap {
            *self = Buffer::newest(part, true, self.version);
        } else {
            self.append(part);
        }
    }

    pub fn start(&self) -> Option<LogPos> {
        self.parts.front().map(|(start, _)| start.clone())
    }

    /// An answer to a question for what comes before `start`.
    pub fn prepend(&mut self, part: Logs) {
        self.version += 1;
        self.older = part.more;
        self.gap |= part.gap;
        let first = self.rows.front().map_or(0, |r| r.id);
        self.parts.push_front((part.start, part.lines.len()));
        for (n, line) in part.lines.into_iter().rev().enumerate() {
            self.rows.push_front(Row { id: first - 1 - n as i64, level: level(&line.text), line });
        }
    }
}

/// Which lines are shown.
#[derive(Clone, Debug, Default, PartialEq)]
pub struct Filter {
    pub search: String,
    pub least: Least,
}

impl Filter {
    /// The places in `rows`. With `hide`, what is hidden is not found either:
    /// whether a search finds it would already say what it is.
    pub fn find(&self, rows: &VecDeque<Row>, hide: bool) -> Vec<usize> {
        let search = self.search.trim().to_lowercase();
        let shows = |row: &Row| {
            self.least.shows(row.level) && (search.is_empty() || row.line.get(hide).to_lowercase().contains(&search))
        };
        rows.iter().enumerate().filter(|(_, row)| shows(row)).map(|(n, _)| n).collect()
    }
}

/// The first and the last line that were clicked, by their IDs. What the
/// filter hides between them is not selected.
#[derive(Clone, Copy, Debug, Default, PartialEq)]
pub struct Selection(pub Option<(i64, i64)>);

impl Selection {
    pub fn click(&mut self, id: i64, extend: bool) {
        self.0 = match self.0 {
            Some((from, _)) if extend => Some((from, id)),
            Some((from, to)) if from == to && from == id => None,
            _ => Some((id, id)),
        };
    }

    pub fn has(&self, id: i64) -> bool {
        self.0.is_some_and(|(a, b)| (a.min(b)..=a.max(b)).contains(&id))
    }

    /// What is copied. If nothing is selected, that is everything that is
    /// shown.
    pub fn text(&self, rows: &VecDeque<Row>, shown: &[usize], hide: bool) -> String {
        let rows = shown.iter().filter_map(|n| rows.get(*n));
        let rows = rows.filter(|row| self.0.is_none() || self.has(row.id));
        rows.map(|row| row.line.get(hide).to_owned() + "\n").collect()
    }
}

#[cfg(test)]
pub mod tests {
    use super::*;

    pub fn pos(offset: i64) -> LogPos {
        LogPos { file: "f".into(), offset }
    }

    pub fn line(text: &str) -> LogLine {
        LogLine { text: text.into(), hidden: String::new() }
    }

    /// Lines with the numbers `from..to`. Each is one byte long.
    pub fn part(from: i64, to: i64) -> Logs {
        let lines = (from..to).map(|n| line(&n.to_string())).collect();
        Logs { lines, start: pos(from), end: pos(to), ..Logs::default() }
    }

    pub fn texts(buffer: &Buffer) -> Vec<&str> {
        buffer.rows.iter().map(|r| r.line.text.as_str()).collect()
    }

    #[test]
    fn levels() {
        for (text, want) in [
            ("health(warnable=no-derp-home): error: Tailscale could not connect", Level::Error),
            ("health(warnable=no-derp-home): ok", Level::Detail),
            ("dial tcp: connection REFUSED", Level::Error),
            ("netcheck: timeout", Level::Warning),
            ("[v1] magicsock: something", Level::Detail),
            ("magicsock: home is now derp-1", Level::Other),
            ("", Level::Other),
        ] {
            assert_eq!(level(text), want, "{text:?}");
        }
        for (least, _) in Least::ALL {
            assert!(least.shows(Level::Other) && least.shows(Level::Error), "{least:?}");
        }
        assert!(!Least::Errors.shows(Level::Warning) && !Least::Warnings.shows(Level::Detail));
        assert!(Least::Warnings.shows(Level::Warning) && Least::All.shows(Level::Detail));
    }

    #[test]
    fn parts_go_together() {
        let mut b = Buffer::newest(Logs { more: true, ..part(5, 8) }, false, 0);
        b.newer(Logs { unfinished: Some(line("8")), ..part(8, 8) });
        assert_eq!((texts(&b), b.end.clone()), (vec!["5", "6", "7"], pos(8)));
        assert_eq!(b.unfinished, Some(line("8")));
        b.newer(part(8, 10));
        assert!(b.unfinished.is_none() && b.older);
        assert_eq!(b.start(), Some(pos(5)));
        b.prepend(Logs { more: true, ..part(5, 5) }); // in a long line
        b.prepend(part(2, 5));
        assert_eq!(texts(&b), ["2", "3", "4", "5", "6", "7", "8", "9"]);
        assert_eq!((b.start(), b.older), (Some(pos(2)), false));
        let ids: Vec<_> = b.rows.iter().map(|r| r.id).collect();
        assert_eq!(ids, (-3..5).collect::<Vec<_>>(), "they do not change");

        let version = b.version;
        b.newer(Logs { gap: true, more: true, ..part(50, 52) });
        assert_eq!(texts(&b), ["50", "51"]);
        assert!(b.gap && b.older && b.version > version);
    }

    #[test]
    fn keeps_a_limited_number_of_lines() {
        let step = 3_000;
        let mut b = Buffer::newest(part(0, step), false, 0);
        for n in 1..20 {
            b.newer(part(n * step, (n + 1) * step));
            assert!(b.rows.len() <= MAX_LINES);
        }
        assert!(b.older);
        // The next older part must end exactly where the rest begins.
        let first: i64 = b.rows[0].line.text.parse().unwrap();
        assert_eq!(b.start(), Some(pos(first)));
        assert_eq!(b.end, pos(20 * step));
        assert_eq!(b.rows.len() as i64, 20 * step - first);
    }

    #[test]
    fn filter_and_selection() {
        let private = LogLine { text: "Error for bob".into(), hidden: "Error for [user]".into() };
        let lines = vec![line("one"), private, line("[v1] two"), line("warning three"), line("Four")];
        let b = Buffer::newest(Logs { lines, ..Logs::default() }, false, 0);
        let find = |search: &str, least| Filter { search: search.into(), least }.find(&b.rows, true);
        assert_eq!(find("", Least::All), [0, 1, 2, 3, 4]);
        assert_eq!(find("", Least::Warnings), [0, 1, 3, 4]);
        assert_eq!(find("", Least::Errors), [0, 1, 4]);
        assert_eq!(find(" FO", Least::Errors), [1, 4]);
        let bob = Filter { search: "BOB".into(), ..Filter::default() };
        assert_eq!((bob.find(&b.rows, true), bob.find(&b.rows, false)), (vec![], vec![1]));
        assert_eq!(find("[user]", Least::All), [1]);

        let mut s = Selection::default();
        assert_eq!(s.text(&b.rows, &[0, 1], true), "one\nError for [user]\n", "all that are shown");
        assert_eq!(s.text(&b.rows, &[], true), "");
        s.click(4, false);
        s.click(1, true);
        assert_eq!(s.text(&b.rows, &find("", Least::Errors), true), "Error for [user]\nFour\n");
        assert_eq!(s.text(&b.rows, &find("", Least::Errors), false), "Error for bob\nFour\n");
        s.click(0, false);
        assert_eq!(s.text(&b.rows, &[0, 1], true), "one\n");
        s.click(0, false);
        assert_eq!(s, Selection::default());
    }

    #[test]
    fn long_lines_are_drawn_short() {
        let long = "ж".repeat(MAX_SHOWN + 1);
        assert_eq!(short(&long).chars().count(), MAX_SHOWN + 2);
        assert_eq!(short(&long[2..]), long[2..]);
    }
}
