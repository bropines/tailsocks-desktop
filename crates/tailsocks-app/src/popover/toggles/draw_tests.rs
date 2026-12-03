use eframe::egui::{Event, Modifiers, PointerButton, vec2};
use pinus_egui_kit::theme::Preset;
use tailsocks_backend::Call;

use super::super::model::Place;
use super::*;
use crate::design::parts::testing::{Window, middle, press};
use crate::popover::place::WIDTH;
use crate::ui::Page;

fn tile(kind: Kind, press: Press) -> Tile {
    Tile {
        kind,
        title: format!("T {}", kind.id()),
        icon: Icon::Shield,
        tone: Tone::Good,
        line: "a line that is long enough to need its second row in a narrow tile".into(),
        on: Some(true),
        greyed: false,
        press,
        open: Place::Page(Page::Home, String::new()),
        error: None,
    }
}

fn on() -> Act {
    Act::Calls(vec![Call::TunOn {}])
}

fn grid() -> Grid {
    let question =
        Question { title: "Really?".into(), texts: vec!["It changes much.".into()], yes: "Yes".into(), danger: false };
    let choices = vec![
        Choice { text: "One".into(), chosen: true, press: Press::None(String::new()) },
        Choice { text: "Two".into(), chosen: false, press: Press::Act(Act::Send) },
    ];
    let mut greyed = tile(Kind::Agents, Press::None("not here".into()));
    greyed.greyed = true;
    Grid {
        tiles: vec![
            tile(Kind::KillSwitch, Press::Act(on())),
            tile(Kind::Mode, Press::Ask(question, on())),
            tile(Kind::ExitNode, Press::Choose(choices)),
            tile(Kind::Lan, Press::Open),
            greyed,
        ],
        scope: Default::default(),
    }
}

fn draw(window: &mut Window, state: &mut State, grid: &Grid, events: Vec<Event>) -> Option<Click> {
    window.frame(events, |ui, t, i18n| super::ui(ui, t, i18n, grid, state))
}

fn click(window: &mut Window, state: &mut State, grid: &Grid, name: &str) -> Option<Click> {
    let at = middle(window.named(name));
    let mut wanted = None;
    for event in press(at) {
        wanted = wanted.or(draw(window, state, grid, vec![event]));
    }
    wanted
}

fn name(kind: Kind) -> String {
    format!("T {}: a line that is long enough to need its second row in a narrow tile", kind.id())
}

#[test]
fn every_kind_of_tile_does_its_part() {
    let (mut window, mut state, grid) = (Window::new(Preset::Mac, "en", vec2(WIDTH, 900.0)), State::default(), grid());
    draw(&mut window, &mut state, &grid, vec![]);
    assert_eq!(click(&mut window, &mut state, &grid, &name(Kind::KillSwitch)), Some(Click::Do(Kind::KillSwitch, on())));
    assert_eq!(click(&mut window, &mut state, &grid, &name(Kind::Lan)), Some(Click::Open(Kind::Lan)));
    assert_eq!(click(&mut window, &mut state, &grid, &name(Kind::Agents)), None, "greyed");

    // A question first, as on the page.
    assert_eq!(click(&mut window, &mut state, &grid, &name(Kind::Mode)), None);
    draw(&mut window, &mut state, &grid, vec![]);
    assert!(window.shows("Really?") && window.shows("It changes much."));
    assert_eq!(click(&mut window, &mut state, &grid, "Cancel"), None);
    draw(&mut window, &mut state, &grid, vec![]);
    assert!(!window.shows("Really?"));
    click(&mut window, &mut state, &grid, &name(Kind::Mode));
    draw(&mut window, &mut state, &grid, vec![]);
    assert_eq!(click(&mut window, &mut state, &grid, "Yes"), Some(Click::Do(Kind::Mode, on())));

    // A list.
    draw(&mut window, &mut state, &grid, vec![]);
    click(&mut window, &mut state, &grid, &name(Kind::ExitNode));
    draw(&mut window, &mut state, &grid, vec![]);
    assert!(window.shows("Two"));
    assert_eq!(click(&mut window, &mut state, &grid, "Two"), Some(Click::Do(Kind::ExitNode, Act::Send)));
}

