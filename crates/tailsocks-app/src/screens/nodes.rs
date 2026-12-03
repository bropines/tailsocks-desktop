//! What the devices and the exit nodes screens share: the account they show,
//! and finding, sorting and drawing its devices.

use eframe::egui::{self, Align, Color32, Label, Layout, Rect, Response, Sense, TextStyle, Ui, Vec2, vec2};
use tailsocks_backend::{Account, Link, Node, Process};

use crate::design::layout::Class;
use crate::design::{Icon, OsIcon, Tokens, Tone, os_icons, parts};
use crate::home::tiles::{Home, SystemProxy};
use crate::ui::{Cx, Page};

mod columns;
mod find;
mod menu;
mod places;
mod rows;
#[cfg(test)]
pub mod testing;

pub use columns::{ADDRESS, Columns, OS, TIME, columns};
#[cfg(test)]
pub use find::find;
pub use find::{Cache, Empty, Filter, Found, Kind, Sort, is_mullvad, is_tailsocks};
pub use menu::{MenuRow, filter_button, more_button};
pub use places::{Country, Line, Tree, cut, region};
pub use rows::{Place, columns_of, flat_row, join, line, mark, row, rows};

/// The end of this device's name that all devices of its tailnet share.
pub fn domain(account: &Account) -> &str {
    account.node.as_ref().and_then(|n| n.name.split_once('.')).map_or("", |(_, domain)| domain)
}

/// The name without the tailnet's domain. A device that is shared from another
/// tailnet keeps its full name.
pub fn short_name<'a>(node: &'a Node, domain: &str) -> &'a str {
    let short = node.name.strip_suffix(domain).and_then(|n| n.strip_suffix('.'));
    short.filter(|n| !domain.is_empty() && !n.is_empty()).unwrap_or(&node.name)
}

/// The system's name as people write it. The daemon's is "linux" or "macOS".
pub fn os_name(os: &str) -> &str {
    match os {
        "linux" => "Linux",
        "windows" => "Windows",
        "android" => "Android",
        "freebsd" => "FreeBSD",
        "openbsd" => "OpenBSD",
        other => other,
    }
}

/// The icon of the system that a device says it runs. Only the details of a
/// device know its distribution, so a list cannot tell a NAS from other Linux.
pub fn os_icon(node: &Node) -> OsIcon {
    os_icons::of(&node.os, "")
}

/// The icon of a device's system in a row, as large as the icons of rows. An
/// offline device has the weak colour, as its dot does on the map.
pub fn device_icon(ui: &mut Ui, t: &Tokens, node: &Node) {
    let (_, rect) = ui.allocate_space(Vec2::splat(20.0));
    let color = if node.online { t.icon } else { t.weak };
    os_icon(node).paint(ui.painter(), rect.shrink(2.0), color);
}

/// The message that says why an account has no current devices.
pub fn not_ready(account: &Account) -> Option<&'static str> {
    Some(match (account.process, account.state.as_str()) {
        (Process::Running, "Running") if account.node.is_some() => return None,
        (Process::Running, "Running") => "devices-account-loading",
        (Process::Stopped, _) => "devices-account-stopped",
        (Process::Waiting, _) => "devices-account-waiting",
        (Process::Failed, _) => "devices-account-failed",
        (Process::Starting, _) | (Process::Running, "" | "NoState" | "Starting") => "devices-account-connecting",
        (Process::Running, "NeedsLogin") => "devices-account-login",
        (Process::Running, "NeedsMachineAuth") => "devices-account-approval",
        (Process::Running, "Stopped") => "devices-account-off",
        (Process::Running, _) => "devices-account-other",
    })
}

/// The devices and the exit node in the view are current.
pub fn is_current(cx: &Cx, account: &Account) -> bool {
    cx.view.link == Link::Connected && not_ready(account).is_none()
}

