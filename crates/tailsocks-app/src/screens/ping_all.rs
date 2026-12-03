//! Pings the devices that are shown, a few at the same time. For exit nodes it
//! says which one is the fastest. It never selects one. Like [`super::ping`],
//! it only works while it is drawn, and it ends when its page is closed.

use std::collections::{HashMap, HashSet, VecDeque};

use eframe::egui::Ui;
use tailsocks_backend::{Account, Node};

use super::nodes::{self, is_mullvad};
use super::ping::{Answer, Series, ago, describe, millis};
use super::protection::Seen;
use super::{device, exit_nodes};
use crate::design::Tone;
use crate::design::parts::{Group, Row};
use crate::i18n::I18n;
use crate::ui::Cx;

/// As many devices at the same time as on Android.
const PARALLEL: usize = 4;
/// Not more devices at once. The search finds the others.
const MOST: usize = 50;
/// The first answer often comes through a relay, also from a near device.
const TRIES: usize = 3;

struct Outcome {
    answer: Answer,
    /// Unix time.
    at: i64,
}

impl Outcome {
    /// Milliseconds, if it has answered.
    fn time(&self) -> Option<f64> {
        self.answer.as_ref().ok().filter(|ping| ping.status == "answered").map(|ping| ping.latency_ms)
    }
}

#[derive(Default)]
pub struct PingAll {
    /// Only exit nodes are compared and sorted, see [`PingAll::exit_nodes`].
    compares: bool,
    /// For a page where [`PingAll::row`] is shown only after a click.
    pub open: bool,
    seen: Seen,
    /// The account and its tailscaled, which the rest is about.
    key: (String, u32),
    queue: VecDeque<String>,
    running: Vec<Series>,
    /// By the ID of the device, of the last test only.
    results: HashMap<String, Outcome>,
    /// How many devices the last test had, and how many it could have had.
    count: usize,
    of: usize,
    /// The user wants the fastest first.
    sorted: bool,
    /// `fastest` and `order` have to be made again. This is not so after each
    /// answer: a row must not move away while somebody clicks it.
    changed: bool,
    fastest: Option<String>,
    /// What was found, with the fastest first.
    order: Vec<usize>,
}

/// What can be tested makes sense to select. Mullvad's cannot answer.
pub fn can_test(node: &Node) -> bool {
    node.online && !node.expired && !node.id.is_empty() && !node.ips.is_empty() && !is_mullvad(node)
}

/// Its click, see [`PingAll::act`].
#[derive(Debug, PartialEq)]
pub enum Click {
    Start,
    Stop,
}

impl PingAll {
    /// For the list of exit nodes. [`PingAll::default`] is for all devices.
    pub fn exit_nodes() -> PingAll {
        PingAll { compares: true, ..PingAll::default() }
    }

    /// Call it in each frame, before anything here is shown. `found` are the
    /// indexes of the devices that are shown. `again` says that they, or what
    /// is known about them, may have changed.
    pub fn update(&mut self, ui: &Ui, cx: &Cx, account: &Account, found: &[usize], again: bool) {
        let key = (account.id.clone(), account.pid);
        if self.key != key {
            *self = PingAll { key, compares: self.compares, sorted: self.sorted, ..PingAll::default() };
        }
        let closed = self.seen.was_away(ui.ctx());
        if self.runs() && (closed || !nodes::is_current(cx, account)) {
            self.stop();
        }
        if self.runs() && again {
            self.keep_shown(account, found);
        }
        let before = self.runs();
        for series in &mut self.running {
            series.update(ui, cx, account);
        }
        let (running, ended): (Vec<_>, Vec<_>) =
            std::mem::take(&mut self.running).into_iter().partition(|series: &Series| series.runs());
        self.running = running;
        for series in ended {
            if let Some(answer) = series.best() {
                self.results.insert(series.node.clone(), Outcome { answer: answer.clone(), at: device::now() });
            }
        }
        while self.running.len() < PARALLEL
            && let Some(node) = self.queue.pop_front()
        {
            let mut series = Series::new(&node, TRIES, true);
            series.update(ui, cx, account);
            self.running.push(series);
        }
        if before && !self.runs() {
            self.changed = true;
        }
        if self.changed || again {
            self.changed = false;
            self.arrange(account, found);
        }
        if !self.results.is_empty() {
            ui.ctx().request_repaint_after_secs(60.0); // they say how old they are
        }
    }

