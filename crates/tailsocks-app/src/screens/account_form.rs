//! What the accounts page and the first start share: the form for a new
//! account and the calls that were sent.

use std::collections::BTreeMap;
use std::sync::{Arc, Mutex, MutexGuard};

use eframe::egui::{self, Context, Id, TextEdit, Ui};
use serde_json::Value;
use tailsocks_backend::protocol::FirstWay;
use tailsocks_backend::{Account, Backend, Call, Link};

use self::bypass::Bypass;
use super::control::{Proxy, forget_undo};
use super::presets::Presets;
use crate::design::{Tokens, Tone, parts};
use crate::errors::Failure;
use crate::ui::{Cx, Page};

mod bypass;

/// The place of the calls that add an account: it has no ID yet.
const NEW: &str = "";

/// The calls of each account. They are kept in egui's memory and not in a
/// screen, because adding the first account or removing the last one changes
/// the screen while they run.
#[derive(Clone, Default)]
pub struct Jobs(Arc<Mutex<State>>);

#[derive(Default)]
struct State {
    /// By the account's ID.
    jobs: BTreeMap<String, Job>,
    added: Option<String>,
}

#[derive(Clone, Default, Debug, PartialEq)]
pub struct Job {
    /// The account's name, for an error that is left when it is gone.
    name: String,
    pub running: bool,
    /// Why the last call failed, or empty.
    pub error: Failure,
}

/// The account that the form describes. It has no `Debug`: it may hold a
/// password.
struct NewAccount {
    name: String,
    control_url: String,
    /// Without one it uses the system's proxy.
    way: Option<FirstWay>,
}

impl Jobs {
    pub fn of(ctx: &Context) -> Jobs {
        ctx.data_mut(|d| d.get_temp_mut_or_default::<Jobs>(Id::unique("account jobs")).clone())
    }

    fn lock(&self) -> MutexGuard<'_, State> {
        self.0.lock().unwrap()
    }

    pub fn get(&self, id: &str) -> Job {
        self.lock().jobs.get(id).cloned().unwrap_or_default()
    }

    pub fn send(&self, backend: &Arc<dyn Backend>, ctx: &Context, account: &Account, call: Call) {
        self.run(backend, ctx, &account.id, &account.name, call, |answer| answer.map(drop));
    }

    /// Adds an account together with its way to the control server, and then
    /// starts it. One call records both, or nothing. So there is never an
    /// account that could go past what the user wants, also if the app or the
    /// layer ends in between. The answer sends the next call, not a screen, so
    /// it does not depend on what is shown then. `unclear` comes before why
    /// the answer cannot be read.
    fn add(&self, backend: &Arc<dyn Backend>, ctx: &Context, new: NewAccount, unclear: String) {
        let NewAccount { name, control_url, way } = new;
        let call = Call::Add { name: name.clone(), control_url, way };
        let (jobs, next, repaint) = (self.clone(), backend.clone(), ctx.clone());
        self.run(backend, ctx, NEW, &name, call, move |answer| {
            let account: Account =
                serde_json::from_value(answer?).map_err(|e| Failure::from(format!("{unclear} {e}")))?;
            jobs.lock().added = Some(account.id.clone());
            jobs.send(&next, &repaint, &account, Call::Start { id: account.id.clone() });
            Ok(())
        });
    }

    fn run(
        &self,
        backend: &Arc<dyn Backend>,
        ctx: &Context,
        id: &str,
        name: &str,
        call: Call,
        then: impl FnOnce(Result<Value, Failure>) -> Result<(), Failure> + Send + 'static,
    ) {
        let mut job = Job { name: name.into(), running: true, error: Failure::default() };
        self.lock().jobs.insert(id.into(), job.clone());
        let (jobs, ctx, id) = (self.clone(), ctx.clone(), id.to_owned());
        backend.call(
            call,
            Box::new(move |answer| {
                job.error = then(answer.map_err(Failure::from)).err().unwrap_or_default();
                job.running = false;
                jobs.lock().jobs.insert(id, job);
                ctx.request_repaint();
            }),
        );
    }

    /// The new account, once, when the layer shows it.
    pub fn take_added(&self, accounts: &[Account]) -> Option<String> {
        self.lock().added.take_if(|id| accounts.iter().any(|a| a.id == *id))
    }

    /// Forgets the calls of accounts that are gone, but returns their errors:
    /// one may say that the keys could not be deleted.
    fn left(&self, accounts: &[Account]) -> Vec<(String, Job)> {
        let gone = |id: &str| id != NEW && !accounts.iter().any(|a| a.id == id);
        let mut state = self.lock();
        state.jobs.retain(|id, job| job.running || !job.error.is_empty() || !gone(id));
        state.jobs.iter().filter(|(id, job)| !job.running && gone(id)).map(|(i, j)| (i.clone(), j.clone())).collect()
    }

    /// Shows the errors of accounts that are gone.
    pub fn show_left(&self, ui: &mut Ui, cx: &Cx) {
        let t = Tokens::new(cx.theme);
        for (id, job) in self.left(&cx.view.snapshot.accounts) {
            parts::notice(ui, &t, Tone::Bad, &job.name, |ui| {
                job.error.show(ui, cx);
                if ui.add(parts::button(&t, &cx.t("accounts-close"), false)).clicked() {
                    self.lock().jobs.remove(&id);
                }
            });
        }
    }
}

