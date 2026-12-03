//! A quick look at the beginning of a text or at a picture, without saving it.
//! Only the first bytes are asked for. A picture is decoded off the window's
//! thread, with limits, because it comes from another device.

use std::io::Cursor;

use eframe::egui::{ColorImage, Label, RichText, TextureHandle, TextureOptions, Ui};
use image::{DynamicImage, ImageDecoder, ImageFormat, ImageReader, Limits};
use serde_json::Value;
use tailsocks_backend::protocol::DriveRead;
use tailsocks_backend::{Account, Call, Error};

use super::super::super::size;
use super::super::{Click, problem};
use super::ops::Why;
use crate::design::parts::{self, Dialog, Look};
use crate::design::{Tokens, Tone};
use crate::errors::Failure;
use crate::i18n::I18n;
use crate::system::Task;
use crate::ui::{Cx, Job};

#[derive(Clone, Copy, Debug, PartialEq)]
pub(super) enum Kind {
    Text,
    Picture,
}

/// What is asked for of each.
const MIB: u64 = 1 << 20;
const LIMITS: [(Kind, u64); 2] = [(Kind::Text, MIB), (Kind::Picture, 4 * MIB)];

/// By the ending of the name, in lower case.
#[rustfmt::skip]
const KINDS: &[(&str, Kind)] = &[
    ("txt", Kind::Text), ("md", Kind::Text), ("log", Kind::Text), ("csv", Kind::Text), ("tsv", Kind::Text),
    ("json", Kind::Text), ("yaml", Kind::Text), ("yml", Kind::Text), ("toml", Kind::Text), ("ini", Kind::Text),
    ("conf", Kind::Text), ("cfg", Kind::Text), ("xml", Kind::Text), ("html", Kind::Text), ("htm", Kind::Text),
    ("css", Kind::Text), ("js", Kind::Text), ("ts", Kind::Text), ("rs", Kind::Text), ("go", Kind::Text),
    ("py", Kind::Text), ("sh", Kind::Text), ("c", Kind::Text), ("h", Kind::Text), ("cpp", Kind::Text),
    ("java", Kind::Text), ("kt", Kind::Text), ("swift", Kind::Text), ("sql", Kind::Text), ("srt", Kind::Text),
    ("png", Kind::Picture), ("jpg", Kind::Picture), ("jpeg", Kind::Picture),
];

/// Of a decoded picture, and the longer side of what is shown.
const MOST_PIXELS: u64 = 40_000_000;
const MOST_SIDE: u32 = 1600;

pub(super) fn kind(name: &str) -> Option<Kind> {
    let (_, ending) = name.rsplit_once('.')?;
    let ending = ending.to_lowercase();
    KINDS.iter().find(|(e, _)| *e == ending).map(|(_, kind)| *kind)
}

pub(super) fn limit(kind: Kind) -> u64 {
    LIMITS.iter().find(|(k, _)| *k == kind).map_or(MIB, |(_, limit)| *limit)
}

/// Standard Base64, with or without its padding.
pub(super) fn base64(text: &str) -> Option<Vec<u8>> {
    let value = |c: u8| match c {
        b'A'..=b'Z' => Some(c - b'A'),
        b'a'..=b'z' => Some(c - b'a' + 26),
        b'0'..=b'9' => Some(c - b'0' + 52),
        b'+' => Some(62),
        b'/' => Some(63),
        _ => None,
    };
    let bytes = text.trim_end_matches('=').as_bytes();
    if bytes.len() % 4 == 1 || text.len() - bytes.len() > 2 {
        return None;
    }
    let mut out = Vec::with_capacity(bytes.len() * 3 / 4);
    let (mut acc, mut bits) = (0u32, 0);
    for &c in bytes {
        acc = (acc << 6) | u32::from(value(c)?);
        bits += 6;
        if bits >= 8 {
            bits -= 8;
            out.push((acc >> bits) as u8);
            acc &= (1 << bits) - 1;
        }
    }
    Some(out)
}

/// The text, and whether it was cut. A character that the cut has split is
/// left out, not shown as a wrong one.
pub(super) fn text(bytes: &[u8], more: bool) -> (String, bool) {
    let whole = match std::str::from_utf8(bytes) {
        Err(e) if more && e.error_len().is_none() => &bytes[..e.valid_up_to()],
        _ => bytes,
    };
    (String::from_utf8_lossy(whole).into_owned(), more)
}

