//! Signing in on a TV: this computer sends a login key to TailSocks on a TV
//! that shows a code. The accounts page opens this page. The rules and what
//! they protect from are in `docs/TV-SIGNIN.md`. Nothing is sent before the
//! question, and each key is sent only once.

use std::time::{Duration, Instant};

use eframe::egui::{Align, Context, Id, Label, RichText, TextEdit, TextStyle, Ui};
use serde::de::DeserializeOwned;
use tailsocks_backend::protocol::{TvAsk, TvPlan, TvSend, TvStatus, TvTarget};
use tailsocks_backend::{Account, Call, Error, Link};

use self::fields::{KeyField, Kind};
use super::control::forget_undo;
use super::page;
use super::scan::source::Source;
use crate::design::layout;
use crate::design::parts::{self, Group, Row};
use crate::design::{Icon, Tokens, Tone};
use crate::errors::Failure;
use crate::experimental::{self, Feature};
use crate::ui::{Cx, Job};

mod fields;
#[cfg(test)]
mod tests;
mod texts;

/// How long to wait before the layer is asked again after an error.
const AGAIN: Duration = Duration::from_secs(1);
/// Of the fields.
const WIDTH: f32 = 260.0;

/// Whether the page is offered. This is the only place that decides it, for
/// the row that opens the page and for the codes of TVs on the page for QR
/// codes: it is experimental. `open` is for what was sent: it stays until the
/// user has seen how it ended.
pub fn offered(ui: &Ui, cx: &Cx, open: bool) -> bool {
    experimental::shown(ui, cx, Feature::Tv, open)
}

fn parse<T: DeserializeOwned>(result: Result<serde_json::Value, Error>) -> Result<T, Failure> {
    serde_json::from_value(result?).map_err(|e| e.to_string().into())
}

fn key_field() -> Id {
    Id::unique("the key for a TV")
}

fn code_field() -> Id {
    Id::unique("the code of a TV")
}

#[derive(Clone, Copy, PartialEq)]
enum Doing {
    Read,
    Lookup,
    Ask,
}

/// What the user is asked about. Only this is sent, whatever the fields say.
struct Question {
    ask: TvAsk,
    plan: TvPlan,
    kind: Kind,
}

/// The one send, until the user has seen its end.
enum Sent {
    /// The layer has not said yet whether it sends.
    Asked(Job),
    Runs {
        status: TvStatus,
        wait: Option<Job>,
        /// The last wait failed, so the next one has to wait until then.
        again: Option<Instant>,
        /// It was told to stop.
        stop: Option<Job>,
    },
    /// Nobody here knows how it went on.
    Lost(Failure),
    /// The layer says that it sent nothing.
    Refused(Failure),
}

impl Sent {
    fn is_over(&self) -> bool {
        match self {
            Sent::Asked(_) => false,
            Sent::Runs { status, .. } => !status.outcome.is_empty(),
            Sent::Lost(_) | Sent::Refused(_) => true,
        }
    }
}

/// Empty while there is nothing.
#[derive(Default)]
pub struct Screen {
    is_open: bool,
    state: Option<Box<State>>,
}

/// It has no `Debug`: it has the key.
#[derive(Default)]
struct State {
    source: Source,
    code: String,
    /// What the layer says about exactly this code.
    target: Option<TvTarget>,
    lan_only: bool,
    key: String,
    server: String,
    job: Option<(Doing, Job)>,
    /// What the layer was asked about last.
    asked: Option<TvAsk>,
    error: Failure,
    question: Option<Question>,
    sent: Option<Sent>,
    top: bool,
    /// When it was drawn last.
    seen: Option<u64>,
}

impl Screen {
    pub fn is_open(&self) -> bool {
        self.is_open
    }

    /// A key is on its way, or a person at the TV decides.
    fn runs(&self) -> bool {
        self.state.as_ref().and_then(|state| state.sent.as_ref()).is_some_and(|sent| !sent.is_over())
    }

    /// `server` is that of the chosen account, as in Android: the key is most
    /// likely for it. It can be changed.
    pub fn open(&mut self, server: &str) {
        self.is_open = true;
        let state = self.state.get_or_insert_default();
        state.top = true;
        if state.sent.is_none() {
            server.clone_into(&mut state.server);
        }
    }

