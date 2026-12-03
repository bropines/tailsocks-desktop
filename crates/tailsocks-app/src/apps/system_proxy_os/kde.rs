//! KDE's settings for a proxy, in `kioslaverc`, with the tools that KDE itself
//! has for that: `kreadconfig` and `kwriteconfig` of Plasma 5 or 6. Their
//! arguments are fixed, except for the values, which are the proxy of the
//! account or what they were before.
//!
//! - A key that is not there has another value than an empty one, so it is
//!   removed again. If the tool cannot do that, nothing is turned on.
//! - Each protocol also uses the SOCKS proxy if its own one does not answer
//!   (`KProtocolManager::proxiesForUrl`). An old one could get what is for the
//!   account's proxy, so it is taken out meanwhile.
//! - The exceptions, the proxies for other protocols and the address of PAC
//!   stay, and are never read. The address can have a password.
//! - Only new programs are sure to see a change.

use super::super::system_proxy::{Found, Group, Os, Proxy};
use super::gnome::Gnome;
use super::{Run, changed, pairs, value, with};

/// The name of the group. GNOME's has none.
pub const NAME: &str = "KDE";

/// How the values say that a key is not there. It is also what the tool gets as
/// the answer for such a key, so no value can be like it.
const UNSET: &str = "(tailsocks: not set)";

const TYPE: &str = "ProxyType";
const MANUAL: &str = "1";
/// The type is the last one, so that it turns on what is complete.
const KEYS: [&str; 4] = ["httpProxy", "httpsProxy", "socksProxy", TYPE];

#[derive(Clone, Copy, Debug, PartialEq)]
pub enum Plasma {
    Five,
    Six,
}

impl Plasma {
    const ALL: [Plasma; 2] = [Plasma::Six, Plasma::Five];

    fn tools(self) -> (&'static str, &'static str) {
        match self {
            Plasma::Five => ("kreadconfig5", "kwriteconfig5"),
            Plasma::Six => ("kreadconfig6", "kwriteconfig6"),
        }
    }
}

#[derive(Clone, Copy, Debug, PartialEq)]
pub enum Desktop {
    /// Also one that nobody knows: many of them use GNOME's settings.
    Other,
    /// `None` is a version that is not supported, or not known.
    Kde(Option<Plasma>),
}

/// The values of `XDG_CURRENT_DESKTOP` and `KDE_SESSION_VERSION`.
fn desktop(current: &str, version: &str) -> Desktop {
    if !current.split(':').any(|name| name.eq_ignore_ascii_case("KDE")) {
        return Desktop::Other;
    }
    Desktop::Kde(match version {
        "5" => Some(Plasma::Five),
        "6" => Some(Plasma::Six),
        _ => None,
    })
}

struct Kde {
    run: Run,
    plasma: Plasma,
}

/// The arguments for one key.
fn arguments<'a>(tool: &'a str, key: &'a str) -> [&'a str; 7] {
    [tool, "--file", "kioslaverc", "--group", "Proxy Settings", "--key", key]
}

impl Kde {
    fn get(&self, key: &str) -> Result<String, String> {
        let tool = self.plasma.tools().0;
        let mut args = arguments(tool, key).to_vec();
        args.extend(["--default", UNSET]);
        let answer = (self.run)(&args)?;
        // Not all spaces: they can be a part of the value.
        let value = answer.strip_suffix('\n').unwrap_or(&answer);
        let bad = value.contains(char::is_control);
        if bad { Err(format!("{tool} {key}: the answer is not as expected")) } else { Ok(value.to_owned()) }
    }

    fn set(&self, key: &str, value: &str) -> Result<(), String> {
        let mut args = arguments(self.plasma.tools().1, key).to_vec();
        // A value can begin with "-". The empty one is for versions that need
        // a value in any case.
        match value {
            UNSET => args.extend(["--delete", "--", ""]),
            _ => args.extend(["--", value]),
        }
        (self.run)(&args).map(drop)
    }

    fn can_remove(&self) -> Result<(), String> {
        let tool = self.plasma.tools().1;
        let can = (self.run)(&[tool, "--help"])?.contains("--delete");
        can.then_some(()).ok_or_else(|| format!("{tool} is too old: it cannot remove a setting again"))
    }

