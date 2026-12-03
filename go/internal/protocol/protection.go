package protocol

// MethodAccountProxyAuth reads or changes the password of an account's two
// proxies. It is the only method that ever sends or takes the password.
const MethodAccountProxyAuth = "account.proxy_auth" // ProxyAuthParams -> ProxyAuth

// Actions of MethodAccountProxyAuth. All but "get" answer {} and restart a
// running tailscaled.
const (
	ProxyAuthGet      = "get" // only when the user asks to see or copy it
	ProxyAuthSet      = "set"
	ProxyAuthGenerate = "generate" // a new random password
	ProxyAuthClear    = "clear"    // the proxies need no password any more
)

type ProxyAuthParams struct {
	ID     string `json:"id"`
	Action string `json:"action"`
	// User is for "set" and "generate". With "generate" it may be empty.
	User     string `json:"user,omitempty"`
	Password string `json:"password,omitempty"` // only for "set"
}

// ProxyAuth is the answer to "get". It is never in a snapshot.
type ProxyAuth struct {
	User     string `json:"user,omitempty"`
	Password string `json:"password,omitempty"`
}

// KillSwitch is what tailscaled's own warnings say about the kill switch.
type KillSwitch struct {
	// Blocking: it refuses, because the selected exit node has no route. It
	// is only set once something was refused.
	Blocking bool `json:"blocking"`
	// DirectDNS: in the last minute public names were asked directly.
	DirectDNS bool `json:"direct_dns"`
}
