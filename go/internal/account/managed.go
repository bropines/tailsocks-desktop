package account

// SetManaged records whether this computer can be managed from the account's
// tailnet. Turning it on is only for an account whose old pairings are gone.
func (s *Store) SetManaged(id string, on bool) error {
	return s.change(id, func(a *Account) {
		a.Managed = OnlyTrue(on)
		if on {
			a.ManagedWipe = false
		}
	})
}

// ManagedOff is for an "off", or with wipe an end, that is still missing here.
func (s *Store) ManagedOff(id string, wipe bool) error {
	return s.change(id, func(a *Account) { a.Managed, a.ManagedWipe = false, a.ManagedWipe || wipe })
}

// EndManaged turns it off for all accounts in one step. Their pairings must be
// deleted before it can be turned on again.
func (s *Store) EndManaged() error {
	list := s.List()
	for n := range list {
		list[n].Managed, list[n].ManagedWipe = false, true
	}
	return s.save(list)
}
