package managed

import (
	"crypto/rand"
	"sync"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/proc"
)

// Clock has the two clocks that deadlines need. Boot says which start of the
// computer this is, and how long ago that was, with the time it slept. It
// follows no change of the date.
type Clock interface {
	Now() time.Time
	Boot() (id string, up time.Duration)
}

type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now() }

// bootID is of this process where the system has none, as on Android without
// /proc/sys. Then every start of the layer counts as a start of the computer,
// and a deadline can only become earlier, see store.rebase.
var bootID = sync.OnceValue(func() string {
	if id, err := proc.BootID(); err == nil && id != "" {
		return id
	}
	return "process-" + rand.Text()
})

func (systemClock) Boot() (string, time.Duration) { return bootID(), sinceBoot() }
