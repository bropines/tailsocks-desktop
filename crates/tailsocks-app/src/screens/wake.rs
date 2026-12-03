//! Wake-on-LAN through a node of the tailnet (PLAN 14). The node of the page
//! is asked to send the magic packet into its own LAN, through its peerAPI.
//! Only after a click, once for each click. What the node answers is shown as
//! it is: nothing here knows whether the computer woke.

use eframe::egui::{TextEdit, Ui};
use tailsocks_backend::protocol::Wake;
use tailsocks_backend::{Account, Call, Node};

use super::nodes;
use super::settings::rows::{self, Words};
use crate::design::parts::{self, Row};
use crate::design::{Tokens, Tone};
use crate::errors::Failure;
use crate::i18n::I18n;
use crate::ui::{Cx, Job};

/// The MAC address as the layer wants it (six bytes, lower case, with colons),
/// or `None` if the text is none. Separators are `:`, `-`, or the dots of
/// `0011.2233.4455`, one kind in a text.
pub fn mac(text: &str) -> Option<String> {
    let text = text.trim();
    let parts: Vec<&str> =
        [':', '-', '.'].iter().find(|s| text.contains(**s)).map_or(vec![text], |s| text.split(*s).collect());
    let digits: String = match parts.as_slice() {
        six if six.len() == 6 && six.iter().all(|p| p.len() <= 2 && !p.is_empty()) => {
            six.iter().map(|p| format!("{p:0>2}")).collect()
        }
        three if three.len() == 3 && three.iter().all(|p| p.len() == 4) => three.concat(),
        [one] if one.len() == 12 => (*one).to_owned(),
        _ => return None,
    };
    if !digits.chars().all(|c| c.is_ascii_hexdigit()) {
        return None;
    }
    let digits = digits.to_ascii_lowercase();
    Some(
        digits
            .as_bytes()
            .chunks(2)
            .map(|pair| String::from_utf8_lossy(pair).into_owned())
            .collect::<Vec<_>>()
            .join(":"),
    )
}

/// What a state of the answer is called, as its message and its tone.
pub fn state(word: &str) -> (&'static str, Tone) {
    match word {
        "sent" => ("wake-sent", Tone::Good),
        "not_sent" => ("wake-not-sent", Tone::Warn),
        "refused" => ("wake-refused", Tone::Warn),
        "unsupported" => ("wake-unsupported", Tone::Warn),
        _ => ("wake-unknown", Tone::Unknown), // also a word that is not known here
    }
}

/// The line under the row: the state, and the node's own words.
pub fn answer_line(i18n: &I18n, wake: &Wake) -> String {
    let (id, _) = state(&wake.state);
    let mut out = i18n.t(id);
    if !wake.sent_to.is_empty() {
        out += &format!(" ({})", wake.sent_to.join(", "));
    }
    for extra in wake.errors.iter().map(String::as_str).chain([wake.detail.as_str()]).filter(|s| !s.is_empty()) {
        out += &format!(". {extra}");
    }
    out
}

#[derive(Default)]
pub struct Section {
    text: String,
    job: Option<Job>,
    /// For the address that was sent.
    result: Option<(String, Result<Wake, Failure>)>,
}

impl Section {
    pub fn ui(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, account: &Account, node: &Node) {
        if let Some(answer) = self.job.as_ref().and_then(Job::take) {
            self.job = None;
            let sent = mac(&self.text).unwrap_or_default();
            let answer = answer
                .map_err(Failure::from)
                .and_then(|value| serde_json::from_value::<Wake>(value).map_err(|e| e.to_string().into()));
            self.result = Some((sent, answer));
        }
        let busy = self.job.is_some();
        let address = mac(&self.text);
        let wrong = !self.text.trim().is_empty() && address.is_none();
        let why = rows::offline(cx).or_else(|| (!node.online).then(|| cx.t("wake-node-offline")));
        let (tone, line) = if wrong { (Tone::Warn, cx.t("wake-bad-mac")) } else { (Tone::Plain, String::new()) };
        let words = Words::new(cx, "wake-title", &["wake-info"]).state(tone, line).blocked(why.clone());
        let can = address.is_some() && why.is_none() && nodes::is_current(cx, account);
        let mut send = false;
        rows::group(ui, cx, "", busy, |group| {
            group.custom(words.row(), rows::FIELD, |ui| {
                let edit = TextEdit::singleline(&mut self.text).hint_text("00:11:22:33:44:55");
                rows::field(ui, cx, "wake-title", edit);
            });
            let label = cx.t("wake-send");
            send = group.button_if(can, Row::new(&label), &label).clicked();
        });
        if let (true, Some(address)) = (send && !busy, address.clone()) {
            let call = Call::Wake { id: account.id.clone(), node: node.id.clone(), mac: address };
            (self.job, self.result) = (Some(cx.call(ui, call)), None);
        }
        if busy {
            parts::waiting(ui, &cx.t("wake-sending"));
        }
        match &self.result {
            Some((sent, Ok(wake))) if Some(sent) == address.as_ref() => {
                parts::status(ui, t, state(&wake.state).1, &answer_line(cx.i18n, wake));
            }
            Some((sent, Err(failure))) if Some(sent) == address.as_ref() => rows::result(ui, cx, "wake", None, failure),
            _ => {}
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn a_mac_address_has_one_form() {
        for (typed, want) in [
            ("00:11:22:33:44:55", "00:11:22:33:44:55"),
            (" AA-BB-CC-DD-EE-FF ", "aa:bb:cc:dd:ee:ff"),
            ("0011.2233.4455", "00:11:22:33:44:55"),
            ("001122334455", "00:11:22:33:44:55"),
            ("0:1:2:3:4:5", "00:01:02:03:04:05"),
        ] {
            assert_eq!(mac(typed).as_deref(), Some(want), "{typed}");
        }
        for typed in [
            "",
            "00:11:22:33:44",
            "00:11:22:33:44:55:66",
            "zz:11:22:33:44:55",
            "00:11:22-33:44:55",
            "00:11:22:33:44:555",
            "00:11:22:33:44:55&x=1",
            "0011.2233.44",
            "００:11:22:33:44:55",
            "::::::",
        ] {
            assert_eq!(mac(typed), None, "{typed}");
        }
    }

    #[test]
    fn each_state_of_the_answer_has_its_own_text() {
        let known = ["sent", "not_sent", "refused", "unsupported", "unknown"];
        let ids: std::collections::HashSet<_> = known.iter().map(|s| state(s).0).collect();
        assert_eq!(ids.len(), known.len());
        assert_eq!(state("something else").0, "wake-unknown");
        assert_eq!(state("something else").1, Tone::Unknown);
    }
}
