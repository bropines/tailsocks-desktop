//! The quick toggles in the popover: tiles as in the quick settings of
//! Android, the question of a page where it has one, and the editor of the
//! list, which the settings page has too.

use eframe::egui::text::LayoutJob;
use eframe::egui::{
    Align, Button, CornerRadius, Frame, Label, Layout, Margin, Popup, Rect, Response, RichText, Role, Sense, Stroke,
    TextStyle, Ui, Vec2, WidgetInfo, pos2, vec2,
};

use super::chosen::{Edit, Kind, edit};
use super::model::{Act, Choice, Grid, Press, Question, Tile};
use super::run::Click;
use crate::design::parts::{self, LaidTile};
use crate::design::{Icon, Tokens, Tone, fonts, motion};
use crate::i18n::I18n;

/// What the user does in the toggles that is not a click yet.
#[derive(Default)]
pub struct State {
    pub editing: bool,
    /// The question of a page, before its act.
    asking: Option<(Kind, Question, Act)>,
    /// The tile whose long press has opened its page, until the button is up.
    held: Option<Kind>,
}

/// How long a press opens the full page, in seconds.
pub const LONG: f64 = 0.5;
const HEIGHT: f32 = 56.0;
const GAP: f32 = 8.0;
const PAD: f32 = 10.0;
const ICON: f32 = 18.0;

pub fn ui(ui: &mut Ui, t: &Tokens, i18n: &I18n, grid: &Grid, state: &mut State) -> Option<Click> {
    let mut clicked = None;
    ui.horizontal(|ui| {
        ui.label(RichText::new(i18n.t("traypop-qt-title")).strong());
        ui.with_layout(Layout::right_to_left(Align::Center), |ui| {
            let text = i18n.t(if state.editing { "traypop-qt-done" } else { "traypop-qt-edit" });
            if ui.add(parts::button(t, &text, false)).clicked() {
                state.editing = !state.editing;
                state.asking = None;
            }
        });
    });
    if state.editing {
        let kinds: Vec<Kind> = grid.tiles.iter().map(|tile| tile.kind).collect();
        return editor(ui, t, i18n, &kinds).map(Click::Edit);
    }
    if !grid.scope.choices.is_empty() {
        clicked = scope(ui, t, i18n, grid);
    }
    if let Some((kind, question, act)) = state.asking.clone() {
        match ask(ui, t, i18n, &question) {
            Some(true) => {
                state.asking = None;
                return Some(Click::Do(kind, act));
            }
            Some(false) => state.asking = None,
            None => {}
        }
    }
    if grid.tiles.is_empty() {
        parts::hint(ui, t, &i18n.t("traypop-qt-empty"));
    }
    let width = ((ui.available_width() - GAP) / 2.0).floor();
    for row in grid.tiles.chunks(2) {
        ui.horizontal(|ui| {
            ui.spacing_mut().item_spacing.x = GAP;
            for tile in row {
                let wanted = ui.push_id(tile.kind.id(), |ui| one(ui, t, i18n, tile, width, state)).inner;
                clicked = clicked.take().or(wanted);
            }
        });
    }
    for tile in &grid.tiles {
        if let Some(error) = &tile.error {
            parts::status(ui, t, Tone::Bad, &format!("{}: {error}", tile.title));
        }
    }
    clicked
}

/// The account of the toggles that belong to one.
fn scope(ui: &mut Ui, t: &Tokens, i18n: &I18n, grid: &Grid) -> Option<Click> {
    let scope = &grid.scope;
    let current = scope.choices.iter().find(|(id, _)| *id == scope.chosen).map(|(_, name)| name.clone());
    let mut chosen = None;
    ui.horizontal(|ui| {
        ui.label(i18n.t("traypop-qt-account"));
        let width = ui.available_width();
        parts::combo(t, "quick toggles account", width).selected_text(current.unwrap_or_default()).show_ui(ui, |ui| {
            for (id, name) in &scope.choices {
                if parts::selectable(ui, t, *id == scope.chosen, name).clicked() && *id != scope.chosen {
                    chosen = Some(Click::Scope(id.clone()));
                }
            }
        });
    });
    chosen
}

/// The same question as on the page. `Some(true)` is the yes.
fn ask(ui: &mut Ui, t: &Tokens, i18n: &I18n, question: &Question) -> Option<bool> {
    let tone = if question.danger { Tone::Warn } else { Tone::Info };
    parts::notice(ui, t, tone, &question.title, |ui| {
        for text in &question.texts {
            ui.add(Label::new(text).wrap());
        }
        ui.horizontal_wrapped(|ui| {
            let yes = ui.add(parts::button(t, &question.yes, !question.danger)).clicked();
            let no = ui.add(parts::button(t, &i18n.t("app-cancel"), false)).clicked();
            (yes || no).then_some(yes)
        })
        .inner
    })
}

