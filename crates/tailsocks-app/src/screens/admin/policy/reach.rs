//! Who can reach whom (F138). What the text says and what the server says are
//! two separate answers, and neither of them changes the other.

use eframe::egui::{CollapsingHeader, Label, RichText, TextEdit, Ui};
use tailsocks_backend::Call;
use tailsocks_backend::protocol::admin::Profile;
use tailsocks_backend::protocol::admin_policy_reach::{
    ADDRESS, ASK_IP_PORT, ASK_USER, Answer, DEVICE, End, INTERNET, Names, Preview, Reach, ReachParams, TAG, USER,
};

use super::super::super::settings::rows::{self, Words};
use super::super::text;
use super::asked::Asked;
use super::{pick, words};
use crate::backup::file::short;
use crate::design::{Tokens, Tone, parts};
use crate::i18n::I18n;
use crate::ui::Cx;

/// Each device of the tailnet. It is no kind of [`End`].
const ALL: &str = "";

const FROM: [(&str, &str); 5] = [
    (ALL, "whocan-all"),
    (DEVICE, "whocan-device"),
    (USER, "whocan-user"),
    (TAG, "whocan-tag"),
    (ADDRESS, "whocan-address"),
];
const TO: [(&str, &str); 5] = [
    (DEVICE, "whocan-device"),
    (TAG, "whocan-tag"),
    (USER, "whocan-user"),
    (ADDRESS, "whocan-address"),
    (INTERNET, "whocan-internet"),
];
const PROTOCOLS: [(&str, &str); 3] = [("", "TCP"), ("udp", "UDP"), ("icmp", "ICMP")];

#[derive(Clone, Default, PartialEq)]
struct Side {
    kind: &'static str,
    /// Of a device it is the name, and for the others the value itself.
    value: String,
}

impl Side {
    /// `None` if it is not complete, or if it is not clear which device it is.
    fn end(&self, names: Option<&Names>) -> Option<End> {
        let value = self.value.trim();
        let value = match self.kind {
            ALL => return None,
            INTERNET => "",
            DEVICE => device(names?, value)?,
            _ if value.is_empty() => return None,
            _ => value,
        };
        Some(End { kind: self.kind.to_owned(), value: value.to_owned() })
    }
}

/// The ID of the only device with this name, or with this first part of it.
fn device<'a>(names: &'a Names, name: &str) -> Option<&'a str> {
    let only = |is: &dyn Fn(&str) -> bool| {
        let mut found = names.devices.iter().filter(|d| is(&d.name));
        found.next().filter(|_| found.next().is_none()).map(|d| d.id.as_str())
    };
    let whole = |n: &str| n.eq_ignore_ascii_case(name);
    let first = || only(&|n| whole(n.split('.').next().unwrap_or_default()));
    // Of a list that is not complete, another one could begin like that.
    only(&whole).or_else(|| first().filter(|_| !names.more))
}

#[derive(Clone, PartialEq)]
struct Form {
    from: Side,
    to: Side,
    port: String,
    proto: &'static str,
    ssh: String,
}

impl Default for Form {
    fn default() -> Form {
        let to = Side { kind: DEVICE, value: String::new() };
        Form { from: Side::default(), to, port: "22".into(), proto: "", ssh: String::new() }
    }
}

impl Form {
    /// Only numbers, and none for a protocol without ports.
    fn port(&self) -> Option<i64> {
        match (self.proto, self.port.trim()) {
            ("icmp", _) => Some(0),
            (_, port) => port.parse::<u16>().ok().filter(|port| *port > 0).map(i64::from),
        }
    }

    /// `None` if something is missing.
    fn params(&self, names: Option<&Names>) -> Option<ReachParams> {
        let from = match self.from.kind {
            ALL => None,
            _ => Some(self.from.end(names)?),
        };
        Some(ReachParams {
            from,
            to: self.to.end(names)?,
            port: self.port()?,
            proto: self.proto.to_owned(),
            ssh_user: self.ssh.trim().to_owned(),
            ..ReachParams::default()
        })
    }

