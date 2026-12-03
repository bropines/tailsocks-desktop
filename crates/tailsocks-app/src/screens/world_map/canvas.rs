//! Draws the world map: the outline of the land, and a mark for each place
//! that has exit nodes, or for several places that are too close to be clicked
//! apart. Where things are is [`super::geo`]. The marks are grouped again only
//! when the zoom, the size or the places change, never because a frame is
//! drawn. Nothing moves by itself, so nothing asks for another frame.
//!
//! The map has no animation: a click that zooms in jumps there. In the other
//! app it flies, which here would be a timer for a picture that did not ask.

use eframe::egui::{
    CornerRadius, Painter, Pos2, Rect, Role, Sense, Shape, Stroke, StrokeKind, TextStyle, Ui, Vec2, WidgetInfo, pos2,
    vec2,
};
use tailsocks_backend::Account;

use super::geo::{self, Cluster, Frame, MAX_SCALE, View};
use super::land;
use super::placement::{Place, Placement};
use crate::design::{Tokens, parts};
use crate::screens::map_input::{self, Op};
use crate::screens::{nodes, page};
use crate::ui::Cx;

/// Marks nearer than this would be one thing to click on top of another.
const MERGE: f32 = 44.0;
/// Half the side of what can be clicked on a mark.
const HIT: f32 = 14.0;
/// Kept clear around the places that the first view is made for: a mark at the
/// very edge is half a mark.
const PADDING: f32 = 40.0;
/// The closest that the first view goes: some countries across, enough coast
/// to know them by.
const HOME_SCALE: f32 = 8.0;
const LEAST_HEIGHT: f32 = 200.0;
const MOST_HEIGHT: f32 = 360.0;

/// What a frame needs to be drawn.
pub struct Scene<'a> {
    pub account: &'a Account,
    pub placement: &'a Placement,
    /// The exit node that the account uses, or empty.
    pub selected: &'a str,
    /// The keys of the places that are listed under the map.
    pub opened: &'a [String],
    /// What a screen reader says about the map as a whole.
    pub name: String,
}

#[derive(Default)]
pub struct Canvas {
    /// `None` is the first view, which follows the places.
    view: Option<View>,
    frame: Option<Frame>,
    home: Option<View>,
    clusters: Vec<Cluster>,
    /// What `clusters` is about: the version of the places, the size, the zoom.
    key: Option<(u64, i32, i32, u32)>,
    version: u64,
}

/// What a place is called: its words, or else the name of its first node.
pub fn title(account: &Account, place: &Place) -> String {
    let title = place.title();
    let first = place.nodes.first().map(|n| nodes::short_name(&account.peers[*n], nodes::domain(account)).to_owned());
    if title.is_empty() { first.unwrap_or_default() } else { title }
}

impl Canvas {
    /// The places are not the same.
    pub fn changed(&mut self) {
        self.version += 1;
    }

    pub fn home(&mut self) {
        self.view = None;
    }

