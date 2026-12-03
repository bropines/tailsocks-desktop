package cat

import (
	"net/netip"
	"reflect"
	"slices"
	"strings"
	"testing"

	"tailscale.com/tailcfg"
	"tailscale.com/types/key"
)

// The cases are those of TestTcParseMappings in Android's
// appctr/tailcat_test.go (c2224f4b), except for port 0.
func TestParseForwards(t *testing.T) {
	behind := Forward{Listen: 3001, Target: netip.MustParseAddrPort("192.168.1.5:3001")}
	behind6 := Forward{Listen: 5555, Target: netip.MustParseAddrPort("[fd7a::1]:5555")}
	for text, want := range map[string][]Forward{
		"8080":                    {{Listen: 8080, Port: 8080}},
		"18080:8080":              {{Listen: 18080, Port: 8080}},
		"3001:192.168.1.5:3001":   {behind},
		"5555:[fd7a::1]:5555":     {behind6},
		" 8080,18080:80\n\t22:22": {{Listen: 8080, Port: 8080}, {Listen: 18080, Port: 80}, {Listen: 22, Port: 22}},
		"":                        nil,
	} {
		got, err := ParseForwards(text)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %+v, %v", text, got, err)
		}
		again, err := ParseForwards(FormatForwards(got))
		if err != nil || !reflect.DeepEqual(again, want) {
			t.Errorf("%q becomes %q: %+v, %v", text, FormatForwards(got), again, err)
		}
	}
	for _, text := range []string{
		"0", "0:8080", "8080:0", "65536", "-1", "x", "x:8080", "8080:x", "8080:host:80", "8080:192.168.1.5", "8080:192.168.1.5:0",
		"8080:", ":8080", "8080, 8080:81", "8080:[fe80::1%eth0]:80", strings.Repeat("x", 100),
	} {
		if got, err := ParseForwards(text); err == nil || got != nil || len(err.Error()) > 120 {
			t.Errorf("%q: %+v, %v", text, got, err)
		}
	}
	var many []string
	for p := range maxItems + 1 {
		many = append(many, FormatForwards([]Forward{{Listen: p + 1, Port: p + 1}}))
	}
	if _, err := ParseForwards(strings.Join(many[1:], " ")); err != nil {
		t.Errorf("CONTROL: %v", err)
	}
	if _, err := ParseForwards(strings.Join(many, " ")); err == nil {
		t.Error("there is no limit")
	}
}

func TestParsePorts(t *testing.T) {
	if got, err := ParsePorts("8080, 22 8080\n443"); err != nil || !slices.Equal(got, []int{22, 443, 8080}) {
		t.Errorf("%v, %v", got, err)
	}
	for _, text := range []string{"0", "65536", "22-25", "ssh", "1.5"} {
		if got, err := ParsePorts(text); err == nil {
			t.Errorf("%q: %v", text, got)
		}
	}
}

// An error must never repeat a private key that was pasted by mistake.
func TestParseKeys(t *testing.T) {
	private := key.NewNode()
	text, err := private.MarshalText()
	if err != nil {
		t.Fatal(err)
	}
	one, two := private.Public().String(), key.NewNode().Public().String()
	if got, err := ParseKeys(one + ",\n" + two + " " + one); err != nil || !slices.Equal(got, []string{one, two}) {
		t.Errorf("%v, %v", got, err)
	}
	for _, wrong := range []string{string(text), one[:20], "x", key.NodePublic{}.String()} {
		got, err := ParseKeys(one + " " + wrong)
		if err == nil || got != nil {
			t.Errorf("%q: %v", wrong, got)
		} else if strings.Contains(err.Error(), wrong) || !strings.Contains(err.Error(), "number 2") {
			t.Errorf("%q: %v", wrong, err)
		}
	}
}

