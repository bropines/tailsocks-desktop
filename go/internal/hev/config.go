// Package hev is the plain part of "TUN via hev": hev-socks5-tunnel makes a
// TUN device and sends what arrives there to one account's SOCKS5 port on
// 127.0.0.1, while that account's tailscaled stays a proxy without rights.
// The TUN service runs hev as root; this package has no system calls. It
// makes hev's configuration, the steps that route the system into the tunnel
// and back, and the records that let a later service undo them after a crash.
// docs/TUN.md, "TUN через hev", has the design and the reasons.
package hev

import (
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"unicode"
)

// The addresses of the tunnel. They are in the networks for benchmarks
// (198.18.0.0/15, RFC 2544) and the unique local ones (fc00::/7), which no
// internet service uses, and they are hev's own defaults for IPv4.
const (
	TunIPv4 = "198.18.0.1"
	TunIPv6 = "fdfe:dcba:9876::1"
	// DNS is where the system's names are asked: tailscaled's own resolver,
	// reached through the tunnel and SOCKS5 UDP. It answers MagicDNS and asks
	// the tailnet's DNS or the exit node's for the rest.
	DNS = "100.100.100.100"
	// MTU is lower than hev's 8500: each connection's buffers grow with it,
	// and RAM matters more here than the last bit of speed.
	MTU = 1500
)

// Config is what hev gets. Password is the account's proxy password, or "".
type Config struct {
	TunName string
	// GUID names the adapter on Windows, so that the same one is found again.
	GUID     string
	Port     int
	User     string
	Password string
	// LogFile is a full path, or "" for none.
	LogFile string
}

// maxSecret is SOCKS5's limit for the name and for the password (RFC 1929).
const maxSecret = 255

// Validate refuses what hev could misread. A name or password with a line
// break or a control character could add a line to the configuration.
func (c Config) Validate() error {
	if c.TunName == "" || strings.ContainsFunc(c.TunName, func(r rune) bool { return !isNameRune(r) }) || len(c.TunName) > 32 {
		return fmt.Errorf("%q is not a name for the tunnel", c.TunName)
	}
	if c.GUID != "" && !isGUID(c.GUID) {
		return fmt.Errorf("%q is not a GUID", c.GUID)
	}
	if c.Port < 1 || c.Port > 65535 {
		return fmt.Errorf("%d is not a port", c.Port)
	}
	if (c.User == "") != (c.Password == "") {
		return errors.New("the proxy needs both a name and a password, or neither")
	}
	for what, s := range map[string]string{"name": c.User, "password": c.Password} {
		if len(s) > maxSecret {
			return fmt.Errorf("the proxy's %s is longer than %d bytes", what, maxSecret)
		}
		if strings.ContainsFunc(s, unicode.IsControl) {
			return fmt.Errorf("the proxy's %s has a control character", what)
		}
	}
	if strings.ContainsFunc(c.LogFile, unicode.IsControl) {
		return errors.New("the log's path has a control character")
	}
	return nil
}

func isNameRune(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == ' '
}

func isGUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, r := range s {
		switch i {
		case 8, 13, 18, 23:
			if r != '-' {
				return false
			}
		default:
			if !strings.ContainsRune("0123456789abcdefABCDEF", r) {
				return false
			}
		}
	}
	return true
}

// quote is a YAML string in single quotes, where only the quote itself is
// doubled.
func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// YAML is hev's configuration file. Call Validate first. There is no mapdns:
// its made-up addresses would also reach tailscaled's own lookups of the
// control server, which then go nowhere, see docs/TUN.md. UDP goes over
// SOCKS5 UDP ASSOCIATE, which our tailscaled's SOCKS5 accepts from 127.0.0.1.
func (c Config) YAML() []byte {
	var b strings.Builder
	line := func(format string, a ...any) { fmt.Fprintf(&b, format+"\n", a...) }
	line("# Made by the TailSocks TUN service. It is written again at each start.")
	line("tunnel:")
	line("  name: %s", quote(c.TunName))
	if c.GUID != "" {
		line("  guid: %s", quote(c.GUID))
	}
	line("  mtu: %d", MTU)
	line("  multi-queue: false")
	line("  ipv4: %s", TunIPv4)
	line("  ipv6: %s", quote(TunIPv6))
	line("  icmp: 'off'")
	line("socks5:")
	line("  port: %d", c.Port)
	line("  address: 127.0.0.1")
	line("  udp: 'udp'")
	if c.User != "" {
		line("  username: %s", quote(c.User))
		line("  password: %s", quote(c.Password))
	}
	line("misc:")
	// hev's own default. 24 KiB overflowed on Linux (kernel 7.0, PC VM run of
	// 2026-12-03); the stack is mapped lazily, so RSS stays small.
	line("  task-stack-size: 86016")
	line("  tcp-buffer-size: 16384")
	line("  udp-recv-buffer-size: 262144")
	line("  connect-timeout: 10000")
	line("  tcp-read-write-timeout: 300000")
	line("  udp-read-write-timeout: 60000")
	if c.LogFile != "" {
		line("  log-file: %s", quote(c.LogFile))
	} else {
		line("  log-file: null")
	}
	line("  log-level: warn")
	return []byte(b.String())
}

// Prefixes that the system sends into the tunnel. Halves of the address space
// instead of a default route: the default route stays where it is, so that
// tailscaled, which binds its own sockets to the interface of the default
// route, still finds the physical one.
var (
	halvesV4 = []netip.Prefix{netip.MustParsePrefix("0.0.0.0/1"), netip.MustParsePrefix("128.0.0.0/1")}
	halvesV6 = []netip.Prefix{netip.MustParsePrefix("::/1"), netip.MustParsePrefix("8000::/1")}
	// quarters are more specific than the halves, so on macOS the tunnel's
	// quarters win over the halves that reject, and when the tunnel is gone
	// with its routes, the halves are left.
	quartersV4 = []netip.Prefix{
		netip.MustParsePrefix("0.0.0.0/2"), netip.MustParsePrefix("64.0.0.0/2"),
		netip.MustParsePrefix("128.0.0.0/2"), netip.MustParsePrefix("192.0.0.0/2"),
	}
	quartersV6 = []netip.Prefix{
		netip.MustParsePrefix("::/2"), netip.MustParsePrefix("4000::/2"),
		netip.MustParsePrefix("8000::/2"), netip.MustParsePrefix("c000::/2"),
	}
)
