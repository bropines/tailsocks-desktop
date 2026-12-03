package admin

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

type timer struct {
	wait    time.Duration
	run     func()
	stopped bool
}

// checked is a console whose timers only run when a test wants it.
type checked struct {
	*console
	timers []*timer
	told   int
}

func newChecked(t *testing.T, p protocol.AdminProfileParams) *checked {
	c := &checked{console: newConsole(t, p)}
	c.after = func(d time.Duration, f func()) func() bool {
		one := &timer{wait: d, run: f}
		c.timers = append(c.timers, one)
		return func() bool { one.stopped = true; return true }
	}
	c.Changed = func() {
		c.told++
		c.Found() // the snapshot: nothing may hold the lock now
	}
	c.api.ok(devicesAll, `{"devices":[]}`)
	c.api.ok("GET "+usersAt, `{"users":[]}`)
	c.api.ok("GET "+keysAt, `{"keys":[]}`)
	c.api.ok("GET "+ownAt, `{"id":"kAPI1CNTRL","keyType":"api","expires":"2027-01-01T00:00:00Z"}`)
	return c
}

func (c *checked) set(on bool) error {
	_, err := c.SetChecks(protocol.AdminChecksParams{Profile: c.id, On: on})
	return err
}

func (c *checked) on() {
	c.t.Helper()
	if err := c.set(true); err != nil {
		c.t.Fatal(err)
	}
}

// next runs the timer that waits. There must be exactly one.
func (c *checked) next() {
	c.t.Helper()
	waits := slices.DeleteFunc(slices.Clone(c.timers), func(one *timer) bool { return one.stopped })
	if len(waits) != 1 {
		c.t.Fatalf("%d timers wait", len(waits))
	}
	c.timers = nil
	if one := waits[0]; one.wait < checkEvery || one.wait > checkEvery+checkSpread {
		c.t.Errorf("a check after %v", one.wait)
	} else {
		c.later(one.wait)
		one.run()
	}
}

// stopped fails if anything could still be sent. Not even the last timer may
// send something.
func (c *checked) stopped(why string) {
	c.t.Helper()
	c.api.paths()
	state := c.profile().Checks
	if state == nil || state.Stopped != why || state.Next != 0 {
		c.t.Errorf("not stopped by %q: %+v", why, state)
	}
	for _, one := range c.timers {
		if !one.stopped {
			c.t.Error("a timer waits")
		}
		one.run()
	}
	c.timers = nil
	if paths := c.api.paths(); len(paths) != 0 {
		c.t.Errorf("it has sent %v", paths)
	}
}

func waitingDevice(id string) string { return `{"nodeId":"` + id + `","name":"a","authorized":false}` }

func TestChecksAreOffAndReadOnlyTheLists(t *testing.T) {
	c := newChecked(t, protocol.AdminProfileParams{Kind: kindToken, Writable: true})
	if c.profile().Checks != nil || len(c.timers) != 0 || c.Found() != nil {
		t.Fatal("they are on for a new profile")
	}
	c.on()
	if paths := c.api.paths(); len(paths) != 0 {
		t.Errorf("turning them on has sent %v", paths)
	}
	if state := c.profile().Checks; state.Next < c.now().Add(checkEvery).Unix() || state.Stopped != "" || c.told == 0 {
		t.Errorf("%+v", state)
	}
	c.next()
	same(t, "requests", c.api.paths(), []string{
		"GET /api/v2/tailnet/-/devices?fields=all", "GET " + usersAt + "?type=all", "GET " + keysAt + "?all=true", "GET " + ownAt,
	})
	state := c.profile().Checks
	if state.At != c.now().Unix() || len(state.Unknown) != 0 || state.Waiting != 0 || len(c.direct) == 0 {
		t.Errorf("%+v", state)
	}
	same(t, "found", c.Found(), []protocol.AdminFound{{Profile: c.id, Name: "Test"}})
	if len(c.lists) != 0 {
		t.Error("a check has changed the lists of the pages")
	}

	// Not even a mistake in the code can change something.
	s, err := c.session(c.id)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.WithValue(context.Background(), wayOnly{}, c.checks[c.id].way)
	_, err = s.write(ctx, tsDeleteDevice, request{args: []string{"nA"}})
	wantCode(t, err, protocol.CodeAdminReadOnly)
	if paths := c.api.paths(); len(paths) != 0 {
		t.Errorf("%v", paths)
	}

	if err := c.set(false); err != nil || c.profile().Checks != nil || c.Found() != nil {
		t.Errorf("%+v, %v", c.profile(), err)
	}
	for _, one := range c.timers {
		if one.run(); !one.stopped {
			t.Error("a timer waits")
		}
	}
	if paths := c.api.paths(); len(paths) != 0 {
		t.Errorf("after turning them off: %v", paths)
	}
}