// Nothing lets everybody in but exactly that choice.
func TestCheckAccess(t *testing.T) {
	one := key.NewNode().Public().String()
	for _, tt := range []struct {
		access string
		allow  []string
		ok     bool
	}{
		{Listed, []string{one}, true},
		{Anyone, nil, true},
		{Listed, nil, false},
		{Listed, []string{""}, false},
		{Listed, []string{key.NodePublic{}.String()}, false},
		{Anyone, []string{one}, false},
		{"", nil, false},
		{"", []string{one}, false},
		{"ANYONE", nil, false},
	} {
		if err := CheckAccess(tt.access, tt.allow); (err == nil) != tt.ok {
			t.Errorf("%q with %d keys: %v", tt.access, len(tt.allow), err)
		}
	}
}

func relay(nodes ...*tailcfg.DERPNode) *tailcfg.DERPRegion {
	return &tailcfg.DERPRegion{RegionID: 1, Nodes: nodes}
}

func TestConfigCheck(t *testing.T) {
	text, err := key.NewNode().MarshalText()
	if err != nil {
		t.Fatal(err)
	}
	public := key.NewNode().Public().String()
	client := func(f func(c *Config)) Config {
		c := Config{
			Kind: Client, Key: string(text), Address: "tcx", Forwards: []Forward{{Listen: 8080, Port: 80}},
			Socks: 1080, SocksUser: "user", SocksPassword: "password",
		}
		f(&c)
		return c
	}
	server := func(f func(c *Config)) Config {
		c := Config{
			Kind: Server, Key: string(text), PSK: "psk:01", Ports: []int{22}, Access: Listed, Allow: []string{public},
			Relay: relay(&tailcfg.DERPNode{HostName: "derp.lan"}),
		}
		f(&c)
		return c
	}
	for n, c := range []Config{
		client(func(*Config) {}),
		client(func(c *Config) { c.Socks, c.SocksUser, c.SocksPassword = 0, "", "" }),
		client(func(c *Config) { c.Forwards = nil }),
		server(func(*Config) {}),
		server(func(c *Config) { c.Access, c.Allow = Anyone, nil }),
		client(func(c *Config) { c.Forwards, c.Socks, c.UDPForwards = nil, 0, []Forward{{Listen: 5353, Port: 53}} }),
		client(func(c *Config) { c.UDPForwards = []Forward{{Listen: 8080, Port: 53}} }), // TCP has it
		client(func(c *Config) { c.UDPRelays = "/x/tailcat-1." }),
		server(func(c *Config) { c.Ports, c.UDPPorts = nil, []int{53} }),
	} {
		if err := c.Check(); err != nil {
			t.Errorf("good %d: %v", n, err)
		}
	}
	for n, c := range []Config{
		client(func(c *Config) { c.Key = "privkey:secret" }),
		client(func(c *Config) { c.Kind = "" }),
		client(func(c *Config) { c.Address = "" }),
		client(func(c *Config) { c.Address = strings.Repeat("x", MaxAddress+1) }),
		client(func(c *Config) { c.Forwards, c.Socks = nil, 0 }),
		client(func(c *Config) { c.SocksPassword = "" }), // the proxy would be open
		client(func(c *Config) { c.SocksUser = "" }),
		client(func(c *Config) { c.SocksPassword = strings.Repeat("x", 256) }),
		client(func(c *Config) { c.Socks = 8080 }),
		client(func(c *Config) { c.Forwards[0].Listen = 0 }),
		client(func(c *Config) { c.Forwards[0].Port = 0 }),
		client(func(c *Config) { c.Ports = []int{22} }),
		client(func(c *Config) { c.Relay = relay() }),
		server(func(c *Config) { c.Allow = nil }), // nobody, and not everybody
		server(func(c *Config) { c.Access = "" }),
		server(func(c *Config) { c.Access = Anyone }),
		server(func(c *Config) { c.Ports = nil }), // nil is every port for the library
		server(func(c *Config) { c.Ports = []int{0} }),
		server(func(c *Config) { c.PSK = "" }),
		server(func(c *Config) { c.PSK = "psk:0000" }),
		server(func(c *Config) { c.Relay = nil }), // the library would look for one
		server(func(c *Config) { c.Address = "tcx" }),
		server(func(c *Config) { c.Socks = 1080 }),
		client(func(c *Config) { c.UDPForwards = []Forward{{Listen: 1080, Port: 53}} }), // SOCKS5 has it
		client(func(c *Config) { c.UDPForwards = []Forward{{Listen: 53, Port: 53}, {Listen: 53, Port: 54}} }),
		client(func(c *Config) { c.UDPForwards = []Forward{{Listen: 53}} }),
		client(func(c *Config) { c.UDPPorts = []int{53} }),
		server(func(c *Config) { c.Ports, c.UDPPorts = nil, nil }),
		server(func(c *Config) { c.UDPPorts = []int{70000} }),
		server(func(c *Config) { c.UDPForwards = []Forward{{Listen: 53, Port: 53}} }),
		server(func(c *Config) { c.UDPRelays = "/x/tailcat-1." }),
	} {
		if err := c.Check(); err == nil {
			t.Errorf("wrong %d is taken", n)
		} else if strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), string(text)) {
			t.Errorf("wrong %d: %v", n, err)
		}
	}
}

