use std::sync::mpsc::channel;
use std::sync::{Arc, Mutex};
use std::time::Duration;

use serde_json::Value;
use tailsocks_backend::protocol::admin::ProfileParams;
use tailsocks_backend::protocol::backup::{BackupPresets, BackupRestore};
use tailsocks_backend::{Backend, Call, Fake};

use super::*;

/// Answers as told, and counts the questions with the reasons.
struct Pretend {
    outcome: Outcome,
    asked: Mutex<Vec<String>>,
}

impl Confirmer for Pretend {
    fn available(&self) -> Result<(), String> {
        Ok(())
    }

    fn confirm(&self, reason: &str) -> Outcome {
        self.asked.lock().unwrap().push(reason.to_owned());
        self.outcome.clone()
    }
}

struct Setup {
    fake: Arc<Fake>,
    pretend: Arc<Pretend>,
    backend: Guarded,
}

fn setup(outcome: Outcome) -> Setup {
    let fake = Arc::new(Fake::default());
    let pretend = Arc::new(Pretend { outcome, asked: Mutex::default() });
    let guard = Guard::new(pretend.clone());
    guard.speak(&I18n::new(Some("en")));
    let backend = Guarded { backend: fake.clone(), guard };
    Setup { fake, pretend, backend }
}

/// The answer of a call, waiting for the thread of the confirmation.
fn answer(backend: &Guarded, call: Call) -> Result<Value, tailsocks_backend::Error> {
    let (sender, received) = channel();
    backend.call(call, Box::new(move |result| _ = sender.send(result)));
    received.recv_timeout(Duration::from_secs(10)).expect("no answer")
}

fn options(kill_switch: Option<bool>, dns: Option<bool>) -> Call {
    Call::Options {
        id: "a1".into(),
        kill_switch,
        kill_switch_dns: dns,
        kill_switch_cgnat: None,
        control_port_80: None,
        kill_switch_search: None,
        taildrop_watch: None,
        lan_auth_delay_off: None,
        http_off: None,
    }
}

fn kill_switch(on: bool) -> Call {
    options(Some(on), None)
}

fn tun(kill_switch: bool) -> Call {
    Call::TunSettings { kill_switch: Some(kill_switch), on_failure: None, before_routes: None, control_lookup: None }
}

fn sign() -> Call {
    Call::LockSign { id: "a1".into(), node: "n".into(), key: "k".into() }
}

fn apply() -> Call {
    Call::AdminApply { profile: "p".into(), plan: "x".into() }
}

fn restore(allow: &[&str]) -> Call {
    let allow = allow.iter().map(|s| s.to_string()).collect();
    let restore = BackupRestore {
        data: String::new(),
        password: String::new(),
        hash: String::new(),
        account: 0,
        target: String::new(),
        plan: String::new(),
        allow,
        keep: vec![],
    };
    Call::BackupRestore(restore)
}

fn admin_save(keep: Option<bool>) -> Call {
    Call::AdminSave(ProfileParams { keep_secret: keep, ..Default::default() })
}

fn token_create(level: &str) -> Call {
    Call::AgentsCreate { name: "n".into(), level: level.into(), accounts: vec![], lifetime: 0, allow: false }
}

fn token_change(level: Option<&str>) -> Call {
    Call::AgentsChange {
        id: "t".into(),
        rev: 1,
        name: Some("renamed".into()),
        level: level.map(str::to_owned),
        accounts: None,
        lifetime: None,
        allow: false,
    }
}

fn export() -> Call {
    Call::BackupCreate { password: String::new(), app: Default::default() }
}

fn presets() -> Call {
    Call::BackupPresets(BackupPresets {
        data: String::new(),
        password: String::new(),
        hash: String::new(),
        plan: String::new(),
        replace: vec![],
    })
}

/// Every call that must ask, with the reason of its dialog.
fn listed() -> Vec<(Call, &'static str)> {
    vec![
        (sign(), "confirm-reason-lock"),
        (apply(), "confirm-reason-admin"),
        (admin_save(Some(true)), "confirm-reason-store"),
        (kill_switch(false), "confirm-reason-kill"),
        (tun(false), "confirm-reason-kill"),
        (restore(&["kill_switch"]), "confirm-reason-kill"),
        (token_create("read"), "confirm-reason-token"),
        (token_create("full"), "confirm-reason-token"),
        (token_change(Some("normal")), "confirm-reason-token"),
        (export(), "confirm-reason-export"),
        (restore(&[]), "confirm-reason-import"),
        (presets(), "confirm-reason-import"),
    ]
}

