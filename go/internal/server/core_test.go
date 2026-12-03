package server

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// startWith is start with another tailscaled program.
func startWith(t *testing.T, root, program string) *layer {
	t.Helper()
	l := &layer{done: make(chan error, 1), log: new(logBuf)}
	var err error
	l.s, err = New(Options{
		Root: root, Tailscaled: program, Version: "test", Logf: l.log.logf,
		Env: []string{"TS_DISABLE_PORTMAPPER=1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	go func() { l.done <- l.s.Serve() }()
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("layer log:\n%s", l.log)
		}
		l.close(t)
	})
	return l
}

// copyProgram makes a copy of tailscaled with the same content.
func copyProgram(t *testing.T, name string) string {
	t.Helper()
	in, err := os.Open(tailscaled(t))
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	path := filepath.Join(t.TempDir(), name)
	out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o700)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = io.Copy(out, in); err == nil {
		err = out.Close()
	}
	if err != nil {
		t.Fatal(err)
	}
	return path
}

// otherProgram is a tailscaled that works like ours but is another file. On
// Windows it is a copy with bytes after its end, which the system ignores.
// Elsewhere such a copy may not start (macOS checks the signature), so it is
// a script that becomes the real one: the process is the same from then on.
func otherProgram(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		path := copyProgram(t, "tailscaled.exe")
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
		if err == nil {
			_, err = f.WriteString("another build")
			err = errorsJoin(err, f.Close())
		}
		if err != nil {
			t.Fatal(err)
		}
		return path
	}
	path := filepath.Join(t.TempDir(), "tailscaled")
	script := "#!/bin/sh\nexec '" + strings.ReplaceAll(tailscaled(t), "'", `'\''`) + "' \"$@\"\n"
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func errorsJoin(a, b error) error {
	if a != nil {
		return a
	}
	return b
}

// After an update that changes tailscaled, the next layer starts each running
// account again, once, and only then.
func TestOtherCoreRestartsOnce(t *testing.T) {
	_, controlURL := control(t)
	root := tempRoot(t)
	first, copied, other := copyProgram(t, "tailscaled"+filepath.Ext(tailscaled(t))), copyProgram(t, "portable"+filepath.Ext(tailscaled(t))), otherProgram(t)

	l := startWith(t, root, first)
	c := connect(t, root)
	a, stopped := loggedIn(c, "runs", controlURL), loggedIn(c, "is stopped", controlURL)
	c.must(protocol.MethodAccountStop, protocol.AccountParams{ID: stopped.ID}, nil)
	record := filepath.Join(l.s.cfg.Dir(a.ID), "process.json")
	core := func() string {
		t.Helper()
		var p struct {
			Core string `json:"core"`
		}
		b, err := os.ReadFile(record)
		if err == nil {
			err = json.Unmarshal(b, &p)
		}
		if err != nil || len(p.Core) != 64 {
			t.Fatalf("%s: %s, %v", record, b, err)
		}
		return p.Core
	}
	was := core()
	l.close(t)

	// next starts a layer and returns the account once it is up.
	next := func(program string) (*layer, *conn, protocol.Account) {
		t.Helper()
		l := startWith(t, root, program)
		c := connect(t, root)
		return l, c, c.until("up with the next layer", a.ID, up)
	}
	said := func(l *layer) bool { return strings.Contains(l.log.String(), "another tailscaled program") }

	// The same build somewhere else, as a portable copy or after it was
	// installed again: nothing happens.
	l, _, b := next(copied)
	if b.PID != a.PID || said(l) || core() != was {
		t.Fatalf("a copy of the same program: process %d, was %d; the log says it: %v", b.PID, a.PID, said(l))
	}
	l.close(t)

	// Another program: once, with the reason in the log, and never for an
	// account that the user has stopped.
	l, c, b = next(other)
	if b.PID == a.PID || !said(l) || core() == was {
		t.Fatalf("another program: process %d, was %d; the log says it: %v", b.PID, a.PID, said(l))
	}
	if s := c.account(stopped.ID); s.Process != protocol.ProcessStopped || s.PID != 0 || dials(s.SocksAddr) {
		t.Errorf("the stopped account: %+v", s)
	}
	if strings.Contains(b.Problem, "not known") {
		t.Errorf("the new one says %q", b.Problem)
	}
	// Its ports were closed to the tailnet before it started, as at any start.
	if policy, err := os.ReadFile(filepath.Join(l.s.cfg.Dir(a.ID), "tailnet-reach")); err != nil || !strings.Contains(string(policy), "close tcp ") {
		t.Errorf("the policy for the tailnet: %q, %v", policy, err)
	}
	now := core()
	l.close(t)
	l, _, d := next(other)
	if d.PID != b.PID || said(l) || core() != now {
		t.Fatalf("the same program again: process %d, was %d; the log says it: %v", d.PID, b.PID, said(l))
	}
	l.close(t)

	// A record of a layer from before this check says nothing: once.
	text, err := os.ReadFile(record)
	old := strings.Replace(string(text), `,"core":"`+now+`"`, "", 1)
	if err != nil || old == string(text) {
		t.Fatalf("%s: %s, %v", record, text, err)
	}
	if err := account.WriteFile(record, []byte(old)); err != nil {
		t.Fatal(err)
	}
	l, _, e := next(other)
	if e.PID == d.PID || !said(l) || core() != now {
		t.Fatalf("a record without the program: process %d, was %d; the log says it: %v", e.PID, d.PID, said(l))
	}
	l.close(t)

	// This layer cannot read its own program: the daemon stays, and says so.
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Log("NOT CHECKED: a program that can be started but not read needs Unix rights, and not root's")
		return
	}
	if err := os.Chmod(other, 0o100); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(other, 0o700) })
	l, c, f := next(other)
	if f.PID != e.PID || said(l) {
		t.Fatalf("a program that cannot be read: process %d, was %d", f.PID, e.PID)
	}
	f = c.until("the reason", a.ID, func(a protocol.Account) bool { return strings.Contains(a.Problem, "not known") })
	if !up(f) || !strings.Contains(f.Problem, "fixes") {
		t.Errorf("the account: %s, %q", f.Process, f.Problem)
	}
}
