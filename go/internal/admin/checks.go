package admin

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// The checks in the background. What they look for, and that they tell the
// same thing only once, is like in Android's AttentionWorker.kt and
// AttentionNotifyOnce.kt (c2224f4b). Unlike there, they never run more often
// than every six hours, they are not certain to run, and they forget what they
// have told when the layer ends.
//
// Each request of a check needs the way that the user has agreed to, see
// sameWay and sameTUN. It is compared again right before each one is sent.
const (
	checkEvery  = 6 * time.Hour
	checkSpread = time.Hour // up to so much later, each time
	checkTime   = 2 * time.Minute
	checkErrors = 3 // in a row, then they stop
)

// checks are those of one profile, only while its session stays the same. All
// of it needs Console.mu.
type checks struct {
	s     *session
	way   agreed
	state protocol.AdminChecks
	stop  func() bool // the timer
	// told has the items that were already counted as news.
	told   map[string]string // -> the part
	news   int
	failed int
}

// agreed is what the user has agreed to, see wayID and Host.TUNWay.
type agreed struct{ id, tun string }

type wayOnly struct{} // the key of the only way that a context's requests may take

// sameWay says if a request may take this way. Without a check, it may.
func sameWay(ctx context.Context, p Profile, w way, accounts []protocol.Account) bool {
	only, ok := ctx.Value(wayOnly{}).(agreed)
	return !ok || only.id == wayID(p, w, accounts)
}

// sameTUN is the same for TUN. For an account it counts as well: its tailscaled
// also connects through it. It can take some seconds, so it must not hold mu.
func (c *Console) sameTUN(ctx context.Context) bool {
	only, ok := ctx.Value(wayOnly{}).(agreed)
	if !ok {
		return true
	}
	tun, known := c.host.TUNWay(ctx)
	return known && tun == only.tun
}

func otherWay() error {
	return &failure{code: protocol.CodeAdminAsk, text: "how the profile connects may have changed, so this check sent nothing"}
}

// inBackground says that the context is one of a check.
func inBackground(ctx context.Context) bool { return ctx.Value(wayOnly{}) != nil }

// wayID is another one after each change of the server, the way, its question,
// the kill switch of any account, or the exit node of the one that connects.
func wayID(p Profile, w way, accounts []protocol.Account) string {
	ask := ""
	if w.ask != nil {
		ask = w.ask.Key
	}
	guarded, exit := []string{}, ""
	for _, a := range accounts {
		if a.Options.KillSwitch {
			guarded = append(guarded, a.ID)
		}
		if a.ID == w.via {
			exit = fmt.Sprintf("%t %s", a.Prefs != nil, a.ExitNode) // without Prefs it is not known
		}
	}
	slices.Sort(guarded)
	b, err := json.Marshal([]any{p.base(), w.key(), ask, guarded, exit})
	if err != nil {
		panic(err) // a mistake in the code
	}
	sum := sha256.Sum256(b) // the key may have a password
	return hex.EncodeToString(sum[:])
}

// SetChecks turns them on or off. If they are on, it starts them again.
func (c *Console) SetChecks(p protocol.AdminChecksParams) (protocol.AdminProfiles, error) {
	if !p.On {
		if err := c.storeChecks(p.Profile, false); err != nil {
			return protocol.AdminProfiles{}, err
		}
		c.mu.Lock()
		c.endChecks(p.Profile)
		c.mu.Unlock()
		c.tell()
		return c.Profiles()
	}
	s, err := c.session(p.Profile) // there must be a secret
	if err != nil {
		return protocol.AdminProfiles{}, err
	}
	ctx, cancel := context.WithTimeout(s.ctx, checkTimeout)
	defer cancel()
	if _, err := c.agreedWay(s); err != nil {
		return protocol.AdminProfiles{}, err
	}
	tun, known := c.host.TUNWay(ctx)
	if !known {
		return protocol.AdminProfiles{}, &failure{
			code: protocol.CodeState,
			text: "it is not known what TUN does now, so the checks would not know if their way changes. Try again when TUN's state is known",
		}
	}
	if err := c.storeChecks(p.Profile, true); err != nil {
		return protocol.AdminProfiles{}, err
	}
	id, err := c.agreedWay(s)
	if err != nil {
		return protocol.AdminProfiles{}, err
	}
	c.startChecks(s, agreed{id, tun}, counted(s.attention().Items))
	c.tell()
	return c.Profiles()
}

