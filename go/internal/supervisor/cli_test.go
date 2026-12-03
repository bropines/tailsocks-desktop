package supervisor

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func TestCLI(t *testing.T) {
	dir := t.TempDir()
	tailscaled, program := filepath.Join(dir, "tailscaled"), filepath.Join(dir, "tailscale")
	check := func(what, goos string, want protocol.CLI) {
		t.Helper()
		if got, err := cliOf(goos, tailscaled, filepath.Join(dir, "a.sock")); got != want || err != nil {
			t.Errorf("%s: %+v, %v, want %+v", what, got, err, want)
		}
	}
	missing := protocol.CLI{Problem: protocol.CLIMissing}
	check("nothing there", "linux", missing)
	if err := os.WriteFile(program, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	check("not a program", "darwin", missing)
	check("another user could make the pipe", "windows", protocol.CLI{Problem: protocol.CLIWindows})
	if runtime.GOOS == "windows" {
		return // a file has no such mode
	}
	if err := os.Chmod(program, 0o700); err != nil {
		t.Fatal(err)
	}
	found := protocol.CLI{Program: program, Socket: filepath.Join(dir, "a.sock")}
	check("a program", "linux", found)
	check("a program", "darwin", found)
	check("another user could make the pipe", "windows", protocol.CLI{Problem: protocol.CLIWindows})
}

// It is the same socket that tailscaled is started with.
func TestCLIOfAnAccount(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("there is none")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "tailscale"), nil, 0o700); err != nil {
		t.Fatal(err)
	}
	cfg := &Config{
		Root: t.TempDir(), Tailscaled: filepath.Join(dir, "tailscaled"), Logf: t.Logf, OnChange: func() {},
		Downloads: func() (string, error) { return t.TempDir(), nil },
	}
	i, err := New(cfg, account.Account{ID: "0123456789ab"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(i.drop.Close)
	t.Cleanup(func() { os.RemoveAll(filepath.Dir(i.socket)) })
	if got, err := i.CLI(); err != nil || got.Socket != i.socket || got.Program != filepath.Join(dir, "tailscale") {
		t.Errorf("%+v, %v, the socket is %s", got, err, i.socket)
	}
	// Then somebody else could listen there.
	if err := os.Chmod(filepath.Dir(i.socket), 0o755); err != nil {
		t.Fatal(err)
	}
	if got, err := i.CLI(); err == nil {
		t.Errorf("in a folder that others can read: %+v", got)
	}
}