    pub fn runs(&self) -> bool {
        !self.running.is_empty() || !self.queue.is_empty()
    }

    /// How many devices of the last test have answered or failed, and how many
    /// it has. Both are 0 before a test.
    pub fn progress(&self) -> (usize, usize) {
        (self.results.len().min(self.count), self.count)
    }

    /// How many devices of the last test answered a ping.
    pub fn answered(&self) -> usize {
        self.results.values().filter(|outcome| outcome.time().is_some()).count()
    }

    fn stop(&mut self) {
        self.queue.clear();
        self.running.clear();
        self.changed = true;
    }

    /// A device that is not shown any more, or went offline, is left out. It
    /// is not one that has failed.
    fn keep_shown(&mut self, account: &Account, found: &[usize]) {
        let nodes = found.iter().filter_map(|n| account.peers.get(*n)).filter(|node| can_test(node));
        let shown: HashSet<&str> = nodes.map(|node| node.id.as_str()).collect();
        let before = self.queue.len() + self.running.len();
        self.queue.retain(|id| shown.contains(id.as_str()));
        self.running.retain(|series| shown.contains(series.node.as_str()));
        let left = before - self.queue.len() - self.running.len();
        (self.count, self.of) = (self.count - left, self.of - left);
        self.changed |= left > 0;
    }

    /// Only devices that could be selected now are compared.
    fn arrange(&mut self, account: &Account, found: &[usize]) {
        if !self.compares {
            return;
        }
        let time = |n: usize| {
            let node = &account.peers[n];
            let outcome = self.results.get(&node.id).filter(|_| can_test(node) && node.exit_node_option);
            outcome.and_then(Outcome::time).unwrap_or(f64::INFINITY)
        };
        let mut order = found.to_vec();
        order.sort_by(|a, b| time(*a).total_cmp(&time(*b))); // it keeps the order of the others
        let fastest = order.first().filter(|n| time(**n).is_finite());
        self.fastest = fastest.map(|n| account.peers[*n].id.clone());
        self.order = order;
    }

    /// The rows in their order now. `found` is the usual one.
    pub fn rows<'a>(&'a self, found: &'a [usize]) -> &'a [usize] {
        if self.sorted && self.fastest.is_some() { &self.order } else { found }
    }

    /// The state with one button, and the order if there is anything to sort.
    /// Give a click to [`PingAll::act`].
    pub fn row(&mut self, group: &mut Group, cx: &Cx, account: &Account, found: &[usize]) -> Option<Click> {
        let i18n = cx.i18n;
        let hint = if self.compares { "net-all-hint" } else { "dping-hint" };
        let (title, info) = (i18n.t("net-all"), i18n.t(hint));
        let runs = self.runs();
        let (tone, line) = self.line(i18n, account);
        let row = Row::new(&title).state(tone, &line).info(&info);
        let some = found.iter().any(|n| can_test(&account.peers[*n]));
        let none = i18n.t("net-all-none");
        let row = row.blocked((!runs && !some && self.results.is_empty()).then_some(&*none));
        let can = runs || (some && nodes::is_current(cx, account));
        let button = match () {
            _ if runs => "net-stop",
            _ if self.results.is_empty() => "net-all-start",
            _ => "net-all-again",
        };
        let clicked = group.button_if(can, row, &i18n.t(button)).clicked();
        if self.fastest.is_some() && !runs {
            let title = i18n.t("net-all-sort");
            if group.switch(Row::new(&title), &mut self.sorted).changed() {
                self.changed = true;
            }
        }
        clicked.then_some(if runs { Click::Stop } else { Click::Start })
    }

