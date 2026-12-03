//! What the tailnet reaches on this computer, the local network with the kill
//! switch, and some rare settings. They are on several pages of the settings,
//! but only one change of an account is sent at a time.

use std::collections::HashMap;

use eframe::egui::Ui;
use tailsocks_backend::protocol::{Prefs, Settings};
use tailsocks_backend::{Account, Call, Process};

use super::settings::rows::{self, Words};
use crate::design::Tone;
use crate::design::parts::Group;
use crate::errors::Failure;
use crate::ui::{Cx, Job};

fn changed<T: PartialEq>(old: T, new: T) -> Option<T> {
    (old != new).then_some(new)
}

/// Only what differs, or `None`.
fn settings_call(account: &Account, old: &Settings, new: &Settings) -> Option<Call> {
    (old != new).then(|| Call::Settings {
        id: account.id.clone(),
        restart_limit: changed(old.restart_limit, new.restart_limit),
        open_socks: changed(old.open_socks, new.open_socks),
        open_http: changed(old.open_http, new.open_http),
        strict: changed(old.strict, new.strict),
        open_ports: changed(old.open_ports.clone(), new.open_ports.clone()),
        open_udp: changed(old.open_udp, new.open_udp).flatten(),
        stop_if_open: changed(old.stop_if_open, new.stop_if_open).flatten(),
        exit_direct_auto: changed(old.exit_direct_auto, new.exit_direct_auto).flatten(),
        managed_port_open: changed(old.managed_port_open, new.managed_port_open).flatten(),
    })
}

/// Only what differs, or `None`.
fn prefs_call(account: &Account, old: &Prefs, new: &Prefs) -> Option<Call> {
    let exit_node_lan = changed(old.exit_node_lan, new.exit_node_lan);
    let tailnet_dns_off = changed(old.tailnet_dns_off, new.tailnet_dns_off);
    exit_node_lan.or(tailnet_dns_off)?;
    let id = account.id.clone();
    Some(Call::Prefs { id, hostname: None, accept_routes: None, shields_up: None, exit_node_lan, tailnet_dns_off })
}

fn port_call(account: &Account, port_80: bool) -> Option<Call> {
    changed(account.options.control_port_80, port_80).map(|port_80| Call::Options {
        id: account.id.clone(),
        kill_switch: None,
        kill_switch_dns: None,
        kill_switch_cgnat: None,
        control_port_80: Some(port_80),
        kill_switch_search: None,
        taildrop_watch: None,
        lan_auth_delay_off: None,
        http_off: None,
    })
}

fn watch_call(account: &Account, watch: bool) -> Option<Call> {
    changed(account.options.taildrop_watch, watch).map(|watch| Call::Options {
        id: account.id.clone(),
        kill_switch: None,
        kill_switch_dns: None,
        kill_switch_cgnat: None,
        control_port_80: None,
        kill_switch_search: None,
        taildrop_watch: Some(watch),
        lan_auth_delay_off: None,
        http_off: None,
    })
}

/// tailscaled's own settings, if they are known and can be changed.
fn known(account: &Account) -> Option<&Prefs> {
    let usable = account.process == Process::Running && account.state != "NeedsLogin";
    account.prefs.as_ref().filter(|_| usable)
}

/// It does nothing without the kill switch, but it can always be turned off:
/// "tailscale set" may have turned it on.
fn lan_enabled(account: &Account, prefs: &Prefs) -> bool {
    account.options.kill_switch || prefs.exit_node_lan
}

/// Whether the port setting does something for this account's server.
fn uses_port_443(account: &Account) -> bool {
    account.control_url.is_empty() || account.control_url.starts_with("https://")
}

/// A proxy is open to the tailnet, and no password protects it.
pub fn is_unprotected(account: &Account) -> bool {
    let open = account.settings.as_ref().is_some_and(|saved| saved.open_socks || saved.open_http);
    open && !account.options.proxy_auth
}

/// Why a setting of tailscaled cannot be changed now.
fn prefs_reason(cx: &Cx, account: &Account) -> Option<String> {
    rows::offline(cx).or_else(|| known(account).is_none().then(|| cx.t("more-unknown")))
}

/// The same for a setting of the layer, if `known`. An older one does not have it.
fn layer_reason(cx: &Cx, known: bool) -> Option<String> {
    if known { rows::offline(cx) } else { Some(cx.t("more-old-layer")) }
}

