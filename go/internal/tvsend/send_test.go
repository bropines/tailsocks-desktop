package tvsend

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/integ"
	"github.com/bropines/tailsocks-desktop/go/internal/tvsend/tvtest"
)

// Both ends are on this computer, over 127.0.0.1 or a pipe. The cases are
// those of Android's setup_test.go and setup_relay_test.go.

func TestMain(m *testing.M) {
	AllowLoopback(true)
	m.Run()
}

func testConfig() Config {
	cfg := Defaults()
	cfg.Locals = func() ([]Local, bool) { return []Local{netip.MustParsePrefix("127.0.0.1/8")}, true }
	return cfg
}

// through is a relay that leads to the TV.
func through(tv *tvtest.TV) func(context.Context, RelayKeys) (net.Conn, error) {
	return func(_ context.Context, k RelayKeys) (net.Conn, error) {
		return tv.Dial(tvtest.Keys{Node: k.Node, PSK: k.PSK})
	}
}

type running struct {
	t      *testing.T
	cancel context.CancelFunc
	key    []byte

	mu   sync.Mutex
	all  []Status
	more chan struct{}
	end  chan struct{}
}

func begin(t *testing.T, cfg Config, text, server string) *running {
	t.Helper()
	code, err := Parse(text)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	r := &running{t: t, cancel: cancel, key: []byte(testKey), more: make(chan struct{}, 1), end: make(chan struct{})}
	go func() {
		defer close(r.end)
		last := Run(ctx, cfg, code, Bundle{Key: r.key, Server: server, Name: "Laptop"}, func(st Status) {
			r.mu.Lock()
			r.all = append(r.all, st)
			r.mu.Unlock()
			select {
			case r.more <- struct{}{}:
			default:
			}
		})
		if got := r.now(); got != last {
			t.Errorf("it returned %+v and told %+v", last, got)
		}
	}()
	return r
}

func (r *running) now() Status {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.all) == 0 {
		return Status{}
	}
	return r.all[len(r.all)-1]
}

func (r *running) until(state string) Status {
	r.t.Helper()
	late := time.After(20 * time.Second)
	for {
		if st := r.now(); st.State == state {
			return st
		}
		select {
		case <-r.more:
		case <-late:
			r.t.Fatalf("never %s, it is %+v", state, r.now())
		}
	}
}

// ends also looks whether the key is gone.
func (r *running) ends(state, outcome string) Status {
	r.t.Helper()
	select {
	case <-r.end:
	case <-time.After(20 * time.Second):
		r.t.Fatalf("it does not end, it is %+v", r.now())
	}
	st := r.now()
	if st.State != state || st.Outcome() != outcome {
		r.t.Errorf("the end is %+v, %s. Want %s, %s", st, st.Outcome(), state, outcome)
	}
	if !bytes.Equal(r.key, make([]byte, len(r.key))) {
		r.t.Error("the key was not cleared")
	}
	return st
}

func TestAccepted(t *testing.T) {
	integ.Need(t)
	tv := tvtest.Start(t, tvtest.Options{})
	address := tv.Address()
	r := begin(t, testConfig(), " "+strings.ToLower(tv.Status().Payload)+"\n", testServer)
	st := r.until(Awaiting)
	shown := tv.Status()
	if shown.Code != st.Digits || len(st.Digits) != 6 || shown.SenderName != "Laptop" || shown.LoginServer != testServer || shown.KeyPrefix != "tskey-auth" {
		t.Errorf("the TV shows %+v, this side %+v", shown, st)
	}
	if st.Path != LAN || st.Address != address || st.Outcome() != "" {
		t.Errorf("while it waits: %+v", st)
	}
	if key := tv.Accept(); key != testKey {
		t.Errorf("the TV got a key of %d bytes", len(key))
	}
	r.ends(Confirmed, Accepted)
	for _, st := range r.all {
		if st.Digits != "" && st.State == Sending {
			t.Errorf("digits before the TV has answered: %+v", st)
		}
	}
}

