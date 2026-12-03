package supervisor

import (
	"bytes"
	"cmp"
	"context"
	"io"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/health"
	"tailscale.com/ipn"
	"tailscale.com/tsconst"
)

// tailscaled has no state "no control server". These are its signs:
//   - the warning login-state has the error of the last login or, after a
//     start, of the check that the key is still good. It comes at once. Its
//     text says "You are logged out", also if the node has its key;
//   - not-in-map-poll: the connection of a working node broke. tailscaled
//     shows it after 8 minutes, the longest planned outage of the control
//     server, but it says since when;
//   - mapresponse-timeout: the connection hangs, after 2 minutes;
//   - network-status: this computer has no network;
//   - NoState or Starting without a network map, or NeedsLogin after a login
//     was started, if nothing follows. There is no warning when the first
//     request hangs.
//
// ErrMessage is only what the control server itself has answered, such as a
// bad auth key. So it is reached, and Account.Problem has the answer.
const (
	// tailscaled needs some seconds at each start, and after a short loss.
	controlGrace = 10 * time.Second
	// Without an error it may just be slow.
	noMapGrace = 20 * time.Second
	// For so long after the start a node with a key needs no login. It is the
	// same on Android.
	loginGrace = 10 * time.Second
)

type controlSign struct {
	since time.Time // zero if it is not there
	text  string
}

type controlSigns struct {
	wantRunning bool
	loggedOut   bool // by the user, or a login never finished
	state       ipn.State
	answer      string // the last ErrMessage

	network, login, poll, timeout controlSign

	waiting    time.Time // the start of NoState or Starting, or zero
	loginBegan time.Time // of a login that has had no answer, or zero
}

// problem decides from the signs. haveMap says that tailscaled has a network
// map, and link that it waits for a login in the browser. If wait is not zero,
// the answer may change after that time without a new sign.
func (s *controlSigns) problem(now time.Time, haveMap, link bool) (_ *protocol.ControlProblem, wait time.Duration) {
	switch {
	case !s.wantRunning, link, s.state == ipn.NeedsMachineAuth:
		return nil, 0
	case s.answer != "" && strings.Contains(s.login.text, s.answer):
		return nil, 0 // the server has answered
	}
	waiting := s.waiting
	if s.state == ipn.NeedsLogin {
		waiting = s.loginBegan
	}
	if haveMap {
		waiting = time.Time{}
	}
	for _, sign := range []struct {
		controlSign
		grace time.Duration
	}{
		{s.network, controlGrace}, {s.login, controlGrace}, {s.poll, controlGrace}, {s.timeout, controlGrace},
		{controlSign{since: waiting}, noMapGrace},
	} {
		if sign.since.IsZero() {
			continue
		}
		left := sign.grace - now.Sub(sign.since)
		if left <= 0 {
			return &protocol.ControlProblem{Reason: sign.text, Since: sign.since.Unix()}, 0
		}
		if wait == 0 || left < wait {
			wait = left
		}
	}
	return nil, wait
}

// controlWatch collects the signs of one follow.
type controlWatch struct {
	began time.Time
	wake  chan struct{}

	mu   sync.Mutex
	s    controlSigns
	held bool // NeedsLogin came too early to be believed
}

func newControlWatch() *controlWatch {
	return &controlWatch{began: time.Now(), wake: make(chan struct{}, 1)}
}

// note takes the signs from n. It returns n, but without a NeedsLogin that is
// too early. If that stays, or gets a link, it is shown after all.
func (w *controlWatch) note(n ipn.Notify, now time.Time) ipn.Notify {
	w.mu.Lock()
	defer w.mu.Unlock()
	s := &w.s
	if n.Prefs != nil && n.Prefs.Valid() {
		s.wantRunning, s.loggedOut = n.Prefs.WantRunning(), n.Prefs.LoggedOut()
	}
	if n.ErrMessage != nil {
		s.answer = *n.ErrMessage
	}
	if n.ErrMessage != nil || n.BrowseToURL != nil || n.LoginFinished != nil {
		s.loginBegan = time.Time{}
	}
	if n.Health != nil {
		sign := func(code health.WarnableCode, text func(health.UnhealthyState) string) controlSign {
			u, ok := n.Health.Warnings[code]
			if !ok {
				return controlSign{}
			}
			out := controlSign{since: now, text: text(u)}
			if u.BrokenSince != nil {
				out.since = *u.BrokenSince
			}
			return out
		}
		nothing := func(health.UnhealthyState) string { return "" }
		s.network = sign(tsconst.HealthWarnableNetworkStatus, func(u health.UnhealthyState) string { return u.Text })
		s.login = sign(tsconst.HealthWarnableLoginState, func(u health.UnhealthyState) string { return u.Args[health.ArgError] })
		s.poll = sign(tsconst.HealthWarnableNotInMapPoll, nothing)
		s.timeout = sign(tsconst.HealthWarnableMapResponseTimeout, func(u health.UnhealthyState) string { return u.Text })
	}
	if n.State != nil {
		switch *n.State {
		case ipn.NoState, ipn.Starting:
			if s.waiting.IsZero() {
				s.waiting = now
			}
		default:
			s.waiting = time.Time{}
		}
		w.held = *n.State == ipn.NeedsLogin && !s.loggedOut && s.state != ipn.NeedsLogin && now.Sub(w.began) < loginGrace
		s.state = *n.State
	}
	if w.held && n.BrowseToURL != nil {
		w.held = false
		state := ipn.NeedsLogin
		n.State = &state
	}
	if w.held {
		n.State = nil
	}
	return n
}

