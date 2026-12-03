package server

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"golang.org/x/net/dns/dnsmessage"
	"golang.org/x/net/proxy"
	"tailscale.com/tailcfg"
	"tailscale.com/types/dnstype"
)

// proxyDNSLab is a tailnet with split DNS only, as many are: a server for
// corp.example and none for other names. A web server here answers for every
// name, since all of them resolve to 127.0.0.1.
type proxyDNSLab struct {
	split, public *testDNS
	web           string // its port
	l             *layer
	c             *conn
	a             protocol.Account
}

func newProxyDNSLab(t *testing.T) *proxyDNSLab {
	t.Helper()
	lab := &proxyDNSLab{
		split:  newDNSAnswering(t, dnsmessage.RCodeSuccess, [4]byte{127, 0, 0, 1}),
		public: newDNSAnswering(t, dnsmessage.RCodeSuccess, [4]byte{127, 0, 0, 1}),
	}
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "web:"+r.Host)
	}))
	t.Cleanup(web.Close)
	lab.web = port(web.Listener.Addr().String())
	ctl, controlURL := localControl(t)
	ctl.DNSConfig = &tailcfg.DNSConfig{
		Proxied: true, Domains: []string{"test.ts.net"},
		Routes: map[string][]*dnstype.Resolver{"corp.example": {{Addr: lab.split.addr}}},
	}
	root := tempRoot(t)
	// The account's DNS servers; a test cannot use port 53, which our own list
	// would need.
	lab.l = startEnv(t, root, plainEnviron(), "TS_DNS_FALLBACK="+lab.public.addr)
	lab.c = connect(t, root)
	lab.a = lab.c.add("a", controlURL)
	lab.c.start(lab.a.ID)
	lab.a = lab.c.login(lab.a.ID)
	return lab
}

// viaSOCKS5 fetches http://host:web/ with the name given to the SOCKS5 proxy,
// as curl --proxy socks5h:// does.
func (lab *proxyDNSLab) viaSOCKS5(host string) (string, error) {
	d, err := proxy.SOCKS5("tcp", lab.a.SocksAddr, nil, proxy.Direct)
	if err != nil {
		return "", err
	}
	c := http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return d.(proxy.ContextDialer).DialContext(ctx, network, addr)
		},
		DisableKeepAlives: true,
	}}
	return get(&c, "http://"+net.JoinHostPort(host, lab.web)+"/")
}

func (lab *proxyDNSLab) viaHTTP(host string) (string, error) {
	c := http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{
		Proxy: http.ProxyURL(&url.URL{Scheme: "http", Host: lab.a.HTTPAddr}), DisableKeepAlives: true,
	}}
	return get(&c, "http://"+net.JoinHostPort(host, lab.web)+"/")
}

func get(c *http.Client, u string) (string, error) {
	r, err := c.Get(u)
	if err != nil {
		return "", err
	}
	defer r.Body.Close()
	b, err := io.ReadAll(r.Body)
	if r.StatusCode != http.StatusOK {
		return string(b), &url.Error{Op: "GET", URL: u, Err: io.ErrUnexpectedEOF}
	}
	return string(b), err
}

