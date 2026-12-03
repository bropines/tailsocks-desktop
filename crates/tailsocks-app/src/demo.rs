//! Made-up accounts for design work and screenshots: no layer, no network.

use std::sync::{Arc, LazyLock, Mutex};
use std::time::{Instant, SystemTime, UNIX_EPOCH};

use serde_json::{Value, json};
use tailsocks_backend::diagnostics::Health;
use tailsocks_backend::protocol::{DownloadState, Drive, DriveDownload, DriveProxy};
use tailsocks_backend::protocol::{IncomingFile, KillSwitch, Options, Prefs, ReceivedFile, Send, SendState, Taildrop};
use tailsocks_backend::protocol::{Managed, ManagedChange, Sharing, Tailcat, TailcatForward, TailcatTunnel};
use tailsocks_backend::{Account, Backend, Call, Error, Fake, Link, Node, Process, Snapshot, View};

fn node(id: &str, name: &str, os: &str, n: u8, online: bool, exit: bool) -> Node {
    let ips = vec![format!("100.64.0.{n}"), format!("fd7a:115c:a1e0::{n}")];
    let name = format!("{name}.example.ts.net");
    let taildrop = if online { "available" } else { "offline" }.into();
    Node { id: id.into(), name, os: os.into(), ips, online, exit_node_option: exit, taildrop, ..details(id) }
}

/// More devices in the first account, for looking at a large tailnet: the
/// number of devices is in `TAILSOCKS_DEMO_PEERS`. A third of them are offline,
/// a few are used (see [`answer`]), and no traffic has gone to the others.
fn extra_peers() -> Vec<Node> {
    let count: u8 = std::env::var("TAILSOCKS_DEMO_PEERS").ok().and_then(|n| n.parse().ok()).unwrap_or(0);
    let names = ["nas", "pi", "tv", "ipad", "server", "build", "ci", "printer", "camera", "kitchen", "router"];
    (6..count.saturating_add(2).max(6))
        .map(|n| {
            let name = format!("{}-{n}", names[n as usize % names.len()]);
            let os =
                ["linux", "iOS", "windows", "android", "freebsd", "tvOS", "openbsd", "js", "illumos"][n as usize % 9];
            node(&format!("x{n}"), &name, os, n, n % 3 != 0, n % 11 == 0)
        })
        .collect()
}

/// `empty` is a new installation. `TAILSOCKS_DEMO_ACCOUNTS` keeps only so
/// many of the accounts, for looking at a page with one or a few.
pub fn backend(empty: bool) -> Arc<dyn Backend> {
    let account = |n: u32, name: &str, process| Account {
        id: format!("{n:012x}"),
        name: name.into(),
        socks_addr: format!("127.0.0.1:{}", 1053 + 2 * n),
        http_addr: format!("127.0.0.1:{}", 1054 + 2 * n),
        process,
        ..Account::default()
    };
    let accounts = vec![
        Account {
            pid: 4242,
            state: "Running".into(),
            user: "alice@example.com".into(),
            node: Some(node("nSelf", "laptop", "macOS", 1, true, false)),
            exit_node: "nExit1".into(),
            peers: vec![
                node("nExit1", "amsterdam", "linux", 2, true, true),
                node("nExit2", "a-router-with-quite-a-long-name-at-home", "linux", 3, false, true),
                node("nPhone", "phone", "android", 4, true, false),
                node("nPc", "desktop", "windows", 5, false, false),
            ],
            prefs: Some(Prefs { hostname: "laptop".into(), accept_routes: true, ..Prefs::default() }),
            taildrop: Some(taildrop()),
            health: health(),
            ..account(1, "Personal", Process::Running)
        },
        Account {
            control_url: "http://headscale.lan:8080".into(),
            pid: 4243,
            state: "NeedsLogin".into(),
            login_url: "http://headscale.lan:8080/register/example".into(),
            prefs: Some(Prefs::default()),
            ..account(2, "Home lab", Process::Running)
        },
        Account {
            problem: "the proxy port 1059 is in use or not allowed: address already in use".into(),
            ..account(3, "Work", Process::Waiting)
        },
        account(4, "Old", Process::Stopped),
    ];
    let mut accounts = accounts;
    accounts[0].peers.extend(extra_peers());
    accounts[0].options = Options { kill_switch: true, proxy_auth: true, ..Options::default() };
    accounts[0].kill_switch = Some(KillSwitch::default());
    control(&mut accounts[0]);
    accounts[0].drive = Some(downloads());
    accounts[0].drive_proxy = Some(drive_proxy());
    accounts[0].sharing = Some(Sharing { on: true, served: 2, ..Sharing::default() });
    accounts[0].remote_paired = 2;
    let managed = |on, state: &str, paired| Some(Managed { on, state: state.into(), paired, ..Managed::default() });
    accounts.iter_mut().for_each(|account| account.managed = managed(false, "off", 0));
    accounts[0].managed = managed(true, "open", 2).map(|m| Managed { change: Some(managed_change()), ..m });
    for a in &mut accounts {
        a.lan_known = true;
        let settings = tailsocks_backend::protocol::Settings::default();
        a.settings = Some(tailsocks_backend::protocol::Settings {
            restart_limit: 5,
            open_udp: Some(false),
            stop_if_open: Some(false),
            managed_port_open: Some(false),
            ..settings
        });
        let byedpi = tailsocks_backend::protocol::ByeDpi::default();
        a.byedpi = Some(tailsocks_backend::protocol::ByeDpi { state: "stopped".into(), ..byedpi });
    }
    let kept: usize = std::env::var("TAILSOCKS_DEMO_ACCOUNTS").ok().and_then(|n| n.parse().ok()).unwrap_or(usize::MAX);
    accounts.truncate(kept);
    let accounts = if empty { vec![] } else { accounts };
    let agents = if empty { Default::default() } else { agents_now() };
    let agents = Some(agents);
    let tailcat = Some(tailcat(empty));
    let snapshot = Arc::new(Snapshot { seq: 1, accounts, tailcat, agents, ..Snapshot::default() });
    let view = Mutex::new(View { link: Link::Connected, snapshot });
    // Here the demo is the layer, so it has the same gate.
    let tun = std::env::var("TAILSOCKS_TUN_PREVIEW").is_ok_and(|value| value == "1");
    let capabilities = Mutex::new(if tun { vec![tailsocks_backend::protocol::TUN_PREVIEW.into()] } else { vec![] });
    Arc::new(Fake { view, answer: Some(Box::new(answer)), capabilities, ..Fake::default() })
}

/// What only some of the devices have.
fn details(id: &str) -> Node {
    let now = crate::screens::device::now();
    match id {
        "nExit2" => Node { last_seen: now - 3 * 3600, tags: vec!["tag:router".into()], ..Node::default() },
        "nPhone" => Node { app: "tailsocks".into(), key_expiry: now + 40 * 86400, ..Node::default() },
        "nPc" => Node {
            last_seen: now - 12 * 86400,
            expired: true,
            owner: "bob@example.com".into(),
            shared: "in".into(),
            ..Node::default()
        },
        _ => Node::default(),
    }
}

fn answer(call: &Call) -> Option<Result<Value, Error>> {
    Some(Ok(match call {
        Call::Traffic { .. } => json!({ "devices": [
            { "id": "nExit1", "path": "direct", "addr": "192.0.2.7:41641", "rx": 1_234_567_890, "tx": 45_600_000 },
            { "id": "nPhone", "path": "relay", "addr": "fra", "rx": 5_400, "tx": 1_200 },
            { "id": "x7", "path": "direct", "addr": "192.0.2.8:41641", "rx": 20_000, "tx": 9_000 },
            { "id": "x8", "path": "relay", "addr": "ams", "rx": 2_000, "tx": 900 },
            { "id": "x10", "path": "relay", "addr": "fra", "rx": 3_000, "tx": 700 },
        ] }),
        Call::Places { .. } => places(),
        Call::Device { .. } => json!({ "os_version": "15", "model": "Example 1", "version": "1.104.5" }),
        Call::Suggest { .. } => json!({
            "status": "found", "id": "nExit1", "name": "amsterdam.example.ts.net",
            "country": "Netherlands", "city": "Amsterdam", "rule": "nearest",
        }),
        _ => return diagnostics(call),
    }))
}

fn taildrop() -> Taildrop {
    let now = SystemTime::now().duration_since(UNIX_EPOCH).map_or(0, |d| d.as_secs() as i64);
    let send = |n: i64, name: &str, state| Send {
        id: format!("S{n}"),
        node: "nPhone".into(),
        node_name: "phone.example.ts.net".into(),
        name: name.into(),
        size: 700_000_000,
        sent: 240_000_000,
        state,
        ..Send::default()
    };
    let received = |n: i64, name: &str, saved: &str| ReceivedFile {
        id: format!("R{n}"),
        name: name.into(),
        path: if saved.is_empty() { String::new() } else { format!("/home/alice/Downloads/{saved}") },
        from: "phone.example.ts.net".into(),
        size: 4_200_000,
        at: now - n * 5000,
        ..ReceivedFile::default()
    };
    Taildrop {
        problem_code: String::new(),
        folder: "/home/alice/Downloads/TailSocks/Personal-000000".into(),
        own_folder: true,
        problem: "there is no space left on the disk".into(),
        waiting: 2,
        incoming: vec![IncomingFile {
            name: "holiday.mp4".into(),
            from: "phone.example.ts.net".into(),
            size: 90_000_000,
            received: 30_000_000,
            speed: 5_000_000,
            ..IncomingFile::default()
        }],
        received: vec![
            received(0, "photo.jpg", "photo (1).jpg"),
            received(1, "setup.exe", "setup.exe"),
            ReceivedFile {
                error: "the transfer stopped after 1200000 bytes".into(),
                ..received(20, "a-file-with-quite-a-long-name-that-does-not-fit-into-a-small-window.pdf", "")
            },
        ],
        sends: vec![
            Send { error: "the device does not answer any more".into(), ..send(1, "notes.txt", SendState::Failed) },
            Send { speed: 12_000_000, ..send(2, "backup.tar.gz", SendState::Sending) },
            send(3, "next.iso", SendState::Queued),
            Send { error: "-".into(), reason: "busy".into(), ..send(4, "report.pdf", SendState::Failed) },
        ],
    }
}

