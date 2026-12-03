//! The DERP regions of the policy. The only change here is to exclude one of
//! Tailscale's regions, or to use it again. It is a step of the draft, like any
//! other, and always needs a yes for an exclusion: not all devices that use a
//! region can be known.

use eframe::egui::{Label, Ui};
use tailsocks_backend::Call;
use tailsocks_backend::protocol::admin_policy_derp::{Derp, Region};

use super::super::super::page::Question;
use super::super::text;
use super::asked::Asked;
use super::visual::About;
use super::{pick, words};
use crate::backup::file::short;
use crate::design::parts::{self, Row};
use crate::design::{Tokens, Tone};
use crate::i18n::I18n;
use crate::ui::Cx;

#[derive(Default)]
pub struct Page {
    /// For an edit of the text.
    derp: Asked<u64, Derp>,
    /// The user is asked whether to exclude this region in the text of this
    /// edit.
    asking: Option<(u64, Region)>,
}

pub enum Said {
    /// A line of the text.
    Go(i64),
    /// A region, and whether to exclude it.
    Change(String, bool),
}

/// A code, a name or both, and always the number.
fn title(i18n: &I18n, region: &Region) -> String {
    let id = short(&region.id, 20);
    let name = if region.name.is_empty() { &region.code } else { &region.name };
    if name.is_empty() {
        return i18n.tf("pderp-region", &[("id", id.into())]);
    }
    let code = if region.name.is_empty() || region.code.is_empty() {
        String::new()
    } else {
        format!("{}, ", short(&region.code, 12))
    };
    format!("{} ({code}{id})", short(name, 40))
}

fn homes(region: &Region) -> i64 {
    region.homes.len() as i64 + region.homes_more
}

/// Whether it can be excluded, as far as it is known here. The layer decides.
fn can_exclude(region: &Region) -> bool {
    region.known && !region.excluded && ["", "own"].contains(&region.left.as_str())
}

/// What is known about one of Tailscale's regions.
fn state(i18n: &I18n, region: &Region) -> (Tone, String) {
    let (tone, id) = match region {
        Region { excluded: true, .. } => (Tone::Idle, "pderp-excluded"),
        Region { known: true, .. } if !can_exclude(region) => (Tone::Warn, "pderp-last"),
        Region { known: true, servers: 1.., .. } => (Tone::Good, "pderp-used"),
        Region { known: true, .. } => (Tone::Warn, "pderp-no-servers"),
        _ => (Tone::Unknown, "pderp-unknown"),
    };
    let mut parts = vec![i18n.t(id)];
    if region.excluded && !region.known {
        parts.push(i18n.t("pderp-not-listed"));
    }
    if region.servers > 0 {
        parts.push(i18n.tf("pderp-servers", &[("count", region.servers.into())]));
    }
    if homes(region) > 0 {
        parts.push(i18n.tf("pderp-homes", &[("count", homes(region).into())]));
    }
    (tone, parts.join(" · "))
}

impl Page {
    pub fn forget(&mut self) {
        self.derp.forget();
        self.asking = None;
    }

    pub fn update(&mut self) -> bool {
        self.derp.update()
    }

    /// `can` is whether the text can be changed now.
    pub fn ui(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, about: &About, can: bool) -> Option<Said> {
        let edit = about.draft.edit;
        if !self.derp.has(&edit)
            && !self.derp.is_waiting()
            && !text::offline(cx)
            && let Some(params) = about.draft.for_lint(about.profile)
        {
            self.derp.send(edit, cx.call(ui, Call::AdminPolicyDerp(params)));
        }
        for id in ["pderp-intro", "pderp-cut-off"] {
            parts::hint(ui, t, &cx.t(id));
        }
        // It was about another text.
        self.asking = self.asking.take().filter(|(at, _)| *at == edit);
        let mut said = match self.derp.get(&edit) {
            Some(Ok(derp)) => {
                let (said, asking) = regions_ui(ui, t, cx, derp, can && !text::offline(cx));
                self.asking = asking.map(|region| (edit, region)).or(self.asking.take());
                said
            }
            Some(Err(error)) => {
                text::error(ui, t, cx, error);
                None
            }
            None if self.derp.is_waiting() => {
                parts::waiting(ui, &cx.t("admin-loading"));
                None
            }
            None => None,
        };
        if let Some((_, region)) = &self.asking
            && let Some(yes) = ask(ui, t, cx, region, can && !text::offline(cx))
        {
            if yes {
                said = Some(Said::Change(region.id.clone(), true));
            }
            self.asking = None;
            ui.ctx().request_repaint();
        }
        said
    }
}

