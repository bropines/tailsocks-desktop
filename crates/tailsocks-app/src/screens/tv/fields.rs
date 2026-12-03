//! What the person enters for a TV, as Android's `core/KeySetup.kt` (commit
//! `c2224f4b`) looks at it. The layer checks all of it again.

/// Of a key, in characters. The layer has the same limit.
const LONGEST_KEY: usize = 512;
const LONGEST_SERVER: usize = 255;

/// What the field for the key holds.
#[derive(Clone, Copy, Debug, PartialEq)]
pub enum KeyField {
    Empty,
    Known,
    /// Older keys of Headscale have no prefix, so it is sent as it is.
    Other,
    /// A token opens the API of an admin, and logs nothing in.
    ApiToken,
    BadCharacters,
    TooLong,
}

impl KeyField {
    pub fn of(input: &str) -> KeyField {
        let key = input.trim();
        match () {
            _ if key.is_empty() => KeyField::Empty,
            _ if !key.bytes().all(|byte| byte.is_ascii_graphic()) => KeyField::BadCharacters,
            _ if key.len() > LONGEST_KEY => KeyField::TooLong,
            _ if key.starts_with("tskey-api-") => KeyField::ApiToken,
            _ if Kind::of(key) == Kind::Other => KeyField::Other,
            _ => KeyField::Known,
        }
    }

    pub fn can_send(self) -> bool {
        matches!(self, KeyField::Known | KeyField::Other)
    }

    /// The message for it.
    pub fn id(self) -> &'static str {
        match self {
            KeyField::Empty => "tv-key-empty",
            KeyField::Known => "tv-key-known",
            KeyField::Other => "tv-key-other",
            KeyField::ApiToken => "tv-key-api",
            KeyField::BadCharacters => "tv-key-bad",
            KeyField::TooLong => "tv-key-long",
        }
    }
}

/// What a key says of itself with its first characters. Nothing else of it is
/// ever shown.
#[derive(Clone, Copy, Debug, PartialEq)]
pub enum Kind {
    Tailscale,
    /// The secret of an OAuth client can do more than add a device.
    Client,
    Headscale,
    Other,
}

impl Kind {
    pub fn of(key: &str) -> Kind {
        let key = key.trim();
        match () {
            _ if key.starts_with("tskey-auth-") => Kind::Tailscale,
            _ if key.starts_with("tskey-client-") => Kind::Client,
            _ if key.starts_with("hskey-auth-") => Kind::Headscale,
            _ => Kind::Other,
        }
    }

    /// The message that says what the key allows.
    pub fn id(self) -> &'static str {
        match self {
            Kind::Tailscale => "tv-plan-key-tailscale",
            Kind::Client => "tv-plan-key-client",
            Kind::Headscale => "tv-plan-key-headscale",
            Kind::Other => "tv-plan-key-other",
        }
    }
}

/// The control server as it is sent, or `None` if it cannot be. Without a
/// scheme it is https, and an empty one keeps that of the TV.
pub fn server(input: &str) -> Option<String> {
    let input = input.trim();
    let server = if input.is_empty() || input.contains("://") { input.to_owned() } else { format!("https://{input}") };
    if server.is_empty() {
        return Some(server);
    }
    let (scheme, rest) = server.split_once("://")?;
    let host = rest.split('/').next()?;
    let good = (scheme.eq_ignore_ascii_case("http") || scheme.eq_ignore_ascii_case("https"))
        && server.len() <= LONGEST_SERVER
        && server.bytes().all(|byte| byte.is_ascii_graphic())
        && !host.is_empty()
        && !host.starts_with(':')
        && !host.contains('@')
        && !rest.contains(['?', '#', '\\']);
    good.then_some(server)
}

/// The six digits in two groups, as they are read aloud. Anything else is
/// shown as it came, but not a lot of it.
pub fn digits(digits: &str) -> String {
    if digits.len() == 6 && digits.bytes().all(|byte| byte.is_ascii_digit()) {
        return format!("{} {}", &digits[..3], &digits[3..]);
    }
    digits.chars().take(12).filter(|c| !c.is_control()).collect()
}