    fn line(&self, i18n: &I18n, account: &Account) -> (Tone, String) {
        let tested = self.results.len();
        if self.runs() {
            let args = [("n", tested.into()), ("count", self.count.into())];
            return (Tone::Busy, i18n.tf("net-all-tested", &args));
        }
        let Some(newest) = self.results.values().map(|outcome| outcome.at).max() else {
            let stopped = if self.count > 0 { i18n.t("net-stopped") } else { String::new() };
            return (Tone::Plain, stopped);
        };
        let best = self.fastest.as_ref().and_then(|id| Some((id, self.results.get(id)?.time()?)));
        let answered = self.results.values().filter(|outcome| outcome.time().is_some()).count();
        let (tone, best) = match best {
            _ if !self.compares && answered > 0 => {
                let args = [("answered", answered.into()), ("count", tested.into())];
                (Tone::Plain, i18n.tf("net-ping-some", &args))
            }
            Some((id, ms)) => {
                let args = [("name", exit_nodes::name(account, id).into()), ("time", millis(i18n, ms).into())];
                (Tone::Good, i18n.tf("net-all-fastest", &args))
            }
            None => (Tone::Warn, i18n.t("net-all-silent")),
        };
        let count = i18n.tf("net-all-tested", &[("n", tested.into()), ("count", self.of.into())]);
        (tone, nodes::join(&[best, count, ago(i18n, newest)]))
    }

    /// `found` is what is shown, see [`PingAll::update`].
    pub fn act(&mut self, ui: &Ui, account: &Account, found: &[usize], click: Click) {
        match click {
            Click::Stop => self.stop(),
            Click::Start => {
                let all: Vec<_> = found.iter().map(|n| &account.peers[*n]).filter(|node| can_test(node)).collect();
                self.of = all.len();
                self.queue = all.into_iter().take(MOST).map(|node| node.id.clone()).collect();
                self.count = self.queue.len();
                self.results.clear();
                self.changed = true;
            }
        }
        ui.ctx().request_repaint();
    }

    /// For the row of a device: a few words, and all of it with its time.
    pub fn words(&self, i18n: &I18n, node: &Node) -> (String, String) {
        if self.running.iter().any(|series| series.node == node.id) {
            return ("…".into(), String::new());
        }
        let Some(outcome) = self.results.get(&node.id) else { return Default::default() };
        let all = nodes::join(&[describe(i18n, &outcome.answer).1, ago(i18n, outcome.at)]);
        let short = match outcome.time() {
            Some(ms) if self.fastest.as_ref() == Some(&node.id) => {
                nodes::join(&[i18n.t("net-all-this"), millis(i18n, ms)])
            }
            Some(ms) => millis(i18n, ms),
            None => i18n.t(match outcome.answer.as_ref().map(|ping| ping.status.as_str()) {
                Ok("no_answer") => "net-all-no-answer",
                Ok("impossible") => "dping-impossible",
                Ok("refused") | Err(_) => "net-all-failed",
                Ok(_) => "dping-unknown",
            }),
        };
        (short, all)
    }
}

#[cfg(test)]
mod tests {
    use std::sync::{Arc, Mutex};

    use eframe::egui::Event;

    use serde_json::{Value, json};
    use tailsocks_backend::{Call, Error};

    use super::super::exit_nodes::Screen;
    use super::super::nodes::testing::{Window, account, node};
    use super::super::ping::testing::{answered, pinged};
    use super::*;

    /// `count` exit nodes that are online, n0, n1 and so on.
    fn home(count: usize) -> Account {
        let exit = |n: usize| {
            let node = node(&format!("n{n}"), &format!("exit-{n:03}"), "linux", n + 1, true);
            Node { exit_node_option: true, ..node }
        };
        Account { peers: (0..count).map(exit).collect(), ..account(0) }
    }

    fn window(account: Account, answer: impl Fn(&str) -> Result<Value, Error> + Send + Sync + 'static) -> Window {
        let mut window = Window::new(vec![account]);
        window.size.y = 1600.0;
        let reply = move |call: &Call| match call {
            Call::Ping { node, .. } => Some(answer(node)),
            _ => None,
        };
        Arc::get_mut(&mut window.fake).expect("it is new").answer = Some(Box::new(reply));
        window
    }

