//! The tiles in their rows.

use eframe::egui::{
    CornerRadius, EventFilter, Id, Key, Modifiers, Popup, Rect, Role, Sense, SetOpenCommand, Stroke, StrokeKind, Ui,
    Vec2, WidgetInfo, pos2, vec2,
};
use tailsocks_backend::Account;

use super::arrange::Dragged;
use super::extra;
use super::live::{DRAWING, Live};
use super::probes::Ask;
use super::{Act, Draw, SMALL, TOOLS, menu_item, pressed};
use crate::design::layout::Class;
use crate::design::parts::{self, Density, LaidTile, Tile};
use crate::design::{Icon, Tone, motion};
use crate::home::info::{self, Extra};
use crate::home::layout::{self, HomeView, Kind, List, Placed};
use crate::home::tiles::{self, Command, Content};
use crate::screens::alerts;
use crate::screens::exit_nodes::Changes;
use crate::screens::nodes;
use crate::ui::Page;

/// What a tile needs to be asked, besides the snapshot.
fn ask_of(kind: Kind) -> Option<Ask> {
    match kind {
        Kind::Devices => Some(Ask::Traffic),
        Kind::Dns => Some(Ask::Dns),
        Kind::Serve => Some(Ask::Exposure),
        Kind::Log => Some(Ask::Logs),
        _ => None,
    }
}

fn opens_menu((key, with): &(Key, Modifiers)) -> bool {
    (*key == Key::F10 && with.shift) || (*key == Key::Enter && (with.ctrl || with.command))
}

pub(super) fn cell_id(root: Id, list: List, tile: &str, account: &str) -> Id {
    root.with((list, tile, account))
}

/// One tile with everything that it shows.
pub(super) struct Cell<'a> {
    /// Its place in the list.
    pub(super) n: usize,
    pub(super) owner: Option<&'a Account>,
    pub(super) title: String,
    pub(super) content: Content,
    laid: LaidTile,
    /// It shows more than texts.
    live: Option<Live<'a>>,
    /// What the layer is asked for it while it can be seen.
    ask: Option<Ask>,
    /// The room for [`Content::extra`].
    extra: f32,
    /// It has nothing to show now, and is there only for arranging.
    empty: bool,
}

impl Cell<'_> {
    /// For a screen reader and the tooltip, also whose it is, and the reason.
    fn name(&self) -> String {
        let owner = self.owner.map_or("", |account| &account.name);
        let Content { value, detail, reason, .. } = &self.content;
        alerts::joined(&[&self.title, owner, value, detail, reason])
    }
}

