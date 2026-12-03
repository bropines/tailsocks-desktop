package policy

// The lockout check, and the cases of Android's ReachResolverTest.kt
// (c2224f4b) for the server's previews.

import (
	"slices"
	"strings"
	"testing"
)

const lockoutStart = `{
  "groups": {"group:ops": ["bob@example.com"]},
  "tagOwners": {"tag:web": ["group:ops"], "tag:router": ["group:ops"]},
  "acls": [
    {"action": "accept", "src": ["group:ops"], "dst": ["tag:web:22,443"]},
    {"action": "accept", "src": ["tag:web"], "dst": ["autogroup:internet:*", "192.168.1.0/24:443"]},
  ],
  "ssh": [{"action": "accept", "src": ["group:ops"], "dst": ["tag:web"], "users": ["root"]}],
}
`

func lockoutRequest(after string) LockoutRequest {
	return LockoutRequest{
		Before: lockoutStart, After: after, Tailnet: testTailnet(), Device: webServer,
		AdminAddress: "100.64.0.2", SSHUser: "root", ExitNode: true, SubnetAddresses: []string{"192.168.1.10"},
	}
}

func outcomes(l Lockout) map[WayKind]Outcome {
	out := map[WayKind]Outcome{}
	for _, w := range l.Ways {
		out[w.Kind] = w.Outcome
	}
	return out
}

func TestLockout(t *testing.T) {
	const (
		s = Stays
		l = Lost
		u = OutcomeUnknown
	)
	for name, tc := range map[string]struct {
		old, with                          string
		port, ssh, exitNode, subnet, total Outcome
	}{
		"nothing changes":         {"", "", s, s, s, s, s},
		"a comment":               {`"groups": {`, "// Hi\n\"groups\": {", s, s, s, s, s},
		"another way to say it":   {`"src": ["group:ops"], "dst": ["tag:web:22,443"]`, `"src": ["bob@example.com"], "dst": ["*:*"]`, s, s, s, s, s},
		"not in the group":        {`["bob@example.com"]}`, `["alice@example.com"]}`, l, l, s, s, l},
		"no SSH rule":             {`"users": ["root"]`, `"users": ["ubuntu"]`, s, l, s, s, l},
		"no internet":             {`"autogroup:internet:*", `, ``, s, s, l, s, l},
		"no subnet":               {`"192.168.1.0/24:443"`, `"192.168.2.0/24:443"`, s, s, s, l, l},
		"SSH with a check":        {`"ssh": [{"action": "accept"`, `"ssh": [{"action": "check"`, s, u, s, s, u},
		"a posture":               {`"dst": ["tag:web:22,443"]`, `"dst": ["tag:web:22,443"], "srcPosture": ["posture:x"]`, u, u, s, s, u},
		"a posture for all":       {`"ssh"`, `"defaultSrcPosture": ["posture:x"], "ssh"`, u, u, u, u, u},
		"an IP set":               {`"src": ["group:ops"], "dst": ["tag:web:22,443"]`, `"src": ["ipset:x"], "dst": ["tag:web:22,443"]`, u, u, s, s, u},
		"a group from outside":    {`"src": ["group:ops"], "dst": ["tag:web:22,443"]`, `"src": ["group:ops@x.y"], "dst": ["tag:web:22,443"]`, u, u, s, s, u},
		"a section nobody knows":  {`"ssh"`, `"deny": [], "ssh"`, u, u, u, u, u},
		"a section that is twice": {`"ssh"`, `"groups": {}, "ssh"`, u, u, u, u, u},
		"a deny rule":             {`"acls": [`, `"acls": [{"action": "deny", "src": ["*"], "dst": ["*:*"]},`, u, u, u, u, u},
		"a broken text":           {`"ssh"`, `ssh`, u, u, u, u, u},
		// The rules allow all of it, but these can break it.
		"the tag is gone":           {`"tag:web": ["group:ops"], `, ``, u, u, u, u, u},
		"the tag has other owners":  {`"tag:web": ["group:ops"]`, `"tag:web": []`, u, u, u, u, u},
		"a router's tag is gone":    {`, "tag:router": ["group:ops"]`, ``, s, s, u, u, u},
		"new approvers":             {`"ssh"`, `"autoApprovers": {"exitNode": ["tag:router"]}, "ssh"`, s, s, u, u, u},
		"no IPv4":                   {`"ssh"`, `"disableIPv4": true, "ssh"`, u, u, u, u, u},
		"other relays":              {`"ssh"`, `"derpMap": {"OmitDefaultRegions": true}, "ssh"`, u, u, u, u, u},
		"an attribute":              {`"ssh"`, `"nodeAttrs": [{"target": ["*"], "attr": ["disable-ipv4"]}], "ssh"`, u, u, u, u, u},
		"an attribute with more":    {`"ssh"`, `"nodeAttrs": [{"target": ["*"], "attr": ["funnel"], "ipPool": ["100.64.9.0/24"]}], "ssh"`, u, u, u, u, u},
		"an attribute without harm": {`"ssh"`, `"nodeAttrs": [{"target": ["tag:web"], "attr": ["funnel"]}], "ssh"`, s, s, s, s, s},
	} {
		after := strings.Replace(lockoutStart, tc.old, tc.with, 1)
		if tc.old != "" && after == lockoutStart {
			t.Errorf("%s: nothing changed", name)
		}
		got := CheckLockout(lockoutRequest(after))
		o := outcomes(got)
		if o[WayPort] != tc.port || o[WaySSH] != tc.ssh || o[WayExitNode] != tc.exitNode || o[WaySubnet] != tc.subnet || got.Outcome != tc.total {
			t.Errorf("%s: %v, %s", name, o, got.Outcome)
		}
		for _, w := range got.Ways {
			if w.Outcome == OutcomeUnknown && len(w.Reasons) == 0 {
				t.Errorf("%s: %s is unknown for no reason", name, w.Kind)
			}
		}
		if len(got.NotEvaluated) == 0 {
			t.Error("it does not say what is not evaluated")
		}
	}
}

