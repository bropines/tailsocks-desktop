package server

import (
	"slices"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/supervisor"
)

// The reasons are in closedports.go of the supervisor.

func (s *Server) closedPorts() []account.ClosedPort {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.store.Closed()
}

// removed returns the accounts of closed that are not in the list any more.
func removed(closed []account.ClosedPort, accounts []account.Account) (ids []string) {
	for _, c := range closed {
		is := func(a account.Account) bool { return a.ID == c.Account }
		if !slices.ContainsFunc(accounts, is) && !slices.Contains(ids, c.Account) {
			ids = append(ids, c.Account)
		}
	}
	return ids
}

// finishRemovals is for the start of the layer.
func (s *Server) finishRemovals() {
	for _, id := range removed(s.closedPorts(), s.accounts()) {
		if err := s.cfg.FinishRemoval(id, false); err != nil {
			s.opt.Logf("the folder of the removed account %s is still there: %v", id, err)
		}
	}
}

// watchClosedPorts gives up the ports that nothing uses any more.
func (s *Server) watchClosedPorts() {
	looks := supervisor.ClosedLooks{}
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-time.After(supervisor.ClosedPortsEvery):
		}
		if closed := s.closedPorts(); len(closed) > 0 {
			s.giveUp(looks.Look(closed, s.accounts()))
		}
	}
}

// giveUp first deletes what the removed accounts of these ports have left. If
// that fails, the ports stay in the list, so that it is tried again.
func (s *Server) giveUp(free []int) {
	closed := s.closedPorts()
	for _, id := range removed(closed, s.accounts()) {
		var ports []int
		for _, c := range closed {
			if c.Account == id {
				ports = append(ports, c.Port)
			}
		}
		if slices.ContainsFunc(ports, func(p int) bool { return !slices.Contains(free, p) }) {
			continue // the last of its ports does it
		}
		if err := s.cfg.FinishRemoval(id, true); err != nil {
			s.opt.Logf("the folder of the removed account %s is still there: %v", id, err)
			free = slices.DeleteFunc(free, func(p int) bool { return slices.Contains(ports, p) })
		}
	}
	if len(free) == 0 {
		return
	}
	s.mu.Lock()
	err := s.store.GiveUp(free)
	s.mu.Unlock()
	if err != nil {
		s.opt.Logf("the ports %v stay closed to the tailnets: %v", free, err)
		return
	}
	s.opt.Logf("the ports %v are not kept closed to the tailnets any more: nothing has listened on them for a while", free)
	s.updateReach()
}
