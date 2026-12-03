package supervisor

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"os/user"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/net/netutil"
	"tailscale.com/net/tsaddr"
	"tailscale.com/tailcfg"
	"tailscale.com/tailcfg/nodecap"
)

// Tailscale SSH works with userspace networking too: netstack gives it port 22
// of the node's addresses, before the policy for local ports is asked. So
// strict mode does not close it. tailscaled is not root here and can only
// start sessions as its own user (canSwitchToLocalUser in ssh/tailssh). With
// Shields up the packet filter refuses the connections before all this.
//
// Serial numbers for the posture need cgo on macOS, which our builds do not
// use, and root on Linux. Only on Windows a normal user can read them.
func canSSH(goos string) bool     { return goos == "linux" || goos == "darwin" }
func canPosture(goos string) bool { return goos == "windows" }

// NodeOptions only looks, and does not wait for other operations.
func (i *Instance) NodeOptions(ctx context.Context) (o protocol.NodeOptions, err error) {
	if err := i.needRunning(); err != nil {
		return o, err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	profile, _, err := i.lc.ProfileStatus(ctx)
	if err != nil {
		return o, err
	}
	p, err := i.lc.GetPrefs(ctx)
	if err != nil {
		return o, err
	}
	st, err := i.lc.StatusWithoutPeers(ctx)
	if err != nil {
		return o, err
	}
	o = nodeOptions(p, st)
	o.Profile = profile.ID != ""
	o.CanSSH, o.CanPosture = canSSH(runtime.GOOS), canPosture(runtime.GOOS)
	if o.CanSSH {
		if u, err := user.Current(); err == nil { // the app says if it is not known
			o.SSHUser = u.Username
		}
	}
	return o, nil
}

func nodeOptions(p *ipn.Prefs, st *ipnstate.Status) protocol.NodeOptions {
	r := readRoutes(p)
	o := protocol.NodeOptions{
		ExitNode: r.exit, Routes: texts(r.subnets), Learned: len(r.learned), AppConnector: p.AppConnector.Advertise,
		Tags: append([]string{}, p.AdvertiseTags...), Posture: p.PostureChecking, SSH: p.RunSSH,
	}
	if p.RelayServerPort != nil {
		port := *p.RelayServerPort
		o.Relay = &port
	}
	for _, a := range p.RelayServerStaticEndpoints {
		o.RelayAddresses = append(o.RelayAddresses, a.String())
	}
	if st.Self == nil || !st.Self.InNetworkMap {
		return o
	}
	o.Known = true
	var allowed []netip.Prefix
	if st.Self.AllowedIPs != nil {
		allowed = st.Self.AllowedIPs.AsSlice()
	}
	waits := func(p netip.Prefix) bool { return !slices.Contains(allowed, p) }
	o.ExitNodeWaiting = r.exit && (waits(tsaddr.AllIPv4()) || waits(tsaddr.AllIPv6()))
	for _, p := range r.subnets {
		if waits(p) {
			o.RoutesWaiting = append(o.RoutesWaiting, p.String())
		}
	}
	if st.Self.Tags != nil {
		o.TagsNow = st.Self.Tags.AsSlice()
	}
	o.RelayRefused = st.Self.HasCap(nodecap.DisableRelayServer)
	o.SSHRefused = !st.Self.HasCap(nodecap.SSH)
	return o
}

// routes are the parts of AdvertiseRoutes.
type routes struct {
	exit    bool // also with only one of the two default routes
	subnets []netip.Prefix
	learned []netip.Prefix // see protocol.NodeOptions.Learned
}

// readRoutes does not know who has added a single address: the app connector
// puts those that it learns into the same list.
func readRoutes(p *ipn.Prefs) (r routes) {
	for _, route := range p.AdvertiseRoutes {
		switch {
		case route.Bits() == 0:
			r.exit = true
		case route.IsSingleIP() && p.AppConnector.Advertise:
			r.learned = append(r.learned, route)
		default:
			r.subnets = append(r.subnets, route)
		}
	}
	return r
}

func (r routes) all() []netip.Prefix {
	all := slices.Concat(r.subnets, r.learned)
	if r.exit {
		all = append(all, tsaddr.AllIPv4(), tsaddr.AllIPv6())
	}
	return sorted(all)
}

func sorted(list []netip.Prefix) []netip.Prefix {
	list = slices.Clone(list)
	slices.SortFunc(list, func(a, b netip.Prefix) int { return strings.Compare(a.String(), b.String()) })
	return slices.Compact(list)
}

func texts(list []netip.Prefix) []string {
	out := []string{}
	for _, p := range list {
		out = append(out, p.String())
	}
	return out
}

func words(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool { return r == ',' || r == ';' || unicode.IsSpace(r) })
}

// parseRoutes has the rules of "tailscale up". The default routes are refused:
// offering the internet has its own setting, with its own question.
func parseRoutes(text string) ([]netip.Prefix, error) {
	for _, word := range words(text) {
		if p, err := netip.ParsePrefix(word); err == nil && p.Bits() == 0 {
			return nil, fmt.Errorf("%s is the whole internet, which has a setting of its own: offer this computer as an exit node", p)
		}
	}
	return netutil.CalcAdvertiseRoutes(strings.Join(words(text), ","), false)
}