/// Why going direct by itself does not work now: the kill switch is on, or
/// it is not known to be off. The layer refuses to turn it on then too.
pub fn exit_auto_reason(account: &Account, on: Option<bool>) -> Option<&'static str> {
    on?; // an older layer
    if account.options.kill_switch {
        Some("more-exit-auto-kill")
    } else if account.kill_switch.is_some() || account.process != Process::Running {
        Some("more-exit-auto-unknown")
    } else {
        None
    }
}

/// The row for the local network. Returns the change after a click.
pub fn lan(group: &mut Group, cx: &Cx, account: &Account) -> Option<Call> {
    let prefs = known(account);
    let useless = !account.options.kill_switch;
    let words = Words::new(cx, "more-lan", &["more-lan-hint"]);
    let words = match prefs {
        Some(prefs) if prefs.exit_node_lan && useless => words.state(Tone::Info, cx.t("more-lan-needs")),
        Some(prefs) if prefs.exit_node_lan => words.state(Tone::Warn, cx.t("protection-around-on")),
        _ => words,
    };
    let disabled = prefs.is_some_and(|prefs| !lan_enabled(account, prefs));
    let why = prefs_reason(cx, account).or_else(|| disabled.then(|| cx.t("more-lan-needs")));
    let on = rows::switch(group, &words.blocked(why), prefs.map(|prefs| prefs.exit_node_lan))?;
    prefs_call(account, prefs?, &Prefs { exit_node_lan: on, ..prefs?.clone() })
}

#[derive(Default)]
pub struct Section(HashMap<String, Form>);

impl Section {
    /// Call it before the form of the account is drawn. It looks for the answer.
    pub fn of(&mut self, cx: &Cx, account: &Account) -> &mut Form {
        self.0.retain(|id, _| cx.view.snapshot.accounts.iter().any(|a| a.id == *id));
        let form = self.0.entry(account.id.clone()).or_default();
        form.update();
        form
    }
}

#[derive(Default)]
pub struct Form {
    job: Option<Job>,
    /// The group with the last change. Its result is shown below that.
    place: &'static str,
    /// The change restarts the account.
    restarts_account: bool,
    /// What the last call saves. Another call must not drop a draft.
    saves: Saves,
    error: Failure,
    /// What the person types, until it is saved.
    ports: Option<String>,
    restarts: Option<String>,
}

/// The fields that the person has clicked "Save" for.
#[derive(Clone, Copy, Default, PartialEq)]
struct Saves {
    ports: bool,
    restarts: bool,
}

impl Form {
    /// Another change has to wait.
    pub fn is_busy(&self) -> bool {
        self.job.is_some()
    }

    /// Without a call the layer already has what should be saved.
    fn send(&mut self, ui: &Ui, cx: &Cx, call: Option<Call>, saves: Saves) {
        if let Some(call) = call {
            self.error.clear();
            self.saves = saves;
            self.restarts_account = matches!(call, Call::Options { .. });
            self.job = Some(cx.call(ui, call));
        } else if saves != Saves::default() {
            self.error.clear();
            self.saved(saves);
        }
    }

    fn saved(&mut self, saves: Saves) {
        if saves.ports {
            self.ports = None;
        }
        if saves.restarts {
            self.restarts = None;
        }
    }

    /// Looks for the answer. An error keeps what the person has typed.
    fn update(&mut self) {
        if let Some(result) = self.job.as_ref().and_then(Job::take) {
            self.job = None;
            match result {
                Ok(_) => self.saved(self.saves),
                Err(e) => self.error = e.into(),
            }
        }
    }

    /// Call it below a group. It sends the change, and says what became of the
    /// last one from here.
    pub fn change(&mut self, ui: &mut Ui, cx: &Cx, place: &'static str, call: Option<Call>) {
        self.save(ui, cx, place, call, Saves::default());
    }

    fn save(&mut self, ui: &mut Ui, cx: &Cx, place: &'static str, call: Option<Call>, saves: Saves) {
        if call.is_some() || saves != Saves::default() {
            self.place = place;
        }
        self.send(ui, cx, call, saves);
        if self.place == place {
            let running = if self.restarts_account { "settings-saving-restart" } else { "settings-saving" };
            rows::result(ui, cx, place, self.job.is_some().then_some(running), &self.error);
        }
    }

