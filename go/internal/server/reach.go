package server

import (
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
)

// stopAgain is how often a stop is recorded again that could not be.
const stopAgain = 10 * time.Second

// mayBeOpen is the supervisor's OnMayBeOpen.
func (s *Server) mayBeOpen(id string) {
	i, err := s.instance(id)
	if err != nil {
		return // it was just removed
	}
	save := func(why, code string) error {
		return s.record(id, func() error { return s.store.StopForReach(id, why, code) })()
	}
	for again := i.StopIfStillOpen(save); again; again = i.KeepReachStop(save) {
		select {
		case <-s.ctx.Done():
			return
		case <-time.After(stopAgain):
		}
	}
}

func (s *Server) accounts() []account.Account {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.store.List()
}

// updateReach brings the policies up to date early. After an error nothing is
// open that must be closed: the start of an account does the same again and
// shows the reason, and the daemons that run keep their last policy. Never
// call it with s.mu.
func (s *Server) updateReach() {
	if err := s.cfg.UpdateReach(); err != nil {
		s.opt.Logf("%v", err)
	}
}
