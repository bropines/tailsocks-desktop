package admin

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"slices"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// A device's IPv4 address, and its own name again. The rules are those of
// Android's DeviceChanges.kt and DeviceQuery.kt (c2224f4b).
var tsSetIPv4 = changes(scopeDevices, http.MethodPost, "/api/v2/device/{}/ip")

var moreDeviceActions = []string{protocol.AdminDeviceIPv4, protocol.AdminDeviceResetName}

func init() {
	addKind(protocol.AdminDeviceIPv4, kind{targets: 1, check: checkIPv4, look: lookIPv4, apply: applyMoreDevice})
	// Only the server knows the new name.
	addKind(protocol.AdminDeviceResetName, kind{
		targets: 1, check: checkNothing, look: lookResetName, apply: applyMoreDevice, unchecked: true,
	})
}

var (
	tailnetRange = netip.MustParsePrefix("100.64.0.0/10")
	chromeRange  = netip.MustParsePrefix("100.115.92.0/23") // Chrome OS uses it
	// The first and the last one, and that of MagicDNS.
	reservedIPs = []string{"100.64.0.0", "100.127.255.255", "100.100.100.100"}
)

func checkIPv4(p *protocol.AdminChangeParams) error {
	p.Value = strings.TrimSpace(p.Value)
	ip, err := netip.ParseAddr(p.Value)
	switch {
	case err != nil || !ip.Is4():
		return errors.New("this is no IPv4 address")
	case !tailnetRange.Contains(ip):
		return fmt.Errorf("the address must be from %s", tailnetRange)
	case chromeRange.Contains(ip) || slices.Contains(reservedIPs, p.Value):
		return errors.New("Tailscale keeps this address for itself")
	}
	return nil
}

// lookIPv4 also looks for who has the new address, among the devices. Only the
// server knows the rest, such as the services, and refuses it.
func lookIPv4(ctx context.Context, l *looker, id string) (protocol.AdminPlanned, error) {
	d, err := l.device(ctx, id)
	if err != nil {
		return protocol.AdminPlanned{}, err
	}
	out := protocol.AdminPlanned{ID: d.ID, Name: d.Name, Before: []string{unknownValue}, After: []string{l.params.Value}}
	if d.External {
		out.Skip = protocol.AdminSkipExternal
		return out, nil
	}
	for _, text := range d.IPs {
		if ip, err := netip.ParseAddr(text); err == nil && ip.Is4() {
			out.Before = []string{ip.String()}
		}
	}
	if slices.Contains(d.IPs, l.params.Value) {
		out.Skip = protocol.AdminSkipUnchanged
		return out, nil
	}
	all, _, err := l.b.devices(ctx)
	if err != nil {
		return out, err
	}
	for _, other := range all {
		if other.ID != d.ID && slices.Contains(other.IPs, l.params.Value) {
			return out, bad(fmt.Errorf("%s already has this address", other.Name))
		}
	}
	out.Warnings = l.mine.warnings(d)
	return out, nil
}

func lookResetName(ctx context.Context, l *looker, id string) (protocol.AdminPlanned, error) {
	d, err := l.device(ctx, id)
	if err != nil {
		return protocol.AdminPlanned{}, err
	}
	out := protocol.AdminPlanned{ID: d.ID, Name: d.Name}
	if d.External {
		out.Skip = protocol.AdminSkipExternal
	}
	return out, nil
}

func applyMoreDevice(ctx context.Context, b backend, c *change) (string, error) {
	t, ok := b.(tailscale)
	if !ok {
		return "", unsupported("Headscale has no such change")
	}
	e, body := tsSetName, fields{"name": ""}
	if c.params.Action == protocol.AdminDeviceIPv4 {
		e, body = tsSetIPv4, fields{"ipv4": c.params.Value}
	}
	_, err := t.s.write(ctx, e, request{args: []string{c.ID}, body: body})
	return "", err
}
