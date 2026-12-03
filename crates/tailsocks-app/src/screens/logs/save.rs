//! Saving a whole log to a file.

use std::fs::{self, OpenOptions};
use std::io::Write;
use std::path::{Path, PathBuf};
use std::sync::{Arc, Mutex};

use eframe::egui;
use serde_json::Value;
use tailsocks_backend::diagnostics::{LogPos, Logs};
use tailsocks_backend::{Backend, Call, Error};

use crate::errors::Failure;

/// What `fetch` gives at the end.
type Fetched = Box<dyn FnOnce(Result<String, Failure>) + Send>;

/// Reads a whole log from its beginning, part by part.
fn fetch(backend: Arc<dyn Backend>, id: String, hide: bool, missing: String, done: Fetched) {
    next(backend, id, hide, missing, LogPos::default(), String::new(), done);
}

fn next(
    backend: Arc<dyn Backend>,
    id: String,
    hide: bool,
    missing: String,
    after: LogPos,
    mut text: String,
    done: Fetched,
) {
    let call = Call::Logs { id: id.clone(), before: None, after: Some(after), wait: false };
    let again = backend.clone();
    let reply = move |result| {
        let part = match parse(result) {
            Ok(part) => part,
            Err(e) => return done(Err(e)),
        };
        if part.gap {
            text += &missing;
            text.push('\n');
        }
        // A last line that is not finished is only right at the end.
        let finished = part.gap || !part.more;
        let last = part.unfinished.filter(|_| finished);
        for line in part.lines.iter().chain(&last) {
            text += line.get(hide);
            text.push('\n');
        }
        if finished {
            return done(Ok(text));
        }
        next(again, id, hide, missing, part.end, text, done);
    };
    backend.call(call, Box::new(reply));
}

pub fn parse(result: Result<Value, Error>) -> Result<Logs, Failure> {
    serde_json::from_value(result?).map_err(|e| e.to_string().into())
}

/// Never replaces a file without being told to.
fn write(path: &Path, replace: bool, text: &str) -> std::io::Result<()> {
    let mut options = OpenOptions::new();
    options.write(true);
    if replace {
        options.create(true).truncate(true);
    } else {
        options.create_new(true);
    }
    #[cfg(unix)]
    std::os::unix::fs::OpenOptionsExt::mode(&mut options, 0o600);
    let mut file = options.open(path)?;
    let written = file.write_all(text.as_bytes()).and_then(|()| file.sync_all());
    if written.is_err() {
        drop(file);
        let _ = fs::remove_file(path); // half of it would look like all of it
    }
    written
}

type Saved = Arc<Mutex<Option<Result<(), Failure>>>>;

#[derive(Default)]
pub struct Save {
    pub path: String,
    pub replace: bool,
    pub running: Option<Saved>,
    /// `Ok` is the file that was saved.
    pub result: Option<Result<String, Failure>>,
}

impl Save {
    pub fn new(id: &str) -> Save {
        let name = if id.is_empty() { "service" } else { id };
        let folder = dirs::download_dir().or_else(dirs::home_dir).unwrap_or_default();
        let path = folder.join(format!("tailsocks-{name}.txt")).to_string_lossy().into_owned();
        Save { path, ..Save::default() }
    }

    pub fn start(&mut self, backend: &Arc<dyn Backend>, ctx: &egui::Context, id: &str, hide: bool, missing: String) {
        let (path, replace) = (PathBuf::from(self.path.trim()), self.replace);
        let slot = Saved::default();
        self.running = Some(slot.clone());
        self.result = None;
        let ctx = ctx.clone();
        let done = move |text: Result<String, Failure>| {
            let saved = text.and_then(|text| write(&path, replace, &text).map_err(|e| e.to_string().into()));
            *slot.lock().unwrap() = Some(saved);
            ctx.request_repaint();
        };
        fetch(backend.clone(), id.to_owned(), hide, missing, Box::new(done));
    }

    pub fn poll(&mut self) {
        let result = self.running.as_ref().and_then(|slot| slot.lock().unwrap().take());
        if let Some(result) = result {
            self.running = None;
            self.result = Some(result.map(|()| self.path.trim().to_owned()));
        }
    }
}

#[cfg(test)]
mod tests {
    use serde_json::to_value;
    use tailsocks_backend::{Fake, diagnostics::LogLine};

    use super::super::buffer::tests::{line, part};
    use super::*;

    fn saved(answers: Vec<Result<Value, Error>>, path: &Path, hide: bool, replace: bool) -> Result<String, String> {
        let fake = Arc::new(Fake { answers: Mutex::new(answers), ..Fake::default() });
        let backend: Arc<dyn Backend> = fake.clone();
        let mut save = Save { path: path.to_string_lossy().into(), replace, ..Save::default() };
        save.start(&backend, &egui::Context::default(), "a1", hide, "[missing]".into());
        let calls = fake.calls.lock().unwrap();
        assert!(
            matches!(&calls[0], Call::Logs { id, before: None, after: Some(p), wait: false } if id == "a1" && *p == LogPos::default())
        );
        save.poll();
        save.result.expect("it has ended").map_err(|e| e.text)
    }

    #[test]
    fn saves_everything_and_replaces_nothing_by_itself() {
        let folder = std::env::temp_dir().join(format!("tailsocks-logs-test-{}", std::process::id()));
        fs::create_dir_all(&folder).unwrap();
        let path = folder.join("log.txt");
        let private = LogLine { text: "from bob".into(), hidden: "from [user]".into() };
        let answers = || {
            let last = Logs { lines: vec![private.clone()], unfinished: Some(line("half")), ..Logs::default() };
            let first = Logs { more: true, unfinished: Some(line("not here")), ..part(0, 2) };
            vec![Ok(to_value(first).unwrap()), Ok(to_value(last).unwrap())]
        };
        assert_eq!(saved(answers(), &path, true, false), Ok(path.to_string_lossy().into()));
        assert_eq!(fs::read_to_string(&path).unwrap(), "0\n1\nfrom [user]\nhalf\n");
        assert!(saved(answers(), &path, false, false).is_err(), "it would replace a file");
        assert_eq!(fs::read_to_string(&path).unwrap(), "0\n1\nfrom [user]\nhalf\n");
        assert!(saved(answers(), &path, false, true).is_ok());
        assert_eq!(fs::read_to_string(&path).unwrap(), "0\n1\nfrom bob\nhalf\n");

        // Without the whole log there is no file.
        let failed = || Err(Error { reason_code: String::new(), code: "failed".into(), message: "the reason".into() });
        let none = folder.join("none.txt");
        let first = to_value(Logs { more: true, ..part(0, 2) }).unwrap();
        assert_eq!(saved(vec![Ok(first), failed()], &none, true, false), Err("the reason".into()));
        assert!(!none.exists());
        let gap = to_value(Logs { gap: true, more: true, ..part(7, 8) }).unwrap();
        assert!(saved(vec![Ok(gap)], &none, true, false).is_ok());
        assert_eq!(fs::read_to_string(&none).unwrap(), "[missing]\n7\n");
        fs::remove_dir_all(folder).unwrap();
    }
}
