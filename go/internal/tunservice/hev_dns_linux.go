package tunservice

import (
	"fmt"
	"strconv"

	"github.com/bropines/tailsocks-desktop/go/internal/hev"
	"github.com/google/nftables"
	"github.com/google/nftables/binaryutil"
	"github.com/google/nftables/expr"
	"github.com/google/nftables/userdata"
	"golang.org/x/sys/unix"
)

// The DNS guard of TUN via hev on Linux: one nftables table of our own that
// drops DNS (53 and 853, UDP and TCP) leaving through any interface but
// loopback and hev's tunnel, unless the owner's socket sends it.
//
// Why: the rules "pref 5190 oif <iface> lookup main" let every socket that is
// bound to a physical interface out past the tunnel, so that the account's
// tailscaled, which binds its own (patch 99p), is not caught in its tunnel.
// systemd-resolved binds its socket for each link to that link. When the
// uplink has "~." too (resolvectl domain wan0 '~.', networkd's Domains=~.,
// some NetworkManager and VPN setups), resolved asks every "~." link, ours
// and the uplink, and its question went out on the uplink to the network's
// resolver: 5 of 5 names in the PC run of 03.12 (Ubuntu 26.04), as the user
// systemd-resolve. Without "~." the reverse lookups of the uplink's own
// addresses still went there.
//
// Why not routing: a rule that sends DNS into table 8420 does not hold a
// bound socket. With IPv4 the kernel, when a bound socket's lookup fails
// (the blackhole), takes the destination for one on the link and sends it
// out of the bound interface anyway (ip_route_output_key_hash_rcu), so the
// router of the local network, the usual DNS server, still gets it; with
// IPv6 the blackhole does not match a bound socket and the next rule, 5190,
// lets it out. A filter after routing sees the interface that the packet
// really leaves by.
//
// Why not resolved's settings of the other links: restoring them exactly is
// not possible (resolvectl revert also drops what NetworkManager set, and it
// sets it again whenever it likes), and they would not stop a program that
// binds a DNS socket by itself.
//
// The owner is let out because the account's tailscaled runs as the owner
// and its own DNS forwarder, for the DNS servers of the tailnet, uses bound
// sockets; its other programs' bound sockets go out by 5190 anyway (the
// same known limitation as macOS: the kernel cannot tell tailscaled from
// the owner's other programs). Every other user, root and
// systemd-resolve too, and packets without a socket, are dropped.
//
// The kernel keeps the table when the service ends, and forgets it with a
// restart of the computer, like the rules; the service sets it up as part of
// the guard, before hev starts, and removes it with the guard.
const (
	hevDNSTable = "tailsocks_hev"
	hevDNSChain = "dns"
)

// hevDNSTag is in every rule, so that On can tell our complete table, for
// this owner, from one that another program has changed.
func hevDNSTag(uid uint32, n int) string {
	return fmt.Sprintf("tailsocks hev dns 1 uid=%d rule %d", uid, n)
}

// hevDNSPorts are DNS and DNS over TLS (TCP) and over QUIC (UDP).
var hevDNSPorts = []uint16{53, 853}

// hevDNSRules is the whole chain. Its policy accepts: it only drops DNS.
func hevDNSRules(uid uint32) [][]expr.Any {
	rules := [][]expr.Any{
		append(metaIs(expr.MetaKeyOIFNAME, ifname("lo")), accept()),
		append(metaIs(expr.MetaKeyOIFNAME, ifname(hev.LinuxTun)), accept()),
		// A packet without a socket does not match, and is dropped below.
		append(metaIs(expr.MetaKeySKUID, binaryutil.NativeEndian.PutUint32(uid)), accept()),
	}
	for _, proto := range []byte{unix.IPPROTO_UDP, unix.IPPROTO_TCP} {
		for _, port := range hevDNSPorts {
			rules = append(rules, join2(l4proto(proto),
				header(expr.PayloadBaseTransportHeader, 2, expr.CmpOpEq, binaryutil.BigEndian.PutUint16(port)),
				[]expr.Any{&expr.Counter{}, &expr.Verdict{Kind: expr.VerdictDrop}}))
		}
	}
	return rules
}

