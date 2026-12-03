package update

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// github is a fake one. Every connection of its Checker ends here, whatever
// its address is, so a test never reaches the real one.
type github struct {
	t      *testing.T
	answer http.HandlerFunc
	server *httptest.Server

	mu     sync.Mutex
	dialed []string
	asked  []string
}

func newGitHub(t *testing.T) *github {
	g := &github{t: t}
	g.server = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		g.asked = append(g.asked, r.Method+" "+r.Host+r.URL.String())
		g.mu.Unlock()
		g.answer(w, r)
	}))
	g.server.Config.ErrorLog = nil
	g.server.StartTLS()
	t.Cleanup(g.server.Close)
	return g
}

func (g *github) addr() string { return g.server.Listener.Addr().String() }

func (g *github) checker(environ ...string) *Checker {
	pool := x509.NewCertPool()
	pool.AddCert(g.server.Certificate())
	return &Checker{
		Environ: append([]string{"X=y"}, environ...),                                      // never our own
		System:  func(context.Context) (SystemProxy, error) { return SystemProxy{}, nil }, // nor the system's
		Dial: func(ctx context.Context, network, addr string) (net.Conn, error) {
			g.mu.Lock()
			g.dialed = append(g.dialed, addr)
			g.mu.Unlock()
			return new(net.Dialer).DialContext(ctx, "tcp", g.addr())
		},
		// The certificate is for this name. TestOnlyGitHub uses the real one.
		tls: &tls.Config{RootCAs: pool, ServerName: "example.com"},
	}
}

func (g *github) check(body, installed string, betas bool) protocol.UpdateCheck {
	g.t.Helper()
	g.answer = func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, body) }
	return g.checker().Check(g.t.Context(), protocol.UpdateParams{Version: installed, Betas: betas})
}

func stable(tag string) string {
	return fmt.Sprintf(`{"tag_name":%q,"draft":false,"prerelease":false}`, tag)
}
func beta(tag string) string { return fmt.Sprintf(`{"tag_name":%q,"prerelease":true}`, tag) }
func list(all ...string) string {
	return "[" + strings.Join(all, ",") + "]"
}

// The cases of Android's UpdateCheckTest.
func TestOffer(t *testing.T) {
	inBeta := []string{beta("v5.1.0-beta.2"), beta("v5.1.0-beta.1"), stable("v5.0.1"), stable("v5.0.0"), stable("v4.10.2")}
	after := append([]string{stable("v5.1.0")}, inBeta...)
	late := append([]string{beta("v5.0.2-beta.1")}, after...)
	g := newGitHub(t)
	for _, c := range []struct {
		installed string
		all       []string
		betas     bool
		want      string // empty is UpdateCurrent
	}{
		{"5.0.0", inBeta, false, "v5.0.1"},
		{"5.0.1", inBeta, false, ""},
		{"5.0.1", after, false, "v5.1.0"},
		{"5.1.0", after, false, ""},
		{"5.0.0", inBeta, true, "v5.1.0-beta.2"},
		{"5.0.1", inBeta, true, "v5.1.0-beta.2"},
		{"5.0.1", after, true, "v5.1.0"},
		{"5.1.0", after, true, ""},
		{"5.1.0-beta.1", inBeta, false, ""},
		{"5.1.0-beta.2", inBeta, false, ""},
		{"5.1.0-beta.1", after, false, "v5.1.0"},
		{"5.1.0-beta.2", after, false, "v5.1.0"},
		{"5.1.0-beta.1", inBeta, true, "v5.1.0-beta.2"},
		{"5.1.0-beta.2", inBeta, true, ""},
		{"5.1.0-beta.2", after, true, "v5.1.0"},
		{"5.1.0-beta.2-dev", inBeta, true, ""},
		{"5.1.0", late, true, ""},
		{"5.1.0", late, false, ""},
		{"5.0.1", late, true, "v5.1.0"},
		{"5.1.0", []string{beta("v5.1.0-beta.3"), stable("v5.1.0")}, true, ""},
		{"5.1.0", []string{beta("v5.1.0-beta.3")}, true, ""},
		{"5.0.0", []string{stable("v5.1.0-beta.1")}, true, "v5.1.0-beta.1"},
		{"5.1.0-beta.2", []string{stable("v5.1.0-beta.10")}, true, "v5.1.0-beta.10"},
		{"?", []string{stable("v0.0.1")}, false, "v0.0.1"},
	} {
		got := g.check(list(c.all...), c.installed, c.betas)
		tag := ""
		if got.Release != nil {
			tag = got.Release.Tag
		}
		if tag != c.want || (c.want == "") != (got.Result == protocol.UpdateCurrent) || (c.want != "") != (got.Result == protocol.UpdateAvailable) {
			t.Errorf("%s, betas %v, from %v: got %+v, want %q", c.installed, c.betas, c.all, got, c.want)
		}
	}
}

