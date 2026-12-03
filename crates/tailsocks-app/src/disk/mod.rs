//! The WebDAV proxy for other programs as a disk of this computer: "Connect as
//! disk" in Files → Shared folders → Other programs.
//!
//! - **macOS**: NetFS, the framework of Finder's "Connect to Server". The name
//!   and the password go to it in memory, see [`mac`].
//! - **Linux**: `gio mount` of gvfs, which reads them from its input, see
//!   [`linux`]. davfs2 is not used: without root it only mounts what an
//!   administrator has put in `/etc/fstab`.
//! - **Windows**: `tailsocks-mount.exe` with WinFsp, see [`win`]. Explorer
//!   would need a change for the whole computer to send a password over http.
//!
//! What is mounted is always asked of the system, never remembered from a
//! click. A disk belongs to the proxy with its port: ports of an account never
//! change by themselves. Everything that decides is a plain function here;
//! the system is behind [`Sys`], so the tests run anywhere.

use std::collections::{HashMap, HashSet};
use std::net::SocketAddr;
use std::path::PathBuf;
use std::sync::{Arc, Mutex};
use std::time::{Duration, Instant};

use eframe::egui;
use tailsocks_backend::{Account, Link, View};

use crate::general::General;
use crate::system::Task;

#[cfg(target_os = "linux")]
mod linux;
#[cfg(target_os = "macos")]
mod mac;
#[cfg(test)]
mod tests;
#[cfg(windows)]
mod win;

/// The proxy's user name, as on Android.
pub const USER: &str = "tailsocks";
/// WinFsp's own page of releases. Nothing is downloaded or installed here.
pub const WINFSP_PAGE: &str = "https://winfsp.dev/rel/";
/// How often the list of mounts is asked for while the page is seen.
const FRESH: Duration = Duration::from_secs(3);

/// A disk of one proxy. `path` is where programs find it: a folder, or a
/// drive such as `T:\`. It is empty if the system does not say.
#[derive(Clone, Debug, PartialEq, Eq)]
pub struct Mounted {
    pub port: u16,
    pub path: PathBuf,
}

/// A password that is never printed and is overwritten when it is dropped.
pub struct Secret(String);

impl Secret {
    pub fn new(password: String) -> Secret {
        Secret(password)
    }

    pub fn expose(&self) -> &str {
        &self.0
    }
}

impl std::fmt::Debug for Secret {
    fn fmt(&self, f: &mut std::fmt::Formatter) -> std::fmt::Result {
        f.write_str("Secret(…)")
    }
}

impl Drop for Secret {
    fn drop(&mut self) {
        // SAFETY: zeros are valid UTF-8.
        unsafe { self.0.as_bytes_mut() }.fill(0);
    }
}

/// What a disk is made from.
#[derive(Debug)]
pub struct Request {
    pub addr: SocketAddr,
    pub password: Secret,
}

/// What this system lacks for a disk.
#[allow(dead_code)] // each system has only some of them
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Missing {
    Gio,
    GvfsDav,
    WinFsp,
    Helper,
    System,
}

impl Missing {
    /// The message that says it.
    pub fn message(self) -> &'static str {
        match self {
            Missing::Gio => "disk-missing-gio",
            Missing::GvfsDav => "xfer-dav-no-webdav",
            Missing::WinFsp => "disk-missing-winfsp",
            Missing::Helper => "disk-missing-helper",
            Missing::System => "disk-missing-system",
        }
    }

    /// The official page where the user gets it.
    pub fn page(self) -> Option<&'static str> {
        (self == Missing::WinFsp).then_some(WINFSP_PAGE)
    }
}

/// The system: what it can do, what is mounted, mounting and unmounting. The
/// calls may take long and are never made while drawing.
pub trait Sys: Send + Sync {
    fn missing(&self) -> Option<Missing>;
    /// The disks of proxies on this computer.
    fn mounted(&self) -> Result<Vec<Mounted>, String>;
    fn connect(&self, request: &Request) -> Result<Mounted, String>;
    fn disconnect(&self, disk: &Mounted) -> Result<(), String>;
    /// Whether a disconnect that was refused, as files are open, can be
    /// forced. Only Windows' helper refuses.
    fn forces(&self) -> bool {
        false
    }
    /// Disconnects also with open files, whose changes may be lost.
    fn force(&self, disk: &Mounted) -> Result<(), String> {
        self.disconnect(disk)
    }
    /// The last change on the disk that the server refused or that did not
    /// reach it, with the reason, if the system says.
    fn report(&self, _port: u16) -> Option<String> {
        None
    }
}

