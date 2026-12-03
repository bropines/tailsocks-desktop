//! Turning the system's proxy on for an account, and putting the old settings
//! back. Both happen only after the user's click.
//!
//! Before anything changes, the old and the new settings are written to a file
//! and synced. So after a crash at any moment they can be put back. A setting
//! that is neither the old nor the new one was changed by somebody else. It is
//! never overwritten, only shown. Nothing can stop others from a change in the
//! moment between our look and our change.
//!
//! The settings are kept in groups that belong together, such as the address
//! of a proxy and whether it is on. A group is put back as a whole or not at
//! all.
//!
//! What can have a password is never read: no PAC address, for example. With a
//! proxy that has one, nothing is turned on, because the password could not be
//! put back. Errors and logs have no settings.
//!
//! There is one set of settings per user, so this is only for the default data
//! folder. Nothing would ever put them back from the file in another one.

use std::fs;
use std::io::{ErrorKind, Write};
use std::net::SocketAddr;
use std::path::{Path, PathBuf};
use std::sync::Mutex;

use serde::{Deserialize, Serialize};

pub use super::system_proxy_os::system;

/// Which proxy of the account the system gets: SOCKS5 first, HTTP when the
/// proxies have a password (see proxy_pick). Some programs ignore the system's
/// SOCKS setting.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Proxy {
    Http(SocketAddr),
    Socks(SocketAddr),
}

impl Proxy {
    pub fn addr(self) -> SocketAddr {
        match self {
            Proxy::Http(a) | Proxy::Socks(a) => a,
        }
    }
}

/// Settings that belong together, in the order of the system's code.
#[derive(Clone, Debug, PartialEq, Deserialize, Serialize)]
pub struct Group {
    /// The network service on macOS, or "KDE". The other systems have one group
    /// without a name.
    pub name: String,
    /// Names and values, as the system's code reads and writes them.
    pub values: Vec<(String, String)>,
}

/// What the system has.
#[derive(Clone, Debug, PartialEq)]
pub struct Found {
    pub group: Group,
    /// The system can use it now. Only then is it changed.
    pub active: bool,
    /// Its proxy has a password, which could not be put back.
    pub password: bool,
}

/// The settings of the system. Tests and demos have pretended ones.
pub trait Os: Send + Sync {
    fn read(&self) -> Result<Vec<Found>, String>;
    /// What `old` becomes if `proxy` is the proxy for everything.
    fn wanted(&self, old: &Group, proxy: Proxy) -> Group;
    /// Changes only what differs. `now` is what [`Os::read`] has just found.
    fn write(&self, now: &Group, new: &Group) -> Result<(), String>;
    /// Why nothing can be turned on here, if it can't. What was turned on
    /// before can still be put back.
    fn can_turn_on(&self) -> Result<(), String> {
        Ok(())
    }
    /// Which settings are changed, for the question before that. It asks
    /// nobody.
    fn settings(&self) -> &'static str {
        std::env::consts::OS
    }
}

#[derive(Clone, Debug, PartialEq, Deserialize, Serialize)]
struct Change {
    old: Group,
    new: Group,
}

/// What must be put back.
#[derive(Clone, Debug, PartialEq, Deserialize, Serialize)]
struct Record {
    version: u32,
    /// The ID of the account.
    account: String,
    proxy: SocketAddr,
    /// `proxy` is a SOCKS5 proxy. A record from before this has an HTTP one.
    #[serde(default)]
    socks: bool,
    changes: Vec<Change>,
}

const VERSION: u32 = 1;
const FILE: &str = "system-proxy.json";

/// How a group is now, next to what we have written.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Now {
    Ours,
    /// Only a part is ours, and the rest is old: we were interrupted.
    Partly,
    Old,
    /// Somebody else has changed it.
    Changed,
    /// The group is not there, for example a removed network service, or one
    /// of another network location.
    Missing,
}

#[derive(Clone, Debug, PartialEq)]
pub struct Looked {
    /// The name of each group, how it is, and what it has if it was changed.
    pub groups: Vec<(String, Now, String)>,
}

