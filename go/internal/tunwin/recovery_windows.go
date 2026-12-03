package tunwin

import (
	"errors"

	"golang.org/x/sys/windows/svc/mgr"
)

// NOT CHECKED: nothing in this file has run on Windows. the VM test kit (not published)
// step 3 checks it with "sc.exe qfailure".

// SetRecovery makes Windows start the service again after a crash, see
// recovery.go. It needs an administrator's rights, which the service has.
func SetRecovery() error {
	return setRecovery(func() (ServiceConfig, error) {
		m, err := mgr.Connect()
		if err != nil {
			return nil, err
		}
		s, err := m.OpenService(ServiceName)
		if err != nil {
			m.Disconnect()
			return nil, err
		}
		return managed{m, s}, nil
	})
}

type managed struct {
	m *mgr.Mgr
	s *mgr.Service
}

func (c managed) SetRestarts(r Restarts) error {
	actions := make([]mgr.RecoveryAction, len(r.Delays))
	for i, d := range r.Delays {
		actions[i] = mgr.RecoveryAction{Type: mgr.ServiceRestart, Delay: d}
	}
	return c.s.SetRecoveryActions(actions, uint32(r.Reset.Seconds()))
}

func (c managed) Close() error { return errors.Join(c.s.Close(), c.m.Disconnect()) }