    /// Who can use the proxies.
    pub fn open_ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        let saved = account.settings.as_ref();
        let mut new = saved.cloned().unwrap_or_default();
        rows::group(ui, cx, "more-tailnet-title", self.job.is_some(), |group| {
            for (value, title, hints) in [
                (&mut new.open_socks, "more-open-socks", &["more-open-hint", "more-open-effect", "more-open-udp"][..]),
                (&mut new.open_http, "more-open-http", &["more-open-hint", "more-open-effect"][..]),
            ] {
                let words = Words::new(cx, title, hints);
                let words = match (*value, account.options.proxy_auth) {
                    (true, false) => words.state(Tone::Bad, cx.t("more-open-no-password")),
                    (true, true) => words.line(cx.t("more-open-password")),
                    (false, _) => words,
                };
                // An HTTP proxy that is off has nothing to open. If it was open
                // before, it can still be closed.
                let off = (title == "more-open-http" && crate::proxy_pick::http_off(account) && !*value)
                    .then(|| cx.t("more-open-http-off"));
                let words = words.blocked(layer_reason(cx, saved.is_some()).or(off));
                *value = rows::switch(group, &words, saved.map(|_| *value)).unwrap_or(*value);
            }
            // An older layer protects nothing and cannot say so.
            let open_udp = new.open_udp;
            let words = Words::new(cx, "more-udp", &["more-udp-hint"]);
            let words = match open_udp {
                Some(true) => words.state(Tone::Bad, cx.t("more-udp-off")).more(&cx.t("more-udp-off-hint")),
                _ => words,
            };
            let words = words.blocked(layer_reason(cx, open_udp.is_some()));
            if let Some(protected) = rows::switch(group, &words, open_udp.map(|open| !open)) {
                new.open_udp = Some(!protected);
            }
        });
        let call = saved.and_then(|old| settings_call(account, old, &new));
        self.change(ui, cx, "open", call);
    }

    /// The other ports of this computer, and what happens if one stays open.
    pub fn others_ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        let saved = account.settings.as_ref();
        let (mut new, mut saves) = (saved.cloned().unwrap_or_default(), Saves::default());
        let why = || layer_reason(cx, saved.is_some());
        rows::group(ui, cx, "more-ports-title", self.job.is_some(), |group| {
            let words = Words::new(cx, "more-strict", &["more-strict-hint"]).blocked(why());
            new.strict = rows::switch(group, &words, saved.map(|old| old.strict)).unwrap_or(new.strict);
            let words = Words::new(cx, "more-ports", &["more-ports-hint"]);
            if saved.is_some() {
                let current = new.open_ports.replace(',', ", ");
                let draft = (&mut self.ports, current.as_str());
                if let Some(text) = rows::draft_row(group, cx, ("more-ports", &words), draft) {
                    new.open_ports = text;
                    saves.ports = true;
                }
            } else {
                _ = rows::switch(group, &words.blocked(why()), None);
            }
            let stop = new.stop_if_open;
            let words = Words::new(cx, "more-stop", &["more-stop-hint"]);
            let words = words.blocked(layer_reason(cx, stop.is_some()));
            new.stop_if_open = rows::switch(group, &words, stop).or(stop);
        });
        let call = saved.and_then(|old| settings_call(account, old, &new));
        self.save(ui, cx, "others", call, saves);
    }

    pub fn dns(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        let prefs = known(account);
        let words = Words::new(cx, "more-dns", &["more-dns-hint"]).blocked(prefs_reason(cx, account));
        let on = rows::group(ui, cx, "", self.job.is_some(), |group| {
            rows::switch(group, &words, prefs.map(|prefs| !prefs.tailnet_dns_off))
        });
        let call = prefs.zip(on).and_then(|(old, on)| {
            let new = Prefs { tailnet_dns_off: !on, ..old.clone() };
            prefs_call(account, old, &new)
        });
        self.change(ui, cx, "dns", call);
    }

    pub fn port(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        let used = uses_port_443(account);
        let why = if used { rows::offline(cx) } else { Some(cx.t("more-port-http")) };
        let words = Words::new(cx, "more-port", &["more-port-hint", "protection-restarts"]).blocked(why);
        let first = used && !account.options.control_port_80;
        let first = rows::group(ui, cx, "", self.job.is_some(), |group| rows::switch(group, &words, Some(first)));
        self.change(ui, cx, "port", first.and_then(|first| port_call(account, !first)));
    }

    /// Going direct by itself while the exit node is gone. It can only be
    /// turned on while the kill switch is off, but always off.
    pub fn exit_auto(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        let saved = account.settings.as_ref();
        let mut new = saved.cloned().unwrap_or_default();
        let on = new.exit_direct_auto;
        let words = Words::new(cx, "more-exit-auto", &["more-exit-auto-hint"]);
        let words = match exit_auto_reason(account, on) {
            Some(why) if on == Some(true) => words.state(Tone::Info, cx.t(why)),
            Some(why) => words.blocked(Some(cx.t(why))),
            None => words.blocked(layer_reason(cx, on.is_some())),
        };
        rows::group(ui, cx, "", self.job.is_some(), |group| {
            new.exit_direct_auto = rows::switch(group, &words, on).or(on);
        });
        let call = saved.and_then(|old| settings_call(account, old, &new));
        self.change(ui, cx, "exit auto", call);
    }

    pub fn watch(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        let words = Words::new(cx, "more-watch", &["more-watch-hint", "protection-restarts"]);
        let (words, on) = (words.blocked(rows::offline(cx)), Some(account.options.taildrop_watch));
        let busy = self.is_busy();
        let watch = rows::group(ui, cx, "more-watch-title", busy, |group| rows::switch(group, &words, on));
        self.change(ui, cx, "watch", watch.and_then(|watch| watch_call(account, watch)));
    }

    pub fn restarts(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        let saved = account.settings.as_ref();
        let words = Words::new(cx, "more-restarts", &["more-restarts-hint"]);
        let typed = rows::group(ui, cx, "", self.job.is_some(), |group| match saved {
            Some(saved) => {
                let current = saved.restart_limit.to_string();
                let draft = (&mut self.restarts, current.as_str());
                rows::draft_row(group, cx, ("more-restarts", &words), draft)
            }
            None => {
                _ = rows::switch(group, &words.blocked(layer_reason(cx, false)), None);
                None
            }
        });
        let (mut call, mut saves) = (None, Saves::default());
        if let (Some(old), Some(text)) = (saved, typed) {
            match text.trim().parse::<u32>() {
                Ok(limit) if limit <= 99 => {
                    call = settings_call(account, old, &Settings { restart_limit: limit, ..old.clone() });
                    saves.restarts = true;
                }
                _ => (self.error, self.place) = (cx.t("more-restarts-wrong").into(), "restarts"),
            }
        }
        self.save(ui, cx, "restarts", call, saves);
    }
}