#[derive(Clone, Copy, Debug, PartialEq)]
enum Server {
    Tailscale,
    Own,
}

#[derive(Default)]
pub struct Form {
    name: String,
    /// Only the user chooses it.
    server: Option<Server>,
    control_url: String,
    /// Otherwise nothing of the next two is used, and it is the system's.
    choose_proxy: bool,
    /// A preset's ID. `None` is `proxy`.
    preset: Option<String>,
    proxy: Proxy,
    /// Instead of a proxy.
    bypass: Bypass,
    /// The last call took a password, which is not kept here.
    had_password: bool,
    sent: bool,
}

/// The name of something below it, with more about it behind its "i".
fn labelled(ui: &mut Ui, t: &Tokens, cx: &Cx, name: &str, about: &[&str]) {
    let (name, about) = (cx.t(name), about.iter().map(|id| cx.t(id)).collect::<Vec<_>>().join("\n"));
    ui.horizontal(|ui| {
        ui.label(&name);
        parts::info(ui, t, cx.i18n, &name, &about);
    });
}

fn password_field() -> Id {
    Id::unique("password of a new account's proxy")
}

impl Form {
    pub fn named(name: String) -> Form {
        Form { name, ..Form::default() }
    }

    /// For this control server of one's own. It is only filled in.
    pub fn use_server(&mut self, url: String) {
        (self.server, self.control_url) = (Some(Server::Own), url);
    }

    /// The last call from this form has succeeded.
    pub fn done(&self, ctx: &Context) -> bool {
        let job = Jobs::of(ctx).get(NEW);
        self.sent && !job.running && job.error.is_empty()
    }

    /// The name and the control server, if everything is complete.
    fn values(&self) -> Option<(&str, &str)> {
        let url = match self.server? {
            Server::Tailscale => "",
            Server::Own => Some(self.control_url.trim()).filter(|url| !url.is_empty())?,
        };
        let proxy = !self.choose_proxy || self.preset.is_some() || self.proxy.complete();
        let name = self.name.trim();
        (proxy && self.bypass.complete() && !name.is_empty()).then_some((name, url))
    }

    /// Takes the password out of the form, also if it is not used.
    fn take(&mut self, ctx: &Context) -> Option<NewAccount> {
        let (name, url) = self.values()?;
        let (name, control_url) = (name.to_owned(), url.to_owned());
        let entered = self.proxy.take(ctx, password_field());
        let way = match &self.preset {
            _ if self.bypass.chosen => Some(FirstWay { byedpi: true, ..FirstWay::default() }),
            _ if !self.choose_proxy => None,
            Some(preset) => Some(FirstWay { preset: preset.clone(), ..FirstWay::default() }),
            None => entered.filter(|(proxy, _)| !proxy.is_empty()).map(|(proxy, password)| {
                let password = password.unwrap_or_default();
                FirstWay { proxy, password, ..FirstWay::default() }
            }),
        };
        self.had_password = way.as_ref().is_some_and(|way| !way.password.is_empty());
        self.sent = true;
        Some(NewAccount { name, control_url, way })
    }