// agreedWay is the way right now, if it needs no answer of the user.
func (c *Console) agreedWay(s *session) (string, error) {
	accounts := c.host.Accounts()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.sessions[s.p.ID] != s {
		return "", &failure{code: protocol.CodeAdminChanged, text: "the profile has changed meanwhile"}
	}
	w, err := c.way(s.p, accounts)
	if err != nil {
		return "", &failure{code: protocol.CodeState, text: clean(err.Error())}
	}
	if w.ask != nil && c.allowed[s.p.ID] != w.ask.Key {
		return "", &failure{code: protocol.CodeAdminAsk, text: "answer the question about how the profile connects first"}
	}
	return wayID(s.p, w, accounts), nil
}

// startChecks: what the user can already see, or was told, is no news.
func (c *Console) startChecks(s *session, way agreed, visible []protocol.AdminItem) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.sessions[s.p.ID] != s {
		return // the answer says that there are no checks
	}
	k := &checks{s: s, way: way, told: map[string]string{}}
	if old := c.checks[s.p.ID]; old != nil {
		k.told, k.news, k.state = old.told, old.news, old.state
		k.state.Stopped, k.state.Error = "", ""
	}
	for _, i := range visible {
		k.told[itemKey(i)] = i.Part
	}
	c.endChecks(s.p.ID)
	c.checks[s.p.ID] = k
	c.schedule(k)
}

func (c *Console) storeChecks(id string, on bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.load(); err != nil {
		return err
	}
	all := slices.Clone(c.profiles)
	n := slices.IndexFunc(all, func(p Profile) bool { return p.ID == id })
	if n < 0 {
		return noProfile(id)
	}
	if all[n].Checks == on {
		return nil
	}
	all[n].Checks = on
	return c.store(all)
}

// tell lets the clients know that Found has changed. It must not hold mu.
func (c *Console) tell() {
	if c.Changed != nil {
		c.Changed()
	}
}

// endChecks needs mu.
func (c *Console) endChecks(id string) {
	if k := c.checks[id]; k != nil {
		if k.stop != nil {
			k.stop()
		}
		delete(c.checks, id)
	}
}

// schedule needs mu.
func (c *Console) schedule(k *checks) {
	wait := checkEvery + rand.N(checkSpread)
	k.state.Next = c.now().Add(wait).Unix()
	k.stop = c.after(wait, func() { c.check(k) })
}

// stopChecks needs mu. Only the user starts them again.
func (k *checks) stopChecks(why, text string) {
	if k.stop != nil {
		k.stop()
	}
	k.stop, k.state.Next = nil, 0
	k.state.Stopped, k.state.Error = why, text
}

// checksView is what the profile's checks do, and stops them if the way has
// changed. It needs mu.
func (c *Console) checksView(p Profile, w way, wayErr error, accounts []protocol.Account) *protocol.AdminChecks {
	k := c.checks[p.ID]
	switch {
	case !p.Checks:
		return nil
	case k == nil:
		return &protocol.AdminChecks{Stopped: protocol.AdminStopStart}
	case k.state.Stopped == "" && (wayErr != nil || k.way.id != wayID(p, w, accounts)):
		k.stopChecks(protocol.AdminStopWay, "")
	}
	state := k.state
	state.Unknown = slices.Clone(state.Unknown)
	return &state
}

// Found is for the snapshot. It asks nobody and reads no file.
func (c *Console) Found() (out []protocol.AdminFound) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for id, k := range c.checks {
		out = append(out, protocol.AdminFound{Profile: id, Name: clean(k.s.p.Name), News: k.news, Waiting: k.state.Waiting})
	}
	slices.SortFunc(out, func(a, b protocol.AdminFound) int {
		if a.Profile < b.Profile {
			return -1
		}
		return 1
	})
	return out
}

// counted are the kinds that Android has notifications for.
func counted(all []protocol.AdminItem) []protocol.AdminItem {
	return slices.DeleteFunc(slices.Clone(all), func(i protocol.AdminItem) bool {
		return !slices.Contains([]string{
			protocol.AdminWaitDevice, protocol.AdminWaitUser, protocol.AdminWaitRefused, protocol.AdminWaitOwn,
			protocol.AdminWaitExpiry, protocol.AdminWaitKey,
		}, i.Kind)
	})
}

// itemKey has the time too: a key that is renewed and then ends again is news.
func itemKey(i protocol.AdminItem) string { return fmt.Sprintf("%s %s %d", i.Kind, i.ID, i.At) }

// check is one check. Only one runs at a time, also of all profiles together.
func (c *Console) check(k *checks) {
	c.checking.Lock()
	defer c.checking.Unlock()
	accounts := c.host.Accounts()
	id := k.s.p.ID
	mayRun := func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.checks[id] != k || k.state.Stopped != "" {
			return false
		}
		w, err := c.way(k.s.p, accounts)
		if err != nil || k.way.id != wayID(k.s.p, w, accounts) {
			k.stopChecks(protocol.AdminStopWay, "")
			return false
		}
		k.state.Next = 0
		return true
	}
	if !mayRun() {
		c.tell()
		return
	}
	ctx, cancel := context.WithTimeout(context.WithValue(k.s.ctx, wayOnly{}, k.way), checkTime)
	in, read, err := k.s.look(ctx)
	cancel()
	c.mu.Lock()
	if c.checks[id] == k && k.state.Stopped == "" {
		c.finish(k, in, read, err)
	}
	c.mu.Unlock()
	c.tell()
}