// What has no release for this channel is neither an error nor "up to date".
func TestNone(t *testing.T) {
	g := newGitHub(t)
	for _, body := range []string{
		"[]",
		stable("nightly"),
		list(stable("latest"), stable("v5.1")),
		list(`{"tag_name":"v9.0.0","draft":true}`),
		list(beta("v5.1.0-beta.1"), stable("v5.2.0-beta.1"), beta("v5.3.0")),
		// They would become a part of an address.
		list(stable("v9.0.0/../../../other"), stable("v9.0.0 x"), stable("v9.0.0-\u202e"), stable("v9.0.0.1"), stable("v9.0.0-beta.1.2?"), stable("v9.0.0-"+strings.Repeat("x", 50))),
	} {
		if got := g.check(body, "5.0.0", false); got != (protocol.UpdateCheck{Result: protocol.UpdateNone, Source: protocol.UpdateSourceDirect}) {
			t.Errorf("%s: %+v", body, got)
		}
	}
	for _, betas := range []bool{false, true} {
		g.answer = func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
		}
		got := g.checker().Check(t.Context(), protocol.UpdateParams{Version: "0.1.0", Betas: betas})
		if got != (protocol.UpdateCheck{Result: protocol.UpdateNone, Source: protocol.UpdateSourceDirect}) {
			t.Errorf("no repository, betas %v: %+v", betas, got)
		}
	}
}

func TestBroken(t *testing.T) {
	g := newGitHub(t)
	for _, body := range []string{
		"", "<html>sign in to the Wi-Fi</html>", `{"tag_name":"v1.0.0"`, "null", "5", "{}", `{"message":"hello"}`, `[{"tag_name":5}, "x"]`,
		list(stable("v1.0.0")) + "x",
	} {
		got := g.check(body, "0.1.0", true)
		if got.Result != protocol.UpdateBroken || got.Error == "" || got.Release != nil {
			t.Errorf("%q: %+v", body, got)
		}
	}
	// One bad entry does not hide the others.
	if got := g.check(list(`{"tag_name":5}`, `"x"`, stable("v1.0.0")), "0.1.0", false); got.Result != protocol.UpdateAvailable {
		t.Errorf("with bad entries: %+v", got)
	}
	long := list(stable("v1.0.0"), `"`+strings.Repeat("x", maxAnswer)+`"`)
	if got := g.check(long, "0.1.0", false); got.Result != protocol.UpdateBroken || !strings.Contains(got.Error, "4 MB") {
		t.Errorf("a long answer: %+v", got)
	}
}

