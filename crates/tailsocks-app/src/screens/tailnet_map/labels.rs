//! Which names are drawn on the map. A name that is wanted (this device, the
//! exit node in use, the device that is chosen or under the pointer) is always
//! there. The others are drawn one by one, in their order, only where they
//! touch nothing that is already drawn. All of it is plain geometry in pixels.

use eframe::egui::Rect;

#[derive(Clone, Copy, Debug, PartialEq)]
pub struct Label {
    pub rect: Rect,
    /// It is drawn whatever it touches.
    pub wanted: bool,
}

/// A little air between two names.
const AIR: f32 = 3.0;

/// Which of `labels` are drawn. `marks` are the places of things that a name
/// must not cover, such as the dots. `inside` is the room of the map: a name
/// that is not whole in it is left out, unless it is wanted.
pub fn choose(labels: &[Label], marks: &[Rect], inside: Rect) -> Vec<bool> {
    let mut shown = vec![false; labels.len()];
    let mut taken: Vec<Rect> = Vec::new();
    for (n, label) in labels.iter().enumerate().filter(|(_, l)| l.wanted) {
        shown[n] = true;
        taken.push(label.rect);
    }
    for (n, label) in labels.iter().enumerate().filter(|(_, l)| !l.wanted) {
        let rect = label.rect.expand(AIR);
        let free = inside.contains_rect(label.rect)
            && !taken.iter().any(|other| other.intersects(rect))
            && !marks.iter().any(|mark| mark.intersects(label.rect));
        if free {
            shown[n] = true;
            taken.push(label.rect);
        }
    }
    shown
}

#[cfg(test)]
mod tests {
    use eframe::egui::{pos2, vec2};

    use super::*;

    fn at(x: f32, y: f32) -> Rect {
        Rect::from_min_size(pos2(x, y), vec2(40.0, 12.0))
    }

    fn room() -> Rect {
        Rect::from_min_size(pos2(0.0, 0.0), vec2(400.0, 300.0))
    }

    #[test]
    fn names_that_do_not_touch_are_all_drawn() {
        let all = [at(10.0, 10.0), at(100.0, 10.0), at(10.0, 100.0)].map(|rect| Label { rect, wanted: false });
        assert_eq!(choose(&all, &[], room()), [true, true, true]);
    }

    #[test]
    fn of_two_names_that_touch_the_first_stays() {
        let all = [at(10.0, 10.0), at(30.0, 12.0)].map(|rect| Label { rect, wanted: false });
        assert_eq!(choose(&all, &[], room()), [true, false]);
        // Only a little air between them is enough to leave one out.
        let near = [at(10.0, 10.0), at(51.0, 10.0)].map(|rect| Label { rect, wanted: false });
        assert_eq!(choose(&near, &[], room()), [true, false]);
    }

    #[test]
    fn a_wanted_name_wins_whatever_its_place_in_the_order() {
        let all = [Label { rect: at(10.0, 10.0), wanted: false }, Label { rect: at(20.0, 10.0), wanted: true }];
        assert_eq!(choose(&all, &[], room()), [false, true]);
        // And it is drawn even where it is not whole in the room, or over a dot.
        let out = [Label { rect: at(380.0, 10.0), wanted: true }];
        assert_eq!(choose(&out, &[at(380.0, 10.0)], room()), [true]);
    }

    #[test]
    fn a_name_does_not_cover_a_dot_nor_leave_the_map() {
        let all = [Label { rect: at(10.0, 10.0), wanted: false }, Label { rect: at(380.0, 50.0), wanted: false }];
        assert_eq!(choose(&all, &[at(20.0, 15.0)], room()), [false, false]);
    }

    #[test]
    fn the_choice_does_not_depend_on_anything_but_its_arguments() {
        let all: Vec<Label> = (0..60)
            .map(|n| Label { rect: at((n % 10) as f32 * 30.0, (n / 10) as f32 * 20.0), wanted: n == 7 })
            .collect();
        let first = choose(&all, &[], room());
        assert_eq!(first, choose(&all, &[], room()));
        assert!(first[7]);
        // No two drawn names touch, except those that were wanted.
        let drawn: Vec<Rect> = all.iter().zip(&first).filter(|(_, s)| **s).map(|(l, _)| l.rect).collect();
        for (i, a) in drawn.iter().enumerate() {
            assert!(drawn[i + 1..].iter().all(|b| !a.intersects(*b)));
        }
    }
}