    /// The question about what `from` can reach. It needs no `to`.
    fn about_user(&self, names: Option<&Names>) -> Option<ReachParams> {
        let from = self.from.end(names).filter(|from| [DEVICE, USER].contains(&from.kind.as_str()))?;
        Some(ReachParams { from: Some(from), ask: ASK_USER.into(), ..ReachParams::default() })
    }

    /// The question about who can reach a port. It needs no `from`.
    fn about_port(&self, names: Option<&Names>) -> Option<ReachParams> {
        let to = self.to.end(names).filter(|to| [DEVICE, ADDRESS].contains(&to.kind.as_str()))?;
        let port = self.port().filter(|port| *port > 0)?;
        Some(ReachParams { to, port, ask: ASK_IP_PORT.into(), ..ReachParams::default() })
    }
}

/// What an answer is about: this edit of the text, and this form.
type Key = (u64, Form);

#[derive(Default)]
pub struct Page {
    form: Form,
    policy: Asked<Key, Reach>,
    server: Asked<Key, Preview>,
}

/// The text that is asked about. Nothing can be sent without it.
pub struct About<'a> {
    pub profile: &'a Profile,
    pub text: Option<&'a str>,
    pub edit: u64,
    pub names: Option<&'a Names>,
}

impl About<'_> {
    fn ask(&self, params: ReachParams) -> Option<ReachParams> {
        Some(ReachParams { profile: self.profile.id.clone(), text: self.text?.to_owned(), ..params })
    }
}

impl Page {
    /// Nothing that was said before is certain.
    pub fn forget(&mut self) {
        self.policy.forget();
        self.server.forget();
    }

    /// Call it in each frame. Returns whether the profile has to be looked at
    /// again.
    pub fn update(&mut self) -> bool {
        self.policy.update() | self.server.update()
    }

    /// Returns the place in the text that was clicked.
    pub fn ui(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, about: &About) -> Option<(i64, i64)> {
        self.form_ui(ui, t, cx, about.names);
        let can = !text::offline(cx) && about.text.is_some();
        let key = (about.edit, self.form.clone());

        let params = self.form.params(about.names);
        if params.is_none() {
            parts::hint(ui, t, &cx.t("whocan-incomplete"));
        }
        let ready = can && params.is_some() && !self.policy.is_waiting();
        if ui.add_enabled(ready, parts::button(t, &cx.t("whocan-check"), true)).clicked()
            && let Some(params) = params.and_then(|params| about.ask(params))
        {
            self.policy.send(key.clone(), cx.call(ui, Call::AdminPolicyReach(params)));
        }
        parts::title(ui, t, &cx.t("whocan-policy"));
        let mut clicked = None;
        match self.policy.get(&key) {
            Some(Ok(reach)) => clicked = reach_ui(ui, t, cx, reach),
            Some(Err(error)) => text::error(ui, t, cx, error),
            None if self.policy.is_waiting() => parts::waiting(ui, &cx.t("whocan-working")),
            None => parts::hint(ui, t, &cx.t("whocan-not-asked")),
        }

        parts::gap(ui);
        parts::title(ui, t, &cx.t("whocan-server"));
        if about.profile.kind == "headscale" {
            parts::status(ui, t, Tone::Idle, &cx.t("whocan-no-headscale"));
            return clicked;
        }
        parts::hint(ui, t, &cx.t("whocan-server-info"));
        parts::hint(ui, t, &cx.t("whocan-server-sent"));
        let asks = [
            ("whocan-ask-user", self.form.about_user(about.names)),
            ("whocan-ask-port", self.form.about_port(about.names)),
        ];
        ui.horizontal_wrapped(|ui| {
            for (id, params) in asks {
                let ready = can && params.is_some() && !self.server.is_waiting();
                if ui.add_enabled(ready, parts::button(t, &cx.t(id), false)).clicked()
                    && let Some(params) = params.and_then(|params| about.ask(params))
                {
                    self.server.send(key.clone(), cx.call(ui, Call::AdminPolicyPreview(params)));
                }
            }
        });
        match self.server.get(&key) {
            Some(Ok(preview)) => clicked = preview_ui(ui, t, cx, preview).or(clicked),
            Some(Err(error)) => text::error(ui, t, cx, error),
            None if self.server.is_waiting() => parts::waiting(ui, &cx.t("whocan-asking")),
            None => {}
        }
        clicked
    }

