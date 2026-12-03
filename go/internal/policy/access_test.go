package policy

// Most of these make sure that unclear cases are Unknown, never Yes or No.

import (
	"slices"
	"strings"
	"testing"
)

var (
	alicePhone = Device{ID: "phone", Name: "phone.t.ts.net", User: "alice@example.com", Addresses: []string{"100.64.0.1", "fd7a:115c:a1e0::1"}}
	bobLaptop  = Device{ID: "laptop", Name: "laptop.t.ts.net", User: "bob@example.com", Addresses: []string{"100.64.0.2", "fd7a:115c:a1e0::2"}}
	webServer  = Device{ID: "web", Name: "web.t.ts.net", User: "alice@example.com", Tags: []string{"tag:web"}, Addresses: []string{"100.64.1.5"}}
	sharedIn   = Device{ID: "shared", Name: "their.t.ts.net", User: "eve@other.example", Addresses: []string{"100.64.0.9"}, Shared: true}
)

func testTailnet() *Tailnet {
	return &Tailnet{
		Devices: []Device{alicePhone, bobLaptop, webServer, sharedIn},
		Users: []User{
			{Login: "alice@example.com", Role: "owner", Type: "member"},
			{Login: "bob@example.com", Role: "member", Type: "member"},
		},
	}
}

func device(id string) Endpoint  { return Endpoint{Kind: EndpointDevice, Value: id} }
func address(s string) Endpoint  { return Endpoint{Kind: EndpointAddress, Value: s} }
func userOf(s string) Endpoint   { return Endpoint{Kind: EndpointUser, Value: s} }
func taggedAs(s string) Endpoint { return Endpoint{Kind: EndpointTag, Value: s} }

var internet = Endpoint{Kind: EndpointInternet}

// reach asks about TCP 22 with one ACL.
func reach(t *Tailnet, src, dst string, from, to Endpoint) Access {
	text := `{
  "groups": {"group:ops": ["bob@example.com"], "group:odd": ["group:ops"], "group:eng@example.com": ["bob@example.com"]},
  "hosts": {"web4": "100.64.1.5", "lab": "100.64.1.0/24", "phone4": "100.64.0.1", "broken": "x"},
  "ipsets": {"ipset:all": ["add 100.64.0.0/10"]},
  "acls": [{"action": "accept", "src": ["` + src + `"], "dst": ["` + dst + `:22"]}],
}`
	return CanReach(text, t, Query{From: from, To: to, Port: 22}).Policy
}