/// Returns what was said, or a region to ask about.
fn regions_ui(ui: &mut Ui, t: &Tokens, cx: &Cx, derp: &Derp, can: bool) -> (Option<Said>, Option<Region>) {
    let (mut said, mut asking) = (None, None);
    if let Some(issue) = &derp.issue {
        parts::status(ui, t, Tone::Bad, &words::issue(cx.i18n, issue));
        return (None, None);
    }
    let headscale = derp.why.as_ref().is_some_and(|why| why.code == "headscale");
    if let Some(why) = &derp.why {
        let words = words::code(cx.i18n, "pderp-why", &why.code);
        parts::status(ui, t, if headscale { Tone::Info } else { Tone::Unknown }, &words);
        if !why.detail.is_empty() {
            parts::hint(ui, t, &short(&why.detail, 2 * pick::LONGEST));
        }
    } else if !derp.omit {
        let args = [("name", short(&derp.account, pick::LONGEST).into())];
        parts::hint(ui, t, &cx.i18n.tf("pderp-account", &args));
        parts::hint(ui, t, &cx.t("pderp-account-sees"));
    }
    if !derp.lock.is_empty() {
        parts::status(ui, t, Tone::Warn, &words::code(cx.i18n, "pderp-lock", &derp.lock));
    }
    if derp.omit {
        parts::status(ui, t, Tone::Info, &cx.t("pderp-omit"));
    }
    let serves = |region: &Region| !region.excluded && region.servers > 0;
    if derp.why.is_none() && !derp.regions.iter().chain(&derp.own).any(serves) {
        parts::status(ui, t, Tone::Bad, &cx.t("pderp-none"));
    }
    let can = can && derp.lock.is_empty() && !headscale;
    if !derp.regions.is_empty() {
        let heading = cx.t(if derp.why.is_some() { "pderp-excluded-list" } else { "pderp-tailscale" });
        parts::setting_group(ui, t, cx.i18n, &heading, |group| {
            for region in &derp.regions {
                let title = title(cx.i18n, region);
                let (tone, line) = state(cx.i18n, region);
                let row = Row::new(&title).state(tone, &line);
                if region.excluded {
                    if group.button_if(can, row, &cx.t("pderp-include")).clicked() {
                        said = Some(Said::Change(region.id.clone(), false));
                    }
                } else if group.button_if(can && can_exclude(region), row, &cx.t("pderp-exclude")).clicked() {
                    asking = Some(region.clone());
                }
            }
        });
    }
    if !derp.own.is_empty() {
        parts::setting_group(ui, t, cx.i18n, &cx.t("pderp-own"), |group| {
            for region in &derp.own {
                let title = title(cx.i18n, region);
                let (tone, line) = match region {
                    Region { odd: true, .. } => (Tone::Unknown, cx.t("pderp-odd")),
                    Region { servers: 1.., .. } => {
                        (Tone::Info, cx.i18n.tf("pderp-servers", &[("count", region.servers.into())]))
                    }
                    _ => (Tone::Warn, cx.t("pderp-no-servers")),
                };
                let row = Row::new(&title).state(tone, &line);
                if group.button_if(region.line > 0, row, &cx.t("prules-show")).clicked() {
                    said = Some(Said::Go(region.line));
                }
            }
        });
    }
    if derp.line > 0 && ui.add(parts::button(t, &cx.t("pderp-show"), false)).clicked() {
        said = Some(Said::Go(derp.line));
    }
    (said, asking)
}

