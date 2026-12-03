//! The widgets of macOS and the actions of Shortcuts, see
//! `packaging/macos/widgets`. They live in extensions that macOS keeps in a
//! sandbox, which may only use `widget/` in the data folder: an App Group
//! would need a Developer ID. So:
//!
//! - the app writes what the tray menu shows to `widget/state.json`, see
//!   [`state`], and runs a helper that asks macOS to draw the widgets again,
//!   see [`reload`];
//! - a widget or a Shortcut writes a request to `widget/requests` and sends a
//!   distributed notification, and the app does the request only if the tray
//!   menu offers it now, see [`requests`] and [`crate::shell::Shell`].
//!
//! Only the packaged app of the user's own data folder has them.

use std::path::{Path, PathBuf};
use std::time::{Duration, SystemTime};

pub mod reload;
pub mod requests;
pub mod state;

#[cfg(target_os = "macos")]
pub mod mac;

use reload::Reload;
use state::State;

/// The folder in the data folder. The extensions' entitlements name it.
pub const FOLDER: &str = "widget";
const STATE: &str = "state.json";
pub const REQUESTS: &str = "requests";
/// Where Shortcuts puts files for sending. The window for sending reads them
/// from there.
const OUTBOX: &str = "outbox";
/// Files for sending that are older are removed when the app starts.
const OUTBOX_AGE: Duration = Duration::from_secs(24 * 60 * 60);

pub struct Widgets {
    dir: PathBuf,
    /// What was last written, with `updated` 0.
    last: Option<State>,
    reload: Reload,
}

impl Widgets {
    /// Makes the folders, and removes requests that nobody waits for now.
    pub fn new(root: &Path, reload: Reload) -> std::io::Result<Widgets> {
        let dir = root.join(FOLDER);
        let mut folder = std::fs::DirBuilder::new();
        folder.recursive(true);
        #[cfg(unix)]
        std::os::unix::fs::DirBuilderExt::mode(&mut folder, 0o700);
        folder.create(dir.join(REQUESTS))?;
        requests::clear(&dir.join(REQUESTS));
        remove_old(&dir.join(OUTBOX), SystemTime::now());
        Ok(Widgets { dir, last: None, reload })
    }

    pub fn requests(&self) -> PathBuf {
        self.dir.join(REQUESTS)
    }

    /// Writes the state if it has changed, and then has the widgets drawn
    /// again. `failed` is called on another thread if the helper fails.
    pub fn update(&mut self, state: State, failed: impl Fn(String) + Send + 'static) -> std::io::Result<()> {
        if self.last.as_ref() == Some(&state) {
            return Ok(());
        }
        let updated = SystemTime::now().duration_since(SystemTime::UNIX_EPOCH).map_or(0, |t| t.as_secs());
        write(&self.dir, &State { updated, ..state.clone() })?;
        self.last = Some(state);
        self.reload.changed(failed);
        Ok(())
    }

    /// When the app quits: the widgets say that it does not run.
    pub fn end(&mut self) {
        let state = State { version: state::VERSION, running: false, ..State::default() };
        let _ = self.update(state, |_| ()); // nobody is there to read an error
    }
}

/// Never half of it: a widget may read it at any moment.
pub fn write(dir: &Path, state: &State) -> std::io::Result<()> {
    let json = serde_json::to_vec_pretty(state).map_err(std::io::Error::other)?;
    let temporary = dir.join(format!(".{STATE}.new"));
    std::fs::write(&temporary, json)?;
    std::fs::rename(&temporary, dir.join(STATE))
}

fn remove_old(dir: &Path, now: SystemTime) {
    let Ok(entries) = std::fs::read_dir(dir) else { return };
    for entry in entries.filter_map(Result::ok) {
        let modified = entry.metadata().and_then(|meta| meta.modified()).unwrap_or(SystemTime::UNIX_EPOCH);
        if now.duration_since(modified).unwrap_or_default() > OUTBOX_AGE {
            let _ = std::fs::remove_dir_all(entry.path()).or_else(|_| std::fs::remove_file(entry.path()));
        }
    }
}

#[cfg(test)]
mod tests {
    use std::sync::Arc;
    use std::sync::atomic::{AtomicUsize, Ordering};

    use super::*;

    fn temporary(name: &str) -> PathBuf {
        let dir = std::env::temp_dir().join(format!("tailsocks-widgets-{name}-{}", std::process::id()));
        let _ = std::fs::remove_dir_all(&dir);
        dir
    }

    #[test]
    fn the_state_is_written_only_when_it_changes() {
        let root = temporary("state");
        let runs = Arc::new(AtomicUsize::new(0));
        let counted = runs.clone();
        let run = Arc::new(move || {
            counted.fetch_add(1, Ordering::SeqCst);
            Ok(())
        });
        std::fs::create_dir_all(root.join(FOLDER).join(REQUESTS)).unwrap();
        std::fs::write(root.join(FOLDER).join(REQUESTS).join("old.json"), r#"{"do":"show"}"#).unwrap();
        let mut widgets = Widgets::new(&root, Reload::new(run, Duration::from_millis(10))).unwrap();
        assert_eq!(std::fs::read_dir(widgets.requests()).unwrap().count(), 0, "old requests are gone");

        let file = root.join(FOLDER).join(STATE);
        let read = || serde_json::from_slice::<State>(&std::fs::read(&file).unwrap()).unwrap();
        let state = State { version: state::VERSION, running: true, ..State::default() };
        widgets.update(state.clone(), |why| panic!("{why}")).unwrap();
        let written = read();
        assert!(written.running && written.updated > 0);
        std::fs::remove_file(&file).unwrap();
        widgets.update(state, |why| panic!("{why}")).unwrap();
        assert!(!file.exists(), "the same state is not written again");

        widgets.end();
        assert!(!read().running);
        std::thread::sleep(Duration::from_millis(100));
        assert_eq!(runs.load(Ordering::SeqCst), 2, "the widgets are drawn again after each change");
        assert!(!root.join(FOLDER).join(format!(".{STATE}.new")).exists());
        std::fs::remove_dir_all(&root).unwrap();
    }

    #[test]
    fn old_files_for_sending_are_removed() {
        let dir = temporary("outbox");
        std::fs::create_dir_all(dir.join("a")).unwrap();
        std::fs::write(dir.join("a").join("f.txt"), "x").unwrap();
        remove_old(&dir, SystemTime::now());
        assert!(dir.join("a").exists(), "a new one stays");
        remove_old(&dir, SystemTime::now() + OUTBOX_AGE + Duration::from_secs(60));
        assert!(!dir.join("a").exists());
        std::fs::remove_dir_all(&dir).unwrap();
    }
}
