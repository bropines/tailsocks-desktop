package managed

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/integ"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func (r *rig) notices() (ops []string) {
	for _, n := range r.m.View().Notices {
		ops = append(ops, n.Op)
	}
	return ops
}

// Whatever a paired device repeats, the user still sees who was paired. Each
// device has one entry of each kind, which counts and is news again.
func TestRepeatedIsOneEntry(t *testing.T) {
	integ.Need(t)
	r, token := changing(t)
	other := r.pair(tablet)
	r.m.asks, r.m.relays = newLimiter(1e6, 1e6), newLimiter(1e6, 1e6)
	identify := func(from, token string) {
		t.Helper()
		r.want("identify", r.call(from, "POST", "/v1/identify", token, "{}"), 200, "")
	}
	for range maxEvents + 5 {
		identify(phone, token)
		r.want("the relays", r.call(phone, "POST", "/v1/actions", token, `{"action":"reconnect_relays"}`), 200, "")
	}
	identify(tablet, other)
	r.clock.advance(60e9)
	identify(phone, token)
	want := []string{protocol.ManagedIdentify, protocol.ManagedIdentify, protocol.ManagedAction, protocol.ManagedPaired, protocol.ManagedPaired}
	if got := r.notices(); !slices.Equal(got, want) {
		t.Errorf("the notices: %q", got)
	}
	if events := r.m.Page("").Events; len(events) != len(want) {
		t.Errorf("the journal: %q", r.ops())
	}
	n := r.m.View().Notices
	if n[0].Node != "nPHONE" || n[0].Count != maxEvents+6 || n[0].Time != r.clock.Now().Unix() || n[0].ID != r.m.store.data.Last ||
		n[1].Node != "nTABLET" || n[1].Count != 0 || n[2].Count != maxEvents+5 {
		t.Errorf("the entries: %+v", n[:3])
	}
	// After it was seen it is news again, with a new number. What has been
	// repeated since the page was drawn was not seen.
	if err := r.m.Seen(n[0].ID, []int64{n[0].ID, n[1].ID}); err != nil {
		t.Fatal(err)
	}
	if got := r.notices(); !slices.Equal(got, want[2:]) {
		t.Errorf("after two were seen: %q", got)
	}
	identify(phone, token)
	r.restart()
	if got := r.m.View().Notices; got[0].ID <= n[0].ID || got[0].Count != maxEvents+7 {
		t.Errorf("news again: %+v", got[0])
	}
	if err := r.m.Seen(n[0].ID, []int64{n[0].ID}); err != nil || r.notices()[0] != protocol.ManagedIdentify {
		t.Errorf("the one from before: %v, %q", err, r.notices())
	}
}

// "I have seen this" is only about what was shown. The others come after it,
// and what is important comes first and is not forgotten before it was seen.
func TestSeenIsOnlyWhatWasShown(t *testing.T) {
	r := newRig(t)
	add := func(op string, count int) (first int64) {
		r.m.mu.Lock()
		defer r.m.mu.Unlock()
		first = r.m.store.data.Last + 1
		for range count {
			r.m.store.add(protocol.ManagedEvent{Op: op, Node: "nPHONE"})
		}
		return first
	}
	ids := func(all []protocol.ManagedEvent) (out []int64) {
		for _, e := range all {
			out = append(out, e.ID)
		}
		return out
	}
	settings := add(protocol.ManagedSetting, 2)
	paired := add(protocol.ManagedPaired, 1)
	later := add(protocol.ManagedSetting, 10)
	shown := r.m.View().Notices
	if got := ids(shown); len(got) != maxNotices || !slices.Contains(got, paired) || got[0] != later+9 || !slices.IsSortedFunc(got, func(a, b int64) int { return int(b - a) }) {
		t.Fatalf("the first ones: %v", got)
	}
	if err := r.m.Seen(shown[0].ID, ids(shown)); err != nil {
		t.Fatal(err)
	}
	r.restart()
	want := []int64{later + 2, later + 1, later, settings + 1, settings}
	if got := ids(r.m.View().Notices); !slices.Equal(got, want) {
		t.Errorf("the ones that were not shown: %v, not %v", got, want)
	}
	// An older app says only the highest one that it has shown.
	if err := r.m.Seen(later, nil); err != nil {
		t.Fatal(err)
	}
	if got := ids(r.m.View().Notices); !slices.Equal(got, want[:2]) {
		t.Errorf("after an older app: %v", got)
	}
	if err := r.m.Seen(later+2, want[:2]); err != nil || len(r.m.View().Notices) > 0 {
		t.Errorf("all of them: %v, %+v", err, r.m.View().Notices)
	}
	if d := r.m.store.data; d.Seen != d.Last || len(d.SeenToo) > 0 {
		t.Errorf("it does not get shorter: %+v", d.SeenToo)
	}

	// A device fills the journal with its changes.
	seen := add(protocol.ManagedPaired, 1)
	if err := r.m.Seen(seen, []int64{seen}); err != nil {
		t.Fatal(err)
	}
	failed := add(protocol.ManagedNotReverted, 1)
	last := add(protocol.ManagedSetting, 2*maxEvents) + 2*maxEvents - 1
	if got := ids(r.m.View().Notices); len(got) != maxNotices || got[0] != last || got[maxNotices-1] != failed {
		t.Errorf("the important one: %v", got)
	}
	events := ids(r.m.Page("").Events)
	if len(events) != maxEvents || events[0] != last || !slices.Contains(events, failed) || slices.Contains(events, seen) {
		t.Errorf("the journal: %v", events)
	}
	add(protocol.ManagedPaired, 2*maxEvents)
	add(protocol.ManagedSetting, 1)
	if events := r.m.Page("").Events; len(events) != maxEvents || events[0].Op != protocol.ManagedSetting {
		t.Errorf("the last one is not there: %d, %+v", len(events), events[0])
	}
}

