package supervisor

import (
	"cmp"
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg"
	"tailscale.com/tailcfg/nodecap"
)

// peer is a device other than this one, with what only concerns those.
func peer(st *ipnstate.Status, p *ipnstate.PeerStatus) protocol.Node {
	n := node(p)
	n.App = p.App
	if l := p.Location; l != nil {
		n.Country, n.CountryCode, n.City, n.CityCode = l.Country, l.CountryCode, l.City, l.CityCode
		n.Priority = max(l.Priority, 0) // a negative one is not allowed
	}
	if !p.Online && !p.LastSeen.IsZero() {
		n.LastSeen = p.LastSeen.Unix()
	}
	if p.IsTagged() {
		n.Tags = p.Tags.AsSlice()
	} else if owner := cmp.Or(p.AltSharerUserID, p.UserID); st.Self != nil && owner != st.Self.UserID {
		n.Owner = st.User[owner].LoginName // like "tailscale status"
	}
	switch {
	case p.ShareeNode:
		n.Shared = protocol.SharedOut
	case !p.AltSharerUserID.IsZero() || st.CurrentTailnet != nil && foreign(n.Name, st.CurrentTailnet.MagicDNSSuffix):
		n.Shared = protocol.SharedIn
	}
	return n
}

// foreign says that a name belongs to another tailnet. The sharer alone does
// not say it: it is empty if the owner shared the device. Only Tailscale
// itself shares devices, and only its names tell the tailnet. Mullvad's exit
// nodes have their own domain, but nobody shares them.
func foreign(name, suffix string) bool {
	const tailscale = ".ts.net"
	suffix = strings.Trim(suffix, ".")
	return strings.HasSuffix(suffix, tailscale) && strings.HasSuffix(name, tailscale) &&
		!strings.HasSuffix(name, "."+suffix) && !strings.HasSuffix(name, ".mullvad"+tailscale)
}

// trafficEvery limits how often tailscaled is asked, however many clients ask.
// With thousands of devices each answer has megabytes.
const trafficEvery = 2 * time.Second

type trafficCache struct {
	mu  sync.Mutex // held while tailscaled is asked, so that there is only one
	at  time.Time
	pid int
	got protocol.Traffic
}

// connected needs a tailscaled that is connected to its network. Otherwise it
// may still know devices, but nothing about them is current.
func connected(st *ipnstate.Status) error {
	if st.BackendState != ipn.Running.String() {
		return fmt.Errorf("%w: the account is not connected, its state is %s", ErrState, st.BackendState)
	}
	return nil
}

