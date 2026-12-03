package supervisor

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/remote"
	"tailscale.com/client/local"
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
)

// Managing other devices, see the package remote. Its requests take seconds
// and change nothing here, so they do not hold the lock for operations. A
// logout or a restart meanwhile is found by the second check.

// remoteTailnet is the way through this account, as it was when the request
// began: the same process and the same identity. After a logout or a login as
// somebody else the same address or ID can be another device's.
type remoteTailnet struct {
	i   *Instance
	pid int
	id  remote.Identity
}

// remoteIdentity needs a connected account. If tailscaled does not tell who
// this computer is, nobody is asked anything.
func (i *Instance) remoteIdentity(ctx context.Context) (id remote.Identity, err error) {
	if err := i.needRunning(); err != nil {
		return id, remote.Refuse(protocol.RemoteNotConnected, err.Error())
	}
	st, err := i.lc.StatusWithoutPeers(ctx)
	if err == nil {
		err = connected(st)
	}
	if err == nil && (st.Self == nil || st.Self.ID == "") {
		err = errors.New("tailscaled does not say which device this computer is")
	}
	if err != nil {
		return id, remote.Refuse(protocol.RemoteNotConnected, err.Error())
	}
	prefs, err := i.lc.GetPrefs(ctx)
	if err != nil {
		return id, remote.Refuse(protocol.RemoteNotConnected, err.Error())
	}
	return remote.Identity{Self: string(st.Self.ID), Control: prefs.ControlURL}, nil
}

// remoteTailnet also deletes the pairings of any other identity.
func (i *Instance) remoteTailnet(ctx context.Context) (*remoteTailnet, error) {
	pid := i.View().PID
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	id, err := i.remoteIdentity(ctx)
	if err != nil {
		return nil, err
	}
	i.keepPairings(id)
	return &remoteTailnet{i, pid, id}, nil
}

// Check never uses an earlier answer. The last question is whose the address
// is, because that is what a request depends on.
func (n *remoteTailnet) Check(ctx context.Context, node string) (addr netip.Addr, err error) {
	v := n.i.View()
	if v.Process != protocol.ProcessRunning || v.PID != n.pid {
		return addr, remote.Refuse(protocol.RemoteNotConnected, "the account was restarted or stopped")
	}
	id, err := n.i.remoteIdentity(ctx)
	if err != nil {
		return addr, err
	}
	if id != n.id {
		return addr, remote.Refuse(protocol.RemoteNotConnected, "the account has logged in again")
	}
	for _, p := range v.Peers {
		if p.ID != node {
			continue
		}
		for _, text := range p.IPs {
			if ip, err := netip.ParseAddr(text); err == nil && (!addr.IsValid() || ip.Is4() && !addr.Is4()) {
				addr = ip
			}
		}
	}
	if !addr.IsValid() {
		return addr, remote.Refuse(protocol.RemoteNoPeer, "")
	}
	who, err := n.i.lc.WhoIs(ctx, addr.String())
	switch {
	case errors.Is(err, local.ErrPeerNotFound):
		return netip.Addr{}, remote.Refuse(protocol.RemoteMoved, "")
	case err != nil:
		return netip.Addr{}, remote.Refuse(protocol.RemoteNotConnected, err.Error())
	case who.Node == nil || string(who.Node.StableID) != node:
		return netip.Addr{}, remote.Refuse(protocol.RemoteMoved, "")
	}
	return addr, nil
}

// Dial uses the account's own HTTP proxy. It would connect directly to an
// address that is not the tailnet's, so it needs Check before and after it.
func (n *remoteTailnet) Dial(ctx context.Context, addr netip.AddrPort) (net.Conn, error) {
	auth, err := n.i.webAuth()
	if err != nil {
		return nil, remote.Refuse(protocol.RemoteNotConnected, err.Error())
	}
	proxy, err := n.i.webAddr()
	if err != nil {
		return nil, remote.Refuse(protocol.RemoteNotConnected, err.Error())
	}
	conn, err := webTunnel(ctx, proxy, auth, addr.String())
	var known webError
	if errors.As(err, &known) {
		switch known.result {
		case protocol.WebRefused:
			return nil, remote.Refuse(protocol.RemoteClosed, "")
		case protocol.WebNotHTTP:
			return nil, remote.Refuse(protocol.RemoteNotTailSocks, "")
		}
		return nil, remote.Refuse(protocol.RemoteUnreachable, known.text)
	}
	return conn, err
}

func (i *Instance) remoteClient(tailnet *remoteTailnet) *remote.Client {
	return &remote.Client{Tailnet: tailnet, Port: i.cfg.RemotePort}
}

// keepPairings deletes the pairings of any other identity.
func (i *Instance) keepPairings(id remote.Identity) {
	if i.pairings.Count() == 0 {
		return
	}
	deleted, err := i.pairings.Keep(id)
	i.pairingsDeleted(deleted > 0, err)
}

// clearPairings is for a logout.
func (i *Instance) clearPairings() {
	if i.pairings.Count() > 0 {
		err := i.pairings.Clear()
		i.pairingsDeleted(err == nil, err)
	}
}

