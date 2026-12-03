package protocol

// The DNS bridge: a DNS server on this computer for the whole app, run by the
// layer. It asks the resolver of one account (100.100.100.100, which knows the
// tailnet's names and split DNS, and forwards the rest through the account's
// exit node), over TCP through that account's SOCKS5 proxy. If the account
// cannot be used it answers SERVFAIL, and never asks anybody else. It has no
// password: whoever reaches the address can use it.
const MethodDNSBridgeSet = "dns_bridge.set" // DNSBridgeParams -> DNSBridge

// DNSBridge.State. A client must accept others, and then shows Problem.
const (
	DNSBridgeOff      = "off"
	DNSBridgeStarting = "starting" // wanted, and not listening yet
	DNSBridgeOn       = "on"       // listening at Listen
	DNSBridgeError    = "error"    // wanted, and not listening: see Problem
)

// DNSBridgeDefaultPort is the port until the user chooses another one. It never
// changes by itself.
const DNSBridgeDefaultPort = 1053

// DNSBridge is in Snapshot.DNSBridge. An older layer does not send it.
type DNSBridge struct {
	On      bool   `json:"on"`
	Account string `json:"account,omitempty"` // ID, or empty if none is chosen
	Address string `json:"address"`           // what the user chose, 127.0.0.1 by default
	Port    int    `json:"port"`
	State   string `json:"state"`
	// Listen is host:port while State is DNSBridgeOn.
	Listen string `json:"listen,omitempty"`
	// Problem is why it does not listen with DNSBridgeError, and with
	// DNSBridgeOn why the newest query failed, if it did.
	Problem string `json:"problem,omitempty"`
	// Outside is true if Address is not on this computer alone: devices of the
	// network can then use the bridge, and it has no password.
	Outside  bool   `json:"outside,omitempty"`
	Queries  uint64 `json:"queries"`
	Failures uint64 `json:"failures"` // queries answered with SERVFAIL by the bridge itself
}

// DNSBridgeParams changes only the fields that are present. If one is wrong,
// nothing changes. A change is saved before it is done: if the bridge cannot
// start, the error says why, and the settings stay.
type DNSBridgeParams struct {
	On      *bool   `json:"on,omitempty"`
	Account *string `json:"account,omitempty"` // an account's ID
	Address *string `json:"address,omitempty"` // an IP address, or "localhost"
	Port    *int    `json:"port,omitempty"`
}
