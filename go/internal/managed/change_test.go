package managed

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/integ"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// The cases are those of Android's appctr/remote_guard_test.go, and those of
// what is stricter here.

const tablet = "100.64.0.4" // of the user, like the phone

// fakeSettings are those of the account.
type fakeSettings struct {
	op       chan struct{} // like Instance.op, with one place
	stopped  bool
	profiles Profiles
	sw       Switch
	values   map[string]Value
	tried    []Value // also what was refused
	writes   []Value
	readErr  error
	onWrite  func() error // before it, without mu. An error refuses it
	late     error        // an error although it was made
	becomes  *Value       // what Write sets instead
	nodes    []ExitNode

	shields, connector bool
	checkCtx           bool  // a write needs one that is not over
	last               Value // see State
	// oldCore is a tailscaled without patch 99l: it makes a write without
	// looking at its condition.
	oldCore bool
	conds   int // writes with a condition

	relays    int
	relaysErr error
}

func newSettings() fakeSettings {
	return fakeSettings{
		op: make(chan struct{}, 1), profiles: Profiles{"p1", []string{"p1"}}, sw: SwitchOff,
		values: map[string]Value{
			KeyExitNode: {}, KeyDNS: {Text: "true"}, KeyRoutes: {Text: "false"}, KeyLAN: {Text: "true"},
			KeyOfferExit: {Text: "true"}, KeyOfferNets: {Text: "10.0.0.0/8"},
		},
		nodes: []ExitNode{
			{ID: "nA", Name: "berlin", Online: true}, {ID: "nB", Name: "oslo", Online: true}, {ID: "nGONE", Name: "rome"},
		},
	}
}

