package trustednet

import (
	"context"
	"errors"
	"net/netip"
	"strings"
	"testing"
)

func TestReaders(t *testing.T) {
	for _, tt := range []struct {
		name, system string
		out          map[string]string
		want         string
	}{
		{"linux escaped SSID", "linux", map[string]string{"nmcli": " :other\n*:home\\:wifi\n"}, "ssid:home:wifi"},
		{"windows SSID not BSSID", "windows", map[string]string{"netsh": "    SSID : home\n    BSSID : 00:11:22:33:44:55\n"}, "ssid:home"},
		{"mac Wi-Fi", "darwin", map[string]string{"networksetup -listallhardwareports": "Hardware Port: Wi-Fi\nDevice: en0\n", "networksetup -getairportnetwork en0": "Current Wi-Fi Network: home\n"}, "ssid:home"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := Reader{System: tt.system, addresses: func() ([]netip.Prefix, error) { return nil, nil }}
			r.command = func(_ context.Context, name string, args ...string) ([]byte, error) {
				if s, ok := tt.out[name+" "+strings.Join(args, " ")]; ok {
					return []byte(s), nil
				}
				if s, ok := tt.out[name]; ok {
					return []byte(s), nil
				}
				return nil, errors.New("unexpected command")
			}
			n, err := r.Read(t.Context())
			if err != nil || n.Key != tt.want {
				t.Fatalf("got %+v, %v; want %s", n, err, tt.want)
			}
		})
	}
}

func TestUnknownAndFallback(t *testing.T) {
	r := Reader{System: "linux", command: func(context.Context, string, ...string) ([]byte, error) { return nil, errors.New("no permission") }}
	r.addresses = func() ([]netip.Prefix, error) { return []netip.Prefix{netip.MustParsePrefix("192.168.10.5/24")}, nil }
	n, err := r.Read(t.Context())
	if err != nil || n.Key != "network:192.168.10.0/24" || !strings.Contains(n.Problem, "no permission") {
		t.Fatalf("fallback: %+v, %v", n, err)
	}
	r.addresses = func() ([]netip.Prefix, error) {
		return []netip.Prefix{netip.MustParsePrefix("192.168.10.5/24"), netip.MustParsePrefix("10.1.0.5/24")}, nil
	}
	if n, err = r.Read(t.Context()); err == nil || n.Key != "" {
		t.Fatalf("ambiguous: %+v, %v", n, err)
	}
	r.addresses = func() ([]netip.Prefix, error) {
		return []netip.Prefix{netip.MustParsePrefix("192.168.10.5/24")}, nil
	}
	r.command = func(context.Context, string, ...string) ([]byte, error) { return []byte("*:one\n*:two\n"), nil }
	if n, err = r.Read(t.Context()); err == nil || n.Key != "" {
		t.Fatalf("multiple Wi-Fi: %+v, %v", n, err)
	}
}

func TestMacGatewayWhenWiFiUnavailable(t *testing.T) {
	r := Reader{System: "darwin", addresses: func() ([]netip.Prefix, error) { t.Fatal("unexpected interface fallback"); return nil, nil }}
	r.command = func(_ context.Context, name string, args ...string) ([]byte, error) {
		switch name {
		case "networksetup":
			return nil, errors.New("location unavailable")
		case "route":
			return []byte(" gateway: 192.168.1.1\n"), nil
		case "arp":
			if len(args) != 2 || args[1] != "192.168.1.1" {
				t.Fatalf("bad arp request: %v", args)
			}
			return []byte("? (192.168.1.1) at 00:11:22:33:44:55 on en0"), nil
		}
		return nil, errors.New("unexpected command")
	}
	n, err := r.Read(t.Context())
	if err != nil || n.Key != "gateway:00:11:22:33:44:55" || !strings.Contains(n.Problem, "location unavailable") {
		t.Fatalf("gateway: %+v, %v", n, err)
	}
}

func TestNetworkNamesKeepSpaces(t *testing.T) {
	for name, got := range map[string][]string{
		"nmcli": parseNMCLI("*: home \n"),
		"netsh": parseNetsh("    SSID :  home \r\n"),
		"mac":   {airportName("Current Wi-Fi Network:  home \n")},
	} {
		if len(got) != 1 || got[0] != " home " {
			t.Errorf("%s: %q", name, got)
		}
	}
}

func TestGatewayMACNormalizesShortOctets(t *testing.T) {
	for input, want := range map[string]string{
		"0:1:a:b:c:f":       "00:01:0a:0b:0c:0f",
		"00:11:22:33:44:55": "00:11:22:33:44:55",
		"+1:2:3:4:5:6":      "", "0:1:2:3:4:100": "", "(incomplete)": "",
	} {
		if got := gatewayMAC(input); got != want {
			t.Errorf("%q: %q, want %q", input, got, want)
		}
	}
}

func TestInterfaceNetworkIncludesPublicAddress(t *testing.T) {
	n := interfaceNetwork([]netip.Prefix{netip.MustParsePrefix("203.0.113.7/24")})
	if n.Key != "network:203.0.113.0/24" {
		t.Fatalf("public interface: %+v", n)
	}
}

func TestWiFiWithAnotherInterfaceIsUnknown(t *testing.T) {
	r := Reader{System: "linux", command: func(context.Context, string, ...string) ([]byte, error) { return []byte("*:home\n"), nil }}
	r.addresses = func() ([]netip.Prefix, error) {
		return []netip.Prefix{netip.MustParsePrefix("192.168.1.5/24"), netip.MustParsePrefix("10.0.0.5/24")}, nil
	}
	if n, err := r.Read(t.Context()); err == nil || n.Key != "" {
		t.Fatalf("ambiguous: %+v, %v", n, err)
	}
}
