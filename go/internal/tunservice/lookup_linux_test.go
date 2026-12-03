package tunservice

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io/fs"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/bropines/tailsocks-desktop/go/internal/netask"
	"github.com/google/nftables/binaryutil"
	"github.com/google/nftables/expr"
)

// The table of a lookup is the block and four rules more, right before DNS is
// dropped. Each wants a socket of root, exactly our mark, one protocol, port
// 53 and an address of its set. The block itself has no such rule.
func TestLookupRules(t *testing.T) {
	if netask.Mark&bypassMask == bypassMark {
		t.Error("the mark is tailscaled's too, so it would pass every port")
	}
	for _, lan := range []bool{false, true} {
		plain, with := blockRules(lan), lookupRules(lan)
		if len(with) != len(plain)+4 {
			t.Fatalf("lan %v: %d rules more", lan, len(with)-len(plain))
		}
		for i, rule := range slices.Concat(with[:2], with[6:]) {
			if len(rule) != len(plain[i]) {
				t.Errorf("lan %v: rule %d of the block is another one", lan, i)
			}
		}
		if verdict, port, _, _ := what(with[6]); verdict != expr.VerdictDrop || !bytes.Equal(port, []byte{0, 53}) {
			t.Errorf("lan %v: they are not right before DNS is dropped", lan)
		}
		seen := map[string]bool{}
		for _, rule := range with[2:6] {
			var set string
			var proto byte
			found := map[string]bool{}
			for i, e := range rule {
				cmp := func() []byte { // what the next part compares with
					if c, is := rule[i+1].(*expr.Cmp); is && c.Op == expr.CmpOpEq {
						return c.Data
					}
					return nil
				}
				switch e := e.(type) {
				case *expr.Meta:
					switch e.Key {
					case expr.MetaKeySKUID:
						found["root"] = bytes.Equal(cmp(), binaryutil.NativeEndian.PutUint32(0))
					case expr.MetaKeyMARK:
						found["mark"] = bytes.Equal(cmp(), binaryutil.NativeEndian.PutUint32(netask.Mark))
					case expr.MetaKeyL4PROTO:
						proto = cmp()[0]
					}
				case *expr.Payload:
					if e.Base == expr.PayloadBaseTransportHeader {
						found["port"] = e.Offset == 2 && bytes.Equal(cmp(), []byte{0, 53})
					}
				case *expr.Lookup:
					set = e.SetName
					before, is := rule[i-1].(*expr.Payload)
					found["address"] = is && before.Base == expr.PayloadBaseNetworkHeader && !e.Invert &&
						(set == lookupSet4 && before.Offset == 16 && before.Len == 4 || set == lookupSet6 && before.Offset == 24 && before.Len == 16)
				case *expr.Verdict:
					found["accepts last"] = e.Kind == expr.VerdictAccept && i == len(rule)-1
				}
			}
			for _, part := range []string{"root", "mark", "port", "address", "accepts last"} {
				if !found[part] {
					t.Errorf("lan %v: a rule without %q: %v", lan, part, found)
				}
			}
			seen[set+string(rune('0'+proto/6))] = true // 6 is TCP, 17 is UDP
		}
		if len(seen) != 4 {
			t.Errorf("lan %v: the rules are for %v", lan, seen)
		}
	}
}

// route is a message of the kernel about a route. It has the parts given.
func route(family, bits, table, kind byte, flags uint32, attrs map[uint16][]byte) syscall.NetlinkMessage {
	rt := syscall.RtMsg{Family: family, Dst_len: bits, Table: table, Type: kind, Flags: flags}
	data := slices.Clone(unsafe.Slice((*byte)(unsafe.Pointer(&rt)), syscall.SizeofRtMsg))
	for k, v := range attrs {
		data = binary.NativeEndian.AppendUint16(data, uint16(4+len(v)))
		data = binary.NativeEndian.AppendUint16(data, k)
		data = append(data, v...)
		for len(data)%4 != 0 {
			data = append(data, 0)
		}
	}
	return syscall.NetlinkMessage{Header: syscall.NlMsghdr{Type: syscall.RTM_NEWROUTE, Len: uint32(syscall.SizeofNlMsghdr + len(data))}, Data: data}
}

