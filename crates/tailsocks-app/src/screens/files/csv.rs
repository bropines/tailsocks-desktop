//! The history of files as a CSV file. Names come from other computers and
//! devices, so a spreadsheet must not take any of them for a formula. Only
//! plain functions.

use tailsocks_backend::protocol::{Direction, SendState, TaildropEntry};

/// Excel and LibreOffice read the UTF-8 only with this mark.
const BOM: &str = "\u{feff}";

/// RFC 4180 ends rows with these.
const EOL: &str = "\r\n";

/// The last one came later, so what reads the others by their place still can.
pub const HEADER: [&str; 7] = ["name", "device", "state", "size_bytes", "ended_at", "error", "direction"];

/// The last second that [`iso`] writes: the year 9999.
const LAST: i64 = 253_402_300_799;

/// What a spreadsheet takes for the beginning of a formula, also in full width.
const SIGNS: [char; 8] = ['=', '+', '-', '@', '＝', '＋', '－', '＠'];

/// A spreadsheet runs what starts with one of [`SIGNS`], a tab or a line
/// break, also after spaces. Quotes do not change that, see [`text_cell`].
fn is_formula(text: &str) -> bool {
    text.trim_start_matches([' ', '"']).starts_with(['\t', '\r', '\n']) || begins_one(text)
}

/// The same for what begins a cell only for another separator. There a tab or
/// a line break alone is no danger.
fn begins_one(text: &str) -> bool {
    text.trim_start_matches([' ', '"', '\t']).starts_with(SIGNS)
}

/// One text cell. What could be a formula gets a `'` in front, which a
/// spreadsheet does not show, and the rest is exactly as it was. Quotes,
/// commas and line breaks stay inside quotes, as RFC 4180 wants.
///
/// Where the comma is for decimals, as in Russian, Excel separates the cells
/// with `;`, and others with tabs. For them our quotes are usually not at the
/// beginning of a cell, so they protect nothing there, and each `;`, tab and
/// line break begins another cell. A quote at its beginning is doubled here,
/// which is an empty text for them, and what is after it counts.
pub fn text_cell(text: &str) -> String {
    let (mut safe, mut begins) = (String::with_capacity(text.len() + 1), false);
    for (at, c) in text.char_indices() {
        let rest = &text[at..];
        if (at == 0 && is_formula(rest)) || (begins && begins_one(rest)) {
            safe.push('\'');
        }
        safe.push(c);
        begins = matches!(c, ';' | '\t' | '\r' | '\n');
    }
    if safe.contains(['"', ',', '\r', '\n']) { format!("\"{}\"", safe.replace('"', "\"\"")) } else { safe }
}

/// "2026-09-21T14:13:20+00:00", or `None` for a time that is not known (0, as
/// the layer says it) or that makes no sense. UTC: the app has no way here to
/// ask for the time zone, and a date with an offset is exact in any case.
pub fn iso(unix: i64) -> Option<String> {
    if !(1..=LAST).contains(&unix) {
        return None;
    }
    let (days, rest) = (unix.div_euclid(86_400), unix.rem_euclid(86_400));
    // Days since 1970 to the civil date, after Howard Hinnant.
    let z = days + 719_468;
    let era = z.div_euclid(146_097);
    let day_of_era = z.rem_euclid(146_097);
    let year_of_era = (day_of_era - day_of_era / 1460 + day_of_era / 36_524 - day_of_era / 146_096) / 365;
    let day_of_year = day_of_era - (365 * year_of_era + year_of_era / 4 - year_of_era / 100);
    let m = (5 * day_of_year + 2) / 153;
    let day = day_of_year - (153 * m + 2) / 5 + 1;
    let month = if m < 10 { m + 3 } else { m - 9 };
    let year = year_of_era + era * 400 + i64::from(month <= 2);
    let (h, min, s) = (rest / 3600, rest % 3600 / 60, rest % 60);
    Some(format!("{year:04}-{month:02}-{day:02}T{h:02}:{min:02}:{s:02}+00:00"))
}

/// The word of the protocol for the state, which does not follow the language.
fn state(state: SendState) -> &'static str {
    match state {
        SendState::Queued => "queued",
        SendState::Sending => "sending",
        SendState::Done => "done",
        SendState::Failed => "failed",
        SendState::Canceled => "canceled",
        SendState::Unknown => "unknown",
    }
}

