//! A backup that was opened, what the user has chosen for each account, and
//! the restore of one. Nothing here changes anything before [`start`].

use std::collections::BTreeSet;
use std::path::{Path, PathBuf};
use std::sync::atomic::{AtomicU64, Ordering};
use std::sync::{Arc, Mutex};

use eframe::egui::Context;
use serde::de::DeserializeOwned;
use serde_json::{Map, Value};
use tailsocks_backend::protocol::backup::{
    BACKUP_NEEDS_PASSWORD, BACKUP_NEEDS_RUNNING, BackupAccount, BackupChange, BackupContents, BackupPresets,
    BackupPresetsImported, BackupRestore, BackupRestored,
};
use tailsocks_backend::{Backend, Call};

use super::super::apply::nothing_done;
use super::super::fields::{ACCOUNT, APP, Field, Kind, Risk, Sends, Values};
use super::super::file::{File, short};
use super::{ask, base64, failure, place, presets, read};
use crate::errors::Failure;

/// Has no `Debug` on purpose: it holds the password, which each restore of an
/// account in the file needs. It is dropped when the user closes the file, and
/// when all accounts in it are restored.
pub struct Opened {
    path: PathBuf,
    password: String,
    pub contents: BackupContents,
    /// What the user has allowed, by the plan. So it is never about another
    /// plan than the one that was shown.
    allowed: BTreeSet<(String, String)>,
    /// The accounts of the file that were restored.
    done: BTreeSet<usize>,
    /// The last restore that began here, see [`Restore::id`].
    started: u64,
}

/// Reads the file and asks the layer what is in it. `hash` is that of the file
/// that was shown before. It may take a while.
fn inspect(
    backend: &Arc<dyn Backend>,
    path: &Path,
    password: &str,
    targets: Vec<String>,
    hash: Option<&str>,
) -> Result<BackupContents, Failure> {
    let data = base64::encode(&place::read(path)?);
    let contents: BackupContents =
        read(ask(backend, Call::BackupInspect { data, password: password.to_owned(), targets })?)?;
    if hash.is_some_and(|hash| hash != contents.hash) {
        return Err(failure("backup_changed", "the file is another one now".into()));
    }
    app_settings(&contents.app)?;
    Ok(contents)
}

pub fn open(backend: &Arc<dyn Backend>, path: PathBuf, password: String) -> Result<Opened, Failure> {
    let contents = inspect(backend, &path, &password, Vec::new(), None)?;
    Ok(Opened { path, password, contents, allowed: BTreeSet::new(), done: BTreeSet::new(), started: 0 })
}

/// All of them, or the reason why this version cannot use the file. The layer
/// only knows their form.
fn app_settings(app: &Map<String, Value>) -> Result<Values, Failure> {
    let setting = |(key, value): (&String, &Value)| {
        let field = APP.iter().find(|field| field.key == key);
        let field = field.filter(|field| field.accepts(value));
        let wrong = || failure("backup_file", format!("the setting {:?} is not known here", short(key, 60)));
        Ok((field.ok_or_else(wrong)?, value.clone()))
    };
    app.iter().map(setting).collect()
}

impl Opened {
    /// The app's own settings, for the same page as an import.
    pub fn app(&self) -> Option<File> {
        let app = app_settings(&self.contents.app).ok().filter(|app| !app.is_empty())?;
        Some(File { version: self.contents.app_version.clone(), app, ..File::default() })
    }

    pub fn path(&self) -> &Path {
        &self.path
    }

    pub fn account(&self, n: usize) -> &BackupAccount {
        &self.contents.accounts[n]
    }

    pub fn is_done(&self, n: usize) -> bool {
        self.done.contains(&n)
    }

    /// Whether this restore began here. The same file may have been opened
    /// again since.
    pub fn has_started(&self, restore: &Restore) -> bool {
        self.started == restore.id
    }

    /// Returns whether nothing is left in the file that needs its password.
    pub fn set_done(&mut self, n: usize) -> bool {
        self.done.insert(n);
        let presets = self.presets_place();
        (0..presets).all(|n| self.is_done(n)) && (self.is_done(presets) || !self.has_presets_to_import())
    }

    pub(super) fn password(&self) -> &str {
        &self.password
    }

