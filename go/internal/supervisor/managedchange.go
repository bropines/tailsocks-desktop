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

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/managed"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/remote"
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg"
)

// What devices change in this account, see docs/REMOTE.md and change.go of
// the package managed. Every operation of the user that changes the same
// calls managedTaken or managedTakenAll first, with Instance.op.

// Lock is Instance.op. It does not wait longer than ctx: a change must not be
// made after its device was told that it was not. It shares the turn of the
// account with the user's calls, see Config.Turn.
func (h managedHost) Lock(ctx context.Context) (unlock func(), err error) {
	done := func() {}
	if turn := h.i.cfg.Turn; turn != nil {
		var ok bool
		if done, ok = turn(ctx, h.i.acc.ID); !ok { // always before op
			return nil, fmt.Errorf("%w: another operation of this account is running", ErrState)
		}
	}
	for !h.i.op.TryLock() {
		select {
		case <-ctx.Done():
			done()
			return nil, fmt.Errorf("%w: another operation of this account is running", ErrState)
		case <-time.After(20 * time.Millisecond):
		}
	}
	unlock = func() {
		h.i.op.Unlock()
		done()
	}
	if h.i.left || h.i.needRunning() != nil {
		unlock()
		return nil, managed.ErrStopped
	}
	return unlock, nil
}

func (h managedHost) Profiles(ctx context.Context) (p managed.Profiles, err error) {
	now, all, err := h.i.lc.ProfileStatus(ctx)
	p.Now = string(now.ID)
	for _, profile := range all {
		p.All = append(p.All, string(profile.ID))
	}
	return p, err
}

// Switch asks what the daemon that runs was started with, and what is
// recorded for the next one. Off is only if both say so.
func (h managedHost) Switch() managed.Switch {
	h.i.mu.Lock()
	id, options := h.i.id, h.i.acc.Options
	h.i.mu.Unlock()
	if options.KillSwitch {
		return managed.SwitchOn
	}
	p, err := h.i.recorded()
	switch {
	case err != nil || id.PID == 0 || p.PID != id.PID || p.Started != id.Started:
		return managed.SwitchUnknown
	case p.Options.KillSwitch:
		return managed.SwitchOn
	}
	return managed.SwitchOff
}

func (h managedHost) Read(ctx context.Context, key string) (s managed.State, err error) {
	p, err := h.i.lc.GetPrefs(ctx)
	if err != nil {
		return s, err
	}
	return managedState(p, h.i.options(), key)
}

func (h managedHost) Write(ctx context.Context, key string, v managed.Value, cond *managed.Cond) (s managed.State, err error) {
	now, err := h.i.lc.GetPrefs(ctx)
	if err != nil {
		return s, err
	}
	o := h.i.options()
	if err := stillAsRead(now, o, key, cond); err != nil {
		return s, err
	}
	var mp ipn.MaskedPrefs
	if err := managedEdit(&mp, now, key, v); err != nil {
		return s, err
	}
	p := now
	if !mp.IsEmpty() { // the routes can be as they were
		if cond == nil {
			p, err = h.i.lc.EditPrefs(ctx, &mp)
		} else {
			var checked bool
			p, checked, err = h.i.lc.EditPrefsIf(ctx, &mp, prefsIf(now, cond))
			h.unchecked(checked, err)
		}
		if err != nil {
			return s, becauseOfSSH(&mp, changedOr(err))
		}
	}
	return managedState(p, o, key)
}

// ClearExitNode uses the only call that turns off whichever one there is and
// keeps its ID, all in one step. Any other change to none deletes that ID.
func (h managedHost) ClearExitNode(ctx context.Context, cond *managed.Cond) (s managed.State, err error) {
	if cond == nil {
		if err := h.i.lc.SetUseExitNode(ctx, false); err != nil {
			return s, err
		}
		return h.Read(ctx, managed.KeyExitNode)
	}
	now, err := h.i.lc.GetPrefs(ctx)
	if err != nil {
		return s, err
	}
	o := h.i.options()
	if err := stillAsRead(now, o, managed.KeyExitNode, cond); err != nil {
		return s, err
	}
	p, checked, err := h.i.lc.SetUseExitNodeIf(ctx, false, prefsIf(now, cond))
	h.unchecked(checked, err)
	if err != nil {
		return s, changedOr(err)
	}
	return managedState(p, o, managed.KeyExitNode)
}

// unchecked says in the log that a tailscaled without patch 99l has made a
// write without its condition. That is what all writes were before it: the
// answer is still checked by the rules.
func (h managedHost) unchecked(checked bool, err error) {
	if err == nil && !checked {
		h.i.logf("remote management: this tailscaled has no edit with a condition (patch 99l), so the change was made without one; another client could have changed a setting just before it")
	}
}

