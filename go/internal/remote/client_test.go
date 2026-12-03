package remote

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/remote/remotetest"
)

// The cases are from Android's remote_client_test.go and RemoteClientTest.kt.

const device = "nKq7Xw2CNTRL"

var deviceIP = netip.MustParseAddr("100.64.0.7")

// tailnet stands for the account: every connection goes to the test server.
type tailnet struct {
	server string
	checks []func() (netip.Addr, error) // the next ones, then always the device's
	asked  int
	dialed []string
	dialer func() (net.Conn, error) // instead of the server
}

func (n *tailnet) Check(_ context.Context, node string) (netip.Addr, error) {
	n.asked++
	if len(n.checks) > 0 {
		check := n.checks[0]
		n.checks = n.checks[1:]
		return check()
	}
	if node != device {
		return netip.Addr{}, Refuse(protocol.RemoteNoPeer, "")
	}
	return deviceIP, nil
}

func (n *tailnet) Dial(ctx context.Context, addr netip.AddrPort) (net.Conn, error) {
	n.dialed = append(n.dialed, addr.String())
	if n.dialer != nil {
		return n.dialer()
	}
	return new(net.Dialer).DialContext(ctx, "tcp", n.server)
}

func newDevice(t *testing.T) (*remotetest.Device, *tailnet, *Client) {
	t.Helper()
	return serve(t, &remotetest.Device{Node: device, Name: "living-room-tv", Class: "owner", Script: map[string][]remotetest.Reply{}})
}

func serve(t *testing.T, d *remotetest.Device) (*remotetest.Device, *tailnet, *Client) {
	t.Helper()
	srv := httptest.NewServer(d)
	t.Cleanup(srv.Close)
	n := &tailnet{server: srv.Listener.Addr().String()}
	return d, n, &Client{Tailnet: n}
}

func wantCode(t *testing.T, what string, err error, code string, unknown bool) {
	t.Helper()
	if err == nil {
		t.Errorf("%s: no error, want %s", what, code)
		return
	}
	if r := AsRefusal(err); r.Code != code || r.Unknown != unknown {
		t.Errorf("%s: got %+v, want %s, unknown %v", what, *r, code, unknown)
	}
	if strings.Contains(err.Error(), remotetest.Token) {
		t.Errorf("%s: the token is in the error", what)
	}
}

func TestPairing(t *testing.T) {
	d, n, c := newDevice(t)
	p, err := c.Probe(t.Context(), device)
	if want := (protocol.RemoteProbe{Name: "living-room-tv", Kind: "tv"}); err != nil || p != want {
		t.Fatalf("probe: %+v, %v", p, err)
	}
	if len(n.dialed) != 1 || n.dialed[0] != "100.64.0.7:28115" {
		t.Errorf("dialed %q", n.dialed)
	}
	_, _, err = c.Pair(t.Context(), device, "123456")
	wantCode(t, "no code there", err, protocol.RemoteNoCode, false)

	d.Do(func(d *remotetest.Device) { d.Code = "123456" })
	if p, err := c.Probe(t.Context(), device); err != nil || !p.Pairing {
		t.Errorf("with a code: %+v, %v", p, err)
	}
	d.Requests()
	for _, code := range []string{"", "12345", "1234567", "12345x", "１２３４５６"} {
		_, attempts, err := c.Pair(t.Context(), device, code)
		wantCode(t, "not a code: "+code, err, protocol.RemoteWrong, false)
		if attempts != nil {
			t.Errorf("%q has %d attempts left", code, *attempts)
		}
	}
	if got := d.Requests(); got != nil {
		t.Errorf("what can't be a code was sent: %q", got)
	}
	_, attempts, err := c.Pair(t.Context(), device, "000000")
	wantCode(t, "a wrong code", err, protocol.RemoteWrong, false)
	if attempts == nil || *attempts != 4 {
		t.Errorf("attempts left: %v", attempts)
	}
	paired, _, err := c.Pair(t.Context(), device, "123456")
	if want := (Paired{remotetest.Token, "owner", -1, "living-room-tv"}); err != nil || paired != want {
		t.Fatalf("got the class %q and %v", paired.Class, err)
	}
	_, _, err = c.Pair(t.Context(), device, "123456")
	wantCode(t, "the same code again", err, protocol.RemoteUsed, false)

	if err := c.Unpair(t.Context(), device, paired.Token); err != nil {
		t.Error(err)
	}
	if err := c.Unpair(t.Context(), device, paired.Token); err != nil {
		t.Errorf("there is no pairing any more: %v", err)
	}
	for _, request := range d.Requests() {
		if strings.HasPrefix(request, "BAD") {
			t.Error(request)
		}
	}

	d.Do(func(d *remotetest.Device) { d.Code = "222222" })
	for n := 4; n >= 0; n-- {
		_, attempts, err := c.Pair(t.Context(), device, "000000")
		code := protocol.RemoteWrong
		if n == 0 {
			code = protocol.RemoteLocked
		}
		wantCode(t, "guessing", err, code, false)
		if attempts == nil || *attempts != n {
			t.Errorf("attempts left: %v, want %d", attempts, n)
		}
	}
	d.Do(func(d *remotetest.Device) { d.Class, d.Code = "guest", "333333" })
	if p, _, err := c.Pair(t.Context(), device, "333333"); err != nil || p.Class != "guest" || p.Left != 86400 {
		t.Errorf("a guest: %q, %d, %v", p.Class, p.Left, err)
	}
}