func TestDecisions(t *testing.T) {
	for name, c := range map[string]struct {
		options tvtest.Options
		decide  func(tv *tvtest.TV)
		state   string
	}{
		"no":           {tvtest.Options{}, (*tvtest.TV).Reject, Rejected},
		"it went away": {tvtest.Options{}, (*tvtest.TV).Leave, Cancelled},
		"nobody":       {tvtest.Options{Confirm: 50 * time.Millisecond}, func(*tvtest.TV) {}, Expired},
	} {
		t.Run(name, func(t *testing.T) {
			tv := tvtest.Start(t, c.options)
			r := begin(t, testConfig(), tv.Status().Payload, "")
			tv.Until(func(s tvtest.Status) bool { return s.State != "waiting" })
			if c.options.Confirm == 0 {
				r.until(Awaiting)
			}
			c.decide(tv)
			r.ends(c.state, Refused)
		})
	}
}

// With another secret, key, relay, address or version, the request does not
// open, so there is no answer, and no digits.
func TestWrongCode(t *testing.T) {
	tv := tvtest.Start(t, tvtest.Options{Failures: 100})
	right := tv.Status().Payload
	pub, secret, relay, addrs := tvtest.Parts(right)
	other := bytes.Clone(secret)
	other[0] ^= 1
	code, _ := Parse(right)
	cfg := testConfig()
	for n, text := range []string{
		tvtest.Code(2, pub, other, relay, addrs...),
		tvtest.Code(2, pub, secret, testRegion, addrs...),
		tvtest.Code(2, pub, secret, relay, addrs[0], "10.255.255.1"),
		tvtest.Code(1, pub, secret, code.port, addrs...),
	} {
		st := begin(t, cfg, text, "").ends(NoAnswer, Unknown)
		if st.Digits != "" {
			t.Errorf("%d: digits without an answer", n)
		}
		tv.Until(func(s tvtest.Status) bool { return s.FailedAttempts == n+1 })
	}
	r := begin(t, cfg, right, "")
	r.until(Awaiting)
	tv.Reject()
	r.ends(Rejected, Refused)
}

// What else a TV may say, or something that is none.
func TestAnswers(t *testing.T) {
	type reply = func(byte) []byte
	raw := func(change func(reply reply) []byte) func(net.Conn, reply) {
		return func(c net.Conn, reply reply) { c.Write(change(reply)) }
	}
	for name, c := range map[string]struct {
		say            func(net.Conn, reply)
		state, outcome string
		digits         bool
	}{
		"taken":       {tvtest.Says(tvtest.Taken), Taken, Refused, false},
		"unsupported": {tvtest.Says(tvtest.Unsupported), Unsupported, Refused, false},
		"closed":      {tvtest.Says(tvtest.Closed), Closed, Refused, false},

		"nothing":                   {tvtest.Says(), NoAnswer, Unknown, false},
		"a decision for an answer":  {tvtest.Says(tvtest.Confirmed), NoAnswer, Unknown, false},
		"something that is nothing": {tvtest.Says(0x7f), NoAnswer, Unknown, false},
		"no tag": {raw(func(reply) []byte {
			return bytes.Repeat([]byte{saysHeld}, replyLen)
		}), NoAnswer, Unknown, false},
		"another tag": {raw(func(r reply) []byte {
			b := r(saysHeld)
			b[replyLen-1] ^= 1
			return b
		}), NoAnswer, Unknown, false},
		"a tag cut short": {raw(func(r reply) []byte { return r(saysHeld)[:replyLen-1] }), NoAnswer, Unknown, false},
		"much more than an answer": {raw(func(reply) []byte {
			return make([]byte, 1<<20)
		}), NoAnswer, Unknown, false},

		"yes":                 {tvtest.Says(tvtest.Held, tvtest.Confirmed), Confirmed, Accepted, true},
		"no":                  {tvtest.Says(tvtest.Held, tvtest.Rejected), Rejected, Refused, true},
		"too late":            {tvtest.Says(tvtest.Held, tvtest.Expired), Expired, Refused, true},
		"cancelled":           {tvtest.Says(tvtest.Held, tvtest.Cancelled), Cancelled, Refused, true},
		"silence":             {tvtest.Says(tvtest.Held), Lost, Unknown, true},
		"the answer again":    {tvtest.Says(tvtest.Held, tvtest.Held), Lost, Unknown, true},
		"an answer, too late": {tvtest.Says(tvtest.Held, tvtest.Taken), Lost, Unknown, true},
		"a forged yes": {func(c net.Conn, r reply) {
			forged := r(saysRejected)
			forged[0] = saysConfirmed
			c.Write(append(r(saysHeld), forged...))
		}, Lost, Unknown, true},
	} {
		t.Run(name, func(t *testing.T) {
			tv := tvtest.NewScripted(t, 0, c.say)
			st := begin(t, testConfig(), tv.Code, "").ends(c.state, c.outcome)
			if (st.Digits != "") != c.digits {
				t.Errorf("the digits are %q", st.Digits)
			}
			if tv.Conns.Load() != 1 || tv.Opened.Load() != 1 {
				t.Errorf("%d connections, %d requests: it is tried once", tv.Conns.Load(), tv.Opened.Load())
			}
		})
	}
}