impl Looked {
    pub fn all(&self, now: Now) -> bool {
        self.groups.iter().all(|(_, n, _)| *n == now)
    }

    pub fn any(&self, now: Now) -> bool {
        self.groups.iter().any(|(_, n, _)| *n == now)
    }
}

/// Why something was not done.
#[derive(Clone, Debug, PartialEq)]
pub enum Problem {
    /// Another app with this data folder runs.
    NotFirst,
    /// It must be turned off first.
    AlreadyOn,
    /// The system already uses this proxy, and there are no older settings to
    /// go back to.
    AlreadyThere,
    /// Its proxy has a password. With the name of the group.
    Password(String),
    /// There is nothing that could be changed.
    NoNetwork,
    /// The record cannot be read. With the reason and the file's name.
    Broken(String),
    /// The system did not take the settings, although it reported no error.
    NotTaken,
    Failed(String),
    /// It failed, and not everything could be put back.
    LeftHalf(Box<Problem>),
}

/// Its methods, except [`SystemProxy::account`], may take long, so they are
/// for another thread than the window's.
pub struct SystemProxy {
    os: Box<dyn Os>,
    /// `None` keeps the record only in memory.
    file: Option<PathBuf>,
    /// Only the first app with this data folder changes something.
    first: bool,
    /// One operation at a time.
    op: Mutex<()>,
    /// What the file says.
    record: Mutex<Result<Option<Record>, String>>,
}

impl SystemProxy {
    /// Reads only our own file.
    pub fn open(os: Box<dyn Os>, root: &Path, first: bool) -> SystemProxy {
        let file = root.join(FILE);
        let record = Mutex::new(read(&file));
        SystemProxy { os, file: Some(file), first, op: Mutex::default(), record }
    }

    pub fn pretended() -> SystemProxy {
        let os = Box::new(Pretended::default());
        SystemProxy { os, file: None, first: true, op: Mutex::default(), record: Mutex::new(Ok(None)) }
    }

    /// The ID of the account that it was turned on for, and the proxy, until
    /// everything is put back. It does not say what the system has now.
    pub fn account(&self) -> Result<Option<(String, Proxy)>, Problem> {
        match &*self.record.lock().unwrap() {
            Ok(record) => Ok(record
                .as_ref()
                .map(|r| (r.account.clone(), if r.socks { Proxy::Socks(r.proxy) } else { Proxy::Http(r.proxy) }))),
            Err(e) => Err(Problem::Broken(e.clone())),
        }
    }