// loginStarts notes a login that the user wants. Call it before tailscaled
// begins, so that a quick answer comes after it, and call cancel if
// tailscaled does not begin.
func (i *Instance) loginStarts() (cancel func()) {
	i.mu.Lock()
	w := i.control
	i.mu.Unlock()
	if w == nil {
		return func() {}
	}
	set := func(at time.Time) {
		w.mu.Lock()
		w.s.loginBegan = at
		w.mu.Unlock()
		w.changed()
	}
	set(time.Now())
	return func() { set(time.Time{}) }
}

// changed makes controlLoop look again, after the view has the changes.
func (w *controlWatch) changed() {
	select {
	case w.wake <- struct{}{}:
	default: // it will look anyway
	}
}

// controlLoop keeps Account.ControlProblem. It sleeps until there is a new
// sign or an answer changes with time.
func (i *Instance) controlLoop(ctx context.Context, w *controlWatch) {
	i.mu.Lock()
	i.control = w
	i.mu.Unlock()
	for {
		now := time.Now()
		i.mu.Lock()
		w.mu.Lock()
		p, wait := w.s.problem(now, i.view.Self != nil, i.view.LoginURL != "")
		changed := false
		if w.held {
			if left := loginGrace - now.Sub(w.began); left > 0 {
				wait = min(cmp.Or(wait, left), left)
			} else {
				w.held, changed = false, true
				i.view.State = ipn.NeedsLogin.String()
			}
		}
		w.mu.Unlock()
		old := i.view.ControlProblem
		local := isLocal(i.acc.ControlURL) || i.proxy != nil && isLocal(*i.proxy)
		i.mu.Unlock()

		if p != nil && p.Reason == "" {
			// The log has the reason. Without a new sign it stays the same.
			if old != nil && old.Since == p.Since {
				p.Reason = old.Reason
			} else {
				p.Reason = i.lastControlError(time.Unix(p.Since, 0))
			}
		}
		if p != nil {
			p.Reason = controlReason(p.Reason, local)
		}
		i.mu.Lock()
		if (p == nil) != (old == nil) || p != nil && *p != *old {
			i.view.ControlProblem, changed = p, true
		}
		if changed {
			i.noteHistory()
		}
		i.mu.Unlock()
		if changed {
			i.cfg.OnChange()
		}

		var timer <-chan time.Time
		if wait > 0 {
			timer = time.After(wait)
		}
		select {
		case <-ctx.Done():
			return
		case <-w.wake:
		case <-timer:
		}
	}
}

func isLocal(address string) bool {
	u, err := url.Parse(address)
	if err != nil {
		return false
	}
	ip, err := netip.ParseAddr(u.Hostname())
	return u.Hostname() == "localhost" || err == nil && ip.Unmap().IsLoopback()
}

// controlReason is an error of tailscaled as it is shown. On macOS it takes
// every connection to this computer, so also one to a local proxy, for a sign
// of Screen Time.
func controlReason(text string, local bool) string {
	if local {
		text = strings.ReplaceAll(text, "macOS Screen Time is blocking network access: ", "")
	}
	return coverString(text)
}

// lastControlError returns the last error of the control connection in the
// log, if it is not older than since.
func (i *Instance) lastControlError(since time.Time) string {
	const tail = 256 << 10
	f, err := os.Open(i.LogPath())
	if err != nil {
		return ""
	}
	defer f.Close()
	if fi, err := f.Stat(); err == nil && fi.Size() > tail {
		f.Seek(-tail, io.SeekEnd)
	}
	b, err := io.ReadAll(io.LimitReader(f, tail))
	if err != nil {
		return ""
	}
	return controlError(b, since)
}

// controlError finds such a line: "2006/01/02 15:04:05 Received error: ...".
func controlError(log []byte, since time.Time) string {
	const layout, before = "2006/01/02 15:04:05", "Received error: "
	end := bytes.LastIndex(log, []byte(before))
	if end < 0 {
		return ""
	}
	start := bytes.LastIndexByte(log[:end], '\n') + 1
	text, _, _ := bytes.Cut(log[end+len(before):], []byte("\n"))
	if end-start < len(layout) {
		return ""
	}
	at, err := time.ParseInLocation(layout, string(log[start:start+len(layout)]), time.Local)
	// The warning comes up to 10 seconds after the error, and the log has no
	// parts of a second.
	if err != nil || at.Before(since.Add(-controlGrace-time.Second)) {
		return ""
	}
	return strings.TrimSpace(string(text))
}

// addControl completes a copy of the view. It needs mu.
func (i *Instance) addControl(v *protocol.Account) {
	v.ControlProxyInUse, v.ControlProxyIgnored = i.controlProxyInUse()
	if v.ControlProblem != nil {
		p := *v.ControlProblem
		p.NetworkWorks = v.State == ipn.Running.String() && v.Self != nil
		v.ControlProblem = &p
	}
}
