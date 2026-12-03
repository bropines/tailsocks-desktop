package backup

import (
	"reflect"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/dnsbridge"
)

// The settings of the DNS bridge are for the whole app and are not in a file
// of accounts. Each of them is decided here, with its reason, so a new one
// cannot be forgotten: it goes into the list, or into Contents.
func TestDNSBridgeSettingsAreDecided(t *testing.T) {
	leftOut := map[string]string{
		"On":      "it needs a free port and an account of this computer, and a restored file must not open a server by itself",
		"Account": "an ID that exists only in this data folder; the accounts of a file get new ones",
		"Address": "an address other than 127.0.0.1 opens the bridge to a network, so only a user who sees this computer sets it",
		"Port":    "a port of this computer, as with PACPort and DrivePort",
	}
	for f := range reflect.TypeFor[dnsbridge.Settings]().Fields() {
		if leftOut[f.Name] == "" {
			t.Errorf("dnsbridge.Settings.%s is not decided: put it into a backup, or into this list with its reason", f.Name)
		}
		delete(leftOut, f.Name)
	}
	for name := range leftOut {
		t.Errorf("%s is left out, but is no longer a setting", name)
	}
	// Nothing of it can come in through a file, which refuses a field it does not know.
	for f := range reflect.TypeFor[Contents]().Fields() {
		if f.Name == "DNSBridge" {
			t.Error("Contents has the DNS bridge, so it needs its own checks and tests")
		}
	}
	for f := range reflect.TypeFor[Settings]().Fields() {
		switch f.Tag.Get("json") {
		case "dns_bridge", "dns_bridge_on", "dns_bridge_port", "dns_bridge_account", "dns_bridge_address":
			t.Errorf("%s is in a backup, but it is decided to be left out", f.Name)
		}
	}
}
