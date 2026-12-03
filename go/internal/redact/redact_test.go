package redact

import (
	"bytes"
	"log"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"tailscale.com/net/tshttpproxy"
)

// Everything here is made up.
const hex64 = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func TestKeys(t *testing.T) {
	for in, want := range map[string]string{
		"using tskey-auth-kMadeUp1CNTRL-AbCdEf_12 now":                           "using [key] now",
		"tskey-client-x-y, hskey-auth-abc":                                       "[key], [key]",
		"agent_TSMCP-" + hex64 + " (tsmcp-0a1b)":                                 "agent_[key] ([key])",
		"key privkey:" + hex64 + ".":                                             "key [key].",
		`{"NodeKey":"privkey:` + hex64 + `"}`:                                    `{"NodeKey":"[key]"}`,
		`proxy "http://bob:pa%40ss@10.0.0.1:3128"`:                               `proxy "http://[password]@10.0.0.1:3128"`,
		"socks5://bob:p@ss/w@proxy:1080 failed":                                  "socks5://[password]@proxy:1080 failed",
		"http://only-a-token@proxy":                                              "http://[password]@proxy",
		`(auth "Basic Ym9iOnMzY3JldA...(24 total)")`:                             `(auth "Basic [password](24 total)")`,
		"Authorization: Bearer abc.def-ghi":                                      "Authorization: [password]",
		"Authorization: Bearer abc":                                              "Authorization: [password]",
		`{"password": "ab", "x":1}`:                                              `{"password": "[password]", "x":1}`,
		`{\"AuthKey\":\"opaque\"}`:                                               `{\"AuthKey\":\"[password]\"}`,
		"token=abc&x=1":                                                          "token=[password]&x=1",
		"tailscale up --auth-key opaque --ssh":                                   "tailscale up --auth-key [password] --ssh",
		"preauth key: 0a1b2c":                                                    "preauth key: [password]",
		"psk:" + hex64 + ", tcomFwWCCAIsKOqPUux6ClG2RM4A_vOq4VBzGgHGGjq9OsJuFK.": "[key], [key].",
		`scan "tsremote:1?c=012345&h=pc&n=nSelf" now`:                            `scan "[key]" now`,
		"TSP2:0A1B2C and tsp1:0a1b2c":                                            "[key] and [key]",
		`{"code":"012345"} code=012345`:                                          `{"code":"[code]"} code=[code]`,
		"exit code: 1, encode: 0123456, tc-backup-server-01":                     "exit code: 1, encode: 0123456, tc-backup-server-01",
		// Only private, so Keys leaves it.
		"nodekey:" + hex64 + " user@example.com 198.51.100.7": "nodekey:" + hex64 + " user@example.com 198.51.100.7",
		"a basic test, the keys stay":                         "a basic test, the keys stay",
	} {
		if got := Keys(in); got != want {
			t.Errorf("Keys(%q)\n got %q\nwant %q", in, got, want)
		}
	}
}

