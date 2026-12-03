//! The arithmetic of the world map: the projection, the view with its zoom and
//! its limits, clustering and clipping. Nothing here draws or asks anybody.
//!
//! It is the arithmetic of `ExitNodePlaces.kt` of the Android app (commit
//! c2224f4be8167e51864d451da36895bbd815b58b, the same author), with its
//! tests' cases, over plain numbers.
//!
//! World coordinates: x goes from 0 to 1 over the 360 degrees of longitude, y
//! from 0 to [`height`] downwards in the same unit, so that a unit is as long
//! on the screen in both directions.

use std::f64::consts::PI;

/// The land is cut at these latitudes: there is nothing south of the first one
/// that a node could be, and the north of Greenland only stretches the map.
pub const LAT_TOP: f64 = 80.0;
pub const LAT_BOTTOM: f64 = -58.0;
/// Close enough to part neighbouring cities, such as Amsterdam and Brussels,
/// a degree apart.
pub const MAX_SCALE: f32 = 32.0;

/// Miller's cylindrical projection. It gives high latitudes more height than
/// the plain grid does, so that the cities of Europe are not on top of each
/// other, without the runaway of Mercator near the poles.
fn miller(latitude: f64) -> f64 {
    1.25 * (PI / 4.0 + 0.4 * latitude.to_radians()).tan().ln()
}

/// The height of the map in world units. Its width is 1.
pub fn height() -> f32 {
    ((miller(LAT_TOP) - miller(LAT_BOTTOM)) / (2.0 * PI)) as f32
}

pub fn x(longitude: f64) -> f32 {
    ((longitude + 180.0) / 360.0) as f32
}

/// A latitude beyond the cut is at its edge: a node at 82 degrees north is
/// still a point.
pub fn y(latitude: f64) -> f32 {
    ((miller(LAT_TOP) - miller(latitude.clamp(LAT_BOTTOM, LAT_TOP))) / (2.0 * PI)) as f32
}

/// The point of the map at the middle of the window, and how many windows
/// wide the map is: 1 is the world as wide as the window.
#[derive(Clone, Copy, Debug, PartialEq)]
pub struct View {
    pub scale: f32,
    pub cx: f32,
    pub cy: f32,
}

/// The window in pixels, and everything that depends on its size.
#[derive(Clone, Copy, Debug, PartialEq)]
pub struct Frame {
    pub w: f32,
    pub h: f32,
}

impl Frame {
    pub fn new(w: f32, h: f32) -> Frame {
        Frame { w: w.max(1.0), h: h.max(1.0) }
    }

    /// All of the world in the window: by its width, or by its height in a
    /// window that is flatter than the world.
    pub fn min_scale(&self) -> f32 {
        (self.h / (self.w * height())).min(1.0)
    }

    /// Pixels in a unit of the world.
    fn unit(&self, view: View) -> f32 {
        self.w * view.scale
    }

    pub fn screen(&self, view: View, (x, y): (f32, f32)) -> (f32, f32) {
        let unit = self.unit(view);
        ((x - view.cx) * unit + self.w / 2.0, (y - view.cy) * unit + self.h / 2.0)
    }

    pub fn world(&self, view: View, (x, y): (f32, f32)) -> (f32, f32) {
        let unit = self.unit(view);
        (view.cx + (x - self.w / 2.0) / unit, view.cy + (y - self.h / 2.0) / unit)
    }

    /// Inside its limits: not closer than [`MAX_SCALE`], not further than the
    /// whole world, and never moved past the edge of the world. What does not
    /// fill the window is in the middle of it.
    pub fn clamp(&self, view: View) -> View {
        let scale =
            if view.scale.is_finite() { view.scale.clamp(self.min_scale(), MAX_SCALE) } else { self.min_scale() };
        let half = |window: f32| window / 2.0 / (self.w * scale);
        let along = |at: f32, half: f32, world: f32| {
            if !at.is_finite() || half * 2.0 >= world - 1e-5 { world / 2.0 } else { at.max(half).min(world - half) }
        };
        View { scale, cx: along(view.cx, half(self.w), 1.0), cy: along(view.cy, half(self.h), height()) }
    }

    /// The whole world.
    pub fn whole(&self) -> View {
        self.clamp(View { scale: self.min_scale(), cx: 0.5, cy: height() / 2.0 })
    }

    /// Zooms by `factor`, so that what is under `focus` stays there.
    pub fn zoom(&self, view: View, focus: (f32, f32), factor: f32) -> View {
        let under = self.world(view, focus);
        let scale = (view.scale * factor).clamp(self.min_scale(), MAX_SCALE);
        let unit = self.w * scale;
        let (cx, cy) = (under.0 - (focus.0 - self.w / 2.0) / unit, under.1 - (focus.1 - self.h / 2.0) / unit);
        self.clamp(View { scale, cx, cy })
    }

