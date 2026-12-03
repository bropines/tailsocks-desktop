//! Starting with the user's session. The kit writes and removes the entry.
//! This reads what the system really has, because the user, the system or
//! another copy of the app may have changed it.
//!
//! There is one entry per user, so it is only for the default data folder. An
//! entry for every `--root` would need its own name, and nobody would find
//! those of folders that are gone.

use std::ffi::OsString;
use std::path::{Component, Path, PathBuf};
use std::sync::Mutex;

use pinus_egui_kit::platform::autostart::{self, App, LoginItemStatus};

/// These names are in users' systems. Changing one leaves old entries behind.
const APP: App = App {
    name: "TailSocks",
    id: crate::APP_ID,
    comment: "Tailscale client",
    categories: "Network;",
    launch_agent_label: "io.github.bropines.tailsocks-desktop.login",
    bundle_id: crate::APP_ID,
};

/// What the system has.
#[derive(Clone, Debug, PartialEq)]
pub struct Item {
    pub state: State,
    /// The command of the entry, if it is another one than ours.
    pub other: Option<String>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum State {
    Off,
    On,
    /// macOS has not seen the new entry yet.
    NotSeen,
    /// The entry is there, but macOS needs the user's permission first.
    NeedsApproval,
    /// The entry is there, but the user switched it off in the system.
    SwitchedOff,
}

/// A place from which the program soon disappears.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Place {
    Temporary,
    /// macOS runs a downloaded app from a copy until the user moves it.
    Translocated,
    /// A mounted AppImage whose file is not known.
    Mounted,
    /// Cargo's `target`.
    Build,
}

impl Place {
    /// The message that says what is wrong with it.
    pub fn text(self) -> &'static str {
        match self {
            Place::Temporary => "general-place-temporary",
            Place::Translocated => "general-place-translocated",
            Place::Mounted => "general-place-mounted",
            Place::Build => "general-place-build",
        }
    }
}

/// The entry in the system. Tests and demos have a pretended one.
pub trait System: Send + Sync {
    /// The entry's text: a file, or on Windows only the command.
    fn entry(&self) -> Result<Option<String>, String>;
    /// Whether it is in force, as far as the kit can read it.
    fn enabled(&self) -> bool;
    fn status(&self) -> LoginItemStatus;
    fn set(&self, on: bool, program: &Path, args: &[String]) -> Result<(), String>;
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
enum Format {
    Windows,
    Mac,
    Linux,
}

const FORMAT: Format = if cfg!(windows) {
    Format::Windows
} else if cfg!(target_os = "macos") {
    Format::Mac
} else {
    Format::Linux
};

/// Its methods ask other processes, so they are for another thread than the
/// window's.
pub struct LoginItem {
    system: Box<dyn System>,
    program: PathBuf,
    format: Format,
}

impl LoginItem {
    /// `None` if the program's own path is not known.
    pub fn real() -> Option<LoginItem> {
        Some(LoginItem { system: Box::new(Real), program: own_program().ok()?, format: FORMAT })
    }

    pub fn pretended() -> LoginItem {
        let program = std::env::current_exe().unwrap_or_else(|_| "tailsocks-desktop".into());
        LoginItem { system: Box::new(Pretended::default()), program, format: FORMAT }
    }

    pub fn program(&self) -> &Path {
        &self.program
    }

    pub fn place(&self) -> Option<Place> {
        place_of(&self.program)
    }

    /// What the system has now.
    pub fn read(&self) -> Result<Item, String> {
        let Some(entry) = self.system.entry()? else { return Ok(Item { state: State::Off, other: None }) };
        let state = match self.system.status() {
            _ if !self.system.enabled() => State::SwitchedOff,
            LoginItemStatus::RequiresApproval => State::NeedsApproval,
            LoginItemStatus::NotRegistered => State::NotSeen,
            LoginItemStatus::Enabled | LoginItemStatus::Unknown => State::On,
        };
        let command = command(&entry, self.format);
        let ours = command.is_some() && command == self.wanted();
        Ok(Item { state, other: (!ours).then(|| command.unwrap_or(entry)) })
    }

