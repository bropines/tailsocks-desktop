//! TailCat tunnels, which need no account. The page opens from a row of the
//! page for programs. What it shows comes only from the layer.

use std::time::{Duration, Instant};

use eframe::egui::{Context, Id, Label, Ui};
use serde_json::Value;
use tailsocks_backend::protocol::{Tailcat, TailcatPlan, TailcatSettings, TailcatText, TailcatTunnel};
use tailsocks_backend::{Call, Link};

use self::code::Wanted;
use self::form::Form;
use super::{alerts, page};
use crate::design::layout;
use crate::design::parts::{self, Group, Row};
use crate::design::{Icon, Tokens, Tone};
use crate::errors::Failure;
use crate::scan::tailcat::Found;
use crate::ui::{Cx, Job, Page};

mod code;
mod events;
mod form;
#[cfg(test)]
mod more_tests;
mod paste;
mod question;

/// How long a button says that it has copied something.
const COPIED: Duration = Duration::from_secs(2);

/// It is not copied but shown as a QR code.
const CODE: &str = "the QR code";

/// What is open under the header.
#[derive(Default)]
enum Part {
    #[default]
    List,
    /// The ID of the tunnel.
    Tunnel(String),
    Form(Box<Form>),
}

/// What the answer of a call is for.
#[derive(Clone, Copy, PartialEq)]
enum Doing {
    Read,
    Save,
    Ask,
    Copy(&'static str),
    /// Shows it as a QR code if it is still wanted.
    Code,
    Remove,
    /// The change comes as a snapshot.
    Other,
}

enum Question {
    Start(TailcatPlan),
    Remove(String),
    /// A new address for the server with this ID.
    Create(String),
    /// Saves a server for anyone with its address.
    Anyone(TailcatSettings),
    Code(Wanted),
}

#[derive(Default)]
pub struct Screen {
    /// The page is open instead of the one for programs.
    pub open: bool,
    part: Part,
    job: Option<(Doing, Job)>,
    error: Failure,
    question: Option<Question>,
    /// What was copied last. Its text is only in the clipboard.
    copied: Option<(&'static str, Instant)>,
    /// The QR code is asked for, and comes as [`Doing::Code`].
    wanted: Option<Wanted>,
    /// The QR code that can be seen. See the module for when it ends.
    code: Option<code::Shown>,
    events: events::Events,
    /// The form was filled in while a call ran, so its answer opens nothing.
    filled: bool,
}

/// The answer of [`Call::TailcatSave`].
#[derive(serde::Deserialize)]
struct Saved {
    id: String,
}

/// The line of [`Screen::warning`].
fn warning_id() -> Id {
    Id::unique("a TailCat tunnel waits for an answer")
}

fn tailcat<'a>(cx: &Cx<'a>) -> Option<&'a Tailcat> {
    cx.view.snapshot.tailcat.as_ref()
}

fn read<T: serde::de::DeserializeOwned>(value: Value) -> Result<T, Failure> {
    serde_json::from_value(value).map_err(|e| Failure::from(e.to_string()))
}

/// Returns whether its button was clicked. What it copies is asked for then.
fn copy_row(group: &mut Group, cx: &Cx, row: Row, can: bool, copied: bool) -> bool {
    let text = cx.t(if copied { "apps-copied" } else { "apps-copy" });
    group.button_if(can, row, &text).clicked()
}

