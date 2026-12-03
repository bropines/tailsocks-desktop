//! Where the picture of the routes puts things, as numbers only, like
//! [`super::layout`], whose rings and levels it uses.
//!
//! It follows `routesScene` of Android (ui/TailnetMapSchemes.kt at a9dae8cc)
//! with its tests. Each section, such as the direct devices or those of one
//! relay, has an arc of its own, the first one at the top. Its devices are on
//! the outer rings, and the relay before them on the inner one. So no lines
//! cross. A place depends on who is there and how, and never on a speed.
//!
//! In Android an arc is as long as the number of its devices, and those
//! without room are left out, the quiet ones first. Here everybody is in a
//! "+120" of their section, so one large section must not take all the room:
//! an arc grows with the root of the number, and has a least length.

use super::layout::{Ellipse, Geometry, MAX_LEVEL, Placed, RINGS, SLOT, Spot, apart};

/// The room of a relay along the inner ring.
const HUB: f32 = 112.0;
/// That of a section without one along the first ring of the devices. Where
/// the ring bends, it needs more than [`SLOT`].
const PLAIN: f32 = SLOT * 1.2;

#[derive(Clone, Debug, Default, PartialEq)]
pub struct Section {
    /// Its devices are behind a relay.
    pub hub: bool,
    /// Never empty.
    pub devices: Vec<usize>,
}

/// The sections that have an arc, and how many devices are behind the relays
/// that have none. Those with the fewest devices go first.
fn choose(sections: &[Section], hub: f32, plain: f32) -> (Vec<usize>, usize) {
    let others = sections.iter().filter(|section| !section.hub).count();
    let room = |rest: usize| (((1.0 - plain * (others + rest) as f32) / hub).max(0.0)) as usize;
    let mut hubs: Vec<usize> = (0..sections.len()).filter(|n| sections[*n].hub).collect();
    if hubs.len() > room(0) {
        hubs.sort_by_key(|n| (std::cmp::Reverse(sections[*n].devices.len()), *n));
        hubs.truncate(room(1));
    }
    let left = |n: &usize| sections[*n].hub && !hubs.contains(n);
    let rest = (0..sections.len()).filter(left).map(|n| sections[n].devices.len()).sum();
    ((0..sections.len()).filter(|n| !left(n)).collect(), rest)
}

