package admin

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const (
	maxTargets = 100
	planAge    = 10 * time.Minute // without any apply

	// Of one apply. Together they are shorter than the client waits.
	lookTimeout   = 15 * time.Second
	changeTimeout = requestTimeout + 2*time.Second
	checkTimeout  = 8 * time.Second
)

// kind is what can be changed. A new page adds its own ones to kinds in an
// init, and sends them in backend.apply or in apply.
type kind struct {
	targets int // 0 or 1, or several
	// check says if the parameters make sense, and puts them in one form.
	check func(p *protocol.AdminChangeParams) error
	// look reads the target and says what would change. After the change it
	// must say AdminSkipUnchanged, or that the target is missing if gone.
	look func(ctx context.Context, l *looker, id string) (protocol.AdminPlanned, error)
	gone bool
	// unchecked: the server does not show the new state for sure.
	unchecked bool
	// journal hides what does not belong there, such as an email address.
	journal func(string) string
	// apply is for what no other server has. Without it, the backend does it.
	apply func(ctx context.Context, b backend, c *change) (secret string, err error)
}

const several = maxTargets

var kinds = map[string]kind{}

func addKind(action string, k kind) {
	if _, ok := kinds[action]; ok {
		panic("two kinds of " + action)
	}
	kinds[action] = k
}

// change is one target of a plan.
type change struct {
	protocol.AdminPlanned
	params protocol.AdminChangeParams
	// made is the device that apply has let in, also if that is not all right.
	made *protocol.AdminDevice
}

// plan is what the user was asked about.
type plan struct {
	id      string
	s       *session
	kind    kind
	changes []change // without those that are skipped
	at      time.Time
}

// looker reads targets. For several of them it reads the whole list once.
type looker struct {
	s      *session
	b      backend
	params protocol.AdminChangeParams
	mine   mine
	// Of the credential, see ownIDs.
	ownKey, ownUser string

	many    bool
	devices map[string]protocol.AdminDevice
	users   map[string]protocol.AdminUser
	keys    map[string]protocol.AdminKey
}

func (s *session) looker(ctx context.Context, b backend, params protocol.AdminChangeParams) (*looker, error) {
	key, user, err := s.ownIDs(ctx)
	if err != nil {
		return nil, err
	}
	return &looker{s: s, b: b, params: params, mine: s.c.mine(ctx, s.p), ownKey: key, ownUser: user}, nil
}

// find returns one target, from all if there are several.
func find[T any](ctx context.Context, many bool, all *map[string]T, id string,
	one func(context.Context, string) (T, error),
	read func(context.Context) ([]T, int, error), idOf func(T) string,
) (found T, err error) {
	if !many {
		return one(ctx, id)
	}
	if *all == nil {
		list, _, err := read(ctx)
		if err != nil {
			return found, err
		}
		*all = make(map[string]T, len(list))
		for _, entry := range list {
			(*all)[idOf(entry)] = entry
		}
	}
	found, ok := (*all)[id]
	if !ok {
		return found, missing("it is not there any more")
	}
	return found, nil
}

func (l *looker) device(ctx context.Context, id string) (protocol.AdminDevice, error) {
	return find(ctx, l.many, &l.devices, id, l.b.device, l.b.devices, func(d protocol.AdminDevice) string { return d.ID })
}

func (l *looker) user(ctx context.Context, id string) (protocol.AdminUser, error) {
	return find(ctx, l.many, &l.users, id, l.b.user, l.b.users, func(u protocol.AdminUser) string { return u.ID })
}

func (l *looker) key(ctx context.Context, id string) (protocol.AdminKey, error) {
	return find(ctx, l.many, &l.keys, id, l.b.key, l.b.keys, func(k protocol.AdminKey) string { return k.ID })
}

// checkChange needs the right targets, each of them once.
func checkChange(p *protocol.AdminChangeParams) (kind, error) {
	k, ok := kinds[p.Action]
	if !ok {
		return k, bad(fmt.Errorf("there is no action %.40q", p.Action))
	}
	p.Targets = slices.Clone(p.Targets)
	slices.Sort(p.Targets)
	p.Targets = slices.Compact(p.Targets)
	switch n := len(p.Targets); {
	case n > maxTargets:
		return k, bad(fmt.Errorf("a change can be for up to %d at a time", maxTargets))
	case k.targets == 0 && n != 0, k.targets == 1 && n != 1, k.targets > 1 && n == 0:
		return k, bad(fmt.Errorf("%d is the wrong number of targets for %s", n, p.Action))
	case slices.ContainsFunc(p.Targets, func(id string) bool { return !validID(id) }):
		return k, bad(errors.New("a target is no ID"))
	}
	if err := k.check(p); err != nil {
		return k, bad(err)
	}
	return k, nil
}

