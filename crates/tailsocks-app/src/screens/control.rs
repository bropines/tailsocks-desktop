//! How an account reaches its control server, and DNS: a part of the settings,
//! and what the accounts page says when the server cannot be reached.

use eframe::egui::text_edit::TextEditState;
use eframe::egui::{Context, Event, Id, Label, Response, TextEdit, Ui};
use tailsocks_backend::protocol::{ControlProblem, Options};
use tailsocks_backend::{Account, Call, Link, Process};

use super::device::now;
use super::page::{self, hint};
use super::settings::rows::{self, Unsaved, Words};
use crate::design::Tone;
use crate::design::parts::{self, Group};
use crate::errors::Failure;
use crate::i18n::I18n;
use crate::ui::{Cx, Job};

const SYSTEM: &str = "";
const NONE: &str = "none";
/// The kinds of a proxy, with their texts. With tailscaled "socks5h" is the
/// same as "socks5", so it is only offered if it is there already.
const KINDS: &[(&str, &str)] = &[
    (SYSTEM, "control-kind-system"),
    (NONE, "control-kind-none"),
    ("socks5", "control-kind-socks5"),
    ("socks5h", "control-kind-socks5h"),
    ("http", "control-kind-http"),
    ("https", "control-kind-https"),
];

/// The proxy as it is edited. It has no `Debug`: it may hold a password.
#[derive(Clone, Default, PartialEq)]
pub(super) struct Proxy {
    kind: &'static str,
    address: String,
    name: String,
    password: String,
}

impl Proxy {
    /// Takes an address such as "socks5://name:password@host:1080" apart. The
    /// layer checks the parts.
    pub(super) fn parse(text: &str) -> Option<Proxy> {
        let text = text.trim();
        if text == SYSTEM || text == NONE {
            let kind = if text == NONE { NONE } else { SYSTEM };
            return Some(Proxy { kind, ..Proxy::default() });
        }
        let (scheme, rest) = text.split_once("://")?;
        let kind = KINDS[2..].iter().find(|(kind, _)| kind.eq_ignore_ascii_case(scheme))?.0;
        let (auth, address) = rest.rsplit_once('@').unwrap_or(("", rest));
        let (name, password) = auth.split_once(':').unwrap_or((auth, ""));
        let address = address.strip_suffix('/').unwrap_or(address).into();
        Some(Proxy { kind, address, name: decode(name), password: decode(password) })
    }

    /// Reads a whole address that was pasted. Like on Android, a path and what
    /// is after "#", usually a title, mean nothing here, and there may be no
    /// type. Then it stays `kind`, and nothing is written as %XX.
    fn pasted(text: &str, kind: &'static str) -> Option<Proxy> {
        let (address, title) = text.split_once('#').unwrap_or((text, ""));
        if title.contains('@') {
            return None; // the "#" may be a part of the password
        }
        let address = address.trim();
        // The same is true for a "/" and a "?": with a "@" after them it is
        // not clear where the host begins. A wrong guess would be another host.
        let rest = address.split_once("://").map_or(address, |(_, rest)| rest);
        if rest.find(['/', '?']).is_some_and(|at| rest[at..].contains('@')) {
            return None;
        }
        let mut proxy = if address.contains("://") {
            Proxy::parse(address)?
        } else {
            let (auth, host) = address.rsplit_once('@')?;
            let (name, password) = auth.split_once(':').unwrap_or((auth, ""));
            Proxy { kind, address: host.into(), name: name.into(), password: password.into() }
        };
        let end = proxy.address.find(['/', '?']).unwrap_or(proxy.address.len());
        proxy.address.truncate(end);
        proxy.has_address().then_some(proxy)
    }

    fn has_address(&self) -> bool {
        self.kind != SYSTEM && self.kind != NONE
    }

    /// Nothing that is needed is missing. The layer checks the rest.
    pub(super) fn complete(&self) -> bool {
        !self.has_address() || !self.address.trim().is_empty()
    }

    /// For a new account: the address without the password, and the password
    /// if there is one. `None` is the system's proxy, which needs no call. The
    /// password does not stay here, nor in its field's memory.
    pub(super) fn take(&mut self, ctx: &Context, password_id: Id) -> Option<(String, Option<String>)> {
        forget_undo(ctx, password_id);
        let password = std::mem::take(&mut self.password);
        let password = (self.has_address() && !password.is_empty()).then_some(password);
        (self.kind != SYSTEM).then(|| (self.text(), password))
    }

    /// Takes a whole address apart that was pasted or typed. `address` is its
    /// field.
    fn read_address(&mut self, ui: &Ui, address: &Response) {
        let pasted = address.changed() && ui.input(|i| i.events.iter().any(|e| matches!(e, Event::Paste(_))));
        if (pasted || self.address.contains("://"))
            && let Some(proxy) = Proxy::pasted(&self.address, self.kind)
        {
            *self = proxy;
            forget_undo(ui.ctx(), address.id); // it may have had a password
        }
    }

