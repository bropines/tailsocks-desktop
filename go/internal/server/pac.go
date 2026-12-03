package server

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/pac"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

type pacListener struct {
	port   int
	server *http.Server
	ln     net.Listener
	script atomic.Value // string
}

type pacWatch struct {
	mu        sync.Mutex
	listeners map[string]*pacListener
	problems  map[string]string
}

func pacDomains(s string) []string {
	if s == "" {
		return []string{}
	}
	return strings.Split(s, "\n")
}

func init() {
	handle(protocol.MethodPAC, func(s *Server, _ context.Context, p protocol.AccountParams) (any, error) {
		return s.pacView(p.ID)
	})
	handle(protocol.MethodSetPAC, func(s *Server, ctx context.Context, p protocol.PACParams) (any, error) {
		return empty{}, s.setPAC(ctx, p)
	})
}

func (s *Server) setPAC(ctx context.Context, p protocol.PACParams) error {
	if p.On == nil && p.Domains == nil && p.CGNAT == nil {
		return bad("nothing to change")
	}
	i, err := s.instance(p.ID)
	if err != nil {
		return err
	}
	var a account.Account
	for _, current := range s.accounts() {
		if current.ID == p.ID {
			a = current
			break
		}
	}
	busy := s.notTailcat(portBusy(ctx))
	err = i.SetSettings(func(n *account.Settings) error {
		if p.On != nil {
			n.PACOn = account.OnlyTrue(*p.On)
		}
		if p.Domains != nil {
			for _, domain := range *p.Domains {
				if strings.ContainsAny(domain, "\r\n") {
					return bad("a domain contains a newline")
				}
			}
			n.PACDomains = strings.Join(*p.Domains, "\n")
		}
		if p.CGNAT != nil {
			n.PACCGNAT = *p.CGNAT
		}
		if n.PACOn || p.Domains != nil {
			if _, err := pacScript(a, *n); err != nil {
				return bad("%v", err)
			}
		}
		if n.PACOn && n.PACPort == 0 {
			return s.record(p.ID, func() error { var err error; n.PACPort, err = s.store.FreePort(busy); return err })()
		}
		return nil
	}, func(n account.Settings) error {
		return s.record(p.ID, func() error { return s.store.SetPAC(p.ID, n) })()
	})
	if err != nil {
		return err
	}
	s.checkPAC()
	view, err := s.pacView(p.ID)
	if err != nil {
		return err
	}
	if view.State == "failed" {
		return fmt.Errorf("PAC was saved but could not start: %s", view.Problem)
	}
	return nil
}

func (s *Server) closePAC(id string) {
	s.pac.mu.Lock()
	defer s.pac.mu.Unlock()
	if l := s.pac.listeners[id]; l != nil {
		l.ln.Close()
		l.server.Close()
		delete(s.pac.listeners, id)
	}
	delete(s.pac.problems, id)
}

func (s *Server) pacView(id string) (protocol.PAC, error) {
	var a account.Account
	found := false
	for _, v := range s.accounts() {
		if v.ID == id {
			a, found = v, true
			break
		}
	}
	if !found {
		return protocol.PAC{}, notFound(id)
	}
	view := protocol.PAC{On: bool(a.Settings.PACOn), Domains: pacDomains(a.Settings.PACDomains), CGNAT: a.Settings.PACCGNAT, State: "off"}
	if a.Settings.PACPort != 0 {
		view.URL = "http://127.0.0.1:" + strconv.Itoa(a.Settings.PACPort) + "/proxy.pac"
	}
	s.pac.mu.Lock()
	defer s.pac.mu.Unlock()
	if view.On {
		view.State = "starting"
	}
	if _, ok := s.pac.listeners[id]; ok {
		view.State = "open"
	}
	if why := s.pac.problems[id]; why != "" {
		view.State, view.Problem = "failed", why
	}
	return view, nil
}

