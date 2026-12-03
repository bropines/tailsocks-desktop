package policy

// Cases of Android's PolicyExportTest.kt (c2224f4b), and what is hidden.

import (
	"strings"
	"testing"
	"time"
)

var testTime = time.Date(2026, 10, 14, 17, 46, 0, 0, time.UTC)

// everything shows all that there is.
var everything = ExportOptions{
	Tailnet: true, Users: true, Groups: true, Devices: true, Policy: true, Comments: true,
	Logins: ShowReal, Addresses: ShowReal,
}

const exportPolicy = "// The family tailnet. ```not a fence```\n{\n" +
	"\t// Ask carol@private.example, or Dave, at 203.0.113.7.\n" +
	"\t\"groups\": {\"group:family\": [\"alice@example.com\", \"bob\\u0040example.com\"]},\n" +
	"\t\"hosts\": {\"nas\": \"192.168.1.20\", \"nas6\": \"fd00:1:2:3:4:5:6:7\"},\n" +
	"\t\"acls\": [\n" +
	"\t\t{\"action\": \"accept\", \"src\": [\"user:*@example.com\", \"dave@\"], \"dst\": [\"[fd00::7]:22\", \"10.1.2.0/24:443\", \"100.64.0.0/10:*\"]},\n" +
	"\t],\n\t\"autoApprovers\": {\"routes\": {\"192.168.7.0/24\": [\"tag:nas\"], \"0.0.0.0/0\": [\"tag:nas\"]}},\n" +
	"\t/* auth key: tskey-auth-kSECRETCNTRL-SECRETSECRET */\n}\n"

func exportMap() Map {
	no := false
	return Map{
		Name: "example.com", Domain: "tail1234.ts.net", External: true, Policy: exportPolicy,
		Tailnet: Tailnet{
			Users: []User{
				{Login: "alice@example.com", Name: "Alice Smith", Role: "owner", Type: "member"},
				{Login: "carol@other.example", Name: "Carol", Role: "member", Type: "shared"},
				{Login: "dave", Name: "Dave"},
			},
			Devices: []Device{
				{
					ID: "1", Name: "phone.tail1234.ts.net.", User: "alice@example.com", OS: "android", ClientVersion: "1.104.1",
					Addresses: []string{"100.64.0.1", "fd7a:115c:a1e0::1"}, Online: new(true), Expires: "2027-01-01T00:00:00Z",
					AdvertisedRoutes: []string{}, EnabledRoutes: []string{},
				},
				{
					ID: "2", Name: "nas.tail1234.ts.net", Tags: []string{"tag:nas", "tag:server"}, User: "alice@example.com",
					Addresses: []string{"100.64.0.2"}, LastSeen: "2026-10-14T08:00:00Z", NoExpiry: true,
					AdvertisedRoutes: []string{"192.168.1.0/24", "10.0.0.0/8"}, EnabledRoutes: []string{"192.168.1.0/24"},
				},
				{
					ID: "3", Name: "exit.tail1234.ts.net", Tags: []string{"tag:exit"}, Addresses: []string{"100.64.0.3"},
					AdvertisedRoutes: []string{"0.0.0.0/0", "::/0"}, EnabledRoutes: []string{"0.0.0.0/0", "::/0"},
				},
				{ID: "4", Name: "weird|name", User: "dave", Addresses: []string{"100.64.0.5"}, Shared: true, Authorized: &no},
			},
		},
	}
}

func exported(m Map, change func(*ExportOptions)) string {
	o := everything
	if change != nil {
		change(&o)
	}
	return Export(m, o, testTime)
}