// What the device does not answer may still have been done, and it is asked
// only once.
func TestUnknownResults(t *testing.T) {
	d, _, c := newDevice(t)
	reply := func(route string, r remotetest.Reply) {
		d.Do(func(d *remotetest.Device) { d.Script[route] = []remotetest.Reply{r} })
		d.Requests()
	}
	once := func(what string) {
		t.Helper()
		if got := d.Requests(); len(got) != 1 {
			t.Errorf("%s: asked %q", what, got)
		}
	}
	for _, c2 := range []struct {
		reply   remotetest.Reply
		code    string
		unknown bool
	}{
		{remotetest.Reply{}, protocol.RemoteUnreachable, true}, // read, but not answered
		{remotetest.Reply{Status: 200, Body: "<html>"}, protocol.RemoteGarbled, true},
		{remotetest.Reply{Status: 200, Body: `{"token":"a","class":"owner","nodeId":"nOTHER"}`}, protocol.RemoteGarbled, true},
		{remotetest.Reply{Status: 200, Body: `{"token":"a","class":"root","nodeId":"` + device + `"}`}, protocol.RemoteGarbled, true},
		{remotetest.Reply{Status: 200, Body: `{"token":"a\r\nX: b","class":"owner","nodeId":"` + device + `"}`}, protocol.RemoteGarbled, true},
		{remotetest.Reply{Status: 302, Body: ""}, protocol.RemoteFailed, true},
		{remotetest.Reply{Status: 500, Body: ""}, protocol.RemoteFailed, true},
		{remotetest.Reply{Status: 504, Body: `{"error":"pending"}`}, protocol.RemotePending, true},
		{remotetest.Reply{Status: 500, Body: `{"error":"unavailable"}`}, protocol.RemoteUnavailable, false},
		{remotetest.Reply{Status: 409, Body: `{"error":"full"}`}, protocol.RemoteFull, false},
		{remotetest.Reply{Status: 403, Body: `{"error":"not_allowed"}`}, protocol.RemoteNotAllowed, false},
		{remotetest.Reply{Status: 429, Body: `{"error":"slow_down"}`}, protocol.RemoteSlowDown, false},
	} {
		reply("POST /v1/pair", c2.reply)
		_, _, err := c.Pair(t.Context(), device, "123456")
		wantCode(t, c2.reply.Body, err, c2.code, c2.unknown)
		once(c2.reply.Body)
	}
	reply("POST /v1/unpair", remotetest.Reply{})
	wantCode(t, "unpair", c.Unpair(t.Context(), device, remotetest.Token), protocol.RemoteUnreachable, true)
	once("unpair")
	reply("GET /v1/hello", remotetest.Reply{})
	_, err := c.Probe(t.Context(), device)
	wantCode(t, "a question changes nothing", err, protocol.RemoteUnreachable, false)
	once("hello")
}