func (h *fakeHost) Lock(ctx context.Context) (func(), error) {
	select {
	case h.op <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.stopped {
		<-h.op
		return nil, ErrStopped
	}
	return func() { <-h.op }, nil
}

func (h *fakeHost) locked() {
	if len(h.op) == 0 {
		panic("this needs Host.Lock")
	}
}

func (h *fakeHost) Profiles(context.Context) (Profiles, error) {
	h.locked()
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.profiles, nil
}

func (h *fakeHost) Switch() Switch {
	h.locked()
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.sw
}

// state needs mu. With the connector, single addresses are not read.
func (h *fakeHost) state(key string) State {
	s := State{Value: h.values[key], Last: h.last}
	s.Exit, s.Shields, s.Connector, s.Nets = h.values[KeyExitNode], h.shields, h.connector, h.values[KeyOfferNets].Text
	s.LAN, s.Routes, s.DNS = h.values[KeyLAN].Text == "true", h.values[KeyRoutes].Text == "true", h.values[KeyDNS].Text == "true"
	if key == KeyOfferNets && h.connector {
		s.Value.Text = strings.Join(slices.DeleteFunc(nets(s.Value), func(n string) bool { return strings.HasSuffix(n, "/32") }), ",")
	}
	return s
}

func (h *fakeHost) Read(_ context.Context, key string) (State, error) {
	h.locked()
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.state(key), h.readErr
}

// write is one step. The hook is what another client does right before it.
// The condition is checked in the same step as the change, after the hook.
func (h *fakeHost) write(ctx context.Context, key string, v Value, cond *Cond, set func()) (State, error) {
	if h.checkCtx && ctx.Err() != nil {
		return State{}, ctx.Err()
	}
	h.locked()
	h.mu.Lock()
	hook := h.onWrite
	h.tried = append(h.tried, v)
	h.mu.Unlock()
	if hook != nil {
		if err := hook(); err != nil {
			return State{}, err
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if cond != nil {
		h.conds++
		if !h.oldCore && (cond.Profile != h.profiles.Now || cond.State != h.state(key)) {
			return State{}, ErrChanged
		}
	}
	set()
	h.writes = append(h.writes, h.values[key])
	return h.state(key), h.late
}

func (h *fakeHost) Write(ctx context.Context, key string, v Value, cond *Cond) (State, error) {
	return h.write(ctx, key, v, cond, func() {
		if h.becomes != nil {
			v = *h.becomes
		}
		if h.values[key] = v; key == KeyExitNode && v == (Value{}) {
			h.last = Value{}
		}
	})
}

func (h *fakeHost) ClearExitNode(ctx context.Context, cond *Cond) (State, error) {
	return h.write(ctx, KeyExitNode, Value{}, cond, func() {
		if h.values[KeyExitNode].Node != "" {
			h.last, h.values[KeyExitNode] = h.values[KeyExitNode], Value{}
		}
	})
}

func (h *fakeHost) Settings(context.Context) (map[string]string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := map[string]string{}
	for key, v := range h.values {
		if key != KeyExitNode {
			out[key] = v.Text
		}
	}
	return out, h.readErr
}

func (h *fakeHost) ReconnectRelays(context.Context) error {
	h.locked()
	h.mu.Lock()
	defer h.mu.Unlock()
	h.relays++
	return h.relaysErr
}

func (h *fakeHost) ExitNodes(context.Context) ([]ExitNode, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.nodes, nil
}

// withoutCondition makes it a tailscaled without patch 99l. There what it
// answers is all that shows a change by another client right before a write.
func (r *rig) withoutCondition() { r.host.set(func() { r.host.oldCore = true }) }

func (r *rig) agree() {
	r.t.Helper()
	if err := r.m.Agree(r.m.Page("").Offers.Same); err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) allowGuests() {
	r.t.Helper()
	if err := r.m.SetGuestExit(true, r.m.Page("").Offers.GuestExit); err != nil {
		r.t.Fatal(err)
	}
}

// changing has one owner's token and what the user has agreed to.
func changing(t testing.TB) (r *rig, token string) {
	r = newRig(t)
	r.host.callers[tablet] = Caller{Node: "nTABLET", Key: "nodekey:4", User: 1, Login: "me@example.com", Name: "my-tablet"}
	r.agree()
	return r, r.pair(phone)
}

func (r *rig) choose(from, token, id string) reply {
	return r.call(from, "POST", "/v1/exit-node", token, fmt.Sprintf(`{"id":%q,"guard":true}`, id))
}

func (r *rig) confirm(from, token, id string) reply {
	return r.call(from, "POST", "/v1/confirm", token, fmt.Sprintf(`{"id":%q}`, id))
}

// guard is the one of an answer.
func (r *rig) guard(a reply) (id string, seconds, after float64) {
	r.t.Helper()
	g, _ := a.body["guard"].(map[string]any)
	id, _ = g["id"].(string)
	seconds, _ = g["seconds"].(float64)
	if left, ok := g["left"].(float64); ok {
		seconds = left
	}
	after, _ = g["after"].(float64)
	if id == "" || g["key"] != KeyExitNode {
		r.t.Fatalf("no guard: %d %s, %v", a.status, a.raw, a.err)
	}
	return id, seconds, after
}

func (r *rig) exitNode() Value {
	r.host.mu.Lock()
	defer r.host.mu.Unlock()
	return r.host.values[KeyExitNode]
}

func (r *rig) setExitNode(v Value) { r.host.set(func() { r.host.values[KeyExitNode] = v }) }

func (r *rig) wantExitNode(what string, want Value) {
	r.t.Helper()
	if got := r.exitNode(); got != want {
		r.t.Errorf("%s: the exit node is %+v, not %+v", what, got, want)
	}
}

// settled waits until an undo that is due has ended.
func (r *rig) settled(what string) {
	r.t.Helper()
	r.m.tick()
	for end := time.Now().Add(10 * time.Second); r.m.View().Change != nil; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			r.t.Fatalf("%s: the change is still open: %+v", what, r.m.View().Change)
		}
	}
}

func (r *rig) recorded() string {
	b, _ := os.ReadFile(r.m.changePath)
	return string(b)
}

// It is kept only by the same device with the same token, after it has had
// time to take effect, and once.
func TestChangeConfirmed(t *testing.T) {
	r, token := changing(t)
	r.setExitNode(Value{Node: "nA"})
	other := r.pair(tablet)
	a := r.choose(phone, token, "nB")
	id, left, after := r.guard(a)
	if !a.is(200, "") || left != 60 || after != 5 {
		t.Fatalf("the change: %s", a.raw)
	}
	r.wantExitNode("changed", Value{Node: "nB"})
	if c := r.m.View().Change; c == nil || c.ID != id || c.Old != "nA" || c.New != "nB" || c.Name != "my-phone" || c.Class != "owner" || c.Left != 60 {
		t.Errorf("what the user sees: %+v", c)
	}
	if n := r.m.View().Notices[0]; n.Op != protocol.ManagedExitNode || n.Detail != "oslo" || !n.OK {
		t.Errorf("the notice: %+v", n)
	}
	st := r.call(phone, "GET", "/v1/status", token, "")
	if got, left, after := r.guard(st); got != id || left != 60 || after != 5 {
		t.Errorf("its status: %s", st.raw)
	}
	if st := r.call(tablet, "GET", "/v1/status", other, ""); st.body["guard"] != nil {
		t.Errorf("another device sees it: %s", st.raw)
	}

	if a := r.confirm(phone, token, id); !a.is(409, "too_early") || a.body["after"] != 5.0 {
		t.Errorf("at once: %s", a.raw)
	}
	r.clock.advance(6 * time.Second)
	r.want("another ID", r.confirm(phone, token, "gother"), 404, "not_found")
	r.want("another device", r.confirm(tablet, other, id), 404, "not_found")
	r.want("another device with the token", r.confirm(tablet, token, id), 401, "unauthorized")
	r.want("another token", r.confirm(phone, other, id), 401, "unauthorized")
	r.want("an unknown field", r.call(phone, "POST", "/v1/confirm", token, fmt.Sprintf(`{"id":%q,"key":"x"}`, id)), 400, "bad_request")
	if r.m.View().Change == nil {
		t.Fatal("it is not open any more")
	}
	r.want("the confirmation", r.confirm(phone, token, id), 200, "")
	r.want("again", r.confirm(phone, token, id), 404, "not_found")
	if r.m.View().Change != nil || r.recorded() != "" || !r.logged("confirmed exit_node") {
		t.Errorf("after it: %+v, %q, %q", r.m.View().Change, r.recorded(), r.ops())
	}
	r.clock.advance(time.Hour)
	r.m.tick()
	r.restart()
	r.m.Wake()
	r.settled("confirmed")
	r.wantExitNode("later", Value{Node: "nB"})
}

// Each old value comes back as it was, and in one step.
func TestChangeUndone(t *testing.T) {
	for name, old := range map[string]Value{
		"none": {}, "an ID": {Node: "nA"}, "one that is gone": {Node: "nLONGGONE"}, "an IP": {IP: "100.64.0.9"},
		"auto": {Node: "nA", Auto: "any"}, "auto that waits": {Node: "auto:any", Auto: "any"},
	} {
		t.Run(name, func(t *testing.T) {
			r, token := changing(t)
			r.setExitNode(old)
			id, _, _ := r.guard(r.choose(phone, token, "nB"))
			r.clock.advance(guardTime - time.Second)
			r.m.tick()
			r.clock.set(func(c *fakeClock) { c.now = c.now.Add(time.Hour) }) // not its clock
			r.m.tick()
			r.wantExitNode("before its time", Value{Node: "nB"})
			r.clock.advance(time.Second)
			r.want("too late", r.confirm(phone, token, id), 404, "not_found")
			r.settled(name)
			r.wantExitNode("undone", old)
			if len(r.host.writes) != 2 || r.recorded() != "" || !r.logged("reverted not_confirmed: exit_node") {
				t.Errorf("%+v, %q, %q", r.host.writes, r.recorded(), r.ops())
			}
			if n := r.m.View().Notices[0]; n.Op != protocol.ManagedReverted || !n.OK {
				t.Errorf("the notice: %+v", n)
			}
		})
	}
}

// Nobody has to ask for it: its own clock also sees that the computer slept.
func TestChangeUndoneAlone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		synctest.Wait()
		r.agree()
		token := r.pair(phone)
		r.guard(r.choose(phone, token, "nB"))
		time.Sleep(10 * time.Second)
		synctest.Wait()
		r.wantExitNode("its clock stands still", Value{Node: "nB"})
		r.clock.advance(guardTime)
		time.Sleep(2 * time.Second)
		synctest.Wait()
		r.wantExitNode("after the sleep", Value{})
		r.m.Close()
		<-r.served
	})
}

