//! How the user arranges the tiles: with the mouse, the keyboard and menus.

use eframe::egui::style::ScrollAnimation;
use eframe::egui::{
    CornerRadius, DragAndDrop, Id, Key, LayerId, Modifiers, Order, Rangef, Rect, Response, Stroke, StrokeKind,
    TextStyle, Ui, Vec2, pos2, vec2,
};

use super::grid::Cell;
use super::{Act, Dialog, Draw, SMALL, menu_item};
use crate::design::{Icon, parts};
use crate::home::layout::{self, Change, Direction, List, Placed};

/// A tile that is being dragged.
pub(super) struct Dragged {
    pub(super) list: List,
    pub(super) id: String,
    pub(super) title: String,
}

/// How near to the edge of the page a dragged tile makes it scroll.
const EDGE: f32 = 48.0;
/// In points per second, at the edge itself and behind it.
const FASTEST: f32 = 900.0;

/// How fast the page moves down, or up if it is negative. `page` is what can
/// be seen of it.
fn edge_speed(y: f32, page: Rangef) -> f32 {
    let edge = EDGE.min(page.span() / 4.0);
    if edge <= 0.0 {
        return 0.0;
    }
    let near = |distance: f32| ((edge - distance) / edge).clamp(0.0, 1.0) * FASTEST;
    near(y - page.min) - near(page.max - y)
}

