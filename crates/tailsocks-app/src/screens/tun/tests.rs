use std::sync::Mutex;
use std::time::{Duration, Instant};

use serde_json::{Value, json, to_value};
use tailsocks_backend::Fake;
use tailsocks_backend::protocol::{TunCommand, TunStatus};

use super::super::nodes::testing::{Window, account};
use super::node_tests::{connected, waiting};
use super::poll::Answer;
use super::state::*;
use super::*;
use crate::i18n::I18n;

const SYSTEMS: [&str; 3] = ["linux", "macos", "windows"];

pub fn answers(status: TunStatus) -> Tun {
    Tun { service: "answers".into(), owner: "you".into(), status: Some(status), ..Tun::default() }
}

pub fn running() -> TunStatus {
    TunStatus {
        state: "running".into(),
        enabled: true,
        owner: "1000".into(),
        kill_switch: true,
        on_failure: "block".into(),
        block: "on".into(),
        ..TunStatus::default()
    }
}

/// All states that the page must be able to show.
fn all() -> Vec<Option<Tun>> {
    let tun = |service: &str| Tun { service: service.into(), problem: "why".into(), ..Tun::default() };
    let mut out = vec![None, Some(tun("absent")), Some(tun("unknown")), Some(tun("new")), Some(tun("answers"))];
    let mut add = |owner: &str, state: &str, block: &str| {
        let status = TunStatus { state: state.into(), block: block.into(), ..running() };
        let commands = ["install", "take", "ssh_on", "ssh_off", "reset", "last_way", "new"];
        let command = |name: &str| TunCommand { name: name.into(), lines: vec!["sudo x".into()] };
        let commands = commands.into_iter().map(command).collect();
        out.push(Some(Tun { owner: owner.into(), commands, ..answers(status) }));
    };
    for state in ["stopped", "starting", "running", "waiting", "failed", "conflict", "new"] {
        for block in ["on", "off", "unknown"] {
            add("you", state, block);
        }
    }
    for owner in ["other", "none", "unknown", "new"] {
        add(owner, "running", "new");
    }
    out
}

/// The values of Go's constants with this beginning.
fn constants<'a>(go: &'a str, prefix: &str) -> Vec<&'a str> {
    let value = |line: &'a str| line.trim().strip_prefix(prefix)?.split_once("= \"")?.1.split('"').next();
    go.lines().filter_map(value).collect()
}

#[test]
fn every_state_limit_and_error_has_a_text() {
    let limits_go = constants(include_str!("../../../../../go/internal/tunservice/limits.go"), "Limit");
    let service = include_str!("../../../../../go/internal/tunservice/service.go");
    let states = constants(service, "State");
    assert!(limits_go.len() >= 17 && states.len() == 6, "{limits_go:?} {states:?}");
    // The codes that this page knows are the service's.
    assert_eq!(constants(service, "WarningExitLost"), ["exit_node_lost"]);
    assert_eq!(constants(service, "BlockOtherProgram"), ["other_program"]);
    let server = constants(include_str!("../../../../../go/internal/tunservice/server.go"), "Code");
    let mut errors: Vec<_> = server.iter().map(|code| format!("tun_{code}")).collect();
    errors.extend(["failed", "bad_request", "protocol_mismatch"].map(|code| format!("tun_{code}")));
    let mut layer = constants(include_str!("../../../../../go/internal/protocol/tun.go"), "Code");
    layer.extend(constants(include_str!("../../../../../go/internal/protocol/tunnode.go"), "Code"));
    errors.extend(layer.iter().filter(|code| **code != "tun_").map(|code| (*code).to_owned()));
    assert_eq!(errors.len(), 10, "{errors:?}");
    for language in ["en", "ru"] {
        let i18n = I18n::new(Some(language));
        for id in errors.iter().map(|code| format!("tun-error-{code}")) {
            assert!(i18n.has(&id), "{language}: {id}");
        }
        for state in &states {
            let tun = answers(TunStatus { state: (*state).into(), ..running() });
            assert_ne!(lines(&tun)[0].id, "tun-state-other", "{state}");
        }
        for os in SYSTEMS {
            let codes = limits_go.iter().map(|code| (*code).to_owned());
            let s = TunStatus { limits: codes.chain(["a new one".into()]).collect(), ..running() };
            let texts = limits(&i18n, os, &s);
            assert_eq!(texts.len(), limits_go.len() + 1);
            let other = |t: &String| t.contains("a new one") || limits_go.iter().any(|code| t.contains(code));
            assert_eq!(texts.iter().filter(|t| other(t)).count(), 1, "{texts:?}");
            assert!(texts.last().unwrap().contains("a new one"));
        }
    }
}

