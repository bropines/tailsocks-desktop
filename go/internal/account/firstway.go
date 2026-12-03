package account

// FreePortFor is FreePort for an account from Prepare, whose own ports are not
// recorded yet.
func (s *Store) FreePortFor(a Account, busy func(port int) error) (int, error) {
	taken := s.taken()
	for _, port := range a.AllPorts() {
		taken[port] = true
	}
	return freePort(taken, busy)
}
