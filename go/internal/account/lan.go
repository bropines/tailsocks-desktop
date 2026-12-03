package account

import (
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"

	"tailscale.com/net/lanaddr"
)

// maxLAN is how many addresses one account can be open at.
const maxLAN = 16

// LANText is how Options.LAN keeps the addresses: an address and the name of
// its interface in each line. The name can have spaces, but no line break.
func LANText(addrs []lanaddr.Address) (string, error) {
	if len(addrs) > maxLAN {
		return "", fmt.Errorf("at most %d addresses can be open", maxLAN)
	}
	var lines []string
	seen := map[netip.Addr]bool{}
	for _, a := range addrs {
		if err := lanaddr.CheckAddr(a.Addr); err != nil {
			return "", fmt.Errorf("%v: %w", a.Addr, err)
		}
		if a.Interface == "" || strings.ContainsAny(a.Interface, "\r\n") {
			return "", errors.New("the address needs the name of its interface")
		}
		if seen[a.Addr] {
			return "", fmt.Errorf("the address %v is there twice", a.Addr)
		}
		seen[a.Addr] = true
		lines = append(lines, a.Addr.String()+" "+a.Interface)
	}
	slices.Sort(lines)
	return strings.Join(lines, "\n"), nil
}

// ParseLAN reads what LANText has made. Somebody may have edited the file.
func ParseLAN(text string) ([]lanaddr.Address, error) {
	if text == "" {
		return nil, nil
	}
	var addrs []lanaddr.Address
	for line := range strings.SplitSeq(text, "\n") {
		addr, name, _ := strings.Cut(line, " ")
		ip, err := netip.ParseAddr(addr)
		if err != nil {
			return nil, fmt.Errorf("an address of the local network cannot be read: %w", err)
		}
		addrs = append(addrs, lanaddr.Address{Interface: name, Addr: ip})
	}
	_, err := LANText(addrs)
	return addrs, err
}

// CloseLAN turns it off, with everything that belongs to it.
func (o *Options) CloseLAN() { o.LAN, o.LANReturn, o.LANThisComputer = "", false, false }
