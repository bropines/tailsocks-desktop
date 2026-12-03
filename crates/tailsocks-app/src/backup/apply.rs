//! Makes the changes that the user has chosen, one call after the other. It
//! goes on while its page is not shown, and [`Results`] stay without a window.

use std::collections::VecDeque;
use std::sync::{Arc, Mutex};

use eframe::egui::{Context, ViewportCommand, ViewportId};
use serde_json::Value;
use tailsocks_backend::{Backend, Error};

use super::fields::{self, Field, Sends};
use super::plan::{self, Change, Step};
use crate::errors::Failure;
use crate::general::General;
use crate::general::store::NotSaved;
use crate::home::layout::HomeView;

#[derive(Clone, Debug, PartialEq)]
pub enum Outcome {
    Waiting,
    /// The layer, or the file of the app's settings, has it.
    Saved,
    Failed(Failure),
    /// It may be done or not, see [`nothing_done`].
    Unknown(Failure),
    /// Something before it did not work.
    NotTried,
    /// It only lasts until the app quits.
    NotSaved(NotSaved),
}

/// Of the app or of one account.
#[derive(Clone)]
pub struct Part {
    /// The ID and the name of the account. `None` is the app.
    pub account: Option<(String, String)>,
    pub items: Vec<(&'static Field, Outcome)>,
    pub running: bool,
}

impl Part {
    fn new(account: Option<(String, String)>, changes: &[Change]) -> Part {
        let items = changes.iter().map(|change| (change.field, Outcome::Waiting)).collect();
        Part { account, items, running: true }
    }

    pub fn id(&self) -> Option<&str> {
        self.account.as_ref().map(|(id, _)| id.as_str())
    }

    fn set(&mut self, keys: &[&str], outcome: &Outcome) {
        let found = self.items.iter_mut().filter(|(field, _)| keys.contains(&field.key));
        found.for_each(|(_, now)| now.clone_from(outcome));
    }

    pub fn saved(&self) -> usize {
        self.items.iter().filter(|(_, outcome)| *outcome == Outcome::Saved).count()
    }

    pub fn is_unknown(&self) -> bool {
        self.items.iter().any(|(_, outcome)| matches!(outcome, Outcome::Unknown(_)))
    }
}

/// What became of the last import of each part, until the user has seen it.
#[derive(Clone, Default)]
pub struct Results(Arc<Mutex<Vec<Part>>>);

impl Results {
    pub fn all(&self) -> Vec<Part> {
        self.0.lock().unwrap().clone()
    }

    /// Only one part is changed at a time.
    pub fn is_running(&self) -> bool {
        self.0.lock().unwrap().iter().any(|part| part.running)
    }

    /// What is true now has to be looked at first.
    pub fn is_unknown(&self, account: Option<&str>) -> bool {
        self.0.lock().unwrap().iter().any(|part| part.id() == account && part.is_unknown())
    }

    /// The user has seen it.
    pub fn forget(&self, account: Option<&str>) {
        self.0.lock().unwrap().retain(|part| part.running || part.id() != account);
    }

    fn add(&self, part: Part) {
        let mut all = self.0.lock().unwrap();
        all.retain(|old| old.id() != part.id());
        all.push(part);
    }

