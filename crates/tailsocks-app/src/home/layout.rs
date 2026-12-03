//! How the user has arranged the home page. Each view has its own layout.
//!
//! It is one JSON value in the app's settings, see [`crate::general::store`].
//! Reading never fails: what cannot be read is as if it was not there, and
//! [`damaged`] says so. A change writes only the parts that it changes, so
//! everything else in the value stays, also what a newer version wrote.

use serde_json::{Map, Value, json};

use crate::design::layout::{self as design, Class};

pub mod portable;

/// The setting "Home view".
#[derive(Clone, Copy, Debug, Default, PartialEq, Eq, Hash)]
pub enum HomeView {
    /// The chosen account with a big button, as in the Android app.
    #[default]
    Phone,
    /// A block for each account.
    Accounts,
    /// The chosen account.
    One,
    /// The tiles of all accounts together.
    All,
}

impl HomeView {
    pub const ALL: [HomeView; 4] = [HomeView::Phone, HomeView::Accounts, HomeView::One, HomeView::All];

    /// The title of the page says which account is chosen.
    pub fn is_of_one(self) -> bool {
        matches!(self, HomeView::Phone | HomeView::One)
    }

    /// In the file and on the command line, so it never changes.
    pub fn id(self) -> &'static str {
        match self {
            HomeView::Phone => "phone",
            HomeView::Accounts => "accounts",
            HomeView::One => "one",
            HomeView::All => "all",
        }
    }

    pub fn from_id(id: &str) -> Option<HomeView> {
        HomeView::ALL.into_iter().find(|view| view.id() == id)
    }

    pub fn lists(self) -> &'static [List] {
        match self {
            HomeView::Phone => &[List::Phone],
            HomeView::Accounts => &[List::Account, List::Shared],
            HomeView::One => &[List::One],
            HomeView::All => &[List::All],
        }
    }
}

/// Tiles in their order.
#[derive(Clone, Copy, Debug, PartialEq, Eq, Hash)]
pub enum List {
    Phone,
    /// In the block of every account.
    Account,
    /// Under the blocks.
    Shared,
    One,
    All,
}

/// What a tile is about.
#[derive(Clone, Copy, Debug, PartialEq, Eq, Hash)]
pub enum Kind {
    Status,
    Exit,
    Devices,
    Files,
    Proxy,
    Kill,
    Send,
    Check,
    SystemProxy,
    Accounts,
    Diagnostics,
    Apps,
    Add,
    Settings,
    // From here on they open a page. Some also say a state.
    Log,
    Dns,
    Netcheck,
    Serve,
    TailnetMap,
    Drive,
    Managed,
    Lock,
    DnsSettings,
    Speed,
    History,
    Tailcat,
    Admin,
    Scan,
}

const KINDS: usize = 28;

/// Every kind with its ID in the file, which never changes, and whether it is
/// about one account.
const TABLE: [(Kind, &str, bool); KINDS] = [
    (Kind::Status, "status", true),
    (Kind::Exit, "exit", true),
    (Kind::Devices, "devices", true),
    (Kind::Files, "files", true),
    (Kind::Proxy, "proxy", true),
    (Kind::Kill, "kill", true),
    (Kind::Send, "send", true),
    (Kind::Check, "check", true),
    (Kind::SystemProxy, "system-proxy", false),
    (Kind::Accounts, "accounts", false),
    (Kind::Diagnostics, "diagnostics", false),
    (Kind::Apps, "apps", false),
    (Kind::Add, "add", false),
    (Kind::Settings, "settings", false),
    (Kind::Log, "log", true),
    (Kind::Dns, "dns", true),
    (Kind::Netcheck, "netcheck", true),
    (Kind::Serve, "serve", true),
    (Kind::TailnetMap, "tailnet-map", true),
    (Kind::Drive, "drive", true),
    (Kind::Managed, "managed", true),
    (Kind::Lock, "lock", true),
    (Kind::DnsSettings, "dns-settings", true),
    (Kind::Speed, "speed", true),
    (Kind::History, "history", true),
    (Kind::Tailcat, "tailcat", false),
    (Kind::Admin, "admin", false),
    (Kind::Scan, "scan", false),
];

impl Kind {
    /// In the order of [`TABLE`].
    pub const ALL: [Kind; KINDS] = {
        let (mut all, mut n) = ([Kind::Status; KINDS], 0);
        while n < KINDS {
            all[n] = TABLE[n].0;
            n += 1;
        }
        all
    };

    /// In the file, so it never changes.
    pub fn id(self) -> &'static str {
        TABLE[self as usize].1
    }

    /// It is about one account.
    pub fn of_account(self) -> bool {
        TABLE[self as usize].2
    }

    /// It has the whole row until the user changes that, as on Android.
    fn starts_wide(self) -> bool {
        matches!(self, Kind::TailnetMap | Kind::Speed | Kind::History)
    }
}

/// A tile that can be shown.
#[derive(Clone, Debug, PartialEq)]
pub struct Placed {
    /// In the file. In [`List::All`] it has the ID of the account.
    pub id: String,
    pub kind: Kind,
    /// Only in [`List::All`]. Elsewhere the place says whose it is.
    pub account: Option<String>,
    /// It has the whole row.
    pub wide: bool,
}

impl List {
    fn takes(self, kind: Kind) -> bool {
        match self {
            List::Account => kind.of_account() && kind != Kind::Status, // the block says it
            List::Shared => !kind.of_account(),
            List::Phone | List::One | List::All => true,
        }
    }

    /// The tile cannot be hidden. In [`List::All`] the status has the exit
    /// node, and in [`HomeView::Phone`] both are always next to the tiles.
    pub fn fixed(self, kind: Kind) -> bool {
        match kind {
            Kind::Settings => true,
            _ if self == List::Phone => false,
            Kind::Status => true,
            Kind::Exit => self != List::All,
            _ => false,
        }
    }

    /// The tile always has the whole row.
    pub fn always_wide(self, kind: Kind) -> bool {
        self == List::One && kind == Kind::Status
    }

    fn tile(self, entry: &Entry) -> Option<Placed> {
        let (kind, account) = match entry.id.split_once('@') {
            Some((kind, account)) => (kind, Some(account.to_owned())),
            None => (entry.id.as_str(), None),
        };
        let kind = Kind::ALL.into_iter().find(|k| k.id() == kind)?;
        let has_account = self == List::All && kind.of_account();
        let wide = entry.wide || self.always_wide(kind);
        let placed = Placed { id: entry.id.clone(), kind, account, wide };
        (self.takes(kind) && placed.account.is_some() == has_account).then_some(placed)
    }