#[cfg(test)]
mod tests {
    #[test]
    fn goes_direct_by_itself_only_with_the_kill_switch_certainly_off() {
        use tailsocks_backend::protocol::KillSwitch;
        let off = Account { process: Process::Running, ..Account::default() };
        assert_eq!(exit_auto_reason(&off, Some(false)), None);
        assert_eq!(exit_auto_reason(&off, None), None, "an older layer says that itself");
        let mut on = off.clone();
        on.options.kill_switch = true;
        assert_eq!(exit_auto_reason(&on, Some(false)), Some("more-exit-auto-kill"));
        let protects = Account { kill_switch: Some(KillSwitch::default()), ..off.clone() };
        assert_eq!(exit_auto_reason(&protects, Some(true)), Some("more-exit-auto-unknown"));
        let stopped = Account { process: Process::Stopped, ..off };
        assert_eq!(exit_auto_reason(&stopped, Some(false)), Some("more-exit-auto-unknown"));
    }

    use serde_json::{Value, json, to_value};
    use tailsocks_backend::{Error, Link};

    use super::super::nodes::testing::Window;
    use super::*;

    fn account() -> Account {
        Account { id: "a1".into(), process: Process::Running, state: "Running".into(), ..Account::default() }
    }

    #[test]
    fn sends_only_what_changed() {
        let a = account();
        let old = Settings { restart_limit: 5, open_ports: "22".into(), ..Settings::default() };
        assert!(settings_call(&a, &old, &old.clone()).is_none());
        let sent = |new: &Settings| to_value(settings_call(&a, &old, new).unwrap()).unwrap();
        assert_eq!(
            sent(&Settings { restart_limit: 0, open_ports: String::new(), ..old.clone() }),
            json!({"method": "account.settings", "params": {"id": "a1", "restart_limit": 0, "open_ports": ""}})
        );
        assert_eq!(
            sent(&Settings { open_socks: true, open_http: true, strict: true, ..old.clone() }),
            json!({"method": "account.settings",
                "params": {"id": "a1", "open_socks": true, "open_http": true, "strict": true}})
        );
        let known = Settings { open_udp: Some(false), ..old.clone() };
        let off = Settings { open_udp: Some(true), ..old.clone() };
        for (from, to, sent) in [(&known, &off, true), (&off, &known, false)] {
            assert_eq!(
                to_value(settings_call(&a, from, to).unwrap()).unwrap(),
                json!({"method": "account.settings", "params": {"id": "a1", "open_udp": sent}})
            );
        }
        let known = Settings { stop_if_open: Some(false), ..old.clone() };
        let on = Settings { stop_if_open: Some(true), ..old.clone() };
        for (from, to, sent) in [(&known, &on, true), (&on, &known, false)] {
            assert_eq!(
                to_value(settings_call(&a, from, to).unwrap()).unwrap(),
                json!({"method": "account.settings", "params": {"id": "a1", "stop_if_open": sent}})
            );
        }

        let prefs = Prefs { hostname: "pc".into(), accept_routes: true, ..Prefs::default() };
        assert!(prefs_call(&a, &prefs, &prefs.clone()).is_none());
        let new = Prefs { exit_node_lan: true, tailnet_dns_off: true, ..prefs.clone() };
        assert_eq!(
            to_value(prefs_call(&a, &prefs, &new).unwrap()).unwrap(),
            json!({"method": "account.prefs", "params": {"id": "a1", "exit_node_lan": true, "tailnet_dns_off": true}})
        );
        assert!(port_call(&a, false).is_none(), "port 443 is the default");
        assert_eq!(
            to_value(port_call(&a, true).unwrap()).unwrap(),
            json!({"method": "account.options", "params": {"id": "a1", "control_port_80": true}})
        );
        assert!(watch_call(&a, false).is_none(), "it is off by default");
        assert_eq!(
            to_value(watch_call(&a, true).unwrap()).unwrap(),
            json!({"method": "account.options", "params": {"id": "a1", "taildrop_watch": true}})
        );
    }