    /// See [`Os::settings`].
    pub fn settings(&self) -> &'static str {
        self.os.settings()
    }

    fn record(&self) -> Result<Option<Record>, Problem> {
        self.record.lock().unwrap().clone().map_err(Problem::Broken)
    }

    fn may_change(&self) -> Result<Option<Record>, Problem> {
        if self.first { self.record() } else { Err(Problem::NotFirst) }
    }

    /// `None` is off. Then the system is not asked.
    pub fn look(&self) -> Result<Option<Looked>, Problem> {
        let _op = self.op.lock().unwrap();
        let Some(record) = self.record()? else { return Ok(None) };
        let found = self.read()?;
        let groups = record.changes.iter().map(|change| {
            let now = compare(change, &found);
            let text = if now == Now::Changed { show(&found, &change.old.name) } else { String::new() };
            (change.old.name.clone(), now, text)
        });
        Ok(Some(Looked { groups: groups.collect() }))
    }

    /// Only after the user's click.
    pub fn turn_on(&self, account: &str, proxy: Proxy) -> Result<(), Problem> {
        let _op = self.op.lock().unwrap();
        if self.may_change()?.is_some() {
            return Err(Problem::AlreadyOn);
        }
        self.os.can_turn_on().map_err(Problem::Failed)?;
        let found: Vec<_> = self.read()?.into_iter().filter(|f| f.active).collect();
        if found.is_empty() {
            return Err(Problem::NoNetwork);
        }
        if let Some(f) = found.iter().find(|f| f.password) {
            return Err(Problem::Password(f.group.name.clone()));
        }
        let change = |f: Found| Change { new: self.os.wanted(&f.group, proxy), old: f.group };
        let changes: Vec<_> = found.into_iter().map(change).filter(|c| c.old != c.new).collect();
        if changes.is_empty() {
            return Err(Problem::AlreadyThere);
        }
        let record = Record {
            version: VERSION,
            account: account.into(),
            proxy: proxy.addr(),
            socks: matches!(proxy, Proxy::Socks(_)),
            changes: changes.clone(),
        };
        // It must be there before the first change.
        self.save(Some(record))?;
        let written = changes.iter().try_for_each(|c| self.os.write(&c.old, &c.new).map_err(Problem::Failed));
        let problem = match written.and_then(|()| self.read()) {
            Ok(found) if changes.iter().all(|c| compare(c, &found) == Now::Ours) => return Ok(()),
            Ok(_) => Problem::NotTaken,
            Err(e) => e,
        };
        match self.put_back() {
            Ok(true) => Err(problem),
            _ => Err(Problem::LeftHalf(Box::new(problem))),
        }
    }

    /// Only after the user's click. What somebody else has changed stays as it
    /// is, and stays in the record, like what is missing. [`SystemProxy::look`]
    /// then shows it.
    pub fn restore(&self) -> Result<(), Problem> {
        let _op = self.op.lock().unwrap();
        self.may_change()?;
        self.put_back().map(drop)
    }

    /// Only after the user's click: leaves the settings as they are and
    /// forgets the old ones.
    pub fn forget(&self) -> Result<(), Problem> {
        let _op = self.op.lock().unwrap();
        self.may_change()?;
        self.save(None)
    }

    /// Returns whether everything is as it was. Without an error it is not
    /// only because of others, see [`SystemProxy::restore`].
    fn put_back(&self) -> Result<bool, Problem> {
        let Some(record) = self.record()? else { return Ok(true) };
        let found = self.read()?;
        let mut failed = None;
        for change in &record.changes {
            if let (Now::Ours | Now::Partly, Some(now)) = (compare(change, &found), get(&found, &change.old.name))
                && let Err(e) = self.os.write(now, &change.old)
            {
                failed.get_or_insert(Problem::Failed(e)); // the others may still work
            }
        }
        // Only what the system really has counts.
        let found = self.read()?;
        let left: Vec<_> = record.changes.iter().filter(|c| compare(c, &found) != Now::Old).cloned().collect();
        if left.is_empty() {
            return self.save(None).map(|()| true);
        }
        let not_taken = left.iter().any(|c| matches!(compare(c, &found), Now::Ours | Now::Partly));
        if left.len() < record.changes.len() {
            self.save(Some(Record { changes: left, ..record }))?;
        }
        match failed {
            Some(problem) => Err(problem),
            None if not_taken => Err(Problem::NotTaken),
            None => Ok(false),
        }
    }

    fn read(&self) -> Result<Vec<Found>, Problem> {
        self.os.read().map_err(Problem::Failed)
    }

    /// First the file, then the memory.
    fn save(&self, record: Option<Record>) -> Result<(), Problem> {
        if let Some(file) = &self.file {
            let saved = match &record {
                Some(record) => write(file, record),
                None => remove(file),
            };
            saved.map_err(|e| Problem::Failed(format!("{}: {e}", file.display())))?;
        }
        *self.record.lock().unwrap() = Ok(record);
        Ok(())
    }
}

fn get<'a>(found: &'a [Found], name: &str) -> Option<&'a Group> {
    found.iter().map(|f| &f.group).find(|g| g.name == name)
}