impl Screen {
    /// Each part has its own place to which it is scrolled.
    pub fn open_part(&self) -> &'static str {
        match (self.open, &self.part) {
            (false, _) => "",
            (true, Part::List) => "tailcat",
            (true, Part::Tunnel(_)) => "tailcat tunnel",
            (true, Part::Form(_)) => "tailcat form",
        }
    }

    /// The row on the page for programs.
    pub fn row(&mut self, ui: &mut Ui, cx: &Cx) {
        let t = &Tokens::new(cx.theme);
        let all = tailcat(cx).map(|all| all.tunnels.as_slice()).unwrap_or_default();
        let on = all.iter().filter(|tunnel| tunnel.state != "stopped").count();
        let line = match (cx.view.link == Link::Connected, all.len()) {
            (false, _) => cx.t("tailcat-state-offline"),
            (true, 0) if tailcat(cx).is_none() => cx.t("tailcat-unknown"),
            (true, 0) => cx.t("tailcat-row-none"),
            (true, count) => cx.i18n.tf("tailcat-row", &[("on", on.into()), ("count", count.into())]),
        };
        let title = cx.t("tailcat-title");
        parts::setting_group(ui, t, cx.i18n, "", |group| {
            if group.link(Row::new(&title).icon(Icon::Tunnel).line(&line)).clicked() {
                self.open = true;
            }
        });
    }

    pub fn header(&mut self, ui: &mut Ui, cx: &Cx) {
        let t = Tokens::new(cx.theme);
        let title = match &self.part {
            Part::List => cx.t("tailcat-title"),
            Part::Form(_) => cx.t("tailcat-form-title"),
            Part::Tunnel(id) => self.tunnel(cx, id).map_or_else(|| cx.t("tailcat-title"), |tunnel| tunnel.name.clone()),
        };
        let can_add = matches!(self.part, Part::List) && tailcat(cx).is_some();
        let mut add = false;
        let back = parts::sub_header(ui, &t, cx.i18n, &title, |ui| {
            if can_add {
                add = parts::icon_button(ui, &t, Icon::Plus, &cx.t("tailcat-add"), true).clicked();
            }
        });
        if add {
            self.show(Part::Form(Box::default()));
        } else if back {
            if matches!(self.part, Part::List) {
                self.open = false;
            }
            self.show(Part::List);
        }
        if add || back {
            ui.ctx().request_repaint();
        }
    }

    /// Nothing of the old part is left, also no question and no secret.
    fn show(&mut self, part: Part) {
        self.part = part;
        self.question = None;
        self.error.clear();
        self.events = events::Events::default();
        self.forget_code();
    }

    /// Opens the form for a new client with what was in a QR code. It saves
    /// and starts nothing.
    pub fn fill(&mut self, found: Found) {
        self.show(Part::Form(Box::new(Form::from(found))));
        (self.open, self.filled) = (true, self.job.is_some());
    }

    fn forget_code(&mut self) {
        (self.code, self.wanted) = (None, None);
        self.question.take_if(|question| matches!(question, Question::Code(_)));
    }

    /// Call it before each frame, and when the window gets hidden. `shown`
    /// says whether the page for programs is the one of the window.
    pub fn watch(&mut self, ctx: &Context, hidden: bool, shown: bool) {
        let (minimized, occluded) = ctx.input(|i| (i.viewport().minimized, i.viewport().occluded));
        if !shown || !self.open || super::admin::is_unseen(hidden, minimized) || occluded == Some(true) {
            self.forget_code();
        }
    }

    fn tunnel<'a>(&self, cx: &Cx<'a>, id: &str) -> Option<&'a TailcatTunnel> {
        tailcat(cx)?.tunnels.iter().find(|tunnel| tunnel.id == id)
    }

    fn call(&mut self, ui: &Ui, cx: &Cx, doing: Doing, call: Call) {
        self.error.clear();
        self.job = Some((doing, cx.call(ui, call)));
    }

    fn update(&mut self, ui: &Ui) {
        let Some((doing, answer)) = self.job.as_ref().and_then(|(doing, job)| Some((*doing, job.take()?))) else {
            return;
        };
        self.job = None;
        let stays = std::mem::take(&mut self.filled) && matches!(doing, Doing::Read | Doing::Save | Doing::Remove);
        let done = answer.map_err(Failure::from);
        if let Err(e) = done.and_then(|value| if stays { Ok(()) } else { self.answered(ui, doing, value) }) {
            self.error = e;
        }
    }

    fn answered(&mut self, ui: &Ui, doing: Doing, value: Value) -> Result<(), Failure> {
        match doing {
            Doing::Code => {
                let text = read::<TailcatText>(value)?.text;
                let here = |wanted: &Wanted| matches!(&self.part, Part::Tunnel(id) if *id == wanted.tunnel);
                let wanted = self.wanted.take().filter(here);
                self.code = wanted.map(|wanted| code::Shown::new(wanted, &text));
            }
            Doing::Read => self.part = Part::Form(Box::new(Form::from(read::<TailcatSettings>(value)?))),
            Doing::Save => self.part = Part::Tunnel(read::<Saved>(value)?.id),
            Doing::Remove => self.part = Part::List,
            Doing::Ask => {
                let plan: TailcatPlan = read(value)?;
                // The person may have gone to another tunnel meanwhile.
                if matches!(&self.part, Part::Tunnel(id) if *id == plan.id) {
                    self.question = Some(Question::Start(plan));
                }
            }
            Doing::Copy(what) => {
                ui.copy_text(read::<TailcatText>(value)?.text);
                self.copied = Some((what, Instant::now()));
                ui.ctx().request_repaint_after(COPIED);
            }
            Doing::Other => {}
        }
        Ok(())
    }

    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx) {
        self.update(ui);
        let t = &Tokens::new(cx.theme);
        self.check_code(cx);
        layout::page(ui, |ui| layout::measure(ui, page::MEASURE, |ui| self.content(ui, cx, t)));
        self.ask(ui, cx, t);
        let tunnel = if let Part::Tunnel(id) = &self.part { self.tunnel(cx, id) } else { None };
        self.code.take_if(|code| !code.ui(ui, cx, t, tunnel));
        if !matches!(self.part, Part::Form(_)) {
            super::control::forget_undo(ui.ctx(), paste::address_id()); // of a form that is gone
        }
    }

    /// Nothing is asked or waited for any more if it is not as the user was
    /// told. A code that is shown does the same itself.
    fn check_code(&mut self, cx: &Cx) {
        let wanted = match &self.question {
            Some(Question::Code(wanted)) => Some(wanted),
            _ => self.wanted.as_ref(),
        };
        if wanted.is_some_and(|wanted| !wanted.is_true(cx, self.tunnel(cx, &wanted.tunnel))) {
            self.forget_code();
        }
    }

    /// Only with a list of keys there is no question.
    fn want_code(&mut self, ui: &Ui, cx: &Cx, wanted: Wanted) {
        let call =
            Call::TailcatCopy { id: wanted.tunnel.clone(), what: "address".into(), access: wanted.access.clone() };
        self.call(ui, cx, Doing::Code, call);
        self.wanted = Some(wanted);
    }

    fn content(&mut self, ui: &mut Ui, cx: &Cx, t: &Tokens) {
        let Some(all) = tailcat(cx) else {
            return parts::hint(ui, t, &cx.t("tailcat-unknown"));
        };
        if !all.problem.is_empty() {
            page::words(ui, t, Tone::Bad, &all.problem);
            parts::gap(ui);
        }
        self.error.show(ui, cx);
        if self.job.is_some() {
            parts::waiting(ui, &cx.t("app-working"));
        }
        let can = cx.view.link == Link::Connected && self.job.is_none();
        match &mut self.part {
            Part::List => self.list(ui, cx, t, &all.tunnels),
            Part::Form(form) => {
                let Some(settings) = form.ui(ui, t, cx.i18n, can) else { return };
                if settings.kind == "server" && !question::is_listed(&settings.access) {
                    self.question = Some(Question::Anyone(settings));
                } else {
                    self.call(ui, cx, Doing::Save, Call::TailcatSave(settings));
                }
            }
            Part::Tunnel(id) => {
                let id = id.clone();
                match all.tunnels.iter().find(|tunnel| tunnel.id == id) {
                    Some(tunnel) => self.one(ui, cx, t, tunnel, can),
                    None => parts::hint(ui, t, &cx.t("tailcat-gone")),
                }
            }
        }
    }

    fn list(&mut self, ui: &mut Ui, cx: &Cx, t: &Tokens, all: &[TailcatTunnel]) {
        ui.horizontal(|ui| {
            parts::title(ui, t, &cx.t("tailcat-tunnels"));
            parts::info(ui, t, cx.i18n, &cx.t("tailcat-title"), &cx.t("tailcat-about"));
        });
        if all.is_empty() {
            let (title, line, add) = (cx.t("tailcat-none"), cx.t("tailcat-none-line"), cx.t("tailcat-add"));
            if parts::empty_state(ui, t, Icon::Tunnel, &title, &line, Some(&add)) {
                self.show(Part::Form(Box::default()));
            }
            return;
        }
        let mut open = None;
        parts::setting_group(ui, t, cx.i18n, "", |group| {
            for (n, tunnel) in all.iter().enumerate() {
                let (tone, line) = question::state(cx.i18n, tunnel, cx.view.link == Link::Connected);
                // Rows need different titles, and names may be the same.
                let same = all[..n].iter().filter(|other| other.name == tunnel.name).count();
                let title = if same > 0 { format!("{} ({})", tunnel.name, tunnel.id) } else { tunnel.name.clone() };
                if group.link(Row::new(&title).icon(Icon::Tunnel).state(tone, &line)).clicked() {
                    open = Some(tunnel.id.clone());
                }
            }
        });
        if let Some(id) = open {
            self.show(Part::Tunnel(id));
        }
    }

    fn one(&mut self, ui: &mut Ui, cx: &Cx, t: &Tokens, tunnel: &TailcatTunnel, can: bool) {
        let mut clicked = None;
        let id = || tunnel.id.clone();
        let (idle, server) = (question::can_change(tunnel), tunnel.kind == "server");
        let known = server || tunnel.kind == "client";
        parts::setting_group(ui, t, cx.i18n, "", |group| {
            let (tone, line) = question::state(cx.i18n, tunnel, cx.view.link == Link::Connected);
            let title = cx.t("tailcat-state");
            let row = Row::new(&title).icon(Icon::Power).state(tone, &line);
            if idle && known {
                let can = can && (!server || tunnel.address);
                if group.button_if(can, row, &cx.t("tailcat-start")).clicked() {
                    clicked = Some((Doing::Ask, Call::TailcatAsk { id: id() }));
                }
            } else if group.button_if(can, row, &cx.t("tailcat-stop")).clicked() {
                clicked = Some((Doing::Other, Call::TailcatStop { id: id() }));
            }
            if idle && tunnel.state != "stopped" {
                // It is wanted. Without this it would be tried again later.
                let (title, line) = (cx.t("tailcat-give-up"), cx.t("tailcat-give-up-line"));
                if group.button_if(can, Row::new(&title).line(&line), &cx.t("tailcat-stop")).clicked() {
                    clicked = Some((Doing::Other, Call::TailcatStop { id: id() }));
                }
            }
        });
        if !tunnel.problem.is_empty() {
            page::words(ui, t, if idle { Tone::Bad } else { Tone::Warn }, &tunnel.problem);
        }
        parts::gap(ui);
        let (mut copy, mut create) = (None, false);
        if server {
            (copy, create) = self.server(ui, cx, t, tunnel, can);
        } else if known {
            copy = self.client(ui, cx, t, tunnel, can);
        }
        if known {
            parts::gap(ui);
        }
        let mut code = None;
        match copy {
            Some(CODE) => code = Some(Wanted::new(cx, tunnel)),
            Some(what) => {
                let call = Call::TailcatCopy { id: id(), what: what.into(), access: String::new() };
                clicked = Some((Doing::Copy(what), call));
            }
            None => {}
        }
        if create {
            self.question = Some(Question::Create(id()));
        }
        let first = (!idle).then(|| cx.t("tailcat-stop-first"));
        let mut remove = false;
        parts::setting_group(ui, t, cx.i18n, "", |group| {
            if !tunnel.relays.is_empty() {
                let (title, line) = (cx.t("tailcat-relay"), tunnel.relays.join(", "));
                let row = Row::new(&title).line(&line);
                if !tunnel.looked_up {
                    group.fact(row);
                } else if group.button_if(can && idle, row, &cx.t("tailcat-relay-forget")).clicked() {
                    clicked = Some((Doing::Other, Call::TailcatForget { id: id() }));
                }
            }
            let (change, delete) = (cx.t("tailcat-change"), cx.t("tailcat-remove"));
            let row = Row::new(&change).blocked(first.as_deref());
            if known && group.button_if(can, row, &cx.t("tailcat-change-do")).clicked() {
                clicked = Some((Doing::Read, Call::TailcatGet { id: id() }));
            }
            let row = Row::new(&delete).blocked(first.as_deref());
            remove = group.button_if(can, row, &cx.t("tailcat-remove-do")).clicked();
        });
        if remove {
            self.question = Some(Question::Remove(id()));
        }
        parts::gap(ui);
        self.events.ui(ui, cx, t, tunnel);
        match (clicked, code) {
            (Some((doing, call)), _) => self.call(ui, cx, doing, call),
            (None, Some(wanted)) if wanted.needs_question() => self.question = Some(Question::Code(wanted)),
            (None, Some(wanted)) => self.want_code(ui, cx, wanted),
            (None, None) => {}
        }
    }

    /// For the command and the QR code.
    fn more_rows(&self, group: &mut Group, cx: &Cx, can: bool, copy: &mut Option<&'static str>) {
        let copied = self.copied.is_some_and(|(last, at)| last == "command" && at.elapsed() < COPIED);
        let (title, info) = (cx.t("cat-command"), cx.t("cat-command-info"));
        if copy_row(group, cx, Row::new(&title).icon(Icon::Lock).info(&info), can, copied) {
            *copy = Some("command");
        }
        let (title, info) = (cx.t("cat-qr"), cx.t("cat-qr-info"));
        if group.button_if(can, Row::new(&title).icon(Icon::Lock).info(&info), &cx.t("cat-qr-show")).clicked() {
            *copy = Some(CODE);
        }
    }

    /// The ports of a client, and what can be copied. Returns what to copy.
    fn client(&self, ui: &mut Ui, cx: &Cx, t: &Tokens, tunnel: &TailcatTunnel, can: bool) -> Option<&'static str> {
        let copied = |what: &str| self.copied.is_some_and(|(last, at)| last == what && at.elapsed() < COPIED);
        let mut copy = None;
        parts::setting_group(ui, t, cx.i18n, &cx.t("tailcat-here"), |group| {
            for forward in &tunnel.forwards {
                let to = if forward.udp { "tailcat-to-udp" } else { "tailcat-to" };
                let line = cx.i18n.tf(to, &[("to", forward.to.as_str().into())]);
                group.fact(Row::new(&forward.from).icon(Icon::Plug).line(&line));
            }
            if !tunnel.socks.is_empty() {
                let (title, info) = (cx.t("tailcat-socks"), cx.t("tailcat-socks-info"));
                let row = Row::new(&title).icon(Icon::Plug).line(&tunnel.socks).info(&info);
                if copy_row(group, cx, row, can, copied("socks")) {
                    copy = Some("socks");
                }
            }
        });
        parts::gap(ui);
        parts::setting_group(ui, t, cx.i18n, &cx.t("tailcat-server"), |group| {
            for (what, title, info) in
                [("address", "tailcat-address", "tailcat-address-info"), ("key", "tailcat-key", "tailcat-key-info")]
            {
                let (title, info) = (cx.t(title), cx.t(info));
                if copy_row(group, cx, Row::new(&title).icon(Icon::Lock).info(&info), can, copied(what)) {
                    copy = Some(what);
                }
            }
            self.more_rows(group, cx, can, &mut copy);
        });
        copy
    }

    /// What a server makes reachable, and for whom. Returns what to copy, and
    /// whether to ask about a new address.
    fn server(
        &self,
        ui: &mut Ui,
        cx: &Cx,
        t: &Tokens,
        tunnel: &TailcatTunnel,
        can: bool,
    ) -> (Option<&'static str>, bool) {
        let copied = self.copied.is_some_and(|(last, at)| last == "address" && at.elapsed() < COPIED);
        let (mut copy, mut create) = (None, false);
        let first = (!question::can_change(tunnel)).then(|| cx.t("tailcat-stop-first"));
        parts::setting_group(ui, t, cx.i18n, &cx.t("tailcat-for-clients"), |group| {
            for (title, targets) in [("tailcat-targets", &tunnel.targets), ("tailcat-udp-targets", &tunnel.udp_targets)]
            {
                if !targets.is_empty() || title == "tailcat-targets" && tunnel.udp_targets.is_empty() {
                    let (title, line) = (cx.t(title), targets.join(", "));
                    group.fact(Row::new(&title).icon(Icon::Plug).line(&line));
                }
            }
            let (title, line) = (cx.t("tailcat-who"), question::who(cx.i18n, &tunnel.access, tunnel.keys));
            let tone = if question::is_listed(&tunnel.access) { Tone::Plain } else { Tone::Warn };
            group.fact(Row::new(&title).icon(Icon::User).state(tone, &line));
            let (title, info) = (cx.t("tailcat-own-address"), cx.t("tailcat-own-address-info"));
            if tunnel.address {
                let row = Row::new(&title).icon(Icon::Lock).info(&info);
                if copy_row(group, cx, row, can, copied) {
                    copy = Some("address");
                }
                self.more_rows(group, cx, can, &mut copy);
            }
            let title = cx.t(if tunnel.address { "tailcat-new-address" } else { "tailcat-no-address" });
            let row = Row::new(&title).blocked(first.as_deref());
            create = group.button_if(can, row, &cx.t("tailcat-create")).clicked();
        });
        (copy, create)
    }

    /// The question over the page. Each needs a click.
    fn ask(&mut self, ui: &Ui, cx: &Cx, t: &Tokens) {
        let Some(asked) = &self.question else { return };
        let (title, yes, texts) = match asked {
            Question::Start(plan) => {
                let title = cx.i18n.tf("tailcat-ask-start", &[("name", plan.name.as_str().into())]);
                (title, cx.t("tailcat-start-yes"), question::texts(cx.i18n, plan))
            }
            Question::Remove(_) => {
                let text = (Tone::Plain, cx.t("tailcat-ask-remove-text"));
                (cx.t("tailcat-ask-remove"), cx.t("tailcat-remove-yes"), vec![text])
            }
            Question::Create(_) => {
                let texts = [
                    (Tone::Plain, "tailcat-ask-create-site"),
                    (Tone::Warn, "tailcat-plan-outside"),
                    (Tone::Plain, "tailcat-ask-create-old"),
                ];
                let texts = texts.map(|(tone, id)| (tone, cx.t(id))).to_vec();
                (cx.t("tailcat-ask-create"), cx.t("tailcat-create-yes"), texts)
            }
            Question::Anyone(settings) => {
                let ports = [("ports", settings.ports.as_str().into())];
                let text = (Tone::Bad, cx.i18n.tf("tailcat-ask-anyone-text", &ports));
                (cx.t("tailcat-ask-anyone"), cx.t("tailcat-anyone-yes"), vec![text])
            }
            Question::Code(wanted) => (cx.t("cat-qr-ask"), cx.t("cat-qr-yes"), vec![(Tone::Bad, wanted.risk(cx))]),
        };
        let can = cx.view.link == Link::Connected && self.job.is_none();
        let dialog = page::Question { id: "tailcat", title: &title, yes: &yes, cancel: &cx.t("app-cancel"), can };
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
        match self.question.take() {
            Some(Question::Start(plan)) if answer => {
                self.call(ui, cx, Doing::Other, Call::TailcatStart { id: plan.id, token: plan.token });
            }
            Some(Question::Remove(id)) if answer => {
                self.call(ui, cx, Doing::Remove, Call::TailcatRemove { id });
            }
            Some(Question::Create(id)) if answer => {
                self.call(ui, cx, Doing::Other, Call::TailcatCreate { id });
            }
            Some(Question::Anyone(settings)) if answer => {
                self.call(ui, cx, Doing::Save, Call::TailcatSave(settings));
            }
            Some(Question::Code(wanted)) if answer => self.want_code(ui, cx, wanted),
            _ => {}
        }
    }

    /// For every page: a tunnel does not run until the user has answered.
    pub fn warning(&mut self, ui: &mut Ui, cx: &mut Cx) {
        let shown = self.open && *cx.page == Page::Apps;
        if shown || cx.view.link != Link::Connected {
            return;
        }
        let waits = |tunnel: &&TailcatTunnel| tunnel.state == "ask";
        let Some(tunnel) = tailcat(cx).and_then(|all| all.tunnels.iter().find(waits)) else { return };
        let t = &Tokens::new(cx.theme);
        let title = cx.i18n.tf("tailcat-waits", &[("name", tunnel.name.as_str().into())]);
        let line = warning_id();
        let open = ui.data(|data| data.get_temp::<bool>(line)).unwrap_or_default();
        let mut show = false;
        let clicked = alerts::line(ui, t, cx.i18n, (line, Tone::Warn, open), ["", &title, ""], |ui| {
            ui.add(Label::new(cx.t("tailcat-waits-text")).wrap());
            show = ui.add(parts::button(t, &cx.t("tailcat-waits-show"), false)).clicked();
        });
        if clicked {
            ui.data_mut(|data| data.insert_temp(line, !open));
        }
        ui.add_space(8.0);
        if show {
            self.show(Part::Tunnel(tunnel.id.clone()));
            self.open = true;
            *cx.page = Page::Apps;
        }
    }
}