impl<'a> Draw<'a> {
    /// What a tile shows. `account` is the one of its place. `None` if it needs
    /// one that is not there.
    fn cell(
        &self,
        ui: &Ui,
        list: List,
        n: usize,
        tile: &Placed,
        account: Option<&'a Account>,
        width: f32,
    ) -> Option<Cell<'a>> {
        let owner = match &tile.account {
            Some(id) => self.home.account(id),
            None => account.filter(|_| tile.kind.of_account()),
        };
        let mut content = self.home.content(tile.kind, owner)?;
        // Only while arranging: a tile with nothing to show says so.
        let empty = owner.is_some_and(|owner| !tiles::has_something(tile.kind, owner));
        self.answers(ui, tile.kind, owner, &mut content);
        let live = self.live(tile.kind, owner, &mut content).filter(|_| !empty);
        if empty {
            let open = content.open.clone();
            content = Content {
                tone: Tone::Plain,
                value: self.text("home-nothing-now"),
                detail: String::new(),
                reason: String::new(),
                side: None,
                extra: Extra::None,
                open,
            };
        }
        let ready = owner.is_some_and(|owner| nodes::not_ready(owner).is_none());
        let ask = ask_of(tile.kind).filter(|_| ready);
        let extra = extra::height(&content.extra);
        let title = tiles::title(self.i18n(), tile.kind);
        // Elsewhere the header or the block says whose it is.
        let status = list == List::All && tile.kind == Kind::Status;
        let named = list == List::All && (status || self.ids.len() > 1);
        let density = match self.view {
            HomeView::Phone | HomeView::Accounts => Density::Normal,
            HomeView::One => Density::Roomy,
            HomeView::All => Density::Dense,
        };
        let look = Tile {
            icon: tiles::icon(tile.kind),
            title: if status { "" } else { &title },
            owner: owner.filter(|_| named).map_or("", |account| &account.name),
            tone: content.tone,
            value: &content.value,
            detail: &content.detail,
        };
        let side = content.side.is_some();
        let laid = look.lay(ui, &self.t, density, width, tile.wide, side);
        Some(Cell { n, owner, title, content, laid, live, ask, extra, empty })
    }

    /// What the layer has answered for the tile, see [`super::probes`].
    fn answers(&self, ui: &Ui, kind: Kind, owner: Option<&Account>, content: &mut Content) {
        let (Some(probes), Some(account)) = (self.probes, owner) else { return };
        let (mut known, check) = probes.known(ui.ctx(), account);
        known.netcheck = check.as_ref();
        let problem = ask_of(kind).map(|ask| probes.problem(ask, &account.id, self.i18n())).unwrap_or_default();
        if !problem.is_empty() {
            known.problem = &problem;
        }
        self.home.answered(kind, account, &known, content);
    }

    /// All tiles of a list. `account` is the one of their place.
    pub(super) fn grid(&mut self, ui: &mut Ui, list: List, account: Option<&'a Account>) {
        let mut tiles = self.layout.shown(list, &self.ids);
        tiles.retain(|tile| self.is_here(tile, account));
        let width = ui.available_width();
        let (_, gap) = layout::cell(self.view, self.narrow);
        let mut columns = layout::columns(self.view, width, self.layout.columns, self.narrow);
        if self.layout.columns == 0 && Class::of(width) >= Class::Regular {
            columns = layout::even_columns(&tiles, columns);
        }
        let places = layout::places(width, columns, gap);
        let narrow = places[0].1.max(1.0);
        let rows = layout::rows(&tiles, columns);
        let of = |n: usize| if tiles[n].wide { width } else { narrow };
        let cells: Vec<Option<Cell>> =
            (0..tiles.len()).map(|n| self.cell(ui, list, n, &tiles[n], account, of(n))).collect();
        // The room for the buttons of a tile grows when arranging begins.
        let tools = TOOLS * motion::toggle(ui.ctx(), self.root.with("tools"), self.editing);
        let high = |cell: &Cell| cell.laid.height + cell.extra + if cell.live.is_some() { DRAWING } else { 0.0 };
        ui.scope(|ui| {
            ui.spacing_mut().item_spacing.y = gap;
            for row in &rows {
                let first = row.first().map(|n| &tiles[*n]);
                if let Some(account) = account.filter(|_| list == List::One)
                    && first.is_some_and(|tile| tile.kind == Kind::Status)
                {
                    let t = self.t.clone();
                    parts::card(ui, &t, |ui| self.head(ui, account, None));
                    continue;
                }
                let in_row = row.iter().filter_map(|n| cells[*n].as_ref());
                // The tiles of a row are as high as the highest one.
                let highest = in_row.map(high).fold(0.0, f32::max);
                let height = highest + tools;
                let (_, line) = ui.allocate_space(vec2(width, height));
                for (column, n) in row.iter().enumerate() {
                    let Some(cell) = &cells[*n] else { continue };
                    let left = line.left() + places[column.min(places.len() - 1)].0;
                    let rect = Rect::from_min_size(pos2(left, line.top()), vec2(of(cell.n), height));
                    self.tile(ui, list, (&tiles, &rows), cell, rect, tools);
                }
            }
        });
    }

    pub(super) fn id(&self, list: List, tile: &Placed, owner: Option<&Account>) -> Id {
        // In a block of each account, the same tile is there several times.
        let owner = owner.filter(|_| list == List::Account);
        cell_id(self.root, list, &tile.id, owner.map_or("", |account| &account.id))
    }

    fn tile(
        &mut self,
        ui: &mut Ui,
        list: List,
        (tiles, rows): (&[Placed], &[Vec<usize>]),
        cell: &Cell<'a>,
        rect: Rect,
        tools: f32,
    ) {
        let (t, tile) = (self.t.clone(), &tiles[cell.n]);
        let (id, name) = (self.id(list, tile, cell.owner), cell.name());
        let sense = if self.editing { Sense::click_and_drag() } else { Sense::click() };
        let response = ui.interact(rect, id, sense);
        response.widget_info(|| WidgetInfo::labeled(Role::Button, ui.is_enabled(), &name));
        if self.reveal == Some(id) || response.gained_focus() {
            response.scroll_to_me(None);
        }

        let target = self.editing && self.take_dropped(&response, list, &tile.id);
        let base = match list {
            List::Account => t.inner, // it is on a card
            _ => t.card,
        };
        let (hovered, held) =
            (response.hovered() && !self.editing, response.is_pointer_button_down_on() && !self.editing);
        let back = LaidTile::fill(ui.ctx(), &t, id, base, hovered, held);
        let line = match (target, self.editing) {
            (true, _) => Stroke::new(2.0, t.focus),
            (_, true) => Stroke::new(1.0, t.weak),
            _ => Stroke::new(1.0, t.stroke),
        };
        ui.painter().rect(rect, CornerRadius::same(t.card_radius), back, line, StrokeKind::Inside);
        let mut inside = rect;
        inside.max.y -= tools;
        if let Some(live) = &cell.live {
            self.draw_live(ui, live, &mut inside);
        }
        let has_extra = cell.content.extra != Extra::None;
        if has_extra {
            inside.max.y = inside.max.y.min(rect.top() + cell.laid.height); // texts stay at the top
        }
        let mut painter = ui.painter().clone();
        if cell.empty {
            painter.set_opacity(0.55);
        }
        cell.laid.paint(&painter, &t, inside);
        if has_extra {
            // Right under the texts; the rest of a high tile stays empty.
            let top = rect.top() + cell.laid.content_bottom() + 2.0;
            let place = Rect::from_min_max(pos2(rect.left(), top), pos2(rect.right(), top + cell.extra));
            let copy = extra::Copy { i18n: self.i18n(), copied: self.copied.as_deref(), enabled: !self.editing };
            if let Some(text) = extra::paint(ui, &t, id, &cell.content.extra, place, &copy) {
                self.acts.push(Act::Do(Command::Copy(text)));
            }
        }
        if let (Some(ask), Some(owner)) = (cell.ask, cell.owner)
            && ui.is_rect_visible(rect)
        {
            self.probed.push((ask, owner.id.clone()));
        }
        if response.has_focus() {
            parts::focus_ring(ui.painter(), &t, rect, t.card_radius);
        }

        let menu = id.with("menu");
        let menu_is_open = Popup::is_id_open(ui.ctx(), menu);
        let keys = if response.has_focus() && !menu_is_open { pressed(ui) } else { Vec::new() };
        let mut open_menu = keys.iter().any(opens_menu);
        if self.editing {
            response.dnd_set_drag_payload(Dragged { list, id: tile.id.clone(), title: cell.title.clone() });
            if response.clicked() {
                response.request_focus();
            }
            // The arrows go from tile to tile, but also into an open menu.
            let arrows = !menu_is_open;
            let filter = EventFilter { horizontal_arrows: arrows, vertical_arrows: arrows, ..EventFilter::default() };
            ui.memory_mut(|memory| memory.set_focus_lock_filter(id, filter));
            if !open_menu {
                self.keys(list, tiles, rows, cell, &keys);
            }
            open_menu |= tools >= TOOLS && self.tools(ui, list, tiles, cell, rect);
            if open_menu {
                response.request_focus(); // so that the arrows go into the menu
            }
        } else if response.clicked() && !open_menu {
            self.acts.push(Act::Do(cell.content.open.clone()));
        }
        self.side(ui, cell, rect, id);

        let by_pointer = response.secondary_clicked();
        let set = (by_pointer || open_menu).then_some(SetOpenCommand::Bool(true));
        let at_pointer = by_pointer || (!open_menu && Popup::position_of_id(ui.ctx(), menu).is_some());
        let popup = Popup::menu(&response).id(menu).open_memory(set);
        let popup = if at_pointer { popup.at_pointer_fixed() } else { popup };
        popup.show(|ui| self.tile_menu(ui, list, tiles, cell, id));
        if (cell.laid.is_cut() || !cell.content.reason.is_empty()) && !menu_is_open {
            response.on_hover_text(name);
        }
    }

    /// The button on a tile.
    fn side(&mut self, ui: &Ui, cell: &Cell, rect: Rect, id: Id) {
        let Some(button) = &cell.content.side else { return };
        let place = Rect::from_min_size(pos2(rect.right() - SMALL - 6.0, rect.top() + 6.0), Vec2::splat(SMALL));
        let was_copied = matches!(&button.command, Command::Copy(text) if self.copied.as_ref() == Some(text));
        let (icon, name) =
            if was_copied { (Icon::Check, self.text("accounts-copied")) } else { (button.icon, button.name.clone()) };
        let runs = match &button.command {
            Command::Do(_, account) => self.jobs.get(account).running,
            Command::Measure(account) => self.probes.is_some_and(|probes| probes.is_measuring(account)),
            _ => false,
        };
        let response =
            parts::icon_button_at(ui, &self.t, place, id.with("side"), (icon, &name), !runs && !self.editing);
        if let Command::ExitMenu(account) = &button.command {
            if let Some(account) = self.home.account(account) {
                Popup::menu(&response).show(|ui| self.exit_menu(ui, account));
            }
            return;
        }
        if response.clicked() {
            self.acts.push(Act::Do(button.command.clone()));
        }
    }

    /// The exit nodes to choose from at once, as in the tray menu.
    fn exit_menu(&mut self, ui: &mut Ui, account: &Account) {
        let (choices, more) = info::exit_choices(account, info::EXIT_CHOICES);
        let pending = Changes::of(ui.ctx()).pending(account);
        for choice in choices {
            let text = match (choice.node.is_empty(), choice.online) {
                (true, _) => self.text("home-info-exit-none"),
                (false, true) => choice.name.clone(),
                (false, false) => self.named("home-info-exit-offline", &choice.name),
            };
            let enabled = pending.is_none() && !choice.selected;
            if ui.add_enabled(enabled, eframe::egui::Button::selectable(choice.selected, text)).clicked() {
                let node = choice.node.clone();
                self.acts.push(Act::Do(Command::SelectExit { account: account.id.clone(), node }));
                ui.close();
            }
        }
        if more {
            ui.separator();
        }
        if menu_item(ui, self.text("home-info-exit-all"), true) {
            self.acts.push(Act::Do(Command::Open { page: Page::ExitNodes, account: Some(account.id.clone()) }));
        }
    }
}