/// For a demo and until `main` has the real one: it does nothing.
struct Nothing;

impl Sys for Nothing {
    fn missing(&self) -> Option<Missing> {
        Some(Missing::System)
    }

    fn mounted(&self) -> Result<Vec<Mounted>, String> {
        Ok(Vec::new())
    }

    fn connect(&self, _: &Request) -> Result<Mounted, String> {
        Err("not here".into())
    }

    fn disconnect(&self, _: &Mounted) -> Result<(), String> {
        Err("not here".into())
    }
}

/// This system's one.
pub fn system() -> Arc<dyn Sys> {
    #[cfg(target_os = "macos")]
    return Arc::new(mac::Mac);
    #[cfg(target_os = "linux")]
    return Arc::new(linux::Linux);
    #[cfg(windows)]
    return Arc::new(win::Win);
    #[cfg(not(any(target_os = "macos", target_os = "linux", windows)))]
    Arc::new(Nothing)
}

// ---- Plain functions -------------------------------------------------------

#[cfg(any(target_os = "macos", target_os = "linux", test))]
/// Whether a host is one of this computer.
fn is_loopback(host: &str) -> bool {
    let host = host.trim_start_matches('[').trim_end_matches(']');
    host.eq_ignore_ascii_case("localhost") || host.parse::<std::net::IpAddr>().is_ok_and(|ip| ip.is_loopback())
}

#[cfg(any(target_os = "macos", target_os = "linux", test))]
/// The port of an address such as `http://[user@]127.0.0.1:20001/`, if it is
/// one of `schemes` and of this computer. Nothing else is a proxy's.
pub fn port_of_url(text: &str, schemes: &[&str]) -> Option<u16> {
    let (scheme, rest) = text.trim().split_once("://")?;
    if !schemes.iter().any(|s| s.eq_ignore_ascii_case(scheme)) {
        return None;
    }
    let authority = rest.split('/').next()?;
    let host_port = authority.rsplit_once('@').map_or(authority, |(_, h)| h);
    let (host, port) = host_port.rsplit_once(':')?;
    let port: u16 = port.parse().ok().filter(|p| *p != 0)?;
    let path = &rest[authority.len()..];
    (is_loopback(host) && (path.is_empty() || path == "/")).then_some(port)
}

#[cfg(any(target_os = "macos", test))]
/// A mount of macOS, from `getmntinfo`: WebDAV of a proxy on this computer.
pub fn from_mount(kind: &str, from: &str, on: &str) -> Option<Mounted> {
    let port = (kind == "webdav").then(|| port_of_url(from, &["http"]))??;
    Some(Mounted { port, path: PathBuf::from(on) })
}

#[cfg(any(target_os = "linux", test))]
/// The ports of the proxies that `gio mount -l` lists, as in
/// `Mount(0): 127.0.0.1 -> dav://tailsocks@127.0.0.1:20001/`.
pub fn from_gio_list(out: &str) -> Vec<u16> {
    let mut ports: Vec<u16> = out
        .lines()
        .filter_map(|line| line.rsplit_once(" -> "))
        .filter_map(|(_, url)| port_of_url(url, &["dav"]))
        .collect();
    ports.sort_unstable();
    ports.dedup();
    ports
}

#[cfg(any(target_os = "linux", test))]
/// The port of a folder of gvfs-fuse, such as
/// `dav:host=127.0.0.1,port=20001,ssl=false,user=tailsocks`.
pub fn gvfs_port(name: &str) -> Option<u16> {
    let fields = name.strip_prefix("dav:")?;
    let get = |key: &str| fields.split(',').find_map(|f| f.strip_prefix(key)?.strip_prefix('='));
    if get("ssl").is_some_and(|ssl| ssl != "false") || !get("host").is_some_and(is_loopback) {
        return None;
    }
    get("port")?.parse().ok().filter(|p| *p != 0)
}

#[cfg(any(target_os = "linux", test))]
/// What `gio mount` gets as an argument: no name and no password.
pub fn gio_location(addr: SocketAddr) -> String {
    format!("dav://{addr}/")
}

