package routecheck

import (
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// envProxy is what the environment of this program says. Programs that were
// started from a shell may have another one.
func envProxy(getenv func(string) string) (out []protocol.RouteProxy) {
	for _, p := range []struct{ kind, upper string }{
		{"http", "HTTP_PROXY"}, {"https", "HTTPS_PROXY"}, {"all", "ALL_PROXY"},
	} {
		value := getenv(p.upper)
		if value == "" {
			value = getenv(strings.ToLower(p.upper))
		}
		if value != "" {
			out = append(out, protocol.RouteProxy{Source: "env", Kind: p.kind, Value: hideUserinfo(value)})
		}
	}
	return out
}

// hideUserinfo removes a user name and password, which are secrets: whatever
// comes before the last @.
func hideUserinfo(s string) string {
	scheme := ""
	if i := strings.Index(s, "://"); i >= 0 {
		scheme, s = s[:i+3], s[i+3:]
	}
	host := s
	if end := strings.IndexAny(s, "/?#"); end >= 0 {
		host = s[:end]
	}
	if at := strings.LastIndexByte(host, '@'); at >= 0 {
		s = "[hidden]" + s[at:]
	}
	return scheme + s
}
