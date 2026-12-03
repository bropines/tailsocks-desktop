//! One app per user and data folder. A second start shows the window of the
//! first one, says which program it is, and ends.

use std::path::{Path, PathBuf};
use std::time::Duration;

use pinus_egui_kit::platform::instance::{self, Id, Instance, InstanceGuard, Message};
use serde::{Deserialize, Serialize};

use crate::links;
use crate::program::Program;
use crate::quick::Quick;

/// What this start wants. The message's first byte is its version. An app
/// does not answer a version that it does not know, so the start hears that it
/// was not understood.
#[derive(Debug, PartialEq)]
pub enum Request {
    /// Version 1: show the window.
    Show,
    /// Version 2: show the window with the files that the user may send.
    Files(Files),
    /// Version 3: which program was started. It is another message, after one
    /// of those above: an app that does not know it has already done what was
    /// wanted. Its JSON can get more, see [`Program`].
    Started(Program),
    /// Version 4: a link, see [`Request::link`]. It is only text until
    /// [`links::parse`] has read it.
    Link(String),
    /// Version 5: an action of the Jump List, see [`crate::quick`].
    Do(Quick),
}

#[derive(Debug, PartialEq, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub enum Files {
    /// Their full paths.
    Choose(Vec<String>),
    /// So many that they cannot be handed over. The app that runs says that.
    TooMany(usize),
}

const SHOW: &[u8] = b"\x01show";
const FILES: u8 = 2;
const STARTED: u8 = 3;
const LINK: u8 = 4;
const DO: u8 = 5;

/// Of a message. The layer takes 1 MiB, also for all of the files together.
const MAX_MESSAGE: usize = 512 << 10;

impl Request {
    pub fn files(paths: impl IntoIterator<Item = PathBuf>) -> Request {
        // Only this process knows its current folder. A path that is not
        // Unicode changes here, and then the window shows that it is missing.
        let full = |path: PathBuf| std::path::absolute(&path).unwrap_or(path).to_string_lossy().into_owned();
        Request::Files(Files::Choose(paths.into_iter().map(full).collect()))
    }

    /// What is no link, or too long, becomes one that leads nowhere.
    pub fn link(link: &str) -> Request {
        Request::Link(if links::is_link(link) { link } else { links::WRONG }.to_owned())
    }

    /// The same, but small enough for a message. What comes as an event of the
    /// system needs the same limit.
    pub fn limited(self) -> Request {
        match &self {
            Request::Files(Files::Choose(files)) if self.encode().len() > MAX_MESSAGE => {
                Request::Files(Files::TooMany(files.len()))
            }
            _ => self,
        }
    }
}

impl Message for Request {
    fn encode(&self) -> Vec<u8> {
        let (version, json) = match self {
            Request::Show => return SHOW.to_vec(),
            Request::Link(link) => return [&[LINK][..], link.as_bytes()].concat(),
            Request::Do(quick) => return [&[DO][..], quick.code().as_bytes()].concat(),
            Request::Files(files) => (FILES, serde_json::to_vec(files)),
            Request::Started(program) => (STARTED, serde_json::to_vec(program)),
        };
        let mut out = vec![version];
        out.extend(json.expect("strings and numbers are always JSON"));
        out
    }

    fn decode(body: &[u8]) -> Option<Request> {
        match body {
            SHOW => Some(Request::Show),
            [FILES, files @ ..] if body.len() <= MAX_MESSAGE => serde_json::from_slice(files).ok().map(Request::Files),
            [STARTED, program @ ..] if body.len() <= MAX_MESSAGE => {
                serde_json::from_slice(program).ok().map(Request::Started)
            }
            [LINK, link @ ..] => {
                let link = std::str::from_utf8(link).ok().filter(|link| links::is_link(link));
                link.map(|link| Request::Link(link.to_owned()))
            }
            [DO, code @ ..] => std::str::from_utf8(code).ok().and_then(Quick::parse).map(Request::Do),
            _ => None,
        }
    }
}

