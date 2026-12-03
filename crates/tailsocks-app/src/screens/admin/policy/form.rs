//! One open form of the visual editor, and what it would change. Nothing here
//! draws.

use tailsocks_backend::protocol::admin_policy_model::{ADD, CHANGE, EditParams, FieldValue, Form, Item};

use super::items::Items;
use super::posture::Parts;

/// It belongs to one edit of the text: in another text, the same path can be
/// another rule.
pub struct Open {
    pub form: Form,
    /// `None` is a new one.
    pub item: Option<Item>,
    pub edit: u64,
    pub name: String,
    pub note: String,
    /// In the order of the fields.
    pub values: Vec<Items>,
    /// For a new condition of a posture. It only counts in `values`.
    pub parts: Parts,
}

fn values<'a>(item: Option<&'a Item>, key: &str) -> &'a [String] {
    item.and_then(|item| item.values.iter().find(|value| value.key == key)).map_or(&[], |value| &value.items)
}

impl Open {
    pub fn new(form: &Form, item: Option<&Item>, edit: u64) -> Open {
        let value = |field: &tailsocks_backend::protocol::admin_policy_model::Field| {
            let there = values(item, &field.key);
            let only = match field.options.as_slice() {
                [only] if item.is_none() && field.required => only.as_str(),
                _ => there.first().map_or("", String::as_str),
            };
            if field.list { Items::new(there) } else { Items::one(only) }
        };
        Open {
            values: form.fields.iter().map(value).collect(),
            name: item.map_or(&form.prefix, |item| &item.name).clone(),
            note: item.map_or(String::new(), |item| item.note.clone()),
            form: form.clone(),
            item: item.cloned(),
            edit,
            parts: Parts::default(),
        }
    }

    /// Whether its path is still about the same item.
    pub fn is_current(&self, edit: u64) -> bool {
        self.item.is_none() || self.edit == edit
    }

    /// What has an issue can only be removed here.
    pub fn is_editable(&self) -> bool {
        self.item.as_ref().is_none_or(|item| item.issues.is_empty())
    }

    /// Nor can the values of a grant for relays that has something else, too.
    /// They are in the form of all grants.
    pub fn can_change(&self) -> bool {
        self.is_editable() && self.item.as_ref().is_none_or(|item| item.also.is_empty())
    }

    /// Approvers can't be renamed, and no edit gives them a comment.
    fn is_approver(&self) -> bool {
        self.form.section.starts_with("autoApprovers")
    }

    pub fn can_rename(&self) -> bool {
        self.form.named && (self.item.is_none() || !self.is_approver())
    }

    pub fn has_note(&self) -> bool {
        !self.form.single && !self.is_approver()
    }

    /// For what needs nothing but the item.
    pub fn just(&self, op: &str) -> Option<EditParams> {
        let path = self.item.as_ref()?.path.clone();
        Some(EditParams { op: op.into(), section: self.form.section.clone(), path, ..EditParams::default() })
    }

    /// Only what is different. `None` if nothing is, or if it can't be
    /// changed. What is missing is up to the layer, which names it.
    pub fn change(&self) -> Option<EditParams> {
        if !self.can_change() {
            return None;
        }
        let old = self.item.as_ref();
        let mut params = match old {
            Some(_) => self.just(CHANGE)?,
            None => EditParams { op: ADD.into(), section: self.form.section.clone(), ..EditParams::default() },
        };
        for (field, now) in self.form.fields.iter().zip(&self.values) {
            let items = now.values();
            if items != values(old, &field.key) {
                params.values.push(FieldValue { key: field.key.clone(), items });
            }
        }
        let name = self.name.trim();
        if self.can_rename() && old.is_none_or(|old| old.name != name) {
            params.name = name.to_owned();
        }
        let note = self.note.trim();
        if self.has_note() && note != old.map_or("", |old| old.note.trim()) {
            params.comment = Some(note.to_owned());
        }
        let changed = !params.values.is_empty() || params.comment.is_some() || !params.name.is_empty();
        // An emptied name of an old item is no change, so it must be seen.
        let nameless = self.can_rename() && name.is_empty();
        (changed && !nameless).then_some(params)
    }
}

/// The title of an item in a list: its name, or what its first lists say.
pub fn title(form: &Form, item: &Item) -> String {
    if !item.name.is_empty() {
        return item.name.clone();
    }
    let parts = form.fields.iter().filter(|field| field.list || field.required && field.key != "action");
    let parts = parts.map(|field| values(Some(item), &field.key).join(", ")).filter(|part| !part.is_empty());
    parts.take(2).collect::<Vec<_>>().join(" → ")
}

