//! The outline of the land, from the text in [`super::land_data`], once, in
//! world coordinates (see [`super::geo`]). Nothing is loaded from anywhere.

use std::sync::OnceLock;

use super::geo;
use super::land_data::PATH;

/// One ring of a coast with the box around it, to skip it or cut it by.
pub struct Ring {
    pub points: Vec<(f32, f32)>,
    pub left: f32,
    pub right: f32,
    pub top: f32,
    pub bottom: f32,
}

/// All of the land. It is read when the map is first drawn.
pub fn rings() -> &'static [Ring] {
    static RINGS: OnceLock<Vec<Ring>> = OnceLock::new();
    RINGS.get_or_init(|| parse(PATH))
}

/// Reads `M x y x y ... Z` for each ring, in degrees: longitude first. A ring
/// that is not right is left out, and the others stay, because they still
/// tell where the points are.
pub fn parse(path: &str) -> Vec<Ring> {
    let mut rings = Vec::new();
    for chunk in path.split(['M', 'm']) {
        let body = chunk.trim().trim_end_matches(['Z', 'z']);
        let values: Vec<Option<f64>> = body
            .split(|c: char| c.is_whitespace() || matches!(c, ',' | 'L' | 'l'))
            .filter(|v| !v.is_empty())
            .map(|v| v.parse().ok())
            .collect();
        // Fewer than three points enclose nothing.
        if !values.len().is_multiple_of(2)
            || values.len() < 6
            || values.iter().any(|v| v.is_none_or(|v| !v.is_finite()))
        {
            continue;
        }
        let points: Vec<(f32, f32)> =
            values.chunks(2).map(|pair| (geo::x(pair[0].unwrap_or(0.0)), geo::y(pair[1].unwrap_or(0.0)))).collect();
        let (mut left, mut right, mut top, mut bottom) = (f32::MAX, f32::MIN, f32::MAX, f32::MIN);
        for (x, y) in &points {
            (left, right, top, bottom) = (left.min(*x), right.max(*x), top.min(*y), bottom.max(*y));
        }
        rings.push(Ring { points, left, right, top, bottom });
    }
    rings
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn reads_the_baked_land() {
        let all = rings();
        assert!(all.len() >= 30, "{} rings", all.len());
        assert!(all.iter().all(|r| r.points.len() >= 4));
        // Everything is on the map, and the land is more than a corner of it.
        for ring in all {
            assert!(ring.left >= 0.0 && ring.right <= 1.0 && ring.top >= 0.0 && ring.bottom <= geo::height() + 1e-4);
        }
        let widest = all.iter().map(|r| r.right - r.left).fold(0.0, f32::max);
        assert!(widest > 0.3, "Eurasia is wide: {widest}");
        // Berlin is in Eurasia's box.
        let (bx, by) = (geo::x(13.4), geo::y(52.5));
        assert!(all.iter().any(|r| r.left <= bx && bx <= r.right && r.top <= by && by <= r.bottom));
    }

    #[test]
    fn a_ring_that_is_not_right_is_left_out_and_the_others_stay() {
        let rings = parse("M0 0 10 0 10 10Z M1 2 3Z M0,0 L10,0 L10,10 L0,10Z M1 1 2 2 x 3 4 4 5 5Z M5 5 6 5");
        assert_eq!(rings.len(), 2, "a triangle and a square");
        assert_eq!(rings[0].points.len(), 3);
        assert_eq!(rings[1].points.len(), 4);
        assert!(parse("").is_empty() && parse("garbage").is_empty());
    }
}
