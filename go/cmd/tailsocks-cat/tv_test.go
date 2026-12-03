package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	layerclient "github.com/bropines/tailsocks-desktop/go/internal/client"
	"github.com/bropines/tailsocks-desktop/go/internal/integ"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	layerserver "github.com/bropines/tailsocks-desktop/go/internal/server"
	"github.com/bropines/tailsocks-desktop/go/internal/tvsend"
	"github.com/bropines/tailsocks-desktop/go/internal/tvsend/tvtest"
	"tailscale.com/tailcfg"
)

// These tests are about the whole way of a key through the layer and a relay.
// They are here because only this package has the library for the TV's end.

// countedRelay is the relay behind something that counts. The TV goes past it,
// so it only sees this computer's side.
func countedRelay(t *testing.T, region *tailcfg.DERPRegion) (counted *tailcfg.DERPRegion, n *atomic.Int64) {
	t.Helper()
	n = new(atomic.Int64)
	real := local(region.Nodes[0].DERPPort)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				out, err := net.Dial("tcp", real)
				if err != nil {
					return
				}
				defer out.Close()
				go func() {
					defer c.Close()
					out.(*net.TCPConn).WriteTo(c)
				}()
				b := make([]byte, 4096)
				for {
					got, err := c.Read(b)
					n.Add(int64(got))
					if _, wErr := out.Write(b[:got]); err != nil || wErr != nil {
						return
					}
				}
			}()
		}
	}()
	copied := *region
	node := *region.Nodes[0]
	node.DERPPort = ln.Addr().(*net.TCPAddr).Port
	copied.Nodes = []*tailcfg.DERPNode{&node}
	return &copied, n
}

// tunSwitch is a computer without the TUN service until its state is not known
// any more.
type tunSwitch struct{ broken atomic.Bool }

func (s *tunSwitch) Dial(context.Context) (net.Conn, error) {
	if s.broken.Load() {
		return nil, errors.New("it does not answer")
	}
	return nil, &net.OpError{Op: "dial", Err: fs.ErrNotExist}
}

func (s *tunSwitch) User() (string, error) { return "1000", nil }

type logText struct {
	mu   sync.Mutex
	text strings.Builder
}

func (l *logText) add(line string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.text.WriteString(line)
}

func (l *logText) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text.String()
}

type tvLayer struct {
	*layerclient.Client
	t   *testing.T
	tun tunSwitch
	log logText
}

func (l *tvLayer) call(method string, params, result any) error {
	ctx, cancel := context.WithTimeout(l.t.Context(), limit)
	defer cancel()
	return l.Call(ctx, method, params, result)
}

func (l *tvLayer) must(method string, params, result any) {
	l.t.Helper()
	if err := l.call(method, params, result); err != nil {
		l.t.Fatalf("%s: %v", method, err)
	}
}

func (l *tvLayer) refused(method string, params any) {
	l.t.Helper()
	var e *protocol.Error
	if err := l.call(method, params, nil); !errors.As(err, &e) || e.Code != protocol.CodeState {
		l.t.Errorf("%s: %v, and not %s", method, err, protocol.CodeState)
	}
}

func (l *tvLayer) until(st protocol.TVStatus, ok func(protocol.TVStatus) bool) protocol.TVStatus {
	l.t.Helper()
	for end := time.Now().Add(limit); !ok(st); {
		if st.Outcome != "" || time.Now().After(end) {
			l.t.Fatalf("it never got there: %+v", st)
		}
		// A new one each time: what is missing in an answer would stay.
		var next protocol.TVStatus
		l.must(protocol.MethodTVWait, protocol.TVWaitParams{Send: st.Send, Seen: st.Revision}, &next)
		st = next
	}
	return st
}