#[cfg(test)]
mod tests {
    use super::*;

    /// The cases of `theKeyFieldAcceptsWhatTheBridgeAccepts`.
    #[test]
    fn takes_the_keys_that_android_takes() {
        let known = |length: usize| "tskey-auth-".to_owned() + &"a".repeat(length - 11);
        let (longest, too_long) = (known(LONGEST_KEY), known(LONGEST_KEY + 1));
        for (input, field) in [
            ("", KeyField::Empty),
            ("  \n", KeyField::Empty),
            ("tskey-auth-kAbCdEf1CNTRL-0123456789abcdef", KeyField::Known),
            (" tskey-auth-kAbCdEf1CNTRL-0123456789abcdef\n", KeyField::Known),
            ("tskey-client-kAbCdEf1CNTRL-0123?ephemeral=false&preauthorized=true", KeyField::Known),
            ("hskey-auth-0123456789ab-0123456789abcdef", KeyField::Known),
            ("0123456789abcdef0123456789abcdef0123456789abcdef", KeyField::Other),
            ("tskey-auth", KeyField::Other),
            ("tskey-api-kAbCdEf1CNTRL-0123456789abcdef", KeyField::ApiToken),
            ("tskey-auth-kAbCdEf1CNTRL 0123456789abcdef", KeyField::BadCharacters),
            ("tskey-auth-kAbCdEf1CNTRL\n0123456789abcdef", KeyField::BadCharacters),
            ("tskey-auth-ключ", KeyField::BadCharacters),
            ("tskey-auth-k\0", KeyField::BadCharacters),
            (&longest, KeyField::Known),
            (&too_long, KeyField::TooLong),
        ] {
            assert_eq!(KeyField::of(input), field, "{input:?}");
            assert_eq!(field.can_send(), matches!(field, KeyField::Known | KeyField::Other));
        }
        for (key, kind) in [
            ("tskey-auth-k", Kind::Tailscale),
            (" tskey-client-k", Kind::Client),
            ("hskey-auth-k", Kind::Headscale),
            ("tskey-authentic", Kind::Other),
        ] {
            assert_eq!(Kind::of(key), kind, "{key}");
        }
    }

    /// The cases of `theServerFieldAcceptsWhatTheBridgeAccepts`.
    #[test]
    fn takes_the_servers_that_android_takes() {
        for (input, sent) in [
            ("", ""),
            ("   ", ""),
            (" https://hs.example.com ", "https://hs.example.com"),
            ("http://192.168.1.10:8080", "http://192.168.1.10:8080"),
            ("https://hs.example.com/headscale", "https://hs.example.com/headscale"),
            ("HTTPS://hs.example.com", "HTTPS://hs.example.com"),
            ("hs.example.com", "https://hs.example.com"),
            ("hs.example.com:8443", "https://hs.example.com:8443"),
            ("https://[fd00::1]:8443", "https://[fd00::1]:8443"),
        ] {
            assert_eq!(server(input).as_deref(), Some(sent), "{input:?}");
        }
        let long = "https://hs.example.com/".to_owned() + &"a".repeat(LONGEST_SERVER);
        for input in [
            "ftp://hs.example.com",
            "https://",
            "https:///path",
            "https://:8080",
            "https://user:pass@hs.example.com",
            "https://hs.example.com/?a=b",
            "https://hs.example.com?a=b",
            "https://hs.example.com/#top",
            "https://hs example.com",
            "https://пример.рф",
            "https://hs.example.com\\x",
            &long,
        ] {
            assert_eq!(server(input), None, "{input:?}");
        }
    }

    #[test]
    fn digits_are_read_in_two_groups() {
        assert_eq!((digits("527184"), digits("000042")), ("527 184".into(), "000 042".into()));
        for other in ["", "5271", "52718x"] {
            assert_eq!(digits(other), other);
        }
        assert_eq!(digits(&"1\n".repeat(100)), "111111");
    }
}