    /// `cancel` is the text of the button that gives up. Returns whether it
    /// was clicked: then nothing is sent, and the caller drops the form.
    pub fn ui(&mut self, ui: &mut Ui, cx: &mut Cx, cancel: &str) -> bool {
        let (jobs, t) = (Jobs::of(ui.ctx()), Tokens::new(cx.theme));
        let job = jobs.get(NEW);
        // Until the layer shows the account, it could be added a second time.
        let busy = job.running || jobs.lock().added.is_some();
        let mut cancelled = false;
        ui.add_enabled_ui(!busy, |ui| {
            let width = ui.available_width().min(360.0);
            let mut entered = false;
            let mut field = |ui: &mut Ui, label: String, text: &mut String, hint: &str| {
                let label = ui.label(label);
                let field = ui.add(TextEdit::singleline(text).desired_width(width).hint_text(hint));
                entered |= field.lost_focus() && ui.input(|i| i.key_pressed(egui::Key::Enter));
                field.labelled_by(label.id);
            };
            field(ui, cx.t("accounts-name"), &mut self.name, "");
            labelled(ui, &t, cx, "setup-server", &["setup-server-hint"]);
            let servers = [(Server::Tailscale, "setup-server-tailscale"), (Server::Own, "accounts-own-server")];
            let servers = servers.map(|(server, text)| (Some(server), cx.t(text)));
            self.server = parts::radios(ui, &t, &self.server, &servers).unwrap_or(self.server);
            if self.server == Some(Server::Own) {
                field(ui, cx.t("accounts-server-address"), &mut self.control_url, "http://headscale.lan:8080");
            }
            // Not among what most people do not need: without it, whoever is
            // in such a network gets no further.
            if self.bypass.ui(ui, &t, cx) {
                self.choose_proxy = false;
            }
            let failed = !job.error.is_empty();
            let more =
                parts::expander(ui, &t, &cx.t("accounts-more-options"), None, |ui| self.more(ui, &t, cx, failed));
            // It is used even if it cannot be seen.
            if more.is_none() && self.choose_proxy {
                parts::hint(ui, &t, &cx.t("accounts-with-proxy"));
            }
            job.error.show(ui, cx);
            ui.add_space(4.0);
            ui.horizontal(|ui| {
                let ready = self.values().is_some() && !busy && cx.view.link == Link::Connected;
                let mut add = entered;
                for is_add in [t.action_first(), !t.action_first()] {
                    if is_add {
                        let text = cx.t("accounts-add-start");
                        add |= ui.add_enabled(ready, parts::button(&t, &text, true)).clicked();
                    } else {
                        cancelled = ui.add(parts::button(&t, &cx.t(cancel), false)).clicked();
                    }
                }
                if cancelled {
                    jobs.lock().jobs.remove(NEW);
                    forget_undo(ui.ctx(), password_field());
                } else if ready
                    && add
                    && let Some(new) = self.take(ui.ctx())
                {
                    jobs.add(cx.backend, ui.ctx(), new, cx.t("accounts-unclear-answer"));
                    // After the first start the login goes on there.
                    *cx.page = Page::Accounts;
                }
                if busy {
                    ui.spinner();
                }
            });
        });
        cancelled
    }

    /// What most people do not need.
    fn more(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, failed: bool) {
        ui.horizontal(|ui| {
            let text = cx.t("setup-proxy");
            if ui.add(parts::checkbox(t, &mut self.choose_proxy, &text)).changed() && self.choose_proxy {
                self.bypass.chosen = false;
            }
            let about = ["setup-proxy-about", "setup-proxy-default"].map(|id| cx.t(id)).join("\n");
            parts::info(ui, t, cx.i18n, &text, &about);
        });
        if self.choose_proxy {
            self.proxy_ui(ui, cx, failed);
        }
    }

    fn proxy_ui(&mut self, ui: &mut Ui, cx: &Cx, failed: bool) {
        Presets::of(ui.ctx()).choose(ui, cx, &mut self.preset);
        if self.preset.is_none() {
            let again = if failed && self.had_password { cx.t("setup-password-again") } else { String::new() };
            self.proxy.ui(ui, cx, password_field(), &again);
            self.proxy.hints(ui, cx);
        }
    }
}

#[cfg(test)]
mod tests {
    use serde_json::{json, to_value};
    use tailsocks_backend::{Error, Fake, Reply, View};

    use super::*;

    fn account(id: &str) -> Account {
        Account { id: id.into(), name: "Home".into(), ..Account::default() }
    }

    fn failure(message: &str) -> Result<Value, Error> {
        Err(Error { reason_code: String::new(), code: "failed".into(), message: message.into() })
    }

