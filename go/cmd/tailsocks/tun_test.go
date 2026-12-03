package main

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/layertest"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/server"
	"github.com/bropines/tailsocks-desktop/go/internal/tunservice"
)

// Every state and every limit of the service has a text here.
func TestTUNTexts(t *testing.T) {
	for file, texts := range map[string]map[string]string{
		"limits.go":  tunLimits,
		"service.go": tunStates,
	} {
		b, err := os.ReadFile("../../internal/tunservice/" + file)
		if err != nil {
			t.Fatal(err)
		}
		var codes []string
		for _, m := range regexp.MustCompile(`(?m)^\t(?:Limit|State)\w+\s+= "(\w+)"`).FindAllStringSubmatch(string(b), -1) {
			codes = append(codes, m[1])
		}
		if len(codes) < 6 {
			t.Fatalf("%s: only %q was found", file, codes)
		}
		for _, code := range codes {
			if texts[code] == "" {
				t.Errorf("%s: there is no text for %q", file, code)
			}
		}
		if len(texts) != len(codes) {
			t.Errorf("%s: %d texts for %d codes", file, len(texts), len(codes))
		}
	}
}

func TestTUNText(t *testing.T) {
	yes := true
	answers := func(owner string, s protocol.TUNStatus) protocol.TUN {
		return protocol.TUN{Service: protocol.TUNAnswers, Owner: owner, Status: &s}
	}
	for _, tt := range []struct {
		name      string
		t         protocol.TUN
		want, not []string
	}{
		{"absent", protocol.TUN{Service: protocol.TUNAbsent, Problem: "no socket"},
			[]string{"not installed or does not run", "may still be there", "no socket"}, []string{"Block now", "TUN: "}},
		{"unknown", protocol.TUN{Service: protocol.TUNUnknown, Problem: "it hangs"}, []string{"not known", "it hangs"}, []string{"Block now", "TUN: "}},
		{"a new answer", protocol.TUN{Service: "new"}, []string{"is not known"}, []string{"Block now", "TUN: "}},
		{"answers without a status", protocol.TUN{Service: protocol.TUNAnswers}, []string{"is not known"}, []string{"Block now", "TUN: "}},
		{"blocking", answers("you", protocol.TUNStatus{
			State: "failed", Enabled: true, Owner: "1000", KillSwitch: true, OnFailure: "block", Block: "on", BlockLAN: true,
			Problem: "problem 1", Warning: "warning 2", OwnerNote: "note 3", BlockNote: "note 4", Limits: []string{"noticed_late", "new_limit"},
		}), []string{
			"Owner: you (1000)", "the internet is blocked", "tailsocks tun off --yes", "local network", "problem 1", "warning 2", "note 3", "note 4",
			tunLimits["noticed_late"], "does not know: new_limit", "If TUN does not work: block",
		}, []string{"NOT KNOWN", "has their route"}},
		{"direct before the routes", answers("you", protocol.TUNStatus{
			State: "running", Enabled: true, Owner: "1000", KillSwitch: true, OnFailure: "block", Block: "on", BeforeRoutes: &yes,
		}), []string{"has their route: DIRECT"}, nil},
		{"refused before the routes", answers("you", protocol.TUNStatus{
			State: "running", Enabled: true, Owner: "1000", KillSwitch: true, OnFailure: "block", Block: "on", BeforeRoutes: new(bool),
		}), []string{"has their route: refused"}, []string{"finds the control server"}},
		{"the lookup is on", answers("you", protocol.TUNStatus{
			State: "running", Enabled: true, Owner: "1000", KillSwitch: true, OnFailure: "block", Block: "on", ControlLookup: &yes, LookupNote: "note 5",
		}), []string{"whoever sees plain DNS there, learn the name", "note 5"}, nil},
		{"the lookup is off", answers("you", protocol.TUNStatus{
			State: "running", Enabled: true, Owner: "1000", KillSwitch: true, OnFailure: "block", Block: "on", ControlLookup: new(bool),
		}), []string{"its name is not asked for"}, []string{"learn the name"}},
		{"the block is not known", answers("other", protocol.TUNStatus{State: "new", Owner: "1001", OnFailure: "new2", KillSwitch: true, Block: "new3"}),
			[]string{"does not know: new\n", "does not know: new2", "NOT KNOWN (new3)", "another user (1001)", "names none"}, []string{"Block now: off", "Block now: on"}},
		{"off", answers("none", protocol.TUNStatus{State: "stopped", OnFailure: "block", Block: "off"}),
			[]string{"TUN: stopped", "Owner: none", "does not mean that direct access works"}, []string{"NOT KNOWN", "If TUN does not work"}},
		{"not known whether it is the owner", answers("unknown", protocol.TUNStatus{State: "running", Enabled: true, Owner: "1001", Block: "on"}),
			[]string{"Whether that is you is not known", "with the limits below"}, []string{"internet is blocked"}},
	} {
		tt.t.Commands = []protocol.TUNCommand{{Name: "take", Lines: []string{"sudo x take 1"}}, {Name: "new command", Lines: []string{"y"}}}
		tt.want = append(tt.want, "not tested", "own login", "sudo x take 1", "never runs", "  new command\n")
		for system, name := range map[string]string{"linux": "Kill switch", "darwin": "Partial protection", "windows": "Block (not tested)"} {
			text := tunText(tt.t, system)
			for _, want := range tt.want {
				if !strings.Contains(text, want) {
					t.Errorf("%s, %s: %q is not in\n%s", tt.name, system, want, text)
				}
			}
			for _, not := range tt.not {
				if strings.Contains(text, not) {
					t.Errorf("%s, %s: %q is in\n%s", tt.name, system, not, text)
				}
			}
			if tt.t.Status != nil && !strings.Contains(text, name) {
				t.Errorf("%s, %s: %q is not in\n%s", tt.name, system, name, text)
			}
			if system != "linux" && strings.Contains(strings.ToLower(text), "kill switch") {
				t.Errorf("%s, %s: this is no kill switch:\n%s", tt.name, system, text)
			}
		}
	}
	for _, texts := range []map[string]string{tunLimits, tunStates, tunCommandTexts, {"": tunUsage + tunOffAsks + tunBlockOffAsks + tunOnFailureAsks + tunBeforeRoutesAsks + tunControlLookupAsks}} {
		for _, text := range texts {
			if strings.Contains(strings.ToLower(text), "kill switch") {
				t.Errorf("all systems have this text: %s", text)
			}
		}
	}
	printable(t, tunText(protocol.TUN{Service: protocol.TUNAnswers, Problem: evil, Status: &protocol.TUNStatus{
		State: evil, Block: evil, Owner: evil, Problem: evil, KillSwitch: true, OnFailure: evil, Limits: []string{evil},
	}, Commands: []protocol.TUNCommand{{Name: evil, Lines: []string{evil}}}}, "linux"))
}

