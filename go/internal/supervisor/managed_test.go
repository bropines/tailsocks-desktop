package supervisor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/integ"
	"github.com/bropines/tailsocks-desktop/go/internal/managed"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/client/tailscale/apitype"
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg"
	"tailscale.com/types/key"
)

// The port is closed by name in both modes, for this account only, and the
// user's list of open ports does not open it.
func TestManagedReach(t *testing.T) {
	one := account.Account{ID: "one", SocksPort: 1055, HTTPPort: 1056}
	two := account.Account{ID: "two", SocksPort: 1057, HTTPPort: 1058}
	for _, strict := range []bool{false, true} {
		one.Settings = account.Settings{Strict: strict, OpenPorts: "28115,5555"}
		for _, on := range []bool{false, true} {
			one.Managed = account.OnlyTrue(on)
			for _, own := range []account.Account{one, two} {
				b, err := reachPolicy([]account.Account{one, two}, own, nil)
				if err != nil {
					t.Fatal(err)
				}
				p, ok := readPolicy(b)
				closed := on && own.ID == one.ID
				if !ok || p.closed["tcp 28115"] != closed || closed && p.allows("tcp 28115") {
					t.Errorf("strict %v, on %v, %s:\n%s", strict, on, own.ID, b)
				}
				if strict && own.ID == one.ID && !p.open["tcp 5555"] {
					t.Errorf("the control: 5555 is not open:\n%s", b)
				}
			}
		}
	}
}

func TestManagedReachOptionalPort(t *testing.T) {
	a := account.Account{ID: "one", SocksPort: 1055, HTTPPort: 1056, Managed: true}
	for _, open := range []bool{false, true} {
		a.Settings.ManagedPortOpen = account.OnlyTrue(open)
		b, err := reachPolicy([]account.Account{a}, a, nil)
		if err != nil {
			t.Fatal(err)
		}
		p, ok := readPolicy(b)
		if !ok || p.closed["tcp 28115"] == open {
			t.Fatalf("open %v: %s", open, b)
		}
	}
}