/// Chooses the account that a page shows. It is for [`parts::page_header`],
/// and nothing is drawn if there is nothing to choose.
pub fn picker(ui: &mut Ui, cx: &mut Cx) {
    let accounts = &cx.view.snapshot.accounts;
    if accounts.len() < 2 {
        return;
    }
    let home = Home { view: cx.view, i18n: cx.i18n, system_proxy: &SystemProxy::Off };
    let text = |account: &Account| format!("{}: {}", account.name, home.state(account).1);
    let (name, state) = cx.account().map_or_else(Default::default, |a| (a.name.clone(), text(a)));
    let width = ui.available_width().min(if parts::is_narrow(ui.ctx()) { 150.0 } else { 220.0 });
    let select = parts::combo(&Tokens::new(cx.theme), "account", width).selected_text(name);
    let select = select.show_ui(ui, |ui| {
        for account in accounts {
            ui.selectable_value(cx.account, Some(account.id.clone()), text(account));
        }
    });
    select.response.on_hover_text(state);
}

/// The account that is shown, if its devices are known. Otherwise says why
/// they are not.
pub fn ready<'a>(ui: &mut Ui, cx: &mut Cx<'a>) -> Option<&'a Account> {
    let (view, t) = (cx.view, Tokens::new(cx.theme));
    let connected = view.link == Link::Connected;
    if !connected {
        let unknown = view.snapshot.accounts.is_empty();
        parts::hint(ui, &t, &cx.t(if unknown { "devices-unknown" } else { "devices-outdated" }));
    }
    let account = view.snapshot.accounts.iter().find(|a| Some(&a.id) == cx.account.as_ref())?;
    let Some(message) = not_ready(account) else { return Some(account) };
    let args = [("name", account.name.as_str().into()), ("state", account.state.as_str().into())];
    let tone = match account.process {
        _ if !connected => Tone::Unknown,
        Process::Waiting | Process::Failed => Tone::Bad,
        _ => Tone::Info,
    };
    parts::notice(ui, &t, tone, &cx.i18n.tf(message, &args), |ui| {
        if !account.problem.is_empty() {
            ui.add(Label::new(crate::reasons::all(cx.i18n, &account.problem_code, &account.problem)).wrap());
        }
        if ui.add(parts::button(&t, &cx.t("devices-open-accounts"), true)).clicked() {
            *cx.page = Page::Accounts;
        }
    });
    None
}

pub fn search(ui: &mut Ui, cx: &Cx, filter: &mut Filter) -> Response {
    let field = egui::TextEdit::singleline(&mut filter.search).hint_text(cx.t("devices-search"));
    ui.add(field.desired_width(f32::INFINITY).align(egui::Align2::LEFT_CENTER))
}

/// The category to go to if the search finds something only there.
fn other_kind(found: &Found) -> Option<Kind> {
    let other = found.kinds.iter().map(|(kind, _)| *kind).find(|kind| *kind != found.kind);
    other.filter(|_| found.elsewhere > 0)
}

/// Above the list: whether other kinds have more of what is searched for. The
/// kinds themselves are in the menu of [`filter_button`]. If nothing is found,
/// [`empty`] says it.
pub fn kinds(ui: &mut Ui, t: &Tokens, cx: &Cx, found: &Found, filter: &mut Filter) {
    if let Some(other) = other_kind(found).filter(|_| found.empty.is_none()) {
        ui.horizontal(|ui| {
            parts::hint(ui, t, &cx.i18n.tf("devices-elsewhere", &[("count", found.elsewhere.into())]));
            if ui.add(parts::button(t, &cx.t("devices-show-elsewhere"), false)).clicked() {
                filter.kind = other;
            }
        });
    }
}

/// The scroll bar of a page lies over its right edge: the body is this much
/// narrower than the bar above it.
const SCROLL_BAR: f32 = 12.0;

/// The class of the page body that belongs to a bar `width` wide. The bar
/// holds the search field from [`Class::Regular`] up, and the split view
/// begins at [`Class::Wide`], so the bar and the body have to agree.
pub fn page_class(width: f32) -> Class {
    Class::of(width - SCROLL_BAR)
}

/// The search field of the bar, which takes the place of the one in the body.
pub fn search_in_bar(ui: &mut Ui, t: &Tokens, cx: &Cx, filter: &mut Filter) -> Response {
    let hint = cx.t("devices-search-short");
    parts::search_field(ui, t, &mut filter.search, &hint).on_hover_text(cx.t("devices-search"))
}

