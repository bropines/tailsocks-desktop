package managed

import (
	"net/http"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// The numbers are those of remoteDefaultPolicy in appctr/remote_policy.go.
const (
	codeTime     = 10 * time.Minute
	codeAttempts = 5
	guestTime    = 24 * time.Hour // an owner's pairing lasts until it is removed
	maxPairings  = 8
)

// Class is what a device is to this computer. Each one may do more.
type Class int

const (
	Nobody Class = iota
	Guest
	Owner
)

func (c Class) String() string {
	switch c {
	case Guest:
		return protocol.RemoteGuest
	case Owner:
		return protocol.RemoteOwner
	}
	return ""
}

func classOf(s string) Class {
	switch s {
	case protocol.RemoteGuest:
		return Guest
	case protocol.RemoteOwner:
		return Owner
	}
	return Nobody
}

// Caller is the device behind a connection, as tailscaled says it. Its names
// are from the tailnet and not to be trusted.
type Caller struct {
	Node, Key   string // the stable node ID, and the node key
	User        int64
	Login, Name string
	Tagged      bool // then its user is not a person
	Shared      bool // from another tailnet
}

// Self is this computer, as tailscaled says it at this moment.
type Self struct {
	Identity
	User    int64
	Tagged  bool
	Name    string
	DNSName string
}

// class is what a device can be paired as, see classOf in
// appctr/remote_auth.go: an owner is the same person, not a device with tags
// and not one of another tailnet.
func (c Caller) class(self Self) Class {
	switch {
	case c.Node == "" || self.Node == "" || c.Node == self.Node:
		return Nobody
	case !self.Tagged && !c.Tagged && !c.Shared && c.User != 0 && c.User == self.User:
		return Owner
	}
	return Guest
}

// The operations, by Android's names.
const (
	opStatus      = "status"
	opUnpair      = "unpair"
	opIdentify    = "identify"
	opExitNodes   = "exit_nodes"
	opSetExitNode = "exit_node.set"
	opSettings    = "settings"
	opSetSetting  = "settings.set"
	opAction      = "action"
	opConfirm     = "confirm"
	opElevate     = "elevate.request"
)

// route is one request. Nothing else exists. Who may use it is in the table
// of access.go. Without handle it is never allowed, and refused says why.
type route struct {
	method, path string
	op           string // "" for what needs no pairing
	refused      refusal
	handle       func(m *Manager, rq *request) (int, any)
}

func never(method, path, op string, why refusal) route {
	return route{method: method, path: path, op: op, refused: why}
}

var (
	noFiles = refusal{Error: "files_closed", Message: "a computer does not give access to its files this way"}
	noAsk   = refusal{Error: "forbidden", Message: "a computer has no such permissions"}
)

// routes is everything. The second part is what Android has and a computer
// never does. It is there so that the answer and the journal say why.
var routes []route

func init() { // the handlers use routes
	routes = []route{
		{method: http.MethodGet, path: "/v1/hello", handle: (*Manager).hello},
		{method: http.MethodPost, path: "/v1/pair", handle: (*Manager).pairRequest},
		{method: http.MethodGet, path: "/v1/status", op: opStatus, handle: (*Manager).status},
		{method: http.MethodPost, path: "/v1/unpair", op: opUnpair, handle: (*Manager).unpair},
		{method: http.MethodPost, path: "/v1/identify", op: opIdentify, handle: (*Manager).identify},
		{method: http.MethodGet, path: "/v1/exit-nodes", op: opExitNodes, handle: (*Manager).exitNodes},
		{method: http.MethodPost, path: "/v1/exit-node", op: opSetExitNode, handle: (*Manager).setExitNode},
		{method: http.MethodGet, path: "/v1/settings", op: opSettings, handle: (*Manager).settings},
		{method: http.MethodPost, path: "/v1/settings", op: opSetSetting, handle: (*Manager).setSetting},
		{method: http.MethodPost, path: "/v1/actions", op: opAction, handle: (*Manager).action},
		{method: http.MethodPost, path: "/v1/confirm", op: opConfirm, handle: (*Manager).confirm},
		{method: http.MethodPost, path: "/v1/elevate/request", op: opElevate, handle: (*Manager).elevateRequest},

		never(http.MethodPost, "/v1/permissions/request", "permission.request", noAsk),
		never(http.MethodGet, "/v1/files", "files", noFiles),
		never(http.MethodPost, "/v1/files/delete", "files.delete", noFiles),
		never(http.MethodPost, "/v1/shares/add", "shares.add", noFiles),
		never(http.MethodPost, "/v1/shares/remove", "shares.remove", noFiles),
		never(http.MethodPost, "/v1/storage/list", "storage.list", noFiles),
		never(http.MethodPost, "/v1/storage/send", "storage.send", noFiles),
		never(http.MethodGet, "/v1/diag/report", "diag.report", noFiles),
		never(http.MethodGet, "/v1/diag/log", "diag.log", noFiles),
	}
}

// caps says which parts of the protocol are here at all, by Android's names.
var caps = []string{"oneway", "suggest", "can", "device", "guard", "identify", "relays", "advertise", "elevate"}
