package supervisor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/net/lanaddr"
	"tailscale.com/types/key"
)

// The proxies at addresses of the local network. tailscaled opens them, and
// closes them when anything about them is not certain any more
// (cmd/tailscaled's lan_proxy.go, patch 99d). What is shown as open is only
// what it says.
//
// The user has seen the network when they opened an address. Another network
// can give this computer the same one, so without Options.LANReturn the layer
// only tells a new tailscaled to open it in two cases: SetLAN has just been
// asked to, or the user changed something else while it was open, which
// restarts tailscaled. After a crash, a stop, an update or a new start of the
// computer it stays closed until the user opens it again. It is always the
// very addresses that the user has just chosen, or that were open right before
// the restart (lanGrant), not all that are saved. Only the first attempt to
// start gets them: a later one can be after sleep, in another network.
//
// The first one can be as well. So the layer reads the system's clocks before
// it asks what is open, or when the user opens something, and tailscaled opens
// nothing if they show sleep since then (its lan_sleep.go, lanaddr.Clocks); once
// open, it stays open after sleep only while its checks still confirm the same
// chosen interface and address. It also checks clocks before it answers. If it
// does not say so (sleep_checked),
// it is an older one, or an older layer has started it. Its "open" may be from
// before sleep, so nothing stays open over the restart.
//
// An address is called closed, and the whole thing off, only once the old
// tailscaled has certainly ended. Until then it is shown with what
// process.json says that it was told, also if that is not saved any more.
//
// Without a password nothing is opened. tailscaled would not start, so the
// layer does not ask it to. Removing the password turns all of this off in
// the same step, and the old tailscaled ends before the new one starts.

const (
	lanStatePath = "/localapi/v0/tailsocks-lan-proxy"
	ownNodesName = "own-nodes"
	maxLANState  = 1 << 20

	// lanAskTimeout is for a restart, which must not wait long.
	lanAskTimeout = 3 * time.Second

	lanMayBeOpen = "it is not certain that this account's last tailscaled has ended, so its proxies may still be open to the local network. " +
		"Close them again, stop the account, or restart the computer"
)

// lan is what is known about the account's tailscaled. It is guarded by mu.
type lan struct {
	ended bool // there is certainly none, and the rest is empty
	lanTold
	states []protocol.LANState
}

// lanTold is what one tailscaled was told to open.
type lanTold struct {
	addrs                 []lanaddr.Address
	reopens, thisComputer bool
	unknown               bool // any address
}

// beyond reports whether it may have something open that o does not.
func (t lanTold) beyond(o account.Options) bool {
	saved, err := account.ParseLAN(o.LAN)
	return t.unknown || len(t.addrs) > 0 && err != nil ||
		slices.ContainsFunc(t.addrs, func(a lanaddr.Address) bool { return !slices.Contains(saved, a) })
}

func (p process) lanTold() lanTold {
	if !p.LAN {
		return lanTold{}
	}
	t := lanTold{addrs: p.LANAddresses, reopens: p.Options.LANReturn, thisComputer: p.Options.LANThisComputer}
	if t.addrs == nil { // the first version told it all of them
		var err error
		t.addrs, err = account.ParseLAN(p.Options.LAN)
		t.unknown = err != nil
	}
	return t
}

// lanBefore is for a new layer, which has not looked for tailscaled yet.
func (i *Instance) lanBefore() lan {
	p, err := i.recorded()
	if errors.Is(err, fs.ErrNotExist) {
		return lan{ended: true}
	}
	return lan{lanTold: lanToldBy(p, err)}
}

func lanToldBy(p process, err error) lanTold {
	if err != nil {
		return lanTold{unknown: true}
	}
	return p.lanTold()
}

