package policy

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

const (
	relayApp  = `"tailscale.com/cap/relay": []`
	relayText = `{
	// The rules.
	"grants": [
		// only relays
		{"src": ["tag:a"], "dst": ["tag:r"], "app": {"tailscale.com/cap/relay": []}}, // why
		{"src": ["tag:a"], "dst": ["tag:b"], "ip": ["tcp:53"]},

		// Mixed.
		{
			"src": ["tag:a"], // the source
			"dst": ["tag:r"],
			"app": {"tailscale.com/cap/drive": [{"shares": ["*"]}], "tailscale.com/cap/relay": []},
		},
		{"src": ["tag:a"], "dst": ["tag:r"], "ip": ["22"], "app": {"tailscale.com/cap/relay": []}},
	],
}
`
)

func relayEdit(text string, op EditOp, n int) (string, error) {
	return Apply(text, Edit{Op: op, Path: PathOf(SectionGrants, n)})
}

func withGrant(rule string) string { return "{\n\t\"grants\": [\n\t\t" + rule + ",\n\t],\n}\n" }

func TestRelayGrantsAndWhatElseIsInThem(t *testing.T) {
	all := mustParse(t, relayText).Model().RelayGrants()
	if len(all) != 3 {
		t.Fatalf("%+v", all)
	}
	equalLists(t, "only relays", all[0].Also, nil)
	equalLists(t, "with Taildrive", all[1].Also, []string{"tailscale.com/cap/drive"})
	equalLists(t, "with ports", all[2].Also, []string{"ip"})
	rule := `{"src": ["a"], "dst": ["b"], "via": ["tag:v"], "srcPosture": ["posture:p"], "new": 1, "app": {` + relayApp + `}}`
	all = mustParse(t, withGrant(rule)).Model().RelayGrants()
	equalLists(t, "all conditions", all[0].Also, []string{"via", "srcPosture", "new"})

	// A new one is written as Android writes it, also without the section.
	for _, text := range []string{"{}\n", withGrant(rule)} {
		fields, err := NewRelayGrant([]string{"tag:a"}, []string{"tag:r"})
		if err != nil {
			t.Fatal(err)
		}
		made, err := Apply(text, Edit{Op: EditAddRule, Section: SectionGrants, Fields: fields})
		if err != nil {
			t.Fatal(err)
		}
		all := mustParse(t, made).Model().RelayGrants()
		last := all[len(all)-1]
		if last.App[0].Source != "[]" || len(last.Also) > 0 || !last.Origin.Editable() || last.Src[0] != "tag:a" || last.Dst[0] != "tag:r" {
			t.Errorf("%+v", last)
		}
	}
}

func TestOnlyTheRelaysOfAGrantAreRemoved(t *testing.T) {
	remove := func(n int, part, with string) {
		t.Helper()
		got, err := relayEdit(relayText, EditRemoveRelays, n)
		if want := strings.Replace(relayText, part, with, 1); err != nil || got != want {
			t.Errorf("%d: %v\n%s\nnot\n%s", n, err, got, want)
		}
	}
	// The first comment of a list is a heading, which stays.
	remove(0, "\t\t{\"src\": [\"tag:a\"], \"dst\": [\"tag:r\"], \"app\": {"+relayApp+"}}, // why\n", "")
	remove(2, ", "+relayApp+"}", "}")
	remove(3, `["22"], "app": {`+relayApp+`}}`, `["22"]}`)
	// With a condition, but nothing else that it gives, all of it goes.
	got, err := relayEdit(withGrant(`{"src": ["a"], "dst": ["b"], "via": ["tag:v"], "app": {`+relayApp+`}}`), EditRemoveRelays, 0)
	if f := mustParse(t, got); err != nil || len(f.Model().Grants) != 0 {
		t.Errorf("%v, %s", err, got)
	}
}

func TestRelaysOfTheirOwnAllowTheSameAsBefore(t *testing.T) {
	for n, rest := range map[int][2]string{
		2: {", " + relayApp + "}", "}"}, 3: {`["22"], "app": {` + relayApp + `}}`, `["22"]}`},
	} {
		got, err := relayEdit(relayText, EditSplitRelays, n)
		if err != nil {
			t.Fatal(err)
		}
		m := mustParse(t, got).Model()
		own := m.RelayGrants()
		i := slices.IndexFunc(own, func(r RelayGrant) bool { return r.Origin.Path == PathOf(SectionGrants, n+1) })
		if len(m.Grants) != 5 || i < 0 || len(own[i].Also) > 0 || own[i].Src[0] != "tag:a" || own[i].Dst[0] != "tag:r" {
			t.Errorf("%d: %s", n, got)
		}
		equalLists(t, "comments", allComments(got), allComments(relayText))
		// Without the new one, only its capability is missing.
		back, err := Apply(got, Edit{Op: EditRemove, Path: PathOf(SectionGrants, n+1)})
		if want := strings.Replace(relayText, rest[0], rest[1], 1); err != nil || back != want {
			t.Errorf("%d: %v\n%s", n, err, back)
		}
	}
}

