//! Files in the user's own system: choosing them, opening one and showing it
//! in its folder. Nothing here runs without a click.

use std::future::Future;
use std::net::SocketAddr;
use std::path::{Path, PathBuf};
use std::pin::pin;
use std::sync::{Arc, Mutex};
use std::task::{Context, Poll, Wake};
use std::thread::Thread;
use std::time::{Duration, Instant};

use eframe::egui;

#[cfg(any(target_os = "linux", all(test, unix)))]
mod dialog;
pub mod webdav;

/// What runs while the window goes on. Ask for the answer in later frames, or
/// say with [`Task::then`] what comes next.
pub struct Task<T>(Arc<Mutex<Slot<T>>>);

struct Slot<T> {
    answer: Option<T>,
    then: Option<Box<dyn FnOnce(T) + Send>>,
}

impl<T> Task<T> {
    fn new(answer: Option<T>) -> Task<T> {
        Task(Arc::new(Mutex::new(Slot { answer, then: None })))
    }

    pub fn take(&self) -> Option<T> {
        self.0.lock().unwrap().answer.take()
    }

    /// Does this with the answer on the thread of the task, also if nothing
    /// asks for it any more. If it is there already, it is done at once.
    pub fn then(self, next: impl FnOnce(T) + Send + 'static) {
        let mut slot = self.0.lock().unwrap();
        match slot.answer.take() {
            Some(answer) => {
                drop(slot);
                next(answer);
            }
            None => slot.then = Some(Box::new(next)),
        }
    }

    #[cfg(test)]
    pub fn done(answer: T) -> Task<T> {
        Task::new(Some(answer))
    }
}

impl<T: Send + 'static> Task<T> {
    pub fn run(ctx: &egui::Context, work: impl FnOnce() -> T + Send + 'static) -> Task<T> {
        let task = Task::new(None);
        let (slot, ctx) = (task.0.clone(), ctx.clone());
        std::thread::spawn(move || {
            let answer = work();
            let mut slot = slot.lock().unwrap();
            match slot.then.take() {
                Some(next) => {
                    drop(slot);
                    next(answer);
                }
                None => {
                    slot.answer = Some(answer);
                    drop(slot);
                }
            }
            ctx.request_repaint();
        });
        task
    }
}

