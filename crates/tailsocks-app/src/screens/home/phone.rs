//! The view with a big button: as in the Android app it is above the tiles,
//! and in a wide window at their left.

use eframe::egui::{
    Align, Direction, Label, Layout as Place, Popup, Rect, RichText, TextStyle, Ui, UiBuilder, Vec2, pos2, vec2,
};
use tailsocks_backend::Account;

use super::{Act, Draw};
use crate::design::parts::{self, Row};
use crate::design::{Icon, Tone, fonts, layout as design};
use crate::errors::Failure;
use crate::home::info::{self, Extra, Mode};
use crate::home::layout::{self, List};
use crate::home::mode;
use crate::home::phone::{self, Under};
use crate::home::tiles::{self, Command};
use crate::screens::nodes;
use crate::ui::Page;

/// The button is at the left of this many tile columns, and these are the
/// least and the most that it is wide.
const BLOCK_COLUMNS: usize = 2;
const BLOCK_LEAST: f32 = 360.0;
const BLOCK_MOST: f32 = 460.0;
/// The tiles at its right are never narrower than this.
const TILES_LEAST: f32 = 220.0;
/// Between the button and the tiles.
const SPACE: f32 = 16.0;

/// How wide the part with the button is, if it is at the left, when the whole
/// is `width` and the tiles of it would be in `columns` columns with `gap`
/// between them. The tiles take all that is left.
fn beside(width: f32, columns: usize, gap: f32) -> Option<f32> {
    if width < BLOCK_LEAST + SPACE + TILES_LEAST {
        return None;
    }
    let each = design::column_width(width, columns, gap);
    let wanted = (BLOCK_COLUMNS as f32 * each + gap * (BLOCK_COLUMNS - 1) as f32).clamp(BLOCK_LEAST, BLOCK_MOST);
    Some(wanted.min(width - SPACE - TILES_LEAST))
}

impl<'a> Draw<'a> {
    pub(super) fn phone(&mut self, ui: &mut Ui) {
        let Some(account) = self.selected else { return self.grid(ui, List::Phone, None) };
        let whole = ui.available_width();
        let gap = layout::cell(self.view, self.narrow).1;
        let columns = layout::columns(self.view, whole, self.layout.columns, self.narrow);
        let Some(left) = beside(whole, columns, gap) else {
            self.connection(ui, account);
            return self.grid(ui, List::Phone, Some(account));
        };
        ui.horizontal_top(|ui| {
            let space = ui.spacing().item_spacing.x;
            ui.vertical(|ui| {
                ui.set_width(left);
                self.connection(ui, account);
                self.active(ui, account); // so that the room under the button is used
            });
            ui.add_space(SPACE - space);
            ui.vertical(|ui| {
                ui.set_width(whole - left - SPACE);
                self.grid(ui, List::Phone, Some(account));
            });
        });
    }

    /// The button with the state, why it is so, and what protects the account.
    fn connection(&mut self, ui: &mut Ui, account: &'a Account) {
        let t = self.t.clone();
        let running = self.jobs.get(&account.id).running;
        let shown = phone::connection(&self.home, account, running);
        parts::card(ui, &t, |ui| {
            ui.spacing_mut().item_spacing.y = 6.0;
            self.corner(ui, account, running);
            let action = shown.action.as_ref();
            let name = action.map(|button| button.name.as_str());
            let power = parts::power_button(ui, &t, shown.power, &shown.state, name);
            if let Some(button) = action.filter(|_| power.clicked()) {
                self.acts.push(Act::Do(button.command.clone()));
            }
            self.mode(ui, account);
            self.under(ui, account, &shown.under);
            if let Some(login) = &shown.login {
                ui.vertical_centered(|ui| self.button(ui, &login.text, true, Act::Do(login.command.clone())));
            }
        });
        self.why(ui, account, (&shown.reason, &shown.reason_info));
        self.failure(ui, account);
        self.safety(ui, account);
    }