// managedClosed only believes what is in the file.
func TestManagedClosed(t *testing.T) {
	integ.Need(t)
	f := newFakeAPI(t)
	a := account.Account{ID: f.i.acc.ID, SocksPort: 1055, HTTPPort: 1056}
	f.i.cfg.Accounts = func() []account.Account { return []account.Account{a} }
	if err := os.MkdirAll(f.i.cfg.Dir(a.ID), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := f.i.managedClosed(); err == nil || !strings.Contains(err.Error(), "not closed") {
		t.Errorf("without its line: %v", err)
	}
	a.Managed = true
	if err := f.i.managedClosed(); err != nil {
		t.Errorf("with its line: %v", err)
	}
}

type managedFake struct {
	*fakeServe
	handOff func(w http.ResponseWriter)
}

func managedRig(t *testing.T) *managedFake {
	t.Helper()
	old := managedFreed
	managedFreed = 0
	t.Cleanup(func() { managedFreed = old })
	f := &managedFake{fakeServe: newFakeServe(t, "null")}
	f.status.HaveNodeKey = true
	f.status.Self.ID = "nSELF"
	f.handOff = func(w http.ResponseWriter) { io.WriteString(w, `{"ready":true}`+"\n") }
	f.mux.HandleFunc("POST /localapi/v0/tailsocks-remote-listen", func(w http.ResponseWriter, _ *http.Request) { f.handOff(w) })
	t.Cleanup(func() { f.i.leaveManaged() }) // or it goes on trying to save after the test
	return f
}

func ok() error { return nil }

func TestManagedOnNeeds(t *testing.T) {
	for _, tt := range []struct {
		name, problem string
		change        func(f *managedFake)
	}{
		{"the control", "", func(*managedFake) {}},
		{"Serve", "Serve uses port 28115", func(f *managedFake) { f.config = `{"TCP":{"28115":{"TCPForward":"127.0.0.1:1"}}}` }},
		{"Serve while a command runs", "Serve uses port 28115", func(f *managedFake) {
			f.config = `{"Foreground":{"a":{"TCP":{"28115":{"HTTP":true}}}}}`
		}},
		{"another port", "", func(f *managedFake) { f.config = `{"TCP":{"443":{"HTTPS":true}}}` }},
		{"Serve is not known", "not known", func(f *managedFake) { f.config = `{` }},
		{"TUN", managed.ErrTUN.Error(), func(f *managedFake) { f.status.TUN = true }},
		{"an old tailscaled", managed.ErrOld.Error(), func(f *managedFake) {
			f.handOff = func(w http.ResponseWriter) { w.WriteHeader(http.StatusNotFound) }
		}},
		{"another program takes them", managed.ErrTaken.Error(), func(f *managedFake) {
			f.handOff = func(w http.ResponseWriter) { w.WriteHeader(http.StatusConflict) }
		}},
		{"not connected", "not connected", func(f *managedFake) { f.status.BackendState = "Stopped" }},
		{"no node", "which device", func(f *managedFake) { f.status.Self = nil }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := managedRig(t)
			tt.change(f)
			recorded := false
			err := f.i.ManagedOn(t.Context(), nil, func() error { recorded = true; return nil })
			on := f.i.View().Managed.On
			if tt.problem == "" && (err != nil || !recorded || !on) {
				t.Errorf("%v, recorded %v, on %v", err, recorded, on)
			}
			if tt.problem != "" && (err == nil || !strings.Contains(err.Error(), tt.problem) || recorded || on) {
				t.Errorf("%v, recorded %v, on %v; want %q", err, recorded, on, tt.problem)
			}
		})
	}
	f := managedRig(t)
	if err := f.i.ManagedOn(t.Context(), nil, func() error { return errors.New("full") }); err == nil || f.i.View().Managed.On {
		t.Errorf("not recorded, but on: %v", err)
	}
}

// Our own listener of before an "off" can still be ending.
func TestManagedOnWaitsForItsOwn(t *testing.T) {
	f := managedRig(t)
	managedFreed = 10 * time.Second
	asked, free := 0, f.handOff
	f.handOff = func(w http.ResponseWriter) {
		if asked++; asked == 1 {
			w.WriteHeader(http.StatusConflict)
			return
		}
		free(w)
	}
	if err := f.i.ManagedOn(t.Context(), nil, ok); err != nil || asked != 2 {
		t.Errorf("%v after %d questions", err, asked)
	}
	// While it is on, the one who takes them is this one.
	f.handOff = func(w http.ResponseWriter) { w.WriteHeader(http.StatusConflict) }
	managedFreed = 0
	if err := f.i.ManagedOn(t.Context(), nil, ok); err != nil {
		t.Errorf("on again: %v", err)
	}
}

// Without incoming connections a code would be for nobody.
func TestManagedShieldsUp(t *testing.T) {
	f := managedRig(t)
	if err := f.i.managedServe(t.Context(), true); err != nil { // the control
		t.Error(err)
	}
	f.prefs.ShieldsUp = true
	if _, err := f.i.ManagedCode(t.Context(), nil); err == nil || !strings.Contains(err.Error(), "blocks incoming") {
		t.Errorf("a code: %v", err)
	}
	if err := f.i.ManagedOn(t.Context(), nil, ok); err != nil {
		t.Errorf("on is the user's choice: %v", err)
	}
}

