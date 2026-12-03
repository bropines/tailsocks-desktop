// Package tvtest is a TV for tests. It is Android's own receiver, so that the
// sender here is checked against it, and not against itself.
//
// setup.go and setup_wire.go are the files of Android's appctr at the commit
// c2224f4be8167e51864d451da36895bbd815b58b, unchanged but for the name of the
// package and the default relay, which is nil. Of setup_net.go it is the part
// without the interfaces of a real device. Copy them again when the protocol
// changes there, and change nothing in them. Their log goes nowhere.
//
// There is one TV at a time, and it listens only on 127.0.0.1.
package tvtest

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/netip"
	"sync"
	"testing"
	"time"
)

// These replace what setup.go needs of Android's setup_relay.go. Its keys are
// the same: 32 bytes of a Curve25519 key, and a pre-shared one.

type setupRelayKeys struct{ node, psk [32]byte }

const setupRelayOpenTimeout = 8 * time.Second

type setupRelay interface {
	open(ctx context.Context, keys setupRelayKeys, handle func(net.Conn)) (io.Closer, uint16, error)
}

func setupRelayKeysOf(pub, secret []byte) (k setupRelayKeys, err error) {
	seed, err := setupRelaySeed(pub, secret)
	if err != nil {
		return k, err
	}
	seed[0] &= 248
	seed[31] = seed[31]&127 | 64
	copy(k.node[:], seed[:32])
	copy(k.psk[:], seed[32:])
	return k, nil
}

// setupRelayForget is for a device whose network changes.
func setupRelayForget() {}

func systemLocals() ([]setupLocal, bool) {
	return []setupLocal{{name: "lo", prefix: netip.MustParsePrefix("127.0.0.1/8")}}, true
}

// Status is what the screen of the TV shows.
type Status = setupRxStatus

// Keys are those of the tunnel through a relay, as texts of package key.
type Keys struct{ Node, PSK string }

func (k setupRelayKeys) text() Keys {
	return Keys{"privkey:" + hex.EncodeToString(k.node[:]), "psk:" + hex.EncodeToString(k.psk[:])}
}

// Options of a TV. Zero times are those of the tests, which are long.
type Options struct {
	NoLAN    bool   // it is on no local network
	Region   uint16 // of its relay; 0 is without one
	Lifetime time.Duration
	Confirm  time.Duration
	Failures int
}

// TV is the one that runs. Connections through its relay come with Serve.
type TV struct {
	t    testing.TB
	ends relayEnds
}

type relayEnds struct {
	region uint16
	mu     sync.Mutex
	keys   Keys
	handle func(net.Conn)
}

func (r *relayEnds) open(_ context.Context, keys setupRelayKeys, handle func(net.Conn)) (io.Closer, uint16, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.keys, r.handle = keys.text(), handle
	return r, r.region, nil
}

func (r *relayEnds) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.handle = nil
	return nil
}

// Start shows a new code, whatever was there before.
func Start(t testing.TB, o Options) *TV {
	t.Helper()
	slog.SetDefault(slog.New(slog.DiscardHandler))
	setupLoopbackOK.Store(true)
	tv := &TV{t: t, ends: relayEnds{region: o.Region}}
	cfg := defaultSetupConfig()
	cfg.tick = 5 * time.Millisecond
	if o.NoLAN {
		cfg.locals = func() ([]setupLocal, bool) { return nil, true }
	}
	if o.Region != 0 {
		cfg.relay = &tv.ends
	}
	if o.Lifetime != 0 {
		cfg.lifetime = o.Lifetime
	}
	if o.Confirm != 0 {
		cfg.confirmWindow = o.Confirm
	}
	if o.Failures != 0 {
		cfg.maxFailures = o.Failures
	}
	stop()
	startSetupRx(cfg)
	t.Cleanup(func() {
		stop()
		setupLoopbackOK.Store(false)
	})
	tv.Until(func(s Status) bool { return s.State == setupWaiting })
	return tv
}

func stop() {
	setupMu.Lock()
	defer setupMu.Unlock()
	if setupRecv != nil {
		setupRecv.endLocked(setupFailed, setupWasStopped, setupSaysCancelled)
		setupRecv = nil
	}
}

