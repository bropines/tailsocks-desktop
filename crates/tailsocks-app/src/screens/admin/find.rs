//! Which devices of the list are shown, and in which order. It follows
//! Android's `DeviceQuery.kt` (a9dae8cc). Nothing is asked for it.

use std::cmp::Reverse;
use std::collections::BTreeSet;

use tailsocks_backend::protocol::admin::Device;

const DAY: i64 = 86400;
const EXPIRING: i64 = 7 * DAY;

/// Each one can be turned on by itself.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Filter {
    /// They wait for an approval.
    Waiting,
    Expiring,
    Routers,
    Updates,
    /// From other tailnets.
    Shared,
}

impl Filter {
    pub const ALL: [Filter; 5] = [Filter::Waiting, Filter::Expiring, Filter::Routers, Filter::Updates, Filter::Shared];

    pub fn title(self) -> &'static str {
        match self {
            Filter::Waiting => "admin-filter-waiting",
            Filter::Expiring => "admin-filter-expiring",
            Filter::Routers => "admin-filter-routers",
            Filter::Updates => "admin-filter-updates",
            Filter::Shared => "admin-filter-shared",
        }
    }

    fn has(self, d: &Device, now: i64) -> bool {
        match self {
            Filter::Waiting => d.authorized == Some(false),
            Filter::Expiring => !d.never_expires && d.key_expiry > now && d.key_expiry - now <= EXPIRING,
            Filter::Routers => [&d.advertised, &d.enabled].into_iter().flatten().any(|routes| !routes.is_empty()),
            Filter::Updates => d.update,
            Filter::Shared => d.external,
        }
    }
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub enum Tag {
    Any,
    /// Exactly this one.
    Is(String),
}

impl Tag {
    fn has(&self, d: &Device) -> bool {
        match self {
            Tag::Any => !d.tags.is_empty(),
            Tag::Is(tag) => d.tags.contains(tag),
        }
    }
}

/// For how many days a device must be offline, at least.
pub const DAYS: [i64; 4] = [1, 7, 30, 90];

/// Since it was seen, or since it was added if it never was. `None` if it is
/// online, or if neither of them is known.
fn offline_for(d: &Device, now: i64) -> Option<i64> {
    let since = if d.last_seen != 0 { d.last_seen } else { d.created };
    (d.online == Some(false) && since != 0).then(|| (now - since).max(0))
}

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq)]
pub enum Sort {
    #[default]
    Name,
    /// Those that are online come first.
    Seen,
    /// The newest comes first.
    Created,
}

impl Sort {
    pub const ALL: [Sort; 3] = [Sort::Name, Sort::Seen, Sort::Created];

    pub fn title(self) -> &'static str {
        match self {
            Sort::Name => "admin-sort-name",
            Sort::Seen => "admin-sort-seen",
            Sort::Created => "admin-sort-created",
        }
    }
}

/// Whether every word is in one of the texts. The case does not matter.
pub fn matches<'a>(search: &str, texts: impl Iterator<Item = &'a str>) -> bool {
    let search = search.to_lowercase();
    let mut words = search.split_whitespace().peekable();
    if words.peek().is_none() {
        return true;
    }
    let texts: Vec<String> = texts.map(str::to_lowercase).collect();
    words.all(|word| texts.iter().any(|text| text.contains(word)))
}

pub fn short_name(name: &str) -> &str {
    name.split('.').next().unwrap_or(name)
}

/// Everything in it must be true for a device.
#[derive(Clone, Debug, Default, PartialEq)]
pub struct Query {
    pub search: String,
    /// A whole login. The case does not matter.
    pub owner: Option<String>,
    pub tag: Option<Tag>,
    /// In days.
    pub offline: Option<i64>,
    pub filters: Vec<Filter>,
    pub sort: Sort,
}

impl Query {
    pub fn is_filtered(&self) -> bool {
        self.owner.is_some() || self.tag.is_some() || self.offline.is_some() || !self.filters.is_empty()
    }

    /// The search and the order stay.
    pub fn clear(&mut self) {
        let (search, sort) = (std::mem::take(&mut self.search), self.sort);
        *self = Query { search, sort, ..Query::default() };
    }