fn control(a: &mut Account) {
    let now = std::time::SystemTime::now().duration_since(std::time::UNIX_EPOCH).map_or(0, |d| d.as_secs());
    a.options.control_proxy = "socks5://alice@proxy.example:1080".into();
    a.options.control_proxy_password = true;
    a.options.dns_servers = "192.168.1.1,9.9.9.9".into();
    a.control_proxy_in_use = Some("socks5://proxy.example:1080".into());
    a.control_problem = Some(tailsocks_backend::protocol::ControlProblem {
        reason: "PollNetMap: dial tcp 192.0.2.1:1080: connect: connection refused".into(),
        since: now as i64 - 600,
        network_works: true,
    });
}

fn health() -> Vec<Health> {
    let warning = |code: &str, severity: &str, title: &str, text: &str| Health {
        code: code.into(),
        severity: severity.into(),
        title: title.into(),
        text: text.into(),
        since: 1_790_000_000,
        connectivity: false,
    };
    let derp = "Tailscale could not connect to the 'Amsterdam' relay server. Your Internet connection might be down, or the server might be temporarily unavailable.";
    vec![
        warning("tailsocks-exit-guard", "high", "", ""),
        warning("no-derp-connection", "medium", "Relay server unavailable", derp),
        warning("control-health.example", "low", "A message from the control server", "It has no translation."),
    ]
}

/// The answers for the diagnostics page.
fn diagnostics(call: &Call) -> Option<Result<Value, Error>> {
    let check = |name: &str, state: &str, code: &str, args: Value| json!({"name": name, "state": state, "code": code, "args": args, "text": code});
    Some(Ok(match call {
        Call::Logs { after: None, before: None, .. } => {
            let mut lines: Vec<_> = (0..200)
                .map(|n| json!({"text": format!("2026/11/30 21:53:{:02} magicsock: home is now derp-{n}", n % 60)}))
                .collect();
            lines.push(json!({"text": "2026/11/30 21:54:00 active login: alice@example.com", "hidden": "2026/11/30 21:54:00 active login: [email]"}));
            lines.push(
                json!({"text": "2026/11/30 21:54:01 health(warnable=no-derp-connection): error: the relay is down"}),
            );
            lines.push(json!({"text": "2026/11/30 21:54:02 netcheck: timeout \\x1b[31m"}));
            json!({"lines": lines, "start": {"file": "demo", "offset": 1}, "end": {"file": "demo", "offset": 2}, "more": true})
        }
        Call::Logs { before: Some(at), .. } | Call::Logs { after: Some(at), .. } => {
            json!({"lines": [], "start": at, "end": at})
        }
        Call::Check { .. } => json!({"checks": [
            check("layer", "ok", "layer-ok", json!({"version": "0.1.0"})),
            check("rights", "ok", "rights-ok", json!({})),
            check("ports", "problem", "port-busy", json!({"port": "1059", "process": "python3 (PID 321)"})),
            check("ports", "unknown", "port-others-unknown", json!({"port": "1061"})),
            check("tailscale", "ok", "tailscale-running", json!({"what": "Tailscale (PID 852)"})),
        ]}),
        Call::Report { .. } => json!({"text": "TailSocks report.\n\n== account 1\nProcess: running\n"}),
        Call::WebCheck { .. } => {
            json!({"url": "http://amsterdam.example.ts.net/", "result": "answered", "status": 302, "redirect": "https://amsterdam.example.ts.net/login"})
        }
        Call::Networks { .. } => json!({"found": [
            {"network": "100.90.0.0/16", "interface": "wt0", "program": "NetBird", "tailnet": ["nas.example.ts.net"]},
            {"network": "10.8.0.0/24", "interface": "wg0"},
        ], "allowed": []}),
        _ => return updates(call),
    }))
}

fn updates(call: &Call) -> Option<Result<Value, Error>> {
    Some(Ok(match call {
        Call::UpdateProxy { .. } => json!({"proxy": "socks5h://proxy.example:1080"}),
        Call::UpdateCheck { betas: true, .. } => json!({"result": "available", "release": {
            "tag": "v0.2.0-beta.1", "beta": true, "title": "TailSocks v0.2.0-beta.1 (beta)",
            "notes": "## Added\n\n- The first thing.\n- The second thing.",
            "page": "https://github.com/bropines/tailsocks-desktop/releases/tag/v0.2.0-beta.1",
        }}),
        Call::UpdateCheck { .. } => json!({"result": "none"}),
        _ => return presets(call),
    }))
}

fn presets(call: &Call) -> Option<Result<Value, Error>> {
    Some(Ok(match call {
        Call::ProxyPresets {} | Call::SaveProxyPreset { .. } | Call::RemoveProxyPreset { .. } => json!({"presets": [
            {"id": "p1", "name": "Office", "proxy": "http://alice@proxy.example:3128", "password": true},
            {"id": "p2", "name": "127.0.0.1:1080", "proxy": "socks5://127.0.0.1:1080"},
        ]}),
        _ => return ports(call),
    }))
}

/// The made-up accounts stay the same, so a success would look wrong.
fn ports(call: &Call) -> Option<Result<Value, Error>> {
    let Call::Ports { socks, http, .. } = call else { return tun(call) };
    let port = socks.or(*http).filter(|port| *port != 0).unwrap_or(1080);
    let message = format!("port {port} is in use by python3 (PID 321)");
    Some(Err(Error { reason_code: String::new(), code: "bad_request".into(), message }))
}

/// `TAILSOCKS_TUN_DEMO` chooses the state: absent, unknown, other, none, off,
/// on (connected with an exit node), login, link, lost, unsure, ended (the
/// block, by another program), or else the one that blocks.
fn tun(call: &Call) -> Option<Result<Value, Error>> {
    let wanted = std::env::var("TAILSOCKS_TUN_DEMO").unwrap_or_default();
    match call {
        Call::TunStatus {} => Some(Ok(tun_state(&wanted))),
        Call::TunNode {} => Some(Ok(tun_node(&wanted))),
        Call::TunOn {}
        | Call::TunOff {}
        | Call::TunSettings { .. }
        | Call::TunHevOn { .. }
        | Call::TunHevOff {}
        | Call::TunLogin { .. }
        | Call::TunConnect { .. }
        | Call::TunExitNode { .. }
        | Call::TunLogout {} => Some(Err(Error {
            reason_code: String::new(),
            code: "tun_unclear".into(),
            message: "the demo has no TUN service".into(),
        })),
        _ => lock(call),
    }
}

/// The made-up accounts stay the same here too.
fn byedpi(call: &Call) -> Option<Result<Value, Error>> {
    let Call::ByeDpi { .. } = call else { return serve(call) };
    Some(Err(Error { reason_code: String::new(), code: "failed".into(), message: "the demo has no ByeDPI".into() }))
}

fn tun_state(wanted: &str) -> Value {
    let command = |name: &str, lines: &[&str]| json!({"name": name, "lines": lines});
    let commands = [
        command("take", &["sudo /example/tailsocks-service take 1000"]),
        command("reset", &["sudo example-stop tailsocks-tun", "sudo /example/tailsocks-service reset"]),
    ];
    let (owner, state, block) = match wanted {
        "absent" | "unknown" => {
            return json!({"service": wanted, "problem": "the reason", "you": "1000", "commands": commands});
        }
        "other" => ("other", "running", "off"),
        "none" => ("none", "stopped", "off"),
        "off" => ("you", "stopped", "off"),
        "on" | "lost" => ("you", "running", "on"),
        "login" | "link" => ("you", "running", "off"),
        "unsure" | "ended" => ("you", "running", "unknown"),
        _ => ("you", "failed", "on"),
    };
    let id = match owner {
        "you" => "1000",
        "other" => "1001",
        _ => "",
    };
    json!({"service": "answers", "you": "1000", "owner": owner, "commands": commands, "status": {
        "state": state, "enabled": state != "stopped", "owner": id, "kill_switch": block != "off",
        "on_failure": "block", "block": block,
        "problem": if state == "failed" { "gave up after 6 attempts: tailscaled ended" } else { "" },
        "block_note": if block == "unknown" { "the block could not be checked" } else { "" },
        "block_code": if wanted == "ended" { "other_program" } else { "" },
        "warning": if wanted == "lost" { "tailscaled does not know the selected exit node any more" } else { "" },
        "warning_code": if wanted == "lost" { "exit_node_lost" } else { "" },
        "limits": ["other_programs_can_end_it", "noticed_late", "dns_ports_closed", "a_new_limit"],
    }})
}

fn tun_node(wanted: &str) -> Value {
    if matches!(wanted, "login" | "link") {
        let mut node = json!({
            "state": "NeedsLogin", "profile": "none", "health": [],
            "exit": {"status": "none", "allow_lan": false},
        });
        if wanted == "link" {
            node["login_url"] = json!("http://headscale.lan:8080/register/example");
            node["control_url"] = json!("http://headscale.lan:8080");
        }
        return node;
    }
    let exit = match wanted {
        "lost" => json!({"status": "none", "allow_lan": false}),
        _ => json!({
            "status": "selected", "id": "nExit1", "name": "amsterdam.example.ts.net", "peer": "online", "allow_lan": false,
        }),
    };
    json!({
        "state": "Running", "profile": "saved", "control_url": "", "user": "alice@example.com", "tailnet": "example.com",
        "self": {
            "id": "nTun", "name": "laptop-tun.example.ts.net", "ips": ["100.64.0.9"], "online": true,
            "key_expiry": crate::screens::device::now() + 40 * 86400,
        },
        "exit": exit, "health": [],
        "exit_nodes": [
            {"id": "nExit1", "name": "amsterdam.example.ts.net", "online": true, "suggested": true},
            {"id": "nExit2", "name": "a-router-with-quite-a-long-name-at-home.example.ts.net", "online": false},
        ],
    })
}

