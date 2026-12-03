package wfpblock

import (
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/hev"
	"golang.org/x/sys/windows"
	"tailscale.com/tsconst"
)

// What TunnelLUID passes to Windows parses there. Needs no rights.
func TestAdapterGUIDParsesOnWindows(t *testing.T) {
	for _, s := range []string{hev.WindowsGUID, tsconst.OwnWintunGUID} {
		id, err := AdapterGUID(s)
		if err != nil {
			t.Fatal(err)
		}
		g, err := windows.GUIDFromString(id)
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		if got := guidString(g); got != id {
			t.Errorf("%s came back as %s", id, got)
		}
	}
	if _, _, err := TunnelLUID(hev.WindowsGUID); err != nil {
		t.Errorf("TunnelLUID(%q): %v", hev.WindowsGUID, err)
	}
}
