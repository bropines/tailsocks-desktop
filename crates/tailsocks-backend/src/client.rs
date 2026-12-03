use std::io::{self, BufRead, BufReader, Read, Write};
use std::path::PathBuf;
use std::process::{Child, Command, Stdio};
use std::sync::mpsc::{self, Receiver, RecvTimeoutError, Sender};
use std::sync::{Arc, Mutex, Weak};
use std::thread;
use std::time::{Duration, Instant};

use serde_json::Value;

use crate::protocol::{Hello, MAX_MESSAGE, Message, Request, VERSION};
use crate::transport::{self, Stream};
use crate::{Age, Backend, Build, Call, Error, Link, Reply, View};

/// Longer than anything the layer does for one request, such as stopping an
/// account while another operation on it ends.
const ANSWER_TIMEOUT: Duration = Duration::from_secs(60);
const START_TIMEOUT: Duration = Duration::from_secs(20);
const MAX_DELAY: Duration = Duration::from_secs(30);
/// How long an old layer may take until it no longer listens. It still has
/// the lock of the data folder then, so a new one waits or ends.
const END_TIMEOUT: Duration = Duration::from_secs(10);
/// How long the new layer may take after that. Later it is still started, but
/// the user gets an answer.
const REPLACE_TIMEOUT: Duration = Duration::from_secs(40);
/// The error code of a layer with another version of the protocol.
const MISMATCH: &str = "protocol_mismatch";

pub struct Options {
    /// What the app is. tailsocksd should come from the same package.
    pub own: Build,
    /// The tailsocksd program.
    pub program: PathBuf,
    /// The data folder. `None` is the user's own one.
    pub root: Option<PathBuf>,
    /// The tailscaled program. `None` is the one next to `program`.
    pub tailscaled: Option<PathBuf>,
    /// The name in the layer's log.
    pub name: String,
}

impl Options {
    /// The paths may be relative to the current folder, but the layer runs in
    /// another one.
    fn absolute(self) -> Options {
        let full = |path: PathBuf| std::path::absolute(&path).unwrap_or(path);
        let (root, tailscaled) = (self.root.map(full), self.tailscaled.map(full));
        Options { program: full(self.program), root, tailscaled, ..self }
    }
}

/// Connects to the layer, starts it if it does not run, and follows its state.
///
/// One connection receives the events. Every call has its own short one, so no
/// connection reads and writes at the same time.
pub struct Client {
    shared: Arc<Shared>,
    wake: Sender<()>,
}

struct Shared {
    options: Options,
    view: Mutex<View>,
    last: Mutex<Last>,
    /// While a layer is replaced.
    attempt: Mutex<Option<Arc<Attempt>>>,
    changed: Box<dyn Fn() + Send + Sync>,
}

#[derive(Clone, Default)]
struct Last {
    /// See [`Backend::layer`].
    layer: Option<Build>,
    /// How many connections with events there were.
    connections: u64,
    /// See [`Backend::can`].
    capabilities: Vec<String>,
}

/// One click on "Replace". Two threads agree through it, so that an old layer
/// is never told to end after the user has read that nothing was done.
#[derive(Default)]
struct Attempt(Mutex<Step>);

#[derive(Clone, Copy, Debug, Default, PartialEq)]
enum Step {
    /// Nothing has happened to the old layer yet.
    #[default]
    Looking,
    /// Nothing will happen to it either.
    CalledOff,
    /// It was told to end, after so many connections.
    Ending(u64),
    /// It no longer listens.
    Ended(u64),
}

impl Attempt {
    fn step(&self) -> Step {
        *self.0.lock().unwrap()
    }

    /// Only the first of the two threads gets `true`.
    fn decide(&self, step: Step) -> bool {
        let mut now = self.0.lock().unwrap();
        let first = *now == Step::Looking;
        if first {
            *now = step;
        }
        first
    }

    fn set(&self, step: Step) {
        *self.0.lock().unwrap() = step;
    }
}

impl Client {
    /// `changed` is called on another thread after every change of the view.
    pub fn start(options: Options, changed: impl Fn() + Send + Sync + 'static) -> Client {
        Client::new(options, changed, true)
    }