    fn new(way: Option<FirstWay>) -> NewAccount {
        NewAccount { name: "Home".into(), control_url: "http://headscale.lan".into(), way }
    }

    fn entered() -> Option<FirstWay> {
        Some(FirstWay { proxy: "http://me@h:1".into(), password: "secret".into(), ..FirstWay::default() })
    }

    /// Adds an account with these answers and returns the calls.
    fn add(ctx: &Context, way: Option<FirstWay>, answers: Vec<Result<Value, Error>>) -> Vec<Value> {
        let fake = Arc::new(Fake::default());
        *fake.answers.lock().unwrap() = answers;
        let backend: Arc<dyn Backend> = fake.clone();
        Jobs::of(ctx).add(&backend, ctx, new(way), "Unclear:".into());
        let calls = fake.calls.lock().unwrap();
        calls.iter().map(|call| to_value(call).unwrap()).collect()
    }

    /// Keeps the calls, so that the test answers them when it wants.
    #[derive(Default)]
    struct Slow(Mutex<Vec<Reply>>);

    impl Slow {
        fn answer(&self, answer: Result<Value, Error>) {
            let reply = self.0.lock().unwrap().remove(0);
            reply(answer);
        }
    }

    impl Backend for Slow {
        fn view(&self) -> View {
            View::default()
        }
        fn call(&self, _: Call, reply: Reply) {
            self.0.lock().unwrap().push(reply);
        }
        fn reconnect(&self) {}
    }

    #[test]
    fn adds_and_starts_without_a_screen() {
        let ctx = Context::default();
        let calls = add(&ctx, None, vec![Ok(to_value(account("a1")).unwrap()), failure("no disk")]);
        assert_eq!(
            calls,
            [
                json!({"method": "account.add", "params": {"name": "Home", "control_url": "http://headscale.lan"}}),
                json!({"method": "account.start", "params": {"id": "a1"}}),
            ]
        );

        // Another screen finds the new account and why it did not start.
        let jobs = Jobs::of(&ctx);
        assert_eq!(jobs.get(NEW), Job { name: "Home".into(), ..Job::default() });
        assert_eq!(jobs.get("a1").error.text, "no disk");
        assert_eq!(jobs.take_added(&[]), None);
        assert_eq!(jobs.take_added(&[account("a1")]).as_deref(), Some("a1"));
        assert_eq!(jobs.take_added(&[account("a1")]), None);
    }

    #[test]
    fn a_refused_account_is_not_started() {
        for (answer, want) in [(failure("a bad address"), "a bad address"), (Ok(Value::Null), "Unclear:")] {
            for proxy in [None, entered()] {
                let ctx = Context::default();
                assert_eq!(add(&ctx, proxy, vec![answer.clone()]).len(), 1);
                let jobs = Jobs::of(&ctx);
                let job = jobs.get(NEW);
                assert!(!job.running && job.error.text.starts_with(want), "{job:?}");
                assert!(jobs.lock().added.is_none());
            }
        }
    }

    /// The call that adds the account has its way, and the start comes right
    /// after that. So the app may end at any time: nothing is left to set.
    #[test]
    fn the_way_is_in_the_call_that_adds_the_account() {
        let preset = FirstWay { preset: "p1".into(), ..FirstWay::default() };
        let byedpi = FirstWay { byedpi: true, ..FirstWay::default() };
        for (way, want) in [
            (entered(), json!({"proxy": "http://me@h:1", "password": "secret"})),
            (Some(preset), json!({"preset": "p1"})),
            (Some(byedpi), json!({"byedpi": true})),
        ] {
            let ctx = Context::default();
            let calls = add(&ctx, way, vec![Ok(to_value(account("a1")).unwrap())]);
            let params = json!({"name": "Home", "control_url": "http://headscale.lan", "way": want});
            let start = json!({"method": "account.start", "params": {"id": "a1"}});
            assert_eq!(calls, [json!({"method": "account.add", "params": params}), start]);
            let jobs = Jobs::of(&ctx);
            assert_eq!(jobs.get(NEW), Job { name: "Home".into(), ..Job::default() });
            assert_eq!(jobs.take_added(&[account("a1")]).as_deref(), Some("a1"));
        }
    }

