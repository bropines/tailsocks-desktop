package supervisor

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/doctor"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/reason"
)

// Only the user changes the ports of an account (SetPorts). It is one
// operation of the account, in this order:
//
//  1. Check the ports. An error changes nothing and is all that happens.
//  2. Stop following the daemon, which goes on. So nothing but this operation
//     can start or end one until the end.
//  3. Find the daemon. If it is not certain which process that is, also one
//     without a record, nothing changes.
//  4. Record the new ports. In the same write the old ones get into
//     closed_ports, see closedports.go.
//  5. Write every policy, which closes the new and the old ports, and wait
//     until every daemon follows it.
//  6. End the old daemon.
//  7. Start the new one, like any other: launch closes everything again,
//     waits, and then looks whether the ports are free.
//
// If 5, 6 or the look at the ports fails, the account has no new daemon, says
// why, and keeps the new ports. Nothing goes back and nothing is tried again
// by itself: the user starts it, or changes the ports again, which also starts
// it. After 5 has failed the old daemon is ended too: it would go on with
// ports that the account no longer has, and the next layer would end it. A
// daemon that ends by itself after 7 is handled like after any other start.
//
// The layer can crash anywhere. Before 4 nothing has changed. After 4 the next
// layer has the new ports. It writes all policies before it starts anything,
// and run ends a daemon with other ports, once, and starts the new one as in
// 7. A daemon that already has the new ports is found and goes on. One that
// was started but not recorded is the case of closedports.go.
//
// An account that is stopped only does 1 to 4, and the policies are written
// without waiting: its start waits.
//
// The settings open a proxy to the account's own tailnet by what it is, not by
// its port. If SOCKS5 and HTTP change places and only one of them is open,
// the new policy would open the port where the old daemon still has the other
// proxy. So while a daemon may have other ports than the account
// (Config.otherPorts), its own policy opens neither. That ends when a daemon
// with the account's ports is found, or right before a new one starts, if
// nothing listens on its ports. A new layer knows it from process.json.
//
// Our own environment can still name an old port as a proxy (ownproxy.go). It
// is as old as this layer, so it meant our proxy, and whatever is there later
// is something else. Config.moved keeps these ports for that check until the
// layer ends. They are not in closed_ports for this: those ports may also be
// of an account that is removed, and are kept for another time.

// portUserWait is only for the reason of an error.
const portUserWait = 3 * time.Second

const restartedForPorts = "tailscaled is started again once, because the ports of the proxies have changed; connections break for a moment"

// SetPorts gives the account other ports, see above. choose checks them and
// returns both. record does that again and saves them.
func (i *Instance) SetPorts(choose func() (account.Ports, error), record func(account.Ports) error) error {
	i.op.Lock()
	defer i.op.Unlock()
	if i.left {
		return fmt.Errorf("%w: tailsocksd is ending", ErrState)
	}
	old := account.Ports{Socks: i.acc.SocksPort, HTTP: i.acc.HTTPPort}
	ports, err := choose()
	if err != nil || ports == old {
		return err
	}
	wanted := i.done != nil // it runs, is about to, or has given up
	resume := i.pauseLocked()
	if _, err := i.find(); err != nil {
		resume()
		return fmt.Errorf("%w: the ports stay as they are, because it is not known which tailscaled this account runs: %w", ErrState, err)
	}
	// Before they are recorded: from then on others write the new policies.
	_, other := i.cfg.otherPorts.LoadOrStore(i.acc.ID, nil)
	if err := record(ports); err != nil {
		if !other {
			i.samePorts()
		}
		resume()
		return err
	}
	i.logf("its ports are now %d (SOCKS5) and %d (HTTP), and were %d and %d", ports.Socks, ports.HTTP, old.Socks, old.HTTP)
	i.cfg.reachMu.Lock()
	i.cfg.moved = append(i.cfg.moved, old.Socks, old.HTTP)
	i.cfg.reachMu.Unlock()
	i.mu.Lock()
	i.acc.SocksPort, i.acc.HTTPPort = ports.Socks, ports.HTTP
	i.mu.Unlock()
	if !wanted {
		i.update(func(v *protocol.Account) {
			v.HTTPPort = ports.HTTP
			v.SocksAddr, v.HTTPAddr = addr(ports.Socks), httpAddr(account.Account{HTTPPort: ports.HTTP, Options: i.acc.Options})
		})
		i.cfg.UpdateReach() // the views and the log have the error
		return nil
	}
	// Nobody may see it running with the new ports before that is so.
	i.setProcess(protocol.ProcessStarting, restartedForPorts)
	why := i.cfg.closeAndWait(nil, func() error { return nil })
	grant := i.openLAN()
	if err := i.stopLocked(); err != nil {
		why = errors.Join(fmt.Errorf("%w. It may still listen on its old ports %d and %d", err, old.Socks, old.HTTP), why)
	} else if why == nil {
		why = i.portsFree()
	}
	if why != nil {
		why = fmt.Errorf("the new ports are saved, but the account does not start with them: %w. "+
			"They do not change by themselves. Choose other ones, or start the account when this is solved", why)
		i.giveUpLocked(why)
		return why
	}
	i.startLocked(grant)
	return nil
}