// noteLAN is for a result of find while nothing is followed.
func (i *Instance) noteLAN(p process, err error) {
	now := lan{ended: err == nil && p.PID == 0, lanTold: p.lanTold()}
	if err != nil { // it is not certain whether one runs, or which one
		now.lanTold = lanToldBy(i.recorded())
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	if now.unknown { // the record cannot be read, but this layer may know
		now.addrs, now.reopens, now.thisComputer = i.lan.addrs, i.lan.reopens, i.lan.thisComputer
	}
	i.lan = now
}

// lanGrant is what the first attempt of one start may open without LANReturn.
// Only SetLAN and openLAN make one, and it is never kept.
type lanGrant struct {
	addrs  []lanaddr.Address
	clocks lanaddr.Clocks // from before that was certain; without them nothing opens
}

// lanConfig is tailscaled's, see parseLANConfig there.
type lanConfig struct {
	Addresses    []lanaddr.Address `json:"addresses"`
	Return       bool              `json:"return,omitempty"`
	ThisComputer bool              `json:"this_computer,omitempty"`
	Nodes        string            `json:"nodes"`
	// Clocks are not there with Return. A tailscaled that does not know them
	// does not start with them. Then the next attempt opens nothing.
	Clocks lanaddr.Clocks `json:"clocks,omitempty"`
}

func (c *Config) clocks() (lanaddr.Clocks, error) {
	if c.Clocks != nil {
		return c.Clocks()
	}
	return lanaddr.ReadClocks()
}

// lanEnv tells a new tailscaled what to open, if it may.
func (i *Instance) lanEnv(o account.Options, grant lanGrant) (env []string, told lanTold, err error) {
	if o.LANReturn {
		grant = lanGrant{} // the rest does not matter
	} else if len(grant.clocks) == 0 { // tailscaled would take this for an older layer
		grant.addrs = nil
	}
	if o.LAN == "" || o.ProxyAuth == "" || len(grant.addrs) == 0 && !o.LANReturn {
		return nil, lanTold{}, nil
	}
	addrs, err := account.ParseLAN(o.LAN)
	if err != nil {
		return nil, lanTold{}, err
	}
	if !o.LANReturn {
		addrs = slices.DeleteFunc(addrs, func(a lanaddr.Address) bool { return !slices.Contains(grant.addrs, a) })
	}
	if len(addrs) == 0 {
		return nil, lanTold{}, nil
	}
	if err := i.cfg.ensureOwnNodes(); err != nil {
		return nil, lanTold{}, err
	}
	b, err := json.Marshal(lanConfig{addrs, o.LANReturn, o.LANThisComputer, i.cfg.ownNodesFile(), grant.clocks})
	if err != nil {
		return nil, lanTold{}, err
	}
	// Wrong-password pause on LAN proxies lives in tailscaled (patch 99d);
	// o.LANAuthDelayOff is kept in Options without altering TS_LAN_PROXY JSON.
	return []string{"TS_LAN_PROXY=" + string(b)}, lanTold{addrs: addrs, reopens: o.LANReturn, thisComputer: o.LANThisComputer}, nil
}

// openLAN is for a restart that the user has asked for, right before the old
// tailscaled is stopped. What it says it has open at that moment may be open
// with the next one. An address that has been closed since the last status, or
// is not known, is not.
func (i *Instance) openLAN() (g lanGrant) {
	i.mu.Lock()
	told := i.lan.addrs
	i.mu.Unlock()
	if len(told) == 0 {
		return g
	}
	clocks, err := i.cfg.clocks() // before the question
	var states []protocol.LANState
	if err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), lanAskTimeout)
		defer cancel()
		var slept bool
		if states, slept, err = i.askLAN(ctx); err == nil && !slept {
			err = errors.New("this tailscaled does not check for sleep")
		}
	}
	if err != nil {
		i.logf("nothing stays open to the local network, because what is open now is not certain: %v", err)
		return g
	}
	g.clocks = clocks
	for _, a := range told {
		if slices.ContainsFunc(states, func(s protocol.LANState) bool {
			return s.LANAddress == lanAddress(a) && s.State == protocol.LANOpen
		}) {
			g.addrs = append(g.addrs, a)
		}
	}
	return g
}

// LANChange is what SetLAN changes. A nil field stays. Close is alone.
type LANChange struct {
	Addresses            *[]lanaddr.Address
	Return, ThisComputer *bool
	Close                []netip.Addr // only takes these away, on any interface
}

// withoutLAN only takes addresses away.
func withoutLAN(o *account.Options, closed []netip.Addr) error {
	addrs, err := account.ParseLAN(o.LAN)
	if err != nil {
		return fmt.Errorf("%w. Turn all of them off", err)
	}
	addrs = slices.DeleteFunc(addrs, func(a lanaddr.Address) bool { return slices.Contains(closed, a.Addr) })
	if len(addrs) == 0 {
		o.CloseLAN()
		return nil
	}
	o.LAN, err = account.LANText(addrs)
	return err
}

