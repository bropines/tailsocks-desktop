package managed

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/remote"
)

// The pairings on disk, as in appctr/remote_store.go. The file has only the
// SHA-256 of each token. Nobody gets in because of a damaged file, or of one
// that cannot be written and so may miss the last removal.
//
// What lets a device in is on disk first, or it does not exist. What was
// removed must not come back: if the file cannot be replaced, it is written
// over or deleted. If even that fails, the removal only holds for as long as
// this layer runs. It is shown and tried again, and nothing new is let in.
//
// A guest's time goes by the clock since the start of the computer, which no
// change of the date moves. After another start it can only be less than when
// the file was last written: what the date says, or that. So a wrong date
// never makes it longer, and the time that the computer was off counts if the
// date is right.

const (
	storeVersion = 1
	maxEvents    = 100
	touchEvery   = 10 * time.Minute // how often a file in use is written anyway
	retryEvery   = 5 * time.Second
	maxName      = 64
	maxLogin     = 128
	maxDetail    = 160
)

// Identity is which node of which account and control server this computer
// is. A pairing is only for that one.
type Identity struct {
	Account string `json:"account"`
	Node    string `json:"node"`
	Control string `json:"control"`
}

type pairing struct {
	Node     string `json:"nodeId"`
	User     int64  `json:"userId"`
	Login    string `json:"login,omitempty"`
	Name     string `json:"name"`
	Class    string `json:"class"`
	Created  int64  `json:"created"` // Unix time, for people
	Expires  int64  `json:"expires"` // the same, 0 is never
	LastUsed int64  `json:"lastUsed,omitempty"`
	Hash     string `json:"tokenSha256"`
	// The deadline by the other clock, and what was left at the last write.
	Boot         string `json:"boot,omitempty"`
	BootDeadline int64  `json:"bootDeadline,omitempty"`
	Left         int64  `json:"left,omitempty"`
}

type data struct {
	Version int `json:"version"`
	// Off wins over an "on" in accounts.json. It is also true without a file
	// that is whole and can be written: a full disk can leave nothing else of
	// an "off", see save.
	Off      bool                    `json:"off,omitempty"`
	Identity Identity                `json:"identity,omitzero"`
	Access   access                  `json:"access,omitzero"`
	Pairings []pairing               `json:"pairings"`
	Events   []protocol.ManagedEvent `json:"events,omitempty"`
	// Last is the number of the last event. The user has seen all up to Seen,
	// and of the later ones those in SeenToo.
	Last    int64   `json:"last"`
	Seen    int64   `json:"seen"`
	SeenToo []int64 `json:"seenToo,omitempty"`
}

type store struct {
	path  string
	clock Clock
	data  data

	savedAt, triedAt time.Duration
	unsaved          bool // the file is not what is here
	owed             bool // and it still has something that was removed
	missing          bool // there was no file at the start
	problem          error
}

func openStore(path string, clock Clock) *store {
	s := &store{path: path, clock: clock, data: data{Version: storeVersion, Off: true}}
	_, s.savedAt = clock.Boot()
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		s.missing = true
		return s
	}
	if err == nil {
		err = s.decode(b)
	}
	if err != nil {
		s.data = data{Version: storeVersion, Off: true}
		s.unsaved = true
		s.owed = os.Rename(path, path+".corrupt") != nil
		s.problem = fmt.Errorf("the pairings cannot be read, so there are none: %w", err)
		s.add(protocol.ManagedEvent{Op: protocol.ManagedReset, Detail: "unreadable"})
		return s
	}
	f, err := os.OpenFile(path, os.O_WRONLY, 0) // this changes nothing
	if err != nil {
		s.data.Off, s.data.Pairings, s.data.Access = true, nil, access{}
		s.unsaved, s.owed = true, true
		s.problem = fmt.Errorf("the pairings cannot be written, so there are none: %w", err)
		s.add(protocol.ManagedEvent{Op: protocol.ManagedReset, Detail: "not_writable"})
		return s
	}
	f.Close()
	s.rebase()
	return s
}

// decode drops a pairing that is not whole. Anything else is an error.
func (s *store) decode(b []byte) error {
	var d data
	if err := json.Unmarshal(b, &d); err != nil {
		return err
	}
	if d.Version != storeVersion {
		return fmt.Errorf("its version is %d, not %d", d.Version, storeVersion)
	}
	seen := map[string]bool{}
	d.Pairings = slices.DeleteFunc(d.Pairings, func(p pairing) bool {
		class := classOf(p.Class)
		bad := !remote.IsNodeID(p.Node) || seen[p.Node] || class == Nobody || !isHash(p.Hash) ||
			p.Expires < 0 || class == Guest && p.Expires == 0
		seen[p.Node] = true
		return bad
	})
	for n := range d.Pairings {
		p := &d.Pairings[n]
		p.Name, p.Login = remote.Clean(p.Name, maxName), remote.Clean(p.Login, maxLogin)
	}
	if n := len(d.Events); n > maxEvents {
		d.Events = d.Events[n-maxEvents:]
	}
	s.data = d
	return nil
}