    /// The mode of the account, only from the TUN service's state, see
    /// [`mode::mode_switch`]. Unknown selects nothing.
    fn mode(&mut self, ui: &mut Ui, account: &'a Account) {
        let home = &self.home;
        let name = |id: &str| home.account(id).map(|a| a.name.clone());
        let Some(switch) = mode::mode_switch(self.tun.as_ref(), &account.id, name) else { return };
        let t = self.t.clone();
        let all: Vec<_> = switch.offered.iter().map(|m| (Some(*m), self.text(m.text()))).collect();
        let can = !switch.enabled.is_empty() && !self.mode_busy;
        let mut chosen = None;
        ui.vertical_centered(|ui| {
            ui.label(RichText::new(self.text("home-info-mode")).color(t.weak));
            chosen = ui.add_enabled_ui(can, |ui| parts::segments(ui, &t, switch.current, &all)).inner.flatten();
            if switch.current == Some(Mode::TunNative) {
                parts::hint(ui, &t, &self.text("home-mode-native-own"));
            }
            if let Some(why) = switch.why {
                parts::hint(ui, &t, &self.named(why.text(), &switch.holder));
            }
            if self.mode_busy {
                parts::waiting(ui, &self.text("tun-changing"));
            }
            if let Some(e) = &self.mode_error {
                let (title, details) = Failure::from(e.clone()).texts(self.i18n());
                parts::status(ui, &t, Tone::Bad, &title);
                if !details.is_empty() {
                    ui.add(Label::new(RichText::new(details).weak()).wrap());
                }
            }
        });
        // A mode that cannot be chosen now does nothing.
        if let Some(call) = chosen.and_then(|to| mode::change(&switch, &account.id, to)) {
            self.acts.push(Act::Mode(call));
        }
    }

    /// The devices with traffic now, under the big button in a wide window.
    /// A click opens the devices.
    fn active(&mut self, ui: &mut Ui, account: &'a Account) {
        if nodes::not_ready(account).is_some() || !self.home.is_current() || account.peers.is_empty() {
            return;
        }
        let t = self.t.clone();
        let traffic = self.probes.and_then(|probes| probes.known(ui.ctx(), account).0.traffic);
        let picked = info::pick(&account.peers, traffic, info::ACTIVE);
        let domain = nodes::domain(account);
        let lines: Vec<_> = picked.iter().map(|node| info::peer_line(self.i18n(), node, domain, traffic)).collect();
        let extra = Extra::Lines(lines);
        let title = self.text("home-info-active");
        let ways = traffic.map(|traffic| info::ways_text(self.i18n(), info::ways(traffic))).unwrap_or_default();
        let id = self.root.with(("active", &account.id));
        let width = ui.available_width();
        let font = TextStyle::Body.resolve(ui.style());
        let height = 12.0 + font.size + 6.0 + super::extra::height(&extra);
        let (rect, response) = ui.allocate_exact_size(vec2(width, height), eframe::egui::Sense::click());
        response.widget_info(|| eframe::egui::WidgetInfo::labeled(eframe::egui::Role::Button, true, &title));
        let back =
            parts::LaidTile::fill(ui.ctx(), &t, id, t.card, response.hovered(), response.is_pointer_button_down_on());
        let radius = eframe::egui::CornerRadius::same(t.card_radius);
        ui.painter().rect(
            rect,
            radius,
            back,
            eframe::egui::Stroke::new(1.0, t.stroke),
            eframe::egui::StrokeKind::Inside,
        );
        let head = pos2(rect.left() + 12.0, rect.top() + 12.0);
        ui.painter().text(head, eframe::egui::Align2::LEFT_TOP, &title, fonts::semibold(ui.style(), font.size), t.text);
        if !ways.is_empty() {
            let small = TextStyle::Small.resolve(ui.style());
            let right = pos2(rect.right() - 12.0, rect.top() + 12.0 + (font.size - small.size) / 2.0);
            ui.painter().text(right, eframe::egui::Align2::RIGHT_TOP, &ways, small, t.weak);
        }
        let place = Rect::from_min_max(pos2(rect.left(), head.y + font.size + 4.0), rect.max);
        let copy = super::extra::Copy { i18n: self.i18n(), copied: None, enabled: false };
        super::extra::paint(ui, &t, id, &extra, place, &copy);
        if response.has_focus() {
            parts::focus_ring(ui.painter(), &t, rect, t.card_radius);
        }
        if ui.is_rect_visible(rect) {
            self.probed.push((super::probes::Ask::Traffic, account.id.clone()));
        }
        if response.clicked() {
            self.acts.push(Act::Do(Command::Open { page: Page::Devices, account: Some(account.id.clone()) }));
        }
    }

