//! The last words of the app when it cannot go on. They are on standard
//! error. On Windows nobody sees that, because the app has no console, so a
//! message box says the same there. Elsewhere this is only said again if
//! nobody looks at a terminal: after a click on a link, and if there can be no
//! window. None of it opens a window of the app.

use std::any::Any;
use std::error::Error;
use std::ffi::OsString;
use std::fmt;
use std::io::{self, Write};
use std::process::ExitCode;
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::{Arc, Mutex};
use std::thread;
use std::time::Duration;

use crate::design::look::Os;
use crate::general::sender::{self, Message, Sender};
use crate::i18n::I18n;

/// How long the app waits for a notification before it ends.
const LIMIT: Duration = Duration::from_secs(3);

/// The app that runs does not answer. On standard error it looks like any
/// other text that `main` returns as an error.
pub struct LinkNotOpened(pub String);

impl fmt::Debug for LinkNotOpened {
    fn fmt(&self, f: &mut fmt::Formatter) -> fmt::Result {
        fmt::Debug::fmt(&self.0, f)
    }
}

impl fmt::Display for LinkNotOpened {
    fn fmt(&self, f: &mut fmt::Formatter) -> fmt::Result {
        f.write_str(&self.0)
    }
}

impl Error for LinkNotOpened {}

/// How an error is said besides standard error.
#[derive(Clone, Copy, Debug, PartialEq)]
enum Way {
    /// Of Windows. The app waits until the user has closed it.
    Box,
    /// Of macOS. It stays after the app has ended, and needs no permission.
    Notice,
    Notification,
}

/// What is said before the reason, which stays as it is.
#[derive(Clone, Copy, Debug, PartialEq)]
pub enum Kind {
    /// Of the command line, of a shortcut or of another program.
    Options,
    Graphics,
    /// See [`LinkNotOpened`].
    Link,
    Panic,
    Other,
}

impl Kind {
    /// Of an error that ends the app.
    pub fn of(error: &(dyn Error + 'static)) -> Kind {
        use eframe::Error::{Glutin, NoGlutinConfigs, OpenGL};
        if error.is::<LinkNotOpened>() {
            return Kind::Link;
        }
        match error.downcast_ref::<eframe::Error>() {
            Some(Glutin(_) | NoGlutinConfigs(..) | OpenGL(_)) => Kind::Graphics,
            _ => Kind::Other,
        }
    }

    /// eframe panics if a driver offers no format at all. The text has the
    /// message and the file it comes from.
    fn of_panic(text: &str) -> Kind {
        let graphics = ["glutin", "glow_integration", "egui_glow"].iter().any(|part| text.contains(part));
        if graphics { Kind::Graphics } else { Kind::Panic }
    }

    /// Messages, each of which is a paragraph.
    fn texts(self) -> &'static [&'static str] {
        match self {
            Kind::Options => &["app-fatal-options"],
            Kind::Graphics => &["app-fatal-graphics", "app-fatal-graphics-hint", "app-fatal-accounts"],
            Kind::Link => &["app-fatal-link"],
            Kind::Panic => &["app-fatal-panic", "app-fatal-accounts"],
            Kind::Other => &["app-fatal-other", "app-fatal-accounts"],
        }
    }

    fn way(self, os: Os) -> Option<Way> {
        match (os, self) {
            (Os::Windows, _) => Some(Way::Box),
            (Os::Mac, Kind::Graphics) => Some(Way::Notice),
            (Os::Linux, Kind::Graphics) | (_, Kind::Link) => Some(Way::Notification),
            _ => None,
        }
    }
}

/// Of the reason in a message. Standard error has all of it.
const MAX_REASON: usize = 1500;

fn text(i18n: &I18n, kind: Kind, reason: &str) -> String {
    let mut out = String::new();
    for id in kind.texts() {
        out.push_str(&i18n.t(id));
        out.push_str("\n\n");
    }
    out.extend(reason.chars().take(MAX_REASON));
    out
}

