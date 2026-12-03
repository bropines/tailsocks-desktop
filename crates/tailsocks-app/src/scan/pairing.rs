//! The QR code of a device that can be managed (F117). It is `remoteParseQR`
//! of Android's `appctr/remote_pair.go` (commit `a9dae8cc`). What the device
//! calls itself is not used: the tailnet says which device it is.

use super::query;

pub const START: &str = "tsremote:";
const FIRST: &str = "tsremote:1?";
const MAX: usize = 512;

/// It has no `Debug`: the code can be used once.
#[derive(Clone, PartialEq)]
pub struct Code {
    /// The stable node ID of the device that has shown it. Anybody can have
    /// written it, so it must be one of this tailnet.
    pub node: String,
    /// Six digits.
    pub code: String,
}

/// Six digits, as the layer and the device take it.
fn is_code(text: &str) -> bool {
    text.len() == 6 && text.bytes().all(|b| b.is_ascii_digit())
}

fn is_node(text: &str) -> bool {
    (1..=64).contains(&text.len()) && text.bytes().all(|b| b.is_ascii_alphanumeric() || b"-_".contains(&b))
}

pub fn read(text: &str) -> Option<Code> {
    let all = query::read(text.strip_prefix(FIRST).filter(|_| text.len() <= MAX)?)?;
    let get = |name: &str| all.iter().find(|(known, _)| known == name).map(|(_, value)| value.clone());
    let (node, code) = (get("n")?, get("c")?);
    (is_node(&node) && is_code(&code)).then_some(Code { node, code })
}

#[cfg(test)]
mod tests {
    use super::*;

    /// The cases of Android's `TestRemoteQR`, and what our own layer shows.
    #[test]
    fn reads_the_codes_of_android() {
        let long = format!("tsremote:1?n=nA&c=123456&h={}", "x".repeat(600));
        for wrong in [
            "",
            "482913",
            "tsremote:",
            "tsremote:1?",
            "tsremote:1?n=nA&c=12345",
            "tsremote:1?n=&c=123456",
            "tsremote:2?n=nA&c=123456",
            "tailsocks://remote?n=nA&c=123456",
            "https://example.com/?n=nA&c=123456",
            "tsremote:1?n=../../etc&c=123456",
            &long,
            "tsremote:1?n=nA%ZZ&c=123456",
            "TSREMOTE:1?n=nA&c=123456",
            "tsremote:1?n=nA&c=12345%D9%A3",
            "tsremote:1?n=nA&c=1234567",
        ] {
            assert!(read(wrong).is_none(), "{wrong}");
        }
        for (text, node, code) in [
            ("tsremote:1?c=004200&h=TV+%D0%B2+%D0%B7%D0%B0%D0%BB%D0%B5%0A&n=n7HDtmCNTRL", "n7HDtmCNTRL", "004200"),
            ("tsremote:1?c=012345&n=nSelf", "nSelf", "012345"),
        ] {
            assert!(read(text) == Some(Code { node: node.into(), code: code.into() }), "{text}");
        }
    }
}
