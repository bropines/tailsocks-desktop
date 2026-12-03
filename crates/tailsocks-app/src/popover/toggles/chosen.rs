//! Which quick toggles the popover has, in which order, and for which account.
//! They are in the app's settings. Whatever a file has, it is read: what is
//! not known here is left out of the tiles but stays in the file.

use serde::{Deserialize, Deserializer, Serialize};
use serde_json::Value;

/// One kind of quick toggle. Its ID is in the settings, so it never changes.
#[derive(Clone, Copy, Debug, PartialEq, Eq, PartialOrd, Ord, Hash)]
pub enum Kind {
    KillSwitch,
    Mode,
    ExitNode,
    SendFile,
    Lan,
    DnsBridge,
    ByeDpi,
    Pac,
    Trusted,
    Agents,
    SystemProxy,
}

impl Kind {
    /// In the order of the list of what can be added.
    pub const ALL: [Kind; 11] = [
        Kind::KillSwitch,
        Kind::Mode,
        Kind::ExitNode,
        Kind::SendFile,
        Kind::Lan,
        Kind::DnsBridge,
        Kind::ByeDpi,
        Kind::Pac,
        Kind::Trusted,
        Kind::Agents,
        Kind::SystemProxy,
    ];

    /// What a new app shows.
    pub const DEFAULTS: [Kind; 6] =
        [Kind::KillSwitch, Kind::Mode, Kind::ExitNode, Kind::SendFile, Kind::Lan, Kind::DnsBridge];

    pub fn id(self) -> &'static str {
        match self {
            Kind::KillSwitch => "kill_switch",
            Kind::Mode => "mode",
            Kind::ExitNode => "exit_node",
            Kind::SendFile => "send_file",
            Kind::Lan => "lan",
            Kind::DnsBridge => "dns_bridge",
            Kind::ByeDpi => "byedpi",
            Kind::Pac => "pac",
            Kind::Trusted => "trusted",
            Kind::Agents => "agents",
            Kind::SystemProxy => "system_proxy",
        }
    }

    pub fn of(id: &str) -> Option<Kind> {
        Kind::ALL.into_iter().find(|kind| kind.id() == id)
    }

    /// The message of its title.
    pub fn title(self) -> String {
        format!("traypop-qt-{}", self.id().replace('_', "-"))
    }
}

/// What the user has chosen.
#[derive(Clone, Debug, Default, PartialEq, Serialize)]
pub struct Chosen {
    /// `None` until the user changes them: then the defaults. IDs that only a
    /// newer version knows stay where they are.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub tiles: Option<Vec<String>>,
    /// The account of the toggles that belong to one. Empty is all of them.
    #[serde(skip_serializing_if = "String::is_empty")]
    pub account: String,
}

impl<'de> Deserialize<'de> for Chosen {
    fn deserialize<D: Deserializer<'de>>(d: D) -> Result<Chosen, D::Error> {
        let all = Value::deserialize(d)?;
        let tiles = all.get("tiles").and_then(Value::as_array).map(|tiles| {
            let ids = tiles.iter().filter_map(Value::as_str).map(str::to_owned);
            let mut out: Vec<String> = Vec::new();
            for id in ids {
                if !out.contains(&id) {
                    out.push(id);
                }
            }
            out
        });
        let account = all.get("account").and_then(Value::as_str).unwrap_or_default().to_owned();
        Ok(Chosen { tiles, account })
    }
}

impl Chosen {
    /// The tiles in their order, without what is not known here.
    pub fn kinds(&self) -> Vec<Kind> {
        match &self.tiles {
            None => Kind::DEFAULTS.to_vec(),
            Some(ids) => ids.iter().filter_map(|id| Kind::of(id)).collect(),
        }
    }

    /// The same with `kinds` instead. What is not known here stays at its
    /// place among them, as far as there is one.
    pub fn with(&self, kinds: &[Kind]) -> Chosen {
        let old = self.tiles.clone().unwrap_or_else(|| Kind::DEFAULTS.iter().map(|k| k.id().to_owned()).collect());
        let mut new = kinds.iter().map(|kind| kind.id().to_owned());
        let mut tiles: Vec<String> = Vec::new();
        for id in old {
            match Kind::of(&id) {
                Some(_) => tiles.extend(new.next()),
                None => tiles.push(id),
            }
        }
        tiles.extend(new);
        Chosen { tiles: Some(tiles), account: self.account.clone() }
    }
}

/// What the editor does to the list.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Edit {
    Add(Kind),
    Remove(Kind),
    /// One place earlier.
    Up(Kind),
    Down(Kind),
    Defaults,
}

