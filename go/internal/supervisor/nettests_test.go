package supervisor

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"golang.org/x/net/dns/dnsmessage"
	"tailscale.com/client/tailscale/apitype"
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg"
	"tailscale.com/types/dnstype"
	"tailscale.com/types/key"
	"tailscale.com/types/views"
)

func TestPingable(t *testing.T) {
	info := (&tailcfg.Hostinfo{Hostname: "a"}).View()
	for _, tt := range []struct {
		node   tailcfg.Node
		status string // "" can be pinged
	}{
		{tailcfg.Node{Name: "a."}, ""},
		{tailcfg.Node{Hostinfo: info}, ""},
		{tailcfg.Node{}, protocol.PingRefused}, // tailscaled would panic
		{tailcfg.Node{Name: "a.", IsWireGuardOnly: true}, protocol.PingImpossible},
	} {
		p, can := pingable(&tt.node)
		if p.Status != tt.status || can != (tt.status == "") || (p.Error != "") != (tt.status == protocol.PingRefused) {
			t.Errorf("%+v: %+v, %v", tt.node, p, can)
		}
	}
}

// WhoIs finds no device whose owner has no profile. What it was asked for
// must then be known in another way, or nothing is pinged.
func TestPingWithoutProfile(t *testing.T) {
	const address = "100.64.0.2"
	ip, route := netip.MustParseAddr(address), netip.MustParsePrefix(address+"/32")
	wanted := key.NewNode().Public()
	info := (&tailcfg.Hostinfo{Hostname: "a"}).View()
	at := func(id string, ips []netip.Addr, routes ...netip.Prefix) *ipnstate.PeerStatus {
		allowed := views.SliceOf(routes)
		return &ipnstate.PeerStatus{ID: tailcfg.StableNodeID(id), PublicKey: wanted, TailscaleIPs: ips, AllowedIPs: &allowed}
	}
	ips, all := []netip.Addr{ip}, netip.MustParsePrefix("0.0.0.0/0")
	good := func(n *tailcfg.Node) {}
	for _, tt := range []struct {
		what   string
		device *ipnstate.PeerStatus
		other  *ipnstate.PeerStatus
		self   *ipnstate.PeerStatus
		node   func(n *tailcfg.Node) // what the key leads to
		status string                // "" for an error
		why    string
	}{
		{"the only one", at("n1", ips, route), at("n2", nil, all), nil, good, protocol.PingAnswered, ""},
		{"a WireGuard-only device", at("n1", ips, route), nil, nil, func(n *tailcfg.Node) { n.IsWireGuardOnly = true }, protocol.PingImpossible, ""},
		{"nothing about it", at("n1", ips, route), nil, nil, func(n *tailcfg.Node) { n.Name = "" }, protocol.PingRefused, ""},
		{"only Hostinfo", at("n1", ips, route), nil, nil, func(n *tailcfg.Node) { n.Name, n.Hostinfo = "", info }, protocol.PingAnswered, ""},
		{"another one has it", at("n2", ips, route), nil, nil, good, "", "not certain"},
		{"two have it", at("n1", ips, route), at("n2", ips), nil, good, "", "not certain"},
		{"a route of another one", at("n1", ips, route), at("n2", nil, route), nil, good, "", "not certain"},
		{"this device has it", at("n1", ips, route), nil, at("n0", ips, route), good, "", "not certain"},
		{"no route", at("n1", ips, all), nil, nil, good, "", "not certain"},
		{"no address", at("n1", nil, route), nil, nil, good, "", "not certain"},
		{"another device meanwhile", at("n1", ips, route), nil, nil, func(n *tailcfg.Node) { n.StableID = "n2" }, "", "another device"},
		{"another address meanwhile", at("n1", ips, route), nil, nil, func(n *tailcfg.Node) { n.Addresses = nil }, "", "another address"},
		{"gone meanwhile", at("n1", ips, route), nil, nil, nil, "", "not there any more"},
	} {
		f := newFakeAPI(t)
		f.i.view.Peers = []protocol.Node{{ID: "n1", IPs: []string{address}}}
		f.status.Peer = map[key.NodePublic]*ipnstate.PeerStatus{wanted: tt.device}
		if tt.other != nil {
			f.status.Peer[key.NewNode().Public()] = tt.other
		}
		if tt.self != nil {
			f.status.Self = tt.self
		}
		pinged := false
		f.answerWith(t, map[string]http.HandlerFunc{
			"whois": func(w http.ResponseWriter, r *http.Request) {
				if r.FormValue("addr") != wanted.String() || tt.node == nil {
					http.Error(w, "no match for IP:port", http.StatusNotFound)
					return
				}
				n := &tailcfg.Node{StableID: "n1", Name: "a.", Addresses: []netip.Prefix{route}}
				tt.node(n)
				json.NewEncoder(w).Encode(apitype.WhoIsResponse{Node: n, UserProfile: &tailcfg.UserProfile{}})
			},
			"ping": func(w http.ResponseWriter, r *http.Request) {
				pinged = pinged || r.FormValue("ip") == address
				json.NewEncoder(w).Encode(ipnstate.PingResult{Endpoint: "192.0.2.1:41641"})
			},
		})
		p, err := f.i.Ping(t.Context(), "n1")
		if p.Status != tt.status || pinged != (tt.status == protocol.PingAnswered) {
			t.Errorf("%s: %+v, %v, pinged: %v", tt.what, p, err, pinged)
		}
		if (err != nil) != (tt.why != "") || err != nil && (!errors.Is(err, ErrState) || !strings.Contains(err.Error(), tt.why)) {
			t.Errorf("%s: the error is %v", tt.what, err)
		}
	}
}