    /// The menu of the account in the corner, with its name before it. With
    /// several accounts the title of the page has the name.
    fn corner(&mut self, ui: &mut Ui, account: &Account, running: bool) {
        let (t, side) = (self.t.clone(), self.t.control.max(24.0));
        let id = self.root.with(("phone menu", &account.id));
        let size = vec2(ui.available_width(), side);
        let row = if self.ids.len() == 1 {
            ui.allocate_space(size).1
        } else {
            Rect::from_min_size(ui.cursor().min, size) // there is room next to the button
        };
        if self.ids.len() == 1 {
            let place = UiBuilder::new().scope_id(id.with("name")).max_rect(row.shrink2(vec2(side + 6.0, 0.0)));
            // It must not move what comes after it, so it is no scope.
            let mut ui = ui.new_child(place.layout(Place::centered_and_justified(Direction::TopDown)));
            ui.add(Label::new(RichText::new(&account.name).color(t.weak)).truncate());
        }
        let place = Rect::from_min_size(pos2(row.right() - side, row.top()), Vec2::splat(side));
        let name = self.named("home-more", &account.name);
        let more = parts::icon_button_at(ui, &t, place, id, (Icon::More, &name), true);
        Popup::menu(&more).show(|ui| self.account_menu(ui, account, running));
    }

    fn under(&mut self, ui: &mut Ui, account: &Account, under: &Under) {
        let t = self.t.clone();
        let text = match under {
            Under::Nothing => return,
            Under::Address(ip) => return self.address(ui, account, ip),
            Under::Sent => self.text("home-sent"),
            Under::Text(text) => text.clone(),
        };
        ui.vertical_centered(|ui| parts::hint(ui, &t, &text));
    }

    /// The address with a button that copies it, both in the middle.
    fn address(&mut self, ui: &mut Ui, account: &Account, ip: &str) {
        const GAP: f32 = 4.0;
        let (t, side) = (self.t.clone(), self.t.control.max(24.0));
        let font = TextStyle::Body.resolve(ui.style());
        let text = ui.painter().layout_no_wrap(ip.to_owned(), font, t.text).size().x.ceil() + 2.0;
        let size = vec2((text + GAP + side).min(ui.available_width()), side);
        let copied = self.copied.as_deref() == Some(ip);
        let (icon, name) = if copied {
            (Icon::Check, self.text("accounts-copied"))
        } else {
            (Icon::Copy, self.named("home-copy-ip", &account.name))
        };
        let content = |ui: &mut Ui| {
            ui.spacing_mut().item_spacing.x = GAP;
            let clicked = parts::icon_button(ui, &t, icon, &name, true).clicked();
            ui.add(Label::new(RichText::new(ip).color(t.text)).truncate());
            clicked
        };
        let place = Place::right_to_left(Align::Center);
        let clicked = ui.vertical_centered(|ui| ui.allocate_ui_with_layout(size, place, content).inner).inner;
        if clicked {
            self.acts.push(Act::Do(Command::Copy(ip.to_owned())));
        }
    }

    /// Why the account is not connected, if the layer has said it, and that it
    /// takes long. It is drawn again once, when that begins to be true.
    fn why(&mut self, ui: &mut Ui, account: &Account, (reason, words): (&str, &str)) {
        let long = self.wait.filter(|(_, left)| *left <= 0.0);
        if let Some((_, left)) = self.wait.filter(|_| long.is_none()) {
            ui.ctx().request_repaint_after_secs(left as f32);
        }
        if reason.is_empty() && long.is_none() {
            return;
        }
        let (t, i18n) = (self.t.clone(), self.i18n());
        let (why, log) = (i18n.t("home-reason"), i18n.t("home-log"));
        let long = long.map(|(wait, _)| {
            let (title, info) = wait.texts();
            (i18n.t(title), i18n.t(info))
        });
        let rows = |ui: &mut Ui| {
            parts::setting_group(ui, &t, i18n, "", |group| {
                if !reason.is_empty() {
                    group.fact(Row::new(&why).state(Tone::Bad, reason).info(words));
                }
                let Some((title, info)) = &long else { return false };
                group.button(Row::new(title).info(info), &log).clicked()
            })
        };
        if ui.push_id("why", rows).inner {
            self.acts.push(Act::Do(Command::ShowLog(account.id.clone())));
        }
    }

