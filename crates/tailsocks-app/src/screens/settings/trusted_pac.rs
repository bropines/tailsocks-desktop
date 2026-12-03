//! Account-specific trusted networks and PAC settings.

use eframe::egui::Ui;
use tailsocks_backend::protocol::{Pac, TrustedNetwork};
use tailsocks_backend::{Account, Call};

use super::edit::Action;
use super::rows::{self, Words};
use crate::design::{Tone, parts};
use crate::screens::tun::poll::{PAUSE, Poll};
use crate::ui::Cx;

#[derive(Default)]
pub struct Form {
    trusted: Poll<TrustedNetwork>,
    pac: Poll<Pac>,
    trusted_change: Action,
    pac_change: Action,
    domains: Option<String>,
}

impl Form {
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        let trusted_busy = self.trusted_change.busy();
        let pac_busy = self.pac_change.busy();
        if self.trusted_change.answer.take().is_some() {
            self.trusted.renew();
        }
        if self.pac_change.answer.take().is_some() {
            self.pac.renew();
            self.domains = None;
        }
        self.trusted.update(ui, cx, || Call::TrustedNetwork { id: account.id.clone() }, PAUSE);
        self.pac.update(ui, cx, || Call::Pac { id: account.id.clone() }, PAUSE);
        let trusted = self.trusted.value.clone();
        let pac = self.pac.value.clone();
        let mut trusted_call = None;
        let mut pac_call = None;
        rows::group(ui, cx, "trusted-title", trusted_busy, |group| {
            let mut words = Words::new(cx, "trusted-on", &["trusted-hint"]);
            let status = match &trusted {
                None => {
                    let why = self.trusted.problem.reason(cx.i18n);
                    if why.is_empty() { cx.t("trusted-unknown") } else { why }
                }
                Some(n) if !n.problem.is_empty() => n.problem.clone(),
                Some(n) if !n.action_problem.is_empty() => n.action_problem.clone(),
                Some(n) if n.key.is_empty() => cx.t("trusted-unknown"),
                Some(n) if n.trusted => cx.t("trusted-current-yes"),
                Some(_) => cx.t("trusted-current-no"),
            };
            words = words.state(Tone::Info, status).blocked(rows::offline(cx));
            if let Some(on) = rows::switch(group, &words, trusted.as_ref().map(|n| n.on)) {
                trusted_call = Some(Call::SetTrustedNetwork { id: account.id.clone(), on: Some(on), networks: None });
            }
            if let Some(n) = &trusted {
                let source = match n.source.as_str() {
                    "wifi" => cx.t("trusted-source-wifi"),
                    "gateway" => cx.t("trusted-source-gateway"),
                    "interface" => cx.t("trusted-source-interface"),
                    _ => cx.t("trusted-unknown"),
                };
                let details =
                    if n.fallback_reason.is_empty() { source } else { format!("{}: {}", source, n.fallback_reason) };
                let current = if n.name.is_empty() { cx.t("trusted-unknown") } else { n.name.clone() };
                let current = Words::new(cx, "trusted-current", &[]).line(current).more(&details);
                let can_add = !n.key.is_empty() && !n.networks.contains(&n.key);
                if group.button_if(can_add, current.row(), &cx.t("trusted-add")).clicked() {
                    let mut networks = n.networks.clone();
                    networks.push(n.key.clone());
                    trusted_call =
                        Some(Call::SetTrustedNetwork { id: account.id.clone(), on: None, networks: Some(networks) });
                }
                for name in &n.networks {
                    let row = Words::named(name.clone());
                    if group.button(row.row(), &cx.t("trusted-remove")).clicked() {
                        let networks = n.networks.iter().filter(|v| *v != name).cloned().collect();
                        trusted_call = Some(Call::SetTrustedNetwork {
                            id: account.id.clone(),
                            on: None,
                            networks: Some(networks),
                        });
                    }
                }
            }
        });
        if let Some(call) = trusted_call {
            self.trusted_change.send(ui, cx, call);
        }
        rows::result(ui, cx, "trusted", trusted_busy.then_some("settings-saving"), &self.trusted_change.error);
        parts::gap(ui);
        let egui_ctx = ui.ctx().clone();
        rows::group(ui, cx, "pac-title", pac_busy, |group| {
            let reason = self.pac.problem.reason(cx.i18n);
            let words = Words::new(cx, "pac-on", &["pac-hint"])
                .state(Tone::Unknown, if reason.is_empty() && pac.is_none() { cx.t("pac-unknown") } else { reason })
                .blocked(rows::offline(cx));
            if let Some(on) = rows::switch(group, &words, pac.as_ref().map(|p| p.on)) {
                pac_call = Some(Call::SetPac { id: account.id.clone(), on: Some(on), domains: None, cgnat: None });
            }
            if let Some(p) = &pac {
                let words = Words::new(cx, "pac-domains", &["pac-domains-hint"]).blocked(rows::offline(cx));
                if let Some(value) =
                    rows::draft_row(group, cx, ("pac-domains", &words), (&mut self.domains, &p.domains.join(", ")))
                {
                    let domains =
                        value.split(',').map(str::trim).filter(|s| !s.is_empty()).map(str::to_owned).collect();
                    pac_call =
                        Some(Call::SetPac { id: account.id.clone(), on: None, domains: Some(domains), cgnat: None });
                }
                // Add the current tailnet suffix to the same explicit domain
                // list. Without a known fully qualified name, do not guess.
                let suffix = account
                    .node
                    .as_ref()
                    .and_then(|node| node.name.split_once('.'))
                    .map(|(_, suffix)| suffix.trim_end_matches('.'))
                    .filter(|suffix| suffix.contains('.'));
                let words = Words::new(cx, "pac-tailnet", &["pac-tailnet-hint"])
                    .line(suffix.unwrap_or(&cx.t("pac-tailnet-unknown")).to_owned())
                    .blocked(rows::offline(cx));
                let included = suffix.map(|suffix| p.domains.iter().any(|d| d.eq_ignore_ascii_case(suffix)));
                if let (Some(suffix), Some(on)) = (suffix, rows::switch(group, &words, included)) {
                    let mut domains: Vec<_> =
                        p.domains.iter().filter(|d| !d.eq_ignore_ascii_case(suffix)).cloned().collect();
                    if on {
                        domains.push(suffix.to_owned());
                    }
                    pac_call =
                        Some(Call::SetPac { id: account.id.clone(), on: None, domains: Some(domains), cgnat: None });
                }
                let words = Words::new(cx, "pac-cgnat", &["pac-cgnat-hint"]).blocked(rows::offline(cx));
                if let Some(cgnat) = rows::switch(group, &words, Some(p.cgnat)) {
                    pac_call =
                        Some(Call::SetPac { id: account.id.clone(), on: None, domains: None, cgnat: Some(cgnat) });
                }
                let status = if !p.problem.is_empty() {
                    p.problem.clone()
                } else {
                    match p.state.as_str() {
                        "off" => cx.t("pac-off"),
                        "open" => cx.t("pac-open"),
                        "starting" => cx.t("pac-starting"),
                        _ => cx.t("pac-unknown"),
                    }
                };
                let words = Words::new(cx, "pac-url", &["pac-url-hint"]).line(if p.url.is_empty() {
                    status
                } else {
                    format!("{} — {}", p.url, status)
                });
                if group.button_if(!p.url.is_empty(), words.row(), &cx.t("pac-copy")).clicked() {
                    egui_ctx.copy_text(p.url.clone());
                }
            }
        });
        if let Some(call) = pac_call {
            self.pac_change.send(ui, cx, call);
        }
        rows::result(ui, cx, "pac", pac_busy.then_some("settings-saving"), &self.pac_change.error);
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::screens::nodes::testing::{Window, account};
    use serde_json::{json, to_value};

