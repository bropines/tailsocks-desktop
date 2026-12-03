//! The way from "the network does not allow Taildrive" to the template of the
//! policy that allows it, like Android's `TaildrivePolicyFix.kt` (a9dae8cc).
//! It only opens the template: nothing is added to a text or saved by itself.
//!
//! Nobody knows which profile belongs to the network of an account before its
//! server is asked. With one that fits, its page says to check that. With
//! several, the user chooses.

use eframe::egui::Ui;
use tailsocks_backend::protocol::admin::{OAUTH, Profile, TOKEN};

use crate::backup::file::short;
use crate::design::{Tokens, Tone, parts};
use crate::ui::Cx;

/// The template for both the attributes and the grant, as on Android.
pub const TEMPLATE: &str = "taildrive-own-devices";

/// Of a name, in characters.
const LONGEST: usize = 60;

pub struct Goal {
    /// The name of the account.
    pub account: String,
    /// The user has just clicked, and has not seen the profiles yet.
    pub fresh: bool,
}

/// Whether the account uses Tailscale's own server. Others have no Taildrive.
/// The same as `fits` in `go/internal/admin/mine.go`.
pub fn is_tailscale(control_url: &str) -> bool {
    let host = control_url.split_once("://").map_or("", |(_, rest)| rest);
    let host = host.split(['/', '?', '#']).next().unwrap_or_default();
    let host = host.rsplit_once('@').map_or(host, |(_, host)| host);
    let host = host.split(':').next().unwrap_or_default().to_lowercase();
    control_url.is_empty() || matches!(host.as_str(), "controlplane.tailscale.com" | "login.tailscale.com")
}

/// Whether the policy may be changed with it, as far as that is known. If its
/// way to the server needs a yes, its page asks for that.
fn fits(profile: &Profile) -> bool {
    let tailscale = profile.kind == TOKEN || profile.kind == OAUTH;
    tailscale && profile.writable && profile.secret && profile.problem.is_empty()
}

/// The only profile that fits.
pub fn only(all: &[Profile]) -> Option<&Profile> {
    let mut fitting = all.iter().filter(|profile| fits(profile));
    fitting.next().filter(|_| fitting.next().is_none())
}

pub enum Click {
    /// The ID of a profile.
    Open(String),
    Close,
}

/// What is missing, or which profiles fit.
pub fn ui(ui: &mut Ui, t: &Tokens, cx: &Cx, goal: &Goal, all: &[Profile]) -> Option<Click> {
    let fitting: Vec<_> = all.iter().filter(|profile| fits(profile)).collect();
    let account = short(&goal.account, LONGEST);
    let (tone, id) =
        if fitting.is_empty() { (Tone::Warn, "xfer-policy-none") } else { (Tone::Info, "xfer-policy-which") };
    let mut click = None;
    parts::notice(ui, t, tone, &cx.i18n.tf(id, &[("name", account.into())]), |ui| {
        if fitting.is_empty() {
            parts::hint(ui, t, &cx.t("xfer-policy-how"));
        }
        ui.horizontal_wrapped(|ui| {
            for profile in fitting {
                let name = short(&profile.name, LONGEST);
                if ui.add(parts::button(t, &name, false)).clicked() {
                    click = Some(Click::Open(profile.id.clone()));
                }
            }
            if ui.add(parts::button(t, &cx.t("app-dismiss"), false)).clicked() {
                click = Some(Click::Close);
            }
        });
    });
    click
}

#[cfg(test)]
mod tests {
    use serde_json::{Value, json, to_value};
    use tailsocks_backend::Call;

    use super::super::{Console, Tab};
    use super::*;
    use crate::screens::nodes::testing::{Window, account};

    #[test]
    fn knows_the_servers_of_tailscale() {
        for (url, is) in [
            ("", true),
            ("https://controlplane.tailscale.com", true),
            ("https://login.tailscale.com:443/a?b", true),
            ("HTTPS://Login.Tailscale.com/", true),
            ("http://headscale.lan:8080", false),
            ("https://login.tailscale.com.evil.example", false),
            ("https://login.tailscale.com@evil.example", false),
            ("login.tailscale.com", false),
        ] {
            assert_eq!(is_tailscale(url), is, "{url}");
        }
    }

    fn profile(id: &str) -> Profile {
        Profile {
            id: id.into(),
            name: format!("Profile {id}"),
            kind: TOKEN.into(),
            writable: true,
            secret: true,
            ..Profile::default()
        }
    }

    /// Each of them cannot change the policy.
    fn unfit() -> Vec<Profile> {
        vec![
            Profile { kind: "headscale".into(), ..profile("headscale") },
            Profile { kind: "new kind".into(), ..profile("new") },
            Profile { writable: false, ..profile("read-only") },
            Profile { secret: false, ..profile("no secret") },
            Profile { problem: "why".into(), ..profile("problem") },
        ]
    }

