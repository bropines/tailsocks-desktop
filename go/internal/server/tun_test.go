package server

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/integ"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/tunservice"
)

// fakeTUN is the service at the other end of a pipe in memory. No test here
// may use the real one.
type fakeTUN struct {
	// answer returns the line for a request, or "" to hang up. It may wait.
	answer  func(r tunservice.Request) string
	dialErr error
	user    string
	userErr error

	mu    sync.Mutex
	dials int
	users int
	asked []tunservice.Request
}

func (f *fakeTUN) Dial(context.Context) (net.Conn, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.dials++
	if f.dialErr != nil {
		return nil, f.dialErr
	}
	client, service := net.Pipe()
	go func() {
		defer service.Close()
		line, err := bufio.NewReader(service).ReadBytes('\n')
		var r tunservice.Request
		if err != nil || json.Unmarshal(line, &r) != nil {
			return
		}
		f.mu.Lock()
		f.asked = append(f.asked, r)
		f.mu.Unlock()
		if text := f.answer(r); text != "" {
			io.WriteString(service, text+"\n")
		}
	}()
	return client, nil
}

func (f *fakeTUN) User() (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.users++
	return f.user, f.userErr
}

func (f *fakeTUN) methods() (m []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, r := range f.asked {
		m = append(m, r.Method)
	}
	return m
}

