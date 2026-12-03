package tunservice

import (
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/netask"
	"github.com/google/nftables"
	"github.com/google/nftables/binaryutil"
	"github.com/google/nftables/expr"
	"github.com/google/nftables/userdata"
	"golang.org/x/sys/unix"
)

// For one lookup in the network's DNS (docs/TUN.md) another table takes the
// place of the block, in one step, and the block takes its place again after
// it. It is the whole block with four more rules right before DNS is dropped.
// They let a socket out that root made and that has netask.Mark, but only to
// port 53 of the addresses in two sets.
//
// The kernel removes each address from the sets by itself after netask.Life.
// So if this process ends in between, or cannot put the block back, the way
// out closes anyway, and what is left is the block with two empty sets. The
// block without a lookup stays exactly as it was.
const (
	lookupSet4 = "lookup4"
	lookupSet6 = "lookup6"
	lookupTags = "tailsocks lookup "
)

func lookupTag(lan bool, n int) string { return fmt.Sprintf("%s1 lan=%v rule %d", lookupTags, lan, n) }

// lookupRules come after the two for lo and the tunnel.
func lookupRules(lan bool) [][]expr.Any {
	const network, transport = expr.PayloadBaseNetworkHeader, expr.PayloadBaseTransportHeader
	var more [][]expr.Any
	for _, to := range []struct {
		family      byte
		offset, len uint32
		set         string
	}{{unix.NFPROTO_IPV4, 16, 4, lookupSet4}, {unix.NFPROTO_IPV6, 24, 16, lookupSet6}} {
		for _, proto := range []byte{unix.IPPROTO_UDP, unix.IPPROTO_TCP} {
			more = append(more, join2(
				metaIs(expr.MetaKeySKUID, binaryutil.NativeEndian.PutUint32(0)),
				metaIs(expr.MetaKeyMARK, binaryutil.NativeEndian.PutUint32(netask.Mark)),
				family(to.family), l4proto(proto),
				header(transport, 2, expr.CmpOpEq, binaryutil.BigEndian.PutUint16(53)),
				[]expr.Any{
					&expr.Payload{DestRegister: 1, Base: network, Offset: to.offset, Len: to.len},
					&expr.Lookup{SourceRegister: 1, SetName: to.set},
					accept(),
				}))
		}
	}
	return slices.Insert(blockRules(lan), 2, more...)
}

// addLookupSets adds the two sets with their addresses to the same request.
func addLookupSets(c *nftables.Conn, t *nftables.Table, servers []netip.Addr) error {
	for _, s := range []struct {
		name string
		kind nftables.SetDatatype
		v6   bool
	}{{lookupSet4, nftables.TypeIPAddr, false}, {lookupSet6, nftables.TypeIP6Addr, true}} {
		var elements []nftables.SetElement
		for _, a := range servers {
			if a.Is6() == s.v6 {
				elements = append(elements, nftables.SetElement{Key: a.AsSlice(), Timeout: netask.Life})
			}
		}
		set := &nftables.Set{Table: t, Name: s.name, KeyType: s.kind, HasTimeout: true}
		if err := c.AddSet(set, elements); err != nil {
			return err
		}
	}
	return nil
}

// OpenLookup is Looker. If anything goes wrong, it puts the block back.
func (n nft) OpenLookup(lan bool, network netask.Network) error {
	if len(network.Servers) == 0 {
		return errors.New("there is no DNS server to ask")
	}
	n.looking(true) // so that Blocking knows that it is ours
	err := n.put(lan, network.Servers)
	if err == nil {
		return nil
	}
	return errors.Join(err, n.Block(lan))
}

// CloseLookup is Looker. Without a table, or with the ordinary one, there is
// nothing to do: it never sets up a block that is not there.
func (n nft) CloseLookup(lan bool) error {
	n.looking(false)
	c, err := n.conn()
	if err != nil {
		return err
	}
	chains, err := c.ListChainsOfTableFamily(nftables.TableFamilyINet)
	if err != nil {
		return fmt.Errorf("nftables: %w", err)
	}
	for _, ch := range chains {
		if ch.Table.Name != blockTable {
			continue
		}
		rules, err := c.GetRules(ch.Table, ch)
		if err != nil {
			return fmt.Errorf("nftables: %w", err)
		}
		if slices.ContainsFunc(rules, func(r *nftables.Rule) bool {
			tag, _ := userdata.GetString(r.UserData, userdata.TypeComment)
			return strings.HasPrefix(tag, lookupTags)
		}) {
			return n.Block(lan) // it also looks whether the block is there
		}
	}
	return nil
}
