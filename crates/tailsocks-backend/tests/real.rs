//! The client with the real tailsocksd and tailscaled. Nothing is logged in,
//! so no tailnet and no control server are needed. Run scripts/build-daemon.sh
//! first. TAILSOCKS_BIN is another folder with the two programs, for example
//! when this test runs on a computer without the repository.
#![cfg(unix)]

use std::fs;
use std::io::{BufRead, BufReader, Write};
use std::os::unix::net::{UnixListener, UnixStream};
use std::path::PathBuf;
use std::process::Command;
use std::sync::{Arc, Mutex, mpsc};
use std::time::{Duration, Instant};

use serde_json::{Value, json};
use tailsocks_backend::{Account, Backend, Build, Call, Client, Error, Link, Options, Process, View};

/// What build-layer.sh makes. It has no time outside of package.sh.
fn own() -> Build {
    Build { version: env!("CARGO_PKG_VERSION").into(), ..Build::default() }
}

fn bin(name: &str) -> PathBuf {
    let folder = std::env::var_os("TAILSOCKS_BIN").map_or_else(built, PathBuf::from);
    let path = folder.join(name);
    assert!(path.exists(), "{} is missing, run scripts/build-daemon.sh or set TAILSOCKS_BIN", path.display());
    path
}

/// Where the scripts put what they build.
fn built() -> PathBuf {
    let os = if cfg!(target_os = "macos") { "darwin" } else { "linux" };
    let arch = if cfg!(target_arch = "aarch64") { "arm64" } else { "amd64" };
    PathBuf::from(env!("CARGO_MANIFEST_DIR")).join(format!("../../build/bin/{os}-{arch}"))
}

/// A new data folder. At the end its layer and daemons are ended in any case.
struct Root(PathBuf);

impl Root {
    fn new(name: &str) -> Root {
        let path = std::env::temp_dir().join(format!("tsb-{}-{name}", std::process::id()));
        fs::create_dir(&path).unwrap();
        Root(path.canonicalize().unwrap())
    }

    fn client(&self) -> Client {
        self.client_of(own())
    }

    /// The client of an app of another build.
    fn client_of(&self, own: Build) -> Client {
        let options = Options {
            own,
            program: bin("tailsocksd"),
            root: Some(self.0.clone()),
            tailscaled: Some(bin("tailscaled")),
            name: "test".into(),
        };
        Client::start(options, || ())
    }

    fn socket(&self) -> PathBuf {
        let out = Command::new(bin("tailsocksd")).arg("--root").arg(&self.0).arg("--print-socket").output().unwrap();
        assert!(out.status.success());
        String::from_utf8(out.stdout).unwrap().trim().into()
    }

    fn kill_layer(&self) -> bool {
        let pattern = format!("tailsocksd --root {} ", self.0.display());
        Command::new("pkill").args(["-KILL", "-f", &pattern]).status().unwrap().success()
    }
}

impl Drop for Root {
    fn drop(&mut self) {
        self.kill_layer();
        let state = format!("--statedir={}/", self.0.display());
        let _ = Command::new("pkill").args(["-KILL", "-f", "--", &state]).status();
        std::thread::sleep(Duration::from_millis(200));
        if let Err(e) = fs::remove_dir_all(&self.0) {
            eprintln!("{} stays: {e}", self.0.display());
        }
    }
}

fn until(what: &str, client: &Client, ok: impl Fn(&View) -> bool) -> View {
    let limit = Instant::now() + Duration::from_secs(30);
    loop {
        let view = client.view();
        if ok(&view) {
            return view;
        }
        assert!(Instant::now() < limit, "{what}: never came: {view:?}");
        std::thread::sleep(Duration::from_millis(20));
    }
}

fn connected(v: &View) -> bool {
    v.link == Link::Connected
}

fn running(v: &View) -> bool {
    connected(v) && v.snapshot.accounts.first().is_some_and(|a| a.process == Process::Running)
}

