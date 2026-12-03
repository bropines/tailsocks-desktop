use std::sync::Mutex;

use tailsocks_backend::protocol::DriveProxy;

use super::*;

fn account(id: &str, state: &str, proxy: &str, addr: &str) -> Account {
    let proxy = DriveProxy { on: proxy != "off", state: proxy.into(), addr: addr.into(), ..DriveProxy::default() };
    Account { id: id.into(), state: state.into(), drive_proxy: Some(proxy), ..Account::default() }
}

#[test]
fn only_a_proxy_of_this_computer_is_one_of_ours() {
    for (text, port) in [
        ("http://127.0.0.1:20001/", Some(20001)),
        ("http://127.0.0.1:20001", Some(20001)),
        ("HTTP://tailsocks@127.0.0.1:20001/", Some(20001)),
        ("http://[::1]:5/", Some(5)),
        ("http://localhost:7/", Some(7)),
        ("http://192.168.1.5:20001/", None),
        ("http://127.0.0.1/", None),
        ("http://127.0.0.1:0/", None),
        ("http://127.0.0.1:20001/share", None),
        ("http://evil@example.com:80/", None),
        ("https://127.0.0.1:1/", None),
        ("smb://127.0.0.1:445/", None),
        ("127.0.0.1:20001", None),
    ] {
        assert_eq!(port_of_url(text, &["http"]), port, "{text}");
    }
}

#[test]
fn mounts_of_macos_are_read() {
    let disk = from_mount("webdav", "http://127.0.0.1:20001/", "/Volumes/127.0.0.1");
    assert_eq!(disk, Some(Mounted { port: 20001, path: "/Volumes/127.0.0.1".into() }));
    assert_eq!(from_mount("smbfs", "http://127.0.0.1:20001/", "/Volumes/x"), None);
    assert_eq!(from_mount("webdav", "http://nas.local:80/", "/Volumes/nas"), None);
}

#[test]
fn mounts_of_gvfs_are_read() {
    let out = "Drive(0): disk\n  Type: GProxyDrive\nMount(0): 127.0.0.1 -> dav://tailsocks@127.0.0.1:20001/\n\
               Mount(1): nas -> dav://nas.local:80/\nMount(2): x -> dav://127.0.0.1:20002/\n\
               Mount(3): y -> davs://127.0.0.1:20003/\nMount(4): z -> smb://127.0.0.1:20004/\n";
    assert_eq!(from_gio_list(out), [20001, 20002]);
    assert_eq!(gvfs_port("dav:host=127.0.0.1,port=20001,ssl=false,user=tailsocks"), Some(20001));
    assert_eq!(gvfs_port("dav:port=20001,host=127.0.0.1"), Some(20001));
    for other in ["dav:host=127.0.0.1,port=20001,ssl=true", "dav:host=nas,port=1", "smb-share:server=127.0.0.1,port=1"]
    {
        assert_eq!(gvfs_port(other), None, "{other}");
    }
}

/// Neither the user nor the password is ever an argument.
#[test]
fn the_password_is_only_input() {
    let addr: SocketAddr = "127.0.0.1:20001".parse().unwrap();
    assert_eq!(gio_location(addr), "dav://127.0.0.1:20001/");
    assert_eq!(gio_input(&Secret::new("p4ss".into())).expose(), "tailsocks\np4ss\n");
    let status = status_file(20001);
    assert!(status.ends_with("tailsocks-disk-20001.json") && status.is_absolute(), "{status:?}");
    assert_eq!(status, status_file(20001), "the same after a restart");
    let args = helper_args(addr, &status);
    let want = ["-url", "http://127.0.0.1:20001/", "-user", "tailsocks", "-status", &status.display().to_string()];
    assert_eq!(args, want);
    let request = Request { addr, password: Secret::new("p4ss".into()) };
    assert!(!format!("{request:?}").contains("p4ss"));
}

#[test]
fn the_helper_and_the_app_agree() {
    assert_eq!((label(20001), port_of_label("TailSocks-20001")), ("TailSocks-20001".into(), Some(20001)));
    assert_eq!(stop_event(20001), r"Local\TailSocks-Disk-20001");
    assert_eq!(force_event(20001), r"Local\TailSocks-Disk-20001-force");
    for other in ["", "TailSocks-", "TailSocks-x", "Data", "TailSocks-0"] {
        assert_eq!(port_of_label(other), None, "{other}");
    }
    assert_eq!(helper_answer("mounted T:\n"), Ok(PathBuf::from("T:\\")));
    assert_eq!(helper_answer("error: the proxy does not answer"), Err("the proxy does not answer".into()));
    assert!(helper_answer("").unwrap_err().contains("without an answer"));
    assert!(helper_answer("mounted ..\\x").unwrap_err().contains("tailsocks-mount"));
}

