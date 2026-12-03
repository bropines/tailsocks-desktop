//! What a file would change, and with which calls. Nothing here changes
//! anything. All of it is made again for each frame from what is known now.

use serde_json::Value;
use tailsocks_backend::{Account, Call};

use super::fields::{self, Field, Sends, Values};
use crate::design::look::Os;
use crate::general::General;
use crate::home::layout::portable::{self, Here};

/// One setting that the file has with another value.
#[derive(Clone)]
pub struct Change {
    pub field: &'static Field,
    /// `None` is not known. Then it cannot be changed.
    pub now: Option<Value>,
    pub new: Value,
    pub risky: bool,
    /// The message that says why it cannot be changed now, as on the settings
    /// page.
    pub blocked: Option<&'static str>,
}

impl Change {
    /// Two changes are the same question to the user only if all of this is.
    pub fn id(&self) -> (&'static str, Option<Value>, Value) {
        (self.field.key, self.now.clone(), self.new.clone())
    }
}

fn change(field: &'static Field, now: Result<Value, &'static str>, new: &Value) -> Option<Change> {
    let (now, blocked) = match now {
        Ok(now) if now == *new => return None,
        Ok(now) => (Some(now), None),
        Err(why) => (None, Some(why)),
    };
    let risky = now.as_ref().is_some_and(|now| field.is_risky(now, new));
    Some(Change { field, now, new: new.clone(), risky, blocked })
}

pub fn of_app(saved: &Values, general: &General, here: &Here) -> Vec<Change> {
    let (now, home) = (fields::of_app(general), general.settings().home);
    let checking = general.updates.lock().unwrap().checking();
    let mut out = Vec::new();
    for &(field, ref new) in saved {
        let now = now.iter().find(|(known, _)| known.key == field.key).map(|(_, value)| value.clone());
        // What it would really be then, so all of that is shown.
        let merged = match field.sends {
            Sends::Layout(view) => new.as_str().and_then(|text| portable::merged(&home, view, text, here)),
            _ => None,
        };
        let new = merged.map_or_else(|| new.clone(), Value::from);
        let is_layout = matches!(field.sends, Sends::Layout(_));
        let why = if is_layout { "backup-layout-broken" } else { "settings-unknown" };
        let Some(mut change) = change(field, now.ok_or(why), &new) else { continue };
        let needs_accounts = is_layout && new.as_str().is_some_and(portable::needs_accounts);
        if needs_accounts && here.accounts.is_empty() && change.blocked.is_none() {
            change.blocked = Some("backup-layout-no-accounts");
        } else if !field.is_for(Os::THIS) {
            change.blocked = Some("backup-not-here");
        } else if checking && field.key == "update_betas" {
            change.blocked = Some("updates-checking");
        }
        out.push(change);
    }
    out
}

/// `is_on` says whether the user wants a change. Some need the kill switch,
/// which this import may turn on too.
pub fn of_account(saved: &Values, account: &Account, is_on: impl Fn(&Change) -> bool) -> Vec<Change> {
    let mut all: Vec<Change> =
        saved.iter().filter_map(|&(field, ref new)| change(field, field.now(account), new)).collect();
    let now = account.options.kill_switch;
    let switch = all.iter().find(|change| change.field.key == "kill_switch" && is_on(change));
    let then = switch.map_or(now, |_| !now);
    let uses_port_443 = account.control_url.is_empty() || account.control_url.starts_with("https://");
    for change in all.iter_mut().filter(|change| change.blocked.is_none()) {
        change.blocked = match change.field.key {
            "kill_switch_dns" | "kill_switch_cgnat" | "kill_switch_search" | "kill_switch_allow" if !then => {
                Some("protection-needs")
            }
            // It is changed before the kill switch, which may then fail.
            "exit_node_lan" if change.new == Value::Bool(true) && !(now && then) => Some("more-lan-needs"),
            "control_port_80" if !uses_port_443 => Some("more-port-http"),
            // The addresses are never in a file.
            "lan_return" | "lan_this_computer" if account.lan.is_none() => Some("backup-lan-needs"),
            _ => None,
        };
    }
    all
}