    /// It has more than a host and a port, and could not be taken apart.
    fn is_unreadable(&self) -> bool {
        self.has_address() && (self.address.contains("://") || self.address.contains(['#', '?', '/']))
    }

    /// The fields. `password_hint` is shown while the password is empty.
    pub(super) fn ui(&mut self, ui: &mut Ui, cx: &Cx, password_id: Id, password_hint: &str) {
        let old = self.kind;
        let text = |kind| KINDS.iter().find(|(k, _)| *k == kind).map_or("", |(_, text)| *text);
        let list = parts::combo(&page::tokens(ui.ctx(), cx), "control-kind", 240.0).selected_text(cx.t(text(old)));
        let list = list.show_ui(ui, |ui| {
            for &(kind, text) in KINDS.iter().filter(|(k, _)| *k != "socks5h" || old == "socks5h") {
                ui.selectable_value(&mut self.kind, kind, cx.t(text));
            }
        });
        list.response.accessible_name(cx.t("control-proxy"));
        if !self.has_address() {
            return;
        }
        let edit = TextEdit::singleline(&mut self.address).hint_text("host:1080");
        let address = field(ui, &cx.t("control-address"), edit);
        self.read_address(ui, &address);
        if self.is_unreadable() {
            page::bad(ui, cx, &cx.t("setup-paste-unreadable"));
        }
        field(ui, &cx.t("control-name"), TextEdit::singleline(&mut self.name));
        let edit = TextEdit::singleline(&mut self.password).password(true).id(password_id).hint_text(password_hint);
        field(ui, &cx.t("control-password"), edit);
    }

    /// The same as rows of the settings.
    fn rows(&mut self, group: &mut Group, cx: &Cx, password_id: Id, password_hint: &str) {
        let old = self.kind;
        let kinds = KINDS.iter().filter(|(kind, _)| *kind != "socks5h" || old == "socks5h");
        let kinds: Vec<_> = kinds.map(|(kind, text)| (*kind, cx.t(text))).collect();
        let words = Words::new(cx, "control-proxy", &["control-proxy-hint"]);
        let words = self.about().iter().fold(words, |words, text| words.more(&cx.t(text)));
        if let Some(kind) = group.choice(words.row(), &old, &kinds) {
            self.kind = kind;
        }
        if !self.has_address() {
            return;
        }
        let words = Words::new(cx, "control-host", &["control-address"]);
        let words = match self.is_unreadable() {
            true => words.state(Tone::Bad, cx.t("control-unreadable")).more(&cx.t("setup-paste-unreadable")),
            false => words,
        };
        group.custom(words.row(), rows::FIELD, |ui| {
            let edit = TextEdit::singleline(&mut self.address).hint_text("host:1080");
            let address = rows::field(ui, cx, "control-host", edit);
            self.read_address(ui, &address);
        });
        group.custom(Words::new(cx, "control-name", &[]).row(), rows::FIELD, |ui| {
            rows::field(ui, cx, "control-name", TextEdit::singleline(&mut self.name));
        });
        group.custom(Words::new(cx, "control-password", &[]).row(), rows::FIELD, |ui| {
            let edit = TextEdit::singleline(&mut self.password).password(true).id(password_id);
            rows::field(ui, cx, "control-password", edit.hint_text(password_hint));
        });
    }

    /// What to know about the kind that is chosen, as messages.
    fn about(&self) -> Vec<&'static str> {
        let kind = match self.has_address() {
            true if self.kind.starts_with("socks") => Some("control-socks-hint"),
            true => Some("control-http-hint"),
            false => None,
        };
        let windows = cfg!(windows).then_some("control-windows-hint");
        kind.into_iter().chain(["control-private-hint"]).chain(windows).collect()
    }

    pub(super) fn hints(&self, ui: &mut Ui, cx: &Cx) {
        self.about().into_iter().for_each(|text| hint(ui, cx, &cx.t(text)));
    }

    /// Without the password, as the layer stores it.
    fn text(&self) -> String {
        if !self.has_address() {
            return self.kind.into();
        }
        let at = if self.name.is_empty() { "" } else { "@" };
        format!("{}://{}{at}{}", self.kind, encode(&self.name), self.address.trim())
    }

    /// What there is to save. An empty password changes nothing.
    fn change(&self, id: &str, saved: &Options) -> Option<Call> {
        let text = self.text();
        let proxy = (Proxy::parse(&saved.control_proxy).map(|p| p.text()) != Some(text.clone())).then_some(text);
        let password = (self.has_address() && !self.password.is_empty()).then(|| self.password.clone());
        (proxy.is_some() || password.is_some()).then(|| Call::Control {
            id: id.into(),
            proxy,
            password,
            dns_servers: None,
            dns_rescue_off: None,
            proxy_doh: None,
            dns_without_control_proxy: None,
            no_system_proxy: None,
        })
    }
}

