//! Draws the map, and listens to the mouse, the trackpad and the keyboard.
//! Where things are is [`super::layout`]; this only reads it. The places are
//! worked out when the devices, the size or the level of the zoom change, and
//! never because a frame is drawn. Nothing moves by itself, so nothing asks for
//! another frame.

use eframe::egui::text::LayoutJob;
use eframe::egui::{
    CornerRadius, Id, Painter, Pos2, Rect, Response, Role, Sense, Shape, Stroke, StrokeKind, TextStyle, Ui, Vec2,
    WidgetInfo, pos2, vec2,
};
use tailsocks_backend::Account;

use super::labels::{self, Label};
use super::layout::{self, Frame, Placed, RINGS, Spot, View};
use super::link;
use super::marks::{self, Mark};
use super::model::{Plan, Ring};
use super::routes;
use super::sections::{self, Section};
use crate::design::{OsIcon, Tokens, motion, parts};
use crate::screens::map_input::{self, Op};
use crate::screens::{nodes, page};
use crate::ui::Cx;

/// Half the side of what can be clicked on a device.
const HIT: f32 = 12.0;
/// The room of a map is between these. The page does not scroll over it.
const LEAST_HEIGHT: f32 = 220.0;
const MOST_HEIGHT: f32 = 820.0;
/// The widest a name is drawn, in points.
const NAME_W: f32 = 120.0;

/// What was clicked.
#[derive(Clone, Copy, Debug, PartialEq)]
pub enum Click {
    /// A number in [`Plan::devs`].
    Device(usize),
    /// A group with devices that have no room. It leads to a list of them.
    Group(Ring),
    /// A relay, or devices that have no room, in the picture of the routes. It
    /// leads to the list of this ring, with each relay by itself.
    Section(Ring),
    /// This device.
    This,
    /// The empty ground of the map.
    Ground,
}

/// What a frame needs to be drawn.
pub struct Scene<'a> {
    pub account: &'a Account,
    pub plan: &'a Plan,
    /// For the picture of the routes instead of the rings.
    pub sections: Option<&'a [Section]>,
    /// What a screen reader says about the map as a whole.
    pub name: String,
    /// The device that is chosen, a number in [`Plan::devs`].
    pub selected: Option<usize>,
    /// This device is the one that is chosen.
    pub this_selected: bool,
}

#[derive(Default)]
pub struct Canvas {
    /// `None` shows all of the map, whatever the size of the window is.
    view: Option<View>,
    placed: Vec<Placed>,
    /// How far out each ring is, see [`layout::slots`].
    slots: [f32; RINGS],
    /// What `placed` is about: the version of the devices, the size, the level.
    key: Option<(u64, i32, i32, u32)>,
    /// And whether it is the picture of the routes.
    routes: bool,
    frame: Option<Frame>,
    version: u64,
    /// The widget that has the keyboard focus, for a test to press keys on.
    #[cfg(test)]
    id: Option<eframe::egui::Id>,
}

impl Canvas {
    #[cfg(test)]
    pub fn id(&self) -> Option<eframe::egui::Id> {
        self.id
    }

    /// The devices, or their rings, are not the same.
    pub fn changed(&mut self) {
        self.version += 1;
    }

    pub fn home(&mut self) {
        self.view = None;
    }

    /// Zooms into the middle of the window, for the buttons.
    pub fn zoom(&mut self, factor: f32) {
        if let Some(frame) = self.frame {
            let view = self.view.unwrap_or_else(|| frame.home());
            self.view = Some(frame.zoom(view, (frame.w / 2.0, frame.h / 2.0), factor));
        }
    }

    #[cfg(test)]
    pub fn scale(&self) -> Option<f32> {
        self.view.map(|v| v.scale)
    }

    /// Its width and height.
    #[cfg(test)]
    pub fn size(&self) -> Option<(i32, i32)> {
        self.key.map(|key| (key.1, key.2))
    }

    #[cfg(test)]
    pub fn drawn(&self) -> usize {
        self.placed.len()
    }

    /// The groups that are drawn: their ring, and how many devices each holds.
    #[cfg(test)]
    pub fn groups(&self) -> Vec<(usize, usize)> {
        let group = |p: &Placed| match p.spot {
            Spot::Group { ring, count } => Some((ring, count)),
            _ => None,
        };
        self.placed.iter().filter_map(group).collect()
    }

