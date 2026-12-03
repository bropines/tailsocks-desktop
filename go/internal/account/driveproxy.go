package account

import "fmt"

// SetDriveProxy is SetSettings for a port from FreePort, which another account
// may have got in between. The same step puts an old port into Closed, see
// save.
func (s *Store) SetDriveProxy(id string, settings Settings) error {
	a, err := s.get(id)
	if err != nil {
		return err
	}
	if port := settings.DrivePort; port != 0 && port != a.Settings.DrivePort && s.taken()[port] {
		return fmt.Errorf("port %d was taken in the meantime, try again", port)
	}
	return s.SetSettings(id, settings)
}
