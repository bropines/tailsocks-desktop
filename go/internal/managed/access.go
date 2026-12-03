package managed

import (
	"errors"
	"slices"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// What paired devices may do is in this table, and the user must have agreed
// to it: to each of these names, for each class. The questions of the app
// show what Page offers, and the "yes" sends it back, so nobody agrees to
// something else. It is kept next to the pairings. A new version that can do
// more gives them nothing before a new "yes": its new names are not among
// those that the user has agreed to. So a name must never get to mean more.
// Give what is new a new name.

// right is something that a device may do. name is for the user's agreement,
// and op is Android's name for the operation that it is a part of.
type right struct {
	name, op string
	least    Class
	// exit also lets guests use it, if the user allows them to choose the
	// exit node.
	exit bool
	// full needs full control.
	full bool
	// guestOnly is for guests alone: an owner has nothing to ask for.
	guestOnly bool
	// guarded is undone unless it is confirmed, so it is not for a device that
	// does not know that (request.modern).
	guarded bool
}

const (
	rightChooseExit = "exit_node.set"
	rightClearExit  = "exit_node.clear"
)

// rights is everything, in the order of status.you.can.
var rights = []right{
	{name: opStatus, op: opStatus, least: Guest},
	{name: opExitNodes, op: opExitNodes, least: Guest},
	{name: rightChooseExit, op: opSetExitNode, least: Owner, exit: true, guarded: true},
	{name: rightClearExit, op: opSetExitNode, least: Owner, guarded: true},
	{name: opSettings, op: opSettings, least: Guest},
	{name: "settings.accept_dns", op: opSetSetting, least: Owner, guarded: true},
	{name: "settings.accept_routes", op: opSetSetting, least: Owner, guarded: true},
	{name: "settings.exit_node_lan_access.off", op: opSetSetting, least: Owner, guarded: true},
	{name: "settings.advertise_exit_node.off", op: opSetSetting, least: Owner},
	{name: "settings.advertise_routes.off", op: opSetSetting, least: Owner},
	{name: "settings.full_control.off", op: opSetSetting, least: Owner},
	{name: "settings.advertise_exit_node", op: opSetSetting, least: Owner, full: true, guarded: true},
	{name: "settings.advertise_routes", op: opSetSetting, least: Owner, full: true, guarded: true},
	{name: "action.reconnect_relays", op: opAction, least: Owner},
	{name: opUnpair, op: opUnpair, least: Guest},
	{name: opConfirm, op: opConfirm, least: Guest},
	{name: opIdentify, op: opIdentify, least: Guest},
	// A guest may ask. The user decides, and the system confirms who it is.
	{name: opElevate, op: opElevate, least: Guest, guestOnly: true},
}

// firstRights are those of the first version. It asked the user about exactly
// these, and did not write that down.
var firstRights = []string{opStatus, opUnpair, opIdentify}

// access is what the user has chosen and agreed to. It is empty at first.
type access struct {
	// GuestExit lets guests choose the exit node.
	GuestExit bool `json:"guestExitNode,omitempty"`
	// Full lets owners do what needs full control. No device can turn it on.
	Full bool `json:"full,omitempty"`
	// Owner and Guest are names of rights.
	Owner []string `json:"owner,omitempty"`
	Guest []string `json:"guest,omitempty"`
}

func (a *access) empty() bool { return !a.GuestExit && !a.Full && len(a.Owner)+len(a.Guest) == 0 }

func (a *access) agreed(name string, class Class) bool {
	switch class {
	case Owner:
		return slices.Contains(firstRights, name) || slices.Contains(a.Owner, name)
	case Guest:
		return slices.Contains(firstRights, name) || slices.Contains(a.Guest, name)
	}
	return false
}

// offers says whether the class could have it with these choices. It does not
// ask whether the user has agreed to it.
func (r *right) offers(class Class, a *access) bool {
	return r.least != Nobody && !(r.guestOnly && class != Guest) && (!r.full || a.Full) && (class >= r.least || r.exit && class == Guest && a.GuestExit)
}

// offered is what the next "yes" to these choices allows.
func (a *access) offered() protocol.ManagedRights {
	return a.list(func(r *right, class Class) bool { return r.offers(class, a) })
}

// now is what paired devices may do.
func (a *access) now() protocol.ManagedRights {
	return a.list(func(r *right, class Class) bool { return a.allows(r, class) })
}

func (a *access) allows(r *right, class Class) bool {
	return r.offers(class, a) && a.agreed(r.name, class)
}

func (a *access) list(has func(r *right, class Class) bool) protocol.ManagedRights {
	out := protocol.ManagedRights{Owner: []string{}, Guest: []string{}}
	for n := range rights {
		if r := &rights[n]; has(r, Owner) {
			out.Owner = append(out.Owner, r.name)
		}
		if r := &rights[n]; has(r, Guest) {
			out.Guest = append(out.Guest, r.name)
		}
	}
	return out
}

// may says why not, for the journal and for the device. "" lets it go on.
func (a *access) may(r *right, class Class, modern bool) (why string, answer refusal) {
	switch {
	case r.full && !a.Full && class >= r.least:
		return "op_needs_full: " + r.op, refusal{"needs_full", "full control is off on this computer"}
	case !r.offers(class, a):
		if r.exit && class == Guest {
			return "op_guest_exit_off: " + r.op, refusal{"forbidden", "guests may not choose the exit node of this computer"}
		}
		return "op_not_allowed: " + r.op, refusal{"forbidden", "this needs the rights of an owner"}
	case !a.agreed(r.name, class):
		return "op_not_agreed: " + r.op, refusal{"forbidden", "the user of this computer has not allowed this yet. It is asked for on its page about remote management"}
	case r.guarded && !modern:
		return "op_old_version: " + r.op, refusal{"forbidden", "this version of TailSocks cannot confirm a change, so this computer does not make it. Update TailSocks"}
	}
	return "", refusal{}
}

func rightOf(name string) *right {
	return &rights[slices.IndexFunc(rights, func(r right) bool { return r.name == name })]
}

// mayOp is for an operation with several rights: one of them is enough to go
// on, and then its handler asks for the right itself.
func (a *access) mayOp(op string, class Class, modern bool) (why string, answer refusal) {
	for n := range rights {
		if r := &rights[n]; r.op == op {
			w, refused := a.may(r, class, modern)
			if w == "" {
				return "", refusal{}
			}
			if why == "" {
				why, answer = w, refused
			}
		}
	}
	if why == "" { // it has no right, so it is never allowed
		return "op_never: " + op, refusal{Error: "forbidden"}
	}
	return why, answer
}

// can lists the operations that a device may use now.
func (a *access) can(class Class, modern bool) []string {
	out := []string{}
	for n := range rights {
		op := rights[n].op
		if why, _ := a.mayOp(op, class, modern); why == "" && !slices.Contains(out, op) {
			out = append(out, op)
		}
	}
	return out
}

var errOtherRights = errors.New("what paired devices would be allowed to do is not what the question said. Read it again")

// agree needs mu. It changes the choices and what the user has agreed to in
// one write, and what is not on the disk is not allowed. said is what the
// question has shown.
func (m *Manager) agree(change func(a *access), said protocol.ManagedRights) error {
	old := m.store.data.Access
	next := old
	change(&next)
	offered := next.offered()
	if !slices.Equal(offered.Owner, said.Owner) || !slices.Equal(offered.Guest, said.Guest) {
		return errOtherRights
	}
	next.Owner, next.Guest = offered.Owner, offered.Guest
	m.store.data.Access = next
	if err := m.save(false); err != nil {
		m.store.data.Access = old
		return err
	}
	return nil
}

// Agree is the user's "yes" to what the question has said.
func (m *Manager) Agree(said protocol.ManagedRights) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.agree(func(*access) {}, said)
}

// SetGuestExit needs the user's "yes" to said for on. Off is at once, and
// undoes an open change of a guest.
func (m *Manager) SetGuestExit(on bool, said protocol.ManagedRights) error {
	return m.choose(func(a *access) { a.GuestExit = on }, on, said)
}

// SetFull is the same for full control, and for changes that needed it.
func (m *Manager) SetFull(on bool, said protocol.ManagedRights) error {
	return m.choose(func(a *access) { a.Full = on }, on, said)
}

func (m *Manager) choose(change func(a *access), on bool, said protocol.ManagedRights) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if on {
		return m.agree(change, said)
	}
	change(&m.store.data.Access)
	return offAnyway(m.removed())
}

func (m *Manager) offers() *protocol.ManagedOffers {
	now := m.store.data.Access
	guests, full := now, now
	guests.GuestExit, full.Full = true, true
	o := &protocol.ManagedOffers{Same: now.offered(), GuestExit: guests.offered(), Full: full.offered()}
	has := now.now()
	o.More = len(has.Owner) < len(o.Same.Owner) || len(has.Guest) < len(o.Same.Guest)
	return o
}