    #[test]
    fn what_is_typed_stays_until_it_is_saved() {
        let a = account();
        let mut window = Window::new(vec![a.clone()]);
        let mut form = Form { ports: Some("5555".into()), restarts: Some("7".into()), ..Form::default() };
        let mut send = |form: &mut Form, call: bool, saves: Saves| {
            let old = Settings::default();
            let new = Settings { strict: call, ..Settings::default() };
            window.frame(vec![], &mut |ui, cx| form.send(ui, cx, settings_call(&a, &old, &new), saves));
            form.update();
            assert!(form.job.is_none());
        };
        let typed = |form: &Form| (form.ports.is_some(), form.restarts.is_some());
        send(&mut form, true, Saves::default()); // another setting
        assert_eq!(typed(&form), (true, true));
        send(&mut form, true, Saves { ports: true, restarts: false });
        assert_eq!(typed(&form), (false, true));
        // What the layer already has needs no call.
        send(&mut form, false, Saves { ports: false, restarts: true });
        assert_eq!((typed(&form), window.fake.calls.lock().unwrap().len()), ((false, false), 2));

        form.ports = Some("x".into());
        let refused = Error { reason_code: String::new(), code: "bad_request".into(), message: "not a port".into() };
        window.fake.answers.lock().unwrap().push(Err(refused));
        let new = Settings { open_ports: "x".into(), ..Settings::default() };
        window.frame(vec![], &mut |ui, cx| {
            form.send(ui, cx, settings_call(&a, &Settings::default(), &new), Saves { ports: true, restarts: false });
        });
        form.update();
        assert_eq!((form.ports.as_deref(), form.error.text.as_str()), (Some("x"), "not a port"));
    }

