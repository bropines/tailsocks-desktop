package server

import (
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// watchStates waits for ok and gives the states on the way there.
func (c *conn) watchStates(what, id string, ok func(protocol.Account) bool) (a protocol.Account, states []string) {
	c.t.Helper()
	a = c.until(what, id, func(a protocol.Account) bool {
		if len(states) == 0 || states[len(states)-1] != a.State {
			states = append(states, a.State)
		}
		return ok(a)
	})
	return a, states
}

func hasProblem(a protocol.Account) bool { return a.ControlProblem != nil }

// The control server is gone when a node that is logged in starts.
func TestControlProblem(t *testing.T) {
	t.Parallel()
	_, controlURL := localControl(t)
	line := newCable(t, controlURL)
	root := tempRoot(t)
	l := startEnv(t, root, plainEnviron())
	c := connect(t, root)
	a := c.add("a", "http://"+line.ln.Addr().String())
	if a := c.start(a.ID); hasProblem(a) {
		t.Errorf("a new account has a problem: %+v", a.ControlProblem)
	}
	a = c.login(a.ID)

	// Normal starts show neither a problem nor a login.
	for range 3 {
		killDaemon(t, a.PID)
		var states []string
		a, states = c.watchStates("up again", a.ID, func(b protocol.Account) bool {
			if hasProblem(b) {
				t.Errorf("a problem during a start: %+v", b.ControlProblem)
			}
			return up(b) && b.PID != a.PID
		})
		if strings.Contains(strings.Join(states, " "), "NeedsLogin") {
			t.Errorf("a login is not needed, but the states were %q", states)
		}
	}

	line.setCut(true)
	began := time.Now()
	killDaemon(t, a.PID)
	b, states := c.watchStates("a problem", a.ID, func(b protocol.Account) bool { return b.PID != a.PID && hasProblem(b) })
	if took := time.Since(began); took < 9*time.Second || took > 25*time.Second {
		t.Errorf("the problem was shown after %v", took)
	}
	if strings.Contains(strings.Join(states, " "), "NeedsLogin") {
		t.Errorf("a login cannot help, but the states were %q", states)
	}
	p := b.ControlProblem
	// If tailscaled had time to store the network map, it goes on with that.
	if p.NetworkWorks != up(b) {
		t.Errorf("the state is %s with %v, but: %+v", b.State, b.Self, p)
	}
	if p.Reason == "" || strings.Contains(p.Reason, "Screen Time") || strings.Contains(p.Reason, "logged out") ||
		p.Since < began.Unix() || p.Since > time.Now().Unix()-9 {
		t.Errorf("%+v", p)
	}

	// A new layer knows since when.
	l.close(t)
	startEnv(t, root, plainEnviron())
	c = connect(t, root)
	if d := c.until("the problem in a new layer", a.ID, hasProblem); d.PID != b.PID || d.ControlProblem.Since != p.Since {
		t.Errorf("%+v, was %+v", d.ControlProblem, p)
	}
	line.setCut(false)
	c.until("the end of the problem", a.ID, func(a protocol.Account) bool { return up(a) && !hasProblem(a) })
}

// Proxies that do not work, for a node that is logged in and for a new one.
func TestControlProxyProblems(t *testing.T) {
	t.Parallel()
	t.Run("all", func(t *testing.T) { // waits for the parallel ones
		for name, bad := range map[string]func(t *testing.T) (proxy string, reason string){
			"refuses": func(t *testing.T) (string, string) {
				p := newTestProxy(t)
				p.ln.Close()
				return "http://" + p.addr, "refused"
			},
			"hangs": func(t *testing.T) (string, string) {
				return "socks5://" + newTestProxy(t).addr, "" // listens, but never accepts
			},
			"wrong password, HTTP": func(t *testing.T) (string, string) {
				return "http://me:wrong-secret@" + newHTTPProxy(t, "me", "right").addr, "407"
			},
			"wrong password, SOCKS5": func(t *testing.T) (string, string) {
				return "socks5://me:wrong-secret@" + newSOCKS5(t, "me", "right").addr, "authentication failed"
			},
			"HTTPS with a bad certificate": func(t *testing.T) (string, string) {
				return "https://" + newTLS(t), "certificate"
			},
		} {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				_, controlURL := localControl(t)
				controlURL = "http://0.0.0.0:" + port(controlURL)
				proxy, reason := bad(t)
				root := tempRoot(t)
				startEnv(t, root, plainEnviron())
				c := connect(t, root)
				old, fresh := c.add("old", controlURL), c.add("new", controlURL)
				c.start(old.ID)
				old = c.login(old.ID)
				c.control(protocol.ControlParams{ID: old.ID, Proxy: &proxy})
				c.control(protocol.ControlParams{ID: fresh.ID, Proxy: &proxy})
				c.start(fresh.ID)
				c.must(protocol.MethodAccountLogin, protocol.LoginParams{ID: fresh.ID, AuthKey: "any"}, nil)

				broken, states := c.watchStates("a problem", old.ID, func(a protocol.Account) bool { return a.PID != old.PID && hasProblem(a) })
				if strings.Contains(strings.Join(states, " "), "NeedsLogin") {
					t.Errorf("a login cannot help, but the states were %q", states)
				}
				first := c.until("a problem of the new account", fresh.ID, hasProblem)
				for _, a := range []protocol.Account{broken, first} {
					if got := a.ControlProblem.Reason; !strings.Contains(got, reason) || strings.Contains(got, "Screen Time") {
						t.Errorf("%s: the reason is %q, want %q", a.Name, got, reason)
					}
				}
				if strings.Contains(c.raw.String(), "wrong-secret") {
					t.Error("a message has the password")
				}

				// Without it everything works again, with the same node.
				none := "none"
				c.control(protocol.ControlParams{ID: old.ID, Proxy: &none})
				a := c.until("up without the proxy", old.ID, func(a protocol.Account) bool { return up(a) && a.PID != broken.PID })
				if hasProblem(a) || a.Self.ID != old.Self.ID {
					t.Errorf("%+v, problem %+v", a.Self, a.ControlProblem)
				}
			})
		}
	})
}

// newTLS listens with a certificate that nobody trusts.
func newTLS(t *testing.T) string {
	s := httptest.NewUnstartedServer(http.NotFoundHandler())
	s.Config.ErrorLog = log.New(io.Discard, "", 0)
	s.StartTLS()
	t.Cleanup(s.Close)
	return s.Listener.Addr().String()
}