func changedOr(err error) error {
	if errors.Is(err, ipn.ErrPrefsChanged) {
		return fmt.Errorf("%w: %w", managed.ErrChanged, err)
	}
	return err
}

// stillAsRead says ErrChanged if what managed has read is not what there is
// now. What an automatic choice has found changes by itself and is not
// compared.
func stillAsRead(now *ipn.Prefs, o account.Options, key string, cond *managed.Cond) error {
	if cond == nil {
		return nil
	}
	is, err := managedState(now, o, key)
	if err != nil {
		return err
	}
	if cond.Identity.Control != "" && cond.Identity.Control != now.ControlURL || !sameRead(is, cond.State) {
		return managed.ErrChanged
	}
	return nil
}

func sameRead(a, b managed.State) bool {
	found := func(v *managed.Value, w managed.Value) {
		if v.Auto != "" && v.Auto == w.Auto {
			v.Node = ""
		}
	}
	found(&a.Value, b.Value)
	found(&b.Value, a.Value)
	found(&a.Exit, b.Exit)
	found(&b.Exit, a.Exit)
	return a == b
}

// prefsIf is the condition for tailscaled: all prefs that managed.State is
// made of are as they are now, which stillAsRead has compared with what
// managed has read. With an automatic choice the node is left out.
func prefsIf(now *ipn.Prefs, cond *managed.Cond) *ipn.PrefsIf {
	c := &ipn.PrefsIf{
		Profile: ipn.ProfileID(cond.Profile),
		Node:    tailcfg.StableNodeID(cond.Identity.Node),
		Prefs: ipn.MaskedPrefs{
			Prefs: ipn.Prefs{
				ControlURL: now.ControlURL,
				ExitNodeID: now.ExitNodeID, ExitNodeIP: now.ExitNodeIP, AutoExitNode: now.AutoExitNode,
				InternalExitNodePrior:  now.InternalExitNodePrior,
				ExitNodeAllowLANAccess: now.ExitNodeAllowLANAccess, RouteAll: now.RouteAll, CorpDNS: now.CorpDNS,
				ShieldsUp: now.ShieldsUp, AppConnector: now.AppConnector, AdvertiseRoutes: now.AdvertiseRoutes,
			},
			ControlURLSet: true, ExitNodeIDSet: !now.AutoExitNode.IsSet(), ExitNodeIPSet: true, AutoExitNodeSet: true,
			InternalExitNodePriorSet: true, ExitNodeAllowLANAccessSet: true, RouteAllSet: true, CorpDNSSet: true,
			ShieldsUpSet: true, AppConnectorSet: true, AdvertiseRoutesSet: true,
		},
	}
	return c
}

func managedState(p *ipn.Prefs, o account.Options, key string) (s managed.State, err error) {
	s.Protection = managedProtection(o)
	if s.Value, err = managedValue(p, key); err != nil {
		return s, err
	}
	if s.Exit, err = managedValue(p, managed.KeyExitNode); err != nil {
		return s, err
	}
	s.LAN, s.Routes, s.DNS = p.ExitNodeAllowLANAccess, p.RouteAll, p.CorpDNS
	s.Shields, s.Connector = p.ShieldsUp, p.AppConnector.Advertise
	s.Nets = managed.Networks(slices.DeleteFunc(slices.Clone(p.AdvertiseRoutes), func(r netip.Prefix) bool { return r.Bits() == 0 }))
	s.Last.Node = string(p.InternalExitNodePrior)
	if auto, ok := ipn.ParseAutoExitNodeString(p.InternalExitNodePrior); ok {
		s.Last.Auto = string(auto)
	}
	return s, nil
}

