package dnsbridge

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
)

// Settings are for the whole app. A missing value is the default. The port is
// written when the bridge is first turned on, and then never changes by itself.
type Settings struct {
	On      bool   `json:"on,omitempty"`
	Account string `json:"account,omitempty"`
	Address string `json:"address,omitempty"`
	Port    int    `json:"port,omitempty"`
}

func (s Settings) host() string {
	if s.Address == "" {
		return DefaultAddress
	}
	return s.Address
}

func (s Settings) port() int {
	if s.Port == 0 {
		return DefaultPort
	}
	return s.Port
}

// Listen is host:port as it is opened.
func (s Settings) Listen() string { return net.JoinHostPort(s.host(), strconv.Itoa(s.port())) }

// Outside says that others than this computer may be able to use it.
func (s Settings) Outside() bool {
	ip, err := netip.ParseAddr(s.host())
	return err != nil || !ip.IsLoopback()
}

// CheckAddress returns an address in its one form. Only an IP address is
// taken, and "localhost" for 127.0.0.1: no name is looked up here.
func CheckAddress(text string) (string, error) {
	text = strings.TrimSpace(text)
	if strings.EqualFold(text, "localhost") {
		return DefaultAddress, nil
	}
	ip, err := netip.ParseAddr(text)
	if err != nil || ip.Zone() != "" {
		return "", errors.New("the address must be an IP address such as 127.0.0.1")
	}
	return ip.Unmap().String(), nil
}

func CheckPort(port int) error {
	if port < 1 || port > 65535 {
		return errors.New("the port must be a number from 1 to 65535")
	}
	return nil
}

// Check says whether the stored settings can be used.
func (s Settings) Check() error {
	if _, err := CheckAddress(s.host()); err != nil {
		return err
	}
	return CheckPort(s.port())
}

// Store keeps the settings in one file of the data folder.
type Store struct{ path string }

func OpenStore(root string) *Store { return &Store{path: filepath.Join(root, "dns-bridge.json")} }

// Load returns none if there is no file. A file that cannot be read is an
// error, and never the same as "off".
func (s *Store) Load() (Settings, error) {
	b, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return Settings{}, nil
	}
	if err != nil {
		return Settings{}, err
	}
	var v Settings
	if json.Unmarshal(b, &v) != nil {
		return Settings{}, fmt.Errorf("%s is damaged; turn the DNS bridge on again to write it anew", s.path)
	}
	return v, v.Check()
}

func (s *Store) Save(v Settings) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = account.WriteDurable(s.path, b)
	return err
}
