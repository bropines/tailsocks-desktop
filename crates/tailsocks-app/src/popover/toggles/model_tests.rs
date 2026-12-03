use std::net::SocketAddr;
use std::sync::Arc;

use serde_json::json;
use tailsocks_backend::protocol::{Agents, ByeDpi, DnsBridge, Lan, LanAddress, LanState, TunHev, TunStatus};
use tailsocks_backend::{Link, Process, Snapshot};

use super::*;
use crate::screens::nodes::testing::account;

fn en() -> I18n {
    I18n::new(Some("en"))
}

fn view(link: Link, accounts: Vec<Account>) -> View {
    View { link, snapshot: Arc::new(Snapshot { seq: 1, accounts, ..Snapshot::default() }) }
}

fn second() -> Account {
    Account { id: "a2".into(), name: "Work".into(), process: Process::Stopped, ..Account::default() }
}

/// The inputs with everything that may change.
struct Case {
    view: View,
    chosen: Chosen,
    switches: Switches,
    tun_here: bool,
    data: Data,
    system_proxy: SystemProxy,
    running: BTreeSet<Kind>,
    errors: BTreeMap<Kind, Failure>,
    busy: Busy,
}

impl Case {
    fn new(accounts: Vec<Account>) -> Case {
        Case {
            view: view(Link::Connected, accounts),
            chosen: Chosen {
                tiles: Some(Kind::ALL.iter().map(|k| k.id().to_owned()).collect()),
                account: String::new(),
            },
            switches: Switches::default(),
            tun_here: true,
            data: Data::default(),
            system_proxy: SystemProxy::Off,
            running: BTreeSet::new(),
            errors: BTreeMap::new(),
            busy: Busy::default(),
        }
    }

    fn all_on(mut self) -> Case {
        for feature in [Feature::Tun, Feature::Lan, Feature::ByeDpi, Feature::Agents] {
            self.switches.set(feature, true);
        }
        self
    }

    fn tile(&self, kind: Kind) -> Tile {
        let inputs = Inputs {
            view: &self.view,
            chosen: &self.chosen,
            switches: self.switches,
            tun_here: self.tun_here,
            data: &self.data,
            system_proxy: self.system_proxy.clone(),
            running: &self.running,
            errors: &self.errors,
            menu_busy: &self.busy,
        };
        tile(&inputs, &en(), kind)
    }

    fn change(&mut self, change: impl FnOnce(&mut Account)) {
        let mut snapshot = (*self.view.snapshot).clone();
        change(&mut snapshot.accounts[0]);
        self.view.snapshot = Arc::new(snapshot);
    }
}

fn calls(press: &Press) -> Vec<serde_json::Value> {
    match press {
        Press::Act(Act::Calls(calls)) | Press::Ask(_, Act::Calls(calls)) => json(calls),
        other => panic!("no calls: {other:?}"),
    }
}

#[test]
fn without_the_layer_nothing_is_current_and_nothing_can_be_done() {
    for link in [Link::Connecting, Link::Stopped, Link::Failed("refused".into())] {
        let mut case = Case::new(vec![account(20)]).all_on();
        case.view.link = link.clone();
        for kind in Kind::ALL.into_iter().filter(|kind| *kind != Kind::SystemProxy) {
            let tile = case.tile(kind);
            assert_eq!((tile.tone, tile.on), (Tone::Unknown, None), "{link:?} {kind:?}: unknown is not off");
            assert!(matches!(tile.press, Press::None(_)), "{link:?} {kind:?}");
        }
        // The app's own record is still known.
        assert_eq!(case.tile(Kind::SystemProxy).on, Some(false));
    }
}

#[test]
fn the_kill_switch_sends_what_its_page_sends() {
    let mut case = Case::new(vec![account(0)]);
    let tile = case.tile(Kind::KillSwitch);
    assert_eq!((tile.on, tile.line.as_str()), (Some(false), "The kill switch is off"));
    let on = json!({"method": "account.options", "params": {"id": "a1", "kill_switch": true}});
    assert_eq!(calls(&tile.press), [on]);
    assert_eq!(tile.open, Place::Setting("protection-kill-switch", "a1".into()));

    case.change(|a| a.options.kill_switch = true);
    let tile = case.tile(Kind::KillSwitch);
    assert_eq!(tile.on, Some(true));
    assert_eq!(tile.tone, Tone::Unknown, "running, but tailscaled has not said how it protects");
    let Press::Act(Act::Calls(off)) = &tile.press else { panic!("{:?}", tile.press) };
    assert_eq!(json(off), [json!({"method": "account.options", "params": {"id": "a1", "kill_switch": false}})]);
    assert!(crate::confirm::needs(&off[0]).is_some(), "the system confirms the user first");
}

