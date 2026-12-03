package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/layertest"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func TestManagedText(t *testing.T) {
	evil := "evil\x1b[2J\nname"
	change := protocol.ManagedChange{Key: "exit_node", Old: "auto:any", New: evil, Name: evil, Class: evil, Left: 42}
	p := protocol.ManagedPage{
		Managed: protocol.Managed{
			On: true, State: protocol.ManagedFailed, Problem: evil, Unsaved: "no space", ChangeLost: "damaged", Code: true,
			Change: &change, GuestExit: true, Full: true,
		},
		Unreachable: "Serve uses it",
		Rights:      protocol.ManagedRights{Owner: []string{"status", evil}, Guest: nil},
		Offers:      &protocol.ManagedOffers{More: true},
		Devices: []protocol.ManagedDevice{
			{Node: "nA", Name: evil, Class: protocol.RemoteOwner, Left: -1}, {Node: "nB", Class: protocol.RemoteGuest, Left: 3600},
		},
	}
	text := managedText(p)
	wantParts(t, text, "on (failed)", "no space", "damaged", "Serve uses it", "pairing code", "undone in 42 seconds", `"auto:any"`,
		"exit node: on", "owners: on", "Owners can: status, evil", "Guests can: nothing", "can do more", "nA", "until you remove it", "1h0m0s")
	printable(t, text)
	change.Waits = true
	wantParts(t, managedText(p), "until the account runs")
	change.Problem = "the reason" // from before it was stopped
	wantParts(t, managedText(p), "until the account runs", "the reason")
	change.Waits = false
	wantParts(t, managedText(p), "tried again", "the reason")
	change.Problem, change.Left = "", 0
	wantParts(t, managedText(p), "being undone")
	wantParts(t, managedText(protocol.ManagedPage{Managed: protocol.Managed{State: protocol.ManagedOff}}), "computer: off\n", "No device is paired")
	wantParts(t, managedText(protocol.ManagedPage{Managed: protocol.Managed{State: "new"}}), "off (new)")
}

func TestFindPaired(t *testing.T) {
	all := []protocol.ManagedDevice{{Node: "nA", Name: "phone"}, {Node: "nB", Name: "Phone"}, {Node: "nC", Name: "nA"}, {Node: "nD", Name: "tv"}}
	for name, want := range map[string]string{"nA": "nA", "nC": "nC", "TV": "nD", "phone": "", "t": "", "": ""} {
		d, err := findPaired(all, name)
		if d.Node != want || (err == nil) != (want != "") {
			t.Errorf("%q: %+v, %v", name, d, err)
		}
	}
}

// Nothing here turns it on or shows a code, and what deletes all pairings
// needs --yes.
func TestManagedCommands(t *testing.T) {
	c := newCLI(t)
	for _, args := range [][]string{{"managed", "show"}, {"managed", "remove", "one", "nPHONE"}, {"managed", "end", "--yes"}} {
		c.fails(exitNotRunning, args, "TailSocks is off") // and does not start it
	}
	for _, args := range [][]string{
		{"managed"}, {"managed", "on", "one"}, {"managed", "code", "one"}, {"managed", "pair", "one", "123456"}, {"managed", "remove", "one"},
		{"managed", "end", "one", "--yes"}, {"managed", "show", "one", "two"}, {"managed", "show", "--code", "123456"},
	} {
		c.fails(exitUsage, args)
	}
	// It says what it deletes, also without TailSocks.
	code, out, _ := c.run("", "managed", "end")
	if code != exitUsage || !strings.Contains(out, "ALL accounts") || !strings.Contains(out, "pairings") {
		t.Errorf("without --yes: %d %q", code, out)
	}

	_, url := layertest.Control(t)
	id := c.add("one", url)
	c.ok([]string{"shutdown"})
	hash := strings.Repeat("ab", 32)
	pairings := `{"version":1,"identity":{"account":"` + id + `","node":"nSELF","control":""},"pairings":[` +
		`{"nodeId":"nPHONE","name":"phone","class":"owner","tokenSha256":"` + hash + `"},` +
		`{"nodeId":"nTV","name":"tv","class":"owner","tokenSha256":"` + hash + `"}]}`
	dir := filepath.Join(c.o.Root, "accounts", id)
	file := filepath.Join(dir, "managed.json")
	if err := errors.Join(os.MkdirAll(dir, 0o700), os.WriteFile(file, []byte(pairings), 0o600)); err != nil {
		t.Fatal(err)
	}
	// This turns TailSocks on. "one" is not started: without a login its
	// pairings would be deleted.
	c.add("two", url)
	show := []string{"managed", "show", "one"}
	c.ok(show, "computer: off", "phone", "nTV", "Owners can: status, unpair, identify", "can do more")
	if out := c.ok(append(show, "--json"), `"nPHONE"`, `"more": true`); strings.Contains(out, hash) {
		t.Error("the hash of a token is shown")
	}
	c.fails(exitFailed, []string{"managed", "remove", "one", "tablet"}, "no paired device")
	c.ok([]string{"managed", "remove", "one", "Phone"}, "not paired any more")
	if out := c.ok(show, "nTV"); strings.Contains(out, "nPHONE") {
		t.Errorf("it is still paired:\n%s", out)
	}
	c.fails(exitUsage, []string{"managed", "end"}, "--yes is missing")
	c.ok(show, "nTV")
	c.ok([]string{"managed", "end", "--yes"}, "off for all accounts")
	c.ok(show, "No device is paired")
	if b, err := os.ReadFile(file); err != nil || strings.Contains(string(b), hash) {
		t.Errorf("the pairings are still there: %v", err)
	}
}
