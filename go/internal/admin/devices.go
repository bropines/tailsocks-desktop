package admin

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// The changes of devices. The rules are those of Android's DeviceQuery.kt,
// BulkTags.kt, DeviceChanges.kt and ConsoleChanges.kt (c2224f4b).
func init() {
	for _, action := range []string{
		protocol.AdminDeviceApprove, protocol.AdminDeviceUnapprove, protocol.AdminDeviceNoExpiry, protocol.AdminDeviceExpiry,
	} {
		addKind(action, kind{targets: several, check: checkNothing, look: lookDevice})
	}
	addKind(protocol.AdminDeviceExpire, kind{targets: several, check: checkNothing, look: lookDevice, unchecked: true})
	addKind(protocol.AdminDeviceDelete, kind{targets: several, check: checkNothing, look: lookDevice, gone: true})
	for _, action := range []string{
		protocol.AdminDeviceAddTags, protocol.AdminDeviceRemoveTags, protocol.AdminDeviceSetTags,
	} {
		addKind(action, kind{targets: several, check: checkTags, look: lookDevice})
	}
	addKind(protocol.AdminDeviceRename, kind{targets: 1, check: checkDeviceName, look: lookDevice})
	addKind(protocol.AdminDeviceRoutes, kind{targets: 1, check: checkRoutes, look: lookDevice})
}

func checkNothing(*protocol.AdminChangeParams) error { return nil }

var (
	tagText  = regexp.MustCompile(`^tag:[A-Za-z0-9_-]{1,100}$`)
	hostText = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?$`)
)

// parseTags takes "server" and "tag:server", and returns each tag once.
func parseTags(all []string) (out []string, err error) {
	for _, tag := range all {
		if tag = strings.TrimSpace(tag); !strings.HasPrefix(tag, "tag:") {
			tag = "tag:" + tag
		}
		if !tagText.MatchString(tag) {
			return nil, fmt.Errorf("%.60q is no tag: a name has only letters, digits, - and _", tag)
		}
		if !slices.Contains(out, tag) {
			out = append(out, tag)
		}
	}
	if len(out) > maxValues {
		return nil, errors.New("there are too many tags")
	}
	return out, nil
}

func checkTags(p *protocol.AdminChangeParams) (err error) {
	p.Values, err = parseTags(p.Values)
	if err == nil && len(p.Values) == 0 && p.Action != protocol.AdminDeviceSetTags {
		err = errors.New("there is no tag")
	}
	return err
}

func checkDeviceName(p *protocol.AdminChangeParams) error {
	if p.Value = strings.TrimSpace(p.Value); !hostText.MatchString(p.Value) {
		return errors.New("a device's name has up to 63 letters and digits, and - only between them")
	}
	return nil
}

// checkRoutes: an exit node is always one for both kinds of addresses.
func checkRoutes(p *protocol.AdminChangeParams) error {
	var out []string
	for _, text := range p.Values {
		prefix, err := netip.ParsePrefix(strings.TrimSpace(text))
		if err != nil {
			return fmt.Errorf("%.60q is no network", text)
		}
		if route := prefix.String(); !slices.Contains(out, route) {
			out = append(out, route)
		}
	}
	if slices.ContainsFunc(out, isExit) {
		out = append(slices.DeleteFunc(out, isExit), "0.0.0.0/0", "::/0")
	}
	if len(out) > maxValues {
		return errors.New("there are too many routes")
	}
	p.Values = out
	return nil
}

func lookDevice(ctx context.Context, l *looker, id string) (protocol.AdminPlanned, error) {
	d, err := l.device(ctx, id)
	if err != nil {
		return protocol.AdminPlanned{}, err
	}
	return planDevice(l.params, l.mine, d, l.s.c.now()), nil
}

func sameSet(a, b []string) bool {
	in := func(all []string) func(string) bool {
		return func(s string) bool { return !slices.Contains(all, s) }
	}
	return !slices.ContainsFunc(a, in(b)) && !slices.ContainsFunc(b, in(a))
}

// planDevice says what a change would do to a device.
func planDevice(p protocol.AdminChangeParams, m mine, d protocol.AdminDevice, now time.Time) protocol.AdminPlanned {
	out := protocol.AdminPlanned{ID: d.ID, Name: d.Name}
	if d.External {
		out.Skip = protocol.AdminSkipExternal
		return out
	}
	warn := func(code string) { out.Warnings = append(out.Warnings, protocol.AdminWarning{Code: code}) }
	unchanged := false
	switch p.Action {
	case protocol.AdminDeviceApprove:
		unchanged = d.Authorized != nil && *d.Authorized
	case protocol.AdminDeviceUnapprove:
		unchanged = d.Authorized != nil && !*d.Authorized
		out.Warnings = m.warnings(d)
	case protocol.AdminDeviceNoExpiry:
		unchanged = d.NeverExpires
	case protocol.AdminDeviceExpiry:
		unchanged = !d.NeverExpires
	case protocol.AdminDeviceExpire:
		unchanged = d.KeyExpiry != 0 && d.KeyExpiry <= now.Unix()
		out.Warnings = m.warnings(d)
	case protocol.AdminDeviceDelete:
		out.Warnings = m.warnings(d)
	case protocol.AdminDeviceRename:
		out.Before, out.After = []string{shortName(d.Name)}, []string{p.Value}
		unchanged = strings.EqualFold(out.Before[0], p.Value)
	case protocol.AdminDeviceAddTags, protocol.AdminDeviceRemoveTags, protocol.AdminDeviceSetTags:
		out.Before, out.After = d.Tags, newTags(p, d.Tags)
		unchanged = sameSet(out.Before, out.After)
		// Headscale never removes the last one. With Tailscale, only whoever
		// sets the tags of this device can mean that.
		canClear := p.Action == protocol.AdminDeviceSetTags && m.p.Kind != kindHeadscale
		switch {
		case unchanged:
		case len(out.After) == 0 && !canClear:
			out.Skip = protocol.AdminSkipLastTag
		case len(out.After) == 0:
			warn(protocol.AdminWarnNoTags)
		case len(out.Before) == 0:
			warn(protocol.AdminWarnOwner)
		}
	case protocol.AdminDeviceRoutes:
		if d.Enabled == nil || d.Advertised == nil {
			out.Skip = protocol.AdminSkipRoutes
			return out
		}
		out.Before, out.After = *d.Enabled, p.Values
		unchanged = sameSet(out.Before, out.After)
		was, will := slices.ContainsFunc(out.Before, isExit), slices.ContainsFunc(out.After, isExit)
		if !was && will {
			warn(protocol.AdminWarnExitOn)
		}
		if was && !will {
			warn(protocol.AdminWarnExitOff)
			out.Warnings = append(out.Warnings, m.warnings(d)...)
		}
	}
	if unchanged {
		out.Skip, out.Warnings = protocol.AdminSkipUnchanged, nil
	}
	return out
}

func newTags(p protocol.AdminChangeParams, before []string) (after []string) {
	switch p.Action {
	case protocol.AdminDeviceAddTags:
		after = append(after, before...)
		for _, tag := range p.Values {
			if !slices.Contains(after, tag) {
				after = append(after, tag)
			}
		}
	case protocol.AdminDeviceRemoveTags:
		for _, tag := range before {
			if !slices.Contains(p.Values, tag) {
				after = append(after, tag)
			}
		}
	default:
		after = p.Values
	}
	return after
}
