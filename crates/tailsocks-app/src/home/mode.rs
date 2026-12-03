//! The switch for the mode in the account's card: proxy, TUN via hev or
//! native TUN. Everything it shows comes from the TUN service's status, which
//! the layer passes on; nothing that was clicked counts. Drawing is in
//! [`crate::screens::home`].
//!
//! Native TUN runs the service's own tailscaled, not one of the proxy
//! accounts, so while it is on it is the mode of the whole computer and every
//! card shows it. TUN via hev belongs to one account; the others show the
//! switch disabled with the reason. Only one mode of TUN can be on at a time.

use tailsocks_backend::Call;
use tailsocks_backend::protocol::{Tun, TunStatus};

use super::info::Mode;

/// Why the switch cannot be used now, as a text ID. Some take `$name`.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Why {
    /// The service did not answer, or its answer is old.
    Unknown,
    /// No owner yet: an administrator chooses the first one.
    NoOwner,
    OtherUser,
    /// A mode is being turned on or off, or its guard is not known to be gone.
    Changing,
    /// TUN via hev is on for another account, named in [`ModeSwitch::holder`].
    HeldBy,
    /// Only one mode of TUN can be on: the current one must be turned off
    /// first. The other modes are disabled, going back to the proxy is not.
    OneAtATime,
}

impl Why {
    pub fn text(self) -> &'static str {
        match self {
            Why::Unknown => "home-mode-unknown",
            Why::NoOwner => "home-mode-no-owner",
            Why::OtherUser => "home-mode-other-user",
            Why::Changing => "home-mode-changing",
            Why::HeldBy => "home-mode-held",
            Why::OneAtATime => "home-mode-one",
        }
    }
}

#[derive(Clone, Debug, PartialEq)]
pub struct ModeSwitch {
    /// `None` when it is not known: nothing is selected then.
    pub current: Option<Mode>,
    pub offered: Vec<Mode>,
    /// Those that a click may choose now. The current one is never here.
    pub enabled: Vec<Mode>,
    pub why: Option<Why>,
    /// The name of the account that holds TUN via hev, for [`Why::HeldBy`].
    pub holder: String,
}

/// What choosing a mode does: the same calls as on the TUN page.
#[derive(Clone, Debug, PartialEq, Eq)]
pub enum ModeCall {
    /// Asked in the app first, as on the TUN page, then by the system.
    NativeOn,
    /// Asked in the app first while the block is on, as on the TUN page.
    NativeOff,
    /// The system confirms the user first, as on the TUN page.
    HevOn(String),
    HevOff,
}

impl ModeCall {
    pub fn call(&self) -> Call {
        match self {
            ModeCall::NativeOn => Call::TunOn {},
            ModeCall::NativeOff => Call::TunOff {},
            ModeCall::HevOn(id) => Call::TunHevOn { id: id.clone(), lan: false },
            ModeCall::HevOff => Call::TunHevOff {},
        }
    }
}

/// The switch of the account `id`, `None` to hide it. `tun` is the last
/// answer that is still valid, `None` if TUN is not available here or there
/// is none. `names` gives an account's name from its ID.
pub fn mode_switch(tun: Option<&Tun>, id: &str, name: impl Fn(&str) -> Option<String>) -> Option<ModeSwitch> {
    let tun = tun?;
    // Without a service there is only the proxy, and nothing to choose.
    if tun.service == "absent" {
        return None;
    }
    let shown = |current, offered: Vec<Mode>, enabled, why| ModeSwitch {
        current,
        offered,
        enabled,
        why,
        holder: String::new(),
    };
    let Some(s) = tun.status.as_ref().filter(|_| tun.service == "answers") else {
        return Some(shown(None, vec![Mode::Proxy, Mode::TunNative], vec![], Some(Why::Unknown)));
    };
    let offered: Vec<Mode> = Mode::ALL.into_iter().filter(|mode| *mode != Mode::TunHev || s.hev.is_some()).collect();
    let owner = match tun.owner.as_str() {
        "none" => Some(Why::NoOwner),
        "other" => Some(Why::OtherUser),
        _ => None, // the service decides, as on the TUN page
    };
    let (current, mut enabled, mut why) = state(s, id);
    let mut holder = String::new();
    if why == Some(Why::HeldBy) {
        let h = s.hev.as_ref().map(|h| (h.account.as_str(), h.name.as_str())).unwrap_or_default();
        holder = name(h.0).or_else(|| (!h.1.is_empty()).then(|| h.1.to_owned())).unwrap_or_else(|| h.0.to_owned());
    }
    if let Some(owner) = owner {
        // Turning off still works for the owner only, so nothing is offered.
        (enabled, why) = (vec![], Some(owner));
    }
    enabled.retain(|mode| offered.contains(mode) && Some(*mode) != current);
    Some(ModeSwitch { current, offered, enabled, why, holder })
}

