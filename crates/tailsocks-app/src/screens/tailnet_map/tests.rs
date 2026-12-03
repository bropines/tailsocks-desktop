use eframe::egui::Key;
use serde_json::json;
use tailsocks_backend::protocol::{DeviceTraffic, Traffic};
use tailsocks_backend::{Call, Error, Link};

use super::super::nodes::testing::{Window, account};
use super::super::ping::testing::answered;
use super::*;

fn page(
    screen: &mut Screen,
    traffic: Option<&Arc<traffic::Data>>,
    opened: &mut Option<String>,
    ui: &mut Ui,
    cx: &mut Cx,
) {
    let account = cx.account().unwrap().clone();
    if let Some(id) = screen.ui(ui, cx, &account, traffic) {
        *opened = Some(id);
    }
}

/// The closure that draws the map, made again each time, so that a test can
/// look at the screen in between.
macro_rules! draw {
    ($screen:expr, $traffic:expr, $opened:expr) => {
        &mut |ui: &mut Ui, cx: &mut Cx| page(&mut $screen, $traffic.as_ref(), &mut $opened, ui, cx)
    };
}

fn open() -> Screen {
    Screen { open: true, ..Screen::default() }
}

/// n2 direct, n4 and n6 through relays, n8 idle. The even ones are online.
fn traffic() -> Option<Arc<traffic::Data>> {
    let device = |id: &str, path: &str| DeviceTraffic { id: id.into(), path: path.into(), ..Default::default() };
    let devices = vec![
        device("n2", "direct"),
        device("n4", "relay"),
        device("n6", "peer_relay"),
        device("n8", "idle"),
        device("n1", "direct"), // offline, whatever traffic says
    ];
    Some(Arc::new(traffic::Data::new(Traffic { devices, ..Default::default() })))
}

fn asked(window: &Window) -> usize {
    let calls = window.fake.calls.lock().unwrap();
    calls.iter().filter(|c| matches!(c, Call::Places { .. })).count()
}

#[test]
fn every_device_is_on_the_ring_of_its_way_and_says_so_in_words() {
    let (mut screen, mut window, traffic, mut opened) = (open(), Window::new(vec![account(8)]), traffic(), None);
    window.size.y = 900.0;
    window.settle(draw!(screen, traffic, opened));
    let names = [
        "host-0002, Direct",
        "host-0004, Relay",
        "host-0006, Relay",
        "host-0008, Online, path not checked yet",
        "host-0001, Offline",
    ];
    for name in names {
        assert!(window.hears(name), "{name}: {:?}", window.texts());
    }
    for text in ["Direct: 1", "Relay: 2", "Online, path not checked yet: 1", "Offline: 4"] {
        assert!(window.shows(text), "{text}: {:?}", window.texts());
    }
    let whole = "Tailnet map with 9 devices, this one among them. Direct: 1 · Relay: 2 · Online, path not checked yet: 1 · Offline: 4. \
                 The arrow keys move it, plus and minus zoom, 0 shows everything. The list has the same devices.";
    assert!(window.hears(whole));
    // A click chooses a device and shows its card. Its page is opened from the card.
    window.click_named("host-0004, Relay", draw!(screen, traffic, opened));
    assert!(
        opened.is_none()
            && window.shows("Open device page")
            && window.shows("Addresses: 100.64.0.4, fd7a:115c:a1e0::4"),
        "{:?}",
        window.texts()
    );
    window.click("Open device page", draw!(screen, traffic, opened));
    assert_eq!(opened.take().as_deref(), Some("n4"), "its page is opened by the page of the devices");
    window.click_named("This device", draw!(screen, traffic, opened));
    assert!(opened.is_none() && !window.shows("Ping"), "this device cannot be pinged");
    window.click("Open device page", draw!(screen, traffic, opened));
    assert_eq!(opened.take().as_deref(), Some("self"));
    assert_eq!(asked(&window), 1, "the routes and places are asked for once");
}