/// The phone is paired. That never changes, so ending it would look wrong.
fn remote(call: &Call) -> Option<Result<Value, Error>> {
    Some(Ok(match call {
        Call::RemoteList { .. } => json!({"devices": [
            {"node": "nPhone", "name": "phone", "class": "owner", "kind": "phone"},
            {"node": "nOldTv", "name": "living-room-tv", "class": "guest", "kind": "tv", "until": 1},
        ]}),
        Call::RemoteProbe { .. } => json!({"name": "phone", "kind": "phone", "pairing": true}),
        Call::RemotePair { .. } => json!({"refused": {"code": "wrong"}, "attempts_left": 4}),
        Call::RemoteStatus { .. } => json!({"status": {
            "state": "Running", "version": "1.104.5", "app_version": "6.6.4", "class": "owner", "left": -1,
            "level": "basic", "files": "open", "model": "Example 1", "android": "15", "mode": "proxy",
            "exit_node": {"id": "nExit1", "name": "amsterdam", "place": "Amsterdam, Netherlands", "online": true},
            "health": ["no UDP, falling back to relays"],
            "advertise": {"routes": [{"network": "192.168.5.0/24", "approved": true}]},
            "ops": [
                {"op": "exit_node.set"}, {"op": "settings.set"}, {"op": "action"}, {"op": "identify"},
                {"op": "permission.request"}, {"op": "files"}, {"op": "files.delete"}, {"op": "folders"},
                {"op": "shares.remove"},
                {"op": "shares.add", "denied": "needs_full"},
                {"op": "storage.list", "denied": "needs_full"},
                {"op": "storage.send", "denied": "needs_full"},
                {"op": "diag.report", "denied": "needs_full"}, {"op": "diag.log", "denied": "needs_full"},
            ],
            "caps": ["report", "permissions", "relays", "save", "storage", "shares", "identify", "diag"],
            "permissions": [
                {"id": "storage", "state": "missing", "ask": true},
                {"id": "notifications", "state": "granted"},
                {"id": "vpn", "state": "missing"},
            ],
            "receive": {"state": "ready", "folder": "Download/Taildrop", "free": 1000000000, "waiting": 1},
            "saved": [{"name": "photo.jpg", "size": 2400000, "time": 1790000000, "folder": "Download/Taildrop"}],
            "folders": [{"name": "media", "path": "/storage/emulated/0/Movies"}],
            "folder_count": 1,
        }}),
        Call::RemoteFiles { .. } => json!({"files": [{"name": "note.txt", "size": 512, "mod_time": 1790000100}]}),
        Call::RemoteStorage { path, .. } if path.is_empty() => json!({
            "roots": [{"kind": "primary", "name": "Internal storage", "path": "/storage/emulated/0", "free": 1_000_000_000i64, "total": 64_000_000_000i64}],
        }),
        Call::RemoteStorage { path, .. } => json!({
            "path": path, "parent": "",
            "entries": [{"name": "Download", "dir": true, "size": 0}, {"name": "clip.mp4", "size": 12000000}],
        }),
        Call::RemoteChoices { .. } => json!({
            "current": {"id": "nExit1", "name": "amsterdam", "place": "Amsterdam, Netherlands", "online": true},
            "guarded": true,
            "exit_nodes": [
                {"id": "nExit1", "name": "amsterdam", "place": "Amsterdam, Netherlands", "online": true},
                {"id": "nExit2", "name": "a-router-with-quite-a-long-name-at-home"},
                {"id": "nExit3", "name": "berlin", "online": true, "suggested": true},
            ],
            "settings": [
                {"key": "accept_dns", "kind": "bool", "value": "true", "guarded": true},
                {"key": "exit_node_lan_access", "kind": "bool", "value": "false", "guarded": true},
                {"key": "tun_mode", "kind": "bool", "lock": "unknown"},
                {"key": "auto_start", "kind": "bool", "value": "true", "lock": "off_at_device"},
                {"key": "advertise_exit_node", "kind": "bool", "value": "false", "lock": "needs_full"},
                {"key": "advertise_routes", "kind": "cidrs", "value": "192.168.5.0/24", "clear_only": true, "one_way": true},
            ],
        }),
        Call::RemoteChange { what, .. } if what == "identify" => json!({"shown": "notified"}),
        Call::RemoteChange { guarded: true, .. } => {
            json!({"guard": {"id": "g1", "key": "exit_node", "left": 60, "after": 5}})
        }
        Call::RemoteChange { .. } => json!({"refused": {"code": "unreachable", "unknown": true}}),
        Call::RemoteConfirm { .. } => json!({"refused": {"code": "unreachable", "message": "no answer in time"}}),
        Call::RemoteForget { .. } => {
            return Some(Err(Error {
                reason_code: String::new(),
                code: "failed".into(),
                message: "the demo has no devices".into(),
            }));
        }
        _ => return admin(call),
    }))
}

fn lock(call: &Call) -> Option<Result<Value, Error>> {
    let key = |kind: &str, part: &str| format!("{kind}:{}", part.repeat(32));
    Some(match call {
        Call::Lock { .. } => Ok(json!({
            "state": "on", "key": key("tlpub", "a1"), "node_key": key("nodekey", "b2"), "signed": true, "trusted": true,
            "keys": [
                {"key": key("tlpub", "a1"), "votes": 1, "own": true},
                {"key": key("tlpub", "c3"), "votes": 1},
                {"key": key("tlpub", "d4"), "votes": 1, "auth_key": true},
            ],
            "waiting": [{
                "id": "nNew", "name": "new-laptop.example.ts.net", "ips": ["100.64.0.20"], "key": key("nodekey", "e5"),
            }],
            "refused": [{
                "id": "nOld", "name": "old-phone.example.ts.net", "ips": ["100.64.0.21"], "key": key("nodekey", "f6"),
            }],
        })),
        // The made-up list stays the same, so a success would look wrong.
        Call::LockSign { .. } => Err(Error {
            reason_code: String::new(),
            code: "wrong_state".into(),
            message: "the demo has no control server".into(),
        }),
        Call::WhoIs { .. } => Ok(json!({
            "found": true, "node": "nPhone", "name": "phone.example.ts.net", "ips": ["100.64.0.4"],
            "user": "alice@example.com", "grants": ["example.com/cap/photos"],
        })),
        _ => return drive(call),
    })
}

/// The desktop is offline, and each share says something else.
fn drive(call: &Call) -> Option<Result<Value, Error>> {
    let Call::DriveList { path, after, .. } = call else { return byedpi(call) };
    let folder = |name: &str| json!({"name": name, "folder": true, "size": -1, "modified": 1_790_000_000});
    let file = |name: &str, size: i64| json!({"name": name, "size": size, "modified": 1_790_000_000});
    let problem = |code: &str| json!({"entries": [], "problem": code, "reason": "Taildrive answered 403 Forbidden"});
    let path: Vec<_> = path.iter().map(String::as_str).collect();
    Some(Ok(match path[..] {
        [] => json!({"entries": [folder("amsterdam"), folder("desktop"), folder("phone")]}),
        ["desktop", ..] => problem("offline"),
        ["phone"] => json!({"entries": []}),
        [_] => json!({"entries": [folder("docs"), folder("private")]}),
        [_, "private", ..] => problem("denied"),
        [_, _] if after.is_some() => json!({"entries": [file("zebra.txt", 12)]}),
        [_, _] => json!({"more": true, "skipped": 2, "entries": [
            folder("2026"), file("report.pdf", 4_200_000), file("a-file-with-quite-a-long-name.iso", 700_000_000),
        ]}),
        _ => json!({"entries": []}),
    }))
}

fn downloads() -> Drive {
    let download = |id: &str, name: &str, state| DriveDownload {
        id: id.into(),
        path: ["amsterdam", "docs", name].map(str::to_owned).to_vec(),
        size: 700_000_000,
        state,
        ..DriveDownload::default()
    };
    let loading = DriveDownload {
        loaded: 240_000_000,
        speed: 12_000_000,
        ..download("D1", "a-file-with-quite-a-long-name.iso", DownloadState::Loading)
    };
    let failed = DriveDownload {
        problem: "offline".into(),
        error: "the device is offline: no answer came in time".into(),
        ..download("D2", "report.pdf", DownloadState::Failed)
    };
    Drive { downloads: vec![loading, failed], at_once: 3, ..Drive::default() }
}

/// Some of everything that can be shared. A change is planned and asked, but
/// not done: the made-up accounts stay the same, so a success would look wrong.
fn serve(call: &Call) -> Option<Result<Value, Error>> {
    let web = || {
        json!({
            "address": "https://laptop.example.ts.net/", "listen": "https", "kind": "proxy",
            "target": "http://localhost:3000", "port": 443, "host": "laptop.example.ts.net", "path": "/",
            "cert": "laptop.example.ts.net",
        })
    };
    Some(Ok(match call {
        Call::Exposure { .. } => exposure(web()),
        Call::ServePlan(change) if matches!(change.action.as_str(), "add" | "change" | "resume" | "funnel_on") => {
            let internet = change.funnel || change.action == "funnel_on";
            let mut opens = web();
            opens["internet"] = json!(internet);
            let risks = if internet { json!(["internet", "certificate"]) } else { json!(["tailnet"]) };
            json!({"etag": "demo", "risks": risks, "opens": [opens]})
        }
        Call::ServePlan(_) => json!({"etag": "demo"}),
        Call::ServeApply { .. } => {
            return Some(Err(Error {
                reason_code: String::new(),
                code: "failed".into(),
                message: "the demo shares nothing".into(),
            }));
        }
        _ => return nettests(call),
    }))
}

