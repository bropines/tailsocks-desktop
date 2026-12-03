package supervisor

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn"
	"tailscale.com/util/mak"
)

// One entry on several ports. tailscaled has one for each port, so as in
// Android (ServeActivity.kt, a9dae8cc) those that differ only in their port are
// shown and changed as one. Every change is one write of the whole config. If
// one port cannot be used, there is no write at all.

func badServe(message string) error {
	return &protocol.Error{Code: protocol.CodeBadRequest, Message: message}
}

// checkSeveral refuses Ports and Also where they mean nothing. Otherwise only
// a part of what somebody wanted would be done.
func checkSeveral(c protocol.ServeChange) error {
	var ports, also, paused, funnel bool
	switch c.Action {
	case protocol.ServeAdd:
		ports = true
	case protocol.ServeEdit:
		ports, also, paused = true, true, c.From != nil && c.From.Paused != ""
	case protocol.ServeRemove, protocol.ServePause:
		also = true
	case protocol.ServeResume, protocol.ServeForget:
		also, paused = true, true
	case protocol.ServeFunnelOn, protocol.ServeFunnelOff:
		also, funnel = true, true
	}
	if len(c.Ports) > 0 && !ports || len(c.Also) > 0 && !also {
		return badServe("this change cannot be for several ports or entries")
	}
	for _, at := range c.Also {
		onlyPaused := at.Paused != "" && at == protocol.ServeRef{Paused: at.Paused}
		onlyPort := at.Port != 0 && at == protocol.ServeRef{Port: at.Port}
		if paused != (at.Paused != "") || paused && !onlyPaused || funnel && !onlyPort {
			return badServe("this change cannot be for all of these entries together")
		}
	}
	return nil
}

// refsOf are the first one and the others, each of them once.
func refsOf(first protocol.ServeRef, also []protocol.ServeRef) (out []protocol.ServeRef) {
	for _, at := range slices.Concat([]protocol.ServeRef{first}, also) {
		if !slices.Contains(out, at) {
			out = append(out, at)
		}
	}
	return out
}

// wantedPorts are the ports of what is wanted, each of them once.
func wantedPorts(c protocol.ServeChange) (out []uint16, err error) {
	for _, port := range slices.Concat([]uint16{c.Port}, c.Ports) {
		if port == 0 {
			return nil, serveError(protocol.CodeServeListen, "the port must be between 1 and 65535")
		}
		if !slices.Contains(out, port) {
			out = append(out, port)
		}
	}
	return out, nil
}

// aboutPort says which one of several ports an error is about.
func aboutPort(err error, port uint16, of int) error {
	var e *protocol.Error
	if of < 2 || !errors.As(err, &e) {
		return err
	}
	return serveError(e.Code, "port %d cannot be changed, so nothing was changed on any port: %s", port, e.Message)
}

// on is the same for another port. It shares nothing, because keepOptions
// changes what is in it.
func (it serveItem) on(port uint16) serveItem {
	it.Port, it.Web = port, it.Web.Clone()
	return it
}

// key is the same for those that differ only in their port, and empty if that
// cannot be said.
func (it serveItem) key() string {
	it.Port = 0
	b, err := json.Marshal(it)
	if err != nil {
		return ""
	}
	return string(b)
}

// sameEntry returns what the entries are, if they differ only in their port.
func (s *serveState) sameEntry(all []protocol.ServeRef) (first serveItem, err error) {
	for n, at := range all {
		it, there := itemAt(s.config, at)
		switch {
		case !there:
			return first, notThere()
		case n == 0:
			first = it
		case at.Host != all[0].Host || it.key() == "" || it.key() != first.key():
			return first, notSame()
		}
	}
	return first, nil
}

func notSame() error {
	return serveError(protocol.CodeServeChanged, "these entries do not differ only in their port any more, so nothing was changed")
}

// keepFunnel puts back what was there for a port that stays.
func keepFunnel(next, before *ipn.ServeConfig, port uint16) {
	for hp, on := range before.AllowFunnel {
		if _, p, err := splitHostPort(hp); err == nil && p == port {
			mak.Set(&next.AllowFunnel, hp, on)
		}
	}
}

// groupable is an entry that may be on several ports. Without a key it is
// always on its own.
type groupable struct {
	key  string
	port uint16
}

// groupsOf returns a number for each one, see protocol.ServeEntry.Group.
func groupsOf(all []groupable) []int {
	type group struct {
		first, number int
		ports         map[uint16]bool
	}
	out, groups, number := make([]int, len(all)), map[string]*group{}, 0
	for n, one := range all {
		g := groups[one.key]
		switch {
		case one.key == "":
		case g == nil:
			groups[one.key] = &group{first: n, ports: map[uint16]bool{one.port: true}}
		case !g.ports[one.port]:
			if g.number == 0 {
				number++
				g.number, out[g.first] = number, number
			}
			g.ports[one.port], out[n] = true, g.number
		}
	}
	return out
}

// group fills in Group. It is for entries before shownEntries: two texts can
// look the same when they are cut.
func (s *serveState) group(entries []protocol.ServeEntry) {
	all := make([]groupable, len(entries))
	for n, e := range entries {
		ours := e.Fixed == "" || e.Fixed == protocol.ServeService && e.Service != ""
		if !ours || e.Unused || e.OtherName {
			continue
		}
		it, there := itemAt(s.config, protocol.ServeRef{Port: e.Port, Host: e.Host, Path: e.Path, Service: e.Service})
		kind, _ := it.target()
		if key := it.key(); there && kind != "" && key != "" {
			all[n] = groupable{fmt.Sprint(e.Internet, " ", key), e.Port}
		}
	}
	for n, number := range groupsOf(all) {
		entries[n].Group = number
	}
}

// dropPaused are all others, if all of these are paused.
func (s *serveState) dropPaused(all []protocol.ServeRef) ([]pausedServe, error) {
	for _, at := range all {
		if _, err := s.findPaused(at.Paused); err != nil {
			return nil, err
		}
	}
	return slices.DeleteFunc(slices.Clone(s.paused), func(p pausedServe) bool {
		return slices.Contains(all, protocol.ServeRef{Paused: p.ID})
	}), nil
}