#[derive(Clone, Copy, Debug, PartialEq)]
pub enum Pick {
    Files,
    Folder,
    /// Where to save the history of sent files. The answer is one path, and
    /// the system asks about replacing a file that is there.
    SaveCsv,
    File,
    /// A place for a new file, which is offered to be called so. The system
    /// asks before it returns one that is there.
    Save(&'static str),
}

#[derive(Clone, Copy, Debug, PartialEq)]
pub enum Show {
    /// With the system's program for such files.
    Open,
    InFolder,
    /// The WebDAV proxy with this address, without a path, see [`webdav`].
    WebDav(SocketAddr),
}

#[derive(Debug, PartialEq)]
pub enum Picked {
    Paths(Vec<PathBuf>),
    Canceled,
    /// There was none, as far as that can be known.
    NoDialog,
}

/// The real system, or a fake one in the tests.
#[derive(Clone, Copy)]
pub struct System {
    pub pick: fn(&egui::Context, Pick) -> Task<Picked>,
    pub show: fn(&egui::Context, Show, &Path) -> Task<Result<(), String>>,
}

impl Default for System {
    fn default() -> System {
        System { pick, show }
    }
}

fn pick(ctx: &egui::Context, what: Pick) -> Task<Picked> {
    let dialog = rfd::AsyncFileDialog::new();
    let began = Instant::now();
    let picked = move |paths: Option<Vec<PathBuf>>| match paths {
        Some(paths) if !paths.is_empty() => Picked::Paths(paths),
        _ if was_open(began.elapsed()) => Picked::Canceled,
        _ => Picked::NoDialog,
    };
    // macOS wants the dialog to be made here, and Linux must not wait here.
    match what {
        Pick::Files => {
            let files = dialog.pick_files();
            let paths = |files: Vec<rfd::FileHandle>| files.iter().map(|f| f.path().to_owned()).collect();
            Task::run(ctx, move || picked(block_on(files).map(paths)))
        }
        Pick::Folder => {
            let folder = dialog.pick_folder();
            Task::run(ctx, move || picked(block_on(folder).map(|f| vec![f.path().to_owned()])))
        }
        Pick::SaveCsv => {
            let file = dialog.set_file_name("taildrop-history.csv").add_filter("CSV", &["csv"]).save_file();
            Task::run(ctx, move || picked(block_on(file).map(|f| vec![f.path().to_owned()])))
        }
        Pick::File => {
            let file = dialog.pick_file();
            Task::run(ctx, move || picked(block_on(file).map(|f| vec![f.path().to_owned()])))
        }
        Pick::Save(name) => {
            let file = dialog.set_file_name(name).save_file();
            Task::run(ctx, move || picked(block_on(file).map(|f| vec![f.path().to_owned()])))
        }
    }
}

/// Whether a dialog that chose nothing was really there, `after` so long. rfd
/// does not say that. It may take a while.
#[cfg(target_os = "linux")]
fn was_open(_after: Duration) -> bool {
    dialog::was_possible()
}

/// Here it needs nothing that may be missing, so this is only for the rest: no
/// one closes a dialog so fast.
#[cfg(not(target_os = "linux"))]
fn was_open(after: Duration) -> bool {
    after >= Duration::from_millis(300)
}

struct Unpark(Thread);

impl Wake for Unpark {
    fn wake(self: Arc<Self>) {
        self.0.unpark();
    }
}

fn block_on<T>(future: impl Future<Output = T>) -> T {
    let mut future = pin!(future);
    let waker = Arc::new(Unpark(std::thread::current())).into();
    let mut context = Context::from_waker(&waker);
    loop {
        match future.as_mut().poll(&mut context) {
            Poll::Ready(value) => return value,
            Poll::Pending => std::thread::park(),
        }
    }
}

fn show(ctx: &egui::Context, what: Show, path: &Path) -> Task<Result<(), String>> {
    if let Show::WebDav(addr) = what {
        return Task::run(ctx, move || webdav::open(addr)); // it may wait for the user
    }
    let path = path.to_owned();
    // AppKit belongs to this thread. Elsewhere it may take a while.
    #[cfg(target_os = "macos")]
    let task = {
        let _ = ctx;
        Task::new(Some(imp::show(what, &path)))
    };
    #[cfg(not(target_os = "macos"))]
    let task = Task::run(ctx, move || imp::show(what, &path));
    task
}

/// Whether the file may be opened from here. Programs and files that can start
/// one, also without an obvious warning, can only be shown in their folder.
pub fn can_open(path: &str) -> bool {
    #[rustfmt::skip]
    const NEVER: &[&str] = &[
        // Windows
        "exe", "com", "scr", "pif", "cpl", "msi", "msp", "msix", "msixbundle", "appx", "appxbundle", "appinstaller",
        "application", "bat", "cmd", "ps1", "psm1", "ps1xml", "psd1", "vb", "vbs", "vbe", "js", "jse", "ws", "wsf",
        "wsh", "wsc", "sct", "hta", "reg", "inf", "lnk", "url", "scf", "msc", "gadget", "chm", "hlp", "jar", "dll",
        "library-ms", "search-ms", "searchconnector-ms", "settingcontent-ms", "theme", "themepack", "rdp", "xll",
        "iso", "img", "vhd", "vhdx",
        // macOS
        "app", "command", "tool", "terminal", "pkg", "mpkg", "dmg", "workflow", "action", "scpt", "scptd",
        "applescript", "fileloc", "inetloc", "webloc", "mobileconfig", "prefpane", "kext", "jnlp",
        // Linux
        "desktop", "sh", "bash", "zsh", "csh", "ksh", "fish", "run", "bin", "appimage", "deb", "rpm", "flatpak",
        "flatpakref", "flatpakrepo", "snap", "py", "pyw", "pl", "rb", "out", "elf",
    ];
    let name = Path::new(path).file_name().unwrap_or_default().to_string_lossy().to_lowercase();
    let name = name.trim_end_matches(['.', ' ']);
    !name.rsplit_once('.').is_some_and(|(_, extension)| NEVER.contains(&extension))
}

#[cfg(target_os = "macos")]
mod imp {
    use std::path::Path;

    use objc2::rc::Retained;
    use objc2::runtime::AnyObject;
    use objc2::{class, msg_send};
    use objc2_foundation::{NSArray, NSString, NSURL};

    use super::Show;

    pub fn show(what: Show, path: &Path) -> Result<(), String> {
        let text = path.to_str().ok_or_else(|| path.display().to_string())?;
        let url = NSURL::fileURLWithPath(&NSString::from_str(text));
        // SAFETY: the methods of NSWorkspace have these types. The window
        // system has loaded AppKit, and this is its thread.
        unsafe {
            let workspace: Retained<AnyObject> = msg_send![class!(NSWorkspace), sharedWorkspace];
            match what {
                Show::Open => {
                    let opened: bool = msg_send![&workspace, openURL: &*url];
                    if opened { Ok(()) } else { Err(format!("macOS cannot open {text}")) }
                }
                Show::InFolder => {
                    let urls = NSArray::from_retained_slice(&[url]);
                    let _: () = msg_send![&workspace, activateFileViewerSelectingURLs: &*urls];
                    Ok(())
                }
                Show::WebDav(addr) => super::webdav::open(addr),
            }
        }
    }
}

#[cfg(windows)]
mod imp {
    use std::os::windows::ffi::OsStrExt;
    use std::path::Path;
    use std::ptr::{null, null_mut};