    /// Only after the user's click. `true` also repairs an entry. Returns what
    /// the system has then.
    pub fn set(&self, on: bool) -> Result<Item, String> {
        self.system.set(on, &self.program, &args())?;
        self.read()
    }

    /// The command that [`LoginItem::set`] writes.
    fn wanted(&self) -> Option<String> {
        command(&entry(self.format, &self.program, &args()), self.format)
    }
}

/// What the kit writes.
fn entry(format: Format, program: &Path, args: &[String]) -> String {
    match format {
        Format::Windows => autostart::windows_command_line(program, args),
        Format::Mac => autostart::launch_agent_plist(&APP, program, args),
        Format::Linux => autostart::desktop_entry(&APP, program, args),
    }
}

fn args() -> Vec<String> {
    vec!["--hidden".into()]
}

/// What starts this program again.
pub fn own_program() -> std::io::Result<PathBuf> {
    let [image, mount] = ["APPIMAGE", "APPDIR"].map(std::env::var_os);
    Ok(to_start(std::env::current_exe()?, image, mount))
}

/// The program inside a mounted AppImage is gone later, but its file is not.
/// The kit does the same when it writes the entry.
fn to_start(program: PathBuf, image: Option<OsString>, mount: Option<OsString>) -> PathBuf {
    match (image, mount) {
        (Some(image), Some(mount)) if !mount.is_empty() && !image.is_empty() && program.starts_with(&mount) => {
            image.into()
        }
        _ => program,
    }
}

/// Whether a program soon disappears, which every entry in the system has to
/// know.
pub fn place_of(program: &Path) -> Option<Place> {
    place(program, &[std::env::temp_dir(), "/tmp".into(), "/var/tmp".into()])
}

fn place(program: &Path, temporary: &[PathBuf]) -> Option<Place> {
    let parts: Vec<_> = program.components().filter(|c| matches!(c, Component::Normal(_))).collect();
    let parts: Vec<_> = parts.iter().map(|c| c.as_os_str().to_string_lossy()).collect();
    if parts.iter().any(|p| p == "AppTranslocation") {
        return Some(Place::Translocated);
    }
    if parts.iter().any(|p| p.starts_with(".mount_")) {
        return Some(Place::Mounted);
    }
    // Links and, on Windows, short names may lead there too.
    let real = |path: &Path| path.canonicalize().unwrap_or_else(|_| path.into());
    if temporary.iter().any(|t| program.starts_with(t) || real(program).starts_with(real(t))) {
        return Some(Place::Temporary);
    }
    let mut after_target = parts.iter().skip_while(|p| *p != "target").skip(1);
    after_target.any(|p| p == "debug" || p == "release").then_some(Place::Build)
}

/// What an entry starts. `None` if it has another format than ours.
fn command(entry: &str, format: Format) -> Option<String> {
    match format {
        Format::Windows => Some(entry.to_owned()),
        // A desktop may have added other lines.
        Format::Linux => {
            let mut lines = entry.lines().skip_while(|l| l.trim() != "[Desktop Entry]").skip(1);
            let exec = lines.by_ref().take_while(|l| !l.starts_with('[')).find_map(|l| l.strip_prefix("Exec"));
            Some(exec?.trim_start().strip_prefix('=')?.trim().to_owned())
        }
        Format::Mac => {
            let (_, after) = entry.split_once("<key>ProgramArguments</key>")?;
            let (array, _) = after.trim_start().strip_prefix("<array>")?.split_once("</array>")?;
            let words = array.split("<string>").skip(1).map(|w| Some(unescape(w.split_once("</string>")?.0)));
            Some(words.collect::<Option<Vec<_>>>()?.join(" "))
        }
    }
}

fn unescape(xml: &str) -> String {
    let entities = [("&lt;", "<"), ("&gt;", ">"), ("&quot;", "\""), ("&apos;", "'"), ("&amp;", "&")];
    entities.iter().fold(xml.to_owned(), |text, (entity, c)| text.replace(entity, c))
}

struct Real;

impl System for Real {
    #[cfg(not(windows))]
    fn entry(&self) -> Result<Option<String>, String> {
        // The same file as in the kit, which does not tell its name.
        let file = if cfg!(target_os = "macos") {
            let home = dirs::home_dir().ok_or("the home folder is not known")?;
            home.join("Library/LaunchAgents").join(format!("{}.plist", APP.launch_agent_label))
        } else {
            let config = dirs::config_dir().ok_or("the folder for settings is not known")?;
            config.join("autostart").join(format!("{}.desktop", APP.id))
        };
        match std::fs::read(&file) {
            Ok(text) => Ok(Some(String::from_utf8_lossy(&text).into_owned())),
            Err(e) if e.kind() == std::io::ErrorKind::NotFound => Ok(None),
            Err(e) => Err(format!("{}: {e}", file.display())),
        }
    }