// What is needed for the undo is on the disk before the change. Without it
// there is no change.
func TestChangeIsRecordedFirst(t *testing.T) {
	r, token := changing(t)
	r.setExitNode(Value{Node: "auto:any", Auto: "any"})
	var then record
	r.host.set(func() {
		r.host.onWrite = func() error { return json.Unmarshal([]byte(r.recorded()), &then) }
	})
	r.want("the change", r.choose(phone, token, "nB"), 200, "")
	if then.Old != (Value{Node: "auto:any", Auto: "any"}) || then.New != (Value{Node: "nB"}) || then.Profile != "p1" || then.Switch != SwitchOff {
		t.Errorf("the record at the change: %+v", then)
	}
	if strings.Contains(r.recorded(), token) {
		t.Error("the token is in it")
	}

	for name, change := range map[string]func(r *rig){
		"the record cannot be written": func(r *rig) {
			r.m.writeFile = func(string, *record) error { return errors.New("no space") }
		},
		"the old value is not known":   func(r *rig) { r.host.readErr = errors.New("busy") },
		"the profile is not known":     func(r *rig) { r.host.profiles = Profiles{} },
		"the account does not run":     func(r *rig) { r.host.stopped = true },
		"an unreadable earlier record": func(r *rig) { r.m.changeLost = errors.New("damaged") },
	} {
		t.Run(name, func(t *testing.T) {
			r, token := changing(t)
			r.setExitNode(Value{Node: "nA"})
			change(r)
			a := r.choose(phone, token, "nB")
			if a.status < 500 || !strings.Contains(a.raw, "nothing was changed") {
				t.Errorf("%d %s", a.status, a.raw)
			}
			if len(r.host.writes) > 0 || r.m.View().Change != nil || r.recorded() != "" {
				t.Errorf("%+v, %+v, %q", r.host.writes, r.m.View().Change, r.recorded())
			}
		})
	}
}

// After a restart nobody can confirm it. It is undone once the user runs the
// account, not before, and nothing else gets in front of it.
func TestChangeUndoneAfterARestart(t *testing.T) {
	r, token := changing(t)
	r.setExitNode(Value{Node: "auto:any", Auto: "any"})
	id, _, _ := r.guard(r.choose(phone, token, "nB"))
	r.clock.advance(10 * time.Second)
	r.host.set(func() { r.host.stopped = true })
	r.restart()
	r.m.tick()
	if c := r.m.View().Change; c == nil || !c.Waits || c.Left != 0 || c.Problem != "" {
		t.Errorf("without the account: %+v", c)
	}
	r.wantExitNode("without the account", Value{Node: "nB"})
	r.host.set(func() { r.host.stopped = false })
	r.want("the old confirmation", r.confirm(phone, token, id), 404, "not_found")
	r.want("another change", r.choose(phone, token, "nA"), 409, "guard_pending")
	if err := r.m.Undo(t.Context(), "gother"); err == nil {
		t.Error("another one was undone")
	}
	r.m.Wake()
	r.settled("the account runs")
	r.wantExitNode("undone", Value{Node: "auto:any", Auto: "any"})
	if !r.logged("reverted restarted: exit_node") || r.recorded() != "" {
		t.Errorf("%q, %q", r.ops(), r.recorded())
	}
	r.want("the next change", r.choose(phone, token, "nA"), 200, "")
}

// The same after the last layer has ended between the record and the change,
// or between the undo and its end.
func TestChangeCutShort(t *testing.T) {
	r, token := changing(t)
	r.setExitNode(Value{Node: "nA"})
	r.want("the change", r.choose(phone, token, "nB"), 200, "")
	r.setExitNode(Value{Node: "nA"})
	r.restart()
	r.settled("nothing to undo")
	if len(r.host.writes) != 1 || r.recorded() != "" {
		t.Errorf("%+v, %q", r.host.writes, r.recorded())
	}

	// The second change of a device was recorded but not made.
	id, _, _ := r.guard(r.choose(phone, token, "nB"))
	r.host.set(func() { r.host.onWrite = func() error { r.m.Close(); return errors.New("ended") } })
	r.choose(phone, token, "")
	r.host.set(func() { r.host.onWrite = nil })
	if !strings.Contains(r.recorded(), `"before"`) || strings.Contains(r.recorded(), id) {
		t.Fatalf("the record: %s", r.recorded())
	}
	r.wantExitNode("only the first one was made", Value{Node: "nB"})
	<-r.served
	r.start(true)
	r.settled("the first one")
	r.wantExitNode("undone", Value{Node: "nA"})
}

// Whatever ends what the device may do also undoes its change, once nothing
// else runs. What comes back meanwhile does not keep it.
func TestChangeEnds(t *testing.T) {
	for name, end := range map[string]func(r *rig){
		dueUnpaired: func(r *rig) {
			if err := r.m.Remove("nPHONE"); err != nil {
				t.Error(err)
			}
		},
		dueOff:                            func(r *rig) { r.m.Off(); r.m.On() },
		dueOff + " all":                   func(r *rig) { r.m.End() },
		dueOff + " signed out":            func(r *rig) { r.m.Clear() },
		dueUnpaired + " and paired again": func(r *rig) { r.pair(phone) },
	} {
		t.Run(name, func(t *testing.T) {
			r, token := changing(t)
			r.setExitNode(Value{Node: "nA"})
			r.want("the change", r.choose(phone, token, "nB"), 200, "")
			r.host.op <- struct{}{} // another operation
			end(r)
			r.wantExitNode("while another operation runs", Value{Node: "nB"})
			if c := r.m.View().Change; c == nil || c.Left != 0 {
				t.Errorf("the view: %+v", c)
			}
			<-r.host.op
			r.settled(name)
			r.wantExitNode("undone", Value{Node: "nA"})
			why, _, _ := strings.Cut(name, " ")
			if !r.logged("reverted "+why+": exit_node") || r.recorded() != "" {
				t.Errorf("%q, %q", r.ops(), r.recorded())
			}
		})
	}
	// By the device itself.
	r, token := changing(t)
	r.want("the change", r.choose(phone, token, "nB"), 200, "")
	r.want("unpair", r.call(phone, "POST", "/v1/unpair", token, "{}"), 200, "")
	r.settled("unpaired")
	r.wantExitNode("undone", Value{})

	// The time of a guest ends while its change is open.
	r, _ = changing(t)
	guest := r.pair(friend)
	r.allowGuests()
	r.clock.advance(guestTime - 10*time.Second)
	r.want("a guest's change", r.choose(friend, guest, "nB"), 200, "")
	r.clock.advance(10 * time.Second)
	r.settled("its time is over")
	r.wantExitNode("undone", Value{})
	if !r.logged("reverted " + dueUnpaired) {
		t.Errorf("%q", r.ops())
	}
}

