//! Every change of the admin console: what the layer says it would do, one
//! question about exactly that, and what became of each target. The pages only
//! call [`Flow::start`].

use eframe::egui::{Context, Label, RichText, Ui};
use tailsocks_backend::protocol::admin::{Applied, Change, NewKey, Outcome, Planned, Preview, Warning};
use tailsocks_backend::protocol::admin_scopes::CREATE;
use tailsocks_backend::protocol::admin_server::{KEY_CREATE, REFUSE, REGISTER};
use tailsocks_backend::{Call, Error};

use super::loaded::parse;
use super::tailnet::register;
use super::{new_client, text};
use crate::design::parts::{self, Dialog, Look};
use crate::design::{Tokens, Tone};
use crate::i18n::I18n;
use crate::ui::{Cx, Job};

#[derive(Default)]
pub struct Flow {
    state: State,
    change: Change,
    /// The name of the profile.
    profile: String,
    /// How many targets the user was asked about.
    total: usize,
    /// The user has also agreed to what could cut off this computer.
    understood: bool,
    /// Not the targets that come after the current one.
    stop: bool,
    results: Vec<Outcome>,
    /// A new key, only until it is closed or the window is hidden.
    secret: String,
    /// The window was hidden before the user could see the new key.
    lost: bool,
}

#[derive(Default)]
enum State {
    #[default]
    Closed,
    Looking(Job),
    Ask(Preview),
    /// With the plan. It must never be sent again after an error.
    Running(String, Job),
    Done(Option<Error>),
}

/// These could cut off this computer, or give away much power over the
/// tailnet, so they need their own yes.
fn is_serious(warning: &Warning) -> bool {
    matches!(
        warning.code.as_str(),
        "this_device"
            | "exit_node"
            | "policy_lost"
            | "policy_unsure"
            | "policy_server_lost"
            | "policy_server_unknown"
            | "policy_server_old"
            | "policy_relays"
            | "policy_derp"
            | "client_power"
            | "register_other_server"
            | "server_key_power"
    )
}

/// What the own yes says.
fn understood_text(action: &str) -> &'static str {
    match action {
        CREATE => "aclient-understood",
        REGISTER | REFUSE => "aserver-understood",
        KEY_CREATE => "aserver-key-understood",
        _ => "admin-understood",
    }
}

fn needs_more(preview: &Preview) -> bool {
    preview.targets.iter().filter(|p| p.skip.is_empty()).flat_map(|p| &p.warnings).any(is_serious)
}

/// What cannot be undone, or takes something away from somebody.
fn is_danger(action: &str) -> bool {
    let calm =
        ["approve", "restore", "create", "rename", "add_tags", "no_expiry", "expiry", "events", "test", "resend"];
    !calm.contains(&action.split('.').next_back().unwrap_or_default())
}

/// Whose answer has a new key or secret.
fn makes_secret(action: &str) -> bool {
    ["key.create", "webhook.create", "webhook.rotate", "invite.create", "share.create", CREATE, KEY_CREATE]
        .contains(&action)
}

/// What a new secret is called, and what to do if nobody has seen it.
fn secret_texts(action: &str) -> (&'static str, &'static str) {
    match action {
        "key.create" => ("admin-key-new", "admin-key-lost"),
        CREATE => ("aclient-new", "aclient-lost"),
        KEY_CREATE => ("aserver-key-new", "aserver-key-lost"),
        "invite.create" | "share.create" => ("access-link-new", "access-link-lost"),
        _ => ("tnet-secret-new", "tnet-secret-lost"),
    }
}

/// A failed change did nothing. If nobody knows, that must be seen as such.
fn result_tone(result: &str) -> Tone {
    match result {
        "done" => Tone::Good,
        "failed" => Tone::Bad,
        "not_sent" => Tone::Idle,
        _ => Tone::Unknown,
    }
}

fn result_text(i18n: &I18n, outcome: &Outcome) -> String {
    let result = match outcome.result.as_str() {
        "done" if outcome.checked => "checked",
        result @ ("done" | "failed" | "not_sent") => result,
        _ => "unknown",
    };
    i18n.t(&text::id("result", result))
}