/// Only Linux has a kill switch, and even that one is not tested.
#[test]
fn promises_no_kill_switch() {
    for (language, file, partial, plain) in [
        ("en", include_str!("../../../../../i18n/en/tun.ftl"), "Partial protection (not", "Block (not tested)"),
        ("ru", include_str!("../../../../../i18n/ru/tun.ftl"), "Частичная защита (не", "Блокировка (не проверена)"),
    ] {
        let i18n = I18n::new(Some(language));
        let ids: Vec<_> = file.lines().filter(|l| l.starts_with("tun-")).filter_map(|l| l.split(" =").next()).collect();
        assert!(ids.len() > 80, "{ids:?}");
        for id in ids {
            for os in ["macos", "windows", "freebsd"] {
                let text = text(&i18n, os, id, &[]);
                assert!(!text.to_lowercase().contains("kill switch"), "{language}, {os}, {id}: {text}");
            }
        }
        let name = |os| text(&i18n, os, "tun-protection", &[]);
        assert!(name("linux").starts_with("Kill switch (") && name("macos").starts_with(partial));
        assert!(name("windows") == plain && name("freebsd") == plain);
    }
}

#[test]
fn unknown_is_never_off() {
    for (service, id) in [("absent", "tun-absent"), ("unknown", "tun-unknown"), ("new", "tun-unknown")] {
        let tun = Tun { service: service.into(), ..answers(running()) };
        assert_eq!(lines(&tun), [warn(id)], "the status counts only with an answer");
        assert!(!no_block(Some(&tun)) && !may_change(Some(&tun)));
    }
    assert!(!no_block(None) && !may_change(None));
    let no_status = Tun { status: None, ..answers(running()) };
    assert_eq!(lines(&no_status), [warn("tun-unknown")]);

    let with = |state: &str, value: &str| TunStatus { state: state.into(), block: value.into(), ..running() };
    for value in ["unknown", "", "new", "Off"] {
        let s = with("stopped", value);
        assert_eq!(block(&s), [warn("tun-block-unknown").with("block", value)]);
        let off = TunStatus { kill_switch: false, enabled: false, ..s };
        assert!(!no_block(Some(&answers(off))), "{value:?}");
    }
    for state in ["stopped", "starting", "waiting", "failed", "conflict", "new"] {
        assert_eq!(block(&with(state, "on")), [warn("tun-block-blocking")], "{state}");
    }
    let lan = TunStatus { block_lan: true, ..with("running", "on") };
    assert_eq!(block(&lan), [note("tun-block-on"), note("tun-block-lan")]);
    let off = with("running", "off");
    assert_eq!(block(&off), [note("tun-block-no-exit")]);
    assert_eq!(block(&TunStatus { on_failure: "direct".into(), ..off.clone() }), [warn("tun-block-direct")]);
    assert_eq!(block(&TunStatus { kill_switch: false, ..off.clone() }), [note("tun-block-off")]);

    // An exit node may be selected at any time, so this one is not certain.
    assert!(!no_block(Some(&answers(off.clone()))));
    assert!(no_block(Some(&answers(TunStatus { kill_switch: false, ..off.clone() }))));
    assert!(no_block(Some(&answers(TunStatus { enabled: false, ..off }))));
}

