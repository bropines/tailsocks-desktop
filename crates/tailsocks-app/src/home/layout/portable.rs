//! The layout of a view as a file with settings has it. It is about kinds of
//! tiles and never about an account: where each account has its own tiles, the
//! kind stands for those of all accounts, with [`EACH`] after it. The order of
//! the accounts, the folded ones and everything that a newer version has
//! written about a tile besides its width stay on this computer.
//!
//! As a text it is `columns=0;tiles=status@,speed+,settings;known=…`, and empty
//! if the user has arranged nothing. There is only one text for each layout.

use serde_json::{Map, Value};

use super::{Entry, HomeView, KEYS, Kind, Layout, List, MAX_COLUMNS, part, same_once};

const EACH: char = '@';
const WIDE: char = '+';
/// Of the text, in bytes.
const MAX_TEXT: usize = 4096;
/// Of an ID, in characters.
const MAX_ID: usize = 32;
const HEX: usize = 8;

#[derive(Clone, Debug, PartialEq)]
struct Tile {
    /// Perhaps with [`EACH`]. This version may not know it.
    id: String,
    wide: bool,
}

#[derive(Clone, Debug, Default, PartialEq)]
struct Portable {
    columns: usize,
    /// In the order of [`HomeView::lists`], or none. Then it has no tiles, and
    /// those that are here stay.
    lists: Vec<Vec<Tile>>,
    known: Option<Vec<String>>,
}

/// What is here and not in a file.
pub struct Here<'a> {
    /// The IDs of all accounts.
    pub accounts: &'a [&'a str],
    /// Whether something of it is active or set up. If that is not known, it
    /// is.
    pub in_use: &'a dyn Fn(Kind) -> bool,
}

fn is_known(id: &str) -> bool {
    Kind::ALL.iter().any(|kind| kind.id() == id.trim_end_matches(EACH))
}

/// No ID of an account fits: it has at least [`HEX`] hexadecimal digits, which
/// may all be letters.
fn is_id(id: &str) -> bool {
    (1..=MAX_ID).contains(&id.len())
        && id.bytes().all(|b| b.is_ascii_lowercase() || b == b'-')
        && !id.split(|c: char| !matches!(c, 'a'..='f')).any(|part| part.len() >= HEX)
}

/// `None` is a tile that this version does not know, and that may name
/// something of this computer.
fn portable_id(view: HomeView, id: &str) -> Option<String> {
    let (kind, each) = match id.split_once('@') {
        Some((kind, _)) if view == HomeView::All => (kind, true),
        Some(_) => return None,
        None => (id, false),
    };
    is_id(kind).then(|| if each { format!("{kind}{EACH}") } else { kind.to_owned() })
}

fn names(list: List) -> &'static str {
    if list == List::Shared { "shared" } else { "tiles" }
}

impl Portable {
    /// `None` is a layout that cannot be read as a whole.
    fn read(home: &Value, view: HomeView) -> Option<Portable> {
        let layout = Layout::read(home, view);
        if layout.damaged || !(home.is_null() || home.is_object()) {
            return None;
        }
        if layout.tiles.is_none() && layout.shared.is_none() {
            return Some(Portable { columns: layout.columns, ..Portable::default() });
        }
        // As they were saved: what is new since then is added wherever they
        // are shown. One that was never saved is as it is shown now.
        let saved = |list: &List| match layout.list(*list) {
            Some(saved) => tiles(view, saved),
            None => tiles(view, &layout.entries(*list, &[])),
        };
        let lists = view.lists().iter().map(saved).collect();
        let known = layout.known.as_ref().map(|all| {
            let mut all: Vec<String> = all.iter().filter(|id| is_id(id)).cloned().collect();
            same_once(&mut all, String::as_str);
            all
        });
        Some(Portable { columns: layout.columns, lists, known })
    }

    fn text(&self, view: HomeView) -> String {
        if *self == Portable::default() {
            return String::new();
        }
        let mut out = format!("columns={}", self.columns);
        for (list, tiles) in view.lists().iter().zip(&self.lists) {
            let ids = tiles.iter().map(|tile| if tile.wide { format!("{}{WIDE}", tile.id) } else { tile.id.clone() });
            out += &format!(";{}={}", names(*list), ids.collect::<Vec<_>>().join(","));
        }
        if let Some(known) = &self.known {
            out += &format!(";known={}", known.join(","));
        }
        out
    }