    /// Nothing is started before the layer has said that it has both.
    #[test]
    fn the_start_waits_for_the_answer() {
        let slow = Arc::new(Slow::default());
        let backend: Arc<dyn Backend> = slow.clone();
        let (ctx, jobs) = (Context::default(), Jobs::default());
        jobs.add(&backend, &ctx, new(entered()), String::new());
        assert!(jobs.get(NEW).running && slow.0.lock().unwrap().len() == 1);
        slow.answer(Ok(to_value(account("a1")).unwrap()));
        assert!(!jobs.get(NEW).running && jobs.get("a1").running);
        assert_eq!(slow.0.lock().unwrap().len(), 1, "the start");
    }

    #[test]
    fn a_call_only_blocks_its_account() {
        let slow = Arc::new(Slow::default());
        let backend: Arc<dyn Backend> = slow.clone();
        let (ctx, jobs) = (Context::default(), Jobs::default());
        for id in ["a1", "a2"] {
            jobs.send(&backend, &ctx, &account(id), Call::Stop { id: id.into() });
        }
        slow.answer(failure("it does not end"));
        assert_eq!((jobs.get("a1").running, jobs.get("a1").error.text.as_str()), (false, "it does not end"));
        assert!(jobs.get("a2").running && !jobs.get("a3").running);

        // The next call replaces the old error.
        jobs.send(&backend, &ctx, &account("a1"), Call::Stop { id: "a1".into() });
        assert_eq!((jobs.get("a1").running, jobs.get("a1").error.text.as_str()), (true, ""));
    }

    #[test]
    fn keeps_the_error_of_a_removed_account() {
        let fake = Arc::new(Fake::default());
        *fake.answers.lock().unwrap() = vec![failure("the keys are still there"), Ok(Value::Null)];
        let backend: Arc<dyn Backend> = fake.clone();
        let (ctx, jobs) = (Context::default(), Jobs::default());
        for id in ["a1", "a2"] {
            jobs.send(&backend, &ctx, &account(id), Call::Remove { id: id.into() });
        }
        assert!(jobs.left(&[account("a1"), account("a2")]).is_empty());
        let left = jobs.left(&[]);
        assert_eq!(left.len(), 1);
        assert_eq!((left[0].0.as_str(), left[0].1.error.text.as_str()), ("a1", "the keys are still there"));
        assert!(!jobs.lock().jobs.contains_key("a2"));
    }

    #[test]
    fn nothing_is_chosen_for_the_user() {
        let mut form = Form::named(" Home ".into());
        form.control_url = " http://100.64.0.1:8080 ".into();
        assert_eq!(form.values(), None);
        assert!(form.take(&Context::default()).is_none() && !form.sent);
        form.server = Some(Server::Tailscale);
        assert_eq!(form.values(), Some(("Home", "")));
        form.server = Some(Server::Own);
        assert_eq!(form.values(), Some(("Home", "http://100.64.0.1:8080")));
        form.name = " ".into();
        assert_eq!(form.values(), None);
        form.name = "Home".into();
        form.control_url.clear();
        assert_eq!(form.values(), None);
    }

    /// The proxy can be skipped, and its password is used once.
    #[test]
    fn the_proxy_is_optional() {
        let ctx = Context::default();
        let mut form = Form { server: Some(Server::Tailscale), ..Form::named("Home".into()) };
        let way = |form: &mut Form| form.take(&ctx).unwrap().way.map(|way| to_value(way).unwrap());
        assert_eq!(way(&mut form), None);
        form.choose_proxy = true;
        assert_eq!(way(&mut form), None); // the system's

        form.proxy = Proxy::parse("http://me:secret@h:1").unwrap();
        assert_eq!(way(&mut form), Some(json!({"proxy": "http://me@h:1", "password": "secret"})));
        assert!(form.had_password);
        assert_eq!(way(&mut form), Some(json!({"proxy": "http://me@h:1"})));
        assert!(!form.had_password);

        // It also goes if something else is used.
        form.proxy = Proxy::parse("http://me:secret@h:1").unwrap();
        form.preset = Some("p1".into());
        assert_eq!(way(&mut form), Some(json!({"preset": "p1"})));
        form.preset = None;
        assert_eq!(way(&mut form), Some(json!({"proxy": "http://me@h:1"})));
        form.proxy = Proxy::parse("http://").unwrap();
        assert!(form.take(&ctx).is_none());
        form.choose_proxy = false;
        assert_eq!(way(&mut form), None);
    }
}
