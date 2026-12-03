package server

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/lock"
	"github.com/bropines/tailsocks-desktop/go/internal/logfile"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// Like server_test.go: the real tailscaled and a test control server.

func hasHealth(a protocol.Account, code string) bool {
	return slices.ContainsFunc(a.Health, func(h protocol.Health) bool { return h.Code == code })
}

func (c *conn) log(id string) (text string) {
	c.t.Helper()
	p := protocol.LogsParams{ID: id, After: &protocol.LogPos{}}
	for {
		var r protocol.LogsResult
		c.must(protocol.MethodLogs, p, &r)
		for _, l := range r.Lines {
			text += l.Text + "\n"
		}
		if p.After = &r.End; !r.More {
			return text
		}
	}
}

// tailscaled reports that the kill switch blocks, takes it back once there is
// no exit node any more, and leaves nothing behind when it ends.
func TestHealth(t *testing.T) {
	_, controlURL := control(t)
	root := tempRoot(t)
	l := start(t, root)
	c := connect(t, root)
	one, two := c.add("one", controlURL), c.add("two", controlURL)
	on, gone, none := true, "nMissing9CNTRL", ""
	c.must(protocol.MethodAccountOptions, protocol.OptionsParams{ID: one.ID, KillSwitch: &on}, nil)
	c.start(one.ID)
	c.must(protocol.MethodAccountLogin, protocol.LoginParams{ID: one.ID, AuthKey: "any"}, nil)
	a := c.until("it is up", one.ID, up)
	c.must(protocol.MethodAccountSet, protocol.SetParams{ID: one.ID, ExitNode: &gone}, nil)
	a = c.until("the exit node", one.ID, func(a protocol.Account) bool { return a.ExitNode == gone })
	if hasHealth(a, "tailsocks-exit-guard") {
		t.Error("the warning came before anything was blocked")
	}
	if !blocked(t, l, a) {
		t.Fatal("the kill switch has not refused a request")
	}
	a = c.until("the warning", one.ID, func(a protocol.Account) bool { return hasHealth(a, "tailsocks-exit-guard") })
	if h := a.Health[0]; h.Code != "tailsocks-exit-guard" || h.Severity != protocol.SeverityHigh ||
		h.Title == "" || h.Text == "" || time.Since(time.Unix(h.Since, 0)).Abs() > time.Minute {
		t.Errorf("the first warning: %+v", h)
	}

	// The next layer gets it from the daemon, which has not changed it.
	l.close(t)
	start(t, root)
	c = connect(t, root)
	c.until("the warning in the next layer", one.ID, func(a protocol.Account) bool {
		return hasHealth(a, "tailsocks-exit-guard")
	})
	c.must(protocol.MethodAccountSet, protocol.SetParams{ID: one.ID, ExitNode: &none}, nil)
	c.until("no warning without an exit node", one.ID, func(a protocol.Account) bool {
		return a.ExitNode == "" && !hasHealth(a, "tailsocks-exit-guard")
	})

	c.must(protocol.MethodAccountSet, protocol.SetParams{ID: one.ID, ExitNode: &gone}, nil)
	a = c.until("the exit node again", one.ID, func(a protocol.Account) bool { return a.ExitNode == gone })
	if !dials(a.HTTPAddr) {
		t.Error("the proxy is gone")
	}
	c.must(protocol.MethodAccountStop, protocol.AccountParams{ID: one.ID}, nil)
	a = c.until("it is stopped", one.ID, func(a protocol.Account) bool { return a.Process == protocol.ProcessStopped })
	if len(a.Health) != 0 {
		t.Errorf("a stopped account has warnings: %+v", a.Health)
	}
	if a := c.account(two.ID); len(a.Health) != 0 {
		t.Errorf("the other account has warnings: %+v", a.Health)
	}
}