// Off does not wait for another operation, and wins over an "on" that does.
func TestManagedOffWins(t *testing.T) {
	for name, off := range map[string]func(f *managedFake) error{
		"off": func(f *managedFake) error { return f.i.ManagedOff(ok) },
		"end": func(f *managedFake) error { return f.i.cfg.EndManaged([]*Instance{f.i}, ok) },
		"":    func(*managedFake) error { return nil },
	} {
		t.Run(name, func(t *testing.T) {
			f := managedRig(t)
			asked := make(chan struct{})
			f.mux.HandleFunc("GET /localapi/v0/status", func(w http.ResponseWriter, _ *http.Request) {
				select {
				case <-asked:
				default:
					close(asked)
					if err := off(f); err != nil { // it has Instance.op now
						t.Error(err)
					}
				}
				json.NewEncoder(w).Encode(f.status)
			})
			recorded := false
			err := f.i.ManagedOn(t.Context(), nil, func() error { recorded = true; return nil })
			select {
			case <-asked:
			default:
				t.Fatal("the status was not asked for, so nothing is checked")
			}
			if v := f.i.View().Managed; name == "" && (err != nil || !recorded || !v.On) {
				t.Errorf("the control: %v, %+v", err, v)
			} else if name != "" && (!errors.Is(err, ErrState) || recorded || v.On || v.State != protocol.ManagedOff) {
				t.Errorf("%v, recorded %v, %+v", err, recorded, v)
			}
		})
	}
}

// managedLocked makes the file of the pairings neither writable nor possible
// to delete, or ends that.
func managedLocked(t *testing.T, i *Instance, locked bool) {
	t.Helper()
	dir := i.cfg.Dir(i.acc.ID)
	file := filepath.Join(dir, "managed.json")
	err := os.Chmod(dir, 0o700)
	if locked {
		t.Cleanup(func() { os.Chmod(dir, 0o700) })
		err = errors.Join(err, os.Chmod(file, 0o400), os.Chmod(dir, 0o500))
	} else {
		err = errors.Join(err, os.Chmod(file, 0o600))
	}
	if err != nil {
		t.Fatal(err)
	}
}

// It is off also if that cannot be saved anywhere, and the account says so.
func TestManagedOffNotRecorded(t *testing.T) {
	if os.Getuid() <= 0 {
		t.Skip("NOT CHECKED: this needs rights that count")
	}
	full := errors.New("the disk is full")
	for name, off := range map[string]func(f *managedFake) error{
		"off": func(f *managedFake) error { return f.i.ManagedOff(func() error { return full }) },
		"end": func(f *managedFake) error {
			return f.i.cfg.EndManaged([]*Instance{f.i}, func() error { return full })
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := managedRig(t)
			if err := f.i.ManagedOn(t.Context(), nil, ok); err != nil {
				t.Fatal(err)
			}
			managedLocked(t, f.i, true)
			if err := off(f); !errors.Is(err, full) {
				t.Errorf("the error: %v", err)
			}
			if v := f.i.View().Managed; v.On || v.State != protocol.ManagedOff || !strings.Contains(v.Problem, "restart") {
				t.Errorf("the view: %+v", v)
			}
			if err := f.i.ManagedOff(ok); err != nil {
				t.Error(err)
			}
			if v := f.i.View().Managed; v.Problem != "" {
				t.Errorf("after it was recorded: %+v", v)
			}
		})
	}
}

