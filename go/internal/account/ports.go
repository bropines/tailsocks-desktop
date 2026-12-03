package account

import (
	"errors"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"net"
	"slices"
	"strconv"
)

const (
	minPort = 1024 // below, some systems want an administrator
	maxPort = 65535

	// A port that TailSocks chooses stays for good, so it must not be one that
	// the system hands out. By default, programs' own connections get theirs
	// from 49152 on Windows and macOS and from 32768 on Linux. There Windows
	// also reserves blocks for Hyper-V, WSL2 and Docker, other ones after each
	// boot. From 30000 to 32767 are the NodePorts of Kubernetes. Below 20000
	// are most well-known ports of proxies, databases and development servers.
	firstAutoPort = 20000
	lastAutoPort  = 29999
	autoPortTries = 200 // after so many something refuses them all
)

// knownPorts are the well-known ones in that range. Their programs may only
// not run now. The user can still choose these ports.
var knownPorts = []int{
	20000,               // Usermin
	20170, 20171, 20172, // v2rayA
	21115, 21116, 21117, 21118, 21119, // RustDesk
	22000,        // Syncthing
	22222,        // often SSH
	23119,        // Zotero
	24007, 24008, // GlusterFS
	24224,        // Fluentd
	24678,        // Vite
	24800,        // Synergy, Barrier, Deskflow
	25565, 25575, // Minecraft
	25672,                      // RabbitMQ
	26257,                      // CockroachDB
	26379,                      // Redis Sentinel
	27015,                      // Apple's device service on Windows, Steam's games
	27017, 27018, 27019, 27020, // MongoDB
	27036, 27060, // Steam
	28015, 29015, // RethinkDB
	28017, // MongoDB
	29092, // Kafka
}

// Ports are those of an account's proxies on 127.0.0.1.
type Ports struct{ Socks, HTTP int }

func (a Account) Ports() Ports { return Ports{a.SocksPort, a.HTTPPort} }

// taken are the ports that no account may get by itself.
func (s *Store) taken() map[int]bool {
	taken := map[int]bool{}
	for _, a := range s.list {
		for _, port := range a.AllPorts() {
			taken[port] = true
		}
	}
	for _, c := range s.closed {
		taken[c.Port] = true // its old tailscaled may still open it
	}
	return taken
}

func (s *Store) get(id string) (Account, error) {
	i := slices.IndexFunc(s.list, func(a Account) bool { return a.ID == id })
	if i < 0 {
		return Account{}, fs.ErrNotExist
	}
	return s.list[i], nil
}

// ChoosePorts returns the ports that the account would get, and changes
// nothing. A nil port stays, and 0 becomes a free one, which is never one that
// an account has or had a moment ago. Any other port is taken as it is or is
// an error: it is never replaced.
//
// busy says why a port is not free now, or nil. It is not asked about the
// ports that the account has: its own tailscaled may listen there.
func (s *Store) ChoosePorts(id string, socks, http *int, busy func(port int) error) (Ports, error) {
	a, err := s.get(id)
	if err != nil {
		return Ports{}, err
	}
	p := a.Ports()
	if socks != nil {
		p.Socks = *socks
	}
	if http != nil {
		p.HTTP = *http
	}
	taken := s.taken()
	taken[p.Socks], taken[p.HTTP] = true, true
	for _, port := range []*int{&p.Socks, &p.HTTP} {
		if *port == 0 {
			if *port, err = freePort(taken, busy); err != nil {
				return Ports{}, err
			}
		}
	}
	return p, s.checkPorts(a, p, busy)
}

