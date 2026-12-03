//! Reads the QR code in a picture: a file, or what is in the clipboard. Only a
//! click, or a file that is dropped on a page for it, starts that, and nothing
//! leaves this computer. There is no camera and no picture of the screen.
//!
//! Pictures come from anywhere, so each is read by a process of its own: this
//! program with [`child::OPTION`]. A picture can make the search for codes take
//! almost forever, and a thread cannot be ended. The size of the file and the
//! number of pixels are checked before anything is decoded.
//!
//! What a code says is untrusted too, see [`content`].

use std::fs::File;
use std::io::{self, Read};
use std::path::{Path, PathBuf};

use eframe::egui::Context;
use serde::{Deserialize, Serialize};

use crate::system::Task;

pub mod child;
mod clipboard;
pub mod content;
pub mod pairing;
mod picture;
mod query;
pub mod tailcat;
pub mod web;

/// The largest photos of most phones have so many.
pub const MAX_PIXELS: u64 = 50_000_000;

/// Why there is no text.
#[derive(Clone, Debug, PartialEq, Serialize, Deserialize)]
pub enum Problem {
    /// There is nothing like a picture in the clipboard.
    Empty,
    TooBig,
    TooManyPixels,
    /// It is neither PNG nor JPEG.
    WrongType,
    Broken,
    NoCode,
    /// There are several different codes, and nobody knows which one is meant.
    Several,
    /// The code has something else than text.
    NotText,
    Slow,
    /// It was not possible to look. The reason is in the words of the system.
    Failed(String),
}

impl Problem {
    /// The message for it.
    pub fn id(&self) -> &'static str {
        match self {
            Problem::Empty => "scan-empty",
            Problem::TooBig => "scan-too-big",
            Problem::TooManyPixels => "scan-too-many-pixels",
            Problem::WrongType => "scan-wrong-type",
            Problem::Broken => "scan-broken",
            Problem::NoCode => "scan-no-code",
            Problem::Several => "scan-several",
            Problem::NotText => "scan-not-text",
            Problem::Slow => "scan-slow",
            Problem::Failed(_) => "scan-failed",
        }
    }
}

impl From<io::Error> for Problem {
    fn from(e: io::Error) -> Problem {
        Problem::Failed(e.to_string())
    }
}

/// Files can only be PNG and JPEG. The clipboards of macOS and Windows often
/// only have their own kind of picture.
#[derive(Clone, Copy, Debug, PartialEq)]
pub enum Origin {
    File,
    Clipboard,
}

impl Origin {
    /// How many bytes a picture can have: in a file more than a photo has. In
    /// a clipboard, one of several large screens is not compressed.
    const fn most(self) -> usize {
        match self {
            Origin::File => 32 << 20,
            Origin::Clipboard => 128 << 20,
        }
    }
}

/// Where the picture is.
#[derive(Clone, Debug, PartialEq)]
pub enum Place {
    File(PathBuf),
    Clipboard,
}

/// The real reader, or a fake one in the tests.
#[derive(Clone, Copy)]
pub struct Reader {
    pub read: fn(&Context, Place) -> Task<Result<String, Problem>>,
}

impl Default for Reader {
    fn default() -> Reader {
        Reader { read: |ctx, place| Task::run(ctx, move || read(place)) }
    }
}

fn read(place: Place) -> Result<String, Problem> {
    let (bytes, origin) = match place {
        Place::File(path) => (read_file(&path)?, Origin::File),
        Place::Clipboard => match clipboard::get()? {
            clipboard::Found::File(path) => (read_file(&path)?, Origin::File),
            clipboard::Found::Picture(bytes) => (bytes, Origin::Clipboard),
        },
    };
    child::read(bytes, origin)
}

/// Reads no more than may be in a picture, whatever it is.
fn read_file(path: &Path) -> Result<Vec<u8>, Problem> {
    // To open a pipe or a device could take forever.
    let about = path.metadata()?;
    if !about.is_file() {
        return Err(Problem::WrongType);
    }
    if about.len() > Origin::File.most() as u64 {
        return Err(Problem::TooBig);
    }
    limited(File::open(path)?, Origin::File)
}

/// All of it, or an error if it is too long.
fn limited(from: impl Read, origin: Origin) -> Result<Vec<u8>, Problem> {
    let mut bytes = Vec::new();
    from.take(origin.most() as u64 + 1).read_to_end(&mut bytes)?;
    if bytes.len() > origin.most() { Err(Problem::TooBig) } else { Ok(bytes) }
}

#[cfg(test)]
mod tests {
    use super::*;

    const MAX: u64 = Origin::File.most() as u64;

    #[test]
    fn only_so_much_of_a_file_is_read() {
        let dir = std::env::temp_dir().join(format!("tailsocks-scan-{}", std::process::id()));
        std::fs::create_dir_all(&dir).unwrap();
        let path = dir.join("picture");
        std::fs::write(&path, "abc").unwrap();
        let small = read_file(&path);
        File::options().write(true).open(&path).unwrap().set_len(MAX + 1).unwrap(); // takes no space
        let large = read_file(&path);
        let (folder, missing) = (read_file(&dir), read_file(&dir.join("none")));
        std::fs::remove_dir_all(&dir).unwrap();
        assert_eq!((small, large, folder), (Ok(b"abc".to_vec()), Err(Problem::TooBig), Err(Problem::WrongType)));
        assert!(matches!(missing, Err(Problem::Failed(reason)) if !reason.is_empty()));
        // It may grow after the look at its size.
        assert_eq!(limited(io::repeat(0), Origin::File), Err(Problem::TooBig));
        assert_eq!(limited(io::repeat(0).take(MAX), Origin::File).map(|bytes| bytes.len() as u64), Ok(MAX));
    }
}