    /// The same with the code that was read on the page for QR codes. It is
    /// only filled in, and a key that is on its way stays as it is.
    pub fn open_with(&mut self, ui: &Ui, cx: &Cx, code: String) {
        self.open(&server_of(cx));
        if let Some(state) = self.state.as_mut().filter(|state| state.sent.is_none()) {
            state.read(ui, cx, code);
        }
    }

    /// A send goes on in the layer, and can be followed later.
    pub fn close(&mut self, ctx: &Context) {
        self.is_open = false;
        self.forget(ctx);
        if !self.runs() {
            self.state = None;
        }
    }

    /// The same without the window. [`Screen::watch`] does the rest.
    pub fn leave(&mut self) {
        self.is_open = false;
    }

    /// The window calls it with each step, not only when it draws something.
    /// If nobody sees the page, no key and no code is kept.
    pub fn watch(&mut self, ctx: &Context, seen: bool) {
        if !seen || !self.is_open {
            self.forget(ctx);
        }
    }

    fn forget(&mut self, ctx: &Context) {
        if let Some(state) = &mut self.state {
            state.forget(ctx);
        }
    }

    /// Whether [`Screen::entry`] draws its row.
    pub fn is_offered(&self, ui: &Ui, cx: &Cx) -> bool {
        offered(ui, cx, self.state.as_ref().is_some_and(|state| state.sent.is_some()))
    }

    /// The row that opens it.
    pub fn entry(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx) {
        let runs = self.runs();
        if !self.is_offered(ui, cx) {
            return;
        }
        let (title, info) = (cx.t("tv-title"), cx.t("tv-info"));
        let row = Row::new(&title).icon(Icon::Send).info(&info);
        let (line, waits) = (cx.t("tv-line"), cx.t("tv-line-runs"));
        let row = if runs { row.state(Tone::Busy, &waits) } else { row.line(&line) };
        if parts::setting_group(ui, t, cx.i18n, "", |group| group.link(row).clicked()) {
            self.open(&server_of(cx));
            ui.ctx().request_repaint();
        }
    }

    /// See [`Source::take_dropped`]. `false` is also for a closed page.
    pub fn take_dropped(&mut self, ctx: &Context) -> bool {
        let open = self.is_open;
        let state = self.state.as_mut().filter(|state| open && state.sent.is_none() && state.question.is_none());
        // What is dropped while a key is sent must not be taken for a file.
        match state {
            Some(state) => state.source.take_dropped(ctx),
            None => open && !ctx.input(|i| i.raw.dropped_files.is_empty()),
        }
    }

    /// Instead of the header of the accounts page.
    pub fn header(&mut self, ui: &mut Ui, cx: &Cx) {
        let t = Tokens::new(cx.theme);
        if parts::sub_header(ui, &t, cx.i18n, &cx.t("tv-title"), |_| {}) {
            self.close(ui.ctx());
            ui.ctx().request_repaint();
        }
    }

    /// Everything under the header.
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx) {
        let state = self.state.get_or_insert_default();
        let frame = ui.ctx().cumulative_frame_nr();
        if state.seen.replace(frame).is_some_and(|last| frame > last + 1) {
            state.forget(ui.ctx()); // the user was on another page
        }
        if std::mem::take(&mut state.top) {
            ui.scroll_to_cursor(Some(Align::TOP));
        }
        let t = Tokens::new(cx.theme);
        state.update(ui, cx);
        layout::page(ui, |ui| {
            layout::measure(ui, page::MEASURE, |ui| {
                ui.spacing_mut().item_spacing.y = 10.0;
                if state.sent.is_some() { state.sent_ui(ui, &t, cx) } else { state.form(ui, &t, cx) }
            })
        });
        state.ask(ui, &t, cx);
    }
}

/// Empty for Tailscale.
fn server_of(cx: &Cx) -> String {
    cx.account().map(|account: &Account| account.control_url.trim().to_owned()).unwrap_or_default()
}