    /// The exit node and the kill switch. A click opens where they are chosen.
    fn safety(&mut self, ui: &mut Ui, account: &Account) {
        let (t, i18n) = (self.t.clone(), self.i18n());
        let all = phone::safety(&self.home, account);
        let rows = |ui: &mut Ui| {
            parts::setting_group(ui, &t, i18n, "", |group| {
                let mut opened = None;
                for row in &all {
                    let title = tiles::title(i18n, row.kind);
                    let shown = Row::new(&title).icon(tiles::icon(row.kind)).state(row.tone, &row.line).info(&row.info);
                    if group.link(shown).clicked() {
                        opened = Some(row.open.clone());
                    }
                }
                opened
            })
        };
        let opened = ui.push_id("safety", rows).inner;
        self.acts.extend(opened.map(Act::Do));
    }
}

#[cfg(test)]
mod tests {
    use std::sync::{Arc, Mutex};
    use std::time::Duration;

    use eframe::egui::{Key, Modifiers};
    use pinus_egui_kit::theme::Preset;
    use serde_json::Value;
    use tailsocks_backend::protocol::{ControlProblem, KillSwitch, Options, Prefs, Taildrop};
    use tailsocks_backend::{Backend, Call, Error, Fake, Link, Node, Process, Reply, View};

    use super::super::Wish;
    use super::super::testing::{Window, account, is_question, two};
    use super::*;
    use crate::home::layout::{HomeView, columns};
    use crate::ui::Page;

    const LINK: &str = "https://login.example/a/1";

    fn one(state: &str) -> Window {
        let node = Some(Node { ips: vec!["100.64.0.1".into(), "fd7a:115c:a1e0::1".into()], ..Node::default() });
        let prefs = Some(Prefs::default());
        let account = Account { node, prefs, ..account("a1", "Alpha", state) };
        let window = Window::new(HomeView::Phone, vec![account]);
        window.ctx.enable_accesskit();
        window
    }

    /// As if the layer sent a new snapshot.
    fn change(window: &Window, f: impl FnOnce(&mut Account)) {
        let mut view = window.fake.view.lock().unwrap();
        let mut snapshot = (*view.snapshot).clone();
        f(&mut snapshot.accounts[0]);
        view.snapshot = Arc::new(snapshot);
    }

    /// Keeps the calls, so that the test answers them when it wants.
    struct Slow {
        fake: Arc<Fake>,
        replies: Mutex<Vec<Reply>>,
    }

    impl Backend for Slow {
        fn view(&self) -> View {
            self.fake.view()
        }

        fn call(&self, call: Call, reply: Reply) {
            if is_question(&call) {
                return self.fake.call(call, reply); // they have no part in this
            }
            self.fake.calls.lock().unwrap().push(call);
            self.replies.lock().unwrap().push(reply);
        }

        fn reconnect(&self) {}
    }

    #[test]
    fn a_click_is_busy_until_its_answer_and_never_its_result() {
        for works in [true, false] {
            let mut window = one("Stopped");
            let slow = Arc::new(Slow { fake: window.fake.clone(), replies: Mutex::default() });
            window.backend = Some(slow.clone());
            assert!(window.shows("Disconnected") && !window.shows("100.64.0.1"), "{:?}", window.texts);
            let button = window.named("Connect: Alpha").center();
            assert!(window.power().contains(button));
            window.click_at(button);
            let sent = "Waiting for the answer…";
            let same = |window: &mut Window| {
                window.shows("Disconnected") && !window.shows("Connecting") && !window.shows("Connected")
            };
            assert!(window.shows(sent) && same(&mut window), "{:?}", window.texts);
            // More clicks, also with the keyboard, send nothing more.
            (0..2).for_each(|_| window.click_at(button));
            window.key(Key::Enter, Modifiers::NONE);
            window.key(Key::Space, Modifiers::NONE);
            assert!(matches!(&window.changes()[..],
                [Call::Set { id, connected: Some(true), exit_node: None }] if id == "a1"));

            let refused =
                || Error { reason_code: String::new(), code: "failed".into(), message: "it is refused".into() };
            let reply = slow.replies.lock().unwrap().remove(0);
            reply(if works { Ok(Value::Null) } else { Err(refused()) });
            assert!(!window.shows(sent) && same(&mut window), "the answer is no state: {:?}", window.texts);
            let failed = "“Alpha” could not be changed";
            assert_eq!(window.shows(failed), !works);
            if works {
                change(&window, |account| account.state = "Running".into());
                assert!(window.shows("Connected") && window.shows("100.64.0.1"));
            } else {
                window.click(failed);
                assert!(window.shows("it is refused"));
            }
            assert_eq!(window.calls(), 1);
        }
    }