    /// The map follows a drag of this many pixels.
    pub fn pan(&self, view: View, (dx, dy): (f32, f32)) -> View {
        let unit = self.unit(view);
        self.clamp(View { cx: view.cx - dx / unit, cy: view.cy - dy / unit, ..view })
    }

    /// The closest view with all of the `points` and `padding` pixels around
    /// them, and no closer than `most`: one lone point would be magnified until
    /// no coast is left to tell where it is.
    pub fn fit(&self, points: &[(f32, f32)], padding: f32, most: f32) -> View {
        let Some(first) = points.first() else { return self.whole() };
        let (mut left, mut right, mut top, mut bottom) = (first.0, first.0, first.1, first.1);
        for (x, y) in points {
            (left, right, top, bottom) = (left.min(*x), right.max(*x), top.min(*y), bottom.max(*y));
        }
        let (room_x, room_y) = ((self.w - 2.0 * padding).max(1.0), (self.h - 2.0 * padding).max(1.0));
        // A span of nothing, which is one point, asks for an endless zoom,
        // which `most` answers.
        let scale = (room_x / (self.w * (right - left).max(1e-6))).min(room_y / (self.w * (bottom - top).max(1e-6)));
        self.clamp(View { scale: scale.min(most), cx: (left + right) / 2.0, cy: (top + bottom) / 2.0 })
    }
}

/// What one mark stands for: one point, or several that are too close to be
/// clicked apart at this zoom.
#[derive(Clone, Debug, PartialEq)]
pub struct Cluster {
    /// Numbers in the list of points that was clustered.
    pub members: Vec<usize>,
    /// The middle of its points.
    pub x: f32,
    pub y: f32,
}

/// Groups the points whose marks would overlap: each joins the nearest group
/// whose first member is within `merge` (a world distance: the size of a mark
/// divided by the zoom), or starts one. It is greedy and depends on the order
/// on purpose. With the largest places first the big ones are the seeds, so the
/// same input always gives the same picture.
pub fn cluster(points: &[(f32, f32)], merge: f32) -> Vec<Cluster> {
    let limit = merge * merge;
    let mut groups: Vec<Vec<usize>> = Vec::new();
    for (n, point) in points.iter().enumerate() {
        let mut nearest: Option<usize> = None;
        let mut best = limit;
        for (g, group) in groups.iter().enumerate() {
            let seed = points[group[0]];
            let d = (seed.0 - point.0).powi(2) + (seed.1 - point.1).powi(2);
            if d <= best {
                (best, nearest) = (d, Some(g));
            }
        }
        match nearest {
            Some(g) => groups[g].push(n),
            None => groups.push(vec![n]),
        }
    }
    let middle = |members: &[usize], at: fn(&(f32, f32)) -> f32| {
        members.iter().map(|n| f64::from(at(&points[*n]))).sum::<f64>() as f32 / members.len() as f32
    };
    groups
        .into_iter()
        .map(|members| Cluster { x: middle(&members, |p| p.0), y: middle(&members, |p| p.1), members })
        .collect()
}

