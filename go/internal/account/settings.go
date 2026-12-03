package account

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

const (
	// DefaultRestarts is how often in a row a tailscaled that ends is started
	// again before the user decides.
	DefaultRestarts = 5
	MaxRestarts     = 99
	noLimit         = -1 // as it is stored: 0 is the default
)

// Settings of an account that only the layer uses, or that tailscaled follows
// without a restart. A missing value is the default. Keep it comparable.
type Settings struct {
	// PACPort is reserved for the account after PAC is first enabled and is
	// kept even when it is off. Its other settings do not need a daemon restart.
	PACPort    int      `json:"pac_port,omitempty"`
	PACOn      OnlyTrue `json:"pac_on,omitempty"`
	PACDomains string   `json:"pac_domains,omitempty"`
	PACCGNAT   bool     `json:"pac_cgnat,omitempty"`
	// TrustedOn disconnects in the networks in TrustedNetworks. A missing
	// setting is off. Entries are newline-separated identities of the reader.
	TrustedOn       bool   `json:"trusted_on,omitempty"`
	TrustedNetworks string `json:"trusted_networks,omitempty"`
	// Restarts is 0 for DefaultRestarts, see RestartLimit.
	Restarts int `json:"restarts,omitempty"`
	// OpenSocks and OpenHTTP let the devices of this account's tailnet use
	// this account's proxies. Those of other accounts always stay closed.
	OpenSocks bool `json:"open_socks,omitempty"`
	OpenHTTP  bool `json:"open_http,omitempty"`
	// Strict closes every other port of this computer to the tailnet, except
	// OpenPorts, which are from ParsePorts.
	Strict    bool   `json:"strict,omitempty"`
	OpenPorts string `json:"open_ports,omitempty"`
	// OpenUDP: an open SOCKS5 proxy does not check from which device of the
	// tailnet the UDP comes. Other accounts are not affected.
	OpenUDP OnlyTrue `json:"open_udp,omitempty"`
	// StopIfOpen stops the account if closing something to the tailnet
	// cannot be confirmed, see reachstop.go in the supervisor.
	StopIfOpen      bool     `json:"stop_if_open,omitempty"`
	ManagedPortOpen OnlyTrue `json:"managed_port_open,omitempty"`

	// DriveOn opens the WebDAV proxy for Taildrive on 127.0.0.1, see
	// driveproxy.go in the supervisor. A damaged value leaves it closed.
	DriveOn OnlyTrue `json:"drive_on,omitempty"`
	// DrivePort is 0 until it was first on. Then the account keeps it, also
	// while it is off. It only changes if the user wants another one.
	DrivePort int `json:"drive_port,omitempty"`
	// DriveAuth is the random name of the file with its password, "" before
	// there is one.
	DriveAuth string `json:"drive_auth,omitempty"`
	// DriveReadOnly lets it change nothing. Android's proxy has no such
	// setting and can write.
	DriveReadOnly bool `json:"drive_read_only,omitempty"`
	// DriveRedirects lets devices send the programs that use it elsewhere.
	DriveRedirects OnlyTrue `json:"drive_redirects,omitempty"`
	// DriveAnyPages adds no policy for browsers to what devices answer.
	DriveAnyPages OnlyTrue `json:"drive_any_pages,omitempty"`

	// ExitDirectAuto goes direct by itself while the selected exit node is
	// gone, and only while the kill switch is certainly off, see exitdirect.go
	// in the supervisor. A damaged value leaves it off.
	ExitDirectAuto OnlyTrue `json:"exit_direct_auto,omitempty"`
}

// OnlyTrue turns a protection off. Any stored value except true, also a
// damaged one, leaves the protection on.
type OnlyTrue bool

func (o *OnlyTrue) UnmarshalJSON(b []byte) error {
	*o = string(b) == "true"
	return nil
}

// RestartLimit is 0 for no limit, as on Android.
func (s Settings) RestartLimit() int {
	switch {
	case s.Restarts == 0:
		return DefaultRestarts
	case s.Restarts < 0:
		return 0
	}
	return s.Restarts
}

// SetRestartLimit is the opposite of RestartLimit.
func (s *Settings) SetRestartLimit(n int) error {
	if n < 0 || n > MaxRestarts {
		return fmt.Errorf("the number of restarts must be from 0 to %d", MaxRestarts)
	}
	s.Restarts = n
	if n == 0 {
		s.Restarts = noLimit
	}
	return nil
}

// Port is a port of this computer, TCP unless UDP is set.
type Port struct {
	UDP    bool
	Number int
}

// ParsePorts reads ports as a person enters them, like "5555, udp:1234", and
// also returns them in one form. tailscaled closes everything if it finds a
// line that it does not know, so nothing wrong may get through.
func ParsePorts(text string) (string, []Port, error) {
	var ports []Port
	for _, word := range strings.FieldsFunc(text, func(r rune) bool { return r == ',' || r == ';' || unicode.IsSpace(r) }) {
		proto, number, found := strings.Cut(strings.ToLower(word), ":")
		if !found {
			proto, number = "tcp", proto
		}
		n, err := strconv.ParseUint(number, 10, 16)
		if err != nil || n == 0 || proto != "tcp" && proto != "udp" {
			return "", nil, fmt.Errorf("%.40q is not a port: use a number like 5555, or udp:1234", word)
		}
		if p := (Port{proto == "udp", int(n)}); !slices.Contains(ports, p) {
			ports = append(ports, p)
		}
	}
	words := make([]string, len(ports))
	for i, p := range ports {
		words[i] = strconv.Itoa(p.Number)
		if p.UDP {
			words[i] = "udp:" + words[i]
		}
	}
	return strings.Join(words, ","), ports, nil
}

func (s *Store) SetSettings(id string, settings Settings) error {
	return s.change(id, func(a *Account) { a.Settings = settings })
}
