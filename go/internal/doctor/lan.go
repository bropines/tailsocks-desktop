package doctor

import (
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// lan repeats what is known about the proxies at addresses of the local
// network. It opens nothing and connects nowhere. An account that does not
// want it, or does not run, has nothing to say.
func lan(accounts []Account) (all []protocol.Check) {
	for _, a := range accounts {
		if a.LAN == nil || a.Process == protocol.ProcessStopped {
			continue
		}
		add := func(code string, what args) {
			c := found("lan", code, what)
			c.Account = a.ID
			all = append(all, c)
		}
		if a.LAN.Problem != "" {
			add("lan-problem", args{"reason": a.LAN.Problem})
		}
		var open []string
		for _, s := range a.LAN.Addresses {
			where := s.Address + " (" + s.Interface + ")"
			switch s.State {
			case protocol.LANOpen:
				open = append(open, where)
			case protocol.LANClosed:
				why := s.Reason
				if why == "" {
					why = s.Why
				}
				add("lan-closed", args{"address": where, "reason": why})
			default:
				add("lan-unknown", args{"address": where})
			}
		}
		if len(open) > 0 {
			add("lan-open", args{"addresses": strings.Join(open, ", ")})
		}
	}
	return all
}