    /// The same, but only for a layer that already runs. Without one it is
    /// [`Link::Stopped`] until [`Backend::reconnect`], also if that was called
    /// before. What was connected once is followed as always.
    pub fn attach(options: Options, changed: impl Fn() + Send + Sync + 'static) -> Client {
        Client::new(options, changed, false)
    }

    fn new(options: Options, changed: impl Fn() + Send + Sync + 'static, starts: bool) -> Client {
        let shared = Arc::new(Shared::new(options, changed));
        let (wake, woken) = mpsc::channel();
        let weak = Arc::downgrade(&shared);
        // It ends after the client is gone and the layer sends something or
        // ends: a blocked read has no other end.
        thread::spawn(move || run(&weak, &woken, starts));
        Client { shared, wake }
    }
}

impl Backend for Client {
    fn view(&self) -> View {
        self.shared.view.lock().unwrap().clone()
    }

    fn call(&self, call: Call, reply: Reply) {
        if let Call::Shutdown { .. } = call {
            // The user's stop is final: it is no part of a replacement.
            *self.shared.attempt.lock().unwrap() = None;
        }
        let shared = self.shared.clone();
        thread::spawn(move || {
            let (tx, rx) = mpsc::channel();
            // A second thread, because a pipe has no read timeout.
            thread::spawn(move || tx.send(shared.ask(&call)));
            reply(rx.recv_timeout(ANSWER_TIMEOUT).unwrap_or_else(|_| {
                Err(client_error("TailSocks did not answer in time; whether it did what was asked is not known"))
            }));
        });
    }

    fn reconnect(&self) {
        let _ = self.wake.send(()); // the thread ends only after self
    }

    fn layer(&self) -> Option<Build> {
        self.shared.last.lock().unwrap().layer.clone()
    }

    fn can(&self, capability: &str) -> bool {
        self.shared.last.lock().unwrap().capabilities.iter().any(|c| c == capability)
    }

    fn replace(&self, old: Build, reply: Reply) {
        let shared = self.shared.clone();
        thread::spawn(move || reply(shared.replace(old).map(|()| Value::Null)));
    }
}

fn client_error(message: impl ToString) -> Error {
    Error { reason_code: String::new(), code: "client".into(), message: message.to_string() }
}

/// Why following the layer ended.
enum End {
    /// On purpose.
    Shutdown,
    WrongVersion(String),
    /// There is no layer.
    Absent(io::Error),
    /// It was connected and then was not.
    Lost(io::Error),
    Failed(String),
    /// The [`Client`] is gone.
    Dropped,
}

/// `starts` says whether it may start a layer before anyone wants that.
fn run(weak: &Weak<Shared>, woken: &Receiver<()>, mut starts: bool) {
    let mut delay = Duration::from_millis(500);
    loop {
        let mut end = follow(weak);
        if let End::Absent(_) = end {
            if !starts {
                let Some(shared) = weak.upgrade() else { return };
                shared.set_link(Link::Stopped);
                drop(shared);
                if woken.recv().is_err() {
                    return;
                }
                let Some(shared) = weak.upgrade() else { return };
                shared.set_link(Link::Connecting);
                starts = true;
                continue;
            }
            end = start_and_follow(weak);
        }
        // There was one, so a lost one is started again.
        starts |= !matches!(end, End::Failed(_));
        let Some(shared) = weak.upgrade() else { return };
        match end {
            End::Dropped => return,
            End::Shutdown if shared.replacing() => {
                delay = Duration::from_millis(500);
                continue;
            }
            End::Shutdown | End::WrongVersion(_) => {
                let old = matches!(end, End::WrongVersion(_));
                while woken.try_recv().is_ok() {} // only a wish from now on counts
                shared.set_link(match end {
                    End::WrongVersion(message) => Link::WrongVersion(message),
                    _ => Link::Stopped,
                });
                drop(shared);
                if woken.recv().is_err() {
                    return;
                }
                let Some(shared) = weak.upgrade() else { return };
                shared.set_link(Link::Connecting);
                if old && let Err(e) = shared.end_in_time(None, &Arc::default()) {
                    shared.set_link(Link::Failed(e.message));
                    drop(shared);
                    if let Err(RecvTimeoutError::Disconnected) = woken.recv_timeout(delay) {
                        return;
                    }
                }
                delay = Duration::from_millis(500);
                continue;
            }
            End::Lost(e) => {
                delay = Duration::from_millis(500); // it did work
                shared.set_link(Link::Failed(format!(
                    "the connection to the background program of TailSocks was lost: {e}"
                )));
            }
            End::Absent(e) => {
                shared.set_link(Link::Failed(format!("the background program of TailSocks does not run: {e}")))
            }
            End::Failed(message) => shared.set_link(Link::Failed(message)),
        }
        drop(shared);
        // A wish to reconnect only makes the wait shorter.
        if let Err(RecvTimeoutError::Disconnected) = woken.recv_timeout(delay) {
            return;
        }
        delay = (delay * 2).min(MAX_DELAY);
    }
}