    fn pass(window: &mut Window, frames: usize, draw: &mut dyn FnMut(&mut Ui, &mut Cx)) {
        (0..frames).for_each(|_| window.frame(vec![], draw));
    }

    /// n1 answers in 10 ms, n2 in 20 ms and so on, and n0 never.
    fn usual(node: &str) -> Result<Value, Error> {
        match node {
            "n0" => Ok(json!({ "status": "no_answer" })),
            _ => answered(node[1..].parse::<f64>().unwrap() * 10.0),
        }
    }

    #[test]
    fn marks_the_fastest_and_selects_nothing() {
        let mut a = home(6);
        a.peers.swap(1, 4);
        a.peers[5].online = false; // n5
        let mut window = window(a, usual);
        let mut screen = Screen::default();
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.page(ui, cx);
        window.settle(&mut draw);
        assert!(window.fake.calls.lock().unwrap().is_empty(), "nothing is sent without a click");
        assert!(!window.shows("Fastest first"));
        window.click("Ping all", &mut draw);
        pass(&mut window, 80, &mut draw);
        assert!(window.shows("Fastest: exit-001, 10 ms · tested: 5 of 5 · just now"), "{:?}", window.texts());
        assert!(window.shows("fastest · 10 ms") && window.shows("no answer") && window.shows("40 ms"));
        // Only pings were sent: this would find another call.
        let sent = pinged(&window.fake);
        let count = |id: &str| sent.iter().filter(|node| *node == id).count();
        let counts = ["n0", "n1", "n2", "n3", "n4", "n5"].map(count);
        assert_eq!(counts, [1, TRIES, TRIES, TRIES, TRIES, 0], "a silent one is not asked again, n5 is offline");

        let row = |window: &Window, name: &str| window.place(name).y;
        assert!(row(&window, "exit-000") < row(&window, "exit-001"), "at first they stay where they are");
        window.click("Fastest first", &mut draw);
        let rows = ["exit-001", "exit-002", "exit-003", "exit-004", "exit-000"].map(|name| row(&window, name));
        assert!(rows.is_sorted(), "{rows:?}");

        // Now it cannot be used, so another one is the fastest.
        window.change(|a| a.peers.iter_mut().filter(|n| n.id == "n1").for_each(|n| n.online = false));
        window.settle(&mut draw);
        assert!(window.shows("Fastest: exit-002, 20 ms"), "{:?}", window.texts());
        assert_eq!(pinged(&window.fake).len(), sent.len());
        // Another tailscaled has other ways to them.
        window.change(|a| a.pid += 1);
        window.settle(&mut draw);
        assert!(!window.shows("20 ms") && !window.shows("Fastest first"));
    }