/// What a new key can do.
fn traits(i18n: &I18n, key: &NewKey) -> Vec<String> {
    let mut out = vec![i18n.tf("admin-key-valid", &[("days", i64::from(key.days).into())])];
    out.push(i18n.t(if key.reusable { "admin-key-reusable" } else { "admin-key-once" }));
    for (on, id) in [(key.ephemeral, "admin-key-ephemeral"), (key.preauthorized, "admin-key-preauthorized")] {
        if on {
            out.push(i18n.t(id));
        }
    }
    out
}

/// A dialog whose last button only closes it. Returns the number of a button.
fn dialog(
    ctx: &Context,
    t: &Tokens,
    (id, title): (&str, &str),
    buttons: &[(String, Look, bool)],
    content: impl FnOnce(&mut Ui),
) -> (Option<usize>, bool) {
    let buttons: Vec<_> = buttons.iter().map(|(text, look, can)| (text.as_str(), *look, *can)).collect();
    Dialog::new(ctx, id, title, 520.0).show(ctx, t, content, |ui, opened| parts::choices(ui, t, &buttons, opened))
}

impl Flow {
    /// Asks the layer what it would do. Nothing changes before the user's yes.
    pub fn start(&mut self, ui: &Ui, cx: &Cx, profile: &str, change: Change) {
        let state = State::Looking(cx.call(ui, Call::AdminPreview(Box::new(change.clone()))));
        // Only the layer needs the value now. It can be the address of a
        // webhook, which is like a password, and the secret is one. The link
        // of a device lets it in.
        let change = Change { value: String::new(), secret: String::new(), register: None, ..change };
        *self = Flow { state, change, profile: profile.to_owned(), ..Flow::default() };
    }

    /// The profile in which this action was certainly done.
    pub fn done(&self, action: &str) -> Option<&str> {
        let done = self.change.action == action && self.results.iter().any(|outcome| outcome.result == "done");
        done.then_some(self.change.profile.as_str())
    }

    #[cfg(test)]
    pub fn has_secret(&self) -> bool {
        !self.secret.is_empty()
    }

    /// Forgets a new key when nobody looks, also one that has not arrived yet.
    pub fn forget(&mut self) {
        let coming = makes_secret(&self.change.action) && matches!(self.state, State::Running(..));
        if coming {
            self.state = State::Done(None);
        }
        self.lost |= coming || !self.secret.is_empty();
        self.secret = String::new();
    }

    /// Returns whether something may be different on the server now.
    fn update(&mut self, ui: &Ui, cx: &Cx) -> bool {
        match &self.state {
            State::Looking(job) => {
                let Some(answer) = job.take() else { return false };
                match answer.and_then(parse::<Preview>) {
                    Ok(preview) => {
                        self.total = preview.targets.iter().filter(|p| p.skip.is_empty()).count();
                        self.state = State::Ask(preview);
                        false
                    }
                    Err(e) => {
                        let about_profile = text::is_about_profile(&e);
                        self.state = State::Done(Some(e));
                        about_profile // the lists then notice it as well
                    }
                }
            }
            State::Running(plan, job) => {
                let Some(answer) = job.take() else { return false };
                let plan = plan.clone();
                match answer.and_then(parse::<Applied>) {
                    Ok(Applied { results, left, secret }) => {
                        self.results.extend(results);
                        self.secret = secret;
                        if left > 0 && !self.stop {
                            self.apply(ui, cx, plan);
                            return false;
                        }
                        self.state = State::Done(None);
                    }
                    Err(e) => self.state = State::Done(Some(e)),
                }
                true
            }
            State::Closed | State::Ask(_) | State::Done(_) => false,
        }
    }

    fn apply(&mut self, ui: &Ui, cx: &Cx, plan: String) {
        let call = Call::AdminApply { profile: self.change.profile.clone(), plan: plan.clone() };
        self.state = State::Running(plan, cx.call(ui, call));
    }

