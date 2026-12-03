//! Opening a browser that the user has, with a profile of its own that uses an
//! account's HTTP proxy. The user's normal profile is never touched.
//!
//! A proxy that is set like this never falls back to a direct connection.
//! Browsers have one other way out, the UDP of WebRTC, and it is closed here.
//! It is HTTP and not SOCKS5, because browsers ask the user for the password
//! of an HTTP proxy. Chromium cannot send one to SOCKS5 at all.

use std::ffi::OsString;
use std::path::{Path, PathBuf};
use std::process::{Child, Command, Stdio};
use std::time::{Duration, Instant};

use tailsocks_backend::{Account, Process};

use crate::proxy_pick::{Client, Pick, pick};

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Kind {
    Chromium,
    Firefox,
}

#[derive(Clone, Debug, PartialEq)]
pub struct Browser {
    pub name: &'static str,
    pub kind: Kind,
    /// On macOS the folder of the app.
    pub program: PathBuf,
}

/// What opening a browser does.
#[derive(Debug, PartialEq)]
pub struct Plan {
    /// The folder of the profile.
    pub profile: PathBuf,
    /// Settings that Firefox reads from a file in its profile.
    pub user_js: Option<String>,
    pub program: PathBuf,
    pub args: Vec<OsString>,
}

/// The browsers of the system. Tests and demos have pretended ones.
pub trait Browsers: Send + Sync {
    fn find(&self) -> Vec<Browser>;
    /// Only after the user's click, and not on the window's thread.
    fn open(&self, plan: &Plan) -> Result<(), String>;
}

