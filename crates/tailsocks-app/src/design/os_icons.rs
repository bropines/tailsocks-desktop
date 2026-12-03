//! The icon of the system that a device runs: a mark in the colour of the
//! state of the device. Which icon a system has is a plain table,
//! see [`of`]; the outlines are SVG paths in `paths.rs`, which [`outline`]
//! turns into polygons and [`coverage`] into a mask of 8 bits. The mask is a
//! texture per icon and size on the screen, made once and tinted when it is
//! drawn, so that the colour can follow the state.
//!
//! No crate is needed for this: the paths of the marks only use lines, curves
//! and arcs.

use eframe::egui::{Color32, ColorImage, Context, Id, Painter, Pos2, Rect, TextureHandle, TextureOptions, vec2};

mod paths;

#[derive(Clone, Copy, Debug, PartialEq, Eq, Hash)]
pub enum OsIcon {
    /// macOS, iOS, iPadOS, tvOS and the others of Apple.
    Apple,
    Windows,
    Linux,
    Android,
    FreeBsd,
    OpenBsd,
    /// A box with drives: Synology, QNAP and the like.
    Nas,
    /// A browser.
    Web,
    /// Another system, or the device does not say it.
    Generic,
}

impl OsIcon {
    pub const ALL: [OsIcon; 9] = [
        OsIcon::Apple,
        OsIcon::Windows,
        OsIcon::Linux,
        OsIcon::Android,
        OsIcon::FreeBsd,
        OsIcon::OpenBsd,
        OsIcon::Nas,
        OsIcon::Web,
        OsIcon::Generic,
    ];

    fn path(self) -> &'static str {
        match self {
            OsIcon::Apple => paths::APPLE,
            OsIcon::Windows => paths::WINDOWS,
            OsIcon::Linux => paths::LINUX,
            OsIcon::Android => paths::ANDROID,
            OsIcon::FreeBsd => paths::FREEBSD,
            OsIcon::OpenBsd => paths::OPENBSD,
            OsIcon::Nas => paths::NAS,
            OsIcon::Web => paths::WEB,
            OsIcon::Generic => paths::GENERIC,
        }
    }
}

/// What a system says in its name, in lower case, and its icon. The first one
/// that is in the name counts: "tvos" is not "ios", and "ipados" is.
const SYSTEMS: [(&str, OsIcon); 13] = [
    ("android", OsIcon::Android),
    ("tvos", OsIcon::Apple),
    ("visionos", OsIcon::Apple),
    ("watchos", OsIcon::Apple),
    ("ipados", OsIcon::Apple),
    ("ios", OsIcon::Apple),
    ("macos", OsIcon::Apple),
    ("darwin", OsIcon::Apple),
    ("windows", OsIcon::Windows),
    ("freebsd", OsIcon::FreeBsd),
    ("openbsd", OsIcon::OpenBsd),
    ("linux", OsIcon::Linux),
    ("wasm", OsIcon::Web),
];

/// Linux on a box that is made to store files. Only the details of a device
/// say it (its distribution): the list does not know it.
const NAS: [&str; 6] = ["synology", "qnap", "truenas", "unraid", "asustor", "openmediavault"];

/// The icon for what a device says: `os` is "linux", "macOS", "windows",
/// "iOS", "js" and so on, `distro` the distribution, or "".
pub fn of(os: &str, distro: &str) -> OsIcon {
    let (os, distro) = (os.to_lowercase(), distro.to_lowercase());
    if NAS.iter().any(|nas| distro.contains(nas) || os.contains(nas)) {
        return OsIcon::Nas;
    }
    if os == "js" {
        return OsIcon::Web;
    }
    SYSTEMS.iter().find(|(part, _)| os.contains(part)).map_or(OsIcon::Generic, |(_, icon)| *icon)
}

/// The lines of a path, as polygons that are closed. The grid is 24 by 24.
/// `None` for a path that does not make sense.
fn outline(d: &str) -> Option<Vec<Vec<[f32; 2]>>> {
    Path::new(d).run()
}

struct Path<'a> {
    text: &'a [u8],
    at: usize,
    out: Vec<Vec<[f32; 2]>>,
}

/// How many lines a curve is cut into.
const STEPS: usize = 12;

impl<'a> Path<'a> {
    fn new(d: &'a str) -> Self {
        Path { text: d.as_bytes(), at: 0, out: Vec::new() }
    }

    fn skip(&mut self) {
        while self.text.get(self.at).is_some_and(|c| c.is_ascii_whitespace() || *c == b',') {
            self.at += 1;
        }
    }

