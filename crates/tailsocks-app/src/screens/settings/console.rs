//! A command for the user's own terminal, with the `tailscale` program that
//! fits an account. It is only shown and copied, and never run here.

use eframe::egui::{Label, RichText, Ui};
use serde::Deserialize;
use tailsocks_backend::protocol::CoreCli;
use tailsocks_backend::{Account, Call};

use super::super::page;
use super::edit::Action;
use super::rows::{self, Words};
use crate::design::look::Os;
use crate::ssh;
use crate::ui::Cx;

/// On Windows another user could answer the command while the account does
/// not run, see `CLIWindows` in Go.
pub fn here(os: Os) -> bool {
    os != Os::Windows
}

/// For sh, bash, zsh and fish. "status" changes nothing. `None` if a path is
/// missing, or cannot be written as text.
fn command(cli: &CoreCli) -> Option<String> {
    let word = |path: &str| (path.starts_with('/') && !path.contains(char::is_control)).then(|| ssh::sh(path));
    Some(format!("{} --socket {} status", word(&cli.program)?, word(&cli.socket)?))
}

#[derive(Default)]
pub struct Form {
    ask: Action,
    /// The answer, until the dialog with it is closed.
    shown: Option<Result<CoreCli, String>>,
}

impl Form {
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        let busy = self.ask.busy();
        if let Some(answer) = self.ask.answer.take() {
            self.shown = Some(CoreCli::deserialize(answer).map_err(|e| e.to_string()));
        }
        let mut clicked = false;
        rows::group(ui, cx, "", busy, |group| {
            let words = Words::new(cx, "console-title", &["console-hint"]).line(cx.t("console-line"));
            clicked = group.button(words.blocked(rows::offline(cx)).row(), &cx.t("console-show")).clicked();
        });
        if clicked {
            self.ask.send(ui, cx, Call::CoreCli { id: account.id.clone() });
        }
        rows::result(ui, cx, "console", busy.then_some("console-asking"), &self.ask.error);
        self.dialog(ui, cx, account);
    }

    fn dialog(&mut self, ui: &Ui, cx: &Cx, account: &Account) {
        let Some(shown) = &self.shown else { return };
        let command = shown.as_ref().ok().and_then(command);
        let question = page::Question {
            id: &format!("console {}", account.id),
            title: &cx.i18n.tf("console-question", &[("name", account.name.as_str().into())]),
            yes: &cx.t("console-copy"),
            cancel: &cx.t("app-cancel"),
            can: command.is_some(),
        };
        let answer = question.ask(ui.ctx(), &page::tokens(ui.ctx(), cx), |ui| {
            let Some(command) = &command else {
                let why = match shown {
                    Err(why) => why.clone(),
                    Ok(cli) if cli.problem == "missing" => cx.t("console-missing"),
                    Ok(cli) if cli.problem == "windows" => cx.t("console-windows"),
                    Ok(_) => cx.t("console-unknown"),
                };
                ui.add(Label::new(why).wrap());
                return;
            };
            ui.add(Label::new(RichText::new(command).monospace()).wrap());
            for text in ["console-real", "console-around", "console-replace", "console-running"] {
                ui.add_space(6.0);
                ui.add(Label::new(cx.t(text)).wrap());
            }
        });
        if answer == Some(true)
            && let Some(command) = command
        {
            ui.ctx().copy_text(command);
        }
        if answer.is_some() {
            self.shown = None;
        }
    }
}

#[cfg(test)]
mod tests {
    use serde_json::{Value, json, to_value};
    use tailsocks_backend::Link;

    use super::super::super::nodes::testing::{Window, account};
    use super::*;

    fn cli(program: &str, socket: &str) -> CoreCli {
        CoreCli { program: program.into(), socket: socket.into(), problem: String::new() }
    }

    fn sent(window: &Window) -> Vec<Value> {
        window.fake.calls.lock().unwrap().drain(..).map(|call| to_value(&call).unwrap()).collect()
    }

    macro_rules! draw {
        ($form:expr) => {
            &mut |ui: &mut Ui, cx: &mut Cx| {
                let account = cx.account().unwrap().clone();
                $form.ui(ui, cx, &account);
            }
        };
    }

    #[test]
    fn only_full_paths_that_can_be_written_give_a_command() {
        let all = cli("/Applications/TailSocks.app/Contents/MacOS/tailscale", "/tmp/a/0123456789ab.sock");
        assert_eq!(
            command(&all).unwrap(),
            "/Applications/TailSocks.app/Contents/MacOS/tailscale --socket /tmp/a/0123456789ab.sock status"
        );
        for (program, socket) in [("", "/a"), ("/a", ""), ("tailscale", "/a"), ("/a\nb", "/a"), ("/a", "/a\u{1b}")] {
            assert_eq!(command(&cli(program, socket)), None, "{program:?} {socket:?}");
        }
        assert!(here(Os::Mac) && here(Os::Linux) && !here(Os::Windows));
    }

