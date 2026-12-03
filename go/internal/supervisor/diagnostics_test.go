package supervisor

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/integ"
	"github.com/bropines/tailsocks-desktop/go/internal/ipc"
	"github.com/bropines/tailsocks-desktop/go/internal/proc"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/health"
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
)

func state(all ...health.UnhealthyState) *health.State {
	s := &health.State{}
	for _, w := range all {
		if s.Warnings == nil {
			s.Warnings = map[health.WarnableCode]health.UnhealthyState{}
		}
		s.Warnings[w.WarnableCode] = w
	}
	return s
}

func codes(all []protocol.Health) (c []string) {
	for _, h := range all {
		c = append(c, h.Code)
	}
	return c
}

func TestViewHealth(t *testing.T) {
	since := time.Unix(1790000000, 5)
	got := viewHealth(state(
		health.UnhealthyState{WarnableCode: "low", Severity: health.SeverityLow},
		health.UnhealthyState{WarnableCode: "a-medium", Severity: health.SeverityMedium},
		health.UnhealthyState{WarnableCode: "z-medium", Severity: health.SeverityMedium, ImpactsConnectivity: true, BrokenSince: &since},
		health.UnhealthyState{WarnableCode: "new", Severity: "something new", Title: "New\x1b[31m", Text: "one\r\ntwo \x07\nkey tskey-auth-x"},
		health.UnhealthyState{WarnableCode: "high", Severity: health.SeverityHigh, Text: strings.Repeat("x", 1<<20)},
	))
	if want := []string{"high", "new", "z-medium", "a-medium", "low"}; !slices.Equal(codes(got), want) {
		t.Fatalf("got %q, want %q", codes(got), want)
	}
	if n := len(got[0].Text); n != maxHealthText {
		t.Errorf("a long text has %d bytes", n)
	}
	if want := (protocol.Health{
		Code: "new", Severity: "something new", Title: `New\x1b[31m`, Text: "one\ntwo \\x07\nkey [key]",
	}); got[1] != want {
		t.Errorf("got %+v, want %+v", got[1], want)
	}
	if h := got[2]; h.Since != since.Unix() || !h.Connectivity || h.Title != "z-medium" {
		t.Errorf("got %+v", h)
	}
	if all := viewHealth(state()); all != nil {
		t.Errorf("no warnings: %+v", all)
	}
}

// Without the control server tailscaled says that the user is logged out,
// also while it is connected. The reason must stay visible in every case.
func TestConfirmLogin(t *testing.T) {
	const reason = "The last login error was: fetch control key: no route to host"
	one := func() []protocol.Health {
		return []protocol.Health{
			{Code: "other", Title: "Other", Text: "You are logged out."},
			{Code: "login-state", Severity: "medium", Title: "Logged out", Text: "You are logged out. " + reason, Since: 5, Connectivity: true},
		}
	}
	for _, state := range []string{"", "NoState", "Starting", "NeedsLogin", "Stopped", "new"} {
		if got := confirmLogin(state, one()); !slices.Equal(got, one()) {
			t.Errorf("%q, where a login may be needed: %+v", state, got)
		}
	}
	all := one()
	got := confirmLogin("Running", all)
	if !slices.Equal(all, one()) {
		t.Errorf("the view's own warnings were changed: %+v", all)
	}
	h := got[1]
	if got[0] != all[0] || h.Code != protocol.HealthLoginUnconfirmed || h.Severity != "medium" || h.Since != 5 || !h.Connectivity {
		t.Errorf("got %+v", got)
	}
	if says := h.Title + h.Text; strings.Contains(strings.ToLower(says), "logged out") || !strings.Contains(says, reason) {
		t.Errorf("it says %q", says)
	}
	// Other words of a new tailscaled stay as they are.
	all[1].Text = "something new"
	if got := confirmLogin("Running", all); !strings.Contains(got[1].Text, "something new") {
		t.Errorf("got %+v", got)
	}
}

// tailscaled answers on the instance's socket until its test ends.
type tailscaled struct {
	notify chan ipn.Notify
	fails  atomic.Bool // the status
	mask   atomic.Value
}

func fake(t *testing.T) (*tailscaled, *Instance) {
	t.Helper()
	// The path of the socket depends on it, but is somewhere else.
	i, err := New(&Config{Root: t.TempDir(), Logf: t.Logf, OnChange: func() {}}, account.Account{ID: "0123456789ab"})
	if err != nil {
		t.Fatal(err)
	}
	ln, err := ipc.Listen(i.socket)
	if err != nil {
		t.Fatal(err)
	}
	d := &tailscaled{notify: make(chan ipn.Notify)}
	mux := http.NewServeMux()
	mux.HandleFunc("/localapi/v0/watch-ipn-bus", func(w http.ResponseWriter, r *http.Request) {
		d.mask.Store(r.FormValue("mask"))
		w.(http.Flusher).Flush()
		for {
			select {
			case n := <-d.notify:
				json.NewEncoder(w).Encode(n)
				w.(http.Flusher).Flush()
			case <-r.Context().Done():
				return
			}
		}
	})
	mux.HandleFunc("/localapi/v0/status", func(w http.ResponseWriter, r *http.Request) {
		if d.fails.Load() {
			http.Error(w, "the made-up reason", http.StatusInternalServerError)
			return
		}
		json.NewEncoder(w).Encode(ipnstate.Status{BackendState: "Running"})
	})
	s := &http.Server{Handler: mux}
	go s.Serve(ln)
	t.Cleanup(func() {
		s.Close()
		os.Remove(filepath.Dir(i.socket)) // it is empty now
	})
	return d, i
}

