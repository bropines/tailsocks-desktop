package netask

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

func TestCheckName(t *testing.T) {
	for _, good := range []string{"headscale.example.", "headscale.", "a-b_c.1x.", "HEAD.example."} {
		if err := CheckName(good); err != nil {
			t.Errorf("%s: %v", good, err)
		}
	}
	for _, bad := range []string{"", ".", "headscale.example", "a..b.", ".a.", "a b.", "a\x00.", "пример.", "192.168.1.5.", "::1.",
		"a/b.", strings.Repeat("a", 64) + ".", strings.Repeat("a.", 128)} {
		if err := CheckName(bad); err == nil {
			t.Errorf("%q is accepted", bad)
		}
	}
}

func TestUsable(t *testing.T) {
	for a, want := range map[string]bool{
		"192.168.1.5": true, "10.1.2.3": true, "100.64.1.2": true, "192.0.2.1": true, "fd00::1": true, "2001:db8::1": true,
		"127.0.0.1": false, "::1": false, "0.0.0.0": false, "::": false, "224.0.0.1": false, "ff02::1": false, "169.254.1.1": false,
		"fe80::1": false, "255.255.255.255": false, "240.1.1.1": false, "100.100.100.100": false, "fd7a:115c:a1e0::53": false,
		"::ffff:192.168.1.5": false, "fd00::1%eth0": false,
	} {
		if got := Usable(ip(a)); got != want {
			t.Errorf("%s: %v", a, got)
		}
	}
	if Usable(netip.Addr{}) {
		t.Error("no address is usable")
	}
}

var laptop = Network{Interface: "eth0", Index: 2, Servers: ips("192.168.1.1", "fe80::1"), Addrs: ips("192.168.1.20")}

func TestQuestion(t *testing.T) {
	q, err := NewQuestion("Headscale.Example", laptop)
	if err != nil || q.Name != name {
		t.Fatalf("%+v, %v", q, err)
	}
	line, err := q.Line()
	if err != nil || strings.Count(string(line), "\n") != 1 {
		t.Fatalf("%q, %v", line, err)
	}
	gone := make(chan struct{})
	r, w := io.Pipe()
	go w.Write(line)
	got, err := ReadQuestion(r, func() { close(gone) })
	if err != nil || got.Name != name || got.Interface != "eth0" || got.Index != 2 || !slices.Equal(got.Servers, q.Servers) || !slices.Equal(got.Addrs, q.Addrs) {
		t.Fatalf("%+v, %v", got, err)
	}
	select {
	case <-gone:
		t.Error("the program would end while the service is there")
	default:
	}
	w.Close() // the service has ended
	<-gone

	base := strings.TrimSpace(string(line))
	for what, text := range map[string]string{
		"nothing": "", "no line": base, "text": "x\n", "two values": base + "{}\n",
		"a field of its own":   strings.Replace(base, "{", `{"port":5353,`, 1) + "\n",
		"a search domain":      strings.Replace(base, name, "headscale.example", 1) + "\n",
		"no server":            strings.Replace(base, `["192.168.1.1","fe80::1"]`, `[]`, 1) + "\n",
		"four servers":         strings.Replace(base, `["192.168.1.1",`, `["192.168.1.1","10.0.0.1","10.0.0.2",`, 1) + "\n",
		"loopback":             strings.Replace(base, "192.168.1.1", "127.0.0.53", 1) + "\n",
		"100.100.100.100":      strings.Replace(base, "192.168.1.1", "100.100.100.100", 1) + "\n",
		"a zone":               strings.Replace(base, "fe80::1", "fe80::1%eth9", 1) + "\n",
		"no interface":         strings.Replace(base, `"interface":"eth0"`, `"interface":""`, 1) + "\n",
		"no interface number":  strings.Replace(base, `"index":2`, `"index":0`, 1) + "\n",
		"more than a question": strings.Repeat("x", 2*MaxLine) + "\n",
	} {
		if _, err := ReadQuestion(strings.NewReader(text), func() {}); err == nil {
			t.Errorf("%s is accepted", what)
		}
	}
}