impl Draw<'_> {
    /// Takes a dragged tile. Returns whether one is over this one.
    pub(super) fn take_dropped(&mut self, response: &Response, list: List, id: &str) -> bool {
        let Some(dragged) = response.dnd_hover_payload::<Dragged>().filter(|d| d.list == list && d.id != id) else {
            return false;
        };
        if response.dnd_release_payload::<Dragged>().is_some() {
            self.acts.push(Act::Change(Change::Move(list, dragged.id.clone(), id.to_owned())));
        }
        true
    }

    /// Follows the pointer. The other tiles wait until it is dropped. At the
    /// edge of the page it scrolls.
    pub(super) fn dragged(&self, ui: &Ui) {
        let ctx = ui.ctx();
        let Some(dragged) = DragAndDrop::payload::<Dragged>(ctx) else { return };
        let Some(pos) = ctx.pointer_interact_pos() else { return };
        let speed = edge_speed(pos.y, ui.clip_rect().y_range());
        if speed != 0.0 {
            let delta = vec2(0.0, speed * ui.input(|i| i.stable_dt).min(0.1));
            ui.scroll_with_delta_animation(delta, ScrollAnimation::none());
            ctx.request_repaint(); // also while the pointer rests
        }
        let painter = ctx.layer_painter(LayerId::new(Order::Tooltip, self.root.with("dragged")));
        let font = TextStyle::Body.resolve(&ctx.global_style());
        let galley = painter.layout_no_wrap(dragged.title.clone(), font, self.t.text);
        let rect = Rect::from_min_size(pos + vec2(12.0, 12.0), galley.size() + vec2(16.0, 10.0));
        let line = Stroke::new(1.0, self.t.stroke);
        painter.rect(rect, CornerRadius::same(self.t.radius), self.t.card, line, StrokeKind::Inside);
        painter.galley(rect.min + vec2(8.0, 5.0), galley, self.t.text);
    }

    /// The change that moves a tile to the place of another one.
    fn move_to(list: List, tiles: &[Placed], from: usize, to: Option<usize>) -> Option<Change> {
        let to = tiles.get(to?)?;
        Some(Change::Move(list, tiles[from].id.clone(), to.id.clone()))
    }

    /// Hides the tile. The one behind it, or else before it, gets the focus.
    fn hide(&mut self, list: List, tiles: &[Placed], cell: &Cell) {
        let n = cell.n;
        if list.fixed(tiles[n].kind) {
            return;
        }
        self.acts.push(Act::Change(Change::Hide(list, tiles[n].id.clone())));
        if let Some(next) = tiles.get(n + 1).or_else(|| tiles.get(n.checked_sub(1)?)) {
            let id = self.id(list, next, cell.owner);
            self.acts.push(Act::Reveal(id));
        }
    }

    pub(super) fn keys(
        &mut self,
        list: List,
        tiles: &[Placed],
        rows: &[Vec<usize>],
        cell: &Cell,
        keys: &[(Key, Modifiers)],
    ) {
        let tile = &tiles[cell.n];
        for (key, with) in keys {
            let direction = match key {
                Key::ArrowLeft => Direction::Left,
                Key::ArrowRight => Direction::Right,
                Key::ArrowUp => Direction::Up,
                Key::ArrowDown => Direction::Down,
                Key::Enter if !with.any() && !list.always_wide(tile.kind) => {
                    self.acts.push(Act::Change(Change::Resize(list, tile.id.clone())));
                    continue;
                }
                Key::Delete | Key::Backspace if !with.any() => {
                    self.hide(list, tiles, cell);
                    continue;
                }
                _ => continue,
            };
            let to = layout::neighbour(rows, cell.n, direction);
            if with.alt {
                if let Some(change) = Self::move_to(list, tiles, cell.n, to) {
                    self.acts.push(Act::Change(change));
                    self.acts.push(Act::Reveal(self.id(list, tile, cell.owner)));
                }
            } else if let Some(to) = to.filter(|_| !with.any()) {
                self.acts.push(Act::Reveal(self.id(list, &tiles[to], cell.owner)));
            }
        }
    }

    /// The buttons under a tile that is arranged. Returns whether its menu was
    /// asked for.
    pub(super) fn tools(&mut self, ui: &Ui, list: List, tiles: &[Placed], cell: &Cell, rect: Rect) -> bool {
        let (t, tile) = (self.t.clone(), &tiles[cell.n]);
        let id = self.id(list, tile, cell.owner);
        let title = match cell.owner.filter(|_| list == List::All) {
            Some(owner) => format!("{}, {}", cell.title, owner.name),
            None => cell.title.clone(),
        };
        let place = |n: f32| {
            let min = pos2(rect.right() - 4.0 - (n + 1.0) * SMALL, rect.bottom() - SMALL - 3.0);
            Rect::from_min_size(min, Vec2::splat(SMALL))
        };
        let grip = Rect::from_min_size(pos2(rect.left() + 8.0, place(0.0).top() + 6.0), Vec2::splat(16.0));
        Icon::Grip.paint(ui.painter(), grip, t.weak);

        let more = self.named("home-tile-more", &title);
        let more = parts::icon_button_at(ui, &t, place(0.0), id.with("more"), (Icon::More, &more), true).clicked();
        let fixed = list.fixed(tile.kind);
        let (icon, text) = if fixed { (Icon::Lock, "home-tile-fixed") } else { (Icon::Minus, "home-tile-hide") };
        let name = self.named(text, &title);
        if parts::icon_button_at(ui, &t, place(1.0), id.with("hide"), (icon, &name), !fixed).clicked() {
            self.hide(list, tiles, cell);
        }
        if !list.always_wide(tile.kind) {
            let (icon, text) =
                if tile.wide { (Icon::Narrow, "home-tile-narrow") } else { (Icon::Widen, "home-tile-widen") };
            let name = self.named(text, &title);
            if parts::icon_button_at(ui, &t, place(2.0), id.with("size"), (icon, &name), true).clicked() {
                self.acts.push(Act::Change(Change::Resize(list, tile.id.clone())));
            }
        }
        more
    }

    pub(super) fn tile_menu(&mut self, ui: &mut Ui, list: List, tiles: &[Placed], cell: &Cell, id: Id) {
        let (n, tile) = (cell.n, &tiles[cell.n]);
        let before = self.acts.len();
        if self.editing {
            for (text, to) in [("home-menu-earlier", n.checked_sub(1)), ("home-menu-later", Some(n + 1))] {
                let change = Self::move_to(list, tiles, n, to);
                if menu_item(ui, self.text(text), change.is_some()) {
                    self.acts.extend(change.map(Act::Change));
                }
            }
        } else if menu_item(ui, self.text("home-open"), true) {
            self.acts.push(Act::Do(cell.content.open.clone()));
            return;
        }
        ui.separator();
        if !list.always_wide(tile.kind) {
            let text = if tile.wide { "home-menu-narrow" } else { "home-menu-widen" };
            if menu_item(ui, self.text(text), true) {
                self.acts.push(Act::Change(Change::Resize(list, tile.id.clone())));
            }
        }
        let fixed = list.fixed(tile.kind);
        let text = if fixed { "home-menu-fixed" } else { "home-menu-hide" };
        if menu_item(ui, self.text(text), !fixed) {
            self.hide(list, tiles, cell);
            return; // the focus goes to another one
        }
        ui.separator();
        if self.editing {
            for (text, dialog) in [("home-add-tile", Dialog::Add), ("home-reset", Dialog::Reset)] {
                if menu_item(ui, self.text(text), true) {
                    self.acts.push(Act::Ask(dialog));
                    return;
                }
            }
        } else if menu_item(ui, self.text("home-edit"), true) {
            self.acts.push(Act::Edit);
            return;
        }
        if self.acts.len() > before {
            self.acts.push(Act::Reveal(id));
        }
    }
}

