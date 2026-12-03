package doctor

import (
	"slices"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func TestLAN(t *testing.T) {
	at := func(address, state, why, reason string) protocol.LANState {
		return protocol.LANState{LANAddress: protocol.LANAddress{Interface: "en0", Address: address}, State: state, Why: why, Reason: reason}
	}
	account := func(process string, l *protocol.LAN) []Account {
		return []Account{{Account: protocol.Account{ID: "a1", Process: process, LAN: l}}}
	}
	all := &protocol.LAN{Problem: "the problem", Addresses: []protocol.LANState{
		at("192.168.1.5", protocol.LANOpen, "", ""),
		at("192.168.1.6", protocol.LANClosed, protocol.LANWhyPort, "port 1080 is in use"),
		at("192.168.1.7", protocol.LANClosed, protocol.LANWhyRestarted, ""),
		at("192.168.1.8", "something new", "", ""),
	}}
	var codes, texts []string
	for _, c := range lan(account(protocol.ProcessRunning, all)) {
		if c.Account != "a1" || c.Name != "lan" {
			t.Errorf("%+v", c)
		}
		codes, texts = append(codes, c.Code), append(texts, c.Text)
	}
	if want := []string{"lan-problem", "lan-closed", "lan-closed", "lan-unknown", "lan-open"}; !slices.Equal(codes, want) {
		t.Errorf("got %q, want %q", codes, want)
	}
	text := strings.Join(texts, "\n")
	for _, part := range []string{"the problem", "192.168.1.6 (en0)", "port 1080 is in use", "restarted", "192.168.1.8 (en0)", "192.168.1.5 (en0)"} {
		if !strings.Contains(text, part) {
			t.Errorf("%q is not in:\n%s", part, text)
		}
	}
	for _, none := range [][]Account{account(protocol.ProcessRunning, nil), account(protocol.ProcessStopped, all)} {
		if got := lan(none); len(got) > 0 {
			t.Errorf("%+v", got)
		}
	}
}
