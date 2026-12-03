package doctor

import (
	"net"
	"net/netip"
	"slices"
	"testing"
)

func TestListening(t *testing.T) {
	addr := netip.MustParseAddr
	got := listening([]listener{
		{addr("127.0.0.1"), 5432, 7, "postgres"},
		{netip.Addr{}, 80, 0, ""}, {addr("::"), 80, 8, "nginx"}, // the same port, then with its program
		{addr("0.0.0.0"), 22, 0, ""},
		{addr("::ffff:127.0.0.1"), 3000, 9, "node"},
		// tailscaled connects to 127.0.0.1, so it does not reach these.
		{addr("::1"), 6000, 1, "a"}, {addr("192.168.1.5"), 6001, 1, "a"}, {addr("127.0.0.2"), 6002, 1, "a"},
		{addr("0.0.0.0"), 0, 1, "a"}, {addr("0.0.0.0"), 70000, 1, "a"},
	})
	want := []ListeningPort{{22, ""}, {80, "nginx"}, {3000, "node"}, {5432, "postgres"}}
	if !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

// A port of this test itself, on the real system.
func TestListeningPorts(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	all, _, err := ListeningPorts(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(all, func(l ListeningPort) bool { return l.Port == port && l.Process != "" }) {
		t.Errorf("the port %d of this test is missing, or its program", port)
	}
}