fn compare(change: &Change, found: &[Found]) -> Now {
    let Some(now) = get(found, &change.old.name) else { return Now::Missing };
    let value = |group: &Group, name: &str| group.values.iter().find(|(n, _)| n == name).map(|(_, v)| v.clone());
    let (mut ours, mut old) = (true, true);
    for (name, wanted) in &change.new.values {
        let (now, before) = (value(now, name), value(&change.old, name));
        let is_new = now.as_ref() == Some(wanted);
        let is_old = now == before || matches!((&now, &before), (Some(a), Some(b)) if both_off(a, b));
        if !is_new && !is_old {
            return Now::Changed;
        }
        ours &= is_new;
        old &= is_old;
    }
    match (ours, old) {
        (_, true) => Now::Old,
        (true, _) => Now::Ours,
        _ => Now::Partly,
    }
}

/// macOS: a proxy that is off does nothing, whatever its address is. An empty
/// address cannot be put back there.
fn both_off(a: &str, b: &str) -> bool {
    let off = |value: &str| value == "off" || value.starts_with("off ");
    off(a) && off(b)
}

/// The settings as text for the user. Somebody else may have put a password
/// into an address.
fn show(found: &[Found], name: &str) -> String {
    let values = get(found, name).map(|g| g.values.as_slice()).unwrap_or_default();
    let line = |(name, value): &(String, String)| {
        let value: String = value.chars().map(|c| if c.is_control() { ' ' } else { c }).take(200).collect();
        format!("{name}: {}", value.rsplit_once('@').map_or(value.as_str(), |_| "…"))
    };
    values.iter().map(line).collect::<Vec<_>>().join("\n")
}

/// The error names the file.
fn read(file: &Path) -> Result<Option<Record>, String> {
    let failed = |e: String| format!("{}: {e}", file.display());
    let text = match fs::read(file) {
        Ok(text) => text,
        Err(e) if e.kind() == ErrorKind::NotFound => return Ok(None),
        Err(e) => return Err(failed(e.to_string())),
    };
    // serde's own error may have a part of the file.
    let record: Record = serde_json::from_slice(&text).map_err(|e| {
        failed(format!("it is damaged or from another version, line {}, column {}", e.line(), e.column()))
    })?;
    let names = |group: &Group| group.values.iter().map(|(name, _)| name.clone()).collect::<Vec<_>>();
    let fits = |c: &Change| c.old.name == c.new.name && names(&c.old) == names(&c.new) && !c.new.values.is_empty();
    if record.version != VERSION {
        return Err(failed(format!("its format is version {}, this TailSocks reads {VERSION}", record.version)));
    }
    if record.changes.is_empty() || !record.changes.iter().all(fits) {
        return Err(failed("the old and the new settings in it do not fit together".into()));
    }
    Ok(Some(record))
}

/// Replaces the file in one step. After this even a power failure does not
/// lose it.
fn write(file: &Path, record: &Record) -> std::io::Result<()> {
    let new = file.with_extension("json.new");
    remove(&new)?; // left by a crash
    let mut options = fs::OpenOptions::new();
    options.write(true).create_new(true);
    #[cfg(unix)]
    std::os::unix::fs::OpenOptionsExt::mode(&mut options, 0o600);
    let mut f = options.open(&new)?;
    f.write_all(&serde_json::to_vec_pretty(record)?)?;
    f.sync_all()?;
    drop(f);
    fs::rename(&new, file)?;
    sync_folder(file)
}

fn remove(file: &Path) -> std::io::Result<()> {
    match fs::remove_file(file) {
        Err(e) if e.kind() != ErrorKind::NotFound => Err(e),
        _ => Ok(()),
    }
}

/// Windows has no such thing: there the rename itself is in NTFS's log.
fn sync_folder(file: &Path) -> std::io::Result<()> {
    #[cfg(unix)]
    if let Some(folder) = file.parent() {
        fs::File::open(folder)?.sync_all()?;
    }
    #[cfg(not(unix))]
    let _ = file;
    Ok(())
}

/// Keeps the settings only in memory.
struct Pretended(Mutex<Group>);

impl Default for Pretended {
    fn default() -> Pretended {
        let values = [("mode", "none"), ("proxy", "")].map(|(n, v)| (n.to_owned(), v.to_owned()));
        Pretended(Mutex::new(Group { name: String::new(), values: values.into() }))
    }
}

