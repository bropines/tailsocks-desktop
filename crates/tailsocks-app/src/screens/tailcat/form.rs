//! Where a tunnel is added or changed. Nothing starts from here.

use eframe::egui::{TextEdit, Ui};
use tailsocks_backend::protocol::TailcatSettings;

use super::paste::{Paste, address_id};
use super::question::is_listed;
use crate::design::parts::{self, Group, Row};
use crate::design::{Icon, Tokens, Tone};
use crate::i18n::I18n;
use crate::scan::tailcat::Found;
use crate::screens::control::forget_undo;

/// What the person types. The layer checks the ports, the address and the
/// keys. A new server lets only listed clients in.
#[derive(Default)]
pub struct Form {
    id: String,
    server: bool,
    name: String,
    /// Is shown as dots, and is gone after the form.
    address: String,
    forwards: String,
    udp_forwards: String,
    socks: String,
    /// Of a server.
    ports: String,
    udp_ports: String,
    anyone: bool,
    allow: String,
    paste: Paste,
}

impl From<TailcatSettings> for Form {
    fn from(old: TailcatSettings) -> Form {
        let server = old.kind == "server";
        Form {
            id: old.id,
            server,
            name: old.name,
            address: String::new(),
            forwards: old.forwards,
            udp_forwards: old.udp_forwards,
            socks: if old.socks == 0 { String::new() } else { old.socks.to_string() },
            ports: old.ports,
            udp_ports: old.udp_ports,
            anyone: server && !is_listed(&old.access),
            allow: old.allow.replace('\n', ", "),
            paste: Paste::default(),
        }
    }
}

/// A new client.
impl From<Found> for Form {
    fn from(found: Found) -> Form {
        let mut form = Form::default();
        form.fill(found);
        form
    }
}

/// A field. `info` is behind its "i", and a secret is shown as dots.
struct Field<'a> {
    title: &'static str,
    info: &'static str,
    text: &'a mut String,
    secret: Option<&'a str>,
}

impl Field<'_> {
    fn show(self, group: &mut Group, i18n: &I18n, can: bool) {
        const WIDTH: f32 = 220.0;
        let title = i18n.t(self.title);
        let info = if self.info.is_empty() { String::new() } else { i18n.t(self.info) };
        let (text, secret) = (self.text, self.secret.is_some());
        let row = Row::new(&title).info(&info).line(self.secret.unwrap_or_default());
        group.custom(row, WIDTH, |ui| {
            let edit = TextEdit::singleline(text).password(secret).desired_width(ui.available_width());
            let edit = if secret { edit.id(address_id()) } else { edit }; // there is no other secret
            ui.add_enabled(can, edit).accessible_name(title.as_str());
        });
    }
}