impl State {
    /// Keeps only what is on its way.
    fn forget(&mut self, ctx: &Context) {
        for id in [key_field(), code_field()] {
            forget_undo(ctx, id);
        }
        self.source.forget();
        (self.code, self.key) = (String::new(), String::new());
        (self.target, self.question, self.job, self.asked) = (None, None, None, None);
        self.error.clear();
    }

    fn call(&mut self, ui: &Ui, cx: &Cx, doing: Doing, call: Call) {
        self.error.clear();
        self.job = Some((doing, cx.call(ui, call)));
    }

    /// Lets the layer read a code. It connects to nothing.
    fn read(&mut self, ui: &Ui, cx: &Cx, code: String) {
        self.code = code.trim().to_owned();
        (self.target, self.lan_only) = (None, false);
        let call = Call::TvRead { code: self.code.clone() };
        self.call(ui, cx, Doing::Read, call);
    }

    fn update(&mut self, ui: &Ui, cx: &Cx) {
        if let Some(text) = self.source.poll(ui.ctx()).filter(|_| self.sent.is_none()) {
            self.question = None;
            if crate::scan::content::is_tv(&text) {
                self.read(ui, cx, text);
            } else {
                // The text may be a key or anything else, so it is not kept.
                (self.code, self.job) = (String::new(), None);
                self.target = Some(TvTarget { error: "not_a_setup_code".into(), ..TvTarget::default() });
            }
        }
        if let Some((doing, result)) = self.job.as_ref().and_then(|(doing, job)| Some((*doing, job.take()?))) {
            self.job = None;
            match doing {
                Doing::Read | Doing::Lookup => match parse::<TvTarget>(result) {
                    Ok(target) => self.target = Some(target),
                    Err(e) => self.error = e,
                },
                Doing::Ask => match (parse::<TvPlan>(result), self.wanted()) {
                    (Ok(plan), Some(ask)) if self.asked.as_ref() == Some(&ask) => {
                        self.question = Some(Question { ask, plan, kind: Kind::of(&self.key) });
                    }
                    (Ok(_), _) => {} // a field was changed meanwhile
                    (Err(e), _) => self.error = e,
                },
            }
        }
        self.follow(ui, cx);
    }

    /// What can be asked about, if everything is complete.
    fn wanted(&self) -> Option<TvAsk> {
        let target = self.target.as_ref().filter(|target| target.error.is_empty())?;
        let relay = target.relay != 0 && !self.lan_only;
        let way = !target.addresses.is_empty() || relay;
        if !way || relay && target.relays.is_empty() || !KeyField::of(&self.key).can_send() {
            return None;
        }
        Some(TvAsk { code: self.code.clone(), server: fields::server(&self.server)?, lan_only: self.lan_only })
    }

    /// Follows the send. The layer is only asked while somebody looks, and it
    /// answers when there is something new.
    fn follow(&mut self, ui: &Ui, cx: &Cx) {
        let next = match &mut self.sent {
            Some(Sent::Asked(job)) => match job.take() {
                Some(Ok(value)) => match parse::<TvStatus>(Ok(value)) {
                    Ok(status) => Some(Sent::Runs { status, wait: None, again: None, stop: None }),
                    Err(e) => Some(Sent::Lost(e)),
                },
                // Only the client's own errors leave open what the layer does.
                Some(Err(e)) if e.code == "client" => Some(Sent::Lost(e.into())),
                Some(Err(e)) => Some(Sent::Refused(e.into())),
                None => None,
            },
            Some(Sent::Runs { status, wait, again, .. }) => match wait.as_ref().and_then(Job::take) {
                Some(result) => {
                    *wait = None;
                    match result {
                        Err(e) if e.code == "not_found" => Some(Sent::Lost(e.into())),
                        Err(_) => {
                            *again = Some(Instant::now() + AGAIN);
                            ui.ctx().request_repaint_after(AGAIN);
                            None
                        }
                        Ok(value) => {
                            match parse::<TvStatus>(Ok(value)) {
                                Ok(new) => *status = new,
                                Err(_) => *again = Some(Instant::now() + AGAIN),
                            }
                            None
                        }
                    }
                }
                None => None,
            },
            _ => None,
        };
        if next.is_some() {
            self.sent = next;
        }
        if let Some(Sent::Runs { status, wait, again, .. }) = &mut self.sent
            && status.outcome.is_empty()
            && wait.is_none()
            && cx.view.link == Link::Connected
        {
            match again.filter(|again| *again > Instant::now()) {
                Some(then) => ui.ctx().request_repaint_after(then.saturating_duration_since(Instant::now())),
                None => {
                    *again = None;
                    *wait = Some(cx.call(ui, Call::TvWait { send: status.send.clone(), seen: status.revision }));
                }
            }
        }
    }