    #[test]
    fn only_a_few_run_at_once_and_stop_ends_it() {
        // Nobody answers until the test does.
        #[derive(Default)]
        struct Silent(Mutex<Vec<tailsocks_backend::Reply>>);
        impl tailsocks_backend::Backend for Silent {
            fn view(&self) -> tailsocks_backend::View {
                let snapshot = tailsocks_backend::Snapshot { seq: 1, accounts: vec![home(200)], ..Default::default() };
                tailsocks_backend::View { link: tailsocks_backend::Link::Connected, snapshot: Arc::new(snapshot) }
            }
            fn call(&self, call: Call, reply: tailsocks_backend::Reply) {
                assert!(matches!(call, Call::Ping { .. }));
                self.0.lock().unwrap().push(reply);
            }
            fn reconnect(&self) {}
        }
        let silent = Arc::new(Silent::default());
        let backend: Arc<dyn tailsocks_backend::Backend> = silent.clone();
        let (mut all, a, found) = (PingAll::default(), home(200), (0..200).collect::<Vec<_>>());
        let mut window = Window::new(vec![a.clone()]);
        let frame = |window: &mut Window, all: &mut PingAll, click: Option<Click>| {
            let mut click = click;
            window.frame(vec![], &mut |ui, cx| {
                if let Some(click) = click.take() {
                    all.act(ui, &a, &found, click);
                }
                let (view, i18n, theme) = (cx.view, cx.i18n, cx.theme);
                let (account, page) = (&mut *cx.account, &mut *cx.page);
                let cx = Cx { backend: &backend, view, i18n, theme, account, page };
                all.update(ui, &cx, &a, &found, false);
            });
        };
        frame(&mut window, &mut all, None); // nobody can click before
        frame(&mut window, &mut all, Some(Click::Start));
        (0..20).for_each(|_| frame(&mut window, &mut all, None));
        assert_eq!(silent.0.lock().unwrap().len(), PARALLEL);
        assert_eq!((all.count, all.of), (MOST, 200));
        let i18n = I18n::new(Some("en"));
        assert_eq!(all.line(&i18n, &home(200)), (Tone::Busy, "tested: 0 of 50".into()));
        assert_eq!(all.words(&i18n, &home(1).peers[0]).0, "…");

        // One is done, and the next one begins.
        let reply = silent.0.lock().unwrap().remove(0);
        reply(Ok(json!({ "status": "no_answer" })));
        (0..3).for_each(|_| frame(&mut window, &mut all, None));
        assert_eq!((silent.0.lock().unwrap().len(), all.results.len()), (PARALLEL, 1));

        // After "Stop" a late answer says nothing, and no more are sent.
        frame(&mut window, &mut all, Some(Click::Stop));
        let replies = std::mem::take(&mut *silent.0.lock().unwrap());
        replies.into_iter().for_each(|reply| reply(answered(1.0)));
        (0..20).for_each(|_| frame(&mut window, &mut all, None));
        assert_eq!((silent.0.lock().unwrap().len(), all.results.len()), (0, 1));
        assert!(all.line(&i18n, &home(200)).1.contains("tested: 1 of 200"), "{:?}", all.line(&i18n, &home(200)));
    }

    /// Nobody answers until the test does.
    #[derive(Default)]
    struct Waits(Mutex<Vec<(String, tailsocks_backend::Reply)>>);

    impl tailsocks_backend::Backend for Waits {
        fn view(&self) -> tailsocks_backend::View {
            panic!("the test has its own")
        }
        fn call(&self, call: Call, reply: tailsocks_backend::Reply) {
            let Call::Ping { node, .. } = call else { panic!("another call") };
            self.0.lock().unwrap().push((node, reply));
        }
        fn reconnect(&self) {}
    }

    /// A page with the list, where only `found` is shown.
    struct Page {
        waits: Arc<Waits>,
        all: PingAll,
        a: Account,
        found: Vec<usize>,
        window: Window,
    }

    impl Page {
        /// After a click on the button.
        fn begun() -> Page {
            let (waits, a, window) = (Arc::default(), home(8), Window::new(vec![home(8)]));
            let mut page = Page { waits, all: PingAll::default(), a, found: (0..8).collect(), window };
            page.frames(1, None);
            page.frames(1, Some(Click::Start));
            assert!(page.waits.0.lock().unwrap().len() == PARALLEL && page.all.runs());
            page
        }

        fn frames(&mut self, count: usize, mut click: Option<Click>) {
            let Page { waits, all, a, found, window } = self;
            let backend: Arc<dyn tailsocks_backend::Backend> = waits.clone();
            pass(window, count, &mut |ui, cx| {
                if let Some(click) = click.take() {
                    all.act(ui, a, found, click);
                }
                let (view, i18n, theme) = (cx.view, cx.i18n, cx.theme);
                let (account, page) = (&mut *cx.account, &mut *cx.page);
                all.update(ui, &Cx { backend: &backend, view, i18n, theme, account, page }, a, found, true);
            });
        }

        fn answer(&self, answer: impl Fn() -> Result<Value, Error>) {
            let sent = std::mem::take(&mut *self.waits.0.lock().unwrap());
            sent.into_iter().for_each(|(_, reply)| reply(answer()));
        }

        fn waiting(&self) -> Vec<String> {
            self.waits.0.lock().unwrap().iter().map(|(node, _)| node.clone()).collect()
        }
    }

