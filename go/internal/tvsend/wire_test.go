package tvsend

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/tvsend/tvtest"
)

// The cases are those of Android's appctr/setup_code_test.go. What Android's
// own encoder has made is read here.

const (
	testKey    = "tskey-auth-kTESTtest1CNTRL-AbCdEfGhIjKlMnOpQrStUvWxYz012345"
	testServer = "https://headscale.example.com"
	testRegion = 303
)

var testAddrs = []string{"192.168.1.50", "10.0.0.2", "169.254.10.20"}

func testCode(relay uint16, addrs ...string) string {
	return tvtest.Code(2, bytes.Repeat([]byte{9}, keyLen), bytes.Repeat([]byte{7}, secretLen), relay, addrs...)
}

func TestParse(t *testing.T) {
	for _, relay := range []uint16{0, 1, testRegion, 0xffff} {
		for n := range maxAddrs + 1 {
			if n == 0 && relay == 0 {
				continue
			}
			text := testCode(relay, testAddrs[:n]...)
			for _, text := range []string{text, strings.ToLower(text), "  " + text + "\r\n"} {
				c, err := Parse(text)
				if err != nil {
					t.Fatalf("%d addresses, relay %d: %v", n, relay, err)
				}
				pub, secret, _, addrs := tvtest.Parts(text)
				if !bytes.Equal(c.key(), pub) || !bytes.Equal(c.secret(), secret) || c.Relay() != relay || len(addrs) != n || len(c.Addresses()) != n || len(c.ID()) != 5 {
					t.Errorf("%d addresses, relay %d: %v, %d", n, relay, c.Addresses(), c.Relay())
				}
				if (c.port != 0) != (n > 0) || n > 0 && (c.port < portBase || int(c.port) >= portBase+portCount) {
					t.Errorf("%d addresses: port %d", n, c.port)
				}
			}
		}
	}
	// The first version has the port where the relay is now.
	first := func(port uint16, addrs ...string) string {
		return tvtest.Code(1, bytes.Repeat([]byte{9}, keyLen), bytes.Repeat([]byte{7}, secretLen), port, addrs...)
	}
	for _, port := range []uint16{minPort, 41234} {
		c, err := Parse(first(port, testAddrs...))
		if err != nil || c.version != 1 || c.port != port || c.Relay() != 0 || len(c.Addresses()) != 3 {
			t.Errorf("the first version with port %d: %+v, %v", port, c, err)
		}
	}
	for _, text := range []string{first(0, "10.0.0.1"), first(443, "10.0.0.1"), first(1023, "10.0.0.1"), first(41234, "203.0.113.7"), first(41234)} {
		if c, err := Parse(text); err == nil {
			t.Errorf("the first version: read as %v", c.Addresses())
		}
	}
}

// Nothing wider than Android allows.
func TestParseRefuses(t *testing.T) {
	AllowLoopback(false) // as outside of the tests
	t.Cleanup(func() { AllowLoopback(true) })
	good := testCode(0, "192.168.1.50")
	relay := testCode(testRegion)
	for name, text := range map[string]string{
		"neither an address nor a relay": testCode(0),
		"a public address":               testCode(0, "203.0.113.7"),
		"a public address with a relay":  testCode(testRegion, "203.0.113.7"),
		"a public one among good":        testCode(0, "192.168.1.50", "8.8.8.8"),
		"the tailnet":                    testCode(testRegion, "100.101.102.103"),
		"the edges of private networks":  testCode(0, "172.32.0.1"),
		"this computer":                  testCode(0, "127.0.0.1"),
		"no address in particular":       testCode(0, "0.0.0.0"),
		"broadcast":                      testCode(0, "255.255.255.255"),
		"multicast":                      testCode(0, "224.0.0.251"),
		"the same address twice":         testCode(testRegion, "192.168.1.50", "192.168.1.50"),
		"a digit short":                  relay[:len(relay)-1],
		"a digit long":                   relay + "0",
		"more than the bytes hold":       prefix + strings.Repeat("Z", digits[0]),
		"a sign":                         prefix + "+" + strings.Repeat("1", digits[0]-1),
		"another script":                 "ТSP2:" + good[5:],
		"a folded letter":                "tſp2:" + good[5:],
		"a digit from elsewhere":         good[:30] + "٣" + good[31:],
		"a space inside":                 good[:30] + " " + good[31:],
		"a link":                         "tailsocks://setup?c=" + good,
		"much too long":                  strings.Repeat(prefix, 500),
		"a key":                          testKey,
		"nothing":                        "",
	} {
		if c, err := Parse(text); err == nil {
			t.Errorf("%s: read as %v, relay %d", name, c.Addresses(), c.Relay())
		}
	}
	for _, text := range []string{"TSP3:" + good[5:], "tsp10:whatever", "TSP0:1"} {
		if _, err := Parse(text); !errors.Is(err, ErrVersion) {
			t.Errorf("%q: %v", text, err)
		}
	}
	for text, want := range map[string]error{"TSP2:": ErrMalformed, "TSP1:": ErrMalformed, "TSP:": ErrNotCode, "TSP1234:A": ErrNotCode} {
		if _, err := Parse(text); !errors.Is(err, want) {
			t.Errorf("%q: %v, want %v", text, err, want)
		}
	}
}

