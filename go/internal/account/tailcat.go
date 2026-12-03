package account

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/cat"
	"tailscale.com/tailcfg"
)

// Tailcat is a TailCat tunnel. It belongs to no account. Its secrets are in
// files of their own in its folder, see TailcatSecret.
type Tailcat struct {
	ID   string `json:"id"` // also the name of its folder
	Name string `json:"name"`
	Kind string `json:"kind"` // cat.Client or cat.Server
	// Enabled is what the user wants. A crash does not change it.
	Enabled bool `json:"enabled"`
	// Approved stands for the kill switches that the user saw with the last
	// yes. It is empty if none was on.
	Approved string `json:"approved,omitempty"`
	// Secret is the random end of the names of its files, or "" without any.
	// New secrets get a new one, so they change in one step with the rest.
	Secret string `json:"secret,omitempty"`
	// Region is the number of a relay that must be looked up, or 0 if the
	// address has its details. Relay is what was found, or what it has.
	Region int64               `json:"region,omitempty"`
	Relay  *tailcfg.DERPRegion `json:"relay,omitempty"`

	// Of a client. The ports never change by themselves.
	Forwards    string `json:"forwards,omitempty"` // see cat.ParseForwards
	UDPForwards string `json:"udp_forwards,omitempty"`
	Socks       int    `json:"socks,omitempty"`

	// Of a server, see cat.ParsePorts, cat.CheckAccess and cat.ParseKeys.
	Ports    string `json:"ports,omitempty"`
	UDPPorts string `json:"udp_ports,omitempty"`
	Access   string `json:"access,omitempty"`
	Allow    string `json:"allow,omitempty"`
}

// Listens are the ports here that its process listens on, in TCP or UDP, each
// once. They are closed to every tailnet in both for as long as the tunnel
// exists, also while it is stopped.
func (t Tailcat) Listens() (ports []int) {
	forwards, _ := cat.ParseForwards(t.Forwards) // checked when it was read or saved
	udp, _ := cat.ParseForwards(t.UDPForwards)
	for _, f := range append(forwards, udp...) {
		if !slices.Contains(ports, f.Listen) {
			ports = append(ports, f.Listen)
		}
	}
	if t.Socks != 0 && !slices.Contains(ports, t.Socks) {
		ports = append(ports, t.Socks)
	}
	return ports
}

// Targets are the TCP ports of this computer that a server leads to. Other
// programs listen there.
func (t Tailcat) Targets() []int {
	ports, _ := cat.ParsePorts(t.Ports) // checked like the forwards
	return ports
}

// UDPTargets are those in UDP.
func (t Tailcat) UDPTargets() []int {
	ports, _ := cat.ParsePorts(t.UDPPorts)
	return ports
}

// AllTargets are those of both, each once.
func (t Tailcat) AllTargets() []int {
	all := append(t.Targets(), t.UDPTargets()...)
	slices.Sort(all)
	return slices.Compact(all)
}

// check is for what is read and for what is saved. Without it, a port could
// be open to a tailnet only because the file cannot be understood.
func (t Tailcat) check() error {
	if !goodID(t.ID) {
		return fmt.Errorf("bad ID %.40q", t.ID)
	}
	for _, ports := range []string{t.Ports, t.UDPPorts} {
		if _, err := cat.ParsePorts(ports); err != nil {
			return err
		}
	}
	for _, forwards := range []string{t.Forwards, t.UDPForwards} {
		if _, err := cat.ParseForwards(forwards); err != nil {
			return err
		}
	}
	if t.Socks < 0 || t.Socks > maxPort {
		return fmt.Errorf("bad port %d", t.Socks)
	}
	if t.Secret != "" && strings.ContainsFunc(t.Secret, func(r rune) bool { return !isSecretName(r) }) {
		return errors.New("bad name of its secrets")
	}
	return nil
}

