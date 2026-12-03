package wfpblock

import (
	"errors"
	"fmt"
	"net/netip"
)

// For one lookup in the network's DNS (docs/TUN.md) two filters let one small
// program out. They are in a dynamic session of their own: Windows deletes
// them when it is closed, and also when the service's process ends. Their IDs
// are fixed, so Install and Remove, which first close this session, also
// delete what an earlier service may have left. The block's own filters do
// not change.

// LookupUser is the only user whose process may use the filters, as a
// security descriptor: LocalService with the right to match a filter (CC is
// FWP_ACTRL_MATCH_FILTER). Any user can start the program and change it in
// memory, so its path alone would let everybody out.
const LookupUser = "O:SYG:SYD:(A;;CC;;;LS)"

// Session adds filters that Windows deletes when it is closed, or when this
// process ends.
type Session interface {
	AddFilter(Filter) error
	Close() error
}

// Lookup returns the filters for the program at this path, for these DNS
// servers, through the adapter with this number. All conditions must hold.
// Those of the same field are joined with "or", so there is one filter for
// each version of IP.
func Lookup(program string, luid uint64, servers []netip.Addr) []Filter {
	l := set{life: OneLookup}
	for _, layer := range []Layer{ConnectV4, ConnectV6} {
		conds := []Cond{
			{Field: App, Path: program}, {Field: User, SDDL: LookupUser}, {Field: Interface, LUID: luid},
			num(Protocol, protoUDP), num(Protocol, protoTCP), num(RemotePort, 53),
		}
		found := false
		for _, s := range servers {
			if s.Is6() == layer.V6() {
				conds, found = append(conds, addr(RemoteAddr, netip.PrefixFrom(s, s.BitLen()))), true
			}
		}
		if found { // without an address it would match every one
			l.add("lookup", layer, true, weightLookup, conds...)
		}
	}
	return l.filters
}

// LookupIDs are the IDs of all filters that Lookup can make.
func LookupIDs() []string {
	return ids(Lookup("", 0, []netip.Addr{netip.IPv4Unspecified(), netip.IPv6Unspecified()}))
}

// OpenLookup lets the program ask these servers until CloseLookup, or until
// this process ends. The block must be there. After an error nothing of it is
// known to be there, and the caller must still call CloseLookup.
func (b *Block) OpenLookup(program string, luid uint64, servers []netip.Addr) error {
	if program == "" || luid == 0 || len(servers) == 0 || b.OpenSession == nil {
		return errors.New("the lookup needs its program, the network adapter and a DNS server")
	}
	if err := b.CloseLookup(); err != nil {
		return err // never two, and no leftover
	}
	s, err := b.OpenSession()
	if err != nil {
		return fmt.Errorf("the session for the lookup: %w", err)
	}
	b.lookup = s
	for _, f := range Lookup(program, luid, servers) {
		if err := s.AddFilter(f); err != nil {
			return errors.Join(fmt.Errorf("the filter %q: %w", f.Name, err), b.CloseLookup())
		}
	}
	return nil
}

// CloseLookup closes the session, deletes the filters by their IDs as well,
// and looks whether they are gone. It may be repeated.
func (b *Block) CloseLookup() error {
	errs := []error{b.closeSession()}
	// Deleting them by ID also helps if the session cannot be closed. Then
	// it is still an error: the session is tried again the next time.
	return errors.Join(append(errs, b.with(func(e Engine) error {
		if err := deleteLookup(e); err != nil {
			return err
		}
		for _, id := range LookupIDs() {
			if there, err := e.HasFilter(id); err != nil || there {
				return errors.Join(fmt.Errorf("the filter %s of the lookup may still be there", id), err)
			}
		}
		return nil
	}))...)
}

// closeSession closes our own session, if one is open. It is tried again
// after an error.
func (b *Block) closeSession() error {
	if b.lookup == nil {
		return nil
	}
	if err := b.lookup.Close(); err != nil {
		return fmt.Errorf("the session of the lookup: %w", err)
	}
	b.lookup = nil
	return nil
}

// endLookup is for Install and Remove, before they delete the filters by
// their IDs: it is NOT CHECKED that Windows lets another session do that
// while the dynamic one is open. They do not stop if it fails. Then deleting
// decides, and that is an error if it does not work.
func (b *Block) endLookup() {
	if err := b.closeSession(); err != nil {
		b.Logf("%v", err)
	}
}

func deleteLookup(e Engine) error {
	var errs []error
	for _, id := range LookupIDs() {
		if err := e.DeleteFilter(id); err != nil {
			errs = append(errs, fmt.Errorf("the filter %s of the lookup: %w", id, err))
		}
	}
	return errors.Join(errs...)
}
