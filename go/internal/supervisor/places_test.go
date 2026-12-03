package supervisor

import (
	"errors"
	"fmt"
	"net/netip"
	"reflect"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg"
	"tailscale.com/types/key"
	"tailscale.com/types/views"
)

func allowedIPs(t *testing.T, texts ...string) *views.Slice[netip.Prefix] {
	t.Helper()
	var all []netip.Prefix
	for _, text := range texts {
		all = append(all, netip.MustParsePrefix(text))
	}
	s := views.SliceOf(all)
	return &s
}

func TestPlaces(t *testing.T) {
	own := []netip.Addr{netip.MustParseAddr("100.64.0.2"), netip.MustParseAddr("fd7a:115c:a1e0::2")}
	st := &ipnstate.Status{Peer: map[key.NodePublic]*ipnstate.PeerStatus{
		key.NewNode().Public(): {ID: "router", TailscaleIPs: own, AllowedIPs: allowedIPs(t,
			"100.64.0.2/32", "fd7a:115c:a1e0::2/128", "192.168.1.0/24", "10.0.0.5/8", "192.168.1.0/24")},
		key.NewNode().Public(): {ID: "exit", TailscaleIPs: own, AllowedIPs: allowedIPs(t,
			"100.64.0.2/32", "0.0.0.0/0", "::/0")},
		key.NewNode().Public(): {ID: "plain", TailscaleIPs: own, AllowedIPs: allowedIPs(t, "100.64.0.2/32")},
		key.NewNode().Public(): {ID: "none"},
		key.NewNode().Public(): {ID: "", AllowedIPs: allowedIPs(t, "192.168.9.0/24")},
		key.NewNode().Public(): {ID: "berlin", Location: &tailcfg.Location{
			Country: "Germany", CountryCode: "DE", City: "Berlin", CityCode: "BER", Latitude: 52.52, Longitude: 13.4, Priority: 100}},
		key.NewNode().Public(): {ID: "nowhere", Location: &tailcfg.Location{City: "Null\nIsland", Latitude: 0, Longitude: 0}},
		key.NewNode().Public(): {ID: "off-earth", Location: &tailcfg.Location{City: "Mars", Latitude: 95, Longitude: 200}},
		key.NewNode().Public(): {ID: "empty", Location: &tailcfg.Location{Priority: 5}},
		key.NewNode().Public(): {ID: "long", Location: &tailcfg.Location{City: strings.Repeat("é", 500), Latitude: 1, Longitude: 1}},
	}}
	got := places(st)
	byID := map[string]protocol.DevicePlace{}
	for _, d := range got.Devices {
		byID[d.ID] = d
	}
	if len(byID) != len(got.Devices) {
		t.Fatalf("a device is there twice: %+v", got.Devices)
	}
	for id, want := range map[string]protocol.DevicePlace{
		"router": {ID: "router", Routes: []string{"10.0.0.0/8", "192.168.1.0/24"}},
		"berlin": {ID: "berlin", Location: &protocol.Location{
			Country: "Germany", CountryCode: "DE", City: "Berlin", CityCode: "BER", Lat: 52.52, Lon: 13.4, Priority: 100,
		}},
		"nowhere":   {ID: "nowhere", Location: &protocol.Location{City: "Null Island"}},
		"off-earth": {ID: "off-earth", Location: &protocol.Location{City: "Mars"}},
	} {
		if !reflect.DeepEqual(byID[id], want) {
			t.Errorf("%s: got %+v %+v, want %+v %+v", id, byID[id], byID[id].Location, want, want.Location)
		}
	}
	for _, id := range []string{"exit", "plain", "none", "", "empty"} {
		if d, ok := byID[id]; ok {
			t.Errorf("%q says nothing, but is there: %+v", id, d)
		}
	}
	if l := byID["long"].Location; l == nil || len([]rune(l.City)) != protocol.MaxPlaceText {
		t.Errorf("a long city is cut: %+v", l)
	}
	for i := 1; i < len(got.Devices); i++ {
		if got.Devices[i-1].ID >= got.Devices[i].ID {
			t.Errorf("not sorted: %s %s", got.Devices[i-1].ID, got.Devices[i].ID)
		}
	}
}

func TestPlacesCutTheRoutes(t *testing.T) {
	var routes []string
	for n := range protocol.MaxPlaceRoutes + 7 {
		routes = append(routes, fmt.Sprintf("10.%d.0.0/16", n))
	}
	got, more := subnets(&ipnstate.PeerStatus{AllowedIPs: allowedIPs(t, routes...)})
	if len(got) != protocol.MaxPlaceRoutes || more != 7 || got[0] != "10.0.0.0/16" {
		t.Errorf("%d routes, %d more", len(got), more)
	}
}

func TestPlacesNeedAConnection(t *testing.T) {
	f := newFakeAPI(t)
	f.status.Peer = map[key.NodePublic]*ipnstate.PeerStatus{
		key.NewNode().Public(): {ID: "berlin", Location: &tailcfg.Location{City: "Berlin", Latitude: 52.5, Longitude: 13.4}},
	}
	got, err := f.i.Places(t.Context())
	if err != nil || len(got.Devices) != 1 {
		t.Fatalf("got %+v, %v", got, err)
	}
	f.mu.Lock()
	f.status.BackendState = "Stopped"
	f.mu.Unlock()
	if _, err := f.i.Places(t.Context()); !errors.Is(err, ErrState) {
		t.Errorf("without a connection: %v", err)
	}
}