impl Os for Pretended {
    fn read(&self) -> Result<Vec<Found>, String> {
        Ok(vec![Found { group: self.0.lock().unwrap().clone(), active: true, password: false }])
    }

    fn wanted(&self, old: &Group, proxy: Proxy) -> Group {
        let kind = if matches!(proxy, Proxy::Socks(_)) { "socks " } else { "" };
        let values = vec![("mode".into(), "manual".into()), ("proxy".into(), format!("{kind}{}", proxy.addr()))];
        Group { name: old.name.clone(), values }
    }

    fn write(&self, _: &Group, new: &Group) -> Result<(), String> {
        *self.0.lock().unwrap() = new.clone();
        Ok(())
    }
}

#[cfg(test)]
mod tests {
    use std::sync::Arc;

    use super::*;

    const ID: &str = "0123456789ab";

    fn proxy() -> Proxy {
        Proxy::Http("127.0.0.1:1056".parse().unwrap())
    }

    /// A system with network services, which writes value by value and may
    /// fail at any of them.
    #[derive(Default)]
    struct Fake {
        groups: Mutex<Vec<Found>>,
        writes: Mutex<Vec<String>>,
        /// How many values can still be written before every write fails.
        works: Mutex<Option<usize>>,
        /// It says yes and changes nothing.
        ignores: Mutex<bool>,
        unreadable: Mutex<bool>,
        /// The record must be there before each write.
        file: Mutex<Option<PathBuf>>,
    }

    fn group(name: &str, values: [&str; 2]) -> Group {
        let values = [("web", values[0]), ("pac", values[1])].map(|(n, v)| (n.to_owned(), v.to_owned()));
        Group { name: name.into(), values: values.into() }
    }

    impl Fake {
        fn new(groups: &[(&str, [&str; 2])]) -> Arc<Fake> {
            let found =
                |(name, values): &(&str, _)| Found { group: group(name, *values), active: true, password: false };
            Arc::new(Fake { groups: Mutex::new(groups.iter().map(found).collect()), ..Fake::default() })
        }

        fn set(&self, name: &str, values: [&str; 2]) {
            let mut groups = self.groups.lock().unwrap();
            groups.iter_mut().find(|f| f.group.name == name).unwrap().group = group(name, values);
        }

        fn has(&self) -> Vec<Group> {
            self.groups.lock().unwrap().iter().map(|f| f.group.clone()).collect()
        }

        fn writes(&self) -> usize {
            self.writes.lock().unwrap().len()
        }
    }

    impl Os for Arc<Fake> {
        fn read(&self) -> Result<Vec<Found>, String> {
            if *self.unreadable.lock().unwrap() {
                return Err("cannot read".into());
            }
            Ok(self.groups.lock().unwrap().clone())
        }

        fn wanted(&self, old: &Group, proxy: Proxy) -> Group {
            group(&old.name, [&format!("on {}", proxy.addr()), "no"])
        }

        fn write(&self, now: &Group, new: &Group) -> Result<(), String> {
            if let Some(file) = &*self.file.lock().unwrap() {
                let saved = super::read(file).unwrap().expect("there is no record");
                assert!(saved.changes.iter().any(|c| c.old.name == now.name), "it is not in the record: {now:?}");
            }
            for (n, (name, value)) in new.values.iter().enumerate() {
                if now.values[n].1 == *value {
                    continue;
                }
                if let Some(left) = &mut *self.works.lock().unwrap() {
                    *left = left.checked_sub(1).ok_or("no permission")?;
                }
                self.writes.lock().unwrap().push(format!("{} {name}", new.name));
                if !*self.ignores.lock().unwrap() {
                    let mut groups = self.groups.lock().unwrap();
                    let found = groups.iter_mut().find(|f| f.group.name == new.name).ok_or("it is gone")?;
                    found.group.values[n].1.clone_from(value);
                }
            }
            Ok(())
        }
    }

    struct Folder(PathBuf);