/// Starts the layer and follows it. If it cannot run, its own words say why.
fn start_and_follow(weak: &Weak<Shared>) -> End {
    let mut child = match weak.upgrade() {
        None => return End::Dropped,
        Some(shared) => match shared.background().stderr(Stdio::piped()).spawn() {
            Ok(child) => child,
            Err(e) => return End::Failed(shared.cannot_run(&e)),
        },
    };
    let stderr = child.stderr.take();
    let limit = Instant::now() + START_TIMEOUT;
    loop {
        match follow(weak) {
            End::Absent(e) => match child.try_wait() {
                Ok(Some(status)) => {
                    // Another app may have started its layer first, so that
                    // ours ended. Then this connects.
                    return match follow(weak) {
                        End::Absent(_) => {
                            let why = text(stderr);
                            End::Failed(format!("the background program of TailSocks ended ({status}): {why}"))
                        }
                        end => end,
                    };
                }
                Err(e) => return End::Failed(format!("the background program of TailSocks: {e}")),
                Ok(None) if Instant::now() > limit => {
                    reap(child);
                    return End::Failed(format!(
                        "the background program of TailSocks started but does not answer: {e}"
                    ));
                }
                Ok(None) => thread::sleep(Duration::from_millis(50)),
            },
            end => {
                reap(child);
                return end;
            }
        }
    }
}

/// Collects the layer when it ends, so that it does not stay as a zombie.
fn reap(mut child: Child) {
    thread::spawn(move || child.wait());
}

fn text(stderr: Option<impl Read>) -> String {
    let mut out = Vec::new();
    if let Some(mut s) = stderr {
        let _ = s.by_ref().take(4096).read_to_end(&mut out); // what there is
    }
    String::from_utf8_lossy(&out).trim().to_string()
}

/// Connects and passes on the events until something ends it.
fn follow(weak: &Weak<Shared>) -> End {
    let mut stream = {
        let Some(shared) = weak.upgrade() else { return End::Dropped };
        let path = match shared.socket() {
            Ok(path) => path,
            Err(e) => return End::Failed(e),
        };
        let mut stream = match transport::connect(&path) {
            Ok(s) => BufReader::new(s),
            Err(e) if absent(&e) => return End::Absent(e),
            Err(e) => return End::Failed(format!("cannot connect to the background program of TailSocks: {e}")),
        };
        match shared.hello(&mut stream, true) {
            Ok(hello) => {
                {
                    let mut last = shared.last.lock().unwrap();
                    last.layer = Some(Build { version: hello.version, time: hello.build });
                    last.connections += 1;
                    last.capabilities = hello.capabilities;
                }
                shared.change(|v| {
                    v.link = Link::Connected;
                    v.snapshot = Arc::new(hello.snapshot);
                });
            }
            Err((e, layer)) if e.code == MISMATCH => {
                let mut last = shared.last.lock().unwrap();
                (last.layer, last.capabilities) = (layer, Vec::new());
                return End::WrongVersion(e.message);
            }
            Err((e, _)) => return End::Failed(e.message),
        }
        stream
    };
    loop {
        let message = read(&mut stream);
        let Some(shared) = weak.upgrade() else { return End::Dropped };
        match message {
            Ok(Message { event, .. }) if event == "shutdown" => return End::Shutdown,
            Ok(Message { event, snapshot: Some(snapshot), .. }) if event == "snapshot" => {
                shared.change(|v| v.snapshot = Arc::new(snapshot));
            }
            Ok(_) => {} // an event of a newer layer
            Err(e) => return End::Lost(e),
        }
    }
}