    #[test]
    fn says_what_the_command_can_do_before_it_is_copied() {
        let (mut form, mut window) = (Form::default(), Window::new(vec![account(0)]));
        window.size = eframe::egui::vec2(560.0, 900.0);
        window.settle(draw!(form));
        assert!(sent(&window).is_empty(), "nothing is asked before the click");
        let answer = json!({"program": "/opt/Tail Socks/tailscale", "socket": "/run/a.sock"});
        window.fake.answers.lock().unwrap().push(Ok(answer));
        window.click("Show command…", draw!(form));
        assert_eq!(sent(&window), [json!({"method": "account.cli", "params": {"id": "a1"}})]);
        let command = "'/opt/Tail Socks/tailscale' --socket /run/a.sock status";
        assert!(window.shows(command) && window.copied.is_none(), "{:?}", window.texts());
        for text in ["real settings", "kill switch"] {
            assert!(window.shows(text), "no {text:?}: {:?}", window.texts());
        }
        window.click("Copy", draw!(form));
        assert_eq!(window.copied.as_deref(), Some(command));
        assert!(!window.shows("real settings") && sent(&window).is_empty());
    }

    #[test]
    fn says_why_there_is_no_command() {
        for (answer, text) in [
            (json!({"problem": "missing"}), "not next to"),
            (json!({"problem": "windows"}), "another user"),
            (json!({"problem": "something new"}), "does not know"),
            (json!("no answer"), "expected"),
        ] {
            let (mut form, mut window) = (Form::default(), Window::new(vec![account(0)]));
            window.size = eframe::egui::vec2(560.0, 900.0);
            window.fake.answers.lock().unwrap().push(Ok(answer));
            window.click("Show command…", draw!(form));
            assert!(window.shows(text), "no {text:?}: {:?}", window.texts());
            window.click("Copy", draw!(form));
            assert!(window.copied.is_none(), "{text}");
        }
        let (mut form, mut window) = (Form::default(), Window::new(vec![account(0)]));
        window.fake.view.lock().unwrap().link = Link::Failed("gone".into());
        window.click("Show command…", draw!(form));
        assert!(sent(&window).is_empty());
    }

    #[test]
    fn the_question_fits() {
        for (at, mut window) in Window::all(&[account(0)]) {
            let mut form = Form::default();
            window.walk(&at, draw!(form));
            let (show, copy) = (window.i18n.t("console-show"), window.i18n.t("console-copy"));
            let answer = json!({"program": format!("/{}/tailscale", "long".repeat(40)), "socket": "/a.sock"});
            window.fake.answers.lock().unwrap().push(Ok(answer));
            window.click(&show, draw!(form));
            window.click(&copy, draw!(form)); // so it can be seen
            assert!(window.copied.is_some(), "{at}: {:?}", window.texts());
        }
    }

    /// The real shells, and a program that writes down its arguments.
    #[cfg(unix)]
    #[test]
    fn the_paths_survive_the_shells() {
        use std::os::unix::fs::PermissionsExt;
        use std::process::Command;

        let temp = std::env::temp_dir().join(format!("tailsocks-console-{}", std::process::id()));
        let mut shells = 0;
        for name in ["plain", "a b", "it's", "~", "100% $HOME", "q\"`id`\\\\x\\'", "!*?[x]{a,b};&|<>()#", "ü Привет"]
        {
            let dir = temp.join(name);
            std::fs::create_dir_all(&dir).unwrap();
            let (program, socket) = (dir.join("tailscale"), dir.join("a.sock"));
            std::fs::write(&program, "#!/bin/sh\nprintf '%s\\n' \"$0\" \"$@\"\n").unwrap();
            std::fs::set_permissions(&program, std::fs::Permissions::from_mode(0o700)).unwrap();
            let (program, socket) = (program.to_str().unwrap(), socket.to_str().unwrap());
            let line = command(&cli(program, socket)).unwrap();
            for shell in ["/bin/sh", "/bin/bash", "/bin/zsh", "/bin/dash", "/usr/bin/fish"] {
                if !std::path::Path::new(shell).exists() {
                    continue;
                }
                shells += 1;
                let out = Command::new(shell).args(["-c", &line]).env("ZDOTDIR", &temp).output().unwrap();
                let got = String::from_utf8_lossy(&out.stdout).into_owned();
                let got: Vec<&str> = got.lines().collect();
                assert_eq!(got, [program, "--socket", socket, "status"], "{shell}: {line}");
            }
        }
        std::fs::remove_dir_all(&temp).unwrap();
        assert!(shells > 0);
    }
}