func TestRelays(t *testing.T) {
	r := relay(
		&tailcfg.DERPNode{HostName: "derp.example", IPv4: "192.0.2.1", IPv6: "none"},
		&tailcfg.DERPNode{HostName: "derp.lan", DERPPort: 8443, CertName: "other.example"},
		&tailcfg.DERPNode{HostName: "derp.example", DERPPort: 443},
	)
	want := []string{"derp.example (192.0.2.1)", "derp.lan:8443 (certificate: other.example)", "derp.example"}
	if got := Relays(r); !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
	if err := CheckRelay(r); err != nil || Insecure(r) || Insecure(nil) || Relays(nil) != nil {
		t.Errorf("%v, insecure %v", err, Insecure(r))
	}
	r.Nodes[1].InsecureForTests = true
	if !Insecure(r) {
		t.Error("one server without the check is enough")
	}
	for n, wrong := range []*tailcfg.DERPRegion{
		nil, relay(), relay((*tailcfg.DERPNode)(nil)), relay(&tailcfg.DERPNode{}),
		relay(&tailcfg.DERPNode{HostName: "a b"}), relay(&tailcfg.DERPNode{HostName: "a‮b"}), relay(&tailcfg.DERPNode{HostName: "a\nb"}),
		relay(&tailcfg.DERPNode{HostName: "a", IPv4: strings.Repeat("1", maxName+1)}),
		relay(slices.Repeat([]*tailcfg.DERPNode{{HostName: "a"}}, maxNodes+1)...),
	} {
		if CheckRelay(wrong) == nil {
			t.Errorf("relay %d is taken", n)
		}
		Relays(wrong) // it must not panic
	}
}

func TestClean(t *testing.T) {
	private := key.NewNode()
	text, err := private.MarshalText()
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{
		string(text), private.Public().String(), private.Public().ShortString(), "psk:0123456789abcdef", "discokey:0123",
		"tcomFwWCCAIsKOqPUux6ClG2RM4A_vOq4VBzGgHGGjq9OsJuFKSWFygaFhToGhYWhwZGVycC5leGFtcGxlLmNvbQ",
	} {
		got := Clean("failed (" + secret + "): the reason")
		if strings.Contains(got, secret) || !strings.HasSuffix(got, ": the reason") {
			t.Errorf("%q becomes %q", secret, got)
		}
	}
	if got := Clean("dial tcp 127.0.0.1:8080: connection refused"); got != "dial tcp 127.0.0.1:8080: connection refused" {
		t.Errorf("CONTROL: %q", got)
	}
	if got := Clean("a\x1b[31m‮\n" + strings.Repeat("ж", 1000)); strings.ContainsAny(got, "\x1b‮\n") || len([]rune(got)) > maxError+1 {
		t.Errorf("%q", got)
	}
}
