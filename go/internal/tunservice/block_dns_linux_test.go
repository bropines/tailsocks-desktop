package tunservice

import (
	"bytes"
	"slices"
	"testing"

	"github.com/google/nftables/expr"
)

// what names a rule by its parts, enough to tell them apart here.
func what(rule []expr.Any) (verdict expr.VerdictKind, port []byte, mark, oif bool) {
	for _, e := range rule {
		switch e := e.(type) {
		case *expr.Verdict:
			verdict = e.Kind
		case *expr.Meta:
			mark = mark || e.Key == expr.MetaKeyMARK
			oif = oif || e.Key == expr.MetaKeyOIFNAME
		case *expr.Payload:
			if e.Base == expr.PayloadBaseTransportHeader && e.Offset == 2 && e.Len == 2 {
				port = []byte{} // the next comparison has it
			}
		case *expr.Cmp:
			if port != nil && len(port) == 0 && len(e.Data) == 2 {
				port = e.Data
			}
		}
	}
	return verdict, port, mark, oif
}

// The real system names its limits, so they are in the status.
func TestLinuxBlockLimits(t *testing.T) {
	limited, is := NewSystem("", "").(Limited)
	if !is {
		t.Fatal("the status would name no limits")
	}
	limits := limited.BlockLimits()
	for _, code := range []string{"boot_needs_unit", "gap_after_removal", "root_with_our_mark", "bridged_frames", "raw_frames", "control_by_name"} {
		if !slices.Contains(limits, code) {
			t.Errorf("%s is missing: %q", code, limits)
		}
	}
}

// DNS that does not go into the tunnel is dropped before the rule that lets
// tailscaled's own sockets out, and before the local network: tailscaled's
// resolver answers other programs, and it must not ask for them directly.
func TestNoDNSPastTheTunnel(t *testing.T) {
	for _, lan := range []bool{false, true} {
		rules := blockRules(lan)
		var dropped [][]byte
		tunnel, marked := -1, -1
		for i, r := range rules {
			verdict, port, mark, oif := what(r)
			switch {
			case oif && verdict == expr.VerdictAccept:
				tunnel = i // the last of them: lo, then the tunnel
			case mark && verdict == expr.VerdictAccept:
				marked = i
			case port != nil && verdict == expr.VerdictDrop:
				if marked >= 0 || tunnel != 1 {
					t.Errorf("lan %v: rule %d drops DNS after tailscaled's rule, or before the tunnel's", lan, i)
				}
				dropped = append(dropped, port)
			case verdict == expr.VerdictAccept && marked < 0:
				t.Errorf("lan %v: rule %d lets something out before tailscaled's rule and is not lo or the tunnel", lan, i)
			}
		}
		// UDP and TCP, ports 53 and 853.
		want := [][]byte{{0, 53}, {3, 85}, {0, 53}, {3, 85}}
		if marked < 0 || len(dropped) != len(want) {
			t.Fatalf("lan %v: tailscaled's rule is number %d, DNS is dropped by %d rules", lan, marked, len(dropped))
		}
		for i := range want {
			if !bytes.Equal(dropped[i], want[i]) {
				t.Errorf("lan %v: DNS rule %d is for port %v, want %v", lan, i, dropped[i], want[i])
			}
		}
		// The last rule drops the rest.
		if verdict, _, _, _ := what(rules[len(rules)-1]); verdict != expr.VerdictDrop {
			t.Errorf("lan %v: the last rule does not drop", lan)
		}
	}
}