func TestLockoutWays(t *testing.T) {
	// A port that was closed cannot be lost, but it is shown.
	r := lockoutRequest(lockoutStart)
	r.Ports = []int{22, 8080}
	if got := CheckLockout(r); got.Outcome != Stays || len(got.NotOpen) != 1 || got.NotOpen[0].Query.Port != 8080 {
		t.Errorf("%+v", got)
	}
	// Nothing to check is not "stays".
	for name, r := range map[string]LockoutRequest{
		"no way":       {Before: lockoutStart, After: lockoutStart, Tailnet: testTailnet(), Device: webServer},
		"none is open": {Before: lockoutStart, After: lockoutStart, Tailnet: testTailnet(), Device: webServer, AdminAddress: "100.64.0.1"},
	} {
		if got := CheckLockout(r); got.Outcome != OutcomeUnknown || len(got.Reasons) == 0 {
			t.Errorf("%s: %+v", name, got)
		}
	}
	// Where the admin is.
	for name, tc := range map[string]struct {
		device         Device
		address, login string
		want           Endpoint
		ok             bool
	}{
		"another device":   {alicePhone, "100.64.0.2", "", address("100.64.0.2"), true},
		"this one":         {alicePhone, " 100.64.0.1 ", "", userOf("alice@example.com"), true},
		"not given":        {alicePhone, "", "", userOf("alice@example.com"), true},
		"a login":          {alicePhone, "", "bob@example.com", userOf("bob@example.com"), true},
		"not for tags":     {webServer, "", "", userOf(""), false},
		"not an address":   {alicePhone, "x", "", address("x"), true},
		"this one, tagged": {webServer, "100.64.1.5", "", userOf(""), false},
	} {
		r := LockoutRequest{Device: tc.device, AdminAddress: tc.address, AdminLogin: tc.login}
		if got, ok := r.admin(); got != tc.want || ok != tc.ok {
			t.Errorf("%s: %+v, %v", name, got, ok)
		}
	}
	for name, change := range map[string]func(*LockoutRequest){
		// Its traffic may come from a router.
		"outside": func(r *LockoutRequest) { r.AdminAddress = "192.168.1.10" },
		// It may belong to anyone.
		"a stranger": func(r *LockoutRequest) { r.AdminAddress = "100.64.5.5" },
		"no devices": func(r *LockoutRequest) { r.Tailnet = nil },
		"not an address": func(r *LockoutRequest) {
			r.AdminAddress = "x"
		},
		// It could be closed already. If not, it is lost.
		"unclear before, closed after": func(r *LockoutRequest) {
			r.Before = strings.Replace(lockoutStart, `"ssh"`, `"something": 1, "ssh"`, 1)
			r.After = `{"acls": []}`
		},
		"broken before": func(r *LockoutRequest) { r.Before = "{" },
	} {
		r := lockoutRequest(lockoutStart)
		change(&r)
		if got := outcomes(CheckLockout(r)); got[WayPort] != OutcomeUnknown || got[WaySSH] != OutcomeUnknown {
			t.Errorf("%s: %v", name, got)
		}
	}
	// Another way that must stay.
	r = LockoutRequest{
		Before: lockoutStart, After: `{"acls": []}`, Tailnet: testTailnet(), Device: alicePhone,
		Others: []Query{{From: device("laptop"), To: device("web"), Port: 443}},
	}
	if got := outcomes(CheckLockout(r)); got[WayOther] != Lost {
		t.Errorf("%v", got)
	}
}

