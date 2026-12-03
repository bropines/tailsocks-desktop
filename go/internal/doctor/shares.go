package doctor

import (
	"context"
	"strconv"
	"sync"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// shares is about the accounts that should share folders now. It names no
// folder: the page for them does.
func shares(ctx context.Context, accounts []Account) (all []protocol.Check) {
	results := make([][]protocol.Check, len(accounts))
	var wg sync.WaitGroup
	for n, a := range accounts {
		// A file that cannot be read is a problem too, see Sharing.Problem.
		wanted := a.Sharing != nil && (a.Sharing.On || a.Sharing.Problem != "")
		if !wanted || a.Process != protocol.ProcessRunning || a.Shares == nil {
			continue
		}
		wg.Go(func() {
			results[n] = sharesOf(a.Shares(ctx))
			for i := range results[n] {
				results[n][i].Account = a.ID
			}
		})
	}
	wg.Wait()
	for _, r := range results {
		all = append(all, r...)
	}
	return all
}

func sharesOf(v protocol.DriveShares) (all []protocol.Check) {
	add := func(code string, a args) { all = append(all, found("shares", code, a)) }
	if v.Problem == protocol.DriveNotConnected {
		return nil // and then nobody would get to them
	}
	if v.Problem != "" {
		add("share-problem", args{"reason": v.Reason})
		return all
	}
	states := map[string]int{}
	for _, s := range v.Shares {
		state := s.State
		switch state {
		case protocol.DriveShareDenied, protocol.DriveShareOurs, protocol.DriveShareSilent:
			state = protocol.DriveShareGone // the advice is the same
		}
		states[state]++
	}
	count := func(state string) args { return args{"count": strconv.Itoa(states[state])} }
	if states[protocol.DriveShareGone] > 0 {
		add("share-folder", count(protocol.DriveShareGone))
	}
	if states[protocol.DriveShareNew] > 0 {
		add("share-new", count(protocol.DriveShareNew))
	}
	if states[protocol.DriveShareServed] > 0 {
		if v.ShieldsUp {
			add("share-shields", nil)
		} else {
			add("share-ok", count(protocol.DriveShareServed))
		}
	}
	return all
}
