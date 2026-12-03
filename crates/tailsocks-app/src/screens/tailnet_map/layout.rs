//! Where the tailnet map puts things, as numbers only: no drawing, no egui.
//! Everything is a plain function of its arguments, so it is the same on every
//! computer and in every frame, and the tests can look at any size.
//!
//! This device is in the middle. The other devices stand on four ellipses
//! around it, one for each [`super::model::Ring`], the same four whatever the
//! devices are: a ring that has nobody is empty and does not move the others.
//! On a ring the devices are the same distance apart along the curve, in the
//! order of their names. A ring has only as much room as keeps two names from
//! touching; the devices that do not fit are one group, "+120", at its end.
//!
//! The map has a "level", which grows with the zoom: a larger level is a larger
//! map with more room on each ring, so zooming in splits the groups. A level
//! is a whole number, so the places only change at the steps of the zoom.
//!
//! Lengths are "base units": the map at level 1. A level only changes how many
//! devices are on a ring, never where a ring is.

use std::f32::consts::{FRAC_PI_2, TAU};

pub const RINGS: usize = 4;
/// How far apart two devices are at least along a ring, in units of their
/// level. Where the ring bends hard they may be closer: see [`spaced`].
pub const SLOT: f32 = 96.0;
/// The box that a device takes with its name under it.
pub const LABEL_W: f32 = 72.0;
pub const LABEL_H: f32 = 44.0;
const FIRST_RING: f32 = 100.0;
/// Between two rings, along the short side. A device on one ring is never
/// nearer to one on the next ring than this, so their boxes cannot meet: it is
/// longer than the diagonal of a box.
const RING_GAP: f32 = 86.0;
const MARGIN_X: f32 = 44.0;
const MARGIN_TOP: f32 = 28.0;
const MARGIN_BOTTOM: f32 = 60.0;
const MAX_ASPECT: f32 = 2.2;
pub const MAX_LEVEL: u32 = 8;
/// Pixels for each unit of a level, at the least, for names to be readable.
pub const READABLE: f32 = 0.8;
/// How finely an ellipse is walked to measure it.
const STEPS: usize = 720;

/// The map at level 1: its size and the radii of its outer ring. Its shape
/// follows that of the window, so that the long side is used.
#[derive(Clone, Copy, Debug, PartialEq)]
pub struct Geometry {
    pub width: f32,
    pub height: f32,
    rx: f32,
    ry: f32,
}

impl Geometry {
    /// `aspect` is the width of the window divided by its height.
    pub fn new(aspect: f32) -> Geometry {
        let ry = FIRST_RING + (RINGS as f32 - 1.0) * RING_GAP;
        let height = 2.0 * ry + MARGIN_TOP + MARGIN_BOTTOM;
        let aspect = if aspect.is_finite() { aspect.clamp(1.0, MAX_ASPECT) } else { 1.0 };
        let width = height * aspect;
        Geometry { width, height, rx: (width / 2.0 - MARGIN_X).max(ry), ry }
    }

    /// Where this device is.
    pub fn center(&self) -> (f32, f32) {
        (self.width / 2.0, MARGIN_TOP + self.ry)
    }

    /// The radii of a ring, 0 being the inner one.
    pub fn ring(&self, ring: usize) -> (f32, f32) {
        self.at(ring as f32)
    }

    /// The radii of the ellipse that is `slot` gaps out from the first one.
    pub fn at(&self, slot: f32) -> (f32, f32) {
        let scale = (FIRST_RING + slot * RING_GAP) / self.ry;
        (self.rx * scale, self.ry * scale)
    }
}

/// An ellipse that is measured once and walked along its curve.
pub struct Ellipse {
    rx: f32,
    ry: f32,
    /// The length of the curve up to each step, from the top and clockwise.
    arcs: Vec<f32>,
}

impl Ellipse {
    pub fn new(rx: f32, ry: f32) -> Ellipse {
        let point = |step: usize| {
            let angle = -FRAC_PI_2 + TAU * step as f32 / STEPS as f32;
            (rx * angle.cos(), ry * angle.sin())
        };
        let mut arcs = Vec::with_capacity(STEPS + 1);
        arcs.push(0.0);
        let mut before = point(0);
        for step in 1..=STEPS {
            let now = point(step);
            arcs.push(arcs[step - 1] + (now.0 - before.0).hypot(now.1 - before.1));
            before = now;
        }
        Ellipse { rx, ry, arcs }
    }

