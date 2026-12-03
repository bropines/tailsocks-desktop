package wfpblock

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Reader looks at our objects in the Windows Filtering Platform and changes
// nothing. An error means that it is not known.
type Reader interface {
	HasProvider() (bool, error)
	HasSublayer() (bool, error)
	HasFilter(id string) (bool, error)
	Close() error
}

// Engine also changes them. It can only name our provider, our sublayer and
// filters by their IDs, so it cannot touch what another program made.
type Engine interface {
	Reader
	// The three Add calls fail if the object exists.
	AddProvider() error
	AddSublayer() error
	AddFilter(Filter) error
	// The three Delete calls do nothing if the object does not exist.
	DeleteFilter(id string) error
	DeleteSublayer() error
	DeleteProvider() error
	// OwnFilters returns the IDs of all filters of our provider, also of
	// those that this version does not make.
	OwnFilters() ([]string, error)
}

// Block sets up and takes away the block. Its methods may be repeated, but
// not run at the same time. Only OpenLookup keeps anything open.
type Block struct {
	// Tailscaled is the full path of the only program that the block lets
	// out. Whoever can replace that file gets around the block, so the
	// caller must have checked its folders.
	Tailscaled string
	Open       func() (Engine, error)
	OpenReader func() (Reader, error)
	Logf       func(format string, a ...any)
	// OpenSession is for OpenLookup alone, see lookup.go.
	OpenSession func() (Session, error)

	lookup Session // the open one, or nil
}

func (b *Block) with(do func(Engine) error) error {
	e, err := b.Open()
	if err != nil {
		return fmt.Errorf("the Windows Filtering Platform cannot be used: %w", err)
	}
	defer e.Close()
	return do(e)
}

// known are the IDs of all filters that this version makes.
func (b *Block) known() []string {
	return append(ids(Base(b.Tailscaled)), TunnelIDs()...)
}

// Install makes sure that all of the block is there. The filters that block
// come last, so a failure on the way leaves the network as it was or more
// closed, never half open. It does not touch the tunnel's filters.
func (b *Block) Install() error {
	if b.Tailscaled == "" {
		return errors.New("the block needs the path of tailscaled.exe")
	}
	b.endLookup()
	return b.with(func(e Engine) error {
		if err := ensure(e.HasProvider, e.AddProvider, "provider"); err != nil {
			return err
		}
		if err := ensure(e.HasSublayer, e.AddSublayer, "sublayer"); err != nil {
			return err
		}
		base := Base(b.Tailscaled)
		slices.SortStableFunc(base, func(x, y Filter) int {
			return bool2int(!x.Permit) - bool2int(!y.Permit)
		})
		for _, f := range base {
			// The path is not part of the ID, and Windows cannot change a
			// filter. So tailscaled's own are always made anew: after an
			// update it may be in another folder.
			if hasCond(f, App) {
				if err := e.DeleteFilter(f.ID); err != nil {
					return fmt.Errorf("replacing the filter %q: %w", f.Name, err)
				}
			}
			f := f
			err := ensure(func() (bool, error) { return e.HasFilter(f.ID) }, func() error { return e.AddFilter(f) }, "filter "+f.Name)
			if err != nil {
				return err
			}
		}
		// What an earlier service left of a lookup. A lookup that runs now
		// loses its way out, which is the safe side.
		if err := deleteLookup(e); err != nil {
			return err
		}
		// Filters of another version of ours may be wider than these.
		extra, err := b.extra(e)
		if err != nil {
			b.Logf("the block is set up, but filters of an older version could not be looked for: %v", err)
		}
		for _, id := range extra {
			if err := e.DeleteFilter(id); err != nil {
				return fmt.Errorf("removing the filter %s of another version: %w", id, err)
			}
		}
		return nil
	})
}

func bool2int(b bool) int {
	if b {
		return 1
	}
	return 0
}

func hasCond(f Filter, field Field) bool {
	return slices.ContainsFunc(f.Conds, func(c Cond) bool { return c.Field == field })
}

func ensure(has func() (bool, error), add func() error, what string) error {
	ok, err := has()
	if err == nil && !ok {
		err = add()
	}
	if err != nil {
		return fmt.Errorf("the %s: %w", what, err)
	}
	return nil
}

// extra returns our provider's filters that this version does not make.
func (b *Block) extra(e Engine) ([]string, error) {
	all, err := e.OwnFilters()
	if err != nil {
		return nil, err
	}
	known := b.known()
	return slices.DeleteFunc(all, func(id string) bool { return slices.Contains(known, id) }), nil
}

