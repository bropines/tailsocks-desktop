// Package cat is what tailsocksd and tailsocks-cat say to each other.
//
// tailsocks-cat is a program of its own, one process for each TailCat tunnel:
// traffic must not pass through the layer, a tunnel outlives it, and the
// library turns off package netns for its whole process. This package does
// not need that library, so the layer does not have it either.
//
// The layer starts "tailsocks-cat run --dir=DIR --socket=ADDRESS", records the
// process, and only then writes one line with a Config to its standard input.
// The program listens and connects nowhere before that. If the input ends
// without the line, it ends too. So there is no tunnel without a record. It
// also holds the lock file in DIR from before it reads the line until its end,
// however it ends. So whoever can take that lock knows for certain that no
// process has the ports of this tunnel.
//
// At ADDRESS, an address of package ipc, it sends its Status, one line for
// each change, to everybody who connects. Only this user can.
package cat

import (
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/bropines/tailsocks-desktop/go/internal/redact"
	"tailscale.com/tailcfg"
	"tailscale.com/types/key"
)

// Kinds of tunnels.
const (
	Client = "client" // listens here and goes to a server
	Server = "server" // lets clients reach ports of this computer
)

// Who may use a server. There is no default, and an empty list of keys is
// never "anyone".
const (
	Listed = "listed"
	Anyone = "anyone"
)

// The commands of tailsocks-cat. All but Run read one JSON value from the
// standard input, write one to the standard output, and end.
const (
	Run    = "run"
	Read   = "address" // AddressRequest -> AddressInfo; connects to nothing
	Lookup = "lookup"  // LookupRequest -> tailcfg.DERPRegion; asks Site
	Create = "create"  // LookupRequest -> ServerKey; asks Site and its relays
)

// Arguments of Run. They are no secrets.
const (
	DirArg    = "--dir="
	SocketArg = "--socket="
)

// Site has the list of relays. It is only asked after a click that names it.
// It is protocol.TailcatSite.
const (
	Site   = "tailcat.dev"
	MapURL = "https://" + Site + "/derpmap.json"
)

const (
	// MaxLine is more than any Config needs.
	MaxLine = 64 << 10
	// MaxAddress is for a tunnel's address, which is from outside. One with
	// the details of two relays has some hundred bytes.
	MaxAddress = 4 << 10
	// LockName is the lock file in the folder of a tunnel.
	LockName = "lock"

	maxNodes = 8
	maxItems = 64 // forwards, ports or keys, of each protocol
	maxName  = 255
	maxError = 300
)

// Config holds secrets. It is only ever written to the standard input.
type Config struct {
	Kind string `json:"kind"`
	// Key is this side's private key, "privkey:…".
	Key string `json:"key"`
	// Relay is for an address that only has the number of one. The program
	// never looks for it.
	Relay *tailcfg.DERPRegion `json:"relay,omitempty"`

	// Of a client. Socks is a port, or 0 for none.
	Address       string    `json:"address,omitempty"`
	Forwards      []Forward `json:"forwards,omitempty"`
	Socks         int       `json:"socks,omitempty"`
	SocksUser     string    `json:"socks_user,omitempty"`
	SocksPassword string    `json:"socks_password,omitempty"`
	// UDPForwards go from UDP ports of 127.0.0.1 here. A TCP forward may
	// have the same port.
	UDPForwards []Forward `json:"udp_forwards,omitempty"`
	// UDPRelays begins the names of the files that stand for the random UDP
	// ports of SOCKS5, one for each, with the port after it. Every daemon of
	// the accounts closes such a port to its tailnet (udp_relays.go in the
	// core). Without it SOCKS5 refuses UDP.
	UDPRelays string `json:"udp_relays,omitempty"`

	// Of a server. PSK is its pre-shared key, "psk:…", and Ports are on
	// 127.0.0.1 here.
	PSK   string `json:"psk,omitempty"`
	Ports []int  `json:"ports,omitempty"`
	// UDPPorts are UDP ports on 127.0.0.1 here.
	UDPPorts []int    `json:"udp_ports,omitempty"`
	Access   string   `json:"access,omitempty"`
	Allow    []string `json:"allow,omitempty"`
}