#[cfg(test)]
mod tests {
    use std::sync::Arc;

    use serde_json::{json, to_value};
    use tailsocks_backend::Error;
    use tailsocks_backend::protocol::TailcatForward;

    use super::super::nodes::testing::{Window, account};
    use super::*;

    fn tunnel(state: &str) -> TailcatTunnel {
        TailcatTunnel {
            id: "t1".into(),
            name: "Server".into(),
            kind: "client".into(),
            state: state.into(),
            forwards: vec![TailcatForward { from: "127.0.0.1:8080".into(), to: "80".into(), udp: false }],
            socks: "127.0.0.1:1080".into(),
            relays: vec!["derp.lan (192.0.2.1)".into()],
            looked_up: true,
            ..TailcatTunnel::default()
        }
    }

    fn set(window: &Window, tunnels: Vec<TailcatTunnel>) {
        let mut view = window.fake.view.lock().unwrap();
        let mut snapshot = (*view.snapshot).clone();
        snapshot.tailcat = Some(Tailcat { tunnels, problem: String::new() });
        view.snapshot = Arc::new(snapshot);
    }

    fn window(state: &str) -> Window {
        let mut window = Window::new(vec![account(0)]);
        window.size = eframe::egui::vec2(536.0, 900.0);
        set(&window, vec![tunnel(state)]);
        window
    }

