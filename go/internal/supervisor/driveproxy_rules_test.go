package supervisor

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// From a device on, tailscaled lets that device answer. Each switch changes
// only its own protection, and at first both are on.
func TestDriveProxyDoesNotTrustAnswers(t *testing.T) {
	w := newDAVWorld(t)
	url, password := w.on()
	if p := w.i.View().DriveProxy; p.AllowRedirects || p.AllowAnyPages {
		t.Fatalf("a protection is off at first: %+v", p)
	}
	const to, theirs = "http://elsewhere.example/a%20b", "script-src 'none'"
	check := func(redirects, anyPages bool) {
		t.Helper()
		for _, code := range []int{200, 201, 207, 304, 401, 404, 300, 301, 302, 303, 307, 308, 399} {
			w.mu.Lock()
			w.answer = func(rw http.ResponseWriter, _ *http.Request) {
				h := rw.Header()
				h.Set("Location", to)
				h.Set("Refresh", "0; url="+to)
				h.Set("WWW-Authenticate", `Basic realm="theirs"`)
				h.Set("Set-Cookie", "a=b")
				h.Set("Content-Security-Policy", theirs)
				rw.WriteHeader(code)
			}
			w.mu.Unlock()
			what := fmt.Sprintf("%d, redirects %v, any pages %v", code, redirects, anyPages)
			got, body, h := ask(t, "GET", url+"/me@example.com/nas/page.html", password)
			if h.Get("WWW-Authenticate") != "" || h.Get("Set-Cookie") != "" {
				t.Errorf("%s: %v", what, h)
			}
			if n := len(w.requests()); n != 1 {
				t.Errorf("%s: the proxy sent %d requests", what, n)
			}
			if code >= 300 && code < 400 && code != 304 && !redirects {
				if got != http.StatusBadGateway || !strings.Contains(body, "another address") || h.Get("Location")+h.Get("Refresh") != "" {
					t.Errorf("%s: %d, %s, %v", what, got, body, h)
				}
				continue
			}
			want, refresh, policies := code, "", []string{theirs}
			if code == 401 {
				want = http.StatusForbidden
			}
			if redirects {
				refresh = "0; url=" + to
			}
			if !anyPages {
				policies = append(policies, drivePolicy)
			}
			if got != want || h.Get("Location") != to || h.Get("Refresh") != refresh {
				t.Errorf("%s: %d, %v", what, got, h)
			}
			if got := h.Values("Content-Security-Policy"); !slices.Equal(got, policies) {
				t.Errorf("%s: the policies are %q, want %q", what, got, policies)
			}
		}
	}
	check(false, false)
	for _, rules := range [][2]bool{{true, false}, {false, true}, {true, true}, {false, false}} {
		if err := w.set(DriveProxyChange{AllowRedirects: &rules[0], AllowAnyPages: &rules[1]}); err != nil {
			t.Fatal(err)
		}
		if p := w.i.View().DriveProxy; p.AllowRedirects != rules[0] || p.AllowAnyPages != rules[1] || p.State != protocol.DriveProxyOpen {
			t.Errorf("after %v: %+v", rules, p)
		}
		check(rules[0], rules[1])
	}
}

// A page without a policy of its own gets exactly ours.
func TestDriveProxyPolicyIsTheOneOfTheCore(t *testing.T) {
	w := newDAVWorld(t)
	url, password := w.on()
	_, _, h := ask(t, "GET", url+"/page.html", password)
	if got := h.Values("Content-Security-Policy"); !slices.Equal(got, []string{drivePolicy}) {
		t.Errorf("the policies are %q", got)
	}

	source, err := os.ReadFile(filepath.Join("..", "..", "..", "build", "ts-src", "ipn", "ipnlocal", "peerapi.go"))
	if errors.Is(err, fs.ErrNotExist) {
		t.Skip("NOT CHECKED: the core's source is not there")
	}
	if err != nil {
		t.Fatal(err)
	}
	found := regexp.MustCompile("Set\\(\"Content-Security-Policy\", `([^`]*)`\\)").FindAllSubmatch(source, -1)
	if strings.Count(string(source), "Content-Security-Policy") != 1 || len(found) != 1 {
		t.Fatal("the policy of PeerAPI is not where it was. Look at it, and at drivePolicy")
	}
	if theirs := string(found[0][1]); theirs != drivePolicy {
		t.Errorf("PeerAPI now sends %q, but drivePolicy is %q", theirs, drivePolicy)
	}
}