    /// The dialog, if there is one. Call it in each frame. Returns whether
    /// something may be different on the server now.
    pub fn ui(&mut self, ui: &Ui, cx: &Cx) -> bool {
        let changed = self.update(ui, cx);
        let (ctx, t) = (ui.ctx(), Tokens::new(cx.theme));
        let title = text::known(cx.i18n, "do", &self.change.action);
        let button = |id: &str, look: Look, can: bool| (cx.t(id), look, can);
        match &self.state {
            State::Closed => {}
            State::Looking(_) => {
                let all = [button("app-cancel", Look::Plain, true)];
                let (clicked, left) = dialog(ctx, &t, ("admin looks", &title), &all, |ui| {
                    parts::waiting(ui, &cx.t("admin-looking"));
                });
                if clicked.is_some() || left {
                    *self = Flow::default();
                }
            }
            State::Ask(preview) => {
                let (plan, more) = (preview.plan.clone(), needs_more(preview));
                let can = !plan.is_empty() && !text::offline(cx) && (!more || self.understood);
                let look = if is_danger(&preview.action) { Look::Danger } else { Look::Primary };
                let all = [button("admin-change", look, can), button("app-cancel", Look::Plain, true)];
                let mut understood = self.understood;
                let (clicked, left) = dialog(ctx, &t, ("admin asks", &title), &all, |ui| {
                    self.question(ui, &t, cx, preview);
                    if more {
                        ui.add(parts::checkbox(&t, &mut understood, &cx.t(understood_text(&preview.action))));
                    }
                });
                self.understood = understood;
                match clicked {
                    Some(0) if can => self.apply(ui, cx, plan),
                    Some(_) => *self = Flow::default(),
                    None if left => *self = Flow::default(),
                    None => {}
                }
            }
            State::Running(..) => {
                // Only what was not sent yet can be stopped.
                let can = self.total > self.results.len() + 1 && !self.stop;
                let all = [button("admin-stop", Look::Plain, can)];
                let (clicked, _) = dialog(ctx, &t, ("admin runs", &title), &all, |ui| {
                    let args = [("now", (self.results.len() as i64 + 1).into()), ("all", (self.total as i64).into())];
                    parts::waiting(ui, &cx.i18n.tf("admin-running", &args));
                    self.outcomes(ui, &t, cx);
                });
                self.stop |= clicked.is_some();
            }
            State::Done(error) => {
                let mut all = vec![button("admin-close", Look::Plain, true)];
                if !self.secret.is_empty() {
                    all.insert(0, button("accounts-copy", Look::Primary, true));
                }
                let (clicked, left) = dialog(ctx, &t, ("admin done", &title), &all, |ui| {
                    self.outcomes(ui, &t, cx);
                    self.ending(ui, &t, cx, error.as_ref());
                });
                match clicked {
                    Some(0) if !self.secret.is_empty() => ctx.copy_text(self.secret.clone()),
                    Some(_) => *self = Flow::default(),
                    // A click next to it must not lose the key.
                    None if left && self.secret.is_empty() => *self = Flow::default(),
                    None => {}
                }
            }
        }
        changed
    }

    /// Everything that the user agrees to.
    fn question(&self, ui: &mut Ui, t: &Tokens, cx: &Cx, preview: &Preview) {
        ui.add(Label::new(text::known(cx.i18n, "effect", &preview.action)).wrap());
        parts::hint(ui, t, &cx.i18n.tf("admin-in-profile", &[("name", self.profile.as_str().into())]));
        if let Some(key) = &self.change.key {
            ui.add(Label::new(traits(cx.i18n, key).join(" · ")).wrap());
        }
        let (skipped, changing): (Vec<&Planned>, Vec<&Planned>) =
            preview.targets.iter().partition(|planned| !planned.skip.is_empty());
        for planned in &changing {
            let name = text::target(cx.i18n, &preview.action, &planned.name);
            if !name.is_empty() {
                parts::title(ui, t, &name);
            }
            let difference = text::difference(cx.i18n, &preview.action, planned);
            if preview.action == CREATE {
                for sent in &planned.after {
                    ui.add(Label::new(new_client::line(cx.i18n, sent)).wrap());
                }
            } else if preview.action == KEY_CREATE {
                let days = planned.after.join(", ");
                let days = cx.i18n.tf("aserver-key-valid", &[("days", days.into())]);
                ui.add(Label::new(days).wrap());
            } else if planned.register.is_some() {
                for line in register::lines(cx.i18n, planned) {
                    ui.add(Label::new(line).wrap());
                }
            } else if !difference.is_empty() {
                ui.add(Label::new(difference).wrap());
            }
            for warning in &planned.warnings {
                let tone = if is_serious(warning) { Tone::Bad } else { Tone::Warn };
                parts::status(ui, t, tone, &text::warning(cx.i18n, warning));
            }
        }
        if changing.is_empty() {
            parts::status(ui, t, Tone::Info, &cx.t("admin-no-changes"));
        }
        if !skipped.is_empty() {
            parts::title(ui, t, &cx.t("admin-skipped"));
        }
        for planned in &skipped {
            let why = text::known(cx.i18n, "skip", &planned.skip);
            let name = text::target(cx.i18n, &preview.action, &planned.name);
            let line = if name.is_empty() { why } else { format!("{name}: {why}") };
            ui.add(Label::new(RichText::new(line).color(t.weak)).wrap());
        }
    }