    pub fn perimeter(&self) -> f32 {
        self.arcs[STEPS]
    }

    /// The point after this part of the way round, clockwise from the top and
    /// relative to the middle. Any number: -0.25 is the left end.
    pub fn point(&self, part: f32) -> (f32, f32) {
        let target = part.rem_euclid(1.0) * self.perimeter();
        let step = self.arcs.partition_point(|arc| *arc <= target).clamp(1, STEPS) - 1;
        let span = self.arcs[step + 1] - self.arcs[step];
        let within = if span > 0.0 { ((target - self.arcs[step]) / span).clamp(0.0, 1.0) } else { 0.0 };
        let angle = -FRAC_PI_2 + TAU * (step as f32 + within) / STEPS as f32;
        (self.rx * angle.cos(), self.ry * angle.sin())
    }

    /// `n` points the same distance apart along the curve, clockwise from the
    /// top, relative to the middle. `phase` moves them on by that part of one
    /// step, so that neighbouring rings do not make spokes.
    fn points(&self, n: usize, phase: f32) -> Vec<(f32, f32)> {
        let mut step = 0;
        (0..n)
            .map(|j| {
                let target = (j as f32 + phase) / n as f32 * self.perimeter();
                while step < STEPS - 1 && self.arcs[step + 1] < target {
                    step += 1;
                }
                let span = self.arcs[step + 1] - self.arcs[step];
                let within = if span > 0.0 { ((target - self.arcs[step]) / span).clamp(0.0, 1.0) } else { 0.0 };
                let angle = -FRAC_PI_2 + TAU * (step as f32 + within) / STEPS as f32;
                (self.rx * angle.cos(), self.ry * angle.sin())
            })
            .collect()
    }
}

/// Two devices at these places have boxes that do not meet.
pub fn apart(a: (f32, f32), b: (f32, f32)) -> bool {
    (a.0 - b.0).abs() >= LABEL_W || (a.1 - b.1).abs() >= LABEL_H
}

/// Nobody on the ring is too near the next three. That is all that a bend can
/// bring together: after three devices the curve has gone on.
fn spaced(points: &[(f32, f32)]) -> bool {
    let n = points.len();
    (0..n).all(|i| (1..=3).map(|d| (i + d) % n).all(|j| j == i || apart(points[i], points[j])))
}

/// How many of `wanted` devices stand on this ring, and no more than it has
/// room for.
fn fit(ellipse: &Ellipse, phase: f32, wanted: usize) -> usize {
    if wanted == 0 {
        return 0;
    }
    let mut n = wanted.min((ellipse.perimeter() / SLOT) as usize).max(1);
    while n > 1 && !spaced(&ellipse.points(n, phase)) {
        n -= 1;
    }
    n
}

#[derive(Clone, Copy, Debug, PartialEq)]
pub enum Spot {
    /// The device with this number in the list that was laid out.
    Device(usize),
    /// The devices of a ring that have no room: this many, and there is one
    /// more place in the list for each.
    Group { ring: usize, count: usize },
    /// Only in [`super::routes`]: the relay of the section with this number.
    Hub(usize),
    /// Only there: the devices of a section that have no room, or of all the
    /// relays that have none.
    More { section: Option<usize>, count: usize },
}

#[derive(Clone, Copy, Debug, PartialEq)]
pub struct Placed {
    pub spot: Spot,
    /// In base units, from the corner of the map.
    pub x: f32,
    pub y: f32,
}

/// The level that goes with a zoom, see [`View::scale`].
pub fn level(scale: f32) -> u32 {
    ((scale / READABLE).floor() as u32).clamp(1, MAX_LEVEL)
}

