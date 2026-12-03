package supervisor

import (
	"context"
	"fmt"
	"io"
	"slices"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/taildrop"
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg"
)

// Why files were not sent.
const (
	becauseStopped      = taildrop.Stopped
	becauseDisconnected = taildrop.Disconnected
	becauseLoggedOut    = taildrop.LoggedOut
)

// cutSends ends the sends before the node leaves its network. A disconnect
// and a logout take the connections away at once, like the end of tailscaled.
// If a file was being sent, its connection first gets the time to close
// (taildrop's "closing", two seconds from when it was cut, never more), or
// the other device may refuse that file's name for hours. Without a send
// that was cut it does not wait. It needs i.op, so a stop that the user asks
// for meanwhile waits for it and then stops as always.
func (i *Instance) cutSends(reason taildrop.Canceled) {
	i.drop.CancelAll(reason)
	i.drop.Settle()
}

func (i *Instance) openTaildrop() *taildrop.Box {
	downloads := i.cfg.Downloads
	if downloads == nil {
		downloads = taildrop.Downloads
	}
	return taildrop.Open(taildrop.Config{
		Dir: i.cfg.Dir(i.acc.ID), ID: i.acc.ID, Name: i.acc.Name, Downloads: downloads,
		// Without i.op: it may take hours. tailscaled connects to the device
		// itself, always through the tailnet.
		Push: func(ctx context.Context, node string, size int64, name string, r io.Reader) error {
			if err := i.needRunning(); err != nil {
				return err
			}
			return i.lc.PushFile(ctx, tailcfg.StableNodeID(node), size, name, r)
		},
		NodeName: func(id string) string {
			n, _ := i.peer(id)
			return n.Name
		},
		Changed: i.cfg.OnChange,
		Logf:    i.logf,
		Open:    i.openShared,
		Walk:    i.walkShared,
		Share:   i.shareFor,
	})
}

// taildropEnv tells tailscaled (patch 03) where to write what it receives.
func (i *Instance) taildropEnv() string {
	return "TS_TAILDROP_DIR=" + taildrop.Incoming(i.cfg.Dir(i.acc.ID))
}

// taildropNotify runs for every message of the bus, because tailscaled drops
// messages if there are too many. So any one leads to a look into the folder.
func (i *Instance) taildropNotify(n ipn.Notify) {
	if n.IncomingFiles != nil {
		i.drop.Notify(n.IncomingFiles)
	}
	if n.OutgoingFiles != nil {
		i.drop.Outgoing(n.OutgoingFiles)
	}
	i.drop.Kick()
}

func (i *Instance) peer(id string) (protocol.Node, bool) {
	i.mu.Lock()
	defer i.mu.Unlock()
	n := slices.IndexFunc(i.view.Peers, func(p protocol.Node) bool { return p.ID == id })
	if n < 0 {
		return protocol.Node{}, false
	}
	return i.view.Peers[n], true
}

func taildropStatus(s ipnstate.TaildropTargetStatus) string {
	switch s {
	case ipnstate.TaildropTargetAvailable:
		return protocol.TaildropAvailable
	case ipnstate.TaildropTargetOffline:
		return protocol.TaildropOffline
	case ipnstate.TaildropTargetOwnedByOtherUser:
		return protocol.TaildropOtherUser
	case ipnstate.TaildropTargetMissingCap:
		return protocol.TaildropNotAllowed
	case ipnstate.TaildropTargetNoPeerAPI, ipnstate.TaildropTargetUnsupportedOS:
		return protocol.TaildropMissing
	case ipnstate.TaildropTargetIpnStateNotRunning, ipnstate.TaildropTargetNoNetmapAvailable:
		return protocol.TaildropNotReady
	}
	return ""
}

var noTaildrop = map[string]string{
	protocol.TaildropOffline:    "it is offline",
	protocol.TaildropOtherUser:  "it belongs to another user, and the rules of the network do not allow it",
	protocol.TaildropNotAllowed: "Taildrop is off in this network",
	protocol.TaildropMissing:    "it has no Taildrop",
	protocol.TaildropNotReady:   "the account is not connected",
}

// TaildropRefusal says why a device with status cannot receive files, or "".
func TaildropRefusal(status string) string { return noTaildrop[status] }

// SendFiles puts files into the account's queue.
func (i *Instance) SendFiles(node string, paths []string) ([]string, error) {
	if err := i.needRunning(); err != nil {
		return nil, err
	}
	if s := i.View().State; s != ipn.Running.String() {
		return nil, fmt.Errorf("%w: the account is not connected, its state is %s", ErrState, s)
	}
	p, ok := i.peer(node)
	if !ok {
		return nil, fmt.Errorf("%w: there is no such device in this network", ErrState)
	}
	if why := noTaildrop[p.Taildrop]; why != "" {
		return nil, fmt.Errorf("%w: %s cannot receive files: %s", ErrState, p.Name, why)
	}
	return i.drop.Send(node, p.Name, paths)
}

func (i *Instance) CancelSend(id string) error { return i.drop.Cancel(id) }

func (i *Instance) RetrySend(id string) error {
	if err := i.needRunning(); err != nil {
		return err
	}
	return i.drop.Retry(id)
}

// SetTaildropFolder works in any state, because only tailsocksd uses it.
func (i *Instance) SetTaildropFolder(folder string) error { return i.drop.SetFolder(folder) }

func (i *Instance) SaveReceived() { i.drop.Save() }

// TaildropHistory needs neither i.op nor tailscaled.
func (i *Instance) TaildropHistory() protocol.TaildropHistory { return i.drop.History() }