func (lab *proxyDNSLab) log(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(lab.l.s.cfg.Dir(lab.a.ID), "logs", "tailscaled.log"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestProxyNamesUseTailscaledDNS: names given to the proxies are looked up by
// tailscaled's own resolver, as 100.100.100.100 answers them: split DNS names
// by the tailnet's server for them, other names by the account's DNS servers,
// and never by this computer's resolver (core patch 42, once desktop 99o). Upstream asked
// the system for both, so the split name failed and the other name never
// reached the account's servers.
func TestProxyNamesUseTailscaledDNS(t *testing.T) {
	lab := newProxyDNSLab(t)
	// CONTROL: 100.100.100.100 knows the split name, as on such a tailnet.
	if m := askTailscaled(t, lab.a, "check.corp.example."); m.RCode != dnsmessage.RCodeSuccess || len(m.Answers) != 1 {
		t.Fatalf("CONTROL: 100.100.100.100 does not know the split name, so this shows nothing: %v", m.GoString())
	}
	for _, way := range []struct {
		name string
		get  func(string) (string, error)
	}{{"SOCKS5", lab.viaSOCKS5}, {"HTTP", lab.viaHTTP}} {
		split, public := int(lab.split.asked.Load()), int(lab.public.asked.Load())
		host := strings.ToLower(way.name) + ".corp.example"
		if body, err := way.get(host); err != nil || body != "web:"+net.JoinHostPort(host, lab.web) {
			t.Errorf("%s, a split DNS name: %q, %v", way.name, body, err)
		}
		if !slices.Contains(lab.split.since(split), host+".") {
			t.Errorf("%s: the split DNS server was not asked for %s: %q", way.name, host, lab.split.since(split))
		}
		if slices.Contains(lab.public.since(public), host+".") {
			t.Errorf("%s: a split DNS name went to the other servers", way.name)
		}
		other := strings.ToLower(way.name) + ".site.test"
		if body, err := way.get(other); err != nil || body != "web:"+net.JoinHostPort(other, lab.web) {
			t.Errorf("%s, another name: %q, %v (it can only resolve through tailscaled's servers)", way.name, body, err)
		}
		if !slices.Contains(lab.public.since(public), other+".") {
			t.Errorf("%s: the account's DNS servers were not asked for %s: %q", way.name, other, lab.public.since(public))
		}
	}
	if log := lab.log(t); strings.Contains(log, "client connection failed: lookup") || strings.Contains(log, "no such host") {
		t.Errorf("a lookup failed:\n%s", log)
	}
}

// TestProxyNamesDoH: with a DNS-over-HTTPS server for the proxies, the
// tailnet's names still go to its split DNS server, other names to the DoH
// server only. If that one fails, the connection fails with the reason, and
// nobody else is asked.
func TestProxyNamesDoH(t *testing.T) {
	lab := newProxyDNSLab(t)
	doh := newDNSAnswering(t, dnsmessage.RCodeSuccess, [4]byte{127, 0, 0, 1}) // its names only
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q, err := io.ReadAll(r.Body)
		if err != nil || r.Method != "POST" || r.Header.Get("Content-Type") != "application/dns-message" {
			http.Error(w, "bad", http.StatusBadRequest)
			return
		}
		c, err := net.Dial("tcp", doh.addr)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer c.Close()
		var answer []byte
		if err = writeTCP(c, q); err == nil {
			answer, err = readTCP(c)
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/dns-message")
		w.Write(answer)
	}))
	defer srv.Close()

	lab.c.wantCode(protocol.CodeBadRequest, protocol.MethodAccountControl,
		protocol.ControlParams{ID: lab.a.ID, ProxyDoH: new("dns.example/dns-query")})
	address := srv.URL + "/dns-query"
	lab.c.control(protocol.ControlParams{ID: lab.a.ID, ProxyDoH: &address})
	lab.a = lab.c.newUp(lab.a)
	if lab.a.Options.ProxyDoH != address {
		t.Fatalf("the option: %+v", lab.a.Options)
	}
	var info protocol.DNS
	lab.c.must(protocol.MethodAccountDNS, protocol.AccountParams{ID: lab.a.ID}, &info)
	if info.Proxies != protocol.ProxyDNSDoH || info.DoH != address {
		t.Errorf("what the proxies do: %+v", info)
	}

	split, public, viaDoH := int(lab.split.asked.Load()), int(lab.public.asked.Load()), int(doh.asked.Load())
	if body, err := lab.viaSOCKS5("web.corp.example"); err != nil || !strings.HasPrefix(body, "web:web.corp.example") {
		t.Errorf("a split DNS name: %q, %v", body, err)
	}
	if body, err := lab.viaHTTP("other.site.test"); err != nil || !strings.HasPrefix(body, "web:other.site.test") {
		t.Errorf("another name through HTTP: %q, %v", body, err)
	}
	if body, err := lab.viaSOCKS5("socks.site.test"); err != nil || !strings.HasPrefix(body, "web:socks.site.test") {
		t.Errorf("another name through SOCKS5: %q, %v", body, err)
	}
	if got := lab.split.since(split); !slices.Contains(got, "web.corp.example.") {
		t.Errorf("the split DNS server was asked %q", got)
	}
	if got := doh.since(viaDoH); !slices.Contains(got, "other.site.test.") || !slices.Contains(got, "socks.site.test.") || slices.Contains(got, "web.corp.example.") {
		t.Errorf("the DoH server was asked %q", got)
	}
	if got := lab.public.since(public); slices.Contains(got, "other.site.test.") || slices.Contains(got, "socks.site.test.") {
		t.Errorf("the account's servers were asked instead of the DoH server: %q", got)
	}

	// The DoH server is gone: no answer from elsewhere, and the reason is in
	// tailscaled's log.
	srv.Close()
	public = int(lab.public.asked.Load())
	if body, err := lab.viaSOCKS5("gone.site.test"); err == nil {
		t.Errorf("without the DoH server: %q", body)
	}
	if got := lab.public.since(public); slices.Contains(got, "gone.site.test.") {
		t.Errorf("the account's servers were asked instead: %q", got)
	}
	if log := lab.log(t); !strings.Contains(log, "lookup gone.site.test on the DNS-over-HTTPS server "+address) {
		t.Errorf("the reason is not in the log:\n%s", log[max(0, len(log)-3000):])
	}

	empty := ""
	lab.c.control(protocol.ControlParams{ID: lab.a.ID, ProxyDoH: &empty})
	lab.a = lab.c.newUp(lab.a)
	if body, err := lab.viaSOCKS5("back.site.test"); err != nil || !strings.HasPrefix(body, "web:back.site.test") {
		t.Errorf("back to tailscaled's DNS: %q, %v", body, err)
	}
}