/// Places the sections in their order. The devices in each have theirs.
pub fn place(geometry: &Geometry, level: u32, sections: &[Section]) -> Vec<Placed> {
    let level = level.clamp(1, MAX_LEVEL) as f32;
    let rings: Vec<Ellipse> = (0..RINGS)
        .map(|ring| {
            let (rx, ry) = geometry.ring(ring);
            Ellipse::new(rx * level, ry * level)
        })
        .collect();
    let (hub, plain) = (HUB / rings[0].perimeter(), PLAIN / rings[1].perimeter());
    let (shown, rest) = choose(sections, hub, plain);

    // Each arc with its section. The last one may be for the rest.
    let mut arcs: Vec<(Option<usize>, f32)> =
        shown.iter().map(|n| (Some(*n), if sections[*n].hub { hub } else { plain })).collect();
    arcs.extend((rest > 0).then_some((None, plain)));
    let size = |section: &Option<usize>| section.map_or(0.0, |n| (sections[n].devices.len() as f32).sqrt());
    let free = 1.0 - arcs.iter().map(|(_, least)| least).sum::<f32>();
    let all = arcs.iter().map(|(section, _)| size(section)).sum::<f32>().max(1.0);
    for (section, length) in &mut arcs {
        *length += free.max(0.0) * size(section) / all;
    }

    let (cx, cy) = geometry.center();
    let mut out = Vec::new();
    let mut used: Vec<Vec<(f32, f32)>> = vec![Vec::new(); RINGS];
    let mut add = |used: &mut Vec<Vec<(f32, f32)>>, ring: usize, spot: Spot, (x, y): (f32, f32)| {
        used[ring].push((x, y));
        out.push(Placed { spot, x: cx + x / level, y: cy + y / level });
    };
    let mut start = arcs.first().map_or(0.0, |(_, length)| -length / 2.0);
    for (section, length) in arcs {
        let middle = start + length / 2.0;
        let Some(n) = section else {
            add(&mut used, 1, Spot::More { section: None, count: rest }, rings[1].point(middle));
            continue;
        };
        let Section { hub, devices } = &sections[n];
        if *hub {
            add(&mut used, 0, Spot::Hub(n), rings[0].point(middle));
        }
        let mut places = Vec::new();
        for ring in 1..RINGS {
            let left = devices.len() - places.len();
            // Half of the space to the next one is also at both ends, so it
            // is enough between two sections too.
            let mut count = left.min((length * rings[ring].perimeter() / SLOT) as usize);
            while count > 0 {
                let step = length / count as f32;
                let at = |j: usize| rings[ring].point(start + (j as f32 + 0.5) * step);
                let points: Vec<_> = (0..count).map(at).collect();
                // After three the curve has gone on. The others are those of
                // the sections before, also round the end.
                let inside = (0..count).all(|i| (i + 1..count.min(i + 4)).all(|j| apart(points[i], points[j])));
                if inside && points.iter().all(|point| used[ring].iter().all(|other| apart(*point, *other))) {
                    places.extend(points.into_iter().map(|point| (ring, point)));
                    break;
                }
                count -= 1;
            }
        }
        let room = places.len();
        for (j, (ring, point)) in places.into_iter().enumerate() {
            let last = j + 1 == room && devices.len() > room;
            let more = Spot::More { section: Some(n), count: devices.len() - j };
            add(&mut used, ring, if last { more } else { Spot::Device(devices[j]) }, point);
        }
        start += length;
    }
    out
}

#[cfg(test)]
mod tests {
    use super::*;

    /// Sections with this many devices each, with a relay or without one.
    fn sections(all: &[(bool, usize)]) -> Vec<Section> {
        let mut next = 0;
        all.iter()
            .map(|(hub, count)| {
                next += count;
                Section { hub: *hub, devices: (next - count..next).collect() }
            })
            .collect()
    }

    fn cases() -> Vec<Vec<(bool, usize)>> {
        let many = [vec![(false, 4)], vec![(true, 1); 30], vec![(false, 2), (false, 3)]].concat();
        vec![
            vec![],
            vec![(false, 1)],
            vec![(true, 1)],
            vec![(false, 4), (true, 1), (true, 1), (false, 1), (false, 3)],
            vec![(false, 3), (true, 2), (true, 5), (false, 500), (false, 500)],
            vec![(false, 300), (true, 300), (true, 300), (false, 100)],
            vec![(true, 1000)],
            many,
        ]
    }

    fn all(mut check: impl FnMut(&str, &Geometry, u32, &[Section], &[Placed])) {
        for aspect in [0.5, 1.0, 1.3, 1.79, 2.2, 4.0] {
            for case in cases() {
                for level in [1, 2, 5, MAX_LEVEL] {
                    let (geometry, sections) = (Geometry::new(aspect), sections(&case));
                    let placed = place(&geometry, level, &sections);
                    let head: Vec<_> = case.iter().take(6).collect();
                    check(&format!("{aspect} {head:?} level {level}"), &geometry, level, &sections, &placed);
                }
            }
        }
    }

    #[test]
    fn nothing_touches_and_all_of_it_is_on_the_map() {
        all(|at, geometry, level, _, placed| {
            let l = level as f32;
            let mut spots: Vec<_> = placed.iter().map(|p| (p.x * l, p.y * l)).collect();
            spots.push((geometry.center().0 * l, geometry.center().1 * l)); // this device
            for (i, a) in spots.iter().enumerate() {
                assert!(spots[i + 1..].iter().all(|b| apart(*a, *b)), "{at}: {:?} of {}", placed.get(i), spots.len());
            }
            assert!(placed.iter().all(|p| p.x > 0.0 && p.x < geometry.width && p.y > 0.0 && p.y < geometry.height));
        });
    }