    #[test]
    fn everything_does_what_it_says() {
        let mut window = one("Running");
        window.click_named("Copy the address of “Alpha”");
        assert_eq!((window.copied.as_deref(), window.page), (Some("100.64.0.1"), Page::Home));
        window.click("Exit node");
        assert_eq!((window.page, window.account.as_deref()), (Page::ExitNodes, Some("a1")));
        window.page = Page::Home;
        window.click("Kill switch");
        assert_eq!(window.page, Page::Settings);
        assert_eq!(window.screen.wish.take(), Some(Wish::FindSetting("protection-kill-switch")));
        window.page = Page::Home;
        let tile = window.rect(window.id(List::Phone, "devices")).center();
        window.click_at(tile);
        assert_eq!((window.page, window.calls()), (Page::Devices, 0));
        window.page = Page::Home;
        window.click_named("Disconnect: Alpha");
        assert!(matches!(&window.changes()[..], [Call::Set { connected: Some(false), .. }]));

        // Both buttons for a login only open its page.
        for name in ["Log in: Alpha", "Log in"] {
            let mut window = one("NeedsLogin");
            window.click_named(name);
            assert_eq!((window.page, window.calls()), (Page::Accounts, 0), "{name}");
        }
        // While it starts it can only be stopped, with its menu.
        let mut window = one("");
        let button = window.power().center();
        window.click_at(button);
        assert_eq!((window.page, window.calls()), (Page::Home, 0));
        window.click_named("More actions: Alpha");
        window.click("Stop");
        assert!(matches!(&window.changes()[..], [Call::Stop { id }] if id == "a1"));
    }

    #[test]
    fn without_the_layer_the_button_does_nothing() {
        let mut window = one("Running");
        window.fake.view.lock().unwrap().link = Link::Failed("gone".into());
        assert!(window.shows("Last known state: Connected") && !window.shows("100.64.0.1"));
        assert!(window.heard.iter().all(|name| !name.contains("onnect: ")), "{:?}", window.heard);
        let button = window.power().center();
        window.click_at(button);
        assert_eq!((window.page, window.calls()), (Page::Home, 0));
    }

    /// And it is drawn once for that, not again and again.
    #[test]
    fn says_that_it_takes_long_and_opens_the_log() {
        let mut window = one("Starting");
        let long = "Connecting takes longer than usual";
        let seconds = Duration::from_secs_f32;
        window.time = Some(100.0);
        assert!(!window.shows(long));
        assert!(window.next > seconds(15.0) && window.next <= seconds(20.0), "{:?}", window.next);
        window.time = Some(119.0);
        assert!(!window.shows(long));
        assert!(window.next > seconds(0.5) && window.next <= seconds(1.0), "{:?}", window.next);
        window.time = Some(120.0);
        assert!(window.shows(long) && !window.shows("server does not answer"));
        assert_eq!(window.next, Duration::MAX, "there is nothing more to wait for");
        window.click_named(&format!("More about “{long}”"));
        assert!(window.shows("zapret") && window.shows("tailscaled"), "{:?}", window.texts);
        window.key(Key::Escape, Modifiers::NONE);
        window.click("Log");
        assert_eq!((window.page, window.account.as_deref()), (Page::Logs, Some("a1")));
        assert_eq!((window.screen.wish.take(), window.calls()), (Some(Wish::ShowLog), 0));

        // Another state begins again, also if it changed on another page.
        change(&window, |account| account.state = "Running".into());
        window.settle();
        change(&window, |account| account.state = "Starting".into());
        window.page = Page::Home;
        assert!(!window.shows(long));
        // Only the layer says that the server does not answer.
        change(&window, |account| {
            account.control_problem = Some(ControlProblem { reason: "refused".into(), ..Default::default() });
        });
        assert!(window.shows("The server does not answer, trying again") && window.shows("refused"));
    }

