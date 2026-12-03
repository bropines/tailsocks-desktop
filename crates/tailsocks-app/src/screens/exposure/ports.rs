//! One entry on several ports. The layer says which entries differ only in
//! their port, and they are shown and changed as one.

use tailsocks_backend::protocol::{PausedServe, ServeEntry, ServeRef};

use super::entry;

/// What can be one of several ports.
pub trait OnPort {
    fn entry(&self) -> &ServeEntry;
    /// Names it in a change.
    fn named(&self) -> ServeRef;
}

impl OnPort for ServeEntry {
    fn entry(&self) -> &ServeEntry {
        self
    }

    fn named(&self) -> ServeRef {
        entry::named(self)
    }
}

impl OnPort for PausedServe {
    fn entry(&self) -> &ServeEntry {
        &self.entry
    }

    fn named(&self) -> ServeRef {
        super::paused::named(self)
    }
}

/// `one` and then all others of its group.
pub fn group<'a, T: OnPort>(all: &'a [T], one: &'a T) -> Vec<&'a T> {
    let (number, name) = (one.entry().group, one.named());
    let others = all.iter().filter(|other| number != 0 && other.entry().group == number && other.named() != name);
    std::iter::once(one).chain(others).collect()
}

/// The first one of each group, and all that have none.
pub fn rows<T: OnPort>(all: &[T]) -> Vec<&T> {
    let first = |n: &usize| {
        let group = all[*n].entry().group;
        group == 0 || all[..*n].iter().all(|other| other.entry().group != group)
    };
    (0..all.len()).filter(first).map(|n| &all[n]).collect()
}

/// Such as "443, 8443".
pub fn text<T: OnPort>(group: &[&T]) -> String {
    let mut ports: Vec<_> = group.iter().map(|one| one.entry().port).collect();
    ports.sort_unstable();
    ports.iter().map(u16::to_string).collect::<Vec<_>>().join(", ")
}

/// How a row begins that stands for several ports.
pub fn title(title: String, count: usize) -> String {
    if count > 1 { format!("{title} +{}", count - 1) } else { title }
}

/// Reads what somebody typed as Android does, or returns the message for it.
pub fn parse(text: &str) -> Result<Vec<u16>, &'static str> {
    let parts = text.split(|c: char| matches!(c, ',' | ';') || c.is_whitespace()).filter(|part| !part.is_empty());
    let ports: Option<Vec<u16>> = parts.map(|part| part.parse().ok().filter(|port| *port != 0)).collect();
    let mut ports = ports.ok_or("serve-port-wrong")?;
    ports.sort_unstable();
    ports.dedup();
    if ports.is_empty() { Err("serve-port-missing") } else { Ok(ports) }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn on(port: u16, group: u32) -> ServeEntry {
        ServeEntry { port, group, address: format!("pc:{port}"), ..ServeEntry::default() }
    }

    #[test]
    fn reads_ports_as_android_does() {
        assert_eq!(parse(" 8443, 443;2550 443\n80 "), Ok(vec![80, 443, 2550, 8443]));
        assert_eq!(parse(" , ; "), Err("serve-port-missing"));
        for wrong in ["0", "443, x", "70000", "-1", "80-90", "443, 0"] {
            assert_eq!(parse(wrong), Err("serve-port-wrong"), "{wrong}");
        }
    }

    #[test]
    fn each_group_is_one_row() {
        let all = [on(443, 1), on(80, 0), on(8443, 1), on(81, 0), on(5, 2), on(4, 2)];
        let shown: Vec<_> = rows(&all).iter().map(|e| e.port).collect();
        assert_eq!(shown, [443, 80, 81, 5]);
        let ports = |n: usize| text(&group(&all, &all[n]));
        assert_eq!((ports(0), ports(2)), ("443, 8443".to_owned(), "443, 8443".to_owned()));
        assert_eq!((ports(1), ports(4)), ("80".to_owned(), "4, 5".to_owned()), "without a group it is alone");
        assert_eq!(group(&all, &all[2])[0].port, 8443, "the one that was clicked comes first");
        assert_eq!((title("a".into(), 1), title("a".into(), 3)), ("a".into(), "a +2".into()));
    }

    /// The same port at another path or of another Service is something else.
    #[test]
    fn a_group_never_has_an_entry_twice() {
        let paused = |id: &str, port| PausedServe { id: id.into(), entry: on(port, 1) };
        let all = [paused("P1", 1), paused("P2", 2)];
        let names: Vec<_> = group(&all, &all[1]).iter().map(|one| one.named().paused).collect();
        assert_eq!(names, ["P2", "P1"]);
    }
}