// freePort chooses a port at random, so that two data folders rarely get the
// same one, and adds it to taken. It is free now, also for busy, which can
// know more, see doctor.Listening.
//
// If none is found, that is an error. One that the system chooses would work
// now, but the account would keep it, and it could fail after the next boot.
func freePort(taken map[int]bool, busy func(port int) error) (int, error) {
	why, tries := errors.New("the accounts have all of them"), 0
	for _, n := range rand.Perm(lastAutoPort - firstAutoPort + 1) {
		port := firstAutoPort + n
		if taken[port] || slices.Contains(knownPorts, port) {
			continue
		}
		if tries++; tries > autoPortTries {
			break
		}
		if why = tryPort(port); why == nil {
			why = busy(port)
		}
		if why == nil {
			taken[port] = true
			return port, nil
		}
	}
	return 0, fmt.Errorf("no free port was found from %d to %d, where TailSocks chooses them; the last reason: %w", firstAutoPort, lastAutoPort, why)
}

// tryPort says why a port should not be chosen now, or nil. The proxies listen
// only on 127.0.0.1, but a program at ::1 would get those of their clients
// that ask for "localhost". UDP needs no look: the proxies are TCP, and the
// UDP relays of tailscaled get ports of their own from the system.
func tryPort(port int) error {
	ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return err
	}
	ln.Close()
	if ln, err = net.Listen("tcp", net.JoinHostPort("::1", strconv.Itoa(port))); err == nil {
		return ln.Close()
	}
	if other, otherErr := net.Listen("tcp", "[::1]:0"); otherErr == nil {
		other.Close()
		return err
	}
	return nil // there is no IPv6 here
}

// SetPorts checks the ports again, because another account may have got them
// since ChoosePorts, and records them. The same step puts the old ones into
// Closed, see save. There they stay also if the account takes one back.
func (s *Store) SetPorts(id string, p Ports, busy func(port int) error) error {
	a, err := s.get(id)
	if err == nil {
		err = s.checkPorts(a, p, busy)
	}
	if err != nil {
		return err
	}
	return s.change(id, func(a *Account) { a.SocksPort, a.HTTPPort = p.Socks, p.HTTP })
}

func (s *Store) checkPorts(a Account, p Ports, busy func(port int) error) error {
	now := a.Ports()
	if p.Socks == p.HTTP {
		return fmt.Errorf("SOCKS5 and HTTP cannot have the same port %d", p.Socks)
	}
	for _, c := range []struct{ port, now int }{{p.Socks, now.Socks}, {p.HTTP, now.HTTP}} {
		if c.port == c.now {
			continue
		}
		if c.port < minPort || c.port > maxPort {
			return fmt.Errorf("port %d cannot be used: choose one from %d to %d", c.port, minPort, maxPort)
		}
		if c.port == now.Socks || c.port == now.HTTP {
			continue // the account's other proxy gives it up in the same step
		}
		for _, o := range s.list {
			if c.port == o.Options.ByeDPIPort { // also this account's own
				return fmt.Errorf("port %d is for ByeDPI of the account %q, which keeps it even while it is stopped", c.port, o.Name)
			}
			if c.port == o.Settings.DrivePort { // the same
				return fmt.Errorf("port %d is for the WebDAV proxy of the account %q, which keeps it even while it is off", c.port, o.Name)
			}
			if c.port == o.Settings.PACPort {
				return fmt.Errorf("port %d is for the PAC file of the account %q, which keeps it even while it is off", c.port, o.Name)
			}
			if o.ID != a.ID && (c.port == o.SocksPort || c.port == o.HTTPPort) {
				return fmt.Errorf("port %d is a proxy of the account %q, which keeps it even while it is stopped", c.port, o.Name)
			}
		}
		for _, old := range s.closed {
			if old.Port != c.port || old.Account == a.ID {
				continue
			}
			whose := "an account that was removed"
			if o, err := s.get(old.Account); err == nil {
				whose = fmt.Sprintf("the account %q", o.Name)
			}
			return fmt.Errorf("port %d was a proxy of %s, and it is not certain yet that its tailscaled has ended. "+
				"Try again about three minutes after nothing listens on this port any more, or choose another one", c.port, whose)
		}
		if err := busy(c.port); err != nil {
			return err
		}
	}
	return nil
}
