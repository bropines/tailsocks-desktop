use std::sync::Arc;
use std::sync::atomic::{AtomicUsize, Ordering};

use serde_json::{Value, json, to_value};
use tailsocks_backend::Error;

use super::super::nodes::testing::{Window, account};
use super::*;
use crate::system::{Pick, Picked, Task};

fn web() -> Value {
    json!({
        "address": "https://pc.example.ts.net/", "listen": "https", "kind": "proxy", "port": 443,
        "target": "http://localhost:3000", "host": "pc.example.ts.net", "path": "/",
    })
}

fn exposure(entries: Vec<Value>) -> Value {
    json!({
        "serve": {
            "host": "pc.example.ts.net", "https": true, "entries": entries, "funnel": {"ports": [443, 8443, 10000]},
        },
        "node": {"shields_up": false, "exit_node": false, "ssh": false, "taildrop": true},
    })
}

/// A window whose layer always answers so. An apply works.
fn window(shared: Value, plan: Value) -> Window {
    let mut window = Window::new(vec![account(0)]);
    window.size = egui::vec2(536.0, 1800.0);
    window.page = Page::Diagnostics;
    let answer = move |call: &Call| match call {
        Call::Exposure { .. } => Some(Ok(shared.clone())),
        Call::ServePlan(_) => Some(Ok(plan.clone())),
        _ => None,
    };
    Arc::get_mut(&mut window.fake).expect("it is new").answer = Some(Box::new(answer));
    window
}

/// The calls that are about a change.
fn changes(window: &Window) -> Vec<Value> {
    let calls = window.fake.calls.lock().unwrap();
    calls.iter().map(|call| to_value(call).unwrap()).filter(|call| call["method"] != "account.exposure").collect()
}

#[test]
fn funnel_needs_a_yes_to_the_exact_address() {
    let mut public = web();
    public["internet"] = json!(true);
    let plan = json!({"etag": "e1", "risks": ["internet", "certificate"], "opens": [public]});
    let mut window = window(exposure(vec![web()]), plan);
    let mut screen = Screen::default();
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.settle(&mut draw);
    assert!(changes(&window).is_empty(), "looking changes nothing");
    window.click("https://pc.example.ts.net/", &mut draw);
    let change = json!({"id": "a1", "action": "funnel_on", "port": 443});
    let planned = json!({"method": "account.serve_plan", "params": change});
    window.click("Open", &mut draw);
    assert_eq!(changes(&window), std::slice::from_ref(&planned), "it was only planned");
    assert!(window.shows("Open this to the whole internet?"), "{:?}", window.texts());
    assert!(window.shows("For the whole internet: https://pc.example.ts.net/ → http://localhost:3000"));

    window.click("Cancel", &mut draw);
    assert_eq!(changes(&window).len(), 1, "nothing was done");
    window.click("Open", &mut draw);
    window.click("Open to the internet", &mut draw);
    let apply = json!({"method": "account.serve_apply", "params": {
        "change": change, "etag": "e1", "accept": ["internet", "certificate"],
    }});
    assert_eq!(changes(&window), [planned.clone(), planned, apply]);
}

/// The code says who can open the address, and is gone if that changes.
#[test]
fn a_code_is_only_shown_for_what_is_open_now() {
    let mut window = Window::new(vec![account(0)]);
    window.size = egui::vec2(536.0, 1800.0);
    let public = Arc::new(std::sync::atomic::AtomicBool::new(false));
    let now = public.clone();
    let answer = move |call: &Call| match call {
        Call::Exposure { .. } => {
            let mut entry = web();
            entry["internet"] = json!(now.load(Ordering::SeqCst));
            Some(Ok(exposure(vec![entry])))
        }
        _ => None,
    };
    Arc::get_mut(&mut window.fake).expect("it is new").answer = Some(Box::new(answer));
    let mut screen = Screen::default();
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    let (tailnet, internet) = (window.i18n.t("device-qr-tailnet"), window.i18n.t("device-qr-internet"));
    window.click("https://pc.example.ts.net/", &mut draw);
    assert!(!window.shows(&tailnet), "there is no code before the click");
    window.click("Show", &mut draw);
    assert!(window.shows(&tailnet) && !window.shows(&internet), "{:?}", window.texts());
    public.store(true, Ordering::SeqCst);
    window.time += PAUSE;
    window.settle(&mut draw);
    assert!(!window.shows(&tailnet) && !window.shows(&internet), "{:?}", window.texts());
    window.click("Show", &mut draw);
    assert!(window.shows(&internet), "{:?}", window.texts());
    assert!(changes(&window).is_empty());
}

