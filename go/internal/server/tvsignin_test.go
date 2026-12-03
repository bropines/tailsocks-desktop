package server

import (
	"encoding/json"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/tunservice"
	"github.com/bropines/tailsocks-desktop/go/internal/tvsend"
	"github.com/bropines/tailsocks-desktop/go/internal/tvsend/tvtest"
)

// The TV is Android's own receiver, on 127.0.0.1. There is no tailscaled. That
// a key gets through a relay is tested in cmd/tailsocks-cat, which has the
// library for the TV's end.

const (
	tvKey    = "tskey-auth-kTESTtest1CNTRL-AbCdEfGhIjKlMnOp"
	tvServer = "http://headscale.lan:8080"
)

// tvLayer has no tailsocks-cat unless there is a program.
func tvLayer(t *testing.T, program string, host TUNHost) (*catTest, *layer, *conn) {
	t.Helper()
	tvsend.AllowLoopback(true)
	t.Cleanup(func() { tvsend.AllowLoopback(false) })
	ct := &catTest{t: t, root: t.TempDir(), program: program}
	l, c := ct.layer(host)
	return ct, l, c
}

const noProgram = "/no/such/program"

func (c *conn) askTV(p protocol.TVAskParams) (plan protocol.TVPlan) {
	c.t.Helper()
	c.must(protocol.MethodTVAsk, p, &plan)
	return plan
}

// sendTV says yes to what is true now.
func (c *conn) sendTV(p protocol.TVAskParams) (st protocol.TVStatus) {
	c.t.Helper()
	c.must(protocol.MethodTVSend, protocol.TVSendParams{TVAskParams: p, Token: c.askTV(p).Token, Key: " " + tvKey + "\n"}, &st)
	if st.Send == "" || st.Outcome != "" {
		c.t.Errorf("the answer to the send: %+v", st)
	}
	return st
}

// untilTV waits with the method for that, as the app does.
func (c *conn) untilTV(st protocol.TVStatus, what string, ok func(protocol.TVStatus) bool) protocol.TVStatus {
	c.t.Helper()
	for end := time.Now().Add(40 * time.Second); !ok(st); {
		if time.Now().After(end) || st.Outcome != "" {
			c.t.Fatalf("%s: never, it is %+v", what, st)
		}
		c.must(protocol.MethodTVWait, protocol.TVWaitParams{Send: st.Send, Seen: st.Revision}, &st)
	}
	return st
}

func isTV(state string) func(protocol.TVStatus) bool {
	return func(st protocol.TVStatus) bool { return st.State == state }
}