    pub(super) fn is_allowed_in(&self, plan: &str, key: &str) -> bool {
        self.allowed.contains(&(plan.to_owned(), key.to_owned()))
    }

    pub(super) fn allow_in(&mut self, plan: String, key: &str, yes: bool) {
        let entry = (plan, key.to_owned());
        if yes {
            self.allowed.insert(entry);
        } else {
            self.allowed.remove(&entry);
        }
    }

    /// The same file with this target, or with the same ones again. The old
    /// one stays until there is an answer.
    pub fn look_again(
        &self,
        backend: &Arc<dyn Backend>,
        target: Option<(usize, String)>,
    ) -> impl FnOnce() -> Result<Opened, Failure> + Send + 'static {
        let mut targets: Vec<String> = self.contents.accounts.iter().map(|account| account.target.clone()).collect();
        if let Some((n, target)) = target {
            targets[n] = target;
        }
        let (backend, path, password) = (backend.clone(), self.path.clone(), self.password.clone());
        let (hash, allowed, done) = (self.contents.hash.clone(), self.allowed.clone(), self.done.clone());
        let started = self.started;
        move || {
            let contents = inspect(&backend, &path, &password, targets, Some(&hash))?;
            Ok(Opened { path, password, contents, allowed, done, started })
        }
    }

    pub fn is_allowed(&self, n: usize, change: &BackupChange) -> bool {
        self.is_allowed_in(&self.account(n).plan, &change.key)
    }

    pub fn allow(&mut self, n: usize, key: &str, yes: bool) {
        self.allow_in(self.account(n).plan.clone(), key, yes);
    }

    pub fn choice(&self, n: usize) -> Choice {
        let account = self.account(n);
        let asked = account.changes.iter().filter(|change| is_asked(change));
        let (allow, keep): (Vec<_>, Vec<_>) = asked.partition(|change| self.is_allowed(n, change));
        let keys = |all: Vec<&BackupChange>| all.into_iter().map(|change| change.key.clone()).collect();
        Choice { plan: account.plan.clone(), allow: keys(allow), keep: keys(keep) }
    }
}

/// It is only changed with its own yes.
pub fn is_asked(change: &BackupChange) -> bool {
    change.weaker && change.blocked.is_empty()
}

/// What the question is about. If anything of it changes, it closes.
#[derive(Clone, Debug, PartialEq)]
pub struct Choice {
    plan: String,
    pub allow: Vec<String>,
    pub keep: Vec<String>,
}

impl Choice {
    /// There is no plan, so there is nothing to agree to.
    pub fn is_empty(&self) -> bool {
        self.plan.is_empty()
    }
}

#[derive(Clone, Debug, PartialEq)]
pub enum Outcome {
    Running,
    /// With what did not work after that.
    Done(String),
    /// Nothing was changed.
    Failed(Failure),
    /// It may be done or not.
    Unknown(Failure),
}

/// The restore of an account, or the import of the saved proxies. It has
/// neither the password nor the file.
#[derive(Clone, Debug, PartialEq)]
pub struct Restore {
    /// Never 0.
    pub id: u64,
    /// Or [`Opened::presets_place`].
    pub account: usize,
    /// How the account is called that was made or changed.
    pub name: String,
    pub is_new: bool,
    /// It is about the saved proxies and no account.
    pub presets: bool,
    pub outcome: Outcome,
}

/// The last restore, until the user has seen what became of it. It goes on
/// without its page and stays without a window.
#[derive(Clone, Default)]
pub struct Restores(Arc<Mutex<Option<Restore>>>);

impl Restores {
    pub fn last(&self) -> Option<Restore> {
        self.0.lock().unwrap().clone()
    }

    pub fn is_running(&self) -> bool {
        self.last().is_some_and(|restore| restore.outcome == Outcome::Running)
    }

    /// What is true now has to be looked at first.
    pub fn is_unknown(&self) -> bool {
        self.last().is_some_and(|restore| matches!(restore.outcome, Outcome::Unknown(_)))
    }

    /// The user has seen it.
    pub fn forget(&self) {
        let mut last = self.0.lock().unwrap();
        last.take_if(|restore| restore.outcome != Outcome::Running);
    }
}