#[test]
fn shows_the_owner_and_what_was_wanted() {
    let ids = |tun: &Tun| lines(tun).iter().map(|l| l.id).collect::<Vec<_>>();
    for (owner, id, may) in [
        ("you", "tun-owner-you", true),
        ("other", "tun-owner-other", false),
        ("none", "tun-owner-none", false),
        ("unknown", "tun-owner-unknown", true), // the service decides
        ("", "tun-owner-unknown", true),
    ] {
        let tun = Tun { owner: owner.into(), ..answers(running()) };
        assert!(ids(&tun).contains(&id), "{owner}");
        assert_eq!(may_change(Some(&tun)), may, "{owner}");
    }
    let with = |enabled, state: &str| TunStatus { enabled, state: state.into(), ..running() };
    for (enabled, state, wanted, start) in [
        (true, "running", None, None),
        (true, "starting", None, None),
        (true, "failed", None, Some("tun-on-again")),
        (true, "conflict", None, Some("tun-on-again")),
        (true, "stopped", Some("tun-wanted-on"), Some("tun-on-again")),
        (false, "stopped", None, Some("tun-on")),
        (false, "failed", Some("tun-wanted-off"), Some("tun-on")),
    ] {
        let s = with(enabled, state);
        assert_eq!(start_button(&s), start, "{enabled} {state}");
        let shown = ids(&answers(s)).into_iter().find(|id| id.starts_with("tun-wanted"));
        assert_eq!(shown, wanted, "{enabled} {state}");
    }
    let s = TunStatus {
        problem: "a".into(),
        warning: "b".into(),
        block_note: "c".into(),
        owner_note: "d".into(),
        ..running()
    };
    assert_eq!(words(&s).collect::<Vec<_>>(), ["a", "b", "c", "d"]);
}

fn questions(fake: &Fake) -> usize {
    fake.calls.lock().unwrap().iter().filter(|c| matches!(c, Call::TunStatus {})).count()
}

/// The calls other than questions.
pub fn changes(fake: &Fake) -> Vec<Value> {
    let calls = fake.calls.lock().unwrap();
    let changes = calls.iter().filter(|c| !matches!(c, Call::TunStatus {} | Call::TunNode {}));
    changes.map(|c| to_value(c).unwrap()).collect()
}

#[test]
fn only_the_layer_allows_it() {
    let fake = Arc::new(Fake::default());
    let backend: Arc<dyn Backend> = fake.clone();
    assert!(!available(&backend));
    fake.capabilities.lock().unwrap().push("tun".into());
    assert!(!available(&backend));
    fake.capabilities.lock().unwrap().push("tun_preview".into());
    assert!(available(&backend));
}

#[test]
fn asks_every_few_seconds_and_keeps_no_state_as_certain() {
    let mut window = Window::new(vec![account(2)]);
    let mut poll = Poll::<Tun>::default();
    let mut frame = |window: &mut Window| {
        window.frame(vec![], &mut |ui, cx| poll.update(ui, cx, || Call::TunStatus {}, PAUSE));
        poll.value.is_some()
    };
    let answer = |window: &Window, result| window.fake.answers.lock().unwrap().push(result);
    let good = || Ok(to_value(answers(running())).unwrap());

    // While it is not drawn, nothing is asked.
    assert_eq!(questions(&window.fake), 0);
    answer(&window, good());
    assert!(frame(&mut window));
    (0..40).for_each(|_| assert!(frame(&mut window))); // 4 seconds
    assert_eq!(questions(&window.fake), 1);
    window.time += 2.0;

    // An error ends what was known, at once.
    answer(&window, Err(Error { reason_code: String::new(), code: "wrong_state".into(), message: "why".into() }));
    assert!(!frame(&mut window));
    assert_eq!(questions(&window.fake), 2);
    window.time += 6.0;
    answer(&window, Ok(json!({})));
    assert!(!frame(&mut window), "this is no answer");
    window.time += 6.0;
    answer(&window, good());
    assert!(frame(&mut window));
    assert_eq!(questions(&window.fake), 4);

    // In a hidden window nothing is asked, and the old answer ends.
    window.minimized = Some(true);
    window.time += 6.0;
    assert!(frame(&mut window));
    window.time += 6.0;
    assert!(!frame(&mut window));
    assert_eq!(questions(&window.fake), 4);

    // Without the layer too.
    window.minimized = None;
    answer(&window, good());
    assert!(frame(&mut window));
    window.fake.view.lock().unwrap().link = Link::Connecting;
    assert!(!frame(&mut window));
    assert_eq!(questions(&window.fake), 5);
}