var (
	alice  = Device{ID: "alice", User: "alice@example.com", Addresses: []string{"100.64.0.1"}}
	bob    = Device{ID: "bob", User: "bob@example.com", Addresses: []string{"100.64.0.2"}}
	guest  = Device{ID: "guest", User: "guest@example.com", Addresses: []string{"100.64.0.3"}}
	dnsBox = Device{ID: "dns", User: "alice@example.com", Tags: []string{"tag:dns"}, Addresses: []string{"100.64.0.4"}}
	dbBox  = Device{ID: "db", User: "bob@example.com", Tags: []string{"tag:db"}, Addresses: []string{"100.64.1.5"}}
)

func previewTailnet() *Tailnet {
	return &Tailnet{
		Devices: []Device{alice, bob, guest, dnsBox, dbBox},
		Users: []User{
			{Login: "alice@example.com", Role: "owner", Type: "member"},
			{Login: "bob@example.com", Role: "admin", Type: "member"},
			{Login: "guest@example.com", Role: "member", Type: "member"},
		},
	}
}

const previewPolicy = `{"groups": {"group:admins": ["alice@example.com", "bob@example.com"]}, "hosts": {"lab": "100.64.1.0/24"}}`

func previewOf(ports ...string) Preview {
	return Preview{Kind: PreviewUser, For: "alice@example.com", Matches: []PreviewMatch{{Users: []string{"x"}, Ports: ports}}}
}

func lossOf(before, after Preview) PreviewLoss {
	return ComparePreviews(before, after, previewPolicy, previewPolicy, previewTailnet())
}

func TestComparePreviews(t *testing.T) {
	got := lossOf(previewOf("*:*"), previewOf("group:admins:*", "tag:dns:*", "tag:db:*", "autogroup:internet:*"))
	if len(got.Devices) != 1 || got.Devices[0].DeviceID != "guest" || !got.Devices[0].Ports.all() || len(got.Unresolved) > 0 || got.Rewritten {
		t.Errorf("%+v", got)
	}
	// In other words, but the same devices. Android says that nothing is
	// lost. But * also has subnets and the internet.
	got = lossOf(previewOf("*:*", "tag:dns:53"), previewOf("autogroup:member:*", "autogroup:tagged:*"))
	if len(got.Devices)+len(got.Unresolved) > 0 || !got.Wildcard.all() || !got.Lost() || got.Rewritten {
		t.Errorf("%+v", got)
	}
	got = lossOf(previewOf("group:admins:22"), previewOf("alice@example.com:22", "bob@example.com:22"))
	if got.Lost() || !got.Rewritten {
		t.Errorf("%+v", got)
	}
	got = lossOf(previewOf("tag:dns:*", "tag:db:5432,6432"), previewOf("tag:dns:53", "tag:db:5432"))
	if len(got.Devices) != 2 || got.Devices[0].Ports.String() != "6432" || got.Devices[1].Kept.String() != "53" ||
		!got.Devices[1].Ports.plus(got.Devices[1].Kept).all() {
		t.Errorf("%+v", got)
	}
	for _, word := range []string{"autogroup:internet:*", "10.0.0.0/8:22", "0.0.0.0/0:*", "ipset:x:22", "svc:x:22", "tag:db", "missing:22"} {
		got = lossOf(previewOf(word, "tag:dns:53"), previewOf("tag:dns:53"))
		if len(got.Devices) > 0 || !slices.Equal(got.Unresolved, []string{word}) {
			t.Errorf("%s: %+v", word, got)
		}
	}
	// Groups are read in their own version.
	got = ComparePreviews(previewOf("group:admins:*"), previewOf("group:admins:*"),
		previewPolicy, `{"groups": {"group:admins": ["alice@example.com"]}}`, previewTailnet())
	if len(got.Devices) != 1 || got.Devices[0].DeviceID != "bob" {
		t.Errorf("%+v", got)
	}
	// Who can reach a port.
	from := func(users ...string) Preview {
		return Preview{Kind: PreviewIPPort, For: "100.64.0.1:22", Matches: []PreviewMatch{{Users: users, Ports: []string{"x"}}}}
	}
	got = lossOf(from("group:admins", "guest@example.com"), from("group:admins"))
	if len(got.Devices) != 1 || got.Devices[0].DeviceID != "guest" || got.Devices[0].Ports.String() != "22" {
		t.Errorf("%+v", got)
	}
}

