package main

import (
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/layertest"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func TestYesFlag(t *testing.T) {
	for _, tt := range []struct {
		arg, want string
		ok        bool
	}{
		{"--yes", yesNormal, true}, {"--yes=yes", yesNormal, true}, {"--yes=funnel", yesFunnel, true},
		{"--yes=false", "", true}, {"--yes=all", "", false},
	} {
		fs := flag.NewFlagSet("test", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		var yes yesFlag
		fs.Var(&yes, "yes", "")
		// What comes after it is not its value.
		err := fs.Parse([]string{tt.arg, "rest"})
		if (err == nil) != tt.ok || tt.ok && (string(yes) != tt.want || fs.Arg(0) != "rest") {
			t.Errorf("%s: %q, %v, %q", tt.arg, yes, err, fs.Args())
		}
	}
}

func TestServePlanText(t *testing.T) {
	entry := protocol.ServeEntry{Address: "https://pc.example.ts.net/" + evil, Kind: protocol.ServeProxy, Target: "http://localhost:3000", Internet: true}
	all := []string{
		protocol.ServeRiskInternet, protocol.ServeRiskTailnet, protocol.ServeRiskElsewhere,
		protocol.ServeRiskProxy, protocol.ServeRiskCertificate, protocol.ServeRiskReplaces,
	}
	text, unknown := servePlanText(protocol.ServePlan{Opens: []protocol.ServeEntry{entry}, Risks: all, Proxy: "socks5://proxy.lan:1"})
	printable(t, text)
	for _, part := range []string{
		"THE WHOLE INTERNET", "https://pc.example.ts.net/", "http://localhost:3000", "FUNNEL", "exit node", "socks5://proxy.lan:1", "public", "replaces",
	} {
		if !strings.Contains(text, part) {
			t.Errorf("%q is missing in:\n%s", part, text)
		}
	}
	if unknown {
		t.Error("all of them are known")
	}
	if _, unknown := servePlanText(protocol.ServePlan{Risks: []string{protocol.ServeRiskTailnet, "new"}}); !unknown {
		t.Error("a risk that nobody has read must not be accepted")
	}
}

func TestServeText(t *testing.T) {
	text := serveText(protocol.Serve{
		Fixed:  protocol.ServeFixedUnknown,
		Funnel: protocol.ServeFunnel{Blocked: protocol.FunnelServer},
		Entries: []protocol.ServeEntry{
			{Address: "a", Kind: protocol.ServeProxy, Target: "127.0.0.1:1055", OwnProxy: true, Internet: true},
			{Address: "b", Kind: "new", Target: "x", Fixed: "new"},
			{Address: "c", Kind: protocol.ServeNothing, Unused: true, Internet: true},
			{Address: "d", Kind: protocol.ServeText, Target: evil, Unused: true, OtherName: true, Fixed: protocol.ServeForeground},
		},
	})
	printable(t, text)
	for _, part := range []string{
		"changes nothing", "OPENS A PROXY", "THE WHOLE INTERNET", "new: x", "cannot be changed here", "on the internet at once",
		"nobody", "another name", "still runs", "Headscale", "no certificate",
	} {
		if !strings.Contains(text, part) {
			t.Errorf("%q is missing in:\n%s", part, text)
		}
	}
	if text := serveText(protocol.Serve{HTTPS: true, Funnel: protocol.ServeFunnel{Ports: []uint16{443, 8443}}}); !strings.Contains(text, "Nothing is shared") || !strings.Contains(text, "443, 8443") {
		t.Errorf("nothing is shared:\n%s", text)
	}
}

func TestServeCommands(t *testing.T) {
	ctl, url := layertest.Control(t)
	ctl.MagicDNSDomain = "test.ts.net"
	c := newCLI(t)
	for _, args := range [][]string{
		{"serve", "list"}, {"serve", "add", "one", "3000", "--yes"}, {"serve", "remove", "one", "80"}, {"serve", "funnel", "one", "443", "off"},
	} {
		c.fails(exitNotRunning, args, "TailSocks is off") // and does not start it
	}
	for _, args := range [][]string{
		{"serve"}, {"serve", "new"}, {"serve", "add"}, {"serve", "add", "one"}, {"serve", "add", "one", "3000", "--http", "x"},
		{"serve", "add", "one", "3000", "--http", "80", "--tcp", "81"}, {"serve", "remove", "one"}, {"serve", "remove", "one", "0"},
		{"serve", "remove", "one", "all"}, {"serve", "remove", "one", "all", "/a", "--yes"},
		{"serve", "funnel", "one", "443"}, {"serve", "funnel", "one", "443", "maybe"}, {"serve", "funnel", "one", "443", "on", "--yes=all"},
	} {
		c.fails(exitUsage, args)
	}

	id := c.add("one", url)
	c.fails(exitFailed, []string{"serve", "list", "one"}, "not known")
	key := filepath.Join(t.TempDir(), "key")
	if err := os.WriteFile(key, []byte("any"), 0o600); err != nil {
		t.Fatal(err)
	}
	c.ok([]string{"start", "one"})
	c.ok([]string{"login", "one", "--auth-key-file", key})
	c.ok([]string{"serve", "list"}, "Nothing is shared")

	// Without --yes it only says what would open.
	add := []string{"serve", "add", "one", "localhost:3000", "--http", "8123", "--path", "/app"}
	code, out, errOut := c.run("", add...)
	if code != exitUsage || !strings.Contains(out, ":8123/app -> http://localhost:3000") || !strings.Contains(errOut, "--yes is missing") {
		t.Errorf("without --yes: %d %q %q", code, out, errOut)
	}
	c.ok([]string{"serve", "list"}, "Nothing is shared")
	c.ok(append(add, "--yes"), "Done.")
	c.ok([]string{"serve", "list", "one"}, ":8123/app", "http://localhost:3000", "the network")
	c.ok([]string{"serve", "list", "--json"}, `"port": 8123`, `"path": "/app"`)
	c.fails(exitFailed, []string{"serve", "add", "one", c.account(id).SocksAddr, "--tcp", "8124", "--yes"}, "proxy of TailSocks")
	c.fails(exitFailed, []string{"serve", "funnel", "one", "8123", "on", "--yes=funnel"}, "HTTPS")
	c.fails(exitFailed, []string{"serve", "remove", "one", "8123", "/other"}, "no such entry")
	c.ok([]string{"serve", "remove", "one", "8123", "/app"}, "Ends:", "Done.")
	c.ok([]string{"serve", "list"}, "Nothing is shared")
}

// Only --yes=funnel is enough for the internet.
func TestServeFunnelNeedsItsOwnYes(t *testing.T) {
	plan := protocol.ServePlan{Risks: []string{protocol.ServeRiskInternet}}
	for yes, ok := range map[yesFlag]bool{"": false, yesNormal: false, yesFunnel: true} {
		err := confirmServe(plan, yes)
		var usage usageError
		if ok != (err == nil) || !ok && (!errors.As(err, &usage) || !strings.Contains(err.Error(), "--yes=funnel")) {
			t.Errorf("%q: %v", yes, err)
		}
	}
	plan.Risks = []string{protocol.ServeRiskTailnet}
	if confirmServe(plan, "") == nil || confirmServe(plan, yesNormal) != nil {
		t.Error("for the network --yes is needed, and enough")
	}
	if err := confirmServe(protocol.ServePlan{}, ""); err != nil {
		t.Errorf("nothing opens: %v", err)
	}
}