    /// The search changes, and a device goes offline, during the test.
    #[test]
    fn what_is_not_shown_any_more_is_not_pinged() {
        let mut page = Page::begun();
        page.found = vec![0, 5, 6];
        page.a.peers[5].online = false;
        page.frames(1, None);
        assert_eq!(page.waiting()[PARALLEL..], ["n6"], "n4 and n7 are not shown, and n5 is offline");
        page.answer(|| Ok(json!({ "status": "no_answer" })));
        page.frames(10, None);
        assert_eq!(page.waiting(), [""; 0]);
        assert_eq!((page.all.count, page.all.of, page.all.results.len()), (2, 2, 2), "the others have not failed");
    }

    /// Another page is shown for a while.
    #[test]
    fn it_ends_when_the_page_is_closed() {
        let mut page = Page::begun();
        pass(&mut page.window, 3, &mut |_, _| {});
        page.answer(|| answered(1.0));
        page.frames(20, None);
        assert!(!page.all.runs() && page.all.results.is_empty(), "nothing goes on by itself");
        assert_eq!(page.waiting(), [""; 0]);
    }

    #[test]
    fn unknown_is_not_a_failure() {
        let i18n = I18n::new(Some("en"));
        for (answer, short) in [
            (Ok("no_answer"), "no answer"),
            (Ok("impossible"), "cannot answer"),
            (Ok("something new"), "not known"),
            (Ok("refused"), "failed"),
            (Err("why"), "failed"),
        ] {
            let answer = answer.map_err(|why| why.to_owned().into());
            let answer = answer.map(|status| serde_json::from_value(json!({ "status": status })).unwrap());
            let mut all = PingAll::default();
            all.results.insert("n0".into(), Outcome { answer, at: device::now() });
            assert_eq!(all.words(&i18n, &home(1).peers[0]).0, short);
            assert_eq!(all.line(&i18n, &home(1)).0, Tone::Warn, "nobody has answered");
        }
    }

    #[test]
    fn a_long_list_is_tested_only_in_part_and_says_so() {
        let mut window = window(home(130), |_| answered(5.0));
        let mut screen = Screen::default();
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.page(ui, cx);
        window.click("Ping all", &mut draw);
        pass(&mut window, 250, &mut draw);
        assert!(window.shows("tested: 50 of 130"), "{:?}", window.texts());
        assert_eq!(pinged(&window.fake).len(), MOST * TRIES);
    }

    #[test]
    fn mullvad_is_never_pinged_and_the_row_says_why() {
        let mut a = home(3);
        a.peers.iter_mut().for_each(|node| node.name = format!("{}.mullvad.ts.net", node.id));
        for (at, mut window) in Window::all(&[a]) {
            let mut screen = Screen::default();
            let seen = window.walk(&at, &mut |ui, cx| screen.ui(ui, cx));
            assert!(seen.contains(&window.i18n.t("net-all-none")), "{at}: {seen:?}");
            window.settle(&mut |ui, cx| screen.ui(ui, cx));
            assert!(window.fake.calls.lock().unwrap().is_empty());
        }
    }

    #[test]
    fn the_results_fit_into_every_window() {
        let mut a = home(12);
        a.peers[1].name = format!("{}.example.ts.net", "very-long-name".repeat(6));
        for (at, mut window) in Window::all(&[a]) {
            let mut screen = Screen::default();
            let reply = |call: &Call| match call {
                Call::Ping { node, .. } => Some(usual(node)),
                _ => None,
            };
            Arc::get_mut(&mut window.fake).expect("it is new").answer = Some(Box::new(reply));
            let start = window.i18n.t("net-all-start");
            let size = std::mem::replace(&mut window.size.y, 1600.0);
            window.click(&start, &mut |ui, cx| screen.ui(ui, cx));
            pass(&mut window, 120, &mut |ui, cx| screen.ui(ui, cx));
            window.size.y = size;
            window.frame(vec![Event::PointerGone], &mut |ui, cx| screen.ui(ui, cx)); // and no tooltip
            window.settle(&mut |ui, cx| screen.ui(ui, cx));
            let seen = window.walk(&at, &mut |ui, cx| screen.ui(ui, cx));
            for id in ["net-all-again", "net-all-sort"] {
                assert!(seen.contains(&window.i18n.t(id)), "{at}: no {id} in {seen:?}");
            }
        }
    }
}