    fn sent(window: &Window) -> Vec<Value> {
        window.fake.calls.lock().unwrap().iter().map(|call| to_value(call).unwrap()).collect()
    }

    fn on(part: Part) -> Screen {
        Screen { open: true, part, ..Screen::default() }
    }

    fn plan() -> Value {
        json!({
            "id": "t1", "token": "token of the plan", "name": "Server", "kind": "client", "socks": "127.0.0.1:1080",
            "forwards": [{"from": "127.0.0.1:8080", "to": "80"}], "site": "tailcat.dev", "protected": ["Home"],
        })
    }

    #[test]
    fn starts_only_after_a_yes_to_the_plan_of_the_layer() {
        let mut window = window("stopped");
        let mut screen = on(Part::Tunnel("t1".into()));
        let start = json!({"method": "tailcat.start", "params": {"id": "t1", "token": "token of the plan"}});
        let ask = json!({"method": "tailcat.ask", "params": {"id": "t1"}});
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
        for yes in [false, true] {
            window.fake.calls.lock().unwrap().clear();
            window.fake.answers.lock().unwrap().push(Ok(plan()));
            window.click("Start…", &mut draw);
            assert_eq!(sent(&window), std::slice::from_ref(&ask));
            assert!(window.shows("tailcat.dev") && window.shows("Home") && window.shows("127.0.0.1:8080"));
            let outside = window.i18n.t("tailcat-plan-outside");
            assert!(window.shows(&outside), "{:?}", window.texts());
            window.click(if yes { "Start" } else { "Cancel" }, &mut draw);
            assert!(!window.shows(&outside));
            if yes {
                assert_eq!(sent(&window), [ask.clone(), start.clone()]);
            } else {
                assert_eq!(sent(&window), std::slice::from_ref(&ask), "it was only asked");
            }
        }
        assert!(window.shows(&window.i18n.t("tailcat-state-stopped")), "only the layer says that it runs");

        // A plan that is not possible shows why, and asks nothing.
        let refused =
            Error { reason_code: String::new(), code: "wrong_state".into(), message: "TUN or its block is on".into() };
        window.fake.answers.lock().unwrap().push(Err(refused));
        window.click("Start…", &mut draw);
        assert!(window.shows("TUN or its block is on") && !window.shows("tailcat.dev"));
    }

