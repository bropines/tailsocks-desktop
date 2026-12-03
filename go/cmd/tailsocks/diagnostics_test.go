package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/layertest"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func TestDoctorText(t *testing.T) {
	got := doctorText([]protocol.Check{
		{State: protocol.CheckOK, Text: "fine"},
		{State: protocol.CheckUnknown, Text: "unclear", Account: "a1"},
		{State: "something new", Text: "new"},
		{State: protocol.CheckProblem, Text: "bad\x1b[31m", Advice: "do it"},
	}, []protocol.Account{{ID: "a1", Name: "Home", Problem: "reading failed", Health: []protocol.Health{
		{Code: "c1", Severity: "high", Title: "Down", Text: "one\ntwo\x07"},
	}}})
	want := `problem  Home: reading failed
warning  Home: Down (high, c1)
         one
         two?
something new new
problem  bad?[31m
         do it
unknown  Home: unclear
ok       fine
`
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestDoctorAndLogs(t *testing.T) {
	ctl, url := layertest.Control(t)
	ctl.RequireAuth = true
	c := newCLI(t)
	for _, args := range [][]string{{"doctor"}, {"doctor", "--json"}, {"logs", "layer"}, {"logs", "x", "--follow"}} {
		c.fails(exitNotRunning, args, "TailSocks is off")
	}
	for _, args := range [][]string{{"logs"}, {"logs", "a", "b"}, {"doctor", "x"}} {
		c.fails(exitUsage, args, "tailsocks help")
	}
	if files, err := os.ReadDir(c.o.Root); err != nil || len(files) != 0 {
		t.Errorf("a command that must not start TailSocks made %v, %v", files, err)
	}

	id := c.add("one", url)
	c.ok([]string{"start", "one"}, "needs login")
	login, loginEnd := c.background("login", "one")
	link := c.line(login, url)

	c.ok([]string{"doctor"}, "ok       ", "The tailscaled of TailSocks is there", "one: The account's tailscaled uses its port")
	var d struct {
		Checks   []protocol.Check
		Accounts []accountHealth
	}
	if err := json.Unmarshal([]byte(c.ok([]string{"doctor", "--json"})), &d); err != nil {
		t.Fatal(err)
	}
	if len(d.Checks) < 8 || len(d.Accounts) != 1 || d.Accounts[0].Account != id || d.Accounts[0].Health == nil {
		t.Errorf("doctor --json: %+v", d)
	}

	// tailscaled logs the link for the login. It is hidden without --raw.
	c.ok([]string{"logs", "one", "--raw"}, "AuthURL is "+link)
	if out := c.ok([]string{"logs", id}, "AuthURL is "+url+"/[link]"); strings.Contains(out, strings.TrimPrefix(link, url)) {
		t.Errorf("the link is shown: %s", out)
	}
	loginEnd()
	c.fails(exitFailed, []string{"logs", "two"}, "no account")

	// New lines come, and nothing in them does anything to the terminal.
	follow, stop := c.background("logs", "layer", "--follow")
	c.line(follow, "listening on")
	raw, stopRaw := c.background("logs", "--raw", "--follow", "layer")
	c.line(raw, "listening on")
	f, err := os.OpenFile(filepath.Join(c.o.Root, "tailsocksd.log"), os.O_APPEND|os.O_WRONLY, 0)
	if err == nil {
		_, err = f.WriteString("made up \x1b[31m\xff bob@example.com tskey-auth-made-up\n")
		f.Close()
	}
	if err != nil {
		t.Fatal(err)
	}
	if l := c.line(follow, "made up"); l != `made up \x1b[31m\xff [email] [key]` {
		t.Errorf("hidden: %q", l)
	}
	if l := c.line(raw, "made up"); l != `made up \x1b[31m\xff bob@example.com [key]` {
		t.Errorf("raw: %q", l)
	}
	for _, stop := range []func() int{stop, stopRaw} {
		if code := stop(); code != 0 {
			t.Errorf("Ctrl+C ended --follow with %d", code)
		}
	}

	// If the layer ends, --follow does too, with the reason.
	follow, _ = c.background("logs", "layer", "--follow")
	c.line(follow, "made up")
	c.ok([]string{"shutdown"})
	c.line(follow, "TailSocks was turned off")
}