    /// Everything that is here, as on the pages.
    fn everything(form: &mut Form, ui: &mut Ui, cx: &Cx, account: &Account) {
        form.update();
        let lan = rows::group(ui, cx, "", form.is_busy(), |group| lan(group, cx, account));
        form.change(ui, cx, "lan", lan);
        form.open_ui(ui, cx, account);
        form.others_ui(ui, cx, account);
        form.dns(ui, cx, account);
        form.port(ui, cx, account);
        form.watch(ui, cx, account);
        form.restarts(ui, cx, account);
    }

    /// With everything known, changed from its default.
    fn full() -> Account {
        let mut all = account();
        (all.options.control_port_80, all.options.taildrop_watch) = (true, true);
        all.prefs = Some(Prefs { exit_node_lan: true, tailnet_dns_off: true, ..Prefs::default() });
        let open_ports = "22,udp:1234".into();
        let settings = Settings { open_socks: true, open_http: true, strict: true, open_ports, ..Settings::default() };
        all.settings = Some(Settings { open_udp: Some(true), stop_if_open: Some(true), ..settings });
        all
    }

    /// Drawing alone sends nothing, in any state, and fits into the smallest
    /// window next to its navigation.
    #[test]
    fn drawing_sends_nothing() {
        use std::sync::Arc;

        use eframe::egui;
        use tailsocks_backend::{Backend, Fake, View};

        let fake = Arc::new(Fake::default());
        let backend: Arc<dyn Backend> = fake.clone();
        let theme = pinus_egui_kit::platform::appearance::native_preset().theme(true);
        let mut old_layer = account();
        old_layer.prefs = Some(Prefs::default());
        let mut http = full();
        (http.control_url, http.prefs) = ("http://headscale.lan:8080".into(), None);
        let (mut protected, mut no_udp) = (http.clone(), http.clone());
        let settings = full().settings.unwrap();
        protected.settings = Some(Settings { open_udp: Some(false), stop_if_open: None, ..settings.clone() });
        // A layer from before this setting.
        no_udp.settings = Some(Settings { open_udp: None, stop_if_open: None, ..settings });
        for a in [account(), old_layer, full(), http, protected, no_udp] {
            for lang in ["en", "ru"] {
                let i18n = crate::i18n::I18n::new(Some(lang));
                let view = View { link: Link::Connected, ..View::default() };
                let (mut form, mut selected, mut page) = (Form::default(), None, crate::ui::Page::Settings);
                let ctx = egui::Context::default();
                for _ in 0..3 {
                    let mut out = ctx.run_ui(egui::RawInput::default(), |ui| {
                        let cx = Cx {
                            backend: &backend,
                            view: &view,
                            i18n: &i18n,
                            theme: &theme,
                            account: &mut selected,
                            page: &mut page,
                        };
                        ui.set_max_width(360.0);
                        everything(&mut form, ui, &cx, &a);
                        assert!(ui.min_rect().width() <= 361.0, "{lang}: {}", ui.min_rect().width());
                    });
                    out.textures_delta.clear(); // nothing is painted
                }
                assert!(form.job.is_none() && fake.calls.lock().unwrap().is_empty(), "{a:?}");
            }
        }
    }

    /// Each click sends only its own change.
    #[test]
    fn every_switch_sends_its_change() {
        let method = |name: &str, params: Value| json!({"method": format!("account.{name}"), "params": params});
        for (title, call) in [
            ("The local network, if the exit node fails", method("prefs", json!({"id": "a1", "exit_node_lan": false}))),
            ("Open SOCKS5 to the tailnet", method("settings", json!({"id": "a1", "open_socks": false}))),
            ("Open the HTTP proxy to the tailnet", method("settings", json!({"id": "a1", "open_http": false}))),
            ("Protect SOCKS5's UDP from the tailnet", method("settings", json!({"id": "a1", "open_udp": false}))),
            ("Close the other ports to the tailnet", method("settings", json!({"id": "a1", "strict": false}))),
            ("Stop if closing is not confirmed", method("settings", json!({"id": "a1", "stop_if_open": false}))),
            ("DNS of the tailnet (MagicDNS)", method("prefs", json!({"id": "a1", "tailnet_dns_off": false}))),
            ("Port 443 first", method("options", json!({"id": "a1", "control_port_80": false}))),
            ("Notice sooner that a sender is gone", method("options", json!({"id": "a1", "taildrop_watch": false}))),
        ] {
            let (mut window, mut form) = (Window::new(vec![full()]), Form::default());
            window.size.y = 1500.0;
            let mut draw = |ui: &mut Ui, cx: &mut Cx| {
                let account = cx.account().unwrap().clone();
                everything(&mut form, ui, cx, &account);
            };
            window.click(title, &mut draw);
            let sent: Vec<_> = window.fake.calls.lock().unwrap().iter().map(|c| to_value(c).unwrap()).collect();
            assert_eq!(sent, [call], "{title}");
        }
    }