// SetLAN records the change and restarts tailscaled. With addresses it opens
// them, also if nothing else changes. They must be open to choose: check says
// whether they are. Closing also ends a tailscaled that could not be ended
// before and may still have them open. If that fails, it is an error again.
func (i *Instance) SetLAN(c LANChange, check func([]lanaddr.Address) error, record func(account.Options) error) error {
	i.op.Lock()
	defer i.op.Unlock()
	o := i.options()
	old := o
	opens := c.Addresses != nil && len(*c.Addresses) > 0
	closes := c.Close != nil || c.Addresses != nil && !opens
	var clocks lanaddr.Clocks
	switch {
	case c.Close != nil:
		if c.Addresses != nil || c.Return != nil || c.ThisComputer != nil {
			return errors.New("closing addresses changes nothing else")
		}
		if err := withoutLAN(&o, c.Close); err != nil {
			return err
		}
	case opens:
		if err := i.needRunning(); err != nil {
			return err
		}
		returns := o.LANReturn
		if c.Return != nil {
			returns = *c.Return
		}
		var err error
		if clocks, err = i.cfg.clocks(); err != nil && !returns { // before check
			return fmt.Errorf("nothing is opened, because TailSocks could not notice sleep, after which this can be another network: %w", err)
		}
		if o.ProxyAuth == "" {
			return fmt.Errorf("%w: the proxies are opened to the local network only with a password. Set one first", ErrState)
		}
		if err := check(*c.Addresses); err != nil {
			return err
		}
		text, err := account.LANText(*c.Addresses)
		if err != nil {
			return err
		}
		o.LAN = text
	case c.Addresses != nil:
		o.CloseLAN()
	case o.LAN == "":
		return fmt.Errorf("%w: the proxies are not open to the local network", ErrState)
	}
	if o.LAN != "" {
		if c.Return != nil {
			o.LANReturn = *c.Return
		}
		if c.ThisComputer != nil {
			o.LANThisComputer = *c.ThisComputer
		}
	}
	if o != old || opens {
		if err := record(o); err != nil {
			return err
		}
		i.update(func(v *protocol.Account) {
			i.acc.Options = o
			v.Options = viewOptions(o)
		})
	}
	if i.done == nil {
		if !closes {
			return nil
		}
		return i.endLANLocked(o)
	}
	i.mu.Lock()
	left := closes && !i.lan.ended && i.lan.beyond(o)
	i.mu.Unlock()
	if o == old && !opens && !left {
		return nil
	}
	var grant lanGrant
	if opens {
		grant = lanGrant{*c.Addresses, clocks}
	} else {
		grant = i.openLAN()
	}
	if err := i.stopLocked(); err != nil {
		return err
	}
	i.startLocked(grant)
	return nil
}

// endLANLocked is for closing while nothing is followed: the account is
// stopped, or stopping it has failed. Only a tailscaled that may have more
// open than o is ended.
func (i *Instance) endLANLocked(o account.Options) error {
	p, err := i.find()
	if err == nil {
		i.mu.Lock()
		ended := i.lan.ended
		i.mu.Unlock()
		if p.PID == 0 && ended || p.PID != 0 && !p.lanTold().beyond(o) {
			return nil
		}
	}
	return i.stopLocked() // with the error, if there was one
}

// LANAddresses returns what could be opened now. It opens nothing: the page
// asks for it again and again.
func (i *Instance) LANAddresses() ([]protocol.LANOffer, error) {
	ifaces, err := lanaddr.Read()
	if err != nil {
		return nil, fmt.Errorf("this computer's addresses cannot be read: %w", err)
	}
	offers := []protocol.LANOffer{} // not null
	for _, o := range lanaddr.Offers(ifaces, lanaddr.KindOf) {
		offers = append(offers, protocol.LANOffer{LANAddress: lanAddress(o.Address), Kind: string(o.Kind)})
	}
	return offers, nil
}

func lanAddress(a lanaddr.Address) protocol.LANAddress {
	return protocol.LANAddress{Interface: a.Interface, Address: a.Addr.String()}
}

// LANPortsFree says why the account's ports cannot be opened at a, unless its
// tailscaled has them open there. It opens them as tailscaled would, for a
// moment, and accepts nothing. So it is only for when the user wants to open
// them.
func (i *Instance) LANPortsFree(a lanaddr.Address) error {
	i.mu.Lock()
	ports := []int{i.acc.SocksPort}
	if i.acc.HTTPOn() { // an HTTP proxy that is off has nothing to open
		ports = append(ports, i.acc.HTTPPort)
	}
	open := slices.ContainsFunc(i.lan.states, func(s protocol.LANState) bool {
		return s.LANAddress == lanAddress(a) && s.State == protocol.LANOpen
	})
	i.mu.Unlock()
	if open {
		return nil
	}
	ifaces, err := lanaddr.Read()
	if err != nil {
		return err
	}
	iface, err := lanaddr.Find(ifaces, a)
	if err != nil {
		return err
	}
	for _, port := range ports {
		ln, err := lanaddr.Listen(context.Background(), iface, a.Addr, uint16(port))
		if err != nil {
			return fmt.Errorf("port %d is in use or not allowed at %v: %w", port, a.Addr, err)
		}
		ln.Close()
	}
	return nil
}