#[cfg(test)]
mod tests {
    use serde_json::Value;
    use tailsocks_backend::{Call, Error};

    use super::super::Wish;
    use super::super::testing::{Window, two};
    use super::*;
    use crate::home::layout::Change;
    use crate::ui::Page;

    #[test]
    fn buttons_and_tiles_do_what_they_say() {
        let mut window = Window::new(HomeView::Accounts, two());
        window.click("Disconnect");
        assert!(matches!(&window.changes()[..],
            [Call::Set { id, connected: Some(false), exit_node: None }] if id == "a1"));
        // A failure stays next to its account, with its reason.
        let failed = Error { reason_code: String::new(), code: "failed".into(), message: "it is refused".into() };
        window.fake.answers.lock().unwrap().push(Err(failed));
        window.click("Connect");
        let line = "“Beta” could not be changed";
        assert!(window.shows(line) && !window.shows("it is refused"));
        window.click(line);
        assert!(window.shows("it is refused") && window.shows("This did not work.") && window.shows(line));
        assert_eq!(window.calls(), 2);

        let tile = cell_id(window.root(), List::Account, "devices", "a2");
        let pos = window.rect(tile).center();
        window.click_at(pos);
        assert_eq!((window.page, window.account.as_deref()), (Page::Devices, Some("a2")));
        window.page = Page::Home;
        let tile = cell_id(window.root(), List::Account, "proxy", "a1");
        let side = window.rect(tile.with("side")).center();
        window.click_at(side);
        assert_eq!((window.page, window.copied.as_deref()), (Page::Home, Some("127.0.0.1:1055")));
        // With the keyboard too.
        window.focus(tile);
        window.key(Key::Enter, Modifiers::NONE);
        assert_eq!((window.page, window.account.as_deref()), (Page::Apps, Some("a1")));
        assert_eq!((window.calls(), window.saved()), (2, Value::Null));
    }