func TestBundle(t *testing.T) {
	long := bytes.Repeat([]byte("k"), maxKey)
	for _, b := range []Bundle{
		{Key: []byte("k")},
		{Key: []byte(testKey)},
		{Key: []byte(testKey), Server: testServer, Name: "Laptop"},
		{Key: long, Server: "https://" + strings.Repeat("a", maxServer-12) + ".com", Name: strings.Repeat("я", maxNameBytes/2)},
	} {
		plain, err := b.encode()
		if err != nil {
			t.Fatal(err)
		}
		key, server, name, err := tvtest.Bundle(plain)
		if err != nil || key != string(b.Key) || server != b.Server || name != CleanName(b.Name) {
			t.Errorf("Android reads %d, %q, %q: %v", len(key), server, name, err)
		}
	}
	for name, c := range map[string]struct {
		b    Bundle
		want error
	}{
		"no key":            {Bundle{}, ErrKey},
		"a key too long":    {Bundle{Key: append(long, 'k')}, ErrKey},
		"a key with spaces": {Bundle{Key: []byte("a b")}, ErrKey},
		"another script":    {Bundle{Key: []byte("ключ")}, ErrKey},
		"a token":           {Bundle{Key: []byte("tskey-api-k-s")}, ErrAPI},
		"a bad server":      {Bundle{Key: []byte("k"), Server: "hs.example.com"}, ErrServer},
	} {
		if _, err := c.b.encode(); !errors.Is(err, c.want) || strings.Contains(err.Error(), "k-s") {
			t.Errorf("%s: %v", name, err)
		}
	}
	// How long they are says nothing about what is in them.
	bare, _ := Bundle{Key: []byte(testKey)}.encode()
	full, _ := Bundle{Key: []byte(testKey), Server: testServer, Name: "Laptop"}.encode()
	if len(bare) != padBlock || len(full) != padBlock {
		t.Errorf("bundles of %d and %d bytes", len(bare), len(full))
	}
}

func TestServer(t *testing.T) {
	for _, s := range []string{"", testServer, "http://192.168.1.2:8080", "https://hs.example.com/base/", "https://[fd00::1]:8443", "https://xn--e1afmkfd.example"} {
		if err := CheckServer(s); err != nil {
			t.Errorf("%q: %v", s, err)
		}
	}
	for _, s := range []string{
		"hs.example.com", "//hs.example.com", "ftp://hs.example.com", "https://", "https:///path", "https:hs.example.com",
		"https://user@hs.example.com", "https://user:pw@hs.example.com", "https://hs.example.com?x=1", "https://hs.example.com?",
		"https://hs.example.com#frag", "https://hs.example.com/a b", "https://hs.example.com\n", "https://пример.example",
		"javascript:alert(1)", "https://" + strings.Repeat("a", maxServer) + ".com", "https://hs.example.com:port",
	} {
		if err := CheckServer(s); !errors.Is(err, ErrServer) {
			t.Errorf("%q: %v", s, err)
		}
	}
}