// Each thing is news once, also if it could not be read in between.
func TestNewsAreCountedOnce(t *testing.T) {
	c := newChecked(t, protocol.AdminProfileParams{Kind: kindToken})
	c.api.ok(devicesAll, `{"devices":[`+waitingDevice("nSEEN")+`]}`)
	c.attention(true) // the user sees it
	c.on()
	wants := func(what string, news, waiting int, unknown ...string) {
		t.Helper()
		found, state := c.Found()[0], c.profile().Checks
		if found.News != news || found.Waiting != waiting || state.Waiting != waiting || !slices.Equal(state.Unknown, unknown) {
			t.Errorf("%s: %+v, %+v", what, found, state)
		}
	}
	c.next()
	wants("the user has seen it", 0, 1)
	c.api.ok(devicesAll, `{"devices":[`+waitingDevice("nSEEN")+`,`+waitingDevice("nNEW")+`]}`)
	c.next()
	wants("one is new", 1, 2)
	c.next()
	wants("the same two", 1, 2)

	c.api.on(devicesAll, answer{status: 403})
	c.next()
	wants("nobody knows", 1, 0, "devices")
	c.api.ok(devicesAll, `{"devices":[`+waitingDevice("nSEEN")+`,`+waitingDevice("nNEW")+`]}`)
	c.next()
	wants("they are still there", 1, 2)
	c.api.ok(devicesAll, `{"devices":[5]}`)
	c.next()
	wants("some are not known", 1, 0, "devices")

	c.api.ok(devicesAll, `{"devices":[`+waitingDevice("nSEEN")+`]}`)
	c.next()
	c.api.ok(devicesAll, `{"devices":[`+waitingDevice("nSEEN")+`,`+waitingDevice("nNEW")+`]}`)
	c.next()
	wants("it was gone", 2, 2)

	// What nobody has to decide is not counted.
	c.api.ok(devicesAll, `{"devices":[{"nodeId":"n","name":"a","authorized":true,"updateAvailable":true,"advertisedRoutes":["0.0.0.0/0"],"enabledRoutes":[]}]}`)
	c.next()
	wants("only an update and a route", 2, 0)
	if text := text(t, c.Found()); strings.Contains(text, "nNEW") || strings.Contains(text, "nSEEN") {
		t.Error(text)
	}
}

func TestChecksNeedTheSameWay(t *testing.T) {
	guard := func(id, node string) protocol.Account {
		return protocol.Account{ID: id, Name: id, Options: protocol.Options{KillSwitch: true}, Prefs: &protocol.Prefs{}, ExitNode: node}
	}
	plain := guard("a1", "")
	plain.Options.KillSwitch = false
	for name, test := range map[string]struct{ before, after []protocol.Account }{
		"a question is new":        {nil, []protocol.Account{guard("a1", "nEXIT")}},
		"a question is gone":       {[]protocol.Account{guard("a1", "nEXIT")}, []protocol.Account{guard("a1", "")}},
		"a kill switch is on now":  {[]protocol.Account{plain}, []protocol.Account{guard("a1", "")}},
		"a kill switch is off now": {[]protocol.Account{guard("a1", "")}, []protocol.Account{plain}},
	} {
		c := newChecked(t, protocol.AdminProfileParams{Kind: kindToken})
		c.host.set(test.before...)
		if ask := c.profile().Ask; ask != nil {
			if _, err := c.Allow(c.id, ask.Key); err != nil {
				t.Fatal(err)
			}
		}
		c.on()
		c.host.set(test.after...)
		c.timers[0].run() // before anybody looks at the page
		if paths := c.api.paths(); len(paths) != 0 || len(c.direct) != 0 {
			t.Errorf("%s: it has sent %v", name, paths)
		}
		c.stopped(protocol.AdminStopWay)
		// The old way again is no yes.
		c.host.set(test.before...)
		c.stopped(protocol.AdminStopWay)
	}

	// The page notices it too, and then the timer does nothing.
	c := newChecked(t, protocol.AdminProfileParams{Kind: kindToken})
	c.on()
	c.host.set(guard("a1", ""))
	c.stopped(protocol.AdminStopWay)
	c.host.set()
	c.stopped(protocol.AdminStopWay)
	c.on()
	c.next()
	if len(c.api.paths()) == 0 {
		t.Error("CONTROL: after the new yes they run again")
	}

	// They never start while there is a question.
	c = newChecked(t, protocol.AdminProfileParams{Kind: kindToken})
	c.host.set(guard("a1", "nEXIT"))
	wantCode(t, c.set(true), protocol.CodeAdminAsk)
	if c.profile().Checks != nil || len(c.timers) != 0 {
		t.Errorf("%+v", c.profile())
	}
	if _, err := c.Allow(c.id, c.profile().Ask.Key); err != nil {
		t.Fatal(err)
	}
	c.on()
	c.next()
	if len(c.api.paths()) == 0 {
		t.Error("CONTROL: the user has answered")
	}
	c.host.set(guard("a1", "nEXIT"), guard("a2", "nEXIT")) // another question
	c.stopped(protocol.AdminStopWay)
}