    /// `None` if it is anything else than what [`Portable::text`] makes.
    fn parse(view: HomeView, text: &str) -> Option<Portable> {
        if text.len() > MAX_TEXT {
            return None;
        }
        if text.is_empty() {
            return Some(Portable::default());
        }
        let mut out = Portable::default();
        for part in text.split(';') {
            let (key, value) = part.split_once('=')?;
            let mut ids: Vec<&str> = value.split(',').collect();
            if value.is_empty() {
                ids.clear();
            }
            match key {
                "columns" => out.columns = value.parse().ok().filter(|columns| *columns <= MAX_COLUMNS)?,
                "tiles" | "shared" => {
                    let tile = |text: &str| {
                        let id = text.strip_suffix(WIDE).unwrap_or(text);
                        let kind = id.strip_suffix(EACH).filter(|_| view == HomeView::All).unwrap_or(id);
                        is_id(kind).then(|| Tile { id: id.to_owned(), wide: id != text })
                    };
                    let mut all = ids.into_iter().map(tile).collect::<Option<Vec<Tile>>>()?;
                    same_once(&mut all, |tile| &tile.id); // then the text below is another one
                    out.lists.push(all);
                }
                "known" => {
                    let id = |id: &str| is_id(id).then(|| id.to_owned());
                    let mut all = ids.into_iter().map(id).collect::<Option<Vec<String>>>()?;
                    same_once(&mut all, String::as_str);
                    out.known = Some(all);
                }
                _ => return None,
            }
        }
        let whole = out.lists.len() == view.lists().len() || (out.lists.is_empty() && out.known.is_none());
        (whole && out.text(view) == text).then_some(out)
    }
}

fn tiles(view: HomeView, entries: &[Entry]) -> Vec<Tile> {
    let tile = |entry: &Entry| Some(Tile { id: portable_id(view, &entry.id)?, wide: entry.wide });
    let mut all: Vec<Tile> = entries.iter().filter_map(tile).collect();
    same_once(&mut all, |tile| &tile.id);
    all
}

/// For a file. `None` if the layout that is here cannot be read.
pub fn text(home: &Value, view: HomeView) -> Option<String> {
    Portable::read(home, view).map(|layout| layout.text(view))
}

/// Whether it is such a text for this view.
pub fn is_text(view: HomeView, text: &str) -> bool {
    Portable::parse(view, text).is_some()
}

/// What an import of `text` would really make here: the tiles that are here
/// and not in the file stay at the end if something of them is in use, or if
/// only a newer version knows them. Without a change it is [`text`]'s.
pub fn merged(home: &Value, view: HomeView, text: &str, here: &Here) -> Option<String> {
    let (now, mut new) = (Portable::read(home, view)?, Portable::parse(view, text)?);
    if new.lists.is_empty() {
        (new.lists, new.known) = (now.lists, now.known);
        return Some(new.text(view));
    }
    let layout = Layout::read(home, view);
    for (list, new) in view.lists().iter().zip(&mut new.lists) {
        let stays = |entry: &Entry| match list.tile(entry) {
            Some(tile) => (here.in_use)(tile.kind),
            None => portable_id(view, &entry.id).is_some_and(|id| !is_known(&id)),
        };
        let missing = |entry: &&Entry| {
            portable_id(view, &entry.id).is_some_and(|id| !new.iter().any(|tile| tile.id == id)) && stays(entry)
        };
        let entries = layout.entries(*list, here.accounts);
        let kept: Vec<Entry> = entries.iter().filter(missing).cloned().collect();
        new.extend(tiles(view, &kept));
    }
    if let Some(known) = &mut new.known {
        keep_newer(known, now.known.unwrap_or_default());
    }
    Some(new.text(view))
}

/// Keeps those of a newer version, so that its tiles do not seem to be new.
fn keep_newer(known: &mut Vec<String>, old: Vec<String>) {
    known.extend(old.into_iter().filter(|id| !is_known(id)));
    same_once(known, String::as_str);
}