#[test]
fn nobody_is_called_offline_or_direct_without_current_information() {
    let (mut screen, mut window, traffic, mut opened) = (open(), Window::new(vec![account(4)]), traffic(), None);
    window.fake.view.lock().unwrap().link = Link::Connecting;
    window.settle(draw!(screen, traffic, opened));
    assert!(window.hears("host-0001, Not known") && window.hears("host-0002, Not known"));
    assert!(!window.hears("host-0002, Direct") && !window.hears("host-0001, Offline"));
    assert!(!window.shows("Online only"), "nobody knows which are online");
    assert_eq!(asked(&window), 0);
}

#[test]
fn a_thousand_devices_are_groups_that_lead_to_the_list() {
    let (mut screen, mut window, traffic, mut opened) = (open(), Window::new(vec![account(1000)]), None, None);
    window.size.y = 900.0;
    window.settle(draw!(screen, traffic, opened));
    assert!(screen.canvas.drawn() < 300, "{} marks", screen.canvas.drawn());
    let (ring, count) = *screen.canvas.groups().last().expect("not all of 1000 devices have room");
    let ring_name = ["Direct", "Relay", "Not known", "Offline"][ring];
    let group = format!("{count} more devices, {ring_name}. Opens the list of them.");
    window.click_named(&group, draw!(screen, traffic, opened));
    assert_eq!((screen.kind, screen.filter.ring), (Kind::List, Some(Ring::ALL[ring])));
    window.settle(draw!(screen, traffic, opened));
    // All of them are in the list, in a group that is closed until it is opened.
    let all = screen.plan.devs.len();
    assert!(all >= 500, "{all}");
    assert!(window.hears(&format!("{ring_name}, {all} devices, closed")), "{:?}", window.texts());
    window.click_named(&format!("{ring_name}, {all} devices, closed"), draw!(screen, traffic, opened));
    assert!(window.hears(&format!("{ring_name}, {all} devices, open")));
    let rows = window.texts().iter().filter(|t| t.starts_with("host-") || t.starts_with("very-")).count();
    assert!((3..40).contains(&rows), "only the rows that can be seen: {rows}");
    window.click(&format!("Only {ring_name}: show all"), draw!(screen, traffic, opened));
    assert_eq!(screen.filter.ring, None);
}

/// Otherwise it grows under the pointer, and the groups move away from it.
#[test]
fn scrolling_changes_neither_the_size_nor_the_groups() {
    let (mut screen, mut window, traffic, mut opened) = (open(), Window::new(vec![account(1000)]), None, None);
    window.size = eframe::egui::vec2(600.0, 520.0);
    let mut seen = Vec::new();
    for offset in [0.0, 30.0, 60.0, 0.0] {
        let mut top = 0.0;
        window.settle(&mut |ui, cx| {
            let area = eframe::egui::ScrollArea::vertical().auto_shrink(false).vertical_scroll_offset(offset);
            area.show(ui, |ui| {
                top = ui.cursor().top();
                parts::column(ui, 560.0, |ui| page(&mut screen, traffic.as_ref(), &mut opened, ui, cx));
                ui.add_space(800.0);
            });
        });
        assert!(!screen.canvas.groups().is_empty());
        seen.push((top, screen.canvas.size(), screen.canvas.drawn(), screen.canvas.groups()));
    }
    assert!((seen[0].0 - seen[2].0 - 60.0).abs() < 1.0, "CONTROL: it was scrolled: {seen:?}");
    let (_, height) = seen[0].1.expect("it was drawn");
    assert!((250..550).contains(&height), "CONTROL: it is not at its limits: {height}");
    for (_, size, drawn, groups) in &seen {
        assert_eq!((size, drawn, groups), (&seen[0].1, &seen[0].2, &seen[0].3));
    }
}

#[test]
fn zooms_and_moves_with_the_buttons_and_the_keyboard() {
    let (mut screen, mut window, traffic, mut opened) = (open(), Window::new(vec![account(6)]), None, None);
    window.settle(draw!(screen, traffic, opened));
    window.click_named("Zoom in", draw!(screen, traffic, opened));
    window.click_named("Zoom in", draw!(screen, traffic, opened));
    assert!(screen.canvas.scale().is_some(), "zoomed in");
    window.click_named("Show everything", draw!(screen, traffic, opened));
    assert_eq!(screen.canvas.scale(), None, "the whole map again");

    let key = screen.canvas.id().expect("the map was drawn");
    window.press(key, Key::Plus, draw!(screen, traffic, opened));
    let after_plus = screen.canvas.scale();
    assert!(after_plus.is_some(), "plus zooms in");
    window.press(key, Key::Minus, draw!(screen, traffic, opened));
    assert!(screen.canvas.scale() != after_plus, "minus zooms out");
    window.press(key, Key::Plus, draw!(screen, traffic, opened));
    window.press(key, Key::Num0, draw!(screen, traffic, opened));
    assert_eq!(screen.canvas.scale(), None, "0 shows everything");
}