/// The current mode, what may be chosen and why not the rest.
fn state(s: &TunStatus, id: &str) -> (Option<Mode>, Vec<Mode>, Option<Why>) {
    let native_idle = !s.enabled && s.state == "stopped";
    let hev = s.hev.as_ref();
    let hev_idle = hev.is_none_or(|h| !h.enabled && h.state == "stopped" && h.guard == "off");
    if s.enabled {
        return (Some(Mode::TunNative), vec![Mode::Proxy], Some(Why::OneAtATime));
    }
    match hev.filter(|h| h.enabled) {
        Some(h) if h.account == id => return (Some(Mode::TunHev), vec![Mode::Proxy], Some(Why::OneAtATime)),
        // This account is a proxy for certain; another one has TUN.
        Some(_) => return (Some(Mode::Proxy), vec![], Some(Why::HeldBy)),
        None => {}
    }
    if !native_idle || !hev_idle {
        return (None, vec![], Some(Why::Changing));
    }
    (Some(Mode::Proxy), Mode::ALL.to_vec(), None)
}

/// What choosing `to` does, if anything.
pub fn change(switch: &ModeSwitch, id: &str, to: Mode) -> Option<ModeCall> {
    if !switch.enabled.contains(&to) {
        return None;
    }
    match (switch.current?, to) {
        (Mode::Proxy, Mode::TunNative) => Some(ModeCall::NativeOn),
        (Mode::Proxy, Mode::TunHev) => Some(ModeCall::HevOn(id.to_owned())),
        (Mode::TunNative, Mode::Proxy) => Some(ModeCall::NativeOff),
        (Mode::TunHev, Mode::Proxy) => Some(ModeCall::HevOff),
        _ => None,
    }
}

#[cfg(test)]
mod tests {
    use tailsocks_backend::protocol::TunHev;

    use super::*;
    use crate::i18n::I18n;

    fn hev(enabled: bool, account: &str, state: &str, guard: &str) -> TunHev {
        TunHev {
            enabled,
            account: account.into(),
            name: format!("{account} name"),
            state: state.into(),
            guard: guard.into(),
            ..TunHev::default()
        }
    }

    fn tun(enabled: bool, state: &str, hev: Option<TunHev>) -> Tun {
        Tun {
            service: "answers".into(),
            owner: "you".into(),
            status: Some(TunStatus { enabled, state: state.into(), hev, ..TunStatus::default() }),
            ..Tun::default()
        }
    }

    fn no_names(_: &str) -> Option<String> {
        None
    }

    fn of(tun: &Tun, id: &str) -> ModeSwitch {
        mode_switch(Some(tun), id, |id| (id == "b").then(|| "Bob".to_owned())).unwrap()
    }

    #[test]
    fn hidden_without_tun() {
        assert_eq!(mode_switch(None, "a", no_names), None, "not available, or no valid answer");
        let absent = Tun { service: "absent".into(), ..Tun::default() };
        assert_eq!(mode_switch(Some(&absent), "a", no_names), None, "no service: only the proxy");
    }

    #[test]
    fn unknown_selects_nothing() {
        for t in
            [Tun { service: "unknown".into(), ..Tun::default() }, Tun { status: None, ..tun(false, "stopped", None) }]
        {
            let s = mode_switch(Some(&t), "a", no_names).unwrap();
            assert_eq!((s.current, s.why), (None, Some(Why::Unknown)));
            assert!(s.enabled.is_empty());
            assert!(!s.offered.contains(&Mode::TunHev), "hev is not claimed");
        }
        // A guard that is not known to be gone is not "off".
        let s = of(&tun(false, "stopped", Some(hev(false, "a", "stopped", "unknown"))), "a");
        assert_eq!((s.current, s.why), (None, Some(Why::Changing)));
        let s = of(&tun(false, "running", None), "a");
        assert_eq!((s.current, s.why), (None, Some(Why::Changing)), "native is stopping");
        assert!(s.enabled.is_empty());
    }