    pub fn turn(&mut self, filter: Filter, on: bool) {
        self.filters.retain(|other| *other != filter);
        if on {
            self.filters.push(filter);
        }
    }

    /// All but `filters`.
    fn has(&self, d: &Device, owner: Option<&str>, now: i64) -> bool {
        let texts = [&d.name, &d.hostname, &d.user].into_iter().chain(&d.ips).chain(&d.tags);
        owner.is_none_or(|owner| d.user.to_lowercase() == owner)
            && self.tag.as_ref().is_none_or(|tag| tag.has(d))
            && self.offline.is_none_or(|days| offline_for(d, now).is_some_and(|time| time > days * DAY))
            && matches(&self.search, texts.map(String::as_str))
    }
}

#[derive(Debug, Default, PartialEq)]
pub struct Found {
    /// The places of the devices that are shown.
    pub devices: Vec<usize>,
    /// How many there would be with each filter, together with everything else
    /// that is chosen.
    pub counts: Vec<(Filter, usize)>,
    /// Of the whole list, to choose from.
    pub owners: Vec<String>,
    pub tags: Vec<String>,
}

/// What is chosen stays, also if no device is left: then none is shown.
pub fn find(all: &[Device], query: &Query, now: i64) -> Found {
    let owner = query.owner.as_ref().map(|owner| owner.to_lowercase());
    let mut devices: Vec<usize> = (0..all.len()).filter(|&n| query.has(&all[n], owner.as_deref(), now)).collect();
    devices.retain(|&n| query.filters.iter().all(|filter| filter.has(&all[n], now)));
    let count = |filter: Filter| devices.iter().filter(|&&n| filter.has(&all[n], now)).count();
    let counts = Filter::ALL.map(|filter| (filter, count(filter))).into();
    let name = |d: &Device| (short_name(&d.name).to_lowercase(), d.id.clone());
    match query.sort {
        Sort::Name => devices.sort_by_cached_key(|&n| name(&all[n])),
        Sort::Seen => devices.sort_by_cached_key(|&n| {
            let d = &all[n];
            (d.online != Some(true), Reverse(d.last_seen), name(d))
        }),
        Sort::Created => devices.sort_by_cached_key(|&n| (Reverse(all[n].created), name(&all[n]))),
    }
    let mut seen = BTreeSet::new();
    let owners = all.iter().filter(|d| !d.user.is_empty() && seen.insert(d.user.to_lowercase()));
    let mut owners: Vec<String> = owners.map(|d| d.user.clone()).collect();
    owners.sort_by_cached_key(|owner| owner.to_lowercase());
    let tags: BTreeSet<&String> = all.iter().flat_map(|d| &d.tags).collect();
    Found { devices, counts, owners, tags: tags.into_iter().cloned().collect() }
}

#[cfg(test)]
mod tests {
    use super::*;

    const NOW: i64 = 1_800_000_000;

    fn device(id: &str, change: impl FnOnce(&mut Device)) -> Device {
        let mut d = Device { id: id.into(), name: format!("{id}.example.ts.net"), ..Device::default() };
        change(&mut d);
        d
    }

    fn all() -> Vec<Device> {
        vec![
            device("B", |d| (d.online, d.user) = (Some(true), "Bob@example.com".into())),
            device("a", |d| {
                (d.authorized, d.created, d.last_seen) = (Some(false), NOW - 5, NOW - 31 * DAY);
                (d.online, d.user) = (Some(false), "bob@example.com".into());
            }),
            device("c", |d| {
                (d.key_expiry, d.tags, d.ips) = (NOW + DAY, vec!["tag:web".into()], vec!["100.64.0.7".into()])
            }),
            device("d", |d| {
                (d.enabled, d.advertised, d.created) = (Some(vec![]), Some(vec!["10.0.0.0/8".into()]), NOW);
                d.tags = vec!["tag:web2".into()];
            }),
            device("e", |d| (d.key_expiry, d.external, d.update) = (NOW - 1, true, true)),
            device("f", |d| {
                (d.key_expiry, d.never_expires, d.created) = (NOW + DAY, true, NOW - 40 * DAY);
                (d.online, d.update) = (Some(false), true);
            }),
        ]
    }

