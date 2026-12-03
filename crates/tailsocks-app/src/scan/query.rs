//! The part after the question mark of what is in a QR code.

/// The names and values in their order. `None` if a part of it is wrong, as
/// for `url.ParseQuery` of Go.
pub fn read(text: &str) -> Option<Vec<(String, String)>> {
    if text.contains(';') {
        return None;
    }
    let parts = text.split('&').filter(|part| !part.is_empty());
    let pair = |part: &str| {
        let (name, value) = part.split_once('=').unwrap_or((part, ""));
        Some((decode(name)?, decode(value)?))
    };
    parts.map(pair).collect()
}

fn decode(text: &str) -> Option<String> {
    let (mut out, mut bytes) = (Vec::new(), text.bytes());
    while let Some(byte) = bytes.next() {
        out.push(match byte {
            b'+' => b' ',
            b'%' => {
                let mut digit = || char::from(bytes.next()?).to_digit(16);
                (digit()? * 16 + digit()?) as u8
            }
            other => other,
        });
    }
    String::from_utf8(out).ok()
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn decodes_all_of_it_or_nothing() {
        let pair = |name: &str, value: &str| (name.to_owned(), value.to_owned());
        for (text, want) in [
            ("", vec![]),
            ("a=b&a=c", vec![pair("a", "b"), pair("a", "c")]),
            ("&a&b==&", vec![pair("a", ""), pair("b", "=")]),
            ("h=TV+%D0%B2%20x%0a", vec![pair("h", "TV в x\n")]),
        ] {
            assert_eq!(read(text), Some(want), "{text}");
        }
        for wrong in ["a=%", "a=%4", "a=%ZZ", "%+1=a", "a=%FF", "a=b;c=d", "a=b&c=%G0"] {
            assert_eq!(read(wrong), None, "{wrong}");
        }
    }
}