#[test]
fn for_all_accounts_a_click_turns_on_those_that_are_off() {
    let mut on = second();
    on.options.kill_switch = true;
    let case = Case::new(vec![account(0), on.clone()]);
    let tile = case.tile(Kind::KillSwitch);
    assert_eq!((tile.tone, tile.line.as_str(), tile.on), (Tone::Warn, "On in 1 of 2", Some(false)));
    assert_eq!(calls(&tile.press), [json!({"method": "account.options", "params": {"id": "a1", "kill_switch": true}})]);
    assert_eq!(tile.open, Place::Setting("protection-kill-switch", String::new()));

    let mut first = account(0);
    first.options.kill_switch = true;
    let both = Case::new(vec![first, on.clone()]);
    let tile = both.tile(Kind::KillSwitch);
    assert_eq!((tile.line.as_str(), tile.on), ("On", Some(true)));
    assert_eq!(calls(&tile.press).len(), 2, "off for both, each with its confirmation");

    // One chosen account is only that one.
    let mut one = Case::new(vec![account(0), on]);
    one.chosen.account = "a2".into();
    let tile = one.tile(Kind::KillSwitch);
    assert_eq!(tile.on, Some(true));
    assert_eq!(
        calls(&tile.press),
        [json!({"method": "account.options", "params": {"id": "a2", "kill_switch": false}})]
    );
    // An account that is gone is all of them again.
    one.chosen.account = "gone".into();
    assert_eq!(one.tile(Kind::KillSwitch).line, "On in 1 of 2");
}

fn tun(enabled: bool, hev: Option<TunHev>) -> Tun {
    let status =
        TunStatus { enabled, state: if enabled { "running" } else { "stopped" }.into(), hev, ..TunStatus::default() };
    Tun { service: "answers".into(), owner: "you".into(), status: Some(status), ..Tun::default() }
}

fn idle_hev() -> Option<TunHev> {
    Some(TunHev { state: "stopped".into(), guard: "off".into(), ..TunHev::default() })
}

#[test]
fn the_mode_has_the_choices_of_the_home_page() {
    let mut case = Case::new(vec![account(0)]).all_on();
    let tile = case.tile(Kind::Mode);
    assert_eq!((tile.tone, tile.line.as_str(), tile.on), (Tone::Busy, "Asking…", None), "before the answer");
    assert!(matches!(tile.press, Press::None(_)));

    case.data.tun = Some(Err(Failure::from("no answer".to_owned())));
    let tile = case.tile(Kind::Mode);
    assert_eq!((tile.tone, tile.line.as_str(), tile.on), (Tone::Unknown, "no answer", None));

    case.data.tun = Some(Ok(tun(false, idle_hev())));
    let tile = case.tile(Kind::Mode);
    assert_eq!((tile.on, tile.line.as_str()), (Some(false), "Proxy"));
    let Press::Choose(choices) = &tile.press else { panic!("{:?}", tile.press) };
    let names: Vec<_> = choices.iter().map(|c| (c.text.as_str(), c.chosen)).collect();
    assert_eq!(names, [("Proxy", true), ("TUN via hev", false), ("TUN native", false)]);
    assert!(matches!(choices[0].press, Press::None(_)), "already the proxy");
    assert_eq!(calls(&choices[1].press), [json!({"method": "tun.hev_on", "params": {"id": "a1"}})]);
    let Press::Ask(question, Act::Calls(on)) = &choices[2].press else { panic!("{:?}", choices[2].press) };
    assert_eq!(question.title, en().t("tun-ask-on"), "the question of the TUN page");
    assert!(!question.danger && question.texts.contains(&en().t("tun-reachable")));
    assert_eq!(json(on), [json!({"method": "tun.on", "params": {}})]);
    assert!(tile.offers(&Act::Calls(on.clone())) && !tile.offers(&Act::Calls(vec![Call::TunOff {}])));

    // On: back to the proxy, asked while the block may be on.
    case.data.tun = Some(Ok(tun(true, idle_hev())));
    let tile = case.tile(Kind::Mode);
    assert_eq!((tile.on, tile.tone), (Some(true), Tone::Good));
    let Press::Choose(choices) = &tile.press else { panic!() };
    assert!(matches!(&choices[0].press, Press::Ask(question, _) if question.danger));
    let mut without_block = tun(true, idle_hev());
    without_block.status.as_mut().unwrap().block = "off".into();
    case.data.tun = Some(Ok(without_block));
    let Press::Choose(choices) = case.tile(Kind::Mode).press else { panic!() };
    assert!(
        matches!(&choices[0].press, Press::Act(Act::Calls(off)) if json(off) == [json!({"method": "tun.off", "params": {}})])
    );

    // Several accounts: hev belongs to one.
    let mut several = Case::new(vec![account(0), second()]).all_on();
    several.data.tun = case.data.tun.clone();
    let tile = several.tile(Kind::Mode);
    assert!(tile.greyed && tile.line == "Choose one account above", "{tile:?}");
}

