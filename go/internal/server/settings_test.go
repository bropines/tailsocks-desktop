package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/hostinfo"
	"tailscale.com/tailcfg"
	"tailscale.com/tailcfg/nodecap"
	"tailscale.com/tstest/integration/testcontrol"
	"tailscale.com/util/dnsname"
)

// Like server_test.go: the real tailscaled and a test control server.

// cable forwards to the control server until it is cut.
type cable struct {
	ln net.Listener
	to string

	mu    sync.Mutex
	cut   bool
	conns []net.Conn
}

func newCable(t *testing.T, controlURL string) *cable {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	l := &cable{ln: ln, to: strings.TrimPrefix(controlURL, "http://")}
	t.Cleanup(func() {
		ln.Close()
		l.setCut(true)
	})
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			l.forward(c)
		}
	}()
	return l
}

func (l *cable) forward(c net.Conn) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.cut {
		c.Close()
		return
	}
	d, err := net.Dial("tcp", l.to)
	if err != nil {
		c.Close()
		return
	}
	l.conns = append(l.conns, c, d)
	for _, p := range [][2]net.Conn{{c, d}, {d, c}} {
		go func() {
			io.Copy(p[0], p[1])
			p[0].Close()
			p[1].Close()
		}()
	}
}

func (l *cable) setCut(cut bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.cut = cut
	for _, c := range l.conns {
		c.Close()
	}
	l.conns = nil
}

func (c *conn) account(id string) protocol.Account {
	c.t.Helper()
	return c.until("the account", id, func(protocol.Account) bool { return true })
}

func loggedOut(a protocol.Account) bool {
	return a.State == "NeedsLogin" && a.Self == nil && a.LoginURL == ""
}

func kill(t *testing.T, pid int) {
	t.Helper()
	p, err := os.FindProcess(pid)
	if err == nil {
		err = p.Kill()
	}
	if err != nil {
		t.Fatal(err)
	}
}

// wantHostname waits until the control server has this name from the node.
func wantHostname(t *testing.T, ctl *testcontrol.Server, a protocol.Account, want string) {
	t.Helper()
	got := ""
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		for _, n := range ctl.AllNodes() {
			if string(n.StableID) == a.Self.ID {
				got = n.Hostinfo.Hostname()
			}
		}
		if got == want {
			return
		}
	}
	t.Fatalf("the control server knows %s as %q, want %q", a.Name, got, want)
}