    #[test]
    fn some_tiles_need_another_page_to_do_something() {
        let mut window = Window::new(HomeView::One, two());
        let pos = window.rect(window.id(List::One, "kill")).center();
        window.click_at(pos);
        assert_eq!((window.page, window.account.as_deref()), (Page::Settings, Some("a1")));
        assert_eq!(window.screen.wish.take(), Some(Wish::FindSetting("protection-kill-switch")));
        window.page = Page::Home;
        let add = Change::Add(List::One, "add".into());
        window.screen.general.change_home(HomeView::One, &["a1", "a2"], &add).unwrap();
        let pos = window.rect(window.id(List::One, "add")).center();
        window.click_at(pos);
        assert_eq!((window.page, window.screen.wish.take()), (Page::Accounts, Some(Wish::AddAccount)));
    }

    fn add(window: &Window, view: HomeView, list: List, ids: &[&str]) {
        for id in ids {
            let add = Change::Add(list, (*id).into());
            window.screen.general.change_home(view, &["a1", "a2"], &add).unwrap();
        }
    }

    /// Those for experimental features follow their switches. Nothing is
    /// asked for a tile that is not there, and no tile does anything else.
    #[test]
    fn tiles_open_pages_and_ask_nothing_without_need() {
        use crate::experimental::{Feature, Switches, publish};
        use crate::screens::goto::Goto;

        let mut window = Window::new(HomeView::One, two());
        add(&window, HomeView::One, List::One, &["drive", "lock", "scan", "managed"]);
        window.settle();
        assert_eq!(window.calls(), 0);
        let of_a1 = || Some("a1".to_owned());
        for (id, page, wish) in [
            ("drive", Page::Files, Wish::Go(Goto::Drive, of_a1())),
            ("lock", Page::Settings, Wish::FindSetting("lock-state")),
            ("scan", Page::Accounts, Wish::Go(Goto::Scan, None)),
        ] {
            window.page = Page::Home;
            let pos = window.rect(window.id(List::One, id)).center();
            window.click_at(pos);
            assert_eq!((window.page, window.screen.wish.take(), window.calls()), (page, Some(wish), 0), "{id}");
        }
        // Nothing is managed: it is only there for arranging, and says so.
        window.page = Page::Home;
        assert!(!window.shows("Managed devices") && !window.shows("Nothing to show now"));
        window.page = Page::HomeEdit;
        assert!(window.shows("Managed devices") && window.shows("Nothing to show now"));
        let mut paired = two();
        paired[0].remote_paired = 3;
        let mut window = Window::new(HomeView::Phone, paired);
        assert!(window.shows("Managed devices") && window.calls() == 0);

        // Both answer that nothing is set up.
        let fake = |window: &Window| {
            let tailcat = Some(tailsocks_backend::protocol::Tailcat::default());
            let snapshot = tailsocks_backend::Snapshot { seq: 1, accounts: two(), tailcat, ..Default::default() };
            window.fake.view.lock().unwrap().snapshot = std::sync::Arc::new(snapshot);
            window.fake.answers.lock().unwrap().push(Ok(serde_json::json!({"profiles": []})));
        };
        let mut window = Window::new(HomeView::One, two());
        fake(&window);
        add(&window, HomeView::One, List::One, &["tailcat", "admin"]);
        assert!(!window.shows("TailCat") && !window.shows("Admin console"), "{:?}", window.texts);
        assert!(matches!(&window.changes()[..], [Call::AdminProfiles {}]));
        assert!(window.tiles(List::One).ends_with(&["tailcat".into(), "admin".into()]), "they stay in the layout");
        let mut switches = Switches::default();
        [Feature::Tailcat, Feature::Admin].into_iter().for_each(|feature| switches.set(feature, true));
        publish(&window.ctx, switches, false);
        assert!(window.shows("TailCat") && window.shows("Admin console"));
        // What is in use, or not known, is there without its switch.
        let mut window = Window::new(HomeView::One, two());
        add(&window, HomeView::One, List::One, &["tailcat"]);
        assert!(window.shows("TailCat"), "an older layer does not say it");
    }