#[cfg(test)]
mod tests {
    use eframe::egui::{Event, PointerButton};
    use serde_json::Value;

    use super::super::testing::{COMMAND, Window, two};
    use super::*;
    use crate::home::layout::{HomeView, Layout};
    use crate::ui::Page;

    #[test]
    fn everything_can_be_arranged_with_the_keyboard() {
        let list = List::Account;
        let mut window = Window::editing(HomeView::Accounts);
        let [exit, devices, files] = ["exit", "devices", "files"].map(|tile| window.id(list, tile));
        window.focus(exit);
        window.key(Key::ArrowRight, Modifiers::NONE);
        assert_eq!(window.focused(), Some(devices));
        assert_eq!(window.saved(), Value::Null, "only the focus has moved");

        window.key(Key::ArrowRight, Modifiers::ALT);
        assert_eq!(window.tiles(list), ["exit", "files", "devices", "proxy"]);
        assert_eq!(window.focused(), Some(devices), "it stays at the tile");
        window.key(Key::Enter, Modifiers::NONE);
        let wide = |window: &Window| {
            let layout = Layout::read(&window.saved(), HomeView::Accounts);
            layout.shown(list, &["a1"]).into_iter().filter(|tile| tile.wide).map(|tile| tile.id).collect::<Vec<_>>()
        };
        assert_eq!(wide(&window), ["devices"]);
        window.key(Key::ArrowUp, Modifiers::NONE);
        assert_eq!(window.focused(), Some(exit));
        window.key(Key::Delete, Modifiers::NONE);
        assert_eq!(window.tiles(list).len(), 4, "the exit node cannot be hidden");
        window.focus(files);
        window.key(Key::Backspace, Modifiers::NONE);
        assert_eq!(window.tiles(list), ["exit", "devices", "proxy"]);
        assert_eq!(window.focused(), Some(devices), "the next one");

        window.key(Key::Z, COMMAND | Modifiers::SHIFT);
        assert_eq!(window.tiles(list).len(), 3, "this is not undo");
        window.key(Key::Z, COMMAND);
        assert_eq!(window.tiles(list), ["exit", "files", "devices", "proxy"]);
        window.key(Key::Z, COMMAND);
        assert!(wide(&window).is_empty());
        window.key(Key::Z, COMMAND);
        window.key(Key::Z, COMMAND); // there is nothing more
        assert_eq!(window.tiles(list), ["exit", "devices", "files", "proxy"]);
        window.key(Key::Escape, Modifiers::NONE);
        assert_eq!((window.page, window.calls()), (Page::Home, 0));
    }

    /// The menu opens with both keys, and can do what the other keys can.
    #[test]
    fn the_menu_can_be_used_with_the_keyboard() {
        for (key, modifiers) in [(Key::F10, Modifiers::SHIFT), (Key::Enter, Modifiers::CTRL)] {
            let mut window = Window::editing(HomeView::One);
            let files = window.id(List::One, "files");
            window.focus(files);
            window.key(key, modifiers);
            assert_eq!(window.saved(), Value::Null, "{key:?} only opens it");
            for text in ["Move earlier", "Move later", "Use the whole row", "Hide", "Add a tile…", "Reset…"] {
                assert!(window.shows(text), "{key:?}: {text}");
            }
            window.key(Key::Escape, Modifiers::NONE);
            assert!(!window.shows("Move earlier"));
            assert_eq!(window.page, Page::HomeEdit, "it only closed the menu");
            window.focus(files);
            window.key(key, modifiers);
            window.click("Move earlier");
            assert_eq!(window.tiles(List::One)[2..4], ["files", "devices"]);
        }
        // Outside of the edit mode too.
        let mut window = Window::new(HomeView::One, two());
        let files = window.id(List::One, "files");
        window.focus(files);
        window.key(Key::Enter, Modifiers::CTRL);
        assert_eq!(window.page, Page::Home, "it does not open the tile");
        window.click("Hide");
        assert!(!window.tiles(List::One).contains(&"files".to_owned()));
        window.key(Key::Z, COMMAND);
        assert!(window.tiles(List::One).contains(&"files".to_owned()));
    }

