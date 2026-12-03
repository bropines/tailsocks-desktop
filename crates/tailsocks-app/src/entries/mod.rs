//! What Windows can know of the app: who opens `tailsocks://` links, an item
//! in the context menu of files, and one in "Send to". Each is added and
//! removed only after a click, and only for this user: in
//! `HKEY_CURRENT_USER\Software\Classes` and in the user's folder for "Send
//! to". Nothing needs an administrator, and only one folder or key of our own
//! is written:
//!
//! - links: `tailsocks`;
//! - the menu: `*\shell\io.github.bropines.tailsocks-desktop`, which is only
//!   for files;
//! - "Send to": `TailSocks.lnk`.
//!
//! What the system has is always read back, and never what was clicked. An
//! entry is ours only if all of it is as we write it, apart from its name,
//! which is in the language of that time. It can also be of another copy of
//! TailSocks, whose program has another path. Anything else is of someone
//! else: it is shown, and never changed or removed.
//!
//! The menu starts one program for each file. Windows leaves the item out for
//! more than 15 files ("Document"), so that there are not too many of them.
//! "Send to" gives all of them to one program. Windows puts each name between
//! quotes, which no name on Windows can have. After `--send` and `--link` the
//! app takes nothing for an option.

use std::sync::{Arc, Mutex};

use crate::general::login_item::{self, Place};

#[cfg(windows)]
mod win;

/// Of our own programs, whatever folder they are in.
const PROGRAM: &str = "tailsocks-desktop.exe";

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Entry {
    Links,
    Menu,
    SendTo,
}

impl Entry {
    pub const ALL: [Entry; 3] = [Entry::Links, Entry::Menu, Entry::SendTo];

    /// Its key in the user's classes.
    fn root(self) -> Option<String> {
        match self {
            Entry::Links => Some("tailsocks".into()),
            Entry::Menu => Some(format!(r"*\shell\{}", crate::APP_ID)),
            Entry::SendTo => None,
        }
    }

    /// All that it has in the registry for a program: keys with their values.
    /// The first one says which program it is, so it is written first and
    /// removed last. `None` is a name that people see.
    fn values(self, root: &str, program: &str) -> Vec<(String, &'static str, Option<String>)> {
        let key = |rest: &str| if rest.is_empty() { root.to_owned() } else { format!(r"{root}\{rest}") };
        match self {
            Entry::Links => vec![
                (key(r"shell\open\command"), "", Some(self.command(program))),
                (key("DefaultIcon"), "", Some(format!("\"{program}\",0"))),
                (key(""), "", None),
                (key(""), "URL Protocol", Some(String::new())),
            ],
            Entry::Menu => vec![
                (key("command"), "", Some(self.command(program))),
                (key(""), "Icon", Some(format!("\"{program}\",0"))),
                (key(""), "MultiSelectModel", Some("Document".into())),
                (key(""), "", None),
            ],
            Entry::SendTo => vec![],
        }
    }

    fn ending(self) -> &'static str {
        match self {
            Entry::Links => " --link \"%1\"",
            Entry::Menu | Entry::SendTo => " --send \"%1\"",
        }
    }

    fn command(self, program: &str) -> String {
        format!("\"{program}\"{}", self.ending())
    }

    /// The program of a command that we would write.
    fn program(self, command: &str) -> Option<&str> {
        let program = command.strip_prefix('"')?.strip_suffix(self.ending())?.strip_suffix('"')?;
        is_ours(program).then_some(program)
    }
}

fn is_ours(program: &str) -> bool {
    let name = program.rsplit(['\\', '/']).next().unwrap_or_default();
    name.eq_ignore_ascii_case(PROGRAM) && is_safe(program)
}

/// Paths on Windows ignore the case, at least of these letters.
fn same(a: &str, b: &str) -> bool {
    a.eq_ignore_ascii_case(b)
}

/// Windows replaces `%1` in a command, and a path can have a `%`.
fn is_safe(program: &str) -> bool {
    !program.contains(['"', '%']) && !program.contains(char::is_control)
}

/// A value in the registry.
#[derive(Clone, Debug, PartialEq)]
pub enum Value {
    Text(String),
    /// Of any other type.
    Other,
}