/// A missing socket or pipe, or a socket that a dead layer left.
fn absent(e: &io::Error) -> bool {
    matches!(e.kind(), io::ErrorKind::NotFound | io::ErrorKind::ConnectionRefused)
}

fn read(stream: &mut BufReader<Box<dyn Stream>>) -> io::Result<Message> {
    let mut line = Vec::new();
    stream.take(MAX_MESSAGE).read_until(b'\n', &mut line)?;
    if line.last() != Some(&b'\n') {
        let why = if line.len() as u64 == MAX_MESSAGE { "a message is too long" } else { "the connection was closed" };
        return Err(io::Error::new(io::ErrorKind::UnexpectedEof, why));
    }
    Ok(serde_json::from_slice(&line)?)
}

/// Sends a call and reads its answer. Only for a connection without events, or
/// for hello, which is answered before the first event.
fn exchange(stream: &mut BufReader<Box<dyn Stream>>, id: u64, call: &Call) -> Result<Value, Error> {
    result(id, answer(stream, id, call)?)
}

fn answer(stream: &mut BufReader<Box<dyn Stream>>, id: u64, call: &Call) -> Result<Message, Error> {
    let mut line = serde_json::to_vec(&Request { id, call }).map_err(client_error)?;
    line.push(b'\n');
    stream.get_mut().write_all(&line).map_err(client_error)?;
    read(stream).map_err(client_error)
}

fn result(id: u64, m: Message) -> Result<Value, Error> {
    match (m.error, m.result) {
        (Some(e), _) => Err(e),
        (None, Some(result)) if m.id == id => Ok(result),
        _ => Err(client_error("the background program of TailSocks sent a wrong answer")),
    }
}

impl Shared {
    fn new(options: Options, changed: impl Fn() + Send + Sync + 'static) -> Shared {
        let (view, last, attempt) = (Mutex::default(), Mutex::default(), Mutex::default());
        Shared { options: options.absolute(), view, last, attempt, changed: Box::new(changed) }
    }

    fn change(&self, f: impl FnOnce(&mut View)) {
        f(&mut self.view.lock().unwrap());
        (self.changed)();
    }

    fn set_link(&self, link: Link) {
        self.change(|v| v.link = link);
    }

    /// tailsocksd in its own session of signals, so that Ctrl+C for the app
    /// does not end it, and without a console window.
    fn command(&self) -> Command {
        let mut c = Command::new(&self.options.program);
        if let Some(root) = &self.options.root {
            c.arg("--root").arg(root);
        }
        if let Some(tailscaled) = &self.options.tailscaled {
            c.arg("--tailscaled").arg(tailscaled);
        }
        c.stdin(Stdio::null()).stdout(Stdio::null());
        #[cfg(unix)]
        std::os::unix::process::CommandExt::process_group(&mut c, 0);
        #[cfg(windows)]
        {
            use windows_sys::Win32::System::Threading::{CREATE_NEW_PROCESS_GROUP, CREATE_NO_WINDOW};
            std::os::windows::process::CommandExt::creation_flags(&mut c, CREATE_NO_WINDOW | CREATE_NEW_PROCESS_GROUP);
        }
        c
    }

    /// The layer itself. It goes on running after the app, so it must not keep
    /// the app's current folder in use. `go/internal/client/start.go` starts
    /// it in the same folder.
    fn background(&self) -> Command {
        let mut c = self.command();
        // As go/internal/client/start.go: when this program started the layer,
        // so that a stop the user gave in between is not lost.
        let nanos = std::time::SystemTime::now()
            .duration_since(std::time::UNIX_EPOCH)
            .map_or(0, |d| d.as_nanos());
        c.arg("--background").arg("--spawned").arg(nanos.to_string());
        if let Some(folder) = self.options.program.parent() {
            c.current_dir(folder);
        }
        c
    }

    fn cannot_run(&self, e: &io::Error) -> String {
        format!("cannot run {}: {e}", self.options.program.display())
    }

