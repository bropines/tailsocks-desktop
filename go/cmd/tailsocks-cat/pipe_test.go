package main

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/cat"
	"github.com/bropines/tailsocks-desktop/go/internal/tvsend"
	"github.com/bropines/tailsocks-desktop/go/internal/tvsend/tvtest"
	"github.com/tailscale/tailcat"
	"tailscale.com/feature"
	"tailscale.com/tailcfg"
	"tailscale.com/types/key"
	"tailscale.com/types/logger"
	"tailscale.com/wgengine/filter"
)

const pipePort = 7771

// tvServer is the TV's end of the relay, as tailcatRelay.open of Android's
// setup_relay.go starts it: with the keys that follow from the code.
func tvServer(t *testing.T, tv *tvtest.TV, region *tailcfg.DERPRegion) {
	t.Helper()
	keys := tv.RelayKeys()
	s := &tailcat.Server{
		Region: region, Logf: logger.Discard,
		ServedTCPPorts: []filter.PortRange{{First: pipePort, Last: pipePort}},
		OnTCP: func(port uint16) func(net.Conn) {
			if port != pipePort {
				return nil
			}
			return tv.Serve
		},
	}
	if err := s.Key.UnmarshalText([]byte(keys.Node)); err != nil {
		t.Fatal(err)
	}
	if err := s.PresharedKey.UnmarshalText([]byte(keys.PSK)); err != nil {
		t.Fatal(err)
	}
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
}

// piped runs the command. Closing in ends it, and end gets its error.
func piped(t *testing.T, r cat.PipeRequest) (in io.WriteCloser, out *bufio.Reader, end chan error) {
	t.Helper()
	from, in := io.Pipe()
	read, to := io.Pipe()
	end = make(chan error, 1)
	go func() {
		err := run([]string{cat.Pipe}, from, to)
		to.Close()
		end <- err
	}()
	t.Cleanup(func() { in.Close(); read.Close() })
	if err := json.NewEncoder(in).Encode(r); err != nil {
		t.Fatal(err)
	}
	return in, bufio.NewReader(read), end
}

func pipeAnswer(t *testing.T, out *bufio.Reader) (a cat.PipeAnswer) {
	t.Helper()
	line, err := out.ReadBytes('\n')
	if err == nil {
		err = json.Unmarshal(line, &a)
	}
	if err != nil {
		t.Fatalf("no answer: %v", err)
	}
	return a
}

func ended(t *testing.T, end chan error) {
	t.Helper()
	select {
	case err := <-end:
		if err != nil {
			t.Errorf("it ended with %v", err)
		}
	case <-time.After(limit):
		t.Error("it does not end")
	}
}

// pipeConn makes a connection of it, for the sender.
type pipeConn struct {
	net.Conn
	end func()
}

func (c pipeConn) Close() error {
	defer c.end()
	return c.Conn.Close()
}

// All of it: the code of Android's receiver, the sender, this command, a real
// relay on this computer, and the receiver behind a real TailCat server.
func TestPipeToTheTV(t *testing.T) {
	const key = "tskey-auth-kTEST1CNTRL-secret"
	tvsend.AllowLoopback(true)
	region := localRelay(t)
	for name, accept := range map[string]bool{"yes": true, "no": false} {
		t.Run(name, func(t *testing.T) {
			tv := tvtest.Start(t, tvtest.Options{NoLAN: true, Region: uint16(region.RegionID)})
			tvServer(t, tv, region)
			code, err := tvsend.Parse(tv.Status().Payload)
			if err != nil || code.Relay() != uint16(region.RegionID) {
				t.Fatalf("relay %v: %v", code, err)
			}
			cfg := tvsend.Defaults()
			var end chan error
			cfg.Relay = func(_ context.Context, keys tvsend.RelayKeys) (net.Conn, error) {
				in, out, e := piped(t, cat.PipeRequest{Server: keys.Node, PSK: keys.PSK, Relay: region, Port: pipePort, Limit: limit})
				end = e
				if a := pipeAnswer(t, out); a != (cat.PipeAnswer{}) {
					t.Errorf("the answer is %+v", a)
				}
				here, there := net.Pipe()
				go func() { io.Copy(in, there); in.Close() }()
				go func() { io.Copy(there, out); there.Close() }()
				return pipeConn{here, func() { in.Close() }}, nil
			}
			last := tvsend.Run(t.Context(), cfg, code, tvsend.Bundle{Key: []byte(key), Name: "Laptop"}, func(st tvsend.Status) {
				if st.State != tvsend.Awaiting {
					return
				}
				shown := tv.Status()
				if shown.Code != st.Digits || shown.Via != "relay" || shown.From != "" || shown.SenderName != "Laptop" {
					t.Errorf("the TV shows %+v, this side %+v", shown, st)
				}
				if !accept {
					tv.Reject()
				} else if got := tv.Accept(); got != key {
					t.Errorf("the TV got a key of %d bytes", len(got))
				}
			})
			want := tvsend.Refused
			if accept {
				want = tvsend.Accepted
			}
			if last.Outcome() != want || last.Path != tvsend.Relay {
				t.Errorf("the end is %+v, %s", last, last.Outcome())
			}
			ended(t, end)
		})
	}
}