#[cfg(any(target_os = "linux", test))]
/// What `gio mount` reads: it asks for the user, then for the password.
pub fn gio_input(password: &Secret) -> Secret {
    Secret(format!("{USER}\n{}\n", password.expose()))
}

#[cfg(any(target_os = "linux", test))]
/// What Linux lacks, if anything.
pub fn linux_missing(gio: bool, dav: bool) -> Option<Missing> {
    match (gio, dav) {
        (false, _) => Some(Missing::Gio),
        (true, false) => Some(Missing::GvfsDav),
        (true, true) => None,
    }
}

#[cfg(any(windows, test))]
/// What Windows lacks, if anything. WinFsp first: without it the helper is
/// of no use.
pub fn windows_missing(winfsp: bool, helper: bool) -> Option<Missing> {
    match (winfsp, helper) {
        (false, _) => Some(Missing::WinFsp),
        (true, false) => Some(Missing::Helper),
        (true, true) => None,
    }
}

#[cfg(test)]
/// The label of the helper's drive, by which it is found again.
pub fn label(port: u16) -> String {
    format!("TailSocks-{port}")
}

#[cfg(any(windows, test))]
pub fn port_of_label(label: &str) -> Option<u16> {
    label.strip_prefix("TailSocks-")?.parse().ok().filter(|p| *p != 0)
}

#[cfg(any(windows, test))]
/// What the app sets to stop the helper of a port.
pub fn stop_event(port: u16) -> String {
    format!(r"Local\TailSocks-Disk-{port}")
}

#[cfg(any(windows, test))]
/// What the app sets to stop the helper also with open files.
pub fn force_event(port: u16) -> String {
    format!(r"Local\TailSocks-Disk-{port}-force")
}

#[cfg(any(windows, test))]
/// The helper's arguments. The password is its input, never one of these.
pub fn helper_args(addr: SocketAddr, status: &std::path::Path) -> Vec<String> {
    let status = status.display().to_string();
    vec!["-url".into(), format!("http://{addr}/"), "-user".into(), USER.into(), "-status".into(), status]
}

#[cfg(any(windows, test))]
/// Where the helper of a port keeps its status. The same after a restart of
/// the app, as the helper outlives it.
pub fn status_file(port: u16) -> PathBuf {
    std::env::temp_dir().join(format!("tailsocks-disk-{port}.json"))
}

#[cfg(any(windows, test))]
/// What the helper says after "mounted", see `go/cmd/tailsocks-mount`.
/// Times are Unix milliseconds.
#[derive(Clone, Debug, Default, PartialEq, Eq, serde::Deserialize)]
pub struct HelperStatus {
    #[serde(default)]
    pub failed: String,
    #[serde(default)]
    pub failed_at: i64,
    #[serde(default)]
    pub refused: String,
    #[serde(default)]
    pub refused_at: i64,
}

#[cfg(any(windows, test))]
/// The helper's status file. A missing or broken one says nothing.
pub fn helper_status(text: &str) -> HelperStatus {
    serde_json::from_str(text).unwrap_or_default()
}

#[cfg(any(windows, test))]
/// What a disconnect came to, from what the system lists and the helper's
/// status since `before` (its `refused_at` when the disconnect was asked
/// for). `None` is not yet.
pub fn disconnect_result(still: bool, status: &HelperStatus, before: i64) -> Option<Result<(), String>> {
    if !still {
        return Some(Ok(()));
    }
    (status.refused_at > before && !status.refused.is_empty()).then(|| Err(status.refused.clone()))
}

#[cfg(any(windows, test))]
/// The helper's one line: `mounted X:` or `error: …`.
pub fn helper_answer(line: &str) -> Result<PathBuf, String> {
    let line = line.trim();
    if let Some(drive) = line.strip_prefix("mounted ") {
        let ok = drive.len() == 2 && drive.as_bytes()[0].is_ascii_uppercase() && drive.ends_with(':');
        return if ok { Ok(PathBuf::from(format!("{drive}\\"))) } else { Err(format!("tailsocks-mount: {line}")) };
    }
    let why = line.strip_prefix("error: ").unwrap_or(line);
    Err(if why.is_empty() { "tailsocks-mount ended without an answer".into() } else { why.to_owned() })
}