func TestParseRoute(t *testing.T) {
	u32 := func(n uint32) []byte { return binary.NativeEndian.AppendUint32(nil, n) }
	const main, unicast = syscall.RT_TABLE_MAIN, syscall.RTN_UNICAST
	for what, tt := range map[string]struct {
		m     syscall.NetlinkMessage
		want  netask.Route
		table int
		ok    bool
	}{
		"IPv4": {route(syscall.AF_INET, 0, main, unicast, 0, map[uint16][]byte{syscall.RTA_OIF: u32(2), syscall.RTA_PRIORITY: u32(600)}),
			netask.Route{Dst: netip.MustParsePrefix("0.0.0.0/0"), Index: 2, Metric: 600}, main, true},
		"IPv6": {route(syscall.AF_INET6, 0, main, unicast, 0, map[uint16][]byte{syscall.RTA_OIF: u32(2)}),
			netask.Route{Dst: netip.MustParsePrefix("::/0"), Index: 2}, main, true},
		"a subnet in another table": {route(syscall.AF_INET, 16, 0, unicast, 0, map[uint16][]byte{
			syscall.RTA_DST: {10, 66, 0, 0}, syscall.RTA_OIF: u32(9), syscall.RTA_TABLE: u32(52)}),
			netask.Route{Dst: netip.MustParsePrefix("10.66.0.0/16"), Index: 9}, 52, true},
		"several ways": {route(syscall.AF_INET, 0, main, unicast, 0, map[uint16][]byte{syscall.RTA_MULTIPATH: make([]byte, 16)}),
			netask.Route{Dst: netip.MustParsePrefix("0.0.0.0/0"), Many: true}, main, true},
		"a next hop with a number": {route(syscall.AF_INET, 0, main, unicast, 0, nil),
			netask.Route{Dst: netip.MustParsePrefix("0.0.0.0/0"), Many: true}, main, true},
		"unreachable":   {m: route(syscall.AF_INET, 0, main, syscall.RTN_UNREACHABLE, 0, nil)},
		"a cached one":  {m: route(syscall.AF_INET, 0, main, unicast, syscall.RTM_F_CLONED, nil)},
		"another kind":  {m: route(syscall.AF_PACKET, 0, main, unicast, 0, nil)},
		"another event": {m: syscall.NetlinkMessage{Header: syscall.NlMsghdr{Type: syscall.NLMSG_DONE}}},
	} {
		r, table, ok, err := parseRoute(tt.m)
		if err != nil || ok != tt.ok || ok && (r != tt.want || table != tt.table) {
			t.Errorf("%s: %+v, table %d, %v, %v", what, r, table, ok, err)
		}
	}
	for what, m := range map[string]syscall.NetlinkMessage{
		"too short":            {Header: syscall.NlMsghdr{Type: syscall.RTM_NEWROUTE}, Data: make([]byte, 4)},
		"a short number":       route(syscall.AF_INET, 0, main, unicast, 0, map[uint16][]byte{syscall.RTA_OIF: {1}}),
		"an address too short": route(syscall.AF_INET, 8, main, unicast, 0, map[uint16][]byte{syscall.RTA_DST: {10}}),
		"the other family":     route(syscall.AF_INET6, 8, main, unicast, 0, map[uint16][]byte{syscall.RTA_DST: {10, 0, 0, 0}}),
		"too many bits":        route(syscall.AF_INET, 33, main, unicast, 0, map[uint16][]byte{syscall.RTA_OIF: u32(2)}),
	} {
		if r, _, _, err := parseRoute(m); err == nil {
			t.Errorf("%s: %+v", what, r)
		}
	}
}