    #[test]
    fn one_that_runs_can_only_be_stopped() {
        for state in ["starting", "connected", "no_answer", "waiting", "a new state"] {
            let mut window = window(state);
            let mut screen = on(Part::Tunnel("t1".into()));
            let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
            window.click("Stop", &mut draw);
            for button in ["tailcat-change-do", "tailcat-remove-do", "tailcat-relay-forget"] {
                let text = window.i18n.t(button);
                window.click(&text, &mut draw);
            }
            assert_eq!(sent(&window), [json!({"method": "tailcat.stop", "params": {"id": "t1"}})], "{state}");
            assert!(!window.shows("Start…"), "{state}");
        }
    }

    #[test]
    fn removing_needs_a_yes() {
        let mut window = window("stopped");
        let mut screen = on(Part::Tunnel("t1".into()));
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
        let remove = window.i18n.t("tailcat-remove-do");
        window.click(&remove, &mut draw);
        window.click("Cancel", &mut draw);
        assert!(sent(&window).is_empty());
        window.click(&remove, &mut draw);
        let yes = window.i18n.t("tailcat-remove-yes");
        window.click(&yes, &mut draw);
        assert_eq!(sent(&window), [json!({"method": "tailcat.remove", "params": {"id": "t1"}})]);
        assert!(matches!(screen.part, Part::List));
    }

