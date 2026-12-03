package admin

import (
	"errors"
	"net"
	"net/netip"
	"net/url"
	"slices"
	"strings"

	"tailscale.com/net/tsaddr"
)

// tailscaleAPI is the only place that gets a secret of Tailscale.
const tailscaleAPI = "https://api.tailscale.com"

// checkURL returns the address of a Headscale in one form. It follows
// BaseUrlRules in Android's admin/profile/AdminProfile.kt (c2224f4b). Unlike
// there, http:// to the internet is possible after a question, see ask.
//
// A path stays: a Headscale can be behind a reverse proxy.
func checkURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("the address of the Headscale is missing")
	}
	u, err := url.Parse(raw)
	if err != nil { // it may show a password
		return "", errors.New("the address of the Headscale is not valid")
	}
	host := strings.ToLower(u.Hostname())
	switch scheme := strings.ToLower(u.Scheme); {
	case scheme != "http" && scheme != "https" || host == "" || u.Opaque != "":
		return "", errors.New("the address of the Headscale must begin with http:// or https://")
	case u.User != nil:
		return "", errors.New("the address of the Headscale must have no name or password")
	case u.RawQuery != "" || u.ForceQuery || u.Fragment != "":
		return "", errors.New("the address of the Headscale must have nothing after ? or #")
	}
	if slices.ContainsFunc(strings.Split(u.Path, "/"), func(part string) bool { return part == "." || part == ".." }) {
		return "", errors.New("the path in the address of the Headscale is not valid")
	}
	out := url.URL{Scheme: strings.ToLower(u.Scheme), Host: host}
	if port := u.Port(); port != "" {
		out.Host = net.JoinHostPort(host, port)
	} else if strings.Contains(host, ":") {
		out.Host = "[" + host + "]"
	}
	return out.String() + strings.TrimRight(u.EscapedPath(), "/"), nil
}

// loopback: nothing that is sent there leaves this computer.
func loopback(host string) bool {
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	ip, err := netip.ParseAddr(host)
	return host == "localhost" || err == nil && ip.Unmap().IsLoopback()
}

// private hosts are only reached inside of a private network, where http:// is
// normal: this computer, a local network, a tailnet, or Docker.
func private(host string) bool {
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if ip, err := netip.ParseAddr(host); err == nil {
		ip = ip.Unmap()
		return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || tsaddr.CGNATRange().Contains(ip)
	}
	if !strings.Contains(host, ".") {
		// To the system's resolver, 134744072 and 0x08080808 are 8.8.8.8.
		number := strings.Trim(host, "0123456789") == "" || strings.HasPrefix(host, "0x")
		return host != "" && !number
	}
	private := []string{".localhost", ".ts.net", ".local", ".lan", ".home.arpa", ".internal"}
	return slices.ContainsFunc(private, func(end string) bool { return strings.HasSuffix(host, end) })
}
