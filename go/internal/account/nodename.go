package account

import (
	"slices"
	"strconv"
	"strings"

	"tailscale.com/util/dnsname"
)

const (
	nodeSuffix   = "-tailsocks"
	maxDNSLabel  = 63
	noUsableHost = "tailsocks" // for a host without a single Latin letter or digit
)

// newNodeName returns what a new account asks to be called in its tailnet:
// the computer's name with "-tailsocks". So it differs from another Tailscale
// client of this computer, and with a number also from the other accounts.
func newNodeName(host string, list []Account) string {
	host = dnsname.SanitizeHostname(dnsname.FirstLabel(host))
	for n := 1; ; n++ {
		number := ""
		if n > 1 {
			number = "-" + strconv.Itoa(n)
		}
		name := noUsableHost + number
		if host != "" {
			begin := host[:min(len(host), maxDNSLabel-len(nodeSuffix+number))]
			name = strings.TrimRight(begin, "-") + nodeSuffix + number
		}
		if !slices.ContainsFunc(list, func(a Account) bool { return a.NodeName == name }) {
			return name
		}
	}
}