/// A conflict is not overwritten: it is planned and asked again.
#[test]
fn a_conflict_asks_again() {
    let mut window = Window::new(vec![account(0)]);
    window.size = egui::vec2(536.0, 1800.0);
    let applied = AtomicUsize::new(0);
    let shared = exposure(vec![web()]);
    let answer = move |call: &Call| match call {
        Call::Exposure { .. } => Some(Ok(shared.clone())),
        Call::ServePlan(_) => Some(Ok(json!({"etag": format!("e{}", applied.load(Ordering::SeqCst))}))),
        Call::ServeApply { .. } if applied.fetch_add(1, Ordering::SeqCst) == 0 => {
            Some(Err(Error { reason_code: String::new(), code: "serve_changed".into(), message: "changed".into() }))
        }
        _ => None,
    };
    Arc::get_mut(&mut window.fake).expect("it is new").answer = Some(Box::new(answer));
    let mut screen = Screen::default();
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.click("https://pc.example.ts.net/", &mut draw);
    // Removing opens nothing, so at first it is not asked.
    window.click("Stop", &mut draw);
    let methods = |window: &Window| -> Vec<String> {
        changes(window).iter().map(|call| call["method"].as_str().unwrap().to_owned()).collect()
    };
    let (plan, apply) = ("account.serve_plan", "account.serve_apply");
    assert_eq!(methods(&window), [plan, apply, plan]);
    assert!(window.shows("Something has changed"), "{:?}", window.texts());
    window.click("Yes, stop sharing", &mut draw);
    assert_eq!(methods(&window), [plan, apply, plan, apply]);
    assert_eq!(changes(&window)[3]["params"]["etag"], "e1", "the one that was seen");
    assert!(window.shows("Share something"), "back to the list: {:?}", window.texts());
}

/// Several ports are one row. Each of them is in the question and in the one
/// change.
#[test]
fn several_ports_are_changed_together() {
    let on = |port: u16, address: &str| {
        let mut e = web();
        (e["port"], e["address"], e["group"]) = (json!(port), json!(address), json!(1));
        e
    };
    let [first, second] = [on(443, "https://pc.example.ts.net/"), on(8443, "https://pc.example.ts.net:8443/")];
    let mut shared = exposure(vec![first.clone(), second.clone()]);
    shared["serve"]["several_ports"] = json!(true);
    let public = |e: &Value| {
        let mut e = e.clone();
        e["internet"] = json!(true);
        e
    };
    let plan = json!({"etag": "e1", "risks": ["internet"], "opens": [public(&first), public(&second)]});
    let mut window = window(shared, plan);
    let mut screen = Screen::default();
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.settle(&mut draw);
    assert!(!window.shows("https://pc.example.ts.net:8443/"), "{:?}", window.texts());
    window.click("https://pc.example.ts.net/ +1", &mut draw);
    assert!(window.shows("443, 8443"), "{:?}", window.texts());
    window.click("Open", &mut draw);
    for address in ["https://pc.example.ts.net/", "https://pc.example.ts.net:8443/"] {
        let line = format!("For the whole internet: {address} → http://localhost:3000");
        assert!(window.shows(&line), "no {line:?} in {:?}", window.texts());
    }
    let change = json!({"id": "a1", "action": "funnel_on", "port": 443, "also": [{"port": 8443}]});
    assert_eq!(changes(&window), [json!({"method": "account.serve_plan", "params": change})]);
    window.click("Cancel", &mut draw);
    window.click("Change", &mut draw);
    window.click("Continue", &mut draw);
    let named = |port: u16| json!({"port": port, "host": "pc.example.ts.net", "path": "/"});
    let change = json!({
        "id": "a1", "action": "change", "port": 443, "path": "/", "listen": "https", "target": "http://localhost:3000",
        "from": named(443), "ports": [8443], "also": [named(8443)],
    });
    assert_eq!(changes(&window)[1..], [json!({"method": "account.serve_plan", "params": change})]);
}

