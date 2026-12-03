package supervisor

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/ipc"
)

// A daemon can run without a record: the layer was killed between its start
// and process.json, or the file was lost. Two things follow from that.
//
// The account still exists. Its LocalAPI has an address that only this user
// can use, and that only this account's tailscaled gets from a layer. If
// something answers there, it is this account's daemon. Which process that is
// and what it was started with are not known, so nothing is started, stopped,
// cleaned up or removed, and the account says what the user can do
// (unrecorded). No answer proves nothing: the address depends on the
// environment, and systems clean up their folders of temporary files.
//
// The account is removed, or gets other ports (ports.go). Then its old ports
// would no longer be in any policy, and the tailnets of the other accounts
// could reach the proxies of a daemon that nobody knows. So the ports are kept
// in accounts.json, written in the same step that drops them from the account
// (account.Store), and every policy goes on closing them:
//
//   - A crash at any moment changes nothing: the file has either the account or
//     its closed ports, and the next layer writes its policies from it. It also
//     deletes the folder of a removed account that is still there.
//   - They are given up once nothing has listened on them for several looks in
//     a row. A daemon opens its proxies right after its start, or it ends, so
//     one that was only just starting is seen too. A new layer counts again.
//   - Removing never waits for them. If something listens there, it may be
//     another program. The account is removed all the same, and the answer
//     says which ports stay closed, and that the program must let go of them
//     for some minutes if a tailnet is to reach it there. Nothing else about
//     that program changes, and nothing of it is ended.
//
// What this cannot see: a daemon that was stopped with a signal before it
// opened its proxies, and goes on after its ports were given up.

const (
	// ClosedPortsEvery is how often to look, see ClosedLooks.
	ClosedPortsEvery = 30 * time.Second
	closedLooks      = 6 // in a row, over two and a half minutes

	unrecordedTimeout = 300 * time.Millisecond
)

// unrecorded returns an error if this account's tailscaled certainly runs.
// It is for when process.json names no running process.
func (i *Instance) unrecorded() error {
	if i.socket == "" { // only in tests
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), unrecordedTimeout)
	defer cancel()
	c, err := ipc.Dial(ctx, i.socket)
	if err != nil {
		return nil // not known, see above
	}
	c.Close()
	return fmt.Errorf("this account's tailscaled runs, but its record %s is missing or names another process. "+
		"So TailSocks cannot tell which process it is, and neither starts nor ends anything. "+
		"End the tailscaled that was started with --socket=%s, or restart the computer. Then stop the account, and start or remove it", i.pidFile(), i.socket)
}

// portInUse says whether something listens where a proxy of ours would. It
// connects to nobody.
func portInUse(port int) bool {
	ln, err := net.Listen("tcp", addr(port))
	if err != nil {
		return true // also if it is not known
	}
	ln.Close()
	return false
}

// stillInUse says what the user of a removed account must know, or nil.
func stillInUse(ports ...int) error {
	var used []string
	for _, p := range ports {
		if portInUse(p) {
			used = append(used, fmt.Sprint(p))
		}
	}
	if len(used) == 0 {
		return nil
	}
	return fmt.Errorf("the account is removed, but something still listens on its proxy port %s, and it is not known whether that is its tailscaled. "+
		"So this port stays closed to the tailnets of all accounts until nothing has listened on it for about three minutes. "+
		"If it is a tailscaled of TailSocks, end it or restart the computer. "+
		"If it is another program, it goes on as before. If a tailnet must reach it there, end it, wait five minutes while TailSocks runs, and start it again",
		strings.Join(used, " and "))
}

// closedPorts are those in accounts.json. It must be called after Accounts: a
// port that moves from an account into this list in between is then in both.
func (c *Config) closedPorts() (ports []int) {
	if c.Closed == nil {
		return nil
	}
	for _, p := range c.Closed() {
		ports = append(ports, p.Port)
	}
	return ports
}

// ClosedLooks counts, for each closed port, the looks in a row that found
// nothing there.
type ClosedLooks map[int]int

// Look returns the ports that can be given up. One that an account uses now
// is not looked at: its daemon may be about to open it.
func (l ClosedLooks) Look(closed []account.ClosedPort, accounts []account.Account) (free []int) {
	return l.look(closed, portsOf(accounts), portInUse)
}

func (l ClosedLooks) look(closed []account.ClosedPort, used []int, inUse func(int) bool) (free []int) {
	for port := range l {
		if !slices.ContainsFunc(closed, func(c account.ClosedPort) bool { return c.Port == port }) {
			delete(l, port)
		}
	}
	for _, c := range closed {
		if slices.Contains(used, c.Port) || inUse(c.Port) {
			l[c.Port] = 0
		} else if l[c.Port]++; l[c.Port] >= closedLooks {
			free = append(free, c.Port)
		}
	}
	return free
}

// FinishRemoval deletes what is left of an account that is not in the list any
// more, because a layer crashed while it removed it. ended says that no daemon
// of it can run any more: only then its UDP ports may be forgotten too.
func (c *Config) FinishRemoval(id string, ended bool) error {
	c.reachMu.Lock() // nobody may write into the folder meanwhile
	defer c.reachMu.Unlock()
	var err error
	if ended {
		err = removeRelays(c.relaysPrefix(id))
	}
	return errors.Join(err, os.RemoveAll(c.Dir(id)))
}

// removeRelays deletes the files of an account's UDP ports, see cleanRelays.
func removeRelays(path string) error {
	dir, prefix := filepath.Split(path)
	files, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	for _, f := range files {
		if strings.HasPrefix(f.Name(), prefix) {
			err = errors.Join(err, os.Remove(filepath.Join(dir, f.Name())))
		}
	}
	return err
}