    #[cfg(windows)]
    fn entry(&self) -> Result<Option<String>, String> {
        use windows_sys::Win32::Foundation::{ERROR_FILE_NOT_FOUND, ERROR_MORE_DATA, ERROR_SUCCESS};
        use windows_sys::Win32::System::Registry::{HKEY_CURRENT_USER, RRF_RT_REG_SZ, RegGetValueW};

        let wide = |text: &str| text.encode_utf16().chain([0]).collect::<Vec<u16>>();
        let (key, name) = (wide(r"Software\Microsoft\Windows\CurrentVersion\Run"), wide(APP.name));
        let mut value = vec![0u16; 1024];
        loop {
            let mut bytes = (value.len() * 2) as u32;
            // SAFETY: the names end with a zero, and `bytes` is the size of `value`.
            let result = unsafe {
                RegGetValueW(
                    HKEY_CURRENT_USER,
                    key.as_ptr(),
                    name.as_ptr(),
                    RRF_RT_REG_SZ,
                    std::ptr::null_mut(),
                    value.as_mut_ptr().cast(),
                    &mut bytes,
                )
            };
            match result {
                ERROR_SUCCESS => {
                    let text = &value[..bytes as usize / 2];
                    return Ok(Some(String::from_utf16_lossy(text).trim_end_matches('\0').to_owned()));
                }
                ERROR_FILE_NOT_FOUND => return Ok(None),
                ERROR_MORE_DATA if value.len() < 1 << 20 => value.resize(value.len() * 4, 0),
                e => return Err(std::io::Error::from_raw_os_error(e as i32).to_string()),
            }
        }
    }

    fn enabled(&self) -> bool {
        autostart::is_autostart_enabled(&APP)
    }

    fn status(&self) -> LoginItemStatus {
        autostart::login_item_status(&APP)
    }

    fn set(&self, on: bool, program: &Path, args: &[String]) -> Result<(), String> {
        autostart::set_autostart(&APP, on, program, args).map_err(|e| e.to_string())
    }
}

/// Keeps the entry only in memory.
#[derive(Default)]
struct Pretended(Mutex<Option<String>>);

impl System for Pretended {
    fn entry(&self) -> Result<Option<String>, String> {
        Ok(self.0.lock().unwrap().clone())
    }

    fn enabled(&self) -> bool {
        true
    }

    fn status(&self) -> LoginItemStatus {
        LoginItemStatus::Unknown
    }

    fn set(&self, on: bool, program: &Path, args: &[String]) -> Result<(), String> {
        let entry = entry(FORMAT, program, args);
        *self.0.lock().unwrap() = on.then_some(entry);
        Ok(())
    }
}

#[cfg(test)]
mod tests {
    use std::sync::Arc;

    use super::*;

    struct Fake {
        format: Format,
        entry: Mutex<Result<Option<String>, String>>,
        enabled: Mutex<bool>,
        status: Mutex<LoginItemStatus>,
        writes: Mutex<usize>,
    }

    impl System for Arc<Fake> {
        fn entry(&self) -> Result<Option<String>, String> {
            self.entry.lock().unwrap().clone()
        }

        fn enabled(&self) -> bool {
            *self.enabled.lock().unwrap()
        }

        fn status(&self) -> LoginItemStatus {
            *self.status.lock().unwrap()
        }