/// One tile. A click does its act, or opens its list or question; a right
/// click or a long press opens its page.
fn one(ui: &mut Ui, t: &Tokens, i18n: &I18n, tile: &Tile, width: f32, state: &mut State) -> Option<Click> {
    let usable = !matches!(tile.press, Press::None(_));
    let (rect, response) = ui.allocate_exact_size(vec2(width, HEIGHT), Sense::click());
    let name = format!("{}: {}", tile.title, tile.line);
    response.widget_info(|| WidgetInfo::labeled(Role::Button, usable, &name));
    let ctx = ui.ctx().clone();
    let (now, down) = ui.input(|i| (i.time, i.pointer.any_down()));
    let mut wanted = None;
    if !down && state.held == Some(tile.kind) {
        state.held = None;
        return None; // the release of a long press is no click
    }
    let start = ui.input(|i| i.pointer.press_start_time());
    if response.is_pointer_button_down_on() && state.held.is_none() {
        match start {
            Some(at) if now - at >= LONG => {
                state.held = Some(tile.kind);
                wanted = Some(Click::Open(tile.kind));
            }
            Some(at) => ctx.request_repaint_after(std::time::Duration::from_secs_f64(LONG - (now - at) + 0.01)),
            None => {}
        }
    }
    if response.secondary_clicked() {
        wanted = Some(Click::Open(tile.kind));
    }
    paint(ui, t, tile, rect, &response);
    let response = response.on_hover_text(format!("{name}\n{}", i18n.t("traypop-qt-more")));
    if wanted.is_some() || state.held == Some(tile.kind) {
        return wanted;
    }
    match &tile.press {
        Press::None(_) => None,
        Press::Open => response.clicked().then_some(Click::Open(tile.kind)),
        Press::Act(act) => response.clicked().then(|| Click::Do(tile.kind, act.clone())),
        Press::Ask(question, act) => {
            if response.clicked() {
                state.asking = Some((tile.kind, question.clone(), act.clone()));
            }
            None
        }
        Press::Choose(choices) => {
            let mut chosen = None;
            Popup::menu(&response).width(width.max(180.0)).show(|ui| {
                for choice in choices {
                    chosen = chosen.take().or(choose(ui, t, tile.kind, choice, state));
                }
            });
            chosen
        }
    }
}

fn choose(ui: &mut Ui, t: &Tokens, kind: Kind, choice: &Choice, state: &mut State) -> Option<Click> {
    let usable = !matches!(choice.press, Press::None(_));
    let response = ui.add_enabled_ui(usable, |ui| parts::selectable(ui, t, choice.chosen, &choice.text)).inner;
    let response = match &choice.press {
        Press::None(why) if !why.is_empty() => response.on_disabled_hover_text(why),
        _ => response,
    };
    if !response.clicked() || choice.chosen {
        return None;
    }
    ui.close();
    match &choice.press {
        Press::Act(act) => Some(Click::Do(kind, act.clone())),
        Press::Ask(question, act) => {
            state.asking = Some((kind, question.clone(), act.clone()));
            None
        }
        Press::Open => Some(Click::Open(kind)),
        Press::None(_) | Press::Choose(_) => None,
    }
}