/// A place at the top of what is drawn, which [`back_to_top`] can go to.
pub fn top(ui: &Ui) -> Response {
    let rect = Rect::from_min_size(ui.cursor().min, Vec2::ZERO);
    ui.interact(rect, ui.next_auto_id().with("the top"), Sense::hover())
}

/// Says why the list is empty, and offers to show what can be shown.
pub fn empty(ui: &mut Ui, t: &Tokens, cx: &Cx, found: &Found, filter: &mut Filter) {
    let Some(why) = found.empty else { return };
    let (icon, title) = match why {
        Empty::NoDevices if filter.exit_nodes => (Icon::Exit, "devices-exit-empty"),
        Empty::NoDevices => (Icon::Devices, "devices-empty"),
        Empty::NotFound => (Icon::Devices, "devices-not-found"),
    };
    let other = other_kind(found).filter(|_| why == Empty::NotFound);
    let line = match why {
        Empty::NoDevices if filter.exit_nodes => cx.t("devices-exit-empty-why"),
        _ if other.is_some() => cx.i18n.tf("devices-elsewhere", &[("count", found.elsewhere.into())]),
        _ => String::new(),
    };
    let action = match why {
        Empty::NoDevices => None,
        Empty::NotFound => Some(cx.t(if other.is_some() { "devices-show-elsewhere" } else { "devices-clear" })),
    };
    if parts::empty_state(ui, t, icon, &cx.t(title), &line, action.as_deref()) {
        match other {
            Some(kind) => filter.kind = kind,
            None => filter.search.clear(),
        }
    }
}

/// After a search for something else the page goes back up to the field with
/// `search`, if that is above what can be seen. It never goes down to it: what
/// is above it may be a warning.
pub fn back_to_top(ui: &Ui, restart: bool, search: &Response) {
    if restart && search.rect.top() < ui.clip_rect().top() {
        search.scroll_to_me_animation(None, egui::style::ScrollAnimation::none());
    }
}

/// Online or offline. Without the layer nobody knows, see [`was`].
pub fn state(cx: &Cx, node: &Node) -> (Tone, String) {
    let (tone, id) = match node.online {
        _ if cx.view.link != Link::Connected => (Tone::Unknown, "devices-state-unknown"),
        true => (Tone::Good, "devices-online"),
        false => (Tone::Idle, "devices-offline"),
    };
    (tone, cx.t(id))
}

/// What the state was, while it is not known. Otherwise it is empty.
pub fn was(cx: &Cx, node: &Node) -> String {
    match node.online {
        _ if cx.view.link == Link::Connected => String::new(),
        true => cx.t("devices-was-online"),
        false => cx.t("devices-was-offline"),
    }
}

/// The same in a row. With an expired key it cannot be reached, whatever else
/// it says.
pub fn row_state(cx: &Cx, node: &Node) -> (Tone, String) {
    match node.expired && cx.view.link == Link::Connected {
        true => (Tone::Warn, cx.t("devices-expired")),
        false => state(cx, node),
    }
}

/// How wide [`state_at_end`] has to be for each state, so that what is next to
/// it makes a column. Ask for it once for each list.
pub fn state_width(ui: &Ui, cx: &Cx) -> f32 {
    let font = TextStyle::Body.resolve(ui.style());
    let width = |id: &str| ui.painter().layout_no_wrap(cx.t(id), font.clone(), Color32::WHITE).size().x;
    let all = ["devices-online", "devices-offline", "devices-state-unknown", "devices-expired"];
    // The mark is as wide as the line is high. The rest is their gap.
    (all.map(width).into_iter().fold(0.0, f32::max) + ui.text_style_height(&TextStyle::Body)).ceil() + 8.0
}

/// [`row_state`] at the end of a row, where everything goes from right to
/// left.
pub fn state_at_end(ui: &mut Ui, t: &Tokens, width: f32, (tone, text): (Tone, &str)) {
    let size = vec2(width, ui.text_style_height(&TextStyle::Body));
    let layout = Layout::left_to_right(Align::Center);
    ui.allocate_ui_with_layout(size, layout, |ui| {
        ui.set_min_width(width);
        parts::status(ui, t, tone, text);
    });
}