    fn read(&self, active: bool) -> Result<Found, String> {
        let (mut values, mut password) = (Vec::new(), false);
        for key in KEYS {
            let mut value = self.get(key)?;
            if value.contains('@') {
                (password, value) = (true, String::new()); // it is not kept anywhere
            }
            values.push((key, value));
        }
        if !matches!(values[3].1.as_str(), UNSET | "" | "0" | "1" | "2" | "3" | "4") {
            return Err(format!("{TYPE}: the answer is not as expected"));
        }
        if values.iter().any(|(_, value)| value == UNSET) {
            self.can_remove()?;
        }
        let values = pairs::<4>(values.try_into().expect("one for each key"));
        Ok(Found { group: Group { name: NAME.into(), values }, active, password })
    }

    fn write(&self, now: &Group, new: &Group) -> Result<(), String> {
        let mut all: Vec<_> = changed(now, new).collect();
        if value(new, TYPE) != MANUAL {
            all.reverse(); // first turn it off
        }
        all.into_iter().try_for_each(|(key, value)| match KEYS.contains(&key) {
            true => self.set(key, value),
            false => Err(format!("{key:?} is no setting of a proxy")), // the record was changed
        })
    }
}

fn wanted(old: &Group, proxy: Proxy) -> Group {
    // As KDE's own settings write it, with a space before the port. The kind
    // that is not wanted is cleared, so that nothing of the old settings wins.
    let (scheme, a) = match proxy {
        Proxy::Http(a) => ("http", a),
        Proxy::Socks(a) => ("socks", a),
    };
    let address = format!("{scheme}://{} {}", a.ip(), a.port());
    let cleared = |key: &str| if value(old, key).is_empty() { "" } else { UNSET };
    let (http, socks) = match proxy {
        Proxy::Http(_) => (address.as_str(), cleared(KEYS[2])),
        Proxy::Socks(_) => (cleared(KEYS[0]), address.as_str()),
    };
    let https = if matches!(proxy, Proxy::Http(_)) { address.as_str() } else { cleared(KEYS[1]) };
    with(old, &[(KEYS[0], http), (KEYS[1], https), (KEYS[2], socks), (TYPE, MANUAL)])
}

/// KDE's settings in KDE, and otherwise GNOME's. Only these are changed. What
/// was changed in another desktop can still be put back.
pub struct Linux {
    run: Run,
    desktop: Desktop,
}

impl Linux {
    pub(super) fn new(run: Run) -> Linux {
        let var = |name| std::env::var(name).unwrap_or_default();
        Linux { run, desktop: desktop(&var("XDG_CURRENT_DESKTOP"), &var("KDE_SESSION_VERSION")) }
    }

    /// Plasma 5 and 6 have the same file, so each of them can put it back.
    fn other_kde(&self) -> Option<(Kde, Found)> {
        Plasma::ALL.into_iter().find_map(|plasma| {
            let kde = Kde { run: self.run, plasma };
            let found = kde.read(false).ok()?;
            Some((kde, found))
        })
    }
}

impl Os for Linux {
    fn read(&self) -> Result<Vec<Found>, String> {
        let gnome = Gnome(self.run).read();
        let inactive = |found: Vec<Found>| found.into_iter().map(|found| Found { active: false, ..found });
        match self.desktop {
            Desktop::Other => {
                let mut all = gnome?;
                all.extend(self.other_kde().map(|(_, found)| found));
                Ok(all)
            }
            // Only to put back what was turned on elsewhere, or by an older
            // version, see can_turn_on.
            Desktop::Kde(None) => {
                let mut all: Vec<_> = inactive(gnome.unwrap_or_default()).collect();
                all.extend(self.other_kde().map(|(_, found)| found));
                Ok(all)
            }
            Desktop::Kde(Some(plasma)) => {
                let mut all = vec![Kde { run: self.run, plasma }.read(true)?];
                all.extend(inactive(gnome.unwrap_or_default()));
                Ok(all)
            }
        }
    }

    fn wanted(&self, old: &Group, proxy: Proxy) -> Group {
        if old.name == NAME { wanted(old, proxy) } else { Gnome(self.run).wanted(old, proxy) }
    }

    fn write(&self, now: &Group, new: &Group) -> Result<(), String> {
        if new.name != NAME {
            return Gnome(self.run).write(now, new);
        }
        let kde = match self.desktop {
            Desktop::Kde(Some(plasma)) => Some(Kde { run: self.run, plasma }),
            _ => self.other_kde().map(|(kde, _)| kde),
        };
        kde.ok_or("KDE's settings cannot be read")?.write(now, new)
    }

    fn can_turn_on(&self) -> Result<(), String> {
        match self.desktop {
            Desktop::Kde(None) => {
                Err("this version of KDE Plasma is not supported or not known, only 5 and 6 are".into())
            }
            _ => Ok(()),
        }
    }