#[test]
fn filters_leave_only_what_they_name_and_say_how_many() {
    let mut a = account(8);
    (a.peers[0].owner, a.peers[0].shared) = ("bob@example.com".into(), "in".into());
    a.peers[1].tags = vec!["tag:server".into()];
    let (mut screen, mut window, traffic, mut opened) = (open(), Window::new(vec![a]), traffic(), None);
    window.size.y = 900.0;
    window.settle(draw!(screen, traffic, opened));
    assert!(!window.shows("Showing"));
    window.click("Online only", draw!(screen, traffic, opened));
    assert!(window.shows("Showing 4 of 8 devices") && window.shows("Offline: 0"), "{:?}", window.texts());
    assert!(!window.hears("host-0001, Offline"));
    screen.filter = Filter { tag: Some("tag:server".into()), ..Filter::default() };
    window.settle(draw!(screen, traffic, opened));
    assert!(window.shows("Showing 1 of 8 devices") && window.hears("Tag: tag:server"));
    screen.filter = Filter { owner: Some("bob@example.com".into()), ..Filter::default() };
    window.settle(draw!(screen, traffic, opened));
    assert!(window.shows("Showing 1 of 8 devices") && window.hears("Owner: bob@example.com"));
    screen.filter = Filter { tag: Some("tag:missing".into()), ..Filter::default() };
    window.settle(draw!(screen, traffic, opened));
    assert!(window.shows("No device matches"));
    window.click("Clear the filters", draw!(screen, traffic, opened));
    assert!(screen.filter.is_empty() && window.hears("host-0002, Direct"), "{:?}", window.texts());
}

/// n4 is behind a DERP relay, and n6 behind another device.
#[test]
fn the_routes_have_each_relay_and_lead_to_the_same_devices() {
    let device = |id: &str, path: &str, addr: &str| DeviceTraffic {
        id: id.into(),
        path: path.into(),
        addr: addr.into(),
        ..Default::default()
    };
    let devices =
        vec![device("n2", "direct", "x"), device("n4", "relay", "fra"), device("n6", "peer_relay", "203.0.113.9:7")];
    let traffic = Some(Arc::new(traffic::Data::new(Traffic { devices, ..Default::default() })));
    let (mut screen, mut window, mut opened) = (open(), Window::new(vec![account(8)]), None);
    window.size.y = 900.0;
    window.click("Routes", draw!(screen, traffic, opened));
    let hub = "DERP relay fra, 1 device. Opens the list of devices by relay.";
    for name in
        ["host-0002, Direct", "host-0004, Relay", "host-0008, Online, path not checked yet", "host-0001, Offline", hub]
    {
        assert!(window.hears(name), "{name}: {:?}", window.texts());
    }
    window.click_named("host-0006, Relay", draw!(screen, traffic, opened));
    window.click("Open device page", draw!(screen, traffic, opened));
    assert_eq!(opened.take().as_deref(), Some("n6"));
    window.click_named(hub, draw!(screen, traffic, opened));
    let chosen = (screen.kind, screen.filter.ring, screen.grouping);
    assert_eq!(chosen, (Kind::List, Some(Ring::Relay), Grouping::Route));
    window.settle(draw!(screen, traffic, opened));
    for group in ["203.0.113.9, 1 devices, open", "fra, 1 devices, open"] {
        assert!(window.hears(group), "{group}: {:?}", window.texts());
    }
    // Back on the rings there are no relays.
    screen.filter = Filter::default();
    window.click("Map", draw!(screen, traffic, opened));
    assert!(!window.hears(hub) && window.hears("host-0004, Relay"));

    // Without current information there is no relay either.
    window.click("Routes", draw!(screen, traffic, opened));
    window.fake.view.lock().unwrap().link = Link::Connecting;
    window.settle(draw!(screen, traffic, opened));
    assert!(!window.hears(hub) && window.hears("host-0004, Not known") && window.hears("host-0001, Not known"));
}

