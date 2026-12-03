package tvsend

import (
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"strings"
	"syscall"
	"time"
)

// States of a send. They are Android's, but for Stopped. Outcome says what one
// means for the key.
const (
	Sending  = "sending"
	Awaiting = "awaiting" // the TV has the bundle, and a person there decides

	Confirmed = "confirmed"
	Rejected  = "rejected"
	Expired   = "expired"
	Cancelled = "cancelled" // the TV ended it before anybody decided
	Lost      = "lost"      // the connection ended first

	Taken        = "taken"       // the TV already has another one
	Unsupported  = "unsupported" // the TV cannot use it
	Closed       = "closed"      // the TV does not listen for this code any more
	Unreachable  = "unreachable"
	WrongNetwork = "wrong_network" // and the code has no relay
	RelayDown    = "relay_unavailable"
	NoAnswer     = "no_answer" // it went out, and the TV has not answered
	BadCode      = "invalid_payload"

	Stopped = "stopped" // with Run's context, before anything went out
)

// The two ways.
const (
	LAN   = "lan"
	Relay = "relay"
)

// What became of the key. Only an answer of the TV itself makes the first two.
const (
	Accepted = "accepted"
	Refused  = "refused"
	NotSent  = "not_sent" // nothing with the key has left this computer
	Unknown  = "unknown"
)

// Status is comparable.
type Status struct {
	State string
	// Path is the way that is tried now, or the last one.
	Path string
	// Digits are only there once the TV has said that it has the bundle.
	// Otherwise somebody who sees them could make a bundle with the same.
	Digits  string
	Address string // in the local network
	// Sent: something of the sealed bundle may have left this computer.
	Sent bool
	// Answered: the state is an answer of the TV.
	Answered bool
}

// Outcome is "" until the end.
func (s Status) Outcome() string {
	switch {
	case s.State == Sending || s.State == Awaiting || s.State == "":
		return ""
	case s.State == Confirmed && s.Answered:
		return Accepted
	case s.Answered:
		return Refused
	case s.Sent:
		return Unknown
	}
	return NotSent
}

// What Config.Relay returns if there is no connection.
var (
	// ErrRelayDown: this computer does not get to the relay.
	ErrRelayDown = errors.New("the relay cannot be reached")
	// ErrNobody: it does, but there is no TV.
	ErrNobody = errors.New("nobody answers through the relay")
	// ErrNotKnown: one of the two.
	ErrNotKnown = errors.New("there is no answer, and it is not known whether the relay can be reached")
)

// Local is an address of this computer with its network.
type Local = netip.Prefix

// Config has the times of Android. With a relay to follow, the local network
// gets less of it.
type Config struct {
	Dial, DialShort     time.Duration // to each address, all at once
	Answer, AnswerShort time.Duration // sending and the first answer
	RelayAnswer         time.Duration
	Verdict             time.Duration // until the person has decided

	// Locals are the local networks of this computer. The second result is
	// false if they are not known.
	Locals func() ([]Local, bool)
	// Relay connects to the TV through the relay, or is nil if that is not
	// wanted. It has its own time limit.
	Relay func(ctx context.Context, keys RelayKeys) (net.Conn, error)
}

const (
	// confirmWindow is how long a person at the TV has for the decision.
	confirmWindow = 3 * time.Minute
	// RelayDial is for Config.Relay: the way to the relay and to the TV.
	RelayDial = 15 * time.Second
)

// Defaults has no relay.
func Defaults() Config {
	return Config{
		Dial: 4 * time.Second, DialShort: 2500 * time.Millisecond,
		Answer: 8 * time.Second, AnswerShort: 4 * time.Second,
		RelayAnswer: 10 * time.Second,
		Verdict:     confirmWindow + 30*time.Second,
		Locals:      locals,
	}
}

// send is one Run.
type send struct {
	cfg  Config
	code *Code
	st   Status
	tell func(Status)
}

func (s *send) set(change func(st *Status)) {
	old := s.st
	change(&s.st)
	if s.st != old {
		s.tell(s.st)
	}
}

// Run sends the bundle once, and returns at its end. It calls tell with every
// change. It clears b.Key. The end of ctx closes all connections. That does
// not take back what the TV already has.
//
// The local network comes first. The relay follows only if no answer of the
// TV came back that way: something else may have its address in this network.
// It gets the same request, so a TV that already has it knows it again.
func Run(ctx context.Context, cfg Config, code *Code, b Bundle, tell func(Status)) Status {
	s := &send{cfg: cfg, code: code, tell: tell}
	defer clear(b.Key)
	s.set(func(st *Status) { st.State = Sending })
	end, answered := s.run(ctx, b)
	if ctx.Err() != nil && !answered {
		end = Stopped
		if s.st.Sent {
			end = NoAnswer
		}
		if s.st.State == Awaiting {
			end = Lost
		}
	}
	s.set(func(st *Status) { st.State, st.Answered = end, answered })
	return s.st
}