/// The yes is only for the text. The save has its own question.
fn ask(ui: &Ui, t: &Tokens, cx: &Cx, region: &Region, can: bool) -> Option<bool> {
    let heading = cx.i18n.tf("pderp-ask", &[("name", title(cx.i18n, region).into())]);
    let (yes, cancel) = (cx.t("pderp-yes"), cx.t("app-cancel"));
    let id = format!("derp region {}", region.id);
    let question = Question { id: &id, title: &heading, yes: &yes, cancel: &cancel, can };
    question.ask(ui.ctx(), t, |ui| {
        if homes(region) > 0 {
            parts::status(ui, t, Tone::Warn, &cx.i18n.tf("pderp-ask-homes", &[("count", homes(region).into())]));
            for name in &region.homes {
                parts::hint(ui, t, &short(name, pick::LONGEST));
            }
            if region.homes_more > 0 {
                parts::hint(ui, t, &cx.i18n.tf("pderp-ask-more", &[("count", region.homes_more.into())]));
            }
        }
        if region.left == "own" {
            parts::status(ui, t, Tone::Bad, &cx.t("pderp-ask-own"));
        }
        for id in ["pderp-ask-others", "pderp-ask-text"] {
            ui.add(Label::new(cx.t(id)).wrap());
        }
    })
}

#[cfg(test)]
impl Page {
    /// As if it was clicked in this text.
    pub fn open(&mut self, edit: u64, region: Region) {
        self.asking = Some((edit, region));
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn only_a_known_region_that_is_not_the_last_one_can_be_excluded() {
        let i18n = I18n::new(Some("en"));
        let known = Region { id: "4".into(), known: true, servers: 2, ..Region::default() };
        assert!(can_exclude(&known) && state(&i18n, &known).0 == Tone::Good);
        assert!(can_exclude(&Region { left: "own".into(), ..known.clone() }));
        for left in ["none", "a_new_one"] {
            let last = Region { left: left.into(), ..known.clone() };
            assert!(!can_exclude(&last) && state(&i18n, &last).0 == Tone::Warn, "{left}");
        }
        assert!(!can_exclude(&Region { known: false, ..known.clone() }));
        assert!(!can_exclude(&Region { excluded: true, ..known.clone() }));
        // What is not known is never used.
        assert_eq!(state(&i18n, &Region::default()).0, Tone::Unknown);
        assert_eq!(state(&i18n, &Region { servers: 0, ..known }).0, Tone::Warn);
    }

    #[test]
    fn every_region_has_its_number() {
        let i18n = I18n::new(Some("en"));
        let mut region = Region { id: "4".into(), ..Region::default() };
        assert!(title(&i18n, &region).contains('4'));
        region.code = "fra".into();
        assert_eq!(title(&i18n, &region), "fra (4)");
        region.name = "Frankfurt".into();
        assert_eq!(title(&i18n, &region), "Frankfurt (fra, 4)");
    }

    #[test]
    fn every_code_has_a_text() {
        let go = include_str!("../../../../../../go/internal/protocol/adminpolicyderp.go");
        let value =
            |line: &'static str| line.trim().strip_prefix("AdminPolicyDERP")?.split_once("= \"")?.1.split('"').next();
        let whys: Vec<&str> = go.lines().filter_map(value).collect();
        let locks =
            super::words::tests::codes(include_str!("../../../../../../go/internal/policy/derp.go"), "DERPLock");
        assert_eq!((whys.len(), locks.len()), (4, 3), "{whys:?} {locks:?}");
        for language in ["en", "ru"] {
            let i18n = I18n::new(Some(language));
            for why in &whys {
                assert!(i18n.has(&format!("pderp-why-{why}")), "{language}: {why}");
            }
            for lock in locks.iter().chain(&["unclear"]) {
                assert!(i18n.has(&format!("pderp-lock-{lock}")), "{language}: {lock}");
            }
            for code in ["region-unknown", "last-region"] {
                assert!(i18n.has(&format!("prules-refused-{code}")), "{language}: {code}");
            }
        }
    }
}
