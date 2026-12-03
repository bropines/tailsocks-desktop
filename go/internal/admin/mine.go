package admin

import (
	"context"
	"net/url"
	"slices"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn"
)

// mine is what this computer itself is in the tailnet of a profile.
type mine struct {
	p        Profile
	accounts []protocol.Account
}

// mine has only the accounts that can be in the profile's tailnet.
func (c *Console) mine(ctx context.Context, p Profile) mine {
	other := func(a protocol.Account) bool { return !fits(p.Kind, a) }
	m := mine{p, slices.DeleteFunc(c.host.Accounts(), other)}
	if tun := c.host.TUN(ctx); tun != nil && (tun.AnyServer || fits(p.Kind, tun.Account)) {
		m.accounts = append(m.accounts, tun.Account)
	}
	return m
}

// fits: only Tailscale has Tailscale's accounts. One Headscale can have
// several addresses, so those of two of them say nothing.
func fits(kind string, a protocol.Account) bool {
	tailscale := a.ControlURL == ""
	if u, err := url.Parse(a.ControlURL); err == nil {
		host := strings.ToLower(u.Hostname())
		tailscale = tailscale || host == "controlplane.tailscale.com" || host == "login.tailscale.com"
	}
	return tailscale == (kind != kindHeadscale)
}

// sameNode: the IDs of Tailscale are unique. Those of a Headscale are small
// numbers, and so each Headscale has the same ones.
func sameNode(p Profile, d protocol.AdminDevice, n protocol.Node) bool {
	if d.ID != n.ID || n.ID == "" {
		return false
	}
	if p.Kind != kindHeadscale || len(d.IPs) == 0 || len(n.IPs) == 0 {
		return true
	}
	return slices.ContainsFunc(d.IPs, func(ip string) bool { return slices.Contains(n.IPs, ip) })
}

func sameName(a, b string) bool { return strings.EqualFold(shortName(a), shortName(b)) }

func shortName(name string) string {
	short, _, _ := strings.Cut(name, ".")
	return short
}

// own is the name of the account that is this device, or "".
func (m mine) own(d protocol.AdminDevice) string {
	for _, a := range m.accounts {
		if a.Self != nil && sameNode(m.p, d, *a.Self) {
			return a.Name
		}
	}
	return ""
}

// exit is the name of the account that uses it as its exit node, or "". If not
// more is known about that node, its ID is enough.
func (m mine) exit(d protocol.AdminDevice) string {
	for _, a := range m.accounts {
		if a.ExitNode == "" || a.ExitNode != d.ID {
			continue
		}
		n := slices.IndexFunc(a.Peers, func(n protocol.Node) bool { return n.ID == a.ExitNode })
		if n < 0 || sameNode(m.p, d, a.Peers[n]) {
			return a.Name
		}
	}
	return ""
}

// warnings are for what could cut off this computer. Not known is not "no".
func (m mine) warnings(d protocol.AdminDevice) (out []protocol.AdminWarning) {
	if name := m.own(d); name != "" {
		out = append(out, protocol.AdminWarning{Code: protocol.AdminWarnSelf, Account: name})
	}
	if name := m.exit(d); name != "" {
		out = append(out, protocol.AdminWarning{Code: protocol.AdminWarnExit, Account: name})
	}
	for _, a := range m.accounts {
		known := a.Prefs != nil && a.Self != nil && a.Self.ID != ""
		if !known && a.State != ipn.NeedsLogin.String() { // that one has no device
			out = append(out, protocol.AdminWarning{Code: protocol.AdminWarnUnsure, Account: a.Name})
		}
	}
	return out
}

// isUser says that the credential acts as this user, whose ID is id if it is
// known, or that an account is logged in as it.
func (m mine) isUser(u protocol.AdminUser, id string) bool {
	return id != "" && u.ID == id || u.Login != "" && slices.ContainsFunc(m.accounts, func(a protocol.Account) bool {
		return strings.EqualFold(a.User, u.Login)
	})
}
