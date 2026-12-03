package supervisor

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/client/local"
	"tailscale.com/client/tailscale/apitype"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg"
	"tailscale.com/types/key"
)

// pingTimeout is when tailscaled forgets a ping too.
const pingTimeout = 5 * time.Second

// connectedView is for what asks tailscaled only about its network.
func (i *Instance) connectedView() (protocol.Account, error) {
	if err := i.needRunning(); err != nil {
		return protocol.Account{}, err
	}
	v := i.View()
	return v, connected(&ipnstate.Status{BackendState: v.State})
}

// Ping sends one ping with tailscaled's own sockets, like the pings that it
// sends by itself: it may go directly, through a relay or through a peer
// relay, but never through the proxies or to another program. Nothing waits
// for it.
func (i *Instance) Ping(ctx context.Context, id string) (protocol.Ping, error) {
	v, err := i.connectedView()
	if err != nil {
		return protocol.Ping{}, err
	}
	at := slices.IndexFunc(v.Peers, func(n protocol.Node) bool { return n.ID == id })
	if at < 0 || len(v.Peers[at].IPs) == 0 {
		return protocol.Ping{}, fmt.Errorf("%w: this device is not there, or has no address", ErrState)
	}
	ip, err := netip.ParseAddr(v.Peers[at].IPs[0])
	if err != nil {
		return protocol.Ping{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	node, err := i.deviceAt(ctx, id, ip)
	if err != nil {
		return protocol.Ping{}, err
	}
	if p, can := pingable(node); !can {
		return p, nil
	}
	waitCtx, stop := context.WithTimeout(ctx, pingTimeout)
	defer stop()
	r, err := i.lc.Ping(waitCtx, ip, tailcfg.PingDisco)
	switch {
	case err != nil && ctx.Err() == nil && errors.Is(waitCtx.Err(), context.DeadlineExceeded):
		return protocol.Ping{Status: protocol.PingNoAnswer}, nil
	case err != nil:
		return protocol.Ping{}, err
	}
	p := pingResult(r)
	if p.Path == protocol.PathRelay {
		p.RelayName = i.relayName(ctx, p.Addr)
	}
	return p, nil
}

// deviceAt returns the device with this ID if a ping to ip certainly goes to
// it. WhoIs finds the same device as the ping, but says that there is none
// when tailscaled has no profile of its owner. Only then the status is read,
// which can be large.
func (i *Instance) deviceAt(ctx context.Context, id string, ip netip.Addr) (*tailcfg.Node, error) {
	who, err := i.lc.WhoIs(ctx, ip.String())
	if errors.Is(err, local.ErrPeerNotFound) {
		st, err := i.lc.Status(ctx)
		if err != nil {
			return nil, err
		}
		k, ok := onlyAt(st, id, ip)
		if !ok {
			return nil, fmt.Errorf("%w: it is not certain that the address %s belongs to this device and to no other one", ErrState, ip)
		}
		if who, err = i.whoHas(ctx, id, k); err != nil {
			return nil, err
		}
		if !slices.Contains(who.Node.Addresses, netip.PrefixFrom(ip, ip.BitLen())) {
			return nil, fmt.Errorf("%w: the device has another address now", ErrState)
		}
		return who.Node, nil
	}
	if err != nil {
		return nil, err
	}
	if who.Node == nil || string(who.Node.StableID) != id {
		return nil, fmt.Errorf("%w: the address belongs to another device now", ErrState)
	}
	return who.Node, nil
}

// onlyAt returns the key of the device with this ID if a ping to ip can only
// go to it. tailscaled first looks for the ping's target in the addresses of
// all devices. If it finds none there, it takes the most exact route, so that
// must be the same device's too.
func onlyAt(st *ipnstate.Status, id string, ip netip.Addr) (found key.NodePublic, ok bool) {
	route := netip.PrefixFrom(ip, ip.BitLen())
	at := func(p *ipnstate.PeerStatus) (address, routed bool) {
		return slices.Contains(p.TailscaleIPs, ip), p.AllowedIPs != nil && slices.Contains(p.AllowedIPs.AsSlice(), route)
	}
	if st.Self != nil {
		if address, routed := at(st.Self); address || routed {
			return found, false
		}
	}
	for k, p := range st.Peer {
		address, routed := at(p)
		switch {
		case !address && !routed:
		case ok || !address || !routed || string(p.ID) != id:
			return key.NodePublic{}, false
		default:
			found, ok = k, true
		}
	}
	return found, ok
}

// whoHas asks for the device with this ID by its key. Unlike with an address,
// tailscaled then does not need the profile of its owner, and leaves it empty.
// The answer has its Node.
func (i *Instance) whoHas(ctx context.Context, id string, k key.NodePublic) (*apitype.WhoIsResponse, error) {
	who, err := i.lc.WhoIsNodeKey(ctx, k)
	switch {
	case errors.Is(err, local.ErrPeerNotFound):
		return nil, fmt.Errorf("%w: this device is not there any more, or has another key now", ErrState)
	case err != nil:
		return nil, err
	case who == nil || who.Node == nil || string(who.Node.StableID) != id:
		return nil, fmt.Errorf("%w: the key belongs to another device now", ErrState)
	}
	return who, nil
}

// pingable says what is wrong if a ping to the device makes no sense.
func pingable(n *tailcfg.Node) (p protocol.Ping, can bool) {
	switch {
	case n.IsWireGuardOnly:
		return protocol.Ping{Status: protocol.PingImpossible}, false
	case n.Name == "" && !n.Hostinfo.Valid():
		// magicsock.Conn.Ping would panic when it looks for the name.
		return protocol.Ping{Status: protocol.PingRefused, Error: "the control server says nothing about this device"}, false
	}
	return p, true
}

func pingResult(r *ipnstate.PingResult) protocol.Ping {
	if r.Err != "" {
		return protocol.Ping{Status: protocol.PingRefused, Error: r.Err}
	}
	p := protocol.Ping{Status: protocol.PingAnswered, LatencyMS: r.LatencySeconds * 1000}
	switch {
	case r.Endpoint != "":
		p.Path, p.Addr = protocol.PathDirect, r.Endpoint
	case r.PeerRelay != "":
		p.Path = protocol.PathPeerRelay
		p.Addr, _, _ = strings.Cut(r.PeerRelay, ":vni:") // see way
	case r.DERPRegionID != 0:
		p.Path, p.Addr = protocol.PathRelay, cmp.Or(r.DERPRegionCode, strconv.FormatInt(int64(r.DERPRegionID), 10))
	default:
		p.Path = protocol.PathUnknown
	}
	return p
}