// A change that is just being made when its right ends is undone after it.
func TestChangeEndsWhileItIsMade(t *testing.T) {
	r, token := changing(t)
	r.host.set(func() {
		r.host.onWrite = func() error {
			r.host.set(func() { r.host.onWrite = nil })
			if err := r.m.Keep(r.t.Context(), r.m.View().Change.ID); err == nil {
				t.Error("it was kept before it was made")
			}
			if err := r.m.Remove("nPHONE"); err != nil {
				t.Error(err)
			}
			return nil
		}
	})
	r.choose(phone, token, "nB") // its connection has ended
	r.settled("made")
	r.wantExitNode("undone", Value{})
	if len(r.host.writes) != 2 {
		t.Errorf("the writes: %+v", r.host.writes)
	}
}

// What ends while the device is asked about again means that nothing is
// changed.
func TestChangeIsCheckedAgain(t *testing.T) {
	for name, change := range map[string]func(r *rig){
		"off":             func(r *rig) { r.m.mu.Lock(); r.m.on = false; r.m.mu.Unlock() },
		"off and on":      func(r *rig) { r.m.mu.Lock(); r.m.epoch++; r.m.mu.Unlock() },
		"removed":         func(r *rig) { r.m.mu.Lock(); r.m.store.remove("nPHONE"); r.m.mu.Unlock() },
		"another key":     func(r *rig) { r.host.change(phone, func(c *Caller) { c.Key = "nodekey:9" }) },
		"another user":    func(r *rig) { r.host.change(phone, func(c *Caller) { c.User = 2 }) },
		"tags":            func(r *rig) { r.host.change(phone, func(c *Caller) { c.Tagged = true }) },
		"not agreed":      func(r *rig) { r.m.mu.Lock(); r.m.store.data.Access = access{}; r.m.mu.Unlock() },
		"another node":    func(r *rig) { r.host.set(func() { r.host.self.Node = "nOTHER" }) },
		"the control":     func(*rig) {},
		"the kill switch": func(r *rig) { r.host.set(func() { r.host.sw = SwitchOn }) },
	} {
		t.Run(name, func(t *testing.T) {
			r, token := changing(t)
			r.setExitNode(Value{Node: "nA"})
			r.host.op <- struct{}{}
			asked := 0
			r.host.set(func() {
				r.host.onWhoIs = func() {
					if asked++; asked == 2 { // the connection, and the request
						go func() { change(r); <-r.host.op }()
					}
				}
			})
			a := r.choose(phone, token, "")
			if name == "the control" {
				r.want(name, a, 200, "")
				r.wantExitNode(name, Value{})
				return
			}
			if a.status == 200 || a.err != nil {
				t.Errorf("%d %s %v", a.status, a.raw, a.err)
			}
			if len(r.host.writes) > 0 || r.recorded() != "" || r.m.View().Change != nil {
				t.Errorf("%+v, %q", r.host.writes, r.recorded())
			}
		})
	}
}

// The user's choice is final, also the same one, and also if it was not made
// through TailSocks.
func TestUserWins(t *testing.T) {
	integ.Need(t)
	open := func(t *testing.T) (r *rig, id string) {
		r, token := changing(t)
		r.setExitNode(Value{Node: "nA"})
		id, _, _ = r.guard(r.choose(phone, token, "nB"))
		return r, id
	}
	later := func(r *rig, what string, want Value) {
		r.t.Helper()
		if r.m.View().Change != nil || r.recorded() != "" {
			r.t.Errorf("%s: %+v, %q", what, r.m.View().Change, r.recorded())
		}
		r.clock.advance(time.Hour)
		r.m.tick()
		r.restart()
		r.m.Wake()
		r.settled(what)
		r.wantExitNode(what, want)
	}
	for _, keys := range [][]string{{KeyExitNode}, {"accept_dns", KeyExitNode}, nil} {
		r, _ := open(t)
		r.m.Taken(keys...)
		if !r.logged("taken exit_node") {
			t.Errorf("%q", r.ops())
		}
		later(r, fmt.Sprint("the same value, ", keys), Value{Node: "nB"})
	}
	// Another setting takes nothing.
	r, _ := open(t)
	r.m.Taken("accept_dns")
	r.clock.advance(guardTime)
	r.settled("another setting")
	r.wantExitNode("another setting", Value{Node: "nA"})

	r, id := open(t)
	if err := r.m.Keep(r.t.Context(), "gother"); err == nil {
		t.Error("another one was kept")
	}
	if err := r.m.Keep(r.t.Context(), id); err != nil || !r.logged("kept exit_node") {
		t.Errorf("%v, %q", err, r.ops())
	}
	later(r, "kept", Value{Node: "nB"})

	r, id = open(t)
	if err := r.m.Undo(t.Context(), id); err != nil || !r.logged("reverted undone_here: exit_node") {
		t.Errorf("%v, %q", err, r.ops())
	}
	later(r, "undone", Value{Node: "nA"})

	// With "tailscale set", in this layer and in the next one.
	for _, restart := range []bool{false, true} {
		for _, users := range []Value{{Node: "nC"}, {}, {Node: "nB", Auto: "any"}, {IP: "100.64.0.8"}} {
			r, _ = open(t)
			r.setExitNode(users)
			if restart {
				r.restart()
			} else {
				r.clock.advance(guardTime)
			}
			r.settled("changed elsewhere")
			r.wantExitNode(fmt.Sprint("changed elsewhere, ", restart), users)
			if len(r.host.writes) != 1 || !r.logged("taken exit_node") {
				t.Errorf("%+v, %q", r.host.writes, r.ops())
			}
		}
	}
	// And the next change of the device begins with that value.
	r, token := changing(t)
	r.want("the first", r.choose(phone, token, "nB"), 200, "")
	r.setExitNode(Value{Node: "nC"})
	r.want("the second", r.choose(phone, token, "nA"), 200, "")
	r.clock.advance(guardTime)
	r.settled("the second")
	r.wantExitNode("back to the user's", Value{Node: "nC"})
}