    fn outcomes(&self, ui: &mut Ui, t: &Tokens, cx: &Cx) {
        for outcome in &self.results {
            let words = result_text(cx.i18n, outcome);
            let name = text::target(cx.i18n, &self.change.action, &outcome.name);
            let line = if name.is_empty() { words } else { format!("{name}: {words}") };
            parts::status(ui, t, result_tone(&outcome.result), &line);
            if !outcome.device.is_empty() {
                let words = cx.i18n.tf("aserver-device", &[("value", outcome.device.as_str().into())]);
                ui.add(Label::new(words).wrap());
            }
            if !outcome.error.is_empty() {
                ui.add(Label::new(RichText::new(&outcome.error).color(t.weak)).wrap());
            }
        }
    }

    fn ending(&self, ui: &mut Ui, t: &Tokens, cx: &Cx, error: Option<&Error>) {
        let mut rest = self.total.saturating_sub(self.results.len());
        if let Some(error) = error {
            // Without an answer, one change may have been made all the same.
            if self.total > 0 && error.code == "client" {
                parts::status(ui, t, Tone::Unknown, &cx.t("admin-no-result"));
                rest = rest.saturating_sub(1);
            }
            text::error(ui, t, cx, error);
        }
        let (new, lost) = secret_texts(&self.change.action);
        if self.lost {
            parts::status(ui, t, Tone::Warn, &cx.t(lost));
            return;
        }
        if rest > 0 {
            let words = cx.i18n.tf("admin-rest", &[("count", (rest as i64).into())]);
            parts::status(ui, t, Tone::Idle, &words);
        }
        if !self.secret.is_empty() {
            parts::title(ui, t, &cx.t(new));
            ui.add(Label::new(RichText::new(&self.secret).monospace()).wrap());
            parts::hint(ui, t, &cx.t("admin-key-shown-once"));
        }
    }
}

#[cfg(test)]
mod tests {
    use eframe::egui::{Event, Key, Modifiers};
    use serde_json::{Value, json, to_value};
    use tailsocks_backend::protocol::admin_scopes::NewClient;

    use super::super::super::nodes::testing::{Window, account};
    use super::*;

    fn change(action: &str) -> Change {
        Change { profile: "p1".into(), action: action.into(), targets: vec!["nA".into()], ..Change::default() }
    }

    /// Draws a flow after `start` with the answers of the layer.
    struct Test {
        window: Window,
        flow: Flow,
        changed: usize,
    }

    impl Test {
        fn new(change: Change, answers: Vec<Result<Value, Error>>) -> Test {
            let mut window = Window::new(vec![account(0)]);
            window.size = eframe::egui::vec2(536.0, 420.0);
            *window.fake.answers.lock().unwrap() = answers;
            let mut test = Test { window, flow: Flow::default(), changed: 0 };
            let flow = &mut test.flow;
            let mut change = Some(change);
            test.window.frame(vec![], &mut |ui, cx| {
                if let Some(change) = change.take() {
                    flow.start(ui, cx, "Work", change);
                }
            });
            test.run(None);
            test
        }

        fn run(&mut self, click: Option<&str>) {
            let (flow, changed) = (&mut self.flow, &mut self.changed);
            let mut draw = |ui: &mut Ui, cx: &mut Cx| *changed += usize::from(flow.ui(ui, cx));
            match click {
                Some(text) => self.window.click(text, &mut draw),
                None => self.window.settle(&mut draw),
            }
        }

        fn escape(&mut self) {
            let (key, modifiers) = (Key::Escape, Modifiers::NONE);
            let press = Event::Key { key, physical_key: None, pressed: true, repeat: false, modifiers };
            let (flow, changed) = (&mut self.flow, &mut self.changed);
            let mut draw = |ui: &mut Ui, cx: &mut Cx| *changed += usize::from(flow.ui(ui, cx));
            self.window.frame(vec![press], &mut draw);
            self.window.settle(&mut draw);
        }

        fn methods(&self) -> Vec<String> {
            let calls = self.window.fake.calls.lock().unwrap();
            calls.iter().map(|call| to_value(call).unwrap()["method"].as_str().unwrap().to_owned()).collect()
        }
    }