    impl Folder {
        fn new(name: &str) -> Folder {
            let dir = std::env::temp_dir().join(format!("tailsocks-proxy-{name}-{}", std::process::id()));
            let _ = fs::remove_dir_all(&dir);
            fs::create_dir_all(&dir).unwrap();
            Folder(dir)
        }

        fn file(&self) -> PathBuf {
            self.0.join(FILE)
        }

        fn open(&self, fake: &Arc<Fake>) -> SystemProxy {
            *fake.file.lock().unwrap() = Some(self.file());
            SystemProxy::open(Box::new(fake.clone()), &self.0, true)
        }
    }

    impl Drop for Folder {
        fn drop(&mut self) {
            let _ = fs::remove_dir_all(&self.0);
        }
    }

    const OURS: [&str; 2] = ["on 127.0.0.1:1056", "no"];
    const WIFI: (&str, [&str; 2]) = ("Wi-Fi", ["off", "yes"]);
    const LAN: (&str, [&str; 2]) = ("LAN", ["on 10.0.0.1:8080", "no"]);

    fn states(p: &SystemProxy) -> Vec<(String, Now)> {
        p.look().unwrap().unwrap().groups.into_iter().map(|(name, now, _)| (name, now)).collect()
    }

    #[test]
    fn on_and_back() {
        let (dir, fake) = (Folder::new("on"), Fake::new(&[WIFI, LAN]));
        let p = dir.open(&fake);
        let before = fake.has();
        *fake.unreadable.lock().unwrap() = true;
        assert_eq!((p.look(), p.account()), (Ok(None), Ok(None)), "nothing is read while it is off");
        assert_eq!(p.restore(), Ok(()));
        *fake.unreadable.lock().unwrap() = false;
        assert_eq!(fake.writes(), 0);

        assert_eq!(p.turn_on(ID, proxy()), Ok(()));
        assert_eq!(fake.has(), [group("Wi-Fi", OURS), group("LAN", OURS)]);
        assert!(p.look().unwrap().unwrap().all(Now::Ours));
        assert_eq!(p.account(), Ok(Some((ID.into(), proxy()))));
        #[cfg(unix)]
        {
            use std::os::unix::fs::PermissionsExt;
            assert_eq!(fs::metadata(dir.file()).unwrap().permissions().mode() & 0o777, 0o600);
        }
        let writes = fake.writes();
        assert_eq!(p.turn_on("another", Proxy::Http("127.0.0.1:1058".parse().unwrap())), Err(Problem::AlreadyOn));
        assert_eq!(fake.writes(), writes);

        // Also after a new start of the app, or a crash.
        let p = dir.open(&fake);
        assert_eq!(p.account(), Ok(Some((ID.into(), proxy()))));
        assert_eq!(p.restore(), Ok(()));
        assert_eq!((fake.has(), p.look(), dir.file().exists()), (before, Ok(None), false));
    }

    /// Whichever write is the last one before a crash or an error, everything
    /// is put back, also if the first try to do it fails.
    #[test]
    fn it_can_be_undone_at_every_moment() {
        let total = 3; // the values that turn_on changes
        for crash_after in 0..=total {
            for undone_before in 0..=crash_after {
                let dir = Folder::new(&format!("crash-{crash_after}-{undone_before}"));
                let fake = Fake::new(&[WIFI, LAN]);
                let before = fake.has();
                *fake.works.lock().unwrap() = Some(crash_after);
                let on = dir.open(&fake).turn_on(ID, proxy());
                if crash_after == total {
                    assert_eq!(on, Ok(()));
                } else if crash_after == 0 {
                    assert_eq!(on, Err(Problem::Failed("no permission".into())));
                    assert!(!dir.file().exists(), "nothing was changed");
                } else {
                    let left = Problem::LeftHalf(Box::new(Problem::Failed("no permission".into())));
                    assert_eq!(on, Err(left), "every write fails");
                    assert!(dir.file().exists());
                }

                let p = dir.open(&fake);
                *fake.works.lock().unwrap() = Some(undone_before);
                let first = p.restore();
                assert_eq!(first.is_ok(), undone_before == crash_after, "{crash_after} {undone_before}: {first:?}");
                assert_eq!(dir.file().exists(), first.is_err());
                *fake.works.lock().unwrap() = None;
                assert_eq!(dir.open(&fake).restore(), Ok(()));
                assert_eq!((fake.has(), dir.file().exists()), (before, false), "{crash_after} {undone_before}");
            }
        }
    }