    fn settings(&self) -> &'static str {
        if self.desktop == Desktop::Other { "linux" } else { "kde" }
    }
}

#[cfg(test)]
mod tests {
    use std::cell::RefCell;
    use std::collections::BTreeMap;
    use std::path::PathBuf;

    use super::super::super::system_proxy::{Now, Problem, SystemProxy};
    use super::*;

    /// What the pretended system has, and what it was asked for.
    #[derive(Clone, Default, PartialEq, Debug)]
    struct Fake {
        /// The whole group of `kioslaverc`, also what is not ours.
        kde: BTreeMap<String, String>,
        gnome: BTreeMap<String, String>,
        tools: Vec<&'static str>,
        old_tool: bool,
        /// The key that nobody can change, without an error.
        fixed: &'static str,
        /// The number of changes until one fails.
        fails: Option<usize>,
    }

    thread_local! {
        static FAKE: RefCell<Fake> = RefCell::default();
        static SET: RefCell<Vec<String>> = const { RefCell::new(Vec::new()) };
    }

    /// Anything that is not exactly expected is a failure of the test. Nothing
    /// is ever run.
    fn run(args: &[&str]) -> Result<String, String> {
        FAKE.with_borrow_mut(|fake| {
            if !fake.tools.contains(&args[0]) {
                return Err(format!("{}: not found", args[0]));
            }
            match args {
                [
                    "kreadconfig5" | "kreadconfig6",
                    "--file",
                    "kioslaverc",
                    "--group",
                    "Proxy Settings",
                    "--key",
                    key,
                    "--default",
                    default,
                ] => {
                    assert!(KEYS.contains(key), "{key} is never read");
                    Ok(format!("{}\n", fake.kde.get(*key).map_or(*default, String::as_str)))
                }
                ["kwriteconfig5" | "kwriteconfig6", "--help"] => {
                    Ok(if fake.old_tool { "--file --group --key" } else { "--file --key --delete --notify" }.into())
                }
                [
                    "kwriteconfig5" | "kwriteconfig6",
                    "--file",
                    "kioslaverc",
                    "--group",
                    "Proxy Settings",
                    "--key",
                    key,
                    rest @ ..,
                ] => {
                    assert!(KEYS.contains(key), "{key} is never changed");
                    SET.with_borrow_mut(|set| set.push(format!("{} {key} {}", args[0], rest.join(" "))));
                    if let Some(left) = &mut fake.fails {
                        if *left == 0 {
                            fake.fails = None;
                            return Err("the disk is full".into());
                        }
                        *left -= 1;
                    }
                    if *key == fake.fixed {
                        return Ok(String::new());
                    }
                    match rest {
                        ["--delete", "--", ""] => drop(fake.kde.remove(*key)),
                        ["--", value] => drop(fake.kde.insert((*key).into(), (*value).into())),
                        _ => panic!("{args:?}"),
                    }
                    Ok(String::new())
                }
                ["gsettings", "get", schema, key] => Ok(match *key {
                    "use-authentication" => "false\n".into(),
                    _ => format!("{}\n", fake.gnome.get(&format!("{schema} {key}")).map_or("''", String::as_str)),
                }),
                ["gsettings", "set", schema, key, value] => {
                    SET.with_borrow_mut(|set| set.push(format!("gsettings {schema} {key} {value}")));
                    fake.gnome.insert(format!("{schema} {key}"), (*value).into());
                    Ok(String::new())
                }
                _ => panic!("{args:?}"),
            }
        })
    }

    fn map(values: &[(&str, &str)]) -> BTreeMap<String, String> {
        values.iter().map(|(key, value)| ((*key).into(), (*value).into())).collect()
    }

    fn pretend(values: &[(&str, &str)]) -> Fake {
        let all = vec!["kreadconfig5", "kwriteconfig5", "kreadconfig6", "kwriteconfig6", "gsettings"];
        let fake = Fake { kde: map(values), tools: all, ..Fake::default() };
        FAKE.set(fake.clone());
        SET.take();
        fake
    }

    fn now() -> Fake {
        FAKE.with_borrow(Clone::clone)
    }

    /// With a folder of its own for the record.
    struct Proxy(PathBuf);

    impl Proxy {
        fn new(name: &str) -> Proxy {
            let root = std::env::temp_dir().join(format!("tailsocks-kde-{name}-{}", std::process::id()));
            std::fs::create_dir_all(&root).unwrap();
            let _ = std::fs::remove_file(root.join("system-proxy.json"));
            Proxy(root)
        }

        /// As after a start of the app in this desktop.
        fn open(&self, desktop: Desktop) -> SystemProxy {
            SystemProxy::open(Box::new(Linux { run, desktop }), &self.0, true)
        }

