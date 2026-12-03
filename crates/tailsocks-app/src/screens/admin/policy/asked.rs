//! An answer of the layer that is only true for exactly what was asked about,
//! such as one text. For anything else, or after a change, it is not there.

use serde::de::DeserializeOwned;
use tailsocks_backend::Error;

use super::super::loaded::parse;
use super::super::text;
use crate::ui::Job;

pub struct Asked<K, T> {
    job: Option<(K, Job)>,
    got: Option<(K, Result<T, Error>)>,
}

impl<K, T> Default for Asked<K, T> {
    fn default() -> Asked<K, T> {
        Asked { job: None, got: None }
    }
}

impl<K: PartialEq, T: DeserializeOwned> Asked<K, T> {
    /// The answer before this is gone, also if it still has to arrive.
    pub fn send(&mut self, key: K, job: Job) {
        (self.job, self.got) = (Some((key, job)), None);
    }

    pub fn forget(&mut self) {
        *self = Asked::default();
    }

    /// Looks for the answer. Returns whether the profile has to be looked at
    /// again.
    pub fn update(&mut self) -> bool {
        let Some(answer) = self.job.as_ref().and_then(|(_, job)| job.take()) else { return false };
        let Some((key, _)) = self.job.take() else { return false };
        let answer = answer.and_then(parse::<T>);
        let about_profile = answer.as_ref().err().is_some_and(text::is_about_profile);
        self.got = Some((key, answer));
        about_profile
    }

    pub fn is_waiting(&self) -> bool {
        self.job.is_some()
    }

    /// Whether this was asked, with or without an answer.
    pub fn has(&self, key: &K) -> bool {
        self.job.as_ref().is_some_and(|(k, _)| k == key) || self.get(key).is_some()
    }

    pub fn get(&self, key: &K) -> Option<&Result<T, Error>> {
        self.got.as_ref().filter(|(k, _)| k == key).map(|(_, answer)| answer)
    }

    /// Whether there is an answer, but to something else.
    pub fn is_other(&self, key: &K) -> bool {
        self.got.as_ref().is_some_and(|(k, _)| k != key)
    }

    /// The answer, if it is no error.
    pub fn value(&self, key: &K) -> Option<&T> {
        self.get(key)?.as_ref().ok()
    }
}