/// %XX for everything that means something in an address.
fn encode(text: &str) -> String {
    let plain = |b: u8| b.is_ascii_alphanumeric() || b"-._~".contains(&b);
    text.bytes().map(|b| if plain(b) { char::from(b).to_string() } else { format!("%{b:02X}") }).collect()
}

/// Text that is no correct %XX stays as it is.
fn decode(text: &str) -> String {
    let (bytes, mut out, mut i) = (text.as_bytes(), Vec::new(), 0);
    while i < bytes.len() {
        let digit = |n: usize| bytes.get(i + n).and_then(|b| char::from(*b).to_digit(16));
        match (bytes[i], digit(1), digit(2)) {
            (b'%', Some(high), Some(low)) => {
                out.push((high * 16 + low) as u8);
                i += 3;
            }
            (b, ..) => {
                out.push(b);
                i += 1;
            }
        }
    }
    String::from_utf8(out).unwrap_or_else(|_| text.into())
}

#[derive(Clone, PartialEq)]
struct Dns {
    servers: String,
    rescue: bool,
    /// Not through the SOCKS5 proxy for the control server.
    direct: bool,
    /// The DoH server for the proxies' names; empty is tailscaled's DNS.
    doh: String,
}

impl Dns {
    fn saved(o: &Options) -> Dns {
        let servers = o.dns_servers.replace(',', ", ");
        Dns { servers, rescue: !o.dns_rescue_off, direct: o.dns_without_control_proxy, doh: o.proxy_doh.clone() }
    }

    fn change(&self, id: &str, saved: &Options) -> Option<Call> {
        let old = Dns::saved(saved);
        let servers = (self.servers.trim() != old.servers).then(|| self.servers.trim().to_owned());
        let rescue = (self.rescue != old.rescue).then_some(!self.rescue);
        let direct = (self.direct != old.direct).then_some(self.direct);
        let doh = (self.doh.trim() != old.doh).then(|| self.doh.trim().to_owned());
        (servers.is_some() || rescue.is_some() || direct.is_some() || doh.is_some()).then(|| Call::Control {
            id: id.into(),
            proxy: None,
            password: None,
            dns_servers: servers,
            dns_rescue_off: rescue,
            proxy_doh: doh,
            dns_without_control_proxy: direct,
            no_system_proxy: None,
        })
    }
}

/// What there is to save of "don't use the system's proxy".
fn system_change(id: &str, saved: &Options, off: bool) -> Option<Call> {
    (off != saved.no_system_proxy).then(|| Call::Control {
        id: id.into(),
        proxy: None,
        password: None,
        dns_servers: None,
        dns_rescue_off: None,
        proxy_doh: None,
        dns_without_control_proxy: None,
        no_system_proxy: Some(off),
    })
}

/// A draft, and the call that saves it. An error keeps the draft.
struct Edit<T> {
    /// `None` shows what the layer has.
    draft: Option<T>,
    job: Option<Job>,
    error: Failure,
}

impl<T> Default for Edit<T> {
    fn default() -> Edit<T> {
        Edit { draft: None, job: None, error: Failure::default() }
    }
}

impl<T> Edit<T> {
    fn send(&mut self, ui: &Ui, cx: &Cx, call: Call) {
        self.error.clear();
        self.job = Some(cx.call(ui, call));
    }

    fn busy(&mut self) -> bool {
        match self.job.as_ref().and_then(Job::take) {
            Some(Ok(_)) => *self = Edit::default(),
            Some(Err(e)) => {
                self.job = None;
                self.error = e.into();
            }
            None => {}
        }
        self.job.is_some()
    }

    /// Below the rows: does what was clicked in [`unsaved`], and says what
    /// became of the last call. `id` is the place on the page.
    fn finish(&mut self, ui: &mut Ui, cx: &Cx, id: &str, clicked: Option<bool>, change: Option<Call>) {
        match (clicked, change) {
            (Some(true), Some(call)) => self.send(ui, cx, call),
            (Some(false), _) => *self = Edit::default(),
            _ => {}
        }
        let running = self.job.is_some().then_some("settings-saving-restart");
        rows::result(ui, cx, id, running, &self.error);
    }
}

/// The row of a draft. Returns whether to save it or to drop it.
fn unsaved(group: &mut Group, cx: &Cx, title: &str, can_save: bool) -> Option<bool> {
    let offline = rows::offline(cx);
    let can = can_save && offline.is_none();
    let line = offline.unwrap_or_else(|| cx.t("control-restart-short"));
    Unsaved { title, save: "settings-save", tone: Tone::Info, line: &line, can }.show(group, cx)
}