func TestPingResult(t *testing.T) {
	answer := func(path, addr string) protocol.Ping {
		return protocol.Ping{Status: protocol.PingAnswered, Path: path, Addr: addr, LatencyMS: 125}
	}
	for _, tt := range []struct {
		in   ipnstate.PingResult
		want protocol.Ping
	}{
		{ipnstate.PingResult{Endpoint: "192.0.2.1:41641"}, answer(protocol.PathDirect, "192.0.2.1:41641")},
		{ipnstate.PingResult{PeerRelay: "192.0.2.2:7777:vni:5"}, answer(protocol.PathPeerRelay, "192.0.2.2:7777")},
		{ipnstate.PingResult{PeerRelay: "[2001:db8::1]:7777:vni:5"}, answer(protocol.PathPeerRelay, "[2001:db8::1]:7777")},
		{ipnstate.PingResult{DERPRegionID: 4, DERPRegionCode: "fra"}, answer(protocol.PathRelay, "fra")},
		{ipnstate.PingResult{DERPRegionID: 900}, answer(protocol.PathRelay, "900")},
		{ipnstate.PingResult{}, answer(protocol.PathUnknown, "")},
		{
			ipnstate.PingResult{Err: "peer's node key has expired", Endpoint: "x"},
			protocol.Ping{Status: protocol.PingRefused, Error: "peer's node key has expired"},
		},
	} {
		tt.in.LatencySeconds = 0.125
		if got := pingResult(&tt.in); got != tt.want {
			t.Errorf("%+v: %+v, want %+v", tt.in, got, tt.want)
		}
	}
}

// What comes before tailscaled was asked is old, also if it is a report.
func TestNextReport(t *testing.T) {
	log := func(lines ...string) io.Reader { return strings.NewReader(strings.Join(lines, "\n")) }
	connected, other := `{"text":"[logtap connected]\n"}`, `{"logtail":{"proc_id":1},"v":1,"text":"magicsock: x\n"}`
	// Another device may have this name.
	fake := `{"text":"ping to netcheck: report: udp=false"}`
	report := `{"v":1,"text":"netcheck: report: udp=true derp=1\n"}`

	asked := 0
	ask := func() error { asked++; return nil }
	if got, err := nextReport(log(connected, other, `{"metrics":"x"}`, fake, report), ask); got != "udp=true derp=1" || err != nil || asked != 1 {
		t.Errorf("%q, %v, asked %d times", got, err, asked)
	}
	if got, err := nextReport(log(connected, other), ask); got != "" || !errors.Is(err, io.EOF) {
		t.Errorf("the log ends: %q, %v", got, err)
	}
	refused := errors.New("debug is not there")
	if got, err := nextReport(log(connected, report), func() error { return refused }); got != "" || err != refused {
		t.Errorf("it cannot be asked: %q, %v", got, err)
	}
}

