package server

import (
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/tailcfg"
)

// The list reaches tailscaled and nothing else can change it. No request here
// leaves tailscaled: it refuses them all.
func TestAllowedNetworks(t *testing.T) {
	ctl, controlURL := localControl(t)
	fakeNode(t, ctl, "nas.test.ts.net", func(n *tailcfg.Node) {
		n.Addresses = []netip.Prefix{netip.MustParsePrefix("100.90.0.1/32")}
		n.AllowedIPs = n.Addresses
	})
	root := tempRoot(t)
	l := start(t, root)
	c := connect(t, root)
	one := c.add("one", controlURL)
	allow := func(networks string) {
		t.Helper()
		c.must(protocol.MethodAccountAllow, protocol.AllowParams{ID: one.ID, Networks: networks}, nil)
	}
	networks := func() (n protocol.Networks) {
		t.Helper()
		c.must(protocol.MethodAccountNetworks, protocol.AccountParams{ID: one.ID}, &n)
		return n
	}
	log := func() string {
		b, err := os.ReadFile(filepath.Join(l.s.cfg.Dir(one.ID), "logs", "tailscaled.log"))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}

	if n := networks(); len(n.Allowed) != 0 || !n.TailnetUnknown {
		t.Errorf("at first %d networks are allowed, and the tailnet's addresses are known: %v", len(n.Allowed), !n.TailnetUnknown)
	}
	on := true
	c.must(protocol.MethodAccountOptions, protocol.OptionsParams{ID: one.ID, KillSwitch: &on}, nil)
	a := c.start(one.ID)
	if text := log(); !strings.Contains(text, "exit node kill switch: on\n") {
		t.Error("the kill switch is not on, or something is allowed by itself")
	}

	// A wrong list changes nothing, not even the process.
	for _, wrong := range []string{"100.90.0.0/16, nonsense", "100.90.0.1/16", "0.0.0.0/0", "::/1 8000::/1"} {
		c.wantCode(protocol.CodeBadRequest, protocol.MethodAccountAllow, protocol.AllowParams{ID: one.ID, Networks: wrong})
	}
	c.wantCode(protocol.CodeNotFound, protocol.MethodAccountAllow, protocol.AllowParams{ID: "none"})
	c.wantCode(protocol.CodeNotFound, protocol.MethodAccountNetworks, protocol.AccountParams{ID: "none"})
	if b := c.account(one.ID); b.PID != a.PID || b.Options.KillSwitchAllow != "" {
		t.Errorf("a wrong list changed something: %+v", b.Options)
	}

	allow(" 100.64.0.0/10;198.18.0.0/24 ")
	a = c.until("the list", one.ID, func(b protocol.Account) bool {
		return b.PID != a.PID && b.State == "NeedsLogin" && b.Options.KillSwitchAllow == "100.64.0.0/10,198.18.0.0/24"
	})
	if !strings.Contains(log(), "exit node kill switch: on, not for [100.64.0.0/10 198.18.0.0/24]") {
		t.Error("the list has not reached tailscaled")
	}
	// Without a network map this may be a device of the tailnet.
	h := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{
		Proxy: http.ProxyURL(&url.URL{Scheme: "http", Host: a.HTTPAddr}), DisableKeepAlives: true,
	}}
	r, err := h.Get("http://100.90.0.9/")
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if r.StatusCode != http.StatusBadGateway {
		t.Errorf("without a network map: %s", r.Status)
	}

	a = c.login(one.ID)
	a = c.until("the other device", one.ID, func(b protocol.Account) bool { return up(b) && len(b.Peers) == 1 })
	n := networks()
	if n.TailnetUnknown || len(n.Allowed) != 2 || !n.Allowed[1].Public || n.Allowed[0].Public || len(n.Allowed[1].Tailnet) != 0 {
		t.Fatalf("%+v", n.Allowed)
	}
	if got := n.Allowed[0].Tailnet; !slices.Contains(got, a.Self.Name) || !slices.Contains(got, a.Peers[0].Name) {
		t.Errorf("the tailnet's devices in the network: %q, want both", got)
	}

	// A damaged list: the account does not start, and says why.
	c.must(protocol.MethodAccountStop, protocol.AccountParams{ID: one.ID}, nil)
	l.close(t)
	if err := l.s.store.SetOptions(one.ID, account.Options{KillSwitch: true, KillSwitchAllow: "198.18.0.0/24,0.0.0.0/0"}); err != nil {
		t.Fatal(err)
	}
	l = start(t, root)
	c = connect(t, root)
	c.call(protocol.MethodAccountStart, protocol.AccountParams{ID: one.ID}, nil)
	b := c.until("the reason", one.ID, func(b protocol.Account) bool { return b.Problem != "" })
	if !strings.Contains(b.Problem, "0.0.0.0/0") || b.PID != 0 || dials(b.HTTPAddr) {
		t.Errorf("with a damaged list: %+v", b)
	}
	allow("")
	c.until("the empty list", one.ID, func(b protocol.Account) bool { return b.Options.KillSwitchAllow == "" })
}