/// Only after the user's yes to the question about this choice. The file is
/// read again, so the layer notices if it is another one now. `name` is how
/// the account is called.
pub fn start(
    backend: &Arc<dyn Backend>,
    restores: &Restores,
    ctx: &Context,
    opened: &mut Opened,
    n: usize,
    name: String,
    choice: Choice,
) {
    let account = opened.account(n);
    let call = BackupRestore {
        data: String::new(),
        password: opened.password.clone(),
        hash: opened.contents.hash.clone(),
        account: n,
        target: account.target.clone(),
        plan: choice.plan,
        allow: choice.allow,
        keep: choice.keep,
    };
    let is_new = account.target.is_empty();
    let restore = Restore { id: 0, account: n, name, is_new, presets: false, outcome: Outcome::Running };
    launch(backend, restores, ctx, opened, restore, move |backend, path| run(backend, path, call));
}

/// The same for the saved proxies, which are imported in one step.
pub fn start_presets(
    backend: &Arc<dyn Backend>,
    restores: &Restores,
    ctx: &Context,
    opened: &mut Opened,
    choice: presets::Choice,
) {
    let (call, account) = (choice.call(opened), opened.presets_place());
    let (name, outcome) = (String::new(), Outcome::Running);
    let restore = Restore { id: 0, account, name, is_new: false, presets: true, outcome };
    launch(backend, restores, ctx, opened, restore, move |backend, path| run_presets(backend, path, call));
}

fn launch(
    backend: &Arc<dyn Backend>,
    restores: &Restores,
    ctx: &Context,
    opened: &mut Opened,
    restore: Restore,
    run: impl FnOnce(&Arc<dyn Backend>, &Path) -> Outcome + Send + 'static,
) {
    static LAST: AtomicU64 = AtomicU64::new(0);
    opened.started = LAST.fetch_add(1, Ordering::Relaxed) + 1;
    *restores.0.lock().unwrap() = Some(Restore { id: opened.started, ..restore });
    let (backend, restores, ctx, path) = (backend.clone(), restores.clone(), ctx.clone(), opened.path.clone());
    std::thread::spawn(move || {
        let outcome = run(&backend, &path);
        if let Some(restore) = restores.0.lock().unwrap().as_mut() {
            restore.outcome = outcome;
        }
        ctx.request_repaint();
    });
}

fn run(backend: &Arc<dyn Backend>, path: &Path, call: BackupRestore) -> Outcome {
    let call = |data| Call::BackupRestore(BackupRestore { data, ..call });
    send(backend, path, call, |done: BackupRestored| done.warning)
}

fn run_presets(backend: &Arc<dyn Backend>, path: &Path, call: BackupPresets) -> Outcome {
    let call = |data| Call::BackupPresets(BackupPresets { data, ..call });
    send(backend, path, call, |done: BackupPresetsImported| done.warning)
}

/// `call` gets the file as it is now.
fn send<T: DeserializeOwned>(
    backend: &Arc<dyn Backend>,
    path: &Path,
    call: impl FnOnce(String) -> Call,
    warning: impl FnOnce(T) -> String,
) -> Outcome {
    let data = match place::read(path) {
        Ok(data) => base64::encode(&data),
        Err(e) => return Outcome::Failed(e),
    };
    match ask(backend, call(data)) {
        Ok(answer) => match read::<T>(answer) {
            Ok(done) => Outcome::Done(warning(done)),
            Err(e) => Outcome::Unknown(e.into()),
        },
        Err(e) if nothing_done(&e.code) || e.code.starts_with("backup_") => Outcome::Failed(e.into()),
        Err(e) => Outcome::Unknown(e.into()),
    }
}

const fn extra(key: &'static str, title: &'static str, opposite: bool, why: &'static str) -> Field {
    Field { key, title, kind: Kind::Flag, opposite, private: None, risk: Risk::Off, why, sends: Sends::Options }
}

/// What a backup has besides the settings of an export.
static EXTRA: [Field; 2] = [
    extra("proxy_password", "enc-proxy-password", false, "enc-risk-password"),
    extra("netmap_cache_off", "cache-use", true, "enc-risk-cache"),
];