func TestTUNHasNoBlock(t *testing.T) {
	certain := func(s protocol.TUNStatus) bool {
		return tunHasNoBlock(protocol.TUN{Service: protocol.TUNAnswers, Status: &s})
	}
	if !certain(protocol.TUNStatus{Enabled: true, Block: "off"}) || !certain(protocol.TUNStatus{KillSwitch: true, Block: "off"}) {
		t.Error("there is no block here")
	}
	for _, s := range []protocol.TUNStatus{
		{Enabled: true, KillSwitch: true, Block: "off"}, {Block: "on"}, {Block: "unknown"}, {Block: "new"}, {},
	} {
		if certain(s) {
			t.Errorf("this is not certain: %+v", s)
		}
	}
	if tunHasNoBlock(protocol.TUN{Service: protocol.TUNAbsent}) || tunHasNoBlock(protocol.TUN{Service: protocol.TUNAnswers}) ||
		tunHasNoBlock(protocol.TUN{Service: protocol.TUNUnknown, Status: &protocol.TUNStatus{Block: "off"}}) {
		t.Error("without an answer nothing is certain")
	}
}

// tunService stands in for the TUN service. No test may use the real one.
type tunService struct {
	mu       sync.Mutex
	response tunservice.Response
	asked    []string
}

func (s *tunService) User() (string, error) { return "1000", nil }

func (s *tunService) Dial(context.Context) (net.Conn, error) {
	client, service := net.Pipe()
	go func() {
		defer service.Close()
		line, err := bufio.NewReader(service).ReadBytes('\n')
		var r tunservice.Request
		if err != nil || json.Unmarshal(line, &r) != nil {
			return
		}
		what := r.Method
		if r.KillSwitch != nil {
			what += map[bool]string{true: " kill-switch", false: " no-kill-switch"}[*r.KillSwitch]
		}
		if r.OnFailure != nil {
			what += " " + *r.OnFailure
		}
		if r.BeforeRoutes != nil {
			what += map[bool]string{true: " before-routes", false: " no-before-routes"}[*r.BeforeRoutes]
		}
		if r.ControlLookup != nil {
			what += map[bool]string{true: " control-lookup", false: " no-control-lookup"}[*r.ControlLookup]
		}
		s.mu.Lock()
		s.asked = append(s.asked, what)
		b, err := json.Marshal(s.response)
		s.mu.Unlock()
		if err == nil {
			service.Write(append(b, '\n'))
		}
	}()
	return client, nil
}

func (s *tunService) set(status tunservice.Status, e *protocol.Error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.response = tunservice.Response{Version: tunservice.Version, Status: &status, Error: e}
}

func (s *tunService) want(t *testing.T, requests ...string) {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	if !slices.Equal(s.asked, requests) {
		t.Errorf("the service was asked for %q, want %q", s.asked, requests)
	}
	s.asked = nil
}

