package account

import "fmt"

// SetPAC records a port selected by FreePort. Once selected it stays with the
// account, also while PAC is off; starting again never silently picks another.
func (s *Store) SetPAC(id string, settings Settings) error {
	a, err := s.get(id)
	if err != nil {
		return err
	}
	port, old := settings.PACPort, a.Settings.PACPort
	if old != 0 && port != old {
		return fmt.Errorf("PAC keeps port %d", old)
	}
	if settings.PACOn && port == 0 {
		return fmt.Errorf("PAC needs a port")
	}
	if port != 0 && (port < minPort || port > maxPort) {
		return fmt.Errorf("invalid PAC port %d", port)
	}
	if port != 0 && port != old && s.taken()[port] {
		return fmt.Errorf("port %d was taken in the meantime, try again", port)
	}
	return s.SetSettings(id, settings)
}
