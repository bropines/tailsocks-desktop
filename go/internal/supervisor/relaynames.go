package supervisor

import (
	"context"
	"sync"
	"time"

	"tailscale.com/tailcfg"
)

// The names of the relays' regions, as in ui/PeerPath.kt of Android (a9dae8cc).
// They are in the network map that tailscaled already has: nothing else is
// asked, and an unknown one has no name. The control server chooses them.

const (
	relayNamesFor     = 10 * time.Minute // as on Android: they hardly ever change
	relayNamesAgain   = 30 * time.Second // after an error, or for a code that is missing
	relayNamesTimeout = 2 * time.Second  // what needs a name does not wait longer
)

type relayNames struct {
	mu  sync.Mutex // held while tailscaled is asked, so that there is only one
	at  time.Time
	pid int
	got map[string]string
}

// relayName is "" if the region with this code has no name, or if that is not
// known. That is never an error: the code says enough.
func (i *Instance) relayName(ctx context.Context, code string) string {
	if code == "" {
		return ""
	}
	i.mu.Lock()
	pid := i.view.PID
	i.mu.Unlock()
	c := &i.relays
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pid != pid {
		c.at, c.pid, c.got = time.Time{}, pid, nil
	}
	name, known := c.got[code]
	if age := time.Since(c.at); age < relayNamesAgain || known && age < relayNamesFor {
		return name
	}
	ctx, cancel := context.WithTimeout(ctx, relayNamesTimeout)
	defer cancel()
	m, err := i.lc.CurrentDERPMap(ctx)
	c.at = time.Now()
	if err != nil {
		return name
	}
	c.got = namesOfRelays(m)
	return c.got[code]
}

// namesOfRelays has no name for a code that two regions have with different
// names: it is not known which one is meant.
func namesOfRelays(m *tailcfg.DERPMap) map[string]string {
	all := map[string]string{}
	if m == nil {
		return all
	}
	for _, r := range m.Regions {
		if r == nil || r.RegionCode == "" {
			continue
		}
		name := clip(r.RegionName)
		if name == r.RegionCode {
			name = ""
		}
		if old, there := all[r.RegionCode]; there && old != name {
			name = ""
		}
		all[r.RegionCode] = name
	}
	return all
}