func TestParseAnswer(t *testing.T) {
	own := ips("192.168.1.20")
	got, err := ParseAnswer([]byte(`{"addresses":["192.168.1.5","192.168.1.5","192.168.1.20","fd00::5"]}`+"\n"), own)
	if err != nil || !slices.Equal(got, ips("192.168.1.5", "fd00::5")) {
		t.Errorf("a good answer: %v, %v", got, err)
	}
	if _, err := ParseAnswer([]byte(`{"error":"no such name"}`+"\n"), own); err == nil || !strings.Contains(err.Error(), "no such name") {
		t.Errorf("the reason: %v", err)
	}
	for what, text := range map[string]string{
		"nothing": "", "no line": `{"addresses":["192.168.1.5"]}`, "nothing found": "{}\n", "text": "x\n",
		"two lines":       `{"addresses":["192.168.1.5"]}` + "\n{}\n",
		"two values":      `{"addresses":["192.168.1.5"]} {}` + "\n",
		"another field":   `{"addresses":["192.168.1.5"],"name":"x"}` + "\n",
		"both":            `{"addresses":["192.168.1.5"],"error":"x"}` + "\n",
		"no address":      `{"addresses":["x"]}` + "\n",
		"a bad one":       `{"addresses":["192.168.1.5","127.0.0.1"]}` + "\n",
		"a zone":          `{"addresses":["fd00::5%eth0"]}` + "\n",
		"only our own":    `{"addresses":["192.168.1.20"]}` + "\n",
		"too many":        `{"addresses":["10.0.0.1","10.0.0.2","10.0.0.3","10.0.0.4","10.0.0.5","10.0.0.6","10.0.0.7","10.0.0.8","10.0.0.9"]}` + "\n",
		"too much of it":  `{"error":"` + strings.Repeat("x", MaxLine) + `"}` + "\n",
		"spaces after it": `{"addresses":["192.168.1.5"]}` + "\n ",
	} {
		if got, err := ParseAnswer([]byte(text), own); err == nil {
			t.Errorf("%s: %v", what, got)
		}
	}
}

func prefix(s string) netip.Prefix { return netip.MustParsePrefix(s) }

// Made-up computers. The tunnel has an exit node's routes and a subnet route
// that a device in the tailnet has announced.
var (
	wifi   = Link{Name: "wlan0", Index: 3, Real: true, Addrs: ips("192.168.1.20", "fe80::20")}
	wired  = Link{Name: "eth0", Index: 2, Real: true, Addrs: ips("10.0.0.20")}
	other  = Link{Name: "wg0", Index: 7, Addrs: ips("10.9.0.2")} // another VPN
	tunnel = Link{Name: "tailsocks0", Index: 9, Tunnel: true, Real: true, Addrs: ips("100.101.1.1")}
	lo     = Link{Name: "lo", Index: 1, Addrs: ips("127.0.0.1", "::1")}

	behind = []Route{{Dst: prefix("0.0.0.0/0"), Index: 9}, {Dst: prefix("0.0.0.0/1"), Index: 9}, {Dst: prefix("128.0.0.0/1"), Index: 9},
		{Dst: prefix("::/0"), Index: 9}, {Dst: prefix("10.66.0.0/16"), Index: 9}}
	all = []Link{lo, wired, wifi, other, tunnel}
)

func TestChoose(t *testing.T) {
	v4 := func(index int, metric uint64) Route {
		return Route{Dst: prefix("0.0.0.0/0"), Index: index, Metric: metric}
	}
	v6 := func(index int, metric uint64) Route { return Route{Dst: prefix("::/0"), Index: index, Metric: metric} }
	for what, tt := range map[string]struct {
		routes []Route
		want   int // 0 is not certain
	}{
		"one":                            {[]Route{v4(3, 600)}, 3},
		"both families":                  {[]Route{v4(3, 600), v6(3, 1024)}, 3},
		"IPv6 alone":                     {[]Route{v6(2, 1)}, 2},
		"the lowest metric":              {[]Route{v4(3, 600), v4(2, 100)}, 2},
		"the tunnel's has the best":      {[]Route{v4(9, 0), v4(3, 600)}, 3},
		"another VPN's has the best":     {[]Route{v4(7, 0), v4(3, 600)}, 3},
		"the same one twice":             {[]Route{v4(3, 600), v4(3, 600)}, 3},
		"a tie":                          {[]Route{v4(3, 600), v4(2, 600)}, 0},
		"IPv4 and IPv6 differ":           {[]Route{v4(3, 600), v6(2, 100)}, 0},
		"only a VPN":                     {[]Route{v4(7, 0)}, 0},
		"an interface that is not known": {[]Route{v4(42, 0)}, 0},
		"several ways at once":           {[]Route{v4(3, 600), {Dst: prefix("0.0.0.0/0"), Many: true}}, 0},
		"no default route":               {[]Route{{Dst: prefix("10.0.0.0/8"), Index: 2}}, 0},
		"nothing":                        {nil, 0},
	} {
		l, err := Choose(all, append(slices.Clone(behind), tt.routes...))
		if (err == nil) != (tt.want != 0) || l.Index != tt.want {
			t.Errorf("%s: %+v, %v", what, l, err)
		}
	}
}

