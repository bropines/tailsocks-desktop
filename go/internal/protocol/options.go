package protocol

const MethodAccountOptions = "account.options" // OptionsParams -> {}; restarts a running tailscaled

// Options are settings that tailscaled reads when it starts. See
// account.Options for what each one does.
type Options struct {
	KillSwitch      bool `json:"kill_switch"`
	KillSwitchDNS   bool `json:"kill_switch_dns"`
	KillSwitchCGNAT bool `json:"kill_switch_cgnat"`
	// ProxyAuth says that the proxies need a password. MethodAccountProxyAuth
	// changes it.
	ProxyAuth bool `json:"proxy_auth,omitempty"`

	// These change with ControlParams.
	ControlProxy         string `json:"control_proxy,omitempty"`          // without its password
	ControlProxyPassword bool   `json:"control_proxy_password,omitempty"` // there is one
	DNSServers           string `json:"dns_servers,omitempty"`
	DNSRescueOff         bool   `json:"dns_rescue_off,omitempty"`
	// ProxyDoH is a DNS-over-HTTPS server for the names that programs give
	// the proxies, except for the tailnet's names; "" is tailscaled's own
	// resolver for all of them. See DNS.Proxies.
	ProxyDoH string `json:"proxy_doh,omitempty"`

	// KillSwitchAllow are networks with commas. It changes with AllowParams.
	KillSwitchAllow string `json:"kill_switch_allow,omitempty"`

	// ControlPort80 tries port 80 of an https:// control server first. Other
	// servers do not depend on it.
	ControlPort80 bool `json:"control_port_80,omitempty"`

	// KillSwitchSearch adds the system's search domains also to names that
	// the kill switch may ask directly. It is a leak, and only matters with
	// the kill switch.
	KillSwitchSearch bool `json:"kill_switch_search,omitempty"`
	// TaildropWatch notices sooner that the sender of a file is gone.
	TaildropWatch bool `json:"taildrop_watch,omitempty"`

	// DNSWithoutControlProxy asks DNS servers directly, and not through a
	// SOCKS5 proxy for the control server. It changes with ControlParams.
	DNSWithoutControlProxy bool `json:"dns_without_control_proxy,omitempty"`
	// NoSystemProxy does not ask the system's proxy (WinHTTP on Windows) for
	// the control server. It changes with ControlParams.
	NoSystemProxy bool `json:"no_system_proxy,omitempty"`

	// These change with ByeDPIParams. While ByeDPI is on, ControlProxy is not
	// used.
	ByeDPI        bool   `json:"byedpi,omitempty"`
	ByeDPIFlags   string `json:"byedpi_flags,omitempty"`
	ByeDPINoIPv6  bool   `json:"byedpi_no_ipv6,omitempty"`
	ByeDPIProgram string `json:"byedpi_program,omitempty"`
	// NetmapCacheOff changes with NetmapCacheParams.
	NetmapCacheOff bool `json:"netmap_cache_off,omitempty"`
	// LANAuthDelayOff turns off the pause after a wrong proxy password from the
	// local network (enforced inside tailscaled's patch 99d).
	LANAuthDelayOff bool `json:"lan_auth_delay_off,omitempty"`
	// HTTPOff: tailscaled runs without its HTTP proxy, and Account.HTTPAddr is
	// "". The port is kept. Changes with OptionsParams.
	HTTPOff bool `json:"http_off,omitempty"`
}

// OptionsParams changes only the fields that are present.
type OptionsParams struct {
	ID               string `json:"id"`
	KillSwitch       *bool  `json:"kill_switch,omitempty"`
	KillSwitchDNS    *bool  `json:"kill_switch_dns,omitempty"`
	KillSwitchCGNAT  *bool  `json:"kill_switch_cgnat,omitempty"`
	ControlPort80    *bool  `json:"control_port_80,omitempty"`
	KillSwitchSearch *bool  `json:"kill_switch_search,omitempty"`
	TaildropWatch    *bool  `json:"taildrop_watch,omitempty"`
	LANAuthDelayOff  *bool  `json:"lan_auth_delay_off,omitempty"`
	HTTPOff          *bool  `json:"http_off,omitempty"`
}