func TestPrefs(t *testing.T) {
	ctl, controlURL := control(t)
	root := tempRoot(t)
	start(t, root)
	c := connect(t, root)
	one, two := c.add("one", controlURL), c.add("two", controlURL)
	yes, no, name, own := true, false, "my-laptop", ""
	shields := protocol.PrefsParams{ID: one.ID, ShieldsUp: &yes}

	if one.Prefs != nil {
		t.Errorf("a stopped account has settings: %+v", one.Prefs)
	}
	c.wantCode(protocol.CodeState, protocol.MethodAccountPrefs, shields)
	c.start(one.ID)
	// tailscaled would accept them now and lose them with its next start.
	c.wantCode(protocol.CodeState, protocol.MethodAccountPrefs, shields)
	c.start(two.ID)
	for _, id := range []string{one.ID, two.ID} {
		c.must(protocol.MethodAccountLogin, protocol.LoginParams{ID: id}, nil)
	}
	a := c.until("one is up", one.ID, up)
	b := c.until("two sees one", two.ID, func(a protocol.Account) bool { return up(a) && len(a.Peers) == 1 })
	if a.Prefs == nil || b.Prefs == nil || a.Prefs.ShieldsUp {
		t.Fatalf("wrong settings at the start: %+v and %+v", a.Prefs, b.Prefs)
	}
	// Both are new, so their devices have different names of our own.
	// The second is not always the first with "-2": a long name of the
	// computer is cut more for it, see account.TestNewNodeName.
	newName, secondName := a.Prefs.Hostname, b.Prefs.Hostname
	if !strings.HasSuffix(newName, "tailsocks") || !strings.HasSuffix(secondName, "tailsocks-2") {
		t.Errorf("the new devices ask for the names %q and %q", newName, secondName)
	}
	wantHostname(t, ctl, a, newName)
	wantHostname(t, ctl, b, secondName)
	before := *b.Prefs
	osName, err := hostinfo.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	osName = dnsname.FirstLabel(osName)

	// Shields up really stops connections to this computer.
	web := httptest.NewUnstartedServer(http.NotFoundHandler())
	web.Config.SetKeepAlivesEnabled(false) // only new connections are refused
	web.Start()
	defer web.Close()
	_, port, _ := net.SplitHostPort(web.Listener.Addr().String())
	target := "http://" + net.JoinHostPort(a.Self.IPs[0], port)
	reaches := func(limit time.Duration) bool {
		tr := &http.Transport{Proxy: http.ProxyURL(&url.URL{Scheme: "http", Host: two.HTTPAddr})}
		defer tr.CloseIdleConnections()
		res, err := (&http.Client{Transport: tr, Timeout: limit}).Get(target)
		if err != nil {
			return false
		}
		res.Body.Close()
		return res.StatusCode == http.StatusNotFound
	}
	if !reaches(20 * time.Second) {
		t.Fatal("two cannot reach one")
	}
	c.must(protocol.MethodAccountPrefs, shields, nil)
	c.until("shields up", one.ID, func(a protocol.Account) bool { return a.Prefs.ShieldsUp })
	if reaches(3 * time.Second) {
		t.Error("two still reaches one, whose shields are up")
	}

	routes := !a.Prefs.AcceptRoutes
	c.must(protocol.MethodAccountPrefs, protocol.PrefsParams{ID: one.ID, Hostname: &name, AcceptRoutes: &routes}, nil)
	want := protocol.Prefs{Hostname: name, AcceptRoutes: routes, ShieldsUp: true}
	same := func(a protocol.Account) bool { return up(a) && a.Prefs != nil && *a.Prefs == want }
	a = c.until("the new settings", one.ID, same)
	wantHostname(t, ctl, a, name)

	// They survive a crash of tailscaled.
	kill(t, a.PID)
	c.until("the settings after the crash", one.ID, func(b protocol.Account) bool { return same(b) && b.PID != a.PID })

	// They can be taken back, and the old name goes without a restart.
	c.must(protocol.MethodAccountPrefs, protocol.PrefsParams{ID: one.ID, Hostname: &own, ShieldsUp: &no}, nil)
	want.Hostname, want.ShieldsUp = "", false
	a = c.until("the settings taken back", one.ID, same)
	wantHostname(t, ctl, a, osName)
	if !reaches(20 * time.Second) {
		t.Error("two cannot reach one, whose shields are down again")
	}

	if got := c.account(two.ID); *got.Prefs != before || got.PID != b.PID || !up(got) {
		t.Errorf("the changes of one changed two: %+v with %+v, the settings were %+v", got, got.Prefs, before)
	}
	wantHostname(t, ctl, b, secondName)

	bad := "not a name"
	c.wantCode(protocol.CodeBadRequest, protocol.MethodAccountPrefs, protocol.PrefsParams{ID: one.ID, Hostname: &bad})
	c.wantCode(protocol.CodeBadRequest, protocol.MethodAccountPrefs, protocol.PrefsParams{ID: one.ID})
	c.wantCode(protocol.CodeNotFound, protocol.MethodAccountPrefs, protocol.PrefsParams{ID: "x", ShieldsUp: &yes})
}