fn ask(client: &Client, call: Call) -> Result<Value, Error> {
    let (tx, rx) = mpsc::channel();
    client.call(call, Box::new(move |r| tx.send(r).unwrap()));
    rx.recv_timeout(Duration::from_secs(70)).expect("no reply")
}

#[test]
fn layer_lifecycle() {
    let root = Root::new("life");
    let client = root.client();
    assert_eq!(client.layer(), None);
    until("the start of the layer", &client, connected);
    assert_eq!(client.layer(), Some(own()));

    let add = Call::Add { name: "Home".into(), control_url: "http://127.0.0.1:1".into(), way: None };
    let account: Account = serde_json::from_value(ask(&client, add).unwrap()).unwrap();
    let id = account.id;
    assert_eq!((account.name.as_str(), account.process), ("Home", Process::Stopped));
    let error = ask(&client, Call::Start { id: "none".into() }).unwrap_err();
    assert_eq!(error.code, "not_found");
    assert!(!error.message.is_empty());

    ask(&client, Call::Start { id: id.clone() }).unwrap();
    let pid = until("a running daemon", &client, running).snapshot.accounts[0].pid;
    assert_ne!(pid, 0);

    // A second client uses the same layer.
    let second = root.client();
    assert_eq!(until("the second client", &second, running).snapshot.accounts[0].pid, pid);

    // After a crash of the layer a new one finds the same daemon.
    assert!(root.kill_layer(), "no layer was found");
    until("the lost connection", &client, |v| !connected(v));
    for c in [&client, &second] {
        assert_eq!(until("the layer after its crash", c, running).snapshot.accounts[0].pid, pid);
    }

    // After an intended end nobody starts it again without being asked.
    ask(&client, Call::Shutdown { stop_accounts: true }).unwrap();
    for c in [&client, &second] {
        until("the intended end", c, |v| v.link == Link::Stopped);
    }
    std::thread::sleep(Duration::from_secs(2));
    for c in [&client, &second] {
        assert_eq!(c.view().link, Link::Stopped);
    }
    assert!(!root.kill_layer(), "a layer runs after the intended end");
    assert_eq!(ask(&client, Call::Start { id: id.clone() }).unwrap_err().code, "client");

    client.reconnect();
    let again = until("the start on request", &client, running).snapshot.accounts[0].clone();
    assert_ne!(again.pid, pid);
    assert_eq!((again.id, again.socks_addr), (id.clone(), account.socks_addr));
    ask(&client, Call::Stop { id: id.clone() }).unwrap();
    ask(&client, Call::Remove { id }).unwrap();
    until("the removal", &client, |v| v.snapshot.accounts.is_empty());
}

/// This computer can be managed with the layer as the user has it. It still
/// needs a connected account, and turning it off needs nothing.
#[test]
fn the_layer_can_be_managed() {
    let root = Root::new("managed");
    let client = root.client();
    until("the start of the layer", &client, connected);
    let add = Call::Add { name: "Home".into(), control_url: "http://127.0.0.1:1".into(), way: None };
    let account: Account = serde_json::from_value(ask(&client, add).unwrap()).unwrap();
    let (id, managed) = (account.id, account.managed.unwrap());
    assert_eq!((managed.on, managed.state.as_str()), (false, "off"));
    let error = ask(&client, Call::ManagedSet { id: id.clone(), on: true, rights: None }).unwrap_err();
    assert!(error.message.contains("tailscaled is stopped"), "{error:?}");
    assert!(!client.view().snapshot.accounts[0].managed.as_ref().unwrap().on);
    ask(&client, Call::ManagedSet { id: id.clone(), on: false, rights: None }).unwrap();
    ask(&client, Call::ManagedEnd {}).unwrap();
    let page = ask(&client, Call::ManagedPage { id: id.clone(), code: String::new() }).unwrap();
    assert!(page["rights"]["owner"].as_array().is_some_and(|all| !all.is_empty()), "{page}");
    ask(&client, Call::Remove { id }).unwrap();
    ask(&client, Call::Shutdown { stop_accounts: true }).unwrap();
}