// Preview reads all targets from the server, and changes nothing.
func (c *Console) Preview(ctx context.Context, params protocol.AdminChangeParams) (out protocol.AdminPreview, err error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	k, err := checkChange(&params)
	if err != nil {
		return out, err
	}
	s, err := c.session(params.Profile)
	if err != nil {
		return out, err
	}
	if !s.p.Writable {
		return out, readOnly()
	}
	b, err := s.backend(ctx)
	if err != nil {
		return out, err
	}
	var about protocol.AdminListed
	if b.about(&about); !slices.Contains(about.Actions, params.Action) {
		return out, unsupported(params.Action)
	}
	if err := checkKeyOwner(about, params); err != nil {
		return out, bad(err)
	}
	l, err := s.looker(ctx, b, params)
	if err != nil {
		return out, err
	}
	l.many = len(params.Targets) > 1
	targets := params.Targets
	if k.targets == 0 {
		targets = []string{""}
	}
	out = protocol.AdminPreview{Action: params.Action}
	var changes []change
	for _, id := range targets {
		planned, err := k.look(ctx, l, id)
		if isMissing(err) {
			planned = protocol.AdminPlanned{ID: id, Name: id, Skip: protocol.AdminSkipGone}
		} else if err != nil {
			return out, err
		}
		out.Targets = append(out.Targets, planned)
		if planned.Skip == "" {
			changes = append(changes, change{AdminPlanned: planned, params: params})
		}
	}
	if len(changes) == 0 {
		return out, nil
	}
	p := &plan{id: rand.Text(), s: s, kind: k, changes: changes, at: c.now()}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.sessions[s.p.ID] != s {
		return out, &failure{code: protocol.CodeAdminChanged, text: "the profile has changed meanwhile"}
	}
	c.plans[s.p.ID], out.Plan = p, p.id
	time.AfterFunc(planAge, func() { c.expire(p) })
	return out, nil
}

// expire forgets a plan that nobody has used: it can have a secret.
func (c *Console) expire(p *plan) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.plans[p.s.p.ID] == p && c.now().Sub(p.at) >= planAge {
		delete(c.plans, p.s.p.ID)
	}
}

// next takes the next change out of a plan, so that no other call gets it. The
// last one also removes the plan.
func (c *Console) next(s *session, id string) (p *plan, ch change, left int, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	p = c.plans[s.p.ID]
	if p == nil || id == "" || p.id != id || p.s != s || c.now().Sub(p.at) > planAge {
		return nil, ch, 0, &failure{
			code: protocol.CodeAdminChanged,
			text: "this change is too old, or something else was asked since then. Nothing was sent, so look at it again",
		}
	}
	ch, p.changes, p.at = p.changes[0], p.changes[1:], c.now()
	if len(p.changes) == 0 {
		delete(c.plans, s.p.ID)
	}
	return p, ch, len(p.changes), nil
}

// stops says that an error is also true for the targets that come next.
func stops(result protocol.AdminResult) bool {
	switch result.Code {
	case protocol.CodeAdminUnauthorized, protocol.CodeAdminForbidden, protocol.CodeAdminPlan,
		protocol.CodeAdminLimited, protocol.CodeAdminNoAnswer, protocol.CodeAdminServer, protocol.CodeAdminAsk,
		protocol.CodeAdminReadOnly, protocol.CodeAdminRedirect, codeJournal:
		return true
	}
	return result.Result == protocol.AdminUnknown
}

const codeJournal = "admin_journal" // the journal cannot be written