/// The user's ordinary actions: nothing is asked.
fn ordinary() -> Vec<Call> {
    vec![
        kill_switch(true),
        options(None, None),
        options(None, Some(false)),
        tun(true),
        Call::Lock { id: "a1".into() },
        Call::AdminJournal {},
        admin_save(None),
        admin_save(Some(false)),
        token_change(None),
        token_change(Some("read")),
        Call::AgentsRevoke { id: "t".into() },
        Call::BackupInspect { data: String::new(), password: String::new(), targets: vec![] },
    ]
}

#[test]
fn only_the_important_calls_need_it() {
    assert_eq!(needs(&sign()), Some(Action::LockSign));
    assert_eq!(needs(&apply()), Some(Action::AdminApply));
    assert_eq!(needs(&admin_save(Some(true))), Some(Action::AdminStore));
    assert_eq!(needs(&kill_switch(false)), Some(Action::KillSwitchOff));
    assert_eq!(needs(&restore(&["kill_switch"])), Some(Action::KillSwitchOff));
    assert_eq!(needs(&tun(false)), Some(Action::KillSwitchOff));
    assert_eq!(needs(&token_create("read")), Some(Action::AgentToken));
    assert_eq!(needs(&token_change(Some("full"))), Some(Action::AgentToken));
    assert_eq!(needs(&export()), Some(Action::BackupExport));
    assert_eq!(needs(&restore(&["strict"])), Some(Action::BackupImport));
    assert_eq!(needs(&presets()), Some(Action::BackupImport));
    for (place, call) in ordinary().iter().enumerate() {
        assert_eq!(needs(call), None, "ordinary call number {place}");
    }
}

#[test]
fn every_listed_action_asks_and_an_ordinary_one_does_not() {
    let s = setup(Outcome::Confirmed);
    let i18n = I18n::new(Some("en"));
    let list = listed();
    for (call, reason) in &list {
        assert!(answer(&s.backend, call.clone()).is_ok());
        assert_eq!(s.pretend.asked.lock().unwrap().last(), Some(&i18n.t(reason)), "{reason}");
    }
    assert_eq!(s.fake.calls.lock().unwrap().len(), list.len());
    assert_eq!(s.pretend.asked.lock().unwrap().len(), list.len());
    for call in ordinary() {
        assert!(answer(&s.backend, call).is_ok());
    }
    assert_eq!(s.pretend.asked.lock().unwrap().len(), list.len(), "an ordinary call asked");
    assert_eq!(s.fake.calls.lock().unwrap().len(), list.len() + ordinary().len());
}

#[test]
fn a_cancelled_or_failed_confirmation_does_nothing_and_says_so() {
    for (outcome, code, message) in
        [(Outcome::Cancelled, CANCELLED, ""), (Outcome::Failed("no Touch ID".into()), FAILED, "no Touch ID")]
    {
        let s = setup(outcome);
        let list = listed();
        for (call, _) in &list {
            let e = answer(&s.backend, call.clone()).unwrap_err();
            assert_eq!((e.code.as_str(), e.message.as_str()), (code, message));
        }
        assert!(s.fake.calls.lock().unwrap().is_empty(), "something was sent");
        assert_eq!(s.pretend.asked.lock().unwrap().len(), list.len());
    }
}

#[test]
fn both_errors_have_a_text_in_every_language() {
    for language in ["en", "ru", "ja", "ko", "zh-CN", "zh-TW"] {
        let i18n = I18n::new(Some(language));
        for code in [CANCELLED, FAILED] {
            assert!(i18n.has(&format!("errors-{code}")), "{language}: {code}");
        }
        for action in Action::ALL {
            assert!(i18n.has(action.reason()), "{language}: {}", action.reason());
        }
    }
}

#[test]
fn the_other_methods_go_to_the_backend() {
    let s = setup(Outcome::Cancelled);
    s.backend.reconnect();
    assert_eq!(*s.fake.reconnects.lock().unwrap(), 1);
    assert!(!s.backend.can("x"));
}

struct Cannot;

impl Confirmer for Cannot {
    fn available(&self) -> Result<(), String> {
        Err("no way".into())
    }

    fn confirm(&self, _reason: &str) -> Outcome {
        panic!("nothing can be asked");
    }
}

