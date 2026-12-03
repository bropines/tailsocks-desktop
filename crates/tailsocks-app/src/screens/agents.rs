//! What AI agents may do, see docs/MCP.md: a category of the settings. Only
//! the layer knows the tokens and checks them. A new token is only here until
//! the user closes it.

use eframe::egui::{Label, RichText, TextEdit, Ui};
use serde_json::{Value, json};
use tailsocks_backend::protocol::{AgentCreated, AgentToken, Agents, AgentsPage};
use tailsocks_backend::{Call, Link};

use self::form::Form;
use super::page;
use super::settings::edit::Action;
use super::settings::rows::{self, Words};
use super::tun::poll::{PAUSE, Poll};
use crate::design::{Tone, parts};
use crate::ssh::Cli;
use crate::ui::Cx;

mod form;
mod question;
#[cfg(test)]
mod question_tests;
#[cfg(test)]
mod tests;
mod words;

pub use words::summary;

/// So many lines of the journal are shown at first.
const FEW: usize = 8;

#[derive(Default)]
pub struct Section {
    pub cli: Option<Cli>,
    poll: Poll<AgentsPage>,
    /// Of a new token, or one that changes.
    form: Option<Form>,
    /// The user has to agree to it first.
    asks: Option<Call>,
    save: Action,
    /// The new token, until the user closes it.
    created: Option<AgentCreated>,
    /// Their own ones, so ending access never waits for anything else.
    revoke: Action,
    end: Action,
    asks_end: bool,
    all: bool,
    questions: question::Questions,
}

/// Something of it exists, waits or is wrong.
pub fn in_use(agents: &Agents) -> bool {
    let wrong = !agents.problem.is_empty() || !agents.unsaved.is_empty();
    agents.tokens > 0 || !agents.questions.is_empty() || wrong
}

impl Section {
    /// A form, a question, a new token, a call that runs, or its error.
    pub fn holds(&self) -> bool {
        let held = |action: &Action| action.job.is_some() || !action.error.is_empty();
        let open = self.form.is_some() || self.created.is_some() || self.asks.is_some() || self.asks_end;
        open || self.questions.holds() || [&self.save, &self.revoke, &self.end].into_iter().any(held)
    }

    fn update(&mut self, ui: &Ui, cx: &Cx) {
        let running = [&self.save, &self.revoke, &self.end].map(|action| action.job.is_some());
        let busy = [self.save.busy(), self.revoke.busy(), self.end.busy()];
        if running != busy {
            self.poll.renew(); // something has changed, also after an error
        }
        if let Some(answer) = self.save.answer.take() {
            self.form = None;
            // Only the answer about a new one has a token.
            self.created = serde_json::from_value(answer).ok().or(self.created.take());
        }
        self.poll.update(ui, cx, || Call::AgentsPage {}, PAUSE);
    }

    pub fn ui(&mut self, ui: &mut Ui, cx: &mut Cx) {
        let cx = &*cx;
        let now = cx.view.snapshot.agents.as_ref();
        rows::group(ui, cx, "", false, |group| {
            let (tone, line) = words::summary(cx.i18n, now, cx.view.link == Link::Connected);
            let info = ["agents-state-hint", "agents-limits", "agents-threat", "agents-untrusted"];
            group.fact(Words::new(cx, "agents-state", &info).state(tone, line).row());
        });
        self.update(ui, cx);
        self.questions.ui(ui, cx, now.map_or(&[], |now| now.questions.as_slice()));
        let Some(now) = now else { return self.created(ui, cx) };
        for (id, title, text) in
            [("agents problem", "agents-problem", &now.problem), ("agents unsaved", "agents-unsaved", &now.unsaved)]
        {
            if !text.is_empty() {
                rows::problem(ui, cx, id, &Words::new(cx, title, &[]).state(Tone::Bad, text.clone()));
            }
        }
        self.created(ui, cx);
        self.tokens(ui, cx);
        if now.problem.is_empty() {
            self.form(ui, cx);
        }
        self.end(ui, cx);
        self.setup(ui, cx);
        self.journal(ui, cx);
        self.question(ui, cx);
    }

    /// The new token. It is shown only once.
    fn created(&mut self, ui: &mut Ui, cx: &Cx) {
        let Some(created) = &self.created else { return };
        parts::gap(ui);
        let mut close = false;
        page::card(ui, cx, |ui| {
            let t = page::tokens(ui.ctx(), cx);
            parts::title(ui, &t, &cx.t("agents-created"));
            ui.add(Label::new(RichText::new(&created.token).monospace()).wrap());
            parts::hint(ui, &t, &cx.t("agents-created-once"));
            ui.horizontal_wrapped(|ui| {
                if ui.add(parts::button(&t, &cx.t("agents-copy"), true)).clicked() {
                    ui.copy_text(created.token.clone());
                }
                close = ui.add(parts::button(&t, &cx.t("agents-created-close"), false)).clicked();
            });
        });
        if close {
            self.created = None;
        }
    }

