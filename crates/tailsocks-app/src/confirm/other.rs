//! A system without a way to confirm the user.

use super::{Confirmer, Outcome};

pub struct None;

impl Confirmer for None {
    fn available(&self) -> Result<(), String> {
        Err("this system has no way to confirm the user".into())
    }

    fn confirm(&self, _reason: &str) -> Outcome {
        Outcome::Failed("this system has no way to confirm the user".into())
    }
}
