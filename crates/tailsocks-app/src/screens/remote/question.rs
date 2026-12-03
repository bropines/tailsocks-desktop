//! What the user is asked before a change of another device: what changes,
//! what it opens or may cut off, and whether the device can take it back.

use tailsocks_backend::Call;

use crate::i18n::I18n;

/// A change as the user is asked about it. The layer sends nothing if it is
/// not like this any more.
#[derive(Clone, Debug, Default, PartialEq)]
pub struct Change {
    /// "exit_node", "setting", "reconnect", "reconnect_relays", "identify",
    /// "permission" or "elevate".
    pub what: &'static str,
    /// Of the setting.
    pub key: String,
    pub value: String,
    pub was: String,
    /// The old and the new value, as the user knows them.
    pub from: String,
    pub to: String,
    /// The device takes it back unless it is confirmed.
    pub guarded: bool,
    /// It can't be changed back from here.
    pub one_way: bool,
}

/// The message of a setting's name, or of the exit node's.
pub fn title(key: &str) -> Option<&'static str> {
    Some(match key {
        "exit_node" => "remote-exit",
        "accept_dns" => "remote-set-dns",
        "accept_routes" => "remote-set-routes",
        "exit_node_lan_access" => "remote-set-lan",
        "tun_mode" => "remote-set-tun",
        "auto_reconnect" => "remote-set-reconnect",
        "auto_start" => "remote-set-start",
        "keep_awake" => "remote-set-awake",
        "advertise_exit_node" => "remote-offers-exit",
        "advertise_routes" => "remote-offers-networks",
        "taildrive_enabled" => "remote-set-drive",
        "taildrive_proxy_enabled" => "remote-set-drive-proxy",
        "full_control" => "remote-level-full",
        _ => return None,
    })
}

impl Change {
    pub fn call(&self, id: String, node: String) -> Call {
        let Change { what, key, value, was, guarded, .. } = self.clone();
        Call::RemoteChange { id, node, what: what.into(), key, value, was, guarded }
    }

    /// The key of what changes: it names the guard too.
    fn about(&self) -> &str {
        if self.what == "setting" { &self.key } else { self.what }
    }