func (s *send) run(ctx context.Context, b Bundle) (end string, answered bool) {
	plain, err := b.encode()
	if err != nil {
		return BadCode, false // the caller has checked it
	}
	defer clear(plain)
	request, x, err := s.code.seal(plain)
	if err != nil {
		return BadCode, false
	}
	relay := s.cfg.Relay != nil && s.code.relay != 0
	lan := ""
	if len(s.code.addrs) > 0 {
		s.set(func(st *Status) { st.Path = LAN })
		dial, answer := s.cfg.Dial, s.cfg.Answer
		if relay {
			dial, answer = s.cfg.DialShort, s.cfg.AnswerShort
		}
		conn, state := s.dial(ctx, dial)
		if conn != nil {
			s.set(func(st *Status) { st.Address = conn.RemoteAddr().String() })
			state, answered = s.exchange(ctx, conn, request, x, answer)
		}
		// After Lost, the TV had already said that it has the bundle.
		if answered || state == Lost || !relay || ctx.Err() != nil {
			return state, answered
		}
		lan = state
	} else if !relay {
		return RelayDown, false
	}

	address := s.st.Address
	s.set(func(st *Status) { st.Path, st.Address = Relay, "" })
	keys, err := s.code.RelayKeys()
	var conn net.Conn
	if err == nil {
		conn, err = s.cfg.Relay(ctx, keys)
	}
	switch {
	case err == nil:
		return s.exchange(ctx, conn, request, x, s.cfg.RelayAnswer)
	case lan == NoAnswer:
		// Something there took the request, and the relay says nothing about
		// that.
		s.set(func(st *Status) { st.Path, st.Address = LAN, address })
		return NoAnswer, false
	case errors.Is(err, ErrNobody) && lan == Closed:
		// What refused the connection in the local network was the TV.
		return Closed, false
	case errors.Is(err, ErrNobody) || errors.Is(err, ErrNotKnown):
		return Unreachable, false
	}
	return RelayDown, false
}

// exchange sends the request and follows the answers to the end. Only what
// the TV itself says is an answer.
func (s *send) exchange(ctx context.Context, conn net.Conn, request []byte, x *exchange, limit time.Duration) (end string, answered bool) {
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	defer conn.Close()
	if ctx.Err() != nil {
		return Stopped, false
	}
	conn.SetDeadline(time.Now().Add(limit))
	s.set(func(st *Status) { st.Sent = true })
	if _, err := conn.Write(request); err != nil {
		return NoAnswer, false
	}
	reply := make([]byte, replyLen)
	if _, err := io.ReadFull(conn, reply); err != nil {
		return NoAnswer, false
	}
	kind, ok := x.check(reply, saysHeld, saysTaken, saysUnsupported, saysClosed)
	switch {
	case !ok:
		return NoAnswer, false
	case kind == saysTaken:
		return Taken, true
	case kind == saysUnsupported:
		return Unsupported, true
	case kind == saysClosed:
		return Closed, true
	}

	conn.SetDeadline(time.Now().Add(s.cfg.Verdict))
	s.set(func(st *Status) { st.State, st.Digits = Awaiting, x.digits })
	if _, err := io.ReadFull(conn, reply); err != nil {
		return Lost, false
	}
	kind, ok = x.check(reply, saysConfirmed, saysRejected, saysExpired, saysCancelled)
	if !ok {
		return Lost, false
	}
	return map[byte]string{
		saysConfirmed: Confirmed, saysRejected: Rejected, saysExpired: Expired, saysCancelled: Cancelled,
	}[kind], true
}

// dial connects to the first address that answers, directly and without any
// proxy. Otherwise it says why, as far as that can be known.
func (s *send) dial(ctx context.Context, limit time.Duration) (net.Conn, string) {
	type result struct {
		conn net.Conn
		err  error
	}
	dialCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	results := make(chan result, len(s.code.addrs))
	d := net.Dialer{Timeout: limit}
	for _, a := range s.code.Addresses() {
		go func() {
			conn, err := d.DialContext(dialCtx, "tcp4", a)
			results <- result{conn, err}
		}()
	}
	var won net.Conn
	refused := false
	for range s.code.addrs {
		r := <-results
		switch {
		case r.err != nil:
			// A listener that closes during that resets the connection.
			refused = refused || wasRefused(r.err)
		case won == nil:
			won = r.conn
			cancel()
		default:
			r.conn.Close()
		}
	}
	if won != nil {
		return won, ""
	}
	if refused {
		return nil, Closed
	}
	all, listed := s.cfg.Locals()
	if same, known := sameNetwork(all, listed, s.code.addrs); known && !same {
		return nil, WrongNetwork
	}
	return nil, Unreachable
}

func wasRefused(err error) bool {
	for _, refused := range append([]syscall.Errno{syscall.ECONNREFUSED, syscall.ECONNRESET}, refusedHere...) {
		if errors.Is(err, refused) {
			return true
		}
	}
	return false
}

// tunnels are how names of interfaces begin that are no local networks. Most
// of them also say so themselves.
var tunnels = []string{"tun", "tap", "tailscale", "wg", "wt", "ppp", "ipsec", "xfrm", "utun", "clat", "dummy", "sit", "gre", "ip6tnl", "zt"}

// locals only serve to say why the TV was not reached.
func locals() (out []Local, known bool) {
	all, err := net.Interfaces()
	if err != nil {
		return nil, false
	}
	for _, i := range all {
		name := strings.ToLower(i.Name)
		isTunnel := i.Flags&net.FlagPointToPoint != 0
		for _, t := range tunnels {
			isTunnel = isTunnel || strings.HasPrefix(name, t)
		}
		if isTunnel || i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := i.Addrs()
		if err != nil {
			return nil, false
		}
		for _, a := range addrs {
			if p, err := netip.ParsePrefix(a.String()); err == nil {
				out = append(out, p)
			}
		}
	}
	return out, true
}

// sameNetwork reports whether one of the local networks has a target. known is
// false if a network is, but not how large it is.
func sameNetwork(all []Local, listed bool, targets []netip.Addr) (same, known bool) {
	if !listed {
		return false, false
	}
	known = true
	for _, l := range all {
		if !l.Addr().Is4() {
			continue
		}
		if l.IsSingleIP() {
			known = false
			continue
		}
		for _, t := range targets {
			if l.Contains(t) {
				return true, true
			}
		}
	}
	return false, known
}