#[derive(Clone, Debug, Default, PartialEq)]
pub struct Key {
    /// The default value has no name.
    pub values: Vec<(String, Value)>,
    /// The names of the keys in it.
    pub keys: Vec<String>,
}

#[derive(Clone, Debug, PartialEq)]
pub struct Shortcut {
    pub program: String,
    pub arguments: String,
}

/// Windows, or a fake one in the tests. Keys are in the user's classes.
pub trait System: Send + Sync {
    /// `None` if there is no such key.
    fn key(&self, key: &str) -> Result<Option<Key>, String>;
    /// Makes the key too.
    fn set(&self, key: &str, name: &str, text: &str) -> Result<(), String>;
    fn delete_value(&self, key: &str, name: &str) -> Result<(), String>;
    /// Only called for a key that was empty.
    fn delete_key(&self, key: &str) -> Result<(), String>;
    /// The default value of a key for all users of the computer.
    fn for_all_users(&self, key: &str) -> Result<Option<Value>, String>;
    /// What the user has chosen for our links in the settings of Windows.
    fn chosen_for_links(&self) -> Result<Option<String>, String>;
    /// `None` if there is no such file.
    fn shortcut(&self) -> Result<Option<Shortcut>, String>;
    fn make_shortcut(&self, shortcut: &Shortcut) -> Result<(), String>;
    fn remove_shortcut(&self) -> Result<(), String>;
}

/// What the system has.
#[derive(Clone, Debug, PartialEq)]
pub enum Found {
    Nothing,
    Ours,
    /// Ours, but something is missing, for example after an error.
    Part,
    /// Of another copy of TailSocks, with its program.
    Copy(String),
    /// Of something else: its command, or what is not as we write it.
    Other(String),
    /// It is ours, but the user has chosen something else in Windows.
    NotChosen(String),
}

impl Found {
    /// Whether it is there and starts this program.
    pub fn is_on(&self) -> bool {
        matches!(self, Found::Ours)
    }

    pub fn can_add(&self) -> bool {
        matches!(self, Found::Nothing | Found::Part | Found::Copy(_))
    }

    pub fn can_remove(&self) -> bool {
        matches!(self, Found::Ours | Found::Part | Found::Copy(_) | Found::NotChosen(_))
    }
}

/// The depth of our own keys. Below that nothing is looked at.
const DEEP: usize = 4;

/// Its methods are for another thread than the window's.
pub struct Entries {
    system: Box<dyn System>,
    program: String,
    /// Nothing else of a removal and an addition comes between.
    one: Mutex<()>,
}

/// By its key without our own one, and its name.
type Values = Vec<(String, String, Value)>;

impl Entries {
    #[cfg(windows)]
    pub fn real() -> Option<Entries> {
        let program = login_item::own_program().ok()?.into_os_string().into_string().ok()?;
        Some(Entries { system: Box::new(win::Windows), program, one: Mutex::default() })
    }

    #[cfg(not(windows))]
    pub fn real() -> Option<Entries> {
        None
    }

    pub fn pretended() -> Entries {
        Entries::fake(Pretended::default(), r"C:\TailSocks\tailsocks-desktop.exe")
    }

    pub fn fake(system: impl System + 'static, program: &str) -> Entries {
        Entries { system: Box::new(system), program: program.into(), one: Mutex::default() }
    }

    pub fn program(&self) -> &str {
        &self.program
    }

    pub fn place(&self) -> Option<Place> {
        login_item::place_of(self.program.as_ref())
    }

    pub fn find(&self, entry: Entry) -> Result<Found, String> {
        let Some(root) = entry.root() else { return Ok(self.shortcut()?.unwrap_or(Found::Nothing)) };
        let mut all = Values::new();
        if !self.read(&root, 0, &mut all)? {
            // One for all users would be hidden by ours.
            let command = &entry.values(&root, "")[0].0;
            let other = self.system.for_all_users(command)?;
            return Ok(other.map_or(Found::Nothing, |value| Found::Other(text(&value))));
        }
        let found = self.judge(entry, &root, &all);
        if entry == Entry::Links && found == Found::Ours {
            // Windows also writes ours there, when the user chooses it.
            let chosen = self.system.chosen_for_links()?.filter(|chosen| !same(chosen, &root));
            return Ok(chosen.map_or(found, Found::NotChosen));
        }
        Ok(found)
    }