// A decision that cannot be recorded is not shown as made, and the change is
// still undone. A user's own change is made in any case.
func TestDecisionNotRecorded(t *testing.T) {
	r, token := changing(t)
	erase := r.m.eraseFile
	r.m.eraseFile = func(string) error { return errors.New("read-only") }
	id, _, _ := r.guard(r.choose(phone, token, "nB"))
	r.clock.advance(6 * time.Second)
	r.want("the confirmation", r.confirm(phone, token, id), 500, "not_saved")
	if err := r.m.Keep(r.t.Context(), id); err == nil || r.m.View().Change == nil || r.recorded() == "" {
		t.Errorf("it was kept: %v, %q", err, r.recorded())
	}
	r.m.Taken(KeyExitNode)
	if v := r.m.View(); v.Change != nil || v.ChangeLost == "" {
		t.Errorf("the user's own change: %+v", v)
	}
	r.m.eraseFile = erase
	r.m.Wake()
	for end := time.Now().Add(10 * time.Second); r.m.View().ChangeLost != ""; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("it is not tried again")
		}
	}
	if r.recorded() != "" {
		t.Errorf("it is still there: %s", r.recorded())
	}
}

// A record that cannot be read is said, and blocks other changes until the
// user has looked at it.
func TestLostRecord(t *testing.T) {
	for name, text := range map[string]string{
		"damaged": "{", "of another version": `{"version":2}`, "not whole": `{"version":1,"id":"g"}`,
	} {
		t.Run(name, func(t *testing.T) {
			r, token := changing(t)
			r.want("a change", r.choose(phone, token, "nB"), 200, "")
			if err := os.WriteFile(r.m.changePath, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
			r.restart()
			r.m.Wake()
			if v := r.m.View(); v.ChangeLost == "" || v.Change != nil {
				t.Errorf("the view: %+v", v)
			}
			r.want("another change", r.choose(phone, token, "nA"), 503, "unavailable")
			r.wantExitNode("nothing is guessed", Value{Node: "nB"})
			if err := r.m.Keep(r.t.Context(), ""); err != nil || r.m.View().ChangeLost != "" {
				t.Errorf("after the user: %v, %q", err, r.m.View().ChangeLost)
			}
			r.want("then another change", r.choose(phone, token, "nA"), 200, "")
		})
	}
}

// With the kill switch, or if it is not known, a device never turns the exit
// node off, and no undo does what the user did not choose with it.
func TestKillSwitch(t *testing.T) {
	integ.Need(t)
	for _, sw := range []Switch{SwitchOn, SwitchUnknown, SwitchOff} {
		r, token := changing(t)
		for _, v := range []Value{{Node: "nA"}, {Node: "auto:any", Auto: "any"}, {IP: "100.64.0.9"}} {
			r.setExitNode(v)
			r.host.set(func() { r.host.sw = sw })
			a := r.choose(phone, token, "")
			if sw != SwitchOff {
				if !a.is(403, "forbidden") || !strings.Contains(a.raw, "kill switch") || !r.logged("denied kill_switch: exit_node") {
					t.Errorf("%v from %+v: %d %s, %q", sw, v, a.status, a.raw, r.ops())
				}
				r.wantExitNode("refused", v)
				if len(r.host.writes) > 0 {
					t.Errorf("the writes: %+v", r.host.writes)
				}
				continue
			}
			r.want("the control", a, 200, "")
			r.wantExitNode("the control", Value{})
			r.clock.advance(guardTime)
			r.settled("the control")
		}
		// Another one can be chosen, and all the time there is one.
		r.setExitNode(Value{Node: "nA"})
		r.host.set(func() { r.host.writes = nil })
		r.want("another exit node", r.choose(phone, token, "nB"), 200, "")
		// Also the second change of the same one can't turn it off.
		if a := r.choose(phone, token, ""); sw != SwitchOff && !a.is(403, "forbidden") {
			t.Errorf("%v, the second change: %d %s", sw, a.status, a.raw)
		}
		r.clock.advance(guardTime)
		r.settled("undone")
		r.wantExitNode("undone", Value{Node: "nA"})
		for _, v := range r.host.writes {
			if sw != SwitchOff && v == (Value{}) {
				t.Errorf("there was no exit node in between: %+v", r.host.writes)
			}
		}
	}

	// The undo of a change from none.
	for _, tt := range []struct {
		before, after Switch
		undone        bool
	}{
		{SwitchOff, SwitchOff, true}, {SwitchOff, SwitchOn, false}, {SwitchOff, SwitchUnknown, false},
		{SwitchOn, SwitchOn, true}, {SwitchOn, SwitchUnknown, false}, {SwitchOn, SwitchOff, true},
		{SwitchUnknown, SwitchOn, false}, {SwitchUnknown, SwitchUnknown, false},
	} {
		for _, restart := range []bool{false, true} {
			r, token := changing(t)
			r.host.set(func() { r.host.sw = tt.before })
			id, _, _ := r.guard(r.choose(phone, token, "nB"))
			r.host.set(func() { r.host.sw = tt.after })
			if restart {
				r.restart()
			}
			err := r.m.Undo(t.Context(), id)
			if tt.undone {
				if err != nil {
					t.Errorf("%+v: %v", tt, err)
				}
				r.wantExitNode(fmt.Sprintf("%+v", tt), Value{})
				continue
			}
			c := r.m.View().Change
			if !errors.Is(err, errProtected) || c == nil || !strings.Contains(c.Problem, "kill switch") || !r.logged("not_reverted exit_node") {
				t.Errorf("%+v: %v, %+v, %q", tt, err, c, r.ops())
			}
			r.wantExitNode(fmt.Sprintf("%+v", tt), Value{Node: "nB"})
			r.m.Taken(KeyExitNode) // the user decides
		}
	}
}

// After a failed undo the change stays, its reason is shown, and it is tried
// again. There is never no exit node instead, as on Android.
func TestUndoFails(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		synctest.Wait()
		r.agree()
		token := r.pair(phone)
		r.setExitNode(Value{Node: "nA"})
		r.host.set(func() { r.host.sw = SwitchOn })
		id, _, _ := r.guard(r.choose(phone, token, "nB"))
		tries := 0
		r.host.set(func() {
			r.host.tried = nil
			r.host.onWrite = func() error { tries++; return errors.New("not one of this device's peers") }
		})
		if err := r.m.Undo(t.Context(), id); err == nil {
			t.Error("no error")
		}
		time.Sleep(10 * time.Minute)
		synctest.Wait()
		if c := r.m.View().Change; c == nil || !strings.Contains(c.Problem, "peers") || tries < 5 || tries > 20 {
			t.Errorf("%+v after %d tries", c, tries)
		}
		r.wantExitNode("it stays", Value{Node: "nB"})
		if slices.ContainsFunc(r.host.tried, func(v Value) bool { return v != Value{Node: "nA"} }) {
			t.Errorf("it tried something else than the old value: %+v", r.host.tried)
		}
		failed := slices.DeleteFunc(r.ops(), func(op string) bool { return op != "not_reverted exit_node" })
		if len(failed) != 1 {
			t.Errorf("the journal: %q", r.ops())
		}
		r.host.set(func() { r.host.onWrite = nil })
		time.Sleep(undoLongest + time.Second)
		synctest.Wait()
		r.wantExitNode("undone", Value{Node: "nA"})
		if len(r.host.writes) != 2 || r.m.View().Change != nil {
			t.Errorf("%+v, %+v", r.host.writes, r.m.View().Change)
		}
		r.m.Close()
		<-r.served
	})
}