func TestSelectors(t *testing.T) {
	phone, laptop, web := device("phone"), device("laptop"), device("web")
	for _, tc := range []struct {
		src, dst string
		from, to Endpoint
		want     Answer
	}{
		{"*", "*", laptop, web, Yes},
		{"bob@example.com", "tag:web", laptop, web, Yes},
		{"BOB@example.com", "tag:web", laptop, web, Yes},
		{"alice@example.com", "tag:web", laptop, web, No},
		{"group:ops", "tag:web", laptop, web, Yes},
		{"group:ops", "tag:web", phone, web, No},
		{"group:ops", "tag:db", laptop, web, No},
		// The user of a device with tags does not count.
		{"alice@example.com", "*", web, laptop, No},
		{"tag:web", "bob@example.com", web, laptop, Yes},
		{"autogroup:tagged", "autogroup:member", web, laptop, Yes},
		{"autogroup:member", "autogroup:tagged", laptop, web, Yes},
		{"autogroup:member", "*", web, laptop, No},
		{"user:*@example.com", "*", laptop, web, Yes},
		{"user:*@ample.com", "*", laptop, web, No},
		{"*", "web4", laptop, web, Yes},
		{"*", "lab", laptop, web, Yes},
		{"*", "lab", laptop, phone, No},
		{"*", "100.64.0.0/10", laptop, web, Yes},
		{"*", "100.64.1.5", laptop, address("100.64.1.5"), Yes},
		{"*", "tag:web", laptop, address("100.64.1.5"), Yes},
		{"autogroup:owner", "*", phone, web, Yes},
		{"autogroup:admin", "*", laptop, web, No},
		{"autogroup:member", "autogroup:self", phone, phone, Yes},
		{"autogroup:member", "autogroup:self", phone, laptop, No},
		{"*", "autogroup:self", web, web, No},
		{"bob@example.com", "tag:web", userOf("bob@example.com"), taggedAs("tag:web"), Yes},
		{"bob@example.com", "tag:web", userOf("bob@example.com"), taggedAs("tag:db"), No},
		{"*", "autogroup:internet", laptop, internet, Yes},
		{"*", "autogroup:internet", laptop, web, No},
		{"*", "tag:web", laptop, internet, No},
		{"*", "192.168.1.0/24", laptop, address("192.168.1.10"), Yes},
		{"*", "192.168.2.0/24", laptop, address("192.168.1.10"), No},
		{"*", "autogroup:internet", laptop, address("192.168.1.10"), No},
		{"*", "tag:web", laptop, address("192.168.1.10"), No},

		// All of these are unclear.
		{"ipset:all", "*", laptop, web, Unknown},
		{"*", "svc:web", laptop, web, Unknown},
		{"group://partner/eng", "*", laptop, web, Unknown},
		{"group:missing", "*", laptop, web, Unknown},
		{"group:odd", "*", laptop, web, Unknown},
		{"group:eng@example.com", "*", laptop, web, Unknown},
		{"*", "missing", laptop, web, Unknown},
		{"*", "broken", laptop, web, Unknown},
		{"*", "100.64.1.5/24", laptop, web, Unknown},
		{"autogroup:admin", "*", phone, web, Unknown}, // an owner
		{"autogroup:shared", "*", laptop, web, Unknown},
		{"autogroup:danger-all", "*", laptop, web, Unknown},
		{"autogroup:new", "*", laptop, web, Unknown},
		{"autogroup:self", "*", laptop, web, Unknown},
		{"*", "*", device("shared"), web, Unknown},
		{"*", "*", laptop, device("shared"), Unknown},
		{"eve@other.example", "*", device("shared"), web, Unknown},
		// Only for one of its two addresses.
		{"*", "phone4", laptop, phone, Unknown},
		{"phone4", "*", phone, web, Unknown},
		{"*", "phone4", laptop, address("fd7a:115c:a1e0::1"), Unknown},
		// Which addresses these have is not known.
		{"100.64.0.2", "*", userOf("bob@example.com"), web, Unknown},
		{"*", "lab", laptop, taggedAs("tag:web"), Unknown},
		// It is not known whose address this is.
		{"*", "*", laptop, address("100.64.5.5"), Unknown},
		{"*", "100.64.5.5", laptop, address("100.64.5.5"), Unknown},
		{"bob@example.com", "*", address("100.64.5.5"), web, Unknown},
		{"*", "*", address("192.168.1.10"), web, Unknown},
		{"*", "autogroup:internet", laptop, address("8.8.8.8"), Unknown},
		{"*", "0.0.0.0/0", laptop, address("8.8.8.8"), Unknown},
		{"*", "0.0.0.0/0", laptop, internet, Unknown},
		// There is no such thing, or no such way.
		{"*", "*", device("missing"), web, Unknown},
		{"*", "*", device(""), web, Unknown},
		{"*", "*", internet, web, Unknown},
		{"*", "*", userOf(""), web, Unknown},
		{"*", "*", taggedAs("web"), web, Unknown},
		{"*", "*", address("x"), web, Unknown},
		{"*", "*", Endpoint{}, web, Unknown},
		{"*", "*", address("fd7a:115c:a1e0::2"), web, Unknown},
		{"*", "*", address("fd7a:115c:a1e0::2"), address("100.64.0.1"), Unknown},
	} {
		got := reach(testTailnet(), tc.src, tc.dst, tc.from, tc.to)
		if got.Answer != tc.want {
			t.Errorf("%s to %s, from %+v to %+v: %+v, want %s", tc.src, tc.dst, tc.from, tc.to, got, tc.want)
		}
		if why := got.allReasons(); got.Answer == Unknown && len(why) == 0 {
			t.Errorf("%s to %s is unknown for no reason", tc.src, tc.dst)
		}
		if (got.Answer == Yes) != slices.ContainsFunc(got.Rules, func(r RuleAnswer) bool { return r.Answer == Yes && r.Path == "/acls/0" && r.Line == 5 }) {
			t.Errorf("%s to %s: the rule is not right in %+v", tc.src, tc.dst, got)
		}
	}
}

