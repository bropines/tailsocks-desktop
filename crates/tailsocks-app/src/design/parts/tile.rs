//! The tiles of the home page. The page places them and handles clicks.

use std::net::SocketAddr;
use std::sync::Arc;

use eframe::egui::text::{LayoutJob, TextFormat};
use eframe::egui::{Color32, Context, FontId, Galley, Id, Painter, Rect, TextStyle, Ui, Vec2, pos2, vec2};

use super::{ICON_GAP, MARK, MARK_GAP, clean, lines, paint_mark};
use crate::design::{Icon, Tokens, Tone, fonts, motion};

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Density {
    Dense,
    Normal,
    /// A tile that is not wide has its icon above the text.
    Roomy,
}

/// What a tile shows.
pub struct Tile<'a> {
    pub icon: Icon,
    pub title: &'a str,
    /// Whose state it is, or empty.
    pub owner: &'a str,
    pub tone: Tone,
    pub value: &'a str,
    pub detail: &'a str,
}

/// Where a tile's texts are. All tiles of a row first need this, because they
/// are as high as the highest one.
pub struct LaidTile {
    icon: Icon,
    tone: Tone,
    title: Arc<Galley>,
    value: Arc<Galley>,
    detail: Option<Arc<Galley>>,
    stacked: bool,
    pad: Vec2,
    icon_size: f32,
    row: f32,
    pub height: f32,
}

/// The space at the right for a button on a tile.
const SIDE: f32 = 36.0;
const LINE_GAP: f32 = 1.0;

impl Tile<'_> {
    /// `side` leaves space for a button.
    pub fn lay(&self, ui: &Ui, t: &Tokens, density: Density, width: f32, wide: bool, side: bool) -> LaidTile {
        let mut stacked = density == Density::Roomy && !wide;
        let (pad, icon_size, least) = match density {
            Density::Dense => (vec2(10.0, 8.0), 18.0, 62.0),
            Density::Normal => (vec2(12.0, 10.0), 20.0, 70.0),
            Density::Roomy => (vec2(14.0, 14.0), 24.0, if stacked { 110.0 } else { 64.0 }),
        };
        let style = |style: TextStyle| style.resolve(ui.style());
        let (small, body, painter) = (style(TextStyle::Small), style(TextStyle::Body), ui.painter());
        let mut value_font = fonts::semibold(ui.style(), body.size);
        let mark = if self.tone == Tone::Plain { 0.0 } else { MARK + MARK_GAP };
        let whole = (width - 2.0 * pad.x).max(40.0);
        let beside = (whole - icon_size - ICON_GAP - if side { SIDE } else { 0.0 }).max(40.0);

        // An address is never on two rows. If it needs more room, its tile gets
        // its texts below the icon, and then smaller letters.
        let address = self.value.parse::<SocketAddr>().is_ok();
        let value_width =
            |font: &FontId| painter.layout_no_wrap(self.value.to_owned(), font.clone(), t.text).size().x + mark;
        if address {
            stacked |= value_width(&value_font) > beside;
            if stacked && value_width(&value_font) > whole {
                value_font.size = small.size;
            }
        }
        let width = if stacked { whole } else { beside };

        let mut title = LayoutJob::default();
        let title_font = if density == Density::Roomy { body.clone() } else { small.clone() };
        let mut add = |text: &str, color| title.append(text, 0.0, TextFormat::simple(title_font.clone(), color));
        add(self.title, t.weak);
        if !self.title.is_empty() && !self.owner.is_empty() {
            add(" · ", t.weak);
        }
        add(&clean(self.owner), t.text);
        let title = lines(painter, title, width, 2);

        let simple = |text: &str, font, color| LayoutJob::simple(clean(text), font, color, width);
        let (value_width, rows) = ((width - mark).max(24.0), if address { 1 } else { 2 });
        let value = lines(painter, simple(self.value, value_font, t.text), value_width, rows);
        let detail = simple(self.detail, small, t.weak);
        let detail = (!self.detail.is_empty()).then(|| lines(painter, detail, width, 3));

        let row = ui.text_style_height(&TextStyle::Body);
        let mut laid = LaidTile {
            icon: self.icon,
            tone: self.tone,
            title,
            value,
            detail,
            stacked,
            pad,
            icon_size,
            row,
            height: 0.0,
        };
        let text = laid.text_height();
        let inside = if stacked { icon_size + 8.0 + text } else { text.max(icon_size) };
        laid.height = (inside + 2.0 * pad.y).max(least).ceil();
        laid
    }
}

