//go:build !windows

package tunservice

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/hev"
)

func TestHevScope(t *testing.T) {
	if hevScope("") != nil {
		t.Error("a wrap without systemd-run")
	}
	got := hevScope("/usr/bin/systemd-run")
	if got[0] != "/usr/bin/systemd-run" || !slices.Contains(got, "--scope") || !slices.Contains(got, "--collect") || got[len(got)-1] != "--" {
		t.Errorf("%q", got)
	}
}

func hevBaseIn(t *testing.T, program string, wrap ...string) *HevBase {
	dir := t.TempDir()
	prog := filepath.Join(dir, "hev")
	ok(t, os.WriteFile(prog, []byte("#!/bin/sh\n"+program+"\n"), 0o700))
	b := &HevBase{Program: prog, Dir: dir, Tun: "tun0", Wrap: wrap}
	b.Execd = func(int) (bool, error) {
		// The fake hev writes a mark once it runs.
		_, err := os.Stat(filepath.Join(dir, "running"))
		return err == nil, nil
	}
	return b
}

// A wrapper that fails before it starts hev: Start returns its words, and
// no hev runs.
func TestHevStartWrapFails(t *testing.T) {
	b := hevBaseIn(t, "touch running; exec sleep 30", "/bin/sh", "-c", "echo 'Failed to start transient scope unit: Access denied' >&2; exit 1")
	_, err := b.Start(b.Config(hev.Config{Port: 1080}))
	if err == nil || !strings.Contains(err.Error(), "Access denied") || !strings.Contains(err.Error(), "ended before it started hev") {
		t.Fatalf("start: %v", err)
	}
	if _, err := os.Stat(filepath.Join(b.Dir, "running")); err == nil {
		t.Error("hev ran")
	}
}

// A wrapper that execs hev: the process is hev's, and what hev prints is
// kept for the error when it ends.
func TestHevStartWrapped(t *testing.T) {
	b := hevBaseIn(t, `touch "$(dirname "$1")/running"; echo "hev: tunnel busy" >&2; exec sleep 30`, "/bin/sh", "-c", `exec "$@"`, "sh")
	p, err := b.Start(b.Config(hev.Config{Port: 1080}))
	ok(t, err)
	t.Cleanup(func() { b.Stop(p) })
	if alive, err := b.Alive(p); err != nil || !alive {
		t.Fatalf("alive %v %v", alive, err)
	}
	end := time.Now().Add(5 * time.Second)
	for !strings.Contains(b.Said(), "tunnel busy") && time.Now().Before(end) {
		time.Sleep(20 * time.Millisecond)
	}
	if said := b.Said(); said != "hev: tunnel busy" {
		t.Errorf("said %q", said)
	}
	ok(t, b.Stop(p))
	if alive, _ := b.Alive(p); alive {
		t.Error("still alive")
	}
}