func TestLogs(t *testing.T) {
	_, controlURL := control(t)
	root := tempRoot(t)
	l := start(t, root)
	c := connect(t, root)
	a := c.add("one", controlURL)
	if text := c.log(a.ID); text != "" {
		t.Errorf("before the first start: %q", text)
	}
	a = c.start(a.ID)
	for end := time.Now().Add(10 * time.Second); !strings.Contains(c.log(a.ID), "Program starting"); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("the log of tailscaled is %q", c.log(a.ID))
		}
	}

	// The daemon has the lock of its log, so the layer leaves it alone. It
	// rotates as soon as it has something to write, here because of the login.
	path := l.s.instances[a.ID].LogPath()
	if f, err := lock.Log(path); !errors.Is(err, lock.ErrHeld) {
		f.Close() // also nil
		t.Errorf("the daemon does not limit its log: %v", err)
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err == nil {
		_, err = f.WriteString(strings.Repeat("made up\n", logfile.MaxSize/8+1))
		f.Close()
	}
	if err != nil {
		t.Fatal(err)
	}
	size := func() int64 {
		fi, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		return fi.Size()
	}
	c.must(protocol.MethodAccountLogin, protocol.LoginParams{ID: a.ID}, nil)
	for end := time.Now().Add(trimEvery); size() > logfile.MaxSize; time.Sleep(100 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("the log still has %d bytes", size())
		}
	}
	old, err := os.ReadFile(path + ".1")
	if err != nil || !strings.Contains(string(old), "Program starting") || strings.Count(string(old), "made up\n") != logfile.MaxSize/8+1 {
		t.Errorf("FILE.1 has %d bytes, %v", len(old), err)
	}
	c.until("it is up", a.ID, func(a protocol.Account) bool { return up(a) || a.LoginURL != "" })
	b, err := os.ReadFile(path)
	if err != nil || len(b) == 0 || b[0] == 0 || int64(len(b)) > logfile.MaxSize {
		t.Errorf("the new log has %d bytes, %v", len(b), err)
	}
	if got := c.account(a.ID); got.PID != a.PID {
		t.Errorf("the rotation has cost the daemon: %d, was %d", got.PID, a.PID)
	}

	// Wait returns when there is something new, and not before.
	var r protocol.LogsResult
	c.must(protocol.MethodLogs, protocol.LogsParams{}, &r) // of the layer, without a file
	if len(r.Lines) != 0 || r.Lines == nil {
		t.Errorf("a missing log: %+v", r)
	}
	began := time.Now()
	write := time.AfterFunc(time.Second, func() {
		os.WriteFile(LogPath(l.s.opt.Root), []byte("from bob@example.com\n"), 0o600)
	})
	defer write.Stop()
	c.must(protocol.MethodLogs, protocol.LogsParams{After: &r.End, Wait: true}, &r)
	if d := time.Since(began); len(r.Lines) != 1 || r.Lines[0].Hidden != "from [email]" || d < time.Second || d > logWait {
		t.Errorf("after %v: %+v", d, r)
	}

	c.wantCode(protocol.CodeNotFound, protocol.MethodLogs, protocol.LogsParams{ID: "none"})
	c.wantCode(protocol.CodeNotFound, protocol.MethodLogs, protocol.LogsParams{ID: "../" + a.ID})
	c.wantCode(protocol.CodeBadRequest, protocol.MethodLogs, protocol.LogsParams{Wait: true})
	c.wantCode(protocol.CodeBadRequest, protocol.MethodLogs, protocol.LogsParams{After: &r.End, Before: &r.End})

	// A client that waits does not keep the layer from ending.
	waiting := connect(t, root)
	waiting.sendOnly(protocol.MethodLogs, protocol.LogsParams{After: &r.End, Wait: true})
	time.Sleep(200 * time.Millisecond)
	began = time.Now()
	l.close(t)
	if d := time.Since(began); d > 5*time.Second {
		t.Errorf("the end of the layer took %v", d)
	}
}

// The app connects for each request. Following the layer's own log must not
// add anything to it, or the next answer comes at once and so on for ever.
func TestRequestsAreNotLogged(t *testing.T) {
	root := tempRoot(t)
	l := start(t, root)
	connect(t, root)
	before := l.log.String()
	if !strings.Contains(before, `client "test" connected`) {
		t.Errorf("who shows the state is logged: %q", before)
	}
	c := open(t, root)
	c.must(protocol.MethodHello, protocol.HelloParams{Protocol: protocol.Version, Client: "app"}, nil)
	var r protocol.LogsResult
	c.must(protocol.MethodLogs, protocol.LogsParams{}, &r)
	if after := l.log.String(); after != before {
		t.Errorf("a request was logged: %q", strings.TrimPrefix(after, before))
	}
}

func (c *conn) sendOnly(method string, params any) {
	c.t.Helper()
	p, err := json.Marshal(params)
	if err == nil {
		p, err = json.Marshal(protocol.Request{ID: 1000, Method: method, Params: p})
	}
	if err == nil {
		_, err = c.c.Write(append(p, '\n'))
	}
	if err != nil {
		c.t.Fatal(err)
	}
}