/// How much darker a tile is while it is pressed.
const PRESSED: f32 = 0.06;

impl LaidTile {
    /// The fill of a tile with this ID, on `base`. It moves to `Tokens::hover`
    /// under the pointer and a little darker while it is pressed, and it
    /// asks for no more frames once it is there. Call it in each frame.
    pub fn fill(ctx: &Context, t: &Tokens, id: Id, base: Color32, hovered: bool, pressed: bool) -> Color32 {
        let under = motion::mix(base, t.hover, motion::hover(ctx, id, hovered));
        motion::mix(under, Color32::BLACK, PRESSED * motion::hover(ctx, id.with("pressed"), pressed))
    }

    fn text_height(&self) -> f32 {
        let detail = self.detail.as_ref().map_or(0.0, |detail| detail.size().y + LINE_GAP);
        self.title.size().y + LINE_GAP + self.value.size().y + detail
    }

    /// How far below the top of the tile its icon and texts end, without the
    /// least height. Something under the texts can begin there.
    pub fn content_bottom(&self) -> f32 {
        let text = self.text_height();
        let inside = if self.stacked { self.icon_size + 8.0 + text } else { text.max(self.icon_size) };
        self.pad.y + inside
    }

    /// Not all of the text has room, so it has to be in a tooltip.
    pub fn is_cut(&self) -> bool {
        self.title.elided || self.value.elided || self.detail.as_ref().is_some_and(|detail| detail.elided)
    }

    /// Only the icon and the texts.
    pub fn paint(&self, painter: &Painter, t: &Tokens, rect: Rect) {
        let icon = Rect::from_min_size(rect.min + self.pad, Vec2::splat(self.icon_size));
        self.icon.paint(painter, icon, t.icon);
        let mut at = if self.stacked {
            pos2(icon.left(), rect.bottom() - self.pad.y - self.text_height())
        } else {
            pos2(icon.right() + ICON_GAP, icon.top())
        };
        painter.galley(at, self.title.clone(), t.text);
        at.y += self.title.size().y + LINE_GAP;
        let mut value = at;
        if self.tone != Tone::Plain {
            let place = Rect::from_center_size(pos2(at.x + MARK / 2.0, at.y + self.row / 2.0), Vec2::splat(MARK));
            paint_mark(painter, t, place, self.tone);
            value.x += MARK + MARK_GAP;
        }
        painter.galley(value, self.value.clone(), t.text);
        at.y += self.value.size().y + LINE_GAP;
        if let Some(detail) = &self.detail {
            painter.galley(at, detail.clone(), t.weak);
        }
    }
}

#[cfg(test)]
mod tests {
    use pinus_egui_kit::theme::Preset;

    use super::super::testing::{SMALLEST, Window};
    use super::*;