// States of a process. Other states of a tunnel are only known to the layer.
const (
	StateStarting  = "starting"
	StateConnected = "connected" // a client whose server has answered
	StateNoAnswer  = "no_answer" // a client whose server does not; it asks again
	// StateServing is a server that runs. Whether it has reached its relay is
	// not known until a client connects.
	StateServing = "serving"
)

// What Status.Path can be. "" is not known.
const (
	PathDirect = "direct"
	PathRelay  = "relay"
)

// Status is comparable and holds no secrets.
type Status struct {
	PID   int    `json:"pid"`
	State string `json:"state"`
	// Error is the last one, also while it works. It comes from Clean.
	Error     string `json:"error,omitempty"`
	Path      string `json:"path,omitempty"`
	LatencyMS int    `json:"latency_ms,omitempty"`
	Active    int    `json:"active,omitempty"` // open connections
	Served    int    `json:"served,omitempty"` // all of them so far
	// Clients are the clients of a server that have open connections. It is 0
	// with open connections if that is not certain, as it always is from an
	// older program. Others may be connected too: WireGuard has no such state.
	Clients int `json:"clients,omitempty"`
}

type AddressRequest struct {
	Address string `json:"address"`
}

// AddressInfo is what an address says without its secrets. It is from outside.
type AddressInfo struct {
	// Region is the number of a relay of Site, if the address has no more.
	Region int64               `json:"region,omitempty"`
	Relay  *tailcfg.DERPRegion `json:"relay,omitempty"`
}

// LookupRequest is for Lookup and Create. Only tests give another Map.
type LookupRequest struct {
	Region int64  `json:"region,omitempty"`
	Map    string `json:"map,omitempty"`
}

// ServerKey is a new identity. All of it but Relay is secret.
type ServerKey struct {
	Private string              `json:"private"`
	PSK     string              `json:"psk"`
	Address string              `json:"address"`
	Relay   *tailcfg.DERPRegion `json:"relay"`
}

// Forward goes from a port of 127.0.0.1 here to a port of the server or, if
// that is an exit node, to Target behind it.
type Forward struct {
	Listen int            `json:"listen"`
	Port   int            `json:"port,omitempty"`
	Target netip.AddrPort `json:"target,omitzero"`
}

// To is where it goes, for a person.
func (f Forward) To() string {
	if f.Target.IsValid() {
		return f.Target.String()
	}
	return strconv.Itoa(f.Port)
}

// FormatForwards is the opposite of ParseForwards.
func FormatForwards(all []Forward) string {
	var out []string
	for _, f := range all {
		text := f.To()
		if f.Target.IsValid() || f.Port != f.Listen {
			text = strconv.Itoa(f.Listen) + ":" + text
		}
		out = append(out, text)
	}
	return strings.Join(out, ", ")
}

func fields(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == ',' || unicode.IsSpace(r) })
}

func port(s string) (int, bool) {
	p, err := strconv.ParseUint(s, 10, 16)
	return int(p), err == nil && p != 0
}

// quote is for something in an error that a person has typed. It may be a
// secret in the wrong field.
func quote(s string) string {
	if r := []rune(s); len(r) > 24 {
		s = string(r[:8]) + "…"
	}
	return strconv.Quote(Clean(s))
}

// ParseForwards reads them as "tailcat forward" does, separated by commas or
// spaces. It is tcParseMappings of Android's appctr/tailcat.go (c2224f4b),
// but port 0 is an error, because a port never changes by itself:
//
//	8080                    127.0.0.1:8080 to port 8080 of the server
//	18080:8080              127.0.0.1:18080 to port 8080 of the server
//	3001:192.168.1.5:3001   through a server that is an exit node
//	5555:[fd7a::1]:5555     the same with IPv6
func ParseForwards(s string) ([]Forward, error) {
	var out []Forward
	for _, spec := range fields(s) {
		local, target, has := strings.Cut(spec, ":")
		if !has {
			target = local
		}
		listen, ok := port(local)
		if !ok {
			return nil, fmt.Errorf("%s: the port here must be a number from 1 to 65535", quote(spec))
		}
		f := Forward{Listen: listen}
		if p, ok := port(target); ok {
			f.Port = p
		} else if ap, err := netip.ParseAddrPort(target); err == nil && ap.Port() != 0 && ap.Addr().Zone() == "" {
			f.Target = ap
		} else {
			return nil, fmt.Errorf("%s: the other side must be a port or IP:port", quote(spec))
		}
		if slices.ContainsFunc(out, func(o Forward) bool { return o.Listen == listen }) {
			return nil, fmt.Errorf("port %d is there twice", listen)
		}
		out = append(out, f)
	}
	if len(out) > maxItems {
		return nil, fmt.Errorf("there are more than %d forwards", maxItems)
	}
	return out, nil
}

