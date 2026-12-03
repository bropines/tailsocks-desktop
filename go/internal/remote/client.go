// Package remote is the managing side of TailSocks's remote management. The
// protocol and its limits are Android's: appctr/remote_client.go, at the
// commit c2224f4be8167e51864d451da36895bbd815b58b. Unlike there, nothing that
// tells who has an address is ever reused, and no connection is.
package remote

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"
	"unicode"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// Port is the same on every device.
const Port = 28115

const (
	probeTimeout   = 4 * time.Second
	requestTimeout = 12 * time.Second
	// The most that is read of an answer. The largest honest one is a long
	// list of exit nodes.
	maxAnswer = 1 << 20
	maxHeader = 64 << 10

	// The number says how much of the protocol we know. The first version of
	// the devices' side ignores it.
	clientHeader  = "X-Tailsocks-Remote"
	clientVersion = "2"
)

// Tailnet is the only way to a device.
type Tailnet interface {
	// Check returns the address that certainly belongs to this device now. If
	// anything is not known, it is an error.
	Check(ctx context.Context, node string) (netip.Addr, error)
	// Dial connects through the account's own proxy, and never directly.
	Dial(ctx context.Context, addr netip.AddrPort) (net.Conn, error)
}

// Client asks devices. It keeps nothing.
type Client struct {
	Tailnet Tailnet
	Port    uint16 // 0 is Port; another one is only for tests
}

// Refusal is why there is no answer, as an error.
type Refusal struct{ protocol.RemoteRefusal }

func (r *Refusal) Error() string {
	if r.Message == "" {
		return r.Code
	}
	return r.Code + ": " + r.Message
}

// Refuse makes a refusal. The message may have text from outside.
func Refuse(code, message string) *Refusal {
	return &Refusal{protocol.RemoteRefusal{Code: code, Message: Clean(message, 200)}}
}

// AsRefusal makes one of any error.
func AsRefusal(err error) *protocol.RemoteRefusal {
	var r *Refusal
	if errors.As(err, &r) {
		return &r.RemoteRefusal
	}
	return &Refuse(protocol.RemoteUnreachable, err.Error()).RemoteRefusal
}

// Clean makes one short line of a text from outside.
func Clean(s string, most int) string {
	var b strings.Builder
	n := 0
	for _, r := range s {
		if n >= most {
			break
		}
		if r == unicode.ReplacementChar || unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || unicode.In(r, unicode.Zl, unicode.Zp) {
			continue
		}
		b.WriteRune(r)
		n++
	}
	return strings.TrimSpace(b.String())
}

// IsNodeID reports whether s can be a stable node ID: short, and nothing that
// means something in a URL, a path or a log.
func IsNodeID(s string) bool {
	return s != "" && len(s) <= 64 && !strings.ContainsFunc(s, func(r rune) bool {
		return !(r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '-' || r == '_')
	})
}

// isCode reports whether s can be the code of a pairing.
func isCode(s string) bool {
	return len(s) == 6 && !strings.ContainsFunc(s, func(r rune) bool { return r < '0' || r > '9' })
}

// isToken reports whether s can be sent in a header as it is.
func isToken(s string) bool {
	return s != "" && len(s) <= 512 && !strings.ContainsFunc(s, func(r rune) bool { return r <= ' ' || r >= 0x7f })
}

// pathOK reports whether a path is one of the protocol: nothing that could
// make the request one for something else.
func pathOK(path string) bool {
	return len(path) <= 512 && strings.HasPrefix(path, "/v1/") && !strings.Contains(path, "..") &&
		!strings.ContainsFunc(path, func(r rune) bool {
			return r <= ' ' || r == 0x7f || r == '\\' || r == '#' || r == '@'
		})
}

// request is a POST if it has a body or changes something, and else a GET.
type request struct {
	path, token, body string
	post              bool
	// changes means that its result is not known if the answer is missing.
	changes bool
	limit   time.Duration // 0 is requestTimeout
}

type answer struct {
	status int
	body   []byte
}