/// The text about the proxy in use, for the saved setting.
fn in_use(account: &Account) -> &'static str {
    let system = account.options.control_proxy == SYSTEM;
    match account.control_proxy_in_use.as_deref() {
        None => "control-in-use-unknown",
        Some("") if account.options.byedpi => "byedpi-in-use-private",
        Some(_) if account.options.byedpi => "byedpi-in-use",
        Some("") if system => "control-in-use-system-none",
        Some("") if account.options.control_proxy == NONE => "control-in-use-none",
        Some("") => "control-in-use-not-here",
        Some(_) if system => "control-in-use-system",
        Some(_) => "control-in-use-own",
    }
}

#[derive(Default)]
pub struct Section {
    proxy: Edit<Proxy>,
    /// Not asking the system's proxy (WinHTTP).
    system: Edit<bool>,
    dns: Edit<Dns>,
    presets: super::presets::Section,
}

/// The proxy in use in one line, and whether it is known.
fn in_use_line(cx: &Cx, account: &Account) -> (Tone, String) {
    let proxy = account.control_proxy_in_use.as_deref();
    let tone = if proxy.is_none() { Tone::Unknown } else { Tone::Plain };
    (tone, cx.i18n.tf(in_use(account), &[("proxy", proxy.unwrap_or_default().into())]))
}

impl Section {
    /// The proxy with the saved ones.
    pub fn proxy_ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        let saved = &account.options;
        let had_draft = self.proxy.draft.is_some();
        let busy = self.proxy.busy(); // the draft ends when it is saved
        let old = self.proxy.draft.clone().or_else(|| Proxy::parse(&saved.control_proxy)).unwrap_or_default();
        let mut new = old.clone();
        let password_id = Id::unique(("control proxy password", &account.id));
        let stored = |proxy: &Proxy| {
            let same = Proxy::parse(&saved.control_proxy).is_some_and(|p| p.text() == proxy.text());
            same && proxy.has_address() && saved.control_proxy_password
        };
        let (mut remove, mut clicked) = (false, None);
        rows::group(ui, cx, "", busy, |group| {
            let empty = if stored(&old) { cx.t("control-password-saved") } else { String::new() };
            new.rows(group, cx, password_id, &empty);
            if stored(&new) {
                let typed = (!new.password.is_empty()).then(|| cx.t("control-password-first"));
                let words = Words::new(cx, "control-password-old", &[]).blocked(rows::offline(cx).or(typed));
                remove = group.button(words.row(), &cx.t("control-password-remove")).clicked();
            }
            let change = new.change(&account.id, saved);
            if change.is_some() || self.proxy.draft.is_some() {
                clicked = unsaved(group, cx, "control-proxy", change.is_some());
            }
            let (tone, line) = in_use_line(cx, account);
            group.fact(Words::new(cx, "control-in-use", &[]).state(tone, line).row());
            let ignored = account.control_proxy_ignored.join(", ");
            if !ignored.is_empty() {
                group.fact(Words::new(cx, "control-ignored", &["control-ignored-hint"]).line(ignored).row());
            }
        });
        if new != old {
            self.proxy.draft = Some(new.clone());
        }
        let change = new.change(&account.id, saved);
        if change.is_none() && self.proxy.job.is_none() && self.proxy.error.is_empty() {
            self.proxy.draft = None;
        }
        let same = change.is_none();
        if remove {
            self.proxy.send(ui, cx, forget_password(&account.id));
        }
        self.proxy.finish(ui, cx, "control", clicked, change);
        parts::gap(ui);
        // A preset would drop a draft, so first save or cancel that.
        let usable = same && self.proxy.job.is_none();
        if let Some(preset) = self.presets.ui(ui, cx, account, same, usable) {
            self.proxy.send(ui, cx, Call::UseProxyPreset { id: account.id.clone(), preset });
        }
        if had_draft && self.proxy.draft.is_none() {
            forget_undo(ui.ctx(), password_id);
        }
    }

    /// Whether tailscaled asks the system's proxy. Only Windows has one that
    /// it asks, so only there it is shown.
    pub fn system_ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        let saved = &account.options;
        let busy = self.system.busy();
        let old = self.system.draft.unwrap_or(saved.no_system_proxy);
        let (mut new, mut clicked) = (old, None);
        rows::group(ui, cx, "", busy, |group| {
            let words = Words::new(cx, "control-no-system-proxy", &["control-no-system-proxy-hint"]);
            new = rows::switch(group, &words, Some(new)).unwrap_or(new);
            let change = system_change(&account.id, saved, new);
            if change.is_some() || self.system.draft.is_some() {
                clicked = unsaved(group, cx, "control-no-system-proxy", change.is_some());
            }
        });
        if new != old {
            self.system.draft = Some(new);
        }
        let change = system_change(&account.id, saved, new);
        if change.is_none() && self.system.job.is_none() && self.system.error.is_empty() {
            self.system.draft = None;
        }
        self.system.finish(ui, cx, "control-system", clicked, change);
    }

    /// The backup servers, and how servers are asked. All is saved together.
    pub fn dns_ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        let saved = &account.options;
        let busy = self.dns.busy();
        let old = self.dns.draft.clone().unwrap_or_else(|| Dns::saved(saved));
        let (mut new, mut clicked) = (old.clone(), None);
        rows::group(ui, cx, "", busy, |group| {
            let hints = ["control-dns-servers", "control-dns-hint", "control-dns-private-hint"];
            group.custom(Words::new(cx, "control-dns", &hints).row(), rows::FIELD, |ui| {
                let edit = TextEdit::singleline(&mut new.servers).hint_text("1.1.1.1, 8.8.8.8");
                rows::field(ui, cx, "control-dns", edit);
            });
            let words = Words::new(cx, "control-rescue", &["control-rescue-hint"]);
            new.rescue = rows::switch(group, &words, Some(new.rescue)).unwrap_or(new.rescue);
            let words = Words::new(cx, "control-dns-direct", &["control-dns-direct-hint"]);
            new.direct = rows::switch(group, &words, Some(new.direct)).unwrap_or(new.direct);
            let words = Words::new(cx, "control-doh", &["control-doh-hint", "control-doh-tailnet-hint"]);
            group.custom(words.row(), rows::FIELD, |ui| {
                let edit = TextEdit::singleline(&mut new.doh).hint_text(cx.t("control-doh-tailscale"));
                rows::field(ui, cx, "control-doh", edit);
            });
            let change = new.change(&account.id, saved);
            if change.is_some() || self.dns.draft.is_some() {
                clicked = unsaved(group, cx, "control-dns", change.is_some());
            }
        });
        if new != old {
            self.dns.draft = Some(new.clone());
        }
        let change = new.change(&account.id, saved);
        if change.is_none() && self.dns.job.is_none() && self.dns.error.is_empty() {
            self.dns.draft = None;
        }
        self.dns.finish(ui, cx, "dns", clicked, change);
    }
}

