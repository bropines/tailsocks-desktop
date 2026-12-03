package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/cat"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/supervisor"
	"github.com/bropines/tailsocks-desktop/go/internal/tvsend"
	"tailscale.com/tailcfg"
)

// Sending a login key to a TV, see package tvsend and docs/TV-SIGNIN.md.
//
// The local network is reached from here, directly. Only tailsocks-cat has the
// library for the relay. It gets the sealed request and never the key. It
// connects only to the servers that were in the question. As for a tunnel of
// TailCat, TUN must be off then, because how both work together is not checked.
//
// All of it goes around every account. So the question names every kill switch
// that is on or not known, and a change of one ends the send: the yes was for
// something else.

const (
	// tvWait is less than any client waits for an answer.
	tvWait = 20 * time.Second
	// tvPort is the one that Android's appctr/setup_relay.go has.
	tvPort = 7771
)

var errTVChanged = errors.New("a kill switch has changed")

type tvSignIn struct {
	locals func() ([]tvsend.Local, bool) // in tests, instead of the real ones

	mu sync.Mutex
	// The relay that was looked up last, and its number.
	region uint16
	relay  *tailcfg.DERPRegion
	send   *tvSend // the last one
}

// tvSend is guarded by tvSignIn.mu.
type tvSend struct {
	id     string
	print  string // of the kill switches in the question
	cancel context.CancelCauseFunc
	status tvsend.Status
	// changed is closed and replaced with each new revision.
	changed  chan struct{}
	revision int
	stopped  bool   // see protocol.TVStatus.Changed
	problem  string // see protocol.TVStatus.Problem
}

func init() {
	handle(protocol.MethodTVRead, func(s *Server, _ context.Context, p protocol.TVCode) (any, error) {
		return s.readTV(p.Code), nil
	})
	handle(protocol.MethodTVLookup, func(s *Server, ctx context.Context, p protocol.TVCode) (any, error) {
		return s.lookupTV(ctx, p.Code)
	})
	handle(protocol.MethodTVAsk, func(s *Server, ctx context.Context, p protocol.TVAskParams) (any, error) {
		plan, err := s.planTV(ctx, p)
		return plan.TVPlan, err
	})
	handle(protocol.MethodTVSend, func(s *Server, ctx context.Context, p protocol.TVSendParams) (any, error) {
		return s.sendTV(ctx, p)
	})
	handle(protocol.MethodTVWait, func(s *Server, ctx context.Context, p protocol.TVWaitParams) (any, error) {
		return s.tv.wait(ctx, p)
	})
	handle(protocol.MethodTVStop, func(s *Server, _ context.Context, p protocol.TVStopParams) (any, error) {
		return empty{}, s.tv.stop(p.Send)
	})
}

func (s *Server) readTV(text string) (out protocol.TVTarget) {
	code, err := tvsend.Parse(text)
	switch {
	case errors.Is(err, tvsend.ErrNotCode):
		out.Error = protocol.TVNotCode
	case errors.Is(err, tvsend.ErrVersion):
		out.Error = protocol.TVNewer
	case err != nil:
		out.Error = protocol.TVMalformed
	default:
		out.ID, out.Addresses, out.Relay = code.ID(), code.Addresses(), int(code.Relay())
		out.Relays = cat.Relays(s.tv.known(code.Relay()))
	}
	return out
}

// known returns the relay if it was looked up.
func (t *tvSignIn) known(region uint16) *tailcfg.DERPRegion {
	t.mu.Lock()
	defer t.mu.Unlock()
	if region == 0 || t.region != region {
		return nil
	}
	return t.relay
}

// relayTV says why no relay can be used, or nil.
func (s *Server) relayTV(ctx context.Context) error {
	if s.tailcat.problem != "" {
		return fmt.Errorf("%w: %s", supervisor.ErrState, s.tailcat.problem)
	}
	return s.tailcatTUN(ctx)
}

