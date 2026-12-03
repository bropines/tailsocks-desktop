//! Opens our own WebDAV proxy in the system's file manager. It only gets the
//! address: no user name and no password. The system asks for them, and the
//! user pastes what they have copied.
//!
//! - **macOS**: Finder takes no `http` link. `mount volume` of AppleScript
//!   does what "Connect to Server" does. Then Finder shows what was mounted.
//! - **Linux**: the file manager's D-Bus service, as for showing a file. Its
//!   address needs another scheme in KDE. The others need WebDAV of gvfs.
//! - **Windows**: Explorer sends no password to such an address, unless it is
//!   allowed for the whole computer, which we never do.

use std::net::SocketAddr;

/// The scheme that the file manager of a desktop knows, and whether it needs
/// gvfs. `desktop` is XDG_CURRENT_DESKTOP, which can have several names.
fn scheme(desktop: &str) -> Option<(&'static str, bool)> {
    const GVFS: [&str; 7] = ["GNOME", "UNITY", "X-CINNAMON", "MATE", "XFCE", "BUDGIE", "PANTHEON"];
    let has = |name: &str| desktop.split(':').any(|one| one.eq_ignore_ascii_case(name));
    match () {
        () if has("KDE") => Some(("webdav", false)),
        () if GVFS.iter().any(|name| has(name)) => Some(("dav", true)),
        () => None,
    }
}

/// The message that says why the file manager cannot open it. `gvfs` says
/// whether gvfs has WebDAV.
fn why_not(os: &str, desktop: &str, gvfs: bool) -> Option<&'static str> {
    match (os, scheme(desktop)) {
        ("macos", _) => None,
        ("windows", _) => Some("xfer-dav-windows"),
        ("linux", Some((_, true))) if !gvfs => Some("xfer-dav-no-webdav"),
        ("linux", Some(_)) => None,
        _ => Some("xfer-dav-unknown"),
    }
}

fn desktop() -> String {
    std::env::var("XDG_CURRENT_DESKTOP").unwrap_or_default()
}

/// The same for this system. It only looks at files.
pub fn refusal() -> Option<&'static str> {
    let dirs = std::env::var_os("XDG_DATA_DIRS").filter(|dirs| !dirs.is_empty());
    let dirs = dirs.unwrap_or_else(|| "/usr/local/share:/usr/share".into());
    let gvfs = || std::env::split_paths(&dirs).any(|dir| dir.join("gvfs/mounts/dav.mount").is_file());
    why_not(std::env::consts::OS, &desktop(), cfg!(target_os = "linux") && gvfs())
}

/// Only an address of this computer, and one with a port.
pub fn is_own(addr: SocketAddr) -> bool {
    addr.ip().is_loopback() && addr.port() != 0
}

/// It may take long: on macOS it waits until the user has answered the
/// system. That the user cancels there is no error.
pub fn open(addr: SocketAddr) -> Result<(), String> {
    if !is_own(addr) {
        return Err(format!("{addr} is not an address of this computer"));
    }
    imp::open(addr)
}

/// All that the script gets.
#[cfg(any(target_os = "macos", test))]
fn script(addr: SocketAddr) -> String {
    format!("POSIX path of (mount volume \"http://{addr}/\")")
}

/// Where it was mounted, if that is what the script says.
#[cfg(any(target_os = "macos", all(test, unix)))]
fn mounted(said: &str) -> Option<std::path::PathBuf> {
    let path = std::path::Path::new(said.trim_end_matches('\n'));
    let volumes = std::path::Path::new("/Volumes");
    let parts = path.components().count();
    (path.parent() == Some(volumes) && parts == 3 && path.file_name().is_some()).then(|| path.to_owned())
}

#[cfg(target_os = "macos")]
mod imp {
    use std::net::SocketAddr;
    use std::process::{Command, Output, Stdio};

    use crate::backup::file::short;

    /// "User canceled."
    const CANCELED: &str = "(-128)";

    fn run(program: &str, args: &[&std::ffi::OsStr]) -> Result<Output, String> {
        let out = Command::new(program).args(args).stdin(Stdio::null()).output();
        out.map_err(|e| format!("{program}: {e}"))
    }

