package managed

import (
	"cmp"
	"slices"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/remote"
)

// A paired device can cause events, and there is only place for some. So that
// it can't push out what the user must see: the same thing of the same device
// that says nothing new is one entry. What must be seen is shown first, and
// stays until it was: the important events, and for each device and setting
// the last change that it has confirmed, which is what there is now. Of the
// others a device that causes many pushes out its own. Only what was shown is
// seen.

const (
	maxNotices = 8
	// ownEvents are those that a device has in any case. Otherwise a full
	// journal would have only the last one of a new device.
	ownEvents = maxEvents / (maxPairings + 1)
)

// repeats says that another one of the same device says nothing new.
func repeats(op string) bool {
	return op == protocol.ManagedIdentify || op == protocol.ManagedAction || op == protocol.ManagedElevateAsked
}

func isNotice(op string) bool {
	switch op {
	case protocol.ManagedIdentify, protocol.ManagedExitNode, protocol.ManagedSetting, protocol.ManagedAction,
		protocol.ManagedConfirmed, protocol.ManagedReverted, protocol.ManagedElevateAsked, protocol.ManagedElevated,
		protocol.ManagedElevateRefused, protocol.ManagedElevateEnded:
		return true
	}
	return isImportant(op)
}

// isImportant is for what a device cannot cause again and again by itself.
func isImportant(op string) bool {
	switch op {
	case protocol.ManagedPaired, protocol.ManagedPairLocked, protocol.ManagedReset, protocol.ManagedNotReverted:
		return true
	}
	return false
}

// add gives a repeated event a new number, so that it is news again.
func (s *store) add(e protocol.ManagedEvent) {
	s.data.Last++
	e.ID, e.Time = s.data.Last, s.clock.Now().Unix()
	e.Name, e.Detail = remote.Clean(e.Name, maxName), remote.Clean(e.Detail, maxDetail)
	if repeats(e.Op) {
		at := slices.IndexFunc(s.data.Events, func(old protocol.ManagedEvent) bool {
			return old.Op == e.Op && old.Node == e.Node && old.Detail == e.Detail
		})
		if at >= 0 {
			e.Count = max(s.data.Events[at].Count, 1) + 1
			s.data.Events = slices.Delete(s.data.Events, at, at+1)
		}
	}
	s.data.Events = append(s.data.Events, e)
	for len(s.data.Events) > maxEvents {
		at := s.oldest(e.Node)
		s.data.Events = slices.Delete(s.data.Events, at, at+1)
	}
}

// oldest is the event that goes for a new one of this device. It is never the
// new one.
func (s *store) oldest(node string) int {
	last := s.lastConfirmed()
	first, own, owned := -1, -1, 0
	for n, e := range s.data.Events[:len(s.data.Events)-1] {
		if !s.seen(e.ID) && (isImportant(e.Op) || last[e.ID]) {
			continue
		}
		if first < 0 {
			first = n
		}
		if e.Node == node && node != "" {
			if owned++; own < 0 {
				own = n
			}
		}
	}
	if owned >= ownEvents {
		return own
	}
	return max(first, 0)
}

// lastConfirmed has the last one of each device and setting.
func (s *store) lastConfirmed() map[int64]bool {
	type what struct{ node, key string }
	ids, found := map[int64]bool{}, map[what]bool{}
	for _, e := range slices.Backward(s.data.Events) {
		key, _, _ := strings.Cut(e.Detail, "=")
		if w := (what{e.Node, key}); e.Op == protocol.ManagedConfirmed && !found[w] {
			ids[e.ID], found[w] = true, true
		}
	}
	return ids
}

func (s *store) seen(id int64) bool { return id <= s.data.Seen || slices.Contains(s.data.SeenToo, id) }

// notices are those that the user must see, the newest first.
func (s *store) notices() []protocol.ManagedEvent {
	var important, confirmed, others []protocol.ManagedEvent
	last := s.lastConfirmed()
	for _, e := range slices.Backward(s.data.Events) {
		switch {
		case s.seen(e.ID):
		case isImportant(e.Op):
			important = append(important, e)
		case last[e.ID]:
			confirmed = append(confirmed, e)
		case isNotice(e.Op):
			others = append(others, e)
		}
	}
	all := slices.Concat(important, confirmed, others)
	all = all[:min(len(all), maxNotices)]
	slices.SortFunc(all, func(a, b protocol.ManagedEvent) int { return cmp.Compare(b.ID, a.ID) })
	return all
}

// markSeen moves Seen as far as it goes, so SeenToo stays short.
func (s *store) markSeen(ids []int64) {
	first := s.data.Last + 1 // that was not seen
	var too []int64
	for _, e := range s.data.Events {
		switch {
		case s.seen(e.ID) || slices.Contains(ids, e.ID):
			too = append(too, e.ID)
		case isNotice(e.Op):
			first = min(first, e.ID)
		}
	}
	s.data.Seen = max(s.data.Seen, first-1)
	s.data.SeenToo = slices.DeleteFunc(too, func(id int64) bool { return id <= s.data.Seen })
}

// Seen takes these notices away. They stay in the journal. Without events,
// they are those that are shown now, up to last: an older app does not say
// which ones it has shown.
func (m *Manager) Seen(last int64, events []int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(events) == 0 {
		for _, e := range m.store.notices() {
			if e.ID <= last {
				events = append(events, e.ID)
			}
		}
	}
	if len(events) == 0 {
		return nil
	}
	m.store.markSeen(events)
	return m.save(false)
}