/// Whether nobody may be there to close a box: demos and screenshots also run
/// in scripts. It has to be known before the options are, because they may be
/// wrong.
fn is_quiet(args: &[OsString]) -> bool {
    // Then come files, or a link that anybody could have written.
    let mut options = args.iter().take_while(|arg| arg.as_os_str() != "--send" && arg.as_os_str() != "--link");
    options.any(|arg| ["--demo", "--demo-empty", "--screenshot"].iter().any(|quiet| arg.as_os_str() == *quiet))
}

/// See [`speak`]. There is none before the settings are read.
static LANGUAGE: Mutex<Option<String>> = Mutex::new(None);

/// The language for the box, as for [`I18n::new`].
pub fn speak(language: Option<String>) {
    if let Ok(mut now) = LANGUAGE.lock() {
        *now = language;
    }
}

pub struct Fatal {
    /// See [`is_quiet`]. Then there is only standard error.
    quiet: bool,
}

impl Fatal {
    /// Call it first, on the main thread. From then on a panic there, which
    /// ends the app, is also said in its [`Way`]. Other threads only end
    /// themselves.
    pub fn watch(args: &[OsString]) -> Fatal {
        let quiet = is_quiet(args);
        if !quiet {
            let (main, usual) = (thread::current().id(), std::panic::take_hook());
            std::panic::set_hook(Box::new(move |info| {
                usual(info); // first, so that standard error has it in any case
                if ends_the_app(main) {
                    let reason = info.to_string();
                    show(Kind::of_panic(&reason), reason);
                }
            }));
        }
        Fatal { quiet }
    }

    /// Says the same as an error that `main` returns, with the same code.
    pub fn end(&self, kind: Kind, error: &dyn Error) -> ExitCode {
        let _ = writeln!(io::stderr(), "Error: {error:?}");
        if !self.quiet {
            show(kind, error.to_string());
        }
        ExitCode::FAILURE
    }
}

fn ends_the_app(main: thread::ThreadId) -> bool {
    thread::current().id() == main
}

/// Says it in its [`Way`], if it has one. A second panic while the first one
/// ends the app says nothing new. A test never shows anything.
fn show(kind: Kind, reason: String) {
    static SHOWN: AtomicBool = AtomicBool::new(false);
    let Some(way) = kind.way(Os::THIS).filter(|_| !cfg!(test)) else { return };
    if SHOWN.swap(true, Ordering::Relaxed) {
        return;
    }
    let text = move || {
        let language = LANGUAGE.try_lock().ok().and_then(|language| language.clone());
        text(&I18n::new(language.as_deref()), kind, &reason)
    };
    match way {
        Way::Box => show_box(text),
        Way::Notice => notice(&text()),
        // If it fails, standard error still has the error.
        Way::Notification => _ = notify(sender::system(), text(), LIMIT),
    }
}

/// Waits until the system has the notification, but not for long. Nothing asks
/// for a permission here.
fn notify(sender: Arc<dyn Sender>, body: String, limit: Duration) -> Result<(), String> {
    let message = Message { key: "fatal".into(), title: "TailSocks".into(), body };
    sender.send_within(message, limit)
}

/// Another program of the system shows it, so this one can end at once.
#[cfg(target_os = "macos")]
fn notice(text: &str) {
    use std::ffi::c_void;
    use std::ptr::null;

    use objc2_foundation::NSString;

    #[link(name = "CoreFoundation", kind = "framework")]
    unsafe extern "C" {
        fn CFUserNotificationDisplayNotice(
            timeout: f64,
            flags: usize,
            icon: *const c_void,
            sound: *const c_void,
            localization: *const c_void,
            header: *const NSString,
            message: *const NSString,
            button: *const c_void,
        ) -> i32;
    }

    let (header, message) = (NSString::from_str("TailSocks"), NSString::from_str(text));
    // SAFETY: the types are those of CFUserNotification.h, where an NSString
    // is also a CFString and the pointers may be null. Both texts outlive the
    // call. 0 is no timeout, the level of an error and the usual button.
    unsafe { CFUserNotificationDisplayNotice(0.0, 0, null(), null(), null(), &*header, &*message, null()) };
}

/// Never called, see [`Kind::way`].
#[cfg(not(target_os = "macos"))]
fn notice(_: &str) {}

