package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/cat"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func TestFindTailcat(t *testing.T) {
	all := []protocol.TailcatTunnel{{ID: "id1", Name: "home"}, {ID: "id2", Name: "work"}, {ID: "id3", Name: "work"}, {ID: "id4", Name: "id1"}}
	for _, tt := range []struct {
		name, id string
		errs     []string
	}{
		{"home", "id1", nil},
		{"id1", "id1", nil},
		{"id3", "id3", nil},
		{"work", "", []string{"more than one"}},
		{"hom", "", []string{"no TailCat tunnel"}},
	} {
		found, err := findTailcat(all, tt.name)
		check(t, tt.name, found.ID, tt.id, err, tt.errs...)
	}
}

func TestTailcatPlanText(t *testing.T) {
	full := protocol.TailcatPlan{
		Name: "Server", Forwards: []protocol.TailcatForward{{From: "127.0.0.1:8080", To: "80"}}, Socks: "127.0.0.1:1080",
		Relays: []string{"derp.lan (192.0.2.1)"}, Insecure: true, Protected: []string{"Home", "Work"}, Proxy: "http://proxy.lan:3128",
	}
	text := tailcatPlanText(full)
	for _, want := range []string{
		"127.0.0.1:8080 here leads to 80", "without a password", "SOCKS5 at 127.0.0.1:1080", "looked up by this computer",
		tailcatOutside, "Home, Work", "derp.lan (192.0.2.1)", "TLS does not check", "http://proxy.lan:3128",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("%q is not in\n%s", want, text)
		}
	}
	text = tailcatPlanText(protocol.TailcatPlan{Name: "Server", Site: cat.Site})
	if !strings.Contains(text, "https://tailcat.dev is asked") || !strings.Contains(text, tailcatOutside) || strings.Contains(text, "WARNING") {
		t.Errorf("a plan with a lookup:\n%s", text)
	}
	full.Name, full.Protected, full.Relays, full.Proxy = evil, []string{evil}, []string{evil}, evil
	full.Forwards[0].To = evil
	printable(t, tailcatPlanText(full))
	udp := tailcatPlanText(protocol.TailcatPlan{Name: "DNS", Forwards: []protocol.TailcatForward{{From: "127.0.0.1:5353", To: "53", UDP: true}}})
	if !strings.Contains(udp, "UDP 127.0.0.1:5353 here leads to 53") {
		t.Errorf("a UDP forward:\n%s", udp)
	}
}

func TestTailcatText(t *testing.T) {
	text := tailcatText(protocol.Tailcat{Problem: "it is missing", Tunnels: []protocol.TailcatTunnel{
		{ID: "id1", Name: "one", State: protocol.TailcatConnected, Path: protocol.TailcatDirect, LatencyMS: 12, Socks: "127.0.0.1:1080"},
		{ID: "id2", Name: "two", State: protocol.TailcatAsk, Forwards: []protocol.TailcatForward{{From: "127.0.0.1:8080", To: "80"}}},
		{ID: "id3", Name: "three", State: "new", Problem: "the reason"},
	}})
	for _, want := range []string{
		"it is missing", "connected, direct, 12 ms", "waits for your answer", "tailcat start id2", "127.0.0.1:8080 -> 80", "new", "id3: problem: the reason",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("%q is not in\n%s", want, text)
		}
	}
	printable(t, tailcatText(protocol.Tailcat{Problem: evil, Tunnels: []protocol.TailcatTunnel{{ID: "x", Name: evil, State: evil, Problem: evil, Relays: []string{evil}}}}))
}

// An error must not repeat the address, also if it was given as the file.
func TestReadTailcatAddress(t *testing.T) {
	const address = "tcomFwWCCAIsKOqPUux6ClG2RM4A"
	path := filepath.Join(t.TempDir(), "address")
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(address + "\n")
	if got, err := (&app{}).readTailcatAddress(path); err != nil || got != address {
		t.Errorf("%q, %v", got, err)
	}
	if got, err := (&app{in: strings.NewReader(" " + address)}).readTailcatAddress("-"); err != nil || got != address {
		t.Errorf("%q, %v", got, err)
	}
	for _, text := range []string{"", "\n", address + " " + address, strings.Repeat("t", cat.MaxAddress+10)} {
		write(text)
		if _, err := (&app{}).readTailcatAddress(path); err == nil || strings.Contains(err.Error(), address) {
			t.Errorf("%.40q: %v", text, err)
		}
	}
	if _, err := (&app{}).readTailcatAddress(address); err == nil || strings.Contains(err.Error(), address) {
		t.Errorf("the address instead of the file: %v", err)
	}
}

