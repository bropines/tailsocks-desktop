package tunservice

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// Version changes whenever an older client or service would misread the other.
// This is not the layer's protocol. Each connection carries one request and one
// response, both one line of JSON.
const Version = 1

const (
	MethodStatus = "status" // for every user
	MethodOn     = "on"     // for the owner
	// MethodOff is for the owner. It works with every version and ignores
	// fields it does not know: an updated app must be able to turn TUN off.
	MethodOff      = "off"
	MethodSettings = "settings" // for the owner, with at least one of them
	MethodTake     = "take"     // for an administrator, with User
	// MethodExitNode is only for the tailscaled that the service runs, with
	// Selected. It sends it before it uses an exit node and must not use one
	// after an error (patch 84).
	MethodExitNode = "exit-node"
	// MethodSSH is for an administrator, with SSH. A client shows SSHWarning
	// first.
	MethodSSH = "ssh"
	// MethodControlLookup is only for the tailscaled that the service runs,
	// with Profile (patch 96). Its answer has Lookup, see ControlLookup. It
	// can take some 15 seconds.
	MethodControlLookup = "control-lookup"
	// MethodHevOn is for the owner, with Hev: TUN via hev for one account,
	// see hev.go. MethodHevOff is for the owner and final. "off" also ends
	// TUN via hev.
	MethodHevOn  = "hev-on"
	MethodHevOff = "hev-off"
)

// Error codes in addition to the layer's. CodeBusy is for a user who has too
// many connections open; the request was not read.
const (
	CodeDenied = "not_allowed"
	CodeBusy   = "busy"
)

type Request struct {
	Version int    `json:"version"`
	Method  string `json:"method"`
	User    string `json:"user,omitempty"` // the new owner

	KillSwitch *bool   `json:"kill_switch,omitempty"`
	OnFailure  *string `json:"on_failure,omitempty"`

	Selected *bool `json:"selected,omitempty"` // an exit node is
	LAN      bool  `json:"lan,omitempty"`      // the local network stays reachable beside it

	SSH *bool `json:"ssh,omitempty"` // tailscaled may offer Tailscale SSH

	BeforeRoutes *bool `json:"before_routes,omitempty"` // a setting, see RouteChoice

	ControlLookup *bool  `json:"control_lookup,omitempty"` // a setting, see Looker
	Profile       string `json:"profile,omitempty"`        // only for MethodControlLookup

	Hev *HevRequest `json:"hev,omitempty"` // only for MethodHevOn
}

// Response has the status also after an error, unless the request could not
// be read or it is not known who sent it.
type Response struct {
	Version int             `json:"version"`
	Status  *Status         `json:"status,omitempty"`
	Error   *protocol.Error `json:"error,omitempty"`
	Lookup  *Lookup         `json:"lookup,omitempty"` // only of MethodControlLookup
}

const (
	maxLine   = 4096
	ioTimeout = 10 * time.Second
	// A refusal is written before the next connection is accepted. It fits
	// into the system's buffer, so this is only for the worst case.
	refuseTimeout = 100 * time.Millisecond

	// Every user may connect, and one who sends nothing keeps the connection
	// until ioTimeout. So each user may have only some at a time, and all
	// users together too: one user of Linux can have thousands of numbers
	// (subordinate IDs). The owner's do not count for the second limit, so
	// that others cannot use up the owner's way to turn TUN off.
	// Administrators have no limit.
	maxPerUser = 8
	maxUsers   = 64
)

// guests counts the connections of those who are not administrators.
type guests struct {
	mu    sync.Mutex
	by    map[string]int // by the user's ID
	total int            // without the owner's
}

// enter returns false if p has too many connections. If not, leave must be
// called when this one ends.
func (g *guests) enter(p Peer, owner string) (leave func(), ok bool) {
	if p.Admin {
		return func() {}, true
	}
	counts := p.ID != owner // the owner may be another one when it ends
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.by[p.ID] >= maxPerUser || counts && g.total >= maxUsers {
		return nil, false
	}
	if g.by == nil {
		g.by = map[string]int{}
	}
	g.by[p.ID]++
	if counts {
		g.total++
	}
	return func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		if g.by[p.ID]--; g.by[p.ID] == 0 {
			delete(g.by, p.ID)
		}
		if counts {
			g.total--
		}
	}, true
}

// ServeAll serves several listeners and returns when all are closed. One of
// them must be open to administrators alone: the limits above bound what a
// user can hold, but a user can still fill the queue of connections that were
// not accepted yet, or take every pipe instance of Windows first. root's
// commands and our tailscaled use the one that users cannot reach.
func (s *Service) ServeAll(identify func(net.Conn) (Peer, error), lns ...net.Listener) {
	var wg sync.WaitGroup
	for _, ln := range lns {
		wg.Go(func() {
			defer s.catch("a listener")
			s.Serve(ln, identify)
		})
	}
	wg.Wait()
}

// serveGrace is for the requests that are still being answered, and for a
// listener that does not close.
const serveGrace = 10 * time.Second

// ServeUntil is ServeAll until something comes from stop. Then it closes all
// listeners, each by itself: one that does not close holds up no other one.
// It also returns if one is never closed, after serveGrace, so that Close can
// always end tailscaled cleanly. Until the process ends, such a listener may
// go on answering, but after Close nothing can be changed any more.
func (s *Service) ServeUntil(stop <-chan struct{}, identify func(net.Conn) (Peer, error), lns ...net.Listener) {
	served, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		s.ServeAll(identify, lns...)
		close(served)
	}()
	go func() {
		select {
		case <-stop:
			s.logf("ending")
		case <-served:
		}
		for _, ln := range lns {
			go func() {
				if err := ln.Close(); err != nil {
					s.logf("%v: %v", ln.Addr(), err)
				}
			}()
		}
		close(stopped)
	}()
	<-stopped
	select {
	case <-served:
	case <-time.After(serveGrace):
		s.logf("the service still answers %v after it was told to end, so tailscaled is ended now", serveGrace)
	}
}