func (h managedHost) Settings(ctx context.Context) (map[string]string, error) {
	p, err := h.i.lc.GetPrefs(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, key := range managedKeys {
		v, err := managedValue(p, key)
		if err != nil {
			return nil, err
		}
		out[key] = v.Text
	}
	return out, nil
}

// ReconnectRelays is that of appctr/recovery.go of the Android app, commit
// a9dae8cc.
func (h managedHost) ReconnectRelays(ctx context.Context) error {
	if err := h.i.lc.DebugAction(ctx, "break-derp-conns"); err != nil {
		return err
	}
	return h.i.lc.DebugAction(ctx, "restun")
}

// managedKeys are those of Settings.
var managedKeys = []string{managed.KeyDNS, managed.KeyRoutes, managed.KeyLAN, managed.KeyOfferExit, managed.KeyOfferNets}

func managedValue(p *ipn.Prefs, key string) (v managed.Value, err error) {
	switch key {
	case managed.KeyExitNode:
		v = managed.Value{Node: string(p.ExitNodeID), Auto: string(p.AutoExitNode)}
		if p.ExitNodeIP.IsValid() {
			v.IP = p.ExitNodeIP.String()
		}
	case managed.KeyDNS:
		v.Text = strconv.FormatBool(p.CorpDNS)
	case managed.KeyRoutes:
		v.Text = strconv.FormatBool(p.RouteAll)
	case managed.KeyLAN:
		v.Text = strconv.FormatBool(p.ExitNodeAllowLANAccess)
	case managed.KeyOfferExit:
		v.Text = strconv.FormatBool(readRoutes(p).exit)
	case managed.KeyOfferNets:
		v.Text = managed.Networks(readRoutes(p).subnets)
	default:
		err = fmt.Errorf("there is no setting %q", key)
	}
	return v, err
}

// managedEdit sets exactly this value and nothing else, in one step. now is
// what tailscaled has: all routes are one setting there.
func managedEdit(mp *ipn.MaskedPrefs, now *ipn.Prefs, key string, v managed.Value) error {
	if key == managed.KeyExitNode {
		return managedExitNode(mp, v)
	}
	if key == managed.KeyOfferNets {
		return managedNets(mp, now, v.Text)
	}
	on, err := strconv.ParseBool(v.Text)
	if err != nil {
		return err
	}
	switch key {
	case managed.KeyDNS:
		mp.CorpDNS, mp.CorpDNSSet = on, true
	case managed.KeyRoutes:
		mp.RouteAll, mp.RouteAllSet = on, true
	case managed.KeyLAN:
		mp.ExitNodeAllowLANAccess, mp.ExitNodeAllowLANAccessSet = on, true
	case managed.KeyOfferExit:
		return changeNode(mp, now, protocol.NodeOptionsParams{ExitNode: &on})
	default:
		return fmt.Errorf("there is no setting %q", key)
	}
	return nil
}

// managedNets refuses what would be read back as something else, or would
// change the offer as an exit node too: then the undo would not fit.
func managedNets(mp *ipn.MaskedPrefs, now *ipn.Prefs, text string) error {
	defaults := 0
	for _, p := range now.AdvertiseRoutes {
		if p.Bits() == 0 {
			defaults++
		}
	}
	if defaults == 1 {
		return errors.New("this computer offers only a half of the internet, which is changed only here")
	}
	nets, err := parseRoutes(text)
	if err != nil {
		return err
	}
	if now.AppConnector.Advertise && slices.ContainsFunc(nets, netip.Prefix.IsSingleIP) {
		return errors.New("while this computer is an app connector, single addresses are offered only here")
	}
	return changeNode(mp, now, protocol.NodeOptionsParams{Routes: &text})
}

// managedExitNode also gives an automatic choice the node that it had, so that
// there is one until tailscaled has looked again. AutoExitNodeSet with none is
// never sent, see selectExitNode.
func managedExitNode(mp *ipn.MaskedPrefs, v managed.Value) error {
	selectExitNode(mp, v.Node)
	if v.IP != "" {
		ip, err := netip.ParseAddr(v.IP)
		if err != nil {
			return err
		}
		mp.ExitNodeIP = ip
	}
	if v.Auto != "" {
		mp.AutoExitNode, mp.AutoExitNodeSet = ipn.ExitNodeExpression(v.Auto), true
		mp.ExitNodeID = cmp.Or(mp.ExitNodeID, tailcfg.StableNodeID(ipn.AutoExitNodePrefix+v.Auto))
	}
	return nil
}

// managedTaken says that the user changes these settings now. For the routes
// it is managedNodeTaken, which knows which of them the user means.
func (i *Instance) managedTaken(mp *ipn.MaskedPrefs) {
	var keys []string
	for key, set := range map[string]bool{
		managed.KeyExitNode: mp.ExitNodeIDSet || mp.ExitNodeIPSet || mp.AutoExitNodeSet,
		managed.KeyDNS:      mp.CorpDNSSet,
		managed.KeyRoutes:   mp.RouteAllSet,
		managed.KeyLAN:      mp.ExitNodeAllowLANAccessSet,
	} {
		if set {
			keys = append(keys, key)
		}
	}
	i.managedTakenKeys(keys)
}

// managedNodeTaken is called also if the value stays the same.
func (i *Instance) managedNodeTaken(p protocol.NodeOptionsParams) {
	var keys []string
	if p.ExitNode != nil {
		keys = append(keys, managed.KeyOfferExit)
	}
	if p.Routes != nil {
		keys = append(keys, managed.KeyOfferNets)
	}
	i.managedTakenKeys(keys)
}

func (i *Instance) managedTakenKeys(keys []string) {
	if len(keys) > 0 { // none would be all of them
		i.managing.m.Taken(keys...)
	}
}

// managedOffers says what is offered, and what of it the tailnet has approved.
// One of the two default routes is enough for that.
func managedOffers(p *ipn.Prefs, st *ipnstate.Status) (o managed.Offers) {
	var allowed []netip.Prefix
	if st.Self != nil && st.Self.AllowedIPs != nil {
		allowed = st.Self.AllowedIPs.AsSlice()
	}
	for _, route := range p.AdvertiseRoutes {
		approved := slices.Contains(allowed, route)
		if route.Bits() == 0 {
			o.ExitNode.On, o.ExitNode.Approved = true, o.ExitNode.Approved || approved
		} else if len(o.Routes) < managedMaxOffers {
			o.Routes = append(o.Routes, managed.OfferedRoute{CIDR: route.String(), Approved: approved})
		}
	}
	return o
}

const managedMaxOffers = 16 // remoteMaxRoutes in appctr/remote_policy.go

// managedProtects says that the user has changed what the kill switch does,
// once that is recorded. The user looks at all of it then, so nothing is
// undone below that any more. After a crash before this, the record has the
// old managedProtection. Settings from a file are no such look: there only
// that decides.
func (i *Instance) managedProtects(old, o account.Options) {
	if managedProtection(old) != managedProtection(o) {
		i.managing.m.Taken()
	}
}

// managedProtection is all that the kill switch does, to compare it.
func managedProtection(o account.Options) string {
	return fmt.Sprintf("on %t, dns %t, cgnat %t, search %t, allow %q",
		o.KillSwitch, o.KillSwitchDNS, o.KillSwitchCGNAT, o.KillSwitchSearch, o.KillSwitchAllow)
}

func (h managedHost) ExitNodes(ctx context.Context) (out []managed.ExitNode, err error) {
	st, err := h.i.lc.Status(ctx)
	if err == nil {
		err = connected(st)
	}
	if err != nil {
		return nil, err
	}
	suggested := ""
	if s, err := h.i.lc.SuggestExitNode(ctx); err == nil { // it only marks one
		suggested = string(s.ID)
	}
	for _, p := range st.Peer {
		if !p.ExitNodeOption || !remote.IsNodeID(string(p.ID)) {
			continue
		}
		label, _, _ := strings.Cut(p.DNSName, ".")
		n := managed.ExitNode{
			ID: string(p.ID), Name: remote.Clean(cmp.Or(label, p.HostName), 64), Online: p.Online,
			Selected: p.ExitNode, Suggested: p.Online && string(p.ID) == suggested,
		}
		if l := p.Location; l != nil {
			n.Country, n.City = remote.Clean(l.Country, 64), remote.Clean(l.City, 64)
		}
		out = append(out, n)
	}
	slices.SortFunc(out, func(a, b managed.ExitNode) int {
		return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(a.ID, b.ID))
	})
	return out, nil
}

