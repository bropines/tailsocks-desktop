// Package trustednet identifies a local network without changing system settings.
package trustednet

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
)

// Network is empty when no single network could be identified. Key is saved
// with an account and includes the identity's kind, so kinds never collide.
type Network struct {
	Key     string
	Name    string
	Source  string
	Problem string
}

type command func(context.Context, string, ...string) ([]byte, error)
type addresses func() ([]netip.Prefix, error)

type Reader struct {
	System    string
	command   command
	addresses addresses
}

func New() Reader {
	return Reader{System: runtime.GOOS, command: func(ctx context.Context, name string, args ...string) ([]byte, error) {
		return exec.CommandContext(ctx, name, args...).Output()
	}, addresses: systemAddresses}
}

// Read uses a Wi-Fi name when the operating system supplies exactly one.
// A missing name is unknown here; it must not be mistaken for a network.
func (r Reader) Read(ctx context.Context) (Network, error) {
	var names []string
	var err error
	switch r.System {
	case "linux":
		var b []byte
		b, err = r.command(ctx, "nmcli", "-t", "-f", "IN-USE,SSID", "device", "wifi", "list", "--rescan", "no")
		if err == nil {
			names = parseNMCLI(string(b))
		}
	case "windows":
		var b []byte
		b, err = r.command(ctx, "netsh", "wlan", "show", "interfaces")
		if err == nil {
			names = parseNetsh(string(b))
		}
	case "darwin":
		var b []byte
		b, err = r.command(ctx, "networksetup", "-listallhardwareports")
		if err == nil {
			for _, device := range wifiDevices(string(b)) {
				b, e := r.command(ctx, "networksetup", "-getairportnetwork", device)
				if e == nil {
					if name := airportName(string(b)); name != "" {
						names = append(names, name)
					}
				}
			}
		}
	default:
		err = fmt.Errorf("network reader unavailable on %s", r.System)
	}
	if len(names) == 1 {
		// A connected Wi-Fi adapter need not carry the default route. If two
		// different interface networks are up, it is not known which one the
		// computer is using, so do not mark either one as trusted.
		prefixes, err := r.addresses()
		if err != nil {
			return Network{}, fmt.Errorf("cannot check interface networks: %w", err)
		}
		if ambiguousNetworks(prefixes) {
			return Network{}, fmt.Errorf("more than one interface network is active")
		}
		return Network{Key: "ssid:" + names[0], Name: names[0], Source: "wifi"}, nil
	}
	if len(names) > 1 {
		return Network{}, fmt.Errorf("more than one Wi-Fi network is active")
	}
	reason := "Wi-Fi network name is unavailable"
	if err != nil {
		reason = fmt.Sprintf("cannot read Wi-Fi network: %v", err)
	}
	if r.System == "darwin" {
		if mac := r.gatewayMAC(ctx); mac != "" {
			return Network{Key: "gateway:" + mac, Name: mac, Source: "gateway", Problem: reason}, nil
		}
	}
	prefixes, addressErr := r.addresses()
	if addressErr != nil {
		return Network{}, fmt.Errorf("%s; cannot read interface networks: %w", reason, addressErr)
	}
	if n := interfaceNetwork(prefixes); n.Key != "" {
		n.Problem = reason
		return n, nil
	}
	return Network{}, fmt.Errorf("%s; no single interface network is known", reason)
}

func ambiguousNetworks(addresses []netip.Prefix) bool {
	var found netip.Prefix
	for _, p := range addresses {
		ip := p.Addr()
		if !ip.Is4() || !ip.IsGlobalUnicast() || ip.IsLinkLocalUnicast() {
			continue
		}
		p = p.Masked()
		if found.IsValid() && found != p {
			return true
		}
		found = p
	}
	return false
}

func (r Reader) gatewayMAC(ctx context.Context) string {
	out, err := r.command(ctx, "route", "-n", "get", "default")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(out), "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok || key != "gateway" {
			continue
		}
		address, err := netip.ParseAddr(strings.TrimSpace(value))
		if err != nil || !address.Is4() {
			return ""
		}
		arp, err := r.command(ctx, "arp", "-n", address.String())
		if err != nil {
			return ""
		}
		words := strings.Fields(string(arp))
		for n := 0; n+1 < len(words); n++ {
			if words[n] == "at" {
				return gatewayMAC(words[n+1])
			}
		}
		return ""
	}
	return ""
}

func gatewayMAC(text string) string {
	parts := strings.Split(text, ":")
	if len(parts) != 6 {
		return ""
	}
	mac := make(net.HardwareAddr, 6)
	for i, part := range parts {
		if len(part) == 0 || len(part) > 2 {
			return ""
		}
		for _, c := range part {
			if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
				return ""
			}
		}
		n, err := strconv.ParseUint(part, 16, 8)
		if err != nil {
			return ""
		}
		mac[i] = byte(n)
	}
	return mac.String()
}

func parseNMCLI(out string) (names []string) {
	for _, line := range strings.Split(out, "\n") {
		if !strings.HasPrefix(line, "*:") {
			continue
		}
		name := strings.TrimSuffix(strings.NewReplacer(`\:`, ":", `\\`, `\`).Replace(strings.TrimPrefix(line, "*:")), "\r")
		if name != "" {
			names = append(names, name)
		}
	}
	return names
}

func parseNetsh(out string) (names []string) {
	for _, line := range strings.Split(out, "\n") {
		key, value, ok := strings.Cut(strings.TrimLeft(line, " \t"), ":")
		value = strings.TrimSuffix(strings.TrimPrefix(value, " "), "\r")
		if ok && strings.TrimSpace(key) == "SSID" && value != "" {
			names = append(names, value)
		}
	}
	return names
}

func wifiDevices(out string) (devices []string) {
	wifi := false
	for _, line := range strings.Split(out, "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		switch strings.TrimSpace(key) {
		case "Hardware Port":
			wifi = strings.TrimSpace(value) == "Wi-Fi"
		case "Device":
			if wifi && strings.TrimSpace(value) != "" {
				devices = append(devices, strings.TrimSpace(value))
			}
			wifi = false
		}
	}
	return devices
}

func airportName(out string) string {
	const prefix = "Current Wi-Fi Network: "
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, prefix) {
			return strings.TrimSuffix(strings.TrimPrefix(line, prefix), "\r")
		}
	}
	return ""
}

// interfaceNetwork is reserved for the fallback reader; ambiguity is unknown.
func interfaceNetwork(addresses []netip.Prefix) Network {
	var found netip.Prefix
	for _, p := range addresses {
		ip := p.Addr()
		if !ip.Is4() || !ip.IsGlobalUnicast() || ip.IsLinkLocalUnicast() {
			continue
		}
		p = p.Masked()
		if found.IsValid() && found != p {
			return Network{}
		}
		found = p
	}
	if !found.IsValid() {
		return Network{}
	}
	return Network{Key: "network:" + found.String(), Name: found.String(), Source: "interface"}
}

func systemAddresses() ([]netip.Prefix, error) {
	list, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	var prefixes []netip.Prefix
	for _, iface := range list {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			return nil, err
		}
		for _, addr := range addrs {
			if p, err := netip.ParsePrefix(addr.String()); err == nil {
				prefixes = append(prefixes, p)
			}
		}
	}
	return prefixes, nil
}
