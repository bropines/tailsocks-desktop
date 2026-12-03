package supervisor

import (
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/types/key"
)

func TestLive(t *testing.T) {
	f := newFakeAPI(t)
	f.status.Self = &ipnstate.PeerStatus{Relay: "fra"}
	f.status.Peer = map[key.NodePublic]*ipnstate.PeerStatus{}
	for _, p := range []*ipnstate.PeerStatus{
		{Relay: "fra"},                          // quiet
		{Relay: "fra", RxBytes: 1, TxBytes: 10}, // idle, but its bytes count
		{Relay: "fra", Active: true, RxBytes: 100},
		{Active: true, CurAddr: "192.0.2.1:1", TxBytes: 1000},
		{Active: true, CurAddr: "192.0.2.2:1"},
		{Active: true, PeerRelay: "192.0.2.3:1:vni:5"},
		{Active: true},
	} {
		f.status.Peer[key.NewNode().Public()] = p
	}
	l := f.i.Live(t.Context(), true)
	want := protocol.LiveNetwork{Relay: "fra", Direct: 2, Relayed: 1, PeerRelay: 1, Unknown: 1, Rx: 101, Tx: 1010}
	if l.Network == nil || *l.Network != want || l.Problem != "" {
		t.Errorf("got %+v, %q, want %+v", l.Network, l.Problem, want)
	}
	if !l.Wanted || l.Process != protocol.ProcessRunning || l.State != "Running" || l.At == 0 || l.Started != 0 {
		t.Errorf("got %+v", l)
	}

	// tailscaled is not connected any more, and the view does not know it yet.
	f.mu.Lock()
	f.status.BackendState = "NeedsLogin"
	f.mu.Unlock()
	if l := f.i.Live(t.Context(), true); l.Network != nil || l.Problem == "" {
		t.Errorf("not connected any more: %+v", l)
	}
	// Without a connection there is nothing to ask for.
	before := f.statuses.Load()
	f.i.update(func(v *protocol.Account) { v.State = "Stopped" })
	if l := f.i.Live(t.Context(), false); l.Network != nil || l.Problem != "" || l.Wanted || l.State != "Stopped" {
		t.Errorf("not connected: %+v", l)
	}
	if f.statuses.Load() != before {
		t.Error("tailscaled was asked without a connection")
	}
}
