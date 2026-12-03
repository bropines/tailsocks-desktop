//! polkit's `pkcheck`, which asks the session's own agent (the system's
//! password dialog). It is the action of `pkexec`, so the answer is the
//! password of an administrator, as for any other such dialog.

use std::process::{Command, Stdio};

use super::{Confirmer, Outcome};

pub struct Polkit;

const ACTION: &str = "org.freedesktop.policykit.exec";

/// The exit code of `pkcheck(1)` for a dialog that was dismissed.
const DISMISSED: i32 = 2;

impl Confirmer for Polkit {
    fn available(&self) -> Result<(), String> {
        match Command::new("pkcheck").arg("--version").stdin(Stdio::null()).output() {
            Ok(out) if out.status.success() => Ok(()),
            Ok(_) => Err("pkcheck did not run: polkit is not usable here".into()),
            Err(e) => Err(format!("pkcheck is not found, install polkit: {e}")),
        }
    }

    fn confirm(&self, _reason: &str) -> Outcome {
        // The text of the dialog is polkit's own, for this action.
        let pid = std::process::id().to_string();
        let output = Command::new("pkcheck")
            .args(["--action-id", ACTION, "--process", &pid, "--allow-user-interaction"])
            .stdin(Stdio::null())
            .output();
        match output {
            Ok(out) if out.status.success() => Outcome::Confirmed,
            Ok(out) if out.status.code() == Some(DISMISSED) => Outcome::Cancelled,
            Ok(out) => {
                let said = String::from_utf8_lossy(&out.stderr).trim().to_owned();
                let said = if said.is_empty() { "polkit did not authorize this".into() } else { said };
                Outcome::Failed(said)
            }
            Err(e) => Outcome::Failed(format!("pkcheck did not run: {e}")),
        }
    }
}