// ManagedAccess changes what paired devices may do.
func (i *Instance) ManagedAccess(p protocol.ManagedAccessParams) error {
	defer i.cfg.OnChange()
	var said protocol.ManagedRights
	if p.Rights != nil {
		said = *p.Rights
	}
	switch {
	case p.GuestExit != nil && p.Full != nil:
		return errors.New("only one of them can be changed at a time")
	case p.GuestExit != nil:
		return i.managing.m.SetGuestExit(*p.GuestExit, said)
	case p.Full != nil:
		return i.managing.m.SetFull(*p.Full, said)
	}
	return i.managing.m.Agree(said)
}

func (i *Instance) ManagedKeep(ctx context.Context, change string) error {
	defer i.cfg.OnChange()
	return i.managing.m.Keep(ctx, change)
}

func (i *Instance) ManagedUndo(ctx context.Context, change string) error {
	defer i.cfg.OnChange()
	return i.managing.m.Undo(ctx, change)
}

// ManagedElevate gives a guest that asked the rights of an owner for a while.
// The app has asked the system to confirm the user first.
func (i *Instance) ManagedElevate(node string, seconds int64) error {
	defer i.cfg.OnChange()
	return i.managing.m.Elevate(node, seconds)
}

func (i *Instance) ManagedElevateNo(node, why string) error {
	defer i.cfg.OnChange()
	return i.managing.m.RefuseElevate(node, why)
}

func (i *Instance) ManagedElevateEnd(node string) error {
	defer i.cfg.OnChange()
	return i.managing.m.EndElevation(node)
}