func TestTexts(t *testing.T) {
	g := newGitHub(t)
	text, err := json.Marshal(" ## New\r\n- \x1b]0;x\x07 <a>\n- б\n" + strings.Repeat("ж", maxNotes))
	if err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"tag_name":"v1.2.0+a_b","name":"One\n\u001b[31mTwo\u202e","body":%s,"html_url":"https://evil.example/"}`,
		text)
	got := g.check(body, "0.1.0", false)
	r := got.Release
	if r == nil {
		t.Fatalf("got %+v", got)
	}
	if r.Title != `One\x0a\x1b[31mTwo\u202e` {
		t.Errorf("the title is %q", r.Title)
	}
	if !strings.HasPrefix(r.Notes, "## New\n- \\x1b]0;x\\x07 <a>\n- б\nж") || len([]rune(r.Notes)) != maxNotes+1 || !strings.HasSuffix(r.Notes, "ж…") {
		t.Errorf("the notes are %.60q..., %d characters", r.Notes, len([]rune(r.Notes)))
	}
	if want := "https://github.com/bropines/tailsocks-desktop/releases/tag/v1.2.0+a_b"; r.Page != want {
		t.Errorf("the page is %s, want %s", r.Page, want)
	}
}

func TestStatus(t *testing.T) {
	g := newGitHub(t)
	soon := time.Now().Add(10 * time.Minute).Unix()
	for _, c := range []struct {
		name   string
		status int
		header map[string]string
		result string
		retry  int64 // about
	}{
		{"the hourly limit", 403, map[string]string{"X-RateLimit-Remaining": "0", "X-RateLimit-Reset": fmt.Sprint(soon)}, protocol.UpdateLimited, soon},
		{"the other limit", 403, map[string]string{"Retry-After": "600"}, protocol.UpdateLimited, soon},
		{"too many", 429, nil, protocol.UpdateLimited, 0},
		{"an impossible time", 429, map[string]string{"Retry-After": "9223372036854775807"}, protocol.UpdateLimited, 0},
		{"a negative time", 429, map[string]string{"X-RateLimit-Reset": "-9223372036854775808"}, protocol.UpdateLimited, 0},
		{"forbidden", 403, map[string]string{"X-RateLimit-Remaining": "59"}, protocol.UpdateRefused, 0},
		{"down", 503, nil, protocol.UpdateRefused, 0},
		{"nothing", 204, nil, protocol.UpdateRefused, 0},
	} {
		g.answer = func(w http.ResponseWriter, _ *http.Request) {
			for k, v := range c.header {
				w.Header().Set(k, v)
			}
			w.WriteHeader(c.status)
		}
		got := g.checker().Check(t.Context(), protocol.UpdateParams{Version: "0.1.0"})
		if got.Result != c.result || got.Status != c.status || got.RetryAt < c.retry-5 || got.RetryAt > c.retry+5 {
			t.Errorf("%s: %+v, want %s and about %d", c.name, got, c.result, c.retry)
		}
	}
}

func TestQuestions(t *testing.T) {
	g := newGitHub(t)
	for _, betas := range []bool{false, true} {
		g.check("[]", "0.1.0", betas)
	}
	want := []string{
		"GET api.github.com/repos/bropines/tailsocks-desktop/releases/latest",
		"GET api.github.com/repos/bropines/tailsocks-desktop/releases?per_page=10",
	}
	if !slices.Equal(g.asked, want) || !slices.Equal(g.dialed, []string{"api.github.com:443", "api.github.com:443"}) {
		t.Errorf("asked %q at %q", g.asked, g.dialed)
	}
}

func TestOnlyGitHub(t *testing.T) {
	g := newGitHub(t)
	for _, to := range []string{
		"https://evil.example/repos", "http://api.github.com/repos", "https://api.github.com:444/repos",
		"https://me:pw@api.github.com/repos", "https://api.github.com.evil.example/", "file:///etc/passwd",
	} {
		g.asked, g.dialed = nil, nil
		g.answer = func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Location", to)
			w.WriteHeader(http.StatusFound)
		}
		got := g.checker().Check(t.Context(), protocol.UpdateParams{Version: "0.1.0"})
		if got.Result != protocol.UpdateBroken || got.Error != errElsewhere.Error() || len(g.asked) != 1 || len(g.dialed) != 1 {
			t.Errorf("to %s: %+v, asked %q at %q", to, got, g.asked, g.dialed)
		}
	}

	// A renamed repository is on the same host.
	g.asked = nil
	g.answer = func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/repositories/1/releases" {
			io.WriteString(w, list(stable("v1.0.0")))
			return
		}
		http.Redirect(w, r, "https://api.github.com/repositories/1/releases", http.StatusMovedPermanently)
	}
	if got := g.checker().Check(t.Context(), protocol.UpdateParams{Version: "0.1.0"}); got.Result != protocol.UpdateAvailable {
		t.Errorf("after a move: %+v", got)
	}
	g.asked = nil
	g.answer = func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, r.URL.Path, http.StatusFound) }
	got := g.checker().Check(t.Context(), protocol.UpdateParams{Version: "0.1.0"})
	if got.Result != protocol.UpdateBroken || got.Error != errRedirects.Error() || len(g.asked) != 1+maxRedirects {
		t.Errorf("a loop: %+v, asked %d times", got, len(g.asked))
	}

	// Another server cannot answer instead.
	g.asked = nil
	c := g.checker()
	c.tls.ServerName = ""
	if got := c.Check(t.Context(), protocol.UpdateParams{}); got.Result != protocol.UpdateFailed || !strings.Contains(got.Error, "certificate") || len(g.asked) != 0 {
		t.Errorf("with another certificate: %+v, asked %q", got, g.asked)
	}
}

func TestNoAnswer(t *testing.T) {
	g := newGitHub(t)
	c := g.checker()
	c.Dial = func(context.Context, string, string) (net.Conn, error) {
		return nil, &net.DNSError{Err: "no such host", Name: "api.github.com"}
	}
	got := c.Check(t.Context(), protocol.UpdateParams{})
	if got.Result != protocol.UpdateFailed || !strings.Contains(got.Error, "no such host") || strings.Contains(got.Error, "/repos") {
		t.Errorf("without a network: %+v", got)
	}

	g.answer = func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "[")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}
	c = g.checker()
	c.timeout = 300 * time.Millisecond
	if got := c.Check(t.Context(), protocol.UpdateParams{}); got.Result != protocol.UpdateFailed || got.Error == "" {
		t.Errorf("an answer without an end: %+v", got)
	}
}

func TestProxy(t *testing.T) {
	bad := "the proxy in the variable"
	// The small letters come first. On Windows both are one variable, and
	// its last value counts.
	ofTwo := "http://127.0.0.1:1"
	if runtime.GOOS == "windows" {
		ofTwo = "http://127.0.0.1:2"
	}
	for _, c := range []struct {
		env         []string
		proxy, fail string
	}{
		{nil, "", ""},
		{[]string{"HTTP_PROXY=http://127.0.0.1:1"}, "", ""}, // it is not for https
		{[]string{"HTTPS_PROXY=http://me:secret@127.0.0.1:1"}, "http://127.0.0.1:1", ""},
		{[]string{"https_proxy=127.0.0.1:1", "HTTPS_PROXY=http://127.0.0.1:2"}, ofTwo, ""},
		{[]string{"ALL_PROXY=socks5h://me:secret@proxy.lan:1080"}, "socks5h://proxy.lan:1080", ""},
		{[]string{"ALL_PROXY=socks5://127.0.0.1:1", "HTTPS_PROXY=https://127.0.0.1:2"}, "https://127.0.0.1:2", ""},
		{[]string{"ALL_PROXY=socks5://127.0.0.1:1", "NO_PROXY=.github.com"}, "", ""},
		{[]string{"HTTPS_PROXY=http://127.0.0.1:1", "NO_PROXY=*"}, "", ""},
		{[]string{"HTTPS_PROXY=http://127.0.0.1:1", "NO_PROXY=example.com"}, "http://127.0.0.1:1", ""},
		{[]string{"HTTPS_PROXY=http://127.0.0.1:1", "HTTPS_PROXY="}, "", ""},
		{[]string{"ALL_PROXY=socks4://me:secret@127.0.0.1:1"}, "", bad},
		{[]string{"HTTPS_PROXY=http://me:secret%zz@127.0.0.1:1"}, "", bad},
		{[]string{"HTTPS_PROXY=http://me:secret@"}, "", bad},
	} {
		g := newGitHub(t)
		g.answer = func(w http.ResponseWriter, r *http.Request) {}
		checker := g.checker(c.env...)
		got := checker.Proxy(t.Context(), nil)
		if got.Proxy != c.proxy || (got.Error == "") != (c.fail == "") || !strings.Contains(got.Error, c.fail) || strings.Contains(got.Error, "secret") {
			t.Errorf("%q: %+v, want %q and the error %q", c.env, got, c.proxy, c.fail)
		}
		if c.fail == "" {
			continue
		}
		// Never directly instead.
		if check := checker.Check(t.Context(), protocol.UpdateParams{}); check.Result != protocol.UpdateFailed || check.Error != got.Error || len(g.dialed) != 0 {
			t.Errorf("%q: the check: %+v, connected to %q", c.env, check, g.dialed)
		}
	}
}

func TestThroughProxy(t *testing.T) {
	g := newGitHub(t)
	g.answer = func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, stable("v1.0.0")) }
	status := http.StatusOK
	var asked []string
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.Method+" "+r.Host+" "+r.Header.Get("Proxy-Authorization"))
		if status != http.StatusOK {
			w.WriteHeader(status)
			return
		}
		out, err := net.Dial("tcp", g.addr()) // whatever was asked for
		if err != nil {
			t.Error(err)
			return
		}
		defer out.Close()
		in, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer in.Close()
		io.WriteString(in, "HTTP/1.1 200 OK\r\n\r\n")
		go io.Copy(out, in)
		io.Copy(in, out)
	}))
	defer proxy.Close()
	u, err := url.Parse(proxy.URL)
	if err != nil {
		t.Fatal(err)
	}
	c := g.checker("HTTPS_PROXY=http://me:secret@" + u.Host)
	c.Dial = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if addr != u.Host {
			return nil, fmt.Errorf("connected to %s instead of the proxy", addr)
		}
		return new(net.Dialer).DialContext(ctx, network, addr)
	}
	got := c.Check(t.Context(), protocol.UpdateParams{Version: "0.1.0"})
	want := "CONNECT api.github.com:443 Basic " + base64.StdEncoding.EncodeToString([]byte("me:secret"))
	if got.Result != protocol.UpdateAvailable || got.Proxy != proxy.URL || !slices.Equal(asked, []string{want}) {
		t.Errorf("got %+v, the proxy was asked %q, want %q", got, asked, want)
	}
	for _, status = range []int{http.StatusProxyAuthRequired, http.StatusNotFound} {
		got = c.Check(t.Context(), protocol.UpdateParams{Version: "0.1.0"})
		if got.Result != protocol.UpdateFailed || got.Error == "" || strings.Contains(got.Error, "secret") || got.Proxy != proxy.URL {
			t.Errorf("the proxy answers %d: %+v", status, got)
		}
	}
	proxy.Close()
	if got = c.Check(t.Context(), protocol.UpdateParams{}); got.Result != protocol.UpdateFailed || strings.Contains(got.Error, "secret") {
		t.Errorf("without the proxy: %+v", got)
	}
}

// As in Android's AppVersionTest.
func TestVersion(t *testing.T) {
	inOrder := []string{"v4.10.2", "5.0.0", "5.0.1-beta.1", "5.0.1", "5.1.0-alpha.1", "5.1.0-alpha.2", "5.1.0-beta.2", "5.1.0-beta.10", "5.1.0", "5.1.1-beta.1", "v10.0.0"}
	for i, a := range inOrder {
		for j, b := range inOrder {
			va, okA := parseVersion(a)
			vb, okB := parseVersion(b)
			if !okA || !okB || (va.compare(vb) < 0) != (i < j) {
				t.Errorf("%s and %s are in the wrong order", a, b)
			}
		}
	}
	for a, b := range map[string]string{"v5.1.0": "5.1.0", "4.10.2-dev": "4.10.2", "5.1.0-beta.2-dev": "5.1.0-beta.2", "v2.0.0-beta": "2.0.0"} {
		va, _ := parseVersion(a)
		if vb, _ := parseVersion(b); va != vb || va == (version{}) {
			t.Errorf("%s is not %s", a, b)
		}
	}
	for _, s := range []string{"", "?", "latest", "5.1", "v5", "beta", "5.1.x", "5.1.0.1", "5.1.0-beta.1.2/..", "5.1.0-alpha.1.2/..", "1234567890.0.0", "5.1.0\n"} {
		if v, ok := parseVersion(s); ok {
			t.Errorf("%q is %v", s, v)
		}
	}
}

// The first public version is an alpha: GitHub's pre-release mark or the name
// alone makes it one that only the "Betas" switch finds.
func TestAlphaIsPrerelease(t *testing.T) {
	alpha := func(tag string) string { return fmt.Sprintf(`{"tag_name":%q,"prerelease":true}`, tag) }
	named := func(tag string) string { return fmt.Sprintf(`{"tag_name":%q}`, tag) } // not marked by GitHub
	g := newGitHub(t)
	for _, c := range []struct {
		installed string
		all       []string
		betas     bool
		want      string
	}{
		{"0.0.9", []string{alpha("v0.1.0-alpha.1")}, false, ""},
		{"0.0.9", []string{alpha("v0.1.0-alpha.1")}, true, "v0.1.0-alpha.1"},
		{"0.0.9", []string{named("v0.1.0-alpha.1")}, false, ""},
		{"0.0.9", []string{named("v0.1.0-alpha.1")}, true, "v0.1.0-alpha.1"},
		{"0.1.0-alpha.1", []string{alpha("v0.1.0-alpha.2"), alpha("v0.1.0-alpha.1")}, true, "v0.1.0-alpha.2"},
		{"0.1.0-alpha.1", []string{alpha("v0.1.0-alpha.2")}, false, ""},
		{"0.1.0-alpha.2", []string{alpha("v0.1.0-beta.1"), alpha("v0.1.0-alpha.2")}, true, "v0.1.0-beta.1"},
		{"0.1.0-alpha.1", []string{stable("v0.1.0"), alpha("v0.1.0-alpha.1")}, false, "v0.1.0"},
		{"0.1.0", []string{alpha("v0.1.0-alpha.9")}, true, ""},
	} {
		got := g.check(list(c.all...), c.installed, c.betas)
		tag := ""
		if got.Release != nil {
			tag = got.Release.Tag
		}
		if tag != c.want || (c.want != "") != (got.Result == protocol.UpdateAvailable) {
			t.Errorf("%s, betas %v, from %v: got %+v, want %q", c.installed, c.betas, c.all, got, c.want)
		}
	}
}