// The device of an account from before the name was set keeps the computer's
// name, also after another login, and a new account is still "-tailsocks".
func TestOldAccountKeepsItsName(t *testing.T) {
	t.Parallel()
	ctl, controlURL := control(t)
	root := tempRoot(t)
	l := start(t, root)
	c := connect(t, root)
	a := c.add("old", controlURL)
	l.close(t)
	path := filepath.Join(root, "accounts.json")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Version  int              `json:"version"`
		Accounts []map[string]any `json:"accounts"`
	}
	if err := json.Unmarshal(b, &file); err != nil || len(file.Accounts) != 1 || file.Accounts[0]["node_name"] == nil {
		t.Fatalf("%s, %v", b, err)
	}
	delete(file.Accounts[0], "node_name")
	if b, err = json.Marshal(file); err == nil {
		err = os.WriteFile(path, b, 0o600)
	}
	if err != nil {
		t.Fatal(err)
	}
	osName, err := hostinfo.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	start(t, root)
	c = connect(t, root)
	c.start(a.ID)
	for range 2 {
		c.must(protocol.MethodAccountLogin, protocol.LoginParams{ID: a.ID}, nil)
		a = c.until("up", a.ID, up)
		if a.Prefs.Hostname != "" {
			t.Errorf("the device was renamed to %q", a.Prefs.Hostname)
		}
		wantHostname(t, ctl, a, dnsname.FirstLabel(osName))
		c.must(protocol.MethodAccountLogout, protocol.AccountParams{ID: a.ID}, nil)
		c.until("logged out", a.ID, loggedOut)
	}

	// The default name of a new account comes back after a logout.
	fresh := c.add("new", controlURL)
	c.start(fresh.ID)
	want := ""
	for range 2 {
		c.must(protocol.MethodAccountLogin, protocol.LoginParams{ID: fresh.ID}, nil)
		fresh = c.until("the new one is up", fresh.ID, up)
		if want == "" {
			want = fresh.Prefs.Hostname
		}
		if !strings.HasSuffix(want, "tailsocks") || fresh.Prefs.Hostname != want {
			t.Errorf("the new device asks for %q, the first time for %q", fresh.Prefs.Hostname, want)
		}
		wantHostname(t, ctl, fresh, want)
		c.must(protocol.MethodAccountLogout, protocol.AccountParams{ID: fresh.ID}, nil)
		c.until("the new one is logged out", fresh.ID, loggedOut)
	}
}

func TestRename(t *testing.T) {
	t.Parallel()
	root := tempRoot(t)
	l := start(t, root)
	c := connect(t, root)
	one, two := c.add("one", "http://127.0.0.1:1"), c.add("two", "")
	rename := func(name string) {
		t.Helper()
		c.must(protocol.MethodAccountRename, protocol.RenameParams{ID: one.ID, Name: name}, nil)
		// The new name is there before the answer.
		d := connect(t, root)
		if a, b := d.account(one.ID), d.account(two.ID); a.Name != strings.TrimSpace(name) || b.Name != "two" {
			t.Errorf("after renaming to %q the names are %q and %q", name, a.Name, b.Name)
		}
	}
	rename(" stopped ")
	c.until("the event", one.ID, func(a protocol.Account) bool { return a.Name == "stopped" })
	c.wantCode(protocol.CodeBadRequest, protocol.MethodAccountRename, protocol.RenameParams{ID: one.ID, Name: " "})
	c.wantCode(protocol.CodeNotFound, protocol.MethodAccountRename, protocol.RenameParams{ID: "x", Name: "y"})

	a := c.start(one.ID)
	rename("running")
	kill(t, a.PID)
	b := c.until("a new process", one.ID, func(b protocol.Account) bool {
		return b.Process == protocol.ProcessRunning && b.PID != a.PID
	})
	if b.Name != "running" {
		t.Errorf("after a crash the name is %q", b.Name)
	}
	l.close(t)
	start(t, root)
	if a := connect(t, root).account(one.ID); a.Name != "running" {
		t.Errorf("after a restart of the layer the name is %q", a.Name)
	}
}

