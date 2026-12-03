package protocol

// TailCat tunnels need no account. Their traffic, and what finds their relay,
// goes outside of every account, exit node and kill switch. No address, key
// or password is in a snapshot, a plan or an error. They come in with
// TailcatSettings, and only MethodTailcatCopy gives one out.
const (
	// MethodTailcatSave adds a tunnel, or changes one that does not run. It
	// starts nothing and connects to nothing.
	MethodTailcatSave = "tailcat.save" // TailcatSettings -> TailcatParams
	// MethodTailcatGet answers without the address.
	MethodTailcatGet = "tailcat.get" // TailcatParams -> TailcatSettings
	// MethodTailcatAsk says what a start would do. It connects to nothing but
	// the local TUN service. Show all of it, and call MethodTailcatStart only
	// after a yes to exactly this.
	MethodTailcatAsk = "tailcat.ask" // TailcatParams -> TailcatPlan
	// MethodTailcatStart fails if the plan is not true any more. How the
	// start goes on is in the snapshot.
	MethodTailcatStart  = "tailcat.start"  // TailcatStartParams -> {}
	MethodTailcatStop   = "tailcat.stop"   // TailcatParams -> {}; stays stopped
	MethodTailcatRemove = "tailcat.remove" // TailcatParams -> {}; with its secrets; only if it does not run
	// MethodTailcatForget forgets a relay that was looked up, so the next
	// start asks for it again. Only if the tunnel does not run.
	MethodTailcatForget = "tailcat.forget_relay" // TailcatParams -> {}
	// MethodTailcatCreate gives a server an address, or another one. It asks
	// TailcatSite for its relays and then each of them for the time that it
	// needs, outside of every account and kill switch. The old address stops
	// to work. So ask the user first. Only if the server does not run.
	MethodTailcatCreate = "tailcat.create" // TailcatParams -> {}
	// MethodTailcatCopy is only for a click on "copy", or on "show the QR code
	// of the address". Such a code is only kept while it is seen, and
	// TailcatCopyParams.For must then say what the user was told.
	MethodTailcatCopy = "tailcat.copy" // TailcatCopyParams -> TailcatSecret
	// MethodTailcatLog answers with what this layer has seen of a tunnel.
	MethodTailcatLog = "tailcat.log" // TailcatParams -> TailcatLog
)

// TailcatLogSize is how many events of a tunnel are kept, and only in the
// memory of the layer.
const TailcatLogSize = 50

// TailcatSite has the list of relays.
const TailcatSite = "tailcat.dev"

// Kinds of tunnels. A client shows one that it does not know, but offers only
// to stop or remove it.
const (
	TailcatClient = "client" // ports here lead to a server
	TailcatServer = "server" // ports of this computer, for others
)

// What TailcatTunnel.State can be. Another one is not known.
const (
	TailcatStopped   = "stopped" // it is certain that no process runs
	TailcatStarting  = "starting"
	TailcatConnected = "connected" // of a client
	// TailcatNoAnswer: the server is off, does not know this key or cannot be
	// reached through its relay. The client goes on asking.
	TailcatNoAnswer = "no_answer"
	// TailcatServing is a server that runs. Until a client connects, it is
	// not known whether the server has reached its relay.
	TailcatServing = "serving"
	TailcatWaiting = "waiting" // it ended and will be started again
	// TailcatAsk: nothing runs. The user wants the tunnel, but must see a new
	// plan first: a kill switch is on that was not there for the last yes, the
	// relay has to be looked up, or it was and has no TLS check.
	TailcatAsk = "ask"
	// TailcatFailed: it is not tried again, see Problem. A process may run if
	// it is not certain which one that is.
	TailcatFailed = "failed"
)

// What TailcatTunnel.Path can be. Empty is not known.
const (
	TailcatDirect = "direct"
	TailcatRelay  = "relay"
)

// Who may use a server.
const (
	TailcatListed = "listed" // only clients with a listed key
	TailcatAnyone = "anyone" // everybody who has its address
)

// What MethodTailcatCopy copies.
const (
	TailcatCopyAddress = "address" // the address of the server
	TailcatCopyKey     = "key"     // a client's public key, for the list of a server
	TailcatCopySocks   = "socks"   // the proxy with its user name and password
	// TailcatCopyCommand is how the program tailcat reaches the same: lines of
	// "tailcat forward" and "tailcat socks" with the address, as Android
	// copies them. The proxy's user name and password are not in it.
	TailcatCopyCommand = "command"
)

// Tailcat is in the snapshot. It is missing from an older layer.
type Tailcat struct {
	Tunnels []TailcatTunnel `json:"tunnels"`
	// Problem says why none can be started.
	Problem string `json:"problem,omitempty"`
}