/// The user's own data folder, the same as tailsocksd's default.
pub fn default_root() -> Option<PathBuf> {
    Some(dirs::config_dir()?.join("TailSocks"))
}

pub enum Start {
    /// With the request, which nobody has done yet.
    First(InstanceGuard<Request>, Request),
    /// The first app does it.
    Second,
    /// Another app has the lock but cannot be told.
    NoAnswer(std::io::Error, Request),
}

/// Without `show`, the first app does not do the request. So a start at login
/// changes nothing for an app that already runs. `own` is this program, about
/// which the first app otherwise hears.
pub fn start(root: &Path, request: Request, show: bool, own: &Program) -> Start {
    // The kit names the lock after the real path, which only a folder that
    // exists has. If it cannot be made, the layer says why.
    let mut folder = std::fs::DirBuilder::new();
    folder.recursive(true);
    #[cfg(unix)]
    std::os::unix::fs::DirBuilderExt::mode(&mut folder, 0o700);
    let _ = folder.create(root);

    let id = Id { app: "TailSocks", data_dir: root, cache_dir: root };
    let request = request.limited();
    let mut tries = 0;
    loop {
        if let Instance::Primary(guard) = instance::acquire(&id) {
            return Start::First(guard, request);
        }
        tries += 1;
        // It may be ending just now. Then the next try gets the lock.
        if !show {
            if tries == 4 {
                return Start::Second;
            }
            std::thread::sleep(Duration::from_millis(250));
            continue;
        }
        match instance::send(&id, &request, Duration::from_secs(1)) {
            Ok(()) => {
                // Not every app knows it, and what was wanted is done. It would
                // show the window, and a link may only do that now and then.
                if !matches!(request, Request::Link(_)) {
                    let _ = instance::send(&id, &Request::Started(own.clone()), Duration::from_secs(1));
                }
                return Start::Second;
            }
            Err(e) if tries == 4 => {
                // An older app does not know them, but it can show its window.
                let is_newer = matches!(request, Request::Link(_) | Request::Do(_));
                if is_newer && instance::send(&id, &Request::Show, Duration::from_secs(1)).is_ok() {
                    return Start::Second;
                }
                return Start::NoAnswer(e, request);
            }
            Err(_) => {}
        }
    }
}

/// Calls `f` when the user opens the running app again, for example in the
/// Finder or the Dock. macOS starts no second process then.
#[cfg(target_os = "macos")]
pub fn on_reopen(f: impl Fn() + 'static) {
    use objc2::rc::Retained;
    use objc2::runtime::AnyObject;
    use objc2::{AllocAnyThread, DefinedClass, define_class, msg_send, sel};
    use objc2_foundation::{NSAppleEventManager, NSObject};

    define_class!(
        // SAFETY: NSObject asks nothing of its subclasses, and there is no Drop.
        #[unsafe(super(NSObject))]
        #[name = "TailSocksReopen"]
        #[ivars = Box<dyn Fn()>]
        struct Reopen;

        impl Reopen {
            // SAFETY: NSAppleEventManager calls it with two descriptors.
            #[unsafe(method(reopen:reply:))]
            fn reopen(&self, _event: &AnyObject, _reply: &AnyObject) {
                (self.ivars())();
            }
        }
    );

    let [class, id] = [*b"aevt", *b"rapp"].map(u32::from_be_bytes); // kAEReopenApplication
    let object = Reopen::alloc().set_ivars(Box::new(f));
    // SAFETY: the arguments have the types of the method. The manager does not
    // keep the object alive; it is never freed.
    unsafe {
        let object: Retained<Reopen> = msg_send![super(object), init];
        let manager = NSAppleEventManager::sharedAppleEventManager();
        let _: () = msg_send![
            &manager,
            setEventHandler: &*object,
            andSelector: sel!(reopen:reply:),
            forEventClass: class,
            andEventID: id,
        ];
        std::mem::forget(object);
    }
}

