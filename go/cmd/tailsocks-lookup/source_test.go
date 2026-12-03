package main

import (
	"net/netip"
	"testing"
)

func TestSourceFor(t *testing.T) {
	var addrs []netip.Addr
	for _, a := range []string{"127.0.0.1", "169.254.1.1", "fe80::20", "192.168.1.20", "fd00::20"} {
		addrs = append(addrs, netip.MustParseAddr(a))
	}
	for server, want := range map[string]string{
		"192.168.1.1": "192.168.1.20", "169.254.9.9": "169.254.1.1", "fe80::1": "fe80::20", "2001:db8::1": "fd00::20",
	} {
		if got, ok := sourceFor(addrs, netip.MustParseAddr(server)); !ok || got.String() != want {
			t.Errorf("%s: %v, %v", server, got, ok)
		}
	}
	if got, ok := sourceFor(addrs[:3], netip.MustParseAddr("192.168.1.1")); ok {
		t.Errorf("without an address: %v", got)
	}
}