/// Shows one box, and waits until the user has closed it.
///
/// It has its own thread: a box handles the messages of all windows of its
/// thread, and in a panic those of the app cannot be handled any more.
fn show_box(text: impl FnOnce() -> String + Send + 'static) {
    let draw = move || message_box(&text());
    let panicked = |_: Box<dyn Any + Send>| Err(io::Error::other("its thread has panicked"));
    let shown = thread::Builder::new().spawn(draw).and_then(|thread| thread.join().unwrap_or_else(panicked));
    if let Err(e) = shown {
        let _ = writeln!(io::stderr(), "the message box could not be shown: {e}");
    }
}

#[cfg(windows)]
fn message_box(text: &str) -> io::Result<()> {
    use windows_sys::Win32::UI::WindowsAndMessaging::{MB_ICONERROR, MB_OK, MB_SETFOREGROUND, MB_TOPMOST, MessageBoxW};

    // A zero would end the text.
    let wide = |text: &str| text.replace('\0', " ").encode_utf16().chain([0]).collect::<Vec<u16>>();
    let (text, title) = (wide(text), wide("TailSocks"));
    // In front of the app's own window, which may no longer react.
    let style = MB_OK | MB_ICONERROR | MB_SETFOREGROUND | MB_TOPMOST;
    // SAFETY: both texts end with a zero and outlive the call. The box has no
    // owner, so the first argument is null.
    let answer = unsafe { MessageBoxW(std::ptr::null_mut(), text.as_ptr(), title.as_ptr(), style) };
    if answer == 0 { Err(io::Error::last_os_error()) } else { Ok(()) }
}

/// Never called, see [`Kind::way`].
#[cfg(not(windows))]
fn message_box(_: &str) -> io::Result<()> {
    Ok(())
}

#[cfg(test)]
mod tests {
    use std::sync::mpsc;
    use std::time::Instant;

    use super::*;
    use crate::general::sender::Refused;

    /// Says what it gets, and answers when it is told to.
    struct Fake(Mutex<mpsc::Sender<Message>>, Mutex<mpsc::Receiver<Result<(), String>>>);

    impl Sender for Fake {
        fn allow(&self) -> Result<(), Refused> {
            panic!("nothing asks for a permission")
        }

        fn send(&self, message: &Message, _: Box<dyn Fn() + Send + Sync>) -> Result<(), String> {
            let Message { key, title, body } = message;
            let message = Message { key: key.clone(), title: title.clone(), body: body.clone() };
            self.0.lock().unwrap().send(message).unwrap();
            self.1.lock().unwrap().recv().map_err(|e| e.to_string())?
        }
    }

    /// The app ends after it, so it must neither end before the system has the
    /// notification nor wait forever.
    #[test]
    fn waits_for_a_notification_but_not_forever() {
        for answer in [Ok(()), Err("there is no service".to_owned())] {
            let ((sent, messages), (reply, replies)) = (mpsc::channel(), mpsc::channel());
            let sender = Arc::new(Fake(Mutex::new(sent), Mutex::new(replies)));
            let waits = thread::spawn(move || notify(sender, "the reason".into(), Duration::from_secs(30)));
            let Message { title, body, .. } = messages.recv_timeout(Duration::from_secs(20)).unwrap();
            assert_eq!((title.as_str(), body.as_str()), ("TailSocks", "the reason"));
            assert!(!waits.is_finished(), "it waits for the answer");
            reply.send(answer.clone()).unwrap();
            assert_eq!(waits.join().unwrap(), answer);
        }
        let ((sent, _messages), (_reply, replies)) = (mpsc::channel(), mpsc::channel());
        let sender = Arc::new(Fake(Mutex::new(sent), Mutex::new(replies)));
        let began = Instant::now();
        assert!(notify(sender, String::new(), Duration::from_millis(20)).is_err());
        assert!(began.elapsed() < Duration::from_secs(20));
    }