    /// Only tailsocksd knows the address. It is asked each time: this takes
    /// milliseconds, and the folder of the socket may have changed.
    fn socket(&self) -> Result<String, String> {
        let out = self
            .command()
            .arg("--print-socket")
            .stdout(Stdio::piped())
            .stderr(Stdio::piped())
            .output()
            .map_err(|e| self.cannot_run(&e))?;
        let path = String::from_utf8_lossy(&out.stdout).trim().to_string();
        if !out.status.success() || path.is_empty() {
            let why = String::from_utf8_lossy(&out.stderr);
            return Err(format!(
                "{} does not tell its address ({}): {}",
                self.options.program.display(),
                out.status,
                why.trim()
            ));
        }
        Ok(path)
    }

    fn connect(&self) -> Result<BufReader<Box<dyn Stream>>, Error> {
        let path = self.socket().map_err(client_error)?;
        let stream = transport::connect(&path)
            .map_err(|e| client_error(format!("cannot connect to the background program of TailSocks: {e}")))?;
        Ok(BufReader::new(stream))
    }

    /// An error may also say which layer it is from.
    fn hello(&self, stream: &mut BufReader<Box<dyn Stream>>, events: bool) -> Result<Hello, (Error, Option<Build>)> {
        let mut m = answer(stream, 1, &hello_call(&self.options.name, events)).map_err(|e| (e, None))?;
        let layer = m.layer.take();
        let hello = result(1, m).and_then(|value| serde_json::from_value(value).map_err(client_error));
        hello.map_err(|e| (e, layer))
    }

    fn ask(&self, call: &Call) -> Result<Value, Error> {
        let mut stream = self.connect()?;
        self.hello(&mut stream, false).map_err(|(e, _)| e)?;
        exchange(&mut stream, 2, call)
    }

    /// Which build the program is that would be started. So it also says
    /// whether that program can run at all.
    fn program(&self) -> Result<Build, Error> {
        let out = self
            .command()
            .arg("--print-build")
            .stdout(Stdio::piped())
            .stderr(Stdio::piped())
            .output()
            .map_err(|e| client_error(self.cannot_run(&e)))?;
        let build = serde_json::from_slice(&out.stdout).ok().filter(|_| out.status.success());
        build.ok_or_else(|| {
            let (program, why) = (self.options.program.display(), String::from_utf8_lossy(&out.stderr));
            client_error(format!("{program} does not say which build it is ({}): {}", out.status, why.trim()))
        })
    }

    /// Tells the old layer to end, and waits until it no longer listens. Its
    /// accounts go on running. `old` is the one that the user wants to
    /// replace, or `None` for one with another version of the protocol.
    /// `false` means that another app has already replaced it.
    fn end(&self, old: Option<&Build>, attempt: &Attempt) -> Result<bool, Error> {
        let (own, program) = (&self.options.own, self.program()?);
        if matches!(program.age(own), Age::Older | Age::Newer) {
            return Err(client_error(format!(
                "{} is from another build ({program}) than this window ({own}), so nothing was replaced. \
                 Install TailSocks again",
                self.options.program.display()
            )));
        }
        // The other one is not older, so this would be a step back.
        let newer = |found: &Build| {
            client_error(format!(
                "the running background program of TailSocks ({found}) is newer than this window ({own}), \
                 so nothing was replaced. Start the newer TailSocks"
            ))
        };
        let mut stream = self.connect()?;
        match (self.hello(&mut stream, false), old) {
            (Ok(hello), Some(old)) => {
                let found = Build { version: hello.version, time: hello.build };
                match found.age(own) {
                    Age::Same => return Ok(false),
                    Age::Newer => return Err(newer(&found)),
                    _ if found != *old => {
                        return Err(client_error(format!(
                            "another background program of TailSocks ({found}) runs now, so nothing was replaced"
                        )));
                    }
                    _ => {}
                }
            }
            (Ok(_), None) => return Ok(false),
            (Err((e, layer)), None) if e.code == MISMATCH => {
                if let Some(found) = layer.filter(|found| found.age(own) == Age::Newer) {
                    return Err(newer(&found));
                }
                // It has closed the first one. Without hello it only knows
                // "shutdown", which is the same in all versions.
                stream = self.connect()?;
            }
            (Err((e, _)), _) => return Err(e),
        }
        let connections = self.last.lock().unwrap().connections;
        if !attempt.decide(Step::Ending(connections)) {
            return Err(client_error("it was called off")); // nobody waits for it
        }
        match exchange(&mut stream, 2, &Call::Shutdown { stop_accounts: false }) {
            // It has refused, so it goes on.
            Err(e) if e.code != "client" => {
                attempt.set(Step::CalledOff);
                return Err(e);
            }
            // Without an answer it is not known. What comes next shows it.
            _ => {}
        }
        // It closes the connection once it no longer listens.
        let _ = stream.read_to_end(&mut Vec::new());
        attempt.set(Step::Ended(connections));
        Ok(true)
    }

