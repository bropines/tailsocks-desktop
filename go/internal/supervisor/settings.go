package supervisor

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func viewSettings(s account.Settings) *protocol.Settings {
	open := bool(s.ManagedPortOpen)
	return &protocol.Settings{
		RestartLimit: s.RestartLimit(),
		OpenSocks:    s.OpenSocks,
		OpenHTTP:     s.OpenHTTP,
		Strict:       s.Strict,
		OpenPorts:    s.OpenPorts,
		OpenUDP:      bool(s.OpenUDP),
		StopIfOpen:   s.StopIfOpen,

		ExitDirectAuto:  bool(s.ExitDirectAuto),
		ManagedPortOpen: &open,
	}
}

func (i *Instance) settings() account.Settings {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.acc.Settings
}

// SetSettings records the changed settings and gives them to tailscaled.
// Nothing is restarted.
func (i *Instance) SetSettings(change func(*account.Settings) error, record func(account.Settings) error) error {
	i.op.Lock()
	defer i.op.Unlock()
	s := i.settings()
	if err := change(&s); err != nil {
		return err
	}
	if err := record(s); err != nil {
		return err
	}
	i.update(func(v *protocol.Account) {
		i.acc.Settings = s
		v.Settings = viewSettings(s)
	})
	if err := i.cfg.UpdateReach(); err != nil {
		// Not only of this account. Each one's view says what its daemon does
		// meanwhile (protocol.Reach), and the layer goes on trying.
		return errors.Join(ErrNotEverywhere, err)
	}
	return nil
}

// ErrNotEverywhere comes with errors that can be about all accounts.
var ErrNotEverywhere = errors.New("the change is saved, but not every tailscaled has it yet; TailSocks tries again by itself, and the accounts show what is not confirmed")

// restartDelay doubles up to about a minute, also without a limit of restarts.
func restartDelay(failures int) time.Duration {
	return time.Second << min(failures-1, 6)
}

// openPolicy is for an account in strict mode. tailscaled then closes what is
// not here, so it can leave out the proxies of the other accounts.
func openPolicy(a account.Account, proxies []int) (string, error) {
	_, ports, err := account.ParsePorts(a.Settings.OpenPorts)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, p := range []struct {
		open bool
		port int
	}{{a.Settings.OpenSocks, a.SocksPort}, {a.HTTPOpen(), a.HTTPPort}} {
		if p.open {
			fmt.Fprintf(&b, "open tcp %d\n", p.port)
		}
	}
	for _, p := range ports {
		switch {
		case p.UDP:
			fmt.Fprintf(&b, "open udp %d\n", p.Number)
		case !isProxy(proxies, p.Number): // an account may be newer than the list
			fmt.Fprintf(&b, "open tcp %d\n", p.Number)
		}
	}
	return b.String(), nil
}

func isProxy(proxies []int, port int) bool {
	for _, p := range proxies {
		if p == port {
			return true
		}
	}
	return false
}

// port443First says whether tailscaled must not try port 80 of the control
// server. Some networks let a connection on port 80 begin and then drop it.
//
// Only for https://. With the core's patch 35 tailscaled tries an http://
// server on port 80 first whatever this says: it may have nothing on 443.
func port443First(controlURL string, o account.Options) bool {
	if o.ControlPort80 {
		return false
	}
	u, err := url.Parse(controlURL)
	return controlURL == "" || err == nil && u.Scheme == "https"
}

func controlPortEnv(first443 bool) []string {
	if first443 {
		return []string{"TS_FORCE_NOISE_443=true"}
	}
	return nil
}