// readLAN asks tailscaled what is open. again says that this can change
// without a notification.
func (i *Instance) readLAN(ctx context.Context) (again bool) {
	i.mu.Lock()
	told := len(i.lan.addrs) > 0
	i.mu.Unlock()
	if !told {
		return false
	}
	follow := ctx
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	states, _, err := i.askLAN(ctx)
	if ctx.Err() != nil && err != nil && errors.Is(ctx.Err(), context.Canceled) {
		return false // the account stops
	}
	if err != nil {
		i.logf("what is open to the local network is not known: %v", err)
	}
	starting := slices.ContainsFunc(states, func(s protocol.LANState) bool { return s.Why == "starting" })
	i.mu.Lock()
	if follow.Err() != nil { // follow has made this unknown, and it must stay so
		i.mu.Unlock()
		return false
	}
	old := i.lan.states
	i.lan.states = states
	changed := !slices.Equal(old, states)
	i.mu.Unlock()
	if changed {
		for _, s := range states {
			if s.State == protocol.LANClosed && s.Why != "starting" {
				i.logf("closed to the local network at %s (%s): %s", s.Address, s.Interface, s.Reason)
			}
		}
		i.cfg.OnChange()
	}
	return starting || err != nil
}

// askLAN asks tailscaled for its state. sleepChecked says that it has checked
// for sleep right before it answered, or that sleep does not matter.
func (i *Instance) askLAN(ctx context.Context) (states []protocol.LANState, sleepChecked bool, err error) {
	req, err := http.NewRequestWithContext(ctx, "GET", "http://local-tailscaled.sock"+lanStatePath, nil)
	if err != nil {
		return nil, false, err
	}
	res, err := i.lc.DoLocalRequest(req)
	if err != nil {
		return nil, false, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("tailscaled answered %s", res.Status)
	}
	return parseLANState(io.LimitReader(res.Body, maxLANState))
}

func parseLANState(r io.Reader) (states []protocol.LANState, sleepChecked bool, err error) {
	var answer struct {
		SleepChecked bool `json:"sleep_checked"`
		Addresses    []struct {
			protocol.LANAddress
			Open   *bool  `json:"open"`
			Closed string `json:"closed"`
			Reason string `json:"reason"`
		} `json:"addresses"`
	}
	if err := json.NewDecoder(r).Decode(&answer); err != nil {
		return nil, false, err
	}
	for _, a := range answer.Addresses {
		s := protocol.LANState{LANAddress: a.LANAddress, State: protocol.LANUnknown}
		switch {
		case a.Open == nil:
		case *a.Open:
			s.State = protocol.LANOpen
		default:
			s.State, s.Why, s.Reason = protocol.LANClosed, a.Closed, a.Reason
		}
		states = append(states, s)
	}
	return states, answer.SleepChecked, nil
}

// addLAN needs mu.
func (i *Instance) addLAN(v *protocol.Account) {
	v.LAN, v.LANKnown = viewLAN(i.acc.Options, i.lan, v.Process), true
	if p := i.cfg.ownNodesProblem.Load(); p != nil && v.LAN != nil && v.LAN.Problem == "" {
		v.LAN.Problem = *p
	}
}