    #[test]
    fn there_is_no_tile_for_tun() {
        assert!(Kind::ALL.iter().all(|kind| !kind.id().contains("tun")));
        for view in HomeView::ALL {
            let mut window = Window::new(view, two());
            window.fake.capabilities.lock().unwrap().push(tailsocks_backend::protocol::TUN_PREVIEW.into());
            assert!(!window.shows("TUN"), "{view:?}");
        }
    }

    /// A window of the phone's view whose TUN service answers `tun`.
    fn with_tun(tun: Result<Value, Error>) -> Window {
        use std::sync::Arc;
        use tailsocks_backend::Fake;
        let mut window = Window::new(HomeView::Phone, two());
        let view = std::sync::Mutex::new(window.fake.view.lock().unwrap().clone());
        let answer = move |call: &Call| match call {
            Call::TunStatus {} => Some(tun.clone()),
            Call::Traffic { .. } => Some(Ok(serde_json::json!({"devices": []}))),
            _ => None,
        };
        let capabilities = std::sync::Mutex::new(vec![tailsocks_backend::protocol::TUN_PREVIEW.into()]);
        window.fake = Arc::new(Fake { view, answer: Some(Box::new(answer)), capabilities, ..Fake::default() });
        window
    }

    fn idle(hev_for: &str) -> Value {
        let hev = serde_json::json!({"enabled": !hev_for.is_empty(), "account": hev_for, "name": "Beta",
            "port": 1056, "state": if hev_for.is_empty() { "stopped" } else { "running" },
            "guard": if hev_for.is_empty() { "off" } else { "on" }});
        serde_json::json!({"service": "answers", "owner": "you", "status": {"state": "stopped", "enabled": false,
            "kill_switch": true, "on_failure": "block", "block": "off", "hev": hev}})
    }

