use std::sync::Mutex;

use serde_json::{Value, json};
use tailsocks_backend::protocol::Options;
use tailsocks_backend::{Account, Backend, Fake, Snapshot, View};

use super::*;
use crate::general::{General, Given};
use crate::i18n::I18n;
use crate::screens::nodes::testing::account;
use crate::screens::protection;
use crate::shell::Waker;
use crate::tray::Command;
use crate::ui::Page;

fn fake(accounts: Vec<Account>) -> Arc<Fake> {
    let snapshot = Arc::new(Snapshot { seq: 1, accounts, ..Snapshot::default() });
    Arc::new(Fake { view: Mutex::new(View { link: Link::Connected, snapshot }), ..Fake::default() })
}

fn shell(backend: Arc<Fake>) -> Shell {
    let backend: Arc<dyn Backend> = backend;
    Shell::new(backend, I18n::new(Some("en")), Waker::default(), None)
}

fn choose(shell: &Shell, kinds: &[Kind]) {
    shell.general.change(|s| s.quick_toggles = Chosen::default().with(kinds));
}

/// What a click sends to the layer, and what the window has to do.
fn clicked(shell: &mut Shell, backend: &Fake, click: Click) -> (Vec<Wish>, Vec<Value>) {
    shell.events.send(Event::Toggle(click));
    let wishes = shell.poll();
    let calls = std::mem::take(&mut *backend.calls.lock().unwrap());
    (wishes, calls.iter().map(|call| serde_json::to_value(call).unwrap()).collect())
}

fn refused(shell: &Shell) -> bool {
    shell.notices.iter().any(|notice| notice.is("quick-not-now"))
}

#[test]
fn a_click_sends_the_call_of_the_page() {
    let backend = fake(vec![account(0)]);
    let mut shell = shell(backend.clone());
    let tile = tile(&shell, Kind::KillSwitch).unwrap();
    let model::Press::Act(act) = tile.press else { panic!("{:?}", tile.press) };
    let (wishes, calls) = clicked(&mut shell, &backend, Click::Do(Kind::KillSwitch, act));
    // Exactly what the switch on the protection page sends.
    let a = account(0);
    let page = protection::options_call(&a, &Options { kill_switch: true, ..a.options.clone() }).unwrap();
    assert_eq!((wishes, calls), (vec![], vec![serde_json::to_value(page).unwrap()]));
    assert!(!refused(&shell));
    assert!(shell.toggles.running.is_empty(), "the answer has come");
}

#[test]
fn an_old_click_does_nothing_but_say_so() {
    let backend = fake(vec![account(0)]);
    let mut shell = shell(backend.clone());
    // The popover still showed the kill switch on, but it is off now.
    let off = Call::Options {
        id: "a1".into(),
        kill_switch: Some(false),
        kill_switch_dns: None,
        kill_switch_cgnat: None,
        control_port_80: None,
        kill_switch_search: None,
        taildrop_watch: None,
        lan_auth_delay_off: None,
        http_off: None,
    };
    let (wishes, calls) = clicked(&mut shell, &backend, Click::Do(Kind::KillSwitch, Act::Calls(vec![off])));
    assert_eq!((wishes, calls), (vec![Wish::Show(None)], vec![]));
    assert!(refused(&shell));
    // Nothing is done for a toggle that is not chosen either.
    choose(&shell, &[Kind::Pac]);
    let act = Act::Calls(vec![Call::DnsBridgeSet { on: Some(true), account: None, address: None, port: None }]);
    assert_eq!(clicked(&mut shell, &backend, Click::Do(Kind::DnsBridge, act)).1, Vec::<Value>::new());
}

#[test]
fn an_error_of_the_layer_stays_on_the_tile() {
    let backend = fake(vec![account(0)]);
    let error =
        tailsocks_backend::Error { reason_code: String::new(), code: "failed".into(), message: "disk full".into() };
    backend.answers.lock().unwrap().push(Err(error));
    let mut shell = shell(backend.clone());
    let model::Press::Act(act) = tile(&shell, Kind::KillSwitch).unwrap().press else { panic!() };
    clicked(&mut shell, &backend, Click::Do(Kind::KillSwitch, act.clone()));
    assert!(tile(&shell, Kind::KillSwitch).unwrap().error.unwrap().contains("disk full"));
    clicked(&mut shell, &backend, Click::Do(Kind::KillSwitch, act));
    assert_eq!(tile(&shell, Kind::KillSwitch).unwrap().error, None, "until the next change");
}

#[test]
fn the_exit_node_goes_through_the_tray_menu() {
    let backend = fake(vec![account(20)]);
    let mut shell = shell(backend.clone());
    let model::Press::Choose(choices) = tile(&shell, Kind::ExitNode).unwrap().press else { panic!() };
    let model::Press::Act(act) = choices[1].press.clone() else { panic!() };
    assert!(matches!(&act, Act::Menu(Command::ExitNode(id, node)) if id == "a1" && !node.is_empty()));
    let (wishes, calls) = clicked(&mut shell, &backend, Click::Do(Kind::ExitNode, act));
    assert!(wishes.is_empty());
    assert_eq!(calls[0]["method"], "account.set");
}

