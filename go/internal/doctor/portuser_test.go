package doctor

import (
	"net/netip"
	"testing"
)

func TestPortUser(t *testing.T) {
	own, all, other := netip.MustParseAddr("127.0.0.1"), netip.MustParseAddr("0.0.0.0"), netip.MustParseAddr("::1")
	list := []listener{
		{all, 1, 0, ""}, {own, 1, 7, "python3"}, // the second one says more
		{netip.Addr{}, 2, 0, ""},
		{other, 3, 8, "not in the way"},
		{own, 4, 9, ""},
		{own, 5, 0, "only a name"},
	}
	for port, want := range map[int]struct {
		used bool
		who  string
	}{
		1: {true, "python3 (PID 7)"},
		2: {true, ""},
		3: {false, ""},
		4: {true, "a program (PID 9)"},
		5: {true, "only a name"},
		6: {false, ""},
	} {
		if used, who := portUser(port, list); used != want.used || who != want.who {
			t.Errorf("port %d: %v, %q, want %+v", port, used, who, want)
		}
	}
}