/// A change begins with what is there, and opens nothing without a yes.
#[test]
fn an_entry_is_changed_in_one_step() {
    let mut other = web();
    other["target"] = json!("http://localhost:3001");
    let plan = json!({"etag": "e1", "risks": ["tailnet"], "opens": [other], "closes": [web()]});
    let mut window = window(exposure(vec![web()]), plan);
    let mut screen = Screen::default();
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.click("https://pc.example.ts.net/", &mut draw);
    window.click("Change", &mut draw);
    assert!(changes(&window).is_empty(), "it only shows the form");
    window.click("Continue", &mut draw);
    let change = json!({
        "id": "a1", "action": "change", "port": 443, "path": "/", "listen": "https",
        "target": "http://localhost:3000", "from": {"port": 443, "host": "pc.example.ts.net", "path": "/"},
    });
    let planned = json!({"method": "account.serve_plan", "params": change});
    assert_eq!(changes(&window), std::slice::from_ref(&planned));
    assert!(window.shows("For the tailnet: https://pc.example.ts.net/ → http://localhost:3001"));
    window.click("Share", &mut draw);
    assert_eq!(changes(&window)[1]["method"], "account.serve_apply");
    assert!(window.shows("Share something"), "back to the list: {:?}", window.texts());
}

#[test]
fn what_is_paused_comes_back_only_with_a_question() {
    let mut shared = exposure(vec![web()]);
    let mut tcp = web();
    (tcp["address"], tcp["path"]) = (json!("pc.example.ts.net:5432"), json!(""));
    shared["serve"]["paused"] = json!([{"id": "P1", "entry": tcp}]);
    let plan = json!({"etag": "e1", "risks": ["tailnet"], "opens": [tcp]});
    let mut window = window(shared, plan);
    let mut screen = Screen::default();
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.click("pc.example.ts.net:5432", &mut draw);
    window.click("Resume", &mut draw);
    let change = json!({"id": "a1", "action": "resume", "paused": "P1"});
    assert_eq!(changes(&window), [json!({"method": "account.serve_plan", "params": change})], "only planned");
    window.click("Cancel", &mut draw);
    assert_eq!(changes(&window).len(), 1);

    // If it is not known what is paused, that is said.
    let mut shared = exposure(vec![]);
    shared["serve"]["paused_problem"] = json!("the file is broken");
    let mut broken = super::tests::window(shared, json!({}));
    let mut screen = Screen::default();
    broken.settle(&mut |ui, cx| screen.ui(ui, cx));
    assert!(broken.shows("the file is broken"), "{:?}", broken.texts());
}