    #[test]
    fn a_secret_only_gets_into_the_clipboard_after_a_click() {
        let mut window = window("connected");
        let mut screen = on(Part::Tunnel("t1".into()));
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
        window.settle(&mut draw);
        assert!(window.copied.is_none() && sent(&window).is_empty());
        for (what, title) in [("socks", "tailcat-socks"), ("address", "tailcat-address"), ("key", "tailcat-key")] {
            window.fake.calls.lock().unwrap().clear();
            let text = format!("the secret {what}");
            window.fake.answers.lock().unwrap().push(Ok(json!({ "text": text })));
            let name = format!("Copy: {}", window.i18n.t(title));
            window.click_named(&name, &mut draw);
            assert_eq!(sent(&window), [json!({"method": "tailcat.copy", "params": {"id": "t1", "what": what}})]);
            assert_eq!(window.copied.as_deref(), Some(text.as_str()));
            assert!(!window.shows("the secret"), "{:?}", window.texts());
        }
    }

    #[test]
    fn a_new_one_is_saved_and_shown_but_not_started() {
        let mut window = window("stopped");
        set(&window, vec![]);
        let mut screen = on(Part::List);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
        let add = window.i18n.t("tailcat-add");
        window.click(&add, &mut draw);
        let save = window.i18n.t("tailcat-form-save");
        window.click(&save, &mut draw);
        assert!(sent(&window).is_empty(), "there is nothing in it yet");
        assert!(matches!(screen.part, Part::Form(_)));

        let old = json!({"id": "t1", "name": "Server", "kind": "client", "forwards": "8080", "socks": 1080});
        screen.part = Part::Form(Box::new(Form::from(read::<TailcatSettings>(old.clone()).ok().unwrap())));
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
        window.fake.answers.lock().unwrap().push(Ok(json!({"id": "t1"})));
        window.click(&save, &mut draw);
        assert_eq!(sent(&window), [json!({"method": "tailcat.save", "params": old})]);
        assert!(matches!(&screen.part, Part::Tunnel(id) if id == "t1"));
    }