// viewLAN says what is known about each address that the user chose, and about
// those that a tailscaled that may still run was told to open. Nil is
// certainly off.
func viewLAN(o account.Options, l lan, process string) *protocol.LAN {
	if o.LAN == "" && (l.ended || len(l.addrs) == 0 && !l.unknown) {
		return nil
	}
	v := &protocol.LAN{
		Addresses:    []protocol.LANState{},
		Return:       o.LANReturn || l.reopens,
		ThisComputer: o.LANThisComputer || l.thisComputer,
	}
	addrs, err := account.ParseLAN(o.LAN)
	if err != nil { // then tailscaled does not start
		v.Problem, addrs = err.Error(), nil
	}
	for _, a := range l.addrs {
		if !slices.Contains(addrs, a) {
			addrs = append(addrs, a)
		}
	}
	followed := process == protocol.ProcessStarting || process == protocol.ProcessRunning
	if !l.ended && !followed && (len(l.addrs) > 0 || l.unknown) {
		v.Problem = lanMayBeOpen
	}
	for _, a := range addrs {
		s := protocol.LANState{LANAddress: lanAddress(a), State: protocol.LANUnknown}
		known := slices.IndexFunc(l.states, func(k protocol.LANState) bool { return k.LANAddress == s.LANAddress })
		told := l.unknown || slices.Contains(l.addrs, a)
		switch {
		case l.ended && process == protocol.ProcessStarting: // about to be told
		case l.ended:
			s.State, s.Why = protocol.LANClosed, protocol.LANWhyStopped
		case !told && o.ProxyAuth == "":
			s.State, s.Why = protocol.LANClosed, protocol.LANWhyPassword
		case !told:
			s.State, s.Why = protocol.LANClosed, protocol.LANWhyRestarted
		case known >= 0:
			s = l.states[known]
		}
		v.Addresses = append(v.Addresses, s)
	}
	return v
}

// The nodes of all accounts are in one file, with a node key and the account's
// ID in each line. Devices of the local network cannot reach them through a
// proxy: netstack would pass them on to this computer's programs. The file is
// also there without a layer, so every daemon can ask it. The keys are public.

func (c *Config) ownNodesFile() string { return filepath.Join(c.Root, ownNodesName) }

// ensureOwnNodes makes the file if there is none, with all nodes that this
// layer has seen. An empty one would hide those that run.
func (c *Config) ensureOwnNodes() error {
	if err := c.writeOwnNodes("", ""); err != nil {
		return fmt.Errorf("the list of this computer's nodes: %w", err)
	}
	return nil
}

// noteNode records the account's node after each status. Until that works, the
// views say that the list may be old.
func (i *Instance) noteNode(st *ipnstate.Status) {
	if st.Self == nil || st.Self.PublicKey.IsZero() {
		return
	}
	// Each time, because the file may be gone.
	err := i.cfg.noteNode(i.acc.ID, st.Self.PublicKey)
	if err == nil { // the file then has the nodes of all accounts
		if i.cfg.ownNodesProblem.Swap(nil) != nil {
			i.cfg.OnChange()
		}
		return
	}
	why := "another account of this computer may be reachable through the proxies from the local network: " + err.Error()
	if old := i.cfg.ownNodesProblem.Swap(&why); old == nil || *old != why {
		i.logf("%s", why)
		i.cfg.OnChange()
	}
}

func (c *Config) noteNode(id string, node key.NodePublic) error {
	return c.writeOwnNodes(id, node.String())
}

// writeOwnNodes also takes id's node, if there is one. What this layer has
// seen is newer than the file, which has the rest from before.
func (c *Config) writeOwnNodes(id, node string) error {
	var accounts []account.Account
	if c.Accounts != nil {
		accounts = c.Accounts() // not with the lock
	}
	c.ownNodesMu.Lock()
	defer c.ownNodesMu.Unlock()
	if id != "" {
		if c.ownNodes == nil {
			c.ownNodes = map[string]string{}
		}
		c.ownNodes[id] = node
	}
	b, readErr := os.ReadFile(c.ownNodesFile())
	if readErr != nil && !errors.Is(readErr, fs.ErrNotExist) {
		return readErr
	}
	nodes := map[string]string{}
	for line := range bytes.Lines(b) {
		if f := strings.Fields(string(line)); len(f) == 2 {
			nodes[f[1]] = f[0]
		}
	}
	maps.Copy(nodes, c.ownNodes)
	if c.Accounts != nil {
		maps.DeleteFunc(nodes, func(known, _ string) bool {
			return known != id && !slices.ContainsFunc(accounts, func(a account.Account) bool { return a.ID == known })
		})
	}
	var want bytes.Buffer
	for _, id := range slices.Sorted(maps.Keys(nodes)) {
		fmt.Fprintf(&want, "%s %s\n", nodes[id], id)
	}
	if readErr == nil && bytes.Equal(b, want.Bytes()) {
		return nil
	}
	err := account.WriteFile(c.ownNodesFile(), want.Bytes())
	// On Windows it cannot be replaced while a daemon reads it.
	for try := 0; err != nil && try < 5; try++ {
		time.Sleep(20 * time.Millisecond)
		err = account.WriteFile(c.ownNodesFile(), want.Bytes())
	}
	return err
}
