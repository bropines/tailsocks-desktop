//! Makes a backup. It runs on the thread of the dialog, also without a page.

use std::path::Path;
use std::sync::Arc;

use serde_json::{Map, Value};
use tailsocks_backend::protocol::backup::{BackupContents, BackupFile};
use tailsocks_backend::{Backend, Call};

use super::super::fields;
use super::{ask, base64, failure, place, read};
use crate::errors::Failure;
use crate::export::Export;
use crate::general::General;

/// What the file is offered to be called.
pub const NAME: &str = "tailsocks.tsbackup";

/// Why these cannot be the password, as a message.
pub fn wrong(first: &str, second: &str) -> Option<&'static str> {
    match first {
        "" => Some("enc-password-empty"),
        _ if first != second => Some("enc-password-differs"),
        _ => None,
    }
}

/// The app's own settings, as an export without secrets has them.
pub fn app(general: &General) -> Map<String, Value> {
    fields::to_export(general).into_iter().map(|(field, value)| (field.key.to_owned(), value)).collect()
}

pub fn run(backend: &Arc<dyn Backend>, app: Map<String, Value>, password: String, path: &Path) -> Export {
    match save(backend, app, password, path) {
        Ok(made) => Export::Backup(path.to_owned(), made.unknown, made.has_proxy_presets),
        Err(e) => Export::Refused(e),
    }
}

fn save(
    backend: &Arc<dyn Backend>,
    app: Map<String, Value>,
    password: String,
    path: &Path,
) -> Result<BackupFile, Failure> {
    let made: BackupFile = read(ask(backend, Call::BackupCreate { password: password.clone(), app })?)?;
    let content = base64::decode(&made.data).filter(|content| !content.is_empty());
    let content = content.ok_or_else(|| failure("client", "the answer cannot be read".into()))?;
    place::save(path, &content, |found| {
        // With the password: what cannot be decrypted is no backup.
        let call = Call::BackupInspect { data: base64::encode(found), password, targets: Vec::new() };
        let shown: BackupContents = read(ask(backend, call)?)?;
        if shown.hash == made.hash && !made.hash.is_empty() {
            return Ok(());
        }
        Err(failure("backup_write", "what was written is not the backup that was made".into()))
    })?;
    Ok(made)
}

#[cfg(test)]
mod tests {
    use std::sync::Mutex;

    use serde_json::{json, to_value};
    use tailsocks_backend::{Error, Fake};

    use super::super::super::testing::general;
    use super::*;

    type Answer = Result<Value, Error>;

    /// Returns what became of it, what was sent, and the content of the file.
    fn run_with(name: &str, answers: Vec<Answer>) -> (Export, Vec<Value>, Option<Vec<u8>>) {
        let folder = std::env::temp_dir().join(format!("tailsocks-create-{name}-{}", std::process::id()));
        std::fs::create_dir_all(&folder).unwrap();
        let path = folder.join(NAME);
        let fake = Arc::new(Fake { answers: Mutex::new(answers), ..Fake::default() });
        let backend: Arc<dyn Backend> = fake.clone();
        let export = run(&backend, app(&general()), "marker".into(), &path);
        let content = std::fs::read(&path).ok();
        let left = std::fs::read_dir(&folder).unwrap().count();
        assert_eq!(left, usize::from(content.is_some()), "{name}: nothing else is left");
        std::fs::remove_dir_all(folder).unwrap();
        let sent = fake.calls.lock().unwrap().iter().map(|call| to_value(call).unwrap()).collect();
        (export, sent, content)
    }

    fn made() -> Answer {
        Ok(json!({ "data": "ZmlsZQ==", "hash": "h", "unknown": ["Work"] }))
    }

    fn shown(hash: &str) -> Answer {
        Ok(json!({ "hash": hash, "app_version": "1", "app": {}, "accounts": [] }))
    }

    #[test]
    fn only_a_file_that_was_decrypted_gets_its_name() {
        let (export, sent, content) = run_with("good", vec![made(), shown("h")]);
        let Export::Backup(_, unknown, false) = &export else { panic!("an older layer: {export:?}") };
        assert_eq!((unknown.as_slice(), content.as_deref()), (["Work".to_owned()].as_slice(), Some(&b"file"[..])));
        assert!(!format!("{export:?}").contains("marker"));
        assert_eq!(sent[0]["method"], "backup.create");
        assert_eq!(sent[0]["params"]["app"]["language"], "system");
        let params = json!({ "data": "ZmlsZQ==", "password": "marker" });
        assert_eq!(sent[1], json!({ "method": "backup.inspect", "params": params }));

        let error =
            |code: &str| Err(Error { reason_code: String::new(), code: code.into(), message: "the reason".into() });
        for (name, answers, reason) in [
            ("old", vec![error("bad_request")], "the reason"), // the layer does not know the call
            ("lost", vec![error("client")], "the reason"),
            ("strange", vec![Ok(json!({ "data": 1 }))], "cannot be read"),
            ("empty", vec![Ok(json!({ "data": "", "hash": "h", "unknown": [] }))], "cannot be read"),
            ("no base64", vec![Ok(json!({ "data": "Z", "hash": "h", "unknown": [] }))], "cannot be read"),
            ("wrong", vec![made(), error("backup_password")], "the reason"),
            ("other", vec![made(), shown("other")], "not the backup"),
            ("nothing", vec![made()], "cannot be read"), // an empty answer
        ] {
            let (export, _, content) = run_with(name, answers);
            let Export::Refused(e) = &export else { panic!("{name}: {export:?}") };
            assert!(e.text.contains(reason) && content.is_none(), "{name}: {e:?}");
        }
    }

    #[test]
    fn both_passwords_must_be_there_and_be_the_same() {
        assert_eq!(wrong("", ""), Some("enc-password-empty"));
        assert_eq!(wrong("", "a"), Some("enc-password-empty"));
        assert_eq!(wrong("a", "A"), Some("enc-password-differs"));
        assert_eq!(wrong("a", "a"), None);
    }

    /// The layer refuses anything else, so that no key fits into it.
    #[test]
    fn every_setting_of_the_app_has_the_form_that_the_layer_accepts() {
        use super::super::super::fields::{APP, Kind};
        let word = |word: &str| {
            (1..=20).contains(&word.len())
                && word.bytes().all(|b| b.is_ascii_lowercase() || b.is_ascii_digit() || b == b'_')
        };
        for field in APP {
            let key = field.key.bytes().all(|b| b.is_ascii_lowercase() || b.is_ascii_digit() || b == b'_');
            assert!(key && field.key.len() <= 64 && field.key.starts_with(|c: char| c.is_ascii_lowercase()));
            // The layer knows them by this, and their form by the test of CheckApp.
            assert_eq!(matches!(field.kind, Kind::Layout(_)), field.key.starts_with("home_layout_"));
            if let Kind::Word(words) = field.kind {
                assert!(words.iter().all(|(id, _)| word(id)), "{}", field.key);
            }
        }
    }
}