#[test]
fn where_the_system_cannot_ask_the_action_goes_on_with_one_note_per_run() {
    let fake = Arc::new(Fake::default());
    let guard = Guard::new(Arc::new(Cannot));
    guard.speak(&I18n::new(Some("en")));
    let backend = Guarded { backend: fake.clone(), guard: guard.clone() };
    assert_eq!(guard.take_unable(), None);
    let list = listed();
    for (call, _) in &list {
        assert!(answer(&backend, call.clone()).is_ok());
    }
    assert_eq!(fake.calls.lock().unwrap().len(), list.len(), "an action was held back");
    assert_eq!(guard.take_unable().as_deref(), Some("no way"));
    // The note comes once per run, not once per action.
    assert!(answer(&backend, sign()).is_ok());
    assert_eq!(guard.take_unable(), None);
}

#[test]
fn the_old_setting_is_only_read() {
    let old: crate::general::store::Settings = serde_json::from_str(r#"{"confirm_actions": true}"#).unwrap();
    assert!(old.confirm_actions);
    let written = serde_json::to_value(&old).unwrap();
    assert!(written.get("confirm_actions").is_none(), "{written}");
}

#[test]
fn the_texts_of_the_new_actions_and_the_note_exist_in_every_language() {
    for language in ["en", "ru", "ja", "ko", "zh-CN", "zh-TW"] {
        assert!(I18n::new(Some(language)).has("confirm-no-os"), "{language}");
    }
}
fn elevate() -> Call {
    Call::ManagedElevate { id: "a1".into(), node: "nB".into(), seconds: 3600 }
}

fn names(fake: &Fake) -> Vec<String> {
    let calls = fake.calls.lock().unwrap();
    calls.iter().map(|call| serde_json::to_value(call).unwrap()["method"].as_str().unwrap().to_owned()).collect()
}

#[test]
fn owner_rights_for_a_guest_are_asked_and_only_they_are_refused_without_the_system() {
    assert_eq!(needs(&elevate()), Some(Action::ElevateGrant));
    // Refusing and ending need no question.
    for call in [
        Call::ManagedElevateNo { id: "a1".into(), node: "nB".into(), why: String::new() },
        Call::ManagedElevateEnd { id: "a1".into(), node: "nB".into() },
    ] {
        assert_eq!(needs(&call), None);
    }
    let s = setup(Outcome::Confirmed);
    assert!(answer(&s.backend, elevate()).is_ok());
    let i18n = I18n::new(Some("en"));
    assert_eq!(*s.pretend.asked.lock().unwrap(), [i18n.t("confirm-reason-elevate")]);
    assert_eq!(names(&s.fake), ["managed.elevate"]);
    // Ending the rights is not asked about.
    let end = Call::ManagedElevateEnd { id: "a1".into(), node: "nB".into() };
    assert!(answer(&s.backend, end).is_ok());
    assert_eq!(s.pretend.asked.lock().unwrap().len(), 1);
}

#[test]
fn owner_rights_are_not_given_when_the_system_does_not_confirm() {
    for (outcome, code, why) in
        [(Outcome::Cancelled, CANCELLED, "cancelled"), (Outcome::Failed("no Touch ID".into()), FAILED, "failed")]
    {
        let s = setup(outcome.clone());
        let e = answer(&s.backend, elevate()).unwrap_err();
        assert_eq!(e.code, code);
        // Only the refusal reaches the layer, with its reason.
        let calls: Vec<Value> =
            s.fake.calls.lock().unwrap().iter().map(|call| serde_json::to_value(call).unwrap()).collect();
        assert_eq!(calls.len(), 1, "{outcome:?}: {calls:?}");
        assert_eq!(calls[0]["method"], "managed.elevate_no");
        assert_eq!(calls[0]["params"]["why"], why);
    }
}

#[test]
fn owner_rights_are_refused_where_the_system_cannot_ask() {
    let fake = Arc::new(Fake::default());
    let guard = Guard::new(Arc::new(Cannot));
    guard.speak(&I18n::new(Some("en")));
    let backend = Guarded { backend: fake.clone(), guard };
    let e = answer(&backend, elevate()).unwrap_err();
    assert_eq!((e.code.as_str(), e.message.as_str()), (FAILED, "no way"));
    assert_eq!(names(&fake), ["managed.elevate_no"]);
    // The other actions go on there, with a note.
    assert!(answer(&backend, kill_switch(false)).is_ok());
    assert_eq!(names(&fake), ["managed.elevate_no", "account.options"]);
}