    /// Like [`Shared::end`], but it comes back if the old layer hangs.
    fn end_in_time(self: &Arc<Shared>, old: Option<Build>, attempt: &Arc<Attempt>) -> Result<bool, Error> {
        let (tx, rx) = mpsc::channel();
        let (shared, other) = (self.clone(), attempt.clone());
        // A second thread, because a pipe has no read timeout.
        thread::spawn(move || tx.send(shared.end(old.as_ref(), &other)));
        match rx.recv_timeout(END_TIMEOUT) {
            Ok(ended) => ended,
            Err(_) if attempt.decide(Step::CalledOff) => Err(client_error(
                "the running background program of TailSocks did not answer in time, so nothing was replaced",
            )),
            // It was told to end. As long as it has the lock of the data
            // folder, no new one can run next to it.
            Err(_) => Ok(true),
        }
    }

    /// Whether the layer has ended because it is being replaced. Then this
    /// waits until it no longer listens, but not forever.
    fn replacing(&self) -> bool {
        let Some(attempt) = self.attempt.lock().unwrap().clone() else { return false };
        if !matches!(attempt.step(), Step::Ending(_) | Step::Ended(_)) {
            return false;
        }
        self.set_link(Link::Connecting);
        let limit = Instant::now() + END_TIMEOUT;
        while matches!(attempt.step(), Step::Ending(_)) && Instant::now() < limit {
            thread::sleep(Duration::from_millis(20));
        }
        // The user may have turned TailSocks off in the meantime.
        self.is_current(&attempt)
    }

    fn is_current(&self, attempt: &Arc<Attempt>) -> bool {
        self.attempt.lock().unwrap().as_ref().is_some_and(|a| Arc::ptr_eq(a, attempt))
    }

    /// See [`Backend::replace`]. The thread that follows the layer starts the
    /// new one, as always, so there are never two of them.
    fn replace(self: &Arc<Shared>, old: Build) -> Result<(), Error> {
        let attempt = Arc::new(Attempt::default());
        {
            let mut current = self.attempt.lock().unwrap();
            if current.is_some() {
                return Err(client_error("the background program of TailSocks is already being replaced"));
            }
            *current = Some(attempt.clone());
        }
        let replaced = self.replace_with(old, &attempt);
        let mut current = self.attempt.lock().unwrap();
        if current.as_ref().is_some_and(|a| Arc::ptr_eq(a, &attempt)) {
            *current = None;
        }
        replaced
    }

    fn replace_with(self: &Arc<Shared>, old: Build, attempt: &Arc<Attempt>) -> Result<(), Error> {
        if !self.end_in_time(Some(old), attempt)? {
            return Ok(());
        }
        let limit = Instant::now() + REPLACE_TIMEOUT;
        loop {
            if !self.is_current(attempt) {
                return Err(client_error("TailSocks was turned off in the meantime"));
            }
            let link = self.view.lock().unwrap().link.clone();
            let last = self.last.lock().unwrap().clone();
            let before = match attempt.step() {
                Step::Ending(before) | Step::Ended(before) => before,
                Step::Looking | Step::CalledOff => return Err(client_error("nothing was replaced")),
            };
            if link == Link::Connected && last.connections > before {
                let found = last.layer.unwrap_or_default();
                return match found.age(&self.options.own) {
                    Age::Older => Err(client_error(format!(
                        "an old background program of TailSocks ({found}) was started again, \
                         perhaps by another TailSocks. Quit that one, then replace it again"
                    ))),
                    _ => Ok(()),
                };
            }
            if Instant::now() > limit {
                let why = match link {
                    Link::Failed(why) | Link::WrongVersion(why) => why,
                    _ => "it has not ended yet".into(),
                };
                return Err(client_error(format!(
                    "the old background program of TailSocks was told to end, but the new one does not run yet: {why}"
                )));
            }
            thread::sleep(Duration::from_millis(50));
        }
    }
}