    /// The IDs of the tiles of these kinds.
    fn ids(self, kinds: &[Kind], accounts: &[&str]) -> Vec<String> {
        let taken = kinds.iter().copied().filter(|kind| self.takes(*kind));
        if self != List::All {
            return taken.map(|kind| kind.id().to_owned()).collect();
        }
        let (own, shared): (Vec<Kind>, Vec<Kind>) = taken.partition(|kind| kind.of_account());
        let own = accounts.iter().flat_map(|account| own.iter().map(move |kind| format!("{}@{account}", kind.id())));
        own.chain(shared.iter().map(|kind| kind.id().to_owned())).collect()
    }

    /// Before the user changes something.
    fn default_entries(self, accounts: &[&str]) -> Vec<Entry> {
        use Kind::*;
        let mut ids = Vec::new();
        match self {
            // What the status, the exit node and the kill switch say is next to
            // them. The user can still add them. Those of the second line are
            // there on Android too.
            // Each says something useful, and a click opens its page.
            List::Phone => {
                ids.extend(self.ids(&[Devices, Files, Proxy, Dns], accounts));
                ids.extend(self.ids(&[Netcheck, Serve, Log, Managed, TailnetMap], accounts));
                ids.extend(self.ids(&[Diagnostics, SystemProxy, Apps, Settings], accounts));
            }
            List::Account => ids.extend(self.ids(&[Exit, Devices, Files, Proxy], accounts)),
            List::Shared => ids.extend(self.ids(&[SystemProxy, Apps, Diagnostics, Settings], accounts)),
            List::One => {
                let all = [Status, Exit, Devices, Files, Proxy, Kill, Dns, Netcheck, SystemProxy, Settings];
                ids.extend(self.ids(&all, accounts));
            }
            List::All => {
                ids.extend(self.ids(&[Status], accounts));
                ids.extend(self.ids(&[Exit, Devices, Proxy, SystemProxy, Diagnostics, Settings], accounts));
            }
        }
        let wide = |id: &str| id == TailnetMap.id() || self == List::One && (id == Status.id() || id == Exit.id());
        ids.into_iter().map(|id| Entry { wide: wide(&id), id, rest: Map::new() }).collect()
    }
}

/// A tile as the file has it. This version may not know it.
#[derive(Clone, Debug, PartialEq)]
struct Entry {
    id: String,
    wide: bool,
    /// Everything else that it says.
    rest: Map<String, Value>,
}

impl Entry {
    fn read(value: &Value) -> Option<Entry> {
        let mut rest = value.as_object()?.clone();
        let Value::String(id) = rest.remove("id")? else { return None };
        let wide = match rest.remove("wide") {
            None => false,
            Some(wide) => wide.as_bool()?,
        };
        Some(Entry { id, wide, rest })
    }

    fn write(&self) -> Value {
        let mut all = self.rest.clone();
        all.insert("id".into(), self.id.clone().into());
        all.insert("wide".into(), self.wide.into());
        Value::Object(all)
    }
}

pub const MAX_COLUMNS: usize = 4;
/// What a layout is made of in the file.
const KEYS: [&str; 6] = ["tiles", "shared", "known", "columns", "order", "folded"];

/// The layout of one view.
#[derive(Clone, Debug, Default, PartialEq)]
pub struct Layout {
    /// `None` is the default.
    tiles: Option<Vec<Entry>>,
    shared: Option<Vec<Entry>>,
    /// The IDs of the kinds that there were when the tiles were saved. Only
    /// other ones are new, and not hidden by the user.
    known: Option<Vec<String>>,
    /// The most that there may be. 0 is as many as fit.
    pub columns: usize,
    /// The IDs of accounts. Some may be gone, and others are behind them.
    order: Vec<String>,
    folded: Vec<String>,
    /// Some of it could not be read.
    damaged: bool,
}

/// Null is none.
fn read_list<T>(value: &Value, damaged: &mut bool, read: impl Fn(&Value) -> Option<T>) -> Option<Vec<T>> {
    let Value::Array(all) = value else {
        *damaged |= !value.is_null();
        return None;
    };
    let found: Vec<T> = all.iter().filter_map(read).collect();
    *damaged |= found.len() < all.len();
    (!found.is_empty() || all.is_empty()).then_some(found)
}

fn same_once<T>(all: &mut Vec<T>, id: impl Fn(&T) -> &str) {
    let mut n = 0;
    while n < all.len() {
        let twice = all[..n].iter().any(|earlier| id(earlier) == id(&all[n]));
        if twice {
            all.remove(n);
        } else {
            n += 1;
        }
    }
}

/// One takes the place of the other, and those between them move up. So it
/// lands after the other one if it goes down, as on Android.
fn move_to<T>(all: &mut Vec<T>, from: impl Fn(&T) -> bool, to: impl Fn(&T) -> bool) {
    if let (Some(from), Some(to)) = (all.iter().position(from), all.iter().position(to)) {
        let one = all.remove(from);
        all.insert(to, one);
    }
}

impl Layout {
    pub fn read(home: &Value, view: HomeView) -> Layout {
        let value = &home[view.id()]; // null if it is not there
        let mut damaged = !value.is_null() && !value.is_object();
        let text = |value: &Value| value.as_str().map(str::to_owned);
        let mut tiles = |key: &str| {
            let mut list = read_list(&value[key], &mut damaged, Entry::read);
            list.iter_mut().for_each(|list| same_once(list, |entry| &entry.id));
            list
        };
        let (tiles, shared) = (tiles("tiles"), tiles("shared"));
        let known = read_list(&value["known"], &mut damaged, text);
        let order = read_list(&value["order"], &mut damaged, text).unwrap_or_default();
        let folded = read_list(&value["folded"], &mut damaged, text).unwrap_or_default();
        let columns = &value["columns"];
        damaged |= !columns.is_null() && !columns.is_number();
        let columns = columns.as_u64().and_then(|n| usize::try_from(n).ok()).filter(|n| *n <= MAX_COLUMNS);
        Layout { tiles, shared, known, columns: columns.unwrap_or(0), order, folded, damaged }
    }

    fn list(&self, list: List) -> &Option<Vec<Entry>> {
        if list == List::Shared { &self.shared } else { &self.tiles }
    }

    /// All of them, also those that cannot be shown here and now.
    fn entries(&self, list: List, accounts: &[&str]) -> Vec<Entry> {
        let default = list.default_entries(accounts);
        let Some(saved) = self.list(list) else { return default };
        let mut all = saved.clone();
        for (n, entry) in default.iter().enumerate() {
            let Some(tile) = list.tile(entry) else { continue };
            let is_new = self.known.as_ref().is_some_and(|known| !known.iter().any(|id| id == tile.kind.id()));
            if all.iter().any(|e| e.id == entry.id) || !(is_new || list.fixed(tile.kind)) {
                continue;
            }
            let before = default[..n].iter().rev().find_map(|d| all.iter().position(|e| e.id == d.id));
            all.insert(before.map_or(0, |at| at + 1), entry.clone());
        }
        all
    }

