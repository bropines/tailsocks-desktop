//! LocalAuthentication: Touch ID, the Apple Watch or the login password
//! (`LAPolicyDeviceOwnerAuthentication`). The framework is linked here and
//! its class is used through objc2, so no other crate is needed.

use std::sync::mpsc;

use block2::RcBlock;
use objc2::msg_send;
use objc2::rc::Retained;
use objc2::runtime::{AnyClass, AnyObject, Bool};
use objc2_foundation::NSString;

use super::{Confirmer, Outcome};

#[link(name = "LocalAuthentication", kind = "framework")]
unsafe extern "C" {}

/// `LAPolicyDeviceOwnerAuthentication`: biometrics, or else the password.
const POLICY: isize = 2;
/// `LAErrorUserCancel`, `LAErrorSystemCancel` and `LAErrorAppCancel`.
const CANCELS: [isize; 3] = [-2, -4, -9];

pub struct LocalAuthentication;

fn context() -> Result<Retained<AnyObject>, String> {
    let class = AnyClass::get(c"LAContext").ok_or("LocalAuthentication is not there")?;
    // SAFETY: `new` of an NSObject subclass returns an owned object.
    Ok(unsafe { msg_send![class, new] })
}

/// The words of an `NSError`, which may be null.
fn why(error: *mut AnyObject) -> String {
    if error.is_null() {
        return "no reason given".into();
    }
    // SAFETY: a non-null error of a reply is an NSError.
    let text: Option<Retained<NSString>> = unsafe { msg_send![error, localizedDescription] };
    text.map_or_else(|| "no reason given".into(), |text| text.to_string())
}

impl Confirmer for LocalAuthentication {
    fn available(&self) -> Result<(), String> {
        let context = context()?;
        let mut error: *mut AnyObject = std::ptr::null_mut();
        // SAFETY: the selector exists, and `error` is its `NSError **`.
        let can: Bool =
            unsafe { msg_send![&context, canEvaluatePolicy: POLICY, error: &mut error as *mut *mut AnyObject] };
        if can.as_bool() { Ok(()) } else { Err(why(error)) }
    }

    fn confirm(&self, reason: &str) -> Outcome {
        let context = match context() {
            Ok(context) => context,
            Err(why) => return Outcome::Failed(why),
        };
        let (sender, answer) = mpsc::channel();
        let block = RcBlock::new(move |ok: Bool, error: *mut AnyObject| {
            let outcome = if ok.as_bool() {
                Outcome::Confirmed
            } else {
                // SAFETY: a non-null error of a reply is an NSError.
                let code: isize = if error.is_null() { 0 } else { unsafe { msg_send![error, code] } };
                if CANCELS.contains(&code) { Outcome::Cancelled } else { Outcome::Failed(why(error)) }
            };
            let _ = sender.send(outcome);
        });
        let reason = NSString::from_str(reason);
        // SAFETY: the reply block has the types of the method's header, and
        // the context lives until the answer is here.
        unsafe {
            let _: () = msg_send![&context, evaluatePolicy: POLICY, localizedReason: &*reason, reply: &*block];
        }
        answer.recv().unwrap_or_else(|_| Outcome::Failed("no answer from the system".into()))
    }
}
