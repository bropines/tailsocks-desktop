//! Windows Hello through `UserConsentVerifier`. Windows itself falls back to
//! the PIN or the password of the account if there is no face or finger.

use windows::Security::Credentials::UI::{
    UserConsentVerificationResult as Verdict, UserConsentVerifier, UserConsentVerifierAvailability as Available,
};
use windows::core::HSTRING;

use super::{Confirmer, Outcome};

pub struct Hello;

fn not_available(state: Available) -> &'static str {
    match state {
        Available::DeviceNotPresent => "Windows Hello has no device here",
        Available::NotConfiguredForUser => "Windows Hello is not set up for this user",
        Available::DisabledByPolicy => "Windows Hello is turned off by a policy",
        Available::DeviceBusy => "Windows Hello is busy",
        _ => "Windows Hello is not available",
    }
}

impl Confirmer for Hello {
    fn available(&self) -> Result<(), String> {
        let state = UserConsentVerifier::CheckAvailabilityAsync()
            .and_then(|op| op.join())
            .map_err(|e| format!("Windows Hello: {e}"))?;
        if state == Available::Available { Ok(()) } else { Err(not_available(state).into()) }
    }

    fn confirm(&self, reason: &str) -> Outcome {
        let result = UserConsentVerifier::RequestVerificationAsync(&HSTRING::from(reason)).and_then(|op| op.join());
        match result {
            Ok(Verdict::Verified) => Outcome::Confirmed,
            Ok(Verdict::Canceled) => Outcome::Cancelled,
            Ok(Verdict::RetriesExhausted) => Outcome::Failed("too many wrong tries".into()),
            Ok(Verdict::DeviceBusy) => Outcome::Failed("Windows Hello is busy".into()),
            Ok(Verdict::DisabledByPolicy) => Outcome::Failed("Windows Hello is turned off by a policy".into()),
            Ok(Verdict::NotConfiguredForUser) => Outcome::Failed("Windows Hello is not set up for this user".into()),
            Ok(Verdict::DeviceNotPresent) => Outcome::Failed("Windows Hello has no device here".into()),
            Ok(_) => Outcome::Failed("Windows Hello did not verify the user".into()),
            Err(e) => Outcome::Failed(format!("Windows Hello: {e}")),
        }
    }
}