// pairingsDeleted says what has happened. The devices were not told: they list
// this computer until somebody removes it there.
func (i *Instance) pairingsDeleted(some bool, err error) {
	if some {
		i.logf("the pairings with managed devices were deleted: the account is another device now, or is logged out")
		i.cfg.OnChange()
	}
	if err != nil {
		i.logf("pairings with managed devices: %v", err)
	}
}

// pairingsFollow deletes the pairings when the status says that the account
// has logged out, or is another device now. Also others may have done that,
// such as the admin of the tailnet. It is asked again with each new status, so
// what could not be deleted is tried again.
func (i *Instance) pairingsFollow(ctx context.Context, st *ipnstate.Status) {
	if i.pairings.Count() == 0 {
		return
	}
	switch {
	case !st.HaveNodeKey && st.BackendState == ipn.NeedsLogin.String():
		i.clearPairings()
	case st.HaveNodeKey && connected(st) == nil:
		ctx, cancel := context.WithTimeout(ctx, callTimeout)
		defer cancel()
		if id, err := i.remoteIdentity(ctx); err == nil { // not st: it may be old
			i.keepPairings(id)
		}
	}
}

// RemoteList asks no device, so it also works without a connection.
func (i *Instance) RemoteList() protocol.RemoteList { return i.pairings.List() }

// RemoteProbe needs no pairing, and sends nothing about this computer.
func (i *Instance) RemoteProbe(ctx context.Context, node string) protocol.RemoteProbe {
	tailnet, err := i.remoteTailnet(ctx)
	if err != nil {
		return protocol.RemoteProbe{Refused: remote.AsRefusal(err)}
	}
	p, err := i.remoteClient(tailnet).Probe(ctx, node)
	if err != nil {
		return protocol.RemoteProbe{Refused: remote.AsRefusal(err)}
	}
	return p
}

// RemotePair replaces an earlier pairing, as the device does.
func (i *Instance) RemotePair(ctx context.Context, p protocol.RemotePairParams) protocol.RemotePair {
	tailnet, err := i.remoteTailnet(ctx)
	if err != nil {
		return protocol.RemotePair{Refused: remote.AsRefusal(err)}
	}
	client := i.remoteClient(tailnet)
	paired, attempts, err := client.Pair(ctx, p.Node, p.Code)
	if err != nil {
		return protocol.RemotePair{Refused: remote.AsRefusal(err), AttemptsLeft: attempts}
	}
	r := remote.Record{
		RemoteDevice: protocol.RemoteDevice{Node: p.Node, Name: paired.Name, Class: paired.Class, Since: time.Now().Unix()},
		Identity:     tailnet.id, Token: paired.Token,
	}
	if paired.Left >= 0 {
		r.Until = r.Since + paired.Left
	}
	// It has the token, so it only leaves this function with it.
	if err := i.pairings.Put(r); err != nil {
		return protocol.RemotePair{Refused: i.giveBack(ctx, client, r, err)}
	}
	// A logout meanwhile had nothing to delete yet.
	if now, err := i.remoteTailnet(ctx); err != nil || now.id != tailnet.id {
		why := errors.New("the account was logged out, stopped or restarted meanwhile")
		return protocol.RemotePair{Refused: i.giveBack(ctx, client, r, why)}
	}
	i.cfg.OnChange()
	return protocol.RemotePair{Device: &r.RemoteDevice}
}

// giveBack ends a pairing that cannot be kept. Otherwise the device would list
// a computer without a token.
func (i *Instance) giveBack(ctx context.Context, client *remote.Client, r remote.Record, why error) *protocol.RemoteRefusal {
	text := why.Error()
	if err := i.pairings.Remove(r.Node, r.Token); err != nil {
		text += "; deleting the token failed: " + err.Error()
	}
	refused := &remote.Refuse(protocol.RemoteNotStored, text).RemoteRefusal
	if err := client.Unpair(ctx, r.Node, r.Token); err != nil {
		refused.Unknown = true // the device may still list this computer
	}
	i.cfg.OnChange()
	return refused
}

// RemoteForget always deletes the token. Without a connection, or for a device
// that is gone, it only can't tell the device.
func (i *Instance) RemoteForget(ctx context.Context, node string) (f protocol.RemoteForget, err error) {
	token, err := i.pairings.Token(node)
	if err != nil {
		return f, err
	}
	var told error
	tailnet, err := i.remoteTailnet(ctx)
	if err != nil {
		told = err
	} else if r, err := i.pairings.Get(node, tailnet.id); err != nil {
		// It was another identity's, so this one must not send its token.
		told = err
	} else {
		told = i.remoteClient(tailnet).Unpair(ctx, node, r.Token)
	}
	if token != "" {
		if err := i.pairings.Remove(node, token); err != nil {
			return f, err
		}
	}
	i.cfg.OnChange()
	if told != nil {
		f.Unconfirmed = remote.AsRefusal(told)
	}
	return f, nil
}