func (s *Server) lookupTV(ctx context.Context, text string) (out protocol.TVTarget, err error) {
	code, err := tvsend.Parse(text)
	if err != nil {
		return out, bad("%v", err)
	}
	if code.Relay() == 0 {
		return out, bad("this code has no relay")
	}
	if err := s.relayTV(ctx); err != nil {
		return out, err
	}
	var relay tailcfg.DERPRegion
	err = s.tailcat.cfg.Tool(ctx, cat.Lookup, cat.LookupRequest{Region: int64(code.Relay()), Map: s.tailcat.cfg.Map}, &relay)
	if err == nil {
		err = cat.CheckRelay(&relay)
	}
	if err != nil {
		return out, fmt.Errorf("the relay could not be looked up at %s: %w", cat.Site, err)
	}
	s.tv.mu.Lock()
	s.tv.region, s.tv.relay = code.Relay(), &relay
	s.tv.mu.Unlock()
	return s.readTV(text), nil
}

// tvPlan is what a question shows, and what is done after a yes.
type tvPlan struct {
	protocol.TVPlan
	code  *tvsend.Code
	relay *tailcfg.DERPRegion // nil is without one
	print string              // of the kill switches
}

func (s *Server) planTV(ctx context.Context, p protocol.TVAskParams) (out tvPlan, err error) {
	if out.code, err = tvsend.Parse(p.Code); err != nil {
		return out, bad("%v", err)
	}
	out.Server = strings.TrimSpace(p.Server)
	if err := tvsend.CheckServer(out.Server); err != nil {
		return out, bad("%v", err)
	}
	out.ID, out.Addresses = out.code.ID(), out.code.Addresses()
	if out.code.Relay() != 0 && !p.LANOnly {
		if err := s.relayTV(ctx); err != nil {
			return out, err
		}
		if out.relay = s.tv.known(out.code.Relay()); out.relay == nil {
			return out, fmt.Errorf("%w: look up the relay of this code first", supervisor.ErrState)
		}
		out.Relays, out.Insecure = cat.Relays(out.relay), cat.Insecure(out.relay)
		out.Proxy = s.tailcat.cfg.Proxy()
	}
	if len(out.Addresses) == 0 && out.relay == nil {
		return out, bad("this code has no address in a local network, so it needs its relay")
	}
	if name, err := os.Hostname(); err == nil { // without one the TV shows none
		out.Name = tvsend.CleanName(name)
	}
	now := s.tailcatProtection()
	out.Protected, out.print = now.Names, now.Print
	// Also what is not shown.
	b, err := json.Marshal([]any{out.TVPlan, p, out.relay, now.Print})
	out.Token = supervisor.Fingerprint(b)
	return out, err
}

func (s *Server) sendTV(ctx context.Context, p protocol.TVSendParams) (out protocol.TVStatus, err error) {
	// Only this copy can be cleared.
	bundle := tvsend.Bundle{Key: []byte(strings.TrimSpace(p.Key))}
	defer func() {
		if err != nil {
			clear(bundle.Key)
		}
	}()
	plan, err := s.planTV(ctx, p.TVAskParams)
	if err != nil {
		return out, err
	}
	bundle.Server, bundle.Name = plan.Server, plan.Name
	if err := bundle.Check(); err != nil {
		return out, bad("%v", err)
	}
	if plan.Token != p.Token {
		return out, fmt.Errorf("%w: something has changed since the question, so nothing was sent. Look at it again", supervisor.ErrState)
	}

	cfg := tvsend.Defaults()
	if s.tv.locals != nil {
		cfg.Locals = s.tv.locals
	}
	t := &tvSend{id: account.NewID(), print: plan.print, status: tvsend.Status{State: tvsend.Sending}, changed: make(chan struct{})}
	if plan.relay != nil {
		cfg.Relay = s.tvRelay(t, plan)
	}
	run, cancel := context.WithCancelCause(s.ctx)
	t.cancel = cancel
	s.tv.mu.Lock()
	if last := s.tv.send; last != nil && last.status.Outcome() == "" {
		s.tv.mu.Unlock()
		cancel(nil)
		return out, fmt.Errorf("%w: another key is still being sent, or waits for the decision on a TV", supervisor.ErrState)
	}
	s.tv.send = t
	out = t.view()
	s.tv.mu.Unlock()

	s.opt.Logf("TV sign-in %s: sending, relay: %t", plan.ID, plan.relay != nil)
	s.conns.Go(func() {
		defer cancel(nil)
		end := tvsend.Run(run, cfg, plan.code, bundle, func(st tvsend.Status) { s.tv.set(t, st) })
		s.opt.Logf("TV sign-in %s: %s, %s", plan.ID, end.State, end.Outcome())
	})
	// It may have changed since the plan, before recheckTV knew of this one.
	s.recheckTV()
	return out, nil
}