// Status is as a screen would get it.
func (tv *TV) Status() Status {
	var s Status
	if err := json.Unmarshal([]byte(SetupReceiveStatus()), &s); err != nil {
		tv.t.Fatal(err)
	}
	return s
}

// Until waits for a state. It looks again and again: there are no events.
func (tv *TV) Until(ok func(Status) bool) Status {
	tv.t.Helper()
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(2 * time.Millisecond) {
		s := tv.Status()
		if ok(s) {
			return s
		}
		if time.Now().After(end) {
			tv.t.Fatalf("the TV never got there: %+v", s)
		}
	}
}

// Accept is a yes at the TV. It returns the key that the app there gets.
func (tv *TV) Accept() string {
	SetupReceiveConfirm()
	return SetupReceiveTakeKey()
}

// Reject is a no at the TV.
func (tv *TV) Reject() { SetupReceiveReject() }

// Leave closes the screen with the code.
func (tv *TV) Leave() { SetupReceiveCancel() }

// CloseLAN is as if the sender was in another network: nothing of the TV is
// at its address any more.
func (tv *TV) CloseLAN() {
	setupMu.Lock()
	defer setupMu.Unlock()
	for _, ln := range setupRecv.lns {
		ln.Close()
	}
}

// RelayKeys are the keys with which the TV listens at its relay.
func (tv *TV) RelayKeys() Keys {
	tv.ends.mu.Lock()
	defer tv.ends.mu.Unlock()
	return tv.ends.keys
}

// Serve takes a connection that came through the relay, until it ends.
func (tv *TV) Serve(c net.Conn) {
	tv.ends.mu.Lock()
	handle := tv.ends.handle
	tv.ends.mu.Unlock()
	if handle == nil {
		c.Close()
		return
	}
	handle(c)
}

// Dial is a relay that never leaves the process.
func (tv *TV) Dial(k Keys) (net.Conn, error) {
	tv.ends.mu.Lock()
	ok := tv.ends.handle != nil && tv.ends.keys == k
	tv.ends.mu.Unlock()
	if !ok {
		return nil, errors.New("nobody has these keys")
	}
	here, there := net.Pipe()
	go tv.Serve(there)
	return here, nil
}

// Address is where the TV listens on this computer.
func (tv *TV) Address() string {
	s := tv.Status()
	return netip.AddrPortFrom(netip.MustParseAddr(s.Addresses[0]), uint16(s.Port)).String()
}

// Code is the code that a TV with these keys draws. Without version 2 it is
// the first one, which has the port where the relay is now.
func Code(version int, pub, secret []byte, relayOrPort uint16, addrs ...string) string {
	var all []netip.Addr
	for _, a := range addrs {
		all = append(all, netip.MustParseAddr(a))
	}
	text, _ := encodeSetupCode(pub, secret, relayOrPort, all)
	if version == 1 {
		return setupPrefixV1 + text[len(setupPrefix):]
	}
	return text
}

// Bundle is what a TV reads in an opened bundle.
func Bundle(plain []byte) (key, server, name string, err error) {
	b, err := parseSetupBundle(plain)
	return string(b.key), b.server, b.name, err
}

// Reply is what this TV would answer to a request, which it opens.
func Reply(tv *TV, request []byte, kind byte) ([]byte, error) {
	tv.t.Helper()
	setupMu.Lock()
	priv, info := setupRecv.priv, setupRecv.info
	setupMu.Unlock()
	_, x, err := openSetupRequest(priv, info, request[:setupHeaderLen], request[setupHeaderLen:])
	if err != nil {
		return nil, err
	}
	return x.reply(kind), nil
}

// Parts takes a code apart, for tests that change one of them.
func Parts(text string) (pub, secret []byte, relay uint16, addrs []string) {
	c, err := parseSetupCode(text)
	if err != nil {
		panic(err)
	}
	for _, a := range c.addrs {
		addrs = append(addrs, a.String())
	}
	return c.key, c.secret(), c.relay, addrs
}