    use windows_sys::Win32::System::Com::{COINIT_APARTMENTTHREADED, CoInitializeEx, CoUninitialize};
    use windows_sys::Win32::UI::Shell::{ILCreateFromPathW, ILFree, SHOpenFolderAndSelectItems, ShellExecuteW};
    use windows_sys::Win32::UI::WindowsAndMessaging::SW_SHOWNORMAL;

    use super::Show;

    pub fn show(what: Show, path: &Path) -> Result<(), String> {
        let wide: Vec<u16> = path.as_os_str().encode_wide().chain([0]).collect();
        let error = |code: i64| Err(format!("{}: Windows error {code:#x}", path.display()));
        // SAFETY: `wide` ends with a zero and outlives the calls. This thread
        // is only for this call, so COM can be set up as the shell wants it.
        unsafe {
            let started = CoInitializeEx(null(), COINIT_APARTMENTTHREADED as u32) >= 0;
            let result = match what {
                Show::Open => {
                    let code = ShellExecuteW(null_mut(), null(), wide.as_ptr(), null(), null(), SW_SHOWNORMAL);
                    if code as isize > 32 { Ok(()) } else { error(code as i64) }
                }
                Show::InFolder => {
                    let item = ILCreateFromPathW(wide.as_ptr());
                    if item.is_null() {
                        Err(format!("{}: not found", path.display()))
                    } else {
                        let code = SHOpenFolderAndSelectItems(item, 0, null(), 0);
                        ILFree(item);
                        if code >= 0 { Ok(()) } else { error(code.into()) }
                    }
                }
                Show::WebDav(addr) => super::webdav::open(addr),
            };
            if started {
                CoUninitialize();
            }
            result
        }
    }
}

#[cfg(target_os = "linux")]
mod imp {
    use std::path::Path;
    use std::process::{Command, Stdio};

    use super::{Show, file_uri};

    pub fn show(what: Show, path: &Path) -> Result<(), String> {
        match what {
            Show::Open => xdg_open(path),
            // Not every file manager can select a file.
            Show::InFolder => select(path).or_else(|_| xdg_open(path.parent().unwrap_or(path))),
            Show::WebDav(addr) => super::webdav::open(addr),
        }
    }

    fn select(path: &Path) -> zbus::Result<()> {
        const NAME: &str = "org.freedesktop.FileManager1";
        let bus = zbus::blocking::Connection::session()?;
        let items = (vec![file_uri(path)], "");
        bus.call_method(Some(NAME), "/org/freedesktop/FileManager1", Some(NAME), "ShowItems", &items)?;
        Ok(())
    }

    /// The path is a full one, so it cannot look like an option.
    fn xdg_open(path: &Path) -> Result<(), String> {
        let status = Command::new("xdg-open").arg(path).stdin(Stdio::null()).stdout(Stdio::null()).status();
        match status {
            Ok(status) if status.success() => Ok(()),
            Ok(status) => Err(format!("xdg-open {}: {status}", path.display())),
            Err(e) => Err(format!("xdg-open: {e}")),
        }
    }
}

#[cfg(any(target_os = "linux", all(test, unix)))]
fn file_uri(path: &Path) -> String {
    use std::os::unix::ffi::OsStrExt;
    let mut uri = String::from("file://");
    for &byte in path.as_os_str().as_bytes() {
        if byte.is_ascii_alphanumeric() || b"/-_.~".contains(&byte) {
            uri.push(char::from(byte));
        } else {
            uri += &format!("%{byte:02X}");
        }
    }
    uri
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn programs_are_not_opened() {
        for path in
            ["/d/photo.jpg", "/d/notes..txt", "/d.exe/a.pdf", "/d/README", "/d/.profile", "/d/exe", "/d/x.tar.gz"]
        {
            assert!(can_open(path), "{path}");
        }
        for path in ["/d/a.exe", "/d/photo.jpg.EXE", "/d/a.Command", "/d/a.exe. .", "/d/.desktop", "/d/я.lnk"] {
            assert!(!can_open(path), "{path}");
        }
    }

    #[cfg(unix)]
    #[test]
    fn uris_are_escaped() {
        assert_eq!(file_uri(Path::new("/a b/я%#?.txt")), "file:///a%20b/%D1%8F%25%23%3F.txt");
    }

    #[test]
    fn waits_for_an_answer_from_another_thread() {
        let (mut tries, value) = (0, Arc::new(Mutex::new(None)));
        let future = std::future::poll_fn(move |context| {
            tries += 1;
            if tries == 1 {
                let (value, waker) = (value.clone(), context.waker().clone());
                std::thread::spawn(move || {
                    *value.lock().unwrap() = Some(7);
                    waker.wake();
                });
            }
            value.lock().unwrap().map_or(Poll::Pending, Poll::Ready)
        });
        assert_eq!(block_on(future), 7);
    }
}
