//! The filters of the list of devices. What they do is in [`super::find`].

use eframe::egui::{Align, Layout, Ui, vec2};

use super::find::{DAYS, Found, Query, Sort, Tag};
use super::text::short;
use crate::design::{Tokens, parts};
use crate::ui::Cx;

/// The width of each list.
const WIDTH: f32 = 150.0;

/// `total` are the devices of the whole list.
pub fn ui(ui: &mut Ui, t: &Tokens, cx: &Cx, query: &mut Query, found: &Found, total: usize) {
    ui.horizontal_wrapped(|ui| {
        for (filter, count) in &found.counts {
            let mut on = query.filters.contains(filter);
            // One that is on stays, so that it can be turned off.
            if *count > 0 || on {
                let args = [("name", cx.t(filter.title()).into()), ("count", (*count as i64).into())];
                if ui.add(parts::checkbox(t, &mut on, &cx.i18n.tf("afind-filter", &args))).changed() {
                    query.turn(*filter, on);
                }
            }
        }
    });
    ui.horizontal_wrapped(|ui| {
        let mut owners = vec![(None, cx.t("afind-owner-all"))];
        owners.extend(with(&found.owners, query.owner.as_ref()).map(|owner| (Some(owner.clone()), short(owner))));
        choose(ui, t, cx, ("admin owner", "admin-owner"), &mut query.owner, owners);

        let chosen = query.tag.as_ref().and_then(|tag| if let Tag::Is(tag) = tag { Some(tag) } else { None });
        let mut tags = vec![(None, cx.t("afind-tag-all")), (Some(Tag::Any), cx.t("admin-filter-tagged"))];
        tags.extend(with(&found.tags, chosen).map(|tag| (Some(Tag::Is(tag.clone())), short(tag))));
        choose(ui, t, cx, ("admin tag", "admin-tags"), &mut query.tag, tags);

        let mut offline = vec![(None, cx.t("afind-offline-all"))];
        offline.extend(DAYS.map(|days| (Some(days), cx.i18n.tf("afind-offline", &[("count", days.into())]))));
        choose(ui, t, cx, ("admin offline", "afind-offline-title"), &mut query.offline, offline);
    });
    let size = vec2(ui.available_width(), t.control);
    ui.allocate_ui_with_layout(size, Layout::right_to_left(Align::Center), |ui| {
        sort(ui, t, cx, &mut query.sort);
        if query.is_filtered() && ui.add(parts::button(t, &cx.t("afind-clear"), false)).clicked() {
            query.clear();
            ui.ctx().request_repaint();
        }
        let args = [("shown", (found.devices.len() as i64).into()), ("count", (total as i64).into())];
        parts::hint(ui, t, &cx.i18n.tf("afind-count", &args));
    });
}

/// All of them, and what is chosen, also if no device has it any more.
fn with<'a>(all: &'a [String], chosen: Option<&'a String>) -> impl Iterator<Item = &'a String> {
    all.iter().chain(chosen.filter(|chosen| !all.contains(chosen)))
}

fn choose<T: PartialEq>(
    ui: &mut Ui,
    t: &Tokens,
    cx: &Cx,
    (id, title): (&'static str, &str),
    current: &mut T,
    all: Vec<(T, String)>,
) {
    let chosen = all.iter().find(|(value, _)| value == current).map_or("", |(_, name)| name.as_str()).to_owned();
    let list = parts::combo(t, id, WIDTH).selected_text(&chosen).show_ui(ui, |ui| {
        for (value, name) in all {
            ui.selectable_value(current, value, name);
        }
    });
    list.response.accessible_name(format!("{}: {chosen}", cx.t(title)));
}

fn sort(ui: &mut Ui, t: &Tokens, cx: &Cx, sort: &mut Sort) {
    let name = cx.t(sort.title());
    let list = parts::combo(t, "admin sort", WIDTH).selected_text(&name).show_ui(ui, |ui| {
        for other in Sort::ALL {
            ui.selectable_value(sort, other, cx.t(other.title()));
        }
    });
    list.response.accessible_name(name);
}

#[cfg(test)]
mod tests {
    use super::super::super::nodes::testing::{Window, account};
    use super::super::find::Filter;
    use super::*;

    fn found() -> Found {
        let list = |all: &[&str]| all.iter().map(|text| (*text).to_owned()).collect();
        let counts = vec![(Filter::Waiting, 2), (Filter::Expiring, 0), (Filter::Shared, 0)];
        let (owners, tags) = (list(&["bob@example.com"]), list(&["tag:web"]));
        Found { devices: vec![0, 1], counts, owners, tags }
    }

    fn run(query: &mut Query, clicks: &[&str]) -> Window {
        let mut window = Window::new(vec![account(0)]);
        window.size = vec2(670.0, 500.0);
        let found = found();
        let mut draw = |frame: &mut Ui, cx: &mut Cx| ui(frame, &Tokens::new(cx.theme), cx, query, &found, 5);
        window.settle(&mut draw);
        for click in clicks {
            window.click(click, &mut draw);
        }
        window
    }

    #[test]
    fn each_one_is_turned_on_by_itself_and_all_are_cleared() {
        let mut query = Query { search: "x".into(), filters: vec![Filter::Shared], ..Query::default() };
        let window = run(&mut query, &["Need approval: 2"]);
        assert_eq!(query.filters, [Filter::Shared, Filter::Waiting]);
        assert!(window.shows("From others: 0"), "one that is on can be turned off");
        assert!(!window.shows("Expire soon") && window.shows("Shown: 2 of 5"), "{:?}", window.texts());
        run(&mut query, &["All owners", "bob@example.com"]);
        run(&mut query, &["Any tags or none", "tag:web"]);
        run(&mut query, &["Offline or not", "Offline for over 7 days"]);
        let chosen = (query.owner.as_deref(), query.tag.clone(), query.offline);
        assert_eq!(chosen, (Some("bob@example.com"), Some(Tag::Is("tag:web".into())), Some(7)));
        let window = run(&mut query, &["Clear the filters"]);
        assert_eq!(query, Query { search: "x".into(), ..Query::default() });
        assert!(!window.shows("Clear the filters"));
    }

    #[test]
    fn what_is_chosen_is_shown_also_if_nothing_has_it() {
        let tag = Some(Tag::Is("tag:gone".into()));
        let window = run(&mut Query { owner: Some("gone@x".into()), tag, ..Query::default() }, &[]);
        assert!(window.shows("gone@x") && window.shows("tag:gone"), "{:?}", window.texts());
    }

    #[test]
    fn everything_fits() {
        let long = "very-long-name-".repeat(9);
        let counts = Filter::ALL.map(|filter| (filter, 10_000)).into();
        let found = Found { devices: vec![0; 9999], counts, ..Found::default() };
        for (at, mut window) in Window::all(&[account(0)]) {
            let (owner, tag) = (Some(long.clone()), Some(Tag::Is(long.clone())));
            let mut query = Query { owner, tag, offline: Some(90), ..Query::default() };
            window.walk(&at, &mut |frame, cx| ui(frame, &Tokens::new(cx.theme), cx, &mut query, &found, 10_000));
        }
    }
}
