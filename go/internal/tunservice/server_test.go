package tunservice

import (
	"bufio"
	"encoding/json"
	"errors"
	"net"
	"strings"
	"sync"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// pipes is a listener without a network.
type pipes struct {
	conns chan net.Conn
	fail  chan error
	once  sync.Once
	done  chan struct{}
}

func (p *pipes) Accept() (net.Conn, error) {
	select {
	case c := <-p.conns:
		return c, nil
	case err := <-p.fail:
		return nil, err
	case <-p.done:
		return nil, net.ErrClosed
	}
}

func (p *pipes) Close() error   { p.once.Do(func() { close(p.done) }); return nil }
func (p *pipes) Addr() net.Addr { return &net.UnixAddr{} }

func TestServer(t *testing.T) {
	s := open(t, t.TempDir(), newFake())
	ln := &pipes{conns: make(chan net.Conn), fail: make(chan error), done: make(chan struct{})}
	var mu sync.Mutex
	var peer Peer
	var peerErr error
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		s.Serve(ln, func(net.Conn) (Peer, error) {
			mu.Lock()
			defer mu.Unlock()
			return peer, peerErr
		})
	}()
	call := func(p Peer, line string) Response {
		t.Helper()
		mu.Lock()
		peer = p
		mu.Unlock()
		client, server := net.Pipe()
		defer client.Close()
		ln.conns <- server
		go client.Write([]byte(line + "\n"))
		var r Response
		b, err := bufio.NewReader(client).ReadBytes('\n')
		if err == nil {
			err = json.Unmarshal(b, &r)
		}
		if err != nil || r.Version != Version || r.Status == nil && r.Error == nil {
			t.Fatalf("%s: %q, %v", line, b, err)
		}
		return r
	}
	code := func(p Peer, line, want string) {
		t.Helper()
		got := ""
		if r := call(p, line); r.Error != nil {
			got = r.Error.Code
		}
		if got != want {
			t.Errorf("%.60s: code %q, want %q", line, got, want)
		}
	}

	code(ann, `{"version":1,"method":"on"}`, CodeDenied)
	code(ann, `{"version":1,"method":"take","user":"1000"}`, CodeDenied)
	code(root, `{"version":1,"method":"take"}`, protocol.CodeBadRequest)
	code(root, `{"version":1,"method":"take","user":"x"}`, protocol.CodeFailed)
	code(root, `{"version":1,"method":"take","user":"1000"}`, "")
	// Only the tailscaled that the service runs may say this, not even root.
	code(ann, `{"version":1,"method":"exit-node","selected":false}`, CodeDenied)
	code(root, `{"version":1,"method":"exit-node","selected":false}`, CodeDenied)
	code(root, `{"version":1,"method":"exit-node"}`, protocol.CodeBadRequest)
	code(ann, `{"version":1,"method":"on","lan":true}`, protocol.CodeBadRequest)
	code(ann, `{"version":1,"method":"on","selected":true}`, protocol.CodeBadRequest)
	// Tailscale SSH is the administrator's to allow.
	code(ann, `{"version":1,"method":"ssh","ssh":true}`, CodeDenied)
	code(root, `{"version":1,"method":"ssh"}`, protocol.CodeBadRequest)
	code(ann, `{"version":1,"method":"on","ssh":true}`, protocol.CodeBadRequest)
	code(root, `{"version":1,"method":"ssh","ssh":true}`, "")
	code(root, `{"version":1,"method":"ssh","ssh":false}`, "")
	// What this version does not know must not be left out silently.
	code(ann, `{"version":1,"method":"on","kill_switch":true}`, protocol.CodeBadRequest)
	code(ann, `{"version":1,"method":"on","user":"1001"}`, protocol.CodeBadRequest)
	code(ann, `{"version":2,"method":"on"}`, protocol.CodeProtocol)
	code(ann, `{"method":"on"}`, protocol.CodeProtocol)
	code(ann, `{"version":1,"method":"what"}`, protocol.CodeBadRequest)
	code(ann, `what`, protocol.CodeBadRequest)
	code(ann, `{"version":1,"method":"`+strings.Repeat("x", maxLine)+`"}`, protocol.CodeBadRequest)
	if st := s.Status(); st.Enabled {
		t.Fatal("a bad request turned TUN on")
	}

	code(ann, `{"version":1,"method":"on"}`, "")
	if r := call(ben, `{"version":1,"method":"off"}`); r.Error == nil || r.Error.Code != CodeDenied || r.Status == nil || !r.Status.Enabled {
		t.Errorf("off by another user: %+v", r)
	}
	if r := call(ben, `{"version":1,"method":"status"}`); r.Error != nil || r.Status.Owner != "1000" || !r.Status.Enabled {
		t.Errorf("status for another user: %+v", r)
	}
	// An error of Accept must not end the service.
	ln.fail <- errors.New("too many open files")
	// "off" works for a client of any version, but still only for the owner.
	newer := `{"version":{"major":9},"method":"off","user":5,"new":1}`
	code(ben, newer, CodeDenied)
	if r := call(ann, newer); r.Error != nil || r.Status.Enabled || r.Status.State != StateStopped {
		t.Errorf("off by a newer client: %+v", r)
	}

	// The client, and the settings.
	client, server := net.Pipe()
	ln.conns <- server
	on := true
	if r, err := Call(client, Request{Method: MethodSettings, KillSwitch: &on}); err != nil || r.Error != nil || !r.Status.KillSwitch {
		t.Errorf("settings: %+v, %v", r, err)
	}
	code(ann, `{"version":1,"method":"settings"}`, protocol.CodeBadRequest)
	code(ann, `{"version":1,"method":"settings","on_failure":"what"}`, protocol.CodeFailed)
	code(ben, `{"version":1,"method":"settings","kill_switch":false}`, CodeDenied)
	if st := s.Status(); !st.KillSwitch || st.OnFailure != OnFailureBlock {
		t.Errorf("settings: %+v", st)
	}

	mu.Lock()
	peerErr = errors.New("no credentials")
	mu.Unlock()
	if r := call(root, `{"version":1,"method":"status"}`); r.Error == nil || r.Error.Code != CodeDenied || r.Status != nil {
		t.Errorf("without an identity: %+v", r)
	}
	ln.Close()
	<-ended
}