/// An answer that was on its way before a change is not used, and neither
/// is one that came long ago.
#[test]
fn old_answers_do_not_count() {
    let good = || Ok(to_value(answers(running())).unwrap());
    let slot = |at| Some(Arc::new(Mutex::new(Some(Answer { result: good(), at }))));
    let mut screen = Screen { change: Some(Job::default()), ..Screen::default() };
    screen.poll = Poll { asked: slot(Instant::now()), next: 5.0, until: 10.0, ..Poll::default() };
    screen.finished();
    assert!(screen.poll.asked.is_some(), "the change still runs");
    let mut window = Window::new(vec![account(2)]);
    for failed in [false, true] {
        screen.poll = Poll { asked: slot(Instant::now()), next: 5.0, until: 10.0, ..Poll::default() };
        if failed {
            let e = Error { reason_code: String::new(), code: "tun_failed".into(), message: "why".into() };
            window.fake.answers.lock().unwrap().push(Err(e));
        }
        window.frame(vec![], &mut |ui, cx| screen.send(ui, cx, Call::TunOn {}));
        screen.finished();
        assert!(screen.poll.asked.is_none() && screen.poll.value.is_none() && screen.poll.next == 0.0);
        assert_eq!(screen.error.is_some(), failed);
    }
    // A success of another change does not hide the error.
    screen.change = None;
    let error = screen.error.take();
    window.frame(vec![], &mut |ui, cx| screen.send(ui, cx, Call::TunOff {}));
    screen.error = error;
    screen.finished();
    assert!(screen.error.is_some() && screen.off.is_none());

    let mut poll = Poll::<Tun> { asked: slot(Instant::now()), ..Poll::default() };
    poll.take(100.0, PAUSE);
    assert!(poll.value.is_some() && poll.until > 109.0 && poll.until <= 110.0);
    if let Some(long_ago) = Instant::now().checked_sub(Duration::from_secs(20)) {
        let mut poll = Poll::<Tun> { asked: slot(long_ago), ..Poll::default() };
        poll.take(100.0, PAUSE);
        assert!(poll.until < 100.0, "update() drops it at once");
    }
}

/// Whatever the state is and whatever else runs, "off" is there. It asks
/// first, unless there is certainly no block, and then sends only "off".
#[test]
fn off_is_always_possible() {
    let off = json!({"method": "tun.off", "params": {}});
    for tun in all() {
        let mut window = Window::new(vec![account(2)]);
        let mut screen = Screen { os: "linux", change: Some(Job::default()), ..Screen::default() };
        let button = if status(tun.as_ref()).is_some_and(blocking) { "tun-allow" } else { "tun-off" };
        let i18n = I18n::new(Some("en"));
        window.click(&i18n.t(button), &mut |ui, cx| screen.top_ui(ui, cx, tun.as_ref(), None));
        assert!(changes(&window.fake).is_empty() && screen.asking == Some(Ask::Off), "{tun:?}");
    }

    // The answer to the question.
    let i18n = I18n::new(Some("en"));
    for (button, sent) in [("tun-cancel", vec![]), ("tun-ask-off-confirm", vec![off.clone()])] {
        let mut window = Window::new(vec![account(2)]);
        let mut screen = Screen { asking: Some(Ask::Off), change: Some(Job::default()), ..Screen::default() };
        window.click(&i18n.t(button), &mut |ui, cx| screen.question(ui, cx, None, None));
        assert_eq!(changes(&window.fake), sent);
        assert_eq!(screen.asking, None);
    }

    // Without a block it needs no question. While it runs, it cannot be
    // sent again.
    let tun = answers(TunStatus { kill_switch: false, block: "off".into(), ..running() });
    let mut window = Window::new(vec![account(2)]);
    let mut screen = Screen::default();
    window.click(&i18n.t("tun-off"), &mut |ui, cx| screen.top_ui(ui, cx, Some(&tun), None));
    assert_eq!((changes(&window.fake), screen.asking), (vec![off.clone()], None));
    screen.off = Some(Job::default());
    window.click(&i18n.t("tun-off"), &mut |ui, cx| screen.top_ui(ui, cx, Some(&tun), None));
    assert_eq!(changes(&window.fake), [off]);
}

