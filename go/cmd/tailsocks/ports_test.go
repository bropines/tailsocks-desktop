package main

import (
	"net"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/layertest"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func TestWantedPort(t *testing.T) {
	for text, want := range map[string]int{"1080": 1080, "auto": 0, "70000": 70000} { // the layer refuses the last one
		if got, err := wantedPort(text); err != nil || got == nil || *got != want {
			t.Errorf("%q: %v, %v, want %d", text, got, err, want)
		}
	}
	if got, err := wantedPort(""); got != nil || err != nil {
		t.Errorf("without a port: %v, %v", got, err)
	}
	for _, text := range []string{"0", "-1", "x", "1080x"} {
		if _, err := wantedPort(text); err == nil {
			t.Errorf("%q was accepted", text)
		}
	}
}

func TestPorts(t *testing.T) {
	_, url := layertest.Control(t)
	c := newCLI(t)
	c.fails(exitNotRunning, []string{"ports"}, "TailSocks is off")
	c.fails(exitUsage, []string{"ports", "--socks", "x"}, "auto")
	id := c.add("one", url)
	old := c.account(id)
	if out := c.ok([]string{"ports", "one"}, old.SocksAddr, old.HTTPAddr); strings.Contains(out, "system proxy") {
		t.Errorf("nothing has changed: %s", out)
	}
	c.fails(exitFailed, []string{"ports", "one", "--http", "80"}, "80", "1024", "tailsocks ports "+id)

	// A stopped account stays stopped.
	c.ok([]string{"ports", "one", "--socks", "auto"}, old.HTTPAddr, "system proxy", "HTTP_PROXY")
	if a := c.account(id); a.SocksAddr == old.SocksAddr || a.HTTPAddr != old.HTTPAddr || a.Process != protocol.ProcessStopped {
		t.Errorf("after the change of SOCKS5: %+v", a)
	}
	// One that runs goes on with the new port.
	c.ok([]string{"start", "one"})
	_, number, err := net.SplitHostPort(old.SocksAddr)
	if err != nil {
		t.Fatal(err)
	}
	before := c.account(id)
	c.ok([]string{"ports", "--socks", number}, old.SocksAddr, "one: ")
	if a := c.account(id); a.SocksAddr != old.SocksAddr || a.Process != protocol.ProcessRunning || a.PID == before.PID {
		t.Errorf("back at the first port: %+v", a)
	}
}