    /// A number, which may begin with a sign or a point, and has no end but
    /// the next character that cannot be in it: "1.5.5" is two numbers.
    fn number(&mut self) -> Option<f32> {
        self.skip();
        let start = self.at;
        let mut dot = false;
        if matches!(self.text.get(self.at), Some(b'-' | b'+')) {
            self.at += 1;
        }
        while let Some(&c) = self.text.get(self.at) {
            match c {
                b'0'..=b'9' => {}
                b'.' if !dot => dot = true,
                b'e' | b'E' => {
                    self.at += 1;
                    if matches!(self.text.get(self.at), Some(b'-' | b'+')) {
                        self.at += 1;
                    }
                    continue;
                }
                _ => break,
            }
            self.at += 1;
        }
        std::str::from_utf8(&self.text[start..self.at]).ok()?.parse().ok()
    }

    /// The flag of an arc is one character, with nothing after it.
    fn flag(&mut self) -> Option<bool> {
        self.skip();
        let flag = match self.text.get(self.at)? {
            b'0' => false,
            b'1' => true,
            _ => return None,
        };
        self.at += 1;
        Some(flag)
    }

    fn pair(&mut self) -> Option<[f32; 2]> {
        Some([self.number()?, self.number()?])
    }

    fn run(mut self) -> Option<Vec<Vec<[f32; 2]>>> {
        let (mut now, mut start) = ([0.0f32; 2], [0.0f32; 2]);
        // The second control point of the last curve and of the last quadratic one.
        let (mut cubic, mut quad): (Option<[f32; 2]>, Option<[f32; 2]>) = (None, None);
        let mut command = b'M';
        loop {
            self.skip();
            let Some(&c) = self.text.get(self.at) else { break };
            if c.is_ascii_alphabetic() {
                command = c;
                self.at += 1;
            } else if matches!(command, b'z' | b'Z') {
                return None; // numbers without a command
            }
            let relative = command.is_ascii_lowercase();
            let base = if relative { now } else { [0.0, 0.0] };
            let add = |[x, y]: [f32; 2]| [base[0] + x, base[1] + y];
            let (mut last_cubic, mut last_quad) = (None, None);
            match command.to_ascii_uppercase() {
                b'M' => {
                    now = add(self.pair()?);
                    start = now;
                    self.out.push(vec![now]);
                    // More pairs are lines.
                    command = if relative { b'l' } else { b'L' };
                }
                b'L' => {
                    now = add(self.pair()?);
                    self.line(now)?;
                }
                b'H' => {
                    let x = self.number()?;
                    now[0] = if relative { now[0] + x } else { x };
                    self.line(now)?;
                }
                b'V' => {
                    let y = self.number()?;
                    now[1] = if relative { now[1] + y } else { y };
                    self.line(now)?;
                }
                b'C' => {
                    let (a, b, to) = (add(self.pair()?), add(self.pair()?), add(self.pair()?));
                    self.cubic(now, [a, b, to])?;
                    (now, last_cubic) = (to, Some(b));
                }
                b'S' => {
                    let (b, to) = (add(self.pair()?), add(self.pair()?));
                    let a = cubic.map_or(now, |p| [2.0 * now[0] - p[0], 2.0 * now[1] - p[1]]);
                    self.cubic(now, [a, b, to])?;
                    (now, last_cubic) = (to, Some(b));
                }
                b'Q' => {
                    let (a, to) = (add(self.pair()?), add(self.pair()?));
                    self.quad(now, [a, to])?;
                    (now, last_quad) = (to, Some(a));
                }
                b'T' => {
                    let to = add(self.pair()?);
                    let a = quad.map_or(now, |p| [2.0 * now[0] - p[0], 2.0 * now[1] - p[1]]);
                    self.quad(now, [a, to])?;
                    (now, last_quad) = (to, Some(a));
                }
                b'A' => {
                    let (rx, ry, turn) = (self.number()?, self.number()?, self.number()?);
                    let (large, sweep) = (self.flag()?, self.flag()?);
                    let to = add(self.pair()?);
                    self.arc(now, (rx, ry, turn), (large, sweep), to)?;
                    now = to;
                }
                b'Z' => {
                    now = start;
                    self.out.push(vec![now]);
                }
                _ => return None,
            }
            (cubic, quad) = (last_cubic, last_quad);
        }
        self.out.retain(|line| line.len() > 2);
        (!self.out.is_empty()).then_some(self.out)
    }