    /// All values below a key. `false` if there is no such key. An empty key
    /// has no values.
    fn read(&self, key: &str, depth: usize, all: &mut Values) -> Result<bool, String> {
        let Some(found) = self.system.key(key)? else { return Ok(false) };
        all.extend(found.values.into_iter().map(|(name, value)| (key.to_owned(), name, value)));
        for name in found.keys {
            let below = format!(r"{key}\{name}");
            if depth < DEEP {
                self.read(&below, depth + 1, all)?;
            } else {
                all.push((below, String::new(), Value::Other)); // we have none there
            }
        }
        Ok(true)
    }

    fn judge(&self, entry: Entry, root: &str, all: &Values) -> Found {
        let command_key = &entry.values(root, "")[0].0;
        let command = all.iter().find(|(key, name, _)| same(key, command_key) && name.is_empty());
        let program = match command.map(|(_, _, value)| value) {
            None => self.program.as_str(),
            Some(Value::Text(command)) => match entry.program(command) {
                Some(program) => program,
                None => return Found::Other(command.clone()),
            },
            Some(Value::Other) => return Found::Other(text(&Value::Other)),
        };
        let wanted = entry.values(root, program);
        for (key, name, value) in all {
            let want = wanted.iter().find(|(k, n, _)| same(k, key) && same(n, name));
            let fits = match (want, value) {
                (Some((_, _, None)), Value::Text(_)) => true,
                (Some((_, _, Some(want))), Value::Text(value)) => want == value,
                _ => false,
            };
            if !fits {
                return Found::Other(format!("{key}: {name} = {}", text(value)));
            }
        }
        if !same(program, &self.program) {
            Found::Copy(program.to_owned())
        } else if all.len() < wanted.len() {
            Found::Part
        } else {
            Found::Ours
        }
    }

    fn shortcut(&self) -> Result<Option<Found>, String> {
        Ok(self.system.shortcut()?.map(|Shortcut { program, arguments }| {
            if arguments != "--send" || !is_ours(&program) {
                Found::Other(format!("{program} {arguments}").trim_end().to_owned())
            } else if same(&program, &self.program) {
                Found::Ours
            } else {
                Found::Copy(program)
            }
        }))
    }

    /// Adds or removes it, only after the user's click, and returns what the
    /// system has then. `name` is for the menu. `seen` is what the user saw
    /// when they decided. If it is something else now, nothing is changed.
    pub fn set(&self, entry: Entry, on: bool, name: &str, seen: &Found) -> Result<Found, String> {
        let _one = self.one.lock().unwrap_or_else(|e| e.into_inner());
        let now = self.find(entry)?;
        if now != *seen || !(if on { now.can_add() } else { now.can_remove() }) {
            return Err(format!("nothing was changed, because the entry is another one now: {now:?}"));
        }
        if on && !is_safe(&self.program) {
            return Err(format!(
                "the path of the program has a character that is not possible there: {}",
                self.program
            ));
        }
        match (entry.root(), on) {
            (None, true) => {
                let shortcut = Shortcut { program: self.program.clone(), arguments: "--send".into() };
                self.system.make_shortcut(&shortcut)?;
            }
            (None, false) => self.system.remove_shortcut()?,
            (Some(root), true) => {
                // Half of each would be nobody's after an error.
                if let Found::Copy(_) = now {
                    self.remove(&entry.values(&root, ""), &root)?;
                }
                for (key, value, text) in entry.values(&root, &self.program) {
                    self.system.set(&key, value, text.as_deref().unwrap_or(name))?;
                }
            }
            (Some(root), false) => self.remove(&entry.values(&root, ""), &root)?,
        }
        self.find(entry)
    }

    /// Removes our values, and then each of our keys that is empty. What
    /// someone else has added in the meantime stays, with the keys above it.
    fn remove(&self, values: &[(String, &str, Option<String>)], root: &str) -> Result<(), String> {
        for (key, name, _) in values.iter().rev() {
            let there = self.system.key(key)?.is_some_and(|key| key.values.iter().any(|(n, _)| same(n, name)));
            if there {
                self.system.delete_value(key, name)?;
            }
        }
        // The keys of the values and those above them, the longest ones first.
        let mut keys: Vec<&str> = Vec::new();
        for (key, _, _) in values {
            let mut key = key.as_str();
            while key.len() >= root.len() {
                keys.push(key);
                key = key.rsplit_once('\\').map_or("", |(above, _)| above);
            }
        }
        keys.sort_by_key(|key| std::cmp::Reverse(key.len()));
        keys.dedup();
        for key in keys {
            if self.system.key(key)? == Some(Key::default()) {
                self.system.delete_key(key)?;
            }
        }
        Ok(())
    }
}

