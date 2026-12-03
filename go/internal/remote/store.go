package remote

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// Identity is who this computer is for the devices: its stable node ID, which
// means something only together with the control server. With another one, a
// token belongs to nobody here.
type Identity struct {
	Self    string `json:"self"`
	Control string `json:"control"`
}

// Record is a pairing with its token, so it must never be shown or logged.
type Record struct {
	protocol.RemoteDevice
	Identity
	Token string `json:"token"`
}

// Store has one file for each pairing of an account. Only the user can read
// them. The name is the node ID in hex: there are file systems on which IDs
// that differ only in their case would be the same name.
type Store struct {
	account string // the account's folder
	mu      sync.Mutex
	count   atomic.Int32
}

// OpenStore also deletes what a save that was cut short has left.
func OpenStore(account string) (*Store, error) {
	s := &Store{account: account}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.names()
	return s, err
}

// Count is how many pairings there are. Without a store there are none.
func (s *Store) Count() int {
	if s == nil {
		return 0
	}
	return int(s.count.Load())
}

const suffix = ".json"

func (s *Store) dir() string { return filepath.Join(s.account, "remote") }

func (s *Store) path(node string) string {
	return filepath.Join(s.dir(), hex.EncodeToString([]byte(node))+suffix)
}

// names returns the files' names, and needs mu. So what is being saved is
// always from a layer that has ended. It may have a token.
func (s *Store) names() (names []string, err error) {
	all, err := os.ReadDir(s.dir())
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	for _, e := range all {
		if strings.HasPrefix(e.Name(), ".tmp-") {
			err = errors.Join(err, remove(filepath.Join(s.dir(), e.Name())))
		} else if strings.HasSuffix(e.Name(), suffix) {
			names = append(names, e.Name())
		}
	}
	s.count.Store(int32(len(names)))
	return names, err
}

func remove(path string) error {
	if err := os.Remove(path); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// errDamaged is for a file that is no pairing. The error must not have
// anything of what is in it.
var errDamaged = errors.New("it is damaged")

func read(path string) (r Record, err error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return r, err
	}
	if json.Unmarshal(b, &r) != nil || !isToken(r.Token) || !IsNodeID(r.Node) ||
		filepath.Base(path) != hex.EncodeToString([]byte(r.Node))+suffix {
		return Record{}, errDamaged
	}
	return r, nil
}

// Put saves a pairing in place of an earlier one with the same device. It does
// not make the account's folder: the account may have been removed meanwhile.
func (s *Store) Put(r Record) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !IsNodeID(r.Node) || !isToken(r.Token) || r.Self == "" {
		return errDamaged
	}
	if err := os.Mkdir(s.dir(), 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	b, err := json.Marshal(r)
	if err == nil {
		err = account.WriteFile(s.path(r.Node), b)
	}
	_, nerr := s.names() // for the count
	return errors.Join(err, nerr)
}

// Get returns the pairing of this identity. What can't be one is deleted.
func (s *Store) Get(node string, id Identity) (Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !IsNodeID(node) {
		return Record{}, Refuse(protocol.RemoteNoPeer, "")
	}
	r, err := read(s.path(node))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return Record{}, Refuse(protocol.RemoteNotPaired, "")
	case errors.Is(err, errDamaged), err == nil && r.Identity != id:
		err = remove(s.path(node))
		_, nerr := s.names()
		if err = errors.Join(err, nerr); err != nil {
			return Record{}, err
		}
		return Record{}, Refuse(protocol.RemoteNotPaired, "")
	case err != nil:
		return Record{}, err
	}
	return r, nil
}

// Token is whose pairing Remove is to delete, whoever we are now. It must not
// be sent: only Get says whether it may be. A file that can't be a pairing is
// deleted here, and then, or without one, the token is empty.
func (s *Store) Token(node string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := read(s.path(node))
	if errors.Is(err, errDamaged) {
		err = remove(s.path(node))
		_, nerr := s.names()
		err = errors.Join(err, nerr)
	}
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	return r.Token, err
}

// Remove deletes a pairing, but not a newer one: an answer to the old token
// says nothing about the new one.
func (s *Store) Remove(node, token string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := read(s.path(node))
	if errors.Is(err, fs.ErrNotExist) || err == nil && r.Token != token {
		return nil
	}
	err = remove(s.path(node))
	_, nerr := s.names()
	return errors.Join(err, nerr)
}

// Keep deletes all pairings but those of this identity.
func (s *Store) Keep(id Identity) (deleted int, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	names, err := s.names()
	for _, name := range names {
		path := filepath.Join(s.dir(), name)
		r, rerr := read(path)
		switch {
		case rerr == nil && r.Identity == id:
		case rerr == nil, errors.Is(rerr, errDamaged):
			if rerr = remove(path); rerr == nil {
				deleted++
			}
			err = errors.Join(err, rerr)
		default:
			err = errors.Join(err, rerr)
		}
	}
	_, nerr := s.names()
	return deleted, errors.Join(err, nerr)
}

// Clear deletes all pairings.
func (s *Store) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	err := os.RemoveAll(s.dir())
	_, nerr := s.names()
	return errors.Join(err, nerr)
}

// List returns all pairings without their tokens.
func (s *Store) List() (l protocol.RemoteList) {
	s.mu.Lock()
	defer s.mu.Unlock()
	names, err := s.names()
	l.Devices = []protocol.RemoteDevice{}
	for _, name := range names {
		r, rerr := read(filepath.Join(s.dir(), name))
		if rerr != nil {
			err = errors.Join(err, fmt.Errorf("%s: %w", name, rerr))
			continue
		}
		l.Devices = append(l.Devices, r.RemoteDevice)
	}
	slices.SortFunc(l.Devices, func(a, b protocol.RemoteDevice) int {
		return strings.Compare(a.Name+"\x00"+a.Node, b.Name+"\x00"+b.Node)
	})
	if err != nil {
		l.Problem = err.Error()
	}
	return l
}