    fn form(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx) {
        self.error.show(ui, cx);
        let connected = cx.view.link == Link::Connected;
        if !connected {
            parts::hint(ui, t, &cx.t("settings-offline"));
        }
        self.source.ui(ui, t, cx.i18n);
        self.code(ui, t, cx, connected && self.job.is_none());
        if let Some((doing, _)) = &self.job {
            parts::waiting(ui, &cx.t(if *doing == Doing::Lookup { "tv-looking-up" } else { "app-working" }));
        }
        let Some(target) = self.target.clone() else { return };
        if !target.error.is_empty() {
            let id = match target.error.as_str() {
                "not_a_setup_code" => "tv-code-other",
                "unsupported_version" => "tv-code-newer",
                _ => "tv-code-damaged",
            };
            return parts::notice(ui, t, Tone::Bad, &cx.t(id), |_| {});
        }
        let can = connected && self.job.is_none();
        self.tv(ui, t, cx, &target, can);
        self.fields(ui, t, cx);
        self.send(ui, t, cx, &target, can);
    }

    /// For a code that was not read from a picture.
    fn code(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, can: bool) {
        let (mut changed, mut check) = (false, false);
        parts::setting_group(ui, t, cx.i18n, "", |group| {
            let (title, info) = (cx.t("tv-code"), cx.t("tv-code-info"));
            group.custom(Row::new(&title).info(&info), WIDTH, |ui| {
                let field = TextEdit::singleline(&mut self.code)
                    .id(code_field())
                    .font(TextStyle::Monospace)
                    .hint_text("TSP2:…");
                changed = ui.add(field.desired_width(ui.available_width())).accessible_name(&title).changed();
            });
            let title = cx.t("tv-check");
            let can = can && !self.code.trim().is_empty();
            check = group.button_if(can, Row::new(&title), &cx.t("tv-check-do")).clicked();
        });
        if changed {
            // Whatever was known, or is asked, is about another code.
            (self.target, self.question, self.job) = (None, None, None);
        }
        if check {
            let code = std::mem::take(&mut self.code);
            self.read(ui, cx, code);
        }
    }

    /// Where the code leads. The relay is only looked up after a click on the
    /// button that names the site.
    fn tv(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, target: &TvTarget, can: bool) {
        let mut lookup = false;
        parts::setting_group(ui, t, cx.i18n, &cx.t("tv-found"), |group| {
            let (title, info) = (cx.t("tv-id"), cx.t("tv-id-info"));
            group.fact(Row::new(&title).line(&target.id).info(&info));
            if !target.addresses.is_empty() {
                let (title, line) = (cx.t("tv-lan"), target.addresses.join(", "));
                group.fact(Row::new(&title).line(&line));
            }
            if !target.addresses.is_empty() && target.relay != 0 {
                let (title, info) = (cx.t("tv-way"), cx.t("tv-way-info"));
                let all = [(false, cx.t("tv-way-both")), (true, cx.t("tv-way-lan"))];
                if let Some(lan_only) = group.choice(Row::new(&title).info(&info), &self.lan_only, &all) {
                    self.lan_only = lan_only;
                }
            }
            if target.relay != 0 && !self.lan_only {
                lookup = relay(group, cx, target, can);
            }
        });
        if lookup {
            let call = Call::TvLookup { code: self.code.clone() };
            self.call(ui, cx, Doing::Lookup, call);
        }
    }