/// The choices that allow direct access are sent only after a yes, and
/// not if the state is not known by then or belongs to somebody else.
#[test]
fn direct_access_needs_a_yes() {
    let i18n = I18n::new(Some("en"));
    let yours = answers(running());
    let other = Tun { owner: "other".into(), ..yours.clone() };
    for (ask, params) in [
        (Ask::Unprotect, json!({"kill_switch": false})),
        (Ask::Direct, json!({"on_failure": "direct"})),
        (Ask::BeforeRoutes, json!({"before_routes": true})),
        (Ask::ControlLookup, json!({"control_lookup": true})),
    ] {
        let sent = vec![json!({"method": "tun.settings", "params": params})];
        for (tun, sent) in [(None, vec![]), (Some(&other), vec![]), (Some(&yours), sent)] {
            let mut window = Window::new(vec![account(2)]);
            let mut screen = Screen { asking: Some(ask), ..Screen::default() };
            let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.question(ui, cx, tun, None);
            window.settle(&mut draw);
            assert!(window.shows("real address"), "{:?}", window.texts());
            window.click(&i18n.t(ask.texts()[2]), &mut draw);
            assert_eq!(changes(&window.fake), sent, "{ask:?} {tun:?}");
        }
    }
    // The setting itself only asks.
    let mut window = Window::new(vec![account(2)]);
    let mut screen = Screen { os: "windows", ..Screen::default() };
    let direct = i18n.t("tun-failure-direct");
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.settings_ui(ui, cx, Some(&yours));
    window.click(&direct, &mut draw);
    assert!(changes(&window.fake).is_empty());
    assert_eq!(screen.asking, Some(Ask::Direct));
}

/// The switch is only there on a system that has the choice. On asks
/// first, off does not.
#[test]
fn the_choice_before_the_routes() {
    let i18n = I18n::new(Some("en"));
    let title = i18n.t("tun-routes");
    for (value, asking, sent) in [
        (Some(false), Some(Ask::BeforeRoutes), vec![]),
        (Some(true), None, vec![json!({"method": "tun.settings", "params": {"before_routes": false}})]),
    ] {
        let tun = answers(TunStatus { before_routes: value, ..running() });
        let mut window = Window::new(vec![account(2)]);
        let mut screen = Screen { os: "linux", ..Screen::default() };
        window.click(&title, &mut |ui, cx| screen.settings_ui(ui, cx, Some(&tun)));
        assert_eq!((changes(&window.fake), screen.asking), (sent, asking), "{value:?}");
    }
    for status in [running(), TunStatus { kill_switch: false, before_routes: Some(true), ..running() }] {
        let tun = answers(status);
        let mut window = Window::new(vec![account(2)]);
        let mut screen = Screen { os: "linux", ..Screen::default() };
        window.settle(&mut |ui, cx| screen.settings_ui(ui, cx, Some(&tun)));
        assert!(!window.shows(&title), "{tun:?}");
    }
}

/// The last resort is only there on a system that has it. On asks first,
/// off does not, and the service's words about the last try are shown.
#[test]
fn the_lookup_in_the_networks_dns() {
    let i18n = I18n::new(Some("en"));
    let title = i18n.t("tun-lookup");
    for (value, asking, sent) in [
        (Some(false), Some(Ask::ControlLookup), vec![]),
        (Some(true), None, vec![json!({"method": "tun.settings", "params": {"control_lookup": false}})]),
    ] {
        let tun = answers(TunStatus { control_lookup: value, lookup_note: "two networks".into(), ..running() });
        let mut window = Window::new(vec![account(2)]);
        let mut screen = Screen { os: "windows", ..Screen::default() };
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.settings_ui(ui, cx, Some(&tun));
        window.settle(&mut draw);
        assert!(window.shows("two networks"), "{:?}", window.texts());
        window.click(&title, &mut draw);
        assert_eq!((changes(&window.fake), screen.asking), (sent, asking), "{value:?}");
    }
    for status in [running(), TunStatus { kill_switch: false, control_lookup: Some(true), ..running() }] {
        let tun = answers(status);
        let mut window = Window::new(vec![account(2)]);
        let mut screen = Screen { os: "macos", ..Screen::default() };
        window.settle(&mut |ui, cx| screen.settings_ui(ui, cx, Some(&tun)));
        assert!(!window.shows(&title), "{tun:?}");
    }
}