// A device confirms an exit node, and then changes it back and forth as often
// as it likes. The user still sees what it has confirmed last, with its value,
// and what other devices have done.
func TestConfirmedIsNotPushedOut(t *testing.T) {
	integ.Need(t)
	r, token := changing(t)
	other := r.pair(tablet)
	r.want("another device", r.set(tablet, other, KeyOfferExit, "false"), 200, "")
	id, _, _ := r.guard(r.choose(phone, token, "nA"))
	r.clock.advance(settleTime)
	r.want("the first one", r.confirm(phone, token, id), 200, "")
	id, _, _ = r.guard(r.choose(phone, token, "nB"))
	r.clock.advance(settleTime)
	r.want("the last one", r.confirm(phone, token, id), 200, "")
	var first, last int64
	for _, e := range r.m.Page("").Events {
		switch e.Op + " " + e.Detail {
		case "confirmed exit_node=berlin":
			first = e.ID
		case "confirmed exit_node=oslo":
			last = e.ID
		}
	}
	if first == 0 || last == 0 {
		t.Fatalf("the values: %q", r.ops())
	}
	for range maxEvents {
		r.want("A", r.choose(phone, token, "nA"), 200, "")
		r.want("B", r.choose(phone, token, "nB"), 200, "")
	}
	r.restart()
	has := func(all []protocol.ManagedEvent, id int64) bool {
		return slices.ContainsFunc(all, func(e protocol.ManagedEvent) bool { return e.ID == id })
	}
	events := r.m.Page("").Events
	if !has(r.m.View().Notices, last) || !has(events, last) || has(events, first) || len(events) != maxEvents {
		t.Errorf("what it has confirmed: %+v", r.m.View().Notices)
	}
	if !r.logged("setting advertise_exit_node=false") {
		t.Errorf("what the other device has done is gone: %q", r.ops())
	}
	// Once it was seen, it is like any other.
	if err := r.m.Seen(last, []int64{last}); err != nil || has(r.m.View().Notices, last) {
		t.Errorf("it was seen: %v", err)
	}
	for range maxEvents {
		r.want("A", r.choose(phone, token, "nA"), 200, "")
		r.want("B", r.choose(phone, token, "nB"), 200, "")
	}
	if has(r.m.Page("").Events, last) {
		t.Error("it was seen, but never goes")
	}
}

// For each device and setting it is one. In a full journal, a new device still
// has some of its own.
func TestJournalHasPlaceForAll(t *testing.T) {
	r := newRig(t)
	r.m.mu.Lock()
	s := r.m.store
	add := func(node, op, detail string) int64 {
		s.add(protocol.ManagedEvent{Node: node, Op: op, Detail: detail})
		return s.data.Last
	}
	kept := []int64{
		add("nA", protocol.ManagedConfirmed, "accept_dns=false"), add("nA", protocol.ManagedConfirmed, "exit_node=x"),
		add("nB", protocol.ManagedConfirmed, "exit_node=a=b: c"),
	}
	for range 2 * maxEvents {
		add("nA", protocol.ManagedSetting, "accept_dns=true")
	}
	for range ownEvents + 5 {
		add("nNEW", protocol.ManagedSetting, "accept_dns=true")
	}
	count := map[string]int{}
	for _, e := range s.data.Events {
		count[e.Node+" "+e.Op]++
	}
	for _, id := range kept {
		if !slices.ContainsFunc(s.data.Events, func(e protocol.ManagedEvent) bool { return e.ID == id }) {
			t.Errorf("the confirmed change %d is gone", id)
		}
	}
	if got := count["nNEW setting"]; got != ownEvents || count["nA setting"] < maxEvents/2 {
		t.Errorf("the events: %v", count)
	}
	r.m.mu.Unlock()
	for _, id := range kept {
		if !slices.ContainsFunc(r.m.View().Notices, func(e protocol.ManagedEvent) bool { return e.ID == id }) {
			t.Errorf("the confirmed change %d is not shown", id)
		}
	}
}

