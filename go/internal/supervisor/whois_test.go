package supervisor

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/client/tailscale/apitype"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg"
	"tailscale.com/types/key"
	"tailscale.com/types/views"
)

func TestWebServices(t *testing.T) {
	service := func(proto tailcfg.ServiceProto, port uint16, name string) tailcfg.Service {
		return tailcfg.Service{Proto: proto, Port: port, Description: name}
	}
	got := webServices([]tailcfg.Service{
		service(tailcfg.TCP, 8443, "b"),
		service("peerapi4", 41000, ""),
		service(tailcfg.TCP, 41000, "tailscaled"), // the same port again
		service(tailcfg.TCP, 80, "nginx\x1b"),
		service(tailcfg.TCP, 80, "again"),
		service(tailcfg.TCP, 22, "sshd"),
		service(tailcfg.TCP, 0, ""),
		service(tailcfg.UDP, 3000, "udp"),
		service("something-new", 3001, ""),
	})
	if want := []protocol.Service{{Port: 80, Name: `nginx\x1b`}, {Port: 8443, Name: "b"}}; !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if notWeb[0] != 21 || len(notWeb) != 21 {
		t.Errorf("the list of ports was changed: %v", notWeb)
	}
}

func TestListTexts(t *testing.T) {
	if got := listTexts([]string(nil)); got != nil {
		t.Errorf("of nothing: %q", got)
	}
	long := make([]string, listMost+7)
	got := listTexts(long)
	if len(got) != listMost+1 || got[listMost] != "… +7" {
		t.Errorf("%d texts, the last is %q", len(got), got[len(got)-1])
	}
	if got := listTexts(long[:listMost]); len(got) != listMost || got[listMost-1] != "" {
		t.Errorf("as many as possible: %q", got)
	}
	if got := listTexts([]string{strings.Repeat("a", 1000) + "\n"}); len([]rune(got[0])) != webMaxText+1 {
		t.Errorf("a long text has %d characters", len([]rune(got[0])))
	}
}

func TestDeviceMore(t *testing.T) {
	prefix, ip := netip.MustParsePrefix, netip.MustParseAddr
	allowed := views.SliceOf([]netip.Prefix{
		prefix("100.64.0.2/32"), prefix("0.0.0.0/0"), prefix("::/0"),
		prefix("192.0.2.0/24"), prefix("100.100.1.1/32"), // of a service
	})
	p := &ipnstate.PeerStatus{
		PublicKey: key.NewNode().Public(), TailscaleIPs: []netip.Addr{ip("100.64.0.2")}, AllowedIPs: &allowed,
		Relay: "fra", PeerAPIURL: []string{"http://100.64.0.2:1"}, SSH_HostKeys: []string{"ssh-ed25519 AAAA"},
		CapMap: tailcfg.NodeCapMap{"b": nil, "a": {"1"}}, LastWrite: time.Unix(5, 0),
	}
	who := &apitype.WhoIsResponse{
		Node:        &tailcfg.Node{},
		UserProfile: &tailcfg.UserProfile{LoginName: "bob@example.com"},
		CapMap:      tailcfg.PeerCapMap{"example.com/cap/x": nil},
	}
	var d protocol.Device
	deviceMore(&d, p, who)
	if !slices.Equal(d.Routes, []string{"192.0.2.0/24", "100.100.1.1/32"}) {
		t.Errorf("the networks are %q", d.Routes)
	}
	if !slices.Equal(d.Capabilities, []string{"a", "b"}) || !slices.Equal(d.Grants, []string{"example.com/cap/x"}) {
		t.Errorf("capabilities %q, grants %q", d.Capabilities, d.Grants)
	}
	if d.User != "bob@example.com" || d.Relay != "fra" || !d.SSH || d.NodeKey != p.PublicKey.String() || len(d.PeerAPI) != 1 {
		t.Errorf("the device is %+v", d)
	}
	if d.Created != 0 || d.LastHandshake != 0 || d.LastWrite != 5 {
		t.Errorf("unknown times are 0: %+v", d)
	}
	who.Node.Tags, d = []string{"tag:a"}, protocol.Device{}
	deviceMore(&d, &ipnstate.PeerStatus{}, who)
	if d.User != "" || d.SSH || d.NodeKey != "" {
		t.Errorf("a device with tags and nothing else is %+v", d)
	}
}

func TestWhoIs(t *testing.T) {
	f := newFakeAPI(t)
	var asked []string
	f.answerWith(t, map[string]http.HandlerFunc{"whois": func(w http.ResponseWriter, r *http.Request) {
		addr := r.FormValue("addr")
		asked = append(asked, addr)
		switch addr {
		case "127.0.0.1:5":
			json.NewEncoder(w).Encode(apitype.WhoIsResponse{
				Node: &tailcfg.Node{
					StableID: "nPhone", Name: "phone\u202e.example.ts.net.",
					Addresses: []netip.Prefix{netip.MustParsePrefix("100.64.0.4/32")},
				},
				UserProfile: &tailcfg.UserProfile{LoginName: "bob@example.com"},
				CapMap:      tailcfg.PeerCapMap{"b": nil, "a": nil},
			})
		case "192.0.2.1":
			http.Error(w, "no match for IP:port", http.StatusNotFound)
		default:
			http.Error(w, "the reason", http.StatusInternalServerError)
		}
	}})
	w, err := f.i.WhoIs(t.Context(), "127.0.0.1:5")
	if err != nil || !w.Found || w.Node != "nPhone" || w.Name != `phone\u202e.example.ts.net` || w.User != "bob@example.com" {
		t.Errorf("%+v, %v", w, err)
	}
	if !slices.Equal(w.IPs, []string{"100.64.0.4"}) || !slices.Equal(w.Grants, []string{"a", "b"}) {
		t.Errorf("addresses %q, grants %q", w.IPs, w.Grants)
	}
	if w, err := f.i.WhoIs(t.Context(), "192.0.2.1"); err != nil || w.Found {
		t.Errorf("nobody: %+v, %v", w, err)
	}
	// Another error does not mean that there is nobody.
	if _, err := f.i.WhoIs(t.Context(), "192.0.2.2"); err == nil || !strings.Contains(err.Error(), "the reason") {
		t.Errorf("an error: %v", err)
	}
	f.status.BackendState = "Stopped"
	if _, err := f.i.WhoIs(t.Context(), "192.0.2.3"); !errors.Is(err, ErrState) {
		t.Errorf("without a connection: %v", err)
	}
	if want := []string{"127.0.0.1:5", "192.0.2.1", "192.0.2.2"}; !slices.Equal(asked, want) {
		t.Errorf("asked %q, want %q", asked, want)
	}
}
