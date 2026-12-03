package account

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"slices"
)

// LoginPrefs are settings that only tailscaled keeps, and only after a login.
// A restored account keeps them until its first login has worked, which begins
// with them. Keep it comparable. They are also in backups, so each one is
// always written.
type LoginPrefs struct {
	ShieldsUp     bool `json:"shields_up"`
	AcceptRoutes  bool `json:"accept_routes"`
	ExitNodeLAN   bool `json:"exit_node_lan"`
	TailnetDNSOff bool `json:"tailnet_dns_off"`
}

// Prepare returns a new account with free ports, as Add makes it, and saves
// nothing. busy is as in ChoosePorts.
func (s *Store) Prepare(name, controlURL string, busy func(port int) error) (Account, error) {
	name, err := CheckName(name)
	if err != nil {
		return Account{}, err
	}
	if controlURL != "" {
		if err := CheckControlURL(controlURL); err != nil {
			return Account{}, err
		}
	}
	b := make([]byte, idBytes)
	rand.Read(b)
	host, _ := os.Hostname() // without it the name is still good
	a := Account{ID: hex.EncodeToString(b), Name: name, ControlURL: controlURL, NodeName: newNodeName(host, s.list)}
	// SOCKS5 is the main way. The HTTP port is still given, so that turning
	// the proxy on later uses a port that has not changed meanwhile. Accounts
	// from before this have no value, which is on: nothing is changed for them.
	a.Options.HTTPOff = true
	taken := s.taken()
	if a.SocksPort, err = freePort(taken, busy); err == nil {
		a.HTTPPort, err = freePort(taken, busy)
	}
	if err != nil {
		return Account{}, err
	}
	return a, nil
}

// Insert saves an account from Prepare with everything that it has by now, in
// one step.
func (s *Store) Insert(a Account) error {
	taken := s.taken()
	if taken[a.SocksPort] || taken[a.HTTPPort] {
		return fmt.Errorf("port %d or %d was taken in the meantime, try again", a.SocksPort, a.HTTPPort)
	}
	if !goodID(a.ID) || slices.ContainsFunc(s.list, func(o Account) bool { return o.ID == a.ID }) {
		return fmt.Errorf("a new account cannot have the ID %.40q", a.ID)
	}
	return s.save(append(s.List(), a))
}

// GoodID says whether this can be the ID of an account, and so the name of a
// folder that gets deleted.
func GoodID(id string) bool { return goodID(id) }

// Restore changes both in one step.
func (s *Store) Restore(id string, o Options, settings Settings) error {
	return s.change(id, func(a *Account) { a.Options, a.Settings = o, settings })
}

// LoginPrefsUsed forgets them.
func (s *Store) LoginPrefsUsed(id string) error {
	return s.change(id, func(a *Account) { a.LoginPrefs = LoginPrefs{} })
}