// Apply makes the next change of a plan. A client that leaves does not end it,
// but the end of layer does, and then the result is not known.
func (c *Console) Apply(layer context.Context, params protocol.AdminApplyParams) (out protocol.AdminApplied, err error) {
	s, err := c.session(params.Profile)
	if err != nil {
		return out, err
	}
	if !s.change.TryLock() {
		return out, &failure{code: protocol.CodeState, text: "another change of this profile has not ended yet"}
	}
	defer s.change.Unlock()
	p, ch, left, err := c.next(s, params.Plan)
	if err != nil {
		return out, err
	}
	result, secret := s.make(layer, p, &ch)
	out = protocol.AdminApplied{Results: []protocol.AdminResult{result}, Left: left, Secret: secret}
	if left == 0 || !stops(result) {
		return out, nil
	}
	out.Left = 0
	for _, rest := range p.changes {
		out.Results = append(out.Results, protocol.AdminResult{
			ID: rest.ID, Name: rest.Name, Result: protocol.AdminNotSent, Code: result.Code, Error: result.Error,
		})
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.plans[s.p.ID] == p {
		delete(c.plans, s.p.ID)
	}
	return out, nil
}

// make makes one change, if the server still says what the user was asked
// about. It is in the journal before it is sent.
func (s *session) make(layer context.Context, p *plan, ch *change) (result protocol.AdminResult, secret string) {
	result = protocol.AdminResult{ID: ch.ID, Name: ch.Name, Result: protocol.AdminNotSent}
	b, err := s.unchanged(layer, p, ch)
	if err != nil {
		result.Code, result.Error = codeOf(err), clean(err.Error())
		return result, ""
	}
	shown := p.kind.journal
	if shown == nil {
		shown = func(s string) string { return s }
	}
	line := journalLine{Change: rand.Text(), AdminEntry: protocol.AdminEntry{
		At: s.c.now().Unix(), Profile: s.p.Name, Action: ch.params.Action, Target: shown(ch.Name), ID: ch.ID,
		Before: shown(joined(ch.Before)), After: shown(joined(ch.After)), Result: protocol.AdminUnknown,
	}}
	if err := s.c.journal.write(line); err != nil {
		result.Code, result.Error = codeJournal, "nothing was sent, because the journal cannot be written: "+err.Error()
		return result, ""
	}

	s.outdated()
	ctx, cancel := context.WithTimeout(layer, changeTimeout)
	if p.kind.apply != nil {
		secret, err = p.kind.apply(ctx, b, ch)
	} else {
		secret, err = b.apply(ctx, ch)
	}
	cancel()
	s.outdated()

	var f *failure
	switch {
	case err == nil:
		result.Result = protocol.AdminDone
		s.checkDone(layer, b, p, ch, &result)
	case errors.As(err, &f) && f.unsure:
		result.Result = protocol.AdminUnknown
	default:
		result.Result = protocol.AdminFailed
	}
	if err != nil {
		result.Code, result.Error = codeOf(err), clean(err.Error())
	}
	if f != nil {
		line.Request = f.request
	}
	if ch.made != nil {
		line.ID, result.Device = ch.made.ID, strings.Join(append([]string{ch.made.Name}, ch.made.IPs...), ", ")
	}
	line.Result, line.Error = result.Result, shown(result.Error)
	if err := errors.Join(s.c.journal.write(line), s.c.journal.trim()); err != nil {
		// The result itself is right.
		result.Error = clean(result.Error + " (the journal could not be written: " + err.Error() + ")")
	}
	return result, secret
}

// unchanged reads the target once more. The warnings count too: this computer
// may use it as its exit node since then.
func (s *session) unchanged(layer context.Context, p *plan, ch *change) (backend, error) {
	ctx, cancel := context.WithTimeout(layer, lookTimeout)
	defer cancel()
	b, err := s.backend(ctx)
	if err != nil {
		return nil, err
	}
	l, err := s.looker(ctx, b, ch.params)
	if err != nil {
		return nil, err
	}
	now, err := p.kind.look(ctx, l, ch.ID)
	if err != nil {
		return nil, err
	}
	if !reflect.DeepEqual(now, ch.AdminPlanned) {
		return nil, &failure{
			code: protocol.CodeAdminChanged,
			text: "it has changed since the question. Nothing was sent, so look at it again",
		}
	}
	return b, nil
}

// checkDone looks at what the server has accepted. Without an answer it stays
// accepted, but not checked.
func (s *session) checkDone(layer context.Context, b backend, p *plan, ch *change, result *protocol.AdminResult) {
	if p.kind.unchecked || p.kind.targets == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(layer, checkTimeout)
	defer cancel()
	l, err := s.looker(ctx, b, ch.params)
	if err != nil {
		return
	}
	now, err := p.kind.look(ctx, l, ch.ID)
	switch {
	case err == nil && now.Skip == protocol.AdminSkipUnchanged, p.kind.gone && isMissing(err):
		result.Checked = true
	case err == nil || isMissing(err):
		result.Result, result.Code = protocol.AdminUnknown, protocol.CodeAdminConflict
		result.Error = "the server has accepted the change, but does not show it"
	}
}