/// A PNG or JPEG, not larger than [`MOST_SIDE`].
pub(super) fn picture(bytes: &[u8]) -> Result<ColorImage, String> {
    let format = image::guess_format(bytes).map_err(|e| e.to_string())?;
    if !matches!(format, ImageFormat::Png | ImageFormat::Jpeg) {
        return Err(format!("{format:?}"));
    }
    let mut limits = Limits::default();
    limits.max_alloc = Some(4 * MOST_PIXELS);
    let mut reader = ImageReader::with_format(Cursor::new(bytes), format);
    reader.limits(limits.clone());
    let mut decoder = reader.into_decoder().map_err(|e| e.to_string())?;
    let (width, height) = decoder.dimensions();
    if u64::from(width) * u64::from(height) > MOST_PIXELS {
        return Err(format!("{width}×{height}"));
    }
    decoder.set_limits(limits).map_err(|e| e.to_string())?;
    let mut image = DynamicImage::from_decoder(decoder).map_err(|e| e.to_string())?;
    if image.width().max(image.height()) > MOST_SIDE {
        image = image.thumbnail(MOST_SIDE, MOST_SIDE);
    }
    let rgba = image.to_rgba8();
    Ok(ColorImage::from_rgba_unmultiplied([rgba.width() as usize, rgba.height() as usize], rgba.as_raw()))
}

/// What the layer's answer shows. A picture is still to be decoded.
#[derive(Debug, PartialEq)]
pub(super) enum Shown {
    Text { text: String, cut: bool },
    Picture(Vec<u8>),
    Failed(Why),
}

pub(super) fn read(i18n: &I18n, kind: Kind, result: Result<Value, Error>) -> Shown {
    let read = result
        .map_err(Failure::from)
        .and_then(|value| serde_json::from_value::<DriveRead>(value).map_err(|e| Failure::from(e.to_string())));
    let read = match read {
        Ok(read) => read,
        Err(why) => return Shown::Failed(Why::of_failure(i18n, &why)),
    };
    if !read.problem.is_empty() {
        let (title, _) = problem(i18n, &read.problem);
        return Shown::Failed(Why { title, reason: read.reason });
    }
    let Some(bytes) = base64(&read.data) else {
        return Shown::Failed(Why { title: i18n.t("dbrowse-preview-broken"), reason: String::new() });
    };
    match kind {
        Kind::Text => {
            let (text, cut) = text(&bytes, read.more);
            Shown::Text { text, cut }
        }
        Kind::Picture if read.more => {
            let args = [("size", size(i18n, limit(kind) as i64).into())];
            Shown::Failed(Why { title: i18n.tf("dbrowse-preview-too-large", &args), reason: String::new() })
        }
        Kind::Picture => Shown::Picture(bytes),
    }
}

enum State {
    Asking(Job),
    Decoding(Task<Result<ColorImage, String>>),
    Text { text: String, cut: bool },
    Picture(TextureHandle),
    Failed(Why),
    None,
}

struct Open {
    account: String,
    path: Vec<String>,
    kind: Option<Kind>,
    state: State,
}

#[derive(Default)]
pub(super) struct Preview(Option<Open>);

impl Preview {
    /// Asks for the beginning of the file, if there is a preview of its kind.
    pub(super) fn open(&mut self, ui: &Ui, cx: &Cx, account: &Account, path: Vec<String>) {
        let kind = path.last().and_then(|name| kind(name));
        let state = match kind {
            Some(kind) => {
                let call = Call::DriveRead { id: account.id.clone(), path: path.clone(), limit: limit(kind) };
                State::Asking(cx.call(ui, call))
            }
            None => State::None,
        };
        self.0 = Some(Open { account: account.id.clone(), path, kind, state });
    }

    /// Call it in each frame. Returns a download that was clicked.
    pub(super) fn ui(&mut self, ui: &Ui, cx: &Cx, t: &Tokens, account: &Account) -> Option<Click> {
        let open = self.0.as_mut()?;
        if open.account != account.id {
            self.0 = None;
            return None;
        }
        poll(ui, cx, open);
        let name = open.path.last().cloned().unwrap_or_default();
        let dialog = Dialog::new(ui.ctx(), &format!("drive preview {}", account.id), &name, 720.0);
        let (download, close) = (cx.t("drive-download"), cx.t("dbrowse-close"));
        let all = [(download.as_str(), Look::Plain, true), (close.as_str(), Look::Primary, true)];
        let (clicked, left) =
            dialog.show(ui.ctx(), t, |ui| content(ui, cx, t, open), |ui, opened| parts::choices(ui, t, &all, opened));
        let path = open.path.clone();
        if clicked.is_some() || left {
            self.0 = None;
        }
        (clicked == Some(0)).then_some(Click::Download(path))
    }
}

fn poll(ui: &Ui, cx: &Cx, open: &mut Open) {
    let next = match &open.state {
        State::Asking(job) => job.take().map(|result| match read(cx.i18n, open.kind.unwrap_or(Kind::Text), result) {
            Shown::Text { text, cut } => State::Text { text, cut },
            Shown::Failed(why) => State::Failed(why),
            Shown::Picture(bytes) => State::Decoding(Task::run(ui.ctx(), move || picture(&bytes))),
        }),
        State::Decoding(task) => task.take().map(|decoded| match decoded {
            Ok(image) => State::Picture(ui.ctx().load_texture("drive preview", image, TextureOptions::LINEAR)),
            Err(reason) => State::Failed(Why { title: cx.t("dbrowse-preview-broken"), reason }),
        }),
        _ => None,
    };
    if let Some(next) = next {
        open.state = next;
    }
}