    pub fn show(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, scene: &Scene) -> Option<Click> {
        let height = page::rest(ui, LEAST_HEIGHT).min(MOST_HEIGHT);
        let (rect, _) = ui.allocate_exact_size(vec2(ui.available_width(), height), Sense::hover());
        let base = ui.make_persistent_id(("tailnet map", &scene.account.id));
        let bg = ui.interact(rect, base, Sense::click_and_drag());
        #[cfg(test)]
        {
            self.id = Some(base);
        }
        bg.widget_info(|| WidgetInfo::labeled(Role::Group, true, &scene.name));

        // The frame, and with it the places, change with the size of the
        // window, the devices and the level of the zoom, and nothing else.
        let size = (rect.width().round() as i32, rect.height().round() as i32);
        if self.key.is_none_or(|k| (k.1, k.2) != size) {
            self.frame = Some(Frame::new(rect.width(), rect.height()));
        }
        let frame = self.frame.unwrap_or_else(|| Frame::new(rect.width(), rect.height()));
        let view = self.view.map_or_else(|| frame.home(), |view| frame.clamp(view));
        let view = self.listen(ui, &bg, rect, frame, view);
        self.view = if view == frame.home() { None } else { Some(view) };
        let level = layout::level(view.scale);
        let key = (self.version, size.0, size.1, level);
        if self.key != Some(key) || self.routes != scene.sections.is_some() {
            self.slots = layout::slots(&frame.geometry, scene.plan.rings.each_ref().map(Vec::len));
            self.placed = match scene.sections {
                Some(all) => routes::place(&frame.geometry, level, &sections::layout(all)),
                None => layout::place(&frame.geometry, level, &scene.plan.rings),
            };
            (self.key, self.routes) = (Some(key), scene.sections.is_some());
        }

        let painter = ui.painter_at(rect);
        let origin = rect.min.to_vec2();
        let at = |(x, y): (f32, f32)| {
            let (x, y) = frame.to_screen(view, (x, y));
            pos2(x, y) + origin
        };
        painter.rect(rect, CornerRadius::same(t.card_radius), t.inner, Stroke::new(1.0, t.stroke), StrokeKind::Inside);
        let rings = if self.routes { 0 } else { RINGS };
        for ring in (0..rings).filter(|ring| !scene.plan.rings[*ring].is_empty()) {
            let points: Vec<Pos2> =
                layout::outline(&frame.geometry, self.slots[ring], 128).into_iter().map(at).collect();
            painter.add(Shape::closed_line(points, Stroke::new(1.0, t.stroke)));
        }

        let center = at(frame.geometry.center());
        let all = scene.sections.unwrap_or_default();
        // Where the line to a device begins that is after a relay. The relay
        // is right before its devices.
        let mut hub = center;
        for placed in &self.placed {
            let (end, color) = (at((placed.x, placed.y)), |ring: Ring| t.tone(ring.tone()).gamma_multiply(0.6));
            match placed.spot {
                Spot::Hub(n) => {
                    link::paint(&painter, (center, end), color(all[n].ring), all[n].total(scene.plan));
                    hub = end;
                }
                Spot::Device(n) if matches!(scene.plan.devs[n].ring, Ring::Direct | Ring::Relay) => {
                    let dev = &scene.plan.devs[n];
                    let start = if self.routes && dev.hub.is_some() { hub } else { center };
                    link::paint(&painter, (start, end), color(dev.ring), dev.flow.total());
                }
                Spot::More { section: Some(n), .. } if all[n].hub.is_some() => {
                    painter.line_segment([hub, end], Stroke::new(1.0, t.stroke));
                }
                _ => {}
            }
        }
        let mut hovered: Option<Pos2> = None;
        let mut clicked = None;
        let account = scene.account;
        let domain = nodes::domain(account);
        let inside = rect.shrink(2.0);
        // Names are drawn after all the dots, where there is room for them.
        let mut names: Vec<(Pos2, String, bool)> = Vec::new();
        let mut dots: Vec<Rect> = Vec::new();
        let ctx = ui.ctx().clone();

        // This device.
        let this_os = account.node.as_ref().map_or(OsIcon::Generic, nodes::os_icon);
        let this =
            ui.interact(Rect::from_center_size(center, Vec2::splat(2.0 * HIT)), base.with("this"), Sense::click());
        let this_name = cx.t("tmap-this");
        this.widget_info(|| WidgetInfo::labeled(Role::Button, true, &this_name));
        marks::paint_this(&painter, t, center, (1.0, this_os));
        let this_on = motion::toggle(&ctx, base.with("this"), scene.this_selected);
        marks::paint_selected(&painter, t, center, (marks::SELECTED_THIS, this_on));
        if this.has_focus() {
            parts::focus_ring(&painter, t, Rect::from_center_size(center, Vec2::splat(2.0 * HIT)), t.radius);
        }
        dots.push(Rect::from_center_size(center, Vec2::splat(46.0)));
        names.push((center + vec2(0.0, 6.0), this_name.clone(), true));
        if this.clicked() {
            clicked = Some(Click::This);
        }

        let visible = rect.expand(2.0 * HIT);
        for placed in &self.placed {
            let pos = at((placed.x, placed.y));
            if !visible.contains(pos) {
                continue;
            }
            match placed.spot {
                Spot::Device(n) => {
                    let dev = &scene.plan.devs[n];
                    let node = &account.peers[dev.index];
                    let name = nodes::short_name(node, domain);
                    let ring = cx.t(scene.plan.ring_title(dev.ring));
                    let id = base.with(("device", &node.id));
                    let hit = ui.interact(Rect::from_center_size(pos, Vec2::splat(2.0 * HIT)), id, Sense::click());
                    let heard = cx.i18n.tf("tmap-node-name", &[("name", name.into()), ("ring", ring.as_str().into())]);
                    let heard = [Some(heard), link::speed(cx, dev.flow)].into_iter().flatten().collect::<Vec<_>>();
                    let heard = heard.join(", ");
                    hit.widget_info(|| WidgetInfo::labeled(Role::Button, true, &heard));
                    let (grow, chosen) = (motion::hover(&ctx, id, hit.hovered()), scene.selected == Some(n));
                    marks::paint(&painter, t, marks::mark_of(scene.plan, dev), pos, (grow, Some(nodes::os_icon(node))));
                    marks::paint_badges(&painter, t, marks::badges_of(dev), pos);
                    marks::paint_selected(&painter, t, pos, (marks::SELECTED, motion::toggle(&ctx, id, chosen)));
                    if hit.hovered() || hit.has_focus() {
                        hovered = Some(pos);
                    }
                    if hit.has_focus() {
                        parts::focus_ring(&painter, t, Rect::from_center_size(pos, Vec2::splat(2.0 * HIT)), t.radius);
                    }
                    dots.push(Rect::from_center_size(pos, Vec2::splat(2.0 * marks::EXTENT)));
                    let wanted = hit.hovered() || hit.has_focus() || chosen || dev.used;
                    names.push((pos, name.to_owned(), wanted));
                    if hit.clicked() {
                        clicked = Some(Click::Device(n));
                    }
                    hit.on_hover_ui(|ui| {
                        let mut text = nodes::tooltip(node);
                        if let Some(hub) = &dev.hub {
                            let relay = cx.i18n.tf(hub.title(), &[("name", hub.name().into())]);
                            text = format!("{text}\n{relay}");
                        }
                        if matches!(dev.ring, Ring::Direct | Ring::Relay) {
                            text = format!("{text}\n{}", link::details(cx, dev.flow, scene.plan.time));
                        }
                        ui.label(text);
                    });
                }
                Spot::Group { ring, count } => {
                    let (ring_kind, id) = (Ring::ALL[ring], base.with(("group", ring)));
                    if more(ui, &painter, t, cx, (id, pos), ring_kind, count, &cx.t(ring_kind.title())) {
                        clicked = Some(Click::Group(ring_kind));
                    }
                }
                Spot::More { section, count } => {
                    let found = section.and_then(|n| all.get(n));
                    let ring = found.map_or(Ring::Relay, |section| section.ring);
                    let name = match (found, found.and_then(|section| section.hub.as_ref())) {
                        (_, Some(hub)) => cx.i18n.tf(hub.title(), &[("name", hub.name().into())]),
                        (Some(section), None) => cx.t(section.ring.title()),
                        (None, None) => cx.t("tmap-hub-others"),
                    };
                    if more(ui, &painter, t, cx, (base.with(("more", section)), pos), ring, count, &name) {
                        clicked = Some(Click::Section(ring));
                    }
                }
                Spot::Hub(n) => {
                    let Some(Section { hub: Some(hub), devs, ring }) = all.get(n) else { continue };
                    let (place, name) = (Rect::from_center_size(pos, Vec2::splat(2.0 * HIT)), hub.name());
                    let hit = ui.interact(place, base.with(("hub", hub)), Sense::click());
                    let title = cx.i18n.tf(hub.title(), &[("name", name.as_str().into())]);
                    let heard = [("title", title.into()), ("count", devs.len().into())];
                    let heard = cx.i18n.tf("tmap-hub-heard", &heard);
                    hit.widget_info(|| WidgetInfo::labeled(Role::Button, true, &heard));
                    painter.rect_filled(place.shrink(2.0), CornerRadius::same(4), t.inner);
                    let line = Stroke::new(2.0, t.tone(ring.tone()));
                    painter.rect_stroke(place.shrink(2.0), CornerRadius::same(4), line, StrokeKind::Inside);
                    marks::paint(&painter, t, Mark::of(*ring, true), pos, (0.0, None));
                    if hit.has_focus() {
                        parts::focus_ring(&painter, t, place, t.radius);
                    }
                    dots.push(place);
                    names.push((pos, name.clone(), true));
                    if hit.clicked() {
                        clicked = Some(Click::Section(*ring));
                    }
                    hit.on_hover_text(heard);
                }
            }
        }
        if let Some(to) = hovered.filter(|_| !self.routes) {
            painter.line_segment([center, to], Stroke::new(1.0, t.weak));
        }
        draw_names(ui, &painter, t, &names, &dots, inside);
        if clicked.is_none() && bg.clicked() {
            clicked = Some(Click::Ground);
        }
        clicked
    }