func TestRefusals(t *testing.T) {
	for _, c := range []struct {
		status  int
		word    string
		code    string
		unknown bool // of a change
	}{
		{400, "bad_request", protocol.RemoteFailed, false},
		{401, "unauthorized", protocol.RemoteUnauthorized, false},
		{403, "", protocol.RemoteForbidden, false},
		{403, "needs_full", protocol.RemoteNeedsFull, false},
		{403, "files_closed", protocol.RemoteFilesClosed, false},
		{404, "not_found", protocol.RemoteNotFound, false},
		{405, "method_not_allowed", protocol.RemoteFailed, false},
		{409, "moonphase", protocol.RemoteRefused, false},
		{409, "too_early", protocol.RemoteTooEarly, false},
		{409, "guard_pending", protocol.RemoteGuardPending, false},
		{413, "bad_request", protocol.RemoteFailed, false},
		{429, "slow_down", protocol.RemoteSlowDown, false},
		{500, "failed", protocol.RemoteFailed, true},
		{502, "failed", protocol.RemoteGarbled, true},
		{503, "unavailable", protocol.RemoteUnavailable, false},
		{504, "pending", protocol.RemotePending, true},
	} {
		a := answer{c.status, []byte(`{"error":"` + c.word + `","message":"a‮\u0007b","after":999}`)}
		wantCode(t, c.word, refusal(a, true), c.code, c.unknown)
		r := refusal(a, false)
		wantCode(t, c.word, r, c.code, false)
		// Only this one was written for people. A time has its limits.
		if want := map[bool]string{true: "ab"}[c.code == protocol.RemoteRefused]; r.Message != want {
			t.Errorf("%d %s: the message is %q", c.status, c.word, r.Message)
		}
		if want := map[bool]int64{true: 60}[c.code == protocol.RemoteTooEarly]; r.After != want {
			t.Errorf("%d %s: after %d", c.status, c.word, r.After)
		}
	}
}

// Something else on that port is no device, and nothing of it is followed.
func TestProbeOfSomethingElse(t *testing.T) {
	d, n, c := newDevice(t)
	for what, reply := range map[string]remotetest.Reply{
		"a web page":     {Status: 200, Body: "<html>"},
		"another API":    {Status: 200, Body: `{"app":"other","nodeId":"` + device + `"}`},
		"another device": {Status: 200, Body: `{"app":"tailsocks","nodeId":"nIMPOSTOR","deviceClass":"tv"}`},
		"not there":      {Status: 404, Body: ""},
		"a redirect":     {Status: 302, Body: ""},
		"no end":         {Status: 200, Body: `{"app":"tailsocks","pad":"` + strings.Repeat("x", 2*maxAnswer)},
	} {
		d.Do(func(d *remotetest.Device) { d.Script["GET /v1/hello"] = []remotetest.Reply{reply} })
		_, err := c.Probe(t.Context(), device)
		wantCode(t, what, err, protocol.RemoteNotTailSocks, false)
	}
	d.Do(func(d *remotetest.Device) {
		d.Script["GET /v1/hello"] = []remotetest.Reply{{Status: 200, Body: `{"app":"tailsocks","nodeId":"` + device + `","deviceClass":"mainframe","name":"a\u001b[0m` + strings.Repeat("я", 99) + `"}`}}
	})
	if p, err := c.Probe(t.Context(), device); err != nil || p.Kind != "" || p.Name != "a[0m"+strings.Repeat("я", 60) {
		t.Errorf("got %+v, %v", p, err)
	}
	n.dialer = func() (net.Conn, error) {
		here, there := net.Pipe()
		go func() {
			there.Read(make([]byte, 4096))
			there.Write([]byte("SSH-2.0-secret\r\n\r\n"))
			there.Close()
		}()
		return here, nil
	}
	_, err := c.Probe(t.Context(), device)
	wantCode(t, "SSH", err, protocol.RemoteNotTailSocks, false)
	if strings.Contains(err.Error(), "secret") {
		t.Errorf("what it said is in the error: %v", err)
	}
}