/// The port of an account's proxy while it is open and the account runs.
fn open_port(account: &Account) -> Option<u16> {
    let proxy = account.drive_proxy.as_ref()?;
    let addr: SocketAddr = proxy.addr.parse().ok()?;
    (account.state == "Running" && proxy.state == "open" && addr.ip().is_loopback()).then_some(addr.port())
}

/// Whether the account is known to be stopped, or its proxy to be closed.
/// Anything else, also starting again, keeps its disk.
fn has_stopped(account: &Account) -> bool {
    let closed = account.drive_proxy.as_ref().is_some_and(|proxy| proxy.state == "off");
    closed || matches!(account.state.as_str(), "Stopped" | "NeedsLogin" | "NeedsMachineAuth")
}

/// The proxies whose disks are open, by account, and the ports whose disks to
/// disconnect now. Without the layer nothing is known, so nothing changes.
pub fn step(before: &HashMap<String, u16>, link: &Link, accounts: &[Account]) -> (HashMap<String, u16>, Vec<u16>) {
    if *link != Link::Connected {
        return (before.clone(), Vec::new());
    }
    let mut now = HashMap::new();
    let mut gone = Vec::new();
    for (id, &port) in before {
        match accounts.iter().find(|a| a.id == *id) {
            None => gone.push(port),
            Some(a) if has_stopped(a) => gone.push(port),
            Some(_) => {
                now.insert(id.clone(), port);
            }
        }
    }
    for a in accounts {
        if let Some(port) = open_port(a) {
            now.insert(a.id.clone(), port);
        }
    }
    gone.retain(|port| !now.values().any(|p| p == port));
    gone.sort_unstable();
    gone.dedup();
    (now, gone)
}

/// The ports of all proxies that are known, to disconnect them when the app
/// quits. A disk of another port is not ours to touch.
pub fn known_ports(watched: &HashMap<String, u16>, accounts: &[Account]) -> HashSet<u16> {
    let of_accounts = accounts.iter().filter_map(|a| {
        let addr: SocketAddr = a.drive_proxy.as_ref()?.addr.parse().ok()?;
        addr.ip().is_loopback().then_some(addr.port())
    });
    watched.values().copied().chain(of_accounts).collect()
}

// ---- What the app keeps ----------------------------------------------------

#[derive(Default)]
struct Known {
    list: Option<Result<Vec<Mounted>, String>>,
    /// The last failed change of each disk in `list`, by port.
    reports: HashMap<u16, String>,
    at: Option<Instant>,
    asking: bool,
    missing: Option<Option<Missing>>,
}

/// The disks, for the window and for what runs without it.
pub struct Disks {
    sys: Arc<dyn Sys>,
    general: Option<Arc<General>>,
    known: Mutex<Known>,
    watched: Mutex<HashMap<String, u16>>,
    /// Why a disk could not be disconnected by itself, by port.
    problems: Mutex<HashMap<u16, String>>,
    /// Without settings, as in a test.
    disconnect: Mutex<bool>,
}

impl Default for Disks {
    fn default() -> Disks {
        Disks::with(Arc::new(Nothing), None)
    }
}

impl Disks {
    pub fn with(sys: Arc<dyn Sys>, general: Option<Arc<General>>) -> Disks {
        Disks {
            sys,
            general,
            known: Mutex::default(),
            watched: Mutex::default(),
            problems: Mutex::default(),
            disconnect: Mutex::new(true),
        }
    }

    /// Whether a disk is disconnected when its account stops and when the app
    /// quits. On by default.
    pub fn disconnects(&self) -> bool {
        match &self.general {
            Some(general) => general.settings().disk_disconnect,
            None => *self.disconnect.lock().unwrap(),
        }
    }

    pub fn set_disconnects(&self, on: bool) {
        match &self.general {
            Some(general) => general.change(|s| s.disk_disconnect = on),
            None => *self.disconnect.lock().unwrap() = on,
        }
    }

    /// What the system lacks. `again` asks it once more.
    pub fn missing(&self, again: bool) -> Option<Missing> {
        let mut known = self.known.lock().unwrap();
        if again || known.missing.is_none() {
            known.missing = Some(self.sys.missing());
        }
        known.missing.flatten()
    }

    /// The next [`Disks::list`] asks the system.
    pub fn stale(&self) {
        self.known.lock().unwrap().at = None;
    }

