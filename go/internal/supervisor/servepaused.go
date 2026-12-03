package supervisor

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn"
)

// tailscaled cannot switch one entry off. So like Android (ServeActivity.kt,
// c2224f4) pausing takes it out of tailscaled's config and keeps it here, in a
// file of the account. Only a client's call puts it back, after the questions
// of any other change.
//
// Android first changes its list and then tailscaled's config, whether that
// works or not, so an entry that could not be resumed is lost. Here the copy
// is saved before the entry is removed, and deleted after it is back. Android
// also turns Funnel on again. Here that is always its own decision.

type pausedServe struct {
	ID   string    `json:"id"`
	Item serveItem `json:"item"`
}

func (i *Instance) pausedPath() string {
	return filepath.Join(i.cfg.Dir(i.acc.ID), "serve-paused.json")
}

// readPaused refuses what it does not know: it would be lost with the next
// change.
func (i *Instance) readPaused() (all []pausedServe, err error) {
	b, err := os.ReadFile(i.pausedPath())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err == nil {
		dec := json.NewDecoder(bytes.NewReader(b))
		dec.DisallowUnknownFields()
		if err = dec.Decode(&all); err == nil {
			if _, end := dec.Token(); end != io.EOF {
				err = errors.New("there is something after the list")
			}
		}
	}
	if err != nil {
		return nil, fmt.Errorf("what is paused cannot be read from %s: %w", i.pausedPath(), err)
	}
	return all, nil
}

func (i *Instance) writePaused(all []pausedServe) error {
	b, err := json.Marshal(all)
	if err == nil {
		err = os.MkdirAll(i.cfg.Dir(i.acc.ID), 0o700)
	}
	if err == nil {
		err = account.WriteFile(i.pausedPath(), b)
	}
	if err != nil {
		return fmt.Errorf("what is paused could not be saved: %w", err)
	}
	return nil
}

// sameServe is for after an error, and true if it is certain that nothing was
// changed. Then the copy of a paused entry is not needed. If not, there may be
// two of it, which is better than none: the copy opens nothing.
func (i *Instance) sameServe(ctx context.Context, before serveState) bool {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), callTimeout)
	defer cancel()
	now, err := i.serveNow(ctx)
	return err == nil && now.etag == before.etag
}

// shownPaused says what each of them would be now.
func (s *serveState) shownPaused() (out []protocol.PausedServe) {
	all := make([]groupable, len(s.paused))
	for n, p := range s.paused {
		all[n] = groupable{p.Item.key(), p.Item.Port}
	}
	groups := groupsOf(all)
	for n, p := range s.paused {
		one := new(ipn.ServeConfig)
		entries := []protocol.ServeEntry{{Address: p.Item.Service, Kind: protocol.ServeNothing}}
		if setItem(one, p.Item, s.host()) {
			entries = serveEntries(one, s.host(), s.own)
		}
		for _, e := range shownEntries(entries) {
			e.Group = groups[n]
			out = append(out, protocol.PausedServe{ID: p.ID, Entry: e})
		}
	}
	return out
}

func (s *serveState) findPaused(id string) (int, error) {
	if s.pausedErr != nil {
		return 0, s.pausedErr
	}
	n := slices.IndexFunc(s.paused, func(p pausedServe) bool { return p.ID == id })
	if n < 0 {
		return 0, notThere()
	}
	return n, nil
}

// pause takes the entries out of next.
func (s *serveState) pause(next *ipn.ServeConfig, all []protocol.ServeRef) ([]pausedServe, error) {
	if s.pausedErr != nil {
		return nil, s.pausedErr
	}
	paused := slices.Clone(s.paused)
	for _, at := range all {
		it, err := s.canPause(at)
		if err != nil {
			return nil, aboutPort(err, at.Port, len(all))
		}
		if !removeEntry(next, at) {
			return nil, notThere()
		}
		paused = append(paused, pausedServe{rand.Text(), it})
	}
	return paused, nil
}