func (s *Server) watchPAC() {
	s.checkPAC()
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	defer s.closeAllPAC()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			s.checkPAC()
		}
	}
}

func (s *Server) closeAllPAC() {
	s.pac.mu.Lock()
	defer s.pac.mu.Unlock()
	for id, l := range s.pac.listeners {
		l.ln.Close()
		l.server.Close()
		delete(s.pac.listeners, id)
	}
}

func (s *Server) checkPAC() {
	accounts, instances := s.accountsWithInstances()
	s.pac.mu.Lock()
	defer s.pac.mu.Unlock()
	if s.pac.listeners == nil {
		s.pac.listeners = make(map[string]*pacListener)
	}
	if s.pac.problems == nil {
		s.pac.problems = make(map[string]string)
	}
	wanted := make(map[string]bool)
	for _, a := range accounts {
		if !a.Settings.PACOn {
			continue
		}
		wanted[a.ID] = true
		script, err := pacScript(a, a.Settings)
		l := s.pac.listeners[a.ID]
		if err == nil && a.Settings.PACPort == 0 {
			err = errors.New("PAC has no reserved port")
		}
		if l != nil && (err != nil || l.port != a.Settings.PACPort) {
			l.ln.Close()
			l.server.Close()
			delete(s.pac.listeners, a.ID)
			l = nil
		}
		if err == nil && l == nil {
			i := instances[a.ID]
			if i == nil {
				err = errors.New("account is unavailable")
			} else {
				err = i.PreparePAC(a.Settings.PACPort)
			}
			var ln net.Listener
			if err == nil {
				ln, err = net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(a.Settings.PACPort)))
			}
			if err == nil {
				l = &pacListener{port: a.Settings.PACPort, ln: ln}
				l.script.Store(script)
				l.server = &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { pac.Handler(l.script.Load().(string)).ServeHTTP(w, r) }), ReadHeaderTimeout: 10 * time.Second}
				s.pac.listeners[a.ID] = l
				go s.servePAC(a.ID, l)
			}
		}
		if err != nil {
			s.pac.problems[a.ID] = err.Error()
		} else {
			l.script.Store(script)
			delete(s.pac.problems, a.ID)
		}
	}
	for id, l := range s.pac.listeners {
		if !wanted[id] {
			l.ln.Close()
			l.server.Close()
			delete(s.pac.listeners, id)
		}
	}
	for id := range s.pac.problems {
		if !wanted[id] {
			delete(s.pac.problems, id)
		}
	}
}

func (s *Server) servePAC(id string, l *pacListener) {
	err := l.server.Serve(l.ln)
	if errors.Is(err, http.ErrServerClosed) || errors.Is(err, net.ErrClosed) {
		return
	}
	s.pac.mu.Lock()
	if s.pac.listeners[id] == l {
		delete(s.pac.listeners, id)
		s.pac.problems[id] = fmt.Sprintf("PAC listener stopped: %v", err)
	}
	s.pac.mu.Unlock()
	s.changed()
}

// pacConfig is the proxy that the file names. SOCKS5 comes first; a PAC file
// cannot carry a password and Chromium has no SOCKS5 login, so for proxies with
// a password it names HTTP (the browser asks), or fails with a reason while the
// HTTP proxy is off.
func pacConfig(a account.Account, n account.Settings) (pac.Config, error) {
	c := pac.Config{Domains: pacDomains(n.PACDomains), CGNAT: n.PACCGNAT}
	r, err := a.Pick(false)
	if err != nil {
		return c, errors.New("PAC needs the HTTP proxy when the proxies have a password: browsers have no SOCKS5 login. Turn the HTTP proxy on in Settings, Local proxies")
	}
	if r.SOCKS {
		c.SOCKSPort = r.Port
	} else {
		c.HTTPPort = r.Port
	}
	return c, nil
}

func pacScript(a account.Account, n account.Settings) (string, error) {
	c, err := pacConfig(a, n)
	if err != nil {
		return "", err
	}
	return pac.Script(c)
}
