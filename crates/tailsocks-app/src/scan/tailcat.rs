//! Reads an address of TailCat, or the commands of the program `tailcat` that
//! have one. They are only data: nothing is ever run, and nothing is kept of
//! what is not known here. It follows `parseImport` of Android's
//! `core/TailcatConnections.kt` (commit `a9dae8cc`), which skips what it does
//! not know. Here that is refused with its reason: a command could do more
//! than a tunnel here does, such as start a program or open a port to the
//! network.

use std::net::SocketAddr;

use super::query;

/// The layer takes addresses of up to 4096 characters, and each command has
/// one.
const MAX: usize = 16 << 10;
const MAX_ADDRESS: usize = 4096;

/// Android's port for `tailcat socks` without one, or with any free one.
const SOCKS: u16 = 1080;

/// What goes into the form. It has no `Debug`: the address is a secret.
#[derive(Clone, PartialEq)]
pub struct Found {
    pub address: String,
    /// As the form takes them, or empty.
    pub forwards: String,
    pub socks: Option<u16>,
}

/// The same characters as in an address. The layer reads it for certain.
pub fn is_address(word: &str) -> bool {
    (61..=MAX_ADDRESS).contains(&word.len())
        && word.starts_with("tc")
        && word.bytes().all(|b| b.is_ascii_alphanumeric() || b"-_".contains(&b))
}

/// The text of Android's `tailsocks://tailcat/add` links, which its QR codes
/// have. Only a QR code may have one, and never a link from outside, see
/// [`crate::links`].
fn from_link(text: &str) -> Option<String> {
    const LINK: &str = "tailsocks://tailcat/add?";
    let start = text.get(..LINK.len()).filter(|start| start.eq_ignore_ascii_case(LINK))?;
    let all = query::read(&text[start.len()..])?;
    match &all[..] {
        [(name, value)] if name == "cmd" || name == "address" => Some(value.clone()),
        _ => None,
    }
}

/// Of a QR code: the same as [`read`], and Android's link.
pub fn of_code(text: &str) -> Option<Found> {
    if text.len() > MAX {
        return None;
    }
    let text = from_link(text).unwrap_or_else(|| text.to_owned());
    read(&text).ok()
}

/// Only a pair of quotes around all of it is taken off.
fn unquoted(word: &str) -> &str {
    let inside = |quote: char| word.strip_prefix(quote)?.strip_suffix(quote);
    inside('"').or_else(|| inside('\'')).unwrap_or(word)
}

/// An error is the message that says why, and has nothing of the text: that
/// may be a secret.
pub fn read(text: &str) -> Result<Found, &'static str> {
    if text.len() > MAX {
        return Err("cat-paste-long");
    }
    let mut found: Option<Found> = None;
    let mut forwards: Vec<&str> = Vec::new();
    for line in text.lines() {
        let words: Vec<&str> = line.split_whitespace().map(unquoted).collect();
        let (address, socks) = match &words[..] {
            [] => continue,
            [address] => (*address, None),
            ["tailcat", "forward", rest @ ..] => {
                let (bind, rest) = option(rest, "--bind")?;
                if bind.is_some_and(|bind| !is_here(bind)) {
                    return Err("cat-paste-lan");
                }
                let [address, ports @ ..] = &rest[..] else { return Err("cat-paste-none") };
                if ports.is_empty() && is_address(address) {
                    return Err("cat-paste-ports");
                }
                for &port in ports {
                    mapping(port)?;
                    if !forwards.contains(&port) {
                        forwards.push(port);
                    }
                }
                (*address, None)
            }
            ["tailcat", "socks", rest @ ..] => {
                let (listen, rest) = option(rest, "--listen")?;
                let port = listen.map_or(Ok(SOCKS), socks_port)?;
                match &rest[..] {
                    [address] => (*address, Some(port)),
                    [] => return Err("cat-paste-none"),
                    _ => return Err("cat-paste-program"),
                }
            }
            ["tailcat", ..] => return Err("cat-paste-other"),
            _ => return Err("cat-paste-none"),
        };
        if !is_address(address) {
            return Err("cat-paste-none");
        }
        match &mut found {
            None => found = Some(Found { address: address.to_owned(), forwards: String::new(), socks }),
            Some(first) if first.address != address => return Err("cat-paste-two"),
            Some(first) if first.socks.is_some() && socks.is_some() && first.socks != socks => {
                return Err("cat-paste-two-proxies");
            }
            Some(first) => first.socks = first.socks.or(socks),
        }
    }
    let mut found = found.ok_or("cat-paste-none")?;
    found.forwards = forwards.join(", ");
    Ok(found)
}