#[test]
fn what_is_not_here_is_greyed_with_its_reason() {
    let mut case = Case::new(vec![account(0)]);
    case.tun_here = false;
    let tile = case.tile(Kind::Mode);
    assert!(tile.greyed && tile.line == "Not available here" && tile.on.is_none());

    let absent = Tun { service: "absent".into(), ..Tun::default() };
    let mut case = Case::new(vec![account(0)]).all_on();
    case.data.tun = Some(Ok(absent));
    assert_eq!(case.tile(Kind::Mode).line, "Proxy only: no TUN service");

    let case = Case { system_proxy: SystemProxy::NotHere, ..Case::new(vec![account(0)]) };
    assert!(case.tile(Kind::SystemProxy).greyed);
}

#[test]
fn an_experiment_that_is_off_leads_to_its_switch() {
    let case = Case::new(vec![account(0)]);
    for (kind, title) in
        [(Kind::ByeDpi, "exp-byedpi"), (Kind::Lan, "exp-lan"), (Kind::Agents, "exp-agents"), (Kind::Mode, "exp-tun")]
    {
        let tile = case.tile(kind);
        assert!(tile.greyed && tile.line == "Experimental: turn on", "{kind:?}");
        assert_eq!(
            (tile.press.clone(), tile.open.clone()),
            (Press::Open, Place::Setting(title, String::new())),
            "{kind:?}"
        );
    }
    // What is in use stays, as on its page.
    let mut used = Case::new(vec![account(0)]);
    used.change(|a| {
        a.options.byedpi = true;
        a.byedpi = Some(ByeDpi { state: "running".into(), bundled: true, ..ByeDpi::default() });
    });
    let tile = used.tile(Kind::ByeDpi);
    assert!(!tile.greyed && tile.on == Some(true));
    assert_eq!(calls(&tile.press), [json!({"method": "account.byedpi", "params": {"id": "a1", "on": false}})]);
}

#[test]
fn bye_dpi_asks_on_its_page_before_a_program_of_the_user() {
    let mut case = Case::new(vec![account(0)]).all_on();
    case.change(|a| a.byedpi = Some(ByeDpi { state: "stopped".into(), bundled: true, ..ByeDpi::default() }));
    let tile = case.tile(Kind::ByeDpi);
    assert_eq!(calls(&tile.press), [json!({"method": "account.byedpi", "params": {"id": "a1", "on": true}})]);
    case.change(|a| a.options.byedpi_program = "/opt/ciadpi".into());
    assert_eq!(case.tile(Kind::ByeDpi).press, Press::Open, "the page asks first");
    case.change(|a| {
        a.options.byedpi_program.clear();
        a.byedpi = Some(ByeDpi { state: "stopped".into(), bundled: false, ..ByeDpi::default() });
    });
    assert_eq!(case.tile(Kind::ByeDpi).press, Press::Open, "there is no program");
    case.change(|a| a.byedpi = None);
    assert_eq!(case.tile(Kind::ByeDpi).on, None, "an older layer");
}

