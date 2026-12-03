package admin

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const (
	// All of one call together. The layer's clients wait for 60 seconds.
	callTimeout = 45 * time.Second

	maxEntries = 10_000 // of one list
	maxLists   = 6      // in memory, of all profiles together
	anyAge     = time.Duration(-1)
)

type listKey struct{ profile, name string }

// listEntry is never changed, only replaced.
type listEntry struct {
	entries any // a slice
	info    protocol.AdminListed
	at      time.Time
	used    time.Time
}

// fetch lets only one request for a list run at a time. Whoever waited for it
// takes what it brought, also an error.
type fetch struct {
	mu   sync.Mutex
	done time.Time
	err  error
}

func (s *session) fetchOf(name string) *fetch {
	s.mu.Lock()
	defer s.mu.Unlock()
	f := s.fetch[name]
	if f == nil {
		f = &fetch{}
		s.fetch[name] = f
	}
	return f
}

// kept is the list in memory if it is not older than maxAge, or nil. The
// session must still be the profile's.
func (s *session) kept(name string, maxAge time.Duration) *listEntry {
	s.c.mu.Lock()
	defer s.c.mu.Unlock()
	now := s.c.now()
	entry := s.c.lists[listKey{s.p.ID, name}]
	if s.c.sessions[s.p.ID] != s || entry == nil || maxAge != anyAge && now.Sub(entry.at) >= maxAge {
		return nil
	}
	entry.used = now
	return entry
}

// keep replaces a list, and drops those that were not used for the longest
// time. changed is from before the request.
func (s *session) keep(name string, entry *listEntry, changed int64) {
	s.c.mu.Lock()
	defer s.c.mu.Unlock()
	if s.c.sessions[s.p.ID] != s || s.changed.Load() != changed {
		return
	}
	s.c.lists[listKey{s.p.ID, name}] = entry
	for len(s.c.lists) > maxLists {
		var oldest listKey
		for key, e := range s.c.lists {
			if e != entry && (oldest == listKey{} || e.used.Before(s.c.lists[oldest].used)) {
				oldest = key
			}
		}
		delete(s.c.lists, oldest)
	}
}

// outdated drops all lists of the profile before and after a change.
func (s *session) outdated() {
	s.c.mu.Lock()
	defer s.c.mu.Unlock()
	s.changed.Add(1)
	for key := range s.c.lists {
		if key.profile == s.p.ID {
			delete(s.c.lists, key)
		}
	}
}

// reader reads a whole list. unread are the entries without a meaning.
type reader[T any] func(ctx context.Context, b backend) (all []T, unread int, err error)

// list is a list that is not older than maxAge, or is read now. Nobody may
// change the entries: others may have the same ones.
func list[T any](ctx context.Context, s *session, name string, maxAge time.Duration, read reader[T]) ([]T, protocol.AdminListed, error) {
	began := s.c.now()
	if e := s.kept(name, maxAge); e != nil {
		return e.entries.([]T), e.info, nil
	}
	fetch := s.fetchOf(name)
	fetch.mu.Lock()
	defer fetch.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, protocol.AdminListed{}, err // the client left while it waited
	}
	if fetch.done.After(began) {
		if fetch.err != nil {
			return nil, protocol.AdminListed{}, fetch.err
		}
		if e := s.kept(name, anyAge); e != nil {
			return e.entries.([]T), e.info, nil
		}
	}
	before := s.changed.Load()
	all, info, err := readList(ctx, s, read)
	// Nobody else needs the error of a client that left, or a list that may
	// be from before a change.
	if errors.Is(ctx.Err(), context.Canceled) || s.changed.Load() != before {
		return all, info, err
	}
	fetch.done, fetch.err = s.c.now(), err
	if err != nil {
		return nil, info, err
	}
	s.keep(name, &listEntry{entries: all, info: info, at: fetch.done, used: fetch.done}, before)
	return all, info, nil
}

func readList[T any](ctx context.Context, s *session, read reader[T]) ([]T, protocol.AdminListed, error) {
	var info protocol.AdminListed
	b, err := s.backend(ctx)
	if err != nil {
		return nil, info, err
	}
	// From before the request, so that the list is never newer than it says.
	info.At = s.c.now().Unix()
	b.about(&info)
	all, unread, err := read(ctx, b)
	if err != nil {
		return nil, info, err
	}
	info.Unread, info.Cut = unread, max(len(all)-maxEntries, 0)
	// Not only a part of what would stay in memory as a whole.
	return append([]T{}, all[:len(all)-info.Cut]...), info, nil
}

