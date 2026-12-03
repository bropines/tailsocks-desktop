package tunservice

import (
	"context"
	"fmt"
	"net/netip"
	"sync/atomic"

	"github.com/google/nftables"
	"github.com/google/nftables/binaryutil"
	"github.com/google/nftables/expr"
	"github.com/google/nftables/userdata"
	"golang.org/x/sys/unix"
)

// The block is one nftables table of our own with one chain. A packet that
// leaves this computer, sent by a program here or passed on for a container,
// goes through the chain last, after routing and address translation, and is
// dropped unless a rule accepts it. A chain can only take away: what it
// accepts, every other table can still drop, and nothing that another table
// accepts gets past it. So no rule of another program is read or changed.
//
// The kernel keeps the table when our processes end. It is gone after a
// restart of the computer, so Boot sets it up again before the network.
//
// Not covered: frames that a bridge passes on without routing (a virtual
// machine bridged to the network card), and packet sockets, which need
// root's rights.
const (
	blockTable = "tailsocks_block"
	blockChain = "out"
	// After source address translation (100), so that the interface and the
	// addresses are final.
	blockPriority = 300

	// tailscaled marks its own sockets with this, and only it is let out
	// past the tunnel (upstream's TailscaleBypassMark). Setting a mark needs
	// CAP_NET_ADMIN, and a network namespace of a user's own loses it on
	// the way here.
	bypassMask = 0xff0000
	bypassMark = 0x80000
)

// blockTag is in every rule, so that Blocking can tell our complete table from
// one that another program has changed. It changes with the rules.
func blockTag(lan bool, n int) string {
	return fmt.Sprintf("tailsocks block 2 lan=%v rule %d", lan, n)
}

// lanNets is what Android's exit node kill switch takes for the local network
// (netip's IsPrivate and IsLinkLocalUnicast).
var lanNets = []netip.Prefix{
	netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.168.0.0/16"),
	netip.MustParsePrefix("169.254.0.0/16"),
	netip.MustParsePrefix("fc00::/7"),
	netip.MustParsePrefix("fe80::/10"),
}

func ifname(name string) []byte {
	b := make([]byte, unix.IFNAMSIZ)
	copy(b, name)
	return b
}

func accept() expr.Any { return &expr.Verdict{Kind: expr.VerdictAccept} }

func metaIs(key expr.MetaKey, data []byte) []expr.Any {
	return []expr.Any{
		&expr.Meta{Key: key, Register: 1},
		&expr.Cmp{Op: expr.CmpOpEq, Register: 1, Data: data},
	}
}

func family(f byte) []expr.Any  { return metaIs(expr.MetaKeyNFPROTO, []byte{f}) }
func l4proto(p byte) []expr.Any { return metaIs(expr.MetaKeyL4PROTO, []byte{p}) }

// header compares bytes of the network or transport header.
func header(base expr.PayloadBase, offset uint32, op expr.CmpOp, data []byte) []expr.Any {
	return []expr.Any{
		&expr.Payload{DestRegister: 1, Base: base, Offset: offset, Len: uint32(len(data))},
		&expr.Cmp{Op: op, Register: 1, Data: data},
	}
}

// to matches the destination address.
func to(p netip.Prefix) []expr.Any {
	fam, offset := byte(unix.NFPROTO_IPV4), uint32(16)
	if p.Addr().Is6() {
		fam, offset = unix.NFPROTO_IPV6, 24
	}
	addr := p.Masked().Addr().AsSlice()
	mask := make([]byte, len(addr))
	for i := range p.Bits() {
		mask[i/8] |= 0x80 >> (i % 8)
	}
	return append(family(fam),
		&expr.Payload{DestRegister: 1, Base: expr.PayloadBaseNetworkHeader, Offset: offset, Len: uint32(len(addr))},
		&expr.Bitwise{SourceRegister: 1, DestRegister: 1, Len: uint32(len(addr)), Mask: mask, Xor: make([]byte, len(addr))},
		&expr.Cmp{Op: expr.CmpOpEq, Register: 1, Data: addr},
	)
}

func join2(parts ...[]expr.Any) (all []expr.Any) {
	for _, p := range parts {
		all = append(all, p...)
	}
	return all
}

