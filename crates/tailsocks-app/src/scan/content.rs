//! What the text of a code is, and so what may happen with it after a click.
//! Anybody can have written it. So it is only looked at here: nothing is
//! opened, asked or sent, and what is not known can only be copied.

use super::{pairing, tailcat, web};
use crate::links::{self, Target};

/// How much of a text is shown. All of it can be copied.
const SHOWN: usize = 300;

/// It has no `Debug`: it may hold a key.
#[derive(Clone, PartialEq)]
pub enum Content {
    /// It logs a device in. It is never shown, and only goes into the field
    /// for it.
    AuthKey(String),
    /// The code of a TV, see [`is_tv`].
    Tv(String),
    /// One of ours. `None` is one that leads nowhere.
    Link(Option<Target>),
    /// A page where somebody confirms a login.
    Login(String),
    /// It could be a control server.
    Server(String),
    /// Another web link. It can be opened.
    Web(String),
    /// A web link that cannot be opened.
    OddWeb(String),
    /// What opens the form for a tunnel, and the whole text. It has a secret,
    /// so it is not shown.
    Tailcat(tailcat::Found, String),
    /// A device that can be managed. `None` is a code that cannot be read. It
    /// is not shown either.
    Pairing(Option<pairing::Code>),
    /// It looks like another key, or has one in it. It is not shown.
    Secret(String),
    Text(String),
}

impl Content {
    pub fn of(text: &str) -> Content {
        let text = text.trim();
        let owned = || text.to_owned();
        let word = !text.is_empty() && !text.contains(|c: char| c.is_whitespace() || c.is_control());
        if word && is_auth_key(text) {
            Content::AuthKey(owned())
        } else if is_tv(text) {
            Content::Tv(owned())
        } else if let Some(found) = tailcat::of_code(text) {
            Content::Tailcat(found, owned())
        } else if text.starts_with(pairing::START) {
            Content::Pairing(pairing::read(text))
        } else if has_secret(text) {
            Content::Secret(owned())
        } else if text.get(..10).is_some_and(|scheme| scheme.eq_ignore_ascii_case("tailsocks:")) {
            Content::Link(links::parse(text))
        } else if word && is_login(text) {
            Content::Login(owned())
        } else if word && is_server(text) {
            Content::Server(owned())
        } else if word && web::read(text).is_some() {
            Content::Web(owned())
        } else if word && web::is_meant(text) {
            Content::OddWeb(owned())
        } else {
            Content::Text(owned())
        }
    }

    /// The message that says what it is.
    pub fn id(&self) -> &'static str {
        match self {
            Content::AuthKey(_) => "scan-is-key",
            Content::Tv(_) => "scan-is-tv",
            Content::Link(Some(_)) => "scan-is-link",
            Content::Link(None) => "scan-is-wrong-link",
            Content::Login(_) => "scan-is-login",
            Content::Server(_) => "scan-is-server",
            Content::Web(_) => "code-is-web",
            Content::OddWeb(_) => "code-is-odd-web",
            Content::Tailcat(..) => "code-is-tailcat",
            Content::Pairing(Some(_)) => "code-is-pairing",
            Content::Pairing(None) => "code-is-odd-pairing",
            Content::Secret(_) => "scan-is-secret",
            Content::Text(_) => "scan-is-text",
        }
    }

    /// What can be copied. An auth key only goes into its field, the code of a
    /// TV or of a device to the page for it, and one of our links only opens a
    /// page.
    pub fn copyable(&self) -> Option<&str> {
        match self {
            Content::Login(text) | Content::Server(text) | Content::Web(text) | Content::OddWeb(text) => Some(text),
            Content::Tailcat(_, text) | Content::Secret(text) | Content::Text(text) => Some(text),
            Content::AuthKey(_) | Content::Tv(_) | Content::Link(_) | Content::Pairing(_) => None,
        }
    }

    /// What of it is shown, or `None` if nothing is.
    pub fn shown(&self) -> Option<String> {
        match self {
            Content::Login(text) | Content::Server(text) | Content::Text(text) => Some(shown(text)),
            Content::Web(text) | Content::OddWeb(text) => Some(shown(text)),
            Content::AuthKey(_) | Content::Tv(_) | Content::Link(_) | Content::Pairing(_) => None,
            Content::Tailcat(..) | Content::Secret(_) => None,
        }
    }

    /// What can be opened after a question. A link for a login never is: that
    /// would let somebody else's device in.
    pub fn page(&self) -> Option<web::Page> {
        match self {
            Content::Server(text) | Content::Web(text) => web::read(text),
            _ => None,
        }
    }
}