// An answer that comes after its time does not count.
func TestSlow(t *testing.T) {
	cfg := testConfig()
	cfg.Answer = 50 * time.Millisecond
	late := make(chan struct{})
	tv := tvtest.NewScripted(t, 0, func(c net.Conn, reply func(byte) []byte) {
		<-late
		c.Write(append(reply(tvtest.Held), reply(tvtest.Confirmed)...))
	})
	begin(t, cfg, tv.Code, "").ends(NoAnswer, Unknown)
	close(late)

	cfg = testConfig()
	cfg.Verdict = 50 * time.Millisecond
	never := tvtest.NewScripted(t, 0, func(c net.Conn, reply func(byte) []byte) {
		c.Write(reply(tvtest.Held))
		tvtest.Silent(c, nil)
	})
	begin(t, cfg, never.Code, "").ends(Lost, Unknown)
}

// skipDialTimeout is for tests that make a dial run out of time with a
// 1 ns limit. On Windows a connect to the loopback does not wait for that
// limit, it ends at once with what the port says. So these cases are NOT
// CHECKED on Windows.
func skipDialTimeout(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("a 1 ns dial limit does not beat a loopback connect on Windows")
	}
}

func TestNotReached(t *testing.T) {
	integ.Need(t)
	tv := tvtest.NewScripted(t, 0, tvtest.Silent)
	tv.Close()
	begin(t, testConfig(), tv.Code, "").ends(Closed, NotSent)
	network := func(s string) []Local { return []Local{netip.MustParsePrefix(s)} }
	for name, c := range map[string]struct {
		locals []Local
		known  bool
		state  string
	}{
		"on its network":      {network("127.0.0.9/8"), true, Unreachable},
		"on another network":  {network("192.168.1.5/24"), true, WrongNetwork},
		"on no local network": {nil, true, WrongNetwork},
		"only with IPv6":      {network("fd00::1/64"), true, WrongNetwork},
		"its size not known":  {network("192.168.1.5/32"), true, Unreachable},
		"nothing known":       {nil, false, Unreachable},
	} {
		cfg := testConfig()
		cfg.Dial = time.Nanosecond
		cfg.Locals = func() ([]Local, bool) { return c.locals, c.known }
		t.Run(name, func(t *testing.T) {
			skipDialTimeout(t)
			begin(t, cfg, tv.Code, "").ends(c.state, NotSent)
		})
	}
	if tv.Bytes.Load() != 0 {
		t.Errorf("%d bytes came", tv.Bytes.Load())
	}
	// This computer's own networks can be read.
	if _, known := locals(); !known {
		t.Error("the local networks are not known")
	}
}