func says(r tunservice.Response) string {
	if r.Version == 0 {
		r.Version = tunservice.Version
	}
	b, err := json.Marshal(r)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func working() *tunservice.Status {
	return &tunservice.Status{State: "running", Enabled: true, Owner: "1000", OnFailure: "block", Block: "off"}
}

// startTUN starts a layer without accounts, so any file will do as tailscaled.
// environ must not be nil: that would be the one of this process.
func startTUN(t *testing.T, host TUNHost, environ []string) (*conn, protocol.HelloResult) {
	integ.Need(t)
	t.Helper()
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	l := &layer{done: make(chan error, 1), log: new(logBuf)}
	l.s, err = New(Options{Root: root, Tailscaled: program, Version: "test", Logf: l.log.logf, Environ: environ, TUN: host})
	if err != nil {
		t.Fatal(err)
	}
	go func() { l.done <- l.s.Serve() }()
	t.Cleanup(func() { l.close(t) })
	c := open(t, root)
	var h protocol.HelloResult
	c.must(protocol.MethodHello, protocol.HelloParams{Protocol: protocol.Version, Client: "test", Events: true}, &h)
	return c, h
}

// With TAILSOCKS_TUN_PREVIEW=0 the layer never connects to the TUN service,
// whatever a client asks for, and says that it cannot.
func TestTUNGate(t *testing.T) {
	yes, block := true, "block"
	calls := []struct {
		method string
		params any
	}{
		{protocol.MethodTUNStatus, empty{}},
		{protocol.MethodTUNOn, empty{}},
		{protocol.MethodTUNOff, empty{}},
		{protocol.MethodTUNSettings, protocol.TUNSettingsParams{KillSwitch: &yes}},
		{protocol.MethodTUNSettings, protocol.TUNSettingsParams{OnFailure: &block}},
	}
	for _, environ := range [][]string{
		{"TAILSOCKS_TUN_PREVIEW=0"},
		{"TAILSOCKS_TUN_PREVIEW=1", "TAILSOCKS_TUN_PREVIEW=0"}, // the last one counts
	} {
		f := &fakeTUN{user: "1000", answer: func(tunservice.Request) string { return says(tunservice.Response{Status: working()}) }}
		c, hello := startTUN(t, f, environ)
		if slices.Contains(hello.Capabilities, protocol.CapabilityTUN) {
			t.Errorf("%q: the layer can %q", environ, hello.Capabilities)
		}
		for _, call := range calls {
			c.wantCode(protocol.CodeState, call.method, call.params)
		}
		f.mu.Lock()
		if f.dials != 0 || f.users != 0 {
			t.Errorf("%q: the layer connected %d times and looked for its user %d times", environ, f.dials, f.users)
		}
		f.mu.Unlock()
		if newTUN(nil, environ) != nil {
			t.Errorf("%q: there is something that could connect", environ)
		}
	}

	// CONTROL: without the override, each of the same calls connects once,
	// and nothing connects before the first one: the layer never asks by
	// itself, the app decides when.
	for _, environ := range [][]string{
		{},
		{"TAILSOCKS_TUN_PREVIEW"},
		{"TAILSOCKS_TUN_PREVIEW="},
		{"TAILSOCKS_TUN_PREVIEW=1"},
		{"TAILSOCKS_TUN_PREVIEW= 0"},
		{"TAILSOCKS_TUN_PREVIEWS=0", "TAILSOCKS_TUN=0"},
		{"TAILSOCKS_TUN_PREVIEW=0", "TAILSOCKS_TUN_PREVIEW=1"},
	} {
		f := &fakeTUN{user: "1000", answer: func(tunservice.Request) string { return says(tunservice.Response{Status: working()}) }}
		c, hello := startTUN(t, f, environ)
		if !slices.Contains(hello.Capabilities, protocol.CapabilityTUN) || f.methods() != nil {
			t.Errorf("%q: the layer can %q and has already asked %q", environ, hello.Capabilities, f.methods())
		}
		for n, call := range calls {
			c.must(call.method, call.params, nil)
			f.mu.Lock()
			if f.dials != n+1 {
				t.Errorf("%q, %s: %d connections, want %d", environ, call.method, f.dials, n+1)
			}
			f.mu.Unlock()
		}
		if got := f.methods(); !slices.Equal(got, []string{"status", "on", "off", "settings", "settings"}) {
			t.Errorf("%q: the service was asked for %q", environ, got)
		}
	}
}

// Everything that the service says arrives, and each call asks it anew.
func TestTUNStatus(t *testing.T) {
	full := tunservice.Status{
		WarningCode: tunservice.WarningExitLost, BlockCode: tunservice.BlockOtherProgram,
		BeforeRoutes: new(bool), ControlLookup: new(bool), LookupNote: "lookup note", LookupAfter: "2026-12-01T10:00:00Z",
		State: "a new state", Enabled: true, Owner: "1000", OwnerNote: "note", Problem: "problem", Warning: "warning", SSH: true,
		KillSwitch: true, OnFailure: "a new one", Block: "unknown", BlockLAN: true, BlockNote: "block note", Limits: []string{"noticed_late", "a_new_limit"},
		Hev: &tunservice.HevStatus{Enabled: true, Account: "a1", Name: "Home", Port: 1080, State: "running", Guard: "on"},
	}
	var mu sync.Mutex
	status := full
	f := &fakeTUN{user: "1000", answer: func(tunservice.Request) string {
		mu.Lock()
		defer mu.Unlock()
		return says(tunservice.Response{Status: &status})
	}}
	c, _ := startTUN(t, f, []string{"TAILSOCKS_TUN_PREVIEW=1"})
	var got protocol.TUN
	c.must(protocol.MethodTUNStatus, empty{}, &got)
	if got.Service != protocol.TUNAnswers || got.Problem != "" || got.You != "1000" || got.Owner != protocol.TUNOwnerYou || got.Status == nil {
		t.Fatalf("the status: %+v", got)
	}
	if !reflect.DeepEqual(tunservice.Status(*got.Status), full) {
		t.Errorf("got  %+v\nwant %+v", *got.Status, full)
	}
	if !reflect.DeepEqual(got.Commands, tunCommands(runtime.GOOS, "1000")) {
		t.Errorf("the commands: %+v", got.Commands)
	}
	// No field of the two was forgotten above: all have a value.
	for i, v := 0, reflect.ValueOf(full); i < v.NumField(); i++ {
		if v.Field(i).IsZero() {
			t.Errorf("the test has no value for %s", v.Type().Field(i).Name)
		}
	}

	mu.Lock()
	status = tunservice.Status{State: "stopped", OnFailure: "block", Block: "off"}
	mu.Unlock()
	got = protocol.TUN{}
	c.must(protocol.MethodTUNStatus, empty{}, &got)
	if got.Status == nil || got.Status.State != "stopped" || got.Owner != protocol.TUNOwnerNone {
		t.Errorf("the new status: %+v", got)
	}
}

func TestTUNOwner(t *testing.T) {
	for _, tt := range []struct{ owner, you, want string }{
		{"", "", "none"}, {"", "1000", "none"}, {"1000", "1000", "you"},
		{"1000", "100", "other"}, {"100", "1000", "other"}, {"1000", "", "unknown"},
	} {
		if got := tunOwner(tt.owner, tt.you); got != tt.want {
			t.Errorf("owner %q, you %q: %q, want %q", tt.owner, tt.you, got, tt.want)
		}
	}
	// Without its own user the layer does not say that it is not the owner.
	f := &fakeTUN{userErr: errors.New("no"), answer: func(tunservice.Request) string { return says(tunservice.Response{Status: working()}) }}
	if got := (&tun{f}).status(t.Context(), time.Minute); got.Owner != protocol.TUNOwnerUnknown || got.You != "" || got.Status == nil {
		t.Errorf("the status: %+v", got)
	}
}

// Whatever goes wrong is "absent" only if nothing is there, else "unknown",
// and never a state. For a change the code says whether it may have been done.
func TestTUNProblems(t *testing.T) {
	answer := func(text string) func(tunservice.Request) string {
		return func(tunservice.Request) string { return text }
	}
	refused := func(code string) string {
		return says(tunservice.Response{Error: &protocol.Error{Code: code, Message: "its words"}})
	}
	ended := make(chan struct{})
	defer close(ended)
	for _, tt := range []struct {
		name          string
		f             *fakeTUN
		service, code string
		text          string
		onlyStatus    bool // a change works
	}{
		{"no socket", &fakeTUN{dialErr: &net.OpError{Op: "dial", Err: fs.ErrNotExist}}, "absent", "tun_absent", "does not run", false},
		{"refused connection", &fakeTUN{dialErr: errors.New("connection refused")}, "unknown", "tun_no_connection", "connection refused", false},
		{"no rights", &fakeTUN{dialErr: fs.ErrPermission}, "unknown", "tun_no_connection", "permission", false},
		{"hangs up", &fakeTUN{answer: answer("")}, "unknown", "tun_unclear", "no answer", false},
		{"not JSON", &fakeTUN{answer: answer("hello")}, "unknown", "tun_unclear", "no answer", false},
		{"hangs", &fakeTUN{answer: func(tunservice.Request) string { <-ended; return "" }}, "unknown", "tun_unclear", "in time", false},
		{"another version", &fakeTUN{answer: answer(says(tunservice.Response{Version: 99, Status: working()}))}, "unknown", "tun_unclear", "update both", false},
		{"another version refuses", &fakeTUN{answer: answer(`{"version":99,"error":{"code":"protocol_mismatch","message":"its words"}}`)}, "unknown", "tun_protocol_mismatch", "its words", false},
		{"busy", &fakeTUN{answer: answer(refused(tunservice.CodeBusy))}, "unknown", "tun_busy", "its words", false},
		{"not allowed", &fakeTUN{answer: answer(refused(tunservice.CodeDenied))}, "unknown", "tun_not_allowed", "its words", false},
		{"a new code", &fakeTUN{answer: answer(refused("new"))}, "unknown", "tun_new", "its words", false},
		{"no status", &fakeTUN{answer: answer(says(tunservice.Response{}))}, "unknown", "", "what its state is", true},
		{"an empty status", &fakeTUN{answer: answer(`{"version":1,"status":{}}`)}, "unknown", "", "what its state is", true},
		{"no block", &fakeTUN{answer: answer(`{"version":1,"status":{"state":"stopped"}}`)}, "unknown", "", "what its state is", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			limit := time.Minute
			if tt.name == "hangs" {
				limit = 50 * time.Millisecond
			}
			x := &tun{tt.f}
			got := x.status(t.Context(), limit)
			if got.Service != tt.service || got.Status != nil || got.Owner != "" || !strings.Contains(got.Problem, tt.text) {
				t.Errorf("the status: %+v", got)
			}
			for _, method := range []string{tunservice.MethodOn, tunservice.MethodOff} {
				_, e := x.call(t.Context(), limit, tunservice.Request{Method: method})
				switch {
				case tt.onlyStatus && e != nil:
					t.Errorf("%s: %+v", method, e)
				case !tt.onlyStatus && (e == nil || e.Code != tt.code || !strings.Contains(e.Message, tt.text)):
					t.Errorf("%s: %+v, want the code %s and %q", method, e, tt.code, tt.text)
				}
			}
		})
	}
}

