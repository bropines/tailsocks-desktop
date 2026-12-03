//! What is in the clipboard, only after a click: a file that was copied, or a
//! picture as it is. It is not decoded here. arboard, which egui has for texts,
//! decodes a picture before anyone can know how large it is.

use std::path::PathBuf;

use super::{Origin, Problem};

/// Of a picture as it is.
const MOST: usize = Origin::Clipboard.most();

pub enum Found {
    File(PathBuf),
    /// Not more than its [`Origin::most`].
    Picture(Vec<u8>),
}

pub use imp::get;

#[cfg(target_os = "macos")]
mod imp {
    use objc2::rc::{Retained, autoreleasepool};
    use objc2::runtime::AnyObject;
    use objc2::{class, msg_send};
    use objc2_foundation::{NSData, NSString, NSURL};

    use super::{Found, MOST, Problem};

    /// A copied file also has a picture of its icon, so it comes first.
    const FILE: &str = "public.file-url";
    const PICTURES: [&str; 3] = ["public.png", "public.jpeg", "public.tiff"];

    /// Newer versions of macOS may ask the user first.
    pub fn get() -> Result<Found, Problem> {
        autoreleasepool(|_| {
            // SAFETY: this method of NSPasteboard has this type. AppKit is
            // loaded, and it may be used on any thread, as arboard does it.
            let board: Retained<AnyObject> = unsafe { msg_send![class!(NSPasteboard), generalPasteboard] };
            read(&board)
        })
    }

    pub(super) fn read(board: &AnyObject) -> Result<Found, Problem> {
        let kind = NSString::from_str(FILE);
        // SAFETY: this method of NSPasteboard has these types.
        let url: Option<Retained<NSString>> = unsafe { msg_send![board, stringForType: &*kind] };
        // Finder copies another kind of address, for which NSURL finds the path.
        let url = url.and_then(|url| NSURL::URLWithString(&url));
        // SAFETY: the same for NSURL.
        let url: Option<Retained<NSURL>> = url.and_then(|url| unsafe { msg_send![&*url, filePathURL] });
        if let Some(path) = url.and_then(|url| url.path()) {
            return Ok(Found::File(path.to_string().into()));
        }
        for kind in PICTURES.map(NSString::from_str) {
            // SAFETY: the same for NSPasteboard.
            let data: Option<Retained<NSData>> = unsafe { msg_send![board, dataForType: &*kind] };
            match data {
                Some(data) if data.len() > MOST => return Err(Problem::TooBig),
                Some(data) if !data.is_empty() => return Ok(Found::Picture(data.to_vec())),
                _ => {}
            }
        }
        Err(Problem::Empty)
    }
}

#[cfg(windows)]
mod imp {
    use clipboard_win::{Clipboard, formats, raw};

    use super::{Found, MOST, Problem};

    /// How often it is tried again if another program has the clipboard.
    const TRIES: usize = 10;

    pub fn get() -> Result<Found, Problem> {
        let failed = |e: clipboard_win::ErrorCode| Problem::Failed(e.to_string());
        let _open = Clipboard::new_attempts(TRIES).map_err(failed)?;
        let mut files = Vec::new();
        if raw::is_format_avail(formats::CF_HDROP) {
            raw::get_file_list_path(&mut files).map_err(failed)?;
        }
        if !files.is_empty() {
            return Ok(Found::File(files.swap_remove(0)));
        }
        // PNG first: a DIB has no transparent parts. Windows makes a DIB of
        // every other kind of picture.
        let png = raw::register_format("PNG").map(|format| format.get());
        for format in png.into_iter().chain([formats::CF_DIB]) {
            match raw::size(format).map(|size| size.get()) {
                Some(size) if size > MOST => return Err(Problem::TooBig),
                Some(_) if raw::is_format_avail(format) => {
                    let mut picture = Vec::new();
                    raw::get_vec(format, &mut picture).map_err(failed)?;
                    return Ok(Found::Picture(picture));
                }
                _ => {}
            }
        }
        Err(Problem::Empty)
    }
}

#[cfg(target_os = "linux")]
mod imp {
    use std::fmt::Display;
    use std::sync::mpsc;
    use std::thread;
    use std::time::{Duration, Instant};

    use wl_clipboard_rs::paste::{ClipboardType, Error, MimeType, Seat, get_contents};
    use x11rb::connection::Connection;
    use x11rb::protocol::Event;
    use x11rb::protocol::xproto::{AtomEnum, ConnectionExt, CreateWindowAux, EventMask, Property, WindowClass};
    use x11rb::{COPY_DEPTH_FROM_PARENT, COPY_FROM_PARENT, CURRENT_TIME, NONE};