// buildProgram uses the tags of build-layer.sh.
func buildProgram(t *testing.T) string {
	integ.Need(t)
	t.Helper()
	program := filepath.Join(t.TempDir(), "tailsocks-cat")
	if runtime.GOOS == "windows" {
		program += ".exe"
	}
	build := exec.Command("go", "build", "-tags", "ts_omit_clientupdate,ts_omit_captiveportal,ts_omit_webclient,ts_omit_ssh", "-o", program, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return program
}

// startTVLayer runs the real program.
func startTVLayer(t *testing.T, program, site string) *tvLayer {
	integ.Need(t)
	t.Helper()
	tvsend.AllowLoopback(true)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	l, root := &tvLayer{t: t}, t.TempDir()
	s, err := layerserver.New(layerserver.Options{
		Root: root, Tailscaled: self, Version: "test", TUN: &l.tun, Tailcat: program, TailcatMap: site,
		Logf: func(format string, a ...any) { l.log.add(fmt.Sprintf(format+"\n", a...)) },
		// Connections to 127.0.0.1 never use it.
		Environ: append(os.Environ(), "HTTPS_PROXY=http://proxy.lan:3128", "https_proxy=http://proxy.lan:3128"),
	})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- s.Serve() }()
	t.Cleanup(func() {
		s.Close()
		if err := <-done; err != nil {
			t.Errorf("Serve: %v", err)
		}
		if t.Failed() {
			t.Logf("layer log:\n%s", l.log.String())
		}
	})
	if l.Client, err = layerclient.Connect(t.Context(), layerclient.Options{Root: root, Name: "test"}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(l.Client.Close)
	return l
}

func TestTVThroughTheLayer(t *testing.T) {
	program := buildProgram(t)
	t.Run("and a relay", func(t *testing.T) { throughARelay(t, program) })
	t.Run("but TUN is turned on", func(t *testing.T) { turnedOnTUN(t, program) })
}

func throughARelay(t *testing.T, program string) {
	const key = "tskey-auth-kTEST1CNTRL-secret"
	region := localRelay(t)
	relay, sent := countedRelay(t, region)
	var asked atomic.Int32
	var list atomic.Pointer[tailcfg.DERPMap]
	offer := func(r *tailcfg.DERPRegion) {
		list.Store(&tailcfg.DERPMap{Regions: map[tailcfg.DERPRegionID]*tailcfg.DERPRegion{r.RegionID: r}})
	}
	offer(relay)
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked.Add(1)
		json.NewEncoder(w).Encode(list.Load())
	}))
	defer site.Close()
	l := startTVLayer(t, program, site.URL)
	tv := tvtest.Start(t, tvtest.Options{NoLAN: true, Region: uint16(region.RegionID)})
	tvServer(t, tv, region)
	ask := protocol.TVAskParams{Code: tv.Status().Payload}
	code := protocol.TVCode{Code: ask.Code}

	// Reading and asking need nobody. Only the lookup asks the site, and only
	// it: the relay is not asked.
	var target protocol.TVTarget
	l.must(protocol.MethodTVRead, code, &target)
	if target.Relay != int(region.RegionID) || target.Relays != nil || target.Addresses != nil {
		t.Errorf("the code: %+v", target)
	}
	l.refused(protocol.MethodTVAsk, ask)
	if asked.Load() != 0 {
		t.Error("the site was asked without a click")
	}
	l.must(protocol.MethodTVLookup, code, &target)
	if asked.Load() != 1 || len(target.Relays) != 1 || !strings.Contains(target.Relays[0], strconv.Itoa(relay.Nodes[0].DERPPort)) {
		t.Errorf("after the lookup: %+v, the site was asked %d times", target, asked.Load())
	}
	var plan protocol.TVPlan
	l.must(protocol.MethodTVAsk, ask, &plan)
	if len(plan.Relays) != 1 || plan.Relays[0] != target.Relays[0] || !plan.Insecure || plan.Proxy != "http://proxy.lan:3128" || plan.Addresses != nil {
		t.Errorf("the plan: %+v", plan)
	}
	l.refused(protocol.MethodTVSend, protocol.TVSendParams{TVAskParams: ask, Token: plan.Token + "x", Key: key})
	if n := sent.Load(); n != 0 || tv.Status().State != "waiting" {
		t.Errorf("%d bytes got to the relay before the yes, the TV: %+v", n, tv.Status())
	}

	var st protocol.TVStatus
	l.must(protocol.MethodTVSend, protocol.TVSendParams{TVAskParams: ask, Token: plan.Token, Key: key}, &st)
	st = l.until(st, func(st protocol.TVStatus) bool { return st.State == protocol.TVAwaiting })
	shown := tv.Status()
	if st.Digits == "" || st.Digits != shown.Code || shown.Via != "relay" || st.Path != protocol.TVPathRelay {
		t.Errorf("it is %+v, and the TV shows %+v", st, shown)
	}
	if got := tv.Accept(); got != key {
		t.Errorf("the TV got a key of %d bytes", len(got))
	}
	st = l.until(st, func(st protocol.TVStatus) bool { return st.Outcome != "" })
	if st.Outcome != protocol.TVAccepted {
		t.Errorf("the end: %+v", st)
	}
	if sent.Load() == 0 || asked.Load() != 1 {
		t.Errorf("CONTROL: after the yes %d bytes got to the relay, and the site was asked %d times", sent.Load(), asked.Load())
	}
	for what, secret := range map[string]string{"the key": "kTEST1CNTRL", "the code": ask.Code[5:], "the digits": st.Digits} {
		if strings.Contains(l.log.String(), secret) {
			t.Errorf("the log has %s", what)
		}
	}

	// The number now leads to another relay, so the yes is not for it.
	tv = tvtest.Start(t, tvtest.Options{NoLAN: true, Region: uint16(region.RegionID)})
	ask.Code = tv.Status().Payload
	var old, now protocol.TVPlan
	l.must(protocol.MethodTVAsk, ask, &old)
	other, otherSent := countedRelay(t, region)
	offer(other)
	l.must(protocol.MethodTVLookup, protocol.TVCode{Code: ask.Code}, nil)
	before := sent.Load()
	l.refused(protocol.MethodTVSend, protocol.TVSendParams{TVAskParams: ask, Token: old.Token, Key: key})
	if sent.Load() != before || otherSent.Load() != 0 {
		t.Errorf("the old relay got %d bytes, the new one %d", sent.Load()-before, otherSent.Load())
	}

	// This TV is not behind the relay. Only the new one is tried, and while it
	// is, nothing with the key goes out.
	l.must(protocol.MethodTVAsk, ask, &now)
	st = protocol.TVStatus{}
	l.must(protocol.MethodTVSend, protocol.TVSendParams{TVAskParams: ask, Token: now.Token, Key: key}, &st)
	for end := time.Now().Add(limit); otherSent.Load() == 0; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("CONTROL: the new relay is not used")
		}
	}
	l.must(protocol.MethodTVStop, protocol.TVStopParams{Send: st.Send}, nil)
	st = l.until(st, func(st protocol.TVStatus) bool { return st.Outcome != "" })
	if st.State != protocol.TVStopped || st.Outcome != protocol.TVNotSent {
		t.Errorf("it was stopped before anything went out: %+v", st)
	}
	if sent.Load() != before {
		t.Errorf("the old relay got %d bytes", sent.Load()-before)
	}
}