// Off goes to the service at once, with nothing before it, while another
// request hangs. Its errors arrive, and the fields of all requests are right.
func TestTUNOff(t *testing.T) {
	ended, hanging := make(chan struct{}), make(chan struct{}, 2)
	f := &fakeTUN{answer: func(r tunservice.Request) string {
		switch r.Method {
		case tunservice.MethodOff:
			return says(tunservice.Response{Error: &protocol.Error{Code: protocol.CodeFailed, Message: "that could not be saved"}})
		case tunservice.MethodOn, tunservice.MethodSettings:
			hanging <- struct{}{}
			<-ended
		}
		return says(tunservice.Response{Status: working()})
	}}
	x := &tun{f}
	var wg sync.WaitGroup
	no := false
	for _, r := range []tunservice.Request{{Method: tunservice.MethodOn}, {Method: tunservice.MethodSettings, KillSwitch: &no}} {
		wg.Go(func() {
			if _, err := x.change(t.Context(), r); err != nil {
				t.Errorf("%s: %v", r.Method, err)
			}
		})
	}
	for range 2 {
		select {
		case <-hanging:
		case <-time.After(10 * time.Second):
			t.Error("a request did not arrive")
		}
	}
	_, err := x.change(t.Context(), tunservice.Request{Method: tunservice.MethodOff})
	var e *protocol.Error
	if !errors.As(err, &e) || e.Code != "tun_failed" || e.Message != "that could not be saved" {
		t.Errorf("off: %v", err)
	}
	close(ended)
	wg.Wait()
	asked := f.methods()
	if len(asked) != 3 || asked[2] != tunservice.MethodOff {
		t.Errorf("the service was asked for %q", asked)
	}
}