    /// What is mounted, as last known. It asks the system again in the
    /// background if that was a while ago. `None` is not known yet.
    pub fn list(self: &Arc<Self>, ctx: &egui::Context) -> Option<Result<Vec<Mounted>, String>> {
        let mut known = self.known.lock().unwrap();
        let old = known.at.is_none_or(|at| at.elapsed() >= FRESH);
        if old && !known.asking {
            known.asking = true;
            let (disks, ctx) = (self.clone(), ctx.clone());
            std::thread::spawn(move || {
                let list = disks.sys.mounted();
                let ports = list.iter().flatten().map(|disk| disk.port);
                let reports = ports.filter_map(|port| Some((port, disks.sys.report(port)?))).collect();
                let mut known = disks.known.lock().unwrap();
                (known.list, known.at, known.asking) = (Some(list), Some(Instant::now()), false);
                known.reports = reports;
                drop(known);
                ctx.request_repaint();
            });
        }
        if old {
            ctx.request_repaint_after(FRESH);
        }
        known.list.clone()
    }

    /// Only whether it worked: the list says where.
    pub fn connect(self: &Arc<Self>, ctx: &egui::Context, request: Request) -> Task<Result<(), String>> {
        let disks = self.clone();
        self.problems.lock().unwrap().remove(&request.addr.port());
        Task::run(ctx, move || {
            let result = disks.sys.connect(&request).map(|_| ());
            disks.stale();
            result
        })
    }

    /// `force` disconnects also with open files; see [`Disks::forces`].
    pub fn disconnect(self: &Arc<Self>, ctx: &egui::Context, disk: Mounted, force: bool) -> Task<Result<(), String>> {
        let disks = self.clone();
        self.problems.lock().unwrap().remove(&disk.port);
        Task::run(ctx, move || {
            let result = if force { disks.sys.force(&disk) } else { disks.sys.disconnect(&disk) };
            disks.stale();
            result
        })
    }

    /// Whether a refused disconnect can be forced.
    pub fn forces(&self) -> bool {
        self.sys.forces()
    }

    /// The last change on the disk of this port that failed, as last known.
    pub fn report(&self, port: u16) -> Option<String> {
        self.known.lock().unwrap().reports.get(&port).cloned()
    }

    /// Why the disk of this port could not be disconnected by itself.
    pub fn problem(&self, port: u16) -> Option<String> {
        self.problems.lock().unwrap().get(&port).cloned()
    }

    /// Disconnects the disks of accounts that have stopped, if that is wanted.
    /// Call it with and without a window. It never waits.
    pub fn watch(self: &Arc<Self>, view: &View) {
        let gone = {
            let mut watched = self.watched.lock().unwrap();
            let (now, gone) = step(&watched, &view.link, &view.snapshot.accounts);
            *watched = now;
            gone
        };
        if gone.is_empty() || !self.disconnects() {
            return;
        }
        let disks = self.clone();
        std::thread::spawn(move || disks.disconnect_ports(&gone.into_iter().collect()));
    }

    /// Disconnects what is mounted of these ports, and keeps what failed.
    fn disconnect_ports(&self, ports: &HashSet<u16>) {
        let mounted = match self.sys.mounted() {
            Ok(mounted) => mounted,
            Err(why) => {
                let mut problems = self.problems.lock().unwrap();
                problems.extend(ports.iter().map(|port| (*port, why.clone())));
                return;
            }
        };
        for disk in mounted.into_iter().filter(|disk| ports.contains(&disk.port)) {
            if let Err(why) = self.sys.disconnect(&disk) {
                eprintln!("tailsocks-desktop: the disk at {}: {why}", disk.path.display());
                self.problems.lock().unwrap().insert(disk.port, why);
            }
        }
        self.stale();
    }

    /// When the app quits: disconnects the disks of all known proxies, if that
    /// is wanted. It waits for `limit` at most, so quitting never hangs.
    pub fn quit(self: &Arc<Self>, view: &View, limit: Duration) {
        if !self.disconnects() {
            return;
        }
        let ports = known_ports(&self.watched.lock().unwrap(), &view.snapshot.accounts);
        if ports.is_empty() {
            return;
        }
        let (disks, (sent, done)) = (self.clone(), std::sync::mpsc::channel());
        std::thread::spawn(move || {
            disks.disconnect_ports(&ports);
            let _ = sent.send(());
        });
        if done.recv_timeout(limit).is_err() {
            eprintln!("tailsocks-desktop: disks were not disconnected within {limit:?}");
        }
    }
}