type TailcatTunnel struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`

	State   string `json:"state"`
	Problem string `json:"problem,omitempty"` // also beside a good state
	Path    string `json:"path,omitempty"`
	// LatencyMS belongs to Path.
	LatencyMS int `json:"latency_ms,omitempty"`
	Active    int `json:"active,omitempty"` // open connections

	Forwards []TailcatForward `json:"forwards,omitempty"`
	Socks    string           `json:"socks,omitempty"` // an address here
	// Relays are the servers of the relay. They are missing until it is known.
	Relays []string `json:"relays,omitempty"`
	// LookedUp: the relay comes from MethodTailcatForget's list.
	LookedUp bool `json:"looked_up,omitempty"`

	TailcatServes
	// Address: there is one, so a server can be started.
	Address bool `json:"address,omitempty"`
	Served  int  `json:"served,omitempty"` // connections so far
	// Clients are those of a server that have connections open now. If it is
	// 0 and Active is not, it is not known. A client without an open
	// connection is never counted: whether it is there cannot be known.
	Clients int `json:"clients,omitempty"`
}

// TailcatServes is what a server makes reachable, and for whom.
type TailcatServes struct {
	// Targets are addresses of this computer, in TCP, and UDPTargets in UDP.
	// A layer without UDP has none of the second.
	Targets    []string `json:"targets,omitempty"`
	UDPTargets []string `json:"udp_targets,omitempty"`
	Access     string   `json:"access,omitempty"`
	Keys       int      `json:"keys,omitempty"` // how many are listed
}

// TailcatForward goes from an address here to a port of the server, or to an
// address behind it.
type TailcatForward struct {
	From string `json:"from"`
	To   string `json:"to"`
	// UDP: it is one of UDP. Whether the server takes it cannot be known.
	UDP bool `json:"udp,omitempty"`
}

type TailcatParams struct {
	ID string `json:"id"`
}

type TailcatSettings struct {
	ID   string `json:"id,omitempty"` // empty adds one
	Name string `json:"name"`
	Kind string `json:"kind"` // it cannot be changed

	// Address is the server's. Empty keeps the old one.
	Address string `json:"address,omitempty"`
	// Forwards are like "8080, 18080:80, 3001:192.168.1.5:3001".
	Forwards string `json:"forwards,omitempty"`
	// UDPForwards are the same in UDP. One may have the port of a TCP
	// forward, but not that of SOCKS5. SOCKS5 always takes UDP too.
	UDPForwards string `json:"udp_forwards,omitempty"`
	// Socks is a port, or 0 for none. Its password is made by the layer.
	Socks int `json:"socks,omitempty"`

	// Of a server. Ports are of this computer, like "22, 8080". Our own
	// proxies and tunnels are refused.
	Ports string `json:"ports,omitempty"`
	// UDPPorts are the same in UDP. A server needs one of the two.
	UDPPorts string `json:"udp_ports,omitempty"`
	// Access must be TailcatListed or TailcatAnyone. Ask the user about the
	// second one. With the first, Allow are public keys of clients,
	// "nodekey:…", and without any the server does not start. With the
	// second, Allow must be empty.
	Access string `json:"access,omitempty"`
	Allow  string `json:"allow,omitempty"`
}

// TailcatPlan is what a start does now.
type TailcatPlan struct {
	ID string `json:"id"`
	// Token stands for all of this and for the settings.
	Token string `json:"token"`
	Name  string `json:"name"`
	Kind  string `json:"kind"`

	Forwards []TailcatForward `json:"forwards,omitempty"`
	Socks    string           `json:"socks,omitempty"`

	// Relays are the relay's servers. If it is not known yet, Site is asked
	// first, and they are known afterwards. One of the two is always there.
	Relays []string `json:"relays,omitempty"`
	Site   string   `json:"site,omitempty"`
	// Insecure: TLS does not check who the relay is.
	Insecure bool `json:"insecure,omitempty"`
	// Protected are the names of the accounts whose kill switch is on, or of
	// which that is not known. It does not protect this tunnel.
	Protected []string `json:"protected,omitempty"`
	// Proxy is the system's, without its name and password. Site and the
	// relay may be reached through it, but never a direct connection.
	Proxy string `json:"proxy,omitempty"`

	TailcatServes
}

type TailcatStartParams struct {
	ID    string `json:"id"`
	Token string `json:"token"`
}

type TailcatCopyParams struct {
	ID   string `json:"id"`
	What string `json:"what"`
	// For is whom the server lets in, as the user was told. If that has
	// changed, the answer is an error. Empty is not checked.
	For string `json:"for,omitempty"`
}

// TailcatSecret is only for the clipboard, and for a QR code that is seen now.
type TailcatSecret struct {
	Text string `json:"text"`
}

// TailcatLog has the latest event last.
type TailcatLog struct {
	Events []TailcatEvent `json:"events"`
}

// TailcatEvent is a change of a tunnel that TailSocks itself has seen. Nothing
// of the library's own log is in it: that has addresses and keys.
type TailcatEvent struct {
	At      int64  `json:"at"` // Unix time
	State   string `json:"state"`
	Problem string `json:"problem,omitempty"`
	Path    string `json:"path,omitempty"`
}
