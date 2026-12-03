package managed

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/remote"
)

// The order of the checks is that of appctr/remote_server.go: how often, the
// form of the request, the device, how often it asks, the path, the token,
// the rights, and only then the body. So a path says nothing to a device that
// may not use it.

// deniedEvery is how often one device can add a refusal to the journal.
const deniedEvery = 10 * time.Minute

type request struct {
	ctx      context.Context
	epoch    uint64 // see Manager
	conn     *gated
	addr     string
	route    *route
	token    string // what it has sent
	modern   bool   // it knows what came after the first version
	caller   Caller
	self     Self
	class    Class // of the pairing, or Owner while it has the rights of one for a while
	elevated *elevation
	left     int64
	body     []byte
}

type refusal struct {
	Error   string `json:"error"`
	Message string `json:"message,omitempty"`
}

func write(w http.ResponseWriter, status int, v any) {
	h := w.Header()
	h.Set("Content-Type", "application/json")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func (m *Manager) serveHTTP(w http.ResponseWriter, r *http.Request) {
	defer func() {
		if err := recover(); err != nil { // the rest of it could be from the request
			m.logf("remote management: a request has failed: %T", err)
			panic(http.ErrAbortHandler)
		}
	}()
	if !m.global.allow("") {
		tooOften(w)
		return
	}
	forbidden := refusal{Error: "forbidden"}
	// TailSocks connects to an address and sends no Origin. A browser on a
	// paired device speaks as that device too, so no web page may get here.
	if r.Header.Get("Origin") != "" || !hostIsAddress(r.Host) {
		write(w, http.StatusForbidden, forbidden)
		return
	}
	conn, _ := r.Context().Value(connKey{}).(*gated)
	ctx, cancel := context.WithTimeout(r.Context(), askTimeout)
	defer cancel()
	m.mu.Lock()
	rq := &request{
		ctx: ctx, epoch: m.epoch, conn: conn, addr: r.RemoteAddr, token: bearer(r),
		modern: r.Header.Get("X-Tailsocks-Remote") != "", left: -1,
	}
	m.mu.Unlock()
	var err error
	rq.caller, rq.self, err = m.who(ctx, r.RemoteAddr)
	if err != nil || conn == nil || !conn.same(rq.caller, rq.self) {
		w.Header().Set("Connection", "close")
		write(w, http.StatusForbidden, forbidden)
		return
	}
	if !m.perNode.allow(rq.caller.Node) {
		tooOften(w)
		return
	}
	known := func(t route) bool { return t.path == r.URL.Path }
	at := slices.IndexFunc(routes, func(t route) bool { return known(t) && t.method == r.Method })
	switch {
	case at >= 0:
	case slices.ContainsFunc(routes, known):
		write(w, http.StatusMethodNotAllowed, refusal{Error: "method_not_allowed"})
		return
	default:
		write(w, http.StatusNotFound, refusal{Error: "not_found"})
		return
	}
	rq.route = &routes[at]
	if rq.route.op != "" {
		m.mu.Lock()
		status, why := m.authorize(rq)
		m.mu.Unlock()
		if status != 0 {
			write(w, status, why)
			return
		}
	}
	if r.Method == http.MethodPost {
		status := 0
		if rq.body, status = readBody(w, r); status != 0 {
			write(w, status, refusal{Error: "bad_request"})
			return
		}
	}
	status, v := rq.route.handle(m, rq)
	write(w, status, v)
}

func tooOften(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "1")
	write(w, http.StatusTooManyRequests, refusal{Error: "slow_down"})
}

// hostIsAddress reports whether Host is an IP address, with or without a port.
func hostIsAddress(host string) bool {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	_, err := netip.ParseAddr(strings.TrimSuffix(strings.TrimPrefix(host, "["), "]"))
	return err == nil
}

func bearer(r *http.Request) string {
	scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	if !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	return strings.TrimSpace(token)
}

func readBody(w http.ResponseWriter, r *http.Request) (body []byte, status int) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	var tooBig *http.MaxBytesError
	switch {
	case errors.As(err, &tooBig):
		return nil, http.StatusRequestEntityTooLarge
	case err != nil:
		return nil, http.StatusBadRequest
	case len(body) == 0:
		return []byte("{}"), 0
	}
	if t, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || t != "application/json" {
		return nil, http.StatusUnsupportedMediaType
	}
	return body, 0
}