// What cannot be done exactly is refused, with what is in the way.
func TestRelaysThatAreNotClearStayAsTheyAre(t *testing.T) {
	mixed := func(rest string) string {
		return withGrant(`{"src": ["a"], "dst": ["b"], "ip": ["22"], ` + rest + `}`)
	}
	app := `"app": {` + relayApp + `}`
	for _, tc := range []struct {
		name, text, detail string
		op                 EditOp
		code               EditCode
	}{
		// Android makes a grant without the condition, for more devices.
		{"a posture", mixed(`"srcPosture": ["posture:a"], ` + app), "srcPosture", EditSplitRelays, EditAmbiguous},
		{"a way", mixed(`"via": ["tag:v"], ` + app), "via", EditSplitRelays, EditAmbiguous},
		{"parameters", mixed(`"app": {"tailscale.com/cap/relay": [{"new": 1}]}`), relayCap, EditSplitRelays, EditAmbiguous},
		{"a comment", mixed("\"app\": {\n\t\t\t// about the relays\n\t\t\t" + relayApp + ",\n\t\t}"), relayCap, EditSplitRelays, EditSharedLine},
		{"a field", mixed(`"new": 1, ` + app), "new", EditSplitRelays, EditAmbiguous},
		{"a field", mixed(`"new": 1, ` + app), "new", EditRemoveRelays, EditAmbiguous},
		{"twice", mixed(`"app": {` + relayApp + `, ` + relayApp + `}`), "", EditRemoveRelays, EditAmbiguous},
		{"another type", withGrant(`{"src": {"a": 1}, "dst": ["b"], ` + app + `}`), "", EditRemoveRelays, EditWrongType},
		{"nothing else", relayText, "", EditSplitRelays, EditInvalid},
		{"no relays", withGrant(`{"src": ["a"], "dst": ["b"], "ip": ["22"]}`), "", EditRemoveRelays, EditNotFound},
		{"no relays", withGrant(`{"src": ["a"], "dst": ["b"], "ip": ["22"]}`), "", EditSplitRelays, EditNotFound},
	} {
		got, err := relayEdit(tc.text, tc.op, 0)
		var refused *EditError
		if got != "" && got != tc.text || !errors.As(err, &refused) || refused.Code != tc.code || tc.detail != "" && refused.Detail != tc.detail {
			t.Errorf("%s of %s: %v\n%s", tc.op, tc.name, err, got)
		}
	}
}

func TestDevicesThatTakeNoPartInRelays(t *testing.T) {
	device := func(id, tag, os, version string, shared bool) Device {
		return Device{ID: id, Tags: []string{tag}, OS: os, ClientVersion: version, Shared: shared, Addresses: []string{"100.64.0." + id}}
	}
	tailnet := &Tailnet{Devices: []Device{
		device("1", "tag:r", "linux", "1.90.1-t0123", false), device("2", "tag:r", "android", "1.90.1", false),
		device("3", "tag:c", "linux", "1.80.2", false), device("4", "tag:c", "iOS", "1.90.1", false),
		device("5", "tag:c", "linux", "dev", false),
	}}
	f := mustParse(t, "{}")
	for _, tc := range []struct {
		clients, relays []string
		notes           []RelayNote
		broad           []string
	}{
		{[]string{"tag:c"}, []string{"tag:r"}, []RelayNote{{"2", RelayCannot}, {"3", RelayTooOld}}, nil},
		{[]string{"tag:c"}, []string{"tag:c"}, []RelayNote{{"3", RelayTooOld}, {"4", RelayCannot}}, nil},
		{[]string{"tag:c", "*", "autogroup:member"}, nil, nil, []string{"*", "autogroup:member"}},
		{nil, []string{"tag:r"}, nil, nil},
	} {
		notes, tooBroad := f.RelayNotes(tc.clients, tc.relays, tailnet)
		if !slices.Equal(notes, tc.notes) || !slices.Equal(tooBroad, tc.broad) {
			t.Errorf("%v %v: %v, %v", tc.clients, tc.relays, notes, tooBroad)
		}
	}
}

func TestChangesOfRelaysAndDERPAreFoundInAnySpelling(t *testing.T) {
	derp := `{"derpMap": {"Regions": {"1": null}}}`
	for _, tc := range []struct {
		before, after string
		relays, derp  bool
	}{
		{relayText, relayText + "// more\n", false, false},
		{relayText, strings.Replace(relayText, `"tcp:53"`, `"tcp:54"`, 1), false, false},
		{relayText, strings.Replace(relayText, `"dst": ["tag:r"], "app"`, `"dst": ["tag:x"], "app"`, 1), true, false},
		{relayText, "{}", true, false},
		{"{}", withGrant(`{"src": ["a"], "dst": ["b"], "app": {` + relayApp + `}}`), true, false},
		{"{}", `{"Grants": [{"src": ["a"], "dst": ["b"], "App": {` + relayApp + `}}]}`, true, false},
		{derp, `{"derpMap": {"Regions": {"1": null} /* the same */}}`, false, false},
		{derp, `{"derpMap": {"Regions": {"1": null, "2": null}}}`, false, true},
		{derp, "{}", false, true},
		{"{}", `{"DERPMap": {}}`, false, true},
		{derp, `{"derpMap": {"Regions": {"1": null}}, "DERPMAP": {}}`, false, true},
		// Nothing is known about a text that cannot be read.
		{"{", "{}", true, true},
		{"{}", "{", true, true},
		{"{", "{", false, false},
	} {
		relays, derp := PathChanges(tc.before, tc.after)
		if relays != tc.relays || derp != tc.derp {
			t.Errorf("%s\n%s: %t, %t", tc.before, tc.after, relays, derp)
		}
	}
}

func TestCommentsAreNotInStrings(t *testing.T) {
	text := "{ // one\n\"a//b\": \"/* \\\" // */\", /* two\n// in it */ \"c\": 1 } //three"
	equalLists(t, "comments", allComments(text), []string{"// one", "/* two\n// in it */", "//three"})
}