/// Drawing alone changes nothing, in any state and on any system.
#[test]
fn drawing_changes_nothing() {
    for os in SYSTEMS {
        for tun in all() {
            let mut window = Window::new(vec![account(2)]);
            let mut screen = Screen { os, ..Screen::default() };
            let value = tun.as_ref().map_or(json!({}), |tun| to_value(tun).unwrap());
            let node = to_value(if os == "linux" { connected() } else { waiting("http://h.lan/a") }).unwrap();
            window.fake.answers.lock().unwrap().extend([Ok(value), Ok(node)]);
            window.frame(vec![], &mut |ui, cx| screen.ui(ui, cx));
            assert_eq!(screen.poll.value, tun);
            assert_eq!(screen.node.value.is_some(), may_ask(tun.as_ref()), "{tun:?}");
            for ask in std::iter::once(None).chain(Ask::ALL.map(Some)) {
                screen.asking = ask;
                (0..2).for_each(|_| window.frame(vec![], &mut |ui, cx| screen.ui(ui, cx)));
                if os != "linux" {
                    let texts = window.texts().concat().to_lowercase();
                    assert!(!texts.contains("kill switch"), "{os}: {texts}");
                }
            }
            assert!(changes(&window.fake).is_empty());
            assert!(questions(&window.fake) == 1 && window.copied.is_none());
        }
    }
}

/// On macOS the known leaks of pf are always in sight, never behind a click.
#[test]
fn macos_shows_its_known_leaks() {
    let i18n = I18n::new(Some("en"));
    for os in SYSTEMS {
        let mut window = Window::new(vec![account(2)]);
        let mut screen = Screen { os, ..Screen::default() };
        window.fake.answers.lock().unwrap().push(Ok(to_value(answers(running())).unwrap()));
        (0..2).for_each(|_| window.frame(vec![], &mut |ui, cx| screen.ui(ui, cx)));
        let shown = window.shows(&text(&i18n, os, "tun-mac-leaks-title", &[]));
        assert_eq!(shown, os == "macos", "{os}");
        assert_eq!(window.shows(&text(&i18n, os, "tun-mac-leaks", &[])), os == "macos", "{os}");
    }
}

/// Answers as told, and counts the questions.
struct Pretend {
    can: Result<(), String>,
    outcome: crate::confirm::Outcome,
    asked: Mutex<usize>,
}

impl crate::confirm::Confirmer for Pretend {
    fn available(&self) -> Result<(), String> {
        self.can.clone()
    }

    fn confirm(&self, _: &str) -> crate::confirm::Outcome {
        *self.asked.lock().unwrap() += 1;
        self.outcome.clone()
    }
}

/// The commands that install the service and hand TUN over are shown only
/// after the system has confirmed the user. A cancelled or failed one shows
/// nothing and says so. Where the system cannot ask, they are shown with a
/// note that says why.
#[test]
fn install_and_take_need_the_systems_yes() {
    use crate::confirm::{CANCELLED, FAILED, Guard, Outcome};
    let i18n = I18n::new(Some("en"));
    let line = "sudo install tailsocks-service";
    for (name, action) in [("install", Action::TunInstall), ("take", Action::TunTake)] {
        let tun = Tun {
            service: "absent".into(),
            owner: "none".into(),
            commands: vec![TunCommand { name: name.into(), lines: vec![line.into()] }],
            ..Tun::default()
        };
        assert_eq!(confirmed_first(name), Some(action));
        for (can, outcome, shown, code) in [
            (Ok(()), Outcome::Confirmed, true, ""),
            (Ok(()), Outcome::Cancelled, false, CANCELLED),
            (Ok(()), Outcome::Failed("no".into()), false, FAILED),
            (Err("no Touch ID here".to_owned()), Outcome::Cancelled, true, ""),
        ] {
            let pretend = Arc::new(Pretend { can: can.clone(), outcome: outcome.clone(), asked: Mutex::new(0) });
            let mut screen = Screen { os: "linux", guard: Some(Guard::new(pretend.clone())), ..Screen::default() };
            let mut window = Window::new(vec![account(2)]);
            let mut draw = |ui: &mut Ui, cx: &mut Cx| {
                let t = Tokens::new(cx.theme);
                screen.confirmed();
                screen.more_ui(ui, &t, cx, Some(&tun));
                screen.top_ui(ui, cx, Some(&tun), None);
            };
            window.frame(vec![], &mut draw);
            assert!(!window.shows(line), "{name}: before the yes");
            window.click(&i18n.t("tun-reveal"), &mut draw);
            for _ in 0..200 {
                window.frame(vec![], &mut draw);
                let refused = ["errors-confirm_cancelled", "errors-confirm_failed"].map(|id| i18n.t(id));
                if window.shows(line) || refused.iter().any(|text| window.shows(text)) {
                    break;
                }
                std::thread::sleep(Duration::from_millis(5));
            }
            (0..2).for_each(|_| window.frame(vec![], &mut draw));
            let at = format!("{name}, {outcome:?}, {can:?}");
            assert_eq!(window.shows(line), shown, "{at}");
            assert_eq!(*pretend.asked.lock().unwrap(), usize::from(can.is_ok()), "{at}");
            assert_eq!(screen.error.as_ref().map_or("", |e| e.code.as_str()), code, "{at}");
            let note = screen.guard.as_ref().unwrap().take_unable();
            assert_eq!(note.as_deref(), can.as_ref().err().map(String::as_str), "{at}");
            assert!(changes(&window.fake).is_empty() && window.copied.is_none(), "{at}");
        }
    }
}