#[cfg(test)]
mod tests {
    use std::sync::mpsc;

    use super::*;

    #[test]
    fn second_start_reaches_the_first_of_the_same_folder() {
        let dir = std::env::temp_dir().join(format!("tailsocks-app-test-{}", std::process::id()));
        // The folder is new at the first start, and is there at the second.
        let (a, b) = (dir.join("a"), dir.join("b"));
        let own = Program { version: "0.2.0".into(), build: String::new(), path: "/a/я\n".into() };
        let start = |root: &Path, request, show| super::start(root, request, show, &own);
        let Start::First(first, Request::Show) = start(&a, Request::Show, true) else {
            panic!("the first start found another one")
        };
        assert!(first.listening());
        let (tx, rx) = mpsc::channel();
        first.set_handler(move |message| tx.send(message).unwrap());
        // After each request comes which program it was.
        let next = || {
            let request = rx.recv_timeout(Duration::from_secs(5));
            assert_eq!(rx.recv_timeout(Duration::from_secs(5)), Ok(Request::Started(own.clone())));
            request
        };
        assert!(matches!(start(&a, Request::Show, false), Start::Second), "it also finds it, but shows nothing");
        assert!(rx.try_recv().is_err());
        assert!(matches!(start(&a.join("..").join("a"), Request::Show, true), Start::Second));
        assert_eq!(next(), Ok(Request::Show));

        assert!(matches!(start(&a, Request::files(["x y.txt".into()]), true), Start::Second));
        let full = std::env::current_dir().unwrap().join("x y.txt").to_str().unwrap().to_owned();
        assert_eq!(next(), Ok(Request::Files(Files::Choose(vec![full]))));
        let many = (0..20_000).map(|n| PathBuf::from(format!("/a-folder-with-a-long-name/{n}")));
        assert!(matches!(start(&a, Request::files(many), true), Start::Second));
        assert_eq!(next(), Ok(Request::Files(Files::TooMany(20_000))));

        let other = start(&b, Request::Show, true);
        assert!(matches!(other, Start::First(..)), "another folder is another installation");
        assert!(rx.try_recv().is_err());

        drop(first);
        assert!(matches!(start(&a, Request::Show, false), Start::First(..)));
        std::fs::remove_dir_all(dir).unwrap();
    }

    /// What [`Request`] was before links. It answers no other message.
    struct Old(Request);

    impl Message for Old {
        fn encode(&self) -> Vec<u8> {
            self.0.encode()
        }

        fn decode(body: &[u8]) -> Option<Old> {
            let old = |request: &Request| matches!(request, Request::Show | Request::Files(_));
            Request::decode(body).filter(old).map(Old)
        }
    }

    #[test]
    fn a_link_reaches_the_first_app_and_an_older_one_shows_its_window() {
        let dir = std::env::temp_dir().join(format!("tailsocks-app-link-{}", std::process::id()));
        let (new, old) = (dir.join("new"), dir.join("old"));
        let link = || Request::link("tailsocks://peers");
        let own = Program { version: "0.2.0".into(), ..Program::default() };
        let start = |root: &Path, request| super::start(root, request, true, &own);
        let Start::First(first, request) = start(&new, link()) else { panic!("there is another one") };
        assert_eq!(request, link(), "the first app follows it itself");
        let (tx, rx) = mpsc::channel();
        first.set_handler(move |message| tx.send(message).unwrap());
        assert!(matches!(start(&new, link()), Start::Second));
        assert_eq!(rx.recv_timeout(Duration::from_secs(5)), Ok(link()));
        assert!(rx.try_recv().is_err(), "nothing else comes, which could show the window");

        std::fs::create_dir_all(&old).unwrap();
        let id = Id { app: "TailSocks", data_dir: &old, cache_dir: &old };
        let Instance::Primary(first) = instance::acquire::<Old>(&id) else { panic!("there is another one") };
        let (tx, rx) = mpsc::channel();
        first.set_handler(move |Old(message)| tx.send(message).unwrap());
        let action = Request::Do(Quick::parse("stop:0123456789ab").unwrap());
        for newer in [link(), action] {
            assert!(matches!(start(&old, newer), Start::Second));
            assert_eq!(rx.recv_timeout(Duration::from_secs(5)), Ok(Request::Show));
            assert!(rx.try_recv().is_err());
        }
        drop(first);
        std::fs::remove_dir_all(dir).unwrap();
    }