/// For the window. Others can write anything there.
fn text(value: &Value) -> String {
    match value {
        Value::Text(text) => text.clone(),
        Value::Other => "?".into(),
    }
}

/// Keeps everything in memory.
#[derive(Clone, Default)]
pub struct Pretended(Arc<Mutex<Memory>>);

#[derive(Default)]
struct Memory {
    /// Keys without their values too.
    keys: Vec<(String, Vec<(String, Value)>)>,
    for_all: Option<Value>,
    chosen: Option<String>,
    shortcut: Option<Shortcut>,
    /// How many changes work before one fails. `None` is all.
    works: Option<usize>,
}

impl Memory {
    fn change(&mut self) -> Result<(), String> {
        match &mut self.works {
            Some(0) => return Err("access denied".into()),
            Some(left) => *left -= 1,
            None => {}
        }
        Ok(())
    }

    fn at(&mut self, key: &str) -> Option<&mut Vec<(String, Value)>> {
        self.keys.iter_mut().find(|(k, _)| same(k, key)).map(|(_, values)| values)
    }

    /// With all keys above it, as Windows does.
    fn make(&mut self, key: &str) {
        for end in key.match_indices('\\').map(|(end, _)| end).chain([key.len()]) {
            if self.at(&key[..end]).is_none() {
                self.keys.push((key[..end].to_owned(), Vec::new()));
            }
        }
    }
}

impl System for Pretended {
    fn key(&self, key: &str) -> Result<Option<Key>, String> {
        let mut memory = self.0.lock().unwrap();
        let Some(values) = memory.at(key).map(|values| values.clone()) else { return Ok(None) };
        let below = |(k, _): &(String, _)| {
            let rest = k.get(key.len()..)?.strip_prefix('\\')?;
            (same(&k[..key.len()], key) && !rest.contains('\\')).then(|| rest.to_owned())
        };
        Ok(Some(Key { values, keys: memory.keys.iter().filter_map(below).collect() }))
    }

    fn set(&self, key: &str, name: &str, text: &str) -> Result<(), String> {
        let mut memory = self.0.lock().unwrap();
        memory.change()?;
        memory.make(key);
        let values = memory.at(key).expect("it was made");
        values.retain(|(n, _)| !same(n, name));
        values.push((name.into(), Value::Text(text.into())));
        Ok(())
    }

    fn delete_value(&self, key: &str, name: &str) -> Result<(), String> {
        let mut memory = self.0.lock().unwrap();
        memory.change()?;
        memory.at(key).ok_or("no such key")?.retain(|(n, _)| !same(n, name));
        Ok(())
    }

    fn delete_key(&self, key: &str) -> Result<(), String> {
        let mut memory = self.0.lock().unwrap();
        memory.change()?;
        memory.keys.retain(|(k, _)| !same(k, key));
        Ok(())
    }

    fn for_all_users(&self, _: &str) -> Result<Option<Value>, String> {
        Ok(self.0.lock().unwrap().for_all.clone())
    }

    fn chosen_for_links(&self) -> Result<Option<String>, String> {
        Ok(self.0.lock().unwrap().chosen.clone())
    }

    fn shortcut(&self) -> Result<Option<Shortcut>, String> {
        Ok(self.0.lock().unwrap().shortcut.clone())
    }

    fn make_shortcut(&self, shortcut: &Shortcut) -> Result<(), String> {
        let mut memory = self.0.lock().unwrap();
        memory.change()?;
        memory.shortcut = Some(shortcut.clone());
        Ok(())
    }

    fn remove_shortcut(&self) -> Result<(), String> {
        let mut memory = self.0.lock().unwrap();
        memory.change()?;
        memory.shortcut = None;
        Ok(())
    }
}

#[cfg(test)]
pub mod tests {
    use super::*;

