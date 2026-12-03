package server

import (
	"net"
	"net/netip"
	"slices"
	"testing"
	"time"
)

// An account that is logged in has no TCP port beyond this computer (patch
// 99h), but devices still reach its peerapi, see TestTaildrop.
//
// Never run it on a computer that others can reach with a tailscaled without
// that patch: that opens peerapi's port at all addresses.
func TestTailscaledListensOnlyHere(t *testing.T) {
	_, controlURL := localControl(t)
	root := tempRoot(t)
	start(t, root)
	c := connect(t, root)
	a := c.add("a", controlURL)
	c.start(a.ID)
	a = c.login(a.ID)

	var all []string
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		all = tcpListeners(t, a.PID)
		if slices.Contains(all, a.SocksAddr) && slices.Contains(all, a.HTTPAddr) {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("CONTROL: the proxies %s and %s are not in the list: %q", a.SocksAddr, a.HTTPAddr, all)
		}
	}
	for _, name := range all {
		host, _, err := net.SplitHostPort(name)
		if err != nil {
			t.Errorf("%q: %v", name, err)
			continue
		}
		if ip, err := netip.ParseAddr(host); err != nil || !ip.IsLoopback() {
			t.Errorf("tailscaled listens at %s", name)
		}
	}
}