// hevUID is the owner of a guard as a UID.
func hevUID(g HevGuard) (uint32, error) {
	uid, err := strconv.ParseUint(g.Owner, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("the owner %q is not a UID, so DNS past the tunnel cannot be closed", g.Owner)
	}
	return uint32(uid), nil
}

// hevDNS is the table in one network namespace: ours, or with ns a test's.
type hevDNS struct{ ns int }

func (n hevDNS) conn() (*nftables.Conn, error) {
	if n.ns != 0 {
		return nftables.New(nftables.WithNetNSFd(n.ns))
	}
	return nftables.New()
}

func (hevDNS) table() *nftables.Table {
	return &nftables.Table{Name: hevDNSTable, Family: nftables.TableFamilyINet}
}

// Put puts the whole table in place of an old one in one step, and sees that
// it is there.
func (n hevDNS) Put(uid uint32) error {
	c, err := n.conn()
	if err != nil {
		return fmt.Errorf("nftables: %w", err)
	}
	t := n.table()
	c.AddTable(t) // so that deleting it cannot fail
	c.DelTable(t)
	c.AddTable(t)
	policy := nftables.ChainPolicyAccept
	chain := c.AddChain(&nftables.Chain{
		Name: hevDNSChain, Table: t, Type: nftables.ChainTypeFilter,
		Hooknum: nftables.ChainHookPostrouting, Priority: nftables.ChainPriorityRef(blockPriority), Policy: &policy,
	})
	for i, exprs := range hevDNSRules(uid) {
		c.AddRule(&nftables.Rule{Table: t, Chain: chain, Exprs: exprs,
			UserData: userdata.AppendString(nil, userdata.TypeComment, hevDNSTag(uid, i))})
	}
	if err := c.Flush(); err != nil {
		return fmt.Errorf("nftables: %w", err)
	}
	if on, err := n.On(uid); err != nil || !on {
		return fmt.Errorf("nftables took the DNS guard, but it is not there: %v", err)
	}
	return nil
}

// Remove removes the table; it is no error if it is not there.
func (n hevDNS) Remove() error {
	c, err := n.conn()
	if err != nil {
		return fmt.Errorf("nftables: %w", err)
	}
	t := n.table()
	c.AddTable(t)
	c.DelTable(t)
	if err := c.Flush(); err != nil {
		return fmt.Errorf("nftables: %w", err)
	}
	return nil
}

// On is true only for the complete table of this owner: the chain where it
// must be, with all rules in order.
func (n hevDNS) On(uid uint32) (bool, error) {
	c, err := n.conn()
	if err != nil {
		return false, fmt.Errorf("nftables: %w", err)
	}
	chains, err := c.ListChainsOfTableFamily(nftables.TableFamilyINet)
	if err != nil {
		return false, fmt.Errorf("nftables: %w", err)
	}
	var chain *nftables.Chain
	for _, ch := range chains {
		if ch.Table.Name == hevDNSTable && ch.Name == hevDNSChain {
			chain = ch
		}
	}
	if chain == nil || chain.Hooknum == nil || *chain.Hooknum != *nftables.ChainHookPostrouting ||
		chain.Policy == nil || *chain.Policy != nftables.ChainPolicyAccept ||
		chain.Priority == nil || *chain.Priority != blockPriority {
		return false, nil
	}
	rules, err := c.GetRules(chain.Table, chain)
	if err != nil {
		return false, fmt.Errorf("nftables: %w", err)
	}
	want := hevDNSRules(uid)
	if len(rules) != len(want) {
		return false, nil
	}
	for i, r := range rules {
		tag, _ := userdata.GetString(r.UserData, userdata.TypeComment)
		if tag != hevDNSTag(uid, i) || len(r.Exprs) != len(want[i]) {
			return false, nil
		}
	}
	return true, nil
}
