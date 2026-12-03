package managed

import (
	"errors"
	"net/http"
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// This is what users agree to. A name must not get to mean more. If something
// is added here, users are asked again before it works, see access.go.
func TestRightsTable(t *testing.T) {
	guest := []string{"status", "exit_nodes", "settings", "unpair", "confirm", "identify", "elevate.request"}
	basic := []string{
		"status", "exit_nodes", "exit_node.set", "exit_node.clear", "settings", "settings.accept_dns", "settings.accept_routes",
		"settings.exit_node_lan_access.off", "settings.advertise_exit_node.off", "settings.advertise_routes.off", "settings.full_control.off",
	}
	rest := []string{"action.reconnect_relays", "unpair", "confirm", "identify"}
	owner := slices.Concat(basic, rest)
	full := slices.Concat(basic, []string{"settings.advertise_exit_node", "settings.advertise_routes"}, rest)
	with := []string{"status", "exit_nodes", "exit_node.set", "settings", "unpair", "confirm", "identify", "elevate.request"}
	if got := (&access{Full: true}).offered(); !slices.Equal(got.Owner, full) || !slices.Equal(got.Guest, guest) {
		t.Errorf("with full control: %+v", got)
	}
	var a access
	if got := a.offered(); !slices.Equal(got.Owner, owner) || !slices.Equal(got.Guest, guest) {
		t.Errorf("offered: %+v", got)
	}
	a.GuestExit = true
	if got := a.offered(); !slices.Equal(got.Owner, owner) || !slices.Equal(got.Guest, with) {
		t.Errorf("with the exit node for guests: %+v", got)
	}
	if got := a.now(); len(got.Owner) != 3 || len(got.Guest) != 3 {
		t.Errorf("without an agreement: %+v", got)
	}
	for _, r := range routes {
		known := slices.ContainsFunc(rights, func(one right) bool { return one.op == r.op })
		if r.op != "" && known != (r.handle != nil) {
			t.Errorf("%s has no handler or no right", r.path)
		}
	}
	if why, _ := a.mayOp("unknown", Owner, true); why == "" {
		t.Error("what is not in the table is allowed")
	}
}

// Devices that were paired before this version can do no more than the user
// was asked about then, until a new "yes" to exactly what is offered. It is
// kept, and ends with the pairings.
func TestAgreement(t *testing.T) {
	r := newRig(t)
	mine, theirs := r.pair(phone), r.pair(friend)
	refused := func(what string) {
		t.Helper()
		for _, path := range []string{"/v1/exit-nodes", "/v1/settings"} {
			r.want(what, r.call(phone, "GET", path, mine, ""), 403, "forbidden")
			r.want(what, r.call(friend, "GET", path, theirs, ""), 403, "forbidden")
		}
		r.want(what, r.choose(phone, mine, "nB"), 403, "forbidden")
		r.want(what, r.choose(phone, mine, ""), 403, "forbidden")
		r.want(what, r.confirm(phone, mine, "g"), 403, "forbidden")
		a := r.call(phone, "GET", "/v1/status", mine, "")
		if can := a.body["you"].(map[string]any)["can"].([]any); len(can) != 3 {
			t.Errorf("%s: it can %v", what, can)
		}
		if len(r.host.writes) > 0 {
			t.Errorf("%s: the writes: %+v", what, r.host.writes)
		}
		p := r.m.Page("")
		if !slices.Equal(p.Rights.Owner, firstRights) || !slices.Equal(p.Rights.Guest, firstRights) || !p.Offers.More {
			t.Errorf("%s: the page: %+v, %+v", what, p.Rights, p.Offers)
		}
	}
	refused("paired before")
	if !r.logged("denied op_not_agreed: exit_nodes") {
		t.Errorf("the journal: %q", r.ops())
	}
	r.restart()
	refused("after an update")
	same := r.m.Page("").Offers.Same
	for name, said := range map[string]protocol.ManagedRights{
		"nothing": {}, "only of owners": {Owner: same.Owner}, "those of the first version": r.m.Page("").Rights,
		"more": {Owner: append(slices.Clone(same.Owner), "x"), Guest: same.Guest}, "of another choice": r.m.Page("").Offers.GuestExit,
	} {
		if err := r.m.Agree(said); !errors.Is(err, errOtherRights) {
			t.Errorf("agreed to %s: %v", name, err)
		}
	}
	// A code without it gives nothing more either, and one with other rights
	// is none.
	if _, err := r.m.Code(t.Context(), &protocol.ManagedRights{}); !errors.Is(err, errOtherRights) || r.m.View().Code {
		t.Errorf("a code: %v", err)
	}
	r.showCode()
	refused("after a code")

	if _, err := r.m.Code(t.Context(), &same); err != nil {
		t.Fatal(err)
	}
	r.restart()
	r.want("agreed", r.choose(phone, mine, "nB"), 200, "")
	r.want("agreed, a guest", r.call(friend, "GET", "/v1/exit-nodes", theirs, ""), 200, "")
	if p := r.m.Page(""); p.Offers.More || !slices.Equal(p.Rights.Owner, same.Owner) || !slices.Equal(p.Rights.Guest, same.Guest) {
		t.Errorf("the page: %+v, %+v", p.Rights, p.Offers)
	}
	r.m.Off()
	<-r.served
	r.m.On()
	r.serve()
	r.want("off and on", r.call(phone, "GET", "/v1/exit-nodes", mine, ""), 200, "")

	r.host.set(func() { r.host.self.Node = "nNEW" })
	r.want("another node", r.call(phone, "GET", "/v1/status", mine, ""), 401, "unauthorized")
	if p := r.m.Page(""); !p.Offers.More || !r.m.store.data.Access.empty() {
		t.Errorf("another node keeps it: %+v", p.Offers)
	}
}

// A new right of a newer version is not among those that were agreed to.
func TestNewRight(t *testing.T) {
	r, token := changing(t)
	added := right{name: "identify.loud", op: opExitNodes, least: Guest}
	old := slices.Clone(rights)
	t.Cleanup(func() { rights = old })
	rights = append(slices.DeleteFunc(slices.Clone(rights), func(r right) bool { return r.name == opExitNodes }), added)
	r.restart()
	r.want("a new right", r.call(phone, "GET", "/v1/exit-nodes", token, ""), 403, "forbidden")
	if p := r.m.Page(""); !p.Offers.More || slices.Contains(p.Rights.Owner, added.name) || !slices.Contains(p.Offers.Same.Owner, added.name) {
		t.Errorf("the page: %+v, %+v", p.Rights, p.Offers)
	}
	r.agree()
	r.want("after a yes", r.call(phone, "GET", "/v1/exit-nodes", token, ""), 200, "")
}

// Guests choose no exit node before the user's "yes" to exactly that. Without
// it they turn none off in any case.
func TestGuestExit(t *testing.T) {
	r, _ := changing(t)
	guest := r.pair(friend)
	r.setExitNode(Value{Node: "nA"})
	refused := func(what string) {
		t.Helper()
		a := r.choose(friend, guest, "nB")
		if !a.is(403, "forbidden") || !strings.Contains(a.raw, "guests") {
			t.Errorf("%s: %d %s", what, a.status, a.raw)
		}
		st := r.call(friend, "GET", "/v1/status", guest, "")
		if strings.Contains(st.raw, opSetExitNode) {
			t.Errorf("%s: it can: %s", what, st.raw)
		}
		r.wantExitNode(what, Value{Node: "nA"})
	}
	refused("off at first")
	if !r.logged("denied op_guest_exit_off: exit_node.set") {
		t.Errorf("the journal: %q", r.ops())
	}
	offers := r.m.Page("").Offers
	for _, said := range []protocol.ManagedRights{{}, offers.Same} {
		if err := r.m.SetGuestExit(true, said); !errors.Is(err, errOtherRights) {
			t.Errorf("on without its question: %v", err)
		}
	}
	refused("still off")
	r.allowGuests()
	r.restart()
	if !r.m.View().GuestExit {
		t.Error("it is not on")
	}
	a := r.choose(friend, guest, "nB")
	id, _, _ := r.guard(a)
	r.want("turning it off", r.choose(friend, guest, ""), 403, "forbidden")
	// Off is at once, and undoes it.
	if err := r.m.SetGuestExit(false, protocol.ManagedRights{}); err != nil {
		t.Fatal(err)
	}
	r.allowGuests() // too late for that change
	r.settled("off")
	r.wantExitNode("off", Value{Node: "nA"})
	if !r.logged("reverted " + dueRight + ": exit_node") {
		t.Errorf("the journal: %q", r.ops())
	}
	r.want("its confirmation", r.confirm(friend, guest, id), 404, "not_found")
	if err := r.m.SetGuestExit(false, protocol.ManagedRights{}); err != nil {
		t.Fatal(err)
	}
	refused("off again")
	r.restart()
	refused("off after a restart")
}

// A phone that cannot confirm a change cannot make one.
func TestOldPhone(t *testing.T) {
	r, token := changing(t)
	old := func(q *http.Request) { q.Header.Del("X-Tailsocks-Remote") }
	a := r.callWith(phone, "POST", "/v1/exit-node", token, `{"id":"nB"}`, old)
	if !a.is(403, "forbidden") || !strings.Contains(a.raw, "Update") || len(r.host.writes) > 0 {
		t.Errorf("%d %s, %+v", a.status, a.raw, r.host.writes)
	}
	if a := r.callWith(phone, "GET", "/v1/status", token, "", old); !a.is(200, "") || strings.Contains(a.raw, opSetExitNode) {
		t.Errorf("its status: %s", a.raw)
	}
	r.want("the control", r.choose(phone, token, "nB"), 200, "")
}

// What is not on the disk is not allowed, and what is not allowed any more
// holds at once.
func TestAccessNotSaved(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("NOT CHECKED: this needs rights that count")
	}
	r, _ := changing(t)
	guest := r.pair(friend)
	offers := r.m.Page("").Offers.GuestExit
	if err := os.Chmod(r.dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(r.dir, 0o700) })
	if err := r.m.SetGuestExit(true, offers); err == nil || r.m.View().GuestExit {
		t.Errorf("not saved, but on: %v", err)
	}
	r.want("not saved", r.choose(friend, guest, "nB"), 403, "forbidden")
	if err := os.Chmod(r.dir, 0o700); err != nil {
		t.Fatal(err)
	}
	r.allowGuests()
	if err := os.Chmod(r.path(), 0o400); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(r.dir, 0o500); err != nil {
		t.Fatal(err)
	}
	if err := r.m.SetGuestExit(false, protocol.ManagedRights{}); err == nil || !strings.Contains(err.Error(), "restart") {
		t.Errorf("the error: %v", err)
	}
	r.want("off at once", r.choose(friend, guest, "nB"), 403, "forbidden")
}
