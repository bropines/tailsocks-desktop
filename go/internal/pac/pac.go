// Package pac generates a proxy auto-configuration file for one account.
package pac

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"golang.org/x/net/idna"
)

// Config is what the user chooses. Domains include their subdomains. A proxy
// result contains no DIRECT fallback, so a failed proxy is not bypassed.
type Config struct {
	Domains  []string
	CGNAT    bool
	HTTPPort int
	// SOCKSPort is used instead when HTTPPort is 0, because the HTTP proxy is
	// off. A PAC file cannot carry a password: a SOCKS5 proxy with one needs
	// HTTP, and the caller must refuse that case, see server.pacConfig.
	SOCKSPort int
}

func (c Config) proxy() (string, error) {
	switch {
	case c.HTTPPort >= 1 && c.HTTPPort <= 65535:
		return "PROXY 127.0.0.1:" + strconv.Itoa(c.HTTPPort), nil
	case c.HTTPPort == 0 && c.SOCKSPort >= 1 && c.SOCKSPort <= 65535:
		// "SOCKS5" for browsers that know it, "SOCKS" for the older ones. The
		// names are asked through the proxy by both; there is no DIRECT.
		hostport := "127.0.0.1:" + strconv.Itoa(c.SOCKSPort)
		return "SOCKS5 " + hostport + "; SOCKS " + hostport, nil
	}
	return "", fmt.Errorf("invalid proxy port %d", c.HTTPPort)
}

// Script validates all inputs before emitting JavaScript. JSON quoting makes a
// domain a string literal, never a part of the program.
func Script(c Config) (string, error) {
	pacProxy, err := c.proxy()
	if err != nil {
		return "", err
	}
	var domains []string
	for _, raw := range c.Domains {
		domain, err := idna.Lookup.ToASCII(strings.TrimSuffix(strings.TrimSpace(raw), "."))
		domain = strings.ToLower(domain)
		if err != nil || len(domain) == 0 || len(domain) > 253 {
			return "", fmt.Errorf("invalid domain %q", raw)
		}
		for _, label := range strings.Split(domain, ".") {
			if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
				return "", fmt.Errorf("invalid domain %q", raw)
			}
			for _, ch := range label {
				if !(ch >= 'a' && ch <= 'z' || ch >= '0' && ch <= '9' || ch == '-') {
					return "", fmt.Errorf("invalid domain %q", raw)
				}
			}
		}
		domains = append(domains, domain)
	}
	proxy := strconv.Quote(pacProxy)
	var b strings.Builder
	b.WriteString("function FindProxyForURL(url, host) {\n  host = host.toLowerCase().replace(/\\.$/, \"\");\n")
	for _, domain := range domains {
		q, _ := json.Marshal(domain)
		suffix, _ := json.Marshal("." + domain)
		fmt.Fprintf(&b, "  if (host == %s || dnsDomainIs(host, %s)) return %s;\n", q, suffix, proxy)
	}
	if c.CGNAT {
		// isInNet resolves names in PAC clients. Check each component before
		// calling it, so it only ever receives a canonical IPv4 literal.
		b.WriteString("  var parts = host.split(\".\");\n  if (parts.length == 4")
		for i := 0; i < 4; i++ {
			fmt.Fprintf(&b, " && isFinite(Number(parts[%d])) && Number(parts[%d]) >= 0 && Number(parts[%d]) <= 255 && String(Number(parts[%d])) == parts[%d]", i, i, i, i, i)
		}
		fmt.Fprintf(&b, " && isInNet(host, \"100.64.0.0\", \"255.192.0.0\")) return %s;\n", proxy)
	}
	b.WriteString("  return \"DIRECT\";\n}\n")
	return b.String(), nil
}

// Handler serves a prevalidated script. It does not listen by itself.
func Handler(script string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/x-ns-proxy-autoconfig")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte(script))
	})
}