/// Takes out the only option that is known, in one of its two forms. Every
/// other one is an error, and so is a second one.
fn option<'a>(words: &[&'a str], name: &str) -> Result<(Option<&'a str>, Vec<&'a str>), &'static str> {
    let (mut value, mut rest) = (None, Vec::new());
    let mut words = words.iter().copied();
    while let Some(word) = words.next() {
        if !word.starts_with('-') {
            rest.push(word);
            continue;
        }
        let this = match word.split_once('=') {
            Some((option, value)) if option == name => Some(value),
            None if word == name => words.next(),
            _ => None,
        };
        if value.is_some() || this.is_none() {
            return Err("cat-paste-option");
        }
        value = this;
    }
    Ok((value, rest))
}

/// A tunnel of TailSocks only ever listens there.
fn is_here(host: &str) -> bool {
    matches!(host, "127.0.0.1" | "localhost")
}

/// `--listen` of `tailcat socks`: one that is only a port is on this computer.
/// Without a host before the colon it would be open to the network.
fn socks_port(listen: &str) -> Result<u16, &'static str> {
    if is_here(listen) {
        return Ok(SOCKS);
    }
    let (host, port) = listen.split_once(':').unwrap_or(("127.0.0.1", listen));
    if !is_here(host) {
        return Err("cat-paste-lan");
    }
    match number(port) {
        Some(0) => Ok(SOCKS),
        Some(port) => Ok(port),
        None => Err("cat-paste-option"),
    }
}

/// Only digits: Rust would also take a sign.
fn number(text: &str) -> Option<u16> {
    text.bytes().all(|b| b.is_ascii_digit()).then(|| text.parse().ok())?
}

/// Like `ParseForwards` of `go/internal/cat`, which decides.
fn mapping(text: &str) -> Result<(), &'static str> {
    let (here, there) = text.split_once(':').unwrap_or((text, text));
    let port = |text| number(text).is_some_and(|port| port != 0);
    let address = || !there.contains('%') && there.parse::<SocketAddr>().is_ok_and(|to| to.port() != 0);
    if number(here) == Some(0) {
        Err("cat-paste-any-port")
    } else if port(here) && (port(there) || address()) {
        Ok(())
    } else {
        Err("cat-paste-ports")
    }
}

#[cfg(test)]
pub mod tests {
    use super::*;

    /// It has the form of one, and is nobody's.
    pub fn address() -> String {
        format!("tc{}", "aB3_-".repeat(20))
    }

    fn all(text: &str) -> (String, Option<u16>) {
        let text = text.replace("ADDR", &address());
        match read(&text) {
            Ok(found) => {
                assert!(found.address == address(), "{text}");
                (found.forwards, found.socks)
            }
            Err(why) => panic!("{text}: {why}"),
        }
    }

    /// What Android reads, with the lines of `tailcatCommand` in the layer.
    #[test]
    fn reads_an_address_and_both_commands() {
        for (text, forwards, socks) in [
            ("ADDR", "", None),
            ("  'ADDR'\n", "", None),
            ("tailcat forward ADDR 8080", "8080", None),
            ("tailcat forward ADDR 22 8080", "22, 8080", None),
            (
                "tailcat forward ADDR 8080 18080:80 3001:192.168.1.5:3001 5555:[fd7a::1]:5555\n\
                 tailcat socks --listen=127.0.0.1:1080 ADDR",
                "8080, 18080:80, 3001:192.168.1.5:3001, 5555:[fd7a::1]:5555",
                Some(1080),
            ),
            ("tailcat forward --bind=127.0.0.1 \"ADDR\" 80:80 80:80\r\n\r\n", "80:80", None),
            ("tailcat forward ADDR --bind localhost 80", "80", None),
            ("tailcat socks ADDR", "", Some(1080)),
            ("tailcat socks --listen=0 ADDR", "", Some(1080)),
            ("tailcat socks ADDR --listen 1234", "", Some(1234)),
            ("tailcat socks --listen=localhost:1234 ADDR\nADDR", "", Some(1234)),
            ("tailcat socks --listen=127.0.0.1 ADDR\ntailcat socks ADDR", "", Some(1080)),
        ] {
            assert_eq!(all(text), (forwards.into(), socks), "{text}");
        }
    }