// Only an "off" or an "on" that is recorded ends the warning. Before, the loop
// ends in each of its states, tailscaled stops, fails and comes back with a new
// loop, and an "on" fails.
func TestManagedOffNotRecordedStays(t *testing.T) {
	if os.Getuid() <= 0 {
		t.Skip("NOT CHECKED: this needs rights that count")
	}
	full := errors.New("the disk is full")
	notRecorded := func() error { return full }
	f := managedRig(t)
	f.i.cfg.Accounts = func() []account.Account { // what is on the disk
		return []account.Account{{ID: f.i.acc.ID, SocksPort: 1055, HTTPPort: 1056, Managed: true}}
	}
	if err := os.MkdirAll(f.i.cfg.Dir(f.i.acc.ID), 0o700); err != nil {
		t.Fatal(err)
	}
	ready := func(w http.ResponseWriter) {
		io.WriteString(w, `{"ready":true}`+"\n")
		w.(http.Flusher).Flush()
	}
	answers := map[string]func(w http.ResponseWriter, r *http.Request){
		protocol.ManagedOpen: func(w http.ResponseWriter, r *http.Request) { ready(w); <-r.Context().Done() },
		protocol.ManagedStarting: func(w http.ResponseWriter, r *http.Request) {
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		},
		protocol.ManagedFailed: func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) },
	}
	var mu sync.Mutex
	answer := answers[protocol.ManagedOpen]
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/localapi/v0/tailsocks-remote-listen" {
			f.mux.ServeHTTP(w, r)
			return
		}
		mu.Lock()
		answer := answer
		mu.Unlock()
		answer(w, r)
	}))
	t.Cleanup(srv.Close)
	f.i.lc.Dial = func(ctx context.Context, _, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "tcp", srv.Listener.Addr().String())
	}
	set := func(to func(w http.ResponseWriter, r *http.Request)) {
		mu.Lock()
		defer mu.Unlock()
		answer = to
	}
	loop := func() (end func()) {
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() { f.i.managedLoop(ctx); close(done) }()
		return func() { cancel(); <-done }
	}
	process := func(to string) { f.i.update(func(v *protocol.Account) { v.Process = to }) }
	warns := func(what string) {
		t.Helper()
		if v := f.i.View().Managed; v.On || v.State != protocol.ManagedOff || !strings.Contains(v.Problem, "restart") {
			t.Errorf("%s: %+v", what, v)
		}
	}
	offs := map[string]func(record func() error) error{
		"off": f.i.ManagedOff,
		"end": func(record func() error) error { return f.i.cfg.EndManaged([]*Instance{f.i}, record) },
	}
	for state, its := range answers {
		for name, off := range offs {
			for _, loopFirst := range []bool{false, true} {
				what := fmt.Sprintf("%s, %s, %v", state, name, loopFirst)
				set(answers[protocol.ManagedOpen])
				if err := f.i.ManagedOn(t.Context(), nil, ok); err != nil {
					t.Fatalf("%s: %v", what, err)
				}
				set(its)
				end := loop()
				for limit := time.Now().Add(10 * time.Second); f.i.View().Managed.State != state; time.Sleep(time.Millisecond) {
					if time.Now().After(limit) {
						t.Fatalf("%s: %+v", what, f.i.View().Managed)
					}
				}
				if loopFirst { // as after "stop"
					end()
				}
				managedLocked(t, f.i, true)
				if err := off(notRecorded); !errors.Is(err, full) {
					t.Errorf("%s: the error: %v", what, err)
				}
				warns(what)
				end()
				warns(what + ": the loop has ended")
				for _, to := range []string{protocol.ProcessStopped, protocol.ProcessFailed, protocol.ProcessStarting, protocol.ProcessRunning} {
					process(to)
					warns(what + ": " + to)
				}
				end = loop() // of the next daemon
				f.i.managing.kick <- struct{}{}
				set(answers[protocol.ManagedOpen])
				// After an end, the pairings that stay refuse it before that.
				if err := f.i.ManagedOn(t.Context(), nil, notRecorded); err == nil || name == "off" && !errors.Is(err, full) {
					t.Errorf("%s: an on that is not recorded: %v", what, err)
				}
				warns(what + ": an on was not recorded")
				if err := off(notRecorded); err == nil {
					t.Errorf("%s: off again: no error", what)
				}
				warns(what + ": off again")
				end()
				warns(what + ": the second loop has ended")
				managedLocked(t, f.i, false)
				if err := off(ok); err != nil {
					t.Errorf("%s: %v", what, err)
				}
				if v := f.i.View().Managed; v.On || v.Problem != "" || v.State != protocol.ManagedOff {
					t.Errorf("%s: after it was recorded: %+v", what, v)
				}
			}
		}
	}
	// So does an "on" that is recorded.
	if err := f.i.ManagedOn(t.Context(), nil, ok); err != nil {
		t.Fatal(err)
	}
	managedLocked(t, f.i, true)
	if err := f.i.ManagedOff(notRecorded); err == nil {
		t.Error("no error")
	}
	warns("before the on")
	managedLocked(t, f.i, false)
	if err := f.i.ManagedOn(t.Context(), nil, ok); err != nil || f.i.View().Managed.Problem != "" {
		t.Errorf("an on that is recorded: %v, %+v", err, f.i.View().Managed)
	}
}

