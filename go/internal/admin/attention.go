package admin

import (
	"cmp"
	"context"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// What waits for a person. The rules and their limits are those of Android's
// Attention.kt (c2224f4b), but an auth key also counts if it has just expired.
const (
	attentionWindow = 7 * 24 * time.Hour // before and after something ends
	attentionAge    = 15 * time.Minute   // of a list. An older one says nothing
	maxItems        = 500
)

// waits has the order of the items.
var waits = []string{
	protocol.AdminWaitDevice, protocol.AdminWaitUser, protocol.AdminWaitRefused, protocol.AdminWaitOwn,
	protocol.AdminWaitServerKey, protocol.AdminWaitExpiry, protocol.AdminWaitKey, protocol.AdminWaitLock, protocol.AdminWaitCopied,
	protocol.AdminWaitRoutes, protocol.AdminWaitOutdated,
}

// seen is what was read. A list that is nil is not known.
type seen struct {
	devices []protocol.AdminDevice
	users   []protocol.AdminUser
	keys    []protocol.AdminKey
	// Only of a Headscale.
	serverKeys []protocol.AdminServerKey
	// Of the profile's own credential. 0 is not known, or never.
	ownKey     string
	ownExpires int64
	refused    bool
}

// Attention answers from memory unless new lists are wanted. An error of one
// list is in the answer. It is only an error itself if it is about the profile
// or its way, so that the client looks at the profile again.
func (c *Console) Attention(ctx context.Context, p protocol.AdminListParams) (out protocol.AdminAttention, err error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	s, err := c.session(p.Profile)
	if err != nil {
		return out, err
	}
	if p.Refresh {
		if err := s.lookForAttention(ctx); err != nil {
			return out, err
		}
	}
	return s.attention(), nil
}

// lookForAttention reads the lists one after the other, and leaves out the
// rest after an error that they would have too.
func (s *session) lookForAttention(ctx context.Context) error {
	for _, read := range []func() error{
		func() error {
			_, _, err := list(ctx, s, protocol.AdminPartDevices, 0, readDevices)
			return err
		},
		func() error {
			_, _, err := list(ctx, s, protocol.AdminPartUsers, 0, readUsers)
			return err
		},
		func() error {
			_, _, err := list(ctx, s, protocol.AdminPartKeys, 0, readKeys)
			return err
		},
		func() error {
			if s.p.Kind != kindHeadscale {
				return nil
			}
			_, _, err := list(ctx, s, protocol.AdminPartServerKeys, 0, readServerKeys)
			return err
		},
		func() error {
			_, _, err := s.ownIDs(ctx) // it also says when the token expires
			return err
		},
	} {
		err := read()
		if ctx.Err() != nil && err != nil {
			return err
		}
		switch codeOf(err) {
		case protocol.CodeAdminAsk, protocol.CodeAdminChanged, protocol.CodeState, protocol.CodeAdminNoAnswer,
			protocol.CodeAdminRedirect, protocol.CodeAdminVersion:
			return err
		case protocol.CodeAdminUnauthorized, protocol.CodeAdminLimited:
			return nil // it is in the answer
		}
	}
	return nil
}

// attention asks nobody.
func (s *session) attention() protocol.AdminAttention {
	now := s.c.now()
	out := protocol.AdminAttention{Items: []protocol.AdminItem{}}
	var in seen
	var known bool
	in.ownKey, in.ownExpires, known = s.knownOwn()
	headscale := s.p.Kind == kindHeadscale

	devices, part := knownPart[protocol.AdminDevice](s, protocol.AdminPartDevices, now)
	in.devices = devices
	for _, d := range devices {
		if d.External {
			continue
		}
		if d.Authorized == nil {
			part.add(protocol.AdminUnsureApproval)
		}
		if d.Advertised == nil || d.Enabled == nil {
			part.add(protocol.AdminUnsureRoutes)
		}
	}
	if headscale {
		part.add(protocol.AdminUnsureServer) // no updates, copies or errors of Tailnet Lock
	}
	out.Parts = append(out.Parts, part.AdminPart)
	in.refused = part.Code == protocol.CodeAdminUnauthorized

	in.users, part = knownPart[protocol.AdminUser](s, protocol.AdminPartUsers, now)
	if !headscale && slices.ContainsFunc(in.users, func(u protocol.AdminUser) bool { return u.Status == "" }) {
		part.add(protocol.AdminUnsureApproval)
	}
	out.Parts = append(out.Parts, part.AdminPart)
	in.refused = in.refused || part.Code == protocol.CodeAdminUnauthorized

	in.keys, part = knownPart[protocol.AdminKey](s, protocol.AdminPartKeys, now)
	out.Parts = append(out.Parts, part.AdminPart)
	in.refused = in.refused || part.Code == protocol.CodeAdminUnauthorized

	own := slices.IndexFunc(in.keys, func(k protocol.AdminKey) bool { return k.ID == in.ownKey && in.ownKey != "" })
	if in.ownExpires == 0 && own >= 0 {
		in.ownExpires = in.keys[own].Expires
	}
	credential := partOf{protocol.AdminPart{Name: protocol.AdminPartCredential}}
	if headscale {
		in.serverKeys, part = knownPart[protocol.AdminServerKey](s, protocol.AdminPartServerKeys, now)
		if slices.ContainsFunc(in.serverKeys, func(k protocol.AdminServerKey) bool { return k.Expires == 0 }) {
			part.add(protocol.AdminUnsureExpiry)
		}
		out.Parts = append(out.Parts, part.AdminPart)
		in.refused = in.refused || part.Code == protocol.CodeAdminUnauthorized
		in.ownKey = s.ownServerKey(in.serverKeys)
		for _, k := range in.serverKeys {
			if in.ownKey != "" && k.Prefix == in.ownKey {
				in.ownExpires = k.Expires
			}
		}
	}
	switch {
	case in.refused:
	case headscale && in.serverKeys == nil:
		credential.add(part.Unknown[0]) // why there is no list
	case headscale && in.ownKey == "":
		credential.add(protocol.AdminUnsureOwnKey)
	case headscale && in.ownExpires == 0:
		credential.add(protocol.AdminUnsureExpiry)
	case s.p.Kind == kindToken && in.ownExpires == 0 && !known && own < 0:
		credential.add(protocol.AdminUnsureMissing)
	case s.p.Kind == kindToken && in.ownExpires == 0:
		credential.add(protocol.AdminUnsureServer) // each token has an end
	}
	out.Parts = append(out.Parts, credential.AdminPart)

	if items := in.items(now.Unix()); len(items) > 0 {
		out.Cut = max(len(items)-maxItems, 0)
		out.Items = items[:len(items)-out.Cut]
	}
	return out
}

type partOf struct{ protocol.AdminPart }

func (p *partOf) add(reason string) {
	if !slices.Contains(p.Unknown, reason) {
		p.Unknown = append(p.Unknown, reason)
	}
}

// knownPart is a list that is in memory and not too old, and what is not known
// about it.
func knownPart[T any](s *session, name string, now time.Time) (all []T, p partOf) {
	p.Name = name
	entry := s.kept(name, anyAge)
	switch {
	case entry == nil:
		p.add(protocol.AdminUnsureMissing)
	case now.Sub(entry.at) >= attentionAge:
		p.At = entry.info.At
		p.add(protocol.AdminUnsureOld)
	default:
		p.At, p.Until = entry.info.At, entry.at.Add(attentionAge).Unix()
		all = entry.entries.([]T)
		if entry.info.Cut > 0 || entry.info.Unread > 0 {
			p.add(protocol.AdminUnsurePartial)
		}
	}
	// While a request runs, nobody knows its error yet.
	if f := s.fetchOf(name); f.mu.TryLock() {
		if f.err != nil {
			p.add(protocol.AdminUnsureFailed)
			p.Code, p.Error = codeOf(f.err), clean(f.err.Error())
		}
		f.mu.Unlock()
	}
	return all, p
}

// knownOwn is what was already read about the profile's own credential.
func (s *session) knownOwn() (key string, expires int64, known bool) {
	if !s.own.mu.TryLock() {
		return keyID(s.p.Kind, s.secret), 0, false
	}
	defer s.own.mu.Unlock()
	return cmp.Or(s.own.key, keyID(s.p.Kind, s.secret)), s.own.expires, s.own.known
}

// items are sorted. now is a Unix time.
func (in seen) items(now int64) (out []protocol.AdminItem) {
	window := int64(attentionWindow / time.Second)
	// due is also true for what has just ended, but not for 0.
	due := func(at int64) bool { return at != 0 && at-now <= window && at-now > -window }
	add := func(kind, part, id, name string, at int64, routes ...string) {
		out = append(out, protocol.AdminItem{Kind: kind, Part: part, ID: id, Name: name, At: at, Routes: routes})
	}
	switch {
	case in.refused:
		add(protocol.AdminWaitRefused, protocol.AdminPartCredential, "", "", 0)
	case due(in.ownExpires):
		add(protocol.AdminWaitOwn, protocol.AdminPartCredential, in.ownKey, "", in.ownExpires)
	}
	for _, d := range in.devices {
		device := func(kind string, at int64, routes ...string) {
			add(kind, protocol.AdminPartDevices, d.ID, shortName(d.Name), at, routes...)
		}
		waiting := d.Authorized != nil && !*d.Authorized
		if d.LockError != "" {
			device(protocol.AdminWaitLock, 0)
		}
		if d.External {
			continue // its own tailnet decides the rest
		}
		if waiting {
			device(protocol.AdminWaitDevice, 0)
		}
		if !waiting && !d.NeverExpires && !d.Ephemeral && due(d.KeyExpiry) {
			device(protocol.AdminWaitExpiry, d.KeyExpiry)
		}
		if d.Copied {
			device(protocol.AdminWaitCopied, 0)
		}
		if d.Advertised != nil && d.Enabled != nil {
			enabled := *d.Enabled
			pending := slices.DeleteFunc(slices.Clone(*d.Advertised), func(r string) bool { return slices.Contains(enabled, r) })
			if len(pending) > 0 {
				device(protocol.AdminWaitRoutes, 0, pending...)
			}
		}
		if d.Update {
			device(protocol.AdminWaitOutdated, 0)
		}
	}
	for _, u := range in.users {
		if u.Status == "needs-approval" {
			add(protocol.AdminWaitUser, protocol.AdminPartUsers, u.ID, cmp.Or(u.Login, u.Name, u.ID), 0)
		}
	}
	for _, k := range in.keys {
		ended := k.Expires <= now
		// One that has expired is also invalid. If it was for one device, it may
		// also have been used.
		if k.Type == "auth" && k.Revoked == 0 && (ended && k.Reusable || !ended && !k.Invalid) && k.ID != in.ownKey && due(k.Expires) {
			add(protocol.AdminWaitKey, protocol.AdminPartKeys, k.ID, cmp.Or(k.Description, k.ID), k.Expires)
		}
	}
	for _, k := range in.serverKeys {
		// One that has ended may have been ended by a person.
		if k.Expires > now && due(k.Expires) && k.Prefix != in.ownKey {
			add(protocol.AdminWaitServerKey, protocol.AdminPartServerKeys, k.Prefix, k.Prefix, k.Expires)
		}
	}
	end := func(i protocol.AdminItem) int64 { return cmp.Or(i.At, math.MaxInt64) }
	slices.SortStableFunc(out, func(a, b protocol.AdminItem) int {
		return cmp.Or(
			cmp.Compare(slices.Index(waits, a.Kind), slices.Index(waits, b.Kind)),
			cmp.Compare(end(a), end(b)),
			strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)),
		)
	})
	return slices.CompactFunc(out, func(a, b protocol.AdminItem) bool { return a.Kind == b.Kind && a.ID == b.ID })
}