fn forget_password(id: &str) -> Call {
    let password = Some(String::new());
    Call::Control {
        id: id.into(),
        proxy: None,
        password,
        dns_servers: None,
        dns_rescue_off: None,
        proxy_doh: None,
        dns_without_control_proxy: None,
        no_system_proxy: None,
    }
}

/// Undo must not bring a password back.
pub(super) fn forget_undo(ctx: &Context, id: Id) {
    if let Some(mut state) = TextEditState::load(ctx, id) {
        state.clear_undoer();
        state.store(ctx, id);
    }
}

/// Whether the account has an own proxy, and not the system's or none.
pub(super) fn has_address(options: &Options) -> bool {
    options.control_proxy != SYSTEM && options.control_proxy != NONE
}

fn field(ui: &mut Ui, name: &str, edit: TextEdit) -> Response {
    let label = ui.add(Label::new(name).wrap());
    let width = ui.available_width().min(320.0);
    ui.add(edit.desired_width(width)).labelled_by(label.id)
}

/// The account's control server cannot be reached now.
pub fn unreachable(link: &Link, account: &Account) -> bool {
    *link == Link::Connected && account.process == Process::Running && account.control_problem.is_some()
}

/// Replaces the text of tailscaled's state if that would mislead: without the
/// control server nobody can log in.
pub fn state_text(account: &Account) -> Option<&'static str> {
    let waits = matches!(account.state.as_str(), "" | "NoState" | "NeedsLogin" | "Starting");
    (waits && account.process == Process::Running && account.control_problem.is_some())
        .then_some("control-state-unreachable")
}

/// How long it has been so, as a text and its number.
fn duration(since: i64, now: i64) -> (&'static str, i64) {
    match (now - since) / 60 {
        ..1 => ("control-for-moment", 0),
        m @ 1..60 => ("control-for-minutes", m),
        m @ 60..1440 => ("control-for-hours", m / 60),
        m => ("control-for-days", m / 1440),
    }
}

/// How long the control server has been unreachable until now.
pub fn lasts(i18n: &I18n, problem: &ControlProblem) -> String {
    let (text, n) = duration(problem.since, now());
    i18n.tf(text, &[("n", n.into())])
}

#[cfg(test)]
mod tests {
    use serde_json::{Value, json, to_value};
    use tailsocks_backend::protocol::ControlProblem;

    use super::*;

    fn options(proxy: &str, password: bool) -> Options {
        Options { control_proxy: proxy.into(), control_proxy_password: password, ..Options::default() }
    }

