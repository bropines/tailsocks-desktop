//! The marks of the map: a round mark for each device, and what it says. Which
//! mark a device has is plain data, see [`mark_of`]; only [`paint`] draws.
//!
//! The colour says the state and the glyph in it the system of the device
//! (see [`crate::design::os_icons`]). The kinds differ in more than colour, so
//! that nobody has to tell colours apart: an offline device is a small dim ring,
//! one that is online but whose way is not known is a full neutral disc, a
//! direct one is a green disc and one through a relay is a blue disc with a
//! ring around it (see [`paint`]). A mark without a system is a dot.

use eframe::egui::{Color32, CornerRadius, Painter, Pos2, Rect, Shape, Stroke, StrokeKind, Vec2, vec2};

use super::model::{Dev, Plan, Ring};
use crate::design::{OsIcon, Tokens, Tone};

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Mark {
    /// Offline: small and dim, never a cross.
    Offline,
    /// Online. Its way is not known until something was sent to it.
    Online,
    Direct,
    Relay,
    /// Nothing current is known: it may be online or not.
    Stale,
}

impl Mark {
    /// The mark that goes with a ring. The way of a device is only ever the
    /// one that tailscaled reported: see [`super::model::ring_of`].
    pub fn of(ring: Ring, current: bool) -> Mark {
        match ring {
            Ring::Direct => Mark::Direct,
            Ring::Relay => Mark::Relay,
            Ring::Unknown if current => Mark::Online,
            Ring::Unknown => Mark::Stale,
            Ring::Offline => Mark::Offline,
        }
    }
}

pub fn mark_of(plan: &Plan, dev: &Dev) -> Mark {
    Mark::of(dev.ring, plan.current)
}

/// The small signs at a device.
#[derive(Clone, Copy, Debug, Default, PartialEq, Eq)]
pub struct Badges {
    /// It is the exit node in use.
    pub exit: bool,
    pub router: bool,
}

pub fn badges_of(dev: &Dev) -> Badges {
    Badges { exit: dev.used, router: dev.router == Some(true) }
}

fn color(t: &Tokens, mark: Mark) -> Color32 {
    match mark {
        Mark::Offline => t.tone(Tone::Idle).gamma_multiply(0.55),
        Mark::Online | Mark::Stale => t.tone(Tone::Unknown),
        Mark::Direct => t.tone(Tone::Good),
        Mark::Relay => t.tone(Tone::Info),
    }
}

/// The radius of the mark, for `grow` from 0 to 1 while it is hovered.
fn radius(mark: Mark, os: Option<OsIcon>, grow: f32) -> f32 {
    let base = match (mark, os) {
        (Mark::Offline, None) => 3.5,
        (_, None) => 6.0,
        (Mark::Offline, Some(_)) => OFFLINE,
        (_, Some(_)) => DISC,
    };
    base + 1.5 * grow
}

/// The radius of a disc with a glyph, and of an offline one.
const DISC: f32 = 10.0;
const OFFLINE: f32 = 8.0;

/// The room that a mark takes around its middle, without the ring of a relay.
pub const EXTENT: f32 = DISC + 1.5;

/// The glyph that is seen on `fill`: dark on light, white on dark.
pub fn on(fill: Color32) -> Color32 {
    let [r, g, b, _] = fill.to_srgba_unmultiplied();
    let light = 0.2126 * f32::from(r) + 0.7152 * f32::from(g) + 0.0722 * f32::from(b);
    if light > 150.0 { Color32::from_rgb(24, 26, 30) } else { Color32::WHITE }
}

fn glyph(painter: &Painter, os: OsIcon, at: Pos2, r: f32, color: Color32) {
    os.paint(painter, Rect::from_center_size(at, Vec2::splat(r * 1.3)), color);
}

pub fn paint(painter: &Painter, t: &Tokens, mark: Mark, at: Pos2, (grow, os): (f32, Option<OsIcon>)) {
    let (color, r) = (color(t, mark), radius(mark, os, grow));
    if let Some(os) = os {
        match mark {
            // Open marks: a ring, and the glyph in its colour. Offline is the
            // thin and dim one.
            Mark::Offline | Mark::Stale => {
                let width = if mark == Mark::Offline { 1.0 } else { 2.0 };
                painter.circle_stroke(at, r - width / 2.0, Stroke::new(width, color));
                glyph(painter, os, at, r, color);
            }
            _ => {
                painter.circle_filled(at, r, color);
                if mark == Mark::Relay {
                    painter.circle_stroke(at, r + 2.5, Stroke::new(1.0, color.gamma_multiply(0.7)));
                }
                glyph(painter, os, at, r, on(color));
            }
        }
        return;
    }
    match mark {
        Mark::Stale => {
            painter.circle_stroke(at, r - 1.0, Stroke::new(2.0, color));
        }
        Mark::Relay => {
            painter.circle_filled(at, r, color);
            painter.circle_stroke(at, r + 2.5, Stroke::new(1.0, color.gamma_multiply(0.7)));
        }
        _ => {
            painter.circle_filled(at, r, color);
        }
    }
}

