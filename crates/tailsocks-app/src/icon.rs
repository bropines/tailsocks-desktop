//! Our mark, a sock, drawn in code for any size and state.

use eframe::egui;
use serde::{Deserialize, Serialize};

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum State {
    Off,
    /// At least one account's proxy is connected, and nothing is wrong.
    Connected,
    Problem,
}

type Rgb = [u8; 3];

const GREY: Rgb = [140, 146, 154];
const BLUE: Rgb = [38, 132, 232];
const ORANGE: Rgb = [240, 120, 20];

/// The distance to a thick line; inside it is negative. All shapes are in a
/// square of 1 by 1, with the zero at the top left.
fn line(p: [f32; 2], a: [f32; 2], b: [f32; 2], radius: f32) -> f32 {
    let (pa, ba) = ([p[0] - a[0], p[1] - a[1]], [b[0] - a[0], b[1] - a[1]]);
    let t = ((pa[0] * ba[0] + pa[1] * ba[1]) / (ba[0] * ba[0] + ba[1] * ba[1])).clamp(0.0, 1.0);
    (pa[0] - t * ba[0]).hypot(pa[1] - t * ba[1]) - radius
}

fn circle(p: [f32; 2], center: [f32; 2], radius: f32) -> f32 {
    (p[0] - center[0]).hypot(p[1] - center[1]) - radius
}

/// A box with round corners; `half` is half of its size.
fn block(p: [f32; 2], center: [f32; 2], half: [f32; 2], radius: f32) -> f32 {
    let [x, y] = [0, 1].map(|n| (p[n] - center[n]).abs() - half[n] + radius);
    x.max(0.0).hypot(y.max(0.0)) + x.max(y).min(0.0) - radius
}

fn sock(p: [f32; 2]) -> f32 {
    let cuff = block(p, [0.36, 0.15], [0.25, 0.11], 0.06);
    let leg = block(p, [0.36, 0.5], [0.19, 0.4], 0.02);
    let heel = circle(p, [0.36, 0.74], 0.2);
    let foot = line(p, [0.38, 0.75], [0.74, 0.75], 0.19);
    cuff.min(leg.max(p[1] - 0.74)).min(heel).min(foot)
}

/// The gap between the cuff and the leg.
fn seam(p: [f32; 2]) -> f32 {
    (p[1] - 0.29).abs() - 0.03
}

/// Draws `size` by `size` pixels of RGBA. `color` gets a point and a function
/// that says how much of the pixel a shape covers at this distance.
fn draw(size: u32, color: impl Fn([f32; 2], &dyn Fn(f32) -> f32) -> (Rgb, f32)) -> Vec<u8> {
    let pixel = 1.0 / size as f32;
    let cover = |distance: f32| (0.5 - distance / pixel).clamp(0.0, 1.0);
    let mut out = Vec::with_capacity((size * size * 4) as usize);
    for y in 0..size {
        for x in 0..size {
            let ([r, g, b], alpha) = color([(x as f32 + 0.5) * pixel, (y as f32 + 0.5) * pixel], &cover);
            out.extend([r, g, b, (alpha * 255.0).round() as u8]);
        }
    }
    out
}

/// The states differ in shape too: an outline, a full sock, and one with an
/// exclamation mark. `template` is for macOS, which chooses the colour.
pub fn tray(state: State, size: u32, template: bool) -> Vec<u8> {
    draw(size, |p, cover| {
        let full = cover(sock(p)) * (1.0 - cover(seam(p)));
        let (color, alpha) = match state {
            State::Off => (GREY, cover(sock(p)).min(1.0 - cover(sock(p) + 0.09))),
            State::Connected => (BLUE, full),
            State::Problem => {
                let badge = circle(p, [0.74, 0.27], 0.26);
                let mark = line(p, [0.74, 0.13], [0.74, 0.28], 0.045).min(circle(p, [0.74, 0.41], 0.05));
                let above = cover(badge) * (1.0 - cover(mark));
                let below = full * (1.0 - cover(badge - 0.07));
                (if above > 0.0 { ORANGE } else { BLUE }, above.max(below))
            }
        };
        (if template { [0; 3] } else { color }, alpha)
    })
}