    /// None of these may lose what it would do, or give a tunnel more.
    #[test]
    fn refuses_what_it_does_not_know_and_says_why() {
        let long = "x".repeat(MAX + 1);
        for (text, why) in [
            ("", "cat-paste-none"),
            ("hello", "cat-paste-none"),
            ("tcp", "cat-paste-none"),
            ("ADDR 8080", "cat-paste-none"),
            ("sudo tailcat forward ADDR 8080", "cat-paste-none"),
            ("/tmp/tailcat forward ADDR 8080", "cat-paste-none"),
            ("HTTPS_PROXY=x tailcat socks ADDR", "cat-paste-none"),
            ("tailcat forward ADDRx$(id) 8080", "cat-paste-none"),
            ("tailcat forward 8080", "cat-paste-none"),
            ("tailcat socks", "cat-paste-none"),
            ("ADDR\nrm -rf x", "cat-paste-none"),
            ("tailcat", "cat-paste-none"),
            ("tailcat serve 22", "cat-paste-other"),
            ("tailcat ssh ADDR", "cat-paste-other"),
            ("tailcat --verbose forward ADDR 22", "cat-paste-other"),
            ("tailcat forward ADDR", "cat-paste-ports"),
            ("tailcat forward ADDR 8080; id", "cat-paste-ports"),
            ("tailcat forward ADDR 8080 && id", "cat-paste-ports"),
            ("tailcat forward ADDR 8080 | sh", "cat-paste-ports"),
            ("tailcat forward ADDR +8080", "cat-paste-ports"),
            ("tailcat forward ADDR 65536", "cat-paste-ports"),
            ("tailcat forward ADDR 80:0", "cat-paste-ports"),
            ("tailcat forward ADDR 80:host:80", "cat-paste-ports"),
            ("tailcat forward ADDR 80:[fe80::1%1]:80", "cat-paste-ports"),
            ("tailcat forward ADDR 0:8080", "cat-paste-any-port"),
            ("tailcat forward --bind=0.0.0.0 ADDR 80", "cat-paste-lan"),
            ("tailcat forward --bind= ADDR 80", "cat-paste-lan"),
            ("tailcat socks --listen=:1080 ADDR", "cat-paste-lan"),
            ("tailcat socks --listen=0.0.0.0:1080 ADDR", "cat-paste-lan"),
            ("tailcat socks --listen=[::]:1080 ADDR", "cat-paste-lan"),
            ("tailcat socks --listen=192.168.1.2 ADDR", "cat-paste-option"),
            ("tailcat socks --listen= ADDR", "cat-paste-option"),
            ("tailcat socks --listen=1080 --listen=1081 ADDR", "cat-paste-option"),
            ("tailcat socks ADDR --listen", "cat-paste-option"),
            ("tailcat forward --open-browser ADDR 80", "cat-paste-option"),
            ("tailcat forward --key=secret ADDR 80", "cat-paste-option"),
            ("tailcat forward --derpmap-url=https://x ADDR 80", "cat-paste-option"),
            ("tailcat socks ADDR -- curl x", "cat-paste-option"),
            ("tailcat socks ADDR curl x", "cat-paste-program"),
            ("tailcat socks ADDR\ntailcat socks --listen=1081 ADDR", "cat-paste-two-proxies"),
            ("ADDR\nADDRx", "cat-paste-two"),
            (&long, "cat-paste-long"),
        ] {
            let text = text.replace("ADDR", &address());
            assert_eq!(read(&text).err(), Some(why), "{text}");
            assert!(of_code(&text).is_none(), "{text}");
        }
        assert!(read(&format!("tc{}", "a".repeat(MAX_ADDRESS))).is_err());
    }

    /// As `Uri.Builder` of Android makes them.
    #[test]
    fn reads_the_link_in_a_code_of_android() {
        let link = |rest: &str| format!("tailsocks://tailcat/add?{rest}").replace("ADDR", &address());
        let both =
            link("cmd=tailcat%20forward%20ADDR%2022%208080%0Atailcat%20socks%20--listen%3D127.0.0.1%3A1080%20ADDR");
        let found = of_code(&both).unwrap_or_else(|| panic!("{both}"));
        assert!(found.address == address());
        assert_eq!((found.forwards.as_str(), found.socks), ("22, 8080", Some(1080)));
        assert!(of_code(&link("cmd=ADDR").replace("tailsocks", "TAILSOCKS")).is_some());
        assert!(of_code(&link("address=ADDR")).is_some());
        for other in [
            link("cmd=tailcat%20ssh%20ADDR"),
            link("cmd=ADDR&cmd=ADDR"),
            link("cmd=ADDR&start=1"),
            link("cmd=ADDR%ZZ"),
            link("id=ADDR"),
            link(""),
            link("cmd=ADDR").replace("tailcat/add", "tailcat/start"),
            link("cmd=ADDR").replace("tailsocks://", "tailsocks://x@"),
        ] {
            assert!(of_code(&other).is_none(), "{other}");
        }
        assert!(read(&both).is_err(), "only a code can have a link");
    }
}