/// How far out each ring is, in gaps from the first ellipse (0 to
/// `RINGS - 1`), for these numbers of devices. A ring with nobody takes no
/// room. Each of the others is as near as it can be with all its devices
/// having room, and the room that is left is shared, so that the outer ring is
/// at the edge. This depends on the numbers only, never on the zoom: a level
/// only changes how many devices a ring shows.
pub fn slots(geometry: &Geometry, counts: [usize; RINGS]) -> [f32; RINGS] {
    let used: Vec<usize> = (0..RINGS).filter(|k| counts[*k] > 0).collect();
    let n = used.len();
    let last = (RINGS - 1) as f32;
    let mut out = [0.0; RINGS];
    let mut before: Option<f32> = None;
    for (i, &k) in used.iter().enumerate() {
        let least = before.map_or(0.0, |p| p + 1.0);
        let most = last - (n - 1 - i) as f32;
        let phase = if k % 2 == 1 { 0.5 } else { 0.0 };
        let mut slot = least;
        while slot < most {
            let (rx, ry) = geometry.at(slot);
            if fit(&Ellipse::new(rx, ry), phase, counts[k]) >= counts[k] {
                break;
            }
            slot += 0.25;
        }
        slot = slot.min(most);
        out[k] = slot;
        before = Some(slot);
    }
    if let Some(&outer) = used.last() {
        let extra = last - out[outer];
        for (i, &k) in used.iter().enumerate() {
            out[k] += if n == 1 { extra } else { extra * i as f32 / (n - 1) as f32 };
        }
    }
    out
}

/// Places the devices of each ring, already in their order.
pub fn place(geometry: &Geometry, level: u32, rings: &[Vec<usize>; RINGS]) -> Vec<Placed> {
    let level = level.clamp(1, MAX_LEVEL) as f32;
    let (cx, cy) = geometry.center();
    let mut out = Vec::new();
    let slots = slots(geometry, rings.each_ref().map(Vec::len));
    for (k, devices) in rings.iter().enumerate() {
        if devices.is_empty() {
            continue;
        }
        let (rx, ry) = geometry.at(slots[k]);
        let ellipse = Ellipse::new(rx * level, ry * level);
        let phase = if k % 2 == 1 { 0.5 } else { 0.0 };
        let shown = fit(&ellipse, phase, devices.len());
        let group = devices.len() > shown;
        for (i, (x, y)) in ellipse.points(shown, phase).into_iter().enumerate() {
            let spot = if group && i + 1 == shown {
                Spot::Group { ring: k, count: devices.len() - (shown - 1) }
            } else {
                Spot::Device(devices[i])
            };
            out.push(Placed { spot, x: cx + x / level, y: cy + y / level });
        }
    }
    out
}

/// The points of an ellipse `slot` gaps out, to draw it by, in base units.
pub fn outline(geometry: &Geometry, slot: f32, steps: usize) -> Vec<(f32, f32)> {
    let ((rx, ry), (cx, cy)) = (geometry.at(slot), geometry.center());
    (0..steps)
        .map(|s| {
            let angle = -FRAC_PI_2 + TAU * s as f32 / steps as f32;
            (cx + rx * angle.cos(), cy + ry * angle.sin())
        })
        .collect()
}

/// What the window shows of the map: how many pixels a base unit is, and the
/// point of the map in the middle of the window.
#[derive(Clone, Copy, Debug, PartialEq)]
pub struct View {
    pub scale: f32,
    pub cx: f32,
    pub cy: f32,
}

/// The window, in pixels, and what depends on its size.
#[derive(Clone, Copy, Debug, PartialEq)]
pub struct Frame {
    pub w: f32,
    pub h: f32,
    pub geometry: Geometry,
}

impl Frame {
    pub fn new(w: f32, h: f32) -> Frame {
        let (w, h) = (w.max(1.0), h.max(1.0));
        Frame { w, h, geometry: Geometry::new(w / h) }
    }

    /// The whole map in the window.
    pub fn fit(&self) -> f32 {
        (self.w / self.geometry.width).min(self.h / self.geometry.height)
    }

    pub fn max_scale(&self) -> f32 {
        (READABLE * MAX_LEVEL as f32).max(self.fit())
    }

    pub fn home(&self) -> View {
        View { scale: self.fit(), cx: self.geometry.width / 2.0, cy: self.geometry.height / 2.0 }
    }

