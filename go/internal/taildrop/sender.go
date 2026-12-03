package taildrop

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"tailscale.com/ipn"
)

// Who has sent a file.
//
// tailscaled first gives a file its final name, and later, in a message of its
// own, says which transfer that was. Any other message makes us look for
// files, so a file may be saved before, and then it gets its sender later.
// The message has only the name in the private folder, and that name is free
// again as soon as a file is saved. Also, tailscaled drops messages if there
// are too many, and throws a file away if one with the same name and content
// is still there: then two messages are about one file.
//
// So each file that is or was in the private folder is remembered. The file of
// a message is one of those that were there when it came and that were not
// deleted before its transfer began (both times are of this computer's clock).
// Only if just one is possible, it gets that sender. Otherwise the sender
// stays unknown. One case cannot be seen: a device sends the same file twice,
// tailscaled throws one away, and in that moment a third file with that name
// comes from another device, whose own message is lost.

// maxArrivals is how many files are remembered.
const maxArrivals = 1000

// arrival is a file that is or was in the private folder.
type arrival struct {
	name string
	info fs.FileInfo
	id   string    // of its last move
	gone time.Time // when it was deleted, or zero
	// The sender's node ID and name, if they are certain.
	node, from string
	unsure     bool // nothing can make it certain any more
}

// told is a message that a transfer is done, and the files it can be about.
type told struct {
	name, node, from string
	files            []*arrival
}

// senders is guarded by the box's mu.
type senders struct {
	// since is when we began to remember. Files of older transfers may have
	// come before, unless we have seen the transfer go on.
	since    time.Time
	pruned   bool
	arrivals []*arrival
	seen     map[string]time.Time // when the transfers of all messages began
	went     map[string]bool      // those that we have seen go on, until their message
	open     []told               // about more than one file
}

// remember begins with what is there. Nobody says any more who sent that.
func (b *Box) remember() {
	b.senders = senders{since: time.Now(), seen: map[string]time.Time{}, went: map[string]bool{}}
	entries, _ := os.ReadDir(Incoming(b.cfg.Dir)) // without a folder there are none
	for _, e := range entries {
		if a := b.here(e.Name()); a != nil {
			a.unsure = true
		}
	}
}

// here returns the file that now has this name in the private folder, or nil.
// It needs mu.
func (b *Box) here(name string) *arrival {
	info, err := os.Lstat(filepath.Join(Incoming(b.cfg.Dir), name))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		info = nil
	}
	for _, a := range b.senders.arrivals {
		if a.name != name || !a.gone.IsZero() {
			continue
		}
		if info != nil && os.SameFile(a.info, info) && a.info.Size() == info.Size() && a.info.ModTime().Equal(info.ModTime()) {
			return a
		}
		a.gone = time.Now() // somebody else has deleted it
	}
	if info == nil || !info.Mode().IsRegular() {
		return nil
	}
	a := &arrival{name: name, info: info}
	s := &b.senders
	s.arrivals = append(s.arrivals, a)
	if len(s.arrivals) > maxArrivals {
		if n := slices.IndexFunc(s.arrivals, func(a *arrival) bool { return !a.gone.IsZero() }); n >= 0 {
			if old := s.arrivals[n].gone; old.After(s.since) {
				s.since = old
			}
			s.arrivals, s.pruned, s.open = slices.Delete(s.arrivals, n, n+1), true, nil
			for key, started := range s.seen {
				if started.Before(s.since) {
					delete(s.seen, key)
				}
			}
		}
	}
	return a
}

