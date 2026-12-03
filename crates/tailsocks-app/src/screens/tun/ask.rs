//! What needs a yes first.

use tailsocks_backend::Call;

/// All of these but `On` may allow direct access.
#[derive(Clone, Copy, Debug, PartialEq)]
pub enum Ask {
    /// With the limits: they are not on the page above the button.
    On,
    Off,
    Unprotect,
    Direct,
    BeforeRoutes,
    ControlLookup,
    Disconnect,
    NoExitNode,
    Lan,
    Logout,
}

impl Ask {
    #[cfg(test)]
    pub const ALL: [Ask; 10] = [
        Ask::On,
        Ask::Off,
        Ask::Unprotect,
        Ask::Direct,
        Ask::BeforeRoutes,
        Ask::ControlLookup,
        Ask::Disconnect,
        Ask::NoExitNode,
        Ask::Lan,
        Ask::Logout,
    ];

    /// The question, what it does, and the button.
    pub fn texts(self) -> [&'static str; 3] {
        match self {
            Ask::On => ["tun-ask-on", "tun-ask-on-text", "tun-on"],
            Ask::Off => ["tun-ask-off", "tun-ask-off-text", "tun-ask-off-confirm"],
            Ask::Unprotect => ["tun-ask-unprotect", "tun-ask-unprotect-text", "tun-ask-unprotect-confirm"],
            Ask::Direct => ["tun-ask-direct", "tun-ask-direct-text", "tun-ask-direct-confirm"],
            Ask::BeforeRoutes => ["tun-ask-routes", "tun-ask-routes-text", "tun-ask-direct-confirm"],
            Ask::ControlLookup => ["tun-ask-lookup", "tun-ask-lookup-text", "tun-ask-lookup-confirm"],
            Ask::Disconnect => ["tun-ask-disconnect", "tun-ask-disconnect-text", "tun-disconnect"],
            Ask::NoExitNode => ["tun-ask-no-exit", "tun-ask-no-exit-text", "tun-ask-no-exit-confirm"],
            Ask::Lan => ["tun-ask-lan", "tun-ask-lan-text", "tun-ask-lan-confirm"],
            Ask::Logout => ["tun-ask-logout", "tun-ask-logout-text", "tun-logout"],
        }
    }

    /// What the others have in common. These are not about the connections of
    /// programs to the internet.
    pub fn consequences(self) -> Option<&'static str> {
        let other = matches!(self, Ask::On | Ask::BeforeRoutes | Ask::ControlLookup | Ask::Lan);
        (!other).then_some("tun-consequences")
    }

    /// It is about TUN's tailscaled, so that must have answered.
    pub fn is_for_node(self) -> bool {
        matches!(self, Ask::Disconnect | Ask::NoExitNode | Ask::Lan | Ask::Logout)
    }

    pub fn call(self) -> Call {
        match self {
            Ask::On => Call::TunOn {},
            Ask::Off => Call::TunOff {},
            Ask::Unprotect => settings(Some(false), None),
            Ask::Direct => settings(None, Some("direct")),
            Ask::BeforeRoutes => before_routes(true),
            Ask::ControlLookup => control_lookup(true),
            Ask::Disconnect => Call::TunConnect { connected: false },
            Ask::NoExitNode => Call::TunExitNode { id: Some(String::new()), allow_lan: None },
            Ask::Lan => Call::TunExitNode { id: None, allow_lan: Some(true) },
            Ask::Logout => Call::TunLogout {},
        }
    }
}

pub fn settings(kill_switch: Option<bool>, on_failure: Option<&str>) -> Call {
    let on_failure = on_failure.map(str::to_owned);
    Call::TunSettings { kill_switch, on_failure, before_routes: None, control_lookup: None }
}

pub fn before_routes(allow: bool) -> Call {
    Call::TunSettings { kill_switch: None, on_failure: None, before_routes: Some(allow), control_lookup: None }
}

pub fn control_lookup(allow: bool) -> Call {
    Call::TunSettings { kill_switch: None, on_failure: None, before_routes: None, control_lookup: Some(allow) }
}