        /// Writes what the kit writes on that system.
        fn set(&self, on: bool, program: &Path, args: &[String]) -> Result<(), String> {
            *self.writes.lock().unwrap() += 1;
            let entry = entry(self.format, program, args);
            *self.entry.lock().unwrap() = Ok(on.then_some(entry));
            *self.enabled.lock().unwrap() = on;
            Ok(())
        }
    }

    fn item(format: Format, program: &str) -> (Arc<Fake>, LoginItem) {
        let fake = Arc::new(Fake {
            format,
            entry: Mutex::new(Ok(None)),
            enabled: Mutex::new(false),
            status: Mutex::new(LoginItemStatus::Unknown),
            writes: Mutex::new(0),
        });
        (fake.clone(), LoginItem { system: Box::new(fake), program: program.into(), format })
    }

    const FORMATS: [Format; 3] = [Format::Windows, Format::Mac, Format::Linux];

    #[test]
    fn it_is_off_and_changes_only_when_asked() {
        for format in FORMATS {
            let (fake, login) = item(format, "/opt/Tail & Socks/tailsocks-desktop");
            let off = Item { state: State::Off, other: None };
            let on = Item { state: State::On, other: None };
            assert_eq!(login.read(), Ok(off.clone()));
            assert_eq!(*fake.writes.lock().unwrap(), 0);
            assert_eq!(login.set(true), Ok(on.clone()), "{format:?}");
            let entry = login.system.entry().unwrap().unwrap();
            assert!(entry.contains("--hidden"), "{entry}");
            assert_eq!((login.read(), login.read()), (Ok(on.clone()), Ok(on)));
            assert_eq!(*fake.writes.lock().unwrap(), 1);
            // Removed outside of the app.
            *fake.entry.lock().unwrap() = Ok(None);
            assert_eq!(login.read(), Ok(off));
        }
    }

    #[test]
    fn says_what_the_system_says() {
        let (fake, login) = item(Format::Mac, "/Applications/TailSocks.app/Contents/MacOS/tailsocks-desktop");
        login.set(true).unwrap();
        for (status, state) in [
            (LoginItemStatus::Enabled, State::On),
            (LoginItemStatus::RequiresApproval, State::NeedsApproval),
            (LoginItemStatus::NotRegistered, State::NotSeen),
        ] {
            *fake.status.lock().unwrap() = status;
            assert_eq!(login.read(), Ok(Item { state, other: None }));
        }
        *fake.enabled.lock().unwrap() = false; // for example in the Task Manager
        assert_eq!(login.read().unwrap().state, State::SwitchedOff);
        *fake.entry.lock().unwrap() = Err("no permission".into());
        assert_eq!(login.read(), Err("no permission".into()));
    }

    /// The program has moved, or the entry is of another copy.
    #[test]
    fn an_entry_for_another_program_is_repaired_only_when_asked() {
        for format in FORMATS {
            let (fake, old) = item(format, "/old/tailsocks-desktop");
            old.set(true).unwrap();
            let new = LoginItem { system: Box::new(fake.clone()), program: "/new/tailsocks-desktop".into(), format };
            let found = new.read().unwrap();
            assert_eq!(found.state, State::On);
            assert!(found.other.unwrap().contains("/old/tailsocks-desktop"), "{format:?}");
            assert_eq!(old.read().unwrap().other, None, "reading changes nothing");
            assert_eq!(new.set(true), Ok(Item { state: State::On, other: None }));
            assert!(old.read().unwrap().other.is_some());
        }
        // The same program, but it would open the window.
        let (fake, login) = item(Format::Windows, "/a");
        *fake.entry.lock().unwrap() = Ok(Some("\"/a\"".into()));
        assert_eq!(login.read().unwrap().other.as_deref(), Some("\"/a\""));
        // Unknown formats are shown as they are.
        let (fake, login) = item(Format::Mac, "/a");
        *fake.entry.lock().unwrap() = Ok(Some("bplist00".into()));
        assert_eq!(login.read().unwrap().other.as_deref(), Some("bplist00"));
    }

