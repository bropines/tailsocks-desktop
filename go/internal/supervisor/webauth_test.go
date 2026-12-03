package supervisor

import (
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// The check of a device's page gets the password while an operation, such as
// a login that waits for the control server, has the lock.
func TestWebAuthDoesNotWait(t *testing.T) {
	i := testInstance(t)
	if a, err := i.webAuth(); a != (protocol.ProxyAuth{}) || err != nil {
		t.Errorf("without a password: %+v, %v", a, err)
	}
	want := protocol.ProxyAuth{User: "user", Password: "secret"}
	if err := i.writeProxyAuth("REV", want); err != nil {
		t.Fatal(err)
	}
	i.acc.Options.ProxyAuth = "REV"

	i.op.Lock()
	defer i.op.Unlock()
	type result struct {
		a   protocol.ProxyAuth
		err error
	}
	done := make(chan result, 1)
	go func() {
		a, err := i.webAuth()
		done <- result{a, err}
	}()
	select {
	case r := <-done:
		if r.a != want || r.err != nil {
			t.Errorf("got the user %q, %v", r.a.User, r.err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("it waits for the operation")
	}

	// A password that is wanted but cannot be read is never "none": the proxy
	// would answer 407, and the check would blame the proxy.
	i.mu.Lock()
	i.acc.Options.ProxyAuth = "GONE"
	i.mu.Unlock()
	if a, err := i.webAuth(); err == nil {
		t.Errorf("a missing password gave the user %q", a.User)
	}
}