    fn ids(query: Query) -> String {
        let all = all();
        find(&all, &query, NOW).devices.into_iter().map(|n| all[n].id.as_str()).collect()
    }

    fn with(change: impl FnOnce(&mut Query)) -> String {
        let mut query = Query::default();
        change(&mut query);
        ids(query)
    }

    #[test]
    fn each_filter_has_its_devices() {
        use Filter::*;
        for (filter, expected) in [(Waiting, "a"), (Expiring, "c"), (Routers, "d"), (Updates, "ef"), (Shared, "e")] {
            assert_eq!(with(|q| q.filters = vec![filter]), expected, "{filter:?}");
        }
        for (days, expected) in [(1, "af"), (7, "af"), (30, "af"), (90, "")] {
            assert_eq!(with(|q| q.offline = Some(days)), expected, "{days} days");
        }
        assert_eq!(with(|q| q.tag = Some(Tag::Any)), "cd");
        assert_eq!(with(|q| q.tag = Some(Tag::Is("tag:web".into()))), "c", "it is the whole tag");
        assert_eq!(with(|q| q.owner = Some("BOB@example.com".into())), "aB");
        assert_eq!(with(|q| q.owner = Some("bob".into())), "", "it is the whole login");
    }

    #[test]
    fn all_of_them_must_be_true() {
        use Filter::*;
        assert_eq!(with(|q| q.filters = vec![Updates, Shared]), "e");
        assert_eq!(with(|q| (q.filters, q.offline) = (vec![Updates], Some(30))), "f");
        assert_eq!(with(|q| (q.owner, q.offline) = (Some("bob@example.com".into()), Some(30))), "a");
        assert_eq!(with(|q| (q.tag, q.filters) = (Some(Tag::Any), vec![Routers])), "d");
        assert_eq!(with(|q| (q.search, q.filters) = ("f".into(), vec![Updates])), "f");
        assert_eq!(with(|q| q.filters = vec![Waiting, Shared]), "", "nothing, and not all of them");
        assert_eq!(with(|q| q.tag = Some(Tag::Is("tag:gone".into()))), "", "also if nobody has it any more");

        let query = Query { filters: vec![Updates], ..Query::default() };
        let found = find(&all(), &query, NOW);
        assert_eq!(found.counts, [(Waiting, 0), (Expiring, 0), (Routers, 0), (Updates, 2), (Shared, 1)]);
        assert_eq!(found.owners, ["Bob@example.com"], "each one is there once");
        assert_eq!(found.tags, ["tag:web", "tag:web2"]);
    }

    #[test]
    fn the_filters_are_cleared_without_the_search() {
        let mut query = Query { search: "x".into(), sort: Sort::Seen, ..Query::default() };
        assert!(!query.is_filtered());
        let same = query.clone();
        query.turn(Filter::Shared, true);
        query.turn(Filter::Shared, true);
        assert!(query.is_filtered() && query.filters == [Filter::Shared]);
        query.turn(Filter::Shared, false);
        assert_eq!(query, same);
        (query.owner, query.tag, query.offline) = (Some("a".into()), Some(Tag::Any), Some(7));
        query.turn(Filter::Shared, true);
        query.clear();
        assert_eq!(query, same);
    }

    #[test]
    fn finds_every_word_somewhere_and_sorts() {
        for (search, expected) in
            [("", "aBcdef"), ("BOB", "aB"), ("bob example", "aB"), ("web 0.7", "c"), ("web bob", ""), ("  ", "aBcdef")]
        {
            assert_eq!(ids(Query { search: search.into(), ..Query::default() }), expected, "{search:?}");
        }
        assert_eq!(ids(Query { sort: Sort::Seen, ..Query::default() }), "Bacdef");
        assert_eq!(ids(Query { sort: Sort::Created, ..Query::default() }), "dafBce");
    }

    #[test]
    fn what_is_not_known_is_not_offline() {
        assert_eq!(offline_for(&device("x", |_| {}), NOW), None);
        assert!(!Filter::Waiting.has(&device("x", |_| {}), NOW));
        assert_eq!(offline_for(&device("x", |d| d.created = 1), NOW), None);
    }
}