    /// An HTTP proxy that is off has nothing to open: the row is blocked with
    /// the reason, unless it was open and can be closed.
    #[test]
    fn open_http_is_blocked_while_the_proxy_is_off() {
        let draw_with = |mut a: Account, open: bool| {
            a.options.http_off = true;
            a.http_addr.clear();
            a.settings.as_mut().unwrap().open_http = open;
            let (mut window, mut form) = (Window::new(vec![a]), Form::default());
            window.size.y = 1500.0;
            window.settle(&mut |ui, cx| {
                let account = cx.account().unwrap().clone();
                everything(&mut form, ui, cx, &account);
            });
            window
        };
        let window = draw_with(full(), false);
        assert!(window.shows(&window.i18n.t("more-open-http-off")), "{:?}", window.texts());
        let window = draw_with(full(), true);
        assert!(!window.shows(&window.i18n.t("more-open-http-off")), "an open one can be closed");
    }

    /// The short lines, and the rest behind the "i".
    #[test]
    fn what_is_open_or_not_protected_is_visible() {
        let shown = |account: Account, link: Link| {
            let (mut window, mut form) = (Window::new(vec![account]), Form::default());
            window.size.y = 1500.0;
            window.fake.view.lock().unwrap().link = link;
            window.settle(&mut |ui, cx| {
                let account = cx.account().unwrap().clone();
                everything(&mut form, ui, cx, &account);
            });
            window
        };
        let (open, off) = ("Open without a password", "This protection is off");
        for link in [Link::Connected, Link::Connecting] {
            let window = shown(full(), link.clone());
            assert!(window.shows(open) && window.shows(off), "{link:?}: {:?}", window.texts());
        }
        let mut password = full();
        password.options.proxy_auth = true;
        assert!(is_unprotected(&full()) && !is_unprotected(&password) && !is_unprotected(&account()));
        let window = shown(password, Link::Connected);
        assert!(!window.shows(open) && window.shows(off));

        // An older layer protects nothing, but that is not "off" either.
        let mut old = full();
        old.settings.as_mut().unwrap().open_udp = None;
        let window = shown(old, Link::Connected);
        assert!(!window.shows(off) && window.shows("The background program is too old"));
        let window = shown(account(), Link::Connected);
        assert!(window.shows("The background program is too old") && !window.shows(open));
        let window = shown(Account { prefs: None, ..full() }, Link::Connected);
        assert!(window.shows("Start the account and log in"));

        for language in ["en", "ru"] {
            let i18n = crate::i18n::I18n::new(Some(language));
            for id in ["more-open-effect", "more-udp-off-hint", "more-stop-hint", "more-lan-hint", "more-strict-hint"] {
                assert!(i18n.t(id).chars().count() > 80, "{language}: {id} says what it means");
            }
        }
    }

    #[test]
    fn says_what_can_be_changed() {
        let mut a = account();
        assert!(known(&a).is_none(), "not known is not off");
        a.prefs = Some(Prefs::default());
        assert!(known(&a).is_some());
        assert!(!lan_enabled(&a, &Prefs::default()), "a switch that does nothing");
        assert!(lan_enabled(&a, &Prefs { exit_node_lan: true, ..Prefs::default() }), "it can be turned off");
        a.options.kill_switch = true;
        assert!(lan_enabled(&a, &Prefs::default()));
        for (process, state) in [(Process::Running, "NeedsLogin"), (Process::Stopped, ""), (Process::Starting, "")] {
            (a.process, a.state) = (process, state.into());
            assert!(known(&a).is_none());
        }
        for (url, used) in [("", true), ("https://h.example.com", true), ("http://headscale.lan:8080", false)] {
            a.control_url = url.into();
            assert_eq!(uses_port_443(&a), used, "{url}");
        }
    }
}