// blockRules is the whole block. The chain drops what none of them accepts.
func blockRules(lan bool) [][]expr.Any {
	const network, transport = expr.PayloadBaseNetworkHeader, expr.PayloadBaseTransportHeader
	icmp6 := func(first, last, hops byte) []expr.Any {
		return join2(family(unix.NFPROTO_IPV6), l4proto(unix.IPPROTO_ICMPV6),
			header(transport, 0, expr.CmpOpGte, []byte{first}),
			header(transport, 0, expr.CmpOpLte, []byte{last}),
			// With this hop limit no router passes it on.
			header(network, 7, expr.CmpOpEq, []byte{hops}),
			[]expr.Any{accept()})
	}
	rules := [][]expr.Any{
		// This computer itself.
		append(metaIs(expr.MetaKeyOIFNAME, ifname("lo")), accept()),
		// Our tunnel. Only root can make an interface with this name.
		append(metaIs(expr.MetaKeyOIFNAME, ifname(tunName)), accept()),
	}
	// No DNS past the tunnel, also not from tailscaled's own sockets: its
	// resolver at 100.100.100.100 answers other programs, and with "allow LAN
	// access" its kill switch lets it ask a server in the local network,
	// which would ask the internet for us (tsdial.dialOneUser ends in
	// SystemDial there). tailscaled looks up the names that it needs itself,
	// of control and the relays, without its mark or over HTTPS, so nothing
	// of its own goes this way. While no exit node is selected, there is no
	// block and this does not apply.
	for _, proto := range []byte{unix.IPPROTO_UDP, unix.IPPROTO_TCP} {
		for _, port := range []uint16{53, 853} {
			rules = append(rules, join2(l4proto(proto),
				header(transport, 2, expr.CmpOpEq, binaryutil.BigEndian.PutUint16(port)),
				[]expr.Any{&expr.Counter{}, &expr.Verdict{Kind: expr.VerdictDrop}}))
		}
	}
	rules = append(rules,
		// Our tailscaled: a socket of root with tailscaled's mark. A packet
		// without a socket does not match.
		append(metaIs(expr.MetaKeySKUID, binaryutil.NativeEndian.PutUint32(0)),
			&expr.Meta{Key: expr.MetaKeyMARK, Register: 1},
			&expr.Bitwise{SourceRegister: 1, DestRegister: 1, Len: 4,
				Mask: binaryutil.NativeEndian.PutUint32(bypassMask), Xor: binaryutil.NativeEndian.PutUint32(0)},
			&expr.Cmp{Op: expr.CmpOpEq, Register: 1, Data: binaryutil.NativeEndian.PutUint32(bypassMark)},
			accept()),
		// DHCP, from the client's port, which needs root: 68 to 67.
		join2(family(unix.NFPROTO_IPV4), l4proto(unix.IPPROTO_UDP),
			header(transport, 0, expr.CmpOpEq, []byte{0, 68, 0, 67}), []expr.Any{accept()}),
		// DHCPv6: 546 to 547 at all servers of the link.
		join2(to(netip.MustParsePrefix("ff02::1:2/128")), l4proto(unix.IPPROTO_UDP),
			header(transport, 0, expr.CmpOpEq, []byte{2, 34, 2, 35}), []expr.Any{accept()}),
		// Neighbour discovery: router solicitation to neighbour advertisement.
		icmp6(133, 136, 255),
		// Without the reports of our groups, a switch may not pass
		// neighbour discovery on to us (MLD: 130 to 132, and 143).
		icmp6(130, 132, 1),
		icmp6(143, 143, 1),
	)
	if lan {
		// Its DNS is closed above.
		for _, p := range lanNets {
			rules = append(rules, append(to(p), accept()))
		}
	}
	return append(rules, []expr.Any{&expr.Counter{}, &expr.Verdict{Kind: expr.VerdictDrop}})
}

// nft is the block in one network namespace: ours, or with ns a test's.
type nft struct {
	ns     int
	lookup *atomic.Bool // a lookup may be open; nil if there are none
}

// BlockLimits is Limited. The rule for tailscaled wants its mark, and what it
// sends into the tunnel has none, so it cannot leave any other way.
func (nft) BlockLimits() []string {
	return append(EveryBlockLimits(), LimitBootNeedsUnit, LimitGapAfterRemoval, LimitRootWithOurMark, LimitBridgedFrames,
		LimitLookupException)
}

func (n nft) conn() (*nftables.Conn, error) {
	if n.ns != 0 {
		return nftables.New(nftables.WithNetNSFd(n.ns))
	}
	return nftables.New()
}

func (n nft) table() *nftables.Table {
	return &nftables.Table{Name: blockTable, Family: nftables.TableFamilyINet}
}

// looking says whether the table of a lookup may be there, see OpenLookup.
func (n nft) looking(on bool) {
	if n.lookup != nil {
		n.lookup.Store(on)
	}
}

