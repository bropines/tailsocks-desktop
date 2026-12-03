package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/layertest"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/tailcfg"
	"tailscale.com/types/dnstype"
)

func contains(t *testing.T, text string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(text, p) {
			t.Errorf("%q is not in:\n%s", p, text)
		}
	}
}

func TestNetTestTexts(t *testing.T) {
	ping := protocol.Ping{Status: protocol.PingAnswered, Path: protocol.PathRelay, Addr: "fra", LatencyMS: 12.34}
	for want, p := range map[string]protocol.Ping{
		"12.3 ms through the relay fra":         ping,
		"0.0 ms in a way that is not known":     {Status: protocol.PingAnswered, Path: "new"},
		"no answer":                             {Status: protocol.PingNoAnswer},
		"not sent: peer's node key has expired": {Status: protocol.PingRefused, Error: "peer's node key has expired"},
		"something_new":                         {Status: "something_new"},
	} {
		if got := pingText(p); got != want {
			t.Errorf("%+v: %q, want %q", p, got, want)
		}
	}
	yes, no, ms := true, false, 20.0
	contains(t, netcheckText(protocol.Netcheck{
		UDP: &yes, IPv6: &no, PublicV4: "192.0.2.7", Interface: "wg0", MTU: 1280, MTUNeeded: 1340,
		Relays: []protocol.NetcheckRelay{{ID: 4, Code: "fra", Name: evil, LatencyMS: &ms, Home: true}, {ID: 900}},
	}), "not known, 192.0.2.7", "1280 on wg0, but direct connections need 1340", "20.0 ms", "home", "900", "not measured")
	if text := netcheckText(protocol.Netcheck{MTU: 1500, MTUNeeded: 1340}); strings.Contains(text, "but direct") {
		t.Errorf("1500 is enough: %s", text)
	}

	text := dnsText(protocol.DNS{
		Off: true, MagicDNS: true, Suffix: "example.ts.net", Servers: []protocol.DNSServer{{Addr: "192.0.2.53", WithExitNode: true}},
		Routes: []protocol.DNSRoute{{Domain: evil}}, Proxies: protocol.ProxyDNSExit, Backup: []string{"1.1.1.1"},
	})
	printable(t, text)
	contains(t, text, "on, example.ts.net", "192.0.2.53 (also with", "none of this is in force", "through it 1.1.1.1")
	contains(t, dnsText(protocol.DNS{Proxies: "something new"}), "something new", "DNS servers:     none")
	contains(t, dnsText(protocol.DNS{Proxies: protocol.ProxyDNSTailscaled, Backup: []string{"9.9.9.9"}}), "tailscaled's own resolver", "none 9.9.9.9", "never this computer's DNS")
	contains(t, dnsText(protocol.DNS{Proxies: protocol.ProxyDNSDoH, DoH: "https://dns.example/dns-query"}), "https://dns.example/dns-query", "never this")
	text = dnsAnswerText(protocol.DNSAnswer{
		Code: "NOERROR", Records: []protocol.DNSAnswerRecord{{Name: "a.", Type: "TXT", Value: evil}}, Cut: true, LatencyMS: 5,
	})
	printable(t, text)
	contains(t, text, "NOERROR in 5.0 ms", "There is more", "not known which one")
}

func TestNetTests(t *testing.T) {
	ctl, url := layertest.Control(t)
	ctl.DNSConfig = &tailcfg.DNSConfig{
		Proxied: true, Domains: []string{"test.ts.net"},
		// tailscaled wants one. Nobody is there, and it is not asked.
		Resolvers:    []*dnstype.Resolver{{Addr: "127.0.0.1:1"}},
		Routes:       map[string][]*dnstype.Resolver{"corp.invalid": {}},
		ExtraRecords: []tailcfg.DNSRecord{{Name: "nas.test.ts.net", Value: "100.64.1.1"}},
	}
	c := newCLI(t)
	for _, args := range [][]string{{"ping", "a", "b"}, {"netcheck"}, {"dns"}, {"dns", "a", "b"}} {
		c.fails(exitNotRunning, args, "TailSocks is off")
	}
	for _, args := range [][]string{{"ping", "a"}, {"ping", "a", "b", "--count", "0"}, {"dns", "a", "--type", "A"}, {"dns", "--yes"}} {
		c.fails(exitUsage, args, "tailsocks help")
	}
	id, two := c.add("one", url), c.add("two", url)
	c.fails(exitFailed, []string{"netcheck", "one"}, "stopped")
	key := filepath.Join(t.TempDir(), "key")
	if err := os.WriteFile(key, []byte("any"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"one", "two"} {
		c.ok([]string{"start", name})
		c.ok([]string{"login", name, "--auth-key-file", key}, "connected")
	}
	waitPeers(t, c, id, 1)
	self := c.account(two).Self
	if self == nil {
		t.Fatal("two has no device")
	}

	c.fails(exitFailed, []string{"ping", "one", "nobody"}, "no device")
	c.ok([]string{"ping", "one", self.ID, "--count", "1"}, self.Name+": ", " ms ")
	var p pings
	if err := json.Unmarshal([]byte(c.ok([]string{"ping", "--json", "--count=1", "one", self.ID})), &p); err != nil {
		t.Fatal(err)
	}
	if p.ID != self.ID || len(p.Pings) != 1 || p.Pings[0].Status != protocol.PingAnswered {
		t.Errorf("ping --json: %+v", p)
	}

	var n protocol.Netcheck
	if err := json.Unmarshal([]byte(c.ok([]string{"netcheck", "one", "--json"})), &n); err != nil {
		t.Fatal(err)
	}
	if n.Status != protocol.NetcheckDone || len(n.Relays) != 1 {
		t.Errorf("netcheck --json: %+v", n)
	}

	c.ok([]string{"dns", "one"}, "test.ts.net", "For corp.invalid:", "tailscaled's own resolver", "never this computer's DNS")
	c.fails(exitUsage, []string{"dns", "one", "nas.test.ts.net"}, "nothing was looked up", "no exit node", "--yes")
	c.ok([]string{"dns", "one", "nas.test.ts.net", "--yes"}, "100.64.1.1", "NOERROR")
	// tailscaled answers for a domain without servers itself.
	c.fails(exitFailed, []string{"dns", "one", "missing.corp.invalid", "--yes"}, "NXDOMAIN")
	code, out, errOut := c.run("", "dns", "one", "nas.test.ts.net", "--json")
	var answer protocol.DNSAnswer
	if err := json.Unmarshal([]byte(out), &answer); err != nil || code != exitUsage || len(answer.Ask) != 1 || answer.Code != "" {
		t.Errorf("dns --json without --yes: %d, %+v, %v, %s", code, answer, err, errOut)
	}
}