impl Form {
    /// What is saved, or the message that says what is missing.
    fn read(&self) -> Result<TailcatSettings, &'static str> {
        let text = |text: &str| text.trim().to_owned();
        let common = TailcatSettings { id: self.id.clone(), name: text(&self.name), ..TailcatSettings::default() };
        if common.name.is_empty() {
            return Err("tailcat-form-no-name");
        }
        if self.server {
            let (ports, udp_ports) = (text(&self.ports), text(&self.udp_ports));
            if ports.is_empty() && udp_ports.is_empty() {
                return Err("tailcat-form-no-targets");
            }
            let (access, allow) = if self.anyone { ("anyone", String::new()) } else { ("listed", text(&self.allow)) };
            let access = access.into();
            return Ok(TailcatSettings { kind: "server".into(), ports, udp_ports, access, allow, ..common });
        }
        let socks: u32 = match self.socks.trim() {
            "" => 0,
            port => port.parse::<u16>().ok().filter(|port| *port > 0).ok_or("tailcat-form-port")?.into(),
        };
        let (address, forwards, udp_forwards) = (text(&self.address), text(&self.forwards), text(&self.udp_forwards));
        if common.id.is_empty() && address.is_empty() {
            return Err("tailcat-form-no-address");
        }
        if forwards.is_empty() && udp_forwards.is_empty() && socks == 0 {
            return Err("tailcat-form-no-ports");
        }
        Ok(TailcatSettings { kind: "client".into(), address, forwards, udp_forwards, socks, ..common })
    }

    /// As Android's editor: the name stays, and so do ports without others.
    fn fill(&mut self, found: Found) {
        self.address = found.address;
        if !found.forwards.is_empty() {
            self.forwards = found.forwards;
        }
        if let Some(socks) = found.socks {
            self.socks = socks.to_string();
        }
    }

    /// Returns what to save after a click. Saving for anyone needs a question.
    pub fn ui(&mut self, ui: &mut Ui, t: &Tokens, i18n: &I18n, can: bool) -> Option<TailcatSettings> {
        if !self.server
            && let Some(found) = self.paste.take(ui)
        {
            self.fill(found);
            forget_undo(ui.ctx(), address_id());
        }
        let read = self.read();
        let mut clicked = false;
        parts::setting_group(ui, t, i18n, "", |group| {
            if self.id.is_empty() {
                let title = i18n.t("tailcat-form-kind");
                let all = [(false, i18n.t("tailcat-form-client")), (true, i18n.t("tailcat-form-server"))];
                let row = Row::new(&title).icon(Icon::Tunnel);
                self.server = group.choice(row, &self.server, &all).unwrap_or(self.server);
            }
            let name = Field { title: "tailcat-form-name", info: "", text: &mut self.name, secret: None };
            name.show(group, i18n, can);
            if self.server {
                self.server_rows(group, i18n, can);
            } else {
                self.client_rows(group, i18n, can);
            }
            let (title, why) = (i18n.t("tailcat-form-save-title"), read.as_ref().err().map(|id| i18n.t(id)));
            let row = match &why {
                Some(why) => Row::new(&title).state(Tone::Info, why),
                None => Row::new(&title),
            };
            clicked = group.button_if(can && read.is_ok(), row, &i18n.t("tailcat-form-save")).clicked();
        });
        read.ok().filter(|_| clicked)
    }

    fn client_rows(&mut self, group: &mut Group, i18n: &I18n, can: bool) {
        self.paste.row(group, i18n, can);
        let keep = if self.id.is_empty() { String::new() } else { i18n.t("tailcat-form-keep") };
        let keep = keep.as_str();
        let (address, forwards, socks) = ("tailcat-address", "tailcat-form-forwards", "tailcat-form-socks");
        let (udp, udp_info) = ("tailcat-form-udp-forwards", "tailcat-form-udp-forwards-info");
        for field in [
            Field { title: address, info: "tailcat-address-info", text: &mut self.address, secret: Some(keep) },
            Field { title: forwards, info: "tailcat-form-forwards-info", text: &mut self.forwards, secret: None },
            Field { title: udp, info: udp_info, text: &mut self.udp_forwards, secret: None },
            Field { title: socks, info: "tailcat-form-socks-info", text: &mut self.socks, secret: None },
        ] {
            field.show(group, i18n, can);
        }
    }

    fn server_rows(&mut self, group: &mut Group, i18n: &I18n, can: bool) {
        let (targets, keys) = ("tailcat-form-targets", "tailcat-form-keys");
        Field { title: targets, info: "tailcat-form-targets-info", text: &mut self.ports, secret: None }
            .show(group, i18n, can);
        let (udp, udp_info) = ("tailcat-form-udp-targets", "tailcat-form-udp-targets-info");
        Field { title: udp, info: udp_info, text: &mut self.udp_ports, secret: None }.show(group, i18n, can);
        let (title, info) = (i18n.t("tailcat-form-access"), i18n.t("tailcat-form-access-info"));
        let all = [(false, i18n.t("tailcat-form-listed")), (true, i18n.t("tailcat-form-anyone"))];
        self.anyone = group.choice(Row::new(&title).info(&info), &self.anyone, &all).unwrap_or(self.anyone);
        if !self.anyone {
            Field { title: keys, info: "tailcat-form-keys-info", text: &mut self.allow, secret: None }
                .show(group, i18n, can);
        }
    }
}

#[cfg(test)]
impl Form {
    pub fn set_name(&mut self, name: &str) {
        self.name = name.into();
    }

    pub fn has(&self, address: &str, forwards: &str, socks: &str) -> bool {
        (self.address.as_str(), self.forwards.as_str(), self.socks.as_str()) == (address, forwards, socks)
    }

    pub fn paste_result(&mut self, result: Result<(), &'static str>) {
        self.paste.set(result);
    }
}