func TestFind(t *testing.T) {
	routes := append(slices.Clone(behind), Route{Dst: prefix("0.0.0.0/0"), Index: 3, Metric: 600})
	for what, tt := range map[string]struct {
		servers []netip.Addr
		want    []netip.Addr
	}{
		"a router":      {ips("192.168.1.1"), ips("192.168.1.1")},
		"public ones":   {ips("192.0.2.53", "2001:db8::53"), ips("192.0.2.53", "2001:db8::53")},
		"the carrier's": {ips("100.64.0.1"), ips("100.64.0.1")},
		"link-local":    {ips("fe80::1"), ips("fe80::1")},
		"the first three": {ips("192.0.2.1", "192.0.2.2", "192.0.2.2", "192.0.2.3", "192.0.2.4"),
			ips("192.0.2.1", "192.0.2.2", "192.0.2.3")},
		"some may never be asked": {ips("127.0.0.53", "::1", "100.100.100.100", "fd7a:115c:a1e0::53", "192.168.1.20", "100.101.1.1",
			"10.9.0.2", "10.66.1.1", "224.0.0.1", "0.0.0.0", "192.0.2.9"), ips("192.0.2.9")},
		"IPv4 inside IPv6":       {ips("::ffff:127.0.0.1", "::ffff:192.0.2.9"), ips("192.0.2.9")},
		"only our own":           {ips("127.0.0.53", "100.100.100.100"), nil},
		"only behind the tunnel": {ips("10.66.1.1"), nil},
		"Windows' placeholders":  {ips("fec0:0:0:ffff::1", "fec0:0:0:ffff::2", "fec0:0:0:ffff::3"), nil},
		"none":                   {nil, nil},
	} {
		n, err := Find(all, routes, func(l Link) ([]netip.Addr, error) {
			if l.Name != wifi.Name {
				t.Errorf("%s: the servers of %s are asked", what, l.Name)
			}
			return tt.servers, nil
		})
		if (err == nil) != (tt.want != nil) || !slices.Equal(n.Servers, tt.want) {
			t.Errorf("%s: %v, %v", what, n.Servers, err)
		}
		if err == nil && (n.Interface != "wlan0" || n.Index != 3 || !slices.Contains(n.Own, ip("100.101.1.1")) || !slices.Contains(n.Own, ip("10.9.0.2"))) {
			t.Errorf("%s: %+v", what, n)
		}
	}
	if _, err := Find(all, routes, func(Link) ([]netip.Addr, error) { return nil, errors.New("asking failed") }); err == nil {
		t.Error("an error becomes certain")
	}
	if _, err := Find(all, nil, func(Link) ([]netip.Addr, error) {
		t.Error("the servers are asked without a network")
		return nil, nil
	}); err == nil {
		t.Error("no network is certain")
	}
}

func TestParseResolvectl(t *testing.T) {
	for out, want := range map[string][]netip.Addr{
		"Link 3 (wlan0): 192.168.1.1 fe80::1%3 fd00::1\n": ips("192.168.1.1", "fe80::1", "fd00::1"),
		"Link 3 (wlan0): fe80::1%wlan0":                   ips("fe80::1"),
		"Link 3 (wlan0):\n":                               nil,
	} {
		if got, err := ParseResolvectl(out, wifi); err != nil || !slices.Equal(got, want) {
			t.Errorf("%q: %v, %v", out, got, err)
		}
	}
	for _, out := range []string{
		"", "Global: 192.168.1.1", "Link 2 (eth0): 192.168.1.1", "Link 3 (wlan0)", "Failed to connect to the bus",
		"Link 3 (wlan0): 192.168.1.1#dns.example", "Link 3 (wlan0): 192.168.1.1:5353", "Link 3 (wlan0): fe80::1%2",
		"Link 3 (wlan0): 192.168.1.1\nLink 4 (x): 10.0.0.1",
	} {
		if got, err := ParseResolvectl(out, wifi); err == nil {
			t.Errorf("%q: %v", out, got)
		}
	}
}

