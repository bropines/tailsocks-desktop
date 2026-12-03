package supervisor

import (
	"context"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
)

const liveTimeout = 5 * time.Second

// Live is like the live diagnosis of Android (core/Diagnostics.kt at
// c2224f4b). wanted is what is recorded. It does not wait for other
// operations.
//
// Android also counts the connections to relays. tailscaled only tells that
// number to all watchers of its bus together, every 2 seconds, and here each
// of these messages would make refreshLoop read all devices again. Instead
// there is the chosen relay, and Health warns if there is no connection to it.
func (i *Instance) Live(ctx context.Context, wanted bool) protocol.Live {
	v := i.View()
	l := protocol.Live{At: time.Now().Unix(), Wanted: wanted, Process: v.Process, State: v.State}
	i.mu.Lock()
	id := i.id
	i.mu.Unlock()
	if id.PID != 0 {
		if started, err := id.StartedAt(); err == nil {
			l.Started = started.Unix()
		}
	}
	if v.Process != protocol.ProcessRunning || v.State != ipn.Running.String() {
		return l
	}
	ctx, cancel := context.WithTimeout(ctx, liveTimeout)
	defer cancel()
	st, err := i.lc.Status(ctx)
	if err == nil {
		err = connected(st)
	}
	if err != nil {
		l.Problem = err.Error()
		return l
	}
	l.Network = liveNetwork(st)
	l.Network.RelayName = i.relayName(ctx, l.Network.Relay)
	return l
}

func liveNetwork(st *ipnstate.Status) *protocol.LiveNetwork {
	n := &protocol.LiveNetwork{}
	if st.Self != nil {
		n.Relay = st.Self.Relay
	}
	for _, d := range traffic(st).Devices {
		n.Rx, n.Tx = n.Rx+d.Rx, n.Tx+d.Tx
		switch d.Path {
		case protocol.PathIdle:
		case protocol.PathDirect:
			n.Direct++
		case protocol.PathRelay:
			n.Relayed++
		case protocol.PathPeerRelay:
			n.PeerRelay++
		default:
			n.Unknown++
		}
	}
	return n
}