#[test]
fn a_right_click_and_a_long_press_open_the_page() {
    let (mut window, mut state, grid) = (Window::new(Preset::Mac, "en", vec2(WIDTH, 900.0)), State::default(), grid());
    draw(&mut window, &mut state, &grid, vec![]);
    let at = middle(window.named(&name(Kind::KillSwitch)));
    let button = |pressed| Event::PointerButton {
        pos: at,
        button: PointerButton::Secondary,
        pressed,
        modifiers: Modifiers::NONE,
    };
    let mut wanted = None;
    for event in [Event::PointerMoved(at), button(true), button(false)] {
        wanted = wanted.or(draw(&mut window, &mut state, &grid, vec![event]));
    }
    assert_eq!(wanted, Some(Click::Open(Kind::KillSwitch)));

    // Held for longer than LONG: the page, and the release is no click.
    let primary =
        |pressed| Event::PointerButton { pos: at, button: PointerButton::Primary, pressed, modifiers: Modifiers::NONE };
    draw(&mut window, &mut state, &grid, vec![Event::PointerMoved(at)]);
    draw(&mut window, &mut state, &grid, vec![primary(true)]);
    // Each frame without a time of its own is a 60th of a second later.
    let mut opened = None;
    for _ in 0..60 {
        opened = opened.or(draw(&mut window, &mut state, &grid, vec![]));
    }
    assert_eq!(opened, Some(Click::Open(Kind::KillSwitch)));
    assert_eq!(draw(&mut window, &mut state, &grid, vec![primary(false)]), None);
    assert_eq!(state.held, None);
}

#[test]
fn nothing_is_cut_off() {
    for preset in [Preset::Mac, Preset::Fluent] {
        for language in ["en", "ru", "ja"] {
            let mut window = Window::new(preset, language, vec2(WIDTH - 26.0, 900.0));
            let mut state = State::default();
            draw(&mut window, &mut state, &grid(), vec![]);
            window.assert_fits(&format!("{preset:?} {language}"));
            state.editing = true;
            draw(&mut window, &mut state, &grid(), vec![]);
            window.assert_fits(&format!("{preset:?} {language}, editing"));
        }
    }
}

#[test]
fn the_editor_adds_removes_and_moves() {
    let mut window = Window::new(Preset::Mac, "en", vec2(WIDTH, 900.0));
    let kinds = [Kind::KillSwitch, Kind::Mode];
    let mut edit = |name: &str| {
        let mut out = None;
        window.frame(vec![], |ui, t, i18n| drop(editor(ui, t, i18n, &kinds)));
        let at = middle(window.named(name));
        for event in press(at) {
            out = out.or(window.frame(vec![event], |ui, t, i18n| editor(ui, t, i18n, &kinds)));
        }
        out
    };
    assert_eq!(edit("Add: MCP (agents)"), Some(vec![Kind::KillSwitch, Kind::Mode, Kind::Agents]));
    assert_eq!(edit("Remove: Kill switch"), Some(vec![Kind::Mode]));
    assert_eq!(edit("Move up: Mode"), Some(vec![Kind::Mode, Kind::KillSwitch]));
    assert_eq!(edit("Back to the usual ones"), Some(Kind::DEFAULTS.to_vec()));
}

#[test]
fn edit_and_done_switch_the_editor() {
    let (mut window, mut state, grid) = (Window::new(Preset::Mac, "en", vec2(WIDTH, 900.0)), State::default(), grid());
    draw(&mut window, &mut state, &grid, vec![]);
    click(&mut window, &mut state, &grid, "Edit");
    assert!(state.editing);
    draw(&mut window, &mut state, &grid, vec![]);
    assert!(window.shows("1. Kill switch") && window.shows("Done"));
    click(&mut window, &mut state, &grid, "Done");
    assert!(!state.editing);
}