    fn line(&mut self, to: [f32; 2]) -> Option<()> {
        self.out.last_mut()?.push(to);
        Some(())
    }

    fn cubic(&mut self, from: [f32; 2], [a, b, to]: [[f32; 2]; 3]) -> Option<()> {
        for n in 1..=STEPS {
            let t = n as f32 / STEPS as f32;
            let u = 1.0 - t;
            let at =
                |i: usize| u * u * u * from[i] + 3.0 * u * u * t * a[i] + 3.0 * u * t * t * b[i] + t * t * t * to[i];
            self.line([at(0), at(1)])?;
        }
        Some(())
    }

    fn quad(&mut self, from: [f32; 2], [a, to]: [[f32; 2]; 2]) -> Option<()> {
        for n in 1..=STEPS {
            let t = n as f32 / STEPS as f32;
            let u = 1.0 - t;
            let at = |i: usize| u * u * from[i] + 2.0 * u * t * a[i] + t * t * to[i];
            self.line([at(0), at(1)])?;
        }
        Some(())
    }

    /// An arc as the SVG standard says, from its end points to its centre.
    fn arc(
        &mut self,
        from: [f32; 2],
        (rx, ry, turn): (f32, f32, f32),
        (large, sweep): (bool, bool),
        to: [f32; 2],
    ) -> Option<()> {
        if from == to {
            return Some(());
        }
        let (mut rx, mut ry) = (rx.abs(), ry.abs());
        if rx == 0.0 || ry == 0.0 {
            return self.line(to);
        }
        let (sin, cos) = turn.to_radians().sin_cos();
        let (dx, dy) = ((from[0] - to[0]) / 2.0, (from[1] - to[1]) / 2.0);
        let (x1, y1) = (cos * dx + sin * dy, -sin * dx + cos * dy);
        // Radii that are too small are made larger.
        let scale = x1 * x1 / (rx * rx) + y1 * y1 / (ry * ry);
        if scale > 1.0 {
            (rx, ry) = (rx * scale.sqrt(), ry * scale.sqrt());
        }
        let sign = if large == sweep { -1.0 } else { 1.0 };
        let top = rx * rx * ry * ry - rx * rx * y1 * y1 - ry * ry * x1 * x1;
        let bottom = rx * rx * y1 * y1 + ry * ry * x1 * x1;
        let k = sign * (top / bottom).max(0.0).sqrt();
        let (cx1, cy1) = (k * rx * y1 / ry, -k * ry * x1 / rx);
        let centre = [cos * cx1 - sin * cy1 + (from[0] + to[0]) / 2.0, sin * cx1 + cos * cy1 + (from[1] + to[1]) / 2.0];
        let angle = |ux: f32, uy: f32, vx: f32, vy: f32| (ux * vy - uy * vx).atan2(ux * vx + uy * vy);
        let start = angle(1.0, 0.0, (x1 - cx1) / rx, (y1 - cy1) / ry);
        let mut span = angle((x1 - cx1) / rx, (y1 - cy1) / ry, (-x1 - cx1) / rx, (-y1 - cy1) / ry);
        if !sweep && span > 0.0 {
            span -= std::f32::consts::TAU;
        } else if sweep && span < 0.0 {
            span += std::f32::consts::TAU;
        }
        let steps = ((span.abs() / std::f32::consts::FRAC_PI_2).ceil() as usize).max(1) * STEPS / 2;
        for n in 1..=steps {
            let a = start + span * n as f32 / steps as f32;
            let (x, y) = (rx * a.cos(), ry * a.sin());
            self.line([cos * x - sin * y + centre[0], sin * x + cos * y + centre[1]])?;
        }
        Some(())
    }
}

