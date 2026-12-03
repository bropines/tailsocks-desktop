//! The tiles with the speed and the history. Something is asked for them only
//! while they can be seen on the home page, and not where they are arranged.

use eframe::egui::{Rect, Ui};
use tailsocks_backend::Account;

use super::Draw;
use crate::design::Tone;
use crate::home::layout::Kind;
use crate::home::tiles::Content;
use crate::screens::speed::glance::{About, Drawing, Key};

/// The room for the drawing, with the space under it.
pub(super) const DRAWING: f32 = 44.0;
const SPACE: f32 = 10.0;

pub(super) struct Live<'a> {
    key: Key,
    /// `None` in the first frame in which it can be seen.
    drawing: Option<&'a Drawing>,
}

impl<'a> Draw<'a> {
    /// Says in `content` what is known now, if the tile is such a one.
    pub(super) fn live(&self, kind: Kind, owner: Option<&Account>, content: &mut Content) -> Option<Live<'a>> {
        let about = match kind {
            Kind::Speed => About::Speed,
            Kind::History => About::History,
            _ => return None,
        };
        let account = owner?;
        let glance = self.glances.and_then(|all| all.get(about, &account.id));
        (content.tone, content.value) = (Tone::Unknown, self.text("home-unknown"));
        if let Some(glance) = glance {
            (content.tone, content.value) = (glance.tone, glance.value.clone());
            (content.detail, content.reason) = (glance.detail.clone(), glance.reason.clone());
        }
        Some(Live { key: (about, account.id.clone()), drawing: glance.map(|glance| &glance.drawing) })
    }

    /// Takes its room from the bottom of `inside`.
    pub(super) fn draw_live(&mut self, ui: &Ui, live: &Live, inside: &mut Rect) {
        let mut place = inside.shrink2(eframe::egui::vec2(SPACE, 0.0));
        place.min.y = inside.bottom() - DRAWING;
        place.max.y = inside.bottom() - SPACE;
        inside.max.y -= DRAWING;
        if ui.is_rect_visible(place.union(*inside)) {
            self.seen.push(live.key.clone());
            if let Some(drawing) = live.drawing {
                drawing.paint(ui.painter(), &self.t, place);
            }
        }
    }
}

#[cfg(test)]
mod tests {
    use serde_json::{Value, json};
    use tailsocks_backend::{Call, Link};

    use super::super::testing::{Window, two};
    use crate::home::layout::{Change, HomeView, List};
    use crate::ui::Page;

    fn window(tile: &str) -> Window {
        let mut accounts = two();
        accounts[0].node = Some(tailsocks_backend::Node::default());
        let mut window = Window::new(HomeView::One, accounts);
        window.time = Some(100.0);
        let add = Change::Add(List::One, tile.into());
        window.screen.general.change_home(HomeView::One, &["a1", "a2"], &add).unwrap();
        window
    }

    fn asked(window: &Window) -> usize {
        let calls = window.fake.calls.lock().unwrap();
        calls.iter().filter(|call| matches!(call, Call::Speed { .. } | Call::History { .. })).count()
    }

    fn push(window: &Window, answer: Value) {
        window.fake.answers.lock().unwrap().push(Ok(answer));
    }

    fn reading(at: i64, bytes: i64) -> Value {
        json!({"clock": "c", "run": "r", "at": at, "within": 90, "unix": at, "rx": {"direct": bytes}})
    }

    /// All that the tile says.
    fn says(window: &mut Window, tile: &str) -> String {
        window.ctx.enable_accesskit();
        window.settle();
        let title = if tile == "speed" { "Speed" } else { "Connection history" };
        window.heard.iter().find(|name| name.starts_with(title)).expect("the tile").clone()
    }

    fn later(window: &mut Window, seconds: f64) {
        *window.time.as_mut().unwrap() += seconds;
    }

    #[test]
    fn a_speed_needs_two_readings_with_their_times() {
        let mut window = window("speed");
        push(&window, reading(1, 1000));
        let first = says(&mut window, "speed");
        assert!(first.contains("Unknown") && first.contains("Needs two"), "{first}");
        later(&mut window, 2.1);
        push(&window, reading(2_000_001, 2_001_000));
        let second = says(&mut window, "speed");
        assert!(second.contains("1.0 MB") && second.contains("An average over 2.0 s"), "{second}");

        // Without its time, no speed.
        later(&mut window, 2.1);
        push(&window, json!({"run": "r", "rx": {"direct": 9_000_000}}));
        let without = says(&mut window, "speed");
        assert!(without.contains("Unknown") && !without.contains("MB"), "{without}");
        // Nor after the layer is gone, or the account is not connected.
        for lost in [true, false] {
            let mut window = self::window("speed");
            push(&window, reading(1, 0));
            says(&mut window, "speed");
            later(&mut window, 2.1);
            push(&window, reading(2_000_001, 2_000_000));
            assert!(says(&mut window, "speed").contains("1.0 MB"), "CONTROL");
            if lost {
                window.fake.view.lock().unwrap().link = Link::Connecting;
            } else {
                window.account = Some("a2".into());
            }
            window.frame(vec![]);
            let now = says(&mut window, "speed");
            assert!(now.contains("Unknown") && !now.contains("B/s"), "{lost}: {now}");
        }
    }

    #[test]
    fn only_a_tile_that_can_be_seen_asks() {
        for tile in ["speed", "history"] {
            let mut window = window(tile);
            window.page = Page::HomeEdit;
            window.settle();
            assert_eq!(asked(&window), 1, "{tile}: arranging shows the same page");
            window.page = Page::Home;
            window.settle();
            assert_eq!(asked(&window), 1, "{tile}");
            // Under the edge of the window.
            let mut window = self::window(tile);
            window.size = eframe::egui::vec2(560.0, 300.0);
            window.settle();
            assert_eq!(asked(&window), 0, "{tile}: it cannot be seen");
            window.size.y = 2400.0;
            window.settle();
            assert_eq!(asked(&window), 1, "{tile}");
            window.size.y = 300.0;
            window.settle();
            later(&mut window, 600.0);
            window.settle();
            assert_eq!(asked(&window), 1, "{tile}: not any more");
        }
        let mut window = Window::new(HomeView::Phone, two());
        window.settle();
        assert_eq!(asked(&window), 0, "as on Android, they are not there at first");
    }

    #[test]
    fn the_history_says_how_long_nobody_watched() {
        let mut window = window("history");
        let now = 1_790_000_000_000_i64;
        push(&window, json!({"now": now, "events": [{"at": now - 3_600_000, "kind": "connected"}]}));
        let says_now = says(&mut window, "history");
        for part in ["Connected 100%", "6 h", "Nobody watched for 5 h"] {
            assert!(says_now.contains(part), "{part}: {says_now}");
        }
        let mut window = self::window("history");
        push(&window, json!({"now": now, "events": []}));
        let nothing = says(&mut window, "history");
        assert!(nothing.contains("Nothing was watched yet") && !nothing.contains('%'), "{nothing}");
        assert!(!nothing.contains("It was off"));
        // The layer is gone.
        window.fake.view.lock().unwrap().link = Link::Connecting;
        assert!(says(&mut window, "history").contains("Unknown"));
    }
}
