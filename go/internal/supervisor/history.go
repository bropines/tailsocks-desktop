package supervisor

import (
	"slices"
	"strings"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn"
	"tailscale.com/tsconst"
)

const (
	// historyMissing is how long nobody may look before it is a gap. The layer
	// looks every 10 seconds, when it looks at its logs, see Server.trimLogs.
	historyMissing = 45 * time.Second
	// historySlip is how far the two clocks of a moment may differ between two
	// looks, if moment.sleeps has noticed nothing, or cannot.
	historySlip = 5 * time.Second
	// historyEnding is how long after the end of the bus the process can be
	// what ended it. Stopping takes up to stopGrace.
	historyEnding = 2 * stopGrace

	maxHistoryID = 64
)

// history is what the connection did. It follows Android's ConnectionLog and
// its tests (core/ConnectionHistory.kt at a9dae8cc). It only gets what the
// view says anyway, and has no goroutine or timer. Android keeps one history
// of its service in a file. Here each account has one, only in memory.
type history struct {
	events []protocol.HistoryEvent
	last   moment // the last look, if there are events
	// begun says that this layer has looked what the account's process does.
	// At first the view only says that there is none.
	begun bool
	// fresh says that there was no process, or that this layer has launched
	// it and has heard nothing of its bus yet. One that was found may have
	// been connected for long.
	fresh bool
	// watched says that the state in the view comes from the bus, which is
	// still open.
	watched bool
	// lost is when the bus ended, if nothing is known since then.
	lost moment
}

func (h *history) kind(v *protocol.Account) string {
	switch {
	case !h.begun:
		return protocol.HistoryUnknown
	case v.Process == protocol.ProcessStopped:
		return protocol.HistoryStopped
	case v.Process == protocol.ProcessFailed || v.Process == protocol.ProcessWaiting:
		return protocol.HistoryFailed
	case h.fresh:
		return protocol.HistoryConnecting
	case v.Process != protocol.ProcessRunning || !h.watched:
		return protocol.HistoryUnknown
	}
	switch v.State {
	case ipn.Running.String():
		if v.KillSwitch != nil && v.KillSwitch.Blocking {
			return protocol.HistoryBlocked
		}
		kind := protocol.HistoryConnected
		for _, w := range v.Health {
			if w.Code == tsconst.HealthWarnableNetworkStatus {
				return protocol.HistoryNoNetwork
			}
			if w.Connectivity {
				kind = protocol.HistoryTrouble
			}
		}
		return kind
	case ipn.NoState.String(), ipn.Starting.String():
		return protocol.HistoryConnecting
	case ipn.NeedsLogin.String(), ipn.NeedsMachineAuth.String():
		return protocol.HistoryNeedsYou
	case ipn.Stopped.String():
		return protocol.HistoryDisconnected
	}
	return protocol.HistoryUnknown
}

// look notes that somebody still watches, or that nobody did for some time.
// current is what is so now.
func (h *history) look(now moment, current protocol.HistoryEvent) {
	if len(h.events) == 0 {
		return
	}
	slip, missing := h.last.slip(now), time.Duration(now.mono-h.last.mono)*time.Microsecond
	stopped := h.events[len(h.events)-1].Kind == protocol.HistoryStopped // whoever watches
	if slip < -historySlip {
		h.events, h.lost = nil, moment{} // the times do not fit the clock any more
		h.append(now, current)
		for n := range h.events {
			h.events[n].Seen = true // it was so before the change
		}
	} else if !stopped && (now.sleeps != h.last.sleeps || slip > historySlip || missing > historyMissing) {
		h.append(h.last, protocol.HistoryEvent{Kind: protocol.HistoryUnknown})
		h.append(now, current)
		h.lost = moment{}
	}
	h.last = now
	h.prune(now)
}

// add notes what is so now, if it has changed.
func (h *history) add(now moment, current protocol.HistoryEvent) {
	h.look(now, current)
	unknown := len(h.events) == 0 || h.events[len(h.events)-1].Kind == protocol.HistoryUnknown
	switch {
	case current.Kind == protocol.HistoryUnknown:
		if !unknown {
			h.lost = now
		}
		h.append(now, current)
	case unknown && h.lost != (moment{}) && now.mono-h.lost.mono < historyEnding.Microseconds() &&
		(current.Kind == protocol.HistoryStopped || current.Kind == protocol.HistoryFailed):
		// The bus ended because the process did, so nothing is unknown.
		h.events = h.events[:len(h.events)-1]
		h.append(h.lost, current)
		h.lost = moment{}
	default:
		h.append(now, current)
		h.lost = moment{}
	}
	h.last = now
	h.prune(now)
}

func (h *history) append(at moment, e protocol.HistoryEvent) {
	e.At = at.unix / 1000
	known := e.Kind != protocol.HistoryUnknown
	if len(h.events) == 0 {
		if !known {
			return
		}
		// Only what this layer has launched begins now. That there is no
		// process may have been so for long.
		e.Seen = !h.fresh || e.Kind == protocol.HistoryStopped || e.Kind == protocol.HistoryFailed
	} else {
		newest := h.events[len(h.events)-1]
		if newest.Kind == e.Kind && newest.ExitNode == e.ExitNode {
			return
		}
		e.At = max(e.At, newest.At) // the clock may have gone back a little
		e.Seen = known && newest.Kind == protocol.HistoryUnknown
	}
	h.events = append(h.events, e)
}

// prune keeps the newest one of the events that are too old: it says what was
// so when the others begin.
func (h *history) prune(now moment) {
	oldest := now.unix/1000 - (protocol.HistoryHours * time.Hour).Milliseconds()
	first := slices.IndexFunc(h.events, func(e protocol.HistoryEvent) bool { return e.At >= oldest })
	if first < 0 {
		first = len(h.events)
	}
	if first = max(first-1, len(h.events)-protocol.HistoryEvents); first > 0 {
		h.events = slices.Clone(h.events[first:]) // its array must not grow
	}
}

// historyNow needs mu.
func (i *Instance) historyNow() protocol.HistoryEvent {
	e := protocol.HistoryEvent{Kind: i.history.kind(&i.view)}
	switch e.Kind {
	case protocol.HistoryConnected, protocol.HistoryBlocked, protocol.HistoryTrouble, protocol.HistoryNoNetwork:
		e.ExitNode = i.view.ExitNode
		if len(e.ExitNode) > maxHistoryID { // no real ID is longer
			e.ExitNode = strings.Clone(e.ExitNode[:maxHistoryID])
		}
	}
	return e
}

// noteHistory needs mu. Call it after each change of the view.
func (i *Instance) noteHistory() {
	now, _ := i.momentNow() // without all clocks, historySlip must do
	i.history.add(now, i.historyNow())
}

// Watched says that the layer still watches. Call it every 10 seconds.
func (i *Instance) Watched() {
	i.mu.Lock()
	defer i.mu.Unlock()
	now, _ := i.momentNow()
	i.history.look(now, i.historyNow())
}

// History does not wait for other operations.
func (i *Instance) History() protocol.History {
	i.mu.Lock()
	defer i.mu.Unlock()
	now, _ := i.momentNow()
	i.history.look(now, i.historyNow())
	return protocol.History{Now: now.unix / 1000, Events: append([]protocol.HistoryEvent{}, i.history.events...)}
}