/// The pings, the network test and DNS.
fn nettests(call: &Call) -> Option<Result<Value, Error>> {
    Some(Ok(match call {
        Call::Ping { node, .. } if node == "nPc" => json!({"status": "no_answer"}),
        Call::Ping { node, .. } if node == "nExit1" => {
            json!({"status": "answered", "path": "direct", "addr": "192.0.2.7:41641", "latency_ms": 18.4})
        }
        Call::Ping { .. } => json!({"status": "answered", "path": "relay", "addr": "fra", "latency_ms": 64.2}),
        Call::Netcheck { .. } => json!({
            "status": "done", "at": crate::screens::device::now(), "udp": true, "ipv4": true, "ipv6": false,
            "ipv6_os": true, "hard_nat": false, "port_mapping": "UPnP, PCP", "public_v4": "192.0.2.7",
            "interface": "en0", "mtu": 1500, "mtu_needed": 1340,
            "relays": [
                {"id": 8, "code": "ams", "name": "Amsterdam", "latency_ms": 12.1, "home": true},
                {"id": 4, "code": "fra", "name": "Frankfurt", "latency_ms": 19.7},
                {"id": 1, "code": "nyc", "name": "New York City"},
            ],
        }),
        Call::Dns { .. } => json!({
            "magic_dns": true, "suffix": "example.ts.net", "search": ["example.ts.net"], "records": 1,
            "servers": [{"addr": "192.0.2.53"}, {"addr": "https://dns.example/dns-query", "with_exit_node": true}],
            "routes": [{"domain": "corp.example", "servers": [{"addr": "10.0.0.53"}]}],
            "proxies": "exit", "backup": ["192.168.1.1", "9.9.9.9"],
        }),
        Call::DnsQuery { accept, .. } if accept.is_empty() => json!({"ask": ["direct_dns"]}),
        Call::DnsQuery { name, .. } => json!({
            "code": "NOERROR", "latency_ms": 23.0, "at": crate::screens::device::now(),
            "records": [{"name": format!("{name}."), "type": "A", "ttl": 300, "value": "192.0.2.80"}],
            "servers": [{"addr": "192.0.2.53"}],
        }),
        _ => return node_options(call),
    }))
}

/// What only some systems can do is there as on this one.
fn node_options(call: &Call) -> Option<Result<Value, Error>> {
    Some(Ok(match call {
        Call::NodeOptions { .. } => json!({
            "profile": true, "exit_node": false, "routes": ["192.168.1.0/24"],
            "app_connector": true, "learned": 3, "tags": ["tag:server"], "relay": 0,
            "relay_addresses": ["203.0.113.7:40000"], "posture": false, "ssh": false,
            "can_ssh": !cfg!(windows), "ssh_user": "alice", "can_posture": cfg!(windows), "known": true,
            "routes_waiting": ["192.168.1.0/24"],
        }),
        Call::ExtraArgs { .. } => json!({"applied": ["--shields-up"], "problems": [
            {"arg": "--ssh", "code": "elsewhere", "detail": "offers"},
            {"arg": "--frobnicate", "code": "unknown"},
        ]}),
        Call::NetmapCache { .. } => json!({"known": true, "allowed": true}),
        _ => return live(call),
    }))
}

/// Only the first account is connected, and the third one does not run.
fn live(call: &Call) -> Option<Result<Value, Error>> {
    let Call::Live { id } = call else { return system_network(call) };
    let now = crate::screens::device::now();
    Some(Ok(match id.trim_start_matches('0') {
        "1" => json!({
            "at": now, "wanted": true, "process": "running", "state": "Running", "started": now - 8040,
            "network": {
                "relay": "ams", "direct": 1, "relayed": 1, "peer_relay": 0, "unknown": 0,
                "rx": 1_234_573_290_i64, "tx": 45_601_200,
            },
        }),
        "2" => json!({"at": now, "wanted": true, "process": "running", "state": "NeedsLogin", "started": now - 600}),
        "3" => json!({"at": now, "wanted": true, "process": "waiting"}),
        _ => json!({"at": now, "wanted": false, "process": "stopped"}),
    }))
}

/// Another VPN has the way of IPv4.
fn system_network(call: &Call) -> Option<Result<Value, Error>> {
    let Call::SystemNetwork {} = call else { return route_check(call) };
    Some(Ok(json!({
        "routes": [
            {"family": "ipv4", "state": "tunnel", "interfaces": ["utun4"]},
            {"family": "ipv6", "state": "none"},
        ],
        "dns": [{"source": "/etc/resolv.conf", "servers": ["10.8.0.1", "192.168.1.1"]}],
        "dns_from": if cfg!(target_os = "macos") { "mac_file" } else { "file" },
    })))
}

/// TUN of another VPN has the way out, and DNS goes to the network's server.
fn route_check(call: &Call) -> Option<Result<Value, Error>> {
    let Call::RouteCheck {} = call else { return remote(call) };
    Some(Ok(json!({
        "os": std::env::consts::OS,
        "routes": [
            {"kind": "default", "dest": "0.0.0.0/0", "state": "ok", "interface": "en0", "gateway": "192.168.1.1"},
            {"kind": "public", "dest": "1.1.1.1", "state": "ok", "interface": "utun4", "vpn": true},
            {"kind": "public", "dest": "2606:4700:4700::1111", "state": "none"},
            {"kind": "range", "dest": "100.64.0.0/10", "probe": "100.127.255.254", "state": "ok", "interface": "utun9", "tailscale": true},
            {"kind": "magicdns", "dest": "100.100.100.100", "state": "ok", "interface": "utun9", "tailscale": true},
            {"kind": "resolver", "dest": "192.168.1.1", "state": "ok", "interface": "en0", "gateway": "192.168.1.1"},
        ],
        "tailscale": ["utun9"],
        "dns": {
            "resolvers": [{"address": "192.168.1.1", "interface": "en0"}],
            "rules": [{"domain": "example-tailnet.ts.net", "servers": ["100.100.100.100"], "interface": "utun9"}],
            "search": ["home.example"], "magicdns": "split",
        },
        "proxy": [],
        "verdicts": [
            {"code": "other_vpn", "subject": "utun4", "reason": "IPv4 goes to utun4; IPv6 has no route"},
            {"code": "dns_system", "subject": "192.168.1.1", "reason": "192.168.1.1 goes to en0"},
        ],
        "sources": [{"name": "route", "state": "ok"}],
    })))
}

/// There is no key, so no file is made.
fn serve_cert(call: &Call) -> Option<Result<Value, Error>> {
    let Call::ServeCert { .. } = call else { return tailcat_answer(call) };
    Some(Err(Error {
        reason_code: String::new(),
        code: "failed".into(),
        message: "the demo has no certificate".into(),
    }))
}

/// Two addresses could be opened. Nothing is.
fn lan_addresses(call: &Call) -> Option<Result<Value, Error>> {
    let Call::LanAddresses { .. } = call else { return files(call) };
    Some(Ok(json!({"offers": [
        {"interface": "en0", "address": "192.168.1.5", "kind": "physical"},
        {"interface": "bridge100", "address": "192.168.64.1", "kind": "virtual"},
    ]})))
}

/// The history has one entry of each kind. Nothing is sent or downloaded.
fn files(call: &Call) -> Option<Result<Value, Error>> {
    let now = SystemTime::now().duration_since(UNIX_EPOCH).map_or(0, |d| d.as_secs());
    Some(Ok(match call {
        Call::TaildropHistory { .. } => {
            let entry = |n: u64, direction: &str, name: &str, state: &str, error: &str| {
                json!({
                    "id": format!("H{n}"), "direction": direction, "name": name, "state": state, "error": error,
                    "device": "phone.example.ts.net", "size": 4_200_000 * n, "at": now - n * 5000,
                })
            };
            let entries = [
                entry(1, "received", "photo.jpg", "done", ""),
                entry(2, "sent", "notes.txt", "failed", "the device does not answer any more"),
                entry(3, "sent", "report.pdf", "unknown", "the connection to the device broke, or there is none"),
                entry(4, "received", "holiday.mp4", "failed", "the transfer stopped after 1200000 bytes"),
                entry(5, "sent", "backup.tar.gz", "canceled", ""),
                entry(6, "sent", "slides.pdf", "done", ""),
            ];
            json!({"entries": entries, "limit": 500})
        }
        _ => return policy_pages(call),
    }))
}

fn managed_change() -> ManagedChange {
    ManagedChange {
        id: "demo".into(),
        key: "exit_node".into(),
        old: "auto:any".into(),
        new: "nBerlin".into(),
        node: "nPhone".into(),
        name: "phone".into(),
        class: "owner".into(),
        left: 42,
        ..ManagedChange::default()
    }
}

/// Two devices are paired, and one has changed the exit node. The code is made
/// up, and nothing changes.
fn managed(call: &Call) -> Option<Result<Value, Error>> {
    const GUEST: &[&str] = &["status", "exit_nodes", "settings", "unpair", "confirm", "identify"];
    const OWNER: &[&str] = &[
        "status",
        "exit_nodes",
        "exit_node.set",
        "exit_node.clear",
        "settings",
        "settings.accept_dns",
        "settings.accept_routes",
        "settings.exit_node_lan_access.off",
        "settings.advertise_exit_node.off",
        "settings.advertise_routes.off",
        "settings.full_control.off",
        "action.reconnect_relays",
        "unpair",
        "confirm",
        "identify",
    ];
    let now = SystemTime::now().duration_since(UNIX_EPOCH).map_or(0, |d| d.as_secs());
    Some(Ok(match call {
        Call::ManagedPage { code, .. } => {
            let with_exit = [GUEST, &["exit_node.set"]].concat();
            let full = [OWNER, &["settings.advertise_exit_node", "settings.advertise_routes"]].concat();
            let mut page = json!({
                "managed": {"on": true, "state": "open", "paired": 2},
                "devices": [
                    {"node": "nPhone", "name": "phone", "login": "alice@example.com", "class": "owner",
                        "created": now - 86400, "last_used": now - 90, "left": -1},
                    {"node": "nTv", "name": "tv", "login": "bob@example.com", "class": "guest",
                        "created": now - 7200, "left": 79200},
                ],
                "events": [
                    {"id": 2, "time": now - 7200, "node": "nTv", "name": "tv", "class": "guest", "op": "paired",
                        "ok": true},
                    {"id": 1, "time": now - 86400, "node": "nPhone", "name": "phone", "class": "owner",
                        "op": "paired", "ok": true},
                ],
                "rights": {"owner": ["status", "unpair", "identify"], "guest": ["status", "unpair", "identify"]},
                "offers": {
                    "same": {"owner": OWNER, "guest": GUEST},
                    "guest_exit": {"owner": OWNER, "guest": with_exit},
                    "full": {"owner": full, "guest": GUEST},
                    "more": true,
                },
            });
            page["managed"]["change"] = serde_json::to_value(managed_change()).unwrap_or_default();
            if !code.is_empty() {
                page["window"] = json!({"left": 598, "attempts_left": 4, "last_wrong": "tv"});
            }
            page
        }
        Call::ManagedCode { .. } => {
            json!({"id": "demo", "code": "012345", "qr": "tsremote:1?c=012345&h=laptop&n=nSelf", "left": 600})
        }
        Call::ManagedSet { .. }
        | Call::ManagedEnd {}
        | Call::ManagedHide { .. }
        | Call::ManagedRemove { .. }
        | Call::ManagedSeen { .. }
        | Call::ManagedAccess { .. }
        | Call::ManagedKeep { .. }
        | Call::ManagedUndo { .. }
        | Call::ManagedElevate { .. }
        | Call::ManagedElevateNo { .. }
        | Call::ManagedElevateEnd { .. } => json!({}),
        _ => return agents(call),
    }))
}