    /// Moves and zooms for what the user does, and returns the new view.
    fn listen(&mut self, ui: &mut Ui, bg: &Response, rect: Rect, frame: Frame, mut view: View) -> View {
        for op in map_input::read(ui, bg, rect) {
            view = match op {
                Op::Pan(d) => frame.pan(view, (d.x, d.y)),
                Op::Zoom { factor, at } => frame.zoom(view, (at.x, at.y), factor),
                Op::Home => frame.home(),
            };
        }
        view
    }
}

/// A number of devices that have no room. Says whether it was clicked.
#[allow(clippy::too_many_arguments)]
fn more(
    ui: &Ui,
    painter: &Painter,
    t: &Tokens,
    cx: &Cx,
    (id, pos): (Id, Pos2),
    ring: Ring,
    count: usize,
    name: &str,
) -> bool {
    let text = cx.i18n.tf("tmap-group-more", &[("count", count.into())]);
    let galley = painter.layout_no_wrap(text, TextStyle::Small.resolve(ui.style()), t.text);
    let pill = Rect::from_center_size(pos, galley.size() + vec2(14.0, 8.0));
    let hit = ui.interact(pill.expand(2.0), id, Sense::click());
    let heard = cx.i18n.tf("tmap-group-name", &[("count", count.into()), ("ring", name.into())]);
    hit.widget_info(|| WidgetInfo::labeled(Role::Button, true, &heard));
    let fill = if hit.hovered() { t.hover } else { t.card };
    let line = Stroke::new(1.5, t.tone(ring.tone()));
    painter.rect(pill, CornerRadius::same(t.radius), fill, line, StrokeKind::Inside);
    painter.galley(pill.center() - galley.size() / 2.0, galley, t.text);
    if hit.has_focus() {
        parts::focus_ring(painter, t, pill.expand(2.0), t.radius);
    }
    let clicked = hit.clicked();
    hit.on_hover_text(heard);
    clicked
}

/// The names under their dots, as many as have room. A name is (the middle of
/// its dot, its text, whether it is wanted whatever it touches).
fn draw_names(ui: &Ui, painter: &Painter, t: &Tokens, names: &[(Pos2, String, bool)], dots: &[Rect], inside: Rect) {
    let font = TextStyle::Small.resolve(ui.style());
    let made: Vec<_> = names
        .iter()
        .map(|(at, text, _)| {
            let job = LayoutJob::simple_singleline(text.clone(), font.clone(), t.text);
            let galley = parts::lines(painter, job, NAME_W, 1);
            let size = galley.size();
            let middle = *at + vec2(0.0, 13.0 + size.y / 2.0);
            (galley, Rect::from_center_size(middle, size))
        })
        .collect();
    let all: Vec<Label> =
        made.iter().zip(names).map(|((_, rect), (.., wanted))| Label { rect: *rect, wanted: *wanted }).collect();
    let shown = labels::choose(&all, dots, inside);
    for ((galley, rect), shown) in made.into_iter().zip(shown) {
        if shown {
            painter.rect_filled(rect.expand(2.0), CornerRadius::same(3), t.inner.gamma_multiply(0.85));
            painter.galley(rect.min, galley, t.text);
        }
    }
}