// Which way is used, and when the second one is.
func TestWays(t *testing.T) {
	count := func(tv *tvtest.TV, n *int) func(context.Context, RelayKeys) (net.Conn, error) {
		return func(ctx context.Context, k RelayKeys) (net.Conn, error) {
			*n++
			return through(tv)(ctx, k)
		}
	}
	t.Run("the local network answers", func(t *testing.T) {
		tv, dials := tvtest.Start(t, tvtest.Options{Region: testRegion}), 0
		cfg := testConfig()
		cfg.Relay = count(tv, &dials)
		r := begin(t, cfg, tv.Status().Payload, "")
		if st := r.until(Awaiting); st.Path != LAN || tv.Status().Via != "lan" {
			t.Errorf("%+v", st)
		}
		tv.Accept()
		r.ends(Confirmed, Accepted)
		if dials != 0 {
			t.Errorf("the relay was used %d times", dials)
		}
	})
	t.Run("nothing is at its address", func(t *testing.T) {
		tv, dials := tvtest.Start(t, tvtest.Options{Region: testRegion}), 0
		cfg := testConfig()
		cfg.Relay = count(tv, &dials)
		tv.CloseLAN()
		r := begin(t, cfg, tv.Status().Payload, testServer)
		st := r.until(Awaiting)
		if shown := tv.Status(); st.Path != Relay || st.Address != "" || shown.Via != "relay" || shown.Code != st.Digits || shown.LoginServer != testServer {
			t.Errorf("%+v, the TV shows %+v", st, shown)
		}
		if key := tv.Accept(); key != testKey {
			t.Errorf("the TV got a key of %d bytes", len(key))
		}
		r.ends(Confirmed, Accepted)
		if dials != 1 {
			t.Errorf("the relay was used %d times", dials)
		}
	})
	t.Run("only a relay", func(t *testing.T) {
		tv, dials := tvtest.Start(t, tvtest.Options{NoLAN: true, Region: testRegion}), 0
		cfg := testConfig()
		cfg.Relay = count(tv, &dials)
		r := begin(t, cfg, tv.Status().Payload, "")
		r.until(Awaiting)
		tv.Reject()
		r.ends(Rejected, Refused)
		// Without a relay here, there is nowhere to go.
		only := tvtest.Start(t, tvtest.Options{NoLAN: true, Region: testRegion})
		begin(t, testConfig(), only.Status().Payload, "").ends(RelayDown, NotSent)
	})
	t.Run("the user wants no relay", func(t *testing.T) {
		tv := tvtest.Start(t, tvtest.Options{Region: testRegion})
		code := tv.Status().Payload
		tv.CloseLAN()
		begin(t, testConfig(), code, "").ends(Closed, NotSent)
	})
}

// Something else may have the TV's address in this network. It gets only what
// is sealed, and the same request then goes through the relay.
func TestSomethingElseHasTheAddress(t *testing.T) {
	var first []byte
	tv := tvtest.NewScripted(t, testRegion, tvtest.Silent)
	tv.Close()
	code, _ := Parse(tv.Code)
	ln, err := net.Listen("tcp4", code.Addresses()[0])
	if err != nil {
		t.Skip("the port is in use now") // it was free a moment ago
	}
	defer ln.Close()
	got := make(chan []byte, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		b, _ := io.ReadAll(c)
		got <- b
	}()
	cfg := testConfig()
	cfg.AnswerShort = 100 * time.Millisecond
	var second bytes.Buffer
	cfg.Relay = func(context.Context, RelayKeys) (net.Conn, error) {
		here, there := net.Pipe()
		go func() {
			defer there.Close()
			io.CopyN(&second, there, int64(headerLen+padBlock+sealOverhead))
		}()
		return here, nil
	}
	if st := begin(t, cfg, tv.Code, "").ends(NoAnswer, Unknown); st.Path != Relay {
		t.Errorf("%+v", st)
	}
	first = <-got
	if len(first) != headerLen+padBlock+sealOverhead || !bytes.Equal(first, second.Bytes()) || bytes.Contains(first, []byte(testKey)) {
		t.Errorf("it got %d bytes, the relay %d", len(first), second.Len())
	}
}