fn content(ui: &mut Ui, cx: &Cx, t: &Tokens, open: &Open) {
    match &open.state {
        State::Asking(_) | State::Decoding(_) => parts::waiting(ui, &cx.t("drive-asking")),
        State::None => parts::status(ui, t, Tone::Info, &cx.t("dbrowse-preview-none")),
        State::Failed(why) => why.show(ui, t),
        State::Text { text, cut } => {
            if *cut {
                parts::hint(ui, t, &cx.i18n.tf("dbrowse-preview-cut", &[("size", size(cx.i18n, MIB as i64).into())]));
            }
            ui.add(Label::new(RichText::new(text).monospace()).wrap());
        }
        State::Picture(texture) => {
            let most = ui.available_width();
            let size = texture.size_vec2();
            let scale = (most / size.x).min(1.0);
            ui.image((texture.id(), size * scale));
        }
    }
}

#[cfg(test)]
mod tests {
    use serde_json::json;

    use super::*;

    #[test]
    fn decodes_base64_and_refuses_what_is_not() {
        for (text, bytes) in [
            ("", &b""[..]),
            ("YQ==", b"a"),
            ("YQ", b"a"),
            ("YWI=", b"ab"),
            ("YWJj", b"abc"),
            ("0J/RgNC40LLQtdGC", "Привет".as_bytes()),
            ("+/8=", &[0xfb, 0xff]),
        ] {
            assert_eq!(base64(text).as_deref(), Some(bytes), "{text}");
        }
        for broken in ["Y", "YQ===", "Y Q=", "YQ-_", "Привет"] {
            assert_eq!(base64(broken), None, "{broken}");
        }
    }

    #[test]
    fn a_cut_text_loses_only_the_split_character() {
        let word = "Привет".as_bytes();
        assert_eq!(text(&word[..5], true), ("Пр".into(), true));
        assert_eq!(text(word, false), ("Привет".into(), false));
        assert_eq!(text(&word[..5], false).0, "Пр\u{fffd}", "a whole file that ends so is shown so");
        assert_eq!(text(b"a\xffb", true).0, "a\u{fffd}b");
    }

    #[test]
    fn only_texts_and_pictures_have_a_preview() {
        for (name, found) in [
            ("a.txt", Some(Kind::Text)),
            ("README.MD", Some(Kind::Text)),
            ("photo.JPG", Some(Kind::Picture)),
            ("a.png", Some(Kind::Picture)),
            ("a.exe", None),
            ("a.pdf", None),
            ("txt", None),
            ("archive.tar.gz", None),
        ] {
            assert_eq!(kind(name), found, "{name}");
        }
        assert_eq!((limit(Kind::Text), limit(Kind::Picture)), (MIB, 4 * MIB));
    }

    #[test]
    fn the_answer_is_shown_as_the_layer_says() {
        let i18n = I18n::new(Some("en"));
        let ok = |value: Value| Ok::<_, Error>(value);
        let shown = read(&i18n, Kind::Text, ok(json!({"data": "0J/RgNC4", "size": 100, "more": true})));
        assert_eq!(shown, Shown::Text { text: "При".into(), cut: true });
        let shown = read(&i18n, Kind::Picture, ok(json!({"data": "YWJj", "size": 3})));
        assert_eq!(shown, Shown::Picture(b"abc".to_vec()));
        let Shown::Failed(why) = read(&i18n, Kind::Picture, ok(json!({"data": "YWJj", "size": 9, "more": true})))
        else {
            panic!("a cut picture cannot be shown")
        };
        assert!(why.title.contains("4.2 MB"), "{why:?}");
        let Shown::Failed(why) =
            read(&i18n, Kind::Text, ok(json!({"size": -1, "problem": "offline", "reason": "its words"})))
        else {
            panic!()
        };
        assert_eq!((why.title.as_str(), why.reason.as_str()), ("The device is offline", "its words"));
        let old = Error { reason_code: String::new(), code: "bad_request".into(), message: "unknown method".into() };
        let Shown::Failed(why) = read(&i18n, Kind::Text, Err(old)) else { panic!() };
        assert!(why.title.contains("unknown method") || why.reason.contains("unknown method"), "{why:?}");
        let Shown::Failed(why) = read(&i18n, Kind::Text, ok(json!({"data": "%%%", "size": 1}))) else { panic!() };
        assert_eq!(why.title, i18n.t("dbrowse-preview-broken"));
    }

    #[test]
    fn a_picture_is_decoded_and_made_smaller() {
        let mut png = Vec::new();
        let big = image::RgbaImage::from_pixel(3200, 10, image::Rgba([1, 2, 3, 255]));
        big.write_to(&mut Cursor::new(&mut png), ImageFormat::Png).unwrap();
        let image = picture(&png).unwrap();
        assert_eq!(image.size, [1600, 5]);
        assert!(picture(b"not a picture").is_err());
        assert!(picture(&png[..png.len() / 2]).is_err(), "a cut one");
    }
}