// parseTags is parseAdvertiseTags of appctr/extraargs.go in the Android app,
// commit c2224f4b. One wrong tag refuses all of them.
func parseTags(text string) ([]string, error) {
	var tags []string
	for _, tag := range words(text) {
		if !strings.Contains(tag, ":") {
			tag = "tag:" + tag
		}
		if err := tailcfg.CheckTag(tag); err != nil {
			return nil, fmt.Errorf("%.60q is not a tag: %w", tag, err)
		}
		if !slices.Contains(tags, tag) {
			tags = append(tags, tag)
		}
	}
	return tags, nil
}

// parseRelay returns nil for no relay.
func parseRelay(text string) (*uint16, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, nil
	}
	n, err := strconv.ParseUint(text, 10, 16)
	if err != nil {
		return nil, fmt.Errorf("%.20q is not a UDP port: use a number from 0 to 65535, where 0 is any free port", text)
	}
	port := uint16(n)
	return &port, nil
}

// ParseNodeRoutes checks and normalizes subnet routes as SetNodeOptions does.
func ParseNodeRoutes(text string) ([]string, error) {
	p, err := parseRoutes(text)
	if err != nil {
		return nil, err
	}
	return texts(p), nil
}

// ParseNodeTags checks and normalizes tags as SetNodeOptions does.
func ParseNodeTags(text string) ([]string, error) {
	return parseTags(text)
}

// ParseNodeRelay checks and normalizes a peer relay UDP port as SetNodeOptions does.
func ParseNodeRelay(text string) (string, error) {
	port, err := parseRelay(text)
	if err != nil {
		return "", err
	}
	if port == nil {
		return "", nil
	}
	return strconv.FormatUint(uint64(*port), 10), nil
}

// CheckNodeOptions returns why a change is wrong, whatever tailscaled has.
func CheckNodeOptions(p protocol.NodeOptionsParams) error {
	if (p == protocol.NodeOptionsParams{ID: p.ID}) {
		return errors.New("nothing to change")
	}
	return changeNode(new(ipn.MaskedPrefs), new(ipn.Prefs), p)
}

// changeNode adds the change of p to mp. now is what tailscaled has.
func changeNode(mp *ipn.MaskedPrefs, now *ipn.Prefs, p protocol.NodeOptionsParams) error {
	r := readRoutes(now)
	if p.ExitNode != nil {
		r.exit = *p.ExitNode
	}
	if p.AppConnector != nil {
		mp.AppConnector.Advertise, mp.AppConnectorSet = *p.AppConnector, true
		if !*p.AppConnector {
			r.learned = nil // otherwise their traffic would still come here
		}
	}
	if p.Routes != nil {
		subnets, err := parseRoutes(*p.Routes)
		if err != nil {
			return err
		}
		r.subnets = subnets
	}
	// Each change of AdvertiseRoutes makes the app connector forget what it
	// has learned, so there is none that changes nothing.
	if all := r.all(); (p.ExitNode != nil || p.Routes != nil || p.AppConnector != nil) && !slices.Equal(all, sorted(now.AdvertiseRoutes)) {
		mp.AdvertiseRoutes, mp.AdvertiseRoutesSet = all, true
	}
	if p.Tags != nil {
		tags, err := parseTags(*p.Tags)
		if err != nil {
			return err
		}
		mp.AdvertiseTags, mp.AdvertiseTagsSet = tags, true
	}
	if p.Relay != nil {
		port, err := parseRelay(*p.Relay)
		if err != nil {
			return err
		}
		mp.RelayServerPort, mp.RelayServerPortSet = port, true
	}
	if p.Posture != nil {
		mp.PostureChecking, mp.PostureCheckingSet = *p.Posture, true
	}
	if p.SSH != nil {
		mp.RunSSH, mp.RunSSHSet = *p.SSH, true
	}
	return nil
}

// SetNodeOptions expects params from CheckNodeOptions.
func (i *Instance) SetNodeOptions(ctx context.Context, p protocol.NodeOptionsParams) error {
	i.op.Lock()
	defer i.op.Unlock()
	if err := i.needRunning(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	if err := i.canTurnOn(ctx, p, runtime.GOOS); err != nil {
		return err
	}
	now, err := i.lc.GetPrefs(ctx)
	if err != nil {
		return err
	}
	var mp ipn.MaskedPrefs
	if err := changeNode(&mp, now, p); err != nil {
		return err
	}
	i.managedNodeTaken(p)
	if mp.IsEmpty() { // the routes are as they were
		return nil
	}
	return i.editSaved(ctx, &mp)
}

// canTurnOn refuses what tailscaled would take although it does not work.
func (i *Instance) canTurnOn(ctx context.Context, p protocol.NodeOptionsParams, goos string) error {
	if p.Posture != nil && *p.Posture && !canPosture(goos) {
		return fmt.Errorf("%w: on this system tailscaled cannot read serial numbers as a normal user", ErrState)
	}
	if p.SSH == nil || !*p.SSH {
		return nil
	}
	if !canSSH(goos) {
		return fmt.Errorf("%w: tailscaled has no SSH server on this system", ErrState)
	}
	// Without a network map tailscaled takes SSH for allowed. If it is not,
	// every later change would be refused, see becauseOfSSH.
	st, err := i.lc.StatusWithoutPeers(ctx)
	if err == nil {
		err = connected(st)
	}
	switch {
	case err != nil:
		return err
	case st.Self == nil || !st.Self.InNetworkMap:
		return fmt.Errorf("%w: it is not known yet whether the tailnet allows SSH to this device", ErrState)
	case !st.Self.HasCap(nodecap.SSH):
		return fmt.Errorf("%w: the rules of the tailnet allow no Tailscale SSH to this device. Its administrator can change that", ErrState)
	}
	return nil
}
