package supervisor

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/remote"
)

// With userspace networking a device in the tailnet reaches what listens on
// 127.0.0.1 here, through the node's addresses. Other programs' services stay
// reachable (Q7), but never a proxy of ours: it would lead into the tailnets
// of all accounts. So each daemon has a file that lists the proxy ports of
// every account, also of those that do not run. tailscaled reads it again when
// somebody connects, and the last one stays in force without a layer. If it
// cannot be used, tailscaled closes every port and shows a warning. See
// cmd/tailscaled/desktop_reach.go.

const (
	reachName = "tailnet-reach"
	// reachDelay is a bit more than how long a daemon trusts what it has read.
	reachDelay = 1200 * time.Millisecond
)

// reach is what a daemon was started with. One with something else, or from
// before this feature, must be started again.
type reach struct {
	File   string `json:"file"`
	Relays string `json:"relays"`
	Socks  int    `json:"socks"`
	HTTP   int    `json:"http"`
	// Sender is always true now: tailscaled takes the UDP of a SOCKS5 client
	// only from that client. An older one does not, and it would close every
	// port because of the line "proxy-udp open".
	Sender bool `json:"udp_sender"`
}

func (i *Instance) reach() reach {
	return reach{i.cfg.reachFile(i.acc.ID), i.cfg.relaysPrefix(i.acc.ID), i.acc.SocksPort, i.acc.HTTPPort, true}
}

func (c *Config) reachFile(id string) string { return filepath.Join(c.Dir(id), reachName) }

// The UDP ports that SOCKS5 opens for its clients are random. The daemons of
// all accounts share a folder with a file for each port, see
// cmd/tailscaled/udp_relays.go. The names of a daemon's files begin with this.
// With an open SOCKS5 proxy, a daemon lets its own peers through to its ports
// for them, but never to those of another account.
func (c *Config) relaysPrefix(id string) string {
	return filepath.Join(c.Root, "udp-relays", id+".")
}

// cleanRelays makes the folder and deletes what a crashed daemon has left in
// it. The account must have no daemon. While something listens on one of its
// proxy ports, that is not certain (see closedports.go), so the files stay:
// all they do is close those UDP ports to the other tailnets.
func (i *Instance) cleanRelays() error {
	prefix := i.cfg.relaysPrefix(i.acc.ID)
	if err := os.MkdirAll(filepath.Dir(prefix), 0o700); err != nil {
		return err
	}
	// Also its old ports: such a daemon may be from before SetPorts.
	ports := []int{i.acc.SocksPort, i.acc.HTTPPort}
	if i.cfg.Closed != nil {
		for _, c := range i.cfg.Closed() {
			if c.Account == i.acc.ID {
				ports = append(ports, c.Port)
			}
		}
	}
	if slices.ContainsFunc(ports, portInUse) {
		return nil
	}
	return removeRelays(prefix)
}

// reachPolicy is for the daemon of one of the accounts. It is the same for all
// of them, except for what its settings change. closed are the ports that
// stay closed although no account has them any more, see closedports.go, and
// the TailCat tunnels'. udp are those that stay closed in UDP too: the ports
// of the tunnels, which may listen in either.
func reachPolicy(accounts []account.Account, own account.Account, udp []int, closed ...int) ([]byte, error) {
	ports := append(portsOf(accounts), closed...)
	if own.Managed && !own.Settings.ManagedPortOpen {
		ports = append(ports, remote.Port) // also in strict mode, see managed.go
	}
	slices.Sort(ports)
	ports = slices.Compact(ports)
	var b bytes.Buffer
	b.WriteString("# Written by TailSocks: what the tailnet must not reach on this computer.\n")
	if own.Settings.OpenUDP { // tailscaled checks the senders unless told otherwise
		b.WriteString("proxy-udp open\n")
	}
	var open string
	var err error
	if own.Settings.Strict {
		open, err = openPolicy(own, ports)
		b.WriteString("mode strict\n" + open)
	} else {
		b.WriteString("mode default\n")
	}
	// In strict mode a "close" changes nothing about what is allowed
	// (reachPolicy.allows in the core). But only for a port that is closed by
	// name does a daemon also end the flows that are already open.
	for _, p := range ports {
		if p == own.SocksPort && own.Settings.OpenSocks || p == own.HTTPPort && own.HTTPOpen() {
			continue
		}
		fmt.Fprintf(&b, "close tcp %d\n", p)
	}
	udp = slices.Clone(udp)
	slices.Sort(udp)
	for _, p := range slices.Compact(udp) {
		fmt.Fprintf(&b, "close udp %d\n", p)
	}
	return b.Bytes(), err
}