// A direct connection, and that of an account, goes through TUN if it is on.
// Without it, it would go around its exit node.
func TestChecksNeedTheSameTUN(t *testing.T) {
	for _, now := range []string{"", "another exit node", "?"} {
		c := newChecked(t, protocol.AdminProfileParams{Kind: kindToken})
		c.host.setTUN("on")
		c.on()
		c.next()
		if len(c.api.paths()) == 0 {
			t.Fatal("CONTROL: they run through TUN")
		}
		direct := len(c.direct)
		c.host.setTUN(now)
		c.timers[0].run()
		if paths := c.api.paths(); len(paths) != 0 || len(c.direct) != direct {
			t.Errorf("%q: it has sent %v, and connected to %v", now, paths, c.direct[direct:])
		}
		c.stopped(protocol.AdminStopWay)
		c.host.setTUN("on")
		c.stopped(protocol.AdminStopWay)
		// What somebody asks for now needs no other yes.
		if _, err := c.devices(true); err != nil {
			t.Errorf("CONTROL: %v", err)
		}
	}
	c := newChecked(t, protocol.AdminProfileParams{Kind: kindToken})
	c.host.setTUN("?")
	wantCode(t, c.set(true), protocol.CodeState)
	if c.profile().Checks != nil || len(c.timers) != 0 {
		t.Errorf("%+v", c.profile())
	}
}

// Between two requests of one check.
func TestAWayThatChangesDuringACheck(t *testing.T) {
	c := newChecked(t, protocol.AdminProfileParams{Kind: kindToken})
	c.on()
	plain, dial := protocol.Account{ID: "a1", Options: protocol.Options{KillSwitch: true}, Prefs: &protocol.Prefs{}}, c.Console.dial
	c.Console.dial = func(ctx context.Context, network, addr string) (conn net.Conn, err error) {
		conn, err = dial(ctx, network, addr)
		c.host.set(plain) // it needs no question, but it is another state
		return conn, err
	}
	c.next()
	if paths := c.api.paths(); len(paths) != 1 {
		t.Errorf("%v", paths)
	}
	if c.profile().Ask != nil {
		t.Error("CONTROL: there is no question")
	}
	c.stopped(protocol.AdminStopWay)
}

func TestAnAccountIsOnlyAWay(t *testing.T) {
	c := newChecked(t, protocol.AdminProfileParams{Kind: kindToken})
	c.host.set(protocol.Account{ID: "a1", Name: "Home"})
	if _, err := c.Save(protocol.AdminProfileParams{Profile: c.id, Name: "Test", Kind: kindToken, Via: "a1"}); err != nil {
		t.Fatal(err)
	}
	c.on()
	c.next()
	if len(c.host.via) == 0 || len(c.direct) != 0 {
		t.Errorf("%v, and directly %v", c.host.via, c.direct)
	}
	// Without its exit node, or with another one, it is another way.
	for _, node := range []string{"nEXIT", "nOTHER", ""} {
		c.on()
		c.host.set(protocol.Account{ID: "a1", Name: "Home", ExitNode: node, Prefs: &protocol.Prefs{}})
		c.stopped(protocol.AdminStopWay)
	}
	c.on()
	c.host.set()
	c.stopped(protocol.AdminStopWay)
	if len(c.direct) != 0 {
		t.Errorf("directly: %v", c.direct)
	}
}