/// Two tokens, and a question that stays, whatever the answer is.
fn agents_now() -> tailsocks_backend::protocol::Agents {
    use tailsocks_backend::protocol::{AgentDetail, AgentQuestion, Agents};

    let detail = |key: &str, value: &str| AgentDetail { key: key.into(), value: value.into() };
    let question = AgentQuestion {
        id: "q1".into(),
        agent: "Claude Code".into(),
        tool: "select_exit_node".into(),
        class: "risky".into(),
        account: "demo".into(),
        account_name: "Personal".into(),
        details: vec![
            detail("exit_node_before", "none"),
            detail("exit_node", "amsterdam.example.ts.net"),
            detail("device_id", "nAmsterdam"),
        ],
        until: 0,
    };
    Agents { tokens: 2, questions: vec![question], ..Agents::default() }
}

/// The token is made up: no layer knows it, and nothing is changed.
fn agents(call: &Call) -> Option<Result<Value, Error>> {
    let now = SystemTime::now().duration_since(UNIX_EPOCH).map_or(0, |d| d.as_secs());
    let event = |ago: u64, name: &str, tool: &str, account: &str, result: &str, count: u32| {
        json!({"at": now - ago, "token": name, "name": name, "tool": tool, "account": account, "result": result,
            "count": count})
    };
    let last = event(90, "Claude Code", "get_health", "demo", "done", 3);
    Some(Ok(match call {
        Call::AgentsPage {} => json!({
            "agents": {"tokens": 2},
            "tokens": [
                {"id": "t1", "rev": 1, "name": "Claude Code", "level": "normal", "created": now - 86400,
                    "expires": now + 2_500_000, "last_call": &last},
                {"id": "t2", "rev": 1, "name": "Codex", "level": "read", "accounts": ["demo"], "created": now - 900_000,
                    "expires": now - 60, "expired": true},
            ],
            "events": [last, event(3600, "", "unknown", "", "refused", 1)],
        }),
        Call::AgentsCreate { .. } => {
            json!({"id": "t3", "token": format!("tsmcp-{}", "0a1b2c3d".repeat(8))})
        }
        Call::AgentsChange { .. } | Call::AgentsRevoke { .. } | Call::AgentsEnd {} | Call::AgentsAnswer { .. } => {
            json!({})
        }
        _ => return speed(call),
    }))
}

/// Counters that go on evenly or in waves, and a history with a gap. Only the
/// first account is connected.
fn speed(call: &Call) -> Option<Result<Value, Error>> {
    static START: LazyLock<Instant> = LazyLock::new(Instant::now);
    let now = SystemTime::now().duration_since(UNIX_EPOCH).unwrap_or_default();
    let first = |id: &str| id.trim_start_matches('0') == "1";
    Some(Ok(match call {
        Call::Speed { id } if !first(id) => json!({"problem": "not_connected"}),
        Call::Speed { .. } => {
            let (at, since) = (now.as_micros() as i64, START.elapsed());
            let seconds = since.as_secs_f64();
            let wave = |most: f64, every: f64| (most * (seconds - every * (seconds / every).sin())) as i64;
            json!({
                "clock": "demo", "run": "demo", "at": since.as_micros() as i64 + 1, "within": 400, "unix": at,
                "rx": {"direct": wave(1_200_000.0, 3.0), "relay": wave(40_000.0, 5.0)},
                "tx": {"direct": wave(310_000.0, 4.0)},
            })
        }
        Call::History { id } if !first(id) => json!({"now": now.as_millis() as i64, "events": []}),
        Call::History { .. } => {
            let events = [
                (300, "connecting", "", false),
                (299, "connected", "", false),
                (240, "connected", "nExit1", false),
                (170, "no_network", "nExit1", false),
                (163, "connected", "nExit1", false),
                (100, "unknown", "", false),
                (62, "connected", "nExit1", true),
            ];
            let events = events.map(|(minutes, kind, exit, seen)| {
                let at = now.as_millis() as i64 - minutes * 60_000;
                json!({"at": at, "kind": kind, "exit_node": exit, "seen": seen})
            });
            json!({"now": now.as_millis() as i64, "events": events})
        }
        _ => return policy_more(call),
    }))
}

/// What the forms of the policy ask about. No text is made from it.
fn policy_more(call: &Call) -> Option<Result<Value, Error>> {
    Some(Ok(match call {
        Call::AdminPolicyCovers { .. } => json!({
            "sides": [
                {"key": "src", "count": 1, "names": ["laptop.example.ts.net"], "unresolved": ["autogroup:admin"]},
                {"key": "dst", "count": 2, "names": ["nas.example.ts.net", "phone.example.ts.net"]},
            ],
            "conditions": ["srcPosture"],
            "out": [{"code": "cannot_relay", "detail": "phone.example.ts.net"}],
        }),
        Call::AdminPolicyDerp(_) => json!({
            "line": 8, "account": "Personal",
            "regions": [
                {"id": "4", "code": "fra", "name": "Frankfurt", "servers": 5, "known": true, "homes": ["laptop.example.ts.net"]},
                {"id": "1", "code": "nyc", "name": "New York City", "servers": 4, "known": true},
                {"id": "28", "excluded": true, "line": 10},
            ],
            "own": [{"id": "900", "code": "home", "name": "At home", "servers": 1, "known": true, "line": 11}],
        }),
        Call::AdminPolicyRegion { .. } => json!({"refused": {"code": "failed"}}),
        Call::AdminPolicyAfter { .. } => {
            json!({"result": "unknown", "reasons": [{"code": "no_save"}]})
        }
        Call::AdminRights { .. } => json!({
            "at": crate::screens::device::now(), "tags": ["tag:ci"],
            "areas": [{"scope": "dns", "access": "write"}, {"scope": "users", "access": "read"}],
        }),
        Call::AdminPolicyTags { .. } => {
            json!({"at": crate::screens::device::now(), "tags": ["tag:office", "tag:relay", "tag:web"]})
        }
        Call::AdminDeviceNetwork { .. } => json!({
            "at": crate::screens::device::now() - 120, "reported": true, "relay": "Frankfurt", "milliseconds": 21,
            "udp": true, "ipv6": false, "upnp": true, "varies": false, "endpoints": ["192.0.2.7:41641"],
        }),
        _ => return tailcat_log(call),
    }))
}

fn tailcat_log(call: &Call) -> Option<Result<Value, Error>> {
    let Call::TailcatLog { id } = call else { return None };
    let now = SystemTime::now().duration_since(UNIX_EPOCH).map_or(0, |d| d.as_secs() as i64);
    Some(Ok(match id.as_str() {
        "t1" => json!({"events": [
            {"at": now - 7300, "state": "starting"},
            {"at": now - 7290, "state": "connected", "path": "relay"},
            {"at": now - 7280, "state": "connected", "path": "direct"},
            {"at": now - 900, "state": "waiting", "problem": "tailsocks-cat has ended"},
            {"at": now - 895, "state": "connected", "path": "direct"},
        ]}),
        _ => json!({"events": []}),
    }))
}

/// A whole folder of another device.
fn drive_more(call: &Call) -> Option<Result<Value, Error>> {
    let limits = json!({"depth": 20, "entries": 5000, "size": 107_374_182_400_i64});
    Some(Ok(match call {
        Call::DriveMeasure { path, .. } if path.last().is_some_and(|name| name == "2026") => {
            json!({"tree": {"files": 4100, "folders": 901, "size": 1}, "limits": limits, "over": "entries"})
        }
        Call::DriveMeasure { .. } => json!({
            "tree": {"files": 214, "folders": 12, "size": 4_800_000_000_i64, "skipped": 2, "unlisted": 1},
            "limits": limits,
        }),
        Call::CoreCli { .. } => json!({
            "program": "/Applications/TailSocks.app/Contents/MacOS/tailscale",
            "socket": "/tmp/tailsocks-0123456789ab/0123456789ab.sock",
        }),
        Call::DriveProxyLogin { .. } => json!({"user": "tailsocks", "password": "example"}),
        // The made-up proxy stays open, so a success would look wrong.
        Call::DriveProxy { .. } => {
            return Some(Err(Error {
                reason_code: String::new(),
                code: "failed".into(),
                message: "the demo has no WebDAV proxy".into(),
            }));
        }
        _ => return admin_policy(call),
    }))
}

/// Nothing is sent or saved, so there is no token for a save.
fn admin_policy(call: &Call) -> Option<Result<Value, Error>> {
    Some(Ok(match call {
        Call::AdminPolicy { .. } => json!({
            "text": "{\n\t// Everyone can reach everything.\n\t\"acls\": [\n\t\t{\"action\": \"accept\", \"src\": [\"*\"], \"dst\": [\"*:*\"]},\n\t],\n}\n",
            "rev": "demo", "at": crate::screens::device::now(), "place": "tailscale",
        }),
        Call::AdminPolicyLint(_) => json!({}),
        Call::AdminPolicyReview(_) => json!({
            "check": {"result": "ok"}, "changes": [{"kind": "changed", "section": "acls", "name": "1", "line": 4}],
            "lockout": {"outcome": "lost", "ways": [
                {"account": "Home", "kind": "port", "target": "22", "outcome": "lost"},
            ]},
            "server": {"result": "lost", "asks": [
                {"account": "Home", "ask": "user", "for": "alice@example.com", "result": "same", "rewritten": true},
                {"account": "Home", "ask": "ipport", "for": "100.64.0.2:22", "result": "lost",
                    "lost": {"devices": [{"name": "nas.example.ts.net", "ports": "22"}], "wildcard": "22"}},
                {"account": "Home", "ask": "ipport", "for": "100.64.0.2:443", "result": "unknown",
                    "error": "the demo has no server"},
            ]},
        }),
        Call::AdminPolicyMerge(_) => {
            return Some(Err(Error {
                reason_code: String::new(),
                code: "failed".into(),
                message: "the demo has no server".into(),
            }));
        }
        _ => return listeners(call),
    }))
}