/// Not too long, and nothing in it changes how the rest looks.
fn shown(text: &str) -> String {
    let steers = |c: char| {
        matches!(c, '\u{ad}' | '\u{61c}' | '\u{180e}' | '\u{200b}'..='\u{200f}' | '\u{2028}'..='\u{202e}')
            || matches!(c, '\u{2060}'..='\u{206f}' | '\u{feff}' | '\u{fff9}'..='\u{fffb}' | '\u{e0000}'..='\u{e007f}')
    };
    let mut out: String = text.chars().take(SHOWN).map(|c| if c.is_control() || steers(c) { ' ' } else { c }).collect();
    if text.chars().nth(SHOWN).is_some() {
        out.push('…');
    }
    out
}

/// The same kinds as in Android's `core/KeySetup.kt` (commit `c2224f4b`), and
/// those of older Headscale, which are 48 hex digits.
fn is_auth_key(text: &str) -> bool {
    let known = ["tskey-auth-", "tskey-client-", "hskey-auth-"].iter().any(|prefix| text.starts_with(prefix));
    known || text.len() == 48 && text.bytes().all(|byte| byte.is_ascii_hexdigit())
}

/// Tokens of an admin or an AI agent, keys inside a command, and addresses of
/// TailCat, which are secrets too.
fn has_secret(text: &str) -> bool {
    let key = ["tskey-", "hskey-", "tsmcp-", "nodekey-priv", "privkey:", "psk:"].iter().any(|part| text.contains(part));
    // Also in quotes or in a link.
    let between = |c: char| !c.is_ascii_alphanumeric() && !"-_".contains(c);
    key || text.split(between).any(tailcat::is_address)
}

/// Whether it has the form of a code that a TV shows, of any version: it is
/// `looksLikeSetupCode` of Android's `core/KeySetup.kt`. The layer reads it.
pub fn is_tv(text: &str) -> bool {
    let text = text.trim();
    let Some((head, body)) = text.split_once(':') else { return false };
    let version = head.get(..3).filter(|tsp| tsp.eq_ignore_ascii_case("TSP")).and_then(|_| head.get(3..));
    version.is_some_and(|n| (1..=3).contains(&n.len()) && n.bytes().all(|b| b.is_ascii_digit()))
        && (1..=160).contains(&body.len())
        && body.bytes().all(|b| b.is_ascii_alphanumeric())
}

/// The host and what follows it, of a web address without a name or password.
fn web(text: &str) -> Option<(&str, &str)> {
    let (scheme, rest) = text.split_once("://")?;
    if !scheme.eq_ignore_ascii_case("http") && !scheme.eq_ignore_ascii_case("https") {
        return None;
    }
    let (host, path) = rest.split_at(rest.find(['/', '?', '#', '\\']).unwrap_or(rest.len()));
    (!host.is_empty() && !host.contains('@')).then_some((host, path))
}

/// Of Tailscale, and of Headscale, whatever its host is.
fn is_login(text: &str) -> bool {
    web(text).is_some_and(|(host, path)| {
        host.eq_ignore_ascii_case("login.tailscale.com") && path.starts_with("/a/")
            || path.starts_with("/register/")
            || path.starts_with("/auth/register/")
    })
}