        fn turn_on(&self, desktop: Desktop) -> Result<(), Problem> {
            self.open(desktop)
                .turn_on("0123456789ab", crate::apps::system_proxy::Proxy::Http("127.0.0.1:1056".parse().unwrap()))
        }
    }

    impl Drop for Proxy {
        fn drop(&mut self) {
            let _ = std::fs::remove_dir_all(&self.0);
        }
    }

    const FIVE: Desktop = Desktop::Kde(Some(Plasma::Five));
    const SIX: Desktop = Desktop::Kde(Some(Plasma::Six));

    #[test]
    fn knows_the_desktop_and_its_version() {
        for (current, version, want) in [
            ("KDE", "6", SIX),
            ("KDE", "5", FIVE),
            ("ubuntu:KDE", "6", SIX),
            ("KDE", "", Desktop::Kde(None)),
            ("KDE", "4", Desktop::Kde(None)),
            ("KDE", "7", Desktop::Kde(None)),
            ("GNOME", "6", Desktop::Other),
            ("NotKDE", "6", Desktop::Other),
            ("", "", Desktop::Other),
        ] {
            assert_eq!(desktop(current, version), want, "{current:?} {version:?}");
        }
        let settings = [FIVE, Desktop::Kde(None), Desktop::Other].map(|desktop| Linux { run, desktop }.settings());
        assert_eq!(settings, ["kde", "kde", "linux"]);
    }

    /// All of it: also a key that was not there, an empty one, a value with
    /// spaces, and what is not ours.
    #[test]
    fn everything_comes_back_as_it_was() {
        for (desktop, tool) in [(FIVE, "kwriteconfig5"), (SIX, "kwriteconfig6")] {
            for (n, old) in [
                vec![],
                vec![("ProxyType", "0"), ("httpProxy", ""), ("NoProxyFor", "a.lan"), ("ReversedException", "true")],
                vec![("ProxyType", "2"), ("Proxy Config Script", "http://me:secret@h/a.pac"), ("httpProxy", " -x y  ")],
                vec![("ProxyType", "1"), ("httpProxy", "http://h 1"), ("httpsProxy", "h:2"), ("socksProxy", "s 3")],
            ]
            .into_iter()
            .enumerate()
            {
                let before = pretend(&old);
                let proxy = Proxy::new(&format!("back-{tool}-{n}"));
                assert!(proxy.open(desktop).look().unwrap().is_none() && SET.take().is_empty(), "nothing by itself");
                proxy.turn_on(desktop).unwrap();
                let set = SET.take();
                assert!(set.iter().all(|one| one.starts_with(tool)), "{set:?}");
                let on = now();
                for key in ["httpProxy", "httpsProxy"] {
                    assert_eq!(on.kde[key], "http://127.0.0.1 1056");
                }
                assert!(on.kde["ProxyType"] == "1" && on.kde.get("socksProxy").is_none_or(String::is_empty));
                if before.kde.get("ProxyType").is_none_or(|old| old != "1") {
                    assert!(set.last().unwrap().contains(" ProxyType "), "it turns on what is complete: {set:?}");
                }
                assert!(proxy.open(desktop).look().unwrap().unwrap().all(Now::Ours));
                proxy.open(desktop).restore().unwrap();
                assert_eq!(now(), before, "{old:?}");
                let set = SET.take();
                if before.kde.get("ProxyType").is_none_or(|old| old != "1") {
                    assert!(set[0].contains(" ProxyType "), "first it is turned off: {set:?}");
                }
                assert!(proxy.open(desktop).look().unwrap().is_none());
            }
        }
    }

    /// Nothing is changed, and it says why.
    #[test]
    fn what_cannot_be_read_or_put_back_is_never_changed() {
        let refused = |desktop: Desktop, values: &[(&str, &str)], change: fn(&mut Fake)| {
            pretend(values);
            FAKE.with_borrow_mut(change);
            let before = now();
            let error = Proxy::new("refused").turn_on(desktop).unwrap_err();
            assert!(now() == before && SET.take().is_empty(), "{error:?}");
            match error {
                Problem::Failed(why) => why,
                other => format!("{other:?}"),
            }
        };
        let nothing = |_: &mut Fake| {};
        assert!(refused(Desktop::Kde(None), &[], nothing).contains("only 5 and 6"));
        assert!(refused(SIX, &[], |fake| fake.tools = vec!["kreadconfig5", "gsettings"]).contains("kreadconfig6: not"));
        assert!(refused(SIX, &[], |fake| fake.old_tool = true).contains("too old"));
        assert!(refused(SIX, &[("ProxyType", "9")], nothing).contains("ProxyType"));
        assert!(refused(SIX, &[("httpsProxy", "a\nsecret")], nothing).contains("not as expected"));
        for key in &KEYS[..3] {
            let why = refused(SIX, &[(key, "http://me:secret@h 1")], nothing);
            assert!(why.contains("Password") && !why.contains("secret"), "{key}: {why}");
        }
    }

