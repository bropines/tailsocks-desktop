//! Tells macOS that the widgets have something new. Only Swift can do that,
//! so a small helper does it, at most once in [`GAP`], however often the
//! state changes. The last change is never lost.

use std::sync::{Arc, Mutex};
use std::time::Duration;

/// Between two runs of the helper.
pub const GAP: Duration = Duration::from_secs(5);

/// Runs the helper. `Err` is why it did not work.
pub type Run = Arc<dyn Fn() -> Result<(), String> + Send + Sync>;

#[derive(Default)]
struct Flags {
    /// A thread runs it, or waits for the gap to end.
    running: bool,
    /// Something changed since that thread last ran it.
    again: bool,
}

pub struct Reload {
    run: Run,
    gap: Duration,
    flags: Arc<Mutex<Flags>>,
}

impl Reload {
    pub fn new(run: Run, gap: Duration) -> Reload {
        Reload { run, gap, flags: Arc::default() }
    }

    /// `failed` is called on another thread, with the first failure of a run.
    pub fn changed(&self, failed: impl Fn(String) + Send + 'static) {
        let mut flags = self.flags.lock().unwrap();
        if flags.running {
            flags.again = true;
            return;
        }
        flags.running = true;
        drop(flags);
        let (run, gap, flags) = (self.run.clone(), self.gap, self.flags.clone());
        std::thread::spawn(move || {
            loop {
                if let Err(why) = run() {
                    failed(why);
                }
                std::thread::sleep(gap);
                let mut flags = flags.lock().unwrap();
                if !std::mem::take(&mut flags.again) {
                    flags.running = false;
                    return;
                }
            }
        });
    }
}

#[cfg(test)]
mod tests {
    use std::sync::atomic::{AtomicUsize, Ordering};
    use std::sync::mpsc;

    use super::*;

    #[test]
    fn many_changes_are_one_or_two_runs() {
        let runs = Arc::new(AtomicUsize::new(0));
        let counted = runs.clone();
        let reload = Reload::new(
            Arc::new(move || {
                counted.fetch_add(1, Ordering::SeqCst);
                Ok(())
            }),
            Duration::from_millis(200),
        );
        for _ in 0..50 {
            reload.changed(|why| panic!("{why}"));
        }
        std::thread::sleep(Duration::from_millis(700));
        assert_eq!(runs.load(Ordering::SeqCst), 2, "the first one and the last change");
        reload.changed(|why| panic!("{why}"));
        std::thread::sleep(Duration::from_millis(400));
        assert_eq!(runs.load(Ordering::SeqCst), 3, "a later change runs it again");
    }

    #[test]
    fn a_failure_is_told() {
        let reload = Reload::new(Arc::new(|| Err("no helper".into())), Duration::from_millis(1));
        let (tx, failed) = mpsc::channel();
        reload.changed(move |why| tx.send(why).unwrap());
        assert_eq!(failed.recv_timeout(Duration::from_secs(5)), Ok("no helper".into()));
    }
}