func pipeRequest(t *testing.T, relay *tailcfg.DERPRegion) cat.PipeRequest {
	t.Helper()
	return cat.PipeRequest{Server: privateText(t), PSK: "psk:" + strings.Repeat("01", 32), Relay: relay, Port: pipePort, Limit: 500 * time.Millisecond}
}

func TestPipeWithoutAnAnswer(t *testing.T) {
	region := localRelay(t)
	_, out, end := piped(t, pipeRequest(t, region))
	if a := pipeAnswer(t, out); a.Why != cat.PipeNobody {
		t.Errorf("nobody has this key: %+v", a)
	}
	ended(t, end)

	gone := &tailcfg.DERPRegion{RegionID: 1, Nodes: []*tailcfg.DERPNode{{
		Name: "1", RegionID: 1, HostName: "127.0.0.1", IPv4: "127.0.0.1", IPv6: "none", STUNPort: -1, DERPPort: freePort(t),
	}}}
	_, out, end = piped(t, pipeRequest(t, gone))
	if a := pipeAnswer(t, out); a.Why != cat.PipeDown {
		t.Errorf("there is no such relay: %+v", a)
	}
	ended(t, end)
}

// The layer has ended, or the user has.
func TestPipeEndsWithItsInput(t *testing.T) {
	r := pipeRequest(t, localRelay(t))
	r.Limit = cat.MaxPipeLimit
	in, out, end := piped(t, r)
	in.Close()
	ended(t, end)
	if b, _ := io.ReadAll(out); len(b) != 0 {
		t.Errorf("it said %q to nobody", b)
	}
}

func TestPipeRefuses(t *testing.T) {
	good := pipeRequest(t, &tailcfg.DERPRegion{RegionID: 1, Nodes: []*tailcfg.DERPNode{{HostName: "derp.example"}}})
	if err := good.Check(); err != nil {
		t.Fatalf("CONTROL: %v", err)
	}
	zero, _ := key.NodePrivate{}.MarshalText()
	for name, change := range map[string]func(r *cat.PipeRequest){
		"no key":       func(r *cat.PipeRequest) { r.Server = "" },
		"a zero key":   func(r *cat.PipeRequest) { r.Server = string(zero) },
		"no PSK":       func(r *cat.PipeRequest) { r.PSK = "" },
		"a zero PSK":   func(r *cat.PipeRequest) { r.PSK = "psk:" + strings.Repeat("0", 64) },
		"no relay":     func(r *cat.PipeRequest) { r.Relay = nil },
		"no port":      func(r *cat.PipeRequest) { r.Port = 0 },
		"no limit":     func(r *cat.PipeRequest) { r.Limit = 0 },
		"a long limit": func(r *cat.PipeRequest) { r.Limit = cat.MaxPipeLimit + 1 },
	} {
		r := good
		change(&r)
		line, _ := json.Marshal(r)
		err := run([]string{cat.Pipe}, strings.NewReader(string(line)+"\n"), io.Discard)
		if err == nil || strings.Contains(err.Error(), good.PSK) || strings.Contains(err.Error(), good.Server) {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, input := range []string{"", "{", "{}", good.Server} {
		if err := run([]string{cat.Pipe}, strings.NewReader(input), io.Discard); err == nil || strings.Contains(err.Error(), "privkey") {
			t.Errorf("%.5q: %v", input, err)
		}
	}
}

// With a proxy, a direct connection would go past it, and say nothing.
func TestPipeDoesNotProbePastAProxy(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	came := make(chan struct{}, 10)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Close()
			came <- struct{}{}
		}
	}()
	relay := &tailcfg.DERPRegion{Nodes: []*tailcfg.DERPNode{{HostName: "127.0.0.1", DERPPort: ln.Addr().(*net.TCPAddr).Port}}}
	for _, proxy := range []*url.URL{{Scheme: "http", Host: "proxy.lan:3128"}, nil} {
		restore := feature.HookProxyFromEnvironment.SetForTest(func(r *http.Request) (*url.URL, error) {
			if r.URL.Scheme != "https" || r.URL.Hostname() != "127.0.0.1" {
				t.Errorf("it asks for %v", r.URL)
			}
			return proxy, nil
		})
		why := reachable(relay)
		restore()
		if proxy != nil {
			if why != cat.PipeUnknown || len(came) != 0 {
				t.Errorf("with a proxy: %q, %d direct connections", why, len(came))
			}
			continue
		}
		if why != cat.PipeNobody {
			t.Errorf("CONTROL: without a proxy: %q", why)
		}
		select {
		case <-came:
		case <-time.After(limit):
			t.Error("CONTROL: there was no direct connection")
		}
	}
}