/// Cuts a closed ring to a rectangle (Sutherland and Hodgman). Only the
/// visible part of a coast is drawn: zoomed in, Eurasia is tens of thousands of
/// pixels wide. An empty answer means nothing of it is inside.
pub fn clip_ring(ring: &[(f32, f32)], left: f32, top: f32, right: f32, bottom: f32) -> Vec<(f32, f32)> {
    let mut points = ring.to_vec();
    for edge in 0..4 {
        let Some(&last) = points.last().filter(|_| points.len() >= 3) else { return Vec::new() };
        let inside = |p: (f32, f32)| match edge {
            0 => p.0 >= left,
            1 => p.0 <= right,
            2 => p.1 >= top,
            _ => p.1 <= bottom,
        };
        // Each point gives at most itself and one crossing.
        let mut out = Vec::with_capacity(points.len() * 2);
        let (mut before, mut before_in) = (last, inside(last));
        for &p in &points {
            let is_in = inside(p);
            if is_in != before_in {
                out.push(if edge < 2 {
                    let bound = if edge == 0 { left } else { right };
                    (bound, before.1 + (bound - before.0) / (p.0 - before.0) * (p.1 - before.1))
                } else {
                    let bound = if edge == 2 { top } else { bottom };
                    (before.0 + (bound - before.1) / (p.1 - before.1) * (p.0 - before.0), bound)
                });
            }
            if is_in {
                out.push(p);
            }
            (before, before_in) = (p, is_in);
        }
        points = out;
    }
    if points.len() < 3 { Vec::new() } else { points }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn near(a: f32, b: f32, by: f32) {
        assert!((a - b).abs() <= by, "{a} is not {b}");
    }

    #[test]
    fn the_projection_spans_the_cut_world() {
        near(x(-180.0), 0.0, 1e-6);
        near(x(0.0), 0.5, 1e-6);
        near(x(180.0), 1.0, 1e-6);
        near(y(LAT_TOP), 0.0, 1e-6);
        near(y(LAT_BOTTOM), height(), 1e-6);
        // Beyond the cut is its edge, and not off the map.
        near(y(89.0), 0.0, 1e-6);
        near(y(-75.0), height(), 1e-6);
        // North is up all the way.
        let mut last = -1.0;
        for latitude in (-58..=80).rev() {
            let y = y(f64::from(latitude));
            assert!(y > last);
            last = y;
        }
        // About 2.1 to 1 for this cut, and a degree is taller in Europe than at the equator.
        near(height(), 0.474, 0.005);
        let (equator, europe) = (y(0.0) - y(1.0), y(50.0) - y(51.0));
        assert!(europe > equator * 1.25);
    }

    fn frame() -> Frame {
        Frame::new(1000.0, 600.0)
    }

    #[test]
    fn the_whole_world_fits_and_is_in_the_middle() {
        let (frame, whole) = (frame(), frame().whole());
        near(whole.scale, 1.0, 1e-6);
        near(frame.screen(whole, (0.0, 0.0)).0, 0.0, 1e-3);
        near(frame.screen(whole, (1.0, 0.0)).0, 1000.0, 1e-3);
        // It is shorter than the window, so it is in the middle.
        near(frame.screen(whole, (0.0, height() / 2.0)).1, 300.0, 1e-3);
        // A window that is flatter than the world shows it all by its height.
        let flat = Frame::new(1000.0, 237.0);
        near(flat.min_scale(), 0.5, 0.01);
        near(flat.screen(flat.whole(), (0.0, 0.0)).1, 0.0, 0.5);
        near(flat.screen(flat.whole(), (0.0, height())).1, 237.0, 0.5);
    }

    #[test]
    fn the_view_stays_inside_the_world_and_its_limits() {
        let frame = frame();
        let view = |scale, cx, cy| View { scale, cx, cy };
        near(frame.clamp(view(0.2, 0.9, 0.1)).scale, 1.0, 1e-6);
        near(frame.clamp(view(500.0, 0.5, 0.2)).scale, MAX_SCALE, 1e-6);
        // Four times as close, far past the north-west corner: the corner is the limit.
        let corner = frame.clamp(view(4.0, -3.0, -3.0));
        near(frame.screen(corner, (0.0, 0.0)).0, 0.0, 1e-3);
        near(frame.screen(corner, (0.0, 0.0)).1, 0.0, 1e-3);
        let opposite = frame.clamp(view(4.0, 9.0, 9.0));
        near(frame.screen(opposite, (1.0, height())).0, 1000.0, 1e-2);
        near(frame.screen(opposite, (1.0, height())).1, 600.0, 1e-2);
        assert_eq!(frame.clamp(view(f32::NAN, f32::NAN, f32::INFINITY)), frame.whole());
        assert!(Frame::new(0.0, 0.0).min_scale() > 0.0);
    }

    #[test]
    fn a_zoom_keeps_the_point_under_the_pointer() {
        let frame = frame();
        let start = frame.clamp(View { scale: 3.0, cx: 0.52, cy: 0.15 });
        let (wx, wy) = frame.world(start, (400.0, 250.0));
        let after = frame.zoom(start, (400.0, 250.0), 2.0);
        near(after.scale, 6.0, 1e-4);
        let (sx, sy) = frame.screen(after, (wx, wy));
        near(sx, 400.0, 0.05);
        near(sy, 250.0, 0.05);
        // The two conversions are each other's way back.
        let back = frame.world(after, frame.screen(after, (wx, wy)));
        near(back.0, wx, 1e-5);
        assert_eq!(frame.zoom(frame.whole(), (500.0, 300.0), 0.1), frame.whole());
        near(frame.zoom(View { scale: 30.0, cx: 0.5, cy: 0.2 }, (500.0, 300.0), 4.0).scale, MAX_SCALE, 1e-6);
    }

    #[test]
    fn a_drag_moves_the_map_with_the_pointer() {
        let frame = frame();
        let view = frame.zoom(frame.whole(), (500.0, 300.0), 4.0);
        let point = (0.55, 0.2);
        let before = frame.screen(view, point);
        let after = frame.screen(frame.pan(view, (30.0, -20.0)), point);
        near(after.0 - before.0, 30.0, 0.01);
        near(after.1 - before.1, -20.0, 0.01);
    }

    /// Frankfurt, Amsterdam, Brussels and Sydney.
    fn cities() -> Vec<(f32, f32)> {
        [(50.11, 8.68), (52.37, 4.90), (50.85, 4.35), (-33.87, 151.21)].map(|(lat, lon)| (x(lon), y(lat))).to_vec()
    }

    #[test]
    fn fitting_holds_every_point_inside_the_padding() {
        let (frame, points) = (frame(), cities());
        let view = frame.fit(&points, 50.0, MAX_SCALE);
        for point in &points {
            let (sx, sy) = frame.screen(view, *point);
            assert!((49.5..=950.5).contains(&sx) && (49.5..=550.5).contains(&sy), "{sx} {sy}");
        }
        // Europe alone is fitted far closer than Europe with Sydney.
        let europe = frame.fit(&points[..3], 50.0, MAX_SCALE);
        assert!(europe.scale > view.scale * 5.0);
        // One point is a point: the limit decides, and it is in the middle.
        let one = frame.fit(&points[1..2], 50.0, 5.0);
        near(one.scale, 5.0, 1e-6);
        near(frame.screen(one, points[1]).0, 500.0, 0.05);
        assert_eq!(frame.fit(&[], 50.0, 5.0), frame.whole());
    }

    #[test]
    fn neighbours_merge_when_zoomed_out_and_part_when_zoomed_in() {
        let (frame, points) = (frame(), cities());
        let merge = |scale: f32| 44.0 / (frame.w * scale);
        let far = cluster(&points, merge(1.0));
        // Europe is one mark and Sydney another.
        assert_eq!(far.iter().map(|c| c.members.len()).collect::<Vec<_>>(), [3, 1]);
        let near = cluster(&points, merge(MAX_SCALE));
        assert_eq!(near.len(), 4);
        assert!(near.iter().all(|c| c.members.len() == 1));
        assert!(cluster(&[], 1.0).is_empty());
    }

    #[test]
    fn a_cluster_is_among_its_points_and_a_point_joins_the_nearest_seed() {
        let points = [(0.1, 0.1), (0.2, 0.1)];
        let one = &cluster(&points, 1.0)[0];
        near(one.x, 0.15, 1e-6);
        near(one.y, 0.1, 1e-6);
        // On a line: seeds at 0 and 10, and a point at 6 that is in reach of both, and nearer to the second.
        let line = [(0.0, 0.0), (10.0, 0.0), (6.0, 0.0)];
        let groups = cluster(&line, 6.0);
        assert_eq!(groups.iter().map(|c| c.members.clone()).collect::<Vec<_>>(), [vec![0], vec![1, 2]]);
        // The same input gives the same groups.
        assert_eq!(groups, cluster(&line, 6.0));
    }

    fn area(ring: &[(f32, f32)]) -> f32 {
        let sum: f32 = (0..ring.len())
            .map(|i| {
                let (a, b) = (ring[i], ring[(i + 1) % ring.len()]);
                a.0 * b.1 - b.0 * a.1
            })
            .sum();
        sum.abs() / 2.0
    }

    #[test]
    fn clipping_keeps_what_is_inside_the_window() {
        let square = [(0.0, 0.0), (10.0, 0.0), (10.0, 10.0), (0.0, 10.0)];
        // All inside: the same.
        near(area(&clip_ring(&square, -5.0, -5.0, 20.0, 20.0)), 100.0, 1e-4);
        // The window takes a quarter out of it.
        let quarter = clip_ring(&square, 5.0, 5.0, 20.0, 20.0);
        near(area(&quarter), 25.0, 1e-4);
        assert!(quarter.iter().all(|(x, y)| (5.0..=10.0).contains(x) && (5.0..=10.0).contains(y)));
        // The window is inside the ring: the window.
        near(area(&clip_ring(&square, 4.0, 4.0, 6.0, 6.0)), 4.0, 1e-4);
        // Apart: nothing.
        assert!(clip_ring(&square, 11.0, 0.0, 20.0, 10.0).is_empty());
        // A triangle cut by one edge.
        let triangle = [(0.0, 0.0), (10.0, 0.0), (0.0, 10.0)];
        near(area(&clip_ring(&triangle, -1.0, -1.0, 5.0, 20.0)), 50.0 - 12.5, 1e-4);
        assert!(clip_ring(&[(0.0, 0.0), (1.0, 1.0)], -1.0, -1.0, 5.0, 5.0).is_empty(), "two points enclose nothing");
    }
}