/// The list after an edit. Nothing is there twice.
pub fn edit(kinds: &[Kind], edit: Edit) -> Vec<Kind> {
    let mut out = kinds.to_vec();
    let at = |kind| out.iter().position(|k| *k == kind);
    match edit {
        Edit::Add(kind) if at(kind).is_none() => out.push(kind),
        Edit::Remove(kind) => out.retain(|k| *k != kind),
        Edit::Up(kind) => {
            if let Some(n) = at(kind).filter(|n| *n > 0) {
                out.swap(n, n - 1);
            }
        }
        Edit::Down(kind) => {
            if let Some(n) = at(kind).filter(|n| n + 1 < out.len()) {
                out.swap(n, n + 1);
            }
        }
        Edit::Defaults => out = Kind::DEFAULTS.to_vec(),
        Edit::Add(_) => {}
    }
    out
}

#[cfg(test)]
mod tests {
    use serde_json::json;

    use super::*;
    use crate::i18n::I18n;

    #[test]
    fn ids_are_unique_and_known() {
        for kind in Kind::ALL {
            assert_eq!(Kind::of(kind.id()), Some(kind));
        }
        let ids: std::collections::BTreeSet<_> = Kind::ALL.iter().map(|k| k.id()).collect();
        assert_eq!(ids.len(), Kind::ALL.len());
        for language in ["en", "ru", "ja", "ko", "zh-CN", "zh-TW"] {
            let i18n = I18n::new(Some(language));
            assert!(Kind::ALL.iter().all(|kind| i18n.has(&kind.title())), "{language}");
        }
    }

    #[test]
    fn the_defaults_until_the_user_chooses() {
        let none = Chosen::default();
        assert_eq!(none.kinds(), Kind::DEFAULTS);
        assert_eq!(
            none.kinds(),
            [Kind::KillSwitch, Kind::Mode, Kind::ExitNode, Kind::SendFile, Kind::Lan, Kind::DnsBridge]
        );
        assert_eq!(serde_json::to_value(&none).unwrap(), json!({}));
        let empty = Chosen { tiles: Some(vec![]), ..Chosen::default() };
        assert!(empty.kinds().is_empty(), "the user may want none");
    }

    #[test]
    fn whatever_is_in_the_file_is_read() {
        let read = |value| serde_json::from_value::<Chosen>(value).unwrap();
        let chosen = read(json!({"tiles": ["pac", 3, "newer", "pac", "mode"], "account": "a1"}));
        assert_eq!(chosen.tiles, Some(vec!["pac".into(), "newer".into(), "mode".into()]));
        assert_eq!((chosen.kinds(), chosen.account.as_str()), (vec![Kind::Pac, Kind::Mode], "a1"));
        assert_eq!(read(json!("nonsense")), Chosen::default());
        assert_eq!(read(json!({"tiles": "pac", "account": 5})), Chosen::default());
    }

    #[test]
    fn what_a_newer_version_knows_stays() {
        let chosen = Chosen { tiles: Some(vec!["pac".into(), "newer".into(), "mode".into()]), account: "a".into() };
        let new = chosen.with(&[Kind::Mode, Kind::Pac, Kind::Lan]);
        assert_eq!(new.tiles, Some(vec!["mode".into(), "newer".into(), "pac".into(), "lan".into()]));
        assert_eq!(new.account, "a");
        let fewer = chosen.with(&[]);
        assert_eq!(fewer.tiles, Some(vec!["newer".into()]));
        assert!(fewer.kinds().is_empty());
        // From the defaults.
        let first = Chosen::default().with(&[Kind::Agents]);
        assert_eq!(first.kinds(), [Kind::Agents]);
    }

    #[test]
    fn edits() {
        let list = [Kind::KillSwitch, Kind::Mode, Kind::Pac];
        assert_eq!(edit(&list, Edit::Up(Kind::Mode)), [Kind::Mode, Kind::KillSwitch, Kind::Pac]);
        assert_eq!(edit(&list, Edit::Up(Kind::KillSwitch)), list, "already first");
        assert_eq!(edit(&list, Edit::Down(Kind::Pac)), list, "already last");
        assert_eq!(edit(&list, Edit::Down(Kind::KillSwitch)), [Kind::Mode, Kind::KillSwitch, Kind::Pac]);
        assert_eq!(edit(&list, Edit::Remove(Kind::Mode)), [Kind::KillSwitch, Kind::Pac]);
        assert_eq!(edit(&list, Edit::Add(Kind::Mode)), list, "never twice");
        assert_eq!(edit(&list, Edit::Add(Kind::Agents)), [Kind::KillSwitch, Kind::Mode, Kind::Pac, Kind::Agents]);
        assert_eq!(edit(&list, Edit::Up(Kind::Agents)), list, "not in the list");
        assert_eq!(edit(&[], Edit::Defaults), Kind::DEFAULTS);
    }
}