    /// What is on the page.
    pub fn shown(&self, list: List, accounts: &[&str]) -> Vec<Placed> {
        let here = |tile: &Placed| match &tile.account {
            Some(account) => accounts.contains(&account.as_str()),
            None => !matches!(list, List::Phone | List::One) || !tile.kind.of_account() || !accounts.is_empty(),
        };
        self.entries(list, accounts).iter().filter_map(|entry| list.tile(entry)).filter(here).collect()
    }

    /// What can be added.
    pub fn hidden(&self, list: List, accounts: &[&str]) -> Vec<Placed> {
        let entries = self.entries(list, accounts);
        let ids = list.ids(&Kind::ALL, accounts).into_iter().filter(|id| !entries.iter().any(|e| e.id == *id));
        ids.filter_map(|id| list.tile(&Entry { id, wide: false, rest: Map::new() })).collect()
    }

    /// The accounts in the user's order, the new ones last.
    pub fn order<'a>(&self, accounts: &[&'a str]) -> Vec<&'a str> {
        let mut all = accounts.to_vec();
        all.sort_by_key(|id| self.order.iter().position(|o| o == id).unwrap_or(usize::MAX));
        all
    }

    pub fn is_folded(&self, account: &str) -> bool {
        self.folded.iter().any(|id| id == account)
    }

    fn values(&self) -> [Value; 6] {
        let tiles = |list: &Option<Vec<Entry>>| match list {
            Some(list) => Value::Array(list.iter().map(Entry::write).collect()),
            None => Value::Null,
        };
        let known = json!(self.known);
        [tiles(&self.tiles), tiles(&self.shared), known, json!(self.columns), json!(self.order), json!(self.folded)]
    }
}

/// What the user can do with a layout. The texts are IDs of tiles or accounts.
#[derive(Clone, Debug, PartialEq)]
pub enum Change {
    /// The tile takes the place of the other one.
    Move(List, String, String),
    /// Between one cell and the whole row.
    Resize(List, String),
    Hide(List, String),
    /// At the end.
    Add(List, String),
    Columns(usize),
    /// The account takes the place of the other one.
    Account(String, String),
    /// Hides or shows the tiles of an account.
    Fold(String),
    /// Everything in this view.
    Reset,
}

fn change_tiles(list: List, tiles: &mut Vec<Entry>, change: &Change) {
    let kind = |id: &String| list.tile(&Entry { id: id.clone(), wide: false, rest: Map::new() }).map(|t| t.kind);
    match change {
        Change::Move(_, id, to) => move_to(tiles, |e| e.id == *id, |e| e.id == *to),
        Change::Resize(_, id) if kind(id).is_some_and(|kind| !list.always_wide(kind)) => {
            tiles.iter_mut().filter(|e| e.id == *id).for_each(|e| e.wide = !e.wide);
        }
        Change::Hide(_, id) if kind(id).is_some_and(|kind| !list.fixed(kind)) => tiles.retain(|e| e.id != *id),
        Change::Add(_, id) if !tiles.iter().any(|e| e.id == *id) => {
            let new = kind(id).map(|kind| Entry { id: id.clone(), wide: kind.starts_wide(), rest: Map::new() });
            tiles.extend(new);
        }
        _ => {}
    }
}

/// Does it in `home`. Returns what [`undo`] needs, or `None` if this changes
/// nothing. `accounts` are the IDs of all that there are.
pub fn change(home: &mut Value, view: HomeView, accounts: &[&str], change: &Change) -> Option<Value> {
    let before = home[view.id()].clone();
    let old = Layout::read(home, view);
    let mut new = old.clone();
    match change {
        Change::Reset => return reset(home, view).then_some(before),
        Change::Columns(columns) => new.columns = if *columns <= MAX_COLUMNS { *columns } else { 0 },
        Change::Fold(account) if old.is_folded(account) => new.folded.retain(|id| id != account),
        Change::Fold(account) => new.folded.push(account.clone()),
        Change::Account(account, to) => {
            let mut order = old.order.clone();
            order.extend(accounts.iter().map(|id| (*id).to_owned()));
            same_once(&mut order, String::as_str);
            let same = order.clone();
            move_to(&mut order, |id| id == account, |id| id == to);
            if order != same {
                new.order = order;
            }
        }
        Change::Move(list, ..) | Change::Resize(list, _) | Change::Hide(list, _) | Change::Add(list, _) => {
            let same = old.entries(*list, accounts);
            let mut tiles = same.clone();
            change_tiles(*list, &mut tiles, change);
            if !view.lists().contains(list) || tiles == same {
                return None;
            }
            // Both lists at once, because both use what is known.
            for other in view.lists() {
                let tiles = if other == list { tiles.clone() } else { old.entries(*other, accounts) };
                let place = if *other == List::Shared { &mut new.shared } else { &mut new.tiles };
                *place = Some(tiles);
            }
            let mut known = old.known.clone().unwrap_or_default();
            known.extend(Kind::ALL.iter().map(|kind| kind.id().to_owned()));
            same_once(&mut known, String::as_str);
            new.known = Some(known);
        }
    }
    if new == old {
        return None;
    }
    let value = part(home, view);
    if !value.is_object() {
        *value = json!({});
    }
    for (key, (old, new)) in KEYS.into_iter().zip(old.values().into_iter().zip(new.values())) {
        if old != new {
            value[key] = new;
        }
    }
    Some(before)
}

fn part(home: &mut Value, view: HomeView) -> &mut Value {
    if !home.is_object() {
        *home = json!({});
    }
    &mut home[view.id()]
}

/// Also replaces what could not be read. Saving only merges objects, so a key
/// that is not needed any more is null and not left out.
fn reset(home: &mut Value, view: HomeView) -> bool {
    let mut new = home.clone();
    match part(&mut new, view) {
        Value::Object(all) => {
            all.iter_mut().filter(|(key, _)| KEYS.contains(&key.as_str())).for_each(|(_, v)| *v = Value::Null);
        }
        value => *value = Value::Null,
    }
    if home.is_null() || (home.is_object() && home[view.id()] == new[view.id()]) {
        return false;
    }
    *home = new;
    true
}

/// Puts back what [`change`] returned.
pub fn undo(home: &mut Value, view: HomeView, mut before: Value) {
    let value = part(home, view);
    if let (Value::Object(now), Value::Object(before)) = (&*value, &mut before) {
        for key in now.keys() {
            before.entry(key).or_insert(Value::Null); // see `reset`
        }
    }
    *value = before;
}