/// Some ports of other programs, and one of our own.
fn listeners(call: &Call) -> Option<Result<Value, Error>> {
    let Call::Listeners { .. } = call else { return tv(call) };
    Some(Ok(json!({"incomplete": true, "ports": [
        {"port": 22, "state": "open"},
        {"port": 1055, "process": "tailscaled", "state": "closed", "own": true},
        {"port": 5432, "process": "postgres", "state": "open"},
    ]})))
}

/// Any code is one of a TV with both ways, but no key is sent.
fn tv(call: &Call) -> Option<Result<Value, Error>> {
    let addresses = ["192.168.1.50:51234", "10.0.0.2:51234"];
    let relays = ["derp.example (192.0.2.9)"];
    Some(Ok(match call {
        Call::TvRead { .. } => json!({"id": "K7Q2M", "addresses": addresses, "relay": 303}),
        Call::TvLookup { .. } => json!({"id": "K7Q2M", "addresses": addresses, "relay": 303, "relays": relays}),
        Call::TvAsk(ask) => json!({
            "token": "demo", "id": "K7Q2M", "addresses": addresses,
            "relays": if ask.lan_only { &[][..] } else { &relays[..] },
            "proxy": if ask.lan_only { "" } else { "http://proxy.example:3128" },
            "server": ask.server, "name": "laptop", "protected": ["Personal"],
        }),
        Call::TvSend(_) => {
            return Some(Err(Error {
                reason_code: String::new(),
                code: "failed".into(),
                message: "the demo has no TV".into(),
            }));
        }
        _ => return own_folders(call),
    }))
}

/// The folders of this computer. One is the home folder, and others have
/// each another problem.
fn own_folders(call: &Call) -> Option<Result<Value, Error>> {
    let access = json!({"read": 1, "write": 2, "devices": [
        {"name": "phone.example.ts.net", "user": "alice@example.com", "write": true},
        {"name": "desktop.example.ts.net", "user": "alice@example.com", "write": true},
        {"name": "nas.example.ts.net", "user": "bob@example.com"},
    ]});
    let share =
        |name: &str, path: &str, state: &str| json!({"name": name, "path": path, "state": state, "access": access});
    let mut home = share("home", "/home/alice", "served");
    (home["home"], home["data"]) = (json!(true), json!(true));
    Some(Ok(match call {
        Call::DriveShares { .. } => json!({"on": true, "known": true, "shares": [
            share("docs", "/home/alice/docs", "served"), home, share("photos", "/media/usb/photos", "gone"),
            share("tool", "/home/alice/a-folder-of-another-program", "new"),
        ]}),
        Call::DriveSharePlan(_) => json!({"token": "demo", "name": "home", "opens": [home]}),
        Call::DriveShareApply { .. } => {
            return Some(Err(Error {
                reason_code: String::new(),
                code: "failed".into(),
                message: "the demo shares no folders".into(),
            }));
        }
        _ => return lan_addresses(call),
    }))
}

/// The pages next to the text of the policy. There is no server to ask.
fn policy_pages(call: &Call) -> Option<Result<Value, Error>> {
    Some(Ok(match call {
        Call::AdminPolicyNames(_) => json!({
            "devices": [{"id": "n1", "name": "laptop.example.ts.net"}, {"id": "n2", "name": "nas.example.ts.net"}],
            "users": ["alice@example.com", "bob@example.com"], "groups": ["group:family"], "tags": ["tag:server"],
        }),
        Call::AdminPolicyReach(_) => json!({
            "answers": [
                {
                    "device": {"id": "n1", "name": "laptop.example.ts.net"}, "answer": "yes",
                    "rules": [{"section": "acls", "line": 4, "answer": "yes"}],
                },
                {
                    "device": {"id": "n2", "name": "nas.example.ts.net"}, "answer": "unknown",
                    "reasons": [{"code": "addresses"}],
                },
            ],
            "not_evaluated": ["device_state", "incoming", "routes"],
        }),
        Call::AdminPolicyPreview(_) => {
            return Some(Err(Error {
                reason_code: String::new(),
                code: "failed".into(),
                message: "the demo has no server".into(),
            }));
        }
        Call::AdminPolicyTemplates { .. } => json!({"templates": [{
            "id": "tailsocks-remote", "category": "remote-management", "title": "TailSocks remote management",
            "description": "One rule for TCP port 28115 and a test that keeps it.",
            "params": [
                {
                    "id": "managers", "kind": "selector", "label": "Who manages", "required": true, "multi": true,
                    "items": ["alice@example.com"], "takes": ["group", "tag", "user"],
                },
                {
                    "id": "managed", "kind": "selector", "label": "Whose devices", "required": true, "multi": true,
                    "items": ["tag:server"], "takes": ["group", "tag", "user"],
                },
            ],
        }]}),
        Call::AdminPolicyPlan(_) => json!({
            "text": "{\n\t// Everyone can reach everything.\n\t\"acls\": [\n\t\t{\"action\": \"accept\", \"src\": [\"*\"], \"dst\": [\"*:*\"]},\n\t],\n\t\"tests\": [],\n}\n",
            "diff": {
                "added": 1, "changes": [{"kind": "added", "section": "tests", "line": 6}],
                "lines": [{"kind": "skipped", "skipped": 5}, {"kind": "added", "new": 6, "text": "\t\"tests\": [],"}],
            },
        }),
        Call::AdminPolicyModel(_) => json!({
            "forms": [
                {
                    "section": "acls", "rules": true,
                    "fields": [
                        {"key": "action", "required": true, "options": ["accept"]},
                        {"key": "src", "list": true, "required": true, "takes": ["any", "group", "tag", "user"]},
                        {"key": "dst", "list": true, "required": true, "takes": ["any", "group", "tag", "user"]},
                    ],
                    "items": [{"path": "/acls/0", "line": 4, "values": [
                        {"key": "action", "items": ["accept"]}, {"key": "src", "items": ["*"]},
                        {"key": "dst", "items": ["*:*"]},
                    ]}],
                },
                {"section": "groups", "named": true, "prefix": "group:", "fields": [
                    {"key": "values", "list": true, "takes": ["user"]},
                ]},
                {
                    "section": "postures", "named": true, "prefix": "posture:",
                    "fields": [{"key": "values", "list": true, "required": true}],
                    "items": [{"path": "/postures/posture:mac", "line": 8, "name": "posture:mac", "values": [
                        {"key": "values", "items": ["node:os == 'macos'", "falcon:ztaScore >= 70 || x"]},
                    ]}],
                },
                {
                    "section": "grants/relay",
                    "fields": [
                        {"key": "src", "list": true, "required": true, "takes": ["tag"]},
                        {"key": "dst", "list": true, "required": true, "takes": ["tag"]},
                    ],
                    "items": [{"path": "/grants/0", "line": 12, "also": ["ip"], "values": [
                        {"key": "src", "items": ["tag:office"]}, {"key": "dst", "items": ["tag:relay"]},
                    ]}],
                    "suggested": [{"id": "demo", "title": "A template", "russian": "Шаблон"}],
                },
                {"section": "derpMap", "fields": []},
            ],
            "rest": [{"key": "externalTailnets", "line": 8}],
        }),
        Call::AdminPolicyEdit(_) => json!({"refused": {"code": "failed"}}),
        Call::AdminPolicyMap(_) => {
            json!({"text": "# Map of my Tailscale network\n\nHidden: logins and names, addresses.\n"})
        }
        _ => return backups(call),
    }))
}

fn drive_proxy() -> DriveProxy {
    DriveProxy { on: true, state: "open".into(), addr: "127.0.0.1:20078".into(), ..DriveProxy::default() }
}

fn exposure(web: Value) -> Value {
    let entry = |address: &str, listen: &str, kind: &str, target: &str, port: u16| json!({"address": address, "listen": listen, "kind": kind, "target": target, "port": port});
    let mut text = entry("https://laptop.example.ts.net:8443/", "https", "text", "Hello", 8443);
    (text["internet"], text["host"], text["path"]) = (json!(true), json!("laptop.example.ts.net"), json!("/"));
    let mut proxy = entry("laptop.example.ts.net:5432", "tcp", "forward", "127.0.0.1:1055", 5432);
    proxy["own_proxy"] = json!(true);
    let folder = "/home/alice/a-folder-with-quite-a-long-name";
    let mut files = entry("http://laptop.example.ts.net:8080/", "http", "file", folder, 8080);
    (files["fixed"], files["path"]) = (json!("foreground"), json!("/"));
    let mut paused = entry("laptop.example.ts.net:6379", "tls", "forward", "localhost:6379", 6379);
    paused["proxy_protocol"] = json!(2);
    let mut wiki = entry("https://wiki.example.ts.net/", "https", "proxy", "http://localhost:8080", 443);
    (wiki["fixed"], wiki["service"]) = (json!("service"), json!("svc:wiki"));
    (wiki["host"], wiki["path"]) = (json!("wiki.example.ts.net"), json!("/"));
    json!({
        "serve": {
            "host": "laptop.example.ts.net", "https": true, "entries": [web, text, proxy, files, wiki],
            "funnel": {"ports": [443, 8443, 10000]}, "paused": [{"id": "P1", "entry": paused}],
            "services": {"list": [
                {"name": "svc:db", "host": "db.example.ts.net", "advertised": true, "approved": false},
                {
                    "name": "svc:wiki", "host": "wiki.example.ts.net", "configured": true, "advertised": true,
                    "approved": true, "ips": ["100.100.4.20", "fd7a:115c:a1e0::ab12:4814"],
                },
            ]},
        },
        "node": {
            "shields_up": false, "exit_node": true, "exit_node_waiting": true, "ssh": false, "taildrop": true,
            "routes": ["192.168.1.0/24"], "more": ["web_client"],
        },
    })
}

