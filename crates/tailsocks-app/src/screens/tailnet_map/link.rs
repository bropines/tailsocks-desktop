//! The line of a way that is used, and the speed in words. The faster the
//! traffic, the wider the line, with the scale of Android's `linkWeight`
//! (ui/TailnetMapLayout.kt at a9dae8cc). A line of dashes is a way whose speed
//! is not known, so it looks unlike one without traffic, also without colours.

use eframe::egui::{Color32, Painter, Pos2, Shape, Stroke};

use crate::screens::nodes;
use crate::screens::speed::rate;
use crate::screens::traffic::Flow;
use crate::ui::Cx;

/// Such a speed has the widest line.
const FULL: f64 = 10_000_000.0;
/// What is slower has the thinnest: a keepalive is no traffic.
const NONE: f64 = 1000.0;
const THIN: f32 = 1.0;
const WIDE: f32 = 6.0;

/// From 0 to 1, for bytes per second. The speeds differ so much that only a
/// logarithm shows more than the fastest.
pub fn weight(speed: f64) -> f32 {
    if speed <= NONE {
        return 0.0;
    }
    ((speed / NONE).ln() / (FULL / NONE).ln()).clamp(0.0, 1.0) as f32
}

/// The width, or `None` for dashes.
pub fn width(speed: Option<f64>) -> Option<f32> {
    speed.map(|speed| THIN + (WIDE - THIN) * weight(speed))
}

pub fn paint(painter: &Painter, (from, to): (Pos2, Pos2), color: Color32, speed: Option<f64>) {
    match width(speed) {
        Some(width) => _ = painter.line_segment([from, to], Stroke::new(width, color)),
        None => painter.extend(Shape::dashed_line(&[from, to], Stroke::new(THIN, color), 4.0, 4.0)),
    }
}

/// The speed, if it is known and not zero.
pub fn speed(cx: &Cx, flow: Flow) -> Option<String> {
    match flow {
        Flow::Known { rx, tx } if !flow.is_quiet() => {
            Some(cx.i18n.tf("speed-tile", &[("rx", rate(cx.i18n, rx).into()), ("tx", rate(cx.i18n, tx).into())]))
        }
        _ => None,
    }
}

/// For the tooltip of a device whose way is used. `time` is of the plan.
pub fn details(cx: &Cx, flow: Flow, time: Option<i64>) -> String {
    let Some(time) = time.filter(|_| flow != Flow::Unknown) else { return cx.t("tmap-speed-unknown") };
    let seconds = format!("{:.1}", time as f64 / 1e6);
    let average = cx.i18n.tf("speed-tile-time", &[("seconds", seconds.into())]);
    nodes::join(&[speed(cx, flow).unwrap_or_else(|| cx.t("tmap-speed-none")), average])
}

#[cfg(test)]
mod tests {
    use super::*;

    /// The cases of Android's test.
    #[test]
    fn the_weight_grows_with_the_speed_and_has_both_ends() {
        assert_eq!((weight(0.0), weight(1000.0)), (0.0, 0.0));
        assert_eq!((weight(10_000_000.0), weight(1e12)), (1.0, 1.0));
        let some = [2e3, 1e4, 1e5, 1e6, 5e6].map(weight);
        assert!(some.windows(2).all(|two| two[0] < two[1]) && some[0] > 0.0 && some[4] < 1.0, "{some:?}");
        assert!((weight(1e5) - 0.5).abs() < 0.01, "half of the way, as a logarithm");
    }

    #[test]
    fn an_unknown_speed_has_no_width() {
        assert_eq!(width(Flow::Unknown.total()), None);
        assert_eq!(width(Flow::Known { rx: 0.0, tx: 0.0 }.total()), Some(THIN));
        assert_eq!(width(Flow::Known { rx: 6e6, tx: 6e6 }.total()), Some(WIDE));
    }
}