func TestUnclearPreviewsAreLost(t *testing.T) {
	a := previewOf("tag:dns:53")
	// Not the same question.
	if got := lossOf(a, Preview{Kind: PreviewUser, For: "bob@example.com", Matches: a.Matches}); !got.Lost() {
		t.Errorf("%+v", got)
	}
	// The same word, but its definition changed, or cannot be read.
	set := previewOf("ipset:x:22")
	old := `{"ipsets": {"ipset:x": ["add host:a"]}, "hosts": {"a": "10.0.0.1"}}`
	for after, lost := range map[string]bool{
		old: false,
		`{"ipsets": {"ipset:x": []}, "hosts": {"a": "10.0.0.1"}}`:             true,
		`{"ipsets": {"ipset:x": ["add host:a"]}, "hosts": {"a": "10.0.0.2"}}`: true,
		`{}`:      true,
		`{broken`: true,
	} {
		if got := ComparePreviews(set, set, old, after, previewTailnet()); got.Lost() != lost || got.Rewritten {
			t.Errorf("%s: %+v", after, got)
		}
	}
	// Without the devices or users, nothing is guessed.
	for _, tailnet := range []*Tailnet{nil, {Devices: []Device{alice, bob}}} {
		got := ComparePreviews(previewOf("autogroup:member:22"), previewOf(), previewPolicy, previewPolicy, tailnet)
		equalLists(t, "unresolved", got.Unresolved, []string{"autogroup:member:22"})
	}
}

func TestCovers(t *testing.T) {
	f := mustParse(t, previewPolicy)
	for _, tc := range []struct {
		word, login string
		want        []string
		unresolved  bool
	}{
		{"lab", "", []string{"db"}, false},
		{"100.64.0.2", "", []string{"bob"}, false},
		{"100.64.0.0/24", "", []string{"alice", "bob", "dns", "guest"}, false},
		{"autogroup:self", "alice@example.com", []string{"alice"}, false},
		{"tag:db", "", []string{"db"}, false},
		{"tag:none", "", nil, false},
		{"autogroup:self", "", nil, true},
		{"autogroup:shared", "", nil, true},
		{"autogroup:internet", "", nil, true},
		// Android says only bob. But whether an owner counts as an admin is
		// up to the server.
		{"autogroup:admin", "", nil, true},
	} {
		got := f.Covers([]string{tc.word}, previewTailnet(), tc.login)
		if !slices.Equal(got.Devices, tc.want) || (len(got.Unresolved) > 0) != tc.unresolved {
			t.Errorf("%s: %+v", tc.word, got)
		}
	}
}

func TestPreviewAddress(t *testing.T) {
	for address, want := range map[string]string{
		"100.64.0.1": "100.64.0.1:22", "fd7a::1": "[fd7a::1]:22", "[fd7a::1]": "[fd7a::1]:22",
	} {
		if got := PreviewAddress(address, 22); got != want {
			t.Error(got)
		}
	}
}