/// The icon of the app, as in Android's picker and in its order.
#[derive(Clone, Copy, Debug, Default, PartialEq, Eq, Deserialize, Serialize)]
#[serde(rename_all = "snake_case")]
pub enum AppIcon {
    #[default]
    FoxSock,
    FlatCurl,
    LineTail,
    PixelSock,
    PixelFox,
    SleepyFox,
    FacetFox,
    SockThief,
    MeshPaw,
    Stocking,
    Pumpkin,
    Knit,
    HexTile,
}

/// Each with the message of its name and its file. `scripts/icons.py` makes
/// the files from those of the Android app.
pub const ALL: &[(AppIcon, &str, &[u8])] = &[
    (AppIcon::FoxSock, "look-icon-fox-sock", include_bytes!("../../../packaging/icon/fox_sock.png")),
    (AppIcon::FlatCurl, "look-icon-flat-curl", include_bytes!("../../../packaging/icon/flat_curl.png")),
    (AppIcon::LineTail, "look-icon-line-tail", include_bytes!("../../../packaging/icon/line_tail.png")),
    (AppIcon::PixelSock, "look-icon-pixel-sock", include_bytes!("../../../packaging/icon/pixel_sock.png")),
    (AppIcon::PixelFox, "look-icon-pixel-fox", include_bytes!("../../../packaging/icon/pixel_fox.png")),
    (AppIcon::SleepyFox, "look-icon-sleepy-fox", include_bytes!("../../../packaging/icon/sleepy_fox.png")),
    (AppIcon::FacetFox, "look-icon-facet-fox", include_bytes!("../../../packaging/icon/facet_fox.png")),
    (AppIcon::SockThief, "look-icon-sock-thief", include_bytes!("../../../packaging/icon/sock_thief.png")),
    (AppIcon::MeshPaw, "look-icon-mesh-paw", include_bytes!("../../../packaging/icon/mesh_paw.png")),
    (AppIcon::Stocking, "look-icon-stocking", include_bytes!("../../../packaging/icon/stocking.png")),
    (AppIcon::Pumpkin, "look-icon-pumpkin", include_bytes!("../../../packaging/icon/pumpkin.png")),
    (AppIcon::Knit, "look-icon-knit", include_bytes!("../../../packaging/icon/knit.png")),
    (AppIcon::HexTile, "look-icon-hex-tile", include_bytes!("../../../packaging/icon/hex_tile.png")),
];

impl AppIcon {
    /// The icon of the window, the taskbar and the Dock.
    pub fn picture(self) -> egui::IconData {
        let (_, _, png) = ALL.iter().find(|(icon, ..)| *icon == self).expect("ALL has all of them");
        let image = image::load_from_memory(png).expect("a test reads them all").into_rgba8();
        let (width, height) = image.dimensions();
        egui::IconData { rgba: image.into_raw(), width, height }
    }
}

#[cfg(test)]
mod tests {
    use std::collections::BTreeSet;

    use super::*;

    /// A file that is not here makes no error: the one of another icon would
    /// be there twice.
    #[test]
    fn every_icon_has_its_own_picture() {
        let mut different = BTreeSet::new();
        for (icon, text, _) in ALL {
            let picture = icon.picture();
            assert_eq!((picture.width, picture.height), (256, 256), "{icon:?}");
            let corner = picture.rgba[3];
            let middle = picture.rgba[(128 * 256 + 128) * 4 + 3];
            assert_eq!((corner, middle), (0, 255), "{icon:?}: free corners around a full picture");
            different.insert(picture.rgba);
            let name = serde_json::to_value(icon).unwrap();
            assert_eq!(format!("look-icon-{}", name.as_str().unwrap().replace('_', "-")), *text);
        }
        assert_eq!((different.len(), ALL.len()), (13, 13));
        assert_eq!(AppIcon::default(), AppIcon::FoxSock);
    }

    /// Without colours, as in the menu bar of macOS.
    #[test]
    fn states_differ_in_shape() {
        let [off, on, problem] = [State::Off, State::Connected, State::Problem]
            .map(|state| tray(state, 32, true).chunks(4).map(|pixel| pixel[3]).collect::<Vec<u8>>());
        let differ = |a: &[u8], b: &[u8]| a.iter().zip(b).filter(|(a, b)| a.abs_diff(**b) > 128).count();
        assert_eq!(off.len(), 32 * 32);
        assert!(differ(&off, &on) > 80);
        assert!(differ(&on, &problem) > 80);
        assert!(differ(&off, &problem) > 80);
    }
}