    fn tokens(&mut self, ui: &mut Ui, cx: &Cx) {
        parts::gap(ui);
        let (mut change, mut revoke) = (None, None);
        let can = rows::offline(cx).is_none();
        rows::group(ui, cx, "agents-tokens", false, |group| {
            let Some(page) = &self.poll.value else {
                let why = self.poll.problem.reason(cx.i18n);
                let line = if why.is_empty() { cx.t("agents-unknown") } else { why };
                return group.fact(Words::new(cx, "agents-list", &[]).state(Tone::Unknown, line).row());
            };
            if !page.agents.problem.is_empty() {
                return group
                    .fact(Words::new(cx, "agents-list", &[]).state(Tone::Unknown, cx.t("agents-unknown")).row());
            }
            if page.tokens.is_empty() {
                return group.fact(Words::new(cx, "agents-none", &[]).row());
            }
            let mut titles: Vec<String> = Vec::new();
            for token in &page.tokens {
                // Two long names can begin the same, but each row needs its own.
                let name = words::short(&token.name);
                let title = if titles.contains(&name) { format!("{name} ({})", words::short(&token.id)) } else { name };
                titles.push(title.clone());
                let (tone, line) = words::token(cx.i18n, token);
                let words = Words::named(title).state(tone, line);
                let more = words::more(cx.i18n, token, &cx.view.snapshot.accounts);
                let words = more.iter().fold(words, |words, text| words.more(text));
                let (save, end) = (self.save.job.is_none(), self.revoke.job.is_none());
                let texts = (&cx.t("agents-revoke"), &cx.t("agents-change"));
                match rows::two_buttons(group, cx, words.row(), (texts.0, can && end), (texts.1, can && save)) {
                    Some(true) => revoke = Some(token.id.clone()),
                    Some(false) => change = Some(Form::change(token)),
                    None => {}
                }
            }
        });
        if let Some(id) = revoke {
            // What is open about it is about a token that ends.
            self.form = self.form.take().filter(|form| !form.is_about(&id));
            self.asks = None;
            self.revoke.send(ui, cx, Call::AgentsRevoke { id });
        }
        if let Some(form) = change {
            (self.form, self.asks) = (Some(form), None);
            self.save.error.clear();
        }
        let running = self.revoke.job.is_some().then_some("app-working");
        rows::result(ui, cx, "agents revoke", running, &self.revoke.error);
    }

    fn form(&mut self, ui: &mut Ui, cx: &Cx) {
        parts::gap(ui);
        let busy = self.save.job.is_some();
        let Some(form) = &mut self.form else {
            rows::group(ui, cx, "", busy, |group| {
                let words = Words::new(cx, "agents-new", &["agents-new-hint"]).blocked(rows::offline(cx));
                if group.button(words.row(), &cx.t("agents-new-button")).clicked() {
                    self.form = Some(Form::default());
                    self.save.error.clear();
                }
            });
            return;
        };
        let tokens = self.poll.value.as_ref().map(|page| page.tokens.as_slice()).unwrap_or_default();
        match form.ui(ui, cx, busy, tokens) {
            Some(form::Answer::Cancel) => {
                (self.form, self.asks) = (None, None);
                self.save.error.clear();
            }
            Some(form::Answer::Send(call)) => self.save.send(ui, cx, call),
            Some(form::Answer::Ask(call)) => self.asks = Some(call),
            None => {}
        }
        rows::result(ui, cx, "agents save", busy.then_some("app-working"), &self.save.error);
    }

