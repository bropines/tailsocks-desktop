package wfpblock

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// platform is Windows' filtering platform. It also holds objects of other
// programs, which the block must never see or touch.
type platform struct {
	provider, sublayer bool
	filters            map[string]Filter // ours, by ID
	foreign            map[string]bool   // other programs' filters
	oldVersion         []string          // IDs of our provider that this version does not make

	log      []string
	failAdd  string // a part of the name of a filter that cannot be added
	failDel  string // an ID that cannot be deleted
	enumErr  error
	readErr  error
	openErr  error
	opened   int
	unclosed int
}

func newWindows() *platform {
	return &platform{filters: map[string]Filter{}, foreign: map[string]bool{"{11111111-0000-0000-0000-000000000001}": true, "{11111111-0000-0000-0000-000000000002}": true}}
}

func (w *platform) block(path string) *Block {
	open := func() (Engine, error) {
		if w.openErr != nil {
			return nil, w.openErr
		}
		w.opened++
		w.unclosed++
		return w, nil
	}
	return &Block{
		Tailscaled: path,
		Open:       open,
		OpenReader: func() (Reader, error) { return open() },
		Logf:       func(f string, a ...any) { w.log = append(w.log, "log: "+fmt.Sprintf(f, a...)) },
	}
}

func (w *platform) Close() error               { w.unclosed--; return nil }
func (w *platform) HasProvider() (bool, error) { return w.provider, w.readErr }
func (w *platform) HasSublayer() (bool, error) { return w.sublayer, w.readErr }
func (w *platform) HasFilter(id string) (bool, error) {
	_, ok := w.filters[id]
	return ok || slices.Contains(w.oldVersion, id), w.readErr
}

func (w *platform) AddProvider() error {
	if w.provider {
		return errors.New("the provider exists")
	}
	w.provider = true
	return nil
}

func (w *platform) AddSublayer() error {
	if !w.provider || w.sublayer {
		return errors.New("no provider, or the sublayer exists")
	}
	w.sublayer = true
	return nil
}

func (w *platform) AddFilter(f Filter) error {
	if _, dup := w.filters[f.ID]; dup || !w.sublayer {
		return fmt.Errorf("the filter %s exists, or there is no sublayer", f.ID)
	}
	if w.failAdd != "" && strings.Contains(f.Name, w.failAdd) {
		return errors.New("Windows says no")
	}
	w.filters[f.ID] = f
	w.log = append(w.log, "add "+strings.TrimPrefix(f.Name, "TailSocks kill switch: "))
	return nil
}

func (w *platform) DeleteFilter(id string) error {
	if w.foreign[id] {
		panic("the block deleted another program's filter")
	}
	if id == w.failDel {
		return errors.New("Windows says no")
	}
	if f, ok := w.filters[id]; ok {
		w.log = append(w.log, "delete "+strings.TrimPrefix(f.Name, "TailSocks kill switch: "))
	}
	delete(w.filters, id)
	w.oldVersion = slices.DeleteFunc(w.oldVersion, func(o string) bool { return o == id })
	return nil
}

func (w *platform) inUse() bool { return len(w.filters)+len(w.oldVersion) > 0 }

func (w *platform) DeleteSublayer() error {
	if w.inUse() {
		return errors.New("the sublayer is in use")
	}
	w.sublayer = false
	return nil
}

func (w *platform) DeleteProvider() error {
	if w.inUse() || w.sublayer {
		return errors.New("the provider is in use")
	}
	w.provider = false
	return nil
}

func (w *platform) OwnFilters() ([]string, error) {
	if w.enumErr != nil {
		return nil, w.enumErr
	}
	all := slices.Clone(w.oldVersion)
	for id := range w.filters {
		all = append(all, id)
	}
	return all, nil
}

func (w *platform) took() []string {
	l := w.log
	w.log = nil
	return l
}