    fn fields(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx) {
        parts::setting_group(ui, t, cx.i18n, &cx.t("tv-key-group"), |group| {
            let (title, info) = (cx.t("tv-key"), cx.t("tv-key-info"));
            let field = KeyField::of(&self.key);
            let line = cx.t(field.id());
            let tone = match field {
                KeyField::Empty => Tone::Plain,
                KeyField::Known => Tone::Good,
                KeyField::Other => Tone::Info,
                _ => Tone::Bad,
            };
            group.custom(Row::new(&title).icon(Icon::Lock).state(tone, &line).info(&info), WIDTH, |ui| {
                let field = TextEdit::singleline(&mut self.key).id(key_field()).password(true);
                ui.add(field.desired_width(ui.available_width())).accessible_name(&title);
            });
            let (title, info) = (cx.t("tv-server"), cx.t("tv-server-info"));
            let wrong = fields::server(&self.server).is_none();
            let line = cx.t(if wrong { "tv-server-bad" } else { "tv-server-line" });
            let tone = if wrong { Tone::Bad } else { Tone::Plain };
            group.custom(Row::new(&title).state(tone, &line).info(&info), WIDTH, |ui| {
                let field = TextEdit::singleline(&mut self.server).hint_text("https://headscale.example");
                ui.add(field.desired_width(ui.available_width())).accessible_name(&title);
            });
        });
    }

    fn send(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, target: &TvTarget, can: bool) {
        let wanted = self.wanted();
        let relay = target.relay != 0 && !self.lan_only && target.relays.is_empty();
        let line = cx.t(match &wanted {
            None if relay => "tv-send-relay-first",
            None => "tv-send-incomplete",
            Some(_) => "tv-send-line",
        });
        let mut ask = false;
        parts::setting_group(ui, t, cx.i18n, "", |group| {
            let title = cx.t("tv-send");
            let row = Row::new(&title).icon(Icon::Send).line(&line);
            ask = group.button_if(can && wanted.is_some(), row, &cx.t("tv-send-do")).clicked();
        });
        if let Some(wanted) = wanted.filter(|_| ask) {
            self.asked = Some(wanted.clone());
            self.call(ui, cx, Doing::Ask, Call::TvAsk(wanted));
        }
    }

    /// The question over the page. Only the click on "yes" sends anything, and
    /// then the key is gone here.
    fn ask(&mut self, ui: &Ui, t: &Tokens, cx: &Cx) {
        let Some(question) = &self.question else { return };
        let title = cx.i18n.tf("tv-ask", &[("id", question.plan.id.as_str().into())]);
        let texts = texts::question(cx.i18n, &question.plan, question.kind);
        let (yes, cancel) = (cx.t("tv-ask-yes"), cx.t("app-cancel"));
        let can = cx.view.link == Link::Connected;
        let dialog = page::Question { id: "send a key to a TV", title: &title, yes: &yes, cancel: &cancel, can };
        let answer = dialog.ask(ui.ctx(), t, |ui| {
            for (tone, text) in &texts {
                ui.add_space(6.0);
                match tone {
                    Tone::Warn | Tone::Bad => page::words(ui, t, *tone, text),
                    _ => _ = ui.add(Label::new(text).wrap()),
                }
            }
        });
        let Some(answer) = answer else { return };
        let question = self.question.take().filter(|_| answer);
        if let Some(Question { ask, plan, .. }) = question {
            let key = std::mem::take(&mut self.key).trim().to_owned();
            self.forget(ui.ctx());
            let call = Call::TvSend(TvSend { ask, token: plan.token, key });
            self.sent = Some(Sent::Asked(cx.call(ui, call)));
        }
    }