func TestTVSignIn(t *testing.T) {
	ct, l, c := tvLayer(t, noProgram, noTUN())
	tv := tvtest.Start(t, tvtest.Options{})
	code := tv.Status().Payload

	var target protocol.TVTarget
	c.must(protocol.MethodTVRead, protocol.TVCode{Code: " " + strings.ToLower(code) + "\n"}, &target)
	if target.Error != "" || target.ID != tv.Status().ID || !slices.Equal(target.Addresses, []string{tv.Address()}) || target.Relay != 0 {
		t.Errorf("the code: %+v", target)
	}
	ask := protocol.TVAskParams{Code: code, Server: " " + tvServer + " "}
	plan := c.askTV(ask)
	name, _ := os.Hostname()
	if plan.Token == "" || plan.ID != target.ID || !slices.Equal(plan.Addresses, target.Addresses) || plan.Server != tvServer ||
		plan.Name != tvsend.CleanName(name) || plan.Relays != nil || plan.Proxy != "" || plan.Protected != nil {
		t.Errorf("the plan: %+v", plan)
	}
	st := c.sendTV(ask)
	st = c.untilTV(st, "the TV has it", isTV(protocol.TVAwaiting))
	shown := tv.Status()
	if st.Digits != shown.Code || len(st.Digits) != 6 || st.Path != protocol.TVPathLAN || st.Address != target.Addresses[0] || shown.LoginServer != tvServer || shown.SenderName != plan.Name {
		t.Errorf("it is %+v, and the TV shows %+v", st, shown)
	}
	// There is no second one meanwhile, and the first one is left alone.
	c.wantCode(protocol.CodeState, protocol.MethodTVSend, protocol.TVSendParams{TVAskParams: ask, Token: c.askTV(ask).Token, Key: tvKey})
	if got := tv.Accept(); got != tvKey {
		t.Errorf("the TV got a key of %d bytes", len(got))
	}
	st = c.untilTV(st, "a yes", isTV(protocol.TVConfirmed))
	if st.Outcome != protocol.TVAccepted || st.Changed || st.Problem != "" {
		t.Errorf("the end: %+v", st)
	}
	// It is still known, and waiting for it ends at once.
	c.untilTV(protocol.TVStatus{Send: st.Send, Revision: st.Revision}, "the end again", isTV(protocol.TVConfirmed))

	// The secrets are nowhere: not in the snapshot, the answers, the log or a file.
	snap, _ := json.Marshal(l.s.snapshot())
	status, _ := json.Marshal([]any{st, plan, target})
	if !strings.Contains(l.log.String(), "TV sign-in "+target.ID) {
		t.Errorf("CONTROL: it is not in the log:\n%s", l.log)
	}
	texts := map[string]string{"the snapshot": string(snap), "an answer": string(status), "the log": l.log.String()}
	err := filepath.WalkDir(ct.root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		texts[path], err = readLayerFile(ct.root, path)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for where, text := range texts {
		for what, secret := range map[string]string{"the key": "kTESTtest1CNTRL", "the code": code[len("TSP2:"):], "the digits": st.Digits} {
			if strings.Contains(text, secret) && (what != "the digits" || where == "the log" || where == "the snapshot") {
				t.Errorf("%s has %s", where, what)
			}
		}
	}
}

// Nothing leaves before the yes, and that is only for what the question said.
func TestTVNothingBeforeTheYes(t *testing.T) {
	_, _, c := tvLayer(t, noProgram, noTUN())
	tv := tvtest.NewScripted(t, 0, tvtest.Says(tvtest.Held, tvtest.Rejected))
	ask := protocol.TVAskParams{Code: tv.Code}
	c.must(protocol.MethodTVRead, protocol.TVCode{Code: tv.Code}, nil)
	token := c.askTV(ask).Token
	other := protocol.TVAskParams{Code: tv.Code, Server: tvServer}
	lan := protocol.TVAskParams{Code: tv.Code, LANOnly: true}
	for name, p := range map[string]protocol.TVSendParams{
		"no token":          {TVAskParams: ask},
		"another token":     {TVAskParams: ask, Token: token + "x"},
		"another server":    {TVAskParams: other, Token: token},
		"another way":       {TVAskParams: lan, Token: token},
		"that of something": {TVAskParams: ask, Token: c.askTV(other).Token},
	} {
		p.Key = tvKey
		if text := c.wantCode(protocol.CodeState, protocol.MethodTVSend, p); strings.Contains(text, "kTEST") {
			t.Errorf("%s: the error has the key", name)
		}
	}
	for name, key := range map[string]string{"none": " ", "with a space": "tskey-auth-k SECRET", "a token": "tskey-api-SECRET", "long": strings.Repeat("SECRET", 100)} {
		p := protocol.TVSendParams{TVAskParams: ask, Token: token, Key: key}
		if text := c.wantCode(protocol.CodeBadRequest, protocol.MethodTVSend, p); strings.Contains(text, "SECRET") {
			t.Errorf("%s: the error has the key", name)
		}
	}
	c.wantCode(protocol.CodeBadRequest, protocol.MethodTVAsk, protocol.TVAskParams{Code: tv.Code, Server: "https://me:SECRET@hs.example"})
	if tv.Conns.Load() != 0 || tv.Bytes.Load() != 0 {
		t.Errorf("before the yes there were %d connections with %d bytes", tv.Conns.Load(), tv.Bytes.Load())
	}

	st := c.untilTV(c.sendTV(ask), "a no", isTV(protocol.TVRejected))
	if st.Outcome != protocol.TVRefused || st.Digits == "" {
		t.Errorf("the end: %+v", st)
	}
	if tv.Conns.Load() != 1 || tv.Opened.Load() != 1 || tv.Bytes.Load() < 256 {
		t.Errorf("CONTROL: after the yes there were %d connections with %d bytes", tv.Conns.Load(), tv.Bytes.Load())
	}
}

func TestTVRead(t *testing.T) {
	_, _, c := tvLayer(t, noProgram, noTUN())
	tvsend.AllowLoopback(false) // as outside of the tests
	pub, secret := make([]byte, 32), make([]byte, 16)
	lan := tvtest.Code(2, pub, secret, 303, "192.168.1.50")
	for text, want := range map[string]protocol.TVTarget{
		"":                  {Error: protocol.TVNotCode},
		"tailsocks://peers": {Error: protocol.TVNotCode},
		"TSP3:" + lan[5:]:   {Error: protocol.TVNewer},
		lan[:len(lan)-1]:    {Error: protocol.TVMalformed},
		tvtest.Code(2, pub, secret, 0, "127.0.0.1"):   {Error: protocol.TVMalformed},
		tvtest.Code(2, pub, secret, 0, "100.64.0.1"):  {Error: protocol.TVMalformed},
		tvtest.Code(2, pub, secret, 0, "203.0.113.7"): {Error: protocol.TVMalformed},
	} {
		var got protocol.TVTarget
		c.must(protocol.MethodTVRead, protocol.TVCode{Code: text}, &got)
		if got.Error != want.Error || got.ID != "" || got.Addresses != nil || got.Relay != 0 {
			t.Errorf("%.8q: %+v, want %+v", text, got, want)
		}
		if want.Error == "" {
			continue
		}
		for _, method := range []string{protocol.MethodTVLookup, protocol.MethodTVAsk} {
			if got := c.wantCode(protocol.CodeBadRequest, method, protocol.TVCode{Code: text}); len(text) > 20 && strings.Contains(got, text[5:]) {
				t.Errorf("%s: the error has the code", method)
			}
		}
	}
	var got protocol.TVTarget
	c.must(protocol.MethodTVRead, protocol.TVCode{Code: lan}, &got)
	if got.Error != "" || got.Relay != 303 || len(got.Addresses) != 1 || got.Relays != nil {
		t.Errorf("CONTROL: %+v", got)
	}
}

// The yes is for the kill switches that were named. Also one that is not known
// counts as one that is on.
func TestTVKillSwitch(t *testing.T) {
	_, l, c := tvLayer(t, noProgram, noTUN())
	acc := c.add("Home", "http://127.0.0.1:1")
	tv := tvtest.NewScripted(t, 0, func(conn net.Conn, reply func(byte) []byte) {
		conn.Write(reply(tvtest.Held))
		tvtest.Silent(conn, nil)
	})
	ask := protocol.TVAskParams{Code: tv.Code}
	before := c.askTV(ask)
	if before.Protected != nil {
		t.Fatalf("CONTROL: nothing is on: %+v", before)
	}
	set := func(on bool) {
		t.Helper()
		c.must(protocol.MethodAccountOptions, protocol.OptionsParams{ID: acc.ID, KillSwitch: &on}, nil)
	}
	set(true)
	if now := c.askTV(ask); !slices.Equal(now.Protected, []string{"Home"}) || now.Token == before.Token {
		t.Errorf("the question does not name it: %+v", now)
	}
	c.wantCode(protocol.CodeState, protocol.MethodTVSend, protocol.TVSendParams{TVAskParams: ask, Token: before.Token, Key: tvKey})
	if tv.Bytes.Load() != 0 {
		t.Errorf("%d bytes were sent for an old question", tv.Bytes.Load())
	}

	// A change during the send ends it, also to fewer of them.
	for _, on := range []bool{false, true} {
		st := c.untilTV(c.sendTV(ask), "the TV has it", isTV(protocol.TVAwaiting))
		set(on)
		st = c.untilTV(st, "it is ended", func(st protocol.TVStatus) bool { return st.Outcome != "" })
		if !st.Changed || st.State != protocol.TVLost || st.Outcome != protocol.TVUnknown {
			t.Errorf("after the change to %t: %+v", on, st)
		}
	}
	set(false)

	// Whether a daemon runs, and with which options, cannot be known.
	file := filepath.Join(l.s.cfg.Dir(acc.ID), "process.json")
	if err := os.MkdirAll(file, 0o700); err != nil { // a folder cannot be read
		t.Fatal(err)
	}
	defer os.Remove(file)
	if now := c.askTV(ask); !slices.Equal(now.Protected, []string{"Home"}) {
		t.Errorf("what is not known is not named: %+v", now)
	}
}

// Stopping says whether the TV may have it. A layer that ends does the same,
// and the next one does not know how it went on.
func TestTVStop(t *testing.T) {
	ct, l, c := tvLayer(t, noProgram, noTUN())
	opened := make(chan struct{}, 2)
	tv := tvtest.NewScripted(t, 0, func(conn net.Conn, reply func(byte) []byte) {
		opened <- struct{}{}
		tvtest.Silent(conn, nil)
	})
	ask := protocol.TVAskParams{Code: tv.Code}
	st := c.sendTV(ask)
	<-opened
	c.must(protocol.MethodTVStop, protocol.TVStopParams{Send: st.Send}, nil)
	st = c.untilTV(st, "it is stopped", func(st protocol.TVStatus) bool { return st.Outcome != "" })
	if st.State != protocol.TVNoAnswer || st.Outcome != protocol.TVUnknown || st.Changed {
		t.Errorf("the end: %+v", st)
	}
	for _, id := range []string{"", "x", st.Send + "x"} {
		c.wantCode(protocol.CodeNotFound, protocol.MethodTVWait, protocol.TVWaitParams{Send: id})
		c.wantCode(protocol.CodeNotFound, protocol.MethodTVStop, protocol.TVStopParams{Send: id})
	}
	st = c.sendTV(ask)
	<-opened
	began := time.Now()
	l.close(t)
	if took := time.Since(began); took > 5*time.Second {
		t.Errorf("the layer waited %v for the send", took)
	}
	_, c = ct.layer(noTUN())
	c.wantCode(protocol.CodeNotFound, protocol.MethodTVWait, protocol.TVWaitParams{Send: st.Send})
}

// Without tailsocks-cat, or with TUN, there is no relay. The local network
// needs neither.
func TestTVWithoutTheRelay(t *testing.T) {
	on := *working()
	on.Enabled = true
	withTUN := &fakeTUN{user: "1000", answer: func(tunservice.Request) string { return says(tunservice.Response{Status: &on}) }}
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for name, test := range map[string]struct {
		program string
		host    TUNHost
		reason  string
	}{
		"no program":  {noProgram, noTUN(), "tailsocks-cat"},
		"TUN":         {program, withTUN, "TUN"},
		"TUN unknown": {program, &fakeTUN{answer: func(tunservice.Request) string { return "" }}, "TUN"},
		"no lookup":   {program, noTUN(), "look up"},
	} {
		t.Run(name, func(t *testing.T) {
			_, _, c := tvLayer(t, test.program, test.host)
			tv := tvtest.NewScripted(t, 303, tvtest.Says(tvtest.Taken))
			both := protocol.TVAskParams{Code: tv.Code}
			if text := c.wantCode(protocol.CodeState, protocol.MethodTVAsk, both); !strings.Contains(text, test.reason) {
				t.Errorf("the reason is %q", text)
			}
			if name != "no lookup" {
				c.wantCode(protocol.CodeState, protocol.MethodTVLookup, protocol.TVCode{Code: tv.Code})
			}
			only := tvtest.Code(2, make([]byte, 32), make([]byte, 16), 303)
			c.wantCode(protocol.CodeBadRequest, protocol.MethodTVAsk, protocol.TVAskParams{Code: only, LANOnly: true})
			lan := protocol.TVAskParams{Code: tv.Code, LANOnly: true}
			if plan := c.askTV(lan); plan.Relays != nil || len(plan.Addresses) != 1 {
				t.Errorf("the plan: %+v", plan)
			}
			if tv.Bytes.Load() != 0 {
				t.Errorf("%d bytes were sent before the yes", tv.Bytes.Load())
			}
			st := c.untilTV(c.sendTV(lan), "the end", isTV(protocol.TVTaken))
			if st.Outcome != protocol.TVRefused {
				t.Errorf("the end: %+v", st)
			}
		})
	}
}