/// Puts a text of [`merged`] into `home`. Everything else in it stays, also
/// what belongs to accounts. Returns whether that was possible.
pub fn apply(home: &mut Value, view: HomeView, text: &str, accounts: &[&str]) -> bool {
    let (Some(now), Some(new)) = (Portable::read(home, view), Portable::parse(view, text)) else { return false };
    let mut layout = Layout::read(home, view);
    layout.columns = new.columns;
    if !new.lists.is_empty() && (&new.lists, &new.known) != (&now.lists, &now.known) {
        for (list, tiles) in view.lists().iter().zip(&new.lists) {
            let old = layout.entries(*list, accounts);
            let all = entries(tiles, &old, accounts);
            *(if *list == List::Shared { &mut layout.shared } else { &mut layout.tiles }) = Some(all);
        }
        let old = std::mem::replace(&mut layout.known, new.known).unwrap_or_default();
        if let Some(known) = &mut layout.known {
            keep_newer(known, old);
        }
    }
    let value = part(home, view);
    if !value.is_object() {
        *value = Value::Object(Map::new());
    }
    for (key, new) in KEYS.into_iter().zip(layout.values()) {
        if matches!(key, "tiles" | "shared" | "known" | "columns") && value[key] != new {
            value[key] = new;
        }
    }
    true
}

/// `old` are those that were there. They keep what else they say, and those
/// that cannot be in a file stay.
fn entries(tiles: &[Tile], old: &[Entry], accounts: &[&str]) -> Vec<Entry> {
    let mut all = Vec::new();
    for tile in tiles {
        let ids = match tile.id.strip_suffix(EACH) {
            Some(kind) => accounts.iter().map(|account| format!("{kind}@{account}")).collect(),
            None => vec![tile.id.clone()],
        };
        for id in ids {
            let rest = old.iter().find(|entry| entry.id == id).map(|entry| entry.rest.clone());
            all.push(Entry { id, wide: tile.wide, rest: rest.unwrap_or_default() });
        }
    }
    let kind = |entry: &Entry| entry.id.split('@').next().unwrap_or_default().to_owned();
    all.extend(old.iter().filter(|entry| !is_known(&kind(entry))).cloned());
    same_once(&mut all, |entry| &entry.id);
    all
}

/// How it is shown: the kinds in their order, how many tiles this version does
/// not know, and the columns. `None` is a layout without tiles of its own.
pub fn shown(view: HomeView, text: &str) -> (Option<(Vec<Kind>, usize)>, usize) {
    let layout = Portable::parse(view, text).unwrap_or_default();
    let all: Vec<&Tile> = layout.lists.iter().flatten().collect();
    let kind = |tile: &&Tile| Kind::ALL.into_iter().find(|kind| kind.id() == tile.id.trim_end_matches(EACH));
    let kinds: Vec<Kind> = all.iter().filter_map(kind).collect();
    let unknown = all.len() - kinds.len();
    ((!layout.lists.is_empty()).then_some((kinds, unknown)), layout.columns)
}

/// It has tiles of accounts, so it can only be made with accounts.
pub fn needs_accounts(text: &str) -> bool {
    text.contains(EACH)
}

#[cfg(test)]
mod tests {
    use serde_json::json;

    use super::super::{Change, change};
    use super::*;

    const TWO: [&str; 2] = ["0a1b2c3d", "4e5f6a7b"];

