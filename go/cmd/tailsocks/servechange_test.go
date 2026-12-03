package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/layertest"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func TestServeChangeCommands(t *testing.T) {
	ctl, url := layertest.Control(t)
	ctl.MagicDNSDomain = "test.ts.net"
	c := newCLI(t)
	for _, args := range [][]string{
		{"serve", "change", "one"}, {"serve", "change", "one", "x"}, {"serve", "change", "one", "80", "--target", "1", "--redirect", "https://a"},
		{"serve", "change", "one", "80", "--tcp", "1", "--tls", "2"}, {"serve", "add", "one", "3000", "--redirect", "https://a"},
		{"serve", "pause", "one"}, {"serve", "pause", "one", "0"}, {"serve", "resume", "one"},
		{"serve", "forget", "one", "x"}, {"serve", "cert", "one"},
	} {
		c.fails(exitUsage, args)
	}
	for _, args := range [][]string{
		{"serve", "change", "one", "80", "--target", "1"}, {"serve", "pause", "one", "80"}, {"serve", "cert", "one", "key.pem", "--yes"},
	} {
		c.fails(exitNotRunning, args, "TailSocks is off") // and does not start it
	}

	c.add("one", url)
	key := filepath.Join(t.TempDir(), "key")
	if err := os.WriteFile(key, []byte("any"), 0o600); err != nil {
		t.Fatal(err)
	}
	c.ok([]string{"start", "one"})
	c.ok([]string{"login", "one", "--auth-key-file", key})
	c.ok([]string{"serve", "add", "one", "5432", "--tcp", "8124", "--proxy-protocol", "2", "--yes"}, "localhost:5432 (PROXY protocol 2)")
	c.ok([]string{"serve", "add", "one", "--redirect", "https://example.com", "--http", "8125", "--path", "/a", "--yes"}, "Done.")

	// What is not given stays, and nothing changes without --yes.
	change := []string{"serve", "change", "one", "8124", "--target", "5433"}
	code, out, _ := c.run("", change...)
	if code != exitUsage || !strings.Contains(out, "Ends:") || !strings.Contains(out, ":8124 -> localhost:5433 (PROXY protocol 2)") {
		t.Errorf("without --yes: %d %q", code, out)
	}
	c.ok([]string{"serve", "list"}, "localhost:5432")
	c.ok(append(change, "--yes"), "Done.")
	c.ok([]string{"serve", "list"}, "localhost:5433 (PROXY protocol 2)")
	c.ok([]string{"serve", "change", "one", "8125", "/a", "--path", "/b", "--yes"}, ":8125/b -> redirect: https://example.com")

	// A real tailscaled has nothing of what is paused.
	c.ok([]string{"serve", "pause", "one", "8125", "/b"}, "Ends:", "Done.")
	shared := func() (e protocol.Exposure) {
		t.Helper()
		err := json.Unmarshal([]byte(c.ok([]string{"serve", "list", "one", "--json"})), &e)
		if err != nil || e.Serve == nil || len(e.Serve.Entries) != 1 || len(e.Serve.Paused) != 1 {
			t.Fatalf("after pausing one: %+v, %v", e, err)
		}
		return e
	}
	paused := shared().Serve.Paused[0].ID
	c.ok([]string{"serve", "list"}, "PAUSED", paused)
	c.fails(exitUsage, []string{"serve", "resume", "one", paused}, "--yes is missing")
	c.ok([]string{"serve", "resume", "one", paused, "--yes"}, ":8125/b -> redirect", "Done.")
	c.ok([]string{"serve", "pause", "one", "8124"})
	c.ok([]string{"serve", "forget", "one", shared().Serve.Paused[0].ID, "--yes"}, "Done.")

	// Several ports are changed together, or none of them is.
	c.fails(exitFailed, []string{"serve", "add", "one", "3000", "--tcp", "8126,8125", "--yes"}, "port 8125", "nothing was changed")
	c.ok([]string{"serve", "add", "one", "3000", "--tcp", "8126, 8127,8126", "--yes"}, ":8126 -> localhost:3000", ":8127 -> localhost:3000", "Done.")
	c.ok([]string{"serve", "change", "one", "8126,8127", "--target", "3001", "--yes"}, ":8126 -> localhost:3001", ":8127 -> localhost:3001")
	c.fails(exitFailed, []string{"serve", "remove", "one", "8126,9"}, "not there")
	c.ok([]string{"serve", "remove", "one", "8126,8127"}, ":8126 ->", ":8127 ->", "Done.")
	for _, ports := range []string{"1,", "1,x", "1,0"} {
		c.fails(exitUsage, []string{"serve", "add", "one", "3000", "--tcp", ports, "--yes"})
	}
	if tooOld(protocol.Serve{}, false, true) == nil || tooOld(protocol.Serve{}, true, false) == nil || tooOld(protocol.Serve{SeveralPorts: true}, false, true) != nil {
		t.Error("an older layer would do only a part")
	}

	// This server gives no certificates, as Headscale, and so no file is made.
	file := filepath.Join(t.TempDir(), "key.pem")
	c.fails(exitUsage, []string{"serve", "cert", "one", file}, "--yes is missing")
	c.fails(exitFailed, []string{"serve", "cert", "one", file, "--yes"}, "does not offer")
	if _, err := os.Lstat(file); !os.IsNotExist(err) {
		t.Errorf("a file was made: %v", err)
	}
}

func TestServeCertText(t *testing.T) {
	text := serveCertText("pc.example.ts.net"+evil, "/home/me/key.pem"+evil)
	printable(t, text)
	for _, part := range []string{"private key", "pc.example.ts.net", "/home/me/key.pem", "Let's Encrypt", "exit node", "public"} {
		if !strings.Contains(text, part) {
			t.Errorf("%q is missing in:\n%s", part, text)
		}
	}
}

func TestPausedText(t *testing.T) {
	text := pausedText(protocol.Serve{Paused: []protocol.PausedServe{{
		ID: "P1", Entry: protocol.ServeEntry{Address: "a" + evil, Kind: protocol.ServeForward, Target: "b", ProxyProtocol: 1},
	}}})
	printable(t, text)
	if !strings.Contains(text, "P1") || !strings.Contains(text, "b (PROXY protocol 1)") {
		t.Error(text)
	}
	if text := pausedText(protocol.Serve{PausedProblem: "the reason"}); !strings.Contains(text, "not known, the reason") {
		t.Error(text)
	}
}