    fn change(&self, account: Option<&str>, f: impl FnOnce(&mut Part)) {
        if let Some(part) = self.0.lock().unwrap().iter_mut().find(|part| part.id() == account) {
            f(part);
        }
    }
}

/// Changes the app's own settings, as their page does. `accounts` are the IDs
/// of all that there are.
pub fn app(general: &General, ctx: &Context, accounts: &[&str], changes: &[Change]) {
    let new = |key: &str| changes.iter().find(|change| change.field.key == key).map(|change| &change.new);
    general.change(|settings| {
        let Ok(mut all) = serde_json::to_value(&*settings) else { return };
        for change in changes {
            if let Sends::App(path) = change.field.sends
                && let Some(value) = all.pointer_mut(path)
            {
                value.clone_from(&change.new);
            }
        }
        if let Ok(all) = serde_json::from_value(all) {
            *settings = all;
        }
    });
    let settings = general.settings();
    // These also end what the command line has chosen.
    if new("language").is_some() {
        general.choose_language(settings.language);
    }
    if new("theme").is_some() {
        general.choose_theme(settings.theme);
    }
    if let Some(view) = new("home_view").and_then(Value::as_str).and_then(HomeView::from_id) {
        general.choose_home_view(view);
    }
    for change in changes {
        if let (Sends::Layout(view), Some(text)) = (change.field.sends, change.new.as_str()) {
            general.import_home(view, text, accounts); // whether it did is looked at below
        }
    }
    if new("update_betas").is_some() {
        general.updates.lock().unwrap().forget();
    }
    if new("icon").is_some() {
        let picture = Some(Arc::new(settings.icon.picture()));
        ctx.send_viewport_cmd_to(ViewportId::ROOT, ViewportCommand::Icon(picture));
    }
    let not_saved = general.store().not_saved().cloned();
    let now = fields::of_app(general);
    let mut part = Part::new(None, changes);
    for (change, (field, outcome)) in changes.iter().zip(&mut part.items) {
        let has = now.iter().any(|(known, value)| known.key == field.key && *value == change.new);
        *outcome = match &not_saved {
            _ if !has => Outcome::Failed(Failure::from(field.key.to_owned())),
            Some(why) => Outcome::NotSaved(why.clone()),
            None => Outcome::Saved,
        };
    }
    part.running = false;
    general.imported.add(part);
}

/// Changes an account, with the calls of the settings page. After a call that
/// did not work, or whose result is not known, the others are not sent.
pub fn account(
    backend: &Arc<dyn Backend>,
    results: &Results,
    ctx: &Context,
    (id, name): (&str, &str),
    changes: &[Change],
) {
    results.add(Part::new(Some((id.to_owned(), name.to_owned())), changes));
    let steps = plan::steps(id, changes).into();
    next(backend.clone(), results.clone(), ctx.clone(), id.to_owned(), steps);
}

/// Whether an error with this code proves that the call changed nothing. In
/// the layer that is so for each call of an import:
/// - "bad_request" comes from the checks before anything is recorded. Of
///   `SetControl` it only comes if that has put the old options back.
/// - "not_found" comes from the search for the account, or instead of the
///   recording itself.
/// - "wrong_state" is only for tailscaled's own settings, before `EditPrefs`.
///   What stops an account or writes its rules never says it.
/// - "protocol_mismatch" is the answer to hello, so the call was never sent.
///
/// "failed" proves nothing. `SetOptions`, which the options, the proxy with
/// DNS and the networks use, can fail to stop tailscaled after it has recorded
/// them, and an old password may be left. `SetSettings` says so of rules that
/// not every tailscaled has yet, and `EditPrefs` of an answer that is late.
/// "client" means that the connection or the answer is lost, and nobody knows
/// what a new code means.
pub fn nothing_done(code: &str) -> bool {
    // A confirmation that was cancelled or failed has sent nothing.
    matches!(code, "bad_request" | "not_found" | "wrong_state" | "protocol_mismatch")
        || matches!(code, crate::confirm::CANCELLED | crate::confirm::FAILED)
}

fn next(backend: Arc<dyn Backend>, results: Results, ctx: Context, id: String, mut steps: VecDeque<Step>) {
    let Some((call, keys)) = steps.pop_front() else {
        results.change(Some(&id), |part| part.running = false);
        return ctx.request_repaint();
    };
    let again = backend.clone();
    let reply = move |result: Result<Value, Error>| {
        let outcome = match result {
            Ok(_) => Outcome::Saved,
            Err(e) if nothing_done(&e.code) => Outcome::Failed(e.into()),
            Err(e) => Outcome::Unknown(e.into()),
        };
        results.change(Some(&id), |part| {
            part.set(&keys, &outcome);
            if outcome != Outcome::Saved {
                steps.drain(..).for_each(|(_, keys)| part.set(&keys, &Outcome::NotTried));
            }
        });
        if outcome != Outcome::Saved {
            steps.clear(); // also if nobody can see the result
        }
        ctx.request_repaint();
        next(again, results, ctx, id, steps);
    };
    backend.call(call, Box::new(reply));
}

#[cfg(test)]
mod tests {
    use serde_json::{json, to_value};
    use tailsocks_backend::Fake;

    use super::super::testing::{NOTHING, account as home, field, general};
    use super::*;
    use crate::home::layout::portable::Here;

    fn changes(all: &[(&str, Value)]) -> Vec<Change> {
        let values = all.iter().map(|(key, value)| (field(key), value.clone())).collect();
        plan::of_account(&values, &home("a1", "Home"), |_| true)
    }

    fn outcomes(results: &Results) -> Vec<(&'static str, Outcome)> {
        let items = results.all().into_iter().flat_map(|part| part.items);
        items.map(|(field, outcome)| (field.key, outcome)).collect()
    }

    fn error(code: &str) -> Error {
        Error { reason_code: String::new(), code: code.into(), message: "the reason".into() }
    }

