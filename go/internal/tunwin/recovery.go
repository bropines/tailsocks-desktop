package tunwin

import (
	"errors"
	"fmt"
	"time"
)

// What Windows does when the service ends without being asked to: it starts
// it again. Without this the service stayed down after a crash (kit 8), with
// the block half there, and nothing set it up again. The next start blocks
// before anything else (tunservice.Open).
//
// The service sets this itself at every start, before it opens its folder,
// so it holds from the first start after "sc.exe create" on, also for a
// service that an older version installed, and after "sc.exe config".
//
// Only a crash counts, not a stop with an error: an administrator's "sc.exe
// stop" is final, also if tailscaled could not be ended cleanly then.

// Restarts are the delays of the restarts after the first, the second and
// every later failure, and the time without one after which Windows counts
// from the first again.
type Restarts struct {
	Delays []time.Duration
	Reset  time.Duration
}

// restarts is short: until the service runs again, the block is as the
// crash left it, and tailscaled has ended with the service.
var restarts = Restarts{Delays: []time.Duration{2 * time.Second, 2 * time.Second, 5 * time.Second}, Reset: 24 * time.Hour}

// ServiceConfig is the service's entry in Windows' service manager.
type ServiceConfig interface {
	SetRestarts(Restarts) error
	Close() error
}

func setRecovery(open func() (ServiceConfig, error)) error {
	c, err := open()
	if err != nil {
		return fmt.Errorf("Windows will not start the TUN service again after a crash: %w", err)
	}
	err = c.SetRestarts(restarts)
	if err != nil {
		err = fmt.Errorf("Windows will not start the TUN service again after a crash: %w", err)
	}
	return errors.Join(err, c.Close())
}