/// Only [`set_view`] writes it, so a file without it has no choice of the user.
/// That is so too if the tiles of a view were arranged: they stay in the file
/// for when it is chosen. One that only a newer version knows is the default
/// here, and stays.
pub fn view(home: &Value) -> HomeView {
    home["view"].as_str().and_then(HomeView::from_id).unwrap_or_default()
}

pub fn set_view(home: &mut Value, view: HomeView) {
    if !home.is_object() {
        *home = json!({});
    }
    home["view"] = view.id().into();
}

/// Some of what this view needs could not be read. It stays in the file until
/// the user changes or resets just that.
pub fn damaged(home: &Value, shown: HomeView) -> bool {
    let whole = !home.is_null() && !home.is_object();
    let view = &home["view"];
    whole || !(view.is_null() || view.is_string()) || Layout::read(home, shown).damaged
}

/// How wide a tile must be, and the space between two.
pub fn cell(view: HomeView, narrow: bool) -> (f32, f32) {
    match view {
        HomeView::Phone => (170.0, 8.0),
        HomeView::Accounts => (150.0, 8.0),
        HomeView::One => (if narrow { 160.0 } else { 190.0 }, 12.0),
        HomeView::All => (170.0, 6.0),
    }
}

/// A tile is at least this wide when the user lets the page choose the number
/// of columns, and the page is not compact.
const AUTO_LEAST: f32 = 220.0;
/// And never more columns than this then.
const AUTO_MOST: usize = 6;

/// How many columns fit. `limit` is [`Layout::columns`]: 0 lets the width
/// decide, and a number that the user chose stays what it is, as long as the
/// tiles fit.
pub fn columns(view: HomeView, width: f32, limit: usize, narrow: bool) -> usize {
    let (least, gap) = cell(view, narrow);
    if limit == 0 && Class::of(width) >= Class::Regular {
        return design::columns(width, AUTO_LEAST, gap, AUTO_MOST);
    }
    let most = match (limit, view) {
        (0, HomeView::One) => 3,
        (0, _) => MAX_COLUMNS,
        (limit, _) => limit.min(MAX_COLUMNS),
    };
    (((width + gap) / (least + gap)) as usize).clamp(1, most)
}

/// Of the column counts from 2 up to `fit` the one that leaves the fewest
/// empty cells in the last row of `tiles`, and the greatest if several do.
/// A wide tile fills its row. For automatic columns, so that a lone tile
/// does not stay in the last row when one column more or less fills it.
pub fn even_columns(tiles: &[Placed], fit: usize) -> usize {
    let empty = |columns: usize| match rows(tiles, columns).last() {
        Some(row) if row.iter().all(|n| !tiles[*n].wide) => columns - row.len(),
        _ => 0,
    };
    (2..=fit).rev().min_by_key(|columns| empty(*columns)).unwrap_or(fit)
}

/// Where each of `columns` equal columns begins, and how wide it is. They
/// and the gaps between them take exactly `width`.
pub fn places(width: f32, columns: usize, gap: f32) -> Vec<(f32, f32)> {
    let each = design::column_width(width, columns, gap);
    (0..columns.max(1)).map(|n| (n as f32 * (each + gap), each)).collect()
}