    pub const OWN: &str = r"C:\My Programs\Загрузки\tailsocks-desktop.exe";
    const OLD: &str = r"D:\old\TailSocks-Desktop.exe";

    /// A registry in which others have something too.
    fn system() -> Pretended {
        let system = Pretended::default();
        for (key, name) in [(r"*\shell\other\command", ""), (r"*\shellex", "a"), ("http", "URL Protocol")] {
            system.set(key, name, "theirs").unwrap();
        }
        system
    }

    /// Without the order.
    fn all(system: &Pretended) -> Vec<(String, Vec<(String, Value)>)> {
        let mut all = system.0.lock().unwrap().keys.clone();
        all.iter_mut().for_each(|(_, values)| values.sort_by(|a, b| a.0.cmp(&b.0)));
        all.sort_by(|a, b| a.0.cmp(&b.0));
        all
    }

    fn value(system: &Pretended, key: &str, name: &str) -> Option<Value> {
        let key = system.key(key).unwrap()?;
        key.values.into_iter().find(|(n, _)| n == name).map(|(_, value)| value)
    }

    fn add(entries: &Entries, entry: Entry) -> Result<Found, String> {
        entries.set(entry, true, "Send", &entries.find(entry).unwrap())
    }

    #[test]
    fn exactly_our_entries_are_added_and_removed() {
        let system = system();
        let (before, entries) = (all(&system), Entries::fake(system.clone(), OWN));
        for entry in Entry::ALL {
            assert_eq!(entries.find(entry), Ok(Found::Nothing), "{entry:?}");
            assert_eq!((all(&system), system.shortcut()), (before.clone(), Ok(None)), "looking changes nothing");
            assert_eq!(add(&entries, entry), Ok(Found::Ours));
            let of_others = |(key, _): &(String, _)| before.iter().any(|(k, _)| k == key);
            let theirs: Vec<_> = all(&system).into_iter().filter(of_others).collect();
            assert_eq!(theirs, before, "{entry:?}");
            assert_eq!(entries.set(entry, false, "", &Found::Ours), Ok(Found::Nothing));
            assert_eq!((all(&system), system.shortcut()), (before.clone(), Ok(None)), "{entry:?}");
        }
    }

    /// Each argument stays one: the path has spaces, and links can have them.
    #[test]
    fn the_commands_have_the_exact_path_and_one_argument() {
        let system = system();
        let entries = Entries::fake(system.clone(), OWN);
        Entry::ALL.iter().for_each(|entry| drop(add(&entries, *entry).unwrap()));
        let command = |option: &str| Some(Value::Text(format!("\"{OWN}\" {option} \"%1\"")));
        let menu = r"*\shell\io.github.bropines.tailsocks-desktop";
        assert_eq!(value(&system, &format!(r"{menu}\command"), ""), command("--send"));
        assert_eq!(value(&system, r"tailsocks\shell\open\command", ""), command("--link"));
        assert_eq!(value(&system, "tailsocks", "URL Protocol"), Some(Value::Text(String::new())));
        assert_eq!(value(&system, menu, "MultiSelectModel"), Some(Value::Text("Document".into())));
        assert_eq!(value(&system, menu, ""), Some(Value::Text("Send".into())));
        let shortcut = Shortcut { program: OWN.into(), arguments: "--send".into() };
        assert_eq!(system.shortcut(), Ok(Some(shortcut)));

        for program in [r"C:\100%1\tailsocks-desktop.exe", "C:\\a\"b\\tailsocks-desktop.exe"] {
            let system = self::system();
            let (before, entries) = (all(&system), Entries::fake(system.clone(), program));
            for entry in Entry::ALL {
                assert!(add(&entries, entry).unwrap_err().contains("character"), "{program}");
            }
            assert_eq!((all(&system), system.shortcut()), (before, Ok(None)));
        }
    }