    fn failed(out: &Output) -> String {
        short(String::from_utf8_lossy(&out.stderr).trim(), 300)
    }

    pub fn open(addr: SocketAddr) -> Result<(), String> {
        let out = run("/usr/bin/osascript", &["-e".as_ref(), super::script(addr).as_ref()])?;
        if !out.status.success() {
            let why = failed(&out);
            return if why.contains(CANCELED) { Ok(()) } else { Err(why) };
        }
        let said = String::from_utf8_lossy(&out.stdout);
        let path = super::mounted(&said).ok_or_else(|| format!("mounted as {}", short(&said, 100)))?;
        // Only Finder, so that nothing in it is ever started.
        let shown = run("/usr/bin/open", &["-b".as_ref(), "com.apple.finder".as_ref(), path.as_os_str()])?;
        if shown.status.success() { Ok(()) } else { Err(failed(&shown)) }
    }
}

#[cfg(target_os = "linux")]
mod imp {
    use std::net::SocketAddr;

    pub fn open(addr: SocketAddr) -> Result<(), String> {
        const NAME: &str = "org.freedesktop.FileManager1";
        let (scheme, _) = super::scheme(&super::desktop()).ok_or("this desktop is not known")?;
        let show = || -> zbus::Result<()> {
            let bus = zbus::blocking::Connection::session()?;
            let folders = (vec![format!("{scheme}://{addr}/")], "");
            bus.call_method(Some(NAME), "/org/freedesktop/FileManager1", Some(NAME), "ShowFolders", &folders)?;
            Ok(())
        };
        show().map_err(|e| e.to_string())
    }
}

#[cfg(not(any(target_os = "macos", target_os = "linux")))]
mod imp {
    pub fn open(_: std::net::SocketAddr) -> Result<(), String> {
        Err("the file manager of this system cannot open it".into())
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn says_why_it_is_not_possible() {
        for (os, desktop, gvfs, why) in [
            ("macos", "", false, None),
            ("windows", "KDE", true, Some("xfer-dav-windows")),
            ("linux", "KDE", false, None),
            ("linux", "ubuntu:GNOME", true, None),
            ("linux", "ubuntu:GNOME", false, Some("xfer-dav-no-webdav")),
            ("linux", "X-Cinnamon", false, Some("xfer-dav-no-webdav")),
            ("linux", "sway", true, Some("xfer-dav-unknown")),
            ("linux", "", true, Some("xfer-dav-unknown")),
            ("freebsd", "KDE", true, Some("xfer-dav-unknown")),
        ] {
            assert_eq!(why_not(os, desktop, gvfs), why, "{os} {desktop:?} {gvfs}");
        }
        assert_eq!((scheme("KDE"), scheme("XFCE")), (Some(("webdav", false)), Some(("dav", true))));
    }

    /// Nothing is started for another one.
    #[test]
    fn only_an_address_of_this_computer_is_opened() {
        for other in ["192.168.1.5:80", "100.100.100.100:8080", "0.0.0.0:80", "[::]:80", "127.0.0.1:0", "8.8.8.8:80"] {
            let addr: SocketAddr = other.parse().unwrap();
            assert!(!is_own(addr) && open(addr).unwrap_err().contains("not an address"), "{other}");
        }
        assert!(is_own("127.0.0.1:20001".parse().unwrap()) && is_own("[::1]:5".parse().unwrap()));
    }

    /// The whole text, so there is no place for a name or a password.
    #[test]
    fn the_script_has_only_the_address() {
        let script = script("127.0.0.1:20001".parse().unwrap());
        assert_eq!(script, "POSIX path of (mount volume \"http://127.0.0.1:20001/\")");
    }

    #[cfg(unix)]
    #[test]
    fn only_a_mounted_volume_is_shown() {
        assert_eq!(mounted("/Volumes/127.0.0.1/\n").as_deref(), Some("/Volumes/127.0.0.1".as_ref()));
        for other in ["", "/", "/Volumes", "/Volumes/", "/Volumes/a/b", "/Volumes/..", "/Applications/a.app", "a"] {
            assert_eq!(mounted(other), None, "{other:?}");
        }
    }
}