    #[test]
    fn a_message_with_a_link_is_only_a_short_link() {
        let link = Request::link("tailsocks://settings/dns");
        assert_eq!(link.encode(), b"\x04tailsocks://settings/dns");
        assert_eq!(Request::decode(&link.encode()), Some(link));
        let long = format!("tailsocks://{}", "a".repeat(links::MAX));
        for wrong in ["", "/etc/passwd", "--demo", "https://example.com", &long] {
            assert_eq!(Request::link(wrong), Request::Link(links::WRONG.into()), "{wrong:?}");
            assert_eq!(Request::decode(&Request::Link(wrong.into()).encode()), None, "{wrong:?}");
        }
        let none = Request::link("");
        assert_eq!(Request::decode(&none.encode()), Some(none));
        for other in [&b"\x04"[..], b"\x04{}", b"\x04tailsocks://\xff"] {
            assert_eq!(Request::decode(other), None, "{other:?}");
        }
    }

    #[test]
    fn a_message_with_an_action_is_only_a_known_one() {
        let action = Request::Do(Quick::parse("stop:0123456789ab").unwrap());
        assert_eq!(action.encode(), b"\x05stop:0123456789ab");
        assert_eq!(Request::decode(&action.encode()), Some(action));
        for other in [&b"\x05"[..], b"\x05quit", b"\x05{}", b"\x05stop:x", b"\x05stop:0123456789ab ", b"\x05\xff"] {
            assert_eq!(Request::decode(other), None, "{other:?}");
        }
    }

    /// A newer app may say more, and an older one less.
    #[test]
    fn which_program_it_is_can_be_read_by_other_versions() {
        let message = |json: &str| [&[STARTED][..], json.as_bytes()].concat();
        let started = |json: &str| match Request::decode(&message(json)) {
            Some(Request::Started(program)) => program,
            other => panic!("{json}: {other:?}"),
        };
        let program = Program { version: "0.2.0".into(), build: "20261201021800".into(), path: "/a".into() };
        let json = r#"{"version":"0.2.0","build":"20261201021800","path":"/a"}"#;
        assert_eq!(Request::Started(program.clone()).encode(), message(json));
        assert_eq!(started(json), program);
        assert_eq!(started(&json.replace('{', r#"{"new":[1],"#)), program);
        assert_eq!(started(r#"{"path":"/a"}"#), Program { path: "/a".into(), ..Program::default() });
        assert_eq!(started("{}"), Program::default());
    }

    #[test]
    fn messages_of_all_versions() {
        assert_eq!(Request::Show.encode(), b"\x01show", "what older apps send and understand");
        assert_eq!(Request::decode(b"\x01show"), Some(Request::Show));
        let files = Request::Files(Files::Choose(vec!["/a/\u{44f}\n".into()]));
        assert_eq!(files.encode()[0], 2);
        assert_eq!(Request::decode(&files.encode()), Some(files));

        for other in [&b""[..], b"\x01", b"\x01show!", b"\x02", b"\x02show", b"\x03", b"\x04{}"] {
            assert_eq!(Request::decode(other), None, "{other:?}");
        }
        let large = Request::Files(Files::Choose(vec!["x".repeat(MAX_MESSAGE)]));
        assert_eq!(Request::decode(&large.encode()), None);
        assert_eq!(large.limited(), Request::Files(Files::TooMany(1)));
        let large = Request::Started(Program { path: "x".repeat(MAX_MESSAGE), ..Program::default() });
        assert_eq!(Request::decode(&large.encode()), None);
    }
}