    /// The message of what it opens, weakens or may cut off.
    fn warning(&self) -> Option<&'static str> {
        Some(match (self.about(), self.value.as_str()) {
            ("exit_node", "") => "remote-warn-no-exit",
            ("exit_node", _) => "remote-warn-exit",
            ("accept_dns", _) => "remote-warn-dns",
            ("accept_routes", "true") => "remote-warn-routes",
            ("accept_routes", _) => "remote-warn-no-routes",
            ("exit_node_lan_access", "true") => "remote-warn-lan",
            ("exit_node_lan_access", _) => "remote-warn-no-lan",
            ("tun_mode", _) => "remote-warn-tun",
            ("taildrive_enabled", "true") => "remote-warn-drive",
            ("taildrive_proxy_enabled", "true") => "remote-warn-drive-proxy",
            ("advertise_exit_node", "true") => "remote-warn-offer-exit",
            ("advertise_routes", networks) if !networks.is_empty() => "remote-warn-offer-networks",
            ("reconnect", _) => "remote-warn-reconnect",
            ("reconnect_relays", _) => "remote-warn-reconnect-relays",
            _ => return None,
        })
    }

    /// It may end our own way to the device.
    fn may_cut_off(&self) -> bool {
        let all = ["exit_node", "accept_dns", "accept_routes", "exit_node_lan_access", "tun_mode", "reconnect"];
        all.contains(&self.about())
    }

    /// The message of the button that does it.
    pub fn button(&self) -> &'static str {
        match self.what {
            "reconnect" => "remote-reconnect-now",
            "reconnect_relays" => "remote-reconnect-relays-now",
            "identify" => "remote-identify-now",
            "permission" => "remote-perm-ask",
            "elevate" => "remote-elevate-send",
            "file_delete" => "remote-file-delete",
            "save_received" => "remote-save-received-now",
            "receive_folder_default" => "remote-receive-reset",
            "storage_send" => "remote-fetch-now",
            "share_add" => "remote-share-now",
            "share_remove" => "remote-share-remove",
            _ => "remote-ask-yes",
        }
    }

    /// The title and the paragraphs of the question. `name` is the device's.
    pub fn question(&self, i18n: &I18n, name: &str) -> (String, Vec<String>) {
        let name = [("name", name.into())];
        let title_of = title(self.about()).map(|title| i18n.t(title)).unwrap_or_default();
        let (heading, first) = match self.what {
            "reconnect" => (i18n.tf("remote-ask-reconnect", &name), None),
            "reconnect_relays" => (i18n.tf("remote-ask-reconnect-relays", &name), None),
            "identify" => (i18n.tf("remote-ask-identify", &name), Some(i18n.t("remote-ask-identify-text"))),
            "permission" => {
                let perm = permission_title(&self.key).map(|key| i18n.t(key)).unwrap_or_else(|| self.key.clone());
                let args = [("name", name[0].1.clone()), ("permission", perm.into())];
                (i18n.tf("remote-ask-permission", &args), Some(i18n.t("remote-ask-permission-text")))
            }
            "elevate" => (i18n.tf("remote-ask-elevate", &name), Some(i18n.tf("remote-ask-elevate-text", &name))),
            "file_delete" => {
                let args = [("name", name[0].1.clone()), ("file", self.key.as_str().into())];
                (i18n.tf("remote-ask-file-delete", &args), Some(i18n.t("remote-ask-file-delete-text")))
            }
            "save_received" => {
                let args = [("folder", self.value.as_str().into())];
                (i18n.tf("remote-ask-save-received", &name), Some(i18n.tf("remote-ask-save-received-text", &args)))
            }
            "receive_folder_default" => {
                (i18n.tf("remote-ask-receive-reset", &name), Some(i18n.t("remote-ask-receive-reset-text")))
            }
            "storage_send" => {
                let dest = if self.value.is_empty() { i18n.t("files-folder-unknown") } else { self.value.clone() };
                let args =
                    [("file", self.to.as_str().into()), ("size", self.from.as_str().into()), ("dest", dest.into())];
                (i18n.tf("remote-ask-fetch", &name), Some(i18n.tf("remote-ask-fetch-text", &args)))
            }
            "share_add" => {
                let args = [("path", self.value.as_str().into())];
                (i18n.tf("remote-ask-share-add", &name), Some(i18n.tf("remote-ask-share-add-text", &args)))
            }
            "share_remove" => {
                let heading = [("share", self.key.as_str().into()), ("name", name[0].1.clone())];
                let text = [("path", self.from.as_str().into())];
                (i18n.tf("remote-ask-share-remove", &heading), Some(i18n.tf("remote-ask-share-remove-text", &text)))
            }
            _ => {
                let args =
                    [("title", title_of.into()), ("from", self.from.clone().into()), ("to", self.to.clone().into())];
                (i18n.tf("remote-ask-change", &name), Some(i18n.tf("remote-ask-change-text", &args)))
            }
        };
        let undo = match (self.guarded, self.may_cut_off()) {
            (true, _) => Some("remote-ask-guarded"),
            (false, true) => Some("remote-ask-no-undo"),
            (false, false) => None,
        };
        let one_way = self.one_way.then_some("remote-ask-one-way");
        let rest = [self.warning(), undo, one_way].into_iter().flatten().map(|text| i18n.t(text));
        (heading, first.into_iter().chain(rest).collect())
    }
}

/// The message of a permission's name.
pub fn permission_title(id: &str) -> Option<&'static str> {
    Some(match id {
        "storage" => "remote-perm-storage",
        "notifications" => "remote-perm-notifications",
        "battery" => "remote-perm-battery",
        "vpn" => "remote-perm-vpn",
        "alarms" => "remote-perm-alarms",
        "install" => "remote-perm-install",
        "autostart" => "remote-perm-autostart",
        _ => return None,
    })
}