    fn sent(call: Option<Call>) -> Value {
        call.map_or(Value::Null, |c| to_value(c).unwrap()["params"].clone())
    }

    #[test]
    fn an_address_is_taken_apart_and_put_together() {
        for (text, kind, address, name, password) in [
            ("", SYSTEM, "", "", ""),
            ("none", NONE, "", "", ""),
            ("socks5://127.0.0.1:1080", "socks5", "127.0.0.1:1080", "", ""),
            (" HTTP://me:p%40%3A%20%D1%8F@proxy:80/ ", "http", "proxy:80", "me", "p@: я"),
            ("https://a%40b@[::1]:80", "https", "[::1]:80", "a@b", ""),
            ("socks5h://100%:50%2@h:1", "socks5h", "h:1", "100%", "50%2"),
        ] {
            let p = Proxy::parse(text).unwrap();
            assert_eq!((p.kind, &*p.address, &*p.name, &*p.password), (kind, address, name, password), "{text}");
            let again = Proxy::parse(&p.text()).unwrap();
            assert!(again == Proxy { password: String::new(), ..p }, "{text}");
        }
        for text in ["proxy:80", "ftp://proxy:80", "none://proxy:80", "://proxy"] {
            assert!(Proxy::parse(text).is_none(), "{text}");
        }
        assert_eq!(Proxy::parse("http://a%40b:secret@h:1").unwrap().text(), "http://a%40b@h:1");
        assert_eq!(decode("%FF"), "%FF"); // not a text
    }

    #[test]
    fn reads_a_pasted_address() {
        for (text, kind, address, name, password) in [
            ("socks5://me:p%40ss@h:1080", "socks5", "h:1080", "me", "p@ss"),
            (" HTTPS://h:443/path?x=1#My proxy ", "https", "h:443", "", ""),
            ("http://me@[::1]:80/", "http", "[::1]:80", "me", ""),
            ("socks5://h:1?x", "socks5", "h:1", "", ""),
            // Without a type it stays, and nothing is decoded.
            ("me:p%40:ss@h:1080#Home", "http", "h:1080", "me", "p%40:ss"),
            ("me@h:1080", "http", "h:1080", "me", ""),
        ] {
            let p = Proxy::pasted(text, "http").unwrap_or_else(|| panic!("{text}"));
            assert_eq!((p.kind, &*p.address, &*p.name, &*p.password), (kind, address, name, password), "{text}");
        }
        // A host and port alone is what the field is for. A "#" in a password
        // must not cut it off, or make another host of its begin.
        for text in ["", "none", "h:1080", "vless://id@h:443", "socks5://me:1#23@h:1080", "me:1#23@h:1080"] {
            assert!(Proxy::pasted(text, "http").is_none(), "{text}");
        }
        // Nor may an "@" in the path or a "/" in the password.
        for text in [
            "http://proxy:3128/@other",
            "http://proxy:3128?user=me@other",
            "http://me:secret@proxy:3128/a@other",
            "proxy:3128/@other",
            "socks5://me:1/23@h:1080",
            "me:1?23@h:1080",
        ] {
            assert!(Proxy::pasted(text, "http").is_none(), "{text}");
        }
        let p = Proxy::pasted("http://me:1%2F2%3F@h:1080/path", "http").unwrap();
        assert_eq!((&*p.address, &*p.password), ("h:1080", "1/2?"));
    }

    #[test]
    fn a_new_account_gets_the_proxy_once() {
        let (ctx, id) = (Context::default(), Id::unique("test"));
        let take = |text: &str| Proxy::parse(text).unwrap().take(&ctx, id);
        assert_eq!(take(""), None);
        assert_eq!(take("none"), Some(("none".into(), None)));
        assert_eq!(take("http://h:1"), Some(("http://h:1".into(), None)));
        let mut proxy = Proxy::parse("http://me:secret@h:1").unwrap();
        assert_eq!(proxy.take(&ctx, id), Some(("http://me@h:1".into(), Some("secret".into()))));
        assert_eq!(proxy.take(&ctx, id), Some(("http://me@h:1".into(), None)));
        // One that was typed for another kind does not go along.
        (proxy.kind, proxy.password) = (NONE, "secret".into());
        assert_eq!(proxy.take(&ctx, id), Some(("none".into(), None)));
        assert!(proxy.password.is_empty());

        proxy.kind = "http";
        assert!(proxy.complete());
        proxy.address = " ".into();
        assert!(!proxy.complete());
        proxy.kind = SYSTEM;
        assert!(proxy.complete());
    }

