//! The icons of the mockups: lines on a grid of 20 by 20, 1.5 wide.

use eframe::egui::{Color32, Painter, Pos2, Rect, Shape, Stroke, vec2};

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Icon {
    Home,
    User,
    Devices,
    Exit,
    Settings,
    File,
    Apps,
    Diagnostics,
    Tunnel,
    Plus,
    Minus,
    Check,
    Down,
    Up,
    More,
    Grip,
    Copy,
    Info,
    Warning,
    Bad,
    Unknown,
    Shield,
    Sidebar,
    Menu,
    Lock,
    Plug,
    Power,
    Widen,
    Narrow,
    Send,
    Edit,
    Undo,
    Next,
    Back,
    Sun,
    Search,
    Filter,
    /// What is served to others.
    Globe,
    /// A list of lines, for the log.
    Log,
}

type Point = [f32; 2];

enum Part {
    Line(&'static [Point]),
    /// A line back to its beginning.
    Loop(&'static [Point]),
    Circle(Point, f32),
    Dot(Point),
    /// Its centre and radius, and where it begins and ends, in degrees
    /// clockwise from the right.
    Arc(Point, f32, f32, f32),
}

use Part::{Arc, Circle, Dot, Line, Loop};

fn arc([x, y]: Point, radius: f32, from: f32, to: f32) -> impl Iterator<Item = Point> {
    const STEPS: u8 = 16;
    (0..=STEPS).map(move |step| {
        let angle = (from + (to - from) * f32::from(step) / f32::from(STEPS)).to_radians();
        [x + radius * angle.cos(), y + radius * angle.sin()]
    })
}

/// Codepoints that Segoe Fluent Icons and Segoe MDL2 Assets share.
pub mod glyph {
    pub const CHEVRON_DOWN: char = '\u{E70D}';
    pub const CHEVRON_UP: char = '\u{E70E}';
    pub const CHEVRON_RIGHT: char = '\u{E76C}';
    pub const BACK: char = '\u{E72B}';
    pub const CANCEL: char = '\u{E711}';
    pub const SETTINGS: char = '\u{E713}';
    pub const MINIMIZE: char = '\u{E921}';
    pub const MAXIMIZE: char = '\u{E922}';
    pub const RESTORE: char = '\u{E923}';
    pub const CLOSE: char = '\u{E8BB}';
}

/// A glyph of the icon font of Windows in the middle of `rect`, `size` points
/// high. Returns false and draws nothing if the font is not there, so the
/// caller draws its [`Icon`] instead.
#[allow(dead_code)] // the title bar and the chevrons of Fluent use it
pub fn paint_glyph(painter: &Painter, rect: Rect, glyph: char, size: f32, color: Color32) -> bool {
    use eframe::egui::{Align2, FontFamily, FontId};
    if !super::fonts::has_fluent_icons(painter.ctx()) {
        return false;
    }
    let font = FontId::new(size, FontFamily::Name(super::fonts::FLUENT_ICONS.into()));
    painter.text(rect.center(), Align2::CENTER_CENTER, glyph, font, color);
    true
}

impl Icon {
    /// In the middle of `rect`, as large as fits.
    pub fn paint(self, painter: &Painter, rect: Rect, color: Color32) {
        let scale = rect.width().min(rect.height()) / 20.0;
        let at = |[x, y]: Point| -> Pos2 { rect.center() + vec2(x - 10.0, y - 10.0) * scale };
        let stroke = Stroke::new((1.5 * scale).max(1.0), color);
        for part in self.parts() {
            painter.add(match part {
                Line(points) => Shape::line(points.iter().copied().map(at).collect(), stroke),
                Loop(points) => Shape::closed_line(points.iter().copied().map(at).collect(), stroke),
                Circle(center, radius) => Shape::circle_stroke(at(*center), radius * scale, stroke),
                Dot(center) => Shape::circle_filled(at(*center), 1.2 * scale, color),
                Arc(center, radius, from, to) => {
                    Shape::line(arc(*center, *radius, *from, *to).map(at).collect(), stroke)
                }
            });
        }
    }

    #[rustfmt::skip]
    fn parts(self) -> &'static [Part] {
        match self {
            Icon::Home => &[Loop(&[
                [3.5, 9.0], [10.0, 3.5], [16.5, 9.0], [16.5, 16.5], [12.0, 16.5], [12.0, 12.0], [8.0, 12.0],
                [8.0, 16.5], [3.5, 16.5],
            ])],
            Icon::User => &[Circle([10.0, 6.8], 3.2), Arc([10.0, 18.2], 6.0, 195.0, 345.0)],
            Icon::Devices => &[
                Loop(&[[3.0, 4.0], [17.0, 4.0], [17.0, 13.0], [3.0, 13.0]]),
                Line(&[[10.0, 13.0], [10.0, 16.5]]),
                Line(&[[7.0, 16.5], [13.0, 16.5]]),
            ],
            Icon::Exit => &[
                Line(&[[9.0, 3.5], [4.5, 3.5], [4.5, 16.5], [9.0, 16.5]]),
                Line(&[[8.5, 10.0], [17.0, 10.0]]),
                Line(&[[13.5, 6.5], [17.0, 10.0], [13.5, 13.5]]),
            ],
            Icon::Settings => &[
                Line(&[[3.0, 6.0], [10.0, 6.0]]),
                Line(&[[14.0, 6.0], [17.0, 6.0]]),
                Line(&[[3.0, 14.0], [6.0, 14.0]]),
                Line(&[[10.0, 14.0], [17.0, 14.0]]),
                Circle([12.0, 6.0], 2.0),
                Circle([8.0, 14.0], 2.0),
            ],
            Icon::File => &[
                Loop(&[[5.0, 2.8], [11.2, 2.8], [15.0, 6.6], [15.0, 17.2], [5.0, 17.2]]),
                Line(&[[11.0, 3.0], [11.0, 7.0], [15.0, 7.0]]),
            ],
            Icon::Apps => &[
                Loop(&[[3.0, 3.5], [17.0, 3.5], [17.0, 16.5], [3.0, 16.5]]),
                Line(&[[3.0, 7.5], [17.0, 7.5]]),
            ],
            Icon::Diagnostics => &[Line(&[
                [2.5, 10.5], [6.0, 10.5], [8.0, 5.5], [11.5, 14.5], [13.5, 10.5], [17.5, 10.5],
            ])],
            Icon::Tunnel => &[
                Arc([10.0, 15.5], 7.0, 180.0, 360.0),
                Arc([10.0, 15.5], 3.5, 180.0, 360.0),
                Line(&[[2.0, 15.5], [18.0, 15.5]]),
            ],
            Icon::Plus => &[Line(&[[10.0, 4.0], [10.0, 16.0]]), Line(&[[4.0, 10.0], [16.0, 10.0]])],
            Icon::Minus => &[Line(&[[4.5, 10.0], [15.5, 10.0]])],
            Icon::Check => &[Line(&[[4.0, 10.5], [8.0, 14.5], [16.0, 5.5]])],
            Icon::Down => &[Line(&[[5.5, 8.0], [10.0, 12.5], [14.5, 8.0]])],
            Icon::Up => &[Line(&[[5.5, 12.0], [10.0, 7.5], [14.5, 12.0]])],
            Icon::More => &[Dot([5.0, 10.0]), Dot([10.0, 10.0]), Dot([15.0, 10.0])],
            Icon::Grip => &[
                Dot([7.5, 5.0]), Dot([12.5, 5.0]), Dot([7.5, 10.0]), Dot([12.5, 10.0]), Dot([7.5, 15.0]),
                Dot([12.5, 15.0]),
            ],
            Icon::Copy => &[
                Loop(&[[7.0, 7.0], [16.5, 7.0], [16.5, 16.5], [7.0, 16.5]]),
                Line(&[[13.0, 7.0], [13.0, 3.5], [3.5, 3.5], [3.5, 13.0], [7.0, 13.0]]),
            ],
            Icon::Info => &[Circle([10.0, 10.0], 7.0), Line(&[[10.0, 9.3], [10.0, 13.5]]), Dot([10.0, 6.6])],
            Icon::Warning => &[
                Loop(&[[10.0, 3.2], [17.5, 16.5], [2.5, 16.5]]),
                Line(&[[10.0, 8.0], [10.0, 12.0]]),
                Dot([10.0, 14.2]),
            ],
            Icon::Bad => &[
                Circle([10.0, 10.0], 7.0),
                Line(&[[7.5, 7.5], [12.5, 12.5]]),
                Line(&[[12.5, 7.5], [7.5, 12.5]]),
            ],
            Icon::Unknown => &[
                Circle([10.0, 10.0], 7.0),
                Arc([10.0, 8.0], 2.0, 180.0, 400.0),
                Line(&[[11.5, 9.3], [10.0, 11.0]]),
                Dot([10.0, 13.6]),
            ],
            Icon::Shield => &[Loop(&[
                [10.0, 2.8], [16.0, 5.0], [16.0, 9.5], [15.0, 13.0], [13.0, 15.5], [10.0, 17.2], [7.0, 15.5],
                [5.0, 13.0], [4.0, 9.5], [4.0, 5.0],
            ])],
            Icon::Sidebar => &[
                Loop(&[[3.0, 4.0], [17.0, 4.0], [17.0, 16.0], [3.0, 16.0]]),
                Line(&[[8.0, 4.0], [8.0, 16.0]]),
            ],
            Icon::Menu => &[
                Line(&[[3.5, 5.5], [16.5, 5.5]]),
                Line(&[[3.5, 10.0], [16.5, 10.0]]),
                Line(&[[3.5, 14.5], [16.5, 14.5]]),
            ],
            Icon::Lock => &[
                Loop(&[[5.0, 9.0], [15.0, 9.0], [15.0, 16.5], [5.0, 16.5]]),
                Line(&[[7.0, 9.0], [7.0, 6.5]]),
                Arc([10.0, 6.5], 3.0, 180.0, 360.0),
                Line(&[[13.0, 6.5], [13.0, 9.0]]),
            ],
            Icon::Plug => &[
                Line(&[[7.0, 3.0], [7.0, 7.0]]),
                Line(&[[13.0, 3.0], [13.0, 7.0]]),
                Line(&[[5.0, 9.5], [5.0, 7.0], [15.0, 7.0], [15.0, 9.5]]),
                Arc([10.0, 9.5], 5.0, 0.0, 180.0),
                Line(&[[10.0, 14.5], [10.0, 17.5]]),
            ],
            Icon::Power => &[Line(&[[10.0, 3.0], [10.0, 9.0]]), Arc([10.0, 10.4], 6.0, -50.0, 230.0)],
            Icon::Widen => &[
                Line(&[[3.0, 10.0], [17.0, 10.0]]),
                Line(&[[6.0, 7.0], [3.0, 10.0], [6.0, 13.0]]),
                Line(&[[14.0, 7.0], [17.0, 10.0], [14.0, 13.0]]),
            ],
            Icon::Narrow => &[
                Line(&[[2.5, 10.0], [8.0, 10.0]]),
                Line(&[[12.0, 10.0], [17.5, 10.0]]),
                Line(&[[5.5, 7.5], [8.0, 10.0], [5.5, 12.5]]),
                Line(&[[14.5, 7.5], [12.0, 10.0], [14.5, 12.5]]),
            ],
            Icon::Send => &[
                Line(&[[10.0, 13.0], [10.0, 3.5]]),
                Line(&[[6.0, 7.5], [10.0, 3.5], [14.0, 7.5]]),
                Line(&[[3.5, 12.5], [3.5, 16.5], [16.5, 16.5], [16.5, 12.5]]),
            ],
            Icon::Edit => &[Loop(&[[4.0, 16.0], [4.7, 12.7], [13.5, 4.0], [16.0, 6.5], [7.3, 15.3]])],
            Icon::Undo => &[
                Line(&[[7.0, 4.0], [3.5, 7.5], [7.0, 11.0]]),
                Line(&[[3.5, 7.5], [12.0, 7.5]]),
                Arc([12.0, 11.5], 4.0, -90.0, 90.0),
                Line(&[[12.0, 15.5], [8.0, 15.5]]),
            ],
            Icon::Next => &[Line(&[[8.0, 5.5], [12.5, 10.0], [8.0, 14.5]])],
            Icon::Back => &[Line(&[[12.0, 5.5], [7.5, 10.0], [12.0, 14.5]])],
            Icon::Sun => &[
                Circle([10.0, 10.0], 3.5),
                Line(&[[10.0, 2.0], [10.0, 4.0]]),
                Line(&[[10.0, 16.0], [10.0, 18.0]]),
                Line(&[[2.0, 10.0], [4.0, 10.0]]),
                Line(&[[16.0, 10.0], [18.0, 10.0]]),
                Line(&[[4.4, 4.4], [5.8, 5.8]]),
                Line(&[[14.2, 14.2], [15.6, 15.6]]),
                Line(&[[4.4, 15.6], [5.8, 14.2]]),
                Line(&[[14.2, 5.8], [15.6, 4.4]]),
            ],
            Icon::Search => &[Circle([8.5, 8.5], 5.0), Line(&[[12.2, 12.2], [16.5, 16.5]])],
            Icon::Filter => &[
                Line(&[[3.5, 5.5], [16.5, 5.5]]),
                Line(&[[6.0, 10.0], [14.0, 10.0]]),
                Line(&[[8.5, 14.5], [11.5, 14.5]]),
            ],
            Icon::Globe => &[
                Circle([10.0, 10.0], 7.0),
                Line(&[[3.0, 10.0], [17.0, 10.0]]),
                Loop(&[[10.0, 3.0], [12.6, 5.5], [13.5, 10.0], [12.6, 14.5], [10.0, 17.0], [7.4, 14.5], [6.5, 10.0], [7.4, 5.5]]),
            ],
            Icon::Log => &[
                Dot([4.5, 5.5]), Dot([4.5, 10.0]), Dot([4.5, 14.5]),
                Line(&[[8.0, 5.5], [16.0, 5.5]]),
                Line(&[[8.0, 10.0], [16.0, 10.0]]),
                Line(&[[8.0, 14.5], [13.0, 14.5]]),
            ],
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[rustfmt::skip]
    const ALL: [Icon; 39] = [
        Icon::Home, Icon::User, Icon::Devices, Icon::Exit, Icon::Settings, Icon::File, Icon::Apps, Icon::Diagnostics,
        Icon::Tunnel, Icon::Plus, Icon::Minus, Icon::Check, Icon::Down, Icon::Up, Icon::More, Icon::Grip, Icon::Copy,
        Icon::Info, Icon::Warning, Icon::Bad, Icon::Unknown, Icon::Shield, Icon::Sidebar, Icon::Menu, Icon::Lock,
        Icon::Plug, Icon::Power, Icon::Widen, Icon::Narrow, Icon::Send, Icon::Edit, Icon::Undo,
        Icon::Next, Icon::Back, Icon::Sun, Icon::Search,
        Icon::Filter, Icon::Globe, Icon::Log,
    ];

    /// So none of them draws over what is next to it.
    #[test]
    fn every_icon_stays_on_its_grid() {
        for (n, icon) in ALL.into_iter().enumerate() {
            assert_eq!(icon as usize, n, "one is missing here before {icon:?}");
            assert!(!icon.parts().is_empty(), "{icon:?}");
            for part in icon.parts() {
                let points: Vec<Point> = match part {
                    Line(points) | Loop(points) => points.to_vec(),
                    Circle(center, radius) => arc(*center, *radius, 0.0, 360.0).collect(),
                    Dot(center) => vec![*center],
                    Arc(center, radius, from, to) => arc(*center, *radius, *from, *to).collect(),
                };
                assert!(points.iter().flatten().all(|n| (1.0..=19.0).contains(n)), "{icon:?}: {points:?}");
            }
        }
    }

    #[test]
    fn a_glyph_is_only_drawn_where_the_icon_font_is() {
        let ctx = eframe::egui::Context::default();
        let mut drawn = None;
        let mut out = ctx.run_ui(Default::default(), |ui| {
            let rect = Rect::from_min_size(Pos2::ZERO, vec2(16.0, 16.0));
            drawn = Some(paint_glyph(ui.painter(), rect, glyph::CHEVRON_DOWN, 12.0, Color32::WHITE));
        });
        out.textures_delta.clear(); // nothing is painted
        assert_eq!(drawn, Some(false), "without the font the painter's icons are used");
        assert!(out.shapes.iter().all(|shape| !matches!(shape.shape, Shape::Text(_))));
        assert_eq!(glyph::CLOSE as u32, 0xE8BB);
    }
}