func TestParseReport(t *testing.T) {
	relays := &tailcfg.DERPMap{Regions: map[tailcfg.DERPRegionID]*tailcfg.DERPRegion{
		1:   {RegionCode: "nyc", RegionName: "New York"},
		4:   {RegionCode: "fra", RegionName: "Frankfurt"},
		9:   {RegionCode: "dfw", RegionName: "Dallas"},
		900: {RegionCode: "own", RegionName: "A relay"},
		901: nil,
	}}
	n, err := parseReport("udp=true v6=false v6os=true mapvarydest=false portmap=UC v4a=192.0.2.7:41641 "+
		"new=1 derp=4 derpdist=1v4:90ms,4v4:20ms,4v6:12ms,x,900v4:0s", relays)
	if err != nil {
		t.Fatal(err)
	}
	ms := func(ms float64) *float64 { return &ms }
	want := protocol.Netcheck{
		Status: protocol.NetcheckDone,
		UDP:    new(true), IPv4: new(true), IPv6: new(false), IPv6OS: new(true), HardNAT: new(false),
		PortMapping: "UPnP, PCP", PublicV4: "192.0.2.7",
		Relays: []protocol.NetcheckRelay{
			{ID: 900, Code: "own", Name: "A relay", LatencyMS: ms(0)},
			{ID: 4, Code: "fra", Name: "Frankfurt", LatencyMS: ms(12), Home: true},
			{ID: 1, Code: "nyc", Name: "New York", LatencyMS: ms(90)},
			{ID: 901},
			{ID: 9, Code: "dfw", Name: "Dallas"},
		},
	}
	if !reflect.DeepEqual(n, want) {
		t.Errorf("got %+v, want %+v", n, want)
	}

	n, err = parseReport("udp=false v4=false icmpv4=false v6=true mapvarydest= portmap=? v6a=[2001:db8::7]:1 derp=0", relays)
	if err != nil || n.UDP == nil || *n.UDP || *n.IPv4 || !*n.IPv6 || n.HardNAT != nil || n.PortMapping != "" ||
		n.PublicV4 != "" || n.PublicV6 != "2001:db8::7" {
		t.Errorf("without UDP: %+v, %v", n, err)
	}
	if slices.ContainsFunc(n.Relays, func(r protocol.NetcheckRelay) bool { return r.Home || r.LatencyMS != nil }) {
		t.Errorf("without UDP: %+v", n.Relays)
	}
	for _, unreadable := range []string{"", "udp=", "something new"} {
		if n, err := parseReport(unreadable, relays); err == nil {
			t.Errorf("%q: %+v", unreadable, n)
		}
	}
	for letters, want := range map[string]string{"": "none", "?": "", "_": "", "__C": "PCP", "UMC": "UPnP, NAT-PMP, PCP", "x": ""} {
		if got := portMapping(letters); got != want {
			t.Errorf("port mapping %q: %q, want %q", letters, got, want)
		}
	}
}

// A name goes out without a question only with a kill switch and an exit node,
// and if nothing was allowed around it.
func TestDNSLeaves(t *testing.T) {
	const exit = "nExit"
	for _, tt := range []struct {
		o    account.Options
		p    ipn.Prefs
		want []string
	}{
		{account.Options{KillSwitch: true}, ipn.Prefs{ExitNodeID: exit}, nil},
		{account.Options{KillSwitch: true}, ipn.Prefs{AutoExitNode: "any"}, nil},
		{account.Options{}, ipn.Prefs{}, []string{protocol.DNSLeavesNoExit}},
		{account.Options{KillSwitch: true, KillSwitchDNS: true}, ipn.Prefs{}, []string{protocol.DNSLeavesNoExit}},
		{account.Options{}, ipn.Prefs{ExitNodeID: exit}, []string{protocol.DNSLeavesNoSwitch}},
		{account.Options{KillSwitchDNS: true}, ipn.Prefs{ExitNodeID: exit}, []string{protocol.DNSLeavesNoSwitch}},
		{account.Options{KillSwitch: true, KillSwitchDNS: true}, ipn.Prefs{ExitNodeID: exit}, []string{protocol.DNSLeavesDirect}},
		{account.Options{KillSwitch: true, KillSwitchDNS: true, DNSRescueOff: true}, ipn.Prefs{ExitNodeID: exit}, nil},
		{account.Options{KillSwitch: true, KillSwitchCGNAT: true}, ipn.Prefs{ExitNodeID: exit}, []string{protocol.DNSLeavesNetworks}},
		{account.Options{KillSwitch: true}, ipn.Prefs{ExitNodeID: exit, ExitNodeAllowLANAccess: true}, []string{protocol.DNSLeavesNetworks}},
		{
			account.Options{KillSwitch: true, KillSwitchDNS: true, KillSwitchAllow: "198.18.0.0/24"}, ipn.Prefs{ExitNodeID: exit},
			[]string{protocol.DNSLeavesDirect, protocol.DNSLeavesNetworks},
		},
	} {
		if got := dnsLeaves(tt.o, &tt.p); !slices.Equal(got, tt.want) {
			t.Errorf("%+v, %+v: %q, want %q", tt.o, tt.p, got, tt.want)
		}
	}
}

