//! The version of an account's device, which only the admin API knows. Without
//! a fitting profile the layer asks nobody, and nothing is shown.

use eframe::egui::Ui;
use tailsocks_backend::protocol::admin::Version;
use tailsocks_backend::{Account, Call, Node};

use super::super::device::now;
use super::loaded::parse;
use super::text;
use crate::i18n::I18n;
use crate::ui::{Cx, Job};

/// For one device. It is asked for once.
#[derive(Default)]
pub struct Asked {
    job: Option<Job>,
    found: Version,
}

fn words(i18n: &I18n, found: &Version, now: i64) -> String {
    let ago = text::ago(i18n, found.at, now);
    let args =
        [("version", found.version.as_str().into()), ("profile", found.profile.as_str().into()), ("ago", ago.into())];
    i18n.tf("admin-version-from", &args)
}

impl Asked {
    /// Writes the version, with where it is from, if it is known. An error
    /// means the same as no answer, as in Android: the device page does not
    /// need it.
    pub fn fill(&mut self, ui: &Ui, cx: &Cx, account: &Account, node: &Node, version: &mut String) {
        if self.job.is_none() {
            let call = Call::Version { id: account.id.clone(), node: node.id.clone() };
            self.job = Some(cx.call(ui, call));
        }
        if let Some(Ok(answer)) = self.job.as_ref().and_then(Job::take) {
            self.found = parse(answer).unwrap_or_default();
        }
        if !self.found.version.is_empty() {
            *version = words(cx.i18n, &self.found, now());
        }
    }
}

#[cfg(test)]
mod tests {
    use serde_json::json;

    use super::super::super::nodes::testing::{Window, account};
    use super::*;

    #[test]
    fn says_where_the_version_is_from_and_asks_once() {
        let version = json!({"version": "1.104.0", "at": now() - 300, "profile": "Work"});
        for (answer, expected) in [(version, "1.104.0 (Work, 5 min ago)"), (json!({}), ""), (json!([]), "")] {
            let a = account(1);
            let mut window = Window::new(vec![a.clone()]);
            window.fake.answers.lock().unwrap().push(Ok(answer));
            let (mut asked, mut found) = (Asked::default(), String::new());
            window.settle(&mut |ui, cx| asked.fill(ui, cx, &a, &a.peers[0], &mut found));
            assert_eq!(found, expected);
            let calls = window.fake.calls.lock().unwrap();
            assert!(matches!(&calls[..], [Call::Version { id, node }] if id == "a1" && node == "n1"));
        }
    }
}