/// How a change is shown. `None` is one that only a newer layer knows: then
/// its key and its values are shown as they are.
pub fn field(change: &BackupChange) -> Option<&'static Field> {
    let field = ACCOUNT.iter().chain(&EXTRA).find(|field| field.key == change.key)?;
    let fits = field.accepts(&change.new) && change.now.as_ref().is_none_or(|now| field.accepts(now));
    fits.then_some(field)
}

/// The message that says why a change is not made. `None` is a reason that
/// only a newer layer knows.
pub fn blocked(change: &BackupChange) -> Option<&'static str> {
    match change.blocked.as_str() {
        BACKUP_NEEDS_PASSWORD => Some("enc-needs-password"),
        BACKUP_NEEDS_RUNNING => Some("enc-needs-running"),
        "port" => Some("enc-needs-port"),
        _ => None,
    }
}

#[cfg(test)]
pub mod testing {
    use super::*;

    /// As if the layer had shown this.
    pub fn opened(path: PathBuf, contents: Value) -> Opened {
        let contents = serde_json::from_value(contents).unwrap();
        Opened {
            path,
            password: "marker".into(),
            contents,
            allowed: BTreeSet::new(),
            done: BTreeSet::new(),
            started: 0,
        }
    }
}

#[cfg(test)]
mod tests {
    use serde_json::{json, to_value};
    use tailsocks_backend::{Error, Fake};

    use super::*;
    use crate::i18n::I18n;

    fn contents(hash: &str, plan: &str) -> Value {
        json!({ "hash": hash, "app_version": "1", "app": { "theme": "dark" }, "accounts": [
            { "name": "Home", "plan": plan, "changes": [
                { "key": "strict", "now": false, "new": true },
                { "key": "open_socks", "now": false, "new": true, "weaker": true },
                { "key": "kill_switch", "now": true, "new": false, "weaker": true },
                { "key": "open_http", "now": false, "new": true, "weaker": true, "blocked": "needs_password" },
            ] },
            { "name": "Work", "plan": "w", "changes": [] },
        ] })
    }

    fn file(name: &str) -> PathBuf {
        let path = std::env::temp_dir().join(format!("tailsocks-restore-{name}-{}", std::process::id()));
        std::fs::write(&path, "file").unwrap();
        path
    }

    fn fake(answers: Vec<Result<Value, Error>>) -> (Arc<Fake>, Arc<dyn Backend>) {
        let fake = Arc::new(Fake { answers: Mutex::new(answers), ..Fake::default() });
        (fake.clone(), fake)
    }

    #[test]
    fn a_yes_is_only_for_its_plan() {
        let mut opened = testing::opened("f".into(), contents("h", "p1"));
        let choice = |allow: &[&str], keep: &[&str], plan: &str| Choice {
            plan: plan.into(),
            allow: allow.iter().map(|key| key.to_string()).collect(),
            keep: keep.iter().map(|key| key.to_string()).collect(),
        };
        assert_eq!(opened.choice(0), choice(&[], &["open_socks", "kill_switch"], "p1"));
        opened.allow(0, "open_socks", true);
        assert_eq!(opened.choice(0), choice(&["open_socks"], &["kill_switch"], "p1"));
        opened.contents = serde_json::from_value(contents("h", "p2")).unwrap();
        assert_eq!(opened.choice(0), choice(&[], &["open_socks", "kill_switch"], "p2"));
        assert!(!opened.set_done(1) && opened.is_done(1) && !opened.is_done(0) && opened.set_done(0));
    }

    #[test]
    fn a_file_that_was_replaced_is_refused() {
        let path = file("again");
        let (fake, backend) = fake(vec![Ok(contents("h", "p")), Ok(contents("h", "p2")), Ok(contents("other", "p"))]);
        let opened = open(&backend, path.clone(), "marker".into()).ok().unwrap();
        assert_eq!((opened.app().unwrap().app.len(), opened.account(0).plan.as_str()), (1, "p"));
        let next = opened.look_again(&backend, Some((1, "a2".into())))().ok().unwrap();
        assert_eq!(next.account(0).plan, "p2");
        let refused = next.look_again(&backend, None)().err().unwrap();
        assert!(refused.text.contains("another one"), "{refused:?}");
        let sent: Vec<_> = fake.calls.lock().unwrap().iter().map(|call| to_value(call).unwrap()).collect();
        assert_eq!(sent[1]["params"]["targets"], json!(["", "a2"]));
        std::fs::remove_file(&path).unwrap();
        assert!(opened.look_again(&backend, None)().is_err(), "it is gone");
        assert_eq!(fake.calls.lock().unwrap().len(), 3);
    }

