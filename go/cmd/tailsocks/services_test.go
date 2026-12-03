package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/layertest"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func TestServicesText(t *testing.T) {
	yes, no := true, false
	service := protocol.HostedService{Name: "svc:web" + evil, Host: "web.example.ts.net", Configured: true, Advertised: true}
	for _, tt := range []struct {
		blocked string
		change  func(s *protocol.HostedService)
		want    string
	}{
		{"", func(s *protocol.HostedService) { s.Approved = &yes; s.IPs = []string{"100.100.4.20"} }, "is approved as a host, 100.100.4.20"},
		{"", func(s *protocol.HostedService) { s.Approved = &no }, "an admin must approve"},
		{"", func(*protocol.HostedService) {}, "not known"},
		{"", func(s *protocol.HostedService) { s.Approved = &yes; s.Advertised = false }, "does not offer"},
		{"", func(s *protocol.HostedService) { s.Approved = &yes; s.Configured = false }, "shares nothing"},
		{protocol.ServicesServer, func(s *protocol.HostedService) { s.Approved = &no }, "Headscale"},
		{protocol.ServicesUntagged, func(s *protocol.HostedService) { s.Approved = &no }, "a tag"},
	} {
		s := service
		tt.change(&s)
		text := servicesText(&protocol.HostedServices{Blocked: tt.blocked, List: []protocol.HostedService{s}})
		printable(t, text)
		if !strings.Contains(text, tt.want) || !strings.Contains(text, "web.example.ts.net") {
			t.Errorf("%q is missing in:\n%s", tt.want, text)
		}
	}
	if text := servicesText(&protocol.HostedServices{Blocked: "something new"}); !strings.Contains(text, "not possible, something new") {
		t.Error(text)
	}
	if text := servicesText(nil); text != "" {
		t.Errorf("an older layer says nothing about them: %q", text)
	}
}

func TestServicePlanText(t *testing.T) {
	text, unknown := servePlanText(protocol.ServePlan{
		Risks:      []string{protocol.ServeRiskTailnet, protocol.ServeRiskService, protocol.ServeRiskServiceCertificate},
		Advertises: []string{"svc:web" + evil}, Withdraws: []string{"svc:db" + evil},
	})
	printable(t, text)
	for _, part := range []string{"as a host of svc:web", "No longer offers this device as a host of svc:db", "approved", "name of the Service becomes public"} {
		if unknown || !strings.Contains(text, part) {
			t.Errorf("%q is missing in:\n%s", part, text)
		}
	}
}

func TestServiceCommands(t *testing.T) {
	ctl, url := layertest.Control(t)
	ctl.MagicDNSDomain = "test.ts.net"
	c := newCLI(t)
	for _, args := range [][]string{
		{"serve", "service", "one", "web"}, {"serve", "service", "one", "web", "maybe"}, {"serve", "service", "one", "web", "remove"},
		{"serve", "remove", "one", "all", "--service", "web", "--yes"},
	} {
		c.fails(exitUsage, args)
	}
	c.add("one", url)
	key := filepath.Join(t.TempDir(), "key")
	if err := os.WriteFile(key, []byte("any"), 0o600); err != nil {
		t.Fatal(err)
	}
	c.ok([]string{"start", "one"})
	c.ok([]string{"login", "one", "--auth-key-file", key})
	// This server has no Services, as Headscale. Nothing lands under the
	// device's own name instead.
	c.ok([]string{"serve", "list"}, "Services: not possible", "Headscale")
	c.fails(exitFailed, []string{"serve", "add", "one", "3000", "--tcp", "8126", "--service", "web", "--yes"}, "Headscale")
	c.fails(exitFailed, []string{"serve", "service", "one", "web", "on", "--yes"}, "not there any more")
	c.ok([]string{"serve", "add", "one", "3000", "--tcp", "8126", "--yes"}, "Done.")
	c.fails(exitFailed, []string{"serve", "remove", "one", "8126", "--service", "web"}, "not there any more")
	c.ok([]string{"serve", "list"}, ":8126")
}