/// Only an address such as the one that a login on a TV takes: ASCII, so that
/// no other letter looks like one of them, and nothing after its path.
fn is_server(text: &str) -> bool {
    text.len() <= 255
        && text.bytes().all(|byte| byte.is_ascii_graphic())
        && web(text).is_some_and(|(_, path)| !path.contains(['?', '#', '\\']))
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::ui::Page;

    fn id(text: &str) -> &'static str {
        Content::of(text).id()
    }

    #[test]
    fn a_key_is_never_shown_or_copied() {
        let old = "0123456789abcdef".repeat(3);
        for key in ["tskey-auth-kA1CNTRL-secret", " tskey-client-k-s?ephemeral=false\n", "hskey-auth-a-b", &old] {
            let content = Content::of(key);
            assert!(content == Content::AuthKey(key.trim().into()), "{key}");
            assert_eq!((content.shown(), content.copyable()), (None, None), "{key}");
        }
        assert_eq!(id(&old[1..]), "scan-is-text");
    }

    /// They are not for a login, but a screen is still no place for them.
    #[test]
    fn other_secrets_are_only_copied() {
        let tailcat = format!("tailcat connect {}", tailcat::tests::address());
        for text in [
            "tskey-api-kA1CNTRL-secret",
            "hskey-api-a-b",
            "TAILSOCKS_MCP_TOKEN=tsmcp-0a1b2c",
            "tailscale up --auth-key=tskey-auth-kA1-secret",
            "https://example.com/?key=tskey-auth-kA1-secret",
            "tailsocks://peers?k=tskey-auth-kA1-secret",
            "two words tskey-auth-kA1",
            &tailcat,
        ] {
            let content = Content::of(text);
            assert_eq!((content.id(), content.shown(), content.copyable()), ("scan-is-secret", None, Some(text)));
        }
        assert_eq!(id("tcp and tc are no addresses"), "scan-is-text");
    }

    /// The cases of `aSetupCodeIsKnownByItsShape` in Android's KeySetupTest.
    #[test]
    fn a_tv_is_known_by_the_form_of_its_code() {
        let body = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ".repeat(3)[..84].to_owned();
        let (now, first) = (format!("TSP2:{body}"), format!("TSP1:{body}"));
        let (short, long) = (format!("TSP2:{}", "7".repeat(78)), format!("TSP2:{}", "Z".repeat(96)));
        let low = format!("  {}\n", now.to_lowercase());
        for code in [&now, &first, &short, &long, &low, "TSP3:ABC123", "TSP12:ABC123"] {
            assert!(is_tv(code) && Content::of(code) == Content::Tv(code.trim().into()), "{code}");
        }
        let too_long = ["TSP1:", "TSP2:"].map(|head| head.to_owned() + &"A".repeat(161));
        for other in [
            "",
            "TSP1:",
            "TSP2:",
            "TSP:ABC",
            "TSP1 ABC",
            "TSP2 ABC",
            "TSP1:ABC DEF",
            "TSP2:ABC-DEF",
            "XTSP1:ABC",
            "XTSP2:ABC",
            "https://example.com/TSP1:ABC",
            "https://example.com/TSP2:ABC",
            "tailsocks://scan",
            "tskey-auth-kAbCdEf1CNTRL-0123456789abcdef",
            "TSP1234:ABC",
            "\u{422}SP2:ABC",
            "t\u{17f}p2:ABC",
            &too_long[0],
            &too_long[1],
        ] {
            assert!(!is_tv(other), "{other}");
        }
    }

    #[test]
    fn our_links_follow_their_own_rules() {
        for (link, target) in [
            ("tailsocks://peers", Some(Target::Page(Page::Devices))),
            ("TAILSOCKS://peers", Some(Target::Page(Page::Devices))),
            ("tailsocks://peers?device=a", None),
            ("tailsocks://tailcat/add?cmd=x", None),
            ("tailsocks:", None),
        ] {
            let content = Content::of(link);
            assert!(content == Content::Link(target), "{link}");
            assert_eq!((content.shown(), content.copyable()), (None, None), "{link}");
        }
        assert_eq!(id("tailsocks and more"), "scan-is-text");
    }

    #[test]
    fn web_addresses_are_shown_and_only_a_plain_one_is_a_server() {
        for text in [
            "https://login.tailscale.com/a/1234",
            "HTTPS://LOGIN.TAILSCALE.COM/a/1234",
            "http://headscale.lan:8080/register/abc",
            "https://hs.example/auth/register/abc?x=1",
        ] {
            assert_eq!(id(text), "scan-is-login", "{text}");
            assert_eq!(Content::of(text).shown().as_deref(), Some(text));
        }
        for text in
            ["https://hs.example.com", "http://192.168.1.2:8080/", "https://hs.example/base", "http://[fd00::1]:8"]
        {
            assert_eq!(id(text), "scan-is-server", "{text}");
            assert_eq!(Content::of(text).page().unwrap().url, text);
        }
        let long = format!("https://example.com/{}", "a".repeat(255));
        for text in ["https://hs.example.com/?x=1", "https://hs.example.com#x", &long] {
            assert_eq!(id(text), "code-is-web", "{text}");
            assert_eq!(Content::of(text).page().unwrap().url, text);
        }
        for text in [
            "https://",
            "https:///path",
            "https://me@hs.example.com",
            "https://me:pw@hs.example.com/register/a",
            "https://hs.example.com\\@evil.example",
            "https://h\u{435}adscale.example.com",
        ] {
            let content = Content::of(text);
            assert_eq!((content.id(), content.copyable()), ("code-is-odd-web", Some(text)));
            assert_eq!(content.page(), None, "{text}");
        }
        for text in [
            "hs.example.com",
            "ftp://hs.example.com",
            "javascript:alert(1)",
            "file:///etc/passwd",
            "https://hs.example.com and more",
            "WIFI:S:home;P:password;;",
            "",
        ] {
            assert_eq!(id(text), "scan-is-text", "{text}");
            assert_eq!(Content::of(text).page(), None, "{text}");
        }
        for login in ["https://login.tailscale.com/a/1234", "http://headscale.lan:8080/register/abc"] {
            assert_eq!(Content::of(login).page(), None, "it would let somebody's device in");
        }
    }

    /// Both are only for another page of this app.
    #[test]
    fn tailcat_and_pairing_codes_are_known_but_never_shown() {
        let address = tailcat::tests::address();
        for text in [
            address.clone(),
            format!(" tailcat forward {address} 22\ntailcat socks {address}\n"),
            format!("tailsocks://tailcat/add?cmd=tailcat%20forward%20{address}%2022"),
        ] {
            let content = Content::of(&text);
            assert!(matches!(&content, Content::Tailcat(found, _) if found.address == address), "{text}");
            assert_eq!((content.shown(), content.copyable()), (None, Some(text.trim())));
            assert_eq!(content.page(), None);
        }
        // A command that is not known still has a secret in it.
        for text in [format!("tailcat ssh '{address}'"), format!("https://example.com/?a={address}")] {
            assert_eq!(id(&text), "scan-is-secret", "{text}");
        }
        for (text, want) in
            [("tsremote:1?c=012345&n=nA", "code-is-pairing"), ("tsremote:2?c=012345&n=nA", "code-is-odd-pairing")]
        {
            let content = Content::of(text);
            assert_eq!((content.id(), content.shown(), content.copyable()), (want, None, None));
        }
    }

    #[test]
    fn a_long_or_strange_text_is_made_harmless_but_copied_as_it_is() {
        let long = "я".repeat(SHOWN + 1);
        let content = Content::of(&long);
        assert_eq!(content.shown().unwrap().chars().count(), SHOWN + 1);
        assert!(content.shown().unwrap().ends_with('…') && content.copyable() == Some(&long));
        assert_eq!(Content::of(&long[2..]).shown().as_deref(), Some(&long[2..]));
        let strange = "a\u{202e}gnp.exe\nb\u{0}c\u{200b}d\u{feff}e\u{2066}f";
        assert_eq!(Content::of(strange).shown().as_deref(), Some("a gnp.exe b c d e f"));
        assert_eq!(Content::of(strange).copyable(), Some(strange));
    }
}