    #[test]
    fn an_error_is_undone_at_once() {
        let (dir, fake) = (Folder::new("undo"), Fake::new(&[WIFI, LAN]));
        let before = fake.has();
        *fake.ignores.lock().unwrap() = true;
        let p = dir.open(&fake);
        assert_eq!(p.turn_on(ID, proxy()), Err(Problem::NotTaken));
        assert_eq!((fake.has(), p.account(), dir.file().exists()), (before, Ok(None), false));
    }

    #[test]
    fn what_somebody_else_changed_stays() {
        let (dir, fake) = (Folder::new("changed"), Fake::new(&[WIFI, LAN]));
        let p = dir.open(&fake);
        p.turn_on(ID, proxy()).unwrap();
        // Only one value. The other one still looks like ours.
        let theirs = ["on me:secret@10.9.9.9:3128", "no"];
        fake.set("Wi-Fi", theirs);
        let looked = p.look().unwrap().unwrap();
        assert_eq!((looked.groups[0].1, looked.groups[1].1), (Now::Changed, Now::Ours));
        assert!(looked.any(Now::Changed) && !looked.all(Now::Changed));
        assert_eq!(looked.groups[0].2, "web: …\npac: no", "without its password");

        assert_eq!(p.restore(), Ok(()));
        assert_eq!(fake.has(), [group("Wi-Fi", theirs), group(LAN.0, LAN.1)], "the other one is put back");
        assert_eq!(states(&p), [("Wi-Fi".into(), Now::Changed)]);
        let writes = fake.writes();
        let p = dir.open(&fake);
        assert_eq!((p.restore(), fake.writes()), (Ok(()), writes), "also the next time");
        assert_eq!(p.turn_on(ID, proxy()), Err(Problem::AlreadyOn));

        // When they have put ours back, ours can be undone. Or the user keeps
        // what is there.
        fake.set("Wi-Fi", OURS);
        assert_eq!(p.restore(), Ok(()));
        assert_eq!((fake.has(), dir.file().exists()), (vec![group(WIFI.0, WIFI.1), group(LAN.0, LAN.1)], false));
        p.turn_on(ID, proxy()).unwrap();
        fake.set("Wi-Fi", theirs);
        let (has, writes) = (fake.has(), fake.writes());
        assert_eq!(p.forget(), Ok(()));
        assert_eq!((fake.has(), fake.writes(), p.look(), dir.file().exists()), (has, writes, Ok(None), false));
    }

    #[test]
    fn what_others_have_put_back_is_done() {
        let (dir, fake) = (Folder::new("back"), Fake::new(&[WIFI]));
        let p = dir.open(&fake);
        p.turn_on(ID, proxy()).unwrap();
        fake.set("Wi-Fi", ["off 127.0.0.1 1056", "yes"]); // macOS keeps the address
        assert_eq!(states(&p), [("Wi-Fi".into(), Now::Old)]);
        let writes = fake.writes();
        assert_eq!((p.restore(), fake.writes(), p.look()), (Ok(()), writes, Ok(None)));
        // A part: the rest is still put back.
        let before = fake.has();
        p.turn_on(ID, proxy()).unwrap();
        fake.set("Wi-Fi", ["off", "no"]);
        assert_eq!(states(&p), [("Wi-Fi".into(), Now::Partly)]);
        assert_eq!((p.restore(), fake.has()), (Ok(()), before));
    }