// Remove takes away everything of ours: the filters of this version by their
// IDs, those of other versions by our provider, then the sublayer and the
// provider. Nothing else is touched. It goes on after an error, the filters
// that block first, so that as much as possible is open afterwards.
func (b *Block) Remove() error {
	b.endLookup()
	return b.with(func(e Engine) error {
		var errs []error
		del := func(id string) {
			if err := e.DeleteFilter(id); err != nil {
				errs = append(errs, fmt.Errorf("the filter %s: %w", id, err))
			}
		}
		base := Base(b.Tailscaled)
		for _, permit := range []bool{false, true} {
			for _, f := range base {
				if f.Permit == permit {
					del(f.ID)
				}
			}
		}
		for _, id := range append(TunnelIDs(), LookupIDs()...) {
			del(id)
		}
		extra, err := b.extra(e)
		if err != nil {
			// If there are any, the sublayer cannot be deleted below, and
			// that error says so.
			b.Logf("filters of another version could not be looked for: %v", err)
		}
		for _, id := range extra {
			del(id)
		}
		if err := e.DeleteSublayer(); err != nil {
			errs = append(errs, fmt.Errorf("the sublayer %s: %w", SublayerID, err))
		}
		if err := e.DeleteProvider(); err != nil {
			errs = append(errs, fmt.Errorf("the provider %s: %w", ProviderID, err))
		}
		return errors.Join(errs...)
	})
}

// SetTunnel opens the adapter with this number, in place of any earlier one.
// 0 closes the tunnel's filters. The block must be there. If only what is
// passed on for VMs and containers cannot be opened, they stay blocked and
// the text says so; the error is for programs of this computer.
func (b *Block) SetTunnel(luid uint64) (warning string, err error) {
	err = b.with(func(e Engine) error {
		for _, id := range slices.Backward(TunnelIDs()) {
			if err := e.DeleteFilter(id); err != nil {
				return fmt.Errorf("the tunnel's filter %s: %w", id, err)
			}
		}
		if luid == 0 {
			return nil
		}
		var passedOn []string
		for _, f := range Tunnel(b.Tailscaled, luid) {
			err := e.AddFilter(f)
			switch {
			case err == nil:
			case f.Layer.Forward():
				passedOn = append(passedOn, err.Error())
			default:
				return fmt.Errorf("the filter %q: %w", f.Name, err)
			}
		}
		if len(passedOn) > 0 {
			warning = "VMs and containers get no network while the kill switch is on: " + strings.Join(passedOn, "; ")
		}
		return nil
	})
	return warning, err
}

// State is what is there of the block.
type State struct {
	Missing []string // the names of what Install would have to add
	Present int      // how many of them are there
	Tunnel  bool     // the tunnel is open for the programs of this computer
	Lookup  bool     // filters of a lookup are there, see lookup.go
	tunnel  int      // how many of the tunnel's filters are there
	// TunnelMissing names the tunnel's filters for this computer's programs
	// that are not there, ForwardMissing those for VMs and containers. Both
	// matter only while the tunnel is meant to be open.
	TunnelMissing, ForwardMissing []string
}

// On reports whether all of the block is there.
func (s State) On() bool { return len(s.Missing) == 0 }

// Off reports whether nothing of this version's block is there.
func (s State) Off() bool { return s.Present == 0 && s.tunnel == 0 && !s.Lookup }

func (s State) String() string {
	switch {
	case s.On():
		return "on"
	case s.Off():
		return "off"
	}
	return fmt.Sprintf("damaged: %d of %d objects are missing, the first is %q", len(s.Missing), len(s.Missing)+s.Present, s.Missing[0])
}

// State looks at every object by its ID. That finds out when another program,
// or an administrator, has removed some of them. It cannot see a filter that
// was replaced by another one with the same ID.
func (b *Block) State() (s State, err error) {
	r, err := b.OpenReader()
	if err != nil {
		return s, fmt.Errorf("the Windows Filtering Platform cannot be read: %w", err)
	}
	defer r.Close()
	note := func(ok bool, name string) {
		if ok {
			s.Present++
		} else {
			s.Missing = append(s.Missing, name)
		}
	}
	ok, err := r.HasProvider()
	if err != nil {
		return s, err
	}
	note(ok, "provider")
	if ok, err = r.HasSublayer(); err != nil {
		return s, err
	}
	note(ok, "sublayer")
	for _, f := range Base(b.Tailscaled) {
		if ok, err = r.HasFilter(f.ID); err != nil {
			return s, err
		}
		note(ok, f.Name)
	}
	s.Tunnel = true
	for _, f := range Tunnel(b.Tailscaled, 0) {
		if ok, err = r.HasFilter(f.ID); err != nil {
			return s, err
		}
		switch {
		case ok:
			s.tunnel++
		case f.Layer.Forward():
			s.ForwardMissing = append(s.ForwardMissing, f.Name)
		default:
			s.Tunnel = false
			s.TunnelMissing = append(s.TunnelMissing, f.Name)
		}
	}
	for _, id := range LookupIDs() {
		if ok, err = r.HasFilter(id); err != nil {
			return s, err
		}
		s.Lookup = s.Lookup || ok
	}
	return s, nil
}