// Serve answers until ln is closed. identify must ask the system, never the
// client, and must not wait for the client.
func (s *Service) Serve(ln net.Listener, identify func(net.Conn) (Peer, error)) {
	var wg sync.WaitGroup
	defer wg.Wait()
	for {
		c, err := ln.Accept()
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			// Any user can use up our file handles for a moment. That must
			// not end the service, and TUN with it.
			s.logf("accept: %v", err)
			time.Sleep(time.Second)
			continue
		}
		peer, err := identify(c)
		if err != nil {
			respond(c, refuseTimeout, Response{Error: failed(CodeDenied, "it is not known which user is calling: %v", err)})
			c.Close()
			continue
		}
		leave, ok := s.guests.enter(peer, s.Status().Owner)
		if !ok {
			// Not logged: a user could fill the log with it. The caller gets
			// the reason.
			respond(c, refuseTimeout, Response{Error: failed(CodeBusy, "the TUN service has too many open requests of user %s or of all users together: try again in some seconds", peer.ID)})
			c.Close()
			continue
		}
		wg.Go(func() {
			defer s.catch("a request")
			defer leave()
			defer c.Close()
			if err := respond(c, ioTimeout, s.answer(c, peer)); err != nil && peer.Admin {
				// Any user could fill the disk with such lines.
				s.logf("a client did not get its answer: %v", err)
			}
		})
	}
}

func respond(c net.Conn, timeout time.Duration, r Response) error {
	r.Version = Version
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	c.SetWriteDeadline(time.Now().Add(timeout))
	_, err = c.Write(append(b, '\n'))
	return err
}

func failed(code, format string, a ...any) *protocol.Error {
	return &protocol.Error{Code: code, Message: fmt.Sprintf(format, a...)}
}

func (s *Service) answer(c net.Conn, peer Peer) Response {
	c.SetReadDeadline(time.Now().Add(ioTimeout))
	in := bufio.NewScanner(c)
	in.Buffer(nil, maxLine)
	if !in.Scan() {
		return Response{Error: failed(protocol.CodeBadRequest, "no request of up to %d bytes arrived", maxLine)}
	}
	r, bad := parse(in.Bytes())
	if bad != nil {
		return Response{Error: bad}
	}
	if !peer.Admin && r.Method != MethodStatus {
		// Only one of these waits for the service's operations at a time, so
		// an administrator waits for at most the one that runs and one more.
		s.turn.Lock()
		defer s.turn.Unlock()
	}
	var err error
	var found *Lookup
	switch r.Method {
	case MethodStatus:
	case MethodOn:
		err = s.On(peer)
	case MethodOff:
		err = s.Off(peer)
	case MethodSettings:
		err = s.settings(peer, r)
	case MethodTake:
		err = s.Take(peer, r.User)
	case MethodExitNode:
		err = s.ExitNode(peer, *r.Selected, r.LAN)
	case MethodSSH:
		err = s.SSH(peer, *r.SSH)
	case MethodHevOn:
		err = s.HevOn(peer, *r.Hev)
	case MethodHevOff:
		err = s.HevOff(peer)
	case MethodControlLookup:
		// tailscaled closes the connection once it does not need the answer,
		// such as in another network. It sends nothing more, so this read
		// ends with the connection, at the latest when Serve closes it. The
		// lookup may take longer than ioTimeout.
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		c.SetReadDeadline(time.Time{})
		go func() {
			c.Read(make([]byte, 1))
			cancel()
		}()
		found, err = s.ControlLookup(ctx, peer, r.Profile)
	default:
		return Response{Error: failed(protocol.CodeBadRequest, "unknown method %.40q", r.Method)}
	}
	status := s.Status()
	resp := Response{Status: &status, Lookup: found}
	if err != nil {
		code := protocol.CodeFailed
		if errors.Is(err, ErrDenied) {
			code = CodeDenied
		}
		resp.Error = failed(code, "%v", err)
	}
	return resp
}

// parse rejects unknown and misplaced fields, except in "off". A client that
// asks for a protection that this service does not have must not get TUN
// without it.
func parse(line []byte) (Request, *protocol.Error) {
	// Other fields may have changed their types, so "off" reads only this.
	var first struct {
		Method string `json:"method"`
	}
	if err := json.Unmarshal(line, &first); err != nil {
		return Request{}, failed(protocol.CodeBadRequest, "not a request")
	}
	if first.Method == MethodOff {
		return Request{Method: MethodOff}, nil
	}
	var version struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(line, &version); err != nil || version.Version != Version {
		return Request{}, failed(protocol.CodeProtocol, "the client does not speak version %d, as the TUN service does: update both", Version)
	}
	var r Request
	d := json.NewDecoder(bytes.NewReader(line))
	d.DisallowUnknownFields()
	err := d.Decode(&r)
	settings := r.KillSwitch != nil || r.OnFailure != nil || r.BeforeRoutes != nil || r.ControlLookup != nil
	exit := r.Method == MethodExitNode
	if err != nil || (r.User != "") != (r.Method == MethodTake) || settings != (r.Method == MethodSettings) ||
		(r.Profile != "") != (r.Method == MethodControlLookup) ||
		(r.Selected != nil) != exit || r.LAN && !exit || (r.SSH != nil) != (r.Method == MethodSSH) ||
		(r.Hev != nil) != (r.Method == MethodHevOn) {
		return Request{}, failed(protocol.CodeBadRequest, "%.40q: unknown, missing or wrong fields", first.Method)
	}
	return r, nil
}