// moves connects a file in the private folder with its move, and returns its
// sender's name, if it is known by now.
func (b *Box) moves(source, id string) string {
	if filepath.Dir(source) != Incoming(b.cfg.Dir) {
		return ""
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	a := b.here(filepath.Base(source))
	if a == nil {
		return ""
	}
	a.id = id
	return a.from
}

// from is the sender's name for a move. It may have changed since the move
// began. It needs mu.
func (b *Box) from(m move) string {
	for _, a := range b.senders.arrivals {
		if a.id == m.ID {
			return a.from
		}
	}
	return m.From // of an earlier tailsocksd
}

// removeSource deletes a file that was saved. With the lock nothing else can
// get its name before this is remembered.
func (b *Box) removeSource(source string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.sealed {
		return errSealed
	}
	var a *arrival
	if filepath.Dir(source) == Incoming(b.cfg.Dir) {
		a = b.here(filepath.Base(source))
	}
	err := os.Remove(source)
	if a != nil && (err == nil || errors.Is(err, fs.ErrNotExist)) {
		a.gone = time.Now()
	}
	return err
}

// tell takes the message that a transfer is done, and returns whether the
// sender of any file has changed. It needs mu.
func (b *Box) tell(f ipn.PartialFile, key, node, from string) bool {
	s := &b.senders
	if _, ok := s.seen[key]; ok || node == "" || f.FinalPath == "" {
		return false // it is in several messages, and first without its name
	}
	s.seen[key] = f.Started
	went := s.went[key]
	delete(s.went, key)
	// Windows' clock has steps of up to 16 ms, so equal times do not say which
	// was first. Below they leave the file in doubt too.
	if !f.Started.After(s.since) && (!went || s.pruned) {
		return false
	}
	m := told{name: filepath.Base(f.FinalPath), node: node, from: from}
	b.here(m.name)
	for _, a := range s.arrivals {
		before := !a.gone.IsZero() && a.gone.Before(f.Started)
		// Another transfer of the same device made that one.
		other := a.node == node
		if a.name == m.name && !before && !other && a.info.Size() >= f.Received {
			m.files = append(m.files, a)
		}
	}
	s.open = append(s.open, m)
	return s.settle()
}

// settle gives files their senders as far as they are certain.
func (s *senders) settle() (changed bool) {
	for again := true; again; {
		again = false
		for n, m := range s.open {
			files := slices.DeleteFunc(slices.Clone(m.files), func(a *arrival) bool { return a.node == m.node })
			doubt := slices.ContainsFunc(files, func(a *arrival) bool { return a.unsure || a.node != "" })
			switch {
			case doubt:
				for _, a := range files {
					// With only one, two devices have sent the same file.
					if a.node == "" || len(files) == 1 {
						changed = changed || a.node != ""
						a.node, a.from, a.unsure = "", "", true
					}
				}
			case len(files) == 1:
				files[0].node, files[0].from, changed = m.node, m.from, true
			case len(files) > 1:
				continue
			}
			s.open, again = slices.Delete(s.open, n, n+1), true
			break
		}
	}
	// As many messages as files, and all from one device.
	for _, first := range s.open {
		var files []*arrival
		count, one := 0, true
		for _, m := range s.open {
			if m.name != first.name {
				continue
			}
			count++
			one = one && m.node == first.node
			for _, a := range m.files {
				if a.node != m.node && !slices.Contains(files, a) {
					files = append(files, a)
				}
			}
		}
		if one && count == len(files) {
			for _, a := range files {
				a.node, a.from = first.node, first.from
			}
			s.open = slices.DeleteFunc(s.open, func(m told) bool { return m.name == first.name })
			return true
		}
	}
	return changed
}

// updateSenders writes the senders into what was saved before they were known.
func (b *Box) updateSenders() {
	err := b.change(func(st *state) {
		for _, a := range b.senders.arrivals {
			if a.id == "" {
				continue
			}
			for n := range st.Received {
				if st.Received[n].ID == a.id {
					st.Received[n].From = a.from
				}
			}
			for n := range st.Past {
				if st.Past[n].ID == a.id {
					st.Past[n].Device = limited(a.from, maxHistoryName)
				}
			}
			for n := range st.Moves {
				if st.Moves[n].ID == a.id {
					st.Moves[n].From = a.from
				}
			}
		}
	})
	if err != nil {
		b.cfg.Logf("%v", err)
	}
	b.cfg.Changed()
}