    fn form_ui(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, names: Option<&Names>) {
        let form = &mut self.form;
        side_ui(ui, t, cx, "whocan-from", &mut form.from, &FROM, names);
        side_ui(ui, t, cx, "whocan-to", &mut form.to, &TO, names);
        rows::group(ui, cx, "", false, |group| {
            let protocols = PROTOCOLS.map(|(proto, name)| (proto, name.to_owned()));
            let words = Words::new(cx, "whocan-protocol", &[]);
            if let Some(proto) = group.choice(words.row(), &form.proto, &protocols) {
                form.proto = proto;
            }
            if form.proto != "icmp" {
                let words = Words::new(cx, "whocan-port", &[]);
                group.custom(words.row(), 100.0, |ui| {
                    rows::field(ui, cx, "whocan-port", TextEdit::singleline(&mut form.port));
                });
            }
            let words = Words::new(cx, "whocan-ssh", &["whocan-ssh-info"]);
            group.custom(words.row(), rows::FIELD, |ui| {
                rows::field(ui, cx, "whocan-ssh", TextEdit::singleline(&mut form.ssh));
            });
        });
    }
}

fn side_ui(
    ui: &mut Ui,
    t: &Tokens,
    cx: &Cx,
    heading: &str,
    side: &mut Side,
    kinds: &[(&'static str, &str)],
    names: Option<&Names>,
) {
    rows::group(ui, cx, heading, false, |group| {
        let all: Vec<_> = kinds.iter().map(|(kind, id)| (*kind, cx.t(id))).collect();
        if let Some(kind) = group.choice(Words::new(cx, "whocan-kind", &[]).row(), &side.kind, &all) {
            *side = Side { kind, value: String::new() };
        }
        let Some((_, title)) = kinds.iter().find(|(kind, _)| *kind == side.kind && ![ALL, INTERNET].contains(kind))
        else {
            return;
        };
        let known = names.map_or(Vec::new(), |names| match side.kind {
            DEVICE => names.devices.iter().map(|d| d.name.as_str()).collect(),
            USER => pick::all(&names.users),
            TAG => pick::all(&names.tags),
            _ => Vec::new(),
        });
        let name = format!("{}: {}", cx.t(heading), cx.t(title));
        group.custom(Words::new(cx, title, &[]).row(), pick::WIDTH, |ui| {
            pick::field(ui, t, cx, &name, &mut side.value, &known);
        });
    });
}

/// A yes is nothing good or bad by itself. A new one is never a yes or no.
fn answer(i18n: &I18n, code: &str) -> (Tone, String) {
    match code {
        "yes" => (Tone::Info, i18n.t("whocan-yes")),
        "no" => (Tone::Idle, i18n.t("whocan-no")),
        _ => (Tone::Unknown, i18n.t("whocan-unknown")),
    }
}

fn reach_ui(ui: &mut Ui, t: &Tokens, cx: &Cx, reach: &Reach) -> Option<(i64, i64)> {
    let mut clicked = None;
    pick::missing(ui, t, cx, &reach.missing);
    if reach.unknown {
        parts::status(ui, t, Tone::Unknown, &cx.t("whocan-devices-unknown"));
    }
    if let [only] = reach.answers.as_slice()
        && only.device.is_none()
    {
        let (tone, words) = answer(cx.i18n, &only.answer);
        parts::status(ui, t, tone, &words);
        clicked = details(ui, t, cx, only);
    } else {
        for code in ["yes", "unknown", "no"] {
            clicked = devices_ui(ui, t, cx, &reach.answers, code).or(clicked);
        }
        if reach.answers.is_empty() && !reach.unknown {
            parts::hint(ui, t, &cx.t("whocan-no-devices"));
        }
        if reach.unlisted > 0 {
            let words = cx.i18n.tf("whocan-unlisted", &[("count", reach.unlisted.into())]);
            parts::status(ui, t, Tone::Unknown, &words);
        }
    }
    let info: Vec<String> = reach.not_evaluated.iter().map(|code| words::code(cx.i18n, "whocan-not", code)).collect();
    rows::group(ui, cx, "", false, |group| {
        let words = Words::new(cx, "whocan-limits", &[]).state(Tone::Info, cx.t("whocan-limits-line"));
        group.fact(words.more(&info.join("\n")).row());
    });
    clicked
}

/// The devices with this answer, each with its reasons and rules.
fn devices_ui(ui: &mut Ui, t: &Tokens, cx: &Cx, answers: &[Answer], code: &str) -> Option<(i64, i64)> {
    let is = |a: &&Answer| match code {
        "unknown" => !["yes", "no"].contains(&a.answer.as_str()),
        _ => a.answer == code,
    };
    let found: Vec<&Answer> = answers.iter().filter(is).collect();
    if found.is_empty() {
        return None;
    }
    let (tone, words) = answer(cx.i18n, code);
    let title = cx.i18n.tf("whocan-count", &[("answer", words.into()), ("count", (found.len() as i64).into())]);
    let mut clicked = None;
    CollapsingHeader::new(title).id_salt(("reach", code)).default_open(code != "no").show(ui, |ui| {
        for (n, one) in found.into_iter().enumerate() {
            let name = one.device.as_ref().map_or("", |d| if d.name.is_empty() { &d.id } else { &d.name });
            parts::status(ui, t, tone, &short(name, pick::LONGEST));
            clicked = ui.push_id(n, |ui| details(ui, t, cx, one)).inner.or(clicked);
        }
    });
    clicked
}

fn details(ui: &mut Ui, t: &Tokens, cx: &Cx, one: &Answer) -> Option<(i64, i64)> {
    let mut clicked = None;
    for reason in &one.reasons {
        parts::hint(ui, t, &words::note(cx.i18n, "why", reason));
    }
    if one.ssh_check {
        parts::hint(ui, t, &cx.t("whocan-ssh-check"));
    }
    for rule in &one.rules {
        let (tone, _) = answer(cx.i18n, &rule.answer);
        let args = [("section", short(&rule.section, pick::LONGEST).into()), ("line", rule.line.into())];
        let id = if rule.answer == "yes" { "whocan-rule" } else { "whocan-rule-maybe" };
        if parts::status_button(ui, t, tone, &cx.i18n.tf(id, &args)).clicked() && rule.line > 0 {
            clicked = Some((rule.line, 1));
        }
        for reason in &rule.reasons {
            parts::hint(ui, t, &words::note(cx.i18n, "why", reason));
        }
    }
    if one.more {
        parts::hint(ui, t, &cx.t("whocan-more-rules"));
    }
    clicked
}

/// Everything here is in the server's words, and nothing is added to it.
fn preview_ui(ui: &mut Ui, t: &Tokens, cx: &Cx, preview: &Preview) -> Option<(i64, i64)> {
    let mut clicked = None;
    let id = if preview.ask == ASK_USER { "whocan-said-user" } else { "whocan-said-port" };
    let words = cx.i18n.tf(id, &[("name", short(&preview.subject, pick::LONGEST).into())]);
    parts::status(ui, t, Tone::Info, &words);
    if preview.matches.is_empty() {
        parts::status(ui, t, Tone::Idle, &cx.t("whocan-said-none"));
    }
    for (n, one) in preview.matches.iter().enumerate() {
        parts::card(ui, t, |ui| {
            for (id, values) in [("whocan-from", &one.users), ("whocan-to", &one.ports)] {
                let line = format!("{}: {}", cx.t(id), values.join(", "));
                ui.add(Label::new(RichText::new(line).monospace()).wrap());
            }
            let words = cx.i18n.tf("whocan-line", &[("line", one.line.into())]);
            if one.line > 0 && ui.push_id(n, |ui| ui.add(parts::button(t, &words, false))).inner.clicked() {
                clicked = Some((one.line, 1));
            }
        });
    }
    if preview.more {
        parts::status(ui, t, Tone::Unknown, &cx.t("whocan-more-rules"));
    }
    clicked
}

#[cfg(test)]
impl Page {
    pub fn type_to(&mut self, value: &str) {
        self.form.to.value = value.into();
    }

    /// As if this was asked about the text.
    pub fn wait(&mut self, edit: u64, job: crate::ui::Job) {
        self.policy.send((edit, self.form.clone()), job);
    }
}

#[cfg(test)]
mod tests {
    use tailsocks_backend::protocol::admin_policy_reach::Device;

    use super::*;

    fn names() -> Names {
        let device = |id: &str, name: &str| Device { id: id.into(), name: name.into() };
        let devices = vec![device("n1", "nas.x.ts.net"), device("n2", "pc.x.ts.net"), device("n3", "pc.y.ts.net")];
        Names { devices, ..Names::default() }
    }

    #[test]
    fn a_device_is_only_taken_if_it_is_clear_which_one() {
        let mut names = names();
        assert_eq!(device(&names, "NAS.x.ts.net"), Some("n1"));
        assert_eq!(device(&names, "nas"), Some("n1"));
        assert_eq!(device(&names, "pc.y.ts.net"), Some("n3"));
        for unclear in ["pc", "", "na", "x.ts.net"] {
            assert_eq!(device(&names, unclear), None, "{unclear}");
        }
        names.devices.push(names.devices[0].clone());
        assert_eq!(device(&names, "nas.x.ts.net"), None, "two have this name");
        names.devices.pop();
        names.more = true;
        assert_eq!((device(&names, "nas.x.ts.net"), device(&names, "nas")), (Some("n1"), None));
    }

    #[test]
    fn only_a_complete_question_is_sent() {
        let names = names();
        let mut form = Form::default();
        assert!(form.params(Some(&names)).is_none() && form.about_port(Some(&names)).is_none());
        form.to.value = "nas".into();
        let params = form.params(Some(&names)).unwrap();
        assert!(params.from.is_none() && params.to.value == "n1" && params.port == 22);
        assert!(form.params(None).is_none(), "the devices are not known");
        assert!(form.about_user(Some(&names)).is_none(), "all devices are no user");
        assert_eq!(form.about_port(Some(&names)).unwrap().to.value, "n1");
        for wrong in ["", "0", "65536", "-1", "x"] {
            form.port = wrong.into();
            assert!(form.params(Some(&names)).is_none() && form.about_port(Some(&names)).is_none(), "{wrong}");
        }
        form.proto = "icmp";
        assert_eq!(form.params(Some(&names)).unwrap().port, 0);
        assert!(form.about_port(Some(&names)).is_none());

        form.from = Side { kind: USER, value: " ".into() };
        assert!(form.params(Some(&names)).is_none() && form.about_user(Some(&names)).is_none());
        form.from.value = " a@b ".into();
        assert_eq!(form.about_user(Some(&names)).unwrap().from.unwrap().value, "a@b");
        form.to = Side { kind: INTERNET, value: String::new() };
        assert_eq!(form.params(Some(&names)).unwrap().to.kind, INTERNET);
        form.from = Side { kind: TAG, value: "tag:a".into() };
        assert!(form.about_user(Some(&names)).is_none(), "a tag is no user");
    }

    #[test]
    fn a_new_answer_is_never_a_yes_or_no() {
        let i18n = I18n::new(Some("en"));
        for code in ["", "unknown", "a_new_one", "Yes"] {
            assert_eq!(answer(&i18n, code).0, Tone::Unknown, "{code}");
        }
    }
}