/// A Service is never shown as working because of what was clicked, and
/// offering it needs a yes to what it opens.
#[test]
fn a_service_is_offered_only_after_a_question() {
    let mut shared = exposure(vec![]);
    let service = json!({"name": "svc:web", "host": "web.example.ts.net", "configured": true, "approved": false});
    shared["serve"]["services"] = json!({"list": [service]});
    let mut e = web();
    (e["address"], e["service"]) = (json!("https://web.example.ts.net/"), json!("svc:web"));
    let risks = json!(["tailnet", "service", "service_certificate"]);
    let plan = json!({"etag": "e1", "risks": risks, "opens": [e], "advertises": ["svc:web"]});
    let mut window = window(shared, plan);
    let mut screen = Screen::default();
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.click("svc:web", &mut draw);
    window.click("Offer", &mut draw);
    let change = json!({"id": "a1", "action": "service_on", "service": "svc:web"});
    let planned = json!({"method": "account.serve_plan", "params": change});
    assert_eq!(changes(&window), std::slice::from_ref(&planned), "it was only planned");
    let seen = |window: &Window, part: &str| assert!(window.shows(part), "no {part:?} in {:?}", window.texts());
    seen(&window, "For the tailnet: https://web.example.ts.net/ → http://localhost:3000");
    seen(&window, "as a host of svc:web");
    window.click("Share", &mut draw);
    let apply = json!({"method": "account.serve_apply", "params": {"change": change, "etag": "e1", "accept": risks}});
    assert_eq!(changes(&window), [planned, apply]);
    seen(&window, "This device does not offer it"); // it is what the layer says
}

/// The admin console is only asked after a click, and changes nothing without
/// its own question. A lost answer is not sent again.
#[test]
fn the_admin_console_approves_only_after_a_question() {
    for writable in [true, false] {
        let mut e = web();
        (e["service"], e["fixed"]) = (json!("svc:web"), json!("service"));
        let mut shared = exposure(vec![e]);
        let list = json!([{"name": "svc:web", "configured": true, "advertised": true, "approved": false}]);
        shared["serve"]["services"] = json!({"list": list});
        let service = json!({"name": "svc:web", "ports": ["tcp:443"], "tags": []});
        let hosted = json!({
            "profile": "p1", "name": "Work", "writable": writable, "at": 1, "node": "nMe", "all": ["svc:web"],
            "services": [{"name": "svc:web", "state": "waiting", "service": service}],
        });
        let mut window = Window::new(vec![account(0)]);
        window.size = egui::vec2(536.0, 1800.0);
        let answer = move |call: &Call| match call {
            Call::Exposure { .. } => Some(Ok(shared.clone())),
            Call::AdminHosted { .. } => Some(Ok(hosted.clone())),
            Call::AdminPreview(_) => {
                let target = json!({"id": "svc:web", "name": "svc:web: nMe"});
                Some(Ok(json!({"plan": "plan1", "action": "service.approve", "targets": [target]})))
            }
            Call::AdminApply { .. } => {
                Some(Err(Error { reason_code: String::new(), code: "client".into(), message: "no answer".into() }))
            }
            _ => None,
        };
        Arc::get_mut(&mut window.fake).expect("it is new").answer = Some(Box::new(answer));
        let mut screen = Screen::default();
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
        let admin = |window: &Window| -> Vec<Value> {
            changes(window).into_iter().filter(|call| call["method"] != "admin.profiles").collect()
        };
        window.click("svc:web", &mut draw);
        window.time += 60.0;
        window.settle(&mut draw);
        assert!(admin(&window).is_empty(), "nobody has clicked: {:?}", admin(&window));
        window.click("Ask", &mut draw);
        let ask = json!({"method": "admin.hosted", "params": {"account": "a1", "names": ["svc:web"]}});
        assert_eq!(admin(&window), std::slice::from_ref(&ask));
        assert!(window.shows("This device is not approved yet"), "{:?}", window.texts());
        if !writable {
            assert!(window.shows("Read-only"), "{:?}", window.texts());
            window.click("Approve", &mut draw);
            assert_eq!(admin(&window), [ask], "a read-only profile sends nothing");
            continue;
        }
        window.click("Approve", &mut draw);
        let change = json!({
            "profile": "p1", "action": "service.approve", "targets": ["svc:web"], "value": "nMe", "account": "a1",
        });
        let preview = json!({"method": "admin.preview", "params": change});
        assert_eq!(admin(&window), [ask.clone(), preview.clone()], "it was only looked at");
        window.click("Change", &mut draw);
        let apply = json!({"method": "admin.apply", "params": {"profile": "p1", "plan": "plan1"}});
        let all = [ask, preview, apply];
        assert_eq!(admin(&window), all);
        let unknown = window.i18n.t("admin-no-result");
        assert!(window.shows(&unknown), "{:?}", window.texts());
        window.click("Close", &mut draw);
        window.time += 60.0;
        window.settle(&mut draw);
        assert_eq!(admin(&window), all, "nothing is sent or asked again");
        assert!(!window.shows("This device is not approved yet"), "the old answer is not certain any more");
    }
}