    fn preview(targets: Value) -> Result<Value, Error> {
        Ok(json!({"plan": "plan1", "action": "device.delete", "targets": targets}))
    }

    #[test]
    fn nothing_is_changed_before_the_yes() {
        let targets = json!([{"id": "nA", "name": "nas", "before": ["tag:a"], "after": []},
            {"id": "nB", "name": "old", "skip": "external"}]);
        for answer in [Some("Cancel"), None] {
            let mut test = Test::new(change("device.delete"), vec![preview(targets.clone())]);
            for text in ["nas", "tag:a → nothing", "old: it belongs to another tailnet", "Profile: Work"] {
                assert!(test.window.shows(text), "{text}: {:?}", test.window.texts());
            }
            match answer {
                Some(text) => test.run(Some(text)),
                None => test.escape(),
            }
            assert_eq!((test.methods(), test.changed), (vec!["admin.preview".to_owned()], 0));
            assert!(!test.window.shows("nas"));
        }
    }

    #[test]
    fn this_computer_needs_its_own_yes() {
        for (code, more) in [
            ("this_device", true),
            ("exit_node", true),
            ("policy_lost", true),
            ("policy_unsure", true),
            ("policy_server_lost", true),
            ("policy_server_unknown", true),
            ("policy_server_old", true),
            ("policy_relays", true),
            ("policy_derp", true),
            ("unsure", false),
            ("policy_server_wider", false),
            ("policy_server_absent", false),
            ("policy_server_after", false),
        ] {
            let warning = json!({"code": code, "account": "Home"});
            let shown = text::warning(&I18n::new(Some("en")), &serde_json::from_value(warning.clone()).unwrap());
            let targets = json!([{"id": "nA", "name": "nas", "warnings": [warning]}]);
            let mut test = Test::new(change("device.delete"), vec![preview(targets)]);
            assert!(test.window.shows(&shown), "{code}");
            assert_eq!(test.window.shows("I understand"), more, "{code}");
            test.run(Some("Change"));
            assert_eq!(test.methods().len(), if more { 1 } else { 2 }, "{code}");
            if more {
                let text = test.window.i18n.t("admin-understood");
                test.run(Some(&text));
                test.run(Some("Change"));
                assert_eq!(test.methods()[1], "admin.apply", "{code}");
            }
        }
    }

    #[test]
    fn a_policy_that_could_cut_off_this_computer_needs_its_own_yes() {
        for (code, more) in [("policy_lost", true), ("policy_unsure", true), ("policy_wider", false)] {
            let target = json!({"id": "policy", "name": "", "warnings": [{"code": code, "count": 2}]});
            let preview = json!({"plan": "plan1", "action": "policy.save", "targets": [target]});
            let mut test = Test::new(change("policy.save"), vec![Ok(preview)]);
            assert_eq!(test.window.shows("I understand"), more, "{code}");
            test.run(Some("Change"));
            assert_eq!(test.methods().len(), if more { 1 } else { 2 }, "{code}");
        }
        assert!(is_danger("policy.save"));
    }

    #[test]
    fn without_a_change_there_is_no_yes() {
        let nothing = json!({"action": "device.delete", "targets": [{"id": "nA", "name": "nas", "skip": "gone"}]});
        let mut test = Test::new(change("device.delete"), vec![Ok(nothing)]);
        assert!(test.window.shows("Nothing would change"));
        test.run(Some("Change"));
        assert_eq!(test.methods().len(), 1);
    }

    #[test]
    fn every_target_has_its_result_and_errors_end_it() {
        let targets = json!([{"id": "nA", "name": "one"}, {"id": "nB", "name": "two"}, {"id": "nC", "name": "three"}]);
        let first = json!({"results": [{"id": "nA", "name": "one", "result": "done", "checked": true}], "left": 2});
        let second = json!({"results": [{"id": "nB", "name": "two", "result": "a_new_one", "error": "the reason"},
            {"id": "nC", "name": "three", "result": "not_sent"}]});
        let mut test =
            Test::new(change("device.delete"), vec![preview(targets.clone()), Ok(first.clone()), Ok(second)]);
        test.run(Some("Change"));
        for text in ["one: done and checked", "two: the result is not known", "the reason", "three: not sent"] {
            assert!(test.window.shows(text), "{text}: {:?}", test.window.texts());
        }
        assert_eq!((test.methods().len(), test.changed), (3, 1));
        test.run(Some("Close"));
        assert!(!test.window.shows("one: done"));

        // Without an answer it is never sent again.
        let lost =
            Err(Error { reason_code: String::new(), code: "client".into(), message: "no answer in time".into() });
        let mut test = Test::new(change("device.delete"), vec![preview(targets), Ok(first), lost]);
        test.run(Some("Change"));
        test.run(None);
        for text in ["one: done and checked", "no answer in time", "may have been made", "Not sent: 1"] {
            assert!(test.window.shows(text), "{text}: {:?}", test.window.texts());
        }
        assert_eq!((test.methods().len(), test.changed), (3, 1));
    }