    /// Nobody knows whether the user has already logged in there.
    #[test]
    fn a_login_in_the_browser_is_no_silent_server() {
        let mut window = one("NeedsLogin");
        let waiting = "Waiting for the login in the browser…";
        let long = "Logged in? The answer may take minutes";
        window.time = Some(0.0);
        assert!(!window.shows(waiting));
        window.time = Some(60.0);
        assert!(!window.shows(long), "nobody has asked for a login");
        change(&window, |account| account.login_url = LINK.into());
        assert!(window.shows(waiting) && !window.shows(long));
        window.time = Some(81.0);
        assert!(window.shows(waiting) && window.shows(long) && !window.shows("server does not answer"));
        // Trying again would break it.
        assert!(window.heard.iter().all(|name| !name.contains("Try") && !name.contains("New link")));
        window.click_named(&format!("More about “{long}”"));
        assert!(window.shows("Do not ask for a new link"), "{:?}", window.texts);
        assert_eq!(window.calls(), 0);
    }

    #[test]
    fn several_accounts_have_their_names_in_the_title() {
        let mut window = Window::new(HomeView::Phone, two());
        assert!(window.shows("Connected"));
        let names: Vec<_> = window.texts.iter().filter(|(text, _)| text == "Alpha").map(|(_, rect)| *rect).collect();
        assert!(names.len() == 1 && names[0].bottom() < 64.0, "{names:?}");
        window.click("Alpha");
        window.click("Beta: Disconnected");
        assert_eq!((window.account.as_deref(), window.calls()), (Some("a2"), 0));
        assert!(window.shows("Disconnected") && !window.shows("Alpha"));
    }

    /// Every state of the big button, with what else can be there.
    fn states() -> Vec<(Link, Account)> {
        let node = |id: &str, ip: &str| Node {
            id: id.into(),
            name: format!("{id}.example.ts.net"),
            ips: vec![ip.into()],
            online: true,
            exit_node_option: true,
            ..Node::default()
        };
        let base = |process: Process, state: &str| Account {
            process,
            http_addr: "127.0.0.1:1056".into(),
            node: Some(node("self", "100.100.100.101")),
            exit_node: "amsterdam".into(),
            peers: vec![node("amsterdam", "100.64.0.2")],
            prefs: Some(Prefs::default()),
            taildrop: Some(Taildrop::default()),
            ..account("a1", "Personal", state)
        };
        let reason = "the proxy port 1059 is in use or not allowed: address already in use";
        let running = |state: &str| base(Process::Running, state);
        let options = || Options { kill_switch: true, ..Options::default() };
        let blocking = Some(KillSwitch { blocking: true, direct_dns: true });
        let control_problem = Some(ControlProblem { reason: reason.into(), ..ControlProblem::default() });
        let now = [
            base(Process::Stopped, ""),
            base(Process::Starting, ""),
            Account { problem: reason.into(), ..base(Process::Waiting, "") },
            Account { options: options(), problem: reason.into(), ..base(Process::Failed, "") },
            running("Stopped"),
            running("NoState"),
            running("Starting"),
            Account { control_problem, ..running("Starting") },
            running("Running"),
            Account { exit_node: String::new(), options: options(), ..running("Running") },
            Account { options: options(), kill_switch: blocking, ..running("Running") },
            running("NeedsLogin"),
            Account { login_url: LINK.into(), problem: reason.into(), ..running("NeedsLogin") },
            running("NeedsMachineAuth"),
            running("InUseOtherUser"),
            running("SomethingNew"),
        ];
        let old = (Link::Failed("gone".into()), running("Running"));
        now.into_iter().map(|account| (Link::Connected, account)).chain([old]).collect()
    }

    /// No text is over another one, outside of the page, or longer than two
    /// lines.
    fn assert_tidy(window: &Window, at: &str) {
        let long = window.lines.iter().find(|(_, lines)| *lines > 2);
        assert_eq!(long, None, "{at}");
        let texts: Vec<_> = window.texts.iter().filter(|(_, rect)| rect.is_positive()).collect();
        for (n, (text, rect)) in texts.iter().enumerate() {
            let fits = rect.left() >= window.side - 1.0 && rect.right() <= window.size.x + 1.0;
            assert!(fits, "{at}: {text:?} is cut off, {rect:?}");
            for (other, place) in &texts[..n] {
                let over = rect.shrink(1.0).intersects(place.shrink(1.0));
                assert!(!over, "{at}: {text:?} {rect:?} is over {other:?} {place:?}");
            }
        }
    }