func TestCleanName(t *testing.T) {
	for in, want := range map[string]string{
		"  Laptop\n":                    "Laptop",
		"Laptop\x00 9\x1b[31m":          "Laptop 9[31m",
		"evil‮gnp.exe":                  "evilgnp.exe",
		"zero​width":                    "zerowidth",
		"bad\xffutf8":                   "badutf8",
		"\n\t ":                         "",
		strings.Repeat("😀", 100):        strings.Repeat("😀", maxNameBytes/4),
		strings.Repeat("a", 31) + " b":  strings.Repeat("a", 31),
		strings.Repeat("я", 40) + "end": strings.Repeat("я", maxNameRunes),
	} {
		if got := CleanName(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// What goes over the network has nothing that can be used, and an answer only
// counts for its own request and at its own place.
func TestSeal(t *testing.T) {
	tv := tvtest.Start(t, tvtest.Options{NoLAN: true, Region: testRegion})
	code, err := Parse(tv.Status().Payload)
	if err != nil {
		t.Fatal(err)
	}
	plain, _ := Bundle{Key: []byte(testKey), Server: testServer}.encode()
	request, x, err := code.seal(plain)
	if err != nil {
		t.Fatal(err)
	}
	if len(request) != headerLen+padBlock+sealOverhead {
		t.Errorf("a request of %d bytes", len(request))
	}
	for what, part := range map[string][]byte{"the key": []byte(testKey), "the server": []byte(testServer), "the secret": code.secret(), "the TV's key": code.key()} {
		if bytes.Contains(request, part) {
			t.Errorf("the request has %s", what)
		}
	}
	_, other, err := code.seal(plain)
	if err != nil || slices.Equal(other.replyKey, x.replyKey) || other.digest == x.digest {
		t.Errorf("two requests are the same: %v", err)
	}

	reply, err := tvtest.Reply(tv, request, saysHeld)
	if err != nil {
		t.Fatal(err)
	}
	if kind, ok := x.check(reply, saysHeld); !ok || kind != saysHeld {
		t.Errorf("CONTROL: the right answer is %#x, %v", kind, ok)
	}
	if _, ok := x.check(reply, saysConfirmed, saysRejected); ok {
		t.Error("an answer passed for the decision")
	}
	if _, ok := other.check(reply, saysHeld); ok {
		t.Error("an answer passed for another request")
	}
	if _, ok := x.check(reply[:len(reply)-1], saysHeld); ok {
		t.Error("a short answer passed")
	}
	for i := range reply {
		wrong := bytes.Clone(reply)
		wrong[i] ^= 0x10
		if _, ok := x.check(wrong, saysHeld, saysHeld^0x10); ok {
			t.Errorf("an answer with another byte %d passed", i)
		}
	}
	keys, err := code.RelayKeys()
	if got := tv.RelayKeys(); err != nil || got.Node != keys.Node || got.PSK != keys.PSK {
		t.Errorf("the keys of the tunnel are not those of the TV: %v", err)
	}
	if id := tv.Status().ID; id == "" || id != code.ID() {
		t.Errorf("the session is called %q here and %q on the TV", code.ID(), id)
	}
}

// A point of small order is no key of a TV.
func TestSealRefusesABadKey(t *testing.T) {
	code, err := Parse(tvtest.Code(2, make([]byte, keyLen), make([]byte, secretLen), 1))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := code.seal(make([]byte, padBlock)); err == nil {
		t.Error("it was sealed")
	}
}

func FuzzParse(f *testing.F) {
	for _, text := range []string{testCode(testRegion), testCode(0, testAddrs...), "TSP1:", "TSP999:", "tsp2:" + strings.Repeat("0", 78), " \n"} {
		f.Add(text)
	}
	f.Fuzz(func(t *testing.T, text string) {
		c, err := Parse(text)
		if err != nil {
			return
		}
		if len(c.addrs) == 0 && c.relay == 0 || len(c.addrs) > 0 && c.port < minPort {
			t.Fatalf("%q leads nowhere", text)
		}
		for i, a := range c.addrs {
			if !lanAddr(a) || slices.Contains(c.addrs[:i], a) {
				t.Fatalf("%q leads to %v", text, c.addrs)
			}
		}
	})
}