// rebase moves the deadlines of another start of the computer to this one.
func (s *store) rebase() {
	boot, up := s.clock.Boot()
	now := s.clock.Now().Unix()
	for n := range s.data.Pairings {
		p := &s.data.Pairings[n]
		if p.Expires == 0 || p.Boot == boot {
			continue
		}
		left := max(min(p.Expires-now, p.Left, int64(guestTime/time.Second)), 0)
		p.Boot, p.BootDeadline, p.Left = boot, int64(up/time.Second)+left, left
	}
}

// arm gives a pairing its time from now on. 0 is until it is removed.
func (s *store) arm(p *pairing, d time.Duration) {
	now := s.clock.Now()
	p.Created = now.Unix()
	if d <= 0 {
		return
	}
	boot, up := s.clock.Boot()
	p.Expires, p.Boot = now.Add(d).Unix(), boot
	p.BootDeadline, p.Left = int64((up+d)/time.Second), int64(d/time.Second)
}

// left is in seconds, -1 until it is removed.
func (s *store) left(p *pairing) int64 {
	if p.Expires == 0 {
		return -1
	}
	_, up := s.clock.Boot()
	return max(p.BootDeadline-int64(up/time.Second), 0)
}

// expire removes the pairings whose time is over and returns them.
func (s *store) expire() (gone []pairing) {
	s.data.Pairings = slices.DeleteFunc(s.data.Pairings, func(p pairing) bool {
		over := s.left(&p) == 0
		if over {
			gone = append(gone, p)
		}
		return over
	})
	return gone
}

func (s *store) find(node string) *pairing {
	n := slices.IndexFunc(s.data.Pairings, func(p pairing) bool { return p.Node == node })
	if n < 0 || node == "" {
		return nil
	}
	return &s.data.Pairings[n]
}

// put replaces the pairing of the same device, whose token then ends.
func (s *store) put(p pairing) {
	if old := s.find(p.Node); old != nil {
		*old = p
		return
	}
	s.data.Pairings = append(s.data.Pairings, p)
}

func (s *store) remove(node string) (p pairing, found bool) {
	if old := s.find(node); old != nil {
		p, found = *old, true
		s.data.Pairings = slices.DeleteFunc(s.data.Pairings, func(p pairing) bool { return p.Node == node })
	}
	return p, found
}

// save writes everything. With removal the file must lose what it has too
// much, if necessary together with the rest of it: then nil only means that.
// Without, nil always means that all of it is on the disk, also if an earlier
// removal is owed and is done by this.
func (s *store) save(removal bool) error {
	_, up := s.clock.Boot()
	s.triedAt = up
	for n := range s.data.Pairings {
		if p := &s.data.Pairings[n]; p.Expires != 0 {
			p.Left = s.left(p)
		}
	}
	if s.data.Pairings == nil {
		s.data.Pairings = []pairing{}
	}
	b, err := json.MarshalIndent(s.data, "", "\t")
	if err == nil {
		err = account.WriteFile(s.path, b)
	}
	if err == nil {
		s.savedAt, s.unsaved, s.owed, s.problem = up, false, false, nil
		if d, err := os.Open(filepath.Dir(s.path)); err == nil { // its new name too, where that is possible
			d.Sync()
			d.Close()
		}
		return nil
	}
	s.unsaved, s.problem = true, fmt.Errorf("the pairings cannot be written: %w", err)
	if !removal && !s.owed {
		return err
	}
	s.owed = true
	f, openErr := os.OpenFile(s.path, os.O_WRONLY|os.O_TRUNC, 0)
	if openErr == nil { // now it is empty, and cannot be read before it is whole
		_, writeErr := f.Write(b)
		if errors.Join(writeErr, f.Sync(), f.Close()) == nil {
			s.savedAt, s.unsaved, s.owed, s.problem = up, false, false, nil
			return nil
		}
		if removal {
			s.owed = false
			return nil
		}
		return err // it may have what its caller takes back now
	}
	if rmErr := os.Remove(s.path); rmErr == nil || errors.Is(rmErr, fs.ErrNotExist) {
		s.owed = false
		if removal {
			return nil
		}
	}
	return err
}

// flush tries a write that has failed again, but not too often.
func (s *store) flush() {
	if _, up := s.clock.Boot(); s.unsaved && up-s.triedAt >= retryEvery {
		s.save(false) // also a removal, if one is owed
	}
}

func (s *store) stale() bool {
	_, up := s.clock.Boot()
	return up-s.savedAt >= touchEvery
}

func newToken() (token, hash string) {
	var b [32]byte
	rand.Read(b[:]) // never fails
	token = base64.RawURLEncoding.EncodeToString(b[:])
	return token, hashToken(token)
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func isHash(s string) bool {
	b, err := hex.DecodeString(s)
	return err == nil && len(b) == sha256.Size
}

// matches takes the same time whatever is wrong.
func matches(token, hash string) bool {
	return token != "" && len(token) <= 128 && subtle.ConstantTimeCompare([]byte(hashToken(token)), []byte(hash)) == 1
}

func newCode() string {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000)) // each one is as likely
	if err != nil {
		panic(err) // crypto/rand never fails
	}
	return fmt.Sprintf("%06d", n)
}

func sameCode(a, b string) bool {
	return len(a) == len(b) && subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

func isCode(s string) bool {
	if len(s) != 6 {
		return false
	}
	for _, c := range []byte(s) {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