// After the end, it can only be on again once the old pairings are gone.
func TestManagedWipeFirst(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("NOT CHECKED: this needs rights that count")
	}
	dir, hash := t.TempDir(), strings.Repeat("ab", 32)
	cfg := &Config{Root: dir, Logf: t.Logf, OnChange: func() {}}
	acc := account.Account{ID: "0123456789ab", ManagedWipe: true}
	path := filepath.Join(cfg.Dir(acc.ID), "managed.json")
	write := func() {
		t.Helper()
		pairings := `{"version":1,"identity":{"account":"0123456789ab","node":"nSELF","control":""},` +
			`"pairings":[{"nodeId":"nPHONE","class":"owner","tokenSha256":"` + hash + `"}]}`
		if err := errors.Join(os.MkdirAll(cfg.Dir(acc.ID), 0o700), os.WriteFile(path, []byte(pairings), 0o600)); err != nil {
			t.Fatal(err)
		}
	}
	gone := func() bool {
		t.Helper()
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return !strings.Contains(string(b), hash)
	}
	open := func() *Instance {
		t.Helper()
		i, err := New(cfg, acc)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(i.leaveManaged)
		return i
	}
	// The next layer deletes them, also while it is off.
	write()
	if open(); !gone() {
		t.Error("a new layer has kept them")
	}
	// CONTROL: without the mark it keeps them.
	write()
	acc.ManagedWipe = false
	if i := open(); gone() || i.View().Managed.Paired != 1 {
		t.Errorf("the control: %+v", i.View().Managed)
	}

	f := managedRig(t)
	acc.ManagedWipe = true
	write()
	if runtime.GOOS != "windows" { // there nothing could replace it any more
		if err := os.Chmod(path, 0o400); err != nil {
			t.Fatal(err)
		}
	}
	undo := unwritable(t, path)
	i := open()
	i.lc, i.view = f.i.lc, f.i.view
	recorded := false
	record := func() error { recorded = true; return nil }
	if err := i.ManagedOn(t.Context(), nil, record); err == nil || !strings.Contains(err.Error(), "old pairings") || recorded || i.View().Managed.On {
		t.Errorf("on with the old pairings: %v, recorded %v", err, recorded)
	}
	undo()
	if err := i.ManagedOn(t.Context(), nil, record); err != nil || !recorded || !gone() {
		t.Errorf("on once they can be deleted: %v, recorded %v", err, recorded)
	}
}

// Serve does not get the port through TailSocks while it is on.
func TestManagedKeepsItsPort(t *testing.T) {
	f := managedRig(t)
	add := func() error {
		change := protocol.ServeChange{Action: protocol.ServeAdd, Port: 28115, Listen: protocol.ServeTCP, Target: "5432"}
		p := f.plan(t, change)
		return f.i.ServeApply(t.Context(), protocol.ServeApplyParams{Change: change, ETag: p.ETag, Accept: p.Risks})
	}
	if err := f.i.ManagedOn(t.Context(), nil, ok); err != nil {
		t.Fatal(err)
	}
	if err := add(); codeOf(err) != protocol.CodeServeListen || f.writes != 0 {
		t.Errorf("while it is on: %v, %d writes", err, f.writes)
	}
	if err := f.i.ManagedOff(ok); err != nil {
		t.Fatal(err)
	}
	if err := add(); err != nil || f.writes != 1 { // the control
		t.Errorf("while it is off: %v, %d writes", err, f.writes)
	}
}