/// Turning TUN on asks the system, like the other important actions.
#[test]
fn turning_tun_on_always_asks() {
    use crate::confirm::{Guard, Guarded, Outcome, needs};
    assert_eq!(needs(&Call::TunOn {}), Some(Action::TunOn));
    assert!(needs(&Call::TunOff {}).is_none() && needs(&Call::TunStatus {}).is_none());
    for (outcome, sent) in [(Outcome::Confirmed, 1), (Outcome::Cancelled, 0)] {
        let pretend = Arc::new(Pretend { can: Ok(()), outcome: outcome.clone(), asked: Mutex::new(0) });
        let fake = Arc::new(Fake::default());
        let guard = Guard::new(pretend.clone());
        let backend = Guarded { backend: fake.clone(), guard };
        let (sender, received) = std::sync::mpsc::channel();
        backend.call(Call::TunOn {}, Box::new(move |result| _ = sender.send(result)));
        let result = received.recv_timeout(Duration::from_secs(10)).expect("no answer");
        assert_eq!(result.is_err(), sent == 0, "{outcome:?}");
        assert_eq!(*pretend.asked.lock().unwrap(), 1, "{outcome:?}");
        let calls = fake.calls.lock().unwrap();
        assert_eq!(calls.iter().filter(|call| matches!(call, Call::TunOn {})).count(), sent, "{outcome:?}");
    }

    // Where the system cannot ask, it goes on, and the page says why once.
    let pretend = Arc::new(Pretend { can: Err("no way".into()), outcome: Outcome::Cancelled, asked: Mutex::new(0) });
    let (fake, guard) = (Arc::new(Fake::default()), Guard::new(pretend.clone()));
    let backend = Guarded { backend: fake.clone(), guard: guard.clone() };
    let (sender, received) = std::sync::mpsc::channel();
    backend.call(Call::TunOn {}, Box::new(move |result| _ = sender.send(result)));
    _ = received.recv_timeout(Duration::from_secs(10)).expect("no answer");
    assert_eq!(fake.calls.lock().unwrap().len(), 1);
    assert_eq!((guard.take_unable().as_deref(), guard.take_unable()), (Some("no way"), None));
}

#[test]
fn hev_states() {
    use super::hev::{hev_may_start, hev_state};
    use tailsocks_backend::protocol::TunHev;
    let h = |enabled: bool, state: &str, guard: &str| TunHev {
        enabled,
        state: state.into(),
        guard: guard.into(),
        ..TunHev::default()
    };
    assert_eq!(hev_state(&h(false, "stopped", "off")).1, "tun-hev-off");
    // Unknown is never "off".
    assert_eq!(hev_state(&h(false, "stopped", "unknown")).1, "tun-hev-guard-unknown");
    assert_eq!(hev_state(&h(true, "running", "on")).1, "tun-hev-running");
    assert_eq!(hev_state(&h(true, "running", "unknown")).1, "tun-hev-guard-unknown");
    assert_eq!(hev_state(&h(true, "waiting", "on")).1, "tun-hev-blocked");
    assert_eq!(hev_state(&h(true, "failed", "on")).1, "tun-hev-blocked");
    let with = |native: bool, hev: Option<TunHev>| answers(TunStatus { enabled: native, hev, ..running() });
    assert!(hev_may_start(Some(&with(false, Some(h(false, "stopped", "off"))))));
    assert!(!hev_may_start(Some(&with(true, Some(h(false, "stopped", "off"))))));
    assert!(!hev_may_start(Some(&with(false, None))), "a service without hev");
}