func TestExportOfEverything(t *testing.T) {
	text := exported(exportMap(), nil)
	if !strings.HasPrefix(text, "# Map of my Tailscale network\n\nHere is a map of my Tailscale network.") {
		t.Error(text[:100])
	}
	has(t, text,
		"](https://tailscale.com/docs/reference/syntax/policy-file)", "#autogroups)",
		"](https://bropines.github.io/tailsocks/remote-management/)",
		"- Name: example.com\n", "- MagicDNS domain: tail1234.ts.net\n", "- Control server: Tailscale\n",
		"The policy is managed outside", "- Map made: 2026-10-14 17:46 UTC\n",
		"## Users (3)\n", "| alice@example.com | Alice Smith | owner |", "| carol@other.example | Carol | shared in from another tailnet |",
		"- group:family: alice@example.com, bob@example.com\n",
		"## Devices (4)\n",
		"| phone | alice@example.com | android | 1.104.1 | 100.64.0.1 | fd7a:115c:a1e0::1 | online | — | — | 2027-01-01T00:00:00Z |",
		"| nas | tag:nas, tag:server | — | — | 100.64.0.2 | — | last seen 2026-10-14T08:00:00Z | — | "+
			"192.168.1.0/24 (approved), 10.0.0.0/8 (not approved) | never (expiry disabled) |",
		"| advertised, approved | — | — |",
		// Unknown routes are not "none".
		`| weird\|name | dave; shared in from another tailnet; not authorized | — | — | 100.64.0.5 | — | unknown | unknown | unknown | — |`,
		"alice@example.com", "Ask carol@private.example, or Dave, at 203.0.113.7.",
	)
	// The policy has three backticks in a row, so four are needed.
	has(t, text, "\n````jsonc\n// The family tailnet. ```not a fence```\n{\n")
	if !strings.HasSuffix(text, "}\n````\n") {
		t.Errorf("the end is %q", text[len(text)-40:])
	}
	hasNot(t, text, "headscale.net", "SECRET", "Hidden:", "Replaced", "Left out")
	for s, want := range map[string]string{"{}": "```", "a ````` b": "``````", "``": "```"} {
		if got := fenceFor(s); got != want {
			t.Errorf("%q: %s", s, got)
		}
	}
	m := exportMap()
	m.Policy = "{}"
	if text := exported(m, nil); !strings.HasSuffix(text, "\n```jsonc\n{}\n```\n") {
		t.Errorf("the end is %q", text[len(text)-40:])
	}
}

func TestExportHasOnlyWhatWasChosen(t *testing.T) {
	// Nothing at all. The text still says what it does not have.
	text := Export(exportMap(), ExportOptions{}, testTime)
	has(t, text, "Left out of this map: Tailnet; Users; Groups, as the policy defines them; Devices; Policy file.\n",
		"Hidden: Logins and names, addresses.\n")
	hasNot(t, text, "## ", "alice", "Alice", "dave", "100.64", "192.168", "tag:nas", "example.com", "tail1234", "nas")

	for part, options := range map[string]ExportOptions{
		"## Tailnet": {Tailnet: true}, "## Users (3)": {Users: true}, "## Groups": {Groups: true},
		"## Devices (4)": {Devices: true}, "## Policy file": {Policy: true},
	} {
		text := Export(exportMap(), options, testTime)
		has(t, text, part)
		if n := strings.Count(text, "\n## "); n != 1 {
			t.Errorf("%s: %d parts", part, n)
		}
	}
	// Comments are a choice of their own.
	text = exported(exportMap(), func(o *ExportOptions) { o.Comments = false })
	hasNot(t, text, "not a fence", "Ask", "auth key", "/*")
	has(t, text, "Left out of this map: comments in the policy file.\n", "[fd00::7]:22")
}

func TestExportHides(t *testing.T) {
	logins := []string{"alice", "Alice", "Smith", "bob", "carol", "Carol", "dave", "Dave", "example.com", "other.example", "private.example", "tail1234", "u0040"}
	addresses := []string{
		"100.64.0.1", "100.64.0.2", "100.64.0.5", "fd7a:115c:a1e0::1", "192.168.", "10.0.0.0", "10.1.2", "fd00", ":7]", "203.0.113",
	}
	for _, show := range []Show{Hide, Replace, "something new"} {
		text := exported(exportMap(), func(o *ExportOptions) { o.Logins, o.Addresses = show, show })
		hasNot(t, text, logins...)
		hasNot(t, text, addresses...)
		// These say nothing about this tailnet.
		has(t, text, "100.64.0.0/10:*", `"0.0.0.0/0"`, "tag:server", "phone")
	}
	// Each is a choice of its own.
	text := exported(exportMap(), func(o *ExportOptions) { o.Logins = Hide })
	hasNot(t, text, logins...)
	has(t, text, addresses...)
	has(t, text, "[login]", "Hidden: Logins and names.\n")
	text = exported(exportMap(), func(o *ExportOptions) { o.Addresses = Hide })
	hasNot(t, text, addresses...)
	has(t, text, "alice@example.com", "[address]", "[network]", "Hidden: addresses.\n")
}