// What is known if neither way has an answer.
func TestNoWay(t *testing.T) {
	integ.Need(t)
	for name, c := range map[string]struct {
		lan            string // "refuses", "slow" or "silent"
		err            error
		state, outcome string
		path           string
	}{
		"refused, no way to the relay": {"refuses", ErrRelayDown, RelayDown, NotSent, Relay},
		"slow, no way to the relay":    {"slow", ErrRelayDown, RelayDown, NotSent, Relay},
		"refused, nobody at the relay": {"refuses", ErrNobody, Closed, NotSent, Relay},
		"slow, nobody at the relay":    {"slow", ErrNobody, Unreachable, NotSent, Relay},
		"refused, the relay not known": {"refuses", ErrNotKnown, Unreachable, NotSent, Relay},
		"another error":                {"slow", errors.New("something else"), RelayDown, NotSent, Relay},
		"silence, then no relay":       {"silent", ErrRelayDown, NoAnswer, Unknown, LAN},
		"silence, then nobody":         {"silent", ErrNobody, NoAnswer, Unknown, LAN},
	} {
		t.Run(name, func(t *testing.T) {
			tv := tvtest.NewScripted(t, testRegion, tvtest.Silent)
			cfg, dials := testConfig(), 0
			switch c.lan {
			case "refuses":
				tv.Close()
			case "slow":
				skipDialTimeout(t)
				cfg.DialShort = time.Nanosecond
			case "silent":
				cfg.AnswerShort = 50 * time.Millisecond
			}
			cfg.Relay = func(context.Context, RelayKeys) (net.Conn, error) {
				dials++
				return nil, c.err
			}
			st := begin(t, cfg, tv.Code, "").ends(c.state, c.outcome)
			if st.Path != c.path || dials != 1 || (st.Address != "") != (c.lan == "silent") || st.Digits != "" {
				t.Errorf("%+v, the relay was used %d times", st, dials)
			}
		})
	}
}

// An answer is the end, whatever it is. The other way must not send it again.
func TestTheRelayIsNotAskedAfterAnAnswer(t *testing.T) {
	for name, say := range map[string]func(net.Conn, func(byte) []byte){
		"taken":            tvtest.Says(tvtest.Taken),
		"held, then ended": tvtest.Says(tvtest.Held),
	} {
		t.Run(name, func(t *testing.T) {
			tv := tvtest.NewScripted(t, testRegion, say)
			cfg := testConfig()
			cfg.Relay = func(context.Context, RelayKeys) (net.Conn, error) {
				t.Error("the relay was used")
				return nil, ErrNobody
			}
			if r := begin(t, cfg, tv.Code, ""); name == "taken" {
				r.ends(Taken, Refused)
			} else {
				r.ends(Lost, Unknown)
			}
		})
	}
}

// Whether something has gone out decides what a stop means. What the TV has
// stays there.
func TestStop(t *testing.T) {
	t.Run("before anything went out", func(t *testing.T) {
		tv := tvtest.Start(t, tvtest.Options{NoLAN: true, Region: testRegion})
		cfg := testConfig()
		dialing := make(chan struct{})
		cfg.Relay = func(ctx context.Context, _ RelayKeys) (net.Conn, error) {
			close(dialing)
			<-ctx.Done()
			return nil, ctx.Err()
		}
		r := begin(t, cfg, tv.Status().Payload, "")
		<-dialing
		r.cancel()
		r.ends(Stopped, NotSent)
	})
	t.Run("a connection that comes too late", func(t *testing.T) {
		tv := tvtest.NewScripted(t, testRegion, tvtest.Silent)
		tv.Close()
		cfg := testConfig()
		cfg.Relay = func(ctx context.Context, _ RelayKeys) (net.Conn, error) {
			<-ctx.Done()
			here, there := net.Pipe()
			go tv.Serve(there)
			return here, nil
		}
		r := begin(t, cfg, tv.Code, "")
		for r.until(Sending).Path != Relay {
			<-r.more
		}
		r.cancel()
		r.ends(Stopped, NotSent)
		if tv.Bytes.Load() != 0 {
			t.Errorf("%d bytes were sent after the stop", tv.Bytes.Load())
		}
	})
	t.Run("after it went out", func(t *testing.T) {
		opened := make(chan struct{})
		tv := tvtest.NewScripted(t, testRegion, func(c net.Conn, _ func(byte) []byte) {
			close(opened)
			tvtest.Silent(c, nil)
		})
		cfg := testConfig()
		cfg.Relay = func(context.Context, RelayKeys) (net.Conn, error) {
			t.Error("it goes on after the stop")
			return nil, ErrNobody
		}
		r := begin(t, cfg, tv.Code, "")
		<-opened
		r.cancel()
		r.ends(NoAnswer, Unknown)
	})
	t.Run("while a person decides", func(t *testing.T) {
		tv := tvtest.Start(t, tvtest.Options{})
		r := begin(t, testConfig(), tv.Status().Payload, "")
		r.until(Awaiting)
		r.cancel()
		r.ends(Lost, Unknown)
		if key := tv.Accept(); key != testKey {
			t.Error("the TV does not have it any more")
		}
	})
}