// The CLI only follows the layer. Its own environment does not matter.
func TestTUNIsHidden(t *testing.T) {
	c := newCLI(t)
	s := serveTUN(t, c, []string{"TAILSOCKS_TUN_PREVIEW=0"}, new(tunService))
	t.Setenv("TAILSOCKS_TUN_PREVIEW", "1")
	for _, args := range [][]string{
		{"tun", "status"}, {"tun", "status", "--json"}, {"tun", "on"}, {"tun", "off"}, {"tun", "off", "--yes"},
		{"tun", "block", "off", "--yes"}, {"tun", "on-failure", "direct"},
	} {
		c.fails(exitFailed, args, "not part of this TailSocks", "tailsocks-service off")
	}
	s.want(t)
	if strings.Contains(strings.ToLower(help), "tun ") {
		t.Error("the help has TUN")
	}
}

func serveTUN(t *testing.T, c *cli, environ []string, host *tunService) *tunService {
	t.Helper()
	s, err := server.New(server.Options{
		Root: c.o.Root, Tailscaled: layertest.Program, Version: "test", Logf: func(string, ...any) {}, Environ: environ, TUN: host,
	})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- s.Serve() }()
	t.Cleanup(func() {
		s.Close()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("Serve: %v", err)
			}
		case <-time.After(40 * time.Second):
			t.Error("the layer does not end")
		}
	})
	return host
}

func TestTUN(t *testing.T) {
	c := newCLI(t)
	// None of them starts TailSocks.
	for _, args := range [][]string{{"tun", "status"}, {"tun", "on"}, {"tun", "off"}, {"tun", "off", "--yes"}} {
		c.fails(exitNotRunning, args, "TailSocks is off")
	}
	if files, err := os.ReadDir(c.o.Root); err != nil || len(files) != 0 {
		t.Errorf("a command that must not start TailSocks made %v, %v", files, err)
	}
	s := serveTUN(t, c, []string{"TAILSOCKS_TUN_PREVIEW=1"}, new(tunService))
	on := tunservice.Status{State: "running", Enabled: true, Owner: "1000", KillSwitch: true, OnFailure: "block", Block: "on"}
	s.set(on, nil)
	for _, args := range [][]string{
		{"tun"}, {"tun", "x"}, {"tun", "block"}, {"tun", "block", "x"}, {"tun", "on-failure"}, {"tun", "on", "on"},
		{"tun", "status", "x"}, {"tun", "on", "--json"}, {"tun", "take"}, {"tun", "ssh", "on"}, {"tun", "reset"},
	} {
		c.fails(exitUsage, args, "tailsocks tun status")
	}
	s.want(t)

	c.ok([]string{"tun", "status"}, "Owner: you (1000)", "Block now: on")
	var got protocol.TUN
	if err := json.Unmarshal([]byte(c.ok([]string{"tun", "status", "--json"})), &got); err != nil || got.Status == nil || got.Status.Block != "on" {
		t.Errorf("%v: %+v", err, got)
	}
	s.want(t, "status", "status")
	c.ok([]string{"tun", "on"}, "Block now: on")
	c.ok([]string{"tun", "block", "on"})
	c.ok([]string{"tun", "on-failure", "block"})
	s.want(t, "on", "status", "settings kill-switch", "status", "settings block", "status")
	c.ok([]string{"tun", "before-routes", "refuse"})
	s.want(t, "settings no-before-routes", "status")
	c.ok([]string{"tun", "control-lookup", "off"})
	s.want(t, "settings no-control-lookup", "status")
	c.fails(exitUsage, []string{"tun", "control-lookup", "on"}, "learn the name", "real address", "--yes")
	s.want(t, "status")
	c.ok([]string{"tun", "control-lookup", "on", "--yes"})
	s.want(t, "settings control-lookup", "status")

	// Direct access needs --yes, and until then nothing is changed.
	for _, args := range [][]string{{"tun", "off"}, {"tun", "block", "off"}, {"tun", "on-failure", "direct"}, {"tun", "before-routes", "direct"}} {
		c.fails(exitUsage, args, "real address", "--yes")
	}
	s.want(t, "status", "status", "status", "status")
	c.ok([]string{"tun", "block", "off", "--yes"})
	c.ok([]string{"tun", "on-failure", "direct", "--yes"})
	c.ok([]string{"tun", "before-routes", "direct", "--yes"})
	// With it, the first thing that is asked for is "off", not the status.
	c.ok([]string{"tun", "off", "--yes"})
	s.want(t, "settings no-kill-switch", "status", "settings direct", "status", "settings before-routes", "status", "off", "status")

	// If there is certainly no block, "off" needs no --yes. The others do.
	none := on
	none.KillSwitch, none.Block = false, "off"
	s.set(none, nil)
	c.ok([]string{"tun", "off"})
	s.want(t, "status", "off", "status")
	c.fails(exitUsage, []string{"tun", "on-failure", "direct"}, "real address")
	s.want(t, "status")

	s.set(on, &protocol.Error{Code: tunservice.CodeDenied, Message: "TUN belongs to user 1001"})
	c.fails(exitFailed, []string{"tun", "off", "--yes"}, "TUN belongs to user 1001", "does not allow")
	s.want(t, "off")
}