/// Nothing is worked out again because a frame is drawn.
#[test]
fn a_thousand_devices_have_their_routes_and_a_frame_costs_little() {
    let device = |n: usize| DeviceTraffic {
        id: format!("n{n}"),
        path: "relay".into(),
        addr: format!("r{:02}", n % 28),
        ..Default::default()
    };
    let devices = (1..=600).map(device).collect();
    let traffic = Some(Arc::new(traffic::Data::new(Traffic { devices, ..Default::default() })));
    let (mut screen, mut window, mut opened) = (open(), Window::new(vec![account(1000)]), None);
    screen.kind = Kind::Routes;
    window.size.y = 900.0;
    window.settle(draw!(screen, traffic, opened));
    assert!((10..300).contains(&screen.canvas.drawn()), "{} marks", screen.canvas.drawn());
    let version = screen.version;
    window.settle(draw!(screen, traffic, opened));
    assert_eq!(screen.version, version);
    let offline = "more devices, Offline. Opens the list of them.";
    let name = (1..=1000).map(|n| format!("{n} {offline}")).find(|name| window.hears(name));
    window.click_named(&name.expect("not all of them have room"), draw!(screen, traffic, opened));
    assert_eq!((screen.kind, screen.filter.ring), (Kind::List, Some(Ring::Offline)));
}

/// Several can be chosen without opening the list again, and what does
/// nothing now is not offered.
#[test]
fn more_filters_are_in_a_list_that_stays_open() {
    let mut a = account(8);
    for (n, peer) in a.peers.iter_mut().enumerate() {
        peer.os = if n < 4 { "windows" } else { "" }.into();
    }
    let (mut screen, mut window, traffic, mut opened) = (open(), Window::new(vec![a.clone()]), traffic(), None);
    window.size.y = 900.0;
    window.click("More filters", draw!(screen, traffic, opened));
    assert!(window.shows("Other or not known") && !window.shows("macOS"), "{:?}", window.texts());
    assert!(!window.shows("Exit nodes") && !window.shows("Subnet routers"), "nobody is one, or it is not known");
    window.click("Through DERP", draw!(screen, traffic, opened));
    window.click("Through another device", draw!(screen, traffic, opened));
    assert!(window.shows("Showing 2 of 8 devices") && window.shows("Filters: 2"), "{:?}", window.texts());
    window.click("Windows", draw!(screen, traffic, opened));
    assert!(window.shows("Showing 1 of 8 devices") && window.hears("host-0004, Relay"));
    // Without the ways they do nothing, and can still be taken back.
    let none = None;
    window.settle(draw!(screen, none, opened));
    assert!(window.shows("Showing 4 of 8 devices") && window.shows("Through DERP"), "{:?}", window.texts());
    screen.filter = Filter { query: "0007".into(), ..Filter::default() };
    window.settle(draw!(screen, none, opened));
    assert!(window.shows("Showing 1 of 8 devices") && !window.shows("Through DERP"), "{:?}", window.texts());
    assert!(window.hears("Name, address or system"));
}