// What comes before an answer has headers too, which nobody checks.
func TestDriveProxyOnlyPassesOnAnswers(t *testing.T) {
	w := newDAVWorld(t)
	url, password := w.on()
	w.mu.Lock()
	w.answer = func(rw http.ResponseWriter, _ *http.Request) {
		rw.Header().Set("Set-Cookie", "early=1")
		rw.WriteHeader(http.StatusEarlyHints)
		rw.Header().Del("Set-Cookie")
		io.WriteString(rw, "the answer")
	}
	w.mu.Unlock()
	c, err := net.Dial("tcp", strings.TrimPrefix(url, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	io.WriteString(c, "GET / HTTP/1.1\r\nHost: x\r\nAuthorization: "+basic(password)+"\r\nConnection: close\r\n\r\n")
	b, err := io.ReadAll(c)
	if text := string(b); err != nil || !strings.HasPrefix(text, "HTTP/1.1 200") || !strings.HasSuffix(text, "the answer") || strings.Contains(text, "early") {
		t.Errorf("%q, %v", text, err)
	}
}

// Whatever is allowed, no device gets the password. A request that cannot be
// sent without it is refused, and says why.
func TestDriveProxyPasswordNeverReachesADevice(t *testing.T) {
	w := newDAVWorld(t)
	url, password := w.on()
	address := strings.Replace(url, "http://", "http://tailsocks:"+password+"@", 1)
	for _, allow := range []bool{false, true} {
		if err := w.set(DriveProxyChange{AllowRedirects: &allow, AllowAnyPages: &allow}); err != nil {
			t.Fatal(err)
		}
		// Without its login, the rest of a header stays as it was.
		lock := "/nas/a> (<urn:uuid:1>)"
		code, _, _ := ask(t, "PUT", url+"/nas/a", password,
			"If", "<"+address+lock, "Referer", address+"/nas/", "Origin", address, "X-Other", address,
			"Destination", address+"/nas/b", "Cookie", password, "Proxy-Authorization", basic(password))
		got := w.requests()
		if code != http.StatusOK || len(got) != 1 {
			t.Fatalf("allowed: %v: %d, %d requests", allow, code, len(got))
		}
		h := got[0].Header
		if text := fmt.Sprint(h); strings.Contains(text, password) || strings.Contains(text, strings.TrimPrefix(basic(password), "Basic ")) {
			t.Errorf("allowed: %v: the device gets %s", allow, text)
		}
		if h.Get("If") != "<"+url+lock || h.Get("Referer") != url+"/nas/" ||
			h.Get("Destination") != "http://100.100.100.100:8080/nas/b" {
			t.Errorf("allowed: %v: what is left of the headers: %v", allow, h)
		}

		refused := func(what string, code int, body string) {
			t.Helper()
			if n := len(w.requests()); n != 0 || code != http.StatusBadRequest || !strings.Contains(body, "not sent") || strings.Contains(body, password) {
				t.Errorf("allowed: %v: %s: %d requests, %d, %s", allow, what, n, code, body)
			}
		}
		for _, header := range []string{
			"X-" + password, "If", "X-Other", "X-Basic", "X-Lower", "Destination",
		} {
			value := map[string]string{
				"X-" + password: "x", "If": "<http://other:" + password + "@127.0.0.1/a>", "X-Basic": basic(password),
				"X-Lower": strings.ToLower(password), "X-Other": password, "Destination": url + "/" + password,
			}[header]
			code, body, _ := ask(t, "PUT", url+"/nas/a", password, header, value)
			refused(header, code, body)
		}
		encoded := fmt.Sprintf("%%%02X%s", password[0], password[1:])
		for _, path := range []string{password, encoded, "?" + password, "?" + encoded} {
			code, body, _ := ask(t, "GET", url+"/"+path, password)
			refused("in the address", code, body)
		}
	}
}

// No other address than Taildrive's is sent as the destination.
func TestDriveProxyDestination(t *testing.T) {
	w := newDAVWorld(t)
	url, password := w.on()
	const theirs = "http://elsewhere.example/a%20b"
	for _, tt := range []struct {
		sent []string
		want string
	}{
		{[]string{theirs}, "http://100.100.100.100:8080/a%20b"},
		{[]string{"/a%20b"}, "http://100.100.100.100:8080/a%20b"},
		{[]string{"", theirs}, ""},
		{[]string{"/first", theirs}, "http://100.100.100.100:8080/first"},
		{[]string{"foo:elsewhere.example"}, ""},
		{[]string{"http://%zz/"}, ""},
	} {
		req, err := http.NewRequest("MOVE", url+"/a", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.SetBasicAuth("tailsocks", password)
		req.Header["Destination"] = tt.sent
		resp, err := (&http.Transport{DisableKeepAlives: true}).RoundTrip(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		got := w.requests()
		if len(got) != 1 {
			t.Fatalf("%q: %d requests, %d", tt.sent, len(got), resp.StatusCode)
		}
		if all := got[0].Header.Values("Destination"); strings.Join(all, "|") != tt.want {
			t.Errorf("%q became %q, want %q", tt.sent, all, tt.want)
		}
	}
}

// The trailer comes after the body, so it is not checked: it is never sent.
func TestDriveProxySendsNoTrailer(t *testing.T) {
	w := newDAVWorld(t)
	url, password := w.on()
	read := make(chan http.Header, 1)
	w.mu.Lock()
	w.answer = func(_ http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		read <- r.Trailer
	}
	w.mu.Unlock()
	req, err := http.NewRequest("PUT", url+"/a", io.NopCloser(strings.NewReader("text")))
	if err != nil {
		t.Fatal(err)
	}
	req.ContentLength = -1
	req.Trailer = http.Header{"X-Late": {password}}
	req.SetBasicAuth("tailsocks", password)
	resp, err := (&http.Transport{DisableKeepAlives: true}).RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	select {
	case got := <-read:
		if strings.Contains(fmt.Sprint(got), password) {
			t.Errorf("the device gets %v", got)
		}
	case <-time.After(10 * time.Second):
		t.Errorf("the request did not arrive: %d", resp.StatusCode)
	}
}

// Without a policy that every daemon reads, nothing listens. A new layer
// tries again, because it may be starting that daemon again itself.
func TestDriveProxyNeedsDaemonsThatFollow(t *testing.T) {
	w := newDAVWorld(t)
	w.i.webdav.delay = func(int) time.Duration { return time.Millisecond }
	var asked, good atomic.Int64
	good.Store(1 << 30)
	w.i.cfg.Follows = func() error {
		if asked.Add(1) < good.Load() {
			return errors.New("another daemon")
		}
		return nil
	}
	isFailed := func(v protocol.Account) bool {
		return v.DriveProxy.State == protocol.DriveProxyFailed && strings.Contains(v.DriveProxy.Problem, "another daemon")
	}
	yes := true
	if err := w.set(DriveProxyChange{On: &yes}); !errors.Is(err, errDriveFollows) || !isFailed(w.i.View()) {
		t.Fatalf("%v, %+v", err, w.i.View().DriveProxy)
	}
	if c, err := net.Dial("tcp", w.i.View().DriveProxy.Addr); err == nil {
		c.Close()
		t.Error("it is open")
	}
	if n := asked.Load(); n != 1 {
		t.Errorf("a user's change was tried %d times", n)
	}

	// It gives up, and the reason stays.
	asked.Store(0)
	w.i.OpenDriveProxy()
	for end := time.Now().Add(10 * time.Second); asked.Load() <= account.DefaultRestarts && time.Now().Before(end); {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(20 * time.Millisecond)
	if n := asked.Load(); n != account.DefaultRestarts+1 || !isFailed(w.i.View()) {
		t.Errorf("after %d tries: %+v", n, w.i.View().DriveProxy)
	}

	asked.Store(0)
	good.Store(3)
	w.i.OpenDriveProxy()
	until(t, w.i, "open", func(v protocol.Account) bool { return v.DriveProxy.State == protocol.DriveProxyOpen })

	// Leave ends the wait for the next try.
	w = newDAVWorld(t)
	w.i.cfg.Follows = func() error { return errors.New("another daemon") }
	if err := w.set(DriveProxyChange{On: &yes}); err == nil {
		t.Fatal("it is open")
	}
	w.i.webdav.delay = func(int) time.Duration { return time.Hour }
	w.i.tryDriveProxy(1)
	w.i.leaveDriveProxy()
	if w.i.webdav.again == nil || w.i.webdav.again.Stop() {
		t.Error("the next try still waits after Leave")
	}
}