#[test]
fn says_what_is_missing() {
    assert_eq!(linux_missing(false, true), Some(Missing::Gio));
    assert_eq!(linux_missing(true, false), Some(Missing::GvfsDav));
    assert_eq!(linux_missing(true, true), None);
    assert_eq!(windows_missing(false, false), Some(Missing::WinFsp));
    assert_eq!(windows_missing(true, false), Some(Missing::Helper));
    assert_eq!(windows_missing(true, true), None);
    assert_eq!(Missing::WinFsp.page(), Some("https://winfsp.dev/rel/"));
    assert_eq!(Missing::Gio.page(), None);
}

#[test]
fn a_disk_is_disconnected_only_when_its_account_is_known_to_stop() {
    let open = |id| account(id, "Running", "open", "127.0.0.1:20001");
    let (watched, gone) = step(&HashMap::new(), &Link::Connected, &[open("a1")]);
    assert_eq!((watched.get("a1"), gone.len()), (Some(&20001), 0));

    for (now, stops) in [
        (vec![account("a1", "Stopped", "open", "127.0.0.1:20001")], true),
        (vec![account("a1", "NeedsLogin", "open", "127.0.0.1:20001")], true),
        (vec![account("a1", "Running", "off", "127.0.0.1:20001")], true),
        (vec![], true),
        (vec![account("a1", "Starting", "open", "127.0.0.1:20001")], false),
        (vec![account("a1", "Running", "starting", "127.0.0.1:20001")], false),
        (vec![account("a1", "Running", "failed", "127.0.0.1:20001")], false),
        (vec![account("a1", "", "something new", "127.0.0.1:20001")], false),
        (vec![open("a1")], false),
    ] {
        let about = format!("{now:?}");
        let (after, gone) = step(&watched, &Link::Connected, &now);
        assert_eq!(gone == [20001], stops, "{about}");
        assert_eq!(after.contains_key("a1"), !stops, "{about}");
    }
    // Without the layer nothing is known.
    let (after, gone) = step(&watched, &Link::Failed("gone".into()), &[]);
    assert!(gone.is_empty() && after == watched);
}

#[test]
fn only_known_proxies_are_disconnected_at_the_end() {
    let watched = HashMap::from([("a2".to_owned(), 20005)]);
    let accounts = [account("a1", "Stopped", "off", "127.0.0.1:20001"), account("a3", "Running", "open", "10.0.0.1:1")];
    assert_eq!(known_ports(&watched, &accounts), HashSet::from([20001, 20005]));
}

/// A pretended system, which says what it was asked.
#[derive(Default)]
struct Fake {
    mounted: Mutex<Vec<Mounted>>,
    asked: Mutex<Vec<String>>,
    fails: Mutex<Option<String>>,
    report: Mutex<Option<String>>,
    forces: bool,
}

impl Sys for Fake {
    fn missing(&self) -> Option<Missing> {
        None
    }

    fn mounted(&self) -> Result<Vec<Mounted>, String> {
        Ok(self.mounted.lock().unwrap().clone())
    }

    fn connect(&self, request: &Request) -> Result<Mounted, String> {
        self.asked.lock().unwrap().push(format!("connect {}", request.addr));
        let disk = Mounted { port: request.addr.port(), path: "/Volumes/x".into() };
        self.mounted.lock().unwrap().push(disk.clone());
        Ok(disk)
    }

    fn disconnect(&self, disk: &Mounted) -> Result<(), String> {
        self.asked.lock().unwrap().push(format!("disconnect {}", disk.port));
        if let Some(why) = self.fails.lock().unwrap().clone() {
            return Err(why);
        }
        self.mounted.lock().unwrap().retain(|d| d != disk);
        Ok(())
    }

    fn forces(&self) -> bool {
        self.forces
    }

    fn force(&self, disk: &Mounted) -> Result<(), String> {
        self.asked.lock().unwrap().push(format!("force {}", disk.port));
        self.mounted.lock().unwrap().retain(|d| d != disk);
        Ok(())
    }

    fn report(&self, _port: u16) -> Option<String> {
        self.report.lock().unwrap().clone()
    }
}

fn view(accounts: Vec<Account>) -> View {
    let snapshot = tailsocks_backend::Snapshot { accounts, ..Default::default() };
    View { link: Link::Connected, snapshot: Arc::new(snapshot) }
}

fn wait_for(fake: &Fake, count: usize) -> Vec<String> {
    let limit = Instant::now() + Duration::from_secs(5);
    while fake.asked.lock().unwrap().len() < count && Instant::now() < limit {
        std::thread::sleep(Duration::from_millis(10));
    }
    std::thread::sleep(Duration::from_millis(50));
    std::mem::take(&mut fake.asked.lock().unwrap())
}

