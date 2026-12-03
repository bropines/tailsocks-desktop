package server

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const exposureTimeout = 5 * time.Second

func init() {
	handle(protocol.MethodAccountLive, func(s *Server, ctx context.Context, p protocol.AccountParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		return i.Live(ctx, s.wanted(p.ID)), nil
	})
}

// wanted is what is recorded.
func (s *Server) wanted(id string) bool {
	return slices.ContainsFunc(s.accounts(), func(a account.Account) bool { return a.ID == id && a.Enabled })
}

// facts are what the report asks an account for.
type facts struct {
	live     protocol.Live
	exposure protocol.Exposure
}

// askAll asks all accounts at the same time, so that some which do not answer
// cost only some seconds. An account that has just been removed is missing.
func (s *Server) askAll(ctx context.Context, snap protocol.Snapshot) map[string]facts {
	var mu sync.Mutex
	all := map[string]facts{}
	var wg sync.WaitGroup
	for _, a := range snap.Accounts {
		i, err := s.instance(a.ID)
		if err != nil {
			continue
		}
		wg.Go(func() {
			f := facts{live: i.Live(ctx, s.wanted(a.ID))}
			if a.Process == protocol.ProcessRunning {
				ctx, cancel := context.WithTimeout(ctx, exposureTimeout)
				defer cancel()
				f.exposure = i.Exposure(ctx)
			}
			mu.Lock()
			defer mu.Unlock()
			all[a.ID] = f
		})
	}
	wg.Wait()
	return all
}

// reportFacts says what an account does now, how it is set up and what it
// opens. It only has states, counts, yes and no. Names, addresses, paths, port
// numbers and the reasons of errors, which may have any of these, stay out.
func reportFacts(a protocol.Account, f facts) (lines []string) {
	add := func(format string, args ...any) { lines = append(lines, fmt.Sprintf(format, args...)) }
	l, o := f.live, a.Options
	switch {
	case l.At == 0:
		add("Wanted: not known")
	case l.Started == 0:
		add("Wanted: %s, tailscaled runs for: not known, or it does not run", yes(l.Wanted))
	default:
		add("Wanted: %s, tailscaled runs for: %s", yes(l.Wanted), span(time.Duration(l.At-l.Started)*time.Second))
	}
	if n := l.Network; n != nil {
		add("Home relay: %s, devices with traffic: %d direct, %d through a relay, %d through another device, %d in an unknown way",
			yes(n.Relay != ""), n.Direct, n.Relayed, n.PeerRelay, n.Unknown)
		add("Received: %d MB, sent: %d MB", n.Rx>>20, n.Tx>>20)
	} else {
		add("Devices with traffic: not known")
	}

	way := "as the system says"
	if scheme, _, ok := strings.Cut(o.ControlProxy, "://"); ok {
		way = "a proxy (" + scheme + ")"
	} else if o.ControlProxy != "" {
		way = "no proxy"
	}
	if o.ByeDPI {
		state := "not known"
		if a.ByeDPI != nil {
			state = a.ByeDPI.State
		}
		way = fmt.Sprintf("ByeDPI (%s, own arguments: %s, own program: %s)",
			state, yes(o.ByeDPIFlags != ""), yes(o.ByeDPIProgram != ""))
	}
	add("Way to the control server: %s, port 80 first: %s, system proxy asked: %s", way, yes(o.ControlPort80), yes(!o.NoSystemProxy))
	if a.ControlProblem != nil {
		add("The control server cannot be reached")
	}
	add("Own DNS servers: %d, asked if the tailnet's DNS is silent: %s, around the SOCKS5 proxy: %s, own DoH server for the proxies' names: %s",
		parts(o.DNSServers), yes(!o.DNSRescueOff), yes(o.DNSWithoutControlProxy), yes(o.ProxyDoH != ""))
	add("Saved network map: %s, notices a lost Taildrop sender sooner: %s, search domains past the kill switch: %s",
		yes(!o.NetmapCacheOff), yes(o.TaildropWatch), yes(o.KillSwitchSearch))
	if p := a.Prefs; p != nil {
		add("DNS of the tailnet: %s, local network if the exit node fails: %s", yes(!p.TailnetDNSOff), yes(p.ExitNodeLAN))
	}
	add("Proxy password: %s", yes(o.ProxyAuth))
	if set := a.Settings; set != nil {
		add("Restarts in a row: %d (0 is no limit)", set.RestartLimit)
		add("Open to the tailnet: SOCKS5 %s, HTTP %s, without the protection of UDP: %s",
			yes(set.OpenSocks), yes(set.OpenHTTP), yes(set.OpenUDP))
		add("Other ports closed to the tailnet: %s, except: %d, stop if closing is not certain: %s",
			yes(set.Strict), parts(set.OpenPorts), yes(set.StopIfOpen))
	}
	if a.Reach != nil {
		add("These settings for the tailnet are not in force: %s", a.Reach.State)
	}
	if a.ReachStopped != nil {
		add("It was stopped because closing was not certain")
	}
	if s := a.Sharing; s != nil {
		add("Shares folders: %s, now: %d, with a problem: %s", yes(s.On), s.Served, cmp.Or(s.Problem, "no"))
	}
	if e := f.exposure.Node; e != nil {
		add("Offers: exit node %s, subnets %d, SSH %s, more: %s", yes(e.ExitNode), len(e.Routes), yes(e.SSH),
			cmp.Or(strings.Join(e.More, ", "), "nothing"))
	} else {
		add("Offers: not known")
	}
	if e := f.exposure.Serve; e != nil {
		internet := 0
		for _, entry := range e.Entries {
			if entry.Internet {
				internet++
			}
		}
		add("Serve: %d, with Funnel: %d, has unknown parts: %s", len(e.Entries), internet, yes(e.Fixed != ""))
	} else {
		add("Serve: not known")
	}
	return lines
}

// parts counts those of a list with commas.
func parts(list string) int {
	if list == "" {
		return 0
	}
	return strings.Count(list, ",") + 1
}

func yes(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

// span has the two largest units, as in Android: 12s, 5m, 2h14m, 3d4h.
func span(d time.Duration) string {
	const day = 24 * time.Hour
	switch d = max(d, 0); {
	case d < time.Minute:
		return fmt.Sprintf("%ds", d/time.Second)
	case d < time.Hour:
		return fmt.Sprintf("%dm", d/time.Minute)
	case d < day:
		return fmt.Sprintf("%dh%dm", d/time.Hour, d%time.Hour/time.Minute)
	}
	return fmt.Sprintf("%dd%dh", d/day, d%day/time.Hour)
}