    #[test]
    fn a_new_key_is_shown_once_and_only_copied_by_a_click() {
        const KEY: &str = "tskey-auth-example";
        let new = || {
            let key = Some(NewKey { days: 1, reusable: true, ..NewKey::default() });
            let change = Change { targets: vec![], key, ..change("key.create") };
            let preview = json!({"plan": "plan1", "action": "key.create", "targets": [{"name": ""}]});
            let applied = json!({"results": [{"name": "", "result": "done"}], "secret": KEY});
            Test::new(change, vec![Ok(preview), Ok(applied)])
        };
        let mut test = new();
        assert!(test.window.shows("valid for 1 d · can be used many times"), "{:?}", test.window.texts());
        test.run(Some("Change"));
        assert!(test.window.shows(KEY) && test.window.copied.is_none());
        test.escape();
        assert!(test.window.shows(KEY), "it is not lost by accident");
        test.run(Some("Copy"));
        assert_eq!(test.window.copied.as_deref(), Some(KEY));
        test.run(Some("Close"));
        assert!(!test.window.shows(KEY) && test.flow.secret.is_empty());

        let mut test = new();
        test.run(Some("Change"));
        test.flow.forget(); // the window is hidden
        assert!(test.flow.secret.is_empty());
        test.run(None);
        assert!(!test.window.shows(KEY) && test.window.shows("revoke it"), "{:?}", test.window.texts());

        // It has not arrived yet.
        for (action, lost) in [
            ("key.create", true),
            ("webhook.create", true),
            ("webhook.rotate", true),
            ("webhook.delete", false),
            ("invite.create", true),
            ("share.create", true),
            (CREATE, true),
            ("invite.resend", false),
        ] {
            let mut flow = Flow { change: change(action), ..Flow::default() };
            flow.state = State::Running("plan1".into(), Job::default());
            flow.forget();
            assert_eq!((flow.lost, matches!(flow.state, State::Done(None))), (lost, lost), "{action}");
        }
    }

    #[test]
    fn a_webhook_shows_its_secret_once_and_its_address_is_not_kept() {
        const ADDRESS: &str = "https://hooks.example.com/services/T0SECRET";
        const SECRET: &str = "tskey-webhook-example";
        let new = || {
            let change = Change { targets: vec![], value: ADDRESS.into(), ..change("webhook.create") };
            let target =
                json!({"name": "hooks.example.com", "after": ["nodeCreated"], "warnings": [{"code": "sends"}]});
            let preview = json!({"plan": "plan1", "action": "webhook.create", "targets": [target]});
            let applied = json!({"results": [{"name": "hooks.example.com", "result": "done"}], "secret": SECRET});
            Test::new(change, vec![Ok(preview), Ok(applied)])
        };
        let mut test = new();
        assert!(test.flow.change.value.is_empty() && !test.window.shows("T0SECRET"));
        assert!(test.window.shows("nothing → A device was added") && test.window.shows("will leave the tailnet"));
        {
            let calls = test.window.fake.calls.lock().unwrap();
            assert!(matches!(&calls[0], Call::AdminPreview(change) if change.value == ADDRESS), "CONTROL");
        }
        test.run(Some("Change"));
        assert!(test.window.shows(SECRET) && test.window.shows("The webhook's secret"));
        assert!(test.window.copied.is_none());
        test.flow.forget(); // the window is hidden
        test.run(None);
        assert!(!test.flow.has_secret() && !test.window.shows(SECRET));
        assert!(test.window.shows("make a new secret for it"), "{:?}", test.window.texts());
    }