func TestManagedWhoIs(t *testing.T) {
	addr := netip.MustParseAddr("100.64.0.7")
	good := func() *apitype.WhoIsResponse {
		return &apitype.WhoIsResponse{
			Node: &tailcfg.Node{
				StableID: "nPHONE", Key: key.NewNode().Public(), User: 5, Name: "phone.example.ts.net.", ComputedName: "a\u202ephone",
				Addresses: []netip.Prefix{netip.PrefixFrom(addr, 32)},
			},
			UserProfile: &tailcfg.UserProfile{LoginName: "me@example.com"},
		}
	}
	f := managedRig(t)
	var answer *apitype.WhoIsResponse
	f.mux.HandleFunc("/localapi/v0/whois", func(w http.ResponseWriter, r *http.Request) {
		if got := r.FormValue("addr"); got != addr.String() {
			t.Errorf("it asks about %q, not about the address alone", got)
		}
		json.NewEncoder(w).Encode(answer)
	})
	for _, tt := range []struct {
		name   string
		change func(n *tailcfg.Node)
		ok     bool
	}{
		{"the control", func(*tailcfg.Node) {}, true},
		{"expired", func(n *tailcfg.Node) { n.Expired = true }, false},
		{"not signed", func(n *tailcfg.Node) { n.UnsignedPeerAPIOnly = true }, false},
		{"no ID", func(n *tailcfg.Node) { n.StableID = "" }, false},
		{"no key", func(n *tailcfg.Node) { n.Key = key.NodePublic{} }, false},
		{"an address behind it", func(n *tailcfg.Node) { n.Addresses = []netip.Prefix{netip.MustParsePrefix("100.64.0.0/10")} }, false},
	} {
		answer = good()
		tt.change(answer.Node)
		c, err := managedHost{f.i}.WhoIs(t.Context(), addr)
		if (err == nil) != tt.ok {
			t.Errorf("%s: %+v, %v", tt.name, c, err)
		}
		if tt.ok && (c.Node != "nPHONE" || c.User != 5 || c.Name != "aphone" || c.Key == "" || c.Tagged || c.Shared || c.Login != "me@example.com") {
			t.Errorf("the device: %+v", c)
		}
	}
	answer = good()
	answer.Node.Tags, answer.Node.Sharer = []string{"tag:a"}, 9
	if c, err := (managedHost{f.i}).WhoIs(t.Context(), addr); err != nil || !c.Tagged || !c.Shared {
		t.Errorf("tags and another tailnet: %+v, %v", c, err)
	}
	answer = &apitype.WhoIsResponse{}
	if _, err := (managedHost{f.i}).WhoIs(t.Context(), addr); err == nil {
		t.Error("nobody is somebody")
	}
}

// A selected exit node that is not there is not "no exit node".
func TestManagedStatus(t *testing.T) {
	f := managedRig(t)
	f.i.view.Peers = []protocol.Node{{ID: "nEXIT", Name: "exit.example.ts.net"}}
	get := func() *managed.ExitNode {
		t.Helper()
		s, err := managedHost{f.i}.Status(t.Context())
		if err != nil || s.State != ipn.Running.String() {
			t.Fatalf("%+v, %v", s, err)
		}
		return s.ExitNode
	}
	if got := get(); got != nil {
		t.Errorf("none: %+v", got)
	}
	f.prefs.ExitNodeID = "nEXIT"
	if got := get(); got == nil || *got != (managed.ExitNode{ID: "nEXIT", Name: "exit", Selected: true}) {
		t.Errorf("one that is not there: %+v", got)
	}
	f.status.ExitNodeStatus = &ipnstate.ExitNodeStatus{ID: "nEXIT", Online: true}
	if got := get(); got == nil || !got.Online {
		t.Errorf("one that is there: %+v", got)
	}
	if !slices.Contains([]string{"macOS", "Windows", "Linux"}, osName()) {
		t.Errorf("this is %q", osName())
	}
}