#[test]
fn the_list_has_the_same_devices_with_their_roles_and_routes() {
    let mut a = account(10); // n10 offers an exit node
    a.peers[0].online = true; // n1
    let (mut screen, mut window, traffic, mut opened) = (open(), Window::new(vec![a]), traffic(), None);
    window.size.y = 1400.0;
    let routes = json!({ "devices": [{ "id": "n2", "routes": ["10.0.0.0/8", "192.168.0.0/16"], "routes_more": 3 }] });
    window.fake.answers.lock().unwrap().push(Ok(routes));
    screen.kind = Kind::List;
    window.settle(draw!(screen, traffic, opened));
    for group in [
        "Direct, 2 devices, open",
        "Relay, 2 devices, open",
        "Online, path not checked yet, 2 devices, open",
        "Offline, 4 devices, open",
    ] {
        assert!(window.hears(group), "{group}: {:?}", window.texts());
    }
    assert!(window.hears("host-0004 · Relay"), "{:?}", window.texts());
    assert!(window.hears("host-0002 · Direct · subnet router"));
    assert!(window.hears("host-0010 · Online, path not checked yet · exit node"));
    window.click_named("Direct, 2 devices, open", draw!(screen, traffic, opened));
    assert!(window.hears("Direct, 2 devices, closed") && !window.hears("host-0002 · Direct · subnet router"));
    window.click_named("Direct, 2 devices, closed", draw!(screen, traffic, opened));

    screen.grouping = Grouping::Role;
    window.settle(draw!(screen, traffic, opened));
    assert!(window.shows("Subnet routers") && window.shows("Exit nodes") && window.shows("Other devices"));
    assert!(window.shows("Routes: 10.0.0.0/8, 192.168.0.0/16 +3"), "{:?}", window.texts());
    window.click_named("host-0002 · Direct · subnet router", draw!(screen, traffic, opened));
    assert_eq!(opened.take().as_deref(), Some("n2"));
    window.click_named("This device · laptop", draw!(screen, traffic, opened));
    assert_eq!(opened.take().as_deref(), Some("self"));
}

#[test]
fn says_why_the_routes_are_not_known_and_does_not_guess() {
    let (mut screen, mut window, traffic, mut opened) = (open(), Window::new(vec![account(6)]), None, None);
    window.size.y = 900.0;
    let e = Error { reason_code: String::new(), code: "failed".into(), message: "no such method".into() };
    window.fake.answers.lock().unwrap().push(Err(e));
    (screen.kind, screen.grouping) = (Kind::List, Grouping::Role);
    window.settle(draw!(screen, traffic, opened));
    assert!(window.shows("Routes and places could not be asked for") && window.shows("no such method"));
    assert!(window.shows("Which devices are subnet routers is not known now"));
    assert!(!window.shows("Subnet routers"), "nobody is called a router without knowing");
    let routes = json!({ "devices": [{ "id": "n2", "routes": ["10.0.0.0/8"] }] });
    window.fake.answers.lock().unwrap().push(Ok(routes));
    window.click("Try again", draw!(screen, traffic, opened));
    assert_eq!(asked(&window), 2);
    assert!(window.shows("Subnet routers") && !window.shows("no such method"));
}

#[test]
fn a_tailnet_without_other_devices_says_so() {
    let (mut screen, mut window, traffic, mut opened) = (open(), Window::new(vec![account(0)]), None, None);
    window.settle(draw!(screen, traffic, opened));
    assert!(window.shows(&window.i18n.t("devices-empty")));
}

#[test]
fn everything_fits_and_no_name_touches_another_in_any_window() {
    let mut a = account(60);
    for (n, peer) in a.peers.iter_mut().enumerate() {
        if n % 7 == 0 {
            peer.name = format!("{}.example.ts.net", "very-long-name-".repeat(8));
        }
    }
    for (at, mut window) in Window::all(std::slice::from_ref(&a)) {
        let (mut screen, traffic, mut opened) = (open(), traffic(), None);
        window.settle(draw!(screen, traffic, opened));
        window.assert_readable(&at);
        // Names are there from the start, where they have room.
        assert!(
            window.texts().iter().any(|t| t.starts_with("host-") || t.starts_with("very-")),
            "{at}: {:?}",
            window.texts()
        );
        // Zoomed in far enough for names, they are drawn too.
        for _ in 0..14 {
            if screen.canvas.scale().is_some_and(|scale| scale >= 0.9) {
                break;
            }
            window.click_named(&window.i18n.t("tmap-zoom-in"), draw!(screen, traffic, opened));
        }
        window.settle(draw!(screen, traffic, opened));
        window.assert_readable(&at);
        screen.kind = Kind::Routes;
        window.settle(draw!(screen, traffic, opened));
        window.assert_readable(&at);
        screen.kind = Kind::List;
        window.settle(draw!(screen, traffic, opened));
        window.assert_readable(&at);
    }
}

/// The devices that were pinged, in order. The map also asks for places.
fn pinged(window: &Window) -> Vec<String> {
    let calls = window.fake.calls.lock().unwrap();
    calls.iter().filter_map(|call| if let Call::Ping { node, .. } = call { Some(node.clone()) } else { None }).collect()
}