// UpdateReach writes the policy of every account that has a folder: without
// one it has no daemon. Never call it with a lock that Accounts takes.
func (c *Config) UpdateReach() error {
	c.reachMu.Lock()
	err := c.updateReach(nil)
	told := c.reachTold()
	c.reachMu.Unlock()
	told()
	return err
}

// updateReach needs reachMu. The list is read under it, so that an older one
// never replaces a newer one. own is in any case part of it. What could not
// be written is kept for the views and tried again, see reachwatch.go; call
// reachTold after it.
func (c *Config) updateReach(own *account.Account) error {
	if c.reachChanged.IsZero() {
		// The first look of this layer, before it starts any account. The
		// last one may have written a policy right before it crashed. Then
		// nothing is left to write here, but a daemon may still trust what
		// it read before.
		c.reachChanged = time.Now()
	}
	var accounts []account.Account
	if c.Accounts != nil {
		accounts = c.Accounts()
	}
	if own != nil && !slices.ContainsFunc(accounts, func(a account.Account) bool { return a.ID == own.ID }) {
		accounts = append(accounts, *own)
	}
	closed := c.closedPorts() // after Accounts
	var udp []int
	if c.AlsoClosed != nil {
		udp = c.AlsoClosed()
		closed = append(closed, udp...)
	}
	// Without the closed ones: another program may have one of them now, and
	// a proxy there is not ours.
	ports := append(portsOf(accounts), c.moved...)
	c.ports.Store(&ports)
	var errs []error
	failed := map[string]protocol.Reach{}
	for _, a := range accounts {
		if _, other := c.otherPorts.Load(a.ID); other { // asked after Accounts
			a.Settings.OpenSocks, a.Settings.OpenHTTP = false, false
		}
		want, err := reachPolicy(accounts, a, udp, closed...)
		if err != nil {
			// Somebody edited accounts.json. The policy then opens none of
			// these ports, so it may be used.
			c.logf("account %s: its open ports are not used: %v", a.ID, err)
		}
		path := c.reachFile(a.ID)
		if _, err := os.Stat(filepath.Dir(path)); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		got, readErr := os.ReadFile(path)
		if readErr == nil && bytes.Equal(got, want) {
			continue
		}
		c.reachChanged = time.Now() // also after an error: it may be there
		err = account.WriteFile(path, want)
		// On Windows it cannot be replaced while a daemon reads it.
		for try := 0; err != nil && try < 5; try++ {
			time.Sleep(20 * time.Millisecond)
			err = account.WriteFile(path, want)
		}
		if err != nil {
			errs = append(errs, err)
			failed[a.ID] = notWritten(path, got, readErr, want, err)
		}
		c.reachChanged = time.Now()
	}
	c.setReachFailed(failed)
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("the proxies cannot be closed to the tailnet: %w", err)
	}
	return nil
}

// closeToTailnet returns when no daemon lets the tailnet reach this account's
// proxies and the ByeDPI of these options any more, so that they can be
// opened. The account has its folder.
func (i *Instance) closeToTailnet(options account.Options) error {
	// Not what else needs mu. SetPorts never changes the ports meanwhile.
	own := account.Account{ID: i.acc.ID, SocksPort: i.acc.SocksPort, HTTPPort: i.acc.HTTPPort}
	own.Options.ByeDPIPort = options.ByeDPIPort
	own.Settings.DrivePort = i.settings().DrivePort
	if err := i.cfg.closeAndWait(&own, i.cleanRelays); err != nil {
		return fmt.Errorf("the account does not start: %w", err)
	}
	return nil
}

// closeAndWait writes all policies and returns when every daemon follows its
// own. After an error that is not certain. first runs under the same lock.
func (c *Config) closeAndWait(own *account.Account, first func() error) error {
	c.reachMu.Lock()
	err := errors.Join(first(), c.updateReach(own))
	wait := time.Until(c.reachChanged.Add(reachDelay))
	told := c.reachTold()
	c.reachMu.Unlock()
	told()
	if err == nil {
		time.Sleep(wait) // nothing if it is negative
	}
	return err
}