#[test]
fn the_layer_says_why_it_cannot_run() {
    let root = Root::new("bad");
    fs::write(root.0.join("accounts.json"), "{").unwrap();
    let client = root.client();
    let reason = |v: &View| match &v.link {
        Link::Failed(why) => why.clone(),
        _ => String::new(),
    };
    until("the reason", &client, |v| reason(v).contains("accounts.json"));
    assert_eq!(fs::read_to_string(root.0.join("accounts.json")).unwrap(), "{");

    // It goes on trying, so a repair is enough.
    fs::remove_file(root.0.join("accounts.json")).unwrap();
    until("the start after the repair", &client, connected);

    let program = root.0.join("none");
    let nothing = Options { own: own(), program, root: None, tailscaled: None, name: "test".into() };
    let client = Client::start(nothing, || ());
    until("the missing program", &client, |v| reason(v).contains("none"));
}

/// A file manager or a link may open the app after the user has turned
/// everything off.
#[test]
fn attaching_starts_no_layer() {
    let root = Root::new("attach");
    let options = || Options {
        own: own(),
        program: bin("tailsocksd"),
        root: Some(root.0.clone()),
        tailscaled: Some(bin("tailscaled")),
        name: "test".into(),
    };
    let client = Client::attach(options(), || ());
    until("that nothing runs", &client, |v| v.link != Link::Connecting);
    assert_eq!(client.view().link, Link::Stopped);
    assert!(UnixStream::connect(root.socket()).is_err(), "a layer was started");
    client.reconnect();
    until("the layer after the click", &client, connected);

    // One that runs is used, and one that was lost is started again.
    let other = Client::attach(options(), || ());
    until("the layer that runs", &other, connected);
    drop(client);
    assert!(root.kill_layer());
    until("the loss", &other, |v| !connected(v));
    until("another layer", &other, connected);
    ask(&other, Call::Shutdown { stop_accounts: true }).unwrap();
    until("the stop", &other, |v| v.link == Link::Stopped);

    // A wish that comes before the answer counts too.
    let early = Client::attach(options(), || ());
    early.reconnect();
    until("the layer of the early wish", &early, connected);
}

#[test]
fn an_old_layer_is_replaced_only_on_request() {
    let root = Root::new("old");
    let socket = root.socket();
    let listener = UnixListener::bind(&socket).unwrap();
    let (tx, ended) = mpsc::channel();
    std::thread::spawn(move || {
        for stream in listener.incoming() {
            let mut stream = stream.unwrap();
            let mut line = String::new();
            BufReader::new(&stream).read_line(&mut line).unwrap();
            let request: Value = serde_json::from_str(&line).unwrap();
            let end = request["method"] == "shutdown";
            let answer = if end {
                json!({"id": request["id"], "result": {}})
            } else {
                json!({"id": request["id"], "error": {"code": "protocol_mismatch", "message": "restart TailSocks"}})
            };
            writeln!(stream, "{answer}").unwrap();
            if end {
                tx.send(request["params"].clone()).unwrap();
                drop(listener);
                fs::remove_file(&socket).unwrap();
                return;
            }
        }
    });

    let client = root.client();
    until("the wrong version", &client, |v| v.link == Link::WrongVersion("restart TailSocks".into()));
    std::thread::sleep(Duration::from_secs(1));
    assert!(ended.try_recv().is_err(), "the old layer was ended without being asked");
    client.reconnect();
    until("the new layer", &client, connected);
    assert_eq!(ended.try_recv().unwrap(), json!({"stop_accounts": false}));
}