// do asks once. The device's address is checked before connecting, and again
// on the open connection before its first byte, which the token is in. A
// connection that has gone to another device, or around the tailnet, is closed
// unused. One small race remains: the address could stop being the device's
// after the first check, and be it again before the second one. tailscaled has
// no dial that is bound to a device.
func (c *Client) do(ctx context.Context, node string, r request) (answer, error) {
	if !pathOK(r.path) || r.token != "" && !isToken(r.token) {
		return answer{}, Refuse(protocol.RemoteFailed, "this request cannot be sent")
	}
	if !IsNodeID(node) {
		return answer{}, Refuse(protocol.RemoteNoPeer, "")
	}
	if r.limit == 0 {
		r.limit = requestTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, r.limit)
	defer cancel()
	addr, err := c.Tailnet.Check(ctx, node)
	if err != nil {
		return answer{}, err
	}
	port := c.Port
	if port == 0 {
		port = Port
	}
	to := netip.AddrPortFrom(addr, port)
	req, err := newRequest(to, r)
	if err != nil {
		return answer{}, Refuse(protocol.RemoteFailed, "this request cannot be sent")
	}
	conn, err := c.Tailnet.Dial(ctx, to)
	if err != nil {
		return answer{}, late(ctx, err)
	}
	defer conn.Close()
	defer context.AfterFunc(ctx, func() { conn.Close() })()
	again, err := c.Tailnet.Check(ctx, node)
	if err == nil && again != addr {
		err = Refuse(protocol.RemoteMoved, "")
	}
	if err != nil {
		return answer{}, err
	}

	// From here on, the device may have got the request.
	a, err := exchange(conn, req)
	if err != nil {
		lost := AsRefusal(late(ctx, err))
		lost.Unknown = r.changes
		return answer{}, &Refusal{*lost}
	}
	return a, nil
}

func late(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return Refuse(protocol.RemoteUnreachable, "no answer in time")
	}
	return err
}

func newRequest(to netip.AddrPort, r request) (*http.Request, error) {
	method, body := http.MethodGet, io.Reader(nil)
	if r.post {
		method = http.MethodPost
	}
	if r.body != "" {
		body = strings.NewReader(r.body)
	}
	req, err := http.NewRequest(method, "http://"+to.String()+r.path, body)
	if err != nil {
		return nil, err
	}
	if r.body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if r.token != "" {
		req.Header.Set("Authorization", "Bearer "+r.token)
	}
	req.Header.Set(clientHeader, clientVersion)
	req.Close = true
	return req, nil
}

// exchange follows no redirect: one would get the token.
func exchange(conn net.Conn, req *http.Request) (answer, error) {
	if err := req.Write(conn); err != nil {
		return answer{}, err
	}
	res, err := http.ReadResponse(bufio.NewReader(io.LimitReader(conn, maxHeader+maxAnswer)), req)
	if err != nil {
		return answer{}, broken(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer))
	if err != nil {
		return answer{}, broken(err)
	}
	return answer{res.StatusCode, body}, nil
}

// broken tells a lost connection from an answer that is not HTTP.
func broken(err error) error {
	var lost net.Error
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.As(err, &lost) {
		return Refuse(protocol.RemoteUnreachable, err.Error())
	}
	return Refuse(protocol.RemoteGarbled, "") // the text would have a part of the answer
}

// refusal is what an answer other than 200 means. A word decides where a
// status has several meanings.
func refusal(a answer, changes bool) *Refusal {
	var told struct {
		Error   string `json:"error"`
		Message string `json:"message"`
		After   int64  `json:"after"`
	}
	_ = json.Unmarshal(a.body, &told) // without it, only the status is known
	code := protocol.RemoteFailed
	switch a.status {
	case http.StatusUnauthorized:
		code = protocol.RemoteUnauthorized
	case http.StatusForbidden:
		switch code = protocol.RemoteForbidden; told.Error {
		case protocol.RemoteNeedsFull, protocol.RemoteFilesClosed:
			code = told.Error
		}
	case http.StatusNotFound:
		code = protocol.RemoteNotFound
	case http.StatusConflict:
		switch code = protocol.RemoteRefused; told.Error {
		case protocol.RemoteTooEarly, protocol.RemoteGuardPending:
			code = told.Error
		}
	case http.StatusTooManyRequests:
		code = protocol.RemoteSlowDown
	case http.StatusBadGateway:
		code = protocol.RemoteGarbled
	case http.StatusServiceUnavailable:
		code = protocol.RemoteUnavailable
	case http.StatusGatewayTimeout:
		code = protocol.RemotePending
	}
	r := Refuse(code, "")
	switch code {
	case protocol.RemoteRefused: // only this one was written for people
		r.Message = Clean(told.Message, 200)
	case protocol.RemoteTooEarly:
		r.After = min(max(told.After, 1), 60)
	}
	// A request that was refused as it was (4xx), or whose app was not asked
	// (503), has changed nothing. Nobody can say it of anything else.
	refused := a.status >= 400 && a.status < 500 || a.status == http.StatusServiceUnavailable
	r.Unknown = changes && !refused
	return r
}