    /// The question is about what the layer will send, not what was typed.
    #[test]
    fn a_new_client_names_each_right_and_shows_its_secret_once() {
        const SECRET: &str = "tskey-client-example";
        let warnings = json!([{"code": "client_forever"}, {"code": "client_writes", "count": 1}]);
        let new = |warnings: &Value, result: Result<Value, Error>| {
            let client = NewClient { description: "ci".into(), scopes: vec!["typed".into()], tags: vec![] };
            let change = Change { targets: vec![], client: Some(client), ..change(CREATE) };
            let after = ["users", "dns:read", "tag:ci"];
            let target = json!({"name": "ci", "after": after, "warnings": warnings});
            let preview = json!({"plan": "plan1", "action": CREATE, "targets": [target]});
            let mut test = Test::new(change, vec![Ok(preview), result]);
            test.window.size = eframe::egui::vec2(700.0, 800.0);
            test.run(None);
            test
        };
        let outcome = |result: &str| Ok(json!({"results": [{"name": "ci", "result": result}], "secret": SECRET}));

        let mut test = new(&warnings, outcome("done"));
        for text in ["Users: Read and change (users)", "DNS: Read (dns:read)", "Tag: tag:ci", "never expires"] {
            assert!(test.window.shows(text), "{text}: {:?}", test.window.texts());
        }
        assert!(!test.window.shows("typed") && !test.window.shows("cut off this computer"));
        assert_eq!(test.methods(), ["admin.preview"]);
        test.run(Some("Change"));
        assert!(test.window.shows(SECRET) && test.window.copied.is_none());
        test.flow.forget(); // the window is hidden
        test.run(None);
        assert!(!test.flow.has_secret() && !test.window.shows(SECRET));
        assert!(test.window.shows("revoke it"), "{:?}", test.window.texts());

        // The secret of something that may be different is not lost either.
        let mut test = new(&warnings, outcome("unknown"));
        test.run(Some("Change"));
        assert!(test.window.shows(SECRET) && !test.window.shows("ci: done"), "{:?}", test.window.texts());

        // Without an answer it is never sent again.
        let lost = Error { reason_code: String::new(), code: "client".into(), message: "no answer in time".into() };
        let mut test = new(&warnings, Err(lost));
        test.run(Some("Change"));
        test.run(None);
        assert!(test.window.shows("may have been made"), "{:?}", test.window.texts());
        assert_eq!(test.methods(), ["admin.preview", "admin.apply"]);

        // What gives away much power needs its own yes.
        let mut test = new(&json!([{"code": "client_power"}]), outcome("done"));
        test.run(Some("Change"));
        assert_eq!(test.methods(), ["admin.preview"]);
        test.run(Some("I understand that this client can get much power over the tailnet"));
        test.run(Some("Change"));
        assert_eq!(test.methods(), ["admin.preview", "admin.apply"]);
    }

    /// The link can be for another server, which then needs its own yes.
    #[test]
    fn a_device_is_let_in_once_and_the_question_names_both_servers() {
        use tailsocks_backend::protocol::admin_server::Register;
        let register = Register { link: "https://hs.example.com/register/example".into(), user: "4".into() };
        let about = json!({"server": "http://headscale.lan", "link": "https://hs.example.com", "key": "…12345678",
            "user": "carol"});
        let warnings = json!([{"code": "register_other_server"}, {"code": "register_any_device"}]);
        let target = json!({"name": "http://headscale.lan", "after": ["carol"], "warnings": warnings,
            "register": about});
        let preview = json!({"plan": "plan1", "action": REGISTER, "targets": [target]});
        let applied = json!({"results": [{"name": "http://headscale.lan", "result": "unknown", "error": "the reason",
            "device": "phone, 100.64.0.3"}]});
        let change = Change { targets: vec![], register: Some(register), ..change(REGISTER) };
        let mut test = Test::new(change, vec![Ok(preview), Ok(applied)]);
        assert!(test.flow.change.register.is_none(), "nobody keeps the link");
        for text in ["Server: http://headscale.lan", "https://hs.example.com", "carol", "…12345678", "says nothing"] {
            assert!(test.window.shows(text), "{text}: {:?}", test.window.texts());
        }
        test.run(Some("Change"));
        assert_eq!(test.methods(), ["admin.preview"]);
        test.run(Some("I have checked that this link is for this server"));
        test.run(Some("Change"));
        assert_eq!(test.methods(), ["admin.preview", "admin.apply"]);
        assert!(test.window.shows("phone, 100.64.0.3") && test.window.shows("the reason"));
        assert!(test.window.shows("not known"), "{:?}", test.window.texts());
    }