#[test]
fn a_stopped_account_takes_its_disk_with_it_if_that_is_wanted() {
    let fake = Arc::new(Fake::default());
    let disks = Arc::new(Disks::with(fake.clone(), None));
    let mounted = |port| Mounted { port, path: format!("/Volumes/{port}").into() };
    *fake.mounted.lock().unwrap() = vec![mounted(20001), mounted(20002), mounted(30000)];
    let running =
        vec![account("a1", "Running", "open", "127.0.0.1:20001"), account("a2", "Running", "open", "127.0.0.1:20002")];
    disks.watch(&view(running.clone()));
    assert!(wait_for(&fake, 0).is_empty(), "nothing has stopped");
    disks.watch(&view(vec![account("a1", "Stopped", "open", "127.0.0.1:20001"), running[1].clone()]));
    assert_eq!(wait_for(&fake, 1), ["disconnect 20001"]);

    disks.set_disconnects(false);
    disks.watch(&view(vec![]));
    assert!(wait_for(&fake, 0).is_empty(), "the user keeps them");

    disks.set_disconnects(true);
    *fake.fails.lock().unwrap() = Some("a program still uses it".into());
    disks.watch(&view(running.clone()));
    disks.watch(&view(vec![running[0].clone(), account("a2", "Stopped", "open", "127.0.0.1:20002")]));
    assert_eq!(wait_for(&fake, 1), ["disconnect 20002"]);
    assert_eq!(disks.problem(20002).as_deref(), Some("a program still uses it"), "the reason is kept");

    // At the end, only the disks of known proxies, never another one.
    *fake.fails.lock().unwrap() = None;
    disks.quit(&view(running), Duration::from_secs(5));
    assert_eq!(wait_for(&fake, 1), ["disconnect 20002"]);
    assert_eq!(*fake.mounted.lock().unwrap(), [mounted(30000)]);
}

#[test]
fn quitting_keeps_the_disks_if_the_user_wants() {
    let fake = Arc::new(Fake::default());
    let disks = Arc::new(Disks::with(fake.clone(), None));
    *fake.mounted.lock().unwrap() = vec![Mounted { port: 20001, path: "/Volumes/x".into() }];
    disks.set_disconnects(false);
    disks.quit(&view(vec![account("a1", "Running", "open", "127.0.0.1:20001")]), Duration::from_secs(5));
    assert!(wait_for(&fake, 0).is_empty());
}

/// It only reads the list of the system.
#[cfg(target_os = "macos")]
#[test]
fn the_list_of_macos_is_read() {
    let all = system().mounted().unwrap();
    assert!(all.iter().all(|disk| disk.port != 0));
}

#[test]
fn the_helper_says_what_failed_and_why_it_stays() {
    let text = r#"{"failed":"write: PUT /tn/d/s/a.txt: 403 Forbidden","failed_at":5,"refused":"1 file(s) are still open: \\a","refused_at":7}"#;
    let status = helper_status(text);
    assert_eq!(status.failed, "write: PUT /tn/d/s/a.txt: 403 Forbidden");
    assert_eq!((status.failed_at, status.refused_at), (5, 7));
    assert_eq!(status.refused, r"1 file(s) are still open: \a");
    assert_eq!(helper_status(""), HelperStatus::default(), "missing says nothing");
    assert_eq!(helper_status("{broken"), HelperStatus::default());
    assert_eq!(helper_status(r#"{"new_field":1}"#), HelperStatus::default(), "new fields are allowed");

    // The drive went: done. A refusal since the request: its reason. An older one: not yet.
    assert_eq!(disconnect_result(false, &status, 7), Some(Ok(())));
    assert_eq!(disconnect_result(true, &status, 6), Some(Err(status.refused.clone())));
    assert_eq!(disconnect_result(true, &status, 7), None);
    assert_eq!(disconnect_result(true, &HelperStatus::default(), 0), None);
}

#[test]
fn a_refused_disconnect_can_be_forced_and_reports_are_shown() {
    let fake = Arc::new(Fake { forces: true, ..Fake::default() });
    let disks = Arc::new(Disks::with(fake.clone(), None));
    let disk = Mounted { port: 20001, path: "T:\\".into() };
    *fake.mounted.lock().unwrap() = vec![disk.clone()];
    *fake.report.lock().unwrap() = Some("write: PUT /a.txt: 507 Insufficient Storage".into());
    let ctx = egui::Context::default();
    let limit = Instant::now() + Duration::from_secs(5);
    while disks.report(20001).is_none() && Instant::now() < limit {
        disks.list(&ctx);
        std::thread::sleep(Duration::from_millis(10));
    }
    assert_eq!(disks.report(20001).as_deref(), Some("write: PUT /a.txt: 507 Insufficient Storage"));
    assert_eq!(disks.report(20002), None, "only of a disk that is listed");
    assert!(disks.forces());

    *fake.fails.lock().unwrap() = Some("1 file(s) are still open: \\a.txt".into());
    let task = disks.disconnect(&ctx, disk.clone(), false);
    let answer = loop {
        if let Some(answer) = task.take() {
            break answer;
        }
        std::thread::sleep(Duration::from_millis(10));
    };
    assert_eq!(answer, Err("1 file(s) are still open: \\a.txt".into()));
    let task = disks.disconnect(&ctx, disk, true);
    while task.take().is_none() {
        std::thread::sleep(Duration::from_millis(10));
    }
    assert_eq!(wait_for(&fake, 2), ["disconnect 20001", "force 20001"]);
    assert!(fake.mounted.lock().unwrap().is_empty());
}