func TestParseNmcli(t *testing.T) {
	for out, want := range map[string][]netip.Addr{
		"IP4.DNS[1]:192.168.1.1\nIP4.DNS[2]:192.0.2.53\nIP6.DNS[1]:fe80::1\n": ips("192.168.1.1", "192.0.2.53", "fe80::1"),
		"IP4.DNS:\nIP6.DNS:\n": nil,
		"":                     nil,
	} {
		if got, err := ParseNmcli(out, wifi); err != nil || !slices.Equal(got, want) {
			t.Errorf("%q: %v, %v", out, got, err)
		}
	}
	for _, out := range []string{
		"Error: Device 'wlan0' not found.", "IP4.DNS[1]:", "IP4.DNS[x]:192.168.1.1", "IP4.DNS[0]:192.168.1.1", "IP4.ADDRESS[1]:192.168.1.20/24",
		"IP6.DNS[1]:fe80\\:\\:1", "IP4.DNS:192.168.1.1 | 192.168.1.2",
	} {
		if got, err := ParseNmcli(out, wifi); err == nil {
			t.Errorf("%q: %v", out, got)
		}
	}
}

// server is a DNS server that writes what reply returns. A nil reply is no
// answer. It records every question.
type server struct {
	mu    sync.Mutex
	asked []string // "udp 192.168.1.1 TypeA"
	reply func(network string, server netip.Addr, question []byte) [][]byte
}

func (s *server) dial(_ context.Context, network string, to netip.Addr) (net.Conn, error) {
	client, remote := net.Pipe()
	go func() {
		defer remote.Close()
		buf := make([]byte, maxUDP)
		n, err := remote.Read(buf)
		if err != nil {
			return
		}
		q := buf[:n]
		if network == "tcp" {
			if n < 2 || int(binary.BigEndian.Uint16(q)) != n-2 {
				return
			}
			q = q[2:]
		}
		var m dnsmessage.Message
		if m.Unpack(q) != nil || len(m.Questions) != 1 || m.Questions[0].Name.String() != name {
			panic("a question for something else") // also if it is another name
		}
		s.mu.Lock()
		s.asked = append(s.asked, network+" "+to.String()+" "+m.Questions[0].Type.String())
		s.mu.Unlock()
		for _, r := range s.reply(network, to, q) {
			if network == "tcp" {
				r = append(binary.BigEndian.AppendUint16(nil, uint16(len(r))), r...)
			}
			if _, err := remote.Write(r); err != nil {
				return
			}
		}
		io.Copy(io.Discard, remote) // until the client closes it
	}()
	return client, nil
}

func (s *server) took() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.asked
	s.asked = nil
	slices.Sort(out)
	return out
}

// reply answers a question with its own ID. change may spoil it.
func reply(q []byte, change func(*dnsmessage.Message)) []byte {
	var m dnsmessage.Message
	if err := m.Unpack(q); err != nil {
		panic(err)
	}
	m.Response, m.RecursionAvailable = true, true
	if m.Questions[0].Type == dnsmessage.TypeA {
		m.Answers = []dnsmessage.Resource{a(name, "192.168.1.5")}
	} else {
		m.Answers = []dnsmessage.Resource{aaaa(name, "fd00::5")}
	}
	if change != nil {
		change(&m)
	}
	b, err := m.Pack()
	if err != nil {
		panic(err)
	}
	return b
}