    #[test]
    fn displays_current_network_and_sends_only_clicked_changes() {
        let mut window = Window::new(vec![account(0)]);
        window.size.y = 1000.0;
        window.fake.answers.lock().unwrap().extend([
            Ok(json!({"on": false, "networks": [], "key": "ssid:home", "name": "home", "source": "wifi", "trusted": false})),
            Ok(json!({"on": false, "domains": [], "cgnat": false, "state": "off"})),
        ]);
        let mut form = Form::default();
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            let account = cx.account().unwrap().clone();
            form.ui(ui, cx, &account);
        };
        window.settle(&mut draw);
        assert!(window.shows("home"), "{:?}", window.texts());
        window.click("Add", &mut draw);
        let calls = window.fake.calls.lock().unwrap();
        let changes: Vec<_> = calls
            .iter()
            .filter(|c| matches!(c, Call::SetTrustedNetwork { .. } | Call::SetPac { .. }))
            .map(|c| to_value(c).unwrap())
            .collect();
        assert_eq!(
            changes,
            [json!({"method": "account.set_trusted_network", "params": {"id": "a1", "networks": ["ssid:home"]}})]
        );
    }

    #[test]
    fn copies_pac_url_and_changes_only_the_requested_setting() {
        let mut window = Window::new(vec![account(0)]);
        window.size.y = 1000.0;
        window.fake.answers.lock().unwrap().extend([
            Ok(json!({"on": false, "networks": [], "trusted": false, "problem": "test reason"})),
            Ok(json!({"on": true, "domains": ["example.test"], "cgnat": false, "state": "open", "url": "http://127.0.0.1:20001/proxy.pac"})),
        ]);
        let mut form = Form::default();
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            let account = cx.account().unwrap().clone();
            form.ui(ui, cx, &account);
        };
        window.settle(&mut draw);
        assert!(window.shows("test reason"), "{:?}", window.texts());
        window.click("Copy", &mut draw);
        assert_eq!(window.copied.as_deref(), Some("http://127.0.0.1:20001/proxy.pac"));
        window.click("Proxy 100.64.0.0/10 addresses", &mut draw);
        let calls = window.fake.calls.lock().unwrap();
        let changes: Vec<_> = calls
            .iter()
            .filter(|c| matches!(c, Call::SetTrustedNetwork { .. } | Call::SetPac { .. }))
            .map(|c| to_value(c).unwrap())
            .collect();
        assert_eq!(changes, [json!({"method": "account.set_pac", "params": {"id": "a1", "cgnat": true}})]);
    }

    #[test]
    fn tailnet_switch_adds_only_the_current_suffix() {
        let mut window = Window::new(vec![account(0)]);
        window.size.y = 1000.0;
        window.fake.answers.lock().unwrap().extend([
            Ok(json!({"on": false, "networks": [], "trusted": false})),
            Ok(json!({"on": false, "domains": [], "cgnat": false, "state": "off"})),
        ]);
        let mut form = Form::default();
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            let account = cx.account().unwrap().clone();
            form.ui(ui, cx, &account);
        };
        window.settle(&mut draw);
        window.click("Proxy tailnet names", &mut draw);
        let calls = window.fake.calls.lock().unwrap();
        let changes: Vec<_> =
            calls.iter().filter(|c| matches!(c, Call::SetPac { .. })).map(|c| to_value(c).unwrap()).collect();
        assert_eq!(
            changes,
            [json!({"method": "account.set_pac", "params": {"id": "a1", "domains": ["example.ts.net"]}})]
        );
    }
}