// Traffic does not wait for other operations, and they do not wait for it.
func (i *Instance) Traffic(ctx context.Context) (protocol.Traffic, error) {
	c := &i.traffic
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := i.needRunning(); err != nil {
		return protocol.Traffic{}, err
	}
	if err := ctx.Err(); err != nil {
		return protocol.Traffic{}, err // the client left while it waited
	}
	v := i.View()
	if c.pid == v.PID && v.State == ipn.Running.String() && time.Since(c.at) < trafficEvery {
		return c.got, nil
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	id, before, clockErr := i.follows()
	st, err := i.lc.Status(ctx)
	now, after, afterErr := i.follows()
	if err == nil {
		err = connected(st)
	}
	if err != nil {
		return protocol.Traffic{}, err
	}
	got := traffic(st)
	// Without a certain time the ways are still right, but nobody can tell a
	// speed. See Speed, which needs the same.
	if id.PID != 0 && now == id && clockErr == nil && afterErr == nil && before.steady(after) {
		got.Read = readAt(id, before, after)
	}
	for n, d := range got.Devices {
		if d.Path == protocol.PathRelay {
			got.Devices[n].RelayName = i.relayName(ctx, d.Addr)
		}
	}
	c.at, c.pid, c.got = time.Now(), v.PID, got
	return c.got, nil
}

func traffic(st *ipnstate.Status) protocol.Traffic {
	t := protocol.Traffic{Devices: []protocol.DeviceTraffic{}}
	for _, p := range st.Peer {
		path, addr := way(p)
		if path != protocol.PathIdle || p.RxBytes != 0 || p.TxBytes != 0 {
			d := protocol.DeviceTraffic{ID: string(p.ID), Path: path, Addr: addr, Rx: p.RxBytes, Tx: p.TxBytes}
			if !p.LastHandshake.IsZero() {
				d.Session = p.LastHandshake.UnixNano()
			}
			t.Devices = append(t.Devices, d)
		}
	}
	return t
}

// way reads the same fields as "tailscale status", in the same order. Relay is
// the device's own region and always set, so it says nothing while the device
// is idle. CurAddr may also still be there then.
func way(p *ipnstate.PeerStatus) (path, addr string) {
	switch {
	case !p.Active:
		return protocol.PathIdle, ""
	case p.CurAddr != "":
		return protocol.PathDirect, p.CurAddr
	case p.PeerRelay != "":
		addr, _, _ = strings.Cut(p.PeerRelay, ":vni:") // it tells the users of the relay apart
		return protocol.PathPeerRelay, addr
	case p.Relay != "":
		return protocol.PathRelay, p.Relay
	}
	return protocol.PathUnknown, ""
}

// Device asks for more about one device, which may be this one.
func (i *Instance) Device(ctx context.Context, id string) (d protocol.Device, err error) {
	if err := i.needRunning(); err != nil {
		return d, err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	st, err := i.lc.Status(ctx)
	if err != nil {
		return d, err
	}
	var p *ipnstate.PeerStatus
	if st.Self != nil && string(st.Self.ID) == id {
		p = st.Self
	}
	for _, peer := range st.Peer {
		if string(peer.ID) == id {
			p = peer
		}
	}
	if p == nil || id == "" {
		return d, fmt.Errorf("%w: this device is not there", ErrState)
	}
	who, err := i.whoHas(ctx, id, p.PublicKey)
	if err != nil {
		return d, err
	}
	if h := who.Node.Hostinfo; h.Valid() {
		d.OSVersion, d.Model = h.OSVersion(), h.DeviceModel()
		d.Distro = strings.TrimSpace(h.Distro() + " " + h.DistroVersion())
		d.Version, _, _ = strings.Cut(h.IPNVersion(), "-") // the rest is the commit
	}
	deviceMore(&d, p, who)
	d.RelayName = i.relayName(ctx, p.Relay)
	return d, nil
}

// SuggestExitNode asks tailscaled for an exit node and selects nothing.
//
// The automatic choice of tailscaled (AutoExitNode) is not used, as on
// Android: without a suggestion it blocks the internet, and which versions of
// Headscale mark the exit nodes that may be suggested is not known.
func (i *Instance) SuggestExitNode(ctx context.Context) (s protocol.Suggestion, err error) {
	if err := i.needRunning(); err != nil {
		return s, err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	st, err := i.lc.StatusWithoutPeers(ctx)
	if err == nil {
		err = connected(st)
	}
	if err != nil {
		return s, err
	}
	found, err := i.lc.SuggestExitNode(ctx)
	switch {
	// tailscaled only sends the words of ErrNoPreferredDERP, ErrNoNetMap and
	// feature.ErrUnavailable.
	case err != nil && strings.Contains(err.Error(), "try again later"):
		return protocol.Suggestion{Status: protocol.SuggestNotReady}, nil
	case err != nil && strings.Contains(err.Error(), "feature not included"):
		return protocol.Suggestion{Status: protocol.SuggestUnavailable}, nil
	case err != nil:
		return s, err
	case found.ID.IsZero():
		return protocol.Suggestion{Status: protocol.SuggestNone}, nil
	}
	s = protocol.Suggestion{
		Status: protocol.SuggestFound, ID: string(found.ID), Name: strings.TrimSuffix(found.Name, "."),
		Rule: protocol.RuleNearest,
	}
	if st.Self != nil && st.Self.HasCap(nodecap.TrafficSteering) {
		s.Rule = protocol.RulePriority
	}
	if l := found.Location; l.Valid() {
		s.Country, s.City = l.Country(), l.City()
	}
	return s, nil
}

// selectExitNode makes mp select a node by its ID, or none with "". It is one
// change, so there is never a moment without any exit node in between.
func selectExitNode(mp *ipn.MaskedPrefs, id string) {
	// The other two ways to select an exit node must not win. With the ID
	// tailscaled also ends the automatic choice. AutoExitNodeSet must not say
	// that too: while the automatic choice has not found a node, tailscaled
	// would then replace this ID with none, see adjustEditPrefsLocked.
	mp.ExitNodeID, mp.ExitNodeIDSet = tailcfg.StableNodeID(id), true
	mp.ExitNodeIPSet = true
}

// UseExitNode selects an exit node if tailscaled says at this moment that it
// can be used. The caller may have read about it long ago. If it goes away
// right after the check, it stays selected, like any other that goes away.
func (i *Instance) UseExitNode(ctx context.Context, id string) error {
	i.op.Lock()
	defer i.op.Unlock()
	if err := i.needRunning(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	st, err := i.lc.Status(ctx)
	if err == nil {
		err = connected(st)
	}
	if err != nil {
		return err
	}
	if err := CheckExitNode(st, id); err != nil {
		return err
	}
	var mp ipn.MaskedPrefs
	selectExitNode(&mp, id)
	i.managedTaken(&mp)
	_, err = i.lc.EditPrefs(ctx, &mp)
	if err == nil {
		err = i.exitChosen(id, false)
	}
	return becauseOfSSH(&mp, err)
}
