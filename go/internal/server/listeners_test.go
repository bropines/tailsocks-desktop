package server

import (
	"net"
	"slices"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/doctor"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func TestListenerStates(t *testing.T) {
	// 20001 and 20002 are this account's proxies, and 20003 is another one's.
	a := account.Account{SocksPort: 20001, HTTPPort: 20002}
	own := []int{20001, 20002, 20003}
	found := []doctor.ListeningPort{
		{Port: 22, Process: "sshd"}, {Port: 5432},
		{Port: 20001, Process: "tailscaled"}, {Port: 20002, Process: "tailscaled"}, {Port: 20003, Process: "tailscaled"},
	}
	states := func(set account.Settings, inForce bool) (all []string) {
		a.Settings = set
		for _, p := range listenerStates(found, a, own, inForce).Ports {
			all = append(all, p.State)
			if p.Own != slices.Contains(own, int(p.Port)) {
				t.Errorf("%+v", p)
			}
		}
		return all
	}
	const open, closed, unknown = protocol.ListenerOpen, protocol.ListenerClosed, protocol.ListenerUnknown
	for _, tt := range []struct {
		what    string
		set     account.Settings
		inForce bool
		want    []string
	}{
		{"usual", account.Settings{}, true, []string{open, open, closed, closed, closed}},
		{"its own SOCKS5", account.Settings{OpenSocks: true}, true, []string{open, open, open, closed, closed}},
		{"strict", account.Settings{Strict: true}, true, []string{closed, closed, closed, closed, closed}},
		// UDP is another port, and the proxy of another account stays closed.
		{"strict with exceptions", account.Settings{Strict: true, OpenHTTP: true, OpenPorts: "udp:22,5432,20003"}, true,
			[]string{closed, open, closed, open, closed}},
		{"not in force", account.Settings{Strict: true}, false, []string{unknown, unknown, unknown, unknown, unknown}},
		{"cannot be read", account.Settings{Strict: true, OpenPorts: "x"}, true, []string{unknown, unknown, unknown, unknown, unknown}},
	} {
		if got := states(tt.set, tt.inForce); !slices.Equal(got, tt.want) {
			t.Errorf("%s: %v, want %v", tt.what, got, tt.want)
		}
	}

	many := make([]doctor.ListeningPort, listenersMost+3)
	if r := listenerStates(many, a, nil, true); len(r.Ports) != listenersMost || r.More != 3 {
		t.Errorf("%d ports and %d more", len(r.Ports), r.More)
	}
	if r := listenerStates(nil, a, nil, true); r.Ports == nil || r.More != 0 {
		t.Errorf("without ports: %+v", r)
	}
}

func TestListeners(t *testing.T) {
	root := tempRoot(t)
	start(t, root)
	c := connect(t, root)
	a := c.add("one", "")
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := uint16(ln.Addr().(*net.TCPAddr).Port)
	state := func() string {
		t.Helper()
		var r protocol.Listeners
		c.must(protocol.MethodAccountListeners, protocol.AccountParams{ID: a.ID}, &r)
		at := slices.IndexFunc(r.Ports, func(p protocol.ListenerPort) bool { return p.Port == port })
		if at < 0 || r.Ports[at].Own {
			t.Fatalf("the port %d is missing, or not its own: %+v", port, r.Ports)
		}
		return r.Ports[at].State
	}
	if got := state(); got != protocol.ListenerOpen {
		t.Errorf("normally it is %s", got)
	}
	yes := true
	c.must(protocol.MethodAccountSettings, protocol.SettingsParams{ID: a.ID, Strict: &yes}, nil)
	if got := state(); got != protocol.ListenerClosed {
		t.Errorf("in strict mode it is %s", got)
	}
	c.wantCode(protocol.CodeNotFound, protocol.MethodAccountListeners, protocol.AccountParams{ID: "none"})
}