// canPause returns the entry if it could come back the same.
func (s *serveState) canPause(at protocol.ServeRef) (serveItem, error) {
	it, there := itemAt(s.config, at)
	if !there {
		return it, notThere()
	}
	kind, _ := it.target()
	host := hostOf(at.Service, s.host())
	name := host
	if at.Path != "" {
		name = at.Host
	} else if h := partOf(s.config, at.Service).tcp[at.Port]; h != nil && h.TerminateTLS != "" {
		name = h.TerminateTLS
	}
	if kind == "" || it.Listen == "" || isWeb(it.Listen) != (at.Path != "") || name != host {
		return it, serveError(protocol.CodeServeFixed, "this could not come back the same, so it cannot be paused. You can only stop sharing it")
	}
	return it, nil
}

// resume puts them back as if they were new, so they are checked again.
func (s *serveState) resume(next *ipn.ServeConfig, all []protocol.ServeRef) ([]pausedServe, error) {
	type place struct {
		service string
		port    uint16
	}
	used := map[place]bool{}
	for _, at := range all {
		n, err := s.findPaused(at.Paused)
		if err != nil {
			return nil, err
		}
		it := s.paused[n].Item
		here := place{it.Service, it.Port}
		if used[here] { // one could take the place of another, which replaces does not see
			return nil, serveError(protocol.CodeServeListen, "several of the paused entries are for port %d, so resume them one by one", it.Port)
		}
		used[here] = true
		if err := s.putBack(next, it); err != nil {
			return nil, aboutPort(err, it.Port, len(all))
		}
	}
	return s.dropPaused(all)
}

func (s *serveState) putBack(next *ipn.ServeConfig, it serveItem) error {
	if err := s.checkTarget(it); err != nil {
		return err
	}
	if err := s.place(next, it); err != nil {
		return err
	}
	if s.replaces(next, it) {
		return serveError(protocol.CodeServeListen, "something else is shared there now. Remove it first, or change the address of the paused entry")
	}
	return nil
}

// replaces is whether something that was there before is not there any more
// in next, or is another one, after it was put there.
func (s *serveState) replaces(next *ipn.ServeConfig, it serveItem) bool {
	was, is := partOf(s.config, it.Service), partOf(next, it.Service)
	if !isWeb(it.Listen) {
		old, there := was.tcp[it.Port]
		return there && (old == nil || *old != *is.tcp[it.Port])
	}
	hp := hostPort(hostOf(it.Service, s.host()), it.Port)
	before, after := was.web[hp], is.web[hp]
	if before == nil {
		return false
	}
	for at, old := range before.Handlers {
		now := after.Handlers[at]
		if now == nil || old != nil && (now.Path != old.Path || now.Proxy != old.Proxy || now.Text != old.Text || now.Redirect != old.Redirect) {
			return true
		}
	}
	return false
}

// editPaused changes what is paused, and opens nothing. Like on Android, most
// is only checked when it is resumed.
func (s *serveState) editPaused(c protocol.ServeChange) ([]pausedServe, error) {
	from := refsOf(*c.From, c.Also)
	all, err := s.dropPaused(from)
	if err != nil {
		return nil, err
	}
	if c.Funnel {
		return nil, serveError(protocol.CodeServeFunnel, "a paused entry is not shared, so Funnel cannot be on for it")
	}
	old := make([]pausedServe, len(from))
	for n, at := range from {
		found, err := s.findPaused(at.Paused)
		if err != nil {
			return nil, err
		}
		old[n] = s.paused[found]
		if key := old[n].Item.key(); n > 0 && (key == "" || key != old[0].Item.key()) {
			return nil, notSame()
		}
	}
	it, err := s.wanted(c, &old[0].Item)
	if err != nil {
		return nil, err
	}
	ports, err := wantedPorts(c)
	if err != nil {
		return nil, err
	}
	it.keepOptions(old[0].Item)
	for n, port := range ports {
		id := rand.Text()
		if n < len(old) {
			id = old[n].ID
		}
		all = append(all, pausedServe{id, it.on(port)})
	}
	return all, nil
}