    #[test]
    fn idle_offers_both_modes() {
        let t = tun(false, "stopped", Some(hev(false, "", "stopped", "off")));
        let s = of(&t, "a");
        assert_eq!((s.current, s.why), (Some(Mode::Proxy), None));
        assert_eq!(s.offered, Mode::ALL);
        assert_eq!(s.enabled, [Mode::TunHev, Mode::TunNative]);
        assert_eq!(change(&s, "a", Mode::TunHev), Some(ModeCall::HevOn("a".into())));
        assert_eq!(change(&s, "a", Mode::TunNative), Some(ModeCall::NativeOn));
        assert_eq!(change(&s, "a", Mode::Proxy), None, "already the proxy");
        // A service without hev offers no hev.
        let s = of(&tun(false, "stopped", None), "a");
        assert_eq!(s.offered, [Mode::Proxy, Mode::TunNative]);
        assert_eq!(change(&s, "a", Mode::TunHev), None);
    }

    #[test]
    fn hev_belongs_to_one_account() {
        let t = tun(false, "stopped", Some(hev(true, "b", "running", "on")));
        let mine = of(&t, "b");
        assert_eq!((mine.current, mine.enabled.as_slice()), (Some(Mode::TunHev), &[Mode::Proxy][..]));
        assert_eq!(mine.why, Some(Why::OneAtATime));
        assert_eq!(change(&mine, "b", Mode::Proxy), Some(ModeCall::HevOff));
        assert_eq!(change(&mine, "b", Mode::TunNative), None, "one mode at a time");
        let other = of(&t, "a");
        assert_eq!((other.current, other.why, other.holder.as_str()), (Some(Mode::Proxy), Some(Why::HeldBy), "Bob"));
        assert!(other.enabled.is_empty());
        assert_eq!(change(&other, "a", Mode::TunHev), None);
        // An account that the app does not know keeps the service's name.
        let t = tun(false, "stopped", Some(hev(true, "c", "starting", "on")));
        assert_eq!(of(&t, "a").holder, "c name");
        // Still wanted while it does not run: the guard holds the traffic.
        assert_eq!(of(&t, "c").current, Some(Mode::TunHev));
    }

    #[test]
    fn native_is_the_whole_computer() {
        let t = tun(true, "running", Some(hev(false, "", "stopped", "off")));
        for id in ["a", "b"] {
            let s = of(&t, id);
            assert_eq!((s.current, s.enabled.as_slice()), (Some(Mode::TunNative), &[Mode::Proxy][..]));
            assert_eq!(change(&s, id, Mode::Proxy), Some(ModeCall::NativeOff));
            assert_eq!(change(&s, id, Mode::TunHev), None);
        }
    }

    #[test]
    fn only_the_owner_changes_it() {
        for (owner, why) in [("none", Why::NoOwner), ("other", Why::OtherUser)] {
            let t = Tun { owner: owner.into(), ..tun(false, "stopped", None) };
            let s = of(&t, "a");
            assert_eq!((s.current, s.why), (Some(Mode::Proxy), Some(why)), "it is still known");
            assert!(s.enabled.is_empty());
        }
        // An owner that is not known is left to the service, as on the TUN page.
        let t = Tun { owner: String::new(), ..tun(false, "stopped", None) };
        assert!(!of(&t, "a").enabled.is_empty());
    }

    #[test]
    fn the_calls_are_those_of_the_tun_page() {
        let json = |call: Call| serde_json::to_value(call).unwrap();
        assert_eq!(json(ModeCall::NativeOn.call()), json(Call::TunOn {}));
        assert_eq!(json(ModeCall::NativeOff.call()), json(Call::TunOff {}));
        assert_eq!(json(ModeCall::HevOn("a".into()).call()), json(Call::TunHevOn { id: "a".into(), lan: false }));
        assert_eq!(json(ModeCall::HevOff.call()), json(Call::TunHevOff {}));
        // The system confirms the user for both ways to turn TUN on.
        for call in [ModeCall::NativeOn, ModeCall::HevOn("a".into())] {
            assert!(crate::confirm::needs(&call.call()).is_some(), "{call:?}");
        }
    }

    #[test]
    fn every_language_has_the_texts() {
        let all = [Why::Unknown, Why::NoOwner, Why::OtherUser, Why::Changing, Why::HeldBy, Why::OneAtATime];
        for language in ["en", "ru", "ja", "ko", "zh-CN", "zh-TW"] {
            let i18n = I18n::new(Some(language));
            assert!(Mode::ALL.iter().all(|mode| i18n.has(mode.text())), "{language}");
            assert!(all.iter().all(|why| i18n.has(why.text())), "{language}");
            assert!(i18n.has("home-mode-native-own"), "{language}");
        }
    }
}