func TestHide(t *testing.T) {
	f := New(map[string]string{
		"home.example.org": "[tailnet name]",
		"/Users/alice":     "~",
		`C:\Users\alice`:   "~",
		"bob":              "[too short]",
	})
	for in, want := range map[string]string{
		"":                                 "",
		"tskey-auth-x":                     "[key]",
		"2026/11/30 21:25:07 wgengine: up": "2026/11/30 21:25:07 wgengine: up",
		"peer nodekey:" + hex64 + " seen":  "peer [node key] seen",
		"disco d:0123456789abcdef => [x]":  "disco [node key] => [x]",
		"mkey:" + hex64:                    "[node key]",
		"LogID: " + hex64:                  "LogID: [long value]",
		"user alice.b+c@mail.example.com.": "user [email].",
		"пользователь иван@почта.рф вошёл":                  "пользователь [email] вошёл",
		"AuthURL is https://login.tailscale.com/a/1a2b3c":   "AuthURL is https://login.tailscale.com/[link]",
		"open http://headscale.lan:8080/register/mkey:abc?": "open http://headscale.lan:8080/[link]",
		"open login.tailscale.com/a/1a2b3c":                 "open login.tailscale.com/[link]",
		"path /register/abcdef012345 here":                  "path /register/[link] here",
		"https://controlplane.tailscale.com":                "https://controlplane.tailscale.com",
		"derp1.tailscale.com: ok":                           "derp1.tailscale.com: ok",
		"laptop.tail1a2b.ts.net. and Tail1A2B.TS.NET":       "[tailnet name]. and [tailnet name]",
		"pc.example.beta.tailscale.net":                     "[tailnet name]",
		"http://pc.home.example.org/some/path":              "http://pc.[tailnet name]/[link]",
		"pc.Home.Example.org, myhome.example.org":           "pc.[tailnet name], myhome.example.org",
		"at /Users/alice/x but not /Users/alicette":         "at ~/x but not /Users/alicette",
		`in "C:\\Users\\Alice\\x" and C:\Users\alice\y`:     `in "~\\x" and ~\y`,
		"bob stays":            "bob stays",
		"node nAbCdEf123CNTRL": "node [node ID]",
		"wireguard AbCd/fGhIjKlMnOpQrStUvWxYz0123456789+/abcd=": "wireguard [long value]",

		// Addresses. Only public ones are hidden.
		"127.0.0.1:1055 10.1.2.3 172.16.0.1 192.168.1.1 169.254.1.1": "127.0.0.1:1055 10.1.2.3 172.16.0.1 192.168.1.1 169.254.1.1",
		"100.64.0.1 100.127.255.255 224.0.0.1 0.0.0.0/0":             "100.64.0.1 100.127.255.255 224.0.0.1 0.0.0.0/0",
		"100.63.255.255 100.128.0.0":                                 "[public IP] [public IP]",
		"from 198.51.100.7:41641, 203.0.113.0/24":                    "from [public IP]:41641, [public IP]/24",
		"999.1.1.1 1.104.5":                                          "999.1.1.1 1.104.5",
		"::1 fd7a:115c:a1e0::1 fe80::1%en0 ::/0 ff02::1 [fc00::2]:1": "::1 fd7a:115c:a1e0::1 fe80::1%en0 ::/0 ff02::1 [fc00::2]:1",
		"to [2001:db8::7]:443":                                       "to [[public IP]]:443",
		"dial 2001:db8::7: refused":                                  "dial [public IP]: refused",
		"2001:db8:1:2:3:4:5:6":                                       "[public IP]",
		"addr:2001:db8::7":                                           "addr:[public IP]",
		"::ffff:198.51.100.7 ::ffff:10.0.0.1":                        "[public IP] ::ffff:10.0.0.1",
		"mac 02:00:5e:00:53:01":                                      "mac [address]",
	} {
		if got := f.Hide(in); got != want {
			t.Errorf("Hide(%q)\n got %q\nwant %q", in, got, want)
		}
	}
}

// A line of a log that is in a report passes twice.
func TestTwice(t *testing.T) {
	f := New(map[string]string{"home.example.org": "[tailnet name]"})
	in := "tskey-auth-x http://a:b@c/d?e pc.home.example.org a@b.example 198.51.100.7 2001:db8::1 password=x " + hex64
	once := f.Hide(in)
	if twice := f.Hide(once); twice != once {
		t.Errorf("once  %q\ntwice %q", once, twice)
	}
	for _, secret := range []string{"tskey", "a:b", "/d", "home", "a@b", "198", "db8", "=x", "0123"} {
		if strings.Contains(once, secret) {
			t.Errorf("%q is still in %q", secret, once)
		}
	}
}

// tailscaled itself writes the user and the password of a proxy into its log,
// and the beginning of the header. This is its real line, so a new version
// that writes it differently is noticed here. ProxyFromEnvironment writes the
// address too, see the example in TestKeys. It is not called: that needs other
// proxy variables. Nothing here uses the network.
func TestProxyPasswordInTailscaledsLog(t *testing.T) {
	var out bytes.Buffer
	before := log.Writer()
	log.SetOutput(&out)
	defer log.SetOutput(before)
	u, err := url.Parse("http://made-up-user:made-up-password@proxy.example:3128")
	if err != nil {
		t.Fatal(err)
	}
	req := &http.Request{Host: "control.example:443"}
	var tr http.Transport
	tshttpproxy.SetTransportGetProxyConnectHeader(&tr)
	if req.Header, err = tr.GetProxyConnectHeader(t.Context(), u, "x:443"); err != nil {
		t.Fatal(err)
	}
	if err := tr.OnProxyConnectResponse(t.Context(), u, req, &http.Response{Status: "200 OK"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "proxy.example") {
		t.Fatalf("nothing was logged: %q", out.String())
	}
	got := Keys(out.String())
	t.Logf("tailscaled writes:\n%sshown as:\n%s", &out, got)
	for _, secret := range []string{"made-up", "bWFkZS11"} { // the second is base64
		if strings.Contains(got, secret) {
			t.Errorf("%q is in %q", secret, got)
		}
	}
}