#[cfg(test)]
pub fn for_anyone() -> Form {
    Form { server: true, name: "Out".into(), ports: "22".into(), anyone: true, ..Form::default() }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn says_what_is_missing_and_never_sends_a_wrong_port() {
        let good = || Form {
            name: " Server ".into(),
            address: " tcx\n".into(),
            forwards: "8080, 81:80".into(),
            socks: " 1080 ".into(),
            ports: "22".into(), // was typed before the kind was changed
            anyone: true,
            ..Form::default()
        };
        let Ok(read) = good().read() else { panic!("it is complete") };
        assert_eq!((read.name.as_str(), read.kind.as_str(), read.address.as_str()), ("Server", "client", "tcx"));
        assert_eq!((read.forwards.as_str(), read.socks), ("8080, 81:80", 1080));
        assert!(read.ports.is_empty() && read.access.is_empty(), "nothing of a server");
        let wrong = |form: Form, id: &str| assert_eq!(form.read().err(), Some(id));
        wrong(Form { name: " ".into(), ..good() }, "tailcat-form-no-name");
        wrong(Form { address: String::new(), ..good() }, "tailcat-form-no-address");
        wrong(Form { forwards: String::new(), socks: String::new(), ..good() }, "tailcat-form-no-ports");
        let udp = Form { forwards: String::new(), socks: String::new(), udp_forwards: " 5353:53 ".into(), ..good() };
        let Ok(udp) = udp.read() else { panic!("a UDP port is enough") };
        assert_eq!((udp.forwards.as_str(), udp.udp_forwards.as_str(), udp.socks), ("", "5353:53", 0));
        assert!(udp.udp_ports.is_empty(), "nothing of a server");
        for port in ["0", "-1", "65536", "x"] {
            wrong(Form { socks: port.into(), ..good() }, "tailcat-form-port");
        }
        assert!(Form { socks: String::new(), ..good() }.read().is_ok(), "SOCKS5 is not needed");
        // The layer never sends the address back, and an empty one keeps it.
        let old = TailcatSettings { id: "t1".into(), socks: 1080, address: "tcx".into(), ..read };
        let Ok(read) = Form::from(old).read() else { panic!("the old address stays") };
        assert_eq!((read.id.as_str(), read.address.as_str(), read.socks), ("t1", "", 1080));
    }

    #[test]
    fn a_server_lets_anyone_in_only_after_that_choice() {
        let form = |anyone| Form {
            server: true,
            name: "Out".into(),
            address: "tcx".into(),
            socks: "wrong".into(), // of a client
            ports: "22, 8080".into(),
            anyone,
            allow: "nodekey:a nodekey:b".into(),
            ..Form::default()
        };
        let Ok(listed) = form(false).read() else { panic!("it is complete") };
        assert_eq!((listed.kind.as_str(), listed.access.as_str()), ("server", "listed"));
        assert_eq!((listed.ports.as_str(), listed.allow.as_str()), ("22, 8080", "nodekey:a nodekey:b"));
        assert!(listed.address.is_empty() && listed.socks == 0, "nothing of a client");
        let Ok(anyone) = form(true).read() else { panic!("it is complete") };
        assert_eq!((anyone.access.as_str(), anyone.allow.as_str()), ("anyone", ""));
        assert!(!Form::default().anyone, "the default is the list");
        let empty = Form { allow: String::new(), ..form(false) };
        assert!(empty.read().is_ok_and(|read| read.access == "listed"), "an empty list is nobody");
        assert_eq!(Form { ports: " ".into(), ..form(true) }.read().err(), Some("tailcat-form-no-targets"));
        let Ok(udp) = Form { ports: String::new(), udp_ports: "53".into(), ..form(true) }.read() else {
            panic!("a UDP port is enough")
        };
        assert_eq!((udp.ports.as_str(), udp.udp_ports.as_str()), ("", "53"));
        assert!(Form { udp_forwards: "53".into(), ..form(false) }.read().is_ok_and(|r| r.udp_forwards.is_empty()));
        for (access, anyone) in [("listed", false), ("anyone", true), ("new", true)] {
            let old = TailcatSettings { kind: "server".into(), access: access.into(), ..TailcatSettings::default() };
            assert_eq!(Form::from(old).anyone, anyone, "{access}");
        }
    }
}