    /// Each after the other, and nothing after one that did not work.
    #[test]
    fn stops_at_the_first_call_that_is_not_certain_to_have_worked() {
        let changes = changes(&[
            ("strict", json!(true)),
            ("open_socks", json!(true)),
            ("open_http", json!(true)),
            ("taildrop_watch", json!(true)),
            ("control_proxy", json!("none")),
        ]);
        let run = |answer: Result<Value, Error>| {
            let fake = Arc::new(Fake { answers: Mutex::new(vec![Ok(json!({})), answer]), ..Fake::default() });
            let backend: Arc<dyn Backend> = fake.clone();
            let results = Results::default();
            account(&backend, &results, &Context::default(), ("a1", "Home"), &changes);
            assert!(!results.is_running());
            let sent: Vec<_> = fake.calls.lock().unwrap().iter().map(|call| to_value(call).unwrap()).collect();
            (results, sent)
        };
        let (results, sent) = run(Ok(json!({})));
        let methods: Vec<_> = sent.iter().map(|call| call["method"].as_str().unwrap()).collect();
        assert_eq!(methods, ["account.settings", "account.settings", "account.options", "account.control"]);
        assert!(outcomes(&results).iter().all(|(_, outcome)| *outcome == Outcome::Saved));

        // "failed" can come after the layer has recorded the change.
        let certain = ["bad_request", "not_found", "wrong_state", "protocol_mismatch"].map(|code| (code, false));
        let others = ["failed", "client", "something_new", ""].map(|code| (code, true));
        for (code, unknown) in certain.into_iter().chain(others) {
            let (results, sent) = run(Err(error(code)));
            assert_eq!(sent.len(), 2, "{code}");
            let failure = Failure::from(error(code));
            let wrong = if unknown { Outcome::Unknown(failure) } else { Outcome::Failed(failure) };
            let found = outcomes(&results);
            let of = |key: &str| &found.iter().find(|(known, _)| *known == key).unwrap().1;
            assert_eq!((of("strict"), of("open_socks"), of("open_http")), (&Outcome::Saved, &wrong, &wrong));
            assert_eq!((of("taildrop_watch"), of("control_proxy")), (&Outcome::NotTried, &Outcome::NotTried));
            assert_eq!((results.is_unknown(Some("a1")), results.is_unknown(None)), (unknown, false));
            results.forget(Some("a1"));
            assert!(outcomes(&results).is_empty());
        }
    }

    /// It is not lost, and nothing else is changed meanwhile.
    #[test]
    fn a_running_import_cannot_be_forgotten() {
        let results = Results::default();
        results.add(Part::new(Some(("a1".into(), "Home".into())), &changes(&[("strict", json!(true))])));
        results.forget(Some("a1"));
        assert!(results.is_running());
        assert_eq!(outcomes(&results), [("strict", Outcome::Waiting)]);
    }

    #[test]
    fn changes_every_setting_of_the_app() {
        let (general, here) = (general(), Here { accounts: &["0a1b2c3d4e5f"], ..NOTHING });
        let new = |field: &Field, now: &Value| match field.kind {
            fields::Kind::Layout(HomeView::Accounts) => json!("columns=2;tiles=files;shared=apps,settings"),
            fields::Kind::Layout(HomeView::All) => json!("columns=0;tiles=files@,settings+"),
            fields::Kind::Layout(_) => json!("columns=1;tiles=files,settings,radar;known=files"),
            fields::Kind::Flag => json!(now == &json!(false)),
            fields::Kind::Scale => json!(120),
            fields::Kind::Word(words) => {
                json!(words.iter().find(|(word, _)| *now != json!(word)).expect("there are several").0)
            }
            _ => panic!("{} is another kind", field.key),
        };
        let values: fields::Values =
            fields::of_app(&general).into_iter().map(|(field, now)| (field, new(field, &now))).collect();
        assert_eq!(values.len(), fields::APP.len());
        let seen = general.settings().seen;
        app(&general, &Context::default(), here.accounts, &plan::of_app(&values, &general, &here));
        assert!(plan::of_app(&values, &general, &here).is_empty());
        let found = outcomes(&general.imported);
        assert_eq!(found.len(), values.len());
        assert!(found.iter().all(|(_, outcome)| *outcome == Outcome::Saved), "{found:?}");
        let settings = general.settings();
        assert!(!settings.notifications.on && settings.seen == seen, "they are not in a file");
    }

    /// For example while another app has the same folder.
    #[test]
    fn says_if_the_app_could_not_save() {
        let root = std::env::temp_dir().join(format!("tailsocks-import-{}", std::process::id()));
        std::fs::create_dir_all(&root).unwrap();
        let general = General::open(&root, false, false, Default::default());
        let values = vec![(field("show_news"), json!(false))];
        app(&general, &Context::default(), &[], &plan::of_app(&values, &general, &NOTHING));
        assert_eq!(outcomes(&general.imported), [("show_news", Outcome::NotSaved(NotSaved::NotFirst))]);
        std::fs::remove_dir_all(root).unwrap();
    }
}