func TestChecksStopAfterErrors(t *testing.T) {
	c := newChecked(t, protocol.AdminProfileParams{Kind: kindToken})
	c.on()
	fail := func() { c.api.on(devicesAll, answer{status: 502, body: "bad gateway"}) }
	for _, good := range []bool{false, false, true, false, false} {
		c.api.ok(devicesAll, `{"devices":[]}`)
		if !good {
			fail()
		}
		c.api.paths()
		c.next()
		paths, state := c.api.paths(), c.profile().Checks
		if state.Stopped != "" || (state.Error == "") != good {
			t.Errorf("%+v", state)
		}
		if !good && len(paths) != 1 {
			t.Errorf("nothing is sent again, and nothing after an error: %v", paths)
		}
	}
	if len(c.slept) != 0 {
		t.Errorf("it has waited to send something again: %v", c.slept)
	}
	c.next()
	if state := c.profile().Checks; !strings.Contains(state.Error, "502") {
		t.Errorf("%+v", state)
	}
	c.stopped(protocol.AdminStopErrors)
	c.on()
	if state := c.profile().Checks; state.Stopped != "" || state.Error != "" || state.Next == 0 {
		t.Errorf("%+v", state)
	}

	// If nothing can be read, this is an error too.
	for _, path := range []string{devicesAll, "GET " + usersAt, "GET " + keysAt} {
		c.api.on(path, answer{status: 403})
	}
	c.next()
	if state := c.profile().Checks; !strings.Contains(state.Error, "403") {
		t.Errorf("%+v", state)
	}

	// Without the token nothing else can work. That is news, once.
	c.api.on(devicesAll, answer{status: 401})
	c.next()
	if found := c.Found()[0]; found.News != 1 || found.Waiting != 1 {
		t.Errorf("%+v", found)
	}
	c.stopped(protocol.AdminStopRefused)
	c.on()
	c.next()
	if found := c.Found()[0]; found.News != 1 {
		t.Errorf("%+v", found)
	}
}

// The yes is only in memory, and belongs to one state of the profile.
func TestANewLayerOrProfileHasNoYes(t *testing.T) {
	c := newChecked(t, protocol.AdminProfileParams{Kind: kindToken})
	c.on()
	b, err := os.ReadFile(filepath.Join(c.dir, "profiles.json"))
	if err != nil || !strings.Contains(string(b), `"checks": true`) && !strings.Contains(string(b), `"checks":true`) {
		t.Errorf("%s, %v", b, err)
	}
	other := New(filepath.Dir(c.dir), c.host, []string{})
	other.after = func(time.Duration, func()) func() bool { t.Error("a new layer has started them"); return nil }
	all, err := other.Profiles()
	if err != nil || all.Profiles[0].Checks == nil || all.Profiles[0].Checks.Stopped != protocol.AdminStopStart {
		t.Errorf("%+v, %v", all, err)
	}

	save := protocol.AdminProfileParams{Profile: c.id, Name: "Other", Kind: kindToken}
	for name, change := range map[string]func() error{
		"another token": func() error { _, err := c.SetSecret(c.id, apiToken); return err },
		"another name":  func() error { _, err := c.Save(save); return err },
	} {
		c.on()
		if err := change(); err != nil {
			t.Fatal(err)
		}
		if state := c.profile().Checks; state == nil || state.Stopped != protocol.AdminStopStart {
			t.Errorf("%s: %+v", name, state)
		}
		c.stopped(protocol.AdminStopStart)
	}
	save.Tailnet = "T1CNTRL"
	if _, err := c.Save(save); err != nil || c.profile().Checks != nil {
		t.Errorf("for another tailnet they are on: %+v, %v", c.profile(), err)
	}
	wantCode(t, c.set(true), protocol.CodeAdminNoSecret)
}