func state(t *testing.T, b *Block) State {
	t.Helper()
	s, err := b.State()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func check(t *testing.T, w *platform) {
	t.Helper()
	if len(w.foreign) != 2 {
		t.Error("another program's filters changed")
	}
	if w.unclosed != 0 {
		t.Errorf("%d sessions were left open", w.unclosed)
	}
}

func TestInstallAndRemove(t *testing.T) {
	w := newWindows()
	b := w.block(ours)
	if s := state(t, b); !s.Off() || s.On() || s.String() != "off" {
		t.Fatalf("before: %v", s)
	}
	if err := b.Install(); err != nil {
		t.Fatal(err)
	}
	if s := state(t, b); !s.On() || s.Off() || s.Tunnel || s.Present != 2+len(Base(ours)) {
		t.Fatalf("installed: %+v", s)
	}
	// Every filter that blocks comes after every one that permits.
	firstBlock := -1
	for i, l := range w.took() {
		blocks := strings.HasSuffix(l, "/block") || strings.HasSuffix(l, "/dns")
		if blocks && firstBlock < 0 {
			firstBlock = i
		}
		if !blocks && firstBlock >= 0 {
			t.Fatalf("%q was added after a block", l)
		}
	}
	if firstBlock < 0 {
		t.Fatal("no block was added")
	}
	// Again: nothing but tailscaled's own filters is made anew.
	if err := b.Install(); err != nil {
		t.Fatal(err)
	}
	if l := w.took(); len(l) != 8 || !strings.HasSuffix(l[0], "/tailscaled") {
		t.Errorf("the second Install did: %q", l)
	}
	if err := b.Remove(); err != nil {
		t.Fatal(err)
	}
	if s := state(t, b); !s.Off() || w.provider || w.sublayer || w.inUse() {
		t.Fatalf("removed: %+v, %+v", s, w)
	}
	// The filters that block go first: four for DNS, then the twelve blocks.
	if l := w.took(); !strings.HasSuffix(l[3], "/dns") || !strings.HasSuffix(l[4], "/block") || !strings.HasSuffix(l[15], "/block") || !strings.HasSuffix(l[16], "/tailscaled") {
		t.Errorf("Remove did: %q", l)
	}
	if err := b.Remove(); err != nil { // nothing is there
		t.Fatal(err)
	}
	check(t, w)
}

func TestInstallFails(t *testing.T) {
	// A permit fails: nothing blocks yet.
	w := newWindows()
	b := w.block(ours)
	w.failAdd = "persistent/accept-v6/nd-137"
	if err := b.Install(); err == nil || !strings.Contains(err.Error(), "nd-137") {
		t.Fatalf("err = %v", err)
	}
	for _, f := range w.filters {
		if !f.Permit {
			t.Fatalf("%q is there though a permit is missing", f.Name)
		}
	}
	if s := state(t, b); s.On() || s.Off() {
		t.Fatalf("half installed: %v", s)
	}
	// A block fails: it is neither on nor off, and says what is missing.
	w = newWindows()
	b = w.block(ours)
	w.failAdd = "boot/forward-v6/block"
	if err := b.Install(); err == nil {
		t.Fatal("no error")
	}
	s := state(t, b)
	if s.On() || s.Off() || len(s.Missing) != 1 || !strings.Contains(s.String(), "boot/forward-v6/block") {
		t.Fatalf("state %v", s)
	}
	// The next try finishes it, and a Remove after a failure cleans up.
	w.failAdd = ""
	if err := b.Install(); err != nil || !state(t, b).On() {
		t.Fatalf("second try: %v", err)
	}
	w.failAdd = "tailscaled"
	if err := b.Install(); err == nil {
		t.Fatal("no error")
	}
	if err := b.Remove(); err != nil || !state(t, b).Off() || w.provider {
		t.Fatalf("Remove: %v", err)
	}
	w.openErr = errors.New("access is denied")
	if err := b.Install(); err == nil || !strings.Contains(err.Error(), "access is denied") {
		t.Fatalf("err = %v", err)
	}
	if _, err := b.State(); err == nil {
		t.Fatal("State without access: no error")
	}
	if err := (&Block{}).Install(); err == nil {
		t.Fatal("Install without a path: no error")
	}
	check(t, w)
}

// Another program, or a user with a firewall tool, deletes filters of ours.
func TestRemovalIsNoticed(t *testing.T) {
	w := newWindows()
	b := w.block(ours)
	if err := b.Install(); err != nil {
		t.Fatal(err)
	}
	var gone []string
	for _, f := range Base(ours) {
		if !f.Permit && f.Life == Persistent && !f.Layer.V6() {
			delete(w.filters, f.ID)
			gone = append(gone, f.Name)
		}
	}
	s := state(t, b)
	if s.On() || s.Off() || !slices.Equal(s.Missing, gone) || !strings.Contains(s.String(), "damaged: 5 of") {
		t.Fatalf("state %v, missing %q", s, s.Missing)
	}
	w.took()
	if err := b.Install(); err != nil || !state(t, b).On() {
		t.Fatal(err)
	}
	if l := w.took(); len(l) != 8+5 {
		t.Errorf("the repair did: %q", l)
	}
	// All of it, as `netsh wfp` could do.
	w.filters, w.sublayer, w.provider = map[string]Filter{}, false, false
	if s := state(t, b); !s.Off() {
		t.Fatalf("state %v", s)
	}
	w.readErr = errors.New("the filtering service does not answer")
	if _, err := b.State(); err == nil {
		t.Fatal("no error")
	}
	check(t, w)
}

func TestNewPath(t *testing.T) {
	w := newWindows()
	if err := w.block(ours).Install(); err != nil {
		t.Fatal(err)
	}
	const moved = `C:\Program Files\TailSocks\2.0\tailscaled.exe`
	if err := w.block(moved).Install(); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, f := range w.filters {
		for _, c := range f.Conds {
			if c.Field == App {
				n++
				if c.Path != moved {
					t.Errorf("%q still permits %s", f.Name, c.Path)
				}
			}
		}
	}
	if n != 4 {
		t.Errorf("%d filters name a program, want 4", n)
	}
	check(t, w)
}

func TestOtherVersions(t *testing.T) {
	old := []string{"{22222222-0000-0000-0000-000000000001}", "{22222222-0000-0000-0000-000000000002}"}
	w := newWindows()
	b := w.block(ours)
	w.oldVersion = slices.Clone(old)
	if err := b.Install(); err != nil || len(w.oldVersion) != 0 {
		t.Fatalf("Install: %v, left %q", err, w.oldVersion)
	}
	w.oldVersion = slices.Clone(old)
	if err := b.Remove(); err != nil || w.inUse() || w.provider {
		t.Fatalf("Remove: %v", err)
	}
	// They cannot be listed: Install says so in the log, and Remove fails
	// with the reason, because Windows keeps a sublayer that is in use.
	w.oldVersion, w.enumErr = slices.Clone(old), errors.New("the list cannot be read")
	if err := b.Install(); err != nil || !strings.Contains(strings.Join(w.took(), "\n"), "log: the block is set up, but") {
		t.Fatalf("Install: %v", err)
	}
	err := b.Remove()
	if err == nil || !strings.Contains(err.Error(), "the sublayer "+SublayerID) || !strings.Contains(err.Error(), "in use") {
		t.Fatalf("Remove: %v", err)
	}
	if len(w.filters) != 0 {
		t.Error("Remove left filters of this version")
	}
	check(t, w)
}

func TestRemoveGoesOn(t *testing.T) {
	w := newWindows()
	b := w.block(ours)
	if err := b.Install(); err != nil {
		t.Fatal(err)
	}
	if _, err := b.SetTunnel(tunLUID); err != nil {
		t.Fatal(err)
	}
	stuck := Base(ours)[0] // a permit, which Remove gets to late
	w.failDel = stuck.ID
	err := b.Remove()
	if err == nil || !strings.Contains(err.Error(), stuck.ID) {
		t.Fatalf("err = %v", err)
	}
	if len(w.filters) != 1 {
		t.Errorf("%d filters are left, want only the stuck one", len(w.filters))
	}
	if s := state(t, b); s.On() || s.Off() {
		t.Fatalf("state %v", s)
	}
	w.failDel = ""
	if err := b.Remove(); err != nil || !state(t, b).Off() {
		t.Fatal(err)
	}
	check(t, w)
}

func TestTunnel(t *testing.T) {
	w := newWindows()
	b := w.block(ours)
	if _, err := b.SetTunnel(tunLUID); err == nil {
		t.Fatal("the tunnel was opened without the block")
	}
	if err := b.Install(); err != nil {
		t.Fatal(err)
	}
	luids := func() (found []uint64) {
		for _, f := range w.filters {
			for _, c := range f.Conds {
				if (c.Field == Interface || c.Field == OutInterface || c.Field == NotNextHop) && !slices.Contains(found, c.LUID) {
					found = append(found, c.LUID)
				}
			}
		}
		return found
	}
	if warn, err := b.SetTunnel(tunLUID); err != nil || warn != "" {
		t.Fatal(warn, err)
	}
	if s := state(t, b); !s.Tunnel || !s.On() || !slices.Equal(luids(), []uint64{tunLUID}) || s.TunnelMissing != nil || s.ForwardMissing != nil {
		t.Fatalf("state %+v, numbers %v", s, luids())
	}
	// Another program deletes one filter for VMs (PC run 3c): it is named.
	for id, f := range w.filters {
		if f.Name == "TailSocks kill switch: tunnel/forward-v4/to-tunnel" {
			delete(w.filters, id)
		}
	}
	if s := state(t, b); !s.Tunnel || !slices.Equal(s.ForwardMissing, []string{"TailSocks kill switch: tunnel/forward-v4/to-tunnel"}) || s.TunnelMissing != nil {
		t.Fatalf("after a filter for VMs was deleted: %+v", s)
	}
	if _, err := b.SetTunnel(tunLUID); err != nil || state(t, b).ForwardMissing != nil {
		t.Fatalf("SetTunnel did not restore it: %v", err)
	}
	// tailscaled started again: the old number must be gone.
	if _, err := b.SetTunnel(otherVPN); err != nil || !slices.Equal(luids(), []uint64{otherVPN}) {
		t.Fatalf("%v, numbers %v", err, luids())
	}
	// Install does not close the tunnel of a running tailscaled.
	if err := b.Install(); err != nil || !state(t, b).Tunnel {
		t.Fatal(err)
	}
	if _, err := b.SetTunnel(0); err != nil || len(luids()) != 0 {
		t.Fatalf("%v, numbers %v", err, luids())
	}
	if s := state(t, b); s.Tunnel || !s.On() || len(s.TunnelMissing) != 6 || len(s.ForwardMissing) != 4 {
		t.Fatalf("state %+v", s)
	}
	// Passing on cannot be opened: programs still work, and it is said.
	w.failAdd = "forward"
	warn, err := b.SetTunnel(tunLUID)
	if err != nil || !strings.Contains(warn, "VMs and containers") || !state(t, b).Tunnel {
		t.Fatalf("warning %q, err %v", warn, err)
	}
	// Without the filter that keeps tailscaled's connections inside, the
	// tunnel is not opened at all.
	w.failAdd = "tunnel/connect-v6/stray"
	if _, err := b.SetTunnel(tunLUID); err == nil || state(t, b).Tunnel {
		t.Fatalf("the tunnel was opened without it: %v", err)
	}
	for _, f := range w.filters {
		if f.Life == UntilRestart && f.Permit {
			t.Errorf("%q was added before it", f.Name)
		}
	}
	w.failAdd = "tunnel/accept-v6/tunnel"
	if _, err := b.SetTunnel(tunLUID); err == nil {
		t.Fatal("no error")
	}
	if s := state(t, b); s.Tunnel || s.Off() {
		t.Fatalf("state %+v", s)
	}
	// A Remove takes a half-open tunnel away too.
	w.failAdd = ""
	if err := b.Remove(); err != nil || !state(t, b).Off() || w.inUse() {
		t.Fatal(err)
	}
	check(t, w)
}