func TestMissingDataIsUnknown(t *testing.T) {
	laptop, web := Endpoint{Kind: EndpointDevice, Device: &bobLaptop}, Endpoint{Kind: EndpointDevice, Device: &webServer}
	noOwner := bobLaptop
	noOwner.User = ""
	badAddress := webServer
	badAddress.Addresses = []string{"100.64.1.5", "?"}
	noAddress := webServer
	noAddress.Addresses = nil
	guest := testTailnet()
	guest.Users[1].Type = "shared"
	noRole := testTailnet()
	noRole.Users[1].Role = ""
	twice := testTailnet()
	twice.Devices[0].Addresses = twice.Devices[1].Addresses
	for name, tc := range map[string]struct {
		tailnet  *Tailnet
		src, dst string
		from, to Endpoint
	}{
		"no users for members":   {&Tailnet{Devices: []Device{}}, "autogroup:member", "*", laptop, web},
		"no users for roles":     {nil, "autogroup:admin", "*", laptop, web},
		"another type of user":   {guest, "autogroup:member", "*", laptop, web},
		"no role":                {noRole, "autogroup:admin", "*", laptop, web},
		"no devices to look in":  {nil, "*", "*", laptop, address("100.64.1.5")},
		"no devices, outside":    {nil, "*", "*", address("192.168.1.10"), web},
		"no owner":               {testTailnet(), "bob@example.com", "*", Endpoint{Kind: EndpointDevice, Device: &noOwner}, web},
		"no owner, group":        {testTailnet(), "group:ops", "*", Endpoint{Kind: EndpointDevice, Device: &noOwner}, web},
		"a strange address":      {testTailnet(), "*", "web4", laptop, Endpoint{Kind: EndpointDevice, Device: &badAddress}},
		"no addresses":           {testTailnet(), "*", "lab", laptop, Endpoint{Kind: EndpointDevice, Device: &noAddress}},
		"two with one address":   {twice, "*", "*", address("100.64.0.2"), web},
		"a user of another type": {guest, "bob@example.com", "*", userOf("bob@example.com"), web},
	} {
		if got := reach(tc.tailnet, tc.src, tc.dst, tc.from, tc.to); got.Answer != Unknown {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestHeadscaleSelectors(t *testing.T) {
	phone := Device{ID: "phone", User: "alice", Addresses: []string{"100.64.0.1"}}
	tailnet := &Tailnet{Headscale: true, Devices: []Device{phone, webServer}}
	from := device("phone")
	for _, tc := range []struct {
		src, dst string
		to       Endpoint
		want     Answer
	}{
		{"alice@", "*", device("web"), Yes},
		{"bob@", "*", device("web"), No},
		{"autogroup:member", "*", device("web"), Yes},
		{"*", "192.168.1.0/24", address("192.168.1.10"), Yes},
		{"alice@example.com", "*", device("web"), Unknown}, // it can be the same user
		{"group:ops", "*", device("web"), Unknown},         // for the same reason
		{"autogroup:admin", "*", device("web"), Unknown},
		{"ipset:all", "*", device("web"), Unknown},
		{"user:*@example.com", "*", device("web"), Unknown},
		{"*", "*", address("192.168.1.10"), Unknown},
		{"*", "*", internet, Unknown},
	} {
		if got := reach(tailnet, tc.src, tc.dst, from, tc.to); got.Answer != tc.want {
			t.Errorf("%s to %s: %+v, want %s", tc.src, tc.dst, got, tc.want)
		}
	}
	// Older versions have no grants.
	q := Query{From: from, To: device("web"), Port: 22}
	if got := CanReach(`{"grants": [{"src": ["*"], "dst": ["*"], "ip": ["*"]}]}`, tailnet, q); got.Policy.Answer != Unknown {
		t.Errorf("%+v", got)
	}
}

// ask asks from bob's laptop to the web server.
func ask(text string, port int, proto, sshUser string) Access {
	return CanReach(text, testTailnet(), Query{
		From: device("laptop"), To: device("web"), Port: port, Proto: proto, SSHUser: sshUser,
	}).Policy
}

func TestPortsAndProtocols(t *testing.T) {
	acl := func(dst, more string) string {
		return `{"acls": [{"action": "accept", "src": ["*"], "dst": ["tag:web:` + dst + `"]` + more + `}]}`
	}
	grant := func(ip string) string { return `{"grants": [{"src": ["*"], "dst": ["tag:web"], "ip": [` + ip + `]}]}` }
	for _, tc := range []struct {
		text  string
		port  int
		proto string
		want  Answer
	}{
		{acl("22", ""), 22, "", Yes}, {acl("22", ""), 23, "", No}, {acl("20-30,443", ""), 443, "udp", Yes},
		{acl("22", `, "proto": "tcp"`), 22, "6", Yes}, {acl("22", `, "proto": "6"`), 22, "udp", No},
		{acl("*", ""), 0, "icmp", Yes}, {acl("22", ""), 0, "icmp", Unknown}, {acl("*", ""), 0, "gre", Unknown},
		{acl("22", `, "proto": "new"`), 22, "", Unknown}, {acl("ssh", ""), 22, "", Unknown},
		{grant(`"22"`), 22, "", Yes}, {grant(`"tcp:22", "udp:53"`), 53, "udp", Yes}, {grant(`"tcp:22", "udp:53"`), 53, "", No},
		{grant(`"*"`), 1, "udp", Yes}, {grant(`"tcp:*"`), 1, "udp", No}, {grant(`"icmp:*"`), 0, "icmp", Yes},
		{grant(`"new:22"`), 22, "", Unknown}, {grant(`""`), 22, "", Unknown},
		{acl("*", ""), 0, "", Unknown}, {acl("*", ""), -1, "", Unknown}, {acl("*", ""), 70000, "", Unknown},
		{acl("*", ""), 22, "new", Unknown}, {acl("*", ""), 22, "icmp", Unknown},
	} {
		if got := ask(tc.text, tc.port, tc.proto, ""); got.Answer != tc.want {
			t.Errorf("port %d, %q with %s: %+v", tc.port, tc.proto, tc.text, got)
		}
	}
}

func TestRulesThatAreNotUnderstood(t *testing.T) {
	const open = `{"action": "accept", "src": ["*"], "dst": ["*:*"]}`
	acl := func(more string) string {
		return `{"acls": [{"action": "accept", "src": ["*"], "dst": ["*:*"], ` + more + `}]}`
	}
	for _, text := range []string{
		"{broken",
		acl(`"srcPosture": ["posture:x"]`),
		acl(`"something": 1`),
		acl(`"src": ["tag:db"]`),
		acl(`"Src": ["tag:db"]`),
		// With each of these there could be more sources or destinations.
		`{"acls": [{"action": "accept", "users": ["*"], "ports": ["*:*"]}]}`,
		`{"acls": [{"action": "accept", "Src": ["*"], "Dst": ["*:*"]}]}`,
		`{"acls": [{"action": "accept", "src": ["tag:db"], "dst": ["*:*"], "users": ["*"]}]}`,
		`{"acls": [{"action": "accept", "src": ["tag:db", 1], "dst": ["*:*"]}]}`,
		`{"acls": [{"action": "accept", "src": [], "dst": ["*:*"]}]}`,
		// The whole file is unclear.
		`{"acls": [` + open + `], "defaultSrcPosture": ["posture:x"]}`,
		`{"acls": [` + open + `], "defaultSrcPosture": {}}`,
		`{"acls": [` + open + `], "somethingNew": []}`,
		`{"acls": [], "somethingNew": []}`,
		`{"acls": [` + open + `], "acls": [` + open + `]}`,
		`{"acls": [], "ACLs": [` + open + `]}`,
		`{"acls": [` + open + `, {"action": "deny", "src": ["*"], "dst": ["*:22"]}]}`,
		`{"acls": [` + open + `, {"src": ["*"], "dst": ["*:22"]}]}`,
		`{"acls": [` + open + `, 1]}`,
		`{"acls": [], "grants": {}}`,
		`{"acls": null}`,
		// Then it is up to the server, and Tailscale allows everything.
		`{}`, `{"groups": {}}`,
		// Grants with conditions, or that do more than open ports.
		`{"grants": [{"src": ["*"], "dst": ["*"], "ip": ["*"], "via": ["tag:router"]}]}`,
		`{"grants": [{"src": ["*"], "dst": ["*"], "ip": ["*"], "srcPosture": ["posture:x"]}]}`,
		`{"grants": [{"src": ["*"], "dst": ["*"], "ip": ["*"], "app": {"example.com/x": []}}]}`,
		`{"grants": [{"src": ["*"], "dst": ["*"], "app": {"example.com/x": []}}]}`,
		`{"grants": [{"src": ["*"], "dst": ["*"], "app": "x"}]}`,
		`{"grants": [{"src": ["*"], "dst": ["*"]}]}`,
	} {
		if got := ask(text, 22, "", ""); got.Answer != Unknown || len(got.allReasons()) == 0 {
			t.Errorf("%s: %+v", text, got)
		}
	}
	// An unclear rule that certainly does not fit changes nothing.
	for text, want := range map[string]Answer{
		`{"acls": []}`: No,
		`{"acls": [{"action": "accept", "src": ["tag:db"], "dst": ["*:*"], "srcPosture": ["posture:x"]}]}`: No,
		`{"grants": [{"src": ["tag:db"], "dst": ["*"], "app": {"x": []}}]}`:                                No,
		`{"acls": [{"action": "accept", "src": ["ipset:x"], "dst": ["*:*"]}, ` + open + `]}`:               Yes,
		// A comment is not a section, and these change nothing.
		`{"acls": [` + open + `], /* "deny": 1 */ "tests": [], "derpMap": {}, "defaultSrcPosture": []}`: Yes,
	} {
		if got := ask(text, 22, "", ""); got.Answer != want {
			t.Errorf("%s: %+v, want %s", text, got, want)
		}
	}
}

func TestSSH(t *testing.T) {
	const port = `"acls": [{"action": "accept", "src": ["*"], "dst": ["*:22"]}], `
	ssh := func(action, src, users, more string) string {
		return `{"action": "` + action + `", "src": ["` + src + `"], "dst": ["tag:web"], "users": ["` + users + `"]` + more + `}`
	}
	accept, check := ssh("accept", "group:ops", "root", ""), ssh("check", "group:ops", "root", "")
	for _, tc := range []struct {
		text, user string
		want       Answer
		check      bool
	}{
		{`{` + port + `"ssh": [` + accept + `]`, "root", Yes, false},
		{`{` + port + `"ssh": [` + accept + `]`, "ubuntu", No, false},
		{`{` + port + `"ssh": [` + check + `]`, "root", Yes, true},
		{`{` + port + `"ssh": [` + ssh("accept", "group:ops", "autogroup:nonroot", "") + `]`, "ubuntu", Yes, false},
		{`{` + port + `"ssh": [` + ssh("accept", "group:ops", "autogroup:nonroot", "") + `]`, "root", No, false},
		{`{` + port + `"ssh": [` + ssh("accept", "tag:db", "root", "") + `]`, "root", No, false},
		{`{` + port + `"ssh": []`, "root", No, false},
		// Without the port, the SSH rule is no use.
		{`{"acls": [], "ssh": [` + accept + `]`, "root", No, false},
		// Which of the two counts is not known here.
		{`{` + port + `"ssh": [` + accept + `, ` + check + `]`, "root", Unknown, true},
		{`{` + port + `"ssh": [` + ssh("accept", "group:ops", "localpart:*@example.com", "") + `]`, "bob", Unknown, false},
		{`{` + port + `"ssh": [` + ssh("accept", "group:ops", "*", "") + `]`, "root", Unknown, false},
		{`{` + port + `"ssh": [` + ssh("accept", "*", "root", "") + `]`, "root", Unknown, false},
		{`{` + port + `"ssh": [` + ssh("new", "group:ops", "root", "") + `]`, "root", Unknown, false},
		{`{` + port + `"ssh": [` + ssh("accept", "group:ops", "root", `, "recorder": ["tag:rec"]`) + `]`, "root", Unknown, false},
		{`{` + port + `"ssh": [` + ssh("accept", "group:ops", "root", `, "srcPosture": ["posture:x"]`) + `]`, "root", Unknown, false},
		{`{` + port + `"ssh": [1]`, "root", Unknown, false},
	} {
		got := ask(`{"groups": {"group:ops": ["bob@example.com"]}, `+tc.text[1:]+"}", 0, "", tc.user)
		if got.Answer != tc.want || got.SSHCheck != tc.check {
			t.Errorf("%s as %s: %+v, want %s", tc.text, tc.user, got, tc.want)
		}
	}
	// Tailscale SSH is only on port 22.
	if got := ask(`{`+port+`"ssh": [`+accept+`], "groups": {"group:ops": ["bob@example.com"]}}`, 2222, "", "root"); got.Answer != Unknown {
		t.Errorf("%+v", got)
	}
}

func TestManyRules(t *testing.T) {
	unclear := `{"action": "accept", "src": ["ipset:x"], "dst": ["*:*"]},`
	text := `{"acls": [` + strings.Repeat(unclear, 200) + `{"action": "accept", "src": ["*"], "dst": ["*:*"]}]}`
	got := ask(text, 22, "", "")
	if got.Answer != Yes || len(got.Rules) != maxAnswers || !got.More {
		t.Errorf("%s, %d rules, more %v", got.Answer, len(got.Rules), got.More)
	}
	if !slices.ContainsFunc(got.Rules, func(r RuleAnswer) bool { return r.Answer == Yes && r.Path == "/acls/200" }) {
		t.Error("the rule that allows it is missing")
	}
}

func TestWhoCanReach(t *testing.T) {
	text := `{"acls": [{"action": "accept", "src": ["bob@example.com"], "dst": ["tag:web:22"]}]}`
	list, ok := WhoCanReach(text, testTailnet(), Query{To: device("web"), Port: 22})
	if !ok || len(list) != 4 {
		t.Fatalf("%+v", list)
	}
	for _, d := range list {
		want := map[string]Answer{"phone": No, "laptop": Yes, "web": No, "shared": Unknown}[d.DeviceID]
		if d.Access.Answer != want {
			t.Errorf("%s: %+v", d.DeviceID, d.Access)
		}
	}
	for _, tailnet := range []*Tailnet{nil, {}} {
		if _, ok := WhoCanReach(text, tailnet, Query{To: device("web"), Port: 22}); ok {
			t.Error("without devices it looks like nobody")
		}
	}
}

func TestTheServersAnswerIsApart(t *testing.T) {
	r := CanReach(`{"acls": []}`, testTailnet(), Query{From: device("laptop"), To: device("web"), Port: 22})
	if r.Server != nil || len(r.NotEvaluated) == 0 {
		t.Errorf("%+v", r)
	}
	r.Server = &Preview{Kind: PreviewIPPort, For: "100.64.1.5:22", Matches: []PreviewMatch{{Users: []string{"*"}}}}
	if r.Policy.Answer != No {
		t.Error("the server's answer changed ours")
	}
}
