//! A web link in a QR code that can be opened after a question that shows all
//! of it. It follows `webLink` of Android's `ui/QrScanResult.kt` (commit
//! `a9dae8cc`), and takes less: what is asked about must be exactly what a
//! browser opens, and its host must be plain to see.

use std::net::Ipv6Addr;

/// So much can be shown in the question.
const MAX: usize = 2048;

#[derive(Clone, Debug, PartialEq)]
pub struct Page {
    pub url: String,
    /// With its port, if it has one.
    pub host: String,
    /// It is not encrypted.
    pub plain: bool,
}

/// Whether it is meant to be one. Then it says why it cannot be opened.
pub fn is_meant(text: &str) -> bool {
    let starts = |start: &str| text.get(..start.len()).is_some_and(|text| text.eq_ignore_ascii_case(start));
    starts("http://") || starts("https://")
}

/// Only with characters that every browser reads in the same way. So there is
/// no backslash, which is a slash for them, no space and no other letter that
/// looks like one of a known host. Names of other alphabets have their form
/// with "xn--".
pub fn read(text: &str) -> Option<Page> {
    let usual = |b: u8| b.is_ascii_alphanumeric() || b"-._~:/?#[]@!$&'()*+,;=%".contains(&b);
    if text.len() > MAX || !is_meant(text) || !text.bytes().all(usual) {
        return None;
    }
    let (scheme, rest) = text.split_once("://")?;
    let host = &rest[..rest.find(['/', '?', '#']).unwrap_or(rest.len())];
    // A name or password would be before an "@", so there is none.
    is_host(host).then(|| Page {
        url: text.to_owned(),
        host: host.to_owned(),
        plain: scheme.eq_ignore_ascii_case("http"),
    })
}

/// A name, an IPv4 address, or an IPv6 address in brackets, and a port.
fn is_host(text: &str) -> bool {
    let is_port = |port: &str| {
        !port.is_empty() && port.bytes().all(|b| b.is_ascii_digit()) && port.parse().is_ok_and(|port: u16| port != 0)
    };
    if let Some((ip, port)) = text.strip_prefix('[').and_then(|rest| rest.split_once(']')) {
        return ip.parse::<Ipv6Addr>().is_ok() && (port.is_empty() || port.strip_prefix(':').is_some_and(is_port));
    }
    let (name, port) = text.split_once(':').map_or((text, None), |(name, port)| (name, Some(port)));
    name.bytes().all(|b| b.is_ascii_alphanumeric() || b"-._".contains(&b))
        && name.bytes().any(|b| b.is_ascii_alphanumeric())
        && port.is_none_or(is_port)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn only_a_plain_link_can_be_opened_and_its_host_is_known() {
        for (url, host, plain) in [
            ("https://example.com", "example.com", false),
            ("HTTP://example.com:8080/a?b=c#d", "example.com:8080", true),
            ("http://192.168.1.2/", "192.168.1.2", true),
            ("http://nas.local?x", "nas.local", true),
            ("http://nas#@evil.example", "nas", true),
            ("https://[fd7a::1]:8443/x", "[fd7a::1]:8443", false),
            ("https://xn--e1afmkfd.xn--p1ai/%D0%B0", "xn--e1afmkfd.xn--p1ai", false),
            ("https://bank.example.evil.example/https://bank.example", "bank.example.evil.example", false),
            ("https://evil.example?@bank.example", "evil.example", false),
        ] {
            assert_eq!(read(url), Some(Page { url: url.into(), host: host.into(), plain }), "{url}");
        }
        let long = format!("https://example.com/{}", "a".repeat(MAX));
        for url in [
            "",
            "example.com",
            "//example.com",
            "ftp://example.com",
            "file:///etc/passwd",
            "javascript:alert(1)",
            "tailsocks://peers",
            "http:/example.com",
            "https://",
            "https:///path",
            "https://?x",
            "https://me@example.com",
            "https://me:password@example.com/",
            "https://:@example.com",
            "https://bank.example@evil.example",
            "https://bank.example%40evil.example",
            "https://bank.example\\@evil.example",
            "https://evil.example\\bank.example",
            "https://example.com:0/",
            "https://example.com:+1/",
            "https://example.com:/",
            "https://example.com:65536",
            "https://example.com:1:2",
            "https://...",
            "https://[::1",
            "https://[::1]x",
            "https://[::1]:",
            "https://[fe80::1%1]/",
            "https://example.com/a b",
            "https://example.com/\n",
            "https://example.com/\"x\"",
            "https://example.com/{x}",
            "https://\u{435}xample.com",
            "https://example.com/\u{202e}gnp",
            &long,
        ] {
            assert_eq!(read(url), None, "{url}");
        }
    }
}
