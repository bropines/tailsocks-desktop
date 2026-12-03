package protocol

const MethodAccountSettings = "account.settings" // SettingsParams -> {}; no restart

// Settings need no restart of tailscaled, which follows those for the tailnet
// within about a second. Closing a proxy also ends what devices in the tailnet
// have open with it, within about two seconds more. Their connections to other
// programs' ports stay, also when Strict would refuse a new one, and so does
// everything that programs on this computer have open.
type Settings struct {
	// RestartLimit is how often in a row a tailscaled that ends is started
	// again, or 0 for no limit.
	RestartLimit int `json:"restart_limit"`
	// OpenSocks and OpenHTTP let the devices of this account's tailnet use
	// its proxies. An open proxy does not connect to this computer itself, not
	// even for local programs. The proxies of other accounts stay closed.
	OpenSocks bool `json:"open_socks"`
	OpenHTTP  bool `json:"open_http"`
	// Strict closes the other ports of this computer to the tailnet, except
	// OpenPorts, for example "5555,udp:1234".
	Strict    bool   `json:"strict"`
	OpenPorts string `json:"open_ports"`
	// OpenUDP turns off a protection: while SOCKS5 is open to the tailnet, it
	// does not check from which device of this tailnet the UDP comes. An older
	// layer does not send it: then it is not known.
	OpenUDP bool `json:"open_udp"`
	// StopIfOpen: if Reach has been ReachMayBeOpen for about a minute, the
	// layer stops the account and does not start it again by itself, see
	// ReachStopped. An older layer does not send it: then it does not do this.
	StopIfOpen bool `json:"stop_if_open"`
	// ExitDirectAuto goes direct by itself once the selected exit node has
	// been gone for ExitDirectGrace seconds, see MethodAccountExitDirect. It
	// does nothing while the kill switch is not certainly off. An older layer
	// does not send it: then it cannot.
	ExitDirectAuto  bool  `json:"exit_direct_auto"`
	ManagedPortOpen *bool `json:"managed_port_open,omitempty"`
}

// ExitDirectGrace is how many seconds the exit node must be gone before
// Settings.ExitDirectAuto acts, the same as on Android.
const ExitDirectGrace = 20

// SettingsParams changes only the fields that are present. If one is wrong,
// nothing changes.
type SettingsParams struct {
	ID           string  `json:"id"`
	RestartLimit *int    `json:"restart_limit,omitempty"`
	OpenSocks    *bool   `json:"open_socks,omitempty"`
	OpenHTTP     *bool   `json:"open_http,omitempty"`
	Strict       *bool   `json:"strict,omitempty"`
	OpenPorts    *string `json:"open_ports,omitempty"` // never a port of a proxy
	OpenUDP      *bool   `json:"open_udp,omitempty"`
	StopIfOpen   *bool   `json:"stop_if_open,omitempty"`
	// ExitDirectAuto true is refused while the kill switch is not certainly off.
	ExitDirectAuto  *bool `json:"exit_direct_auto,omitempty"`
	ManagedPortOpen *bool `json:"managed_port_open,omitempty"`
}
