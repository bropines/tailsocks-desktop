package supervisor

import (
	"errors"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/hev"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// defaultDNS is what the kill switch asks through the exit node if that one
// serves no DNS. It is the same as on Android.
const defaultDNS = "1.1.1.1,8.8.8.8"

func viewOptions(o account.Options) protocol.Options {
	return protocol.Options{
		KillSwitch:      o.KillSwitch,
		KillSwitchDNS:   o.KillSwitchDNS,
		KillSwitchCGNAT: o.KillSwitchCGNAT,
		ProxyAuth:       o.ProxyAuth != "",

		ControlProxy:         o.ControlProxy,
		ControlProxyPassword: o.ControlProxySecret != "",
		DNSServers:           o.DNSServers,
		DNSRescueOff:         o.DNSRescueOff,
		ProxyDoH:             o.ProxyDoH,

		KillSwitchAllow: o.KillSwitchAllow,

		ControlPort80: o.ControlPort80,

		KillSwitchSearch: o.KillSwitchSearch,
		TaildropWatch:    o.TaildropWatch,

		DNSWithoutControlProxy: o.DNSWithoutControlProxy,
		NoSystemProxy:          o.NoSystemProxy,

		ByeDPI:          o.ByeDPIPort != 0,
		ByeDPIFlags:     o.ByeDPIFlags,
		ByeDPINoIPv6:    o.ByeDPINoIPv6,
		ByeDPIProgram:   o.ByeDPIProgram,
		NetmapCacheOff:  o.NetmapCacheOff,
		LANAuthDelayOff: bool(o.LANAuthDelayOff),
		HTTPOff:         o.HTTPOff,
	}
}

// optionsEnv is how tailscaled gets the options. With none it gets only the
// default DNS servers, see dnsEnv. TS_EXIT_GUARD_EXPECT is not needed here: the selected
// exit node is in tailscaled's own prefs.
func optionsEnv(o account.Options) (env []string) {
	if o.KillSwitch {
		env = append(env, "TS_EXIT_GUARD=1")
		if directDNSAllowed(o) {
			env = append(env, "TS_EXIT_GUARD_DNS=1")
		}
		if o.KillSwitchCGNAT {
			env = append(env, "TS_EXIT_GUARD_CGNAT=1")
		}
		if o.KillSwitchSearch {
			env = append(env, "TS_EXIT_GUARD_SEARCH=1")
		}
	}
	if o.TaildropWatch {
		env = append(env, "TS_TAILDROP_WATCH_SENDER=1")
	}
	if o.NetmapCacheOff {
		env = append(env, "TS_USE_CACHED_NETMAP=false")
	}
	// "No proxy" also means not the system's one (the author, 2026-12-02).
	if o.NoSystemProxy || o.ControlProxy == account.NoControlProxy {
		env = append(env, "TS_NO_SYSTEM_PROXY=1") // patch 99n; an older tailscaled ignores it
	}
	// Note: the wrong-password pause on LAN proxies lives in tailscaled
	// (patches/desktop/99d-lan-proxy.patch), whose TS_LAN_PROXY parser rejects
	// unknown fields, so o.LANAuthDelayOff is stored and shown here without
	// changing that JSON or patch 99d.
	return append(env, dnsEnv(o)...)
}

// tunnelBypassEnv names the tunnel of TUN via hev for every account, in that
// mode or not (patch 99p; an older tailscaled ignores it). While the tunnel
// exists, tailscaled binds its own sockets to the default route's interface,
// so they leave past the tunnel instead of looping back into the proxy of the
// account in that mode; the other accounts' do not pass through that account
// either. Without the tunnel nothing is bound, as before: binding always
// would cut a proxy account off from networks behind other interfaces and
// other VPNs. So no account needs a restart when the mode changes; the
// connections opened before the tunnel came are made again after their
// timeouts (on macOS about 20 s, VM run 02.12).
func tunnelBypassEnv(goos string) []string {
	if t := hev.Tunnel(goos); t != "" {
		return []string{"TS_TUNNEL_BYPASS=" + t}
	}
	return nil
}

func (i *Instance) options() account.Options {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.acc.Options
}

// MoreThanOptions says why SetOptions would do more than change the options of
// the kill switch. It must only be called in its change, so that this is still
// true when it goes on. Only the user decides about these.
func (i *Instance) MoreThanOptions() error {
	if i.managing.m.View().Change != nil { // see managedProtects
		return errors.New("a paired device has changed something in this account and has not confirmed it yet, and this would keep that change. " +
			"Wait until it is over, or let the user do this in TailSocks")
	}
	if i.done == nil {
		return nil // SetOptions starts nothing then
	}
	failed := i.View().Process == protocol.ProcessFailed // just before done is closed
	select {
	case <-i.done: // it had given up, see startLocked
		failed = true
	default:
	}
	if failed {
		return errors.New("this account has failed and does not run, and this would start it again. Let the user do this in TailSocks")
	}
	return nil
}

// SetOptions records the changed options and restarts a daemon that runs, or
// is about to. If it cannot be stopped, the account shows why and stays
// failed: it must not go on with the old options.
func (i *Instance) SetOptions(change func(*account.Options), record func(account.Options) error) error {
	i.op.Lock()
	defer i.op.Unlock()
	o := i.options()
	old := o
	change(&o)
	if o == old {
		return nil
	}
	if err := record(o); err != nil {
		return err
	}
	i.managedProtects(old, o)
	i.update(func(v *protocol.Account) {
		i.acc.Options = o
		v.Options = viewOptions(o)
		v.HTTPAddr = httpAddr(i.acc)
	})
	if i.done == nil {
		return nil // stopped; the next start uses them
	}
	if o.KillSwitch {
		i.exitEndForKillSwitch()
	}
	grant := i.openLAN()
	if err := i.stopLocked(); err != nil {
		return err
	}
	i.startLocked(grant)
	return nil
}
