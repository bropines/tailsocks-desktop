package supervisor

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/cat"
	"github.com/bropines/tailsocks-desktop/go/internal/proc"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/tailcfg"
	"tailscale.com/types/key"
)

// fakeTailcat is one saved client. Its program would leave a file.
type fakeTailcat struct {
	saved      account.Tailcat
	protection TailcatProtection
	tun        error
	check      error
	follows    error
	cfg        *TailcatConfig
	tunnel     *TailcatTunnel
}

func newFakeTailcat(t *testing.T) *fakeTailcat {
	t.Helper()
	private, err := key.NewNode().MarshalText()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	f := &fakeTailcat{saved: account.Tailcat{
		ID: account.NewID(), Name: "Server", Kind: cat.Client, Enabled: true, Forwards: "41001:80",
		Relay: &tailcfg.DERPRegion{RegionID: 1, Nodes: []*tailcfg.DERPNode{{HostName: "derp.lan"}}},
	}}
	f.cfg = &TailcatConfig{
		Config:  &Config{Root: root, Environ: []string{}, Logf: t.Logf},
		Program: filepath.Join(root, "missing"), // a start is this error
		Get:     func(string) (account.Tailcat, error) { return f.saved, nil },
		Save: func(_ string, change func(*account.Tailcat)) error {
			change(&f.saved)
			return nil
		},
		Check:      func(account.Tailcat) error { return f.check },
		Ports:      func() []int { return f.saved.Listens() },
		Protection: func() TailcatProtection { return f.protection },
		Follows:    func() error { return f.follows },
		TUN:        func(context.Context) error { return f.tun },
	}
	f.cfg.AlsoClosed = f.cfg.Ports
	f.cfg.reachChanged = time.Unix(1, 0) // there is nothing to wait for yet
	if f.tunnel, err = NewTailcat(f.cfg, f.saved.ID); err != nil {
		t.Fatal(err)
	}
	f.saved.Secret, err = account.WriteTailcatSecrets(f.tunnel.Dir(),
		account.TailcatSecret{Address: "tcx", Key: string(private)}, account.TailcatSocks{User: "u", Password: "p"})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// Every reason to wait is found before anything starts.
func TestTailcatNext(t *testing.T) {
	on := TailcatProtection{Names: []string{"Home"}, Print: "one"}
	no := errors.New("the reason")
	for _, tt := range []struct {
		name    string
		change  func(f *fakeTailcat)
		ask     bool
		refused bool
		err     string // "" is not looked at
	}{
		{"CONTROL: it starts", func(*fakeTailcat) {}, false, false, "could not be started"},
		{"a kill switch", func(f *fakeTailcat) { f.protection = on }, true, false, ""},
		{"another kill switch", func(f *fakeTailcat) { f.protection, f.saved.Approved = on, "two" }, true, false, ""},
		{"the approved one", func(f *fakeTailcat) { f.protection, f.saved.Approved = on, "one" }, false, false, "could not be started"},
		{"there is none any more", func(f *fakeTailcat) { f.saved.Approved = "one" }, false, false, "could not be started"},
		{"no relay", func(f *fakeTailcat) { f.saved.Relay, f.saved.Region = nil, 1 }, true, false, ""},
		{"TUN", func(f *fakeTailcat) { f.tun = no }, false, true, "the reason"},
		{"its ports", func(f *fakeTailcat) { f.check = no }, false, true, "the reason"},
		{"no secrets", func(f *fakeTailcat) { f.saved.Secret = "" }, false, true, "no secrets"},
		{"a daemon does not follow", func(f *fakeTailcat) { f.follows = no }, false, false, "closed to every tailnet"},
	} {
		f := newFakeTailcat(t)
		tt.change(f)
		lookup := false
		id, ask, err := f.tunnel.next(t.Context(), &lookup)
		var refused tailcatRefused
		if id != (proc.ID{}) || (ask != "") != tt.ask || errors.As(err, &refused) != tt.refused {
			t.Errorf("%s: process %+v, %q, %v", tt.name, id, ask, err)
		}
		if tt.err != "" && (err == nil || !strings.Contains(err.Error(), tt.err)) {
			t.Errorf("%s: %v, want %q", tt.name, err, tt.err)
		}
	}
}

// A yes allows one question for the relay, also if it fails.
func TestTailcatLooksOnce(t *testing.T) {
	f := newFakeTailcat(t)
	f.saved.Relay, f.saved.Region = nil, 1
	lookup := true
	if _, ask, err := f.tunnel.next(t.Context(), &lookup); ask != "" || err == nil || !strings.Contains(err.Error(), cat.Site) {
		t.Errorf("the first try: %q, %v", ask, err)
	}
	if _, ask, err := f.tunnel.next(t.Context(), &lookup); lookup || ask == "" || err != nil {
		t.Errorf("the second try: %q, %v", ask, err)
	}
}

// The first look of a layer never undoes what the user has just done.
func TestTailcatBeginAfterTheUser(t *testing.T) {
	f := newFakeTailcat(t)
	t.Cleanup(f.tunnel.Leave)
	if err := f.tunnel.Stop(); err != nil {
		t.Fatal(err)
	}
	f.saved.Enabled = true // CONTROL: without the Stop this would start it
	if err := f.tunnel.Begin(); err != nil || f.tunnel.done != nil {
		t.Errorf("it was started, %v", err)
	}
}

// A yes is only for the kill switches that were on. After another change the
// same ones need a new yes, as for a tunnel that waits for its next start.
func TestTailcatRecheck(t *testing.T) {
	f := newFakeTailcat(t)
	t.Cleanup(f.tunnel.Leave)
	on := TailcatProtection{Names: []string{"Home"}, Print: "one"}
	f.protection, f.saved.Approved = on, "one"
	ended := make(chan struct{})
	f.tunnel.cancel, f.tunnel.done = func() { close(ended) }, ended // it goes on
	f.tunnel.Recheck()
	if f.saved.Approved != "one" {
		t.Fatal("CONTROL: the same kill switches changed something")
	}
	f.protection = TailcatProtection{}
	f.tunnel.Recheck()
	if f.saved.Approved != "" || f.tunnel.done != ended {
		t.Errorf("without a kill switch: approved %q", f.saved.Approved)
	}
	f.protection = on
	f.tunnel.Recheck()
	if f.tunnel.done == ended {
		t.Fatal("it goes on with a kill switch that the user has not seen")
	}
	<-f.tunnel.done
	if v := f.tunnel.View(f.saved); v.State != protocol.TailcatAsk {
		t.Errorf("the state: %+v", v)
	}
}

// If one policy cannot be written, no tunnel starts.
func TestTailcatNeedsEveryPolicy(t *testing.T) {
	f := newFakeTailcat(t)
	accounts := []account.Account{{ID: "aaaaaaaaaaaa", SocksPort: 41003, HTTPPort: 41004}, {ID: "bbbbbbbbbbbb", SocksPort: 41005, HTTPPort: 41006}}
	f.cfg.Accounts = func() []account.Account { return accounts }
	t.Cleanup(f.cfg.Close)
	for _, a := range accounts {
		if err := os.MkdirAll(f.cfg.Dir(a.ID), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.tunnel.closeToTailnets(); err != nil {
		t.Fatalf("CONTROL: %v", err)
	}
	for _, a := range accounts {
		b, err := os.ReadFile(f.cfg.reachFile(a.ID))
		if err != nil || !strings.Contains(string(b), "close tcp 41001\n") {
			t.Errorf("the policy of %s: %q, %v", a.ID, b, err)
		}
	}
	// Nothing can replace a folder that is not empty.
	path := f.cfg.reachFile(accounts[1].ID)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(path, "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	lookup := false
	if id, _, err := f.tunnel.next(t.Context(), &lookup); id.PID != 0 || err == nil || !strings.Contains(err.Error(), "closed to every tailnet") {
		t.Errorf("process %d, %v", id.PID, err)
	}
}

// The lock counts more than the record, and nothing is done beside a process
// that is not known.
func TestTailcatUnknownProcess(t *testing.T) {
	wait := cat.LockWait
	cat.LockWait = 0
	t.Cleanup(func() { cat.LockWait = wait })
	self, err := proc.Identify(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	ended := self
	ended.Started += "0"
	for name, record := range map[string]string{
		"none":    "",
		"damaged": "{",
		"nobody":  "{}",
		"ended":   `{"pid": ` + strconv.Itoa(ended.PID) + `, "started": "` + ended.Started + `", "boot": "` + ended.Boot + `"}`,
	} {
		f := newFakeTailcat(t)
		if record != "" {
			if err := os.WriteFile(f.tunnel.pidFile(), []byte(record), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if id, err := f.tunnel.find(); err != nil || id.PID != 0 {
			t.Errorf("%s, with a free lock: %+v, %v", name, id, err)
		}
		l, err := cat.TakeLock(f.tunnel.Dir())
		if err != nil {
			t.Fatal(err)
		}
		called := false
		save := func() error { called = true; return nil }
		lookup := true
		var refused tailcatRefused
		if _, ask, err := f.tunnel.next(t.Context(), &lookup); ask != "" || !errors.As(err, &refused) || !strings.Contains(err.Error(), "not certain") {
			t.Errorf("%s: next: %q, %v", name, ask, err)
		}
		_, findErr := f.tunnel.find()
		changeErr, removeErr := f.tunnel.Change(save), f.tunnel.Remove(save)
		for what, err := range map[string]error{
			"find":   findErr,
			"change": changeErr,
			"remove": removeErr,
			"stop":   f.tunnel.Stop(),
		} {
			if err == nil || called {
				t.Errorf("%s: %s was done beside an unknown process (%v)", name, what, err)
			}
		}
		if v := f.tunnel.View(f.saved); v.State != protocol.TailcatFailed || v.Problem == "" {
			t.Errorf("%s: %+v", name, v)
		}
		if f.saved.Enabled {
			t.Errorf("%s: what the user wants was not recorded", name)
		}
		if err := f.cfg.CleanTailcats(nil); err == nil {
			t.Errorf("%s: the folder of an unknown process was cleaned up", name)
		}
		l.Close()
		if err := f.cfg.CleanTailcats(nil); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if _, err := os.Stat(f.tunnel.Dir()); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s: the folder is still there: %v", name, err)
		}
	}
}

// An old yes must not be used for anything else.
func TestTailcatPlan(t *testing.T) {
	f := newFakeTailcat(t)
	plan := func() protocol.TailcatPlan {
		t.Helper()
		p, _, err := f.tunnel.Plan(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	first := plan()
	if first.Token == "" || first.Token != plan().Token {
		t.Error("the same plan has another token")
	}
	seen := map[string]int{first.Token: -1}
	for n, change := range []func(){
		func() { f.saved.Name = "Other" },
		func() { f.saved.Forwards = "41001:81" },
		func() { f.saved.Socks = 41002 },
		func() { f.saved.Relay.Nodes[0].InsecureForTests = true },
		func() { f.saved.Relay.Nodes[0].STUNPort = 1 }, // it is not shown
		func() { f.protection = TailcatProtection{Names: []string{"Home"}, Print: "one"} },
		func() { f.protection.Print = "two" },
		func() { f.cfg.Environ = []string{"HTTPS_PROXY=http://me:password@proxy.lan:3128"} },
		func() { f.saved.Relay, f.saved.Region = nil, 1 },
	} {
		change()
		p := plan()
		if old, ok := seen[p.Token]; ok {
			t.Errorf("change %d has the token of %d", n, old)
		}
		seen[p.Token] = n
	}
	last := plan()
	if last.Proxy != "http://proxy.lan:3128" || last.Site != cat.Site || last.Relays != nil {
		t.Errorf("the last plan: %+v", last)
	}
	// A proxy that is a tunnel of our own is not used.
	f.cfg.Environ = []string{"HTTPS_PROXY=http://127.0.0.1:41002"}
	if env, proxy := f.cfg.env(); proxy != "" || strings.Contains(strings.Join(env, " "), "41002") {
		t.Errorf("%q, %q", env, proxy)
	}
	// Nothing in the environment may turn on the library's log.
	f.cfg.Environ = []string{"TS_DEBUG_ADDR=1", "ts_debug_derp=1", "HOME=/x"}
	if env, _ := f.cfg.env(); len(env) != 1 || env[0] != "HOME=/x" {
		t.Errorf("%q", env)
	}
}

func TestTailcatState(t *testing.T) {
	for state, want := range map[string]string{
		cat.StateConnected: protocol.TailcatConnected,
		cat.StateNoAnswer:  protocol.TailcatNoAnswer,
		cat.StateServing:   protocol.TailcatServing,
		cat.StateStarting:  protocol.TailcatStarting,
		"":                 protocol.TailcatStarting,
		"new":              protocol.TailcatStarting,
	} {
		if got := tailcatState(state); got != want {
			t.Errorf("%q is shown as %q, want %q", state, got, want)
		}
	}
}