    fn server(address: bool) -> TailcatTunnel {
        TailcatTunnel {
            kind: "server".into(),
            forwards: vec![],
            socks: String::new(),
            targets: vec!["127.0.0.1:22".into(), "127.0.0.1:8080".into()],
            access: "anyone".into(),
            address,
            ..tunnel("stopped")
        }
    }

    #[test]
    fn a_server_gets_its_address_only_after_a_yes_that_names_the_site() {
        let mut window = window("stopped");
        set(&window, vec![server(false)]);
        let mut screen = on(Part::Tunnel("t1".into()));
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
        window.click("Start…", &mut draw);
        assert!(sent(&window).is_empty(), "it has no address yet");
        let (create, yes) = (window.i18n.t("tailcat-create"), window.i18n.t("tailcat-create-yes"));
        window.click(&create, &mut draw);
        assert!(window.shows("tailcat.dev") && window.shows(&window.i18n.t("tailcat-plan-outside")));
        window.click("Cancel", &mut draw);
        assert!(sent(&window).is_empty(), "it was only asked");
        window.click(&create, &mut draw);
        window.click(&yes, &mut draw);
        assert_eq!(sent(&window), [json!({"method": "tailcat.create", "params": {"id": "t1"}})]);

        set(&window, vec![server(true)]);
        window.fake.calls.lock().unwrap().clear();
        window.click("Start…", &mut draw);
        assert_eq!(sent(&window), [json!({"method": "tailcat.ask", "params": {"id": "t1"}})]);
        assert!(window.shows("127.0.0.1:22, 127.0.0.1:8080"), "{:?}", window.texts());
        assert!(window.shows(&window.i18n.t("tailcat-who-anyone")), "{:?}", window.texts());
    }