func TestLogout(t *testing.T) {
	t.Parallel() // a logout without the control server takes its time
	ctl, controlURL := control(t)
	ctl.RequireAuth = true
	wire := newCable(t, controlURL)
	_, openURL := control(t)
	root := tempRoot(t)
	start(t, root)
	c := connect(t, root)
	one, two := c.add("one", "http://"+wire.ln.Addr().String()), c.add("two", openURL)
	logout := protocol.AccountParams{ID: one.ID}
	c.wantCode(protocol.CodeState, protocol.MethodAccountLogout, logout)
	c.start(one.ID)
	c.wantCode(protocol.CodeState, protocol.MethodAccountLogout, logout)
	c.start(two.ID)
	c.must(protocol.MethodAccountLogin, protocol.LoginParams{ID: two.ID}, nil)
	other := c.until("two is up", two.ID, up)

	login := func() {
		t.Helper()
		c.must(protocol.MethodAccountLogin, protocol.LoginParams{ID: one.ID}, nil)
		a := c.until("the login link", one.ID, func(a protocol.Account) bool { return a.LoginURL != "" })
		if !ctl.CompleteAuth(a.LoginURL) {
			t.Fatalf("the control server does not know the link %s", a.LoginURL)
		}
		c.until("one is up", one.ID, up)
	}
	login()
	yes := true
	c.must(protocol.MethodAccountPrefs, protocol.PrefsParams{ID: one.ID, ShieldsUp: &yes}, nil)
	c.until("shields up", one.ID, func(a protocol.Account) bool { return a.Prefs.ShieldsUp })

	c.must(protocol.MethodAccountLogout, logout, nil)
	a := c.until("logged out", one.ID, func(a protocol.Account) bool { return loggedOut(a) && !a.Prefs.ShieldsUp })
	if a.User != "" || len(a.Peers) != 0 || a.Process != protocol.ProcessRunning || a.SocksAddr != one.SocksAddr || a.Name != "one" {
		t.Errorf("after the logout the account is %+v", a)
	}
	c.wantCode(protocol.CodeState, protocol.MethodAccountLogout, logout)
	kill(t, a.PID)
	c.until("still logged out after a crash", one.ID, func(b protocol.Account) bool { return loggedOut(b) && b.PID != a.PID })
	login()

	// Without the control server it is a logout too, and says that the server
	// does not know. The old key is gone: the login needs a link again.
	for _, restart := range []bool{false, true} {
		old := c.until("one is up", one.ID, up)
		wire.setCut(true)
		var result protocol.LogoutResult
		c.must(protocol.MethodAccountLogout, logout, &result)
		if result.Unconfirmed == "" {
			t.Error("the answer does not say that the control server did not confirm the logout")
		}
		c.until("logged out without the control server", one.ID, loggedOut)
		wire.setCut(false)
		c.wantCode(protocol.CodeState, protocol.MethodAccountLogout, logout)
		if restart {
			kill(t, old.PID)
			c.until("still logged out", one.ID, func(b protocol.Account) bool { return loggedOut(b) && b.PID != old.PID })
		}
		login()
		if now := c.account(one.ID); now.Self.ID == old.Self.ID {
			t.Errorf("the login used the old node %s", old.Self.ID)
		}
	}

	if b := c.account(two.ID); !up(b) || b.PID != other.PID || b.Self.ID != other.Self.ID || *b.Prefs != *other.Prefs {
		t.Errorf("the logout of one changed two: %+v", b)
	}
}

func TestLogoutAndAuthKey(t *testing.T) {
	t.Parallel() // a logout without the control server takes its time
	const key = "tskey-auth-secret-of-this-test"
	ctl, controlURL := control(t)
	ctl.RequireAuthKey = key
	wire := newCable(t, controlURL)
	_, openURL := control(t)
	root := tempRoot(t)
	start(t, root)
	c := connect(t, root)
	old, fresh := c.add("old", "http://"+wire.ln.Addr().String()), c.add("fresh", openURL)
	c.start(old.ID)
	c.start(fresh.ID)
	login := func(id string) protocol.Account {
		t.Helper()
		c.must(protocol.MethodAccountLogin, protocol.LoginParams{ID: id, AuthKey: key}, nil)
		return c.until("the account is up", id, up)
	}

	// Without a node key.
	for range 2 {
		login(fresh.ID)
		c.must(protocol.MethodAccountLogout, protocol.AccountParams{ID: fresh.ID}, nil)
		c.until("logged out", fresh.ID, loggedOut)
	}
	login(fresh.ID)

	// After a logout without the control server, also after a restart of
	// tailscaled, the key makes a new node.
	before := login(old.ID)
	for _, restart := range []bool{false, true} {
		wire.setCut(true)
		c.must(protocol.MethodAccountLogout, protocol.AccountParams{ID: old.ID}, nil)
		a := c.until("logged out", old.ID, loggedOut)
		if restart {
			kill(t, a.PID)
			c.until("a new process", old.ID, func(b protocol.Account) bool { return loggedOut(b) && b.PID != a.PID })
		}
		wire.setCut(false)
		b := login(old.ID)
		if b.Self.ID == before.Self.ID {
			t.Errorf("the login used the old node %s", b.Self.ID)
		}
		before = b
	}
}