    #[test]
    fn sends_only_what_changed() {
        let saved = options("http://me@proxy:80", true);
        let edit = |f: fn(&mut Proxy)| {
            let mut p = Proxy::parse(&saved.control_proxy).unwrap();
            f(&mut p);
            sent(p.change("a1", &saved))
        };
        assert_eq!(edit(|_| {}), Value::Null);
        assert_eq!(edit(|p| p.password = "new".into()), json!({"id": "a1", "password": "new"}));
        assert_eq!(edit(|p| p.name = "a b".into()), json!({"id": "a1", "proxy": "http://a%20b@proxy:80"}));
        assert_eq!(edit(|p| p.kind = SYSTEM), json!({"id": "a1", "proxy": ""}));
        // A password that was typed before does not go along.
        let off = |p: &mut Proxy| (p.kind, p.password) = (NONE, "old".into());
        assert_eq!(edit(off), json!({"id": "a1", "proxy": "none"}));
        assert_eq!(sent(Some(forget_password("a1"))), json!({"id": "a1", "password": ""}));

        let saved = Options { dns_servers: "9.9.9.9,fd00::1".into(), ..Options::default() };
        let dns = Dns::saved(&saved);
        assert_eq!((&*dns.servers, dns.rescue), ("9.9.9.9, fd00::1", true));
        assert_eq!(sent(dns.change("a1", &saved)), Value::Null);
        let off = Dns { rescue: false, ..dns.clone() };
        assert_eq!(sent(off.change("a1", &saved)), json!({"id": "a1", "dns_rescue_off": true}));
        let direct = Dns { direct: true, ..dns.clone() };
        assert_eq!(sent(direct.change("a1", &saved)), json!({"id": "a1", "dns_without_control_proxy": true}));
        let saved_direct = Options { dns_without_control_proxy: true, ..saved.clone() };
        // Only what has changed is sent, and the system's proxy alone.
        assert!(system_change("a1", &saved, false).is_none());
        assert_eq!(sent(system_change("a1", &saved, true)), json!({"id": "a1", "no_system_proxy": true}));
        let saved_off = Options { no_system_proxy: true, ..saved.clone() };
        assert_eq!(sent(system_change("a1", &saved_off, false)), json!({"id": "a1", "no_system_proxy": false}));
        assert_eq!(sent(direct.change("a1", &saved_direct)), Value::Null);
        let back = json!({"id": "a1", "dns_without_control_proxy": false});
        assert_eq!(sent(dns.change("a1", &saved_direct)), back);
        let doh = Dns { doh: " https://dns.example/dns-query ".into(), ..dns.clone() };
        assert_eq!(sent(doh.change("a1", &saved)), json!({"id": "a1", "proxy_doh": "https://dns.example/dns-query"}));
        let saved_doh = Options { proxy_doh: "https://dns.example/dns-query".into(), ..saved.clone() };
        assert_eq!(sent(doh.change("a1", &saved_doh)), Value::Null);
        assert_eq!(
            sent(dns.change("a1", &saved_doh)),
            json!({"id": "a1", "proxy_doh": ""}),
            "back to tailscaled's DNS"
        );
        let empty = Dns { servers: " ".into(), ..dns };
        assert_eq!(sent(empty.change("a1", &saved)), json!({"id": "a1", "dns_servers": ""}));
    }

    #[test]
    fn the_proxy_in_use_is_what_the_layer_says() {
        for (proxy, used, text) in [
            ("", None, "control-in-use-unknown"),
            ("", Some(""), "control-in-use-system-none"),
            ("", Some("http://proxy:80"), "control-in-use-system"),
            ("none", Some(""), "control-in-use-none"),
            ("http://proxy:80", Some(""), "control-in-use-not-here"),
            ("http://proxy:80", Some("http://proxy:80"), "control-in-use-own"),
        ] {
            let control_proxy_in_use = used.map(str::to_owned);
            let account = Account { options: options(proxy, false), control_proxy_in_use, ..Account::default() };
            assert_eq!(in_use(&account), text, "{proxy:?} {used:?}");
        }
        // With ByeDPI the saved proxy is not in use.
        for (used, text) in [
            (None, "control-in-use-unknown"),
            (Some(""), "byedpi-in-use-private"),
            (Some("socks5://127.0.0.1:20001"), "byedpi-in-use"),
        ] {
            let options = Options { byedpi: true, ..options("http://proxy:80", false) };
            let control_proxy_in_use = used.map(str::to_owned);
            assert_eq!(in_use(&Account { options, control_proxy_in_use, ..Account::default() }), text);
        }
    }

    fn window(options: Options) -> super::super::nodes::testing::Window {
        use super::super::nodes::testing::{Window, account};

        let mut window = Window::new(vec![Account { options, ..account(0) }]);
        window.size.y = 1200.0;
        window
    }