// Everything but the list is shown as "anyone", also what is not known.
func TestTailcatServerText(t *testing.T) {
	plan := func(access string) string {
		return tailcatPlanText(protocol.TailcatPlan{
			Name: "Out", Kind: protocol.TailcatServer, TailcatServes: protocol.TailcatServes{Targets: []string{"127.0.0.1:22"}, Access: access, Keys: 2},
		})
	}
	if text := plan(protocol.TailcatListed); !strings.Contains(text, "127.0.0.1:22") || !strings.Contains(text, "one of 2 listed keys") || strings.Contains(text, "WARNING") {
		t.Errorf("for a list:\n%s", text)
	}
	for _, access := range []string{protocol.TailcatAnyone, "", "new"} {
		if text := plan(access); !strings.Contains(text, "ANYONE") || !strings.Contains(text, "WARNING: "+tailcatAnyone) || strings.Contains(text, "listed") {
			t.Errorf("for %q:\n%s", access, text)
		}
	}
	text := tailcatText(protocol.Tailcat{Tunnels: []protocol.TailcatTunnel{{
		ID: "id1", Name: "Out", State: protocol.TailcatServing, Served: 3, TailcatServes: protocol.TailcatServes{Targets: []string{"127.0.0.1:22"}, Access: protocol.TailcatAnyone},
	}}})
	if !strings.Contains(text, "3 connections so far") || !strings.Contains(text, "127.0.0.1:22 for ANYONE") {
		t.Errorf("the list:\n%s", text)
	}
	serves := protocol.TailcatServes{Targets: []string{"127.0.0.1:22"}, UDPTargets: []string{"127.0.0.1:53"}, Access: protocol.TailcatAnyone}
	text = tailcatPlanText(protocol.TailcatPlan{Name: "Out", Kind: protocol.TailcatServer, TailcatServes: serves})
	if !strings.Contains(text, "127.0.0.1:22, 127.0.0.1:53 UDP of this computer") {
		t.Errorf("UDP ports of a server:\n%s", text)
	}
	text = tailcatText(protocol.Tailcat{Tunnels: []protocol.TailcatTunnel{{
		ID: "id1", Name: "In", State: protocol.TailcatStopped, Forwards: []protocol.TailcatForward{{From: "127.0.0.1:5353", To: "53", UDP: true}},
	}}})
	if !strings.Contains(text, "UDP 127.0.0.1:5353 -> 53") {
		t.Errorf("a UDP forward in the list:\n%s", text)
	}
}

func TestReadTailcatKeys(t *testing.T) {
	const public = "nodekey:cfb6bfa77a0654d7450947fd6acef17d2cd848da1d30b2540b13dac272ddfd16"
	if got, err := (&app{in: strings.NewReader(public + "\n" + public)}).readTailcatKeys("-"); err != nil || got != public {
		t.Errorf("%q, %v", got, err)
	}
	private := strings.Replace(public, "nodekey", "privkey", 1)
	for _, text := range []string{"", "\n", private} {
		if got, err := (&app{in: strings.NewReader(text)}).readTailcatKeys("-"); err == nil || strings.Contains(err.Error(), private) {
			t.Errorf("%q: %q, %v", text, got, err)
		}
	}
}

func TestTailcatUsage(t *testing.T) {
	c := newCLI(t)
	c.fails(exitUsage, []string{"tailcat", "serve", "Out", "--port", "22", "--anyone"}, tailcatAnyone, "--yes")
	c.fails(exitUsage, []string{"tailcat", "address", "Out"}, "https://tailcat.dev", "outside of every account", "--yes")
	for _, args := range [][]string{
		{"tailcat", "serve", "Out"}, {"tailcat", "serve", "Out", "--port", "22"}, {"tailcat", "serve", "Out", "--anyone", "--yes"},
		{"tailcat", "serve", "Out", "--port", "22", "--anyone", "--yes", "--allow-file", "-"},
		{"tailcat", "serve", "Out", "--udp-port", "53"},
	} {
		c.fails(exitUsage, args, "tailsocks tailcat start TUNNEL")
	}
	for _, args := range [][]string{
		{"tailcat", "x"}, {"tailcat", "add", "Server"}, {"tailcat", "copy", "Server", "private"},
	} {
		c.fails(exitUsage, args, "tailsocks tailcat start TUNNEL")
	}
	for _, args := range [][]string{
		{"tailcat"}, {"tailcat", "start", "x"}, {"tailcat", "stop", "x"}, {"tailcat", "remove", "x", "--yes"}, {"tailcat", "copy", "x", "key"},
	} {
		c.fails(exitNotRunning, args, "TailSocks is off")
	}
}
