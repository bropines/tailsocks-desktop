//! Which columns a row of the list of devices has, when the list has the whole
//! width: name, OS, address, last seen or ping, state, and the button that
//! copies.

/// The widths of the columns that can be left out.
pub const OS: f32 = 64.0;
pub const ADDRESS: f32 = 108.0;
pub const TIME: f32 = 84.0;
/// Between two columns.
pub const GAP: f32 = 8.0;
/// The name always gets this much, or more.
pub const NAME_LEAST: f32 = 130.0;

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub struct Columns {
    pub os: bool,
    pub address: bool,
    pub time: bool,
}

/// The columns that fit in a row `inner` wide, when the state needs `state`
/// and the button `copy`. The name is the one that gets what is left. A short
/// row loses the OS first, then the address, and last the time: none comes
/// back before those that are more important.
pub fn columns(inner: f32, state: f32, copy: f32) -> Columns {
    let mut left = inner - state - copy - 2.0 * GAP - NAME_LEAST;
    let mut fits = |width: f32| {
        let fits = left >= width + GAP;
        if fits {
            left -= width + GAP;
        } else {
            left = f32::NEG_INFINITY; // the ones after it do not fit either
        }
        fits
    };
    let time = fits(TIME);
    let address = fits(ADDRESS);
    let os = fits(OS);
    Columns { os, address, time }
}

#[cfg(test)]
mod tests {
    use super::*;

    const STATE: f32 = 85.0;
    const COPY: f32 = 28.0;

    fn at(inner: f32) -> Columns {
        columns(inner, STATE, COPY)
    }

    #[test]
    fn a_short_row_loses_the_os_first_then_the_address_then_the_time() {
        let all = Columns { os: true, address: true, time: true };
        assert_eq!(at(900.0), all);
        let without_os = Columns { os: false, ..all };
        let only_time = Columns { os: false, address: false, time: true };
        let none = Columns { os: false, address: false, time: false };
        let need = |c: Columns| {
            STATE
                + COPY
                + 2.0 * GAP
                + NAME_LEAST
                + [(c.time, TIME), (c.address, ADDRESS), (c.os, OS)]
                    .iter()
                    .filter(|(on, _)| *on)
                    .map(|(_, w)| w + GAP)
                    .sum::<f32>()
        };
        assert_eq!(at(need(all)), all);
        assert_eq!(at(need(all) - 0.5), without_os);
        assert_eq!(at(need(without_os)), without_os);
        assert_eq!(at(need(without_os) - 0.5), only_time);
        assert_eq!(at(need(only_time)), only_time);
        assert_eq!(at(need(only_time) - 0.5), none);
        assert_eq!(at(0.0), none);
        assert_eq!(at(f32::NAN), none, "not a number is no room");
    }

    #[test]
    fn a_wider_row_never_has_fewer_columns() {
        let count = |c: Columns| usize::from(c.os) + usize::from(c.address) + usize::from(c.time);
        let mut before = 0;
        for inner in (0..1200).map(|n| n as f32) {
            let now = count(at(inner));
            assert!(now >= before, "{inner}");
            before = now;
        }
        assert_eq!(before, 3);
    }

    #[test]
    fn the_smallest_regular_page_keeps_the_address() {
        // A page of 520 points has rows of about this width.
        let c = at(520.0 - 32.0);
        assert!(c.time && c.address && !c.os, "{c:?}");
    }
}
