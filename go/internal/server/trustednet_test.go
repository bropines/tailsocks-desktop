package server

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/trustednet"
)

func TestTrustedWatcher(t *testing.T) {
	_, url := control(t)
	root := tempRoot(t)
	l := &layer{done: make(chan error, 1), log: new(logBuf)}
	var outside atomic.Bool
	var err error
	l.s, err = New(Options{Root: root, Tailscaled: tailscaled(t), Version: "test", Build: "20261201021800", Logf: l.log.logf,
		Env: []string{"TS_DISABLE_PORTMAPPER=1"}, TrustedNetwork: func(context.Context) (trustednet.Network, error) {
			if outside.Load() {
				return trustednet.Network{}, errors.New("network is unknown")
			}
			return trustednet.Network{Key: "ssid:home", Name: "home", Source: "wifi"}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	go func() { l.done <- l.s.Serve() }()
	t.Cleanup(func() { l.close(t) })
	c := connect(t, root)
	a := c.add("one", url)
	c.start(a.ID)
	c.login(a.ID)
	var current protocol.TrustedNetwork
	c.must(protocol.MethodTrustedNetwork, protocol.AccountParams{ID: a.ID}, &current)
	if current.On || current.Key != "ssid:home" || current.Trusted {
		t.Fatalf("initial: %+v", current)
	}
	networks := []string{"ssid:home"}
	invalid := []string{"ssid:home\nssid:other"}
	c.wantCode(protocol.CodeBadRequest, protocol.MethodSetTrustedNetwork, protocol.TrustedNetworkParams{ID: a.ID, Networks: &invalid})
	c.must(protocol.MethodSetTrustedNetwork, protocol.TrustedNetworkParams{ID: a.ID, On: new(true), Networks: &networks}, nil)
	current = protocol.TrustedNetwork{}
	c.must(protocol.MethodTrustedNetwork, protocol.AccountParams{ID: a.ID}, &current)
	if !current.On || !current.Trusted {
		t.Fatalf("trusted: %+v", current)
	}
	c.until("automatically disconnected", a.ID, func(a protocol.Account) bool { return a.State == "Stopped" })
	outside.Store(true)
	l.s.checkTrustedNetworks(t.Context())
	c.until("automatically connected outside", a.ID, up)
	current = protocol.TrustedNetwork{}
	c.must(protocol.MethodTrustedNetwork, protocol.AccountParams{ID: a.ID}, &current)
	if current.Trusted || current.Key != "" || current.Problem != "network is unknown" {
		t.Fatalf("unknown: %+v", current)
	}
	outside.Store(false)
	l.s.checkTrustedNetworks(t.Context())
	c.until("automatically disconnected again", a.ID, func(a protocol.Account) bool { return a.State == "Stopped" })
	c.must(protocol.MethodAccountSet, protocol.SetParams{ID: a.ID, Connected: new(false)}, nil)
	outside.Store(true)
	l.s.checkTrustedNetworks(t.Context())
	if got := c.account(a.ID); got.State != "Stopped" {
		t.Fatalf("manual disconnect was undone: %+v", got)
	}
}

func TestTrustedMatchesExactly(t *testing.T) {
	if !matchesTrusted("ssid:home", "ssid:home\nnetwork:10.0.0.0/24") || matchesTrusted("", "\n") || matchesTrusted("ssid:home2", "ssid:home") || matchesTrusted("ssid:home", "ssid:home ") || !matchesTrusted("ssid:home ", "ssid:home ") {
		t.Fatal("wrong network match")
	}
}