/// A layer that speaks our protocol but has another version. It answers hello
/// and "shutdown", and then sends its last event, like the real one.
fn other_layer(socket: PathBuf, version: &'static str) -> mpsc::Receiver<Value> {
    fn serve(stream: UnixStream, version: &str, followers: &Mutex<Vec<UnixStream>>) -> Option<Value> {
        let mut out = stream.try_clone().unwrap();
        let mut lines = BufReader::new(stream).lines();
        while let Some(Ok(line)) = lines.next() {
            let request: Value = serde_json::from_str(&line).unwrap();
            let end = request["method"] == "shutdown";
            let snapshot = json!({"seq": 1, "accounts": []});
            let hello = json!({"protocol": 1, "version": version, "snapshot": snapshot});
            let result = if end { json!({}) } else { hello };
            writeln!(out, "{}", json!({"id": request["id"], "result": result})).unwrap();
            if end {
                return Some(request["params"].clone());
            }
            if request["params"]["events"] == true {
                followers.lock().unwrap().push(out.try_clone().unwrap());
            }
        }
        None
    }

    let listener = UnixListener::bind(&socket).unwrap();
    let (tx, ended) = mpsc::channel();
    std::thread::spawn(move || {
        let followers = Arc::new(Mutex::new(Vec::<UnixStream>::new()));
        let (stop, stopped) = mpsc::channel();
        listener.set_nonblocking(true).unwrap();
        loop {
            if let Ok(params) = stopped.try_recv() {
                drop(listener);
                fs::remove_file(&socket).unwrap();
                for mut follower in followers.lock().unwrap().drain(..) {
                    let _ = writeln!(follower, "{}", json!({"event": "shutdown"}));
                    let _ = follower.shutdown(std::net::Shutdown::Both);
                }
                tx.send(params).unwrap();
                return;
            }
            match listener.accept() {
                Ok((stream, _)) => {
                    stream.set_nonblocking(false).unwrap();
                    let (followers, stop) = (followers.clone(), stop.clone());
                    std::thread::spawn(move || {
                        if let Some(params) = serve(stream, version, &followers) {
                            stop.send(params).unwrap();
                        }
                    });
                }
                Err(_) => std::thread::sleep(Duration::from_millis(5)),
            }
        }
    });
    ended
}

fn replace(client: &Client, old: Build) -> Result<Value, Error> {
    let (tx, rx) = mpsc::channel();
    client.replace(old, Box::new(move |r| tx.send(r).unwrap()));
    rx.recv_timeout(Duration::from_secs(70)).expect("no reply")
}

#[test]
fn a_layer_with_the_same_protocol_is_replaced_only_on_request() {
    let root = Root::new("same");
    let ended = other_layer(root.socket(), "0.0.1");
    let old = Build { version: "0.0.1".into(), ..Build::default() };
    let client = root.client();
    until("the old layer", &client, connected);
    assert_eq!(client.layer(), Some(old.clone()));
    std::thread::sleep(Duration::from_secs(1));

    // Not another one than the user has seen, and not with a program that is
    // from another build than the app.
    let error = replace(&client, own()).unwrap_err();
    assert!(error.message.contains("another background program"), "{error}");
    let other = root.client_of(Build { version: "99.0.0".into(), ..Build::default() });
    until("the old layer in the other app", &other, connected);
    let error = replace(&other, old.clone()).unwrap_err();
    assert!(error.message.contains("nothing was replaced"), "{error}");
    assert!(ended.try_recv().is_err(), "the old layer was ended without being asked");
    assert!(connected(&client.view()) && connected(&other.view()));

    assert!(replace(&client, old).is_ok());
    assert_eq!(ended.try_recv().unwrap(), json!({"stop_accounts": false}));
    assert!(connected(&client.view()));
    assert_eq!(client.layer(), Some(own()));
    // The other app did not ask, so it starts nothing.
    until("the end in the other app", &other, |v| v.link == Link::Stopped);
    // Its user connects it to the new one, and does not start a second one.
    other.reconnect();
    until("the new layer in the other app", &other, connected);
    assert_eq!(other.layer(), Some(own()));
}

/// With equal versions the time would decide. This one has a higher version.
#[test]
fn a_newer_layer_is_never_replaced() {
    let root = Root::new("newer");
    let ended = other_layer(root.socket(), "99.0.0");
    let client = root.client();
    until("the newer layer", &client, connected);
    let newer = client.layer().unwrap();
    assert_eq!(newer.version, "99.0.0");
    let error = replace(&client, newer).unwrap_err();
    assert!(error.message.contains("is newer than this window"), "{error}");
    assert!(ended.try_recv().is_err() && connected(&client.view()));
}