/// Where two of the exit nodes are, and what a router routes. The maps ask.
fn places() -> Value {
    let amsterdam = json!({ "country": "Netherlands", "country_code": "NL", "city": "Amsterdam", "city_code": "AMS", "lat": 52.37, "lon": 4.90 });
    let sydney = json!({ "country": "Australia", "country_code": "AU", "city": "Sydney", "city_code": "SYD", "lat": -33.87, "lon": 151.21 });
    json!({ "devices": [
        { "id": "nExit1", "location": amsterdam },
        { "id": "nExit2", "routes": ["192.168.1.0/24", "10.20.0.0/16"], "location": sydney },
    ] })
}

/// One profile that could change something. The question before a change can
/// be looked at, and then nothing happens.
fn admin(call: &Call) -> Option<Result<Value, Error>> {
    let now = crate::screens::device::now();
    let list = json!({"at": now - 20, "actions": [
        "device.approve", "device.unapprove", "device.expire", "device.delete", "device.no_expiry", "device.expiry",
        "device.add_tags", "device.remove_tags", "device.set_tags", "device.rename", "device.routes",
        "user.approve", "user.suspend", "user.restore", "user.delete", "user.role", "key.revoke", "key.create",
        "dns.servers", "dns.split", "dns.search", "dns.magic", "dns.override", "setting.set",
        "webhook.create", "webhook.rotate", "webhook.events", "webhook.test", "webhook.delete",
        "service.create", "service.edit", "service.rename", "service.delete", "service.approve", "service.unapprove",
        "invite.create", "invite.resend", "invite.delete", "share.create", "share.resend", "share.delete",
        "posture.create", "posture.edit", "posture.secret", "posture.delete",
        "device.ipv4", "device.reset_name", "client.create",
    ]});
    Some(Ok(match call {
        Call::AdminProfiles {} => json!({"profiles": [
            {"id": "p1", "name": "Example tailnet", "kind": "tailscale_token", "secret": true, "writable": true,
                "checks": {"stopped": "way", "at": now - 3 * 3600, "waiting": 2}},
            {"id": "p2", "name": "Home lab", "kind": "headscale", "url": "http://headscale.lan:8080"},
        ]}),
        Call::AdminDevices { .. } => json!({"list": list, "devices": [
            {"id": "nA", "name": "router.example.ts.net", "ips": ["100.64.0.1"], "os": "linux", "version": "1.104.0",
                "tags": ["tag:router"], "online": true, "authorized": true, "never_expires": true,
                "advertised": ["0.0.0.0/0", "::/0", "192.168.1.0/24"], "enabled": ["192.168.1.0/24"]},
            {"id": "nB", "name": "phone.example.ts.net", "ips": ["100.64.0.2"], "os": "android", "online": false,
                "user": "bob@example.com", "authorized": false, "last_seen": now - 7200, "created": now - 9000},
            {"id": "nC", "name": "laptop.example.ts.net", "ips": ["100.64.0.3"], "os": "macOS", "online": true,
                "user": "alice@example.com", "authorized": true, "key_expiry": now + 3 * 86400, "own": "Personal"},
        ]}),
        Call::AdminUsers { .. } => json!({"list": list, "users": [
            {"id": "u1", "login": "alice@example.com", "role": "owner", "status": "active", "online": true, "own": true},
            {"id": "u2", "login": "bob@example.com", "role": "member", "status": "needs-approval", "devices": 1},
        ]}),
        Call::AdminKeys { .. } => json!({"list": list, "keys": [
            {"id": "kA", "type": "auth", "description": "ci", "reusable": true, "tags": ["tag:ci"],
                "expires": now + 20 * 86400, "created": now - 86400},
            {"id": "kB", "type": "api", "description": "console", "own": true, "expires": now + 5 * 86400},
        ]}),
        Call::AdminDns { .. } => json!({"list": list, "dns": {
            "servers": [{"address": "1.1.1.1", "exit_node": true}, {"address": "2606:4700:4700::1111"}],
            "split": [{"domain": "corp.example.com", "servers": [{"address": "10.0.0.53"}]}],
            "search": ["corp.example.com"], "magic": true, "override": false,
        }}),
        Call::AdminSettings { .. } => json!({"list": list, "settings": [
            {"name": "devicesApprovalOn", "value": "true"}, {"name": "usersApprovalOn", "value": "false"},
            {"name": "devicesKeyDurationDays", "value": "180"}, {"name": "routeSelection", "value": "regional-routing"},
            {"name": "httpsEnabled", "value": "true"}, {"name": "aclsExternalLink", "value": ""},
        ]}),
        Call::AdminWebhooks { .. } => json!({"list": list, "webhooks": [
            {"id": "12345", "host": "hooks.example.com", "provider": "slack", "creator": "alice@example.com",
                "created": now - 30 * 86400, "events": ["nodeNeedsApproval", "policyUpdate", "userNeedsApproval"]},
        ]}),
        Call::AdminPreview(change) => {
            let warnings = json!([{"code": "this_device", "account": "Personal"}]);
            let targets = change.targets.iter().map(|id| json!({"id": id, "name": id, "warnings": warnings}));
            json!({"plan": "demo", "action": change.action, "targets": targets.collect::<Vec<_>>()})
        }
        Call::AdminJournal {} => json!({"entries": [
            {"at": now - 300, "profile": "Example tailnet", "action": "device.rename", "target": "phone",
                "before": "android-1", "after": "phone", "result": "done"},
        ]}),
        Call::AdminApply { .. }
        | Call::AdminSave(_)
        | Call::AdminRemove { .. }
        | Call::AdminSecret { .. }
        | Call::AdminSocksPassword { .. }
        | Call::AdminChecks { .. } => {
            return Some(Err(Error {
                reason_code: String::new(),
                code: "failed".into(),
                message: "the demo changes nothing".into(),
            }));
        }
        _ => return admin_pages(call).or_else(|| serve_cert(call)),
    }))
}

fn admin_pages(call: &Call) -> Option<Result<Value, Error>> {
    let now = crate::screens::device::now();
    let log = json!({"from": now - 7200, "until": now});
    Some(Ok(match call {
        Call::AdminAttention { .. } => json!({
            "parts": [
                {"name": "devices", "at": now - 20, "until": now + 880},
                {"name": "users", "at": now - 20, "until": now + 880, "unknown": ["partial"]},
                {"name": "keys", "unknown": ["missing", "failed"], "code": "admin_forbidden", "error": "403: no access"},
                {"name": "credential"},
            ],
            "items": [
                {"kind": "device_approval", "part": "devices", "id": "nB", "name": "phone"},
                {"kind": "user_approval", "part": "users", "id": "u2", "name": "bob@example.com"},
                {"kind": "credential_expiry", "part": "credential", "id": "kB", "at": now + 5 * 86400},
                {"kind": "device_expiry", "part": "devices", "id": "nC", "name": "laptop", "at": now + 3 * 86400},
                {"kind": "routes", "part": "devices", "id": "nA", "name": "router", "routes": ["0.0.0.0/0", "::/0"]},
            ],
        }),
        Call::AdminAuditLog(_) => json!({"log": log, "entries": [
            {"at": now - 300, "local": "2026-12-01 18:00:00", "origin": "ADMIN_CONSOLE", "actor": "alice@example.com",
                "actor_type": "USER", "action": "UPDATE", "type": "NODE", "target": "phone",
                "property": "MACHINE_NAME", "changes": [{"before": "android-1", "after": "phone"}]},
            {"at": now - 900, "local": "2026-12-01 17:50:00", "origin": "CONFIG_API", "actor": "ci",
                "actor_type": "OAUTH_CLIENT", "action": "CREATE", "type": "API_KEY", "target": "kA"},
        ]}),
        Call::AdminFlowLog(_) => json!({"log": log, "collecting": true, "flows": [
            {"at": now - 60, "local": "2026-12-01 18:04:00", "device": "laptop", "kind": "virtual", "proto": 6,
                "src": "100.64.0.3:50000", "dst": "100.64.0.1:22", "sent": 12_000, "got": 4_300_000},
        ]}),
        Call::AdminServices { .. } => json!({"list": {"at": now - 20, "actions": [
            "service.create", "service.edit", "service.rename", "service.delete", "service.approve", "service.unapprove",
        ]}, "services": [
            {"name": "svc:web", "display": "Web", "ips": ["100.100.1.1"], "ports": ["tcp:443"], "tags": ["tag:web"]},
        ]}),
        Call::AdminServiceHosts { .. } => json!({"at": now, "hosts": [
            {"id": "nA", "name": "router", "approval": "approved:manual", "approved": true, "configured": "ready"},
            {"id": "nC", "name": "laptop", "approval": "not-approved", "approved": false},
        ]}),
        Call::AdminInvites { .. } => json!({"list": {"at": now - 20, "actions": [
            "invite.create", "invite.resend", "invite.delete",
        ]}, "invites": [
            {"id": "29214", "email": "dave@example.com", "role": "member", "sent": now - 86400},
            {"id": "29215", "role": "auditor"},
        ]}),
        Call::AdminShares { .. } => json!({"at": now, "shares": [
            {"id": "12345", "created": now - 86400, "accepted": true, "by": "carol@example.com",
                "multi": false, "exit": true},
        ]}),
        Call::AdminPosture { .. } => json!({"list": {"at": now - 20, "actions": [
            "posture.create", "posture.edit", "posture.secret", "posture.delete",
        ]}, "integrations": [
            {"id": "p1", "provider": "intune", "cloud": "global", "client": "example", "tenant": "example",
                "updated": now - 9 * 86400, "synced": now - 1800, "hosts": 12, "matched": 9},
        ]}),
        _ => return None,
    }))
}