    #[test]
    fn settings_of_the_app_that_are_not_known_refuse_the_whole_file() {
        let path = file("app");
        for app in [json!({ "theme": "dark", "later": true }), json!({ "theme": "purple" })] {
            let mut all = contents("h", "p");
            all["app"] = app;
            let (_, backend) = fake(vec![Ok(all)]);
            let refused = open(&backend, path.clone(), "marker".into()).err().unwrap();
            assert!(refused.text.contains("not known here"), "{refused:?}");
        }
        std::fs::remove_file(path).unwrap();
    }

    /// What is sent is the file as it is now, with what was shown.
    #[test]
    fn only_a_certain_answer_is_called_certain() {
        let path = file("run");
        let call = || BackupRestore {
            data: String::new(),
            password: "marker".into(),
            hash: "h".into(),
            account: 1,
            target: String::new(),
            plan: "p".into(),
            allow: vec!["open_socks".into()],
            keep: Vec::new(),
        };
        let error =
            |code: &str| Err(Error { reason_code: String::new(), code: code.into(), message: "the reason".into() });
        let done = Ok(json!({ "id": "a9", "warning": "later" }));
        std::fs::write(&path, "foo").unwrap();
        let (sent, backend) = fake(vec![done]);
        assert_eq!(run(&backend, &path, call()), Outcome::Done("later".into()));
        let params = json!({
            "data": "Zm9v", "password": "marker", "hash": "h", "account": 1, "plan": "p", "allow": ["open_socks"],
        });
        let sent = to_value(&sent.calls.lock().unwrap()[0]).unwrap();
        assert_eq!(sent, json!({ "method": "backup.restore", "params": params }));

        for code in ["backup_changed", "backup_password", "bad_request", "wrong_state", "not_found"] {
            let (_, backend) = fake(vec![error(code)]);
            assert!(matches!(run(&backend, &path, call()), Outcome::Failed(_)), "{code}");
        }
        for answer in [error("client"), error("failed"), error("new"), Ok(json!({}))] {
            let (_, backend) = fake(vec![answer.clone()]);
            assert!(matches!(run(&backend, &path, call()), Outcome::Unknown(_)), "{answer:?}");
        }
        std::fs::remove_file(&path).unwrap();
        let (sent, backend) = fake(Vec::new());
        assert!(matches!(run(&backend, &path, call()), Outcome::Failed(_)));
        assert!(sent.calls.lock().unwrap().is_empty(), "nothing is sent without the file");
    }

    /// Those of `fields` and `prefsFields` in the layer's plan.go.
    #[test]
    fn every_change_of_the_layer_has_its_texts() {
        let layer = include_str!("../../../../../go/internal/backup/plan.go");
        let keys: Vec<&str> = layer
            .split("var fields = []field{")
            .nth(1)
            .and_then(|rest| rest.split("const proxyPassword = ").next())
            .unwrap()
            .split("{\"")
            .skip(1)
            .map(|part| part.split('"').next().unwrap())
            .chain(["proxy_password"])
            .collect();
        assert_eq!(keys.len(), 27, "{keys:?}");
        let known = || ACCOUNT.iter().chain(&EXTRA);
        for key in keys {
            let field = known().find(|field| field.key == key).unwrap_or_else(|| panic!("{key} has no texts"));
            for i18n in ["en", "ru"].map(|language| I18n::new(Some(language))) {
                assert!(i18n.has(field.title) && (field.why.is_empty() || i18n.has(field.why)), "{key}");
            }
        }
        let change = |key: &str, new: Value| BackupChange { key: key.into(), new, ..BackupChange::default() };
        assert!(field(&change("strict", json!(true))).is_some());
        assert!(field(&change("strict", json!("new"))).is_none() && field(&change("later", json!(1))).is_none());
        assert!(blocked(&change("strict", json!(true))).is_none());
    }
}