/// An old layer takes no notice of Services, so there is nothing to click.
#[test]
fn without_services_in_the_answer_there_are_none_on_the_page() {
    let mut window = window(exposure(vec![]), json!({}));
    let mut screen = Screen::default();
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.settle(&mut draw);
    assert!(!window.shows("Tailscale Service"), "{:?}", window.texts());
    window.click("Share something", &mut draw);
    assert!(window.shows("Connection") && !window.shows("Tailscale Service"), "{:?}", window.texts());
}

/// The key goes to a place that the person has chosen, after a question that
/// names it.
#[test]
fn a_certificate_is_saved_after_a_question() {
    let mut e = web();
    e["cert"] = json!("pc.example.ts.net");
    let mut window = window(exposure(vec![e]), json!({}));
    let mut screen = Screen::default();
    screen.system.pick = |_, what| {
        assert!(matches!(what, Pick::Save(_)));
        Task::done(Picked::Paths(vec!["/chosen/key.pem".into()]))
    };
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.click("https://pc.example.ts.net/", &mut draw);
    window.click("Save as…", &mut draw);
    assert!(changes(&window).is_empty() && window.shows("Save the private key?"), "{:?}", window.texts());
    window.click("Cancel", &mut draw);
    assert!(changes(&window).is_empty());
    window.click("Save as…", &mut draw);
    window.click("Save the key", &mut draw);
    let params = json!({"id": "a1", "name": "pc.example.ts.net", "path": "/chosen/key.pem"});
    assert_eq!(changes(&window), [json!({"method": "account.serve_cert", "params": params})]);
    assert!(window.shows("/chosen/key.pem"), "{:?}", window.texts());
}

/// The question and its result stay with their account.
#[test]
fn a_certificate_is_saved_for_the_account_that_was_asked_about() {
    let mut e = web();
    e["cert"] = json!("pc.example.ts.net");
    let mut window = window(exposure(vec![e]), json!({}));
    let both = vec![account(0), Account { id: "a2".into(), name: "Work".into(), ..account(0) }];
    window.fake.view.lock().unwrap().snapshot =
        Arc::new(tailsocks_backend::Snapshot { seq: 2, accounts: both, ..Default::default() });
    let mut screen = Screen::default();
    screen.system.pick = |_, _| Task::done(Picked::Paths(vec!["/chosen/key.pem".into()]));
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.click("https://pc.example.ts.net/", &mut draw);
    window.click("Save as…", &mut draw);
    for (id, shown) in [("a2", false), ("a1", true)] {
        window.account = Some(id.into());
        window.settle(&mut draw);
        assert_eq!(window.shows("Save the private key?"), shown, "{id}: {:?}", window.texts());
    }
    let e = Error { reason_code: String::new(), code: "failed".into(), message: "no certificate".into() };
    window.fake.answers.lock().unwrap().push(Err(e));
    window.click("Save the key", &mut draw);
    assert_eq!(changes(&window)[0]["params"]["id"], "a1");
    for (id, shown) in [("a2", false), ("a1", true)] {
        window.account = Some(id.into());
        window.settle(&mut draw);
        assert_eq!(window.shows("no certificate"), shown, "{id}: {:?}", window.texts());
    }
}

/// Somebody can only agree to what the app can explain.
#[test]
fn an_unknown_risk_is_never_accepted() {
    let plan = json!({"etag": "e", "risks": ["tailnet", "something_new"], "opens": [web()]});
    let mut window = window(exposure(vec![web()]), plan);
    let mut screen = Screen::default();
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.click("https://pc.example.ts.net/", &mut draw);
    window.click("Open", &mut draw);
    assert_eq!(changes(&window).len(), 1, "only the plan");
    let reason = window.i18n.t("serve-risk-unknown");
    let start: String = reason.chars().take(30).collect();
    assert!(window.shows(&start), "{:?}", window.texts());
}