    /// In the window as it is, the button can be seen without scrolling. In a
    /// very high one all of the page is drawn.
    #[test]
    fn everything_has_room_in_every_state() {
        let looks = [("en", Preset::Fluent, [0.0, 48.0, 240.0]), ("ru", Preset::Mac, [0.0, 212.0, 212.0])];
        let sizes = [(vec2(560.0, 420.0), 18.0), (vec2(900.0, 620.0), 26.0), (vec2(1300.0, 800.0), 26.0)];
        for (language, preset, sides) in looks {
            for ((size, margin), side) in sizes.into_iter().zip(sides) {
                for count in [0, 1, 3] {
                    let all = if count == 0 { vec![(Link::Connected, Account::default())] } else { states() };
                    for (link, first) in all {
                        let at = format!("{language} {size:?} {count} {link:?} {:?} {}", first.process, first.state);
                        let others = [account("a2", "Home lab", "Stopped"), account("a3", "Work", "NeedsLogin")];
                        let mut accounts: Vec<_> = [first].into_iter().chain(others).collect();
                        accounts.truncate(count);
                        let mut window = Window::new(HomeView::Phone, accounts);
                        (window.language, window.preset) = (language, preset);
                        (window.size, window.side, window.margin) = (size, side, margin);
                        crate::design::apply(&window.ctx, preset.theme(true), Default::default());
                        window.fake.view.lock().unwrap().link = link;
                        for time in [0.0, 30.0] {
                            window.time = Some(time); // in the end it takes long
                            window.settle();
                        }
                        if count > 0 {
                            let button = window.power();
                            assert!(button.top() > 40.0 && button.bottom() < size.y - 40.0, "{at}: {button:?}");
                        }
                        window.size.y = 3000.0;
                        window.settle();
                        assert_tidy(&window, &at);
                        assert_eq!((window.calls(), window.saved()), (0, Value::Null), "{at}");
                        if count > 0 {
                            let tile = window.rect(window.id(List::Phone, "devices"));
                            let exit = window.place("Exit node");
                            let is_beside = tile.left() > exit.right() && tile.top() < exit.top();
                            assert_eq!(is_beside, size.x > 600.0, "{at}: {tile:?} {exit:?}");
                            assert!(is_beside || tile.top() > exit.bottom(), "{at}: {tile:?} {exit:?}");
                        }
                    }
                }
            }
        }
    }

    #[test]
    fn the_button_is_at_the_left_of_two_columns_and_the_tiles_take_the_rest() {
        let gap = layout::cell(HomeView::Phone, false).1;
        for width in (300..=2000).map(|width| width as f32) {
            let columns = columns(HomeView::Phone, width, 0, false);
            let Some(left) = beside(width, columns, gap) else {
                assert!(width < BLOCK_LEAST + SPACE + TILES_LEAST, "{width}");
                continue;
            };
            let rest = width - left - SPACE;
            let tiles = columns_of(rest);
            assert!(rest >= TILES_LEAST && tiles >= 1, "{width}: {left} {rest}");
            assert!((BLOCK_LEAST - 0.01..=BLOCK_MOST).contains(&left), "{width}: {left}");
        }
        // Three sizes of the window, as the page sees them.
        for (width, block, tiles) in [(560.0, None, 2), (900.0, Some(460.0), 2), (1440.0, Some(460.0), 4)] {
            let columns = columns(HomeView::Phone, width, 0, false);
            assert_eq!(beside(width, columns, gap), block, "{width}");
            let rest = block.map_or(width, |left| width - left - SPACE);
            assert_eq!(columns_of(rest), tiles, "{width}");
        }
        assert_eq!(beside(1440.0, 6, gap), Some(BLOCK_MOST), "the largest it can be");
        let two_columns = beside(1000.0, 4, gap).unwrap();
        assert!((BLOCK_LEAST..=BLOCK_MOST).contains(&two_columns));
        assert_eq!(beside(600.0, 2, gap), Some(600.0 - SPACE - TILES_LEAST), "the tiles keep a column");
    }

    fn columns_of(width: f32) -> usize {
        columns(HomeView::Phone, width, 0, false)
    }
}