// The values are of one profile of tailscaled.
func TestChangeProfile(t *testing.T) {
	open := func() (*rig, string) {
		r, token := changing(t)
		r.setExitNode(Value{Node: "nA"})
		id, _, _ := r.guard(r.choose(phone, token, "nB"))
		return r, id
	}
	// Another profile also says "nB", and that is not the device's.
	for _, now := range []Profiles{{"p2", []string{"p1", "p2"}}, {"", nil}} {
		r, id := open()
		r.host.set(func() { r.host.profiles = now })
		if err := r.m.Undo(t.Context(), id); err == nil || r.m.View().Change == nil {
			t.Errorf("%+v: %v", now, err)
		}
		r.wantExitNode("another profile", Value{Node: "nB"})
		r.host.set(func() { r.host.profiles = Profiles{"p1", []string{"p1", "p2"}} })
		r.settled("the old one")
		r.wantExitNode("the old one", Value{Node: "nA"})
	}
	r, id := open()
	r.host.set(func() { r.host.profiles = Profiles{"p2", []string{"p2"}} })
	if err := r.m.Undo(t.Context(), id); !errors.Is(err, errGone) || r.m.View().Change != nil || !r.logged("gone exit_node") {
		t.Errorf("it is gone: %v, %q", err, r.ops())
	}
	r.wantExitNode("it is gone", Value{Node: "nB"})

	r, _ = open()
	r.m.LoggedOut("another")
	r.settled("another one was signed out of")
	r.wantExitNode("another one was signed out of", Value{Node: "nA"})
	r, _ = open()
	r.m.LoggedOut("p1")
	if r.m.View().Change != nil || r.recorded() != "" || r.m.View().Paired != 0 {
		t.Errorf("signed out: %+v", r.m.View())
	}
}

// They are also of one identity. The old value is never used with another
// one, not even compared with what there is now. As long as it is not known,
// nothing happens, and no failure is told.
func TestChangeIdentity(t *testing.T) {
	integ.Need(t)
	open := func(t *testing.T) (*rig, string) {
		r, token := changing(t)
		r.setExitNode(Value{Node: "nA"})
		id, _, _ := r.guard(r.choose(phone, token, "nB"))
		return r, id
	}
	for name, change := range map[string]func(id *Identity){
		"another node":    func(id *Identity) { id.Node = "nOTHER" },
		"another server":  func(id *Identity) { id.Control = "https://two.example" },
		"another account": func(id *Identity) { id.Account = "ba9876543210" },
	} {
		for _, now := range []Value{{Node: "nB"}, {Node: "nA"}, {Node: "nC"}} {
			for _, restart := range []bool{false, true} {
				what := fmt.Sprint(name, now, restart)
				r, id := open(t)
				r.setExitNode(now)
				r.host.set(func() { change(&r.host.self.Identity) })
				if restart {
					r.restart()
				}
				r.m.Follow(r.host.self.Identity) // it has ended the pairing
				if err := r.m.Undo(t.Context(), id); !errors.Is(err, errOtherID) {
					t.Errorf("%s: %v", what, err)
				}
				c := r.m.View().Change
				if c == nil || c.Problem != errOtherID.Error() || c.Waits || len(r.host.writes) != 1 || r.recorded() == "" {
					t.Errorf("%s: %+v, %+v, %q", what, c, r.host.writes, r.recorded())
				}
				r.wantExitNode(what, now)
				if err := r.m.Keep(r.t.Context(), id); err != nil || r.m.View().Change != nil {
					t.Errorf("%s: the user decides: %v", what, err)
				}
			}
		}
	}

	r, id := open(t)
	r.host.set(func() { r.host.selfErr = errors.New("not connected") })
	if err := r.m.Undo(t.Context(), id); !errors.Is(err, errNotKnown) || !strings.Contains(err.Error(), "not connected") {
		t.Errorf("not known: %v", err)
	}
	if c := r.m.View().Change; c == nil || !c.Waits || c.Problem != "" || r.logged("not_reverted") || len(r.host.writes) != 1 {
		t.Errorf("not known: %+v, %q", c, r.ops())
	}
	r.host.set(func() { r.host.selfErr = nil })
	r.m.Ready()
	for limit := time.Now().Add(10 * time.Second); r.m.View().Change != nil; time.Sleep(time.Millisecond) {
		if time.Now().After(limit) {
			t.Fatal("it does not go on once it is known")
		}
	}
	r.wantExitNode("known", Value{Node: "nA"})

	// With TUN it never gets known.
	r, id = open(t)
	r.host.set(func() { r.host.selfErr = ErrTUN })
	if err := r.m.Undo(t.Context(), id); !errors.Is(err, ErrTUN) || r.m.View().Change.Problem == "" {
		t.Errorf("with TUN: %v, %+v", err, r.m.View().Change)
	}

	// A record of an older layer does not say which one it was.
	r, id = open(t)
	r.m.mu.Lock()
	r.m.pending.Identity = Identity{}
	r.m.mu.Unlock()
	if err := r.m.Undo(t.Context(), id); !errors.Is(err, errOtherID) || len(r.host.writes) != 1 {
		t.Errorf("not recorded: %v", err)
	}
}

// A reason is not hidden by a stop, which solves nothing.
func TestProblemStays(t *testing.T) {
	r, token := changing(t)
	id, _, _ := r.guard(r.choose(phone, token, "nB"))
	r.host.set(func() { r.host.sw = SwitchOn })
	if err := r.m.Undo(t.Context(), id); !errors.Is(err, errProtected) {
		t.Fatal(err)
	}
	r.host.set(func() { r.host.stopped = true })
	r.m.tick()
	if c := r.m.View().Change; c == nil || !c.Waits || c.Problem != errProtected.Error() {
		t.Errorf("stopped: %+v", c)
	}
}

