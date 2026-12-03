//! Whether there was a file dialog on Linux. rfd 0.18 answers the same if the
//! user cancels and if there was none. It asks the portal through libdbus,
//! which it loads while it runs, and if that fails it starts zenity. So after
//! an empty answer this looks whether one of them is there.
//!
//! It cannot know of a portal or a zenity that is there but shows no dialog.

use std::ffi::OsStr;
use std::os::unix::fs::PermissionsExt;

/// Whether rfd can show a dialog with what there is. `portal` is only asked if
/// that decides it.
fn possible(zenity: bool, libdbus: bool, portal: impl FnOnce() -> bool) -> bool {
    zenity || (libdbus && portal())
}

/// Whether a program can be started by its name.
fn is_program(name: &str, path: &OsStr) -> bool {
    let is_one = |file: std::fs::Metadata| file.is_file() && file.permissions().mode() & 0o111 != 0;
    std::env::split_paths(path).any(|folder| folder.join(name).metadata().is_ok_and(is_one))
}

/// rfd keeps it loaded. `maps` is what Linux says about this process.
fn is_loaded(library: &str, maps: &[u8]) -> bool {
    maps.windows(library.len()).any(|part| part == library.as_bytes())
}

/// Call it on another thread than the window's, after rfd has tried.
#[cfg(target_os = "linux")]
pub fn was_possible() -> bool {
    let path = std::env::var_os("PATH").unwrap_or_else(|| "/bin:/usr/bin".into()); // as if it was not set
    // If that cannot be read, the portal alone decides.
    let libdbus = std::fs::read("/proc/self/maps").map(|maps| is_loaded("libdbus-1.so", &maps)).unwrap_or(true);
    possible(is_program("zenity", &path), libdbus, has_portal)
}

/// The portal only has this property if one of its backends can show dialogs.
/// A dialog that was just cancelled came from it, so then it answers soon.
#[cfg(target_os = "linux")]
fn has_portal() -> bool {
    use std::sync::mpsc;
    use std::time::Duration;

    const PORTAL: &str = "org.freedesktop.portal.Desktop";
    let (tx, rx) = mpsc::channel();
    // On its own thread, because D-Bus has no time limit here.
    std::thread::spawn(move || {
        let ask = || -> zbus::Result<()> {
            let bus = zbus::blocking::Connection::session()?;
            let property = ("org.freedesktop.portal.FileChooser", "version");
            let properties = Some("org.freedesktop.DBus.Properties");
            bus.call_method(Some(PORTAL), "/org/freedesktop/portal/desktop", properties, "Get", &property)?;
            Ok(())
        };
        tx.send(ask().is_ok())
    });
    rx.recv_timeout(Duration::from_secs(5)).unwrap_or(false)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn one_working_way_means_that_the_user_has_cancelled() {
        for (zenity, libdbus, portal, want) in [
            (false, false, false, false),
            (false, true, false, false),
            (false, false, true, false), // rfd cannot ask it
            (false, true, true, true),
            (true, false, false, true),
            (true, true, false, true),
        ] {
            assert_eq!(possible(zenity, libdbus, || portal), want, "{zenity} {libdbus} {portal}");
        }
        assert!(possible(true, true, || panic!("it may take long, and changes nothing")));
    }

    #[test]
    fn finds_programs_like_rfd_starts_them() {
        let dir = std::env::temp_dir().join(format!("tailsocks-dialog-{}", std::process::id()));
        let (a, b) = (dir.join("a"), dir.join("b"));
        std::fs::create_dir_all(a.join("folder")).unwrap();
        std::fs::create_dir_all(&b).unwrap();
        for (file, mode) in [(a.join("text"), 0o600), (b.join("program"), 0o700)] {
            std::fs::write(&file, "").unwrap();
            std::fs::set_permissions(&file, std::fs::Permissions::from_mode(mode)).unwrap();
        }
        let path = std::env::join_paths([&a, &dir.join("none"), &b]).unwrap();
        let found = ["program", "text", "folder", "none"].map(|name| is_program(name, &path));
        let elsewhere = is_program("program", a.as_os_str());
        std::fs::remove_dir_all(dir).unwrap();
        assert_eq!((found, elsewhere), ([true, false, false, false], false));
    }

    #[test]
    fn knows_what_is_loaded() {
        let maps = b"7f0 r-xp 0 0 /a/\xff\n7f1 r-xp 0 0 /usr/lib/libdbus-1.so.3.32.4\n";
        assert!(is_loaded("libdbus-1.so", maps));
        assert!(!is_loaded("libdbus-2.so", maps) && !is_loaded("libdbus-1.so", b""));
    }
}