/// The places of the tiles in each row. A wide one has a row of its own.
pub fn rows(tiles: &[Placed], columns: usize) -> Vec<Vec<usize>> {
    let mut rows: Vec<Vec<usize>> = Vec::new();
    let mut open = false;
    for (n, tile) in tiles.iter().enumerate() {
        match rows.last_mut() {
            Some(row) if open && !tile.wide => row.push(n),
            _ => rows.push(vec![n]),
        }
        open = !tile.wide && rows.last().is_some_and(|row| row.len() < columns);
    }
    rows
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Direction {
    Left,
    Right,
    Up,
    Down,
}

/// The tile that an arrow key leads to.
pub fn neighbour(rows: &[Vec<usize>], tile: usize, direction: Direction) -> Option<usize> {
    let row = rows.iter().position(|row| row.contains(&tile))?;
    let column = rows[row].iter().position(|n| *n == tile)?;
    let last = rows.last()?.last()?;
    let nearest = |row: &Vec<usize>| row.get(column).or(row.last()).copied();
    match direction {
        Direction::Left => tile.checked_sub(1),
        Direction::Right => Some(tile + 1).filter(|next| next <= last),
        Direction::Up => rows.get(row.checked_sub(1)?).and_then(nearest),
        Direction::Down => rows.get(row + 1).and_then(nearest),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    const TWO: [&str; 2] = ["a1", "a2"];

    fn ids(home: &Value, list: List, accounts: &[&str]) -> Vec<String> {
        let view = HomeView::ALL.into_iter().find(|view| view.lists().contains(&list)).unwrap();
        Layout::read(home, view).shown(list, accounts).into_iter().map(|tile| tile.id).collect()
    }

    fn hidden(home: &Value, view: HomeView, list: List) -> Vec<String> {
        Layout::read(home, view).hidden(list, &TWO).into_iter().map(|tile| tile.id).collect()
    }

    fn hide(list: List, id: &str) -> Change {
        Change::Hide(list, id.into())
    }

    #[test]
    fn the_defaults() {
        let home = Value::Null;
        assert_eq!(view(&home), HomeView::Phone);
        // Nothing that the button and the rows next to it say.
        let phone = [
            &["devices", "files", "proxy", "dns"][..],
            &["netcheck", "serve", "log", "managed", "tailnet-map"],
            &["diagnostics", "system-proxy", "apps", "settings"],
        ]
        .concat();
        assert_eq!(ids(&home, List::Phone, &TWO), phone);
        for id in ["status", "exit", "kill"] {
            assert!(hidden(&home, HomeView::Phone, List::Phone).contains(&id.to_owned()), "{id} can be added");
        }
        assert_eq!(ids(&home, List::Phone, &[]), phone[9..], "before there is an account");
        assert!(hidden(&home, HomeView::Phone, List::Phone).contains(&"send".to_owned()), "it can be added");
        assert_eq!(ids(&home, List::Account, &TWO), ["exit", "devices", "files", "proxy"]);
        assert_eq!(ids(&home, List::Shared, &TWO), ["system-proxy", "apps", "diagnostics", "settings"]);
        let one =
            ["status", "exit", "devices", "files", "proxy", "kill", "dns", "netcheck", "system-proxy", "settings"];
        assert_eq!(ids(&home, List::One, &TWO), one);
        let all = [
            "status@a1",
            "status@a2",
            "exit@a1",
            "devices@a1",
            "proxy@a1",
            "exit@a2",
            "devices@a2",
            "proxy@a2",
            "system-proxy",
            "diagnostics",
            "settings",
        ];
        assert_eq!(ids(&home, List::All, &TWO), all);
        let wide = |list| Layout::default().shown(list, &TWO).into_iter().filter(|t| t.wide).map(|t| t.id);
        assert_eq!(wide(List::One).collect::<Vec<_>>(), ["status", "exit"]);
        assert_eq!(wide(List::All).count(), 0);
        // Before there is an account, only the shared ones are left.
        assert_eq!(ids(&home, List::One, &[]), ["system-proxy", "settings"]);
        assert_eq!(ids(&home, List::All, &[]), ["system-proxy", "diagnostics", "settings"]);
        assert!(HomeView::ALL.iter().all(|view| !damaged(&home, *view)));
    }

    /// The last version had no [`HomeView::Phone`]. Its file only has a view if
    /// the user chose one, also the one that was the default.
    #[test]
    fn an_old_file_keeps_the_chosen_view_and_every_arrangement() {
        let arranged = json!({
            "accounts": {"tiles": [{"id": "proxy", "wide": true}, {"id": "exit"}], "order": ["a2"], "columns": 2},
            "one": {"tiles": [{"id": "kill"}, {"id": "status"}], "columns": 1},
            "all": {"tiles": [{"id": "devices@a2"}, {"id": "status@a1"}], "columns": 3},
        });
        let with = |chosen: &Value| {
            let mut home = arranged.clone();
            home["view"] = chosen.clone();
            home
        };
        let (unknown, broken) = (json!("carousel"), json!(7));
        for (home, expected, is_damaged) in [
            (Value::Null, HomeView::Phone, false),
            (json!({}), HomeView::Phone, false),
            (json!({"view": null}), HomeView::Phone, false),
            (arranged.clone(), HomeView::Phone, false),
            (with(&json!("accounts")), HomeView::Accounts, false),
            (with(&json!("one")), HomeView::One, false),
            (with(&json!("all")), HomeView::All, false),
            (with(&json!("phone")), HomeView::Phone, false),
            (with(&unknown), HomeView::Phone, false),
            (with(&broken), HomeView::Phone, true),
            (json!("accounts"), HomeView::Phone, true),
            (json!([1]), HomeView::Phone, true),
            (json!({"view": "one", "phone": 5}), HomeView::One, false),
            (json!({"phone": {"tiles": 5}, "accounts": 5}), HomeView::Phone, true),
        ] {
            assert_eq!((view(&home), damaged(&home, view(&home))), (expected, is_damaged), "{home}");
            assert!(!ids(&home, view(&home).lists()[0], &TWO).is_empty(), "{home}");
        }
        // Neither arranging the new view nor a choice changes another one.
        for chosen in [Value::Null, json!("accounts"), unknown, broken] {
            let mut home = with(&chosen);
            change(&mut home, HomeView::Phone, &TWO, &hide(List::Phone, "files")).unwrap();
            assert_eq!(home["view"], chosen, "arranging chooses no view");
            set_view(&mut home, HomeView::Phone);
            change(&mut home, HomeView::Phone, &TWO, &Change::Reset).unwrap();
            for view in [HomeView::Accounts, HomeView::One, HomeView::All] {
                set_view(&mut home, view);
                assert_eq!(home[view.id()], arranged[view.id()], "{chosen}");
                assert_eq!(Layout::read(&home, super::view(&home)), Layout::read(&arranged, view), "{chosen}");
            }
        }
        assert_eq!(HomeView::ALL.map(HomeView::id), ["phone", "accounts", "one", "all"], "they are in files");
    }

    #[test]
    fn the_table_has_every_kind_once() {
        for (n, (kind, id, _)) in TABLE.into_iter().enumerate() {
            assert_eq!((kind as usize, kind.id()), (n, id));
            assert_eq!(TABLE.iter().filter(|(_, other, _)| *other == id).count(), 1, "{id}");
        }
        assert_eq!(Kind::Scan as usize + 1, KINDS, "the last one");
    }

    /// What the last version saved, with the 14 kinds that it had.
    #[test]
    fn an_older_layout_keeps_its_order_and_gets_the_new_tiles_once() {
        let known: Vec<&str> = Kind::ALL[..14].iter().map(|kind| kind.id()).collect();
        let old = ["settings", "proxy", "devices"];
        let tiles = json!(old.map(|id| json!({"id": id, "wide": id == "proxy"})));
        let mut home = json!({"phone": {"tiles": tiles, "known": known}});
        let shown = ids(&home, List::Phone, &TWO);
        let kept: Vec<&str> = shown.iter().map(String::as_str).filter(|id| known.contains(id)).collect();
        assert_eq!(kept, old, "in their order, and what was hidden stays hidden");
        let new = ["log", "dns", "netcheck", "serve", "managed", "tailnet-map"];
        assert!(new.iter().all(|id| shown.iter().filter(|shown| shown == id).count() == 1), "{shown:?}");
        assert_eq!(shown.len(), old.len() + new.len(), "the others can be added");
        let all = Layout::read(&home, HomeView::Phone).shown(List::Phone, &TWO);
        let mut wide: Vec<&str> = all.iter().filter(|tile| tile.wide).map(|tile| tile.id.as_str()).collect();
        wide.sort_unstable();
        assert_eq!(wide, ["proxy", "tailnet-map"]);

        // Once they are hidden, they stay so.
        for id in new {
            change(&mut home, HomeView::Phone, &TWO, &hide(List::Phone, id)).unwrap();
        }
        assert_eq!(ids(&home, List::Phone, &TWO), old);
        // Nothing comes to a view without new defaults, or if it is not known
        // what there was.
        let mut home = json!({"one": {"tiles": [{"id": "kill"}], "known": known}, "phone": {"tiles": tiles}});
        assert_eq!(ids(&home, List::Phone, &TWO), old);
        // DNS and the network test are newer defaults of this view.
        let newer = ["dns", "netcheck"];
        assert!(
            ids(&home, List::One, &TWO).iter().all(|id| known.contains(&id.as_str()) || newer.contains(&id.as_str()))
        );
        change(&mut home, HomeView::One, &TWO, &Change::Add(List::One, "speed".into())).unwrap();
        let added = Layout::read(&home, HomeView::One).shown(List::One, &TWO).pop().unwrap();
        assert_eq!((added.kind, added.wide), (Kind::Speed, true), "a block on Android");
    }

    /// What is hidden can be added again, and every tile is in one of the two.
    #[test]
    fn every_tile_can_be_shown_or_added() {
        for view in HomeView::ALL {
            for list in view.lists() {
                let mut home = Value::Null;
                let all = list.ids(&Kind::ALL, &TWO).len();
                for id in ids(&home, *list, &TWO) {
                    change(&mut home, view, &TWO, &hide(*list, &id));
                }
                for tile in Layout::read(&home, view).shown(*list, &TWO) {
                    assert!(list.fixed(tile.kind), "{list:?}: {} is left", tile.id);
                }
                assert_eq!(ids(&home, *list, &TWO).len() + hidden(&home, view, *list).len(), all);
                for id in hidden(&home, view, *list) {
                    assert!(change(&mut home, view, &TWO, &Change::Add(*list, id.clone())).is_some());
                    assert_eq!(ids(&home, *list, &TWO).last(), Some(&id), "{list:?}");
                }
                assert_eq!(ids(&home, *list, &TWO).len(), all);
            }
        }
    }

    #[test]
    fn some_tiles_cannot_be_hidden() {
        for (view, list, fixed) in [
            (HomeView::Phone, List::Phone, &["settings"][..]),
            (HomeView::Accounts, List::Account, &["exit"]),
            (HomeView::Accounts, List::Shared, &["settings"]),
            (HomeView::One, List::One, &["status", "exit", "settings"]),
            (HomeView::All, List::All, &["status@a1", "status@a2", "settings"]),
        ] {
            let mut home = Value::Null;
            for id in fixed {
                assert_eq!(change(&mut home, view, &TWO, &hide(list, id)), None, "{list:?} {id}");
            }
            assert_eq!(home, Value::Null);
            // Also if somebody has edited the file.
            let home = json!({ view.id(): { "tiles": [], "shared": [], "known": Kind::ALL.map(Kind::id) } });
            let mut got = ids(&home, list, &TWO);
            got.sort();
            let mut fixed = fixed.to_vec();
            fixed.sort_unstable();
            assert_eq!(got, fixed, "{list:?}");
        }
        let mut home = Value::Null;
        assert!(change(&mut home, HomeView::All, &TWO, &hide(List::All, "exit@a1")).is_some());
        let resize = Change::Resize(List::One, "status".into());
        assert_eq!(change(&mut home, HomeView::One, &TWO, &resize), None, "it always has the row");
    }

    #[test]
    fn moves_like_on_android() {
        let mut home = Value::Null;
        let mut go = |id: &str, to: &str| {
            let change =
                change(&mut home, HomeView::Accounts, &TWO, &Change::Move(List::Account, id.into(), to.into()));
            (change.is_some(), ids(&home, List::Account, &TWO))
        };
        let order = |ids: [&str; 4]| ids.map(str::to_owned).to_vec();
        assert_eq!(go("exit", "files"), (true, order(["devices", "files", "exit", "proxy"])), "down: after it");
        assert_eq!(go("proxy", "devices"), (true, order(["proxy", "devices", "files", "exit"])), "up: before it");
        assert_eq!(go("proxy", "proxy"), (false, order(["proxy", "devices", "files", "exit"])));
        assert_eq!(go("proxy", "kill"), (false, order(["proxy", "devices", "files", "exit"])), "it is hidden");
        assert!(!go("", "proxy").0);
    }

    #[test]
    fn each_view_keeps_its_own_layout() {
        let mut home = Value::Null;
        for (n, view) in HomeView::ALL.into_iter().enumerate() {
            change(&mut home, view, &TWO, &Change::Columns(n + 1));
        }
        change(&mut home, HomeView::One, &TWO, &hide(List::One, "kill"));
        for (n, view) in HomeView::ALL.into_iter().enumerate() {
            set_view(&mut home, view);
            assert_eq!(super::view(&home), view);
            assert_eq!(Layout::read(&home, view).columns, n + 1);
        }
        assert!(hidden(&home, HomeView::One, List::One).contains(&"kill".to_owned()));
        assert_eq!(ids(&home, List::All, &TWO), ids(&Value::Null, List::All, &TWO));
        assert_eq!(change(&mut home, HomeView::One, &TWO, &hide(List::All, "proxy@a1")), None, "not its list");
    }

    #[test]
    fn a_change_that_changes_nothing_writes_nothing() {
        for view in HomeView::ALL {
            let mut home = Value::Null;
            for nothing in [
                Change::Reset,
                Change::Columns(0),
                Change::Columns(9),
                Change::Account("a1".into(), "a1".into()),
                Change::Move(view.lists()[0], "exit".into(), "exit".into()),
                Change::Add(view.lists()[0], "no such tile".into()),
            ] {
                assert_eq!(change(&mut home, view, &TWO, &nothing), None, "{view:?} {nothing:?}");
                assert_eq!(home, Value::Null, "{view:?} {nothing:?}");
            }
            change(&mut home, view, &TWO, &Change::Columns(2));
            let same = home.clone();
            assert_eq!(change(&mut home, view, &TWO, &Change::Columns(2)), None);
            assert_eq!(home, same);
        }
    }

    #[test]
    fn undo_puts_every_change_back() {
        let view = HomeView::Accounts;
        let start = json!({"accounts": {"columns": 2, "newer": [1]}, "view": "one", "more": true});
        let mut home = start.clone();
        let mut history = Vec::new();
        for step in [
            Change::Columns(3),
            hide(List::Account, "files"),
            Change::Resize(List::Shared, "apps".into()),
            Change::Account("a2".into(), "a1".into()),
            Change::Fold("a1".into()),
            Change::Reset,
            Change::Add(List::Account, "kill".into()),
        ] {
            let layout = Layout::read(&home, view);
            history.push((layout, change(&mut home, view, &TWO, &step).unwrap_or_else(|| panic!("{step:?}"))));
        }
        for (layout, before) in history.into_iter().rev() {
            undo(&mut home, view, before);
            assert_eq!(Layout::read(&home, view), layout);
        }
        // Saving does not remove keys, so those that are too many are null.
        let keys = home["accounts"].as_object_mut().unwrap();
        keys.retain(|_, value| !value.is_null());
        assert_eq!(home, start);
    }

    #[test]
    fn undo_before_the_first_change_is_the_default_again() {
        let mut home = Value::Null;
        let before = change(&mut home, HomeView::All, &TWO, &hide(List::All, "proxy@a1")).unwrap();
        undo(&mut home, HomeView::All, before);
        assert_eq!(home, json!({ "all": null }));
        assert_eq!(Layout::read(&home, HomeView::All), Layout::default());
        assert_eq!(change(&mut home, HomeView::All, &TWO, &Change::Reset), None);
    }

    #[test]
    fn keeps_what_a_newer_version_wrote() {
        let saved = json!({
            "view": "carousel",
            "accounts": {
                "tiles": [{"id": "newer", "wide": true, "colour": "red"}, {"id": "proxy", "icon": 7}, {"id": "exit"}],
                "shared": [{"id": "settings"}],
                "known": ["exit", "proxy", "settings", "newer", "devices", "files", "apps"],
                "spacing": 3,
            },
            "fourth": {"tiles": 1},
        });
        let mut home = saved.clone();
        assert_eq!(view(&home), HomeView::default());
        assert!(!damaged(&home, HomeView::Accounts));
        assert_eq!(ids(&home, List::Account, &TWO), ["proxy", "exit"]);
        change(&mut home, HomeView::Accounts, &TWO, &hide(List::Account, "proxy")).unwrap();
        let tiles = &home["accounts"]["tiles"];
        assert_eq!(tiles[0], json!({"id": "newer", "wide": true, "colour": "red"}));
        assert!(home["accounts"]["known"].as_array().unwrap().contains(&"newer".into()));
        for (path, value) in [("/view", "carousel".into()), ("/accounts/spacing", 3.into())] {
            assert_eq!(home.pointer(path), Some::<&Value>(&value));
        }
        assert_eq!(home["fourth"], saved["fourth"]);
        // Its tile for the proxy had something else, which a move keeps.
        let mut home = saved;
        let to_exit = Change::Move(List::Account, "proxy".into(), "exit".into());
        change(&mut home, HomeView::Accounts, &TWO, &to_exit).unwrap();
        assert_eq!(home["accounts"]["tiles"][2], json!({"id": "proxy", "icon": 7, "wide": false}));
    }

    /// The version that wrote this had no tiles for devices and for files.
    #[test]
    fn new_tiles_come_to_their_usual_place_and_hidden_ones_do_not() {
        let known = ["exit", "proxy", "kill", "settings", "system-proxy", "apps", "diagnostics"];
        let mut home = json!({"accounts": {
            "tiles": [{"id": "kill"}, {"id": "exit"}], "shared": [{"id": "settings"}, {"id": "apps"}], "known": known,
        }});
        assert_eq!(ids(&home, List::Account, &TWO), ["kill", "exit", "devices", "files"], "but not the proxy");
        assert_eq!(ids(&home, List::Shared, &TWO), ["settings", "apps"]);
        assert!(hidden(&home, HomeView::Accounts, List::Account).contains(&"send".to_owned()));
        // A change in the other list must not make them old.
        change(&mut home, HomeView::Accounts, &TWO, &hide(List::Shared, "apps")).unwrap();
        assert_eq!(ids(&home, List::Account, &TWO), ["kill", "exit", "devices", "files"]);
        change(&mut home, HomeView::Accounts, &TWO, &hide(List::Account, "devices")).unwrap();
        assert_eq!(ids(&home, List::Account, &TWO), ["kill", "exit", "files"]);

        // For every account, but only where the kind is new.
        let tiles = json!([{"id": "status@a1"}, {"id": "status@a2"}, {"id": "settings"}]);
        let all = json!({"all": {"tiles": tiles, "known": ["status", "settings", "exit", "proxy"]}});
        let shown = ids(&all, List::All, &TWO);
        assert!(shown.contains(&"devices@a1".into()) && shown.contains(&"devices@a2".into()), "{shown:?}");
        assert!(!shown.iter().any(|id| id.starts_with("exit@") || id.starts_with("proxy@")), "{shown:?}");
        assert_eq!(shown.first().map(String::as_str), Some("status@a1"));
        // Without knowing what was there, nothing appears by itself.
        let home = json!({"accounts": {"tiles": [{"id": "exit"}]}});
        assert_eq!(ids(&home, List::Account, &TWO), ["exit"]);
    }

    #[test]
    fn accounts_come_and_go() {
        let view = HomeView::All;
        let mut home = Value::Null;
        change(&mut home, view, &TWO, &hide(List::All, "proxy@a2")).unwrap();
        let before = ids(&home, List::All, &TWO);
        // A new one only gets its status, next to the others.
        let shown = ids(&home, List::All, &["a1", "a2", "a3"]);
        assert_eq!(shown[..3], ["status@a1", "status@a2", "status@a3"]);
        assert_eq!(shown.iter().filter(|id| id.ends_with("@a3")).count(), 1);
        // A change without an account keeps its tiles for when it is back.
        change(&mut home, view, &["a1"], &hide(List::All, "proxy@a1")).unwrap();
        assert!(ids(&home, List::All, &["a1"]).iter().all(|id| !id.ends_with("@a2")));
        let back: Vec<_> = before.into_iter().filter(|id| id != "proxy@a1").collect();
        assert_eq!(ids(&home, List::All, &TWO), back);
    }

    #[test]
    fn accounts_keep_their_order() {
        let view = HomeView::Accounts;
        let mut home = json!({"accounts": {"order": ["gone", "a2"], "folded": ["gone"]}});
        let order = |home: &Value| Layout::read(home, view).order(&["a1", "a2", "a3"]).join(" ");
        assert_eq!(order(&home), "a2 a1 a3");
        let to = Change::Account("a3".into(), "a2".into());
        change(&mut home, view, &["a1", "a2", "a3"], &to).unwrap();
        assert_eq!(order(&home), "a3 a2 a1");
        assert_eq!(home["accounts"]["order"][0], "gone");
        for folded in [true, false] {
            change(&mut home, view, &TWO, &Change::Fold("a1".into())).unwrap();
            let layout = Layout::read(&home, view);
            assert_eq!((layout.is_folded("a1"), layout.is_folded("gone")), (folded, true));
        }
        assert_eq!(home["accounts"]["tiles"], Value::Null, "the tiles are still the default");
    }

    #[test]
    fn what_cannot_be_read_is_the_default_until_it_is_changed() {
        let default = Layout::default();
        let broken = [
            json!(5),
            json!([]),
            json!("accounts"),
            json!({"accounts": 5}),
            json!({"accounts": {"tiles": "exit"}}),
            json!({"accounts": {"tiles": [1, null, {"wide": true}]}}),
            json!({"accounts": {"columns": "three"}}),
            json!({"accounts": {"known": {}, "order": 1, "folded": false}}),
            json!({"view": 7}),
        ];
        for saved in broken {
            assert!(damaged(&saved, HomeView::Accounts), "{saved}");
            let layout = Layout { damaged: false, ..Layout::read(&saved, HomeView::Accounts) };
            assert_eq!((layout, view(&saved)), (default.clone(), HomeView::default()), "{saved}");

            // Only what the user changes is replaced.
            let mut home = saved.clone();
            change(&mut home, HomeView::Accounts, &TWO, &Change::Fold("a1".into())).unwrap();
            assert!(Layout::read(&home, HomeView::Accounts).is_folded("a1"), "{saved}");
            for key in ["tiles", "columns", "known"] {
                let old = saved.pointer(&format!("/accounts/{key}")).cloned().unwrap_or_default();
                assert_eq!(home["accounts"][key], old, "{saved} {key}");
            }

            let mut home = saved.clone();
            change(&mut home, HomeView::Accounts, &TWO, &Change::Reset);
            set_view(&mut home, HomeView::Accounts);
            assert!(!damaged(&home, HomeView::Accounts), "{saved}: {home}");
        }
        // The rest of a list stays.
        let home = json!({"accounts": {"tiles": [{"id": "proxy"}, 5, {"id": "exit", "wide": "yes"}, {"id": "proxy"}]}});
        assert!(damaged(&home, HomeView::Accounts) && !damaged(&home, HomeView::One));
        let shown = ids(&home, List::Account, &TWO);
        assert!(shown.len() == 2 && shown.contains(&"proxy".to_owned()) && shown.contains(&"exit".to_owned()));
        // Too many columns are not damage: a newer version may have them.
        let home = json!({"one": {"columns": 6}});
        assert_eq!((damaged(&home, HomeView::One), Layout::read(&home, HomeView::One).columns), (false, 0));
    }

    #[test]
    fn the_last_row_of_automatic_columns_is_not_a_lone_tile() {
        let tile = |wide: bool| Placed { id: String::new(), kind: Kind::Status, account: None, wide };
        let many = |n: usize| (0..n).map(|_| tile(false)).collect::<Vec<_>>();
        assert_eq!(even_columns(&many(13), 3), 2, "13 tiles leave 2 cells empty in 3 columns and 1 in 2");
        assert_eq!(even_columns(&many(13), 4), 2, "and 3 in 4 columns");
        assert_eq!(even_columns(&many(4), 3), 2, "4 = 2 * 2");
        assert_eq!(even_columns(&many(6), 4), 3, "6 = 2 * 3 = 3 * 2: the greater");
        assert_eq!(even_columns(&many(8), 4), 4, "full rows of the greater count");
        assert_eq!(even_columns(&many(7), 6), 4, "one cell empty in 4 and in 2: the greater");
        assert_eq!(even_columns(&many(5), 1), 1, "there is nothing to choose");
        assert_eq!(even_columns(&[], 3), 3);
        let mut tiles = many(4);
        tiles.push(tile(true));
        assert_eq!(even_columns(&tiles, 3), 3, "the last row is a wide tile: nothing is empty");
    }

    #[test]
    fn as_many_columns_as_fit() {
        use HomeView::{Accounts, All, One, Phone};
        for (view, width, limit, narrow, expected) in [
            (Phone, 364.0, 0, false, 2),
            (Phone, 524.0, 0, true, 2),
            (Phone, 664.0, 0, false, 2),
            (Phone, 710.0, 0, false, 3),
            (Accounts, 500.0, 0, true, 3),
            (Accounts, 2000.0, 0, false, 6),
            (Accounts, 2000.0, 2, false, 2),
            (Accounts, 200.0, 4, true, 1),
            (One, 1000.0, 0, false, 4),
            (One, 1000.0, 4, false, 4),
            (One, 332.0, 0, true, 2),
            (All, 528.0, 0, true, 2),
            (All, 0.0, 0, true, 1),
            (All, -50.0, 3, true, 1),
            (All, 5000.0, 99, false, 4),
        ] {
            assert_eq!(columns(view, width, limit, narrow), expected, "{view:?} {width} {limit}");
        }
    }

    /// Whatever the width, the columns do not touch, stay inside, and end at
    /// the right edge, so that no part of a wide window stays empty.
    #[test]
    fn the_columns_use_the_whole_width_of_the_window() {
        for view in HomeView::ALL {
            let gap = cell(view, false).1;
            for (width, least) in [(560.0, 2), (900.0, 3), (1440.0, 5), (1920.0, 6)] {
                let n = columns(view, width, 0, false);
                assert!(n >= least, "{view:?} {width}: {n} columns");
                let places = places(width, n, gap);
                assert_eq!(places.len(), n);
                for pair in places.windows(2) {
                    let (before, after) = (pair[0], pair[1]);
                    assert!(before.0 + before.1 + gap <= after.0 + 0.01, "{view:?} {width}: {pair:?} overlap");
                }
                let (left, last) = (places[0].0, places[n - 1]);
                assert_eq!(left, 0.0);
                assert!(last.0 + last.1 <= width + 0.01, "{view:?} {width}: outside");
                assert!(width - (last.0 + last.1) <= gap, "{view:?} {width}: an empty right side");
                assert!(places.iter().all(|(_, each)| *each >= 200.0), "{view:?} {width}: {places:?}");
            }
        }
    }

    #[test]
    fn a_number_chosen_by_the_user_stays() {
        for view in HomeView::ALL {
            for width in [560.0, 900.0, 1440.0, 1920.0] {
                assert_eq!(columns(view, width, 2, false), 2, "{view:?} {width}");
                assert_eq!(columns(view, width, 3, false), 3.min(columns(view, width, 99, false)), "{view:?} {width}");
            }
        }
    }

    fn tiles(wide: &[bool]) -> Vec<Placed> {
        let tile = |wide: &bool| Placed { id: String::new(), kind: Kind::Exit, account: None, wide: *wide };
        wide.iter().map(tile).collect()
    }

    #[test]
    fn a_wide_tile_has_its_own_row() {
        let (w, n) = (true, false);
        assert_eq!(
            rows(&tiles(&[n, n, n, w, n, w, w, n, n]), 2),
            [vec![0, 1], vec![2], vec![3], vec![4], vec![5], vec![6], vec![7, 8]]
        );
        assert_eq!(rows(&tiles(&[n, n]), 1), [[0], [1]]);
        assert!(rows(&[], 3).is_empty());
    }

    #[test]
    fn the_arrows_go_to_the_nearest_tile() {
        use Direction::{Down, Left, Right, Up};
        let (w, n) = (true, false);
        let rows = rows(&tiles(&[n, n, n, w, n, n]), 3); // 0 1 2 | 3 | 4 5
        for (tile, direction, expected) in [
            (0, Left, None),
            (0, Right, Some(1)),
            (2, Right, Some(3)),
            (3, Left, Some(2)),
            (5, Right, None),
            (0, Up, None),
            (2, Down, Some(3)),
            (3, Up, Some(0)),
            (3, Down, Some(4)),
            (5, Up, Some(3)),
            (4, Down, None),
            (9, Left, None),
        ] {
            assert_eq!(neighbour(&rows, tile, direction), expected, "{tile} {direction:?}");
        }
    }
}