// look reads what the attention page needs, one request after the other. It
// does not touch the lists in memory, so that no page waits for it or gets its
// error. read are the parts that it got as a whole. A part that the credential
// may not read, or that is not there, is no error if another one is.
func (s *session) look(ctx context.Context) (in seen, read []string, err error) {
	var refusal error
	some := false
	// next says whether to go on.
	next := func(name string, info protocol.AdminListed, allKnown bool, e error) bool {
		switch codeOf(e) {
		case protocol.CodeAdminForbidden, protocol.CodeAdminUnsupported, protocol.CodeAdminMissing, protocol.CodeAdminPlan:
			if refusal == nil {
				refusal = e
			}
			return true
		}
		if err = e; e != nil {
			return false
		}
		some = true
		if allKnown && info.Cut == 0 && info.Unread == 0 {
			read = append(read, name)
		}
		return true
	}
	for _, step := range []func() bool{
		func() bool {
			all, info, e := readList(ctx, s, readDevices)
			in.devices = all
			unknown := func(d protocol.AdminDevice) bool { return !d.External && d.Authorized == nil }
			return next(protocol.AdminPartDevices, info, !slices.ContainsFunc(all, unknown), e)
		},
		func() bool {
			all, info, e := readList(ctx, s, readUsers)
			in.users = all
			unknown := func(u protocol.AdminUser) bool { return s.p.Kind != kindHeadscale && u.Status == "" }
			return next(protocol.AdminPartUsers, info, !slices.ContainsFunc(all, unknown), e)
		},
		func() bool {
			all, info, e := readList(ctx, s, readKeys)
			in.keys = all
			return next(protocol.AdminPartKeys, info, true, e)
		},
		func() bool {
			if _, _, e := s.ownIDs(ctx); codeOf(e) == protocol.CodeAdminUnauthorized {
				err = e
			}
			return true
		},
	} {
		if !step() {
			break
		}
	}
	if !some && err == nil {
		err = refusal
	}
	in.refused = codeOf(err) == protocol.CodeAdminUnauthorized
	in.ownKey, in.ownExpires, _ = s.knownOwn()
	if in.refused || in.ownExpires != 0 || s.p.Kind == kindOAuth {
		read = append(read, protocol.AdminPartCredential)
	}
	return in, read, err
}

// finish needs mu.
func (c *Console) finish(k *checks, in seen, read []string, err error) {
	switch code := codeOf(err); {
	case err == nil:
	case in.refused:
		c.found(k, in, []string{protocol.AdminPartCredential})
		k.stopChecks(protocol.AdminStopRefused, clean(err.Error()))
		return
	case code == protocol.CodeAdminAsk || code == protocol.CodeAdminChanged || code == protocol.CodeState:
		k.stopChecks(protocol.AdminStopWay, clean(err.Error()))
		return
	case code == protocol.CodeAdminRedirect:
		k.stopChecks(protocol.AdminStopErrors, clean(err.Error()))
		return
	}
	if err != nil {
		k.failed++
		k.state.Error = clean(err.Error())
		if k.failed >= checkErrors {
			k.stopChecks(protocol.AdminStopErrors, k.state.Error)
			return
		}
		c.schedule(k)
		return
	}
	k.failed, k.state.Error, k.state.At = 0, "", c.now().Unix()
	c.found(k, in, read)
	c.schedule(k)
}

// found counts what is new. What was told about a part that was not read may
// still be there, and is no news the next time. It needs mu.
func (c *Console) found(k *checks, in seen, read []string) {
	items, told, news := counted(in.items(c.now().Unix())), map[string]string{}, false
	for key, part := range k.told {
		if !slices.Contains(read, part) {
			told[key] = part
		}
	}
	for _, i := range items {
		_, known := k.told[itemKey(i)]
		news = news || !known
		told[itemKey(i)] = i.Part
	}
	k.told, k.state.Waiting, k.state.Unknown = told, len(items), nil
	if news {
		k.news++
	}
	for _, name := range []string{
		protocol.AdminPartDevices, protocol.AdminPartUsers, protocol.AdminPartKeys, protocol.AdminPartCredential,
	} {
		if !slices.Contains(read, name) {
			k.state.Unknown = append(k.state.Unknown, name)
		}
	}
}