/// A call with the keys of what it changes.
pub type Step = (Call, Vec<&'static str>);

/// In this order: what makes something safer comes before the rest, so the
/// rest is not done if it fails. tailscaled's own settings come before what
/// restarts it, because then they are not known for a while.
const ORDER: [(Sends, Option<bool>); 10] = [
    (Sends::Prefs, Some(false)),
    (Sends::Settings, Some(false)),
    (Sends::DriveProxy, Some(false)),
    (Sends::DriveProxy, Some(true)),
    (Sends::Settings, Some(true)),
    (Sends::Prefs, Some(true)),
    (Sends::Options, None),
    (Sends::Control, None),
    (Sends::Networks, None),
    (Sends::Lan, None),
];

/// For these changes of an account, and only for them.
pub fn steps(id: &str, changes: &[Change]) -> Vec<Step> {
    let mut out = Vec::new();
    for (sends, risky) in ORDER {
        let fits = |change: &&Change| change.field.sends == sends && risky.is_none_or(|risky| risky == change.risky);
        let part: Vec<&Change> = changes.iter().filter(fits).collect();
        if let Some(call) = call(id.to_owned(), sends, &part) {
            out.push((call, part.iter().map(|change| change.field.key).collect()));
        }
    }
    out
}

/// How often a running account restarts for these changes: once for each call
/// that does that.
pub fn restarts(changes: &[Change]) -> usize {
    let wanted = |sends: Sends| changes.iter().any(|change| change.field.sends == sends);
    ORDER.iter().filter(|(sends, _)| sends.restarts() && wanted(*sends)).count()
}

fn call(id: String, sends: Sends, changes: &[&Change]) -> Option<Call> {
    let value = |key: &str| changes.iter().find(|change| change.field.key == key).map(|change| &change.new);
    let flag = |key: &str| value(key).and_then(Value::as_bool);
    let text = |key: &str| value(key).and_then(Value::as_str).map(str::to_owned);
    if changes.is_empty() {
        return None;
    }
    Some(match sends {
        Sends::App(_) | Sends::HomeView | Sends::Layout(_) => return None,
        Sends::Prefs => Call::Prefs {
            id,
            hostname: None,
            accept_routes: flag("accept_routes"),
            shields_up: flag("shields_up"),
            exit_node_lan: flag("exit_node_lan"),
            tailnet_dns_off: flag("tailnet_dns_off"),
        },
        Sends::Settings => Call::Settings {
            id,
            restart_limit: value("restart_limit").and_then(Value::as_u64).and_then(|n| u32::try_from(n).ok()),
            open_socks: flag("open_socks"),
            open_http: flag("open_http"),
            strict: flag("strict"),
            open_ports: text("open_ports"),
            open_udp: flag("open_udp"),
            stop_if_open: flag("stop_if_open"),
            exit_direct_auto: None, // not in a backup
            managed_port_open: None,
        },
        Sends::DriveProxy => Call::DriveProxy {
            id,
            on: None,
            read_only: None,
            allow_redirects: flag("drive_redirects"),
            allow_any_pages: flag("drive_any_pages"),
            new_port: false,
            new_password: false,
        },
        Sends::Options => Call::Options {
            id,
            kill_switch: flag("kill_switch"),
            kill_switch_dns: flag("kill_switch_dns"),
            kill_switch_cgnat: flag("kill_switch_cgnat"),
            control_port_80: flag("control_port_80"),
            kill_switch_search: flag("kill_switch_search"),
            taildrop_watch: flag("taildrop_watch"),
            lan_auth_delay_off: None,
            http_off: flag("http_off"),
        },
        Sends::Control => Call::Control {
            id,
            proxy: text("control_proxy"),
            password: None,
            dns_servers: text("dns_servers"),
            dns_rescue_off: flag("dns_rescue_off"),
            proxy_doh: text("proxy_doh"),
            dns_without_control_proxy: flag("dns_without_control_proxy"),
            no_system_proxy: flag("no_system_proxy"),
        },
        Sends::Networks => Call::AllowNetworks { id, networks: text("kill_switch_allow")? },
        Sends::Lan => Call::SetLan {
            id,
            addresses: None,
            reopens: flag("lan_return"),
            this_computer: flag("lan_this_computer"),
            close: vec![],
        },
    })
}

#[cfg(test)]
mod tests {
    use serde_json::{json, to_value};
    use tailsocks_backend::Process;

    use super::super::fields::{ACCOUNT, APP, Kind};
    use super::super::testing::{NOTHING, account, field, general};
    use super::*;
    use crate::home::layout::Kind as Tile;

    fn values(all: &[(&str, Value)]) -> Values {
        all.iter().map(|(key, value)| (field(key), value.clone())).collect()
    }

    fn blocked(changes: &[Change]) -> Vec<(&str, Option<&str>)> {
        changes.iter().map(|change| (change.field.key, change.blocked)).collect()
    }

    /// Each setting in its own call, which says that and nothing else.
    #[test]
    fn every_setting_reaches_its_call() {
        let home = account("a1", "Home");
        for field in ACCOUNT {
            let new = match field.kind {
                Kind::Flag => json!(true),
                Kind::Number(_) => json!(7),
                _ => json!("none"),
            };
            let change = change(field, field.now(&home), &new).unwrap();
            let steps = steps("a1", &[change]);
            let [(call, keys)] = &steps[..] else { panic!("{}: {} calls", field.key, steps.len()) };
            assert_eq!(keys, &[field.key]);
            let call = to_value(call).unwrap();
            let name = match field.key {
                "control_proxy" => "proxy",
                "kill_switch_allow" => "networks",
                "drive_redirects" => "allow_redirects",
                "drive_any_pages" => "allow_any_pages",
                "lan_return" => "return",
                "lan_this_computer" => "this_computer",
                key => key,
            };
            assert_eq!(call["params"], json!({ "id": "a1", name: new }), "{}", field.key);
            let method = match field.sends {
                Sends::Prefs => "account.prefs",
                Sends::Settings => "account.settings",
                Sends::DriveProxy => "account.drive_proxy",
                Sends::Options => "account.options",
                Sends::Control => "account.control",
                Sends::Networks => "account.allow_networks",
                Sends::Lan => "account.lan",
                _ => panic!("{} is the app's", field.key),
            };
            assert_eq!(call["method"], method);
        }
        assert!(APP.iter().all(|f| matches!(f.sends, Sends::App(_) | Sends::HomeView | Sends::Layout(_))));
    }

    #[test]
    fn what_is_safer_comes_first_and_restarts_are_counted() {
        let mut home = account("a1", "Home");
        home.prefs.as_mut().unwrap().tailnet_dns_off = true;
        home.options.kill_switch = true;
        let saved = values(&[
            ("kill_switch_allow", json!("10.0.0.0/8")),
            ("dns_servers", json!("9.9.9.9")),
            ("control_proxy", json!("none")),
            ("taildrop_watch", json!(true)),
            ("accept_routes", json!(true)),
            ("tailnet_dns_off", json!(false)),
            ("open_socks", json!(true)),
            ("strict", json!(true)),
        ]);
        let changes = of_account(&saved, &home, |_| true);
        let keys: Vec<_> = steps("a1", &changes).into_iter().map(|(_, keys)| keys).collect();
        let expected: [&[&str]; 7] = [
            &["tailnet_dns_off"],
            &["strict"],
            &["open_socks"],
            &["accept_routes"],
            &["taildrop_watch"],
            &["dns_servers", "control_proxy"],
            &["kill_switch_allow"],
        ];
        assert_eq!(keys, expected);
        assert_eq!(restarts(&changes), 3);
        let keep = |change: &&Change| !change.field.sends.restarts();
        let others: Vec<Change> = changes.iter().filter(keep).cloned().collect();
        assert_eq!((restarts(&others), others.len()), (0, 4));
        assert!(steps("a1", &[]).is_empty());
    }

    /// "Off" is what the file has as true, and it comes after what is safer.
    #[test]
    fn turning_off_a_protection_of_webdav_is_a_risk() {
        let mut home = account("a1", "Home");
        home.drive_proxy.as_mut().unwrap().allow_any_pages = true;
        let saved = values(&[("drive_redirects", json!(true)), ("drive_any_pages", json!(false))]);
        let changes = of_account(&saved, &home, |_| true);
        let risky: Vec<_> = changes.iter().map(|change| (change.field.key, change.risky)).collect();
        assert_eq!(risky, [("drive_redirects", true), ("drive_any_pages", false)]);
        let sent = |step: &Step| to_value(&step.0).unwrap()["params"].take();
        let steps: Vec<_> = steps("a1", &changes).iter().map(sent).collect();
        let expected = [json!({"id": "a1", "allow_any_pages": false}), json!({"id": "a1", "allow_redirects": true})];
        assert_eq!(steps, expected);

        // A layer without it cannot be changed, and is not shown as protected.
        home.drive_proxy = None;
        let changes = of_account(&saved, &home, |_| true);
        assert!(changes.iter().all(|change| change.blocked == Some("more-old-layer") && change.now.is_none()));
    }

    #[test]
    fn only_what_differs_is_a_change() {
        let home = account("a1", "Home");
        let saved = values(&[("strict", json!(false)), ("open_http", json!(true)), ("restart_limit", json!(5))]);
        let changes = of_account(&saved, &home, |_| true);
        assert_eq!(blocked(&changes), [("open_http", None)]);
        assert!(changes[0].risky && changes[0].now == Some(json!(false)));

        // An account that does not run has settings that are not known.
        let stopped = Account { process: Process::Stopped, ..home };
        let changes = of_account(&values(&[("shields_up", json!(false))]), &stopped, |_| true);
        assert_eq!(blocked(&changes), [("shields_up", Some("more-unknown"))]);
        assert_eq!(changes[0].now, None);
    }

    #[test]
    fn follows_the_rules_of_the_settings_page() {
        let mut home = account("a1", "Home");
        home.control_url = "http://headscale.lan:8080".into();
        let around = [("kill_switch_dns", json!(true)), ("exit_node_lan", json!(true))];
        let saved = values(&around);
        let off = [("kill_switch_dns", Some("protection-needs")), ("exit_node_lan", Some("more-lan-needs"))];
        assert_eq!(blocked(&of_account(&saved, &home, |_| true)), off);

        // Turned on together with it, but only if the user wants that.
        let saved = values(&[&[("kill_switch", json!(true))][..], &around].concat());
        assert_eq!(blocked(&of_account(&saved, &home, |_| true))[1..], [("kill_switch_dns", None), off[1]]);
        assert_eq!(blocked(&of_account(&saved, &home, |_| false))[1..], off);

        home.options.kill_switch = true;
        assert!(of_account(&saved, &home, |_| true).iter().all(|change| change.blocked.is_none()));
        let saved = values(&[&[("kill_switch", json!(false))][..], &around].concat());
        assert_eq!(blocked(&of_account(&saved, &home, |_| true))[1..], off);

        let port = values(&[("control_port_80", json!(true))]);
        assert_eq!(blocked(&of_account(&port, &home, |_| true)), [("control_port_80", Some("more-port-http"))]);

        // A file never opens anything to the local network.
        let lan = values(&[("lan_return", json!(true)), ("lan_this_computer", json!(true))]);
        let closed = of_account(&lan, &home, |_| true);
        assert!(closed.iter().all(|change| change.blocked == Some("backup-lan-needs")) && closed.len() == 2);
        home.lan = Some(Default::default());
        let opened = of_account(&lan, &home, |_| true);
        assert!(opened.iter().all(|change| change.blocked.is_none() && change.risky) && opened.len() == 2);
    }

    #[test]
    fn the_app_only_takes_what_this_system_has() {
        let general = general();
        let saved = values(&[("theme", json!("dark")), ("scale", json!(100)), ("window_back", json!("mica"))]);
        let here = (Os::THIS != Os::Windows).then_some("backup-not-here");
        assert_eq!(blocked(&of_app(&saved, &general, &NOTHING)), [("theme", None), ("window_back", here)]);
    }

    /// What stays is in the value that is shown and then made.
    #[test]
    fn a_layout_is_shown_as_it_would_be() {
        let general = general();
        let saved = values(&[("home_layout_one", json!("columns=2;tiles=settings"))]);
        let here = Here { accounts: &[], in_use: &|kind| kind == Tile::Proxy };
        let changes = of_app(&saved, &general, &here);
        let [change] = &changes[..] else { panic!("{} changes", changes.len()) };
        assert_eq!((&change.now, &change.new), (&Some(json!("")), &json!("columns=2;tiles=settings,proxy")));
        assert!(!change.risky && change.blocked.is_none());

        let all = values(&[("home_layout_all", json!("columns=0;tiles=exit@,settings"))]);
        assert_eq!(
            blocked(&of_app(&all, &general, &NOTHING)),
            [("home_layout_all", Some("backup-layout-no-accounts"))]
        );
        let here = Here { accounts: &["0a1b2c3d4e5f"], ..NOTHING };
        assert_eq!(blocked(&of_app(&all, &general, &here)), [("home_layout_all", None)]);

        general.change(|s| s.home = json!({ "one": 1 }));
        let broken = of_app(&saved, &general, &NOTHING);
        assert_eq!(blocked(&broken), [("home_layout_one", Some("backup-layout-broken"))]);
        assert_eq!(broken[0].now, None);
        assert_eq!(blocked(&of_app(&all, &general, &here)), [("home_layout_all", None)], "each on its own");
    }
}
