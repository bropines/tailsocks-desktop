package supervisor

import (
	"errors"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// The proxy here only counts what it is asked for, and connects to nothing. A
// real one without a connection could look up the name or connect directly.
func TestDialNeedsAConnection(t *testing.T) {
	const addr = "headscale.invalid:443"
	f := newFakeAPI(t)
	var asked atomic.Int32
	during := func() {} // while the proxy connects
	proxy := newSocksFake(t, &socksFake{})
	proxy.onConnect = func() {
		asked.Add(1)
		during()
	}
	set := func(change func(v *protocol.Account)) {
		f.i.mu.Lock()
		defer f.i.mu.Unlock()
		change(&f.i.view)
	}
	set(func(v *protocol.Account) { v.SocksAddr = proxy.Addr })

	conn, err := f.i.Dial(t.Context(), addr)
	if err != nil || asked.Load() != 1 {
		t.Fatalf("%v, the proxy was asked %d times", err, asked.Load())
	}
	conn.Close()

	for _, state := range []string{"Stopped", "NeedsLogin", "Starting", "NoState"} {
		f.mu.Lock()
		f.status.BackendState = state
		f.mu.Unlock()
		conn, err := f.i.Dial(t.Context(), addr)
		if err == nil {
			conn.Close()
		}
		if !errors.Is(err, ErrState) || !strings.Contains(err.Error(), state) {
			t.Errorf("%s: %v", state, err)
		}
	}
	if n := asked.Load(); n != 1 {
		t.Errorf("without a connection, the proxy was asked %d times", n-1)
	}

	// Another process may have its port after a restart.
	f.mu.Lock()
	f.status.BackendState = "Running"
	f.mu.Unlock()
	during = func() { set(func(v *protocol.Account) { v.PID++ }) }
	conn, err = f.i.Dial(t.Context(), addr)
	if err == nil {
		conn.Close()
	}
	if !errors.Is(err, ErrState) || !strings.Contains(err.Error(), "restarted") || asked.Load() != 2 {
		t.Errorf("after a restart: %v, the proxy was asked %d times", err, asked.Load())
	}

	set(func(v *protocol.Account) { v.Process = protocol.ProcessStopped })
	if _, err := f.i.Dial(t.Context(), addr); !errors.Is(err, ErrState) || asked.Load() != 2 {
		t.Errorf("stopped: %v, the proxy was asked %d times", err, asked.Load())
	}
}