fn open_lan() -> Lan {
    let at = LanAddress { interface: "en0".into(), address: "192.168.1.5".into() };
    Lan { addresses: vec![LanState { at, state: "open".into(), ..LanState::default() }], ..Lan::default() }
}

#[test]
fn lan_proxies_close_here_and_open_on_their_page() {
    let mut case = Case::new(vec![account(0)]).all_on();
    assert_eq!(case.tile(Kind::Lan).on, None, "the layer has not said");
    case.change(|a| a.lan_known = true);
    let tile = case.tile(Kind::Lan);
    assert_eq!((tile.on, tile.press.clone()), (Some(false), Press::Open), "opening asks on the page");
    case.change(|a| a.lan = Some(open_lan()));
    let tile = case.tile(Kind::Lan);
    assert_eq!(tile.on, Some(true));
    let close = json!({"method": "account.lan", "params": {"id": "a1", "close": ["192.168.1.5"]}});
    assert_eq!(calls(&tile.press), [close]);
}

#[test]
fn pac_and_trusted_networks_come_from_their_answers() {
    let mut case = Case::new(vec![account(0)]);
    for kind in [Kind::Pac, Kind::Trusted] {
        let tile = case.tile(kind);
        assert_eq!((tile.on, tile.line.as_str()), (None, "Asking…"), "{kind:?}");
    }
    case.data.pac.insert("a1".into(), Ok(Pac { on: true, ..Pac::default() }));
    case.data.trusted.insert("a1".into(), Err(Failure::from("refused".to_owned())));
    let tile = case.tile(Kind::Pac);
    assert_eq!((tile.on, tile.tone), (Some(true), Tone::Good));
    assert_eq!(calls(&tile.press), [json!({"method": "account.set_pac", "params": {"id": "a1", "on": false}})]);
    let tile = case.tile(Kind::Trusted);
    assert_eq!((tile.on, tile.line.as_str(), tile.tone), (None, "refused", Tone::Unknown));
    case.data.trusted.insert("a1".into(), Ok(TrustedNetwork::default()));
    let tile = case.tile(Kind::Trusted);
    let on = json!({"method": "account.set_trusted_network", "params": {"id": "a1", "on": true}});
    assert_eq!(calls(&tile.press), [on]);
}

#[test]
fn the_dns_bridge_needs_an_account_from_its_page() {
    let mut case = Case::new(vec![account(0), second()]);
    assert_eq!(case.tile(Kind::DnsBridge).on, None, "an older layer");
    let mut snapshot = (*case.view.snapshot).clone();
    snapshot.dns_bridge = Some(DnsBridge { state: "off".into(), ..DnsBridge::default() });
    case.view.snapshot = Arc::new(snapshot.clone());
    let tile = case.tile(Kind::DnsBridge);
    assert_eq!((tile.on, tile.press.clone()), (Some(false), Press::Open), "which account?");
    snapshot.accounts.truncate(1);
    case.view.snapshot = Arc::new(snapshot);
    let tile = case.tile(Kind::DnsBridge);
    assert_eq!(calls(&tile.press), [json!({"method": "dns_bridge.set", "params": {"on": true, "account": "a1"}})]);
}

#[test]
fn agents_end_with_the_question_of_their_page() {
    let mut case = Case::new(vec![account(0)]).all_on();
    let mut snapshot = (*case.view.snapshot).clone();
    snapshot.agents = Some(Agents { tokens: 2, ..Agents::default() });
    case.view.snapshot = Arc::new(snapshot.clone());
    let tile = case.tile(Kind::Agents);
    assert_eq!((tile.on, tile.line.as_str()), (Some(true), "2 tokens"));
    let Press::Ask(question, act) = &tile.press else { panic!("{:?}", tile.press) };
    assert!(question.danger && question.title == en().t("agents-end-question"));
    assert_eq!(act, &Act::Calls(vec![Call::AgentsEnd {}]));
    snapshot.agents = Some(Agents { tokens: 0, ..Agents::default() });
    case.view.snapshot = Arc::new(snapshot);
    assert_eq!(case.tile(Kind::Agents).press, Press::Open, "a token is made on its page");
}