    /// What a token can do more, with a yes or no.
    fn question(&mut self, ui: &Ui, cx: &Cx) {
        if let Some(call) = &self.asks {
            let id = match call {
                Call::AgentsChange { id, rev, .. } => format!("agent {id} {rev}"),
                _ => "agent".to_owned(),
            };
            let name = self.form.as_ref().map(|form| words::short(form.name())).unwrap_or_default();
            let tokens = self.poll.value.as_ref().map(|page| page.tokens.as_slice()).unwrap_or_default();
            let texts = words::gains(cx.i18n, call, tokens, &cx.view.snapshot.accounts);
            let question = page::Question {
                id: &id,
                title: &cx.i18n.tf("agents-ask", &[("name", name.into())]),
                yes: &cx.t("agents-ask-yes"),
                cancel: &cx.t("app-cancel"),
                // Without any text nobody would know what a yes allows.
                can: !texts.is_empty() && cx.view.link == Link::Connected && self.save.job.is_none(),
            };
            let answer = question.ask(ui.ctx(), &page::tokens(ui.ctx(), cx), |ui| {
                for text in &texts {
                    ui.add_space(6.0);
                    ui.label(text);
                }
            });
            if answer.is_some() {
                let call = self.asks.take().filter(|_| answer == Some(true));
                if let Some(call) = call {
                    self.save.send(ui, cx, call);
                }
            }
        }
        if self.asks_end {
            let question = page::Question {
                id: "agents end",
                title: &cx.t("agents-end-question"),
                yes: &cx.t("agents-end-yes"),
                cancel: &cx.t("app-cancel"),
                can: cx.view.link == Link::Connected && self.end.job.is_none(),
            };
            let answer = question.ask(ui.ctx(), &page::tokens(ui.ctx(), cx), |ui| {
                ui.label(cx.t("agents-end-what"));
            });
            if answer == Some(true) {
                (self.form, self.asks) = (None, None);
                self.end.send(ui, cx, Call::AgentsEnd {});
            }
            self.asks_end = answer.is_none();
        }
    }

    /// Also the only way on if the tokens cannot be read.
    fn end(&mut self, ui: &mut Ui, cx: &Cx) {
        let busy = self.end.job.is_some();
        parts::gap(ui);
        rows::group(ui, cx, "", busy, |group| {
            let words = Words::new(cx, "agents-end", &["agents-end-hint"]).blocked(rows::offline(cx));
            if group.button(words.row(), &cx.t("agents-end-button")).clicked() {
                self.asks_end = true;
            }
        });
        rows::result(ui, cx, "agents end", busy.then_some("app-working"), &self.end.error);
    }

    fn setup(&self, ui: &mut Ui, cx: &Cx) {
        parts::gap(ui);
        let clicked = rows::group(ui, cx, "agents-setup", false, |group| {
            let why = self.cli.is_none().then(|| cx.t("agents-no-program"));
            let words = Words::new(cx, "agents-snippet", &["agents-snippet-hint", "agents-check-hint"]).blocked(why);
            group.button(words.row(), &cx.t("agents-copy-snippet")).clicked()
        });
        if let Some(cli) = self.cli.as_ref().filter(|_| clicked) {
            ui.copy_text(snippet(cli));
        }
    }

    fn journal(&mut self, ui: &mut Ui, cx: &Cx) {
        let Some(page) = &self.poll.value else { return };
        if !page.events_problem.is_empty() {
            let words = Words::new(cx, "agents-journal-problem", &[]);
            rows::problem(ui, cx, "agents journal", &words.state(Tone::Warn, page.events_problem.clone()));
        }
        if page.events.is_empty() {
            return;
        }
        parts::gap(ui);
        let t = page::tokens(ui.ctx(), cx);
        page::group(ui, &t, &cx.t("agents-journal"), |ui| {
            let most = if self.all { page.events.len() } else { FEW };
            for event in page.events.iter().take(most) {
                let text = words::event(cx.i18n, event, &cx.view.snapshot.accounts);
                ui.add(Label::new(text).wrap().selectable(false));
            }
            if page.events.len() > most && ui.add(parts::button(&t, &cx.t("agents-journal-all"), false)).clicked() {
                self.all = true;
            }
        });
    }
}

/// What most clients have in their settings. It has no token: the user saves
/// that in a file, and puts its path here.
fn snippet(cli: &Cli) -> String {
    let mut args: Vec<String> = Vec::new();
    if let Some(root) = &cli.root {
        args.extend(["--root".to_owned(), root.to_string_lossy().into_owned()]);
    }
    args.push("mcp".to_owned());
    let server = json!({
        "command": cli.program.to_string_lossy(),
        "args": args,
        "env": {"TAILSOCKS_MCP_TOKEN_FILE": "PATH-OF-THE-FILE-WITH-THE-TOKEN"},
    });
    let all: Value = json!({"mcpServers": {"tailsocks": server}});
    format!("{all:#}")
}

/// The name of a field for a screen reader.
fn text_field(ui: &mut Ui, cx: &Cx, title: &str, text: &mut String) {
    let edit = TextEdit::singleline(text).char_limit(64);
    rows::field(ui, cx, title, edit);
}

/// Whether two tokens are the same one, as the user has seen it.
fn same(token: &AgentToken, id: &str, rev: i64) -> bool {
    token.id == id && token.rev == rev
}