func isSecretName(r rune) bool { return r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' }

// NewID is for a new tunnel or account.
func NewID() string {
	b := make([]byte, idBytes)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// Tailcats is tailcat.json. Its methods are not safe for concurrent use.
type Tailcats struct {
	path string
	list []Tailcat
}

type tailcatFile struct {
	Version int       `json:"version"`
	Tunnels []Tailcat `json:"tunnels"`
}

// OpenTailcats reads the list. What cannot be understood is an error, as in
// Open: nobody would know which ports must stay closed.
func OpenTailcats(root string) (*Tailcats, error) {
	s := &Tailcats{path: filepath.Join(root, "tailcat.json")}
	b, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	var f tailcatFile
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("%s: %w", s.path, err)
	}
	if f.Version != formatVersion {
		return nil, fmt.Errorf("%s has format %d, this version reads %d", s.path, f.Version, formatVersion)
	}
	seen := map[string]bool{}
	for _, t := range f.Tunnels {
		err := t.check()
		if err == nil && seen[t.ID] {
			err = errors.New("it is there twice")
		}
		if err != nil {
			return nil, fmt.Errorf("%s: the tunnel %.40q: %w", s.path, t.ID, err)
		}
		seen[t.ID] = true
	}
	s.list = f.Tunnels
	return s, nil
}

func (s *Tailcats) List() []Tailcat { return slices.Clone(s.list) }

// Get returns fs.ErrNotExist if there is no such tunnel.
func (s *Tailcats) Get(id string) (Tailcat, error) {
	i := slices.IndexFunc(s.list, func(t Tailcat) bool { return t.ID == id })
	if i < 0 {
		return Tailcat{}, fs.ErrNotExist
	}
	return s.list[i], nil
}

// Put adds a tunnel or replaces the one with its ID.
func (s *Tailcats) Put(t Tailcat) error {
	if err := t.check(); err != nil {
		return err
	}
	list := s.List()
	if i := slices.IndexFunc(list, func(old Tailcat) bool { return old.ID == t.ID }); i >= 0 {
		list[i] = t
	} else {
		list = append(list, t)
	}
	return s.save(list)
}

func (s *Tailcats) Remove(id string) error {
	return s.save(slices.DeleteFunc(s.List(), func(t Tailcat) bool { return t.ID == id }))
}

func (s *Tailcats) save(list []Tailcat) error {
	b, err := json.MarshalIndent(tailcatFile{formatVersion, list}, "", "  ")
	if err != nil {
		return err
	}
	if err := WriteFile(s.path, b); err != nil {
		return err
	}
	s.list = list
	return nil
}

// TailcatSecret is in a file of its own, and so is TailcatSocks. Never print
// one.
type TailcatSecret struct {
	Address string `json:"address"` // the server's, also if that is this one
	Key     string `json:"key"`     // this side's private key
	PSK     string `json:"psk,omitempty"`
}

// TailcatSocks is what the SOCKS5 proxy of a client asks for.
type TailcatSocks struct {
	User     string `json:"user"`
	Password string `json:"password"`
}

// The names of both files end with Tailcat.Secret.
const (
	tailcatSecretName = "secret-"
	tailcatSocksName  = "socks-"
)

// WriteTailcatSecrets writes them with a new name, which it returns. They are
// used once that is in tailcat.json.
func WriteTailcatSecrets(dir string, secret TailcatSecret, socks TailcatSocks) (name string, err error) {
	name = rand.Text()
	for _, f := range []struct {
		name  string
		value any
	}{{tailcatSecretName, secret}, {tailcatSocksName, socks}} {
		b, err := json.Marshal(f.value)
		if err == nil {
			err = WriteSecret(dir, f.name+name, string(b))
		}
		if err != nil {
			// Only the new ones: the old ones are still in use.
			return "", errors.Join(err, WriteSecret(dir, tailcatSecretName+name, ""), WriteSecret(dir, tailcatSocksName+name, ""))
		}
	}
	return name, nil
}

// ReadTailcatSecrets never repeats a part of a file in its error.
func ReadTailcatSecrets(dir, name string) (secret TailcatSecret, socks TailcatSocks, err error) {
	if name == "" {
		return secret, socks, errors.New("the tunnel has no secrets yet")
	}
	for _, f := range []struct {
		name string
		to   any
	}{{tailcatSecretName, &secret}, {tailcatSocksName, &socks}} {
		text, err := ReadSecret(dir, f.name+name)
		if err != nil {
			return TailcatSecret{}, TailcatSocks{}, err
		}
		if json.Unmarshal([]byte(text), f.to) != nil {
			return TailcatSecret{}, TailcatSocks{}, errors.New("the file with the tunnel's secrets is missing or damaged")
		}
	}
	return secret, socks, nil
}

// CleanTailcatSecrets deletes every secret but the ones with this name, also
// those that a crash has left, even half a file.
func CleanTailcatSecrets(dir, keep string) error {
	files, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	errs := []error{err}
	for _, f := range files {
		is := func(prefix string) bool {
			name, ok := strings.CutPrefix(f.Name(), prefix)
			return ok && (keep == "" || name != keep)
		}
		if is(tailcatSecretName) || is(tailcatSocksName) || strings.HasPrefix(f.Name(), ".tmp-") {
			errs = append(errs, os.Remove(filepath.Join(dir, f.Name())))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("old secrets of a TailCat tunnel could not be deleted: %w", err)
	}
	return nil
}