func TestTUNSettings(t *testing.T) {
	f := &fakeTUN{answer: func(tunservice.Request) string { return says(tunservice.Response{Status: working()}) }}
	c, _ := startTUN(t, f, []string{"TAILSOCKS_TUN_PREVIEW=1"})
	c.wantCode(protocol.CodeBadRequest, protocol.MethodTUNSettings, empty{})
	c.wantCode(protocol.CodeBadRequest, protocol.MethodTUNSettings, map[string]any{"lan": true})
	c.wantCode(protocol.CodeBadRequest, protocol.MethodTUNOn, map[string]any{"kill_switch": false})
	if f.methods() != nil {
		t.Errorf("the service was asked for %q", f.methods())
	}
	no, direct := false, "direct"
	c.must(protocol.MethodTUNSettings, protocol.TUNSettingsParams{KillSwitch: &no}, nil)
	c.must(protocol.MethodTUNSettings, protocol.TUNSettingsParams{OnFailure: &direct}, nil)
	c.must(protocol.MethodTUNSettings, protocol.TUNSettingsParams{BeforeRoutes: &no}, nil)
	c.must(protocol.MethodTUNSettings, protocol.TUNSettingsParams{ControlLookup: &no}, nil)
	f.mu.Lock()
	defer f.mu.Unlock()
	want := []tunservice.Request{
		{Version: 1, Method: "settings", KillSwitch: &no},
		{Version: 1, Method: "settings", OnFailure: &direct},
		{Version: 1, Method: "settings", BeforeRoutes: &no},
		{Version: 1, Method: "settings", ControlLookup: &no},
	}
	if !reflect.DeepEqual(f.asked, want) {
		t.Errorf("got %+v", f.asked)
	}
}