    /// Inside its limits: not further out than the whole map, not closer than
    /// the last level, and never moved past the edge of the map. What does not
    /// fill the window is in the middle of it.
    pub fn clamp(&self, view: View) -> View {
        let scale = if view.scale.is_finite() { view.scale.clamp(self.fit(), self.max_scale()) } else { self.fit() };
        let along = |at: f32, window: f32, map: f32| {
            let half = window / 2.0 / scale;
            if !at.is_finite() || half * 2.0 >= map - 0.01 { map / 2.0 } else { at.max(half).min(map - half) }
        };
        View {
            scale,
            cx: along(view.cx, self.w, self.geometry.width),
            cy: along(view.cy, self.h, self.geometry.height),
        }
    }

    pub fn to_screen(self, view: View, (x, y): (f32, f32)) -> (f32, f32) {
        ((x - view.cx) * view.scale + self.w / 2.0, (y - view.cy) * view.scale + self.h / 2.0)
    }

    pub fn to_map(self, view: View, (x, y): (f32, f32)) -> (f32, f32) {
        (view.cx + (x - self.w / 2.0) / view.scale, view.cy + (y - self.h / 2.0) / view.scale)
    }

    /// Zoom by `factor`, so that what is under `focus` (in pixels) stays there.
    pub fn zoom(&self, view: View, focus: (f32, f32), factor: f32) -> View {
        let under = self.to_map(view, focus);
        let scale = (view.scale * factor).clamp(self.fit(), self.max_scale());
        let (cx, cy) = (under.0 - (focus.0 - self.w / 2.0) / scale, under.1 - (focus.1 - self.h / 2.0) / scale);
        self.clamp(View { scale, cx, cy })
    }