// pauseLocked stops following the daemon, which goes on. resume undoes that.
// Nothing happens if it was not followed.
func (i *Instance) pauseLocked() (resume func()) {
	if i.done == nil {
		return func() {}
	}
	select {
	case <-i.done: // it had given up, and that must stay so
		return func() {}
	default:
	}
	i.leaveLocked()
	return func() { i.startLocked(lanGrant{}) } // the old daemon goes on
}

// giveUpLocked leaves the account as run does when it gives up. It needs a
// stopped run.
func (i *Instance) giveUpLocked(why error) {
	i.logf("%v", why)
	i.cancel, i.done = func() {}, make(chan struct{})
	close(i.done)
	i.setProcess(protocol.ProcessFailed, i.because(why))
}

// notePorts is for a new layer: process.json may be of a daemon with other
// ports, or cannot be read.
func (i *Instance) notePorts() {
	p, err := i.recorded()
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil || p.Reach.Socks != i.acc.SocksPort || p.Reach.HTTP != i.acc.HTTPPort {
		i.cfg.otherPorts.Store(i.acc.ID, nil)
	}
}

// samePorts is for a daemon that certainly has the account's ports.
func (i *Instance) samePorts() {
	if _, other := i.cfg.otherPorts.LoadAndDelete(i.acc.ID); other {
		i.cfg.UpdateReach() // the views and the log have the error
	}
}

// noOtherPorts is for a start, when no daemon is known. After it the policy
// may open the proxies.
func (i *Instance) noOtherPorts() error {
	if _, other := i.cfg.otherPorts.Load(i.acc.ID); other {
		if err := i.portsFree(); err != nil {
			return err
		}
		i.cfg.otherPorts.Delete(i.acc.ID)
	}
	return nil
}

// portsFree says why a proxy could not listen now, if that is so.
func (i *Instance) portsFree() error {
	i.mu.Lock() // SetOptions changes acc.Options under it
	ports := []int{i.acc.SocksPort}
	if i.acc.HTTPOn() { // an HTTP proxy that is off does not listen
		ports = append(ports, i.acc.HTTPPort)
	}
	i.mu.Unlock()
	for _, port := range ports {
		if err := portFree("proxy port", port); err != nil {
			return err
		}
	}
	return nil
}

// portFree names the port as what in its error.
func portFree(what string, port int) error {
	ln, err := net.Listen("tcp", addr(port))
	if err == nil {
		return ln.Close()
	}
	ctx, cancel := context.WithTimeout(context.Background(), portUserWait)
	defer cancel()
	if _, who := doctor.Listening(ctx)(port); who != "" {
		return reason.Because(protocol.ReasonPort, fmt.Errorf("the %s %d is in use by %s: %w", what, port, who, err))
	}
	return reason.Because(protocol.ReasonPort, fmt.Errorf("the %s %d is in use or not allowed: %w", what, port, err))
}