/// The rest of what is in it, such as `action: accept`.
pub fn summary(form: &Form, item: &Item) -> String {
    let shown = |value: &&FieldValue| form.named || !["src", "dst", "target", "attr"].contains(&value.key.as_str());
    let all = item.values.iter().filter(shown).map(|value| value.items.join(", "));
    all.chain(item.extra.iter().map(|key| format!("{key}: …"))).collect::<Vec<_>>().join(" · ")
}

#[cfg(test)]
mod tests {
    use tailsocks_backend::protocol::admin_policy_model::Field;

    use super::*;

    fn acls() -> Form {
        let field = |key: &str, list, required, options: &[&str]| Field {
            key: key.into(),
            list,
            required,
            options: options.iter().map(|option| (*option).to_owned()).collect(),
            ..Field::default()
        };
        let fields = vec![
            field("action", false, true, &["accept"]),
            field("src", true, true, &[]),
            field("dst", true, true, &[]),
            field("proto", false, false, &["tcp", "udp"]),
        ];
        Form { section: "acls".into(), rules: true, fields, ..Form::default() }
    }

    fn value(key: &str, items: &[&str]) -> FieldValue {
        FieldValue { key: key.into(), items: items.iter().map(|item| (*item).to_owned()).collect() }
    }

    fn rule() -> Item {
        let values = vec![
            value("action", &["accept"]),
            value("src", &["a", "b"]),
            value("dst", &["*:22"]),
            value("proto", &["tcp"]),
        ];
        Item { path: "/acls/3".into(), note: "why".into(), values, extra: vec!["new".into()], ..Item::default() }
    }

    #[test]
    fn only_what_is_different_is_sent() {
        let (form, rule) = (acls(), rule());
        let mut open = Open::new(&form, Some(&rule), 7);
        assert!(open.change().is_none(), "nothing is different");
        open.values[2].type_in("*:80");
        open.values[3] = Items::one("");
        open.note = " other ".into();
        let change = open.change().unwrap();
        assert!(change.values == [value("dst", &["*:22", "*:80"]), value("proto", &[])]);
        assert_eq!((change.op.as_str(), change.path.as_str(), change.name.as_str()), (CHANGE, "/acls/3", ""));
        assert_eq!(change.comment.as_deref(), Some("other"));
        assert!(open.is_current(7) && !open.is_current(8), "the path can be another rule now");
    }

    #[test]
    fn a_new_one_begins_with_what_there_is_only_one_of() {
        let mut open = Open::new(&acls(), None, 7);
        assert!(open.is_current(8) && open.just("remove").is_none());
        open.values[1].type_in("a");
        let change = open.change().unwrap();
        assert!(change.op == ADD && change.path.is_empty() && change.comment.is_none());
        assert!(change.values == [value("action", &["accept"]), value("src", &["a"])]);

        let groups = Form { section: "groups".into(), named: true, prefix: "group:".into(), ..Form::default() };
        let mut open = Open::new(&groups, None, 7);
        assert_eq!(open.name, "group:");
        open.name = " ".into();
        assert!(open.change().is_none());
        open.name = "group:a ".into();
        assert_eq!(open.change().unwrap().name, "group:a");
    }

    #[test]
    fn what_has_an_issue_or_no_name_is_never_changed() {
        let (form, mut item) = (acls(), rule());
        item.issues = vec!["legacy_field".into()];
        let mut open = Open::new(&form, Some(&item), 7);
        open.note = "other".into();
        assert!(open.change().is_none() && open.just("remove").is_some());

        let groups = Form { section: "groups".into(), named: true, ..Form::default() };
        let item = Item { path: "/groups/group:a".into(), name: "group:a".into(), ..Item::default() };
        let mut open = Open::new(&groups, Some(&item), 7);
        open.name = "group:b".into();
        assert_eq!(open.change().unwrap().name, "group:b");
        open.name = String::new();
        open.note = "x".into();
        assert!(open.change().is_none());

        let routes = Form { section: "autoApprovers/routes".into(), named: true, ..Form::default() };
        let mut open = Open::new(&routes, Some(&item), 7);
        open.name = "other".into();
        open.note = "x".into();
        assert!(open.change().is_none() && !open.can_rename() && !open.has_note());
    }

    #[test]
    fn a_list_says_what_a_rule_does() {
        let (form, rule) = (acls(), rule());
        assert_eq!(title(&form, &rule), "a, b → *:22");
        assert_eq!(summary(&form, &rule), "accept · tcp · new: …");
        let named = Item { name: "group:a".into(), values: vec![value("values", &["x"])], ..Item::default() };
        let groups = Form { named: true, ..Form::default() };
        assert_eq!((title(&groups, &named).as_str(), summary(&groups, &named).as_str()), ("group:a", "x"));
    }
}