func TestCheckAndReport(t *testing.T) {
	_, controlURL := control(t)
	root := tempRoot(t)
	l := start(t, root)
	c := connect(t, root)
	a := c.add("My secret name", controlURL)
	stopped := c.add("other", "https://headscale.example.org")
	c.start(a.ID)
	c.must(protocol.MethodAccountLogin, protocol.LoginParams{ID: a.ID, AuthKey: "any"}, nil)
	a = c.until("it is up", a.ID, up)
	made := []byte("own line from bob@example.com at 198.51.100.7 with tskey-auth-made-up, " + a.User + " on " + a.Self.Name + "\n")
	if err := os.WriteFile(LogPath(l.s.opt.Root), made, 0o600); err != nil {
		t.Fatal(err)
	}

	before, err := os.ReadFile(filepath.Join(root, "accounts.json"))
	if err != nil {
		t.Fatal(err)
	}
	var r protocol.CheckResult
	c.must(protocol.MethodCheck, protocol.CheckParams{ClientVersion: "test"}, &r)
	codes := map[string]int{}
	for _, f := range r.Checks {
		t.Logf("%-8s %s %s: %s", f.State, f.Account, f.Code, f.Text)
		codes[f.Account+f.Code]++
	}
	for code, n := range map[string]int{
		"layer-ok": 1, "tailscaled-ok": 1, a.ID + "daemon-ok": 1, a.ID + "port-ours": 2, stopped.ID + "port-ours": 0,
		"write-ok": 1, "rights-unknown": 0, stopped.ID + "port-busy": 0,
	} {
		if codes[code] != n {
			t.Errorf("%s came %d times, want %d", code, codes[code], n)
		}
	}
	if after, err := os.ReadFile(filepath.Join(root, "accounts.json")); err != nil || string(after) != string(before) {
		t.Errorf("accounts.json has changed, or %v", err)
	}

	var report protocol.ReportResult
	c.must(protocol.MethodReport, protocol.CheckParams{ClientVersion: "0.0.1"}, &report)
	t.Logf("the report:\n%s", report.Text)
	for _, part := range []string{
		"Service test, program 0.0.1", "account 1 (" + a.ID + ")", "account 2 (" + stopped.ID + ")", "state: Running",
		"Way to the internet, ipv6: ", "DNS of the system (", "Wanted: yes, tailscaled runs for: ",
		"Wanted: no, ", "devices with traffic: 0 direct", "Offers: exit node no",
		"== Checks", "own line from [email] at [public IP] with [key], [email] on [this device]",
		"log of account 1", "Switching ipn state", "There are none.",
	} {
		if !strings.Contains(report.Text, part) {
			t.Errorf("the report has no %q", part)
		}
	}
	for _, secret := range []string{"My secret name", "bob@", "198.51", "made-up", "headscale.example", a.User, a.Self.Name} {
		if secret == "" || strings.Contains(strings.ToLower(report.Text), strings.ToLower(secret)) {
			t.Errorf("the report has %q", secret)
		}
	}
	if b, err := os.ReadFile(LogPath(l.s.opt.Root)); err != nil || string(b) != string(made) {
		t.Errorf("the log has changed: %q, %v", b, err)
	}
}

func TestHider(t *testing.T) {
	f := hider(protocol.Snapshot{Accounts: []protocol.Account{
		{User: "alice@", Self: &protocol.Node{Name: "pc.home.example.org"}, ControlURL: "https://hs.example.net:8443",
			Prefs: &protocol.Prefs{Hostname: "laptop-8"}},
		{Self: &protocol.Node{Name: "laptop-7"}},
		{User: "", ControlURL: "http://headscale.lan:8080"}, // not logged in
		{ControlURL: "http://100.64.0.9"}, {ControlURL: "http://198.51.100.9"}, {},
	}})
	for in, want := range map[string]string{
		"user alice@ on pc.home.example.org":  "user [user] on pc.[tailnet name]", // too short
		"laptop-7 and Laptop-8 and laptop-78": "[this device] and [this device] and laptop-78",
		"to hs.example.net:8443":              "to [control server]:8443",
		"to headscale.lan and 100.64.0.9":     "to headscale.lan and 100.64.0.9",
		"to 198.51.100.9":                     "to [control server]",
		"to controlplane.tailscale.com":       "to controlplane.tailscale.com",
	} {
		if got := f.Hide(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