// decode takes one object without unknown fields.
func decode(body []byte, into any) bool {
	d := json.NewDecoder(bytes.NewReader(body))
	d.DisallowUnknownFields()
	if d.Decode(into) != nil {
		return false
	}
	_, err := d.Token()
	return err == io.EOF
}

// current needs mu. It is false if it was turned off, or the account has
// logged out or in, since the request asked tailscaled.
func (m *Manager) current(rq *request) bool {
	if !m.on || m.closed || rq.epoch != m.epoch {
		return false
	}
	m.expire()
	ok := m.adopt(rq.self.Identity)
	rq.epoch = m.epoch // this request has brought it
	return ok
}

// noHash makes a missing pairing cost the same as a wrong token.
var noHash = hashToken("no such pairing")

// authorize checks the token and the rights. 0 lets the request go on. It
// needs mu.
func (m *Manager) authorize(rq *request) (status int, why refusal) {
	token := rq.token
	if !m.current(rq) {
		return http.StatusServiceUnavailable, refusal{Error: "unavailable"}
	}
	c := rq.caller
	p, hash := m.store.find(c.Node), noHash
	if p != nil {
		hash = p.Hash
	}
	unauthorized := refusal{Error: "unauthorized"}
	if !matches(token, hash) || p == nil {
		if p != nil && token != "" {
			m.denied(c, p.Class, "wrong_token")
		}
		return http.StatusUnauthorized, unauthorized
	}
	class := classOf(p.Class)
	switch {
	case p.User != c.User:
		m.denied(c, p.Class, "user_changed")
		return http.StatusUnauthorized, unauthorized
	case c.class(rq.self) < class: // it or this computer has got tags
		m.denied(c, p.Class, "class_lost: "+p.Class)
		return http.StatusUnauthorized, unauthorized
	}
	p.LastUsed = m.clock.Now().Unix()
	if rq.elevated = m.elevationOf(p); rq.elevated != nil {
		class = Owner
	}
	rq.class, rq.left = class, m.store.left(p)
	if m.store.stale() {
		m.save(false)
	}
	if rq.route.handle == nil {
		m.denied(c, p.Class, "op_never: "+rq.route.op)
		return http.StatusForbidden, rq.route.refused
	}
	if reason, answer := m.store.data.Access.mayOp(rq.route.op, class, rq.modern); reason != "" {
		m.denied(c, p.Class, reason)
		return http.StatusForbidden, answer
	}
	return 0, refusal{}
}

// denied needs mu. Every entry is a write, so there are not many of one device.
func (m *Manager) denied(c Caller, class, why string) {
	now := m.clock.Now().Unix()
	for _, e := range slices.Backward(m.store.data.Events) {
		if e.Op == protocol.ManagedDenied && e.Node == c.Node {
			if ago := now - e.Time; ago >= 0 && ago < int64(deniedEvery/time.Second) {
				return
			}
			break
		}
	}
	m.logf("remote management: refused %s of %s", why, c.Node)
	m.note(protocol.ManagedEvent{Op: protocol.ManagedDenied, Node: c.Node, Name: c.Name, Class: class, Detail: why})
}

// hello says the same to every device, and nothing about the one that asks.
func (m *Manager) hello(rq *request) (int, any) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.current(rq) {
		return http.StatusServiceUnavailable, refusal{Error: "unavailable"}
	}
	return http.StatusOK, struct {
		App         string `json:"app"`
		API         int    `json:"api"`
		DeviceClass string `json:"deviceClass"` // Android knows no computers
		Name        string `json:"name"`
		Node        string `json:"nodeId"`
		Pairing     bool   `json:"pairing"`
	}{"tailsocks", 1, "", rq.self.Name, rq.self.Node, m.window != nil}
}

func (m *Manager) unpair(rq *request) (int, any) {
	var in struct{}
	if !decode(rq.body, &in) {
		return http.StatusBadRequest, refusal{Error: "bad_request"}
	}
	m.mu.Lock()
	defer m.changed()
	defer m.mu.Unlock()
	if !m.current(rq) {
		return http.StatusServiceUnavailable, refusal{Error: "unavailable"}
	}
	if p, found := m.store.remove(rq.caller.Node); found {
		m.endElevation(p.Node, endPairing)
		m.armElevation()
		m.store.add(protocol.ManagedEvent{Op: protocol.ManagedUnpaired, Node: p.Node, Name: p.Name, Class: p.Class, OK: true})
		if m.removed() != nil {
			return http.StatusInternalServerError, refusal{"not_saved", "unpaired, but it could not be written to the disk yet"}
		}
	}
	return http.StatusOK, struct{}{}
}

