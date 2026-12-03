package taildrop

import (
	"cmp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// The history of an account: what was sent and received, and what failed, like
// Android's core/TaildropHistory.kt (a9dae8cc).
//
// The newest entries are those of the two lists that every client gets. An
// entry that has no place there any more goes on as one of state.Past, which
// only its own call answers with. Such an entry has no path of a file on this
// computer. All of it is in taildrop.json, which only its user can read.

const (
	maxHistory = 500 // as on Android, of both directions together
	// Names, also those of devices, come from others, and so do some reasons.
	maxHistoryName   = 255
	maxHistoryReason = 1000
)

// refusals are parts of answers that mean that the device has not kept the
// file.
var refusals = []string{"invalid filename", "Taildrop disabled", "node not found"}

// unsure reports whether nobody knows if the device has the whole file: it
// got all of it, or may have it from before, and has not said so.
func (s *send) unsure() bool {
	if s.State != protocol.SendFailed && s.State != protocol.SendCanceled {
		return false
	}
	refused := func(text string) bool { return strings.Contains(s.Error, text) }
	return s.Reason == protocol.SendReasonMaybeThere || s.Whole && !slices.ContainsFunc(refusals, refused)
}

// shown is what the clients get.
func (s *send) shown() protocol.Send {
	out := s.Send
	out.Unsure = s.unsure()
	return out
}

func (s *send) entry() protocol.TaildropEntry {
	e := protocol.TaildropEntry{
		ID: s.ID, Direction: protocol.TaildropSent, Name: s.Name, Device: s.NodeName, Size: s.Size,
		At: s.At, State: s.State, Error: s.Error, Reason: s.Reason,
	}
	if s.unsure() {
		e.State = protocol.TaildropUnknown
	}
	return short(e)
}

// receivedEntry only says that a file was received if it was saved.
func receivedEntry(f protocol.ReceivedFile) protocol.TaildropEntry {
	e := protocol.TaildropEntry{
		ID: f.ID, Direction: protocol.TaildropReceived, Name: f.Name, Device: f.From, Size: f.Size,
		At: f.At, State: protocol.SendDone, Error: f.Error,
	}
	switch {
	case f.Error != "":
		e.State = protocol.SendFailed
	case f.Path == "":
		e.State = protocol.TaildropUnknown
	}
	return short(e)
}

func short(e protocol.TaildropEntry) protocol.TaildropEntry {
	e.Name, e.Device = limited(e.Name, maxHistoryName), limited(e.Device, maxHistoryName)
	e.Error = limited(e.Error, maxHistoryReason)
	return e
}

func limited(text string, most int) string {
	if len(text) <= most {
		return text
	}
	return cut(text, most-utf8.RuneLen('…')) + "…"
}

// keep adds entries, the newest first, that have no place in their own list
// any more.
func (s *state) keep(entries ...protocol.TaildropEntry) {
	s.Past = append(entries, s.Past...)
	newestFirst(s.Past)
	// There are never more than maxHistory together with the two lists.
	room := maxHistory - len(s.Received)
	for n := range s.Sends {
		if !s.Sends[n].active() {
			room--
		}
	}
	s.Past = s.Past[:min(len(s.Past), max(room, 0))]
}

// newestFirst keeps the order of entries with the same time. Those without one
// are older than all others.
func newestFirst(entries []protocol.TaildropEntry) {
	slices.SortStableFunc(entries, func(a, b protocol.TaildropEntry) int { return cmp.Compare(b.At, a.At) })
}

// History is a copy, the newest first. What goes on is not in it.
func (b *Box) History() protocol.TaildropHistory {
	b.mu.Lock()
	defer b.mu.Unlock()
	h := protocol.TaildropHistory{Entries: []protocol.TaildropEntry{}, Limit: maxHistory}
	if b.broken != nil {
		h.Problem = b.broken.Error()
		return h
	}
	for n := len(b.st.Sends) - 1; n >= 0; n-- {
		if s := &b.st.Sends[n]; !s.active() {
			h.Entries = append(h.Entries, s.entry())
		}
	}
	for _, f := range b.st.Received {
		h.Entries = append(h.Entries, receivedEntry(f))
	}
	h.Entries = append(h.Entries, b.st.Past...)
	newestFirst(h.Entries)
	h.Entries = h.Entries[:min(len(h.Entries), maxHistory)]
	return h
}