func maxAge(refresh bool) time.Duration {
	if refresh {
		return 0
	}
	return anyAge
}

// Devices, Users and Keys answer from memory unless a new list is wanted.
func (c *Console) Devices(ctx context.Context, p protocol.AdminListParams) (out protocol.AdminDevices, err error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	s, err := c.session(p.Profile)
	if err != nil {
		return out, err
	}
	all, info, err := list(ctx, s, "devices", maxAge(p.Refresh), readDevices)
	if err != nil {
		return out, err
	}
	mine := c.mine(ctx, s.p)
	out = protocol.AdminDevices{List: info, Devices: make([]protocol.AdminDevice, len(all))}
	for n, d := range all {
		d.Own, d.Exit = mine.own(d), mine.exit(d)
		out.Devices[n] = d
	}
	return out, nil
}

func readDevices(ctx context.Context, b backend) ([]protocol.AdminDevice, int, error) {
	return b.devices(ctx)
}

func readUsers(ctx context.Context, b backend) ([]protocol.AdminUser, int, error) {
	return b.users(ctx)
}

func readKeys(ctx context.Context, b backend) ([]protocol.AdminKey, int, error) {
	return b.keys(ctx)
}

func (c *Console) Users(ctx context.Context, p protocol.AdminListParams) (out protocol.AdminUsers, err error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	s, err := c.session(p.Profile)
	if err != nil {
		return out, err
	}
	all, info, err := list(ctx, s, "users", maxAge(p.Refresh), readUsers)
	if err != nil {
		return out, err
	}
	_, user, err := s.ownIDs(ctx)
	if err != nil {
		return out, err
	}
	mine := c.mine(ctx, s.p)
	out = protocol.AdminUsers{List: info, Users: make([]protocol.AdminUser, len(all))}
	for n, u := range all {
		u.Own = mine.isUser(u, user)
		out.Users[n] = u
	}
	return out, nil
}

func (c *Console) Keys(ctx context.Context, p protocol.AdminListParams) (out protocol.AdminKeys, err error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	s, err := c.session(p.Profile)
	if err != nil {
		return out, err
	}
	all, info, err := list(ctx, s, "keys", maxAge(p.Refresh), readKeys)
	if err != nil {
		return out, err
	}
	own, _, err := s.ownIDs(ctx)
	if err != nil {
		return out, err
	}
	out = protocol.AdminKeys{List: info, Keys: make([]protocol.AdminKey, len(all))}
	for n, k := range all {
		k.Own = k.ID == own
		out.Keys[n] = k
	}
	return out, nil
}

const (
	// As long as Android remembers the devices, or that it could not get
	// them, for the versions.
	versionAge    = 5 * time.Minute
	versionFailed = time.Minute
)

// Version finds the version of an account's device. A problem with a profile
// is no problem here: then it is not known. It never asks the user anything.
func (c *Console) Version(ctx context.Context, account, node string) (out protocol.AdminVersion, err error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	profiles, err := c.Profiles()
	if err != nil {
		return out, err
	}
	for _, a := range c.host.Accounts() {
		if a.ID != account {
			continue
		}
		for _, n := range a.Peers {
			if n.ID != node {
				continue
			}
			for _, p := range profiles.Profiles {
				if !p.Secret || p.Ask != nil || p.Problem != "" || !fits(p.Kind, a) {
					continue
				}
				if found, ok := c.versionFrom(ctx, p.ID, n); ok {
					return found, nil
				}
			}
		}
	}
	return out, nil
}

func (c *Console) versionFrom(ctx context.Context, profile string, node protocol.Node) (out protocol.AdminVersion, ok bool) {
	s, err := c.session(profile)
	if err != nil {
		return out, false
	}
	fetch := s.fetchOf("devices")
	fetch.mu.Lock()
	failed := fetch.err != nil && c.now().Sub(fetch.done) < versionFailed
	fetch.mu.Unlock()
	if failed && s.kept("devices", versionAge) == nil {
		return out, false
	}
	all, info, err := list(ctx, s, "devices", versionAge, readDevices)
	if err != nil {
		return out, false
	}
	for _, d := range all {
		if sameNode(s.p, d, node) && sameName(d.Name, node.Name) {
			return protocol.AdminVersion{Version: d.Version, At: info.At, Profile: s.p.Name}, d.Version != ""
		}
	}
	return out, false
}