    #[test]
    fn the_mode_switch_follows_the_tun_service() {
        let mut window = with_tun(Ok(idle("")));
        assert!(window.shows("TUN via hev") && window.shows("TUN native"));
        window.click("TUN via hev");
        let sent = window.fake.calls.lock().unwrap().clone();
        assert!(
            sent.iter().any(|call| matches!(call, Call::TunHevOn { id, lan: false } if id == "a1")),
            "the call of the TUN page, for the chosen account"
        );
        // Another account holds it: this one says so and changes nothing.
        let mut window = with_tun(Ok(idle("a2")));
        assert!(window.shows("TUN via hev is on for Beta"));
        window.click("TUN native");
        assert!(!window.fake.calls.lock().unwrap().iter().any(|call| matches!(call, Call::TunOn {})));
        // Native TUN is asked about in the app first, as on the TUN page.
        let mut window = with_tun(Ok(idle("")));
        window.click("TUN native");
        assert!(window.shows("Turn TUN on for the whole computer?"));
        assert!(!window.fake.calls.lock().unwrap().iter().any(|call| matches!(call, Call::TunOn {})));
    }

    #[test]
    fn an_unknown_tun_selects_no_mode() {
        let error = Error { code: "timeout".into(), message: "no answer".into(), reason_code: String::new() };
        let mut window = with_tun(Err(error));
        assert!(window.shows("The state of TUN is not known now"));
        // Nothing can be clicked into a made-up state.
        window.click("TUN native");
        assert!(!window.shows("Turn TUN on for the whole computer?"));
    }