    /// In every style and with every mark, also next to a button.
    #[test]
    fn an_address_stays_in_one_piece() {
        for preset in Preset::ALL {
            Window::new(preset, "en", SMALLEST).frame(vec![], |ui, t, _| {
                for density in [Density::Dense, Density::Normal, Density::Roomy] {
                    for tone in [Tone::Plain, Tone::Unknown] {
                        for value in ["127.0.0.1:1055", "127.0.0.1:65535", "[::1]:1055"] {
                            let (icon, title, owner) = (Icon::Plug, "Proxy address", "");
                            let tile = Tile { icon, title, owner, tone, value, detail: "SOCKS5" };
                            // The least width of a tile in each view.
                            let least = [150.0, 160.0, 170.0];
                            for laid in least.map(|width| tile.lay(ui, t, density, width, false, true)) {
                                let at = format!("{preset:?} {density:?} {tone:?} {value}");
                                assert_eq!((laid.value.rows.len(), laid.value.elided), (1, false), "{at}");
                            }
                            assert!(tile.lay(ui, t, density, 400.0, true, true).height < 100.0, "{preset:?}");
                        }
                    }
                }
            });
        }
    }

    /// A name from the tailnet can be as long as it likes.
    #[test]
    fn a_tile_stays_small_and_says_that_it_is_cut() {
        let long = "a\n-very long name ".repeat(40);
        for preset in Preset::ALL {
            Window::new(preset, "en", SMALLEST).frame(vec![], |ui, t, _| {
                for density in [Density::Dense, Density::Normal, Density::Roomy] {
                    for (width, wide) in [(150.0, false), (300.0, true)] {
                        let tile = |text| Tile {
                            icon: Icon::Exit,
                            title: "Exit node",
                            owner: text,
                            tone: Tone::Warn,
                            value: text,
                            detail: text,
                        };
                        let short = tile("x").lay(ui, t, density, width, wide, true);
                        let long = tile(&long).lay(ui, t, density, width, wide, true);
                        assert!(!short.is_cut() && long.is_cut());
                        assert!(short.height >= 60.0 && long.height <= 220.0, "{density:?}: {}", long.height);
                        let rows = |galley: &Galley| galley.rows.len();
                        assert_eq!((rows(&long.title), rows(&long.value)), (2, 2));
                        assert!(long.value.size().x <= width);
                    }
                }
            });
        }
    }

    /// Under the pointer a tile moves to its hover fill, and pressed it is a
    /// little darker. Without motion each is there at once.
    #[test]
    fn a_tile_moves_to_its_fill_unless_motion_is_off() {
        use super::super::rows::probe::Probe;
        use eframe::egui::{Event, PointerButton, Sense};
        let sum = |fills: &[eframe::egui::Color32]| {
            fills.iter().map(|c| u32::from(c.r()) + 2 * u32::from(c.g())).sum::<u32>()
        };
        for moving in [true, false] {
            let probe = Probe::new(Preset::Mac, moving);
            let rect = Rect::from_min_size(pos2(20.0, 20.0), vec2(200.0, 80.0));
            let mut draw = |ui: &mut Ui, t: &Tokens| {
                let id = ui.make_persistent_id("tile");
                let response = ui.interact(rect, id, Sense::click());
                let (hovered, pressed) = (response.hovered(), response.is_pointer_button_down_on());
                let fill = LaidTile::fill(ui.ctx(), t, id, t.card, hovered, pressed);
                ui.painter().rect_filled(rect, 4.0, fill);
            };
            let rest = probe.settle(&mut draw);
            let first = probe.frame(vec![Event::PointerMoved(rect.center())], &mut draw).1;
            let hovered = probe.settle(&mut draw);
            assert_ne!(rest, hovered, "CONTROL: the hover fill is drawn");
            assert_eq!(first == hovered, !moving, "hover, moving: {moving}");

            let button = |pressed| Event::PointerButton {
                pos: rect.center(),
                button: PointerButton::Primary,
                pressed,
                modifiers: Default::default(),
            };
            let first = probe.frame(vec![button(true)], &mut draw).1;
            let down = probe.settle(&mut draw);
            assert!(sum(&down) < sum(&hovered), "it is darker while pressed");
            assert_eq!(first == down, !moving, "pressed, moving: {moving}");
            probe.frame(vec![button(false)], &mut draw);
            assert_eq!(probe.settle(&mut draw), hovered, "and it is back after it");
        }
    }
}