    /// Neither a password nor PAC's address is in the file, in an argument or
    /// in what is shown.
    #[test]
    fn a_password_is_never_kept() {
        pretend(&[("httpProxy", "http://me:secret@h 1"), ("ProxyType", "0")]);
        let found = Linux { run, desktop: SIX }.read().unwrap();
        assert!(found[0].password && !format!("{found:?}").contains("secret"));
    }

    #[test]
    fn a_change_that_fails_or_is_not_taken_is_undone() {
        for step in 0..3 {
            let before = pretend(&[("ProxyType", "2"), ("httpProxy", "h 1")]);
            FAKE.with_borrow_mut(|fake| fake.fails = Some(step));
            let proxy = Proxy::new(&format!("fails-{step}"));
            assert_eq!(proxy.turn_on(SIX), Err(Problem::Failed("the disk is full".into())));
            assert!(now() == before && proxy.open(SIX).look().unwrap().is_none(), "{step}");
        }
        // An administrator has fixed it, and the tool says nothing.
        pretend(&[("ProxyType", "0")]);
        FAKE.with_borrow_mut(|fake| fake.fixed = "ProxyType");
        let before = now();
        let proxy = Proxy::new("fixed");
        assert_eq!(proxy.turn_on(SIX), Err(Problem::NotTaken));
        assert!(now() == before && proxy.open(SIX).look().unwrap().is_none());
    }

    #[test]
    fn what_others_have_changed_stays() {
        pretend(&[("ProxyType", "0")]);
        let proxy = Proxy::new("others");
        proxy.turn_on(SIX).unwrap();
        FAKE.with_borrow_mut(|fake| fake.kde.insert("httpProxy".into(), "http://other 9".into()));
        let changed = now();
        SET.take();
        proxy.open(SIX).restore().unwrap();
        assert!(now() == changed && SET.take().is_empty(), "it is only shown");
        assert!(proxy.open(SIX).look().unwrap().unwrap().any(Now::Changed));
    }

    /// Only the settings of the desktop change, and the other desktop can put
    /// them back.
    #[test]
    fn another_desktop_puts_it_back_too() {
        let unknown = Desktop::Kde(None);
        for (here, there, kde) in [
            (SIX, Desktop::Other, true),
            (Desktop::Other, FIVE, false),
            (FIVE, SIX, true),
            (SIX, unknown, true),
            (Desktop::Other, unknown, false), // also from before KDE's settings were known
        ] {
            let before = pretend(&[("ProxyType", "0")]);
            let mode = "org.gnome.system.proxy mode".to_owned();
            FAKE.with_borrow_mut(|fake| drop(fake.gnome.insert(mode.clone(), "'none'".into())));
            let proxy = Proxy::new(&format!("desktops-{here:?}-{there:?}").replace(['(', ')'], "-"));
            proxy.turn_on(here).unwrap();
            let on = now();
            assert_eq!((on.kde == before.kde, on.gnome[&mode] == "'none'"), (!kde, kde), "{here:?}");
            assert!(proxy.open(there).look().unwrap().unwrap().all(Now::Ours), "{here:?} {there:?}");
            proxy.open(there).restore().unwrap();
            assert!(now().kde == before.kde && now().gnome[&mode] == "'none'", "{here:?} {there:?}");
        }
        // Without the other one nothing is different.
        pretend(&[]);
        FAKE.with_borrow_mut(|fake| fake.tools = vec!["gsettings"]);
        let found = Linux { run, desktop: Desktop::Other }.read().unwrap();
        assert_eq!(found.iter().map(|f| (f.group.name.as_str(), f.active)).collect::<Vec<_>>(), [("", true)]);
    }

    /// A record that was changed cannot write another key.
    #[test]
    fn no_other_key_is_written() {
        pretend(&[]);
        let group =
            |value: &str| Group { name: NAME.into(), values: vec![("Proxy Config Script".into(), value.into())] };
        let error = Linux { run, desktop: SIX }.write(&group("a"), &group("b")).unwrap_err();
        assert!(error.contains("is no setting of a proxy") && SET.take().is_empty(), "{error}");
    }
}