    fn here(in_use: &dyn Fn(Kind) -> bool) -> Here<'_> {
        Here { accounts: &TWO, in_use }
    }

    /// With each view arranged, and something of a newer version in it.
    fn arranged() -> Value {
        let mut home = Value::Null;
        for view in HomeView::ALL {
            let list = view.lists()[0];
            let id = if list == List::All { format!("devices@{}", TWO[0]) } else { "devices".to_owned() };
            change(&mut home, view, &TWO, &Change::Resize(list, id)).unwrap();
            change(&mut home, view, &TWO, &Change::Columns(3)).unwrap();
            change(&mut home, view, &TWO, &Change::Account(TWO[1].into(), TWO[0].into())).unwrap();
            change(&mut home, view, &TWO, &Change::Fold(TWO[0].into())).unwrap();
            let all = home[view.id()]["tiles"].as_array_mut().unwrap();
            all.push(json!({ "id": "radar", "wide": true, "of": TWO[1] }));
            all.push(json!({ "id": format!("radar@{}", TWO[1]), "wide": false }));
            all.push(json!({ "id": format!("radar-{}", TWO[0]), "wide": false }));
            home[view.id()]["known"].as_array_mut().unwrap().push(format!("later-{}", TWO[0]).into());
            home[view.id()]["later"] = json!({ "account": TWO[0] });
        }
        home
    }

    #[test]
    fn a_text_never_has_an_account() {
        let home = arranged();
        assert!(home.to_string().contains(TWO[0]) && home.to_string().contains(TWO[1]), "CONTROL");
        for view in HomeView::ALL {
            let text = text(&home, view).unwrap();
            assert!(TWO.iter().all(|id| !text.contains(id)), "{view:?}: {text}");
            assert!(text.starts_with("columns=3;tiles=") && text.contains("radar+"), "{view:?}: {text}");
            assert_eq!(text.contains("devices@+"), view == HomeView::All, "{text}");
            assert!(is_text(view, &text), "{text}");
        }
        assert_eq!(text(&Value::Null, HomeView::All).as_deref(), Some(""), "nothing is arranged");
    }

    #[test]
    fn a_layout_gets_to_another_computer() {
        let from = arranged();
        let other = ["99999999"];
        for view in HomeView::ALL {
            let saved = text(&from, view).unwrap();
            let mut home = json!({ "view": "one", "newer": 1 });
            let here = Here { accounts: &other, in_use: &|_| false };
            let new = merged(&home, view, &saved, &here).unwrap();
            assert_eq!(new, saved, "nothing has to stay");
            assert!(apply(&mut home, view, &new, &other));
            assert_eq!(text(&home, view).unwrap(), saved, "{view:?}");
            assert_eq!((&home["view"], &home["newer"]), (&json!("one"), &json!(1)));
            assert_eq!(Layout::read(&home, view).columns, 3);
            assert!(!home.to_string().contains(TWO[0]) && !home.to_string().contains(TWO[1]));
            let again = home.clone();
            assert!(apply(&mut home, view, &new, &other) && home == again, "the same again changes nothing");
        }
        let mut home = Value::Null;
        assert!(apply(&mut home, HomeView::All, "columns=0;tiles=exit@,devices@+,settings", &TWO));
        let shown = Layout::read(&home, HomeView::All).shown(List::All, &TWO);
        let wide: Vec<_> = shown.iter().filter(|tile| tile.wide).map(|tile| tile.id.as_str()).collect();
        assert_eq!(wide, ["devices@0a1b2c3d", "devices@4e5f6a7b"]);
    }

    /// Also what a newer version has written there, and what belongs to
    /// accounts.
    #[test]
    fn what_is_not_in_the_file_stays_here() {
        for view in HomeView::ALL {
            let mut home = arranged();
            let before = home.clone();
            let tiles = if view == HomeView::Accounts { "tiles=files;shared=settings" } else { "tiles=settings" };
            let new = merged(&home, view, &format!("columns=0;{tiles}"), &here(&|_| false)).unwrap();
            assert!(new.contains("radar+"), "{new}");
            assert!(apply(&mut home, view, &new, &TWO));
            assert_eq!(text(&home, view).as_ref(), Some(&new), "{view:?}");
            for key in ["order", "folded", "later"] {
                assert_eq!(home[view.id()][key], before[view.id()][key], "{view:?} {key}");
            }
            for other in HomeView::ALL.into_iter().filter(|other| *other != view) {
                assert_eq!(home[other.id()], before[other.id()]);
            }
            let tiles = home[view.id()]["tiles"].as_array().unwrap();
            assert!(tiles.contains(&json!({ "id": "radar", "wide": true, "of": TWO[1] })), "{tiles:?}");
            assert!(tiles.contains(&json!({ "id": format!("radar-{}", TWO[0]), "wide": false })), "{tiles:?}");
        }
        // A file without tiles only has the columns.
        let home = arranged();
        let new = merged(&home, HomeView::One, "columns=1", &here(&|_| false)).unwrap();
        assert_eq!(new, text(&home, HomeView::One).unwrap().replace("columns=3", "columns=1"));
    }

    #[test]
    fn what_is_in_use_stays_visible() {
        let file = "columns=0;tiles=settings";
        let mut home = Value::Null;
        for kind in [Kind::Kill, Kind::Tailcat] {
            change(&mut home, HomeView::Phone, &TWO, &Change::Add(List::Phone, kind.id().into())).unwrap();
        }
        let new = merged(&home, HomeView::Phone, file, &here(&|kind| kind == Kind::Kill)).unwrap();
        assert_eq!(new, "columns=0;tiles=settings,kill");
        assert!(apply(&mut home, HomeView::Phone, &new, &TWO));
        let layout = Layout::read(&home, HomeView::Phone);
        let shown: Vec<_> = layout.shown(List::Phone, &TWO).into_iter().map(|tile| tile.kind).collect();
        assert_eq!(shown, [Kind::Settings, Kind::Kill]);
        // Also one that only the default has, and those of each account.
        let new = merged(&Value::Null, HomeView::Phone, file, &here(&|kind| kind == Kind::Managed)).unwrap();
        assert_eq!(new, "columns=0;tiles=settings,managed");
        let new = merged(&Value::Null, HomeView::All, file, &here(&|kind| kind == Kind::Proxy)).unwrap();
        assert_eq!(new, "columns=0;tiles=settings,proxy@");
        // What the user has hidden here stays hidden.
        assert_eq!(merged(&home, HomeView::Phone, file, &here(&|kind| kind == Kind::Tailcat)).unwrap(), file);
    }

    #[test]
    fn a_tile_of_a_newer_version_gets_there_too() {
        let mut home = Value::Null;
        let file = "columns=0;tiles=settings,hologram+,radar;known=hologram,settings";
        let new = merged(&home, HomeView::One, file, &here(&|_| false)).unwrap();
        assert!(new == file && apply(&mut home, HomeView::One, &new, &TWO));
        assert_eq!(home["one"]["tiles"][1], json!({ "id": "hologram", "wide": true }));
        let hide = Change::Hide(List::One, "devices".into());
        change(&mut home, HomeView::One, &TWO, &hide);
        assert!(text(&home, HomeView::One).unwrap().contains("hologram+,radar"));
        assert_eq!(shown(HomeView::One, file), (Some((vec![Kind::Settings], 2)), 0));
        assert_eq!(shown(HomeView::One, ""), (None, 0));
    }

    #[test]
    fn only_one_text_for_each_layout_is_accepted() {
        for text in ["", "columns=2", "columns=0;tiles=", "columns=4;tiles=exit+,radar;known="] {
            assert!(is_text(HomeView::One, text), "{text}");
        }
        assert!(is_text(HomeView::Accounts, "columns=0;tiles=exit;shared=settings"));
        assert!(is_text(HomeView::All, "columns=0;tiles=exit@+"));
        for text in [
            "columns=0",
            "columns=5",
            "columns=02",
            "tiles=exit",
            "columns=0;tiles=exit;tiles=kill",
            "columns=0;tiles=exit;shared=settings",
            "columns=0;known=exit",
            "columns=0;tiles=exit,exit",
            "columns=0;tiles=exit,exit+",
            "columns=0;tiles=exit;known=kill,kill",
            "columns=0;tiles=exit@",
            "columns=0;tiles=exit@0a1b2c3d",
            "columns=0;tiles=Exit",
            "columns=0;tiles=radar-abcdefab",
            "columns=0;tiles=exit;known=abcdefab",
            "columns=0;tiles=exit;more=1",
            "nothing",
        ] {
            assert!(!is_text(HomeView::One, text), "{text}");
        }
        assert!(!is_text(HomeView::Accounts, "columns=0;tiles=exit"), "a list is missing");
        assert!(!is_text(HomeView::All, "columns=0;tiles=exit@0a1b2c3d"));
        assert!(!is_text(HomeView::One, &format!("columns=0;tiles={}", "x".repeat(MAX_ID + 1))));
    }

    /// It is neither exported as if it was whole, nor overwritten.
    #[test]
    fn a_broken_layout_here_is_left_alone() {
        for mut home in [json!("x"), json!({ "one": 1 }), json!({ "one": { "tiles": [{ "id": 1 }] } })] {
            let before = home.clone();
            assert_eq!(text(&home, HomeView::One), None, "{home}");
            assert_eq!(merged(&home, HomeView::One, "columns=2", &here(&|_| false)), None);
            assert!(!apply(&mut home, HomeView::One, "columns=2", &TWO) && home == before);
        }
        assert_eq!(text(&json!({ "one": 1 }), HomeView::All).as_deref(), Some(""), "each view on its own");
    }
}