func TestIsCard(t *testing.T) {
	class := t.TempDir()
	for name, parts := range map[string][2]string{
		"eth0": {"1", "device"}, "tun0": {"65534", ""}, "br0": {"1", ""}, "wwan0": {"519", "device"}, "odd": {"", "device"},
	} {
		dir := filepath.Join(class, name)
		ok(t, os.MkdirAll(filepath.Join(dir, parts[1]), 0o700))
		ok(t, os.WriteFile(filepath.Join(dir, "type"), []byte(parts[0]+"\n"), 0o600))
	}
	for name, want := range map[string]bool{"eth0": true, "tun0": false, "br0": false, "wwan0": false, "odd": false, "none": false} {
		if got := isCard(class, name); got != want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// A program that somebody else than root could replace is not started.
func TestOnlyRoot(t *testing.T) {
	const program = "/usr/lib/tailsocks/tailsocks-lookup"
	type file struct {
		mode fs.FileMode
		root bool
	}
	for what, change := range map[string]map[string]file{
		"":                             nil,
		"it is another user's":         {program: {0o755, false}},
		"anybody can write it":         {program: {0o757, true}},
		"its group can write it":       {program: {0o775, true}},
		"it is a folder":               {program: {fs.ModeDir | 0o755, true}},
		"it is a link":                 {program: {fs.ModeSymlink | 0o777, true}},
		"its folder is another user's": {"/usr/lib/tailsocks": {fs.ModeDir | 0o755, false}},
		"anybody can write the top":    {"/": {fs.ModeDir | 0o777, true}},
	} {
		err := onlyRoot(program, func(path string) (fs.FileMode, bool, error) {
			if f, has := change[path]; has {
				return f.mode, f.root, nil
			}
			if path == program {
				return 0o755, true, nil
			}
			return fs.ModeDir | 0o755, true, nil
		})
		if (err == nil) != (what == "") {
			t.Errorf("%q: %v", what, err)
		}
	}
	missing := func(string) (fs.FileMode, bool, error) { return 0, false, fs.ErrNotExist }
	if err := onlyRoot(program, missing); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing: %v", err)
	}
	for _, path := range []string{"tailsocks-lookup", "/usr/../usr/lib/x", "/usr//lib/x"} {
		if err := onlyRoot(path, rootOwned); err == nil {
			t.Errorf("%s is accepted", path)
		}
	}
}

// The kernel's own part, only as root: it takes the table, its way out ends
// by itself, and nothing but this process takes the table for the block.
func TestNFTLookup(t *testing.T) {
	inNetNS(t, func(ns int) {
		n := nft{ns: ns, lookup: new(atomic.Bool)}
		later := nft{ns: ns, lookup: new(atomic.Bool)} // another service
		want := func(when string, n nft, on bool) {
			t.Helper()
			if got, lan, err := n.Blocking(); err != nil || got != on || lan {
				t.Fatalf("%s: Blocking: %v, %v, %v", when, got, lan, err)
			}
		}
		addresses := func() (count int) {
			t.Helper()
			c, err := n.conn()
			ok(t, err)
			sets, err := c.GetSets(n.table())
			ok(t, err)
			for _, s := range sets {
				elements, err := c.GetSetElements(s)
				ok(t, err)
				for _, e := range elements {
					if e.Timeout != netask.Life {
						t.Errorf("an address ends after %v", e.Timeout)
					}
				}
				count += len(elements)
			}
			return count
		}
		network := netask.Network{Servers: []netip.Addr{netip.MustParseAddr("192.168.1.1"), netip.MustParseAddr("fe80::1")}}
		ok(t, n.CloseLookup(false)) // without any table
		want("without a table", n, false)
		ok(t, n.Block(false))
		ok(t, n.CloseLookup(false))
		want("only the block", n, true)
		if err := n.OpenLookup(false, netask.Network{}); err == nil {
			t.Error("it was opened without a server")
		}

		ok(t, n.OpenLookup(false, network))
		want("open", n, true)
		want("open, for another service", later, false)
		if got := addresses(); got != 2 {
			t.Fatalf("%d addresses", got)
		}
		ok(t, n.CloseLookup(false))
		want("closed", n, true)
		want("closed, for another service", later, true)
		if got := addresses(); got != 0 {
			t.Errorf("closed: %d addresses", got)
		}

		// This process ends without closing it.
		ok(t, n.OpenLookup(false, network))
		time.Sleep(netask.Life + time.Second)
		if got := addresses(); got != 0 {
			t.Errorf("after %v: %d addresses", netask.Life, got)
		}
		want("a leftover", later, false)
		ok(t, later.Block(false))
		want("after the next service's start", later, true)

		ok(t, n.OpenLookup(false, network))
		ok(t, later.CloseLookup(false))
		want("closed by another service", later, true)
		ok(t, n.OpenLookup(false, network))
		ok(t, n.Unblock())
		ok(t, n.CloseLookup(false))
		want("after the end of the block", n, false)
	})
}