func TestAsk(t *testing.T) {
	q, err := NewQuestion("headscale.example", laptop)
	if err != nil {
		t.Fatal(err)
	}
	first, second := ip("192.168.1.1"), ip("fe80::1")
	both := ips("192.168.1.5", "fd00::5")
	wrong := func(m *dnsmessage.Message) {
		m.ID++
		m.Answers[0] = a(name, "192.0.2.66")
	}
	for what, tt := range map[string]struct {
		reply func(network string, server netip.Addr, q []byte) [][]byte
		want  []netip.Addr
		asked []string
	}{
		"the first answers": {func(_ string, _ netip.Addr, q []byte) [][]byte { return [][]byte{reply(q, nil)} },
			both, []string{"udp 192.168.1.1 TypeA", "udp 192.168.1.1 TypeAAAA"}},
		"others answer first": {func(_ string, _ netip.Addr, q []byte) [][]byte {
			return [][]byte{{1}, reply(q, wrong), make([]byte, maxUDP), reply(q, nil)}
		}, both, []string{"udp 192.168.1.1 TypeA", "udp 192.168.1.1 TypeAAAA"}},
		"only others answer": {func(_ string, to netip.Addr, q []byte) [][]byte {
			if to == first {
				return slices.Repeat([][]byte{reply(q, wrong)}, maxPackets+5)
			}
			return [][]byte{reply(q, nil)}
		}, both, []string{"udp 192.168.1.1 TypeA", "udp 192.168.1.1 TypeAAAA", "udp fe80::1 TypeA", "udp fe80::1 TypeAAAA"}},
		"the first is silent": {func(_ string, to netip.Addr, q []byte) [][]byte {
			if to == first {
				return nil
			}
			return [][]byte{reply(q, nil)}
		}, both, []string{"udp 192.168.1.1 TypeA", "udp 192.168.1.1 TypeAAAA", "udp fe80::1 TypeA", "udp fe80::1 TypeAAAA"}},
		"no such name is final": {func(_ string, _ netip.Addr, q []byte) [][]byte {
			return [][]byte{reply(q, func(m *dnsmessage.Message) { m.RCode, m.Answers = dnsmessage.RCodeNameError, nil })}
		}, nil, []string{"udp 192.168.1.1 TypeA", "udp 192.168.1.1 TypeAAAA"}},
		"over TCP": {func(network string, _ netip.Addr, q []byte) [][]byte {
			if network == "udp" {
				return [][]byte{reply(q, func(m *dnsmessage.Message) { m.Truncated = true })}
			}
			return [][]byte{reply(q, nil)}
		}, both, []string{"tcp 192.168.1.1 TypeA", "tcp 192.168.1.1 TypeAAAA", "udp 192.168.1.1 TypeA", "udp 192.168.1.1 TypeAAAA"}},
		"IPv4 alone": {func(_ string, to netip.Addr, q []byte) [][]byte {
			if to == second || len(q) > 0 && q[len(q)-3] == byte(dnsmessage.TypeAAAA) {
				return [][]byte{reply(q, func(m *dnsmessage.Message) { m.RCode = dnsmessage.RCodeServerFailure })}
			}
			return [][]byte{reply(q, nil)}
		}, ips("192.168.1.5"), []string{"udp 192.168.1.1 TypeA", "udp 192.168.1.1 TypeAAAA", "udp fe80::1 TypeAAAA"}},
	} {
		synctest.Test(t, func(t *testing.T) {
			s := &server{reply: tt.reply}
			start := time.Now()
			got := Ask(t.Context(), q, s.dial)
			if !slices.Equal(got.Addresses, tt.want) || (got.Error == "") != (tt.want != nil) {
				t.Errorf("%s: %+v", what, got)
			}
			if asked := s.took(); !slices.Equal(asked, tt.asked) {
				t.Errorf("%s: asked %q, want %q", what, asked, tt.asked)
			}
			if d := time.Since(start); d > askTime {
				t.Errorf("%s: it took %v", what, d)
			}
		})
	}

	// With nobody there, it ends in time, and each server is asked once.
	synctest.Test(t, func(t *testing.T) {
		s := &server{reply: func(string, netip.Addr, []byte) [][]byte { return nil }}
		start := time.Now()
		if got := Ask(t.Context(), q, s.dial); got.Error == "" || time.Since(start) > askTime {
			t.Errorf("%+v after %v", got, time.Since(start))
		}
		if n := len(s.took()); n != 2*len(q.Servers) {
			t.Errorf("%d questions", n)
		}
	})
}

// The same numbers again and again would let others guess them.
func TestRandom(t *testing.T) {
	seen := map[int]bool{}
	for range 50 {
		n, err := RandomPort()
		if err != nil || n < 1024 || n > 65535 {
			t.Fatalf("%d, %v", n, err)
		}
		seen[n] = true
	}
	if len(seen) < 40 {
		t.Errorf("only %d different ports", len(seen))
	}
	ids := map[uint16]bool{}
	for range 10 {
		s := &server{reply: func(_ string, _ netip.Addr, q []byte) [][]byte {
			ids[binary.BigEndian.Uint16(q)] = true
			return [][]byte{reply(q, nil)}
		}}
		if _, err := exchange(t.Context(), "udp", ip("192.0.2.1"), name, dnsmessage.TypeA, s.dial); err != nil {
			t.Fatal(err)
		}
	}
	if len(ids) < 8 {
		t.Errorf("only %d different IDs", len(ids))
	}
}