    fn with_exit_nodes() -> Vec<tailsocks_backend::Account> {
        use tailsocks_backend::Node;
        let node = |id: &str, exit| Node {
            id: id.into(),
            name: format!("{id}.ts.example"),
            online: true,
            exit_node_option: exit,
            ..Node::default()
        };
        let mut accounts = two();
        accounts[0].node = Some(node("self", false));
        accounts[0].peers = vec![node("berlin", true), node("phone", false)];
        accounts[0].exit_node = "berlin".into();
        accounts
    }

    /// The test of the network measures only after a click on its button, and
    /// the tile then says what was found.
    #[test]
    fn the_network_test_measures_once_after_a_click() {
        let mut window = Window::new(HomeView::Phone, with_exit_nodes());
        window.settle();
        assert!(window.shows("Not measured yet"));
        assert!(window.fake.calls.lock().unwrap().iter().all(|call| !matches!(call, Call::Netcheck { .. })));
        let answer =
            serde_json::json!({"status": "done", "at": crate::screens::device::now(), "udp": true, "relays": []});
        window.fake.answers.lock().unwrap().push(Ok(answer));
        let side = window.rect(window.id(List::Phone, "netcheck").with("side")).center();
        window.click_at(side);
        assert!(window.shows("UDP works"), "{:?}", window.texts);
        assert!(matches!(&window.changes()[..], [Call::Netcheck { id }] if id == "a1"));
        assert_eq!(window.page, Page::Home);
    }

    #[test]
    fn the_quick_menu_selects_an_exit_node_like_its_page() {
        let mut window = Window::new(HomeView::One, with_exit_nodes());
        let side = window.rect(window.id(List::One, "exit").with("side")).center();
        window.click_at(side);
        assert!(window.shows("All exit nodes…"), "{:?}", window.texts);
        window.click("No exit node");
        assert!(matches!(&window.changes()[..],
            [Call::Set { id, connected: None, exit_node: Some(node) }] if id == "a1" && node.is_empty()));
        assert_eq!(window.page, Page::Home);
    }

    /// Questions are asked only for tiles that can be seen, and not while the
    /// tiles are arranged.
    #[test]
    fn tiles_ask_only_while_they_can_be_seen() {
        let questions = |window: &Window| {
            window.fake.calls.lock().unwrap().iter().filter(|call| super::super::testing::is_question(call)).count()
        };
        let mut window = Window { page: Page::HomeEdit, ..Window::new(HomeView::Phone, with_exit_nodes()) };
        window.settle();
        assert!(questions(&window) > 0, "arranging shows the same page");
        window.page = Page::Home;
        window.settle();
        assert!(questions(&window) > 0, "CONTROL");
        let mut window = Window::new(HomeView::Phone, with_exit_nodes());
        window.fake.view.lock().unwrap().link = tailsocks_backend::Link::Connecting;
        window.settle();
        assert_eq!(questions(&window), 0, "without the layer");
    }
}