    /// The map follows a drag of this many pixels.
    pub fn pan(&self, view: View, (dx, dy): (f32, f32)) -> View {
        self.clamp(View { cx: view.cx - dx / view.scale, cy: view.cy - dy / view.scale, ..view })
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    /// 0 to 3 devices in each ring, and a large tailnet, for each shape of window.
    fn rings(counts: [usize; RINGS]) -> [Vec<usize>; RINGS] {
        let mut next = 0;
        counts.map(|n| {
            let ids: Vec<usize> = (next..next + n).collect();
            next += n;
            ids
        })
    }

    fn all_counts() -> Vec<[usize; RINGS]> {
        vec![[0; 4], [1, 0, 0, 0], [0, 0, 0, 1], [3, 2, 1, 4], [12, 30, 80, 200], [2, 3, 1000, 5], [400, 400, 400, 400]]
    }

    fn shapes() -> [f32; 6] {
        [0.5, 1.0, 1.3, 1.79, 2.2, 4.0]
    }

    /// The cases of Android's test.
    #[test]
    fn a_point_is_found_after_any_part_of_the_way_round() {
        let near = |a: (f32, f32), b: (f32, f32)| (a.0 - b.0).abs() < 0.5 && (a.1 - b.1).abs() < 0.5;
        let circle = Ellipse::new(100.0, 100.0);
        for (part, expected) in
            [(0.0, (0.0, -100.0)), (0.25, (100.0, 0.0)), (-0.25, (-100.0, 0.0)), (1.5, (0.0, 100.0))]
        {
            assert!(near(circle.point(part), expected), "{part}: {:?}", circle.point(part));
        }
        let flat = Ellipse::new(300.0, 120.0);
        assert!(near(flat.points(12, 0.0)[5], flat.point(5.0 / 12.0)));
    }

    #[test]
    fn the_rings_are_apart_by_more_than_a_box() {
        let diagonal = LABEL_W.hypot(LABEL_H);
        for aspect in shapes() {
            let g = Geometry::new(aspect);
            for k in 0..RINGS - 1 {
                let (inner, outer) = (g.ring(k), g.ring(k + 1));
                assert!(outer.1 - inner.1 >= RING_GAP - 0.01 && outer.1 - inner.1 > diagonal, "{aspect}");
                assert!(outer.0 - inner.0 >= outer.1 - inner.1 - 0.01, "the rings are wider than high");
            }
            let (rx, ry) = g.ring(RINGS - 1);
            let (cx, cy) = g.center();
            assert!(cx - rx >= MARGIN_X - 0.01 && cx + rx <= g.width - MARGIN_X + 0.01, "{aspect}");
            assert!((cy - ry - MARGIN_TOP).abs() < 0.01 && cy + ry + MARGIN_BOTTOM <= g.height + 0.01);
        }
    }

    #[test]
    fn no_two_devices_touch_at_any_size_or_level() {
        for aspect in shapes() {
            let g = Geometry::new(aspect);
            for counts in all_counts() {
                for level in [1, 2, 3, 5, MAX_LEVEL] {
                    let placed = place(&g, level, &rings(counts));
                    let l = level as f32;
                    let mut spots: Vec<(f32, f32)> = placed.iter().map(|p| (p.x * l, p.y * l)).collect();
                    spots.push((g.center().0 * l, g.center().1 * l)); // this device
                    for (i, a) in spots.iter().enumerate() {
                        for b in &spots[i + 1..] {
                            // Their boxes, in the units of the level.
                            assert!(apart(*a, *b), "{aspect} {counts:?} level {level}: {a:?} and {b:?}");
                        }
                    }
                }
            }
        }
    }

    #[test]
    fn everybody_is_there_once_or_in_a_group_that_counts_them() {
        let g = Geometry::new(1.79);
        for counts in all_counts() {
            for level in [1, 4, MAX_LEVEL] {
                let placed = place(&g, level, &rings(counts));
                let mut seen = vec![0usize; counts.iter().sum()];
                let mut grouped = [0usize; RINGS];
                for p in &placed {
                    match p.spot {
                        Spot::Device(d) => seen[d] += 1,
                        Spot::Group { ring, count } => {
                            assert!(count >= 1);
                            grouped[ring] += count;
                        }
                        other => panic!("{other:?} is not on the rings"),
                    }
                }
                assert!(seen.iter().all(|n| *n <= 1), "{counts:?}: a device twice");
                let alone: usize = seen.iter().sum();
                assert_eq!(alone + grouped.iter().sum::<usize>(), seen.len(), "{counts:?} level {level}");
            }
        }
    }

    #[test]
    fn a_thousand_devices_are_groups_that_split_when_zoomed_in() {
        let g = Geometry::new(1.79);
        let big = rings([0, 0, 1000, 0]);
        let groups = |level| {
            let placed = place(&g, level, &big);
            let group = placed.iter().filter_map(|p| match p.spot {
                Spot::Group { count, .. } => Some(count),
                _ => None,
            });
            (placed.len(), group.sum::<usize>())
        };
        let (drawn1, hidden1) = groups(1);
        let (drawn8, hidden8) = groups(MAX_LEVEL);
        assert!((10..=200).contains(&drawn1) && hidden1 > 800, "{drawn1} {hidden1}");
        assert!(drawn8 > 3 * drawn1 && hidden8 < hidden1, "{drawn8} {hidden8}");
    }

    #[test]
    fn a_small_change_moves_only_what_it_must() {
        let g = Geometry::new(1.79);
        let before = place(&g, 1, &rings([3, 5, 7, 9]));
        // The same devices, one of them online now and so in another ring.
        let mut moved = rings([3, 5, 7, 9]);
        let one = moved[3].pop().unwrap();
        moved[0].push(one);
        let after = place(&g, 1, &moved);
        let at = |placed: &[Placed], d: usize| placed.iter().find(|p| p.spot == Spot::Device(d)).map(|p| (p.x, p.y));
        // Rings 1 and 2 are where they were, to the last decimal.
        for d in 3..15 {
            assert_eq!(at(&before, d), at(&after, d), "{d}");
        }
        // And the same input gives the same places every time.
        assert_eq!(before, place(&g, 1, &rings([3, 5, 7, 9])));
    }

    #[test]
    fn rings_without_devices_take_no_room_and_the_others_use_it() {
        let g = Geometry::new(1.79);
        let last = (RINGS - 1) as f32;
        assert_eq!(slots(&g, [0; RINGS]), [0.0; RINGS]);
        assert_eq!(slots(&g, [0, 0, 5, 0])[2], last, "a lone ring is at the edge");
        for counts in all_counts() {
            let found = slots(&g, counts);
            let used: Vec<f32> = (0..RINGS).filter(|k| counts[*k] > 0).map(|k| found[k]).collect();
            assert!(used.iter().all(|s| (0.0..=last + 0.001).contains(s)), "{counts:?} {found:?}");
            assert!(used.windows(2).all(|w| w[1] - w[0] >= 1.0 - 0.001), "rings stay a gap apart: {found:?}");
            if let Some(outer) = used.last() {
                assert!((outer - last).abs() < 0.001, "the outer ring is at the edge: {counts:?} {found:?}");
            }
        }
    }

    #[test]
    fn a_ring_is_pushed_out_until_all_its_devices_have_room() {
        let g = Geometry::new(1.79);
        // Twenty online devices do not fit on the inner ellipse, so they do
        // not stand there while the outer ring has 11 and the middle is free.
        let counts = [0, 0, 20, 11];
        let found = slots(&g, counts);
        assert!(found[2] > 0.5, "{found:?}");
        let placed = place(&g, 1, &rings(counts));
        assert_eq!(placed.iter().filter(|p| matches!(p.spot, Spot::Device(_))).count(), 31, "nobody is grouped");
        // The same plan gives the same radii at every zoom.
        assert_eq!(found, slots(&g, counts));
    }

    #[test]
    fn a_lone_device_stands_above_this_device() {
        let g = Geometry::new(1.79);
        let placed = place(&g, 1, &rings([1, 0, 0, 0]));
        assert_eq!(placed.len(), 1);
        assert!((placed[0].x - g.center().0).abs() < 0.01 && placed[0].y < g.center().1);
    }

    #[test]
    fn the_level_follows_the_zoom() {
        assert_eq!(level(0.1), 1);
        assert_eq!(level(0.79), 1);
        assert_eq!(level(0.8), 1);
        assert_eq!(level(1.59), 1);
        assert_eq!(level(1.6), 2);
        assert_eq!(level(1000.0), MAX_LEVEL);
        assert_eq!(level(f32::NAN), 1);
    }

    #[test]
    fn the_view_stays_on_the_map_and_inside_its_limits() {
        let frame = Frame::new(536.0, 300.0);
        let home = frame.home();
        assert_eq!(frame.clamp(home), home);
        assert!(frame.fit() < READABLE, "the whole map has only marks in a small window");
        assert_eq!(frame.clamp(View { scale: 0.001, ..home }).scale, frame.fit());
        assert_eq!(frame.clamp(View { scale: 1e9, ..home }).scale, frame.max_scale());
        let far = frame.clamp(View { scale: 2.0, cx: -1e6, cy: -1e6 });
        assert_eq!(frame.to_screen(far, (0.0, 0.0)), (0.0, 0.0));
        let far = frame.clamp(View { scale: 2.0, cx: 1e6, cy: 1e6 });
        let corner = frame.to_screen(far, (frame.geometry.width, frame.geometry.height));
        assert!((corner.0 - 536.0).abs() < 0.01 && (corner.1 - 300.0).abs() < 0.01);
        let nan = frame.clamp(View { scale: f32::NAN, cx: f32::NAN, cy: f32::INFINITY });
        assert_eq!(nan, home);
        // A window too small to be 0 wide has a view too.
        assert!(Frame::new(0.0, 0.0).fit() > 0.0);
    }

    #[test]
    fn a_zoom_keeps_the_point_under_the_pointer() {
        let frame = Frame::new(536.0, 300.0);
        let start = frame.zoom(frame.home(), (268.0, 150.0), 3.0);
        let focus = (400.0, 100.0);
        let under = frame.to_map(start, focus);
        let after = frame.zoom(start, focus, 1.5);
        assert!((after.scale / start.scale - 1.5).abs() < 1e-4);
        let back = frame.to_screen(after, under);
        assert!((back.0 - focus.0).abs() < 0.05 && (back.1 - focus.1).abs() < 0.05, "{back:?}");
        assert_eq!(frame.zoom(frame.home(), focus, 0.01), frame.home(), "not further out than the whole map");
    }

    #[test]
    fn a_drag_moves_the_map_with_the_pointer() {
        let frame = Frame::new(536.0, 300.0);
        let view = frame.zoom(frame.home(), (268.0, 150.0), 4.0);
        let p = (900.0, 500.0);
        let before = frame.to_screen(view, p);
        let after = frame.to_screen(frame.pan(view, (30.0, -20.0)), p);
        assert!((after.0 - before.0 - 30.0).abs() < 0.01 && (after.1 - before.1 + 20.0).abs() < 0.01);
    }
}