    #[test]
    fn what_nobody_would_see_is_said_in_another_way() {
        let of = |os| [Kind::Link, Kind::Graphics, Kind::Options, Kind::Panic, Kind::Other].map(|kind| kind.way(os));
        assert_eq!(of(Os::Windows), [Some(Way::Box); 5]);
        assert_eq!(of(Os::Mac), [Some(Way::Notification), Some(Way::Notice), None, None, None]);
        assert_eq!(of(Os::Linux), [Some(Way::Notification), Some(Way::Notification), None, None, None]);
    }

    /// Only its kind is new: standard error says the same as for a text.
    #[test]
    fn a_link_that_was_not_opened_looks_like_any_other_error() {
        let why = "the link was not \"opened\"";
        let error: Box<dyn Error> = Box::new(LinkNotOpened(why.into()));
        let before: Box<dyn Error> = why.into();
        assert_eq!((format!("{error:?}"), error.to_string()), (format!("{before:?}"), before.to_string()));
        assert_eq!((Kind::of(&*error), Kind::of(&*before)), (Kind::Link, Kind::Other));
    }

    #[test]
    fn problems_with_graphics_get_their_hint() {
        let old = eframe::egui_glow::PainterError::from("egui_glow requires opengl 2.0+. ".to_owned());
        assert_eq!(Kind::of(&eframe::Error::from(old)), Kind::Graphics);
        assert_eq!(Kind::of(&eframe::Error::AppCreation("of the app".into())), Kind::Other);
        // As `main` gets them.
        let all: [Box<dyn Error>; 2] = ["no folder".into(), Box::new(io::Error::other("the disk is full"))];
        assert!(all.iter().all(|e| Kind::of(&**e) == Kind::Other));

        let panic = |text: &str| Kind::of_panic(&format!("panicked at {text}"));
        let no_format = "failed to find a matching configuration for creating glutin config";
        assert_eq!(panic(&format!("a/eframe/src/native/glow_integration.rs:1374:65:\n{no_format}")), Kind::Graphics);
        assert_eq!(panic("crates/tailsocks-app/src/app.rs:1:1:\nindex out of bounds"), Kind::Panic);
    }

    #[test]
    fn the_box_says_it_in_both_languages_with_the_reason() {
        let kinds = [Kind::Options, Kind::Graphics, Kind::Panic, Kind::Other, Kind::Link];
        for i18n in ["en", "ru"].map(|language| I18n::new(Some(language))) {
            let texts = kinds.map(|kind| text(&i18n, kind, "unknown option \"--a\""));
            for (kind, text) in kinds.into_iter().zip(&texts) {
                assert!(kind.texts().iter().all(|id| i18n.has(id) && text.contains(&i18n.t(id))), "{kind:?}");
                assert!(text.ends_with("\n\nunknown option \"--a\""), "{text}");
            }
            assert!(texts[1].contains("OpenGL 2.0") && !texts[3].contains("OpenGL"));
            assert!(text(&i18n, Kind::Other, &"я".repeat(9000)).chars().count() < 2 * MAX_REASON);
        }
    }

    /// A box would stop a script forever, also if its options are wrong.
    #[test]
    fn demos_and_screenshots_show_nothing() {
        let quiet = |args: &[&str]| is_quiet(&args.iter().map(OsString::from).collect::<Vec<_>>());
        for args in [
            &["--demo"][..],
            &["--wrong", "--demo-empty"],
            &["--root", "/a/folder", "--screenshot", "a.png"],
            &["--screenshot"],
        ] {
            assert!(quiet(args), "{args:?}");
        }
        for args in
            [&[][..], &["--hidden"], &["--wrong"], &["--send", "--demo"], &["--link", "--demo"], &["--demo.txt"]]
        {
            assert!(!quiet(args), "{args:?}");
        }
        assert!(Fatal::watch(&["--demo".into()]).quiet);
    }

    #[test]
    fn only_the_main_thread_ends_the_app() {
        let main = thread::current().id();
        assert!(ends_the_app(main));
        assert!(!thread::spawn(move || ends_the_app(main)).join().unwrap());
    }

    /// As for an error that `main` returns.
    #[test]
    fn the_exit_code_stays_the_same() {
        let code = Fatal { quiet: true }.end(Kind::Options, &io::Error::other("only a test"));
        assert_eq!(format!("{code:?}"), format!("{:?}", ExitCode::from(1)));
    }
}
