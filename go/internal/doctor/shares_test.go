package doctor

import (
	"context"
	"slices"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func TestShares(t *testing.T) {
	list := func(states ...string) (v protocol.DriveShares) {
		for _, state := range states {
			v.Shares = append(v.Shares, protocol.DriveShare{State: state})
		}
		return v
	}
	served, gone, denied := protocol.DriveShareServed, protocol.DriveShareGone, protocol.DriveShareDenied
	shields := list(served)
	shields.ShieldsUp = true
	blocked := list(served, gone)
	blocked.Problem, blocked.Reason = protocol.DriveShareNotAllowed, "the reason"
	disconnected := list(served)
	disconnected.Problem, disconnected.Reason = protocol.DriveNotConnected, "the reason"
	on := &protocol.Sharing{On: true}
	for _, tt := range []struct {
		what    string
		sharing *protocol.Sharing
		process string
		shares  protocol.DriveShares
		want    []string // codes with their number or reason
	}{
		{"good", on, protocol.ProcessRunning, list(served, served), []string{"share-ok 2"}},
		{"all kinds", on, protocol.ProcessRunning, list(served, gone, denied, protocol.DriveShareOurs, protocol.DriveShareNew, protocol.DriveShareOff),
			[]string{"share-folder 3", "share-new 1", "share-ok 1"}},
		{"shields", on, protocol.ProcessRunning, shields, []string{"share-shields "}},
		{"a problem", on, protocol.ProcessRunning, blocked, []string{"share-problem the reason"}},
		{"no answer", on, protocol.ProcessRunning, list(protocol.DriveShareSilent), []string{"share-folder 1"}},
		{"a damaged file", &protocol.Sharing{Problem: protocol.DriveShareConsent}, protocol.ProcessRunning, blocked, []string{"share-problem the reason"}},
		{"disconnected", on, protocol.ProcessRunning, disconnected, nil},
		{"off", &protocol.Sharing{}, protocol.ProcessRunning, list(served), nil},
		{"stopped", on, protocol.ProcessStopped, list(served), nil},
		{"an older layer", nil, protocol.ProcessRunning, list(served), nil},
	} {
		a := Account{
			Account: protocol.Account{ID: "a1", Process: tt.process, Sharing: tt.sharing},
			Shares:  func(context.Context) protocol.DriveShares { return tt.shares },
		}
		var got []string
		for _, c := range shares(t.Context(), []Account{a}) {
			if c.Account != "a1" || c.Name != "shares" || c.Text == "" {
				t.Errorf("%s: %+v", tt.what, c)
			}
			got = append(got, c.Code+" "+c.Args["count"]+c.Args["reason"])
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("%s: got %q, want %q", tt.what, got, tt.want)
		}
	}
}
