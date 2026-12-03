// Package managed lets paired devices of an account's tailnet manage this
// computer (docs/REMOTE.md). The protocol and its limits are those of
// Android's appctr/remote_*.go at the commit
// c2224f4be8167e51864d451da36895bbd815b58b, so its app is the manager.
package managed

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/netip"
	"net/url"
	"sync"
	"time"

	"tailscale.com/client/tailscale/apitype"
	"tailscale.com/net/netutil"
)

// Why tailscaled does not give us the connections.
var (
	ErrOld   = errors.New("this tailscaled is too old for remote management; restart the account")
	ErrTaken = errors.New("another program already takes the connections for remote management")
	ErrTUN   = errors.New("there is no remote management with TUN")
)

const (
	handOffProto = "tailsocks-remote" // the same as in tailscaled
	// readyTimeout is for the first line, acceptTimeout for one connection:
	// tailscaled keeps it no longer.
	readyTimeout  = 10 * time.Second
	acceptTimeout = 5 * time.Second
	maxLookups    = 64 // as on Android: connections that are not let in yet
)

// LocalAPI is tailscaled's, such as local.Client.
type LocalAPI interface {
	DoLocalRequest(*http.Request) (*http.Response, error)
}

// Listener gives out the connections of the account's tailnet to TCP 28115.
// No port is open on this computer: tailscaled hands them over through its
// LocalAPI (patches/desktop/99f), with the address of each one's peer. It ends
// if tailscaled does, and its end ends all its connections.
type Listener struct {
	api    LocalAPI
	body   io.ReadCloser
	cancel context.CancelFunc

	out   chan net.Conn
	ended chan struct{}
	once  sync.Once
}

// Listen returns when tailscaled takes connections for us. ctx is only for
// that. Before, the port must be closed in the account's tailnet-reach:
// otherwise its connections go to this computer whenever nobody listens here.
func Listen(ctx context.Context, api LocalAPI) (*Listener, error) {
	running, cancel := context.WithCancel(context.WithoutCancel(ctx))
	starting, done := context.WithTimeout(ctx, readyTimeout)
	defer done()
	stop := context.AfterFunc(starting, cancel)
	res, err := call(running, api, "listen", nil)
	if err != nil {
		cancel()
		return nil, err
	}
	r := bufio.NewReader(res.Body)
	var first line
	err = first.read(r)
	if err == nil && !first.Ready {
		err = errors.New("tailscaled does not say that it hands connections over")
	}
	if !stop() && err == nil {
		err = errors.New("tailscaled was too slow")
	}
	if err != nil {
		cancel()
		res.Body.Close()
		return nil, err
	}
	l := &Listener{
		api: api, body: res.Body, cancel: cancel,
		out: make(chan net.Conn), ended: make(chan struct{}),
	}
	go l.run(running, r)
	return l, nil
}

// line is handOffLine of tailscaled.
type line struct {
	Ready bool   `json:"ready"`
	ID    string `json:"id"`
	Src   string `json:"src"`
}

func (l *line) read(r *bufio.Reader) error {
	b, err := r.ReadSlice('\n') // one that is too long is an error too
	if err != nil {
		return err
	}
	return json.Unmarshal(b, l)
}

func call(ctx context.Context, api LocalAPI, name string, upgrade http.Header) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"http://"+apitype.LocalAPIHost+"/localapi/v0/tailsocks-remote-"+name, nil)
	if err != nil {
		return nil, err
	}
	want := http.StatusOK
	if upgrade != nil {
		req.Header, want = upgrade, http.StatusSwitchingProtocols
	}
	res, err := api.DoLocalRequest(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode == want {
		return res, nil
	}
	res.Body.Close()
	switch res.StatusCode {
	case http.StatusNotFound: // "accept" says it too, but nobody reads that
		return nil, ErrOld
	case http.StatusConflict:
		return nil, ErrTaken
	case http.StatusNotImplemented:
		return nil, ErrTUN
	}
	return nil, fmt.Errorf("tailscaled answers %s", res.Status)
}

func (l *Listener) run(ctx context.Context, r *bufio.Reader) {
	defer l.Close()
	lookups := make(chan struct{}, maxLookups)
	for {
		var next line
		if next.read(r) != nil {
			return
		}
		peer, err := netip.ParseAddrPort(next.Src)
		if err != nil || next.ID == "" {
			return // tailscaled does not send that
		}
		select {
		case lookups <- struct{}{}:
		default: // tailscaled closes it after a while
			continue
		}
		go func() {
			defer func() { <-lookups }()
			c, err := l.accept(ctx, next.ID)
			if err != nil {
				return // gone meanwhile
			}
			select {
			case l.out <- &conn{Conn: c, peer: peer}:
			case <-l.ended:
				c.Close()
			}
		}()
	}
}

// accept is like local.Client.UserDial.
func (l *Listener) accept(ctx context.Context, id string) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, acceptTimeout)
	defer cancel()
	var mu sync.Mutex
	var got net.Conn // the last one, if it was tried again
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{GotConn: func(i httptrace.GotConnInfo) {
		mu.Lock()
		defer mu.Unlock()
		got = i.Conn
	}})
	res, err := call(ctx, l.api, "accept?id="+url.QueryEscape(id), http.Header{
		"Connection": {"upgrade"}, "Upgrade": {handOffProto},
	})
	if err != nil {
		return nil, err
	}
	mu.Lock()
	defer mu.Unlock()
	rwc, ok := res.Body.(io.ReadWriteCloser)
	if !ok || got == nil {
		res.Body.Close()
		return nil, errors.New("tailscaled's answer cannot be used as a connection")
	}
	return netutil.NewAltReadWriteCloserConn(rwc, got), nil // got has the deadlines
}

func (l *Listener) Accept() (net.Conn, error) {
	select {
	case c := <-l.out:
		return c, nil
	case <-l.ended:
		return nil, net.ErrClosed
	}
}

// Done is closed when nothing is handed over any more.
func (l *Listener) Done() <-chan struct{} { return l.ended }

func (l *Listener) Close() error {
	l.once.Do(func() {
		close(l.ended)
		l.cancel()
		l.body.Close()
	})
	return nil
}

func (l *Listener) Addr() net.Addr { return &net.TCPAddr{} }

// conn has the address of its peer from netstack. Nothing that the peer sends
// changes it.
type conn struct {
	net.Conn
	peer netip.AddrPort
}

func (c *conn) RemoteAddr() net.Addr { return net.TCPAddrFromAddrPort(c.peer) }