    /// Also if it has our key, and if only a part of it is not ours.
    #[test]
    fn entries_of_others_are_never_changed() {
        let menu = r"*\shell\io.github.bropines.tailsocks-desktop";
        let full = |entry: Entry| {
            let system = system();
            add(&Entries::fake(system.clone(), OWN), entry).unwrap();
            system
        };
        let changed = |entry, key: &str, name: &str, text: &str| {
            let system = full(entry);
            system.set(key, name, text).unwrap();
            (entry, system)
        };
        let links = r"tailsocks\shell\open\command";
        let cases = [
            changed(Entry::Links, links, "", r#""C:\other.exe" "%1""#),
            changed(Entry::Links, links, "", r#""C:\tailsocks-desktop.exe" --send "%1""#),
            changed(Entry::Links, links, "", r#""C:\evil.exe" "C:\tailsocks-desktop.exe" --link "%1""#),
            changed(Entry::Links, links, "", r#"C:\tailsocks-desktop.exe --link "%1""#),
            changed(Entry::Links, links, "DelegateExecute", "{12345678}"),
            changed(Entry::Links, "tailsocks", "AppUserModelId", "other"),
            changed(Entry::Links, r"tailsocks\shell\other\command", "", "other"),
            changed(Entry::Links, r"tailsocks\DefaultIcon", "", "other"),
            changed(Entry::Links, r"tailsocks\a\b\c\d\e\f", "", "other"),
            changed(Entry::Menu, menu, "Extended", ""),
            changed(Entry::Menu, &format!(r"{menu}\command"), "", "cmd.exe /c %1"),
        ];
        for (n, (entry, system)) in cases.into_iter().enumerate() {
            let (before, entries) = (all(&system), Entries::fake(system.clone(), OWN));
            let found = entries.find(entry).unwrap();
            assert!(matches!(found, Found::Other(_)) && !found.is_on(), "{n}: {found:?}");
            for on in [true, false] {
                assert!(entries.set(entry, on, "Send", &found).is_err(), "{n}");
            }
            assert_eq!(all(&system), before, "{n}");
        }

        let system = full(Entry::Menu);
        system.0.lock().unwrap().at(menu).unwrap()[0].1 = Value::Other;
        assert!(matches!(Entries::fake(system, OWN).find(Entry::Menu), Ok(Found::Other(_))), "another type");

        let system = self::system();
        for (program, arguments) in [(r"C:\other.exe", "--send"), (OWN, "--demo --send"), (OWN, "")] {
            let shortcut = Shortcut { program: program.into(), arguments: arguments.into() };
            system.make_shortcut(&shortcut).unwrap();
            let entries = Entries::fake(system.clone(), OWN);
            let found = entries.find(Entry::SendTo).unwrap();
            assert!(matches!(found, Found::Other(_)), "{found:?}");
            assert!([true, false].iter().all(|on| entries.set(Entry::SendTo, *on, "", &found).is_err()));
            assert_eq!(system.shortcut(), Ok(Some(shortcut)));
        }
    }

    /// Someone adds it after we have looked.
    #[test]
    fn what_others_add_during_a_removal_stays() {
        let system = system();
        let entries = Entries::fake(system.clone(), OWN);
        add(&entries, Entry::Links).unwrap();
        system.set(r"tailsocks\shell\other", "", "theirs").unwrap();
        system.set("tailsocks", "theirs", "x").unwrap();
        let root = Entry::Links.root().unwrap();
        entries.remove(&Entry::Links.values(&root, ""), &root).unwrap();
        let theirs = Some(Value::Text("theirs".into()));
        assert_eq!(value(&system, r"tailsocks\shell\other", ""), theirs);
        assert_eq!(value(&system, "tailsocks", "theirs"), Some(Value::Text("x".into())));
        assert_eq!(system.key(r"tailsocks\shell\open"), Ok(None));
    }

    /// Ours would win over it, so nothing is added.
    #[test]
    fn an_entry_for_all_users_is_not_hidden() {
        let system = system();
        system.0.lock().unwrap().for_all = Some(Value::Text("other.exe".into()));
        let (before, entries) = (all(&system), Entries::fake(system.clone(), OWN));
        let found = entries.find(Entry::Links).unwrap();
        assert_eq!(found, Found::Other("other.exe".into()));
        assert!(entries.set(Entry::Links, true, "", &found).is_err());
        assert_eq!(all(&system), before);
    }

    #[test]
    fn it_is_only_on_if_windows_uses_it() {
        let system = system();
        let entries = Entries::fake(system.clone(), OWN);
        add(&entries, Entry::Links).unwrap();
        system.0.lock().unwrap().chosen = Some("TailSocks".into());
        assert_eq!(entries.find(Entry::Links), Ok(Found::Ours), "the key of ours, which ignores the case");
        system.0.lock().unwrap().chosen = Some("OtherApp".into());
        let found = entries.find(Entry::Links).unwrap();
        assert!(found == Found::NotChosen("OtherApp".into()) && !found.is_on() && found.can_remove());
        assert_eq!(entries.set(Entry::Links, false, "", &found), Ok(Found::Nothing));
    }

    #[test]
    fn another_copy_is_replaced_or_removed_only_as_it_was_seen() {
        for entry in Entry::ALL {
            let system = system();
            let (old, new) = (Entries::fake(system.clone(), OLD), Entries::fake(system.clone(), OWN));
            add(&old, entry).unwrap();
            let copy = Found::Copy(OLD.into());
            assert_eq!(new.find(entry), Ok(copy.clone()));
            for wrong in [Found::Nothing, Found::Ours, Found::Copy("C:\\tailsocks-desktop.exe".into())] {
                assert!(new.set(entry, true, "", &wrong).unwrap_err().contains("nothing was changed"));
            }
            assert_eq!(old.find(entry), Ok(Found::Ours));
            assert_eq!(new.set(entry, true, "Send", &copy), Ok(Found::Ours));
            assert_eq!(old.find(entry), Ok(Found::Copy(OWN.into())));
            assert_eq!(old.set(entry, false, "", &Found::Copy(OWN.into())), Ok(Found::Nothing));
        }
        let case = Entries::fake(system(), &OWN.replace("Programs", "PROGRAMS"));
        add(&case, Entry::Menu).unwrap();
        assert_eq!(case.find(Entry::Menu), Ok(Found::Ours));
    }

    /// Wherever it fails, what is there can be repaired and removed.
    #[test]
    fn a_failure_leaves_nothing_that_cannot_be_removed() {
        for entry in [Entry::Links, Entry::Menu] {
            for works in 0..4 {
                for repair in [true, false] {
                    let system = system();
                    let (before, entries) = (all(&system), Entries::fake(system.clone(), OWN));
                    system.0.lock().unwrap().works = Some(works);
                    assert_eq!(add(&entries, entry), Err("access denied".into()));
                    system.0.lock().unwrap().works = None;
                    let found = entries.find(entry).unwrap();
                    let wanted = if works == 0 { Found::Nothing } else { Found::Part };
                    assert_eq!(found, wanted, "{entry:?} {works}");
                    if repair {
                        assert_eq!(add(&entries, entry), Ok(Found::Ours));
                    }
                    let found = entries.find(entry).unwrap();
                    if found != Found::Nothing {
                        assert_eq!(entries.set(entry, false, "", &found), Ok(Found::Nothing));
                    }
                    assert_eq!(all(&system), before, "{entry:?} {works} {repair}");
                }
            }
            for works in 0..12 {
                let system = system();
                let (before, entries) = (all(&system), Entries::fake(system.clone(), OWN));
                add(&Entries::fake(system.clone(), OLD), entry).unwrap();
                system.0.lock().unwrap().works = Some(works);
                let _ = add(&entries, entry);
                system.0.lock().unwrap().works = None;
                let left = entries.find(entry).unwrap();
                assert!(!matches!(left, Found::Other(_)), "{entry:?} {works}: {left:?}");
                if left != Found::Nothing {
                    assert_eq!(entries.set(entry, false, "", &left), Ok(Found::Nothing));
                }
                assert_eq!(all(&system), before, "{entry:?} {works}, from another copy");
            }
            for works in 0..8 {
                let system = system();
                let (before, entries) = (all(&system), Entries::fake(system.clone(), OWN));
                add(&entries, entry).unwrap();
                system.0.lock().unwrap().works = Some(works);
                let removed = entries.set(entry, false, "", &Found::Ours);
                system.0.lock().unwrap().works = None;
                if removed.is_err() {
                    let left = entries.find(entry).unwrap();
                    assert!(left.can_remove(), "{entry:?} {works}: {left:?}");
                    assert_eq!(entries.set(entry, false, "", &left), Ok(Found::Nothing));
                }
                assert_eq!(all(&system), before, "{entry:?} {works}");
            }
        }
    }
}