// Block also takes the place of the table of a lookup.
func (n nft) Block(lan bool) error {
	n.looking(false)
	return n.put(lan, nil)
}

// put puts the whole table in place of an old one in one step: there is no
// moment without it or with half of it. servers are for one lookup.
func (n nft) put(lan bool, servers []netip.Addr) error {
	c, err := n.conn()
	if err != nil {
		return err
	}
	t := n.table()
	c.AddTable(t) // so that deleting it cannot fail
	c.DelTable(t)
	c.AddTable(t)
	drop := nftables.ChainPolicyDrop
	chain := c.AddChain(&nftables.Chain{
		Name: blockChain, Table: t, Type: nftables.ChainTypeFilter,
		Hooknum: nftables.ChainHookPostrouting, Priority: nftables.ChainPriorityRef(blockPriority), Policy: &drop,
	})
	rules, tag := blockRules(lan), blockTag
	if len(servers) > 0 {
		rules, tag = lookupRules(lan), lookupTag
		if err := addLookupSets(c, t, servers); err != nil {
			return fmt.Errorf("nftables: %w", err)
		}
	}
	for i, exprs := range rules {
		c.AddRule(&nftables.Rule{Table: t, Chain: chain, Exprs: exprs,
			UserData: userdata.AppendString(nil, userdata.TypeComment, tag(lan, i))})
	}
	if err := c.Flush(); err != nil {
		return fmt.Errorf("nftables: %w", err)
	}
	// The kernel has confirmed it, but see it once more as others do.
	if on, has, err := n.Blocking(); err != nil || !on || has != lan {
		return fmt.Errorf("nftables took the block, but it is not there: %v", err)
	}
	return nil
}

func (n nft) Unblock() error {
	c, err := n.conn()
	if err != nil {
		return err
	}
	t := n.table()
	c.AddTable(t)
	c.DelTable(t)
	if err := c.Flush(); err != nil {
		return fmt.Errorf("nftables: %w", err)
	}
	return nil
}

// Blocking is true only for the complete block: the chain where it must be,
// dropping by itself, with all rules in order.
func (n nft) Blocking() (on, lan bool, err error) {
	c, err := n.conn()
	if err != nil {
		return false, false, err
	}
	chains, err := c.ListChainsOfTableFamily(nftables.TableFamilyINet)
	if err != nil {
		return false, false, fmt.Errorf("nftables: %w", err)
	}
	var chain *nftables.Chain
	for _, ch := range chains {
		if ch.Table.Name == blockTable && ch.Name == blockChain {
			chain = ch
		}
	}
	if chain == nil || chain.Hooknum == nil || *chain.Hooknum != *nftables.ChainHookPostrouting ||
		chain.Policy == nil || *chain.Policy != nftables.ChainPolicyDrop ||
		chain.Priority == nil || *chain.Priority != blockPriority {
		return false, false, nil
	}
	rules, err := c.GetRules(chain.Table, chain)
	if err != nil {
		return false, false, fmt.Errorf("nftables: %w", err)
	}
	same := func(want [][]expr.Any, wantTag func(bool, int) string, lan bool) bool {
		same := len(rules) == len(want)
		for i := 0; same && i < len(rules); i++ {
			tag, _ := userdata.GetString(rules[i].UserData, userdata.TypeComment)
			same = tag == wantTag(lan, i) && len(rules[i].Exprs) == len(want[i])
		}
		return same
	}
	for _, lan := range []bool{false, true} {
		// That of a lookup counts only while this process has one. Another
		// one is what an earlier service left, and is not our block.
		if same(blockRules(lan), blockTag, lan) ||
			n.lookup != nil && n.lookup.Load() && same(lookupRules(lan), lookupTag, lan) {
			return true, lan, nil
		}
	}
	return false, false, nil
}

// BlockEvents reports every change of any nftables table, also our own.
func (n nft) BlockEvents(ctx context.Context) <-chan struct{} {
	out := make(chan struct{}, 1)
	go func() {
		c, err := n.conn()
		if err != nil {
			return // Blocking is asked from time to time anyway
		}
		mon := nftables.NewMonitor()
		events, err := c.AddMonitor(mon)
		if err != nil {
			return
		}
		defer mon.Close()
		for {
			select {
			case <-ctx.Done():
				return
			case _, ok := <-events:
				if !ok {
					return
				}
				select {
				case out <- struct{}{}:
				default:
				}
			}
		}
	}()
	return out
}