/// The tray and notifications can choose another account at any time, also
/// while a change is asked about or made.
#[test]
fn a_change_goes_on_in_its_own_account() {
    let plan = json!({"etag": "e", "risks": ["tailnet"], "opens": [web()]});
    let mut window = window(exposure(vec![web()]), plan);
    let both = vec![account(0), Account { id: "a2".into(), name: "Work".into(), ..account(0) }];
    window.fake.view.lock().unwrap().snapshot =
        Arc::new(tailsocks_backend::Snapshot { seq: 2, accounts: both, ..Default::default() });
    let mut screen = Screen::default();
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.click("https://pc.example.ts.net/", &mut draw);
    window.click("Open", &mut draw);
    let question = window.i18n.t("serve-ask-tailnet");
    assert!(window.shows(&question), "{:?}", window.texts());
    window.account = Some("a2".into());
    window.settle(&mut draw);
    assert!(!window.shows(&question), "{:?}", window.texts());
    window.account = Some("a1".into());
    let e = Error { reason_code: String::new(), code: "failed".into(), message: "no certificate".into() };
    window.fake.answers.lock().unwrap().push(Err(e));
    let yes = window.i18n.t("serve-ask-tailnet-yes");
    window.click(&yes, &mut draw);
    assert_eq!(changes(&window)[1]["params"]["change"]["id"], "a1");
    assert!(window.shows("no certificate"), "{:?}", window.texts());
    for (id, shown) in [("a2", false), ("a1", true)] {
        window.account = Some(id.into());
        window.settle(&mut draw);
        assert_eq!(window.shows("no certificate"), shown, "{id}: {:?}", window.texts());
    }
}

#[test]
fn what_is_not_known_is_not_shown_as_nothing() {
    let refused = json!({"serve_problem": "the reason", "node_problem": "another reason"});
    let mut window = window(refused, json!({}));
    let mut screen = Screen::default();
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.settle(&mut draw);
    assert!(window.shows("Not known: the reason") && window.shows("Not known: another reason"));
    assert!(!window.shows("Nothing is shared") && !window.shows("Share something"));

    // Without a connection nothing is asked, and an old answer is gone.
    let asked = |window: &Window| window.fake.calls.lock().unwrap().len();
    let before = asked(&window);
    window.time += 60.0;
    window.change(|a| a.state = "Stopped".into());
    window.settle(&mut draw);
    assert!(window.shows("the account is not connected") && !window.shows("the reason"));
    window.change(|a| (a.process, a.state) = (Process::Stopped, String::new()));
    window.settle(&mut draw);
    assert!(window.shows("nothing is reachable"), "{:?}", window.texts());
    assert_eq!(asked(&window), before);

    // An error of the layer is shown too.
    let mut window = Window::new(vec![account(0)]);
    window.size.y = 1800.0;
    let failed = Error { reason_code: String::new(), code: "failed".into(), message: "it broke".into() };
    window.fake.answers.lock().unwrap().push(Err(failed));
    let mut screen = Screen::default();
    window.settle(&mut |ui, cx| screen.ui(ui, cx));
    assert!(window.shows("it broke") && !window.shows("Nothing is shared"));
}

/// Other programs can change what is shared, so it is asked again, but only
/// after a pause, and only while somebody sees it.
#[test]
fn it_is_asked_again_only_while_it_is_seen() {
    let mut window = window(exposure(vec![]), json!({}));
    let mut screen = Screen::default();
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    let asked = |window: &Window| window.fake.calls.lock().unwrap().len();
    window.settle(&mut draw);
    assert!(window.shows("Nothing is shared"));
    assert_eq!(asked(&window), 1);
    window.time += PAUSE;
    window.settle(&mut draw);
    assert_eq!(asked(&window), 2);
    window.time += PAUSE;
    window.minimized = Some(true);
    window.settle(&mut draw);
    assert_eq!(asked(&window), 2, "nobody sees it");
}