    use super::{Found, MOST, Problem, first_file};
    use crate::scan::{Origin, limited};

    /// For all of it: the program that has copied something has to answer.
    const LIMIT: Duration = Duration::from_secs(10);
    const PAUSE: Duration = Duration::from_millis(2);

    const FILES: &str = "text/uri-list";
    const PICTURES: [&str; 2] = ["image/png", "image/jpeg"];

    fn failed(e: impl Display) -> Problem {
        Problem::Failed(e.to_string())
    }

    /// A pipe has no time limit, so it is read on its own thread.
    pub fn get() -> Result<Found, Problem> {
        let (tx, rx) = mpsc::channel();
        thread::spawn(move || tx.send(read()));
        rx.recv_timeout(LIMIT).unwrap_or(Err(Problem::Slow))
    }

    fn read() -> Result<Found, Problem> {
        if let Some(path) = one(FILES)?.as_deref().and_then(first_file) {
            return Ok(Found::File(path));
        }
        for kind in PICTURES {
            if let Some(picture) = one(kind)?.filter(|picture| !picture.is_empty()) {
                return Ok(Found::Picture(picture));
            }
        }
        Err(Problem::Empty)
    }

    /// The clipboard as this kind, or `None` if it is not one. GNOME does not
    /// let programs read it through Wayland, but it is the same for X11 there.
    fn one(kind: &str) -> Result<Option<Vec<u8>>, Problem> {
        if std::env::var_os("WAYLAND_DISPLAY").is_some_and(|display| !display.is_empty()) {
            match get_contents(ClipboardType::Regular, Seat::Unspecified, MimeType::Specific(kind)) {
                Ok((pipe, _)) => return limited(pipe, Origin::Clipboard).map(Some),
                Err(Error::NoSeats | Error::ClipboardEmpty | Error::NoMimeType) => return Ok(None),
                Err(Error::MissingProtocol { .. } | Error::SocketOpenError(_) | Error::WaylandConnection(_)) => {}
                Err(e) => return Err(failed(e)),
            }
        }
        x11(kind)
    }

    /// See "Peer-to-Peer Communication by Means of Selections" of the ICCCM.
    /// The owner writes it to a property of our window, if it is too long in
    /// parts. Each part is written after the last one was deleted, and an
    /// empty one is the end.
    fn x11(kind: &str) -> Result<Option<Vec<u8>>, Problem> {
        let (x, screen) = x11rb::connect(None).map_err(failed)?;
        let root = x.setup().roots[screen].root;
        let window = x.generate_id().map_err(failed)?;
        let events = CreateWindowAux::new().event_mask(EventMask::PROPERTY_CHANGE);
        let (depth, class) = (COPY_DEPTH_FROM_PARENT, WindowClass::INPUT_ONLY);
        x.create_window(depth, window, root, 0, 0, 1, 1, 0, class, COPY_FROM_PARENT, &events).map_err(failed)?;
        let atom = |name: &str| -> Result<u32, Problem> {
            Ok(x.intern_atom(false, name.as_bytes()).map_err(failed)?.reply().map_err(failed)?.atom)
        };
        let (clipboard, target) = (atom("CLIPBOARD")?, atom(kind)?);
        let (property, in_parts) = (atom("TAILSOCKS_CLIPBOARD")?, atom("INCR")?);
        // One more than allowed, in units of four bytes. It is only deleted if
        // that was all of it.
        let most = (MOST / 4 + 1) as u32;
        let take = || -> Result<(u32, Vec<u8>), Problem> {
            let reply = x.get_property(true, window, property, AtomEnum::ANY, 0, most).map_err(failed)?;
            let reply = reply.reply().map_err(failed)?;
            if reply.bytes_after > 0 || reply.value.len() > MOST {
                return Err(Problem::TooBig);
            }
            Ok((reply.type_, reply.value))
        };
        x.convert_selection(window, clipboard, target, property, CURRENT_TIME).map_err(failed)?;
        x.flush().map_err(failed)?;

        let (mut all, mut parts, end) = (Vec::new(), false, Instant::now() + LIMIT);
        while Instant::now() < end {
            match x.poll_for_event().map_err(failed)? {
                None => thread::sleep(PAUSE),
                Some(Event::SelectionNotify(event)) if event.requestor == window && !parts => {
                    if event.property == NONE {
                        return Ok(None);
                    }
                    let (kind, value) = take()?;
                    if kind != in_parts {
                        return Ok(Some(value));
                    }
                    parts = true; // it was deleted, so the first part comes
                }
                Some(Event::PropertyNotify(event)) if parts && event.window == window => {
                    if event.atom != property || event.state != Property::NEW_VALUE {
                        continue;
                    }
                    let (_, part) = take()?;
                    if part.is_empty() {
                        return Ok(Some(all));
                    }
                    all.extend(part);
                    if all.len() > MOST {
                        return Err(Problem::TooBig);
                    }
                }
                Some(Event::Error(e)) => return Err(Problem::Failed(format!("X11: {:?}", e.error_kind))),
                Some(_) => {}
            }
        }
        Err(Problem::Slow)
    }
}

