//! Files that the user saves with the system's dialog. The thread that has
//! waited for the dialog also writes the file. So no page has to be shown for
//! that, and what became of it stays without a window.

use std::path::{Path, PathBuf};
use std::sync::{Arc, Condvar, Mutex};
use std::time::Duration;

use crate::backup::file;
use crate::errors::Failure;
use crate::system::{Picked, Task};

/// When the app quits, it waits so long for a file that is being written.
pub const LIMIT: Duration = Duration::from_secs(5);

/// What is in the file. There is one export of each at a time.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum What {
    Settings,
    /// Of sent files.
    History,
    /// An encrypted backup.
    Backup,
}

#[derive(Clone, Debug, PartialEq)]
pub enum Export {
    /// The dialog is open.
    Choosing,
    Writing,
    /// With the number of its rows, if it has any.
    Saved(PathBuf, usize),
    NoDialog,
    /// With the file and the reason.
    Failed(String),
    /// The names of accounts of which something is not known, and whether the
    /// saved proxies are in it.
    Backup(PathBuf, Vec<String>, bool),
    /// No backup was saved.
    Refused(Failure),
}

type All = (Mutex<Vec<(What, Export)>>, Condvar);

/// The last export of each, until the user has seen it.
#[derive(Clone, Default)]
pub struct Exports(Arc<All>);

/// All of the file or nothing: one that is there stays until then.
fn write(path: &Path, content: &[u8], rows: usize) -> Export {
    match file::save(path, content) {
        Ok(path) => Export::Saved(path, rows),
        Err(e) => Export::Failed(format!("{}: {e}", path.display())),
    }
}

impl Exports {
    pub fn of(&self, what: What) -> Option<Export> {
        self.0.0.lock().unwrap().iter().find(|(of, _)| *of == what).map(|(_, export)| export.clone())
    }

    pub fn is_running(&self, what: What) -> bool {
        matches!(self.of(what), Some(Export::Choosing | Export::Writing))
    }

    fn set(&self, what: What, export: Option<Export>) {
        let (all, changed) = &*self.0;
        let mut all = all.lock().unwrap();
        all.retain(|(of, _)| *of != what);
        all.extend(export.map(|export| (what, export)));
        changed.notify_all();
    }

    /// `place` is the open dialog. Nothing is saved without its answer.
    pub fn start(&self, what: What, place: Task<Picked>, content: Vec<u8>, rows: usize) {
        self.start_with(what, place, move |path| write(path, &content, rows));
    }

    /// The same, with something else that makes the file. It may take a while.
    pub fn start_with(&self, what: What, place: Task<Picked>, write: impl FnOnce(&Path) -> Export + Send + 'static) {
        self.set(what, Some(Export::Choosing));
        let all = self.clone();
        place.then(move |picked| {
            let done = match picked {
                Picked::Canceled => None,
                Picked::NoDialog => Some(Export::NoDialog),
                Picked::Paths(paths) => paths.first().map(|path| {
                    all.set(what, Some(Export::Writing));
                    write(path)
                }),
            };
            all.set(what, done);
        });
    }

    /// The user has seen it.
    pub fn forget(&self, what: What) {
        if !self.is_running(what) {
            self.set(what, None);
        }
    }

    /// Waits for files that are being written, but not for open dialogs: they
    /// may stay for a long time, and nothing was chosen in them yet. Returns
    /// whether all files are written.
    pub fn finish(&self, limit: Duration) -> bool {
        let (all, changed) = &*self.0;
        let writing = |all: &mut Vec<(What, Export)>| all.iter().any(|(_, export)| *export == Export::Writing);
        let waited = changed.wait_timeout_while(all.lock().unwrap(), limit, writing).unwrap();
        !waited.1.timed_out()
    }
}

#[cfg(test)]
mod tests {
    use std::sync::mpsc;
    use std::time::Instant;

    use eframe::egui::Context;

    use super::*;

    fn folder(name: &str) -> PathBuf {
        let folder = std::env::temp_dir().join(format!("tailsocks-export-{name}-{}", std::process::id()));
        std::fs::create_dir_all(&folder).unwrap();
        folder
    }

    /// Nobody looks for the answer: the page, or even the window, is gone.
    #[test]
    fn the_file_is_written_without_a_page() {
        let (exports, folder) = (Exports::default(), folder("page"));
        let (choose, chosen) = mpsc::channel();
        let place = Task::run(&Context::default(), move || chosen.recv().unwrap());
        exports.start(What::History, place, b"a,b".to_vec(), 1);
        assert!(exports.is_running(What::History) && !exports.is_running(What::Settings));
        exports.forget(What::History);
        assert_eq!(exports.of(What::History), Some(Export::Choosing), "it still runs");
        assert!(exports.finish(Duration::ZERO), "an open dialog does not hold up the end of the app");

        let path = folder.join("a.csv");
        choose.send(Picked::Paths(vec![path.clone()])).unwrap();
        let (all, changed) = &*exports.0;
        let saved = Export::Saved(path.clone(), 1);
        let waits = |all: &mut Vec<(What, Export)>| *all != [(What::History, saved.clone())];
        let limit = Duration::from_secs(30);
        let waited = changed.wait_timeout_while(all.lock().unwrap(), limit, waits).unwrap();
        assert!(!waited.1.timed_out(), "{:?}", waited.0);
        drop(waited);
        assert_eq!(std::fs::read(&path).unwrap(), b"a,b");
        exports.forget(What::History);
        assert_eq!(exports.of(What::History), None);
        std::fs::remove_dir_all(folder).unwrap();
    }

    #[test]
    fn says_what_became_of_it() {
        let (exports, folder) = (Exports::default(), folder("result"));
        let run = |picked| {
            exports.start(What::Settings, Task::done(picked), b"new".to_vec(), 0);
            exports.of(What::Settings)
        };
        assert_eq!(run(Picked::NoDialog), Some(Export::NoDialog));
        assert_eq!(run(Picked::Canceled), None);
        let missing = folder.join("missing").join("a.json");
        let Some(Export::Failed(why)) = run(Picked::Paths(vec![missing.clone()])) else { panic!("it has no folder") };
        assert!(why.starts_with(&format!("{}: ", missing.display())), "{why}");
        std::fs::remove_dir_all(folder).unwrap();
    }

    #[test]
    fn the_end_of_the_app_waits_for_a_file_but_not_forever() {
        let exports = Exports::default();
        exports.set(What::Settings, Some(Export::Writing));
        assert!(!exports.finish(Duration::from_millis(10)), "there is a limit");
        let (writer, began) = (exports.clone(), Instant::now());
        let thread = std::thread::spawn(move || writer.set(What::Settings, Some(Export::Saved("a".into(), 0))));
        assert!(exports.finish(Duration::from_secs(30)) && began.elapsed() < Duration::from_secs(20));
        assert_eq!(exports.of(What::Settings), Some(Export::Saved("a".into(), 0)), "it is written");
        thread.join().unwrap();
    }
}