// TUN is turned on while the local network is tried. Then there is no relay,
// and the user learns why.
func turnedOnTUN(t *testing.T, program string) {
	region := localRelay(t)
	relay, sent := countedRelay(t, region)
	l := startTVLayer(t, program, site(t, relay))
	tv := tvtest.NewScripted(t, uint16(region.RegionID), func(net.Conn, func(byte) []byte) { l.tun.broken.Store(true) })
	ask := protocol.TVAskParams{Code: tv.Code}
	l.must(protocol.MethodTVLookup, protocol.TVCode{Code: tv.Code}, nil)
	var plan protocol.TVPlan
	l.must(protocol.MethodTVAsk, ask, &plan)
	if len(plan.Relays) != 1 || len(plan.Addresses) != 1 {
		t.Errorf("CONTROL: the plan has both ways: %+v", plan)
	}
	var st protocol.TVStatus
	l.must(protocol.MethodTVSend, protocol.TVSendParams{TVAskParams: ask, Token: plan.Token, Key: "hskey-auth-a-b"}, &st)
	st = l.until(st, func(st protocol.TVStatus) bool { return st.Outcome != "" })
	if st.State != protocol.TVNoAnswer || st.Outcome != protocol.TVUnknown || !strings.Contains(st.Problem, "TUN") {
		t.Errorf("the end: %+v", st)
	}
	if tv.Opened.Load() != 1 || sent.Load() != 0 {
		t.Errorf("%d requests got to the TV, and %d bytes to the relay", tv.Opened.Load(), sent.Load())
	}
}