/// This device: the accent, with a ring, and its system in it. `scale` is 1
/// on the map.
pub fn paint_this(painter: &Painter, t: &Tokens, at: Pos2, (scale, os): (f32, OsIcon)) {
    painter.circle_filled(at, THIS * scale, t.accent);
    painter.circle_stroke(at, (THIS + 5.0) * scale, Stroke::new(1.5, t.accent));
    glyph(painter, os, at, THIS * scale, on(t.accent));
}

/// The radius of this device.
pub const THIS: f32 = 12.0;

/// The ring around the device that is chosen, outside a mark of the radius
/// `inside`.
pub fn paint_selected(painter: &Painter, t: &Tokens, at: Pos2, (inside, amount): (f32, f32)) {
    let r = inside + 5.0 * (1.0 - amount);
    painter.circle_stroke(at, r, Stroke::new(2.0, t.accent.gamma_multiply(amount.clamp(0.0, 1.0))));
}

/// Where the ring of a selected device is for devices, and for this one.
pub const SELECTED: f32 = DISC + 6.0;
pub const SELECTED_THIS: f32 = THIS + 8.0;

/// The badges at the corners of a mark of this size: the exit node in use is
/// a small full square, a subnet router a small diamond.
pub fn paint_badges(painter: &Painter, t: &Tokens, badges: Badges, at: Pos2) {
    if badges.exit {
        let square = Rect::from_center_size(at + vec2(BADGE, -BADGE), Vec2::splat(7.0));
        painter.rect(square, CornerRadius::same(1), t.tone(Tone::Warn), Stroke::new(1.0, t.inner), StrokeKind::Outside);
    }
    if badges.router {
        let (c, r) = (at + vec2(-BADGE, -BADGE), 4.5);
        let corners = vec![c + vec2(0.0, -r), c + vec2(r, 0.0), c + vec2(0.0, r), c + vec2(-r, 0.0)];
        painter.add(Shape::convex_polygon(corners, t.accent, Stroke::new(1.0, t.inner)));
    }
}

/// How far a badge is from the middle on each axis.
pub const BADGE: f32 = 11.0;

#[cfg(test)]
mod tests {
    use super::super::sections::Hub;
    use super::*;

    #[test]
    fn a_mark_follows_the_way_that_tailscaled_reported() {
        assert_eq!(Mark::of(Ring::Direct, true), Mark::Direct);
        assert_eq!(Mark::of(Ring::Relay, true), Mark::Relay);
        assert_eq!(Mark::of(Ring::Unknown, true), Mark::Online);
        assert_eq!(Mark::of(Ring::Offline, true), Mark::Offline);
    }

    #[test]
    fn without_current_information_nothing_is_online_offline_direct_or_relay() {
        // `ring_of` never gives a way without current information, and the
        // mark of the remaining ring does not claim that the device is online.
        use super::super::super::nodes::testing::node;
        use super::super::super::traffic::Way;
        use super::super::model::ring_of;
        let n = node("n1", "host", "linux", 1, true);
        for way in [Way::Direct("1.2.3.4:5"), Way::Relay("fra", "Frankfurt"), Way::Idle, Way::Unknown] {
            let ring = ring_of(&n, false, way);
            assert_eq!(Mark::of(ring, false), Mark::Stale, "{way:?}");
        }
        let off = node("n2", "host2", "linux", 2, false);
        assert_eq!(Mark::of(ring_of(&off, false, Way::Unknown), false), Mark::Stale);
    }

    #[test]
    fn a_glyph_is_dark_on_light_and_white_on_dark() {
        assert_eq!(on(Color32::from_rgb(240, 240, 240)), Color32::from_rgb(24, 26, 30));
        assert_eq!(on(Color32::from_rgb(20, 60, 140)), Color32::WHITE);
        assert_eq!(on(Color32::from_rgb(40, 160, 90)), Color32::WHITE);
    }

    #[test]
    fn a_device_has_the_badges_that_it_earned() {
        let dev = |used, router| Dev {
            index: 0,
            ring: Ring::Direct,
            exit: true,
            used,
            router,
            path: None,
            flow: super::super::super::traffic::Flow::Unknown,
            hub: None::<Hub>,
        };
        assert_eq!(badges_of(&dev(false, None)), Badges::default());
        assert_eq!(badges_of(&dev(true, Some(false))), Badges { exit: true, router: false });
        assert_eq!(badges_of(&dev(false, Some(true))), Badges { exit: false, router: true });
    }
}