// The commands must fit what the service really uses. What is only known on
// its own system is compared in tun_darwin_test.go and tun_windows_test.go.
func TestTUNCommands(t *testing.T) {
	lines := func(system, you, name string) string {
		for _, c := range tunCommands(system, you) {
			if c.Name == name {
				return strings.Join(c.Lines, "\n")
			}
		}
		return ""
	}
	if got := lines("linux", "1000", protocol.TUNLastWay); got != tunservice.LastWay {
		t.Errorf("the last way is %q, the service says %q", got, tunservice.LastWay)
	}
	unit, err := os.ReadFile("../../../packaging/linux/tailsocks-tun.service")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(unit), "ExecStart=/usr/lib/tailsocks/tailsocks-service run\n") {
		t.Error("the unit starts another program than the one in the commands")
	}
	// tailscaled ends with the service; hev escapes it in its own scope
	// (tunservice.hevScope), so KillMode=process is not needed for it.
	if !strings.Contains(string(unit), "\nKillMode=control-group\n") || !strings.Contains(string(unit), "systemd-run --scope") {
		t.Error("the unit must end tailscaled with the service and say why hev outlives it")
	}
	for system, want := range map[string]string{
		"linux":   "sudo /usr/lib/tailsocks/tailsocks-service",
		"darwin":  "sudo /Library/PrivilegedHelperTools/TailSocks/tailsocks-service",
		"windows": `"C:\Program Files\TailSocks\tailsocks-service.exe"`,
	} {
		for name, end := range map[string]string{protocol.TUNTake: " take 42", protocol.TUNSSHOn: " ssh on", protocol.TUNSSHOff: " ssh off"} {
			full := want + end
			if system == "windows" && name != protocol.TUNTake {
				full = "" // there is no SSH server
			}
			if got := lines(system, "42", name); got != full {
				t.Errorf("%s, %s: %q, want %q", system, name, got, full)
			}
		}
		// The service must be stopped first, or reset refuses.
		reset := strings.Split(lines(system, "", protocol.TUNReset), "\n")
		if len(reset) != 2 || reset[1] != want+" reset" {
			t.Errorf("%s: reset is %q", system, reset)
		}
		if got := lines(system, "", protocol.TUNTake); got != "" {
			t.Errorf("%s: a take without a user: %q", system, got)
		}
		if lines(system, "", protocol.TUNInstall) == "" {
			t.Errorf("%s: no install", system)
		}
	}
	// The first start can already fail before the service has its own log.
	if got := lines("windows", "", protocol.TUNInstall); !strings.Contains(got, "\"C:\\Program Files\\TailSocks\\tailsocks-service.exe\" event-source add\nsc.exe start ") {
		t.Errorf("Windows does not know the event source before the first start:\n%s", got)
	}
	// They run in the package's tun folder: on Windows package.sh puts the
	// programs and wintun.dll in tun\bin (PC run: "copy wintun.dll" found
	// nothing), elsewhere in tun itself.
	pkg, err := os.ReadFile("../../../scripts/package.sh")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{
		`[ "$GOOS" != windows ] || tunbin="$tun/bin"`,
		`[ -z "$hev" ] || [ "$GOOS" != windows ] || cp "$from/wintun.dll" "$tunbin/"`,
		`[ -z "$hev" ] || cp "$from/$hev$ext" "$tunbin/"`,
		`cp "$from/tailscaled$ext" "$tunbin/"`,
	} {
		if !strings.Contains(string(pkg), line) {
			t.Errorf("package.sh no longer has %s: check the install commands", line)
		}
	}
	win := lines("windows", "", protocol.TUNInstall)
	for _, copied := range []string{`copy bin\*.exe "`, `copy bin\wintun.dll "`} {
		if !strings.Contains(win, copied) {
			t.Errorf("Windows: no %s in\n%s", copied, win)
		}
	}
	for _, system := range []string{"linux", "darwin"} {
		if got := lines(system, "", protocol.TUNInstall); !strings.Contains(got, " tailscaled tailsocks-service ") || !strings.Contains(got, " hev-socks5-tunnel ") {
			t.Errorf("%s: the install does not copy the programs of the tun folder:\n%s", system, got)
		}
	}
	if got := fmt.Sprint(tunCommands("plan9", "42")); got != "[]" {
		t.Errorf("an unknown system has commands: %s", got)
	}
}

