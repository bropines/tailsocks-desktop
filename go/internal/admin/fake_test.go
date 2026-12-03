package admin

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// All servers here are fakes on this computer, and so is everything that a
// test connects to. No secret is a real one.
const (
	apiToken    = "tskey-api-kAPI1CNTRL-examplesecretexample"
	oauthSecret = "tskey-client-kCLIENT1CNTRL-examplesecretexample"
	hsKey       = "hskey-api-AbCd-EfGh123-examplesecretexample"
	headscaleAt = "http://headscale.lan:8080"
)

type answer struct {
	status int
	body   string
	header map[string]string
	cut    bool // the connection ends without an answer
}

type asked struct {
	method, path, auth, body, host string
	header                         http.Header
}

// fakeAPI answers "GET /path?query" or, if there is none, "GET /path". Of
// several answers each is given once, and the last one stays.
type fakeAPI struct {
	mu      sync.Mutex
	answers map[string][]answer
	asked   []asked
}

func (f *fakeAPI) on(request string, all ...answer) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.answers[request] = all
}

func (f *fakeAPI) ok(request, body string) { f.on(request, answer{status: 200, body: body}) }

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	f.asked = append(f.asked, asked{r.Method, r.URL.RequestURI(), r.Header.Get("Authorization"), string(body), r.Host, r.Header.Clone()})
	key := r.Method + " " + r.URL.RequestURI()
	if _, ok := f.answers[key]; !ok {
		key, _, _ = strings.Cut(key, "?")
	}
	a := answer{status: 404, body: "404 page not found"}
	if all := f.answers[key]; len(all) > 0 {
		a = all[0]
		if len(all) > 1 {
			f.answers[key] = all[1:]
		}
	}
	f.mu.Unlock()
	if a.cut {
		panic(http.ErrAbortHandler)
	}
	for k, v := range a.header {
		w.Header().Set(k, v)
	}
	w.WriteHeader(a.status)
	_, _ = io.WriteString(w, a.body)
}

// paths are those of the requests, such as "GET /version", and then forgets
// them.
func (f *fakeAPI) paths() (out []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, a := range f.asked {
		out = append(out, a.method+" "+a.path)
	}
	f.asked = nil
	return out
}

func (f *fakeAPI) last(t *testing.T) asked {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.asked) == 0 {
		t.Fatal("nothing was asked")
	}
	return f.asked[len(f.asked)-1]
}

type fakeHost struct {
	mu       sync.Mutex
	accounts []protocol.Account
	tun      *TUN
	tunWay   string   // "?" is not known
	via      []string // "account address"
	to       func(ctx context.Context) (net.Conn, error)
	regions  map[string][]Region // of each account, if it is connected
}

func (h *fakeHost) Regions(_ context.Context, account string) ([]Region, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	all, ok := h.regions[account]
	if !ok {
		return nil, errors.New("NOTCONNECTED")
	}
	return all, nil
}

func (h *fakeHost) Accounts() []protocol.Account {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.accounts)
}

func (h *fakeHost) set(accounts ...protocol.Account) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.accounts = accounts
}

func (h *fakeHost) TUN(context.Context) *TUN { return h.tun }

func (h *fakeHost) TUNWay(context.Context) (string, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.tunWay, h.tunWay != "?"
}

func (h *fakeHost) setTUN(way string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.tunWay = way
}

func (h *fakeHost) Dial(ctx context.Context, account, addr string) (net.Conn, error) {
	h.mu.Lock()
	h.via = append(h.via, account+" "+addr)
	h.mu.Unlock()
	return h.to(ctx)
}

// console is a Console with one profile and its secret.
type console struct {
	*Console
	t      *testing.T
	api    *fakeAPI
	host   *fakeHost
	id     string
	mu     sync.Mutex
	direct []string // what it connected to without an account
	clock  time.Time
	slept  []time.Duration
}