// identify only shows the name that the tailnet has for the device. Nobody
// knows whether the app is open and somebody looks at it.
func (m *Manager) identify(rq *request) (int, any) {
	var in struct{}
	if !decode(rq.body, &in) {
		return http.StatusBadRequest, refusal{Error: "bad_request"}
	}
	if !m.asks.allow(rq.caller.Node) {
		return http.StatusTooManyRequests, refusal{Error: "slow_down"}
	}
	m.mu.Lock()
	defer m.changed()
	defer m.mu.Unlock()
	if !m.current(rq) {
		return http.StatusServiceUnavailable, refusal{Error: "unavailable"}
	}
	m.note(protocol.ManagedEvent{
		Op: protocol.ManagedIdentify, Node: rq.caller.Node, Name: rq.caller.Name, Class: rq.class.String(), OK: true,
	})
	return http.StatusOK, struct {
		Result string `json:"result"`
	}{"unseen"}
}

type statusAnswer struct {
	Running      bool      `json:"running"`
	BackendState string    `json:"backendState"`
	Version      string    `json:"version"`
	AppVersion   string    `json:"appVersion"`
	DeviceClass  string    `json:"deviceClass"`
	Name         string    `json:"name"`
	DNSName      string    `json:"dnsName"`
	Node         string    `json:"nodeId"`
	ExitNode     *ExitNode `json:"exitNode,omitempty"`
	Health       []string  `json:"health"`
	Since        int64     `json:"since"`
	You          you       `json:"you"`
	Caps         []string  `json:"caps"`
	Level        string    `json:"level"`
	Device       device    `json:"device"`
	Offers       Offers    `json:"advertise"`
	// Guard is the change of this device that waits for its confirmation.
	Guard *guardAnswer `json:"guard,omitempty"`
}

type you struct {
	Class string   `json:"class"`
	Left  int64    `json:"left"`
	Can   []string `json:"can"`
	// Elevated is there while a guest has the rights of an owner for a while.
	Elevated *elevatedAnswer `json:"elevated,omitempty"`
}

// elevatedAnswer is ManagedElevated of Android, without its files and full
// control: those are the user's choices here, and not part of a grant.
type elevatedAnswer struct {
	Left    int64 `json:"left"`
	Until   int64 `json:"until"`
	Seconds int64 `json:"seconds"`
}

type device struct {
	Model     string `json:"model"`
	Mode      string `json:"mode"`
	KeyExpiry int64  `json:"keyExpiry"`
}

func (m *Manager) status(rq *request) (int, any) {
	s, err := m.host.Status(rq.ctx)
	if err != nil {
		return http.StatusServiceUnavailable, refusal{"unavailable", "tailscaled does not answer"}
	}
	a := statusAnswer{
		Running: s.State == "Running", BackendState: remote.Clean(s.State, 32),
		Version: remote.Clean(s.Version, 64), AppVersion: remote.Clean(s.AppVersion, 64),
		Name: rq.self.Name, DNSName: rq.self.DNSName, Node: rq.self.Node,
		ExitNode: s.ExitNode, Health: []string{}, Since: s.Since,
		You:  you{Class: rq.class.String(), Left: rq.left},
		Caps: caps, Level: "basic", Offers: s.Offers, Device: device{s.OS, "proxy", s.KeyExpiry},
	}
	for _, text := range s.Health[:min(len(s.Health), 10)] {
		a.Health = append(a.Health, remote.Clean(text, 300))
	}
	// It may be about another node by now.
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.current(rq) {
		return http.StatusServiceUnavailable, refusal{Error: "unavailable"}
	}
	// The first version's devices were not told what this computer offers.
	if !m.store.data.Access.agreed(opSettings, rq.class) {
		a.Offers = Offers{}
	}
	if a.Offers.Routes == nil {
		a.Offers.Routes = []OfferedRoute{}
	}
	if m.store.data.Access.Full {
		a.Level = "full"
	}
	if e := rq.elevated; e != nil {
		left := int64((m.elevationLeft(e) + time.Second - 1) / time.Second)
		a.You.Elevated = &elevatedAnswer{Left: left, Until: m.clock.Now().Unix() + left, Seconds: e.seconds}
	}
	a.You.Can, a.Guard = m.store.data.Access.can(rq.class, rq.modern), m.guardOf(rq)
	return http.StatusOK, a
}