// installedTUN also says whether the service is installed.
type installedTUN struct {
	*fakeTUN
	yes   bool
	err   error
	asked int
}

func (i *installedTUN) Installed() (bool, error) {
	i.asked++
	return i.yes, i.err
}

// A service that does not answer may still be installed, such as a stopped
// one, and the app must then not hide TUN. What cannot be found out is not
// known, never "not installed".
func TestTUNInstalled(t *testing.T) {
	absent := func() *fakeTUN { return &fakeTUN{dialErr: &net.OpError{Op: "dial", Err: fs.ErrNotExist}} }
	refused := func() *fakeTUN { return &fakeTUN{dialErr: errors.New("connection refused")} }
	yes, no := true, false
	for _, tt := range []struct {
		name string
		host TUNHost
		want *bool
	}{
		{"stopped", &installedTUN{fakeTUN: absent(), yes: true}, &yes},
		{"not installed", &installedTUN{fakeTUN: absent()}, &no},
		{"cannot be found out", &installedTUN{fakeTUN: absent(), err: fs.ErrPermission}, nil},
		{"refuses", &installedTUN{fakeTUN: refused(), yes: true}, &yes},
		{"a host that cannot tell", absent(), nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := (&tun{tt.host}).status(t.Context(), time.Minute)
			if (got.Installed == nil) != (tt.want == nil) || got.Installed != nil && *got.Installed != *tt.want {
				t.Errorf("installed: %v, want %v", got.Installed, tt.want)
			}
		})
	}

	// One that answers is installed, and nothing else is asked.
	i := &installedTUN{fakeTUN: &fakeTUN{user: "1000", answer: func(tunservice.Request) string { return says(tunservice.Response{Status: working()}) }}}
	got := (&tun{i}).status(t.Context(), time.Minute)
	if got.Service != protocol.TUNAnswers || got.Installed != nil || i.asked != 0 {
		t.Errorf("%+v, asked %d times", got, i.asked)
	}
}

// tun.hev_on needs an account of this layer and asks the service nothing
// without one; tun.hev_off is the service's hev-off.
func TestTUNHev(t *testing.T) {
	f := &fakeTUN{user: "1000", answer: func(tunservice.Request) string { return says(tunservice.Response{Status: working()}) }}
	c, _ := startTUN(t, f, []string{"TAILSOCKS_TUN_PREVIEW=1"})
	err := c.call(protocol.MethodTUNHevOn, protocol.TUNHevParams{ID: "0123456789ab"}, nil)
	if e, ok := err.(*protocol.Error); !ok || e.Code != protocol.CodeNotFound {
		t.Fatalf("an unknown account: %v", err)
	}
	if got := f.methods(); got != nil {
		t.Fatalf("the service was asked %q", got)
	}
	c.must(protocol.MethodTUNHevOff, empty{}, nil)
	if got := f.methods(); !slices.Equal(got, []string{tunservice.MethodHevOff}) {
		t.Fatalf("the service was asked %q", got)
	}
}