#[test]
fn a_fact_leads_to_its_setting() {
    let mut window = window(exposure(vec![]), json!({}));
    let mut screen = Screen::default();
    window.click("Incoming connections", &mut |ui, cx| screen.ui(ui, cx));
    assert_eq!((screen.setting, window.page), (Some("settings-shields"), Page::Settings));
}

/// The row of the diagnostics leads to its page of the navigation.
#[test]
fn the_diagnostics_lead_to_it() {
    let mut window = window(exposure(vec![]), json!({"checks": []}));
    let mut diagnostics = super::super::diagnostics::Screen::default();
    let mut draw = |ui: &mut Ui, cx: &mut Cx| {
        diagnostics.header(ui, cx);
        diagnostics.ui(ui, cx);
    };
    window.click("What is reachable", &mut draw);
    assert_eq!(window.page, Page::Serve);
}

/// It is a page of the navigation, so only what is inside of it has "Back".
#[test]
fn the_page_has_no_back_until_something_in_it_is_open() {
    let mut window = window(exposure(vec![web()]), json!({"checks": []}));
    let mut diagnostics = super::super::diagnostics::Screen::default();
    let mut draw = |ui: &mut Ui, cx: &mut Cx| {
        diagnostics.serve_header(ui, cx);
        diagnostics.serve_ui(ui, cx);
    };
    window.settle(&mut draw);
    assert!(window.shows("Serve / Funnel") && !window.hears("Back"), "{:?}", window.texts());
    window.click("https://pc.example.ts.net/", &mut draw);
    assert!(window.hears("Back"), "{:?}", window.texts());
    window.click_named("Back", &mut draw);
    assert!(!window.hears("Back"), "{:?}", window.texts());
}

/// Links and the button of the home page. Neither loses what goes on in the
/// other page.
#[test]
fn the_log_has_its_page_and_a_change_goes_on() {
    use super::super::{Screens, home::Wish};
    use crate::links;

    type Show = fn(&mut Screens, &mut Page);
    let link: Show = |screens, page| assert!(links::lead(links::parse("tailsocks://logs").unwrap(), page, screens));
    let button: Show = |screens, page| {
        screens.home.wish = Some(Wish::ShowLog);
        screens.after_home(&eframe::egui::Context::default());
        *page = Page::Logs;
    };
    for (show, log) in [(link, ""), (button, "a1")] {
        let mut window = window(exposure(vec![web()]), json!({"checks": []}));
        let (mut screens, mut page) = (Screens::default(), Page::Home);
        screens.diagnostics.logs_mut().choose_service();
        let serve = &mut |ui: &mut Ui, cx: &mut Cx| {
            screens.diagnostics.serve_header(ui, cx);
            screens.diagnostics.serve_ui(ui, cx);
        };
        window.settle(serve);
        let flow = screens.diagnostics.exposure_mut().flows.entry("a1".into()).or_default();
        flow.error = "no certificate".to_owned().into();
        show(&mut screens, &mut page);
        assert_eq!(page, Page::Logs);
        let logs = &mut |ui: &mut Ui, cx: &mut Cx| {
            screens.diagnostics.logs_header(ui, cx);
            screens.diagnostics.logs_ui(ui, cx);
        };
        window.settle(logs);
        assert!(screens.diagnostics.logs_mut().id() == log);
        assert!(!window.shows("Warnings") && window.shows("Search"), "the log:{:?}", window.texts());
        let serve = &mut |ui: &mut Ui, cx: &mut Cx| {
            screens.diagnostics.serve_header(ui, cx);
            screens.diagnostics.serve_ui(ui, cx);
        };
        window.settle(serve);
        assert!(window.shows("no certificate"), "{:?}", window.texts());
    }
}