#[test]
fn send_file_opens_the_window_for_sending() {
    let backend = fake(vec![account(0)]);
    let mut shell = shell(backend.clone());
    assert_eq!(clicked(&mut shell, &backend, Click::Do(Kind::SendFile, Act::Send)), (vec![Wish::Send], vec![]));
}

#[test]
fn the_full_page_opens_with_its_account() {
    let backend = fake(vec![account(0)]);
    let mut shell = shell(backend.clone());
    let (wishes, calls) = clicked(&mut shell, &backend, Click::Open(Kind::KillSwitch));
    assert_eq!((wishes, calls), (vec![Wish::Show(Some((Page::Settings, "a1".into())))], vec![]));
    assert_eq!(shell.link, Some(Target::Setting("protection-kill-switch")));
    shell.link = None;
    let (wishes, _) = clicked(&mut shell, &backend, Click::Open(Kind::ExitNode));
    assert_eq!((wishes, shell.link), (vec![Wish::Show(Some((Page::ExitNodes, "a1".into())))], None));
    // A demo, as this pretended app is, shows the experiments: their page.
    choose(&shell, &[Kind::ByeDpi]);
    let (_, _) = clicked(&mut shell, &backend, Click::Open(Kind::ByeDpi));
    assert_eq!(shell.link, Some(Target::Setting("byedpi")));
    // Elsewhere an experiment that is off leads to its switch.
    let root = std::env::temp_dir().join(format!("tailsocks-toggles-open-{}", std::process::id()));
    std::fs::create_dir_all(&root).unwrap();
    let mut shell = Shell::new(backend.clone() as Arc<dyn Backend>, I18n::new(Some("en")), Waker::default(), None)
        .with(General::open(&root, true, false, Given::default()));
    choose(&shell, &[Kind::ByeDpi]);
    clicked(&mut shell, &backend, Click::Open(Kind::ByeDpi));
    assert_eq!(shell.link, Some(Target::Setting("exp-byedpi")));
    std::fs::remove_dir_all(&root).unwrap();
}

#[test]
fn it_asks_the_layer_only_while_the_popover_is_open() {
    let backend = fake(vec![account(0)]);
    let pac = tailsocks_backend::protocol::Pac { on: true, ..Default::default() };
    backend.answers.lock().unwrap().push(Ok(serde_json::to_value(pac).unwrap()));
    let mut shell = shell(backend.clone());
    choose(&shell, &[Kind::Pac]);
    refresh(&mut shell, true);
    assert!(backend.calls.lock().unwrap().is_empty(), "closed");

    opened(&mut shell);
    let calls = std::mem::take(&mut *backend.calls.lock().unwrap());
    assert_eq!(serde_json::to_value(&calls).unwrap(), json!([{"method": "account.pac", "params": {"id": "a1"}}]));
    assert_eq!(tile(&shell, Kind::Pac).unwrap().on, Some(true));
    refresh(&mut shell, false);
    assert!(backend.calls.lock().unwrap().is_empty(), "the snapshot is the same");

    shell.toggles.closed();
    assert_eq!(tile(&shell, Kind::Pac).unwrap().on, None, "what was asked is forgotten");
    refresh(&mut shell, true);
    assert!(backend.calls.lock().unwrap().is_empty());
}

#[test]
fn a_failed_question_is_unknown_and_not_off() {
    let backend = fake(vec![account(0)]);
    let error = tailsocks_backend::Error { reason_code: String::new(), code: "failed".into(), message: "no".into() };
    backend.answers.lock().unwrap().push(Err(error));
    let mut shell = shell(backend.clone());
    choose(&shell, &[Kind::Trusted]);
    opened(&mut shell);
    let tile = tile(&shell, Kind::Trusted).unwrap();
    assert_eq!((tile.on, tile.line.as_str()), (None, "no"));
    assert!(matches!(tile.press, model::Press::None(_)));
}

#[test]
fn edits_and_the_account_are_saved() {
    let root = std::env::temp_dir().join(format!("tailsocks-toggles-test-{}", std::process::id()));
    std::fs::create_dir_all(&root).unwrap();
    let open = || General::open(&root, true, false, Given::default());
    let backend = fake(vec![account(0)]);
    let mut shell = shell(backend.clone()).with(open());
    assert_eq!(chosen(&shell).kinds(), Kind::DEFAULTS, "a new app");
    clicked(&mut shell, &backend, Click::Edit(vec![Kind::Agents, Kind::KillSwitch]));
    clicked(&mut shell, &backend, Click::Scope("a1".into()));
    drop(shell);
    let again = open().settings().quick_toggles;
    assert_eq!((again.kinds(), again.account.as_str()), (vec![Kind::Agents, Kind::KillSwitch], "a1"));
    std::fs::remove_dir_all(&root).unwrap();
}
