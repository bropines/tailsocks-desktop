//! The process that reads one picture, and what starts it and waits for it.
//!
//! The picture comes on its standard input, and one line of JSON with the
//! answer goes to its standard output. Neither is ever an argument or in a
//! file. It ends itself when its time is over, also if nobody waits any more.

use std::ffi::OsString;
use std::io::{Read, Write, stdin, stdout};
use std::process::{Command, ExitCode, Stdio};
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::mpsc;
use std::thread;
use std::time::Duration;

use super::{Origin, Problem, limited, picture};

/// `tailsocks-desktop --read-qr ORIGIN MILLISECONDS`. Only this program
/// starts it.
pub const OPTION: &str = "--read-qr";

/// A picture needs a second or two.
const LIMIT: Duration = Duration::from_secs(20);
/// How much longer it has to start and to end.
const SPARE: Duration = Duration::from_secs(5);
/// Of the answer. A QR code has at most some 7000 characters.
const MAX_ANSWER: u64 = 64 << 10;

impl Origin {
    const ALL: [Origin; 2] = [Origin::File, Origin::Clipboard];

    fn name(self) -> &'static str {
        match self {
            Origin::File => "file",
            Origin::Clipboard => "clipboard",
        }
    }
}

/// Is this process for one picture? Then this does all of it. It must come
/// first: nothing else of the app may start here.
pub fn run(args: &[OsString]) -> Option<ExitCode> {
    let [option, origin, limit] = args else { return None };
    if option != OPTION {
        return None;
    }
    let origin = Origin::ALL.into_iter().find(|known| origin == known.name());
    let limit = limit.to_str().and_then(|limit| limit.parse().ok()).map(Duration::from_millis);
    let (Some(origin), Some(limit)) = (origin, limit) else { return Some(ExitCode::FAILURE) };
    std::panic::set_hook(Box::new(|_| {})); // its text could have something of the picture
    thread::spawn(move || {
        thread::sleep(limit);
        say(&Err(Problem::Slow));
        std::process::exit(1);
    });
    say(&limited(stdin().lock(), origin).and_then(|bytes| picture::read(&bytes, origin)));
    Some(ExitCode::SUCCESS)
}

/// Says it, unless something was said before.
fn say(answer: &Result<String, Problem>) {
    static SAID: AtomicBool = AtomicBool::new(false);
    if SAID.swap(true, Ordering::Relaxed) {
        return;
    }
    if let Ok(line) = serde_json::to_string(answer) {
        let mut out = stdout().lock();
        let _ = writeln!(out, "{line}").and_then(|()| out.flush());
    }
}

/// Reads a picture in another process. It waits for that, so call it on
/// another thread than the window's.
pub fn read(bytes: Vec<u8>, origin: Origin) -> Result<String, Problem> {
    let mut command = Command::new(std::env::current_exe()?);
    command.args([OPTION, origin.name(), &LIMIT.as_millis().to_string()]);
    ask(command, bytes, LIMIT + SPARE)
}

/// Gives it the picture and returns its answer. After `limit` it is ended.
fn ask(mut command: Command, bytes: Vec<u8>, limit: Duration) -> Result<String, Problem> {
    command.stdin(Stdio::piped()).stdout(Stdio::piped()).stderr(Stdio::null());
    #[cfg(windows)]
    {
        use std::os::windows::process::CommandExt;
        command.creation_flags(windows_sys::Win32::System::Threading::CREATE_NO_WINDOW);
    }
    let mut child = command.spawn()?;
    // Both have their own thread: it may not read, and it may say nothing.
    if let Some(mut input) = child.stdin.take() {
        thread::spawn(move || input.write_all(&bytes));
    }
    let (tx, rx) = mpsc::channel();
    if let Some(output) = child.stdout.take() {
        thread::spawn(move || {
            let mut line = Vec::new();
            let read = output.take(MAX_ANSWER).read_to_end(&mut line);
            tx.send(read.map(|_| line))
        });
    }
    let said = rx.recv_timeout(limit);
    let _ = child.kill(); // if it is still there
    let _ = child.wait();
    match said {
        // Without an answer it has crashed, which only such a picture does.
        Ok(line) => serde_json::from_slice(&line?).unwrap_or(Err(Problem::Broken)),
        Err(_) => Err(Problem::Slow),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn only_exactly_its_own_arguments_make_it_a_reader() {
        let args = |all: &[&str]| all.iter().map(OsString::from).collect::<Vec<_>>();
        for other in [&[][..], &[OPTION], &[OPTION, "file"], &["--link", OPTION, "file"], &[OPTION, "file", "1", "2"]] {
            assert!(run(&args(other)).is_none(), "{other:?}");
        }
        for wrong in [["other", "1000"], ["file", "x"], ["", "1000"], ["file", "-1"]] {
            assert!(run(&args(&[OPTION, wrong[0], wrong[1]])).is_some(), "{wrong:?}");
        }
    }

    /// What the real process says is in `tests/read_qr.rs`.
    #[cfg(unix)]
    #[test]
    fn a_process_that_crashes_or_hangs_is_no_problem() {
        let shell = |script: &str, limit| {
            let mut command = Command::new("/bin/sh");
            command.args(["-c", script]);
            ask(command, vec![7; 1 << 20], Duration::from_millis(limit))
        };
        const LONG: u64 = 20_000;
        assert_eq!(shell(r#"cat >/dev/null; echo '{"Ok":"text"}'"#, LONG).as_deref(), Ok("text"));
        assert_eq!(shell(r#"echo '{"Err":"NoCode"}'"#, LONG), Err(Problem::NoCode), "it does not read its input");
        for crash in ["exit 1", "kill -9 $$", "echo broken", "exec yes"] {
            assert_eq!(shell(crash, LONG), Err(Problem::Broken), "{crash}");
        }
        assert_eq!(shell("exec sleep 60", 10), Err(Problem::Slow));
        let missing = ask(Command::new("/no/such/program"), Vec::new(), Duration::from_secs(1));
        assert!(matches!(missing, Err(Problem::Failed(_))), "{missing:?}");
    }
}