// What is given must really be on the disk, also while a removal is owed: to
// empty or delete the file does the removal, but saves no pairing and no
// right.
func TestGrantNeedsAWholeFile(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("NOT CHECKED: this needs rights that count")
	}
	owed := func(t *testing.T) *rig {
		t.Helper()
		r := newRig(t)
		r.pair(friend)
		lock(t, r, 0o400, 0o500)
		if err := r.m.Remove("nFRIEND"); err == nil || !r.m.store.owed {
			t.Fatalf("the control: nothing is owed: %v", err)
		}
		return r
	}
	grants := map[string]func(r *rig) error{
		"a pairing": func(r *rig) error {
			code := r.showCode().Code
			a := r.call(phone, "POST", "/v1/pair", "", pairBody(code))
			if a.is(200, "") {
				return nil
			}
			if !a.is(500, "unavailable") || a.body["token"] != nil || r.m.View().Paired != 0 || r.logged("paired") && len(r.m.View().Notices) > 1 {
				r.t.Errorf("not given: %d %s, %+v", a.status, a.raw, r.m.View())
			}
			return errors.New(a.raw)
		},
		"a right": func(r *rig) error {
			err := r.m.Agree(r.m.Page("").Offers.Same)
			if now := r.m.Page("").Rights; err != nil && len(now.Owner) != len(firstRights) {
				r.t.Errorf("not saved, but given: %q", now.Owner)
			}
			return err
		},
		"full control": func(r *rig) error {
			err := r.m.SetFull(true, r.m.Page("").Offers.Full)
			if err != nil && r.m.View().Full {
				r.t.Error("not saved, but given")
			}
			return err
		},
	}
	for name, grant := range grants {
		t.Run(name, func(t *testing.T) {
			// A file that is gone has nothing that was removed, so nothing is
			// owed any more. But it has nothing that is given either.
			r := owed(t)
			gone := filepath.Join(r.dir, "gone", "managed.json")
			r.m.mu.Lock()
			path := r.m.store.path
			r.m.store.path = gone
			r.m.mu.Unlock()
			if err := grant(r); err == nil {
				t.Error("it was given without a file")
			}
			if r.m.View().Unsaved == "" {
				t.Error("it does not say so")
			}
			// CONTROL: with the file it is given, and it is there.
			r.m.mu.Lock()
			r.m.store.path = path
			r.m.mu.Unlock()
			lock(t, r, 0o600, 0o700)
			if err := grant(r); err != nil {
				t.Errorf("the control: %v", err)
			}
			b, err := os.ReadFile(path)
			has := strings.Contains(string(b), `"nPHONE"`)
			if name != "a pairing" {
				has = strings.Contains(string(b), `"settings.accept_dns"`)
			}
			if err != nil || !has || strings.Contains(string(b), `"nodeId": "nFRIEND"`) {
				t.Errorf("the control: %v, %s", err, b)
			}
			// It can also be written over: then everything is there too.
			r.m.mu.Lock()
			r.m.store.owed = true
			r.m.mu.Unlock()
			lock(t, r, 0o600, 0o500)
			if err := r.m.save(false); err != nil || r.m.store.unsaved || r.m.store.owed {
				t.Errorf("written over: %v", err)
			}
			lock(t, r, 0o600, 0o700)
		})
	}
}

// If writing it over fails in the middle, the file can have what was not
// given. So it is owed to remove that again.
func TestGrantHalfWritten(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("NOT CHECKED: this needs rights that count")
	}
	// No file can be made next to this one. It can be written over, but fsync
	// says that it is not on a disk.
	s := &store{path: os.DevNull, clock: &fakeClock{}, owed: true}
	if err := s.save(false); err == nil || !s.owed || !s.unsaved {
		t.Errorf("a grant: %v, owed %v", err, s.owed)
	}
	if err := s.save(true); err != nil || s.owed || !s.unsaved {
		t.Errorf("the control, a removal: %v, owed %v", err, s.owed)
	}
}

func lock(t *testing.T, r *rig, file, dir os.FileMode) {
	t.Helper()
	if err := errors.Join(os.Chmod(r.dir, 0o700), os.Chmod(r.path(), file), os.Chmod(r.dir, dir)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(r.dir, 0o700) })
}