    /// Zooms into the middle of the window, for the buttons.
    pub fn zoom(&mut self, factor: f32) {
        if let (Some(frame), Some(home)) = (self.frame, self.home) {
            self.view = Some(frame.zoom(self.view.unwrap_or(home), (frame.w / 2.0, frame.h / 2.0), factor));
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

    /// The numbers of places of each mark that is drawn.
    #[cfg(test)]
    pub fn marks(&self) -> Vec<Vec<usize>> {
        self.clusters.iter().map(|c| c.members.clone()).collect()
    }

    /// Says the places of the mark that was clicked, if they are to be listed.
    pub fn show(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, scene: &Scene) -> Option<Vec<usize>> {
        let height = (page::rest(ui, 0.0) * 0.55).clamp(LEAST_HEIGHT, MOST_HEIGHT);
        let (rect, _) = ui.allocate_exact_size(vec2(ui.available_width(), height), Sense::hover());
        let base = ui.make_persistent_id(("world map", &scene.account.id));
        let bg = ui.interact(rect, base, Sense::click_and_drag());
        bg.widget_info(|| WidgetInfo::labeled(Role::Group, true, &scene.name));

        let places = &scene.placement.places;
        let points: Vec<(f32, f32)> = places.iter().map(|p| (p.x, p.y)).collect();
        let size = (rect.width().round() as i32, rect.height().round() as i32);
        let resized = self.key.is_none_or(|k| (k.1, k.2) != size);
        if resized || self.home.is_none() || self.key.is_some_and(|k| k.0 != self.version) {
            let frame = if resized {
                Frame::new(rect.width(), rect.height())
            } else {
                self.frame.unwrap_or(Frame::new(1.0, 1.0))
            };
            self.frame = Some(frame);
            self.home = Some(frame.fit(&points, PADDING, HOME_SCALE));
        }
        let (frame, home) =
            (self.frame.unwrap_or(Frame::new(1.0, 1.0)), self.home.unwrap_or(View { scale: 1.0, cx: 0.5, cy: 0.2 }));
        let mut view = self.view.map_or(home, |view| frame.clamp(view));
        for op in map_input::read(ui, &bg, rect) {
            view = match op {
                Op::Pan(d) => frame.pan(view, (d.x, d.y)),
                Op::Zoom { factor, at } => frame.zoom(view, (at.x, at.y), factor),
                Op::Home => home,
            };
        }
        self.view = if view == home { None } else { Some(view) };
        let key = (self.version, size.0, size.1, view.scale.to_bits());
        if self.key != Some(key) {
            self.clusters = geo::cluster(&points, MERGE / (frame.w * view.scale));
            self.key = Some(key);
        }

        let painter = ui.painter_at(rect);
        let origin = rect.min.to_vec2();
        let at = |p: (f32, f32)| {
            let (x, y) = frame.screen(view, p);
            pos2(x, y) + origin
        };
        painter.rect(rect, CornerRadius::same(t.card_radius), t.inner, Stroke::new(1.0, t.stroke), StrokeKind::Inside);
        land_outline(&painter, t, frame, view, &at);

        // The mark with the exit node in use is drawn on top of its neighbours.
        let holds = |c: &Cluster| {
            c.members.iter().any(|m| places[*m].nodes.iter().any(|n| scene.account.peers[*n].id == scene.selected))
        };
        let (using, others): (Vec<&Cluster>, Vec<&Cluster>) = self.clusters.iter().partition(|c| holds(c));
        let mut clicked: Option<Vec<usize>> = None;
        let mut zoom_to: Option<View> = None;
        let inside = rect.expand(2.0 * HIT);
        for cluster in others.into_iter().chain(using) {
            let pos = at((cluster.x, cluster.y));
            if !inside.contains(pos) {
                continue;
            }
            let (selected, listed) =
                (holds(cluster), cluster.members.iter().all(|m| scene.opened.contains(&places[*m].key)));
            let nodes_in: usize = cluster.members.iter().map(|m| places[*m].nodes.len()).sum();
            let first = &places[cluster.members[0]];
            let id = base.with(("mark", &first.key, cluster.members.len()));
            let heard = match cluster.members.as_slice() {
                [one] => cx.i18n.tf(
                    "wmap-marker",
                    &[("place", title(scene.account, &places[*one]).into()), ("count", nodes_in.into())],
                ),
                _ => cx.i18n.tf("wmap-area", &[("count", nodes_in.into())]),
            };
            let rect = if cluster.members.len() == 1 {
                paint_dot(&painter, t, pos, nodes_in, (selected, listed));
                Rect::from_center_size(pos, Vec2::splat(2.0 * HIT))
            } else {
                paint_number(ui, &painter, t, pos, nodes_in, (selected, listed))
            };
            let hit = ui.interact(rect, id, Sense::click());
            hit.widget_info(|| WidgetInfo::labeled(Role::Button, true, &heard));
            if hit.has_focus() {
                parts::focus_ring(&painter, t, rect.expand(2.0), t.radius);
            }
            if hit.clicked() {
                // Places that zooming in can part are parted by that. Places
                // that are one spot, such as two providers' cities of the same
                // name, are listed, because no zoom would part them.
                let spots: Vec<(f32, f32)> = cluster.members.iter().map(|m| (places[*m].x, places[*m].y)).collect();
                let parts = cluster.members.len() > 1
                    && view.scale < MAX_SCALE * 0.98
                    && geo::cluster(&spots, MERGE / (frame.w * MAX_SCALE)).len() > 1;
                if parts {
                    zoom_to = Some(frame.fit(&spots, 2.0 * HIT, MAX_SCALE));
                } else {
                    clicked = Some(cluster.members.clone());
                }
            }
            hit.on_hover_text(heard);
        }
        if let Some(to) = zoom_to {
            self.view = Some(to);
            ui.ctx().request_repaint(); // the marks are grouped again for it
        }
        clicked
    }
}

/// The coast. A ring is cut to the window, because zoomed in it is far larger.
fn land_outline(painter: &Painter, t: &Tokens, frame: Frame, view: View, at: &dyn Fn((f32, f32)) -> Pos2) {
    let margin = 4.0 / (frame.w * view.scale);
    let (left, top) = frame.world(view, (0.0, 0.0));
    let (right, bottom) = frame.world(view, (frame.w, frame.h));
    let (left, top, right, bottom) = (left - margin, top - margin, right + margin, bottom + margin);
    let stroke = Stroke::new(1.0, t.weak.gamma_multiply(0.6));
    for ring in land::rings() {
        if ring.right < left || ring.left > right || ring.bottom < top || ring.top > bottom {
            continue;
        }
        let whole = ring.left >= left && ring.right <= right && ring.top >= top && ring.bottom <= bottom;
        let points = if whole { ring.points.clone() } else { geo::clip_ring(&ring.points, left, top, right, bottom) };
        if points.len() >= 3 {
            painter.add(Shape::closed_line(points.into_iter().map(at).collect(), stroke));
        }
    }
}

/// A place. The one that holds the exit node in use has a ring and a halo
/// around it, and a place that is listed has one ring: the marks differ in
/// their shape, not only in their colour.
fn paint_dot(painter: &Painter, t: &Tokens, at: Pos2, nodes: usize, (selected, listed): (bool, bool)) {
    let radius = if nodes > 1 { 6.5 } else { 5.0 };
    let color = if selected { t.accent } else { t.text };
    if selected {
        painter.circle_stroke(at, radius + 8.0, Stroke::new(1.5, t.accent));
    }
    if listed {
        painter.circle_stroke(at, radius + 4.0, Stroke::new(1.5, t.text));
    }
    painter.circle_filled(at, radius + 1.0, t.inner);
    painter.circle_filled(at, radius, color);
}

/// Places that are too close to be clicked apart: a pill with the number of
/// their exit nodes. Says where it is, for what can be clicked.
fn paint_number(
    ui: &Ui,
    painter: &Painter,
    t: &Tokens,
    at: Pos2,
    nodes: usize,
    (selected, listed): (bool, bool),
) -> Rect {
    let galley = painter.layout_no_wrap(
        nodes.to_string(),
        TextStyle::Small.resolve(ui.style()),
        if selected { t.on_accent } else { t.text },
    );
    let size = (galley.size() + vec2(14.0, 8.0)).max(Vec2::splat(2.0 * HIT - 4.0));
    let pill = Rect::from_center_size(at, size);
    let fill = if selected { t.accent } else { t.card };
    let line = if listed { Stroke::new(2.0, t.text) } else { Stroke::new(1.0, t.stroke) };
    painter.rect(pill, CornerRadius::same(u8::MAX), fill, line, StrokeKind::Outside);
    painter.galley(pill.center() - galley.size() / 2.0, galley, t.text);
    pill.expand(2.0)
}