/// Everything that a row may have cut.
pub fn tooltip(node: &Node) -> String {
    let mut lines = vec![node.name.as_str()];
    lines.extend(node.ips.iter().map(String::as_str));
    lines.join("\n")
}

#[cfg(test)]
mod tests {
    use super::testing::{Window, account, node};
    use super::*;

    #[test]
    fn an_account_without_devices_says_why_and_leads_to_the_accounts() {
        use Process::*;
        for (process, state, text) in [
            (Stopped, "", "is turned off"),
            (Starting, "", "is connecting"),
            (Waiting, "", "will be started again"),
            (Failed, "", "could not be started"),
            (Running, "", "is connecting"),
            (Running, "NoState", "is connecting"),
            (Running, "Starting", "is connecting"),
            (Running, "NeedsLogin", "is not logged in"),
            (Running, "NeedsMachineAuth", "must be approved"),
            (Running, "Stopped", "is disconnected"),
            (Running, "InUseOtherUser", "InUseOtherUser"),
            (Running, "Running", "being loaded"),
        ] {
            let a = Account { process, state: state.into(), problem: "a reason".into(), node: None, ..account(3) };
            let mut window = Window::new(vec![a]);
            let mut draw = |ui: &mut Ui, cx: &mut Cx| assert!(ready(ui, cx).is_none());
            window.settle(&mut draw);
            assert!(window.shows(text), "{process:?} {state}: {:?}", window.texts());
            assert!(window.shows("a reason"));
            window.click("Open accounts", &mut draw);
            assert_eq!(window.page, Page::Accounts);
        }
    }

    #[test]
    fn selects_an_account_only_among_several() {
        let mut draw = |ui: &mut Ui, cx: &mut Cx| picker(ui, cx);
        let mut window = Window::new(vec![account(1)]);
        window.settle(&mut draw);
        assert!(!window.shows("Personal"));

        let work = Account { id: "a2".into(), name: "Work".into(), ..account(1) };
        let mut window = Window::new(vec![account(1), work]);
        window.click("Personal", &mut draw);
        assert!(window.shows("Personal: Connected"));
        window.click("Work: Connected", &mut draw);
        assert_eq!(window.account.as_deref(), Some("a2"));
    }

    /// Down in the list of one account, another one is chosen.
    #[test]
    fn the_page_only_goes_back_up() {
        let mut window = Window::new(vec![account(0)]);
        let mut scroll = |restart: bool, offset: f32, above: f32| {
            let (mut start, mut reached) = (Some(offset), 0.0);
            window.settle(&mut |ui, cx| {
                let mut area = egui::ScrollArea::vertical().auto_shrink(false);
                let first = start.take();
                if let Some(offset) = first {
                    area = area.vertical_scroll_offset(offset);
                }
                let area = area.show(ui, |ui| {
                    ui.add_space(above);
                    let field = super::search(ui, cx, &mut Filter::default());
                    back_to_top(ui, restart && first.is_some(), &field);
                    ui.add_space(5000.0);
                });
                reached = area.state.clamped_offset().y;
            });
            reached
        };
        assert!(scroll(true, 3000.0, 50.0) <= 50.0);
        assert_eq!(scroll(false, 3000.0, 50.0), 3000.0);
        assert_eq!(scroll(true, 0.0, 1000.0), 0.0, "what is above the field may be a warning");
    }

    #[test]
    fn old_information_is_not_shown_as_current() {
        let mut window = Window::new(vec![account(1)]);
        window.fake.view.lock().unwrap().link = Link::Failed("gone".into());
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            let account = ready(ui, cx).expect("the last known devices are shown");
            assert!(!is_current(cx, account));
            for online in [true, false] {
                let node = node("n", "n", "", 1, online);
                assert_eq!(state(cx, &node), (Tone::Unknown, "Unknown".into()));
                assert_eq!(was(cx, &node), if online { "was online" } else { "was offline" });
            }
        };
        window.settle(&mut draw);
        assert!(window.shows("last known"));
    }
}