// A logout was cut short, as if the layer had ended in the middle: the key, the
// network map and LoggedOut are still there. Neither button may use that key,
// in the same process or after a restart.
func TestLogoutCutShort(t *testing.T) {
	t.Parallel()
	for _, restart := range []bool{false, true} {
		for _, connectFirst := range []bool{true, false} {
			t.Run(fmt.Sprintf("restart=%v,connect=%v", restart, connectFirst), func(t *testing.T) {
				t.Parallel()
				ctl, controlURL := control(t)
				// Without this, tailscaled saves no network map.
				ctl.DefaultNodeCapabilities = &tailcfg.NodeCapMap{nodecap.CacheNetworkMaps: nil}
				wire := newCable(t, controlURL)
				root := tempRoot(t)
				l := start(t, root)
				c := connect(t, root)
				old := loggedIn(c, "one", "http://"+wire.ln.Addr().String())
				lc := localClient(t, l, old.ID)
				wantLeft := func(when string) {
					t.Helper()
					cached := false
					for end := time.Now().Add(20 * time.Second); !cached && time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
						filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
							cached = cached || err == nil && !d.IsDir() && strings.Contains(path, "netmap-cache")
							return nil
						})
					}
					st, err := lc.StatusWithoutPeers(t.Context())
					if err != nil {
						t.Fatal(err)
					}
					prefs, err := lc.GetPrefs(t.Context())
					if err != nil {
						t.Fatal(err)
					}
					if !cached || !st.HaveNodeKey || !prefs.LoggedOut {
						t.Fatalf("NOT CHECKED: %s: saved map %v, key %v, LoggedOut %v", when, cached, st.HaveNodeKey, prefs.LoggedOut)
					}
				}

				wire.setCut(true)
				ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
				err := lc.Logout(ctx) // not through the layer
				cancel()
				if err == nil {
					t.Fatal("NOT CHECKED: the logout worked without the control server")
				}
				wantLeft("after the logout")
				if restart {
					kill(t, old.PID)
					c.until("a new process", old.ID, func(b protocol.Account) bool { return b.State == "NeedsLogin" && b.PID != old.PID })
					wantLeft("after the restart")
				}
				wire.setCut(false)

				if connectFirst {
					on := true
					msg := c.wantCode(protocol.CodeState, protocol.MethodAccountSet, protocol.SetParams{ID: old.ID, Connected: &on})
					if !strings.Contains(msg, "log in") {
						t.Errorf("the error does not say what to do: %q", msg)
					}
					st, err := lc.StatusWithoutPeers(t.Context())
					if err != nil || st.HaveNodeKey || st.BackendState != "NeedsLogin" {
						t.Fatalf("after connecting: %+v, %v", st, err)
					}
				}
				c.must(protocol.MethodAccountLogin, protocol.LoginParams{ID: old.ID, AuthKey: "any"}, nil)
				now := c.until("logged in again", old.ID, func(a protocol.Account) bool { return up(a) && a.Self.ID != old.Self.ID })
				// Running alone proves little: the relay is another server.
				host := "a-new-login"
				c.must(protocol.MethodAccountPrefs, protocol.PrefsParams{ID: old.ID, Hostname: &host}, nil)
				wantHostname(t, ctl, now, host)
			})
		}
	}
}