/// Without events only a call follows, and it does not need the accounts. Only
/// with them the app can show the questions of agents: the layer then lets
/// agents ask as long as this connection is there.
fn hello_call(name: &str, events: bool) -> Call {
    Call::Hello { protocol: VERSION, client: name.to_owned(), events, brief: !events, questions: events }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn only_the_connection_with_events_shows_questions() {
        let params = |events| serde_json::to_value(hello_call("app", events)).unwrap()["params"].clone();
        assert_eq!(params(true)["questions"], true);
        assert_eq!((&params(false)["questions"], &params(false)["brief"]), (&Value::Null, &Value::Bool(true)));
    }

    /// Either the old layer is told to end, or the user reads that nothing
    /// was done, and never both.
    #[test]
    fn only_one_thread_decides() {
        let attempt = Attempt::default();
        assert!(attempt.decide(Step::CalledOff) && !attempt.decide(Step::Ending(1)));
        assert_eq!(attempt.step(), Step::CalledOff);
        let attempt = Attempt::default();
        assert!(attempt.decide(Step::Ending(1)) && !attempt.decide(Step::CalledOff));
        assert_eq!(attempt.step(), Step::Ending(1));
    }

    /// It runs in the folder of its program, so relative paths would lead to
    /// other places.
    #[test]
    fn the_layer_does_not_use_the_current_folder() {
        let options = Options {
            own: Build::default(),
            program: PathBuf::from("bin").join("tailsocksd"),
            root: Some("data".into()),
            tailscaled: Some("tailscaled".into()),
            name: "test".into(),
        };
        let here = std::env::current_dir().unwrap();
        let shared = Shared::new(options, || ());
        let command = shared.background();
        assert_eq!(PathBuf::from(command.get_program()), here.join("bin").join("tailsocksd"));
        assert_eq!(command.get_current_dir().map(PathBuf::from), Some(here.join("bin")));
        let args: Vec<PathBuf> = command.get_args().map(PathBuf::from).collect();
        let want = [
            PathBuf::from("--root"),
            here.join("data"),
            PathBuf::from("--tailscaled"),
            here.join("tailscaled"),
            PathBuf::from("--background"),
            PathBuf::from("--spawned"),
        ];
        let (fixed, value) = args.split_at(want.len());
        assert_eq!(fixed, want);
        assert_eq!(value.len(), 1);
        let nanos: u128 = value[0].to_str().unwrap().parse().expect("Unix nanoseconds");
        assert!(nanos > 1_000_000_000_000_000_000, "{nanos}");
    }

    /// Only a shutdown that belongs to a replacement starts a new layer.
    #[test]
    fn the_users_stop_is_final() {
        let options = Options {
            own: Build::default(),
            program: "/no/such/tailsocksd".into(),
            root: None,
            tailscaled: None,
            name: "test".into(),
        };
        let shared = Arc::new(Shared::new(options, || ()));
        assert!(!shared.replacing());
        let attempt = Arc::new(Attempt::default());
        *shared.attempt.lock().unwrap() = Some(attempt.clone());
        assert!(!shared.replacing(), "nobody has told it to end yet");
        attempt.set(Step::Ended(1));
        assert!(shared.replacing() && shared.is_current(&attempt));

        // What the tray sends while the old one ends.
        let client = Client { shared: shared.clone(), wake: mpsc::channel().0 };
        let (tx, rx) = mpsc::channel();
        client.call(Call::Shutdown { stop_accounts: true }, Box::new(move |answer| tx.send(answer).unwrap()));
        assert!(!shared.replacing() && !shared.is_current(&attempt));
        assert_eq!(rx.recv_timeout(Duration::from_secs(20)).unwrap().unwrap_err().code, "client");
    }
}