    /// What is not known is not "none", and a draft is only saved with its
    /// button, next to what that does.
    #[test]
    fn the_rows_show_what_is_in_use_and_save_only_after_a_click() {
        let mut window = window(options("socks5://me@proxy:1080", true));
        let mut section = Section::default();
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            let account = cx.account().unwrap().clone();
            section.proxy_ui(ui, cx, &account);
            section.dns_ui(ui, cx, &account);
        };
        let calls = |window: &super::super::nodes::testing::Window| -> Vec<Value> {
            window.fake.calls.lock().unwrap().iter().map(|call| to_value(call).unwrap()).collect()
        };
        window.settle(&mut draw);
        assert!(calls(&window).is_empty(), "drawing sends nothing");
        for text in ["Not known", "Saved. It is not shown.", "proxy:1080"] {
            assert!(window.shows(text), "{text}: {:?}", window.texts());
        }
        window.change(|a| a.control_proxy_in_use = Some("socks5://proxy:1080".into()));
        window.settle(&mut draw);
        assert!(window.shows("socks5://proxy:1080") && !window.shows("The account restarts"));

        let rescue = "Use it when the tailnet's DNS is silent";
        window.click(rescue, &mut draw);
        assert!(calls(&window).is_empty() && window.shows("The account restarts"), "{:?}", window.texts());
        window.click("Cancel", &mut draw);
        assert!(calls(&window).is_empty() && !window.shows("The account restarts"));
        window.click(rescue, &mut draw);
        window.click("Save", &mut draw);
        let off = json!({"method": "account.control", "params": {"id": "a1", "dns_rescue_off": true}});
        assert_eq!(calls(&window), [off]);
        window.click("Remove", &mut draw);
        let forget = json!({"method": "account.control", "params": {"id": "a1", "password": ""}});
        assert_eq!(calls(&window)[1..], [forget]);
    }

    #[test]
    fn a_draft_cannot_be_saved_without_the_layer() {
        let mut window = window(Options::default());
        let mut section = Section::default();
        let mut draw = |ui: &mut Ui, cx: &mut Cx| section.dns_ui(ui, cx, &cx.account().unwrap().clone());
        window.click("Use it when the tailnet's DNS is silent", &mut draw);
        window.fake.view.lock().unwrap().link = Link::Connecting;
        window.click("Save", &mut draw);
        assert!(window.fake.calls.lock().unwrap().is_empty() && window.shows("No connection"));
    }

    /// Everything about a kind is behind the "i" of its choice.
    #[test]
    fn each_kind_has_its_explanation() {
        for (text, first) in [
            ("", "control-private-hint"),
            ("none", "control-private-hint"),
            ("socks5://h:1", "control-socks-hint"),
            ("https://h:1", "control-http-hint"),
        ] {
            let about = Proxy::parse(text).unwrap().about();
            assert_eq!(about[0], first, "{text}");
            assert!(about.contains(&"control-private-hint"), "{text}");
            assert_eq!(about.contains(&"control-windows-hint"), cfg!(windows), "{text}");
        }
        let with = |address: &str| Proxy { kind: "http", address: address.into(), ..Proxy::default() };
        assert!(with("http://proxy:3128/@other").is_unreadable() && with("a#b").is_unreadable());
        assert!(!with("proxy:3128").is_unreadable() && !Proxy { kind: NONE, ..with("a#b") }.is_unreadable());
    }

    #[test]
    fn a_login_is_not_asked_for_without_the_server() {
        let problem = Some(ControlProblem::default());
        let account = |process, state: &str, control_problem| Account {
            process,
            state: state.into(),
            control_problem,
            ..Account::default()
        };
        for state in ["", "NoState", "Starting", "NeedsLogin"] {
            let a = account(Process::Running, state, problem.clone());
            assert_eq!(state_text(&a), Some("control-state-unreachable"), "{state}");
            assert!(unreachable(&Link::Connected, &a));
            assert!(!unreachable(&Link::Connecting, &a)); // it is old
            assert_eq!(state_text(&account(Process::Running, state, None)), None);
        }
        // Its own state says more, but the problem is shown as well.
        let running = account(Process::Running, "Running", problem.clone());
        assert!(state_text(&running).is_none() && unreachable(&Link::Connected, &running));
        assert!(!unreachable(&Link::Connected, &account(Process::Stopped, "", problem)));
    }

    #[test]
    fn says_how_long() {
        for (seconds, text) in [
            (-5, ("control-for-moment", 0)), // the clock was changed
            (59, ("control-for-moment", 0)),
            (60, ("control-for-minutes", 1)),
            (3599, ("control-for-minutes", 59)),
            (3600, ("control-for-hours", 1)),
            (86399, ("control-for-hours", 23)),
            (200_000, ("control-for-days", 2)),
        ] {
            assert_eq!(duration(1000, 1000 + seconds), text);
        }
    }
}