func TestExportReplaces(t *testing.T) {
	text := exported(exportMap(), func(o *ExportOptions) { o.Logins, o.Addresses = Replace, Replace })
	has(t, text, "Replaced with made-up values", "Do not put them into a policy.")
	// Who owns the phone is also who is in the group.
	i := strings.Index(text, "| phone | ")
	owner, _, _ := strings.Cut(text[i+len("| phone | "):], " |")
	if !strings.HasPrefix(owner, "user") || !strings.HasSuffix(owner, ".invalid") {
		t.Fatalf("the owner is %q", owner)
	}
	has(t, text, "- group:family: "+owner+", user", `"group:family": ["`+owner+`", "user`)
	_, domain, _ := strings.Cut(owner, "@")
	has(t, text, `"user:*@`+domain+`"`)
	// Headscale's "dave" and "dave@" are the same.
	h := newHider(&Map{Tailnet: Tailnet{Users: []User{{Login: "dave"}}}}, &ExportOptions{Logins: Replace})
	if a, b := h.login("dave"), h.login("dave@"); b != a+"@" || a == "dave" {
		t.Errorf("%s and %s", a, b)
	}
	// Any form is found, or hidden with what is around it.
	h = newHider(&Map{}, &ExportOptions{})
	for word, want := range map[string]string{
		"alice@example.com:22": "[login]:22", "алиса@пример.рф": "[login]", "a@github": "[login]",
		"group:eng@example.com": "group:[login]", "tag:web:443": "tag:web:443", "*:*": "*:*",
		"10.0.0.1:22,80": "[address]:22,80", "10.0.0.1-10.0.0.9": "[address]-[address]",
		"add 10.0.0.0/8": "add [network]", "::1": "[address]", "::ffff:10.0.0.1": "[address]",
		"1:2:3:4:5:6:7:8:22": "[address]", "08:00:00": "08:00:00", "::/0": "::/0", "0.0.0.0/0:*": "0.0.0.0/0:*",
	} {
		if got := h.hide(word); got != want {
			t.Errorf("%q becomes %q, want %q", word, got, want)
		}
	}
}

func TestExportOfABrokenPolicy(t *testing.T) {
	m := exportMap()
	m.Policy = `{"groups": {"group:a": ["bob@example.com`
	for _, change := range []func(*ExportOptions){
		func(o *ExportOptions) { o.Logins = Hide },
		func(o *ExportOptions) { o.Addresses = Replace },
		func(o *ExportOptions) { o.Comments = false },
	} {
		text := exported(m, change)
		hasNot(t, text, "jsonc", "bob")
		has(t, text, "The policy file is not here")
	}
	has(t, exported(m, nil), "The policy file does not parse.", "jsonc", `bob@example.com`)
}

func TestExportOfMissingLists(t *testing.T) {
	text := exported(Map{Policy: "{}"}, nil)
	has(t, text, "## Users (0)\n\nnot loaded\n", "## Devices (0)\n\nnot loaded\n", "as the policy defines them\n\nnone\n")
	text = exported(Map{Policy: "{}", Tailnet: Tailnet{Users: []User{}, Devices: []Device{}}}, nil)
	has(t, text, "## Users (0)\n\nnone\n", "## Devices (0)\n\nnone\n")
}

func TestExportForHeadscaleAndInRussian(t *testing.T) {
	inFile := false
	m := exportMap()
	m.Tailnet.Headscale, m.Version, m.InFile = true, "0.29.5", &inFile
	text := exported(m, nil)
	has(t, text, "# Map of my Headscale network\n", "](https://headscale.net/stable/ref/policy/)",
		"- Control server: Headscale 0.29.5\n", "kept in Headscale's database", "no user roles",
		"| alice@example.com | Alice Smith | — |")
	hasNot(t, text, "#autogroups", "Control server: Tailscale", "managed outside")

	text = exported(exportMap(), func(o *ExportOptions) { o.Russian, o.Logins = true, Hide })
	has(t, text, "# Карта моей сети Tailscale\n", "/tailsocks/ru/remote-management/", "Скрыто: логины и имена.\n", "## Устройства (4)\n")
}