#[test]
fn the_system_proxy_goes_back_here_and_is_turned_on_on_its_page() {
    let address: SocketAddr = "127.0.0.1:1056".parse().unwrap();
    let case = Case { system_proxy: SystemProxy::On("a1".into(), address), ..Case::new(vec![account(0)]) };
    let tile = case.tile(Kind::SystemProxy);
    assert_eq!((tile.on, tile.line.as_str()), (Some(true), "To Personal"));
    assert_eq!(tile.press, Press::Act(Act::RestoreSystemProxy));
    let off = Case::new(vec![account(0)]);
    assert_eq!(off.tile(Kind::SystemProxy).press, Press::Open);
    assert_eq!(off.tile(Kind::SystemProxy).open, Place::Page(Page::Apps, "a1".into()));
    let unknown = Case { system_proxy: SystemProxy::Unknown, ..Case::new(vec![account(0)]) };
    assert_eq!(unknown.tile(Kind::SystemProxy).on, None);
}

/// The exit node and the menu: the same commands, enabled the same way.
#[test]
fn the_exit_node_offers_what_the_menu_offers() {
    let mut case = Case::new(vec![account(20)]);
    let menu = tray::describe(&case.view, &en(), &case.busy).menu;
    let tile = case.tile(Kind::ExitNode);
    assert_eq!((tile.on, tile.line.as_str()), (Some(false), "none"));
    let Press::Choose(choices) = &tile.press else { panic!("{:?}", tile.press) };
    assert_eq!(choices.len(), 3);
    for choice in choices {
        let Press::Act(Act::Menu(command)) = &choice.press else { panic!("{choice:?}") };
        assert!(crate::quick::offers(&menu, command), "{command:?}");
    }
    case.busy = Busy { accounts: ["a1".to_owned()].into(), stopping: false };
    let Press::Choose(choices) = case.tile(Kind::ExitNode).press else { panic!() };
    assert!(choices.iter().all(|choice| matches!(choice.press, Press::None(_))), "a call of the menu runs");
    let stopped = Case::new(vec![second()]);
    assert!(stopped.tile(Kind::ExitNode).greyed);
}

#[test]
fn send_file_needs_a_connected_account() {
    assert_eq!(Case::new(vec![account(0)]).tile(Kind::SendFile).press, Press::Act(Act::Send));
    assert!(Case::new(vec![second()]).tile(Kind::SendFile).greyed);
}

#[test]
fn a_running_call_and_an_error_are_shown() {
    let mut case = Case::new(vec![account(0)]);
    case.running.insert(Kind::KillSwitch);
    case.errors.insert(Kind::KillSwitch, Failure::from("refused".to_owned()));
    let tile = case.tile(Kind::KillSwitch);
    assert_eq!((tile.tone, tile.press), (Tone::Busy, Press::None("Waiting for an answer…".into())));
    assert_eq!(tile.error.as_deref(), Some("refused"));
}

#[test]
fn the_grid_has_the_chosen_tiles_and_the_choice_of_account() {
    let mut case = Case::new(vec![account(0), second()]);
    case.chosen = Chosen::default();
    let inputs = Inputs {
        view: &case.view,
        chosen: &case.chosen,
        switches: case.switches,
        tun_here: true,
        data: &case.data,
        system_proxy: SystemProxy::Off,
        running: &case.running,
        errors: &case.errors,
        menu_busy: &case.busy,
    };
    let grid = grid(&inputs, &en());
    let kinds: Vec<Kind> = grid.tiles.iter().map(|tile| tile.kind).collect();
    assert_eq!(kinds, Kind::DEFAULTS);
    assert_eq!(grid.scope.chosen, "");
    let names: Vec<_> = grid.scope.choices.iter().map(|(_, name)| name.as_str()).collect();
    assert_eq!(names, ["All accounts", "Personal", "Work"]);
    let only = Case::new(vec![account(0)]);
    let inputs = Inputs { view: &only.view, ..inputs };
    assert!(super::grid(&inputs, &en()).scope.choices.is_empty(), "nothing to choose");
}