    #[test]
    fn letting_anyone_in_has_a_question_of_its_own() {
        let mut window = window("stopped");
        let mut screen = on(Part::Form(Box::new(form::for_anyone())));
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
        let (save, yes) = (window.i18n.t("tailcat-form-save"), window.i18n.t("tailcat-anyone-yes"));
        window.click(&save, &mut draw);
        assert!(window.shows(&window.i18n.t("tailcat-ask-anyone")));
        window.click("Cancel", &mut draw);
        assert!(sent(&window).is_empty(), "it was only asked");
        window.click(&save, &mut draw);
        window.click(&yes, &mut draw);
        let settings = json!({"name": "Out", "kind": "server", "ports": "22", "access": "anyone"});
        assert_eq!(sent(&window), [json!({"method": "tailcat.save", "params": settings})]);
    }

    #[test]
    fn warns_on_every_other_page_until_it_is_answered() {
        let mut window = window("ask");
        let mut screen = Screen::default();
        window.page = Page::Devices;
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.warning(ui, cx);
        window.settle(&mut draw);
        let title = window.i18n.tf("tailcat-waits", &[("name", "Server".into())]);
        assert!(window.shows(&title), "{:?}", window.texts());
        window.click_id(warning_id(), &mut draw);
        let show = window.i18n.t("tailcat-waits-show");
        window.click(&show, &mut draw);
        assert_eq!(window.page, Page::Apps);
        assert!(!window.shows(&title), "now the page says it");
        assert!(sent(&window).is_empty(), "nothing is started");
        assert!(screen.open && matches!(&screen.part, Part::Tunnel(id) if id == "t1"));
        for state in ["stopped", "connected", "failed"] {
            let mut screen = Screen::default();
            set(&window, vec![tunnel(state)]);
            window.settle(&mut |ui, cx| screen.warning(ui, cx));
            assert!(!window.shows(&title), "{state}");
        }
    }

    #[test]
    fn every_part_fits_and_has_no_long_texts() {
        let long = "a-very-long-name-".repeat(4);
        let mut other = TailcatTunnel { id: "t2".into(), kind: "new".into(), ..tunnel("a new state") };
        other.problem = "a long reason ".repeat(3).trim().into();
        let named = TailcatTunnel { id: "t3".into(), name: long, ..tunnel("ask") };
        let server = TailcatTunnel { id: "t4".into(), state: "serving".into(), ..server(true) };
        for (at, mut window) in Window::all(&[account(0)]) {
            set(&window, vec![tunnel("no_answer"), tunnel("failed"), other.clone(), named.clone(), server.clone()]);
            let parts = [
                Part::List,
                Part::Tunnel("t1".into()),
                Part::Tunnel("t2".into()),
                Part::Tunnel("t3".into()),
                Part::Tunnel("t4".into()),
                Part::Tunnel("gone".into()),
                Part::Form(Box::default()),
                Part::Form(Box::new(form::for_anyone())),
            ];
            for part in parts {
                let mut screen = on(part);
                let seen = window.walk(&at, &mut |ui, cx| screen.ui(ui, cx));
                assert!(!seen.is_empty(), "{at}");
                window.settle(&mut |ui, cx| screen.header(ui, cx));
            }
            set(&window, vec![]);
            let mut screen = on(Part::List);
            let seen = window.walk(&at, &mut |ui, cx| screen.ui(ui, cx));
            assert!(seen.contains(&window.i18n.t("tailcat-none")), "{at}: {seen:?}");
            window.settle(&mut |ui, cx| screen.row(ui, cx));
            assert!(window.shows(&window.i18n.t("tailcat-row-none")), "{at}");
        }
    }

    #[test]
    fn says_if_the_layer_is_too_old() {
        let mut window = Window::new(vec![account(0)]);
        let mut screen = on(Part::List);
        window.settle(&mut |ui, cx| screen.ui(ui, cx));
        assert!(window.shows(&window.i18n.t("tailcat-unknown")), "{:?}", window.texts());
    }
}