fn pinging(window: &mut Window) {
    let reply = |call: &Call| match call {
        Call::Ping { .. } => Some(answered(12.0)),
        _ => None,
    };
    Arc::get_mut(&mut window.fake).expect("it is new").answer = Some(Box::new(reply));
}

fn run(window: &mut Window, screen: &mut Screen, traffic: &Option<Arc<traffic::Data>>, frames: usize) {
    let mut opened = None;
    (0..frames).for_each(|_| window.frame(vec![], draw!(*screen, traffic, opened)));
}

#[test]
fn check_paths_pings_the_online_devices_only_after_a_click_and_never_marks_a_path_itself() {
    let mut window = Window::new(vec![account(8)]);
    pinging(&mut window);
    window.size.y = 900.0;
    let (mut screen, traffic, mut opened) = (open(), None, None);
    window.settle(draw!(screen, traffic, opened));
    assert!(pinged(&window).is_empty(), "nothing is sent without a click");
    assert!(window.shows("Online, path not checked yet: 4"), "{:?}", window.texts());
    window.click("Check paths", draw!(screen, traffic, opened));
    run(&mut window, &mut screen, &traffic, 120);
    let sent = pinged(&window);
    let mut ids: Vec<&str> = sent.iter().map(String::as_str).collect();
    ids.sort_unstable();
    ids.dedup();
    assert_eq!(ids, ["n2", "n4", "n6", "n8"], "only the devices that are online: {sent:?}");
    assert!(window.shows("4 of 4 devices answered"), "{:?}", window.texts());
    // The answers came through a relay, but the marks follow tailscaled's status,
    // which this test did not change.
    assert!(window.shows("Online, path not checked yet: 4") && window.shows("Direct: 0") && window.shows("Relay: 0"));
}

#[test]
fn check_paths_can_be_stopped_and_needs_current_information() {
    let mut window = Window::new(vec![account(40)]);
    pinging(&mut window);
    window.size.y = 900.0;
    let (mut screen, traffic, mut opened) = (open(), None, None);
    window.settle(draw!(screen, traffic, opened));
    window.click("Check paths", draw!(screen, traffic, opened));
    run(&mut window, &mut screen, &traffic, 6);
    assert!(window.shows("Checking: ") && window.shows("Stop"), "{:?}", window.texts());
    window.click("Stop", draw!(screen, traffic, opened));
    let after_stop = pinged(&window).len();
    run(&mut window, &mut screen, &traffic, 60);
    assert_eq!(pinged(&window).len(), after_stop, "no more pings after Stop");
    assert!(!window.shows("Checking: ") && window.shows("Check paths"));

    let mut window = Window::new(vec![account(8)]);
    window.fake.view.lock().unwrap().link = Link::Connecting;
    window.settle(draw!(screen, traffic, opened));
    window.click("Check paths", draw!(screen, traffic, opened));
    run(&mut window, &mut screen, &traffic, 10);
    assert!(pinged(&window).is_empty() && window.shows("current information"), "{:?}", window.texts());
}

#[test]
fn the_card_pings_one_device_and_stays_while_the_devices_change() {
    let mut window = Window::new(vec![account(8)]);
    pinging(&mut window);
    window.size.y = 900.0;
    let (mut screen, traffic, mut opened) = (open(), traffic(), None);
    window.settle(draw!(screen, traffic, opened));
    window.click_named("host-0004, Relay", draw!(screen, traffic, opened));
    window.click("Ping", draw!(screen, traffic, opened));
    run(&mut window, &mut screen, &traffic, 40);
    assert!(pinged(&window).iter().all(|id| id == "n4") && !pinged(&window).is_empty(), "{:?}", pinged(&window));
    assert!(window.shows("Ping: "), "{:?}", window.texts());
    // Another list of devices does not close it.
    screen.filter.online = true;
    window.settle(draw!(screen, traffic, opened));
    assert!(window.shows("Open device page"));
    // A device that the filter hides has no card, and gets it back with the device.
    screen.filter.online = false;
    window.settle(draw!(screen, traffic, opened));
    window.click("Close", draw!(screen, traffic, opened));
    assert!(!window.shows("Open device page"));
}