// One at a time. The same device can change the same thing again, and the
// first old value is the one that comes back.
func TestOneChange(t *testing.T) {
	r, token := changing(t)
	other := r.pair(tablet)
	r.setExitNode(Value{Node: "nC"})
	one, _, _ := r.guard(r.choose(phone, token, "nA"))
	r.want("another device", r.choose(tablet, other, "nB"), 409, "guard_pending")
	r.wantExitNode("refused", Value{Node: "nA"})
	r.clock.advance(20 * time.Second)
	if same, left, _ := r.guard(r.choose(phone, token, "nA")); same != one || left != 40 {
		t.Errorf("the same value is a new change: %s, %v", same, left)
	}
	two, left, after := r.guard(r.choose(phone, token, "nB"))
	if one == two || left != 60 || after != 5 {
		t.Errorf("the second: %s, %v, %v", two, left, after)
	}
	r.clock.advance(45 * time.Second) // only the first one's time is over
	r.m.tick()
	r.want("the first one", r.confirm(phone, token, one), 404, "not_found")
	r.wantExitNode("the second", Value{Node: "nB"})
	r.clock.advance(15 * time.Second)
	r.settled("both")
	r.wantExitNode("both", Value{Node: "nC"})

	// Back by itself: nothing waits any more.
	r.setExitNode(Value{})
	r.want("there", r.choose(phone, token, "nA"), 200, "")
	if a := r.choose(phone, token, ""); !a.is(200, "") || a.body["guard"] != nil || r.m.View().Change != nil || r.recorded() != "" {
		t.Errorf("and back: %s, %+v, %q", a.raw, r.m.View().Change, r.recorded())
	}
	if a := r.choose(phone, token, ""); !a.is(200, "") || a.body["guard"] != nil {
		t.Errorf("nothing to change: %s", a.raw)
	}
}

// tailscaled refuses the change, does not answer, or sets something else.
func TestChangeNotMade(t *testing.T) {
	r, token := changing(t)
	r.setExitNode(Value{Node: "nC"})
	refuse := func(on bool) {
		r.host.set(func() {
			r.host.onWrite = nil
			if on {
				r.host.onWrite = func() error { return errors.New("managed by policy") }
			}
		})
	}
	refuse(true)
	if a := r.choose(phone, token, "nA"); !a.is(409, "refused") || !strings.Contains(a.raw, "policy") || a.body["guard"] != nil {
		t.Errorf("refused: %d %s", a.status, a.raw)
	}
	if r.m.View().Change != nil || r.recorded() != "" {
		t.Errorf("refused: %+v, %q", r.m.View().Change, r.recorded())
	}
	// A second change that is refused leaves the first one open.
	refuse(false)
	one, _, _ := r.guard(r.choose(phone, token, "nA"))
	refuse(true)
	r.want("the second", r.choose(phone, token, "nB"), 409, "refused")
	refuse(false)
	if got, _, _ := r.guard(r.call(phone, "GET", "/v1/status", token, "")); got != one || !strings.Contains(r.recorded(), one) {
		t.Errorf("the first one is not open any more: %s, %s", got, r.recorded())
	}
	r.clock.advance(guardTime)
	r.settled("the first")
	r.wantExitNode("the first", Value{Node: "nC"})

	// It was made, but without an answer. Then it is undone, and nothing else
	// is changed meanwhile.
	r.host.set(func() { r.host.late = errors.New("timeout") })
	a := r.choose(phone, token, "nA")
	r.guard(a)
	r.want("no answer", a, 504, "pending")
	r.host.set(func() { r.host.late = nil })
	r.want("another one", r.choose(phone, token, "nB"), 409, "guard_pending")
	r.clock.advance(guardTime)
	r.settled("no answer")
	r.wantExitNode("no answer", Value{Node: "nC"})
}

// tailscaled sets something that nobody has asked for. It is undone at once,
// also by the next layer, and after a first change too. Without an answer that
// says so, it is not known whose it is, so it stays and is a problem. Neither
// is ever called the user's.
func TestChangeBecomesAnother(t *testing.T) {
	third := Value{Node: "nTHIRD"}
	for _, second := range []bool{false, true} {
		for _, restart := range []bool{false, true} {
			what := fmt.Sprintf("second %v, restart %v", second, restart)
			r, token := changing(t)
			r.setExitNode(Value{Node: "nC"})
			if second {
				r.guard(r.choose(phone, token, "nA"))
			}
			r.host.set(func() {
				r.host.becomes = &third
				r.host.writes = nil
				// The undo waits, so that the next layer can be the one.
				r.host.onWrite = func() error {
					r.host.set(func() { r.host.becomes, r.host.onWrite, r.host.stopped = &third, nil, true })
					return nil
				}
			})
			a := r.choose(phone, token, "nB")
			if !a.is(504, "pending") || a.body["guard"] != nil || !strings.Contains(a.raw, errInstead.Error()) {
				t.Errorf("%s: %d %s", what, a.status, a.raw)
			}
			if c := r.m.View().Change; c == nil || c.Left != 0 || !strings.Contains(r.recorded(), "nTHIRD") {
				t.Errorf("%s: it is not undone at once: %+v, %s", what, c, r.recorded())
			}
			if restart {
				r.restart()
			}
			r.host.set(func() { r.host.becomes, r.host.stopped = nil, false })
			r.settled(what)
			r.wantExitNode(what, Value{Node: "nC"})
			why := "reverted " + dueInstead
			if restart {
				why = "reverted " + dueRestart
			}
			if !r.logged(why) || r.logged("taken") || len(r.host.writes) != 2 {
				t.Errorf("%s: %q, %+v", what, r.ops(), r.host.writes)
			}
		}
	}

	for _, restart := range []bool{false, true} {
		r, token := changing(t)
		r.setExitNode(Value{Node: "nC"})
		r.host.set(func() { r.host.late, r.host.becomes = errors.New("timeout"), &third })
		id, _, _ := r.guard(r.choose(phone, token, "nB"))
		r.host.set(func() { r.host.late, r.host.becomes = nil, nil })
		if restart {
			r.restart()
		}
		if err := r.m.Undo(t.Context(), id); !errors.Is(err, errNotAsked) {
			t.Errorf("without an answer, restart %v: %v", restart, err)
		}
		r.want("another change", r.choose(phone, token, "nA"), 409, "guard_pending")
		if c := r.m.View().Change; c == nil || c.Problem != errNotAsked.Error() || r.logged("taken") || !r.logged("not_reverted") {
			t.Errorf("without an answer, restart %v: %+v, %q", restart, c, r.ops())
		}
		r.wantExitNode("nothing is guessed", third)
		if err := r.m.Keep(r.t.Context(), id); err != nil { // the user decides
			t.Error(err)
		}
	}
}