    #[test]
    fn everybody_is_there_once_or_in_a_number() {
        all(|at, _, _, sections, placed| {
            let count: usize = sections.iter().map(|section| section.devices.len()).sum();
            let (mut seen, mut more) = (vec![0; count], 0);
            for p in placed {
                match p.spot {
                    Spot::Device(n) => seen[n] += 1,
                    Spot::More { count, .. } => more += count,
                    Spot::Hub(n) => assert!(sections[n].hub, "{at}"),
                    other @ Spot::Group { .. } => panic!("{other:?}"),
                }
            }
            assert!(seen.iter().all(|times| *times <= 1), "{at}: one is there twice");
            assert_eq!(seen.iter().sum::<usize>() + more, count, "{at}");
        });
    }

    /// A relay is between this device and its own, which are all in its arc.
    #[test]
    fn a_relay_is_before_its_devices() {
        all(|at, geometry, _, sections, placed| {
            let (cx, cy) = geometry.center();
            let from = |p: &Placed| (p.x - cx, p.y - cy);
            for p in placed {
                let (n, behind) = match p.spot {
                    Spot::Device(d) => (sections.iter().position(|s| s.devices.contains(&d)), true),
                    Spot::More { section, .. } => (section, true),
                    _ => (None, false),
                };
                let Some(n) = n.filter(|n| behind && sections[*n].hub) else { continue };
                let hub = placed.iter().find(|other| other.spot == Spot::Hub(n));
                let hub = from(hub.unwrap_or_else(|| panic!("{at}: {:?} has no relay", p.spot)));
                assert!(from(p).0.hypot(from(p).1) > hub.0.hypot(hub.1), "{at}");
            }
        });
    }

    #[test]
    fn the_direct_devices_are_around_the_top() {
        let geometry = Geometry::new(1.79);
        let placed = place(&geometry, 1, &sections(&[(false, 3), (true, 1), (true, 1), (false, 3)]));
        let direct: Vec<_> = placed.iter().filter(|p| matches!(p.spot, Spot::Device(0..3))).collect();
        let middle = direct.iter().map(|p| p.x).sum::<f32>() / direct.len() as f32;
        assert!(direct.len() == 3 && (middle - geometry.center().0).abs() < 1.0, "{middle}");
        assert!(direct.iter().all(|p| p.y < geometry.center().1));
    }

    #[test]
    fn many_relays_keep_the_fullest_and_zooming_in_shows_more() {
        let geometry = Geometry::new(1.79);
        let case = [vec![(false, 2)], vec![(true, 1); 20], vec![(true, 9)]].concat();
        let hubs = |level| {
            let placed = place(&geometry, level, &sections(&case));
            let rest = placed.iter().find_map(|p| match p.spot {
                Spot::More { section: None, count } => Some(count),
                _ => None,
            });
            assert!(placed.iter().any(|p| p.spot == Spot::Hub(21)), "the fullest one");
            let count = placed.iter().filter(|p| matches!(p.spot, Spot::Hub(_))).count();
            assert_eq!(rest, (count < 21).then_some(21 - count), "each of the others has one device");
            count
        };
        assert!((2..21).contains(&hubs(1)) && hubs(2) > hubs(1), "{} {}", hubs(1), hubs(2));
        assert_eq!(hubs(MAX_LEVEL), 21);
    }

    /// A thousand offline devices do not push the others out.
    #[test]
    fn a_large_section_leaves_room_for_the_others() {
        let placed = place(&Geometry::new(1.79), 1, &sections(&[(false, 3), (true, 2), (false, 1000)]));
        for device in 0..5 {
            assert!(placed.iter().any(|p| p.spot == Spot::Device(device)), "{device}");
        }
        assert!(placed.len() < 200, "{}", placed.len());
    }
}