// ParsePorts is tcParsePorts of Android's appctr/tailcat_server.go (c2224f4b):
// sorted, and each one once.
func ParsePorts(s string) ([]int, error) {
	var out []int
	for _, f := range fields(s) {
		p, ok := port(f)
		if !ok {
			return nil, fmt.Errorf("%s: this is no port", quote(f))
		}
		if !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	if len(out) > maxItems {
		return nil, fmt.Errorf("there are more than %d ports", maxItems)
	}
	slices.Sort(out)
	return out, nil
}

// ParseKeys reads the public keys of clients, "nodekey:…". The zero key is
// nobody's.
func ParseKeys(s string) ([]string, error) {
	var out []string
	for n, f := range fields(s) {
		var k key.NodePublic
		if err := k.UnmarshalText([]byte(f)); err != nil || k.IsZero() {
			// Nothing of it: a person may have pasted a private key.
			return nil, fmt.Errorf("number %d is not the public key of a client (nodekey:…)", n+1)
		}
		if text := k.String(); !slices.Contains(out, text) {
			out = append(out, text)
		}
	}
	if len(out) > maxItems {
		return nil, fmt.Errorf("there are more than %d keys", maxItems)
	}
	return out, nil
}

// Check is the last look at a Config, on both sides. Its errors have no
// secrets.
func (c Config) Check() error {
	var k key.NodePrivate
	if err := k.UnmarshalText([]byte(c.Key)); err != nil || k.IsZero() {
		return errors.New("the private key is missing or damaged")
	}
	if c.Relay != nil {
		if err := CheckRelay(c.Relay); err != nil {
			return err
		}
	}
	switch c.Kind {
	case Client:
		return c.checkClient()
	case Server:
		return c.checkServer()
	}
	return errors.New("this kind of tunnel is not known")
}

func (c Config) checkClient() error {
	if len(c.Ports) > 0 || len(c.UDPPorts) > 0 || c.Access != "" || len(c.Allow) > 0 || c.PSK != "" {
		return errors.New("a client has no settings of a server")
	}
	if c.Address == "" || len(c.Address) > MaxAddress {
		return errors.New("the server's address is missing or too long")
	}
	if len(c.Forwards) == 0 && len(c.UDPForwards) == 0 && c.Socks == 0 {
		return errors.New("there is no port to listen on")
	}
	tcp, udp := map[int]bool{}, map[int]bool{}
	for _, all := range []struct {
		forwards []Forward
		seen     map[int]bool
	}{{c.Forwards, tcp}, {c.UDPForwards, udp}} {
		for _, f := range all.forwards {
			to := f.Target.IsValid() && f.Target.Port() != 0 || !f.Target.IsValid() && f.Port > 0 && f.Port < 1<<16
			if f.Listen < 1 || f.Listen >= 1<<16 || !to || all.seen[f.Listen] {
				return errors.New("a forward is wrong")
			}
			all.seen[f.Listen] = true
		}
	}
	if c.Socks == 0 {
		return nil
	}
	if c.Socks < 1 || c.Socks >= 1<<16 || tcp[c.Socks] || udp[c.Socks] {
		return errors.New("the SOCKS5 port is wrong, or a forward has it")
	}
	for _, s := range []string{c.SocksUser, c.SocksPassword} {
		if s == "" || len(s) > 255 { // RFC 1929
			return errors.New("SOCKS5 must have a user name and a password")
		}
	}
	return nil
}

func (c Config) checkServer() error {
	if c.Address != "" || len(c.Forwards) > 0 || len(c.UDPForwards) > 0 || c.UDPRelays != "" || c.Socks != 0 {
		return errors.New("a server has no settings of a client")
	}
	if c.Relay == nil {
		return errors.New("the server has no relay")
	}
	psk, ok := strings.CutPrefix(c.PSK, "psk:")
	if !ok || strings.Trim(psk, "0") == "" {
		return errors.New("the server's pre-shared key is missing")
	}
	if len(c.Ports) == 0 && len(c.UDPPorts) == 0 {
		return errors.New("the server has no ports")
	}
	for _, p := range append(slices.Clone(c.Ports), c.UDPPorts...) {
		if p < 1 || p >= 1<<16 {
			return errors.New("a port of the server is wrong")
		}
	}
	return CheckAccess(c.Access, c.Allow)
}

// CheckAccess says why a server must not start like this. Both choices are
// explicit: a list that is empty, or lost, never lets anyone in.
func CheckAccess(access string, allow []string) error {
	keys, err := ParseKeys(strings.Join(allow, " "))
	switch {
	case err != nil:
		return err
	case access == Listed && len(keys) == 0:
		return errors.New("no client key is listed, so nobody could connect. Add one, or choose that anyone with the address may connect")
	case access == Anyone && len(keys) > 0:
		return errors.New("keys are listed, but anyone with the address may connect. Choose one of the two")
	case access != Listed && access != Anyone:
		return errors.New("it is not chosen who may connect")
	}
	return nil
}

// CheckRelay limits what comes from an address or from Site.
func CheckRelay(r *tailcfg.DERPRegion) error {
	if r == nil || len(r.Nodes) == 0 {
		return errors.New("there is no relay")
	}
	if len(r.Nodes) > maxNodes {
		return fmt.Errorf("the relay has more than %d servers", maxNodes)
	}
	wrong := func(c rune) bool { return !unicode.IsPrint(c) || unicode.IsSpace(c) }
	for _, n := range r.Nodes {
		if n == nil || n.HostName == "" {
			return errors.New("a server of the relay has no name")
		}
		for _, s := range []string{n.Name, n.HostName, n.CertName, n.IPv4, n.IPv6} {
			if len(s) > maxName || strings.ContainsFunc(s, wrong) {
				return errors.New("a server of the relay has a wrong name or address")
			}
		}
	}
	return nil
}

// Relays are the servers of a relay as a question shows them. Their IP
// addresses matter: if there is one, the name is not looked up.
func Relays(r *tailcfg.DERPRegion) []string {
	var out []string
	if r == nil {
		return out
	}
	for _, n := range r.Nodes {
		if n == nil {
			continue
		}
		s := n.HostName
		if n.DERPPort != 0 && n.DERPPort != 443 {
			s += ":" + strconv.Itoa(n.DERPPort)
		}
		var more []string
		for _, ip := range []string{n.IPv4, n.IPv6} {
			if ip != "" && ip != "none" {
				more = append(more, ip)
			}
		}
		if n.CertName != "" {
			more = append(more, "certificate: "+n.CertName)
		}
		if len(more) > 0 {
			s += " (" + strings.Join(more, ", ") + ")"
		}
		out = append(out, Text(s, 2*maxName))
	}
	return out
}

// Insecure means that TLS does not check who the relay is.
func Insecure(r *tailcfg.DERPRegion) bool {
	return r != nil && slices.ContainsFunc(r.Nodes, func(n *tailcfg.DERPNode) bool { return n != nil && n.InsecureForTests })
}

// Text makes a text from outside safe to show, with at most so many
// characters.
func Text(s string, most int) string {
	s = strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(s, " "))
	if r := []rune(s); len(r) > most {
		s = string(r[:most]) + "…"
	}
	return strings.TrimSpace(s)
}

// secret matches addresses of tunnels and the keys that the library writes,
// also the public and short ones: a server's node key belongs to its address.
var secret = regexp.MustCompile(`tc[A-Za-z0-9_-]{16,}|\b[a-z]*(?:key|psk):[0-9A-Za-z+/=_-]+|\[[A-Za-z0-9+/]{5}\]`)

// Clean is for every error that comes from tailsocks-cat.
func Clean(s string) string {
	return Text(redact.Keys(secret.ReplaceAllString(s, "[secret]")), maxError)
}