// A recording of the request changes nothing, and the next code has other keys.
func TestReplay(t *testing.T) {
	tv := tvtest.Start(t, tvtest.Options{Region: testRegion})
	cfg := testConfig()
	var request bytes.Buffer
	tv.CloseLAN()
	cfg.Relay = func(ctx context.Context, k RelayKeys) (net.Conn, error) {
		conn, err := through(tv)(ctx, k)
		return recorded{conn, &request}, err
	}
	r := begin(t, cfg, tv.Status().Payload, "")
	st := r.until(Awaiting)
	before := tv.Status()
	again, err := tv.Dial(tv.RelayKeys())
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	again.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := again.Write(request.Bytes()); err != nil {
		t.Fatal(err)
	}
	reply := make([]byte, replyLen)
	if _, err := io.ReadFull(again, reply); err != nil || reply[0] != saysHeld {
		t.Errorf("the recording got %v, %v", reply, err)
	}
	after := tv.Status()
	before.ExpiresIn, after.ExpiresIn = 0, 0
	before.Addresses, after.Addresses = nil, nil
	if after.Code != st.Digits || after.State != before.State || after.FailedAttempts != before.FailedAttempts {
		t.Errorf("the recording changed the TV: %+v, was %+v", after, before)
	}
	tv.Reject()
	r.ends(Rejected, Refused)

	next := tvtest.Start(t, tvtest.Options{Region: testRegion})
	late, err := next.Dial(next.RelayKeys())
	if err != nil {
		t.Fatal(err)
	}
	defer late.Close()
	late.SetDeadline(time.Now().Add(10 * time.Second))
	late.Write(request.Bytes())
	if n, err := io.ReadFull(late, reply); err == nil || n != 0 {
		t.Errorf("a later code answered the recording with %d bytes", n)
	}
	next.Until(func(s tvtest.Status) bool { return s.FailedAttempts == 1 && s.State == "waiting" })
}

type recorded struct {
	net.Conn
	to *bytes.Buffer
}

func (r recorded) Write(b []byte) (int, error) {
	r.to.Write(b)
	return r.Conn.Write(b)
}

// No state is a success by itself, also one that is not known here.
func TestOutcome(t *testing.T) {
	for _, state := range []string{Confirmed, Rejected, Closed, Unreachable, "new"} {
		for _, st := range []Status{{State: state}, {State: state, Sent: true}} {
			want := NotSent
			if st.Sent {
				want = Unknown
			}
			if got := st.Outcome(); got != want {
				t.Errorf("%+v: %s, want %s", st, got, want)
			}
		}
	}
	answered := []string{Confirmed, Rejected, Expired, Cancelled, Taken, Unsupported, Closed, "new"}
	accepted := slices.DeleteFunc(answered, func(s string) bool {
		return Status{State: s, Sent: true, Answered: true}.Outcome() != Accepted
	})
	if !slices.Equal(accepted, []string{Confirmed}) {
		t.Errorf("a success: %v", accepted)
	}
}