fn tailcat(empty: bool) -> Tailcat {
    let tunnel = |n: u8, name: &str, state: &str| TailcatTunnel {
        id: format!("t{n}"),
        name: name.into(),
        kind: "client".into(),
        state: state.into(),
        relays: vec!["derp.example (192.0.2.9)".into()],
        looked_up: true,
        ..TailcatTunnel::default()
    };
    let forward = |from: &str, to: &str| TailcatForward { from: from.into(), to: to.into(), udp: false };
    let tunnels = vec![
        TailcatTunnel {
            path: "direct".into(),
            latency_ms: 12,
            active: 2,
            forwards: vec![
                forward("127.0.0.1:8080", "80"),
                forward("127.0.0.1:3001", "192.168.1.5:3001"),
                TailcatForward { udp: true, ..forward("127.0.0.1:5353", "53") },
            ],
            socks: "127.0.0.1:1080".into(),
            ..tunnel(1, "Home server", "connected")
        },
        TailcatTunnel { socks: "127.0.0.1:1081".into(), ..tunnel(2, "Office", "stopped") },
        TailcatTunnel {
            problem: "port 1082 is in use or not allowed: address already in use".into(),
            socks: "127.0.0.1:1082".into(),
            ..tunnel(3, "Old laptop", "failed")
        },
        TailcatTunnel {
            kind: "server".into(),
            targets: vec!["127.0.0.1:22".into(), "127.0.0.1:8080".into()],
            access: "listed".into(),
            keys: 2,
            address: true,
            served: 5,
            active: 2,
            clients: 1,
            ..tunnel(4, "This computer", "serving")
        },
    ];
    Tailcat { tunnels: if empty { vec![] } else { tunnels }, ..Tailcat::default() }
}

fn tailcat_answer(call: &Call) -> Option<Result<Value, Error>> {
    Some(match call {
        Call::TailcatAsk { id } => Ok(json!({
            "id": id, "token": "demo", "name": "Office", "kind": "client", "socks": "127.0.0.1:1081",
            "forwards": [{"from": "127.0.0.1:8080", "to": "80"}], "relays": ["derp.example (192.0.2.9)"],
            "insecure": true, "protected": ["Personal"], "proxy": "http://proxy.example:3128",
        })),
        Call::TailcatGet { id } => {
            Ok(json!({"id": id, "name": "Office", "kind": "client", "forwards": "8080, 18080:80", "socks": 1081}))
        }
        // It is nobody's, and as long as a real one with the number of a relay.
        Call::TailcatCopy { what, .. } if what == "address" => Ok(json!({"text": format!("tc{}", "demo-".repeat(28))})),
        Call::TailcatCopy { .. } => Ok(json!({"text": "demo"})),
        Call::TailcatSave(_)
        | Call::TailcatStart { .. }
        | Call::TailcatStop { .. }
        | Call::TailcatRemove { .. }
        | Call::TailcatCreate { .. }
        | Call::TailcatForget { .. } => Err(Error {
            reason_code: String::new(),
            code: "failed".into(),
            message: "the demo has no TailCat tunnels".into(),
        }),
        _ => return drive_more(call),
    })
}

/// Any file can be opened with any password. The second account in it cannot
/// be restored, and nothing is made or changed.
fn backups(call: &Call) -> Option<Result<Value, Error>> {
    Some(match call {
        Call::BackupInspect { targets, .. } => {
            let target = targets.first().cloned().unwrap_or_default();
            let problem = "stop the account first, it is running";
            Ok(json!({"hash": "demo", "app_version": "0.2.0", "app": {"theme": "dark"}, "accounts": [
                {"name": "Home", "control_url": "http://headscale.lan:8080", "target": target, "plan": "demo", "changes": [
                    {"key": "kill_switch", "now": false, "new": true},
                    {"key": "control_proxy", "now": "", "new": "socks5://proxy.lan:1080", "weaker": true, "login": true},
                    {"key": "open_socks", "now": false, "new": true, "weaker": true},
                    {"key": "open_ports", "now": "", "new": "1055", "weaker": true, "blocked": "port", "reason": problem},
                    {"key": "proxy_password", "now": false, "new": true},
                    {"key": "shields_up", "new": false, "weaker": true},
                ]},
                {"name": "Work", "target": "demo", "problem": problem, "changes": []},
            ], "proxy_presets_plan": "demo", "proxy_presets": [
                {"name": "work", "proxy": "http://proxy.lan:3128", "login": true, "action": "replace",
                    "now": "http://old.lan:3128"},
                {"name": "home", "proxy": "socks5://proxy.lan:1080", "action": "add"},
            ]}))
        }
        Call::BackupCreate { .. } | Call::BackupRestore(_) | Call::BackupPresets(_) => Err(Error {
            reason_code: String::new(),
            code: "failed".into(),
            message: "the demo makes and restores no backups".into(),
        }),
        _ => return managed(call),
    })
}

#[cfg(test)]
mod tests {
    use tailsocks_backend::protocol::{DriveSharePlan, DriveShares, Exposure, ServeChange, ServePlan, Tun, TunNode};

    use super::*;

    #[test]
    fn what_is_shared_can_be_read() {
        let read = |call: Call| serve(&call).unwrap().unwrap();
        let exposure: Exposure = serde_json::from_value(read(Call::Exposure { id: "a".into() })).unwrap();
        assert!(exposure.node.is_some() && exposure.serve.unwrap().entries.len() == 5);
        for action in ["add", "funnel_on", "remove"] {
            let change = ServeChange { action: action.into(), ..ServeChange::default() };
            let plan: ServePlan = serde_json::from_value(read(Call::ServePlan(change.into()))).unwrap();
            assert_eq!(plan.risks.is_empty(), action == "remove");
        }
    }

    #[test]
    fn the_own_folders_can_be_read() {
        let read = |call: Call| own_folders(&call).unwrap().unwrap();
        let shares: DriveShares = serde_json::from_value(read(Call::DriveShares { id: "a".into() })).unwrap();
        assert!(shares.known && shares.shares.len() == 4);
        let plan = read(Call::DriveSharePlan(Default::default()));
        assert_eq!(serde_json::from_value::<DriveSharePlan>(plan).unwrap().opens.len(), 1);
    }

    #[test]
    fn the_forms_of_the_policy_can_be_read() {
        use tailsocks_backend::protocol::admin_policy::{PolicyParams, Review};
        use tailsocks_backend::protocol::admin_policy_derp::Derp;
        use tailsocks_backend::protocol::admin_policy_model::{Covers, Model};
        let read = |call: Call| answer(&call).unwrap().unwrap();
        let params = PolicyParams::default;
        let model: Model = serde_json::from_value(read(Call::AdminPolicyModel(params()))).unwrap();
        assert!(model.forms.iter().any(|form| form.section == "derpMap"));
        let derp: Derp = serde_json::from_value(read(Call::AdminPolicyDerp(params()))).unwrap();
        assert_eq!(derp.regions.len(), 3);
        let (profile, text, path) = Default::default();
        let covers = read(Call::AdminPolicyCovers { profile, text, path });
        assert_eq!(serde_json::from_value::<Covers>(covers).unwrap().sides.len(), 2);
        // Nothing can be saved.
        let review: Review = serde_json::from_value(read(Call::AdminPolicyReview(params()))).unwrap();
        assert!(review.review.is_empty() && review.server.is_some());
    }

    #[test]
    fn a_backup_can_be_read() {
        use tailsocks_backend::protocol::backup::BackupContents;
        let call = Call::BackupInspect { data: String::new(), password: String::new(), targets: vec!["a".into()] };
        let shown: BackupContents = serde_json::from_value(lan_addresses(&call).unwrap().unwrap()).unwrap();
        assert!(shown.accounts[0].target == "a" && !shown.accounts[1].problem.is_empty());
    }

    #[test]
    fn the_speed_and_the_history_can_be_read() {
        use tailsocks_backend::protocol::{History, SpeedReading};
        let read = |call: Call| managed(&call).unwrap().unwrap();
        for (id, connected) in [("000000000001", true), ("000000000002", false)] {
            let mut last = SpeedReading::default();
            for _ in 0..2 {
                let speed: SpeedReading = serde_json::from_value(read(Call::Speed { id: id.into() })).unwrap();
                assert_eq!(speed.problem.is_empty(), connected);
                assert!(!connected || speed.at > last.at && speed.rx.direct >= last.rx.direct, "{last:?} {speed:?}");
                last = speed;
            }
            let history: History = serde_json::from_value(read(Call::History { id: id.into() })).unwrap();
            assert_eq!(!history.events.is_empty(), connected);
        }
    }

    #[test]
    fn the_events_and_the_address_of_a_tunnel_can_be_read() {
        use tailsocks_backend::protocol::{TailcatLog, TailcatText};
        for (id, some) in [("t1", true), ("t2", false)] {
            let log: TailcatLog =
                serde_json::from_value(managed(&Call::TailcatLog { id: id.into() }).unwrap().unwrap()).unwrap();
            assert_eq!(!log.events.is_empty(), some, "{id}");
        }
        let copy = Call::TailcatCopy { id: "t4".into(), what: "address".into(), access: "listed".into() };
        let address: TailcatText = serde_json::from_value(tailcat_answer(&copy).unwrap().unwrap()).unwrap();
        assert!(crate::scan::tailcat::is_address(&address.text));
    }

    #[test]
    fn the_history_of_files_can_be_read() {
        use tailsocks_backend::protocol::{Direction, SendState, TaildropHistory};
        let history = lan_addresses(&Call::TaildropHistory { id: "a".into() }).unwrap().unwrap();
        let history: TaildropHistory = serde_json::from_value(history).unwrap();
        assert_eq!((history.entries.len(), history.limit), (6, 500));
        assert!(history.entries.iter().all(|entry| entry.direction != Direction::Unknown && entry.at > 0));
        assert!(history.entries.iter().any(|entry| entry.state == SendState::Unknown));
    }

    #[test]
    fn every_tun_state_can_be_read() {
        let all = ["", "absent", "unknown", "other", "none", "off", "on", "login", "link", "lost", "unsure", "ended"];
        for wanted in all {
            let tun: Tun = serde_json::from_value(tun_state(wanted)).unwrap();
            assert_eq!(tun.status.is_some(), !matches!(wanted, "absent" | "unknown"), "{wanted}");
            let node: TunNode = serde_json::from_value(tun_node(wanted)).unwrap();
            assert_eq!(node.login_url.is_empty(), wanted != "link", "{wanted}");
        }
    }
}