    #[test]
    fn a_missing_network_waits() {
        let (dir, fake) = (Folder::new("missing"), Fake::new(&[WIFI, LAN]));
        let p = dir.open(&fake);
        p.turn_on(ID, proxy()).unwrap();
        let lan = fake.groups.lock().unwrap().pop().unwrap();
        assert_eq!(p.restore(), Ok(()));
        assert_eq!(states(&p), [("LAN".into(), Now::Missing)]);
        // It is back, but not used now. It still has our proxy.
        fake.groups.lock().unwrap().push(Found { active: false, ..lan });
        assert_eq!(p.restore(), Ok(()));
        assert_eq!((fake.has(), p.look()), (vec![group(WIFI.0, WIFI.1), group(LAN.0, LAN.1)], Ok(None)));
    }

    #[test]
    fn nothing_changes_if_it_could_not_be_undone() {
        let (dir, fake) = (Folder::new("refuse"), Fake::new(&[WIFI, LAN]));
        let before = fake.has();
        let p = dir.open(&fake);
        fake.groups.lock().unwrap()[1].password = true;
        assert_eq!(p.turn_on(ID, proxy()), Err(Problem::Password("LAN".into())));
        *fake.unreadable.lock().unwrap() = true;
        assert_eq!(p.turn_on(ID, proxy()), Err(Problem::Failed("cannot read".into())));
        *fake.unreadable.lock().unwrap() = false;
        for found in fake.groups.lock().unwrap().iter_mut() {
            (found.active, found.password) = (false, false);
        }
        assert_eq!(p.turn_on(ID, proxy()), Err(Problem::NoNetwork));
        fake.groups.lock().unwrap().iter_mut().for_each(|f| f.active = true);

        let second = SystemProxy::open(Box::new(fake.clone()), &dir.0, false);
        assert_eq!(second.turn_on(ID, proxy()), Err(Problem::NotFirst));
        assert_eq!((second.restore(), second.forget()), (Err(Problem::NotFirst), Err(Problem::NotFirst)));

        // The record cannot be written, so nothing else is.
        let no_folder = SystemProxy::open(Box::new(fake.clone()), &dir.0.join("none"), true);
        assert!(matches!(no_folder.turn_on(ID, proxy()), Err(Problem::Failed(e)) if e.contains(FILE)));
        assert_eq!((fake.has(), fake.writes(), dir.file().exists()), (before, 0, false));

        fake.set("Wi-Fi", OURS);
        fake.set("LAN", OURS);
        assert_eq!(p.turn_on(ID, proxy()), Err(Problem::AlreadyThere));
        assert!(!dir.file().exists());
    }

    #[test]
    fn a_broken_record_is_never_replaced() {
        let (dir, fake) = (Folder::new("broken"), Fake::new(&[WIFI]));
        dir.open(&fake).turn_on(ID, proxy()).unwrap();
        let good = fs::read_to_string(dir.file()).unwrap();
        let (has, writes) = (fake.has(), fake.writes());
        for bad in [
            "",
            "{",
            "{\"version\": \"my-secret\"}",
            &good.replace("\"version\": 1", "\"version\": 2"),
            &good.replacen("\"pac\"", "\"other\"", 1),
            &good.replacen("\"Wi-Fi\"", "\"LAN\"", 1),
        ] {
            assert_ne!(bad, good);
            fs::write(dir.file(), bad).unwrap();
            let p = dir.open(&fake);
            let Err(Problem::Broken(why)) = p.account() else { panic!("{bad}") };
            assert!(why.contains(FILE) && !why.contains("my-secret"), "{why}");
            let broken = || Err(Problem::Broken(why.clone()));
            assert_eq!((p.turn_on(ID, proxy()), p.restore(), p.forget()), (broken(), broken(), broken()));
            assert_eq!(p.look(), Err(Problem::Broken(why.clone())));
            assert_eq!(fs::read_to_string(dir.file()).unwrap(), bad);
        }
        assert_eq!((fake.has(), fake.writes()), (has, writes));
    }

    #[test]
    fn the_pretended_one_works() {
        let p = SystemProxy::pretended();
        p.turn_on(ID, proxy()).unwrap();
        assert!(p.look().unwrap().unwrap().all(Now::Ours));
        assert_eq!((p.restore(), p.look()), (Ok(()), Ok(None)));
    }
}