fn paint(ui: &Ui, t: &Tokens, tile: &Tile, rect: Rect, response: &Response) {
    let ctx = ui.ctx();
    let id = response.id;
    let on = motion::toggle(ctx, id, tile.on == Some(true) && !tile.greyed);
    let base = motion::mix(t.inner, t.accent, on);
    let pressed = response.is_pointer_button_down_on();
    let fill = LaidTile::fill(ctx, t, id, base, response.hovered() && !tile.greyed, pressed);
    let mut painter = ui.painter_at(rect.expand(3.0));
    if tile.greyed {
        painter.multiply_opacity(0.55);
    }
    let radius = CornerRadius::same(t.radius.max(8));
    painter.rect_filled(rect, radius, fill);
    if on < 1.0 {
        painter.rect_stroke(
            rect,
            radius,
            Stroke::new(1.0, t.stroke.gamma_multiply(1.0 - on)),
            eframe::egui::StrokeKind::Inside,
        );
    }
    let (text, weak) = (motion::mix(t.text, t.on_accent, on), motion::mix(t.weak, t.on_accent, on));
    let icon = Rect::from_min_size(rect.min + vec2(PAD, PAD), Vec2::splat(ICON));
    tile.icon.paint(&painter, icon, motion::mix(t.icon, t.on_accent, on));
    let left = icon.right() + 8.0;
    let choose = matches!(tile.press, Press::Choose(_));
    let right = rect.right() - PAD - if choose { 14.0 } else { 0.0 };
    let width = (right - left).max(20.0);
    let body = TextStyle::Body.resolve(ui.style());
    let small = TextStyle::Small.resolve(ui.style());
    let title = parts::lines(
        &painter,
        LayoutJob::simple(tile.title.clone(), fonts::semibold(ui.style(), body.size), text, width),
        width,
        1,
    );
    painter.galley(pos2(left, rect.top() + PAD - 1.0), title.clone(), text);
    let mut at = pos2(left, rect.top() + PAD + title.size().y + 2.0);
    if tile.tone != Tone::Plain && on < 0.5 {
        let dot = Rect::from_center_size(pos2(at.x + 3.5, at.y + small.size / 2.0 + 1.0), Vec2::splat(7.0));
        painter.circle_filled(dot.center(), 3.5, t.tone(tile.tone));
        at.x += 11.0;
    }
    let line_width = (right - at.x).max(20.0);
    let line = parts::lines(&painter, LayoutJob::simple(tile.line.clone(), small, weak, line_width), line_width, 2);
    painter.galley(at, line, weak);
    if choose {
        let down = Rect::from_center_size(pos2(rect.right() - PAD - 5.0, rect.center().y), Vec2::splat(12.0));
        Icon::Down.paint(&painter, down, weak);
    }
    if response.has_focus() {
        parts::focus_ring(&painter, t, rect, t.radius.max(8));
    }
}

/// The list of toggles with their order, and what can be added. Returns the
/// new list after a change.
pub fn editor(ui: &mut Ui, t: &Tokens, i18n: &I18n, kinds: &[Kind]) -> Option<Vec<Kind>> {
    let mut wanted = None;
    let frame =
        Frame::new().fill(t.inner).corner_radius(CornerRadius::same(t.radius.max(6))).inner_margin(Margin::same(8));
    frame.show(ui, |ui| {
        ui.set_width(ui.available_width());
        if kinds.is_empty() {
            parts::hint(ui, t, &i18n.t("traypop-qt-empty"));
        }
        for (n, &kind) in kinds.iter().enumerate() {
            let title = i18n.t(&kind.title());
            ui.horizontal(|ui| {
                let icon = ui.allocate_space(Vec2::splat(ICON)).1;
                super::model::icon(kind).paint(ui.painter(), icon, t.icon);
                ui.label(format!("{}. {title}", n + 1)); // the order, and no title of a setting
                ui.with_layout(Layout::right_to_left(Align::Center), |ui| {
                    let named = |id: &str| i18n.tf(id, &[("name", title.clone().into())]);
                    if parts::icon_button(ui, t, Icon::Minus, &named("traypop-qt-remove"), true).clicked() {
                        wanted = Some(Edit::Remove(kind));
                    }
                    if parts::icon_button(ui, t, Icon::Down, &named("traypop-qt-down"), n + 1 < kinds.len()).clicked() {
                        wanted = Some(Edit::Down(kind));
                    }
                    if parts::icon_button(ui, t, Icon::Up, &named("traypop-qt-up"), n > 0).clicked() {
                        wanted = Some(Edit::Up(kind));
                    }
                });
            });
        }
    });
    let rest: Vec<Kind> = Kind::ALL.into_iter().filter(|kind| !kinds.contains(kind)).collect();
    if !rest.is_empty() {
        ui.label(RichText::new(i18n.t("traypop-qt-add")).strong());
        ui.horizontal_wrapped(|ui| {
            for kind in rest {
                let title = i18n.t(&kind.title());
                let text = format!("+ {title}");
                let button = Button::new(text);
                let response = ui.add(button);
                response.widget_info(|| {
                    WidgetInfo::labeled(
                        Role::Button,
                        true,
                        i18n.tf("traypop-qt-add-one", &[("name", title.clone().into())]),
                    )
                });
                if response.clicked() {
                    wanted = Some(Edit::Add(kind));
                }
            }
        });
    }
    if kinds != Kind::DEFAULTS && ui.add(parts::button(t, &i18n.t("traypop-qt-defaults"), false)).clicked() {
        wanted = Some(Edit::Defaults);
    }
    wanted.map(|change| edit(kinds, change))
}

#[cfg(test)]
#[path = "draw_tests.rs"]
mod tests;