/// Offered durations for guest full rights, filtered by remaining pairing time.
pub fn elevate_lengths(left: i64) -> Vec<(i64, &'static str)> {
    let mut out: Vec<_> = [(900, "remote-elevate-15m"), (3600, "remote-elevate-1h"), (28800, "remote-elevate-8h")]
        .into_iter()
        .filter(|(secs, _)| left <= 0 || *secs < left)
        .collect();
    out.push((0, "remote-elevate-until"));
    out
}

/// Share name rule of Android's Taildrive server (`^[A-Za-z0-9_]{1,40}$`).
pub fn share_name_ok(name: &str) -> bool {
    !name.is_empty() && name.len() <= 40 && name.bytes().all(|b| b.is_ascii_alphanumeric() || b == b'_')
}

#[cfg(test)]
mod tests {
    use super::*;

    fn setting(key: &str, value: &str, guarded: bool) -> Change {
        Change { what: "setting", key: key.into(), value: value.into(), guarded, ..Change::default() }
    }

    fn exit(value: &str, guarded: bool) -> Change {
        Change { what: "exit_node", value: value.into(), guarded, ..Change::default() }
    }

    #[test]
    fn what_opens_weakens_or_cuts_off_says_so() {
        let opens = [
            (setting("exit_node_lan_access", "true", true), "remote-warn-lan"),
            (setting("taildrive_enabled", "true", false), "remote-warn-drive"),
            (setting("taildrive_proxy_enabled", "true", false), "remote-warn-drive-proxy"),
            (setting("advertise_exit_node", "true", false), "remote-warn-offer-exit"),
            (setting("advertise_routes", "10.0.0.0/8", false), "remote-warn-offer-networks"),
            (exit("", true), "remote-warn-no-exit"),
            (exit("n1", true), "remote-warn-exit"),
            (setting("tun_mode", "false", true), "remote-warn-tun"),
        ];
        for (change, warning) in opens {
            assert_eq!(change.warning(), Some(warning), "{change:?}");
            let other = Change { value: "false".into(), ..change.clone() };
            if !change.may_cut_off() && change.key != "advertise_routes" {
                assert_eq!(other.warning(), None, "turning it off opens nothing: {other:?}");
            }
        }
        assert_eq!(setting("advertise_routes", "", false).warning(), None);
    }

    #[test]
    fn the_question_says_whether_the_device_can_take_it_back() {
        let i18n = I18n::new(Some("en"));
        let all = |change: &Change| change.question(&i18n, "TV").1.join("\n");
        let (guarded, no_undo) = (i18n.t("remote-ask-guarded"), i18n.t("remote-ask-no-undo"));
        for change in [exit("n1", false), setting("accept_dns", "true", false)] {
            let text = all(&change);
            assert!(text.contains(&no_undo) && !text.contains(&guarded), "{text}");
            let text = all(&Change { guarded: true, ..change });
            assert!(text.contains(&guarded) && !text.contains(&no_undo), "{text}");
        }
        let reconnect = Change { what: "reconnect", ..Change::default() };
        assert!(all(&reconnect).contains(&no_undo));
        let start = Change { one_way: true, ..setting("auto_start", "true", false) };
        assert!(all(&start).contains(&i18n.t("remote-ask-one-way")) && !all(&start).contains(&no_undo));

        let change = Change { from: "Off".into(), to: "On".into(), ..setting("auto_start", "true", false) };
        let (heading, text) = change.question(&i18n, "TV");
        assert!(heading.contains("TV") && text[0].contains("Off") && text[0].contains("On"), "{heading}: {text:?}");
        assert!(text[0].contains(&i18n.t("remote-set-start")), "{text:?}");
    }

    #[test]
    fn every_setting_has_a_name() {
        let go = include_str!("../../../../../go/internal/remote/change.go");
        let rows = go.split_once("}{\n").unwrap().1.split_once("\n}").unwrap().0;
        let keys: Vec<&str> = rows.lines().filter_map(|line| line.split('"').nth(1)).collect();
        assert_eq!(keys.len(), 12, "{keys:?}");
        for language in ["en", "ru"] {
            let i18n = I18n::new(Some(language));
            for key in &keys {
                assert!(i18n.has(title(key).unwrap_or_default()), "{language}: {key}");
            }
        }
        assert_eq!(title("a_new_one"), None);
    }
}