/// The first file of a list of addresses, see RFC 2483. A file manager copies
/// files like this.
#[cfg(any(target_os = "linux", all(test, unix)))]
fn first_file(list: &[u8]) -> Option<PathBuf> {
    use std::os::unix::ffi::OsStringExt;

    let first = list.split(|byte| matches!(byte, b'\r' | b'\n')).find(|line| !matches!(line, [] | [b'#', ..]))?;
    let path = first.strip_prefix(b"file://")?;
    let path = path.strip_prefix(b"localhost").unwrap_or(path);
    let mut out = Vec::new();
    let mut rest = path;
    while let [byte, after @ ..] = rest {
        rest = after;
        match (byte, after) {
            (b'%', [high, low, after @ ..]) => {
                let digit = |byte: &u8| char::from(*byte).to_digit(16);
                out.push((digit(high)? * 16 + digit(low)?) as u8);
                rest = after;
            }
            _ => out.push(*byte),
        }
    }
    (out.starts_with(b"/") && !out.contains(&0)).then(|| std::ffi::OsString::from_vec(out).into())
}

// All of them are about Unix and macOS clipboards.
#[cfg(all(test, unix))]
mod tests {
    use super::*;

    #[cfg(unix)]
    #[test]
    fn finds_the_first_file_of_a_list() {
        for (list, path) in [
            ("file:///home/me/a.png\r\n", Some("/home/me/a.png")),
            ("# copied\r\n\r\nfile:///a%20%D1%84.png\r\nfile:///b", Some("/a ф.png")),
            ("file://localhost/a", Some("/a")),
            ("file://other/a", None),
            ("file:///a%zz", None),
            ("file:///a%00b", None),
            ("file:///a%2", Some("/a%2")),
            ("https://example.com/a.png\r\nfile:///b", None),
            ("", None),
        ] {
            assert_eq!(first_file(list.as_bytes()), path.map(PathBuf::from), "{list:?}");
        }
    }

    /// With a clipboard of its own. The user's is never touched.
    #[cfg(target_os = "macos")]
    #[test]
    fn reads_a_clipboard_of_macos() {
        use objc2::rc::Retained;
        use objc2::runtime::AnyObject;
        use objc2::{class, msg_send};
        use objc2_foundation::{NSData, NSString};

        #[link(name = "AppKit", kind = "framework")]
        unsafe extern "C" {}

        let found = |all: &[(&str, &[u8])]| {
            // SAFETY: these methods of NSPasteboard have these types.
            unsafe {
                let board: Retained<AnyObject> = msg_send![class!(NSPasteboard), pasteboardWithUniqueName];
                for (kind, data) in all {
                    let (kind, data) = (NSString::from_str(kind), NSData::with_bytes(data));
                    let types: Retained<AnyObject> = msg_send![class!(NSArray), arrayWithObject: &*kind];
                    let owner: Option<&AnyObject> = None;
                    let _: isize = msg_send![&board, addTypes: &*types, owner: owner];
                    let set: bool = msg_send![&board, setData: &*data, forType: &*kind];
                    assert!(set, "{kind}");
                }
                let found = imp::read(&board);
                let _: () = msg_send![&board, releaseGlobally];
                found
            }
        };
        assert!(matches!(found(&[]), Err(Problem::Empty)));
        assert!(matches!(found(&[("public.utf8-plain-text", b"text")]), Err(Problem::Empty)));
        for kind in ["public.png", "public.jpeg", "public.tiff"] {
            let picture = found(&[(kind, b"a picture")]);
            assert!(matches!(picture, Ok(Found::Picture(data)) if data == b"a picture"), "{kind}");
        }
        let copied = found(&[("public.tiff", b"its icon"), ("public.file-url", b"file:///tmp/a%20b.png")]);
        assert!(matches!(copied, Ok(Found::File(path)) if path.ends_with("a b.png")));
        let huge = vec![0; MOST + 1];
        assert!(matches!(found(&[("public.png", &huge)]), Err(Problem::TooBig)));
    }
}