    /// Such a key can do everything, so it needs its own yes.
    #[test]
    fn a_new_key_of_a_server_is_shown_once_and_says_what_it_can_do() {
        const KEY: &str = "hskey-api-example-secret";
        let target = json!({"name": "http://headscale.lan", "after": ["30"],
            "warnings": [{"code": "server_key_power"}]});
        let preview = json!({"plan": "plan1", "action": KEY_CREATE, "targets": [target]});
        let applied = json!({"results": [{"name": "http://headscale.lan", "result": "done"}], "secret": KEY});
        let change = Change { targets: vec![], days: 30, ..change(KEY_CREATE) };
        let mut test = Test::new(change, vec![Ok(preview), Ok(applied)]);
        for text in ["http://headscale.lan", "everything", "30"] {
            assert!(test.window.shows(text), "{text}: {:?}", test.window.texts());
        }
        test.run(Some("Change"));
        assert_eq!(test.methods(), ["admin.preview"]);
        test.run(Some("I understand that this key can do everything on the server"));
        test.run(Some("Change"));
        assert_eq!(test.methods(), ["admin.preview", "admin.apply"]);
        assert!(test.window.shows(KEY) && test.window.copied.is_none());
        test.flow.forget(); // the window is hidden
        test.run(None);
        assert!(!test.flow.has_secret() && !test.window.shows(KEY));
        assert!(test.window.shows("end it"), "{:?}", test.window.texts());
    }

    /// Whoever has the link can accept the invitation.
    #[test]
    fn the_link_of_an_invitation_is_shown_once() {
        const LINK: &str = "https://login.tailscale.com/uinv/example";
        for (action, name) in [("invite.create", ""), ("share.create", "nas")] {
            let change = Change { value: "bob@example.com".into(), secret: "x".into(), ..change(action) };
            let warnings = json!([{"code": "sends_email"}, {"code": "share_exit"}]);
            let target = json!({"name": name, "after": ["auditor"], "warnings": warnings});
            let preview = json!({"plan": "plan1", "action": action, "targets": [target]});
            let applied = json!({"results": [{"name": name, "result": "done"}], "secret": LINK});
            let mut test = Test::new(change, vec![Ok(preview), Ok(applied)]);
            assert!(test.window.shows("sends an email") && test.window.shows("as an exit node"), "{action}");
            assert!(test.flow.change.value.is_empty() && test.flow.change.secret.is_empty());
            assert!(test.window.shows("Auditor") == (action == "invite.create"), "{:?}", test.window.texts());
            test.run(Some("Change"));
            assert!(test.window.shows(LINK) && test.window.shows("The link of the invitation"), "{action}");
            assert!(test.window.copied.is_none());
            test.flow.forget(); // the window is hidden
            test.run(None);
            assert!(!test.flow.has_secret() && !test.window.shows(LINK));
            assert!(test.window.shows("delete it"), "{:?}", test.window.texts());
        }
    }

    #[test]
    fn what_takes_something_away_looks_like_it() {
        for action in ["device.delete", "device.expire", "device.routes", "user.role", "key.revoke", "device.a_new_one"]
        {
            assert!(is_danger(action), "{action}");
        }
        for action in ["device.approve", "device.rename", "key.create", "user.restore"] {
            assert!(!is_danger(action), "{action}");
        }
    }

    #[test]
    fn the_question_fits_with_many_targets() {
        let warnings = json!([{"code": "this_device", "account": "a long name ".repeat(10)}]);
        let name = "very-long-name-".repeat(12);
        let one = json!({"id": "nA", "name": name, "before": ["tag:a".repeat(40)], "after": [], "warnings": warnings});
        for (at, mut window) in Window::all(&[account(0)]) {
            let targets = Value::Array(vec![one.clone(); 30]);
            *window.fake.answers.lock().unwrap() = vec![preview(targets)];
            let mut flow = Flow::default();
            window.frame(vec![], &mut |ui, cx| flow.start(ui, cx, "Work", change("device.delete")));
            window.settle(&mut |ui, cx| _ = flow.ui(ui, cx));
            for text in ["admin-change", "app-cancel"].map(|id| window.i18n.t(id)) {
                let place = window.place(&text);
                assert!(place.y < window.size.y && place.x < window.size.x, "{at}: {text} at {place:?}");
            }
        }
    }
}