/// The part of every pixel of a square of `size` pixels that the outline of
/// the icon covers, 0 to 255, row by row. Lines of the polygons that wind the
/// same way add up, and ones that wind the other way make a hole (the rule
/// "non-zero"). Every row is looked at `ROWS` times, and the part of the
/// pixel that a span covers is exact across.
fn coverage(lines: &[Vec<[f32; 2]>], size: usize) -> Vec<u8> {
    const ROWS: usize = 4;
    let scale = size as f32 / 24.0;
    let mut out = vec![0u8; size * size];
    let mut crossings: Vec<(f32, i32)> = Vec::new();
    let mut row = vec![0.0f32; size];
    for y in 0..size {
        row.fill(0.0);
        for sub in 0..ROWS {
            let at = (y as f32 + (sub as f32 + 0.5) / ROWS as f32) / scale;
            crossings.clear();
            for line in lines {
                for (n, a) in line.iter().enumerate() {
                    let b = line[(n + 1) % line.len()];
                    if (a[1] <= at) != (b[1] <= at) {
                        let x = a[0] + (at - a[1]) / (b[1] - a[1]) * (b[0] - a[0]);
                        crossings.push((x * scale, if b[1] > a[1] { 1 } else { -1 }));
                    }
                }
            }
            crossings.sort_by(|a, b| a.0.total_cmp(&b.0));
            let (mut winding, mut begin) = (0, 0.0f32);
            for &(x, way) in &crossings {
                let was = winding;
                winding += way;
                if was == 0 {
                    begin = x;
                } else if winding == 0 {
                    add_span(&mut row, begin, x);
                }
            }
        }
        for (x, part) in row.iter().enumerate() {
            out[y * size + x] = (part / ROWS as f32 * 255.0).round().clamp(0.0, 255.0) as u8;
        }
    }
    out
}

/// Adds the part of each pixel that `from..to` covers.
fn add_span(row: &mut [f32], from: f32, to: f32) {
    let (from, to) = (from.max(0.0), to.min(row.len() as f32));
    if to <= from {
        return;
    }
    for x in from.floor() as usize..(to.ceil() as usize).min(row.len()) {
        row[x] += (to.min(x as f32 + 1.0) - from.max(x as f32)).max(0.0);
    }
}

/// Where the sizes stop: smaller is not an icon, larger would use memory for
/// nothing.
const SMALLEST: usize = 8;
const LARGEST: usize = 128;

/// The texture of an icon at a size in pixels. It is white, only its alpha is
/// the shape, and it lives as long as the context.
fn texture(ctx: &Context, icon: OsIcon, size: usize) -> Option<TextureHandle> {
    let id = Id::unique(("os icon", icon, size));
    if let Some(texture) = ctx.data(|data| data.get_temp::<TextureHandle>(id)) {
        return Some(texture);
    }
    let lines = outline(icon.path())?;
    let mask = coverage(&lines, size);
    // Premultiplied white is the same four numbers.
    let pixels: Vec<u8> = mask.iter().flat_map(|a| [*a; 4]).collect();
    let image = ColorImage::from_rgba_premultiplied([size, size], &pixels);
    let texture = ctx.load_texture(format!("os icon {icon:?} {size}"), image, TextureOptions::LINEAR);
    ctx.data_mut(|data| data.insert_temp(id, texture.clone()));
    Some(texture)
}

impl OsIcon {
    /// In the middle of `rect`, as large as fits, in `color`.
    pub fn paint(self, painter: &Painter, rect: Rect, color: Color32) {
        let ctx = painter.ctx();
        let points = ctx.pixels_per_point();
        let side = rect.width().min(rect.height());
        let size = ((side * points).round() as usize).clamp(SMALLEST, LARGEST);
        let Some(texture) = texture(ctx, self, size) else { return };
        // A whole number of pixels, so that the edges are not blurred.
        let at = Rect::from_center_size(snap(rect.center(), points), vec2(size as f32, size as f32) / points);
        painter.image(texture.id(), at, Rect::from_min_max(Pos2::ZERO, Pos2::new(1.0, 1.0)), color);
    }
}