// kind keeps only what is known.
func kind(s string) string {
	switch s {
	case "tv", "phone", "tablet":
		return s
	}
	return ""
}

// Probe asks a device whether it can be managed. Nothing about us is sent.
func (c *Client) Probe(ctx context.Context, node string) (p protocol.RemoteProbe, err error) {
	a, err := c.do(ctx, node, request{path: "/v1/hello", limit: probeTimeout})
	if err != nil {
		if AsRefusal(err).Code == protocol.RemoteGarbled {
			err = Refuse(protocol.RemoteNotTailSocks, "")
		}
		return p, err
	}
	var h struct {
		App         string `json:"app"`
		DeviceClass string `json:"deviceClass"`
		Name        string `json:"name"`
		NodeID      string `json:"nodeId"`
		Pairing     bool   `json:"pairing"`
	}
	if a.status != http.StatusOK || json.Unmarshal(a.body, &h) != nil || h.App != "tailsocks" || h.NodeID != node {
		return p, Refuse(protocol.RemoteNotTailSocks, "")
	}
	return protocol.RemoteProbe{Name: Clean(h.Name, 64), Kind: kind(h.DeviceClass), Pairing: h.Pairing}, nil
}

// Paired is a new pairing. Its token has not been saved yet.
type Paired struct {
	Token string
	Class string
	Left  int64 // seconds, -1 until it is removed
	Name  string
}

// Pair sends the code from the device's screen. attempts is how many more
// wrong codes the device takes, or nil. A code that cannot be one is not sent.
func (c *Client) Pair(ctx context.Context, node, code string) (p Paired, attempts *int, err error) {
	if !isCode(code) {
		return p, nil, Refuse(protocol.RemoteWrong, "")
	}
	body, err := json.Marshal(map[string]string{"code": code})
	if err != nil {
		return p, nil, err
	}
	a, err := c.do(ctx, node, request{path: "/v1/pair", body: string(body), post: true, changes: true})
	if err != nil {
		return p, nil, err
	}
	if a.status != http.StatusOK {
		attempts, err = pairRefusal(a)
		return p, attempts, err
	}
	var got struct {
		Token  string `json:"token"`
		Class  string `json:"class"`
		Left   int64  `json:"left"`
		NodeID string `json:"nodeId"`
		Name   string `json:"name"`
	}
	if json.Unmarshal(a.body, &got) != nil || !isToken(got.Token) || got.NodeID != node ||
		got.Class != protocol.RemoteOwner && got.Class != protocol.RemoteGuest {
		r := Refuse(protocol.RemoteGarbled, "")
		r.Unknown = true
		return p, nil, r
	}
	return Paired{got.Token, got.Class, min(max(got.Left, -1), maxSeconds), Clean(got.Name, 64)}, nil, nil
}

func pairRefusal(a answer) (attempts *int, err error) {
	var told struct {
		Error        string `json:"error"`
		AttemptsLeft *int   `json:"attemptsLeft"`
	}
	if json.Unmarshal(a.body, &told) != nil {
		told.Error = ""
	}
	if n := told.AttemptsLeft; n != nil && *n >= 0 && *n <= 100 {
		attempts = n
	}
	switch told.Error {
	case "closed":
		return nil, Refuse(protocol.RemoteNoCode, "")
	case protocol.RemoteWrong, protocol.RemoteLocked:
		return attempts, Refuse(told.Error, "")
	case protocol.RemoteUsed, protocol.RemoteNotAllowed, protocol.RemoteFull,
		protocol.RemoteForbidden, protocol.RemoteSlowDown, protocol.RemoteUnavailable:
		// Also with 500: then the device could not save the pairing.
		return nil, Refuse(told.Error, "")
	}
	return nil, refusal(a, true)
}

// Unpair asks a device to end the pairing. Also if it knows of none, that is
// what was wanted.
func (c *Client) Unpair(ctx context.Context, node, token string) error {
	a, err := c.do(ctx, node, request{path: "/v1/unpair", token: token, post: true, changes: true})
	if err != nil || a.status == http.StatusOK || a.status == http.StatusUnauthorized {
		return err
	}
	return refusal(a, true)
}
