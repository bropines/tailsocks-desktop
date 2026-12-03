package server

import (
	"context"
	"fmt"
	"net/netip"

	"github.com/bropines/tailsocks-desktop/go/internal/doctor"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/redact"
)

func init() {
	handle(protocol.MethodSystemNetwork, func(*Server, context.Context, empty) (any, error) {
		return doctor.SystemNetwork(), nil
	})
}

// reportSystem has no addresses, and no names either: an interface can have
// that of an organisation. For the same reason it has no reasons of errors.
func reportSystem(n protocol.SystemNetwork) (lines []string) {
	for _, r := range n.Routes {
		lines = append(lines, fmt.Sprintf("Way to the internet, %s: %s", r.Family, r.State))
	}
	computer, private, other := 0, 0, 0
	for _, d := range n.DNS {
		for _, server := range d.Servers {
			switch addr, err := netip.ParseAddr(server); {
			case err == nil && addr.IsLoopback():
				computer++
			case err == nil && redact.Local(addr):
				private++
			default:
				other++
			}
		}
	}
	all := "yes"
	if n.DNSProblem != "" {
		all = "no"
	}
	return append(lines, fmt.Sprintf("DNS of the system (%s): %d on this computer, %d in private networks, %d others, all could be read: %s",
		n.DNSFrom, computer, private, other, all))
}