fn row(cells: &[String]) -> String {
    format!("{}{EOL}", cells.join(","))
}

fn direction(direction: Direction) -> &'static str {
    match direction {
        Direction::Sent => "sent",
        Direction::Received => "received",
        Direction::Unknown => "unknown",
    }
}

/// The whole file, one row for each entry in this order. The size is empty if
/// it is not known. There are no paths: the entries have none.
pub fn file<'a>(entries: impl IntoIterator<Item = &'a TaildropEntry>) -> Vec<u8> {
    let mut out = String::from(BOM);
    out.push_str(&row(&HEADER.map(str::to_owned)));
    for entry in entries {
        let size = if entry.size >= 0 { entry.size.to_string() } else { String::new() };
        let cells = [
            text_cell(&entry.name),
            text_cell(&entry.device),
            state(entry.state).to_owned(),
            size,
            iso(entry.at).unwrap_or_default(),
            text_cell(&entry.error),
            direction(entry.direction).to_owned(),
        ];
        out.push_str(&row(&cells));
    }
    out.into_bytes()
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn writes_dates_in_iso_with_an_offset() {
        assert_eq!(iso(1).as_deref(), Some("1970-01-01T00:00:01+00:00"));
        assert_eq!(iso(951_782_400).as_deref(), Some("2000-02-29T00:00:00+00:00"), "a leap day");
        assert_eq!(iso(1_790_000_000).as_deref(), Some("2026-09-21T14:13:20+00:00"));
        assert_eq!(iso(1_798_761_599).as_deref(), Some("2026-12-31T23:59:59+00:00"));
        assert_eq!(iso(LAST).as_deref(), Some("9999-12-31T23:59:59+00:00"));
        for unknown in [0, -5, LAST + 1, i64::MAX, i64::MIN] {
            assert_eq!(iso(unknown), None, "{unknown}");
        }
    }

    #[test]
    fn nothing_that_starts_like_a_formula_stays_one() {
        for bad in ["=1+1", "+1", "-1", "@SUM(A1)", "\tx", "\rx", "\nx", "  =cmd|' /c calc'!A1", "＝1", "-2+3"] {
            let cell = text_cell(bad);
            assert!(cell.starts_with('\'') || cell.starts_with("\"'"), "{bad:?} -> {cell:?}");
        }
        for fine in ["a=b", "1+1", "a-b", "x@y", "", " a", "'=", "report.pdf"] {
            assert_eq!(text_cell(fine), fine, "{fine:?} stays as it is");
        }
    }

    #[test]
    fn quotes_what_rfc_4180_wants_quoted_and_loses_nothing() {
        assert_eq!(text_cell("a,b"), "\"a,b\"");
        assert_eq!(text_cell("say \"hi\""), "\"say \"\"hi\"\"\"");
        assert_eq!(text_cell("two\nlines"), "\"two\nlines\"");
        assert_eq!(text_cell("a\r\nb"), "\"a\r\nb\"");
        assert_eq!(text_cell("=a,\"b\""), "\"'=a,\"\"b\"\"\"");
        assert_eq!(text_cell("Привет, мир ✓"), "\"Привет, мир ✓\"");
        assert_eq!(text_cell("Привет"), "Привет");
    }

    fn send(name: &str, device: &str, state: SendState, size: i64, at: i64, error: &str) -> TaildropEntry {
        let (name, device, error) = (name.into(), device.into(), error.into());
        TaildropEntry { name, device, state, size, at, error, direction: Direction::Sent, ..Default::default() }
    }

    /// All cells, as a spreadsheet reads them. Only a quote at the beginning of
    /// a cell opens one, and what is after its end belongs to the cell too.
    fn cells(text: &str, separator: char) -> Vec<String> {
        let (mut all, mut cell, mut quoted, mut begins) = (Vec::new(), String::new(), false, true);
        let mut chars = text.trim_start_matches(BOM).chars().peekable();
        while let Some(c) = chars.next() {
            match c {
                '"' if quoted && chars.next_if_eq(&'"').is_some() => cell.push('"'),
                '"' if quoted => quoted = false,
                '"' if begins => quoted = true,
                _ if !quoted && (c == separator || c == '\r' || c == '\n') => {
                    all.push(std::mem::take(&mut cell));
                    begins = true;
                    continue;
                }
                _ => cell.push(c),
            }
            begins = false;
        }
        all.push(cell);
        all
    }

    fn formula(cells: &[String]) -> Option<&String> {
        cells.iter().find(|cell| cell.trim_start_matches([' ', '\t', '\r', '\n']).starts_with(SIGNS))
    }

    #[test]
    fn no_cell_begins_with_a_formula_for_any_separator() {
        let row = |name: &str, device: &str, error: &str| format!("{name},{device},done,1,,{error}\r\n");
        let raw = row("a;=1+1;b.pdf", "phone", "");
        assert_eq!(formula(&cells(&raw, ';')).map(String::as_str), Some("=1+1"), "CONTROL");
        assert_eq!(formula(&cells(&raw, ',')), None, "CONTROL");
        let raw = row("a", "\"b,c;\"\"=1+1;d\"", "");
        assert_eq!(formula(&cells(&raw, ';')).map(String::as_str), Some("=1+1"), "CONTROL: after doubled quotes");

        let texts = [
            "a;=1+1;b.pdf",
            "=1+1;-2;  +3;@SUM(A1)",
            "a;＝1;\t=2;\"=3;\" =4; \"=5;\"\"=6;\"\t=7",
            "a,b;=1+1",
            "a\t=1\t\t-1\t \"+1",
            "a\r=1\r\n=2\n\n  @3\n\"=4",
            "\"=1+1\"",
            "\"a,b\";=1;",
            "a,;",
            "=",
            ";",
        ];
        for name in texts {
            for other in texts {
                let sends = [
                    send(name, "phone", SendState::Done, 1, 1, ""),
                    send("a.pdf", name, SendState::Done, 1, 1, other),
                    send(other, "phone", SendState::Failed, -1, 0, name),
                    send("b.pdf", other, SendState::Failed, -1, 0, name),
                ];
                let text = String::from_utf8(file(&sends)).unwrap();
                for separator in [',', ';', '\t'] {
                    let cells = cells(&text, separator);
                    assert_eq!(formula(&cells), None, "{separator:?}: {name:?} and {other:?} in {text:?}");
                }
            }
        }
        assert_eq!(text_cell("a;=1+1;b.pdf"), "a;'=1+1;b.pdf");
        assert_eq!(text_cell("a\r\nb; c;\td"), "\"a\r\nb; c;\td\"", "nothing is added without need");
    }

    /// The comma is the separator of the file, so it loses nothing but the
    /// added signs.
    #[test]
    fn each_text_stays_one_cell_for_the_comma() {
        let sends = [send("a;=1,\"b\"", "pc", SendState::Done, 1, 1, "x")];
        let text = String::from_utf8(file(&sends)).unwrap();
        let cells = cells(&text, ',');
        assert!(cells.contains(&"a;'=1,\"b\"".to_owned()), "{cells:?}");
    }

    #[test]
    fn the_file_has_a_mark_a_header_and_a_row_for_each_send() {
        let sends = [
            send("=evil.txt", "phone", SendState::Done, 12, 1_790_000_000, ""),
            TaildropEntry {
                direction: Direction::Received,
                ..send("a,b.txt", "pc \"two\"", SendState::Failed, -1, 0, "no\nroute")
            },
        ];
        let bytes = file(&sends);
        assert_eq!(&bytes[..3], [0xEF, 0xBB, 0xBF], "UTF-8 mark");
        let text = String::from_utf8(bytes).unwrap();
        let expected = "\u{feff}name,device,state,size_bytes,ended_at,error,direction\r\n\
            '=evil.txt,phone,done,12,2026-09-21T14:13:20+00:00,,sent\r\n\
            \"a,b.txt\",\"pc \"\"two\"\"\",failed,,,\"no\nroute\",received\r\n";
        assert_eq!(text, expected);
        assert!(text.ends_with("\r\n") && !text.contains("/home"), "no paths");
        let empty = String::from_utf8(file([])).unwrap();
        assert_eq!(empty, "\u{feff}name,device,state,size_bytes,ended_at,error,direction\r\n");
    }
}