fn snap(at: Pos2, points: f32) -> Pos2 {
    Pos2::new((at.x * points).round() / points, (at.y * points).round() / points)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn a_system_has_its_icon() {
        for (os, distro, icon) in [
            ("macOS", "", OsIcon::Apple),
            ("iOS", "", OsIcon::Apple),
            ("iPadOS", "", OsIcon::Apple),
            ("tvOS", "", OsIcon::Apple),
            ("visionOS", "", OsIcon::Apple),
            ("windows", "", OsIcon::Windows),
            ("Windows 11", "", OsIcon::Windows),
            ("linux", "", OsIcon::Linux),
            ("linux", "ubuntu", OsIcon::Linux),
            ("android", "", OsIcon::Android),
            ("freebsd", "", OsIcon::FreeBsd),
            ("openbsd", "", OsIcon::OpenBsd),
            ("linux", "synology", OsIcon::Nas),
            ("linux", "QNAP", OsIcon::Nas),
            ("js", "", OsIcon::Web),
        ] {
            assert_eq!(of(os, distro), icon, "{os} {distro}");
        }
    }

    #[test]
    fn what_is_not_known_is_a_plain_device() {
        for os in ["", "illumos", "plan9", "a new one", "solaris"] {
            assert_eq!(of(os, ""), OsIcon::Generic, "{os:?}");
        }
    }

    #[test]
    fn android_is_not_linux_and_tvos_is_not_ios() {
        assert_eq!(of("android", "linux"), OsIcon::Android);
        assert_eq!(of("Android on linux", ""), OsIcon::Android);
        assert_eq!(of("tvOS", ""), OsIcon::Apple);
    }

    #[test]
    fn every_path_is_read_to_the_end() {
        for icon in OsIcon::ALL {
            let lines = outline(icon.path()).unwrap_or_else(|| panic!("{icon:?} does not parse"));
            let all = lines.iter().flatten();
            // Inside the grid, give or take what the curves of a mark reach.
            assert!(all.clone().all(|[x, y]| (-0.5..=24.5).contains(x) && (-0.5..=24.5).contains(y)), "{icon:?}");
            assert!(lines.iter().all(|line| line.len() > 2), "{icon:?}");
        }
    }

    /// A bad parser makes shapes without their holes, or nothing.
    #[test]
    fn the_shapes_have_what_their_paths_say() {
        let at = |icon: OsIcon, size: usize, x: f32, y: f32| {
            let mask = coverage(&outline(icon.path()).unwrap(), size);
            let (px, py) = ((x / 24.0 * size as f32) as usize, (y / 24.0 * size as f32) as usize);
            mask[py * size + px]
        };
        // The four panes of Windows, and the gap between them.
        assert_eq!(at(OsIcon::Windows, 48, 4.0, 6.0), 255);
        assert_eq!(at(OsIcon::Windows, 48, 17.0, 5.0), 255);
        assert_eq!(at(OsIcon::Windows, 48, 4.0, 18.0), 255);
        assert_eq!(at(OsIcon::Windows, 48, 17.0, 18.0), 255);
        assert_eq!(at(OsIcon::Windows, 48, 10.3, 12.0), 0, "the gap");
        // The screen is a frame: its inside is empty, its edge is not.
        assert_eq!(at(OsIcon::Generic, 48, 12.0, 10.0), 0);
        assert_eq!(at(OsIcon::Generic, 48, 3.0, 10.0), 255);
        // The globe: a ring with an empty place between the meridian and the ring.
        assert_eq!(at(OsIcon::Web, 48, 5.64, 5.64), 255, "the ring is there");
        assert_eq!(at(OsIcon::Web, 48, 9.3, 6.0), 255, "the edge of the meridian is there");
        assert_eq!(at(OsIcon::Web, 48, 12.0, 6.0), 0, "the inside of the meridian is not");
        assert_eq!(at(OsIcon::Web, 48, 6.0, 8.0), 0, "between the meridian and the ring");
    }

    #[test]
    fn every_icon_has_something_to_see_at_every_size() {
        for icon in OsIcon::ALL {
            let lines = outline(icon.path()).unwrap();
            for size in 12..=48 {
                let mask = coverage(&lines, size);
                assert_eq!(mask.len(), size * size);
                let filled = mask.iter().filter(|a| **a > 0).count();
                assert!(filled * 20 > size * size, "{icon:?} at {size}: {filled} pixels");
                assert!(mask.iter().any(|a| *a < 200), "{icon:?} at {size} is a square");
            }
        }
    }

    #[test]
    fn the_icons_are_drawn_at_every_size_without_a_panic() {
        let ctx = Context::default();
        let mut shapes = 0;
        for scale in [1.0, 1.5, 2.0] {
            ctx.set_pixels_per_point(scale);
            let mut out = ctx.run_ui(Default::default(), |ui| {
                for icon in OsIcon::ALL {
                    for side in 12..=48 {
                        let rect = Rect::from_min_size(Pos2::new(3.3, 4.7), vec2(side as f32, side as f32));
                        icon.paint(ui.painter(), rect, Color32::WHITE);
                    }
                }
            });
            out.textures_delta.clear(); // nothing is shown
            shapes += out.shapes.len();
        }
        assert!(shapes > 0);
    }

    #[test]
    fn a_texture_is_made_once_for_a_size() {
        let ctx = Context::default();
        let one = texture(&ctx, OsIcon::Linux, 20).unwrap();
        let two = texture(&ctx, OsIcon::Linux, 20).unwrap();
        assert_eq!(one.id(), two.id());
        assert_ne!(one.id(), texture(&ctx, OsIcon::Linux, 24).unwrap().id());
    }
}