func until(t *testing.T, i *Instance, what string, ok func(v protocol.Account) bool) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if ok(i.View()) {
			return
		}
	}
	t.Fatalf("%s: never came: %+v", what, i.View())
}

// The health and a status that cannot be read are two things. Neither hides
// the other, and each goes away only with its own reason.
func TestHealthAndStatusProblem(t *testing.T) {
	integ.Need(t)
	d, i := fake(t)
	d.fails.Store(true)
	self, err := proc.Identify(os.Getpid()) // for follow, the "daemon" is this test
	if err != nil {
		t.Fatal(err)
	}
	i.id = self
	done := make(chan error, 1)
	ctx, cancel := context.WithCancel(t.Context())
	go func() { done <- i.follow(ctx, self, account.Options{}) }()
	defer func() {
		cancel()
		<-done
	}()

	running := ipn.Running
	derp := health.UnhealthyState{WarnableCode: "no-derp-home", Severity: health.SeverityMedium}
	update := health.UnhealthyState{WarnableCode: "update-available", Severity: health.SeverityLow}
	d.notify <- ipn.Notify{State: &running, Health: state(update, derp)}
	failed := func(v protocol.Account) bool {
		return strings.HasPrefix(v.Problem, statusProblem) && strings.Contains(v.Problem, "made-up reason")
	}
	has := func(v protocol.Account, want ...string) bool { return slices.Equal(codes(v.Health), want) }
	until(t, i, "both", func(v protocol.Account) bool { return failed(v) && has(v, "no-derp-home", "update-available") })
	if m := d.mask.Load(); m == nil || m == "" {
		t.Errorf("the bus was opened without a mask: %v", m)
	}

	d.notify <- ipn.Notify{Health: state(update)}
	until(t, i, "one is healthy again", func(v protocol.Account) bool { return has(v, "update-available") })
	if v := i.View(); !failed(v) {
		t.Errorf("the health has hidden the problem: %+v", v)
	}
	// Running ends other problems, but the status still cannot be read. Both
	// parts of a message are seen at the same time.
	d.notify <- ipn.Notify{State: &running, Health: state(derp, update)}
	until(t, i, "both warnings again", func(v protocol.Account) bool { return has(v, "no-derp-home", "update-available") })
	if v := i.View(); !failed(v) {
		t.Errorf("Running has hidden the problem: %+v", v)
	}
	message := "something else"
	d.notify <- ipn.Notify{ErrMessage: &message}
	until(t, i, "another problem", func(v protocol.Account) bool { return v.Problem == message })
	d.notify <- ipn.Notify{State: &running, Health: state(update)}
	until(t, i, "Running ends it", func(v protocol.Account) bool { return v.Problem != message })
	d.notify <- ipn.Notify{Prefs: nil} // without health: nothing has changed
	until(t, i, "the problem is back", failed)
	d.fails.Store(false)
	until(t, i, "the status works", func(v protocol.Account) bool { return v.Problem == "" })
	if v := i.View(); !has(v, "update-available") {
		t.Errorf("the status has removed the health: %+v", v)
	}
	d.notify <- ipn.Notify{Health: state()}
	until(t, i, "all is well", func(v protocol.Account) bool { return v.Health == nil })

	d.notify <- ipn.Notify{Health: state(derp)}
	until(t, i, "a new one", func(v protocol.Account) bool { return has(v, "no-derp-home") })
	i.setProcess(protocol.ProcessWaiting, "it ended")
	if v := i.View(); v.Health != nil {
		t.Errorf("without a daemon there is still health: %+v", v)
	}
}

func TestNoSecondLog(t *testing.T) {
	logs := t.TempDir()
	path := filepath.Join(logs, "Logs")
	check := func(what string) {
		t.Helper()
		if err := noSecondLog(logs); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		// This is what tailscaled does first. If it fails, there is no log.
		if err := os.MkdirAll(path, 0o700); err == nil {
			t.Fatalf("%s: tailscaled can make its folder", what)
		}
	}
	check("new")
	check("again")

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(path, "tailscale-service-20261130T101010-1.txt")
	other := filepath.Join(path, "my notes.txt")
	write := func(name string) {
		if err := os.MkdirAll(path, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(old)
	check("after an older version")

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	write(other)
	if err := noSecondLog(logs); err == nil {
		t.Error("the folder still works, but there is no error")
	}
	if _, err := os.Stat(other); err != nil {
		t.Errorf("a file that is not tailscaled's is gone: %v", err)
	}
}