    #[test]
    fn only_the_edges_scroll_and_the_nearer_the_faster() {
        let page = Rangef::new(100.0, 500.0);
        let speed = |y| edge_speed(y, page);
        assert_eq!((speed(100.0), speed(500.0)), (FASTEST, -FASTEST));
        assert_eq!((speed(-40.0), speed(900.0)), (FASTEST, -FASTEST), "behind the edge too");
        assert_eq!((speed(100.0 + EDGE), speed(300.0), speed(500.0 - EDGE)), (0.0, 0.0, 0.0));
        assert!(speed(110.0) > speed(130.0) && speed(130.0) > 0.0);
        assert_eq!(edge_speed(120.0, Rangef::new(100.0, 140.0)), 0.0, "a small page has a middle");
        assert_eq!(edge_speed(1.0, Rangef::new(1.0, 1.0)), 0.0);
    }

    /// It does so until the pointer leaves the edge or the tile is dropped,
    /// and not without a tile.
    #[test]
    fn the_page_scrolls_while_a_tile_is_dragged_at_its_edge() {
        let mut window = Window::editing(HomeView::One);
        window.size = vec2(560.0, 420.0);
        let first = window.id(List::One, "exit");
        let top = |window: &mut Window| window.ctx.read_response(first).map(|response| response.rect.top());
        let (button, modifiers) = (PointerButton::Primary, Modifiers::NONE);
        let press = |pos, pressed| Event::PointerButton { pos, button, pressed, modifiers };
        let start = window.rect(first);
        let (from, edge) = (start.left_top() + vec2(40.0, 10.0), pos2(200.0, 419.0));
        window.frame(vec![Event::PointerMoved(edge)]);
        window.settle();
        assert_eq!(top(&mut window), Some(start.top()), "nothing is dragged");

        window.frame(vec![Event::PointerMoved(from)]);
        window.frame(vec![press(from, true)]);
        window.frame(vec![Event::PointerMoved(from + vec2(20.0, 20.0))]);
        window.frame(vec![Event::PointerMoved(edge)]);
        (0..5).for_each(|_| window.frame(vec![]));
        let moved = top(&mut window).expect("it is still there");
        assert!(moved < start.top() - 20.0, "{moved} of {}", start.top());
        assert!(window.next.is_zero(), "it goes on without a movement");
        window.frame(vec![Event::PointerMoved(pos2(200.0, 250.0))]);
        (0..3).for_each(|_| window.frame(vec![])); // the last step comes a frame later
        let rests = top(&mut window);
        (0..5).for_each(|_| window.frame(vec![]));
        assert_eq!(top(&mut window), rests, "in the middle it stands still");
        window.key(Key::Escape, Modifiers::NONE);
        window.frame(vec![Event::PointerMoved(edge)]);
        (0..5).for_each(|_| window.frame(vec![]));
        assert_eq!(top(&mut window), rests, "the drag has ended");
        assert_eq!(window.saved(), Value::Null);
    }

    #[test]
    fn a_tile_can_be_dragged_in_its_list() {
        let mut window = Window::editing(HomeView::Accounts);
        let drag = |window: &mut Window, from: Id, to: Id, cancel: bool| {
            let grab = |rect: Rect| rect.left_top() + vec2(40.0, 20.0);
            let (from, to) = (grab(window.rect(from)), grab(window.rect(to)));
            let (button, modifiers) = (PointerButton::Primary, Modifiers::NONE);
            let press = |pos, pressed| Event::PointerButton { pos, button, pressed, modifiers };
            window.frame(vec![Event::PointerMoved(from)]);
            window.frame(vec![press(from, true)]);
            for step in 1..=4 {
                window.frame(vec![Event::PointerMoved(from + (to - from) * (step as f32 / 4.0))]);
            }
            window.frame(vec![]);
            if cancel {
                window.key(Key::Escape, Modifiers::NONE);
            }
            window.frame(vec![press(to, false)]);
            window.settle();
        };
        let [exit, files, proxy] = ["exit", "files", "proxy"].map(|tile| window.id(List::Account, tile));
        let settings = window.id(List::Shared, "settings");
        drag(&mut window, exit, settings, false);
        assert_eq!(window.saved(), Value::Null, "that is another list");
        drag(&mut window, exit, files, true);
        assert_eq!((window.saved(), window.page), (Value::Null, Page::HomeEdit), "Escape only ends the drag");
        drag(&mut window, exit, files, false);
        assert_eq!(window.tiles(List::Account), ["devices", "files", "exit", "proxy"]);
        drag(&mut window, proxy, files, false);
        assert_eq!(window.tiles(List::Account), ["devices", "proxy", "files", "exit"]);
    }
}