    #[test]
    fn only_one_that_fits_is_opened_by_itself() {
        let id = |all: &[Profile]| only(all).map(|profile| profile.id.clone());
        assert_eq!(id(&unfit()), None);
        assert_eq!(id(&[unfit(), vec![profile("p1")]].concat()).as_deref(), Some("p1"));
        assert_eq!(id(&[profile("p1"), profile("p2")]), None, "nobody knows which one");
        assert_eq!(id(&[Profile { kind: OAUTH.into(), ..profile("p1") }]).as_deref(), Some("p1"));
    }

    fn answers(profiles: Vec<Profile>, templates: Value) -> Window {
        let mut window = Window::new(vec![account(0)]);
        window.size = eframe::egui::vec2(670.0, 1200.0);
        let fake = std::sync::Arc::get_mut(&mut window.fake).expect("nobody else has it yet");
        fake.answer = Some(Box::new(move |call| match call {
            Call::AdminProfiles {} => Some(Ok(json!({"profiles": profiles}))),
            Call::AdminPolicy { .. } => Some(Ok(json!({"text": "{}", "rev": "r1", "at": 1, "place": "tailscale"}))),
            Call::AdminPolicyTemplates { .. } => Some(Ok(json!({"templates": templates}))),
            _ => None,
        }));
        window
    }

    fn templates() -> Value {
        let one = |id: &str, title: &str| json!({"id": id, "category": "taildrive", "title": title, "description": ""});
        json!([one("other", "OTHER"), one(TEMPLATE, "THE TEMPLATE")])
    }

    fn run(window: &mut Window, console: &mut Console) {
        for _ in 0..3 {
            window.settle(&mut |ui, cx| console.ui(ui, cx));
        }
    }

    fn methods(window: &Window) -> Vec<String> {
        let calls = window.fake.calls.lock().unwrap();
        calls.iter().map(|call| to_value(call).unwrap()["method"].as_str().unwrap().to_owned()).collect()
    }

    /// It is opened, but it is not applied, and nothing is planned or saved.
    #[test]
    fn opens_the_template_of_the_only_profile_and_does_nothing_else() {
        let mut window = answers([unfit(), vec![profile("p1")]].concat(), templates());
        let mut console = Console::default();
        console.open_taildrive("Home");
        run(&mut window, &mut console);
        for text in ["THE TEMPLATE", "Show what it adds", "“Home”"] {
            assert!(window.shows(text), "no {text:?}: {:?}", window.texts());
        }
        assert!(!window.shows("OTHER") && !window.shows("Save…"), "{:?}", window.texts());
        let calls = methods(&window);
        for method in &calls {
            let reads =
                ["admin.profiles", "admin.policy", "admin.policy_templates", "admin.policy_names", "admin.policy_lint"];
            assert!(reads.contains(&method.as_str()), "{calls:?}");
        }
        assert!(!console.0.as_ref().unwrap().policies.has_changes());

        // A console that is open keeps its texts.
        console.0.as_mut().unwrap().policies.write("p1", "{ /* mine */ }");
        console.open_taildrive("Home");
        run(&mut window, &mut console);
        assert!(console.0.as_ref().unwrap().policies.has_changes() && window.shows("THE TEMPLATE"));
    }

    #[test]
    fn without_a_profile_that_fits_it_says_so_and_how_to_get_one() {
        let mut window = answers(unfit(), templates());
        let mut console = Console::default();
        console.open_taildrive("Home");
        run(&mut window, &mut console);
        for text in ["No profile", "“Home”", "allow changes", "Add a profile"] {
            assert!(window.shows(text), "no {text:?}: {:?}", window.texts());
        }
        assert_eq!(methods(&window), ["admin.profiles"], "no server is asked");
        window.click("Got it", &mut |ui, cx| console.ui(ui, cx));
        assert!(!window.shows("“Home”"), "{:?}", window.texts());
    }

    #[test]
    fn with_several_the_user_chooses() {
        let mut window = answers(vec![profile("p1"), profile("p2")], templates());
        let mut console = Console::default();
        console.open_taildrive("Home");
        run(&mut window, &mut console);
        assert!(window.shows("Which profile") && !window.shows("THE TEMPLATE"), "{:?}", window.texts());
        assert_eq!(methods(&window), ["admin.profiles"], "no server is asked");
        let open = console.0.as_mut().unwrap();
        assert!(open.tab == Tab::Profiles && open.goal.as_ref().is_some_and(|goal| !goal.fresh));
        window.click("Profile p2", &mut |ui, cx| console.ui(ui, cx));
        run(&mut window, &mut console);
        assert!(window.shows("THE TEMPLATE"), "{:?}", window.texts());
        assert_eq!(console.0.as_ref().unwrap().chosen, "p2");
    }

    #[test]
    fn a_layer_without_the_template_says_so() {
        let mut window = answers(vec![profile("p1")], json!([templates()[0]]));
        let mut console = Console::default();
        console.open_taildrive("Home");
        run(&mut window, &mut console);
        assert!(window.shows("has no Taildrive template"), "{:?}", window.texts());
    }
}
