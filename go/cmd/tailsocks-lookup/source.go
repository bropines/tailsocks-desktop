package main

import "net/netip"

// sourceFor returns the address of the adapter from which server is asked.
// Only Windows needs it. A link-local server is asked from a link-local
// address, every other one from another kind.
func sourceFor(addrs []netip.Addr, server netip.Addr) (source netip.Addr, ok bool) {
	for _, a := range addrs {
		if a.Is4() == server.Is4() && a.IsLinkLocalUnicast() == server.IsLinkLocalUnicast() && !a.IsLoopback() {
			return a, true
		}
	}
	return source, false
}
