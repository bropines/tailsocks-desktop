package tvtest

// setup_net.go — which of this device's addresses a setup session (setup.go)
// may listen on, and which addresses a phone may be sent to.

import (
	"cmp"
	"net/netip"
	"slices"
	"strings"
	"sync/atomic"
)

// setupMaxAddrs is how many addresses a code carries: wired, wireless and one
// to spare. Each costs four bytes of a QR code that has to be read off a
// television from across a room.
const setupMaxAddrs = 3

// setupLoopbackOK lets a session listen on, and a phone send to, 127.0.0.1.
// Only the tests set it: they run both ends on one machine.
var setupLoopbackOK atomic.Bool

// setupLocal is one address of this device with the network it is in.
type setupLocal struct {
	name   string
	prefix netip.Prefix // /32 when the mask is not known
}

// setupLANAddr reports whether a is an address of a home or office network:
// IPv4, in a private range (10/8, 172.16/12, 192.168/16) or link-local
// (169.254/16). That leaves out, on purpose, the Tailscale address and
// carrier NAT (100.64/10 is neither), every public address, and IPv6 — a code
// has no room for it, and a LAN without IPv4 is rarer than a television
// without a remote.
func setupLANAddr(a netip.Addr) bool {
	if !a.Is4() {
		return false
	}
	if a.IsLoopback() {
		return setupLoopbackOK.Load()
	}
	return a.IsPrivate() || a.IsLinkLocalUnicast()
}

// setupListenAddrs picks, from this device's addresses, the ones a session
// listens on: LAN addresses only, wired before wireless before the rest, at
// most setupMaxAddrs.
func setupListenAddrs(locals []setupLocal) []netip.Addr {
	rank := func(name string) int {
		switch lower := strings.ToLower(name); {
		case strings.HasPrefix(lower, "eth"), strings.HasPrefix(lower, "en"):
			return 0
		case strings.HasPrefix(lower, "wlan"), strings.HasPrefix(lower, "wl"):
			return 1
		}
		return 2
	}
	sorted := slices.Clone(locals)
	slices.SortStableFunc(sorted, func(a, b setupLocal) int {
		return cmp.Or(
			cmp.Compare(rank(a.name), rank(b.name)),
			cmp.Compare(a.name, b.name),
			a.prefix.Addr().Compare(b.prefix.Addr()),
		)
	})
	var out []netip.Addr
	for _, l := range sorted {
		a := l.prefix.Addr()
		if !setupLANAddr(a) || slices.Contains(out, a) {
			continue
		}
		out = append(out, a)
		if len(out) == setupMaxAddrs {
			break
		}
	}
	return out
}

// setupSourceOK reports whether a connection that arrived at local from
// remote is one a session reads at all. The sender has to be on a local
// network too: a listener bound to a LAN address cannot be reached through
// the tunnel, but a router that forwards a port to it would hand over an
// internet address. And it has to be another device — a connection from the
// address it arrived at, or from another the session listens on, is some
// other app on this one, never a phone.
func setupSourceOK(local, remote netip.Addr, own []netip.Addr) bool {
	if !setupLANAddr(remote) {
		return false
	}
	if local.IsLoopback() {
		// Only a test's session listens here, and its phone is this machine.
		return remote.IsLoopback()
	}
	return remote != local && !slices.Contains(own, remote)
}

// setupSameNetwork reports whether any of this device's local networks holds
// one of the targets. known is false when that cannot be said: the system did
// not list its addresses (listed), or listed one without its mask. A device
// with no IPv4 address on a local network at all — a phone on mobile data —
// is known not to be on the targets' network.
func setupSameNetwork(locals []setupLocal, listed bool, targets []netip.Addr) (same, known bool) {
	if !listed {
		return false, false
	}
	known = true
	for _, l := range locals {
		if !l.prefix.Addr().Is4() {
			continue
		}
		if l.prefix.Bits() >= l.prefix.Addr().BitLen() {
			known = false
			continue
		}
		for _, t := range targets {
			if l.prefix.Contains(t) {
				return true, true
			}
		}
	}
	return false, known
}
