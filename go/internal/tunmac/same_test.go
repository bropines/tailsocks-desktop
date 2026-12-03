//go:build !windows

package tunmac

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// tailscaled looks for other clients itself, right before it changes
// anything (patch 83), with a copy of these files. They must not differ.
func TestClientCheckIsTheSame(t *testing.T) {
	for ours, theirs := range map[string]string{
		"clients.go":        "other_clients_macos.go",
		"clients_test.go":   "other_clients_macos_test.go",
		"clients_darwin.go": "other_clients_macos_darwin.go",
	} {
		want, err := os.ReadFile(ours)
		ok(t, err)
		text := strings.Replace(string(want), "package tunmac\n", "package main\n", 1)
		got, err := os.ReadFile(filepath.Join("..", "..", "..", "build", "ts-src", "cmd", "tailscaled", theirs))
		if err != nil {
			t.Fatalf("the Tailscale tree lacks the macOS part of patch 83, build it again: %v", err)
		}
		if strings.TrimRight(string(got), "\n") != strings.TrimRight(text, "\n") {
			t.Errorf("%s and the tree's %s differ: change both, and patches/desktop/83-other-clients.patch", ours, theirs)
		}
	}
}
