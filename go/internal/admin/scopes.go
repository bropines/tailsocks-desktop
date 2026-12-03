package admin

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const (
	scopeAll = protocol.AdminScopeAll
	onlyRead = protocol.AdminScopeRead
)

var areas = protocol.AdminScopes()

// rightsOf says what scopes allow. Unlike on Android, a scope that is not known
// is not ignored: it may cover any area that no other scope is for, as the old
// scopes did, so nothing there is certainly forbidden.
func rightsOf(scopes []string) (all []protocol.AdminRight, other []string) {
	write, read := map[string]bool{}, map[string]bool{}
	for _, scope := range scopes {
		name, isRead := strings.CutSuffix(strings.TrimSpace(scope), onlyRead)
		known := name == scopeAll
		for _, a := range areas {
			if name != scopeAll && name != a.Scope {
				continue
			}
			known = true
			if isRead || a.ReadOnly {
				read[a.Scope] = true
			} else {
				write[a.Scope] = true
			}
		}
		if !known && !slices.Contains(other, scope) {
			other = append(other, scope)
		}
	}
	for _, a := range areas {
		access := protocol.AdminAccessNone
		switch {
		case write[a.Scope]:
			access = protocol.AdminAccessWrite
		case a.ReadOnly && read[a.Scope]:
			access = protocol.AdminAccessRead
		case read[a.Scope] && len(other) > 0:
			access = protocol.AdminAccessReadMore
		case len(other) > 0:
			access = protocol.AdminAccessUnknown
		case read[a.Scope]:
			access = protocol.AdminAccessRead
		}
		all = append(all, protocol.AdminRight{Scope: a.Scope, Access: access})
	}
	return all, other
}

// Rights are not kept, and nothing else uses them.
func (c *Console) Rights(ctx context.Context, p protocol.AdminParams) (out protocol.AdminRights, err error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	s, err := c.session(p.Profile)
	if err != nil {
		return out, err
	}
	if s.p.Kind != kindOAuth {
		return out, unsupported("only an OAuth client has scopes")
	}
	at := c.now().Unix()
	id := cmp.Or(s.p.ClientID, keyID(s.p.Kind, s.secret))
	if id == "" {
		return protocol.AdminRights{At: at, Why: protocol.AdminRightsNoID}, nil
	}
	key, err := tailscale{s}.key(ctx, id)
	if err != nil {
		return out, err
	}
	if key.Type != "client" || len(key.Scopes) >= maxValues { // then some may be missing
		return out, unclear("the OAuth client")
	}
	out = protocol.AdminRights{At: at, Tags: key.Tags}
	if len(key.Scopes) == 0 {
		out.Why = protocol.AdminRightsNoScopes
		return out, nil
	}
	out.Areas, out.Other = rightsOf(key.Scopes)
	return out, nil
}