    /// Instead of the form, until the user has seen how it ended.
    fn sent_ui(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx) {
        let connected = cx.view.link == Link::Connected;
        let (mut again, mut stopping) = (false, None);
        match &self.sent {
            None => {}
            Some(Sent::Asked(_)) => parts::waiting(ui, &cx.t("tv-sending")),
            Some(Sent::Refused(e)) => again = ended(ui, t, cx, (Tone::Info, cx.t("tv-not-sent"), e.reason(cx.i18n))),
            Some(Sent::Lost(e)) => {
                let why = [texts::UNKNOWN.map(|id| cx.t(id)).join("\n"), e.reason(cx.i18n)].join("\n");
                again = ended(ui, t, cx, (Tone::Unknown, cx.t("tv-unknown"), why));
            }
            Some(Sent::Runs { status, .. }) if !status.outcome.is_empty() => {
                again = ended(ui, t, cx, texts::end(cx.i18n, status));
            }
            Some(Sent::Runs { status, stop, .. }) => {
                if !connected {
                    parts::notice(ui, t, Tone::Unknown, &cx.t("tv-offline"), |_| {});
                }
                let awaiting = status.state == "awaiting";
                if awaiting {
                    compare(ui, t, cx, status);
                } else {
                    let id = match status.path.as_str() {
                        "lan" => "tv-sending-lan",
                        "relay" => "tv-sending-relay",
                        _ => "tv-sending",
                    };
                    parts::waiting(ui, &cx.t(id));
                }
                let text = cx.t(if awaiting { "tv-stop-waiting" } else { "tv-stop" });
                let button = parts::button(t, &text, false);
                if ui.add_enabled(connected && stop.is_none(), button).clicked() {
                    stopping = Some(status.send.clone());
                }
            }
        }
        if let (Some(send), Some(Sent::Runs { stop, .. })) = (stopping, &mut self.sent) {
            *stop = Some(cx.call(ui, Call::TvStop { send }));
        }
        self.stop_failed(ui, cx);
        if again {
            self.sent = None;
            ui.ctx().request_repaint();
        }
    }

    /// If it could not be stopped, it can be tried again.
    fn stop_failed(&mut self, ui: &mut Ui, cx: &Cx) {
        if let Some(Sent::Runs { stop, .. }) = &mut self.sent
            && let Some(Err(e)) = stop.as_ref().and_then(Job::take)
        {
            *stop = None;
            self.error = e.into();
        }
        if self.sent.as_ref().is_some_and(|sent| !sent.is_over()) {
            self.error.show(ui, cx);
        }
    }
}

/// Returns whether to look the relay up.
fn relay(group: &mut Group, cx: &Cx, target: &TvTarget, can: bool) -> bool {
    let (title, info) = (cx.t("tv-relay"), cx.t("tv-relay-info"));
    if !target.relays.is_empty() {
        let line = target.relays.join(", ");
        group.fact(Row::new(&title).line(&line).info(&info));
        return false;
    }
    // As text, so that no language writes it like an amount.
    let line = cx.i18n.tf("tv-relay-number", &[("number", target.relay.to_string().into())]);
    group.button_if(can, Row::new(&title).line(&line).info(&info), &cx.t("tv-relay-lookup")).clicked()
}

/// The digits that have to be the same on the TV.
fn compare(ui: &mut Ui, t: &Tokens, cx: &Cx, status: &TvStatus) {
    parts::card(ui, t, |ui| {
        ui.spacing_mut().item_spacing.y = 8.0;
        let digits = RichText::new(fields::digits(&status.digits)).monospace().strong().size(40.0);
        ui.add(Label::new(digits.color(t.text)));
        parts::title(ui, t, &cx.t("tv-compare"));
        let never = cx.t("tv-compare-never");
        page::words(ui, t, Tone::Warn, &never);
        let way = match (status.path.as_str(), status.address.as_str()) {
            ("relay", _) => cx.t("tv-over-relay"),
            (_, "") => String::new(),
            (_, address) => cx.i18n.tf("tv-over-lan", &[("address", address.into())]),
        };
        parts::waiting(ui, &cx.t("tv-awaiting"));
        if !way.is_empty() {
            parts::hint(ui, t, &way);
        }
    });
}

/// Returns whether the user wants to send another key.
fn ended(ui: &mut Ui, t: &Tokens, cx: &Cx, (tone, title, why): (Tone, String, String)) -> bool {
    parts::notice(ui, t, tone, &title, |ui| {
        for line in why.lines() {
            ui.add(Label::new(line).wrap());
        }
    });
    ui.add(parts::button(t, &cx.t("tv-again"), false)).clicked()
}
