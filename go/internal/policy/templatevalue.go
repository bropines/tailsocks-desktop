package policy

import "slices"

// What a template's parameter takes. In Android that is up to the form's
// picker. Here a value can also be typed, so it is checked.

// Kinds says which kinds of selectors a parameter takes. It is empty for one
// that takes something else.
//
//	kinds := param.Kinds(false) // [group user]
func (p *TemplateParam) Kinds(headscale bool) []SelectorKind {
	var out []SelectorKind
	switch p.Kind {
	case ParamUser:
		out = []SelectorKind{SelectUser}
	case ParamGroup:
		out = []SelectorKind{SelectGroup}
	case ParamTag:
		out = []SelectorKind{SelectTag}
	case ParamSelector:
		for _, k := range SlotKinds(p.Slot, headscale) {
			if len(p.Allow) == 0 || slices.Contains(p.Allow, k) {
				out = append(out, k)
			}
		}
	}
	return out
}

// Autogroups says which autogroups a parameter takes.
//
//	names := param.Autogroups(false) // [autogroup:member]
func (p *TemplateParam) Autogroups(headscale bool) []string {
	if !slices.Contains(p.Kinds(headscale), SelectAutogroup) {
		return nil
	}
	return SlotAutogroups(p.Slot, headscale)
}

// Check says why a word cannot be a value of a parameter that takes
// selectors. ProblemUndefined and ProblemUnknownAutogroup only say that it may
// be a mistake: the template can define the name itself.
//
//	if p := param.Check("*", model, false); p != policy.ProblemNone {
//		fmt.Println(p)
//	}
func (p *TemplateParam) Check(word string, m *Model, headscale bool) Problem {
	if !p.Kind.selector() {
		return ProblemNone
	}
	names := m.names()
	kind := KindOf(word, names.hosts)
	if p.Kind != ParamSelector {
		defined := map[SelectorKind]bool{
			SelectUser: true, SelectGroup: names.groups[word], SelectTag: names.tags[word],
		}
		switch {
		case !slices.Contains(p.Kinds(headscale), kind):
			return ProblemNotAllowedHere
		case !defined[kind]:
			return ProblemUndefined
		}
		return ProblemNone
	}
	if problem := checkSelector(word, p.Slot, names, headscale); problem != ProblemNone {
		return problem
	}
	if len(p.Allow) > 0 && !slices.Contains(p.Allow, kind) {
		return ProblemNotAllowedHere
	}
	return ProblemNone
}

// Only says if the problem is a hint, and no reason against the value.
//
//	if problem := param.Check(word, m, false); problem != policy.ProblemNone && !problem.Only() { /* refuse it */ }
func (p Problem) Only() bool { return p == ProblemUndefined || p == ProblemUnknownAutogroup }