    #[test]
    fn a_desktop_may_add_lines() {
        let (fake, login) = item(Format::Linux, "/usr/bin/tailsocks-desktop");
        login.set(true).unwrap();
        let entry = login.system.entry().unwrap().unwrap();
        let changed = format!("# a comment\n{entry}X-GNOME-Autostart-Delay=5\n[Desktop Action a]\nExec=other\n");
        *fake.entry.lock().unwrap() = Ok(Some(changed.replace("Exec=/", "Exec = /")));
        assert_eq!(login.read().unwrap().other, None);
        *fake.entry.lock().unwrap() = Ok(Some("[Desktop Entry]\nName=a\n[Desktop Action a]\nExec=other\n".into()));
        assert!(login.read().unwrap().other.is_some());
    }

    #[test]
    fn an_app_bundle_may_move() {
        let (fake, old) = item(Format::Mac, "/Users/a/Downloads/TailSocks.app/Contents/MacOS/tailsocks-desktop");
        old.set(true).unwrap();
        let program = "/Applications/TailSocks.app/Contents/MacOS/tailsocks-desktop".into();
        let new = LoginItem { system: Box::new(fake), program, format: Format::Mac };
        assert_eq!(new.read().unwrap().other, None, "macOS finds it by its ID");
        assert_eq!(new.wanted().unwrap(), format!("/usr/bin/open -b {} --args --hidden", APP.bundle_id));
    }

    #[test]
    fn warns_about_places_that_disappear() {
        let temporary = ["/private/var/folders/x/T".into(), "/tmp".into()];
        for (program, wanted) in [
            ("/private/var/folders/x/T/a/tailsocks-desktop", Some(Place::Temporary)),
            ("/tmp/tailsocks-desktop", Some(Place::Temporary)),
            ("/tmp/.mount_TailSoAb12/usr/bin/tailsocks-desktop", Some(Place::Mounted)),
            (
                "/private/var/folders/x/T/AppTranslocation/1-2/d/TailSocks.app/Contents/MacOS/tailsocks-desktop",
                Some(Place::Translocated),
            ),
            ("/home/a/src/target/debug/tailsocks-desktop", Some(Place::Build)),
            ("/home/a/target/x86_64-unknown-linux-gnu/release/tailsocks-desktop", Some(Place::Build)),
            ("/home/a/release/target/tailsocks-desktop", None),
            ("/home/a/tmp/tailsocks-desktop", None),
            ("/tmpfiles/tailsocks-desktop", None),
            ("/Applications/TailSocks.app/Contents/MacOS/tailsocks-desktop", None),
            ("/usr/bin/tailsocks-desktop", None),
        ] {
            assert_eq!(place(Path::new(program), &temporary), wanted, "{program}");
        }
        // This test runs from such a folder itself.
        let own = std::env::current_exe().unwrap();
        if std::env::var_os("CARGO_TARGET_DIR").is_none() {
            assert_eq!(place(&own, &[]), Some(Place::Build));
        }
        #[cfg(unix)]
        {
            let dir = std::env::temp_dir().join(format!("tailsocks-place-{}", std::process::id()));
            let (real, link) = (dir.join("real"), dir.join("link"));
            std::fs::create_dir_all(&real).unwrap();
            std::os::unix::fs::symlink(&real, &link).unwrap();
            std::fs::write(real.join("app"), "").unwrap();
            assert_eq!(place(&link.join("app"), std::slice::from_ref(&real)), Some(Place::Temporary));
            std::fs::remove_dir_all(dir).unwrap();
        }
    }

    #[test]
    fn an_appimage_starts_by_its_file() {
        let start = |program: &str, image: Option<&str>, mount: Option<&str>| {
            to_start(program.into(), image.map(Into::into), mount.map(Into::into))
        };
        let (inside, image, mount) = ("/tmp/.mount_a/usr/bin/app", "/home/a/TailSocks.AppImage", "/tmp/.mount_a");
        assert_eq!(start(inside, Some(image), Some(mount)), Path::new(image));
        assert_eq!(start("/usr/bin/app", Some(image), Some(mount)), Path::new("/usr/bin/app"), "of another program");
        for (image, mount) in [(None, None), (None, Some(mount)), (Some(image), Some("")), (Some(""), Some(mount))] {
            assert_eq!(start(inside, image, mount), Path::new(inside));
            assert_eq!(place(&start(inside, image, mount), &[]), Some(Place::Mounted));
        }
    }
}
