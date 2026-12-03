package supervisor

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn"
)

// The cases are from appctr/extraargs_test.go of the Android app, commit
// c2224f4b, with what is different here.

func TestSplitArgs(t *testing.T) {
	for _, tt := range []struct {
		in      string
		want    []string
		problem bool
	}{
		{"", nil, false},
		{"   \t\n ", nil, false},
		{"--ssh --shields-up", []string{"--ssh", "--shields-up"}, false},
		{"  --a   \t --b\n--c  ", []string{"--a", "--b", "--c"}, false},
		{"--hostname=pc", []string{"--hostname=pc"}, false},
		{`--hostname="my pc"`, []string{"--hostname=my pc"}, false},
		{`--hostname='my pc'`, []string{"--hostname=my pc"}, false},
		{`"--hostname=my pc"`, []string{"--hostname=my pc"}, false},
		{`--hostname=""`, []string{"--hostname="}, false},
		{`--hostname ""`, []string{"--hostname", ""}, false},
		{`--x='a"b'`, []string{`--x=a"b`}, false},
		{`--x=a\ b`, []string{"--x=a b"}, false},
		{`--x="a\"b"`, []string{`--x=a"b`}, false},
		{`--x='a\b'`, []string{`--x=a\b`}, false},
		{`--hostname="my pc`, []string{"--hostname=my pc"}, true},
		{`--ssh \`, []string{"--ssh"}, true},
	} {
		if got, problem := splitArgs(tt.in); !slices.Equal(got, tt.want) || (problem != "") != tt.problem {
			t.Errorf("%q: %q, %q", tt.in, got, problem)
		}
	}
}

func TestExtraArgsThatAreApplied(t *testing.T) {
	on := func(set func(mp *ipn.MaskedPrefs)) extraArgs {
		var e extraArgs
		set(&e.mp)
		return e
	}
	shields := func(v bool) extraArgs {
		return on(func(mp *ipn.MaskedPrefs) { mp.ShieldsUp, mp.ShieldsUpSet = v, true })
	}
	no, empty := false, ""
	for line, want := range map[string]extraArgs{
		"--shields-up":                       shields(true),
		"-shields-up":                        shields(true),
		"--SHIELDS-UP=true":                  shields(true),
		"--shields-up=false":                 shields(false),
		"--shields-up false":                 shields(false),
		"--shields-up 1":                     shields(true),
		"--no-shields-up":                    shields(false),
		"--no-shields-up --shields-up":       shields(true), // the last one counts
		"--no-accept-routes":                 on(func(mp *ipn.MaskedPrefs) { mp.RouteAllSet = true }),
		"--accept-routes":                    on(func(mp *ipn.MaskedPrefs) { mp.RouteAll, mp.RouteAllSet = true, true }),
		"--accept-dns=false":                 on(func(mp *ipn.MaskedPrefs) { mp.CorpDNSSet = true }),
		"--hostname my-pc":                   on(func(mp *ipn.MaskedPrefs) { mp.Hostname, mp.HostnameSet = "my-pc", true }),
		"--hostname=":                        on(func(mp *ipn.MaskedPrefs) { mp.HostnameSet = true }),
		"--exit-node-allow-lan-access=false": on(func(mp *ipn.MaskedPrefs) { mp.ExitNodeAllowLANAccessSet = true }),
		"--relay-server-static-endpoints=":   on(func(mp *ipn.MaskedPrefs) { mp.RelayServerStaticEndpointsSet = true }),
		"--no-ssh":                           {node: protocol.NodeOptionsParams{SSH: &no}},
		"--report-posture=false":             {node: protocol.NodeOptionsParams{Posture: &no}},
		"--advertise-exit-node=false":        {node: protocol.NodeOptionsParams{ExitNode: &no}},
		"--no-advertise-connector":           {node: protocol.NodeOptionsParams{AppConnector: &no}},
		"--advertise-routes=":                {node: protocol.NodeOptionsParams{Routes: &empty}},
		`--relay-server-port ""`:             {node: protocol.NodeOptionsParams{Relay: &empty}},
	} {
		got, res := parseExtraArgs(line)
		applied := max(1, strings.Count(line, "--")) // each one is listed
		if len(res.Problems) != 0 || len(res.Applied) != applied || asJSON(t, got.mp) != asJSON(t, want.mp) || asJSON(t, got.node) != asJSON(t, want.node) {
			t.Errorf("%s: %+v changes %s and %s", line, res, asJSON(t, got.mp), asJSON(t, got.node))
		}
	}

	e, res := parseExtraArgs(`--relay-server-static-endpoints=203.0.113.7:40000,[2001:db8::1]:40000,203.0.113.7:40000`)
	got := e.mp.RelayServerStaticEndpoints
	if len(res.Problems) != 0 || len(got) != 2 || got[0].String() != "203.0.113.7:40000" || got[1].String() != "[2001:db8::1]:40000" {
		t.Errorf("the addresses of the relay: %v, %+v", got, res)
	}
}

func asJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// What opens something or weakens a protection has its own question, and
// nothing on the line may get around it.
func TestExtraArgsOpenNothing(t *testing.T) {
	for line, place := range map[string]string{
		"--ssh":                                      protocol.PlaceOffers,
		"--ssh=1":                                    protocol.PlaceOffers,
		"--ssh true":                                 protocol.PlaceOffers,
		"--report-posture":                           protocol.PlaceOffers,
		"--advertise-exit-node":                      protocol.PlaceOffers,
		"--advertise-connector=true":                 protocol.PlaceOffers,
		"--advertise-routes=10.0.0.0/8":              protocol.PlaceOffers,
		"--advertise-routes 10.0.0.0/8":              protocol.PlaceOffers,
		"--relay-server-port=0":                      protocol.PlaceOffers,
		"--relay-server-port 40000":                  protocol.PlaceOffers,
		"--advertise-tags=tag:server":                protocol.PlaceOffers,
		"--advertise-tags=":                          protocol.PlaceOffers,
		"--exit-node-allow-lan-access":               protocol.PlaceProtection,
		"--exit-node=":                               protocol.PlaceExitNode,
		"--exit-node 100.64.0.1":                     protocol.PlaceExitNode,
		"--login-server=https://headscale.example":   protocol.PlaceAdd,
		"--login-server https://headscale.example/a": protocol.PlaceAdd,
	} {
		e, res := parseExtraArgs(line)
		if !e.mp.IsEmpty() || e.node != (protocol.NodeOptionsParams{}) || len(res.Applied) != 0 {
			t.Errorf("%s changes something: %s, %s", line, asJSON(t, e.mp), asJSON(t, e.node))
		}
		if len(res.Problems) != 1 || res.Problems[0].Code != protocol.ExtraElsewhere || res.Problems[0].Detail != place {
			t.Errorf("%s: %+v", line, res.Problems)
		}
	}
}

func TestExtraArgsWithProblems(t *testing.T) {
	for line, want := range map[string]protocol.ExtraArgProblem{
		"--netfilter-mode=off":       {Arg: "--netfilter-mode", Code: protocol.ExtraUnsupported, Detail: "without TUN there are no rules of a firewall to change"},
		"--frobnicate=1":             {Arg: "--frobnicate", Code: protocol.ExtraUnknown},
		"--no-hostname":              {Arg: "--no-hostname", Code: protocol.ExtraUnknown},
		"--shields-up=maybe":         {Arg: "--shields-up", Code: protocol.ExtraBadValue, Detail: "use true or false"},
		"--no-shields-up=true":       {Arg: "--no-shields-up", Code: protocol.ExtraBadValue, Detail: "with --no- it takes no value"},
		"--hostname":                 {Arg: "--hostname", Code: protocol.ExtraNeedsValue},
		"bare-word":                  {Code: protocol.ExtraNotFlag, Detail: "1"},
		"--":                         {Code: protocol.ExtraNotFlag, Detail: "1"},
		`--shields-up --hostname="a`: {Code: protocol.ExtraSyntax, Detail: `the quote " is not closed`},
		`--shields-up \`:             {Code: protocol.ExtraSyntax, Detail: "there is a backslash at the end"},
	} {
		e, res := parseExtraArgs(line)
		if !e.mp.IsEmpty() || len(res.Applied) != 0 || !slices.Equal(res.Problems, []protocol.ExtraArgProblem{want}) {
			t.Errorf("%s: %+v, changes %s", line, res, asJSON(t, e.mp))
		}
	}
	for _, line := range []string{`--hostname="bad name!"`, "--relay-server-static-endpoints=203.0.113.7"} {
		if e, res := parseExtraArgs(line); !e.mp.IsEmpty() || len(res.Problems) != 1 || res.Problems[0].Code != protocol.ExtraBadValue {
			t.Errorf("%s: %+v, changes %s", line, res, asJSON(t, e.mp))
		}
	}
	// A wrong argument costs only itself.
	e, res := parseExtraArgs("--frobnicate --hostname --shields-up --netfilter-mode=off --accept-dns=false")
	if !e.mp.ShieldsUp || !e.mp.CorpDNSSet || e.mp.CorpDNS || e.mp.HostnameSet || len(res.Problems) != 3 {
		t.Errorf("%+v, changes %s", res, asJSON(t, e.mp))
	}
	if !slices.Equal(res.Applied, []string{"--shields-up", "--accept-dns"}) {
		t.Errorf("applied: %q", res.Applied)
	}
}

// With a secret nothing is changed, and no answer repeats it.
func TestExtraArgsTakeNoSecret(t *testing.T) {
	const secret = "0123456789abcdef"
	for _, line := range []string{
		"--shields-up --auth-key=" + secret, "--auth-key " + secret + " --shields-up", "--AUTHKEY=" + secret,
		"--client-secret=" + secret, "--id-token '" + secret + "'", "--shields-up tskey-auth-" + secret,
		"--hostname=hskey-auth-" + secret, `--auth-key="` + secret,
	} {
		e, res := parseExtraArgs(line)
		if !e.mp.IsEmpty() || len(res.Applied) != 0 || len(res.Problems) != 1 || res.Problems[0].Code != protocol.ExtraSecret {
			t.Errorf("%s: %+v, changes %s", line, res, asJSON(t, e.mp))
		}
		if strings.Contains(asJSON(t, res), secret) {
			t.Errorf("%s: the answer repeats it: %+v", line, res)
		}
	}
	// A key of Headscale looks like any other word.
	for _, line := range []string{secret, "--frobnicate " + secret, "--frobnicate=" + secret, "--login-server=" + secret} {
		if _, res := parseExtraArgs(line); len(res.Problems) == 0 || strings.Contains(asJSON(t, res), secret) {
			t.Errorf("%s: %+v", line, res)
		}
	}
}