func TestDNSInfo(t *testing.T) {
	config := &tailcfg.DNSConfig{
		Proxied:   true,
		Resolvers: []*dnstype.Resolver{{Addr: "192.0.2.53"}, {Addr: "https://dns.example/dns-query", UseWithExitNode: true}},
		Routes:    map[string][]*dnstype.Resolver{"corp.example.": {{Addr: "10.0.0.53"}}, "a.example": nil},
		Domains:   []string{"example.ts.net", "corp.example"},
	}
	config.ExtraRecords = []tailcfg.DNSRecord{{Name: "nas.example.ts.net", Value: "100.64.1.1"}}
	got := dnsInfo(config, account.Options{}, &ipn.Prefs{CorpDNS: true})
	want := protocol.DNS{
		MagicDNS: true,
		Servers:  []protocol.DNSServer{{Addr: "192.0.2.53"}, {Addr: "https://dns.example/dns-query", WithExitNode: true}},
		Routes: []protocol.DNSRoute{
			{Domain: "a.example"},
			{Domain: "corp.example", Servers: []protocol.DNSServer{{Addr: "10.0.0.53"}}},
		},
		Search: []string{"example.ts.net", "corp.example"}, Records: 1,
		Proxies: protocol.ProxyDNSTailscaled, Backup: []string{"1.1.1.1", "8.8.8.8"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}

	// Since patch 99o (now core 42) the proxies ask tailscaled's resolver, with or without
	// an exit node and the kill switch; never this computer's DNS.
	exit := &ipn.Prefs{ExitNodeID: "nExit"}
	if d := dnsInfo(config, account.Options{}, exit); !d.Off || d.Proxies != protocol.ProxyDNSTailscaled {
		t.Errorf("with an exit node: %+v", d)
	}
	d := dnsInfo(config, account.Options{KillSwitch: true, DNSServers: "9.9.9.9"}, exit)
	if d.Proxies != protocol.ProxyDNSTailscaled || !slices.Equal(d.Backup, []string{"9.9.9.9"}) || d.DoH != "" {
		t.Errorf("with the kill switch and own servers: %+v", d)
	}
	d = dnsInfo(config, account.Options{ProxyDoH: "https://dns.example/q"}, &ipn.Prefs{})
	if d.Proxies != protocol.ProxyDNSDoH || d.DoH != "https://dns.example/q" || d.Backup != nil {
		t.Errorf("with a DoH server for the proxies: %+v", d)
	}

	for n := range 2 * maxDNSList {
		config.Routes[fmt.Sprintf("d%d.example", n)] = nil
	}
	if d := dnsInfo(config, account.Options{}, exit); len(d.Routes) != maxDNSList || !d.Cut {
		t.Errorf("%d routes, cut: %v", len(d.Routes), d.Cut)
	}
}

func TestDNSQuestion(t *testing.T) {
	for _, tt := range []struct {
		name, typ string
		want      DNSQuestion
	}{
		{"site.example", "", DNSQuestion{"site.example.", "A"}},
		{"site.example.", "txt", DNSQuestion{"site.example.", "TXT"}},
		{"_sip._tcp.example", "SRV", DNSQuestion{"_sip._tcp.example.", "SRV"}},
	} {
		if got, err := ParseDNSQuestion(tt.name, tt.typ); got != tt.want || err != nil {
			t.Errorf("%q %q: %+v, %v", tt.name, tt.typ, got, err)
		}
	}
	for _, name := range []string{"", ".", "a b", "a..b", "a\n.example", "сайт.example", strings.Repeat("a", 64) + ".example", strings.Repeat("a.", 200)} {
		if got, err := ParseDNSQuestion(name, "A"); err == nil {
			t.Errorf("%q: %+v", name, got)
		}
	}
	for _, typ := range []string{"ALL", "OPT", "A&name=other"} {
		if got, err := ParseDNSQuestion("site.example", typ); err == nil {
			t.Errorf("%q: %+v", typ, got)
		}
	}
}

func TestParseDNSAnswer(t *testing.T) {
	name := dnsmessage.MustNewName("site.example.")
	record := func(typ dnsmessage.Type, body dnsmessage.ResourceBody) dnsmessage.Resource {
		return dnsmessage.Resource{Header: dnsmessage.ResourceHeader{Name: name, Type: typ, Class: dnsmessage.ClassINET, TTL: 60}, Body: body}
	}
	pack := func(code dnsmessage.RCode, records ...dnsmessage.Resource) []byte {
		m := dnsmessage.Message{
			Header:    dnsmessage.Header{Response: true, RCode: code},
			Questions: []dnsmessage.Question{{Name: name, Type: dnsmessage.TypeALL, Class: dnsmessage.ClassINET}},
			Answers:   records,
		}
		b, err := m.Pack()
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	a, err := parseDNSAnswer(pack(dnsmessage.RCodeSuccess,
		record(dnsmessage.TypeA, &dnsmessage.AResource{A: [4]byte{192, 0, 2, 7}}),
		record(dnsmessage.TypeAAAA, &dnsmessage.AAAAResource{AAAA: [16]byte{0x20, 1, 0xd, 0xb8, 15: 1}}),
		record(dnsmessage.TypeCNAME, &dnsmessage.CNAMEResource{CNAME: name}),
		record(dnsmessage.TypeMX, &dnsmessage.MXResource{Pref: 10, MX: name}),
		record(dnsmessage.TypeTXT, &dnsmessage.TXTResource{TXT: []string{"a b", "\x1b[31m\xff"}}),
		record(65280, &dnsmessage.UnknownResource{Type: 65280, Data: []byte{1}}),
	))
	if err != nil || a.Code != "NOERROR" || a.Cut {
		t.Fatalf("%+v, %v", a, err)
	}
	want := []protocol.DNSAnswerRecord{
		{Type: "A", Value: "192.0.2.7"}, {Type: "AAAA", Value: "2001:db8::1"}, {Type: "CNAME", Value: "site.example."},
		{Type: "MX", Value: "10 site.example."}, {Type: "TXT", Value: `"a b" "\x1b[31m\xff"`}, {Type: "TYPE65280", Value: "(not shown)"},
	}
	for n := range want {
		want[n].Name, want[n].TTL = "site.example.", 60
	}
	if !slices.Equal(a.Records, want) {
		t.Errorf("got %+v, want %+v", a.Records, want)
	}

	for code, want := range map[dnsmessage.RCode]string{
		dnsmessage.RCodeNameError: "NXDOMAIN", dnsmessage.RCodeServerFailure: "SERVFAIL", 11: "RCODE11",
	} {
		if a, err := parseDNSAnswer(pack(code)); a.Code != want || len(a.Records) != 0 || err != nil {
			t.Errorf("%v: %+v, %v", code, a, err)
		}
	}

	long := make([]string, 8)
	for n := range long {
		long[n] = strings.Repeat("x", 200)
	}
	a, err = parseDNSAnswer(pack(dnsmessage.RCodeSuccess, record(dnsmessage.TypeTXT, &dnsmessage.TXTResource{TXT: long})))
	if err != nil || !a.Cut || len(a.Records) != 1 || len(a.Records[0].Value) != maxDNSValue {
		t.Errorf("a long text: cut %v, %v", a.Cut, err)
	}
	many := slices.Repeat([]dnsmessage.Resource{record(dnsmessage.TypeA, &dnsmessage.AResource{})}, maxDNSRecords+1)
	if a, err := parseDNSAnswer(pack(dnsmessage.RCodeSuccess, many...)); err != nil || !a.Cut || len(a.Records) != maxDNSRecords {
		t.Errorf("many records: %d, cut %v, %v", len(a.Records), a.Cut, err)
	}
	whole := pack(dnsmessage.RCodeSuccess, record(dnsmessage.TypeA, &dnsmessage.AResource{}))
	for _, b := range [][]byte{nil, {1, 2, 3}, whole[:len(whole)-1]} {
		if a, err := parseDNSAnswer(b); err == nil || a.Code != "" {
			t.Errorf("%x: %+v, %v", b, a, err)
		}
	}
}