func newConsole(t *testing.T, p protocol.AdminProfileParams) *console {
	t.Helper()
	c := &console{t: t, api: &fakeAPI{answers: map[string][]answer{}}, host: &fakeHost{}}
	// After the recordings, and before their keys expire.
	c.clock = time.Date(2026, 10, 9, 18, 30, 0, 0, time.UTC)
	p.Name = "Test"
	var server *httptest.Server
	if p.Kind == kindHeadscale {
		server = httptest.NewServer(c.api)
		if p.URL == "" {
			p.URL = headscaleAt
		}
	} else {
		server = httptest.NewTLSServer(c.api)
	}
	t.Cleanup(server.Close)
	dial := func(ctx context.Context) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "tcp", server.Listener.Addr().String())
	}
	c.host.to = dial
	c.Console = New(t.TempDir(), c.host, []string{})
	c.Console.tls = &tls.Config{InsecureSkipVerify: true} // the name is another one
	c.Console.dial = func(ctx context.Context, _, addr string) (net.Conn, error) {
		c.mu.Lock()
		c.direct = append(c.direct, addr)
		c.mu.Unlock()
		return dial(ctx)
	}
	c.Console.now = func() time.Time {
		c.mu.Lock()
		defer c.mu.Unlock()
		return c.clock
	}
	c.Console.sleep = func(_ context.Context, d time.Duration) error {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.slept = append(c.slept, d)
		return nil
	}
	all, err := c.Save(p)
	if err != nil {
		t.Fatal(err)
	}
	c.id = all.Profiles[0].ID
	secret := map[string]string{kindToken: apiToken, kindOAuth: oauthSecret, kindHeadscale: hsKey}[p.Kind]
	if _, err := c.SetSecret(c.id, secret); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		c.Console.mu.Lock()
		defer c.Console.mu.Unlock()
		c.forget(c.id) // closes its connections, for which the server waits
	})
	return c
}

func (c *console) later(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.clock = c.clock.Add(d)
}

func (c *console) profile() protocol.AdminProfile {
	c.t.Helper()
	all, err := c.Profiles()
	if err != nil || len(all.Profiles) != 1 {
		c.t.Fatalf("%+v, %v", all, err)
	}
	return all.Profiles[0]
}

func (c *console) devices(refresh bool) (protocol.AdminDevices, error) {
	return c.Devices(context.Background(), protocol.AdminListParams{Profile: c.id, Refresh: refresh})
}

func (c *console) preview(p protocol.AdminChangeParams) protocol.AdminPreview {
	c.t.Helper()
	p.Profile = c.id
	out, err := c.Preview(context.Background(), p)
	if err != nil {
		c.t.Fatalf("%s: %v", p.Action, err)
	}
	return out
}

func (c *console) apply(plan string) protocol.AdminApplied {
	c.t.Helper()
	out, err := c.Apply(context.Background(), protocol.AdminApplyParams{Profile: c.id, Plan: plan})
	if err != nil {
		c.t.Fatal(err)
	}
	return out
}

// change makes a change of one target.
func (c *console) change(p protocol.AdminChangeParams) protocol.AdminResult {
	c.t.Helper()
	preview := c.preview(p)
	if preview.Plan == "" {
		c.t.Fatalf("%s: no plan: %+v", p.Action, preview)
	}
	out := c.apply(preview.Plan)
	if len(out.Results) != 1 || out.Left != 0 {
		c.t.Fatalf("%s: %+v", p.Action, out)
	}
	return out.Results[0]
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	if err == nil || codeOf(err) != code {
		t.Errorf("the error is %q: %v, not %q", codeOf(err), err, code)
	}
}

func recorded(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", filepath.FromSlash(name)+".json"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func text(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func same(t *testing.T, what string, got, want any) {
	t.Helper()
	if g, w := text(t, got), text(t, want); g != w {
		t.Errorf("%s:\ngot  %s\nwant %s", what, g, w)
	}
}
