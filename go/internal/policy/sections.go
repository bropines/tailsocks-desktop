package policy

import "slices"

// What the visual editor has to know about sections besides the model.

// RuleKeys returns the fields of a rule that this package understands.
//
//	keys := policy.RuleKeys(policy.SectionGrants)
func RuleKeys(s Section) []string { return slices.Clone(ruleKeys[s]) }

// IsSection says if a key is a section, also in another spelling than the
// documented one.
//
//	policy.IsSection("ACLs") // true
func IsSection(key string) bool {
	s, _ := sectionOf(key)
	return s != ""
}

// HasKind says if a section has the kind of value that it should have. One
// that is not there does not.
//
//	if !f.HasKind(policy.SectionDisableIPv4) { /* show it as text */ }
func (f *File) HasKind(s Section) bool {
	v := f.section(s)
	return v != nil && v.kind == sectionKinds[s]
}

// Count is how many items or fields a section has. Any other value than a list
// or an object counts as one, because it is something that is there.
//
//	others := f.Count(policy.SectionACLs) - len(f.Model().ACLs)
func (f *File) Count(s Section) int {
	v := f.section(s)
	switch {
	case v == nil || v.kind == kindNull:
		return 0
	case !v.container():
		return 1
	}
	return len(v.members)
}

// Heading returns the heading above a value, or "".
//
//	if f.Heading("/acls/3") != "" { /* it begins another part */ }
func (f *File) Heading(p Path) string {
	c, i := f.memberAt(p)
	if c == nil {
		return ""
	}
	return f.commentsOf(c, i).header
}