// The same for the undo: what tailscaled sets instead is a problem and is
// tried again, also by the next layer. It is not called the user's.
func TestUndoBecomesAnother(t *testing.T) {
	for _, restart := range []bool{false, true} {
		r, token := changing(t)
		r.setExitNode(Value{Node: "nC"})
		id, _, _ := r.guard(r.choose(phone, token, "nB"))
		r.host.set(func() { r.host.becomes = &Value{Node: "nTHIRD"} })
		for range 2 {
			if err := r.m.Undo(t.Context(), id); !errors.Is(err, errInstead) {
				t.Errorf("the undo: %v", err)
			}
			if c := r.m.View().Change; c == nil || c.Problem == "" || r.recorded() == "" {
				t.Errorf("after it: %+v, %s", c, r.recorded())
			}
		}
		r.host.set(func() { r.host.becomes = nil })
		if restart {
			r.restart()
		}
		r.settled("the third value")
		r.wantExitNode("undone", Value{Node: "nC"})
		if r.logged("taken") {
			t.Errorf("%q", r.ops())
		}
	}
}

// The user undoes a change while the same device tries to change it again,
// which fails. Whatever has ended the second one also ends the first.
func TestUndoDuringAnother(t *testing.T) {
	for name, end := range map[string]func(r *rig, undone chan error){
		dueUser: func(r *rig, undone chan error) {
			id := r.m.View().Change.ID
			go func() { undone <- r.m.Undo(context.Background(), id) }()
			for due := false; !due; time.Sleep(time.Millisecond) {
				r.m.mu.Lock()
				due = r.m.pending.due != ""
				r.m.mu.Unlock()
			}
		},
		dueRight: func(r *rig, _ chan error) { // off and on again
			r.m.mu.Lock()
			all := r.m.store.data.Access
			r.m.store.data.Access = access{}
			r.m.judge()
			r.m.store.data.Access = all
			r.m.mu.Unlock()
		},
	} {
		r, token := changing(t)
		r.setExitNode(Value{Node: "nC"})
		r.want("the first", r.choose(phone, token, "nA"), 200, "")
		undone := make(chan error, 1)
		r.host.set(func() {
			r.host.onWrite = func() error {
				r.host.set(func() { r.host.onWrite = nil })
				end(r, undone)
				return errors.New("managed by policy")
			}
		})
		r.want("the second", r.choose(phone, token, "nB"), 409, "refused")
		if name == dueUser {
			if err := <-undone; err != nil {
				t.Errorf("%s: %v", name, err)
			}
			r.wantExitNode("right after its answer", Value{Node: "nC"})
		}
		for limit := time.Now().Add(10 * time.Second); r.m.View().Change != nil; time.Sleep(time.Millisecond) {
			if time.Now().After(limit) { // nobody has to ask for it
				t.Fatalf("%s: it is still open: %+v", name, r.m.View().Change)
			}
		}
		r.wantExitNode(name, Value{Node: "nC"})
		if !r.logged("reverted " + name) {
			t.Errorf("%q", r.ops())
		}
	}

	// It says so if there was nothing to undo any more.
	r, token := changing(t)
	id, _, _ := r.guard(r.choose(phone, token, "nB"))
	r.setExitNode(Value{Node: "nC"})
	if err := r.m.Undo(t.Context(), id); !errors.Is(err, errTaken) || r.exitNode() != (Value{Node: "nC"}) {
		t.Errorf("it was changed elsewhere: %v", err)
	}
	for _, end := range []func(r *rig, id string){
		func(r *rig, _ string) { r.m.Taken(KeyExitNode) },
		func(r *rig, id string) { r.m.Keep(r.t.Context(), id) },
	} {
		r, token := changing(t)
		id, _, _ := r.guard(r.choose(phone, token, "nB"))
		r.host.op <- struct{}{}
		undone := make(chan error, 1)
		go func() { undone <- r.m.Undo(context.Background(), id) }()
		for due := false; !due; time.Sleep(time.Millisecond) {
			r.m.mu.Lock()
			due = r.m.pending.due != ""
			r.m.mu.Unlock()
		}
		end(r, id)
		<-r.host.op
		if err := <-undone; !errors.Is(err, errTaken) {
			t.Errorf("the user has decided something else meanwhile: %v", err)
		}
	}
}

// Only what is in the list and online can be chosen.
func TestExitNodes(t *testing.T) {
	r, token := changing(t)
	r.host.set(func() { r.host.nodes[0].Suggested = true })
	a := r.call(phone, "GET", "/v1/exit-nodes", token, "")
	var got struct{ Nodes []ExitNode }
	if err := json.Unmarshal([]byte(a.raw), &got); err != nil || !slices.Equal(got.Nodes, r.host.nodes) {
		t.Errorf("the list: %s, %v", a.raw, err)
	}
	r.host.set(func() { r.host.nodes = nil })
	if a := r.call(phone, "GET", "/v1/exit-nodes", token, ""); !strings.Contains(a.raw, `"nodes":[]`) {
		t.Errorf("an empty list: %s", a.raw)
	}
	r.host.set(func() { r.host.nodes = newSettings().nodes })
	r.want("offline", r.choose(phone, token, "nGONE"), 409, "refused")
	r.want("not in the list", r.choose(phone, token, "nPHONE"), 404, "not_found")
	for _, body := range []string{`{"id":"auto:any"}`, `{"id":"100.64.0.1"}`, `{"id":"nA","ip":"1.1.1.1"}`, `{"id":"nA"}{}`} {
		r.want(body, r.call(phone, "POST", "/v1/exit-node", token, body), 400, "bad_request")
	}
	if len(r.host.writes) > 0 || r.recorded() != "" {
		t.Errorf("the writes: %+v", r.host.writes)
	}
	// It is guarded also if the device does not ask for that.
	r.guard(r.call(phone, "POST", "/v1/exit-node", token, `{"id":"nA"}`))
}