/// Name, kind, and where it is: the app on macOS, below the folders for
/// programs on Windows, and the commands on Linux.
type Known = (&'static str, Kind, &'static str, &'static str, &'static [&'static str]);

#[rustfmt::skip]
const KNOWN: &[Known] = &[
    ("Google Chrome", Kind::Chromium, "Google Chrome.app", r"Google\Chrome\Application\chrome.exe", &["google-chrome-stable", "google-chrome"]),
    ("Chromium", Kind::Chromium, "Chromium.app", r"Chromium\Application\chrome.exe", &["chromium", "chromium-browser"]),
    ("Microsoft Edge", Kind::Chromium, "Microsoft Edge.app", r"Microsoft\Edge\Application\msedge.exe", &["microsoft-edge-stable", "microsoft-edge"]),
    ("Brave", Kind::Chromium, "Brave Browser.app", r"BraveSoftware\Brave-Browser\Application\brave.exe", &["brave-browser-stable", "brave-browser"]),
    ("Vivaldi", Kind::Chromium, "Vivaldi.app", r"Vivaldi\Application\vivaldi.exe", &["vivaldi-stable", "vivaldi"]),
    ("Firefox", Kind::Firefox, "Firefox.app", r"Mozilla Firefox\firefox.exe", &["firefox", "firefox-esr"]),
];

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
enum System {
    Windows,
    Mac,
    Linux,
}

const SYSTEM: System = if cfg!(windows) {
    System::Windows
} else if cfg!(target_os = "macos") {
    System::Mac
} else {
    System::Linux
};

/// `folders` are those where the system has programs.
fn find(system: System, folders: &[PathBuf]) -> Vec<Browser> {
    let first = |&(name, kind, mac, windows, linux): &Known| {
        let names = match system {
            System::Windows => &[windows][..],
            System::Mac => &[mac],
            System::Linux => linux,
        };
        // A relative folder in PATH would be about wherever the app runs.
        let mut all = names.iter().flat_map(|n| folders.iter().filter(|f| f.is_absolute()).map(move |f| f.join(n)));
        let there =
            |path: &PathBuf| if system == System::Mac { path.is_dir() } else { path.is_file() && !is_snap(path) };
        all.find(there).map(|program| Browser { name, kind, program })
    };
    KNOWN.iter().filter_map(first).collect()
}

/// A snap may not use our folder for its profile. Ubuntu also has small
/// scripts that only start a snap.
fn is_snap(program: &Path) -> bool {
    use std::io::Read;
    let real = program.canonicalize().unwrap_or_else(|_| program.into());
    let mut start = Vec::new();
    if let Ok(file) = std::fs::File::open(&real) {
        let _ = file.take(4096).read_to_end(&mut start);
    }
    let script = start.starts_with(b"#!") && start.windows(6).any(|part| part == b"/snap/");
    program.starts_with("/snap") || real.file_name().is_some_and(|name| name == "snap") || script
}

/// Only then does its proxy lead to the network of the account: one that is
/// not connected connects directly.
pub fn is_connected(account: &Account) -> bool {
    account.process == Process::Running && account.state == "Running"
}

/// `profiles` is the folder for all of our profiles. `None` if the proxy's
/// address is not one that the layer sends.
pub fn plan(browser: &Browser, profiles: &Path, account: &Account) -> Option<Plan> {
    plan_on(SYSTEM, browser, profiles, account)
}

fn plan_on(system: System, browser: &Browser, profiles: &Path, account: &Account) -> Option<Plan> {
    // SOCKS5 unless the proxies have a password: a browser cannot hold it.
    let proxy = match pick(account, Client::Browser) {
        Pick::Socks(address) => Proxy::Socks(address),
        Pick::Http(address) => Proxy::Http(address),
        Pick::NeedsHttp | Pick::NoAddress => return None,
    };
    let is_id = !account.id.is_empty() && account.id.chars().all(|c| c.is_ascii_alphanumeric());
    if !is_id {
        return None; // it becomes a part of a path
    }
    // The browsers cannot share a profile.
    let name = browser.name.to_lowercase().replace(' ', "-");
    let profile = profiles.join(format!("{}-{name}", account.id));
    let with_profile = |option: &str| {
        let mut arg = OsString::from(option);
        arg.push(&profile);
        arg
    };
    let (own, user_js): (Vec<OsString>, _) = match browser.kind {
        Kind::Chromium => {
            let args = vec![
                with_profile("--user-data-dir="),
                // socks5:// asks the names through the proxy too.
                format!("--proxy-server={}", proxy.chromium()).into(),
                // An older and a newer name. Chromium ignores what it does not know.
                "--force-webrtc-ip-handling-policy=disable_non_proxied_udp".into(),
                "--webrtc-ip-handling-policy=disable_non_proxied_udp".into(),
                "--no-first-run".into(),
                "--no-default-browser-check".into(),
            ];
            (args, None)
        }
        Kind::Firefox => {
            let args = vec!["-no-remote".into(), "-profile".into(), profile.clone().into()];
            (args, Some(user_js(proxy)))
        }
    };
    let (program, args) = if system == System::Mac {
        // Not its program directly: macOS would take the browser for a part
        // of TailSocks, for example when it asks for permissions.
        let mut args: Vec<OsString> = vec!["-n".into(), "-a".into(), browser.program.clone().into(), "--args".into()];
        args.extend(own);
        ("/usr/bin/open".into(), args)
    } else {
        (browser.program.clone(), own)
    };
    Some(Plan { profile, user_js, program, args })
}

/// Firefox reads it at every start, after its own settings. Its own rule
/// already keeps localhost away from the proxy.
fn user_js(proxy: Proxy) -> String {
    let (address, kind) = match proxy {
        Proxy::Socks(address) => (address, "socks"),
        Proxy::Http(address) => (address, "http"),
    };
    let (host, port) = (format!("\"{}\"", address.ip()), address.port().to_string());
    let own: Vec<(String, String)> = if kind == "socks" {
        // The names are asked through the proxy, and Firefox never goes
        // direct. It reads no SOCKS5 login from a file: that is why a proxy
        // with a password gets HTTP, see proxy_pick.
        vec![
            ("network.proxy.socks".into(), host),
            ("network.proxy.socks_port".into(), port),
            ("network.proxy.socks_version".into(), "5".into()),
            ("network.proxy.socks_remote_dns".into(), "true".into()),
        ]
    } else {
        ["http", "ssl"]
            .iter()
            .flat_map(|name| {
                [(format!("network.proxy.{name}"), host.clone()), (format!("network.proxy.{name}_port"), port.clone())]
            })
            .collect()
    };
    let settings =
        [("network.proxy.type", "1")].into_iter().map(|(a, b)| (a.to_owned(), b.to_owned())).chain(own).chain(
            [
                ("network.proxy.no_proxies_on", "\"\""),
                // It must not connect directly if the proxy does not work.
                ("network.proxy.failover_direct", "false"),
                ("network.proxy.allow_bypass", "false"),
                ("media.peerconnection.ice.proxy_only", "true"),
                ("network.dns.disablePrefetch", "true"),
            ]
            .map(|(a, b)| (a.to_owned(), b.to_owned())),
        );
    let line = |(name, value): (String, String)| format!("user_pref(\"{name}\", {value});\n");
    "// TailSocks writes this file before each start.\n".to_owned() + &settings.map(line).collect::<String>()
}

/// What a browser gets, from [`pick`].
#[derive(Clone, Copy)]
enum Proxy {
    Socks(std::net::SocketAddr),
    Http(std::net::SocketAddr),
}

impl Proxy {
    fn chromium(self) -> String {
        match self {
            Proxy::Socks(address) => format!("socks5://{address}"),
            Proxy::Http(address) => format!("http://{address}"),
        }
    }
}

pub struct Real;

impl Browsers for Real {
    fn find(&self) -> Vec<Browser> {
        let folders: Vec<PathBuf> = if cfg!(windows) {
            let names = ["ProgramFiles", "ProgramFiles(x86)", "ProgramW6432", "LocalAppData"];
            names.iter().filter_map(std::env::var_os).map(PathBuf::from).collect()
        } else if cfg!(target_os = "macos") {
            let own = dirs::home_dir().map(|home| home.join("Applications"));
            std::iter::once("/Applications".into()).chain(own).collect()
        } else {
            std::env::split_paths(&std::env::var_os("PATH").unwrap_or_default()).collect()
        };
        find(SYSTEM, &folders)
    }

    fn open(&self, plan: &Plan) -> Result<(), String> {
        prepare(plan)?;
        let mut command = Command::new(&plan.program);
        command.args(&plan.args).stdin(Stdio::null()).stdout(Stdio::null()).stderr(Stdio::null());
        #[cfg(unix)]
        std::os::unix::process::CommandExt::process_group(&mut command, 0);
        start(command, Duration::from_secs(2))
    }
}

fn prepare(plan: &Plan) -> Result<(), String> {
    let failed = |e: std::io::Error| format!("{}: {e}", plan.profile.display());
    let mut folder = std::fs::DirBuilder::new();
    folder.recursive(true);
    #[cfg(unix)]
    std::os::unix::fs::DirBuilderExt::mode(&mut folder, 0o700);
    folder.create(&plan.profile).map_err(failed)?;
    if let Some(text) = &plan.user_js {
        std::fs::write(plan.profile.join("user.js"), text).map_err(failed)?;
    }
    Ok(())
}

/// Returns an error only if the program ends with one within `time`. Later it
/// is the user who sees it.
fn start(mut command: Command, time: Duration) -> Result<(), String> {
    let name = command.get_program().to_string_lossy().into_owned();
    let mut child = command.spawn().map_err(|e| format!("{name}: {e}"))?;
    let began = Instant::now();
    while began.elapsed() < time {
        match child.try_wait() {
            Ok(None) => std::thread::sleep(Duration::from_millis(50)),
            Ok(Some(status)) if status.success() => return Ok(()),
            Ok(Some(status)) => return Err(format!("{name}: {status}")),
            Err(e) => return Err(format!("{name}: {e}")),
        }
    }
    std::thread::spawn(move || Child::wait(&mut child)); // so that it does not stay as a zombie
    Ok(())
}

/// Opens nothing.
pub struct Pretended;

impl Browsers for Pretended {
    fn find(&self) -> Vec<Browser> {
        let browser = |name, kind| Browser { name, kind, program: name.into() };
        vec![browser("Google Chrome", Kind::Chromium), browser("Firefox", Kind::Firefox)]
    }

    fn open(&self, _: &Plan) -> Result<(), String> {
        Ok(())
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn account() -> Account {
        Account {
            id: "0123456789ab".into(),
            socks_addr: "127.0.0.1:1055".into(),
            http_addr: "127.0.0.1:1056".into(),
            ..Account::default()
        }
    }

    fn with_password(on: bool, http_off: bool) -> Account {
        let mut a = account();
        (a.options.proxy_auth, a.options.http_off) = (on, http_off);
        if http_off {
            a.http_addr.clear();
        }
        a
    }

    fn browser(kind: Kind) -> Browser {
        let name = if kind == Kind::Firefox { "Firefox" } else { "Google Chrome" };
        Browser { name, kind, program: "/opt/a browser".into() }
    }

    fn texts(plan: &Plan) -> Vec<&str> {
        plan.args.iter().map(|arg| arg.to_str().unwrap()).collect()
    }

    #[test]
    fn chromium_uses_only_the_proxy() {
        let profiles = Path::new("/home/me/the data");
        for system in [System::Windows, System::Linux, System::Mac] {
            let plan = plan_on(system, &browser(Kind::Chromium), profiles, &account()).unwrap();
            assert_eq!(plan.profile, profiles.join("0123456789ab-google-chrome"));
            let profile = format!("--user-data-dir={}", plan.profile.display());
            let all = texts(&plan);
            let own = if system == System::Mac {
                assert_eq!(plan.program, Path::new("/usr/bin/open"));
                assert_eq!(all[..4], ["-n", "-a", "/opt/a browser", "--args"]);
                &all[4..]
            } else {
                assert_eq!(plan.program, Path::new("/opt/a browser"));
                &all[..]
            };
            assert_eq!(own[..2], [profile.as_str(), "--proxy-server=socks5://127.0.0.1:1055"]);
            for option in ["--force-webrtc-ip-handling-policy", "--webrtc-ip-handling-policy"] {
                assert!(own.contains(&format!("{option}=disable_non_proxied_udp").as_str()), "{own:?}");
            }
            assert!(!own.iter().any(|arg| arg.contains("bypass")), "{own:?}");
            assert_eq!(plan.user_js, None);
        }
    }

    #[test]
    fn firefox_uses_only_the_proxy() {
        let plan = plan_on(System::Linux, &browser(Kind::Firefox), Path::new("/p"), &account()).unwrap();
        assert_eq!(texts(&plan), ["-no-remote", "-profile", plan.profile.to_str().unwrap()]);
        let settings = plan.user_js.unwrap();
        for line in [
            "user_pref(\"network.proxy.type\", 1);",
            "user_pref(\"network.proxy.socks\", \"127.0.0.1\");",
            "user_pref(\"network.proxy.socks_port\", 1055);",
            "user_pref(\"network.proxy.socks_version\", 5);",
            "user_pref(\"network.proxy.socks_remote_dns\", true);",
            "user_pref(\"network.proxy.no_proxies_on\", \"\");",
            "user_pref(\"network.proxy.failover_direct\", false);",
            "user_pref(\"media.peerconnection.ice.proxy_only\", true);",
        ] {
            assert!(settings.lines().any(|l| l == line), "{line} in {settings}");
        }
    }

    #[test]
    fn a_password_needs_http_and_never_goes_without_it() {
        let chrome = browser(Kind::Chromium);
        let plan = |a: &Account| plan_on(System::Linux, &chrome, Path::new("/p"), a);
        // HTTP on: the browser asks for the password.
        assert!(texts(&plan(&with_password(true, false)).unwrap()).contains(&"--proxy-server=http://127.0.0.1:1056"));
        // HTTP off: no plan, and no silent fallback to SOCKS5 or direct.
        assert_eq!(plan(&with_password(true, true)), None);
        let firefox = plan_on(System::Linux, &browser(Kind::Firefox), Path::new("/p"), &with_password(true, false));
        let settings = firefox.unwrap().user_js.unwrap();
        assert!(settings.contains("network.proxy.http_port\", 1056") && !settings.contains("socks"), "{settings}");
    }

    #[test]
    fn a_strange_account_gives_no_plan() {
        for (id, address) in [
            ("", "127.0.0.1:1056"),
            ("../x", "127.0.0.1:1056"),
            ("a1", ""),
            ("a1", "127.0.0.1"),
            ("a1", "x y:1"),
            ("a1", "127.0.0.1:1 --x"),
        ] {
            let a = Account { id: id.into(), socks_addr: address.into(), ..Account::default() };
            assert_eq!(plan(&browser(Kind::Chromium), Path::new("/p"), &a), None, "{id} {address}");
        }
    }

    #[test]
    fn only_a_connected_account_can_be_used() {
        for (process, state, yes) in [
            (Process::Running, "Running", true),
            (Process::Running, "Stopped", false),
            (Process::Running, "", false),
            (Process::Starting, "Running", false),
            (Process::Stopped, "", false),
        ] {
            assert_eq!(is_connected(&Account { process, state: state.into(), ..Account::default() }), yes);
        }
    }

    struct Folder(PathBuf);

    impl Folder {
        fn new(name: &str) -> Folder {
            let dir = std::env::temp_dir().join(format!("tailsocks-browser-{name}-{}", std::process::id()));
            std::fs::create_dir_all(&dir).unwrap();
            Folder(dir)
        }
    }

    impl Drop for Folder {
        fn drop(&mut self) {
            let _ = std::fs::remove_dir_all(&self.0);
        }
    }

    #[test]
    fn finds_what_is_installed() {
        let dir = Folder::new("find");
        let (one, two) = (dir.0.join("one"), dir.0.join("two"));
        std::fs::create_dir_all(one.join("Google Chrome.app")).unwrap();
        std::fs::create_dir_all(two.join("Google Chrome.app")).unwrap();
        std::fs::create_dir_all(one.join("chromium")).unwrap();
        for (file, text) in [
            ("firefox", "#!/bin/sh\nexec /snap/bin/firefox \"$@\"\n"),
            ("google-chrome", "#!/bin/bash\nexec /opt/google/chrome/chrome\n"),
            ("brave-browser", "\x7fELF /snap/"),
        ] {
            std::fs::write(two.join(file), text).unwrap();
        }
        let folders = [PathBuf::from("relative"), one.clone(), two.clone()];
        let names = |system| -> Vec<_> { find(system, &folders).into_iter().map(|b| (b.name, b.program)).collect() };
        assert_eq!(names(System::Mac), [("Google Chrome", one.join("Google Chrome.app"))]);
        let linux = [("Google Chrome", two.join("google-chrome")), ("Brave", two.join("brave-browser"))];
        assert_eq!(names(System::Linux), linux, "no snap, and no folder");
        assert!(names(System::Windows).is_empty());
        assert!(is_snap(Path::new("/snap/bin/chromium")));
        #[cfg(unix)]
        {
            std::fs::write(two.join("snap"), "\x7fELF").unwrap();
            std::os::unix::fs::symlink(two.join("snap"), two.join("chromium")).unwrap();
            assert!(is_snap(&two.join("chromium")), "a link to the program that starts all snaps");
        }
    }

    /// Nothing is started.
    #[test]
    fn the_profile_is_made_first() {
        let dir = Folder::new("profile");
        let profiles = dir.0.join("a/b");
        let mut a = account();
        let make = |a: &Account| {
            let plan = plan(&browser(Kind::Firefox), &profiles, a).unwrap();
            prepare(&plan).unwrap();
            std::fs::read_to_string(plan.profile.join("user.js")).unwrap()
        };
        assert!(make(&a).contains("1055"));
        a.socks_addr = "127.0.0.1:2000".into();
        let new = make(&a);
        assert!(new.contains("2000") && !new.contains("1055"), "{new}");
        #[cfg(unix)]
        {
            use std::os::unix::fs::PermissionsExt;
            let mode = std::fs::metadata(profiles.join("0123456789ab-firefox")).unwrap().permissions().mode();
            assert_eq!(mode & 0o777, 0o700);
        }
        std::fs::write(dir.0.join("file"), "").unwrap();
        let bad = plan(&browser(Kind::Chromium), &dir.0.join("file"), &a).unwrap();
        assert!(prepare(&bad).unwrap_err().contains("file"));
    }

    /// With harmless programs instead of a browser.
    #[cfg(unix)]
    #[test]
    fn an_early_end_is_an_error() {
        let run = |text: &str| {
            let mut command = Command::new("/bin/sh");
            command.args(["-c", text]);
            start(command, Duration::from_millis(if text == "sleep 1" { 100 } else { 10_000 }))
        };
        assert_eq!((run("exit 0"), run("sleep 1")), (Ok(()), Ok(())));
        assert!(run("exit 3").unwrap_err().contains('3'));
        assert!(start(Command::new("/no/such/browser"), Duration::ZERO).unwrap_err().contains("/no/such/browser"));
    }
}
