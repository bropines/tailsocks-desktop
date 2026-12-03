//! The way to a folder, and where an entry goes when it is dragged.

/// Each folder above and with the last one, from the list of devices (empty).
pub(super) fn crumbs(path: &[String]) -> Vec<Vec<String>> {
    (0..=path.len()).map(|n| path[..n].to_vec()).collect()
}

/// Names from other devices may be very long. A button says the beginning and
/// the end; its name for a screen reader says all of it.
pub(super) fn short(name: &str, most: usize) -> String {
    let chars: Vec<char> = name.chars().collect();
    if chars.len() <= most || most < 3 {
        return name.to_owned();
    }
    let head = (most - 1) / 2 + (most - 1) % 2;
    let tail = most - 1 - head;
    let (start, end) = (&chars[..head], &chars[chars.len() - tail..]);
    format!("{}…{}", start.iter().collect::<String>(), end.iter().collect::<String>())
}

/// The new full path of `from` in `folder`. `Ok(None)` is where it already
/// is. It stays on its device and in its share, and never goes into itself.
pub(super) fn moved(from: &[String], folder: &[String]) -> Result<Option<Vec<String>>, &'static str> {
    let Some((name, parent)) = from.split_last() else { return Err("dbrowse-move-other") };
    if from.len() < 3 || folder.len() < 2 || from[..2] != folder[..2] {
        return Err("dbrowse-move-other");
    }
    if folder.starts_with(from) {
        return Err("dbrowse-move-inside");
    }
    if folder == parent {
        return Ok(None);
    }
    Ok(Some(folder.iter().chain([name]).cloned().collect()))
}

#[cfg(test)]
mod tests {
    use super::*;

    fn path(text: &str) -> Vec<String> {
        text.split('/').filter(|n| !n.is_empty()).map(str::to_owned).collect()
    }

    #[test]
    fn every_folder_above_is_a_crumb() {
        assert_eq!(crumbs(&[]), [Vec::<String>::new()]);
        let all = crumbs(&path("nas/docs/old"));
        assert_eq!(all, [path(""), path("nas"), path("nas/docs"), path("nas/docs/old")]);
    }

    #[test]
    fn a_long_name_keeps_its_beginning_and_end() {
        assert_eq!(short("short", 10), "short");
        assert_eq!(short("abcdefghijkl", 7), "abc…jkl");
        assert_eq!(short("abcdefghijkl", 6), "abc…kl");
        assert_eq!(short("Фото-2026-отпуск", 9), "Фото…пуск");
        assert_eq!(short("abcdefghijkl", 7).chars().count(), 7);
    }

    #[test]
    fn a_move_stays_in_its_share_and_never_goes_into_itself() {
        let to = |from: &str, folder: &str| moved(&path(from), &path(folder)).map(|p| p.map(|p| p.join("/")));
        assert_eq!(to("nas/docs/a.txt", "nas/docs/old"), Ok(Some("nas/docs/old/a.txt".into())));
        assert_eq!(to("nas/docs/old/a.txt", "nas/docs"), Ok(Some("nas/docs/a.txt".into())), "up to the share");
        assert_eq!(to("nas/docs/x/y", "nas/docs/z/w"), Ok(Some("nas/docs/z/w/y".into())));
        assert_eq!(to("nas/docs/a.txt", "nas/docs"), Ok(None), "it is there");
        for (from, folder) in [("nas/docs/old", "nas/docs/old"), ("nas/docs/old", "nas/docs/old/new")] {
            assert_eq!(to(from, folder), Err("dbrowse-move-inside"), "{from} {folder}");
        }
        for (from, folder) in [
            ("nas/docs/a.txt", "nas/photos"),
            ("nas/docs/a.txt", "pc/docs"),
            ("nas/docs/a.txt", "nas"),
            ("nas/docs/a.txt", ""),
            ("nas/docs", "nas/docs/old"),
            ("", "nas/docs"),
        ] {
            assert_eq!(to(from, folder), Err("dbrowse-move-other"), "{from} {folder}");
        }
    }
}
