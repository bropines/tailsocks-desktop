package managed

import (
	"errors"
	"fmt"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/integ"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// Each row of the table in docs/REMOTE.md, with its control. The user's
// changes come after the device's, and all else stays.
func TestUndoTable(t *testing.T) {
	node := func(id string) Value { return Value{Node: id} }
	text := func(s string) Value { return Value{Text: s} }
	for _, tt := range []struct {
		name          string
		key           string
		old, new      Value
		before, after Switch
		at            Around // at the change
		now           func(a *Around)
		want          error
	}{
		// The local network, subnets and DNS need the same exit node.
		{"LAN, the same", KeyLAN, text("true"), text("false"), SwitchOn, SwitchOn, Around{Exit: node("nA")}, nil, nil},
		{"LAN, none as before", KeyLAN, text("true"), text("false"), SwitchOn, SwitchOn, Around{}, nil, nil},
		{"LAN, from none", KeyLAN, text("true"), text("false"), SwitchOn, SwitchOn, Around{}, func(a *Around) { a.Exit = node("nX") }, errExitChanged},
		{"LAN, another", KeyLAN, text("true"), text("false"), SwitchOn, SwitchOn, Around{Exit: node("nA")}, func(a *Around) { a.Exit = node("nX") }, errExitChanged},
		{"LAN, another IP", KeyLAN, text("true"), text("false"), SwitchOn, SwitchOn, Around{Exit: Value{IP: "100.64.0.1"}}, func(a *Around) { a.Exit.IP = "100.64.0.2" }, errExitChanged},
		{"LAN, automatic now", KeyLAN, text("true"), text("false"), SwitchOn, SwitchOn, Around{Exit: node("nA")}, func(a *Around) { a.Exit.Auto = "any" }, errExitChanged},
		{"LAN, not automatic now", KeyLAN, text("true"), text("false"), SwitchOn, SwitchOn, Around{Exit: Value{Node: "nA", Auto: "any"}}, func(a *Around) { a.Exit.Auto = "" }, errExitChanged},
		{"LAN, automatic has found another", KeyLAN, text("true"), text("false"), SwitchOn, SwitchOn, Around{Exit: Value{Node: "nA", Auto: "any"}}, func(a *Around) { a.Exit.Node = "nX" }, nil},
		{"LAN, another, switch off", KeyLAN, text("true"), text("false"), SwitchOn, SwitchOff, Around{Exit: node("nA")}, func(a *Around) { a.Exit = node("nX") }, nil},
		{"LAN, switch on later", KeyLAN, text("true"), text("false"), SwitchOff, SwitchOn, Around{Exit: node("nA")}, nil, errProtected},
		{"LAN, switch not known", KeyLAN, text("true"), text("false"), SwitchOn, SwitchUnknown, Around{Exit: node("nA")}, nil, errProtected},
		{"LAN, switch was not known", KeyLAN, text("true"), text("false"), SwitchUnknown, SwitchOn, Around{Exit: node("nA")}, nil, errProtected},
		{"LAN, stricter", KeyLAN, text("false"), text("true"), SwitchOff, SwitchUnknown, Around{Exit: node("nA")}, func(a *Around) { a.Exit = node("nX") }, nil},
		{"subnets, the same", KeyRoutes, text("true"), text("false"), SwitchOn, SwitchOn, Around{Exit: node("nA")}, nil, nil},
		{"subnets, another", KeyRoutes, text("true"), text("false"), SwitchOn, SwitchOn, Around{Exit: node("nA")}, func(a *Around) { a.Exit = node("nX") }, errExitChanged},
		{"subnets, stricter", KeyRoutes, text("false"), text("true"), SwitchOff, SwitchOn, Around{}, func(a *Around) { a.Exit = node("nX") }, nil},
		{"DNS, the same", KeyDNS, text("true"), text("false"), SwitchOn, SwitchOn, Around{Exit: node("nA")}, nil, nil},
		{"DNS on, another", KeyDNS, text("true"), text("false"), SwitchOn, SwitchOn, Around{Exit: node("nA")}, func(a *Around) { a.Exit = node("nX") }, errExitChanged},
		{"DNS off, another", KeyDNS, text("false"), text("true"), SwitchOn, SwitchOn, Around{Exit: node("nA")}, func(a *Around) { a.Exit = node("nX") }, errExitChanged},
		{"DNS, switch off", KeyDNS, text("true"), text("false"), SwitchOff, SwitchOff, Around{}, func(a *Around) { a.Exit = node("nX") }, nil},
		{"unknown, another", "new", text("a"), text("b"), SwitchOn, SwitchOn, Around{Exit: node("nA")}, func(a *Around) { a.Exit = node("nX") }, errExitChanged},

		// The other way round, an exit node needs those to be as strict.
		{"exit node, the same around it", KeyExitNode, node("nA"), node("nB"), SwitchOn, SwitchOn, Around{LAN: true, Routes: true, DNS: true}, nil, nil},
		{"exit node, not known", KeyExitNode, node("nA"), node("nB"), SwitchUnknown, SwitchUnknown, Around{}, nil, nil},
		{"exit node, LAN is open now", KeyExitNode, node("nA"), node("nB"), SwitchOn, SwitchOn, Around{}, func(a *Around) { a.LAN = true }, errAroundChanged},
		{"exit node, LAN is open now, not known", KeyExitNode, node("nA"), node("nB"), SwitchUnknown, SwitchUnknown, Around{}, func(a *Around) { a.LAN = true }, errAroundChanged},
		{"exit node, LAN is closed now", KeyExitNode, node("nA"), node("nB"), SwitchOn, SwitchOn, Around{LAN: true}, func(a *Around) { a.LAN = false }, nil},
		{"exit node, subnets are on now", KeyExitNode, node("nA"), node("nB"), SwitchOn, SwitchOn, Around{}, func(a *Around) { a.Routes = true }, errAroundChanged},
		{"exit node, subnets are off now", KeyExitNode, node("nA"), node("nB"), SwitchOn, SwitchOn, Around{Routes: true}, func(a *Around) { a.Routes = false }, nil},
		{"exit node, DNS is on now", KeyExitNode, node("nA"), node("nB"), SwitchOn, SwitchOn, Around{}, func(a *Around) { a.DNS = true }, errAroundChanged},
		{"exit node, DNS is off now", KeyExitNode, node("nA"), node("nB"), SwitchOn, SwitchOn, Around{DNS: true}, func(a *Around) { a.DNS = false }, errAroundChanged},
		{"exit node, all open now, switch off", KeyExitNode, node("nA"), node("nB"), SwitchOn, SwitchOff, Around{}, func(a *Around) { a.LAN, a.Routes, a.DNS = true, true, true }, nil},
		{"automatic, LAN is open now", KeyExitNode, Value{Auto: "any"}, node("nB"), SwitchOn, SwitchOn, Around{}, func(a *Around) { a.LAN = true }, errAroundChanged},
		{"IP, subnets are on now", KeyExitNode, Value{IP: "100.64.0.1"}, node("nB"), SwitchOn, SwitchOn, Around{}, func(a *Around) { a.Routes = true }, errAroundChanged},
		{"from none to the exit node", KeyExitNode, node("nA"), Value{}, SwitchOff, SwitchOn, Around{}, func(a *Around) { a.LAN = true }, nil},
		{"none, as before", KeyExitNode, Value{}, node("nB"), SwitchOn, SwitchOn, Around{}, func(a *Around) { a.LAN = true }, nil},
		{"none, switch on later", KeyExitNode, Value{}, node("nB"), SwitchOff, SwitchOn, Around{}, nil, errProtected},
		{"none, not known", KeyExitNode, Value{}, node("nB"), SwitchOn, SwitchUnknown, Around{}, nil, errProtected},
		{"none, switch off", KeyExitNode, Value{}, node("nB"), SwitchOn, SwitchOff, Around{}, nil, nil},

		// Both need the same settings of the kill switch. Not for what opens
		// nothing, and not if it is off.
		{"LAN, other protection", KeyLAN, text("true"), text("false"), SwitchOn, SwitchOn, Around{Protection: "a"}, func(a *Around) { a.Protection = "b" }, errProtectionChanged},
		{"DNS, other protection", KeyDNS, text("true"), text("false"), SwitchOn, SwitchOn, Around{Protection: "a"}, func(a *Around) { a.Protection = "b" }, errProtectionChanged},
		{"LAN, stricter, other protection", KeyLAN, text("false"), text("true"), SwitchOn, SwitchOn, Around{Protection: "a"}, func(a *Around) { a.Protection = "b" }, nil},
		{"LAN, other protection that is off", KeyLAN, text("true"), text("false"), SwitchOn, SwitchOff, Around{Protection: "a"}, func(a *Around) { a.Protection = "b" }, nil},
		{"exit node, other protection", KeyExitNode, node("nA"), node("nB"), SwitchOn, SwitchOn, Around{Protection: "a"}, func(a *Around) { a.Protection = "b" }, errProtectionChanged},
		{"exit node, the switch is new", KeyExitNode, node("nA"), node("nB"), SwitchOff, SwitchOn, Around{Protection: "a"}, func(a *Around) { a.Protection = "b" }, errProtectionChanged},
		{"none, other protection", KeyExitNode, Value{}, node("nB"), SwitchOn, SwitchOn, Around{Protection: "a"}, func(a *Around) { a.Protection = "b" }, errProtectionChanged},
		{"networks, other protection", KeyOfferNets, text("10.0.0.0/8"), text(""), SwitchOn, SwitchOn, Around{Protection: "a"}, func(a *Around) { a.Protection = "b" }, nil},

		// What is offered is for other devices: the kill switch says nothing
		// about it, but blocked connections do.
		{"networks, the same", KeyOfferNets, text("10.0.0.0/8"), text(""), SwitchOff, SwitchOff, Around{}, nil, nil},
		{"networks, not blocked any more", KeyOfferNets, text("10.0.0.0/8"), text(""), SwitchOff, SwitchOff, Around{Shields: true}, func(a *Around) { a.Shields = false }, errIncoming},
		{"networks, another one, not blocked any more", KeyOfferNets, text("10.0.0.0/8"), text("192.168.5.0/24"), SwitchOff, SwitchOff, Around{Shields: true}, func(a *Around) { a.Shields = false }, errIncoming},
		{"networks, still blocked", KeyOfferNets, text("10.0.0.0/8"), text(""), SwitchOff, SwitchOff, Around{Shields: true}, nil, nil},
		{"networks, blocked now", KeyOfferNets, text("10.0.0.0/8"), text(""), SwitchOff, SwitchOff, Around{}, func(a *Around) { a.Shields = true }, nil},
		{"fewer networks, not blocked any more", KeyOfferNets, text("10.0.0.0/8"), text("10.0.0.0/8,192.168.5.0/24"), SwitchOff, SwitchOff, Around{Shields: true}, func(a *Around) { a.Shields = false }, nil},
		{"networks, another exit node", KeyOfferNets, text("10.0.0.0/8"), text(""), SwitchOn, SwitchUnknown, Around{Exit: node("nA")}, func(a *Around) { a.Exit = node("nX") }, nil},
		{"offering itself, not blocked any more", KeyOfferExit, text("true"), text("false"), SwitchOff, SwitchOff, Around{Shields: true}, func(a *Around) { a.Shields = false }, errIncoming},
		{"offering itself, the same", KeyOfferExit, text("true"), text("false"), SwitchOff, SwitchOff, Around{}, nil, nil},
		{"not offering itself, not blocked any more", KeyOfferExit, text("false"), text("true"), SwitchOn, SwitchOn, Around{Shields: true}, func(a *Around) { a.Shields = false }, nil},
	} {
		r := record{Key: tt.key, Old: tt.old, New: tt.new, Switch: tt.before, Around: &tt.at}
		now := State{Around: tt.at}
		if tt.now != nil {
			tt.now(&now.Around)
		}
		now = now.with(tt.key, tt.new)
		if tt.key == KeyLAN || tt.key == KeyRoutes || tt.key == KeyDNS {
			now.Exit = tt.at.Exit
			if tt.now != nil {
				tt.now(&now.Around)
				now = now.with(tt.key, tt.new)
			}
		}
		next := now.with(tt.key, tt.old)
		if err := r.mayBecome(now, next, tt.after); err != tt.want {
			t.Errorf("%s: %v, not %v", tt.name, err, tt.want)
		}
		// What was not recorded is never the same. Only what needs no
		// comparison is still done.
		r.Around = nil
		needs := offersMore(tt.key, tt.new, tt.old) && !now.Shields ||
			tt.after != SwitchOff && (weaker(tt.key, tt.new, tt.old) || tt.key == KeyExitNode && tt.old != Value{} && tt.new != Value{})
		if err := r.mayBecome(now, next, tt.after); tt.want == nil && needs != (err != nil) || tt.want != nil && err == nil {
			t.Errorf("%s, not recorded: %v", tt.name, err)
		}
	}
}

// The same through the whole way. The exit node changes before the undo, after
// one that has failed, while the next layer starts, or at the last moment,
// between the check and the write. However that is done, it is only what
// tailscaled says. An unchanged one is the control.
func TestUndoAfterAnotherExitNode(t *testing.T) {
	integ.Need(t)
	chosen := func(v Value) func(r *rig) { return func(r *rig) { r.host.values[KeyExitNode] = v } }
	for _, key := range []string{KeyLAN, KeyRoutes} {
		for _, first := range []Value{{}, {Node: "nA"}, {IP: "100.64.0.9"}, {Node: "nA", Auto: "any"}} {
			for name, change := range map[string]func(r *rig){
				"the control": func(*rig) {}, "another": chosen(Value{Node: "nX"}),
				"another IP": chosen(Value{IP: "100.64.0.8"}), "automatic": chosen(Value{Node: "nX", Auto: "any"}),
			} {
				for _, when := range []string{"before", "after a failure", "restart", "at the last moment"} {
					what := fmt.Sprintf("%s, %+v, %s, %s", key, first, name, when)
					r, token := changing(t)
					r.withoutCondition()
					r.host.set(func() {
						r.host.sw, r.host.values[KeyExitNode], r.host.values[key] = SwitchOn, first, Value{Text: "true"}
					})
					// Automatic stays automatic, whatever it finds.
					opens := name == "the control" || name == "automatic" && first.Auto != ""
					r.want(what, r.set(phone, token, key, "false"), 200, "")
					id := r.m.View().Change.ID
					r.m.Taken(KeyExitNode) // as TailSocks does, which is not about this key
					r.host.set(func() { r.host.writes = nil })
					switch when {
					case "before":
						r.host.set(func() { change(r) })
					case "after a failure":
						r.host.set(func() { r.host.onWrite = func() error { return errors.New("busy") } })
						if err := r.m.Undo(t.Context(), id); err == nil {
							t.Errorf("%s: no failure", what)
						}
						r.host.set(func() { r.host.onWrite = nil; change(r) })
					case "restart":
						r.host.set(func() { change(r) })
						r.restart()
					case "at the last moment":
						r.host.set(func() {
							r.host.onWrite = func() error {
								r.host.set(func() { r.host.onWrite = nil; change(r) })
								return nil
							}
						})
					}
					exit := r.exitNode()
					if when == "at the last moment" {
						exit = Value{}
					}
					err := r.m.Undo(t.Context(), id)
					if opens {
						r.m.tick() // the next layer may have been faster
						if r.value(key) != "true" || r.m.View().Change != nil || r.recorded() != "" {
							t.Errorf("%s: it was not undone: %v, %q, %+v", what, err, r.value(key), r.m.View().Change)
						}
						continue
					}
					c := r.m.View().Change
					if !errors.Is(err, errExitChanged) || c == nil || c.Problem != errExitChanged.Error() || c.ProblemCode != protocol.ManagedReasonExitChanged || r.recorded() == "" {
						t.Errorf("%s: %v, %+v", what, err, c)
					}
					if r.value(key) != "false" || exit != (Value{}) && r.exitNode() != exit || r.exitNode() == first {
						t.Errorf("%s: %q with %+v", what, r.value(key), r.exitNode())
					}
					writes := 0
					if when == "at the last moment" {
						writes = 2 // and back again
					}
					if len(r.host.writes) != writes {
						t.Errorf("%s: the writes: %+v", what, r.host.writes)
					}
					if err := r.m.Keep(r.t.Context(), id); err != nil || r.m.View().Change != nil || r.value(key) != "false" {
						t.Errorf("%s: the user decides: %v", what, err)
					}
				}
			}
		}
	}
}

// The old value is from before a device's first change. So what was around it
// is too, also after its second one: by then the user may have changed that.
func TestSecondChangeKeepsTheFirstAround(t *testing.T) {
	for _, lan := range []bool{true, false} {
		r, token := changing(t)
		r.host.set(func() {
			r.host.sw, r.host.values[KeyExitNode], r.host.values[KeyLAN] = SwitchOn, Value{Node: "nOLD"}, Value{Text: "false"}
		})
		r.want("the first", r.choose(phone, token, "nA"), 200, "")
		r.host.set(func() { r.host.values[KeyLAN] = Value{Text: boolText(lan)} })
		id, _, _ := r.guard(r.choose(phone, token, "nB"))
		err := r.m.Undo(t.Context(), id)
		if lan {
			if !errors.Is(err, errAroundChanged) || r.m.View().Change == nil {
				t.Errorf("with the local network: %v", err)
			}
			r.wantExitNode("with the local network", Value{Node: "nB"})
			continue
		}
		if err != nil {
			t.Errorf("the control: %v", err)
		}
		r.wantExitNode("the control", Value{Node: "nOLD"})
	}
}

// If the old value must not stay, and the device's cannot be set again, the
// next try does it, also in the next layer.
func TestClosedAgainLater(t *testing.T) {
	for _, restart := range []bool{false, true} {
		for name, again := range map[string]bool{"another": false, "the first one again": true} {
			what := fmt.Sprintf("%s, restart %v", name, restart)
			r, token := changing(t)
			r.withoutCondition()
			r.host.set(func() {
				r.host.sw, r.host.values[KeyExitNode], r.host.values[KeyLAN] = SwitchOn, Value{Node: "nA"}, Value{Text: "true"}
			})
			r.want(what, r.set(phone, token, KeyLAN, "false"), 200, "")
			id := r.m.View().Change.ID
			r.host.set(func() {
				r.host.onWrite = func() error {
					r.host.set(func() {
						r.host.values[KeyExitNode] = Value{Node: "nX"}
						r.host.onWrite = func() error { return errors.New("busy") }
					})
					return nil
				}
			})
			if err := r.m.Undo(t.Context(), id); !errors.Is(err, errExitChanged) || r.value(KeyLAN) != "true" {
				t.Fatalf("%s: the control: %v, %q", what, err, r.value(KeyLAN))
			}
			if c := r.m.View().Change; c == nil || c.Problem == "" || c.Problem == errExitChanged.Error() {
				t.Errorf("%s: it does not say that it is open: %+v", what, c)
			}
			r.host.set(func() {
				r.host.onWrite = nil
				if again {
					r.host.values[KeyExitNode] = Value{Node: "nA"}
				}
			})
			if restart {
				r.restart()
			}
			err := r.m.Undo(t.Context(), id)
			if again { // so nothing was opened
				r.settled(what)
				if r.value(KeyLAN) != "true" || r.logged("taken") {
					t.Errorf("%s: %v, %q", what, err, r.ops())
				}
				continue
			}
			if c := r.m.View().Change; !errors.Is(err, errExitChanged) || r.value(KeyLAN) != "false" || c == nil || c.Problem != errExitChanged.Error() {
				t.Errorf("%s: %v, %q, %+v", what, err, r.value(KeyLAN), c)
			}
		}
	}
}

// Without its mark on the disk nothing is opened. What opens nothing is undone
// anyway.
func TestNotOpenedWithoutItsMark(t *testing.T) {
	for _, sw := range []Switch{SwitchOn, SwitchOff} {
		r, token := changing(t)
		r.host.set(func() { r.host.sw, r.host.values[KeyLAN] = sw, Value{Text: "true"} })
		r.want("off", r.set(phone, token, KeyLAN, "false"), 200, "")
		id := r.m.View().Change.ID
		full := errors.New("no space")
		r.m.writeFile = func(string, *record) error { return full }
		err := r.m.Undo(t.Context(), id)
		if sw == SwitchOn && (!errors.Is(err, full) || r.value(KeyLAN) != "false" || r.m.View().Change == nil) {
			t.Errorf("it was opened: %v, %q", err, r.value(KeyLAN))
		}
		if sw == SwitchOff && (err != nil || r.value(KeyLAN) != "true") {
			t.Errorf("the control: %v, %q", err, r.value(KeyLAN))
		}
	}
}

// "None" comes back for the device's exit node, and never instead of one that
// the user chooses at the same moment, in whatever way.
func TestClearedInsteadOfAnother(t *testing.T) {
	for _, tt := range []struct {
		name          string
		users, stays  Value
		taken, undone bool
		late          bool // tailscaled does not answer
	}{
		{name: "the control", users: Value{Node: "nB"}, undone: true},
		{name: "another", users: Value{Node: "nX"}, stays: Value{Node: "nX"}, taken: true},
		{name: "automatic", users: Value{Node: "nX", Auto: "any"}, stays: Value{Node: "nX", Auto: "any"}, taken: true},
		{name: "an IP", users: Value{IP: "100.64.0.8"}, stays: Value{IP: "100.64.0.8"}},
		{name: "another, without an answer", users: Value{Node: "nX"}, stays: Value{Node: "nX"}, taken: true, late: true},
		{name: "the control, without an answer", users: Value{Node: "nB"}, undone: true, late: true},
	} {
		for _, restart := range []bool{false, true} {
			r, token := changing(t)
			r.withoutCondition()
			r.host.set(func() { r.host.sw = SwitchOn })
			id, _, _ := r.guard(r.choose(phone, token, "nB"))
			r.host.set(func() {
				if tt.late {
					r.host.late = errors.New("timeout")
				}
				r.host.onWrite = func() error {
					r.host.set(func() { r.host.onWrite, r.host.values[KeyExitNode] = nil, tt.users })
					return nil
				}
			})
			err := r.m.Undo(t.Context(), id)
			r.host.set(func() { r.host.late = nil })
			if tt.late {
				if err == nil || r.m.View().Change == nil {
					t.Errorf("%s: without an answer it is over: %v", tt.name, err)
				}
				if restart {
					r.restart()
				}
				r.m.Undo(t.Context(), id)
				r.settled(tt.name)
			}
			r.wantExitNode(tt.name, tt.stays)
			if tt.taken != r.logged("taken") || tt.undone != r.logged("reverted") || (err == nil) != (tt.undone && !tt.late) {
				t.Errorf("%s: %v, %q", tt.name, err, r.ops())
			}
		}
	}
}

// Another client makes the local network reachable at the moment in which the
// old exit node comes back. Then the device's stays.
func TestExitNodeAroundAtTheLastMoment(t *testing.T) {
	for _, sw := range []Switch{SwitchOn, SwitchUnknown, SwitchOff} {
		r, token := changing(t)
		r.withoutCondition()
		r.host.set(func() {
			r.host.sw, r.host.values[KeyExitNode], r.host.values[KeyLAN] = sw, Value{Node: "nA"}, Value{Text: "false"}
		})
		id, _, _ := r.guard(r.choose(phone, token, "nB"))
		r.host.set(func() {
			r.host.onWrite = func() error {
				r.host.set(func() { r.host.onWrite, r.host.values[KeyLAN] = nil, Value{Text: "true"} })
				return nil
			}
		})
		err := r.m.Undo(t.Context(), id)
		if sw == SwitchOff {
			if err != nil {
				t.Errorf("the control: %v", err)
			}
			r.wantExitNode("the control", Value{Node: "nA"})
			continue
		}
		if c := r.m.View().Change; !errors.Is(err, errAroundChanged) || c == nil || c.Problem != errAroundChanged.Error() {
			t.Errorf("%v: %v, %+v", sw, err, c)
		}
		r.wantExitNode("the device's", Value{Node: "nB"})
	}
}

// An address that the device offers is not read while this computer is an app
// connector. That is never taken for an undone change. If really nothing of it
// is left, it is one. Without another connector, everything goes on as usual.
func TestOfferedAddressAndTheConnector(t *testing.T) {
	const address = "10.9.9.9/32"
	for _, restart := range []bool{false, true} {
		for _, first := range []bool{false, true} {
			r, token := changing(t)
			r.withoutCondition()
			r.allowFull()
			nets := address
			if first { // then a device can offer no address
				nets = "10.9.0.0/16"
			}
			r.host.set(func() { r.host.connector, r.host.values[KeyOfferNets] = first, Value{} })
			r.want("the offer", r.set(phone, token, KeyOfferNets, nets), 200, "")
			id := r.m.View().Change.ID
			r.host.set(func() { r.host.connector, r.host.writes = !first, nil })
			r.want("none, from the device", r.set(phone, token, KeyOfferNets, ""), 409, "guard_pending")
			if restart {
				r.restart()
			}
			for range 2 {
				if err := r.m.Undo(t.Context(), id); !errors.Is(err, errConnector) {
					t.Errorf("first %v, restart %v: %v", first, restart, err)
				}
			}
			if c := r.m.View().Change; c == nil || c.Problem != errConnector.Error() || r.recorded() == "" || len(r.host.writes) > 0 ||
				r.logged("reverted") || r.logged("taken") || r.value(KeyOfferNets) != nets {
				t.Errorf("first %v, restart %v: %+v, %q, %q", first, restart, c, r.ops(), r.value(KeyOfferNets))
			}
			r.host.set(func() { r.host.values[KeyOfferNets] = Value{} }) // by the user
			if err := r.m.Undo(t.Context(), id); err != nil || !r.logged("reverted") {
				t.Errorf("nothing is offered any more: %v, %q", err, r.ops())
			}

			// CONTROL
			r, token = changing(t)
			r.withoutCondition()
			r.allowFull()
			r.host.set(func() { r.host.connector, r.host.values[KeyOfferNets] = first, Value{} })
			r.want("the offer", r.set(phone, token, KeyOfferNets, nets), 200, "")
			if err := r.m.Undo(t.Context(), r.m.View().Change.ID); err != nil || r.value(KeyOfferNets) != "" {
				t.Errorf("the control: %v, %q", err, r.value(KeyOfferNets))
			}
		}
	}

	// It becomes a connector while the offer is made or undone.
	connect := func(r *rig) {
		r.host.set(func() {
			r.host.onWrite = func() error {
				r.host.set(func() { r.host.onWrite, r.host.connector = nil, true })
				return nil
			}
		})
	}
	r, token := changing(t)
	r.withoutCondition()
	r.allowFull()
	r.host.set(func() { r.host.values[KeyOfferNets] = Value{} })
	connect(r)
	r.want("while it is made", r.set(phone, token, KeyOfferNets, address), 504, "pending")
	if err := r.m.Undo(t.Context(), r.m.View().Change.ID); !errors.Is(err, errConnector) || r.value(KeyOfferNets) != address {
		t.Errorf("while it is made: %v, %q", err, r.value(KeyOfferNets))
	}
	r, token = changing(t)
	r.withoutCondition()
	r.allowFull()
	r.host.set(func() { r.host.values[KeyOfferNets] = Value{Text: address} })
	r.want("another one", r.set(phone, token, KeyOfferNets, "10.8.8.8/32"), 200, "")
	connect(r)
	// What is offered is certain by then, although the value is not.
	if err := r.m.Undo(t.Context(), r.m.View().Change.ID); err != nil || r.value(KeyOfferNets) != address {
		t.Errorf("while it is undone: %v, %q", err, r.value(KeyOfferNets))
	}

	// A record of an older layer does not say it.
	r, token = changing(t)
	r.withoutCondition()
	r.allowFull()
	r.host.set(func() { r.host.values[KeyOfferNets] = Value{} })
	r.want("the offer", r.set(phone, token, KeyOfferNets, address), 200, "")
	r.m.mu.Lock()
	r.m.pending.Around = nil
	r.m.mu.Unlock()
	if err := r.m.Undo(t.Context(), r.m.View().Change.ID); !errors.Is(err, errConnector) || r.value(KeyOfferNets) != address {
		t.Errorf("not recorded: %v", err)
	}
}

// The list was changed elsewhere, but what only the device has added is still
// in it. Without that, it is the user's.
func TestStillOffered(t *testing.T) {
	for now, still := range map[string]bool{
		"10.9.9.9/32,172.16.0.0/12": true, "172.16.0.0/12": false, "10.0.0.0/8,172.16.0.0/12": false,
	} {
		r, token := changing(t)
		r.allowFull()
		r.host.set(func() { r.host.values[KeyOfferNets] = Value{Text: "10.0.0.0/8"} })
		r.want("the offer", r.set(phone, token, KeyOfferNets, "10.0.0.0/8,10.9.9.9/32"), 200, "")
		r.host.set(func() { r.host.values[KeyOfferNets] = Value{Text: now} })
		err := r.m.Undo(t.Context(), r.m.View().Change.ID)
		if still && (!errors.Is(err, errStillOffered) || r.m.View().Change == nil || r.logged("taken")) {
			t.Errorf("%s: %v, %q", now, err, r.ops())
		}
		if !still && (!errors.Is(err, errTaken) || r.m.View().Change != nil || !r.logged(protocol.ManagedTaken)) {
			t.Errorf("%s: %v, %q", now, err, r.ops())
		}
		if r.value(KeyOfferNets) != now {
			t.Errorf("%s has become %s", now, r.value(KeyOfferNets))
		}
	}
}

// What was offered behind blocked connections is not offered without them,
// also if that changes at the last moment.
func TestOfferedBehindBlockedConnections(t *testing.T) {
	for _, when := range []string{"never", "before", "at the last moment", "at the last moment, old tailscaled"} {
		r, token := changing(t)
		if when == "at the last moment, old tailscaled" {
			r.withoutCondition()
		}
		r.allowFull()
		r.host.set(func() { r.host.shields, r.host.values[KeyOfferNets] = true, Value{Text: "10.0.0.0/8"} })
		r.want("another network", r.set(phone, token, KeyOfferNets, "192.168.5.0/24"), 200, "")
		id := r.m.View().Change.ID
		open := func() { r.host.set(func() { r.host.onWrite, r.host.shields = nil, false }) }
		switch when {
		case "before":
			open()
		case "at the last moment", "at the last moment, old tailscaled":
			r.host.set(func() { r.host.onWrite = func() error { open(); return nil } })
		}
		err := r.m.Undo(t.Context(), id)
		want := errIncoming
		switch when {
		case "never":
			if err != nil || r.value(KeyOfferNets) != "10.0.0.0/8" {
				t.Errorf("the control: %v, %q", err, r.value(KeyOfferNets))
			}
			continue
		case "at the last moment": // tailscaled refuses it, and nothing is written
			want = ErrChanged
			if len(r.host.writes) != 1 {
				t.Errorf("%s: the writes %+v", when, r.host.writes)
			}
		}
		if c := r.m.View().Change; !errors.Is(err, want) || c == nil || c.Problem == "" || r.value(KeyOfferNets) != "192.168.5.0/24" {
			t.Errorf("%s: %v, %+v, %q", when, err, c, r.value(KeyOfferNets))
		}
	}
}