// What can't be the protocol's is never sent, and nobody is even looked up.
func TestNothingElseIsAsked(t *testing.T) {
	_, n, c := newDevice(t)
	for _, path := range []string{
		"", "/", "v1/status", "/v2/status", "/v1", "/localapi/v0/status", "/v1/../localapi/v0/prefs", "/v1/status\r\nX: 1",
		"/v1/status HTTP/1.1", "//evil.example/v1/status", "/v1/@evil.example/", "/v1/status#x", `/v1/\..\x`,
		"/v1/" + strings.Repeat("a", 600), "http://evil.example/v1/status",
	} {
		_, err := c.do(t.Context(), device, request{path: path})
		wantCode(t, path, err, protocol.RemoteFailed, false)
	}
	for _, token := range []string{"a b", "a\r\nX: 1", "я", strings.Repeat("a", 513)} {
		_, err := c.do(t.Context(), device, request{path: "/v1/status", token: token})
		wantCode(t, "a token that can't be one", err, protocol.RemoteFailed, false)
	}
	for _, node := range []string{"", "100.64.0.7", "100.64.0.7:28115", "../" + device, strings.Repeat("a", 65)} {
		_, err := c.do(t.Context(), node, request{path: "/v1/status", token: remotetest.Token})
		wantCode(t, node, err, protocol.RemoteNoPeer, false)
	}
	if n.asked != 0 || len(n.dialed) != 0 {
		t.Errorf("%d checks, and dialed %q", n.asked, n.dialed)
	}
}

// watched is a connection that says if anything was written to it.
type watched struct {
	net.Conn
	wrote *bool
}

func (w watched) Write(b []byte) (int, error) {
	*w.wrote = true
	return w.Conn.Write(b)
}

// Not one byte goes out if the address is not certainly the device's, before
// connecting or after it.
func TestNoByteWithoutTheDevice(t *testing.T) {
	ok := func() (netip.Addr, error) { return deviceIP, nil }
	moved := func() (netip.Addr, error) { return netip.Addr{}, Refuse(protocol.RemoteMoved, "") }
	unknown := func() (netip.Addr, error) { return netip.Addr{}, errors.New("nobody answers") }
	other := func() (netip.Addr, error) { return netip.MustParseAddr("100.64.0.8"), nil }
	for _, c := range []struct {
		what   string
		checks []func() (netip.Addr, error)
		dials  int
		code   string
	}{
		{"moved before", []func() (netip.Addr, error){moved}, 0, protocol.RemoteMoved},
		{"not known before", []func() (netip.Addr, error){unknown}, 0, protocol.RemoteUnreachable},
		{"moved after", []func() (netip.Addr, error){ok, moved}, 1, protocol.RemoteMoved},
		{"not known after", []func() (netip.Addr, error){ok, unknown}, 1, protocol.RemoteUnreachable},
		{"another address after", []func() (netip.Addr, error){ok, other}, 1, protocol.RemoteMoved},
	} {
		d, n, client := newDevice(t)
		wrote := false
		n.checks = c.checks
		n.dialer = func() (net.Conn, error) {
			conn, err := net.Dial("tcp", n.server)
			return watched{conn, &wrote}, err
		}
		// Nothing was sent, so nothing has changed.
		wantCode(t, c.what, client.Unpair(t.Context(), device, remotetest.Token), c.code, false)
		if wrote || len(n.dialed) != c.dials || d.Requests() != nil {
			t.Errorf("%s: wrote %v, dialed %q", c.what, wrote, n.dialed)
		}
	}

	// The same connection is used if both agree.
	d, n, client := newDevice(t)
	n.checks = []func() (netip.Addr, error){ok, ok}
	if err := client.Unpair(t.Context(), device, remotetest.Token); err != nil || n.asked != 2 {
		t.Errorf("%v after %d checks", err, n.asked)
	}
	client.Unpair(t.Context(), device, remotetest.Token)
	if n.asked != 4 || len(n.dialed) != 2 {
		t.Errorf("%d checks and %d connections for two requests", n.asked, len(n.dialed))
	}
	d.Requests()
}

func TestNoAnswerInTime(t *testing.T) {
	_, n, c := newDevice(t)
	n.dialer = func() (net.Conn, error) {
		here, there := net.Pipe()
		t.Cleanup(func() { there.Close() })
		go there.Read(make([]byte, 4096)) // it reads and never answers
		return here, nil
	}
	_, err := c.do(t.Context(), device, request{path: "/v1/unpair", post: true, changes: true, limit: 20 * time.Millisecond})
	wantCode(t, "a silent device", err, protocol.RemoteUnreachable, true)
	_, err = c.do(t.Context(), device, request{path: "/v1/hello", limit: 20 * time.Millisecond})
	wantCode(t, "a silent device", err, protocol.RemoteUnreachable, false)
}

var _ http.Handler = (*remotetest.Device)(nil)