// tvRelay connects through the relay of the question, unless something else
// has changed. The status says why not, if it is not the network.
func (s *Server) tvRelay(t *tvSend, plan tvPlan) func(context.Context, tvsend.RelayKeys) (net.Conn, error) {
	failed := func(err error) {
		s.opt.Logf("TV sign-in %s: the relay: %v", plan.ID, err)
		s.tv.mu.Lock()
		defer s.tv.mu.Unlock()
		t.problem = err.Error() // the end comes next, with a new revision
	}
	return func(ctx context.Context, keys tvsend.RelayKeys) (net.Conn, error) {
		s.recheckTV()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err := s.relayTV(ctx); err != nil {
			failed(err)
			return nil, tvsend.ErrRelayDown
		}
		conn, err := s.tailcat.cfg.Pipe(ctx, cat.PipeRequest{
			Server: keys.Node, PSK: keys.PSK, Relay: plan.relay, Port: tvPort, Limit: tvsend.RelayDial,
		})
		switch {
		case err == nil:
			return conn, nil
		case errors.Is(err, supervisor.ErrPipeDown):
			return nil, tvsend.ErrRelayDown
		case errors.Is(err, supervisor.ErrPipeNobody):
			return nil, tvsend.ErrNobody
		}
		if ctx.Err() == nil {
			failed(err)
		}
		return nil, tvsend.ErrNotKnown
	}
}

// recheckTV ends a send whose question does not name the kill switches that
// are on now. watchTailcats calls it after each change.
func (s *Server) recheckTV() {
	s.tv.mu.Lock()
	t := s.tv.send
	s.tv.mu.Unlock()
	if t == nil {
		return
	}
	now := s.tailcatProtection() // it takes Server.mu
	s.tv.mu.Lock()
	defer s.tv.mu.Unlock()
	if now.Print != t.print && t.status.Outcome() == "" && !t.stopped {
		t.stopped = true
		t.cancel(errTVChanged)
	}
}

func (t *tvSend) view() protocol.TVStatus {
	return protocol.TVStatus{
		Send: t.id, Revision: t.revision, State: t.status.State, Outcome: t.status.Outcome(),
		Path: t.status.Path, Address: t.status.Address, Digits: t.status.Digits, Changed: t.stopped,
		Problem: t.problem,
	}
}

func (t *tvSignIn) set(send *tvSend, st tvsend.Status) {
	t.mu.Lock()
	defer t.mu.Unlock()
	send.status = st
	send.revision++
	close(send.changed)
	send.changed = make(chan struct{})
}

func (t *tvSignIn) find(id string) (*tvSend, error) {
	if t.send == nil || t.send.id != id {
		return nil, &protocol.Error{Code: protocol.CodeNotFound, Message: "nothing is known here about this key. Look at the TV, and reject the key there if it asks"}
	}
	return t.send, nil
}

func (t *tvSignIn) wait(ctx context.Context, p protocol.TVWaitParams) (out protocol.TVStatus, err error) {
	t.mu.Lock()
	send, err := t.find(p.Send)
	if err != nil {
		t.mu.Unlock()
		return out, err
	}
	changed := send.changed
	if out = send.view(); out.Revision != p.Seen || out.Outcome != "" {
		t.mu.Unlock()
		return out, nil
	}
	t.mu.Unlock()
	select {
	case <-ctx.Done():
	case <-time.After(tvWait):
	case <-changed:
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return send.view(), nil
}

func (t *tvSignIn) stop(id string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	send, err := t.find(id)
	if err == nil {
		send.cancel(nil)
	}
	return err
}
