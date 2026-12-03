package admin

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// The changes of keys. The rules are those of Android's KeyRules.kt and
// KeyChanges.kt (c2224f4b).
func init() {
	addKind(protocol.AdminKeyRevoke, kind{targets: several, check: checkNothing, look: lookKey, gone: true})
	addKind(protocol.AdminKeyCreate, kind{check: checkNewKey, look: lookNewKey})
}

const (
	maxKeyDays        = 90
	maxKeyDescription = 50
)

var descriptionText = regexp.MustCompile(`^[A-Za-z0-9 -]*$`)

func checkNewKey(p *protocol.AdminChangeParams) error {
	if p.Key == nil {
		return errors.New("it does not say what the new key is like")
	}
	k := *p.Key
	k.Description = strings.TrimSpace(k.Description)
	tags, err := parseTags(k.Tags)
	k.Tags = tags
	switch {
	case err != nil:
		return err
	case k.Days < 1 || k.Days > maxKeyDays:
		return fmt.Errorf("a key can be valid from 1 to %d days", maxKeyDays)
	case len(k.Description) > maxKeyDescription || !descriptionText.MatchString(k.Description):
		return fmt.Errorf("the description can have up to %d letters, digits, spaces and -", maxKeyDescription)
	case k.User != "" && !validID(k.User):
		return errors.New("the user is no ID")
	case k.User != "" && len(k.Tags) > 0:
		return errors.New("a key has either a user or tags, because a device with tags has no owner")
	}
	p.Key = &k
	return nil
}

// checkKeyOwner is about what differs between the servers.
func checkKeyOwner(about protocol.AdminListed, p protocol.AdminChangeParams) error {
	switch {
	case p.Action != protocol.AdminKeyCreate:
	case about.KeyOwner && p.Key.User == "" && len(p.Key.Tags) == 0:
		return errors.New("on this server, a key without tags belongs to a user: choose one")
	case !about.KeyOwner && p.Key.User != "":
		return errors.New("on this server, a new key always belongs to the user who makes it")
	}
	return nil
}

func lookNewKey(_ context.Context, l *looker, _ string) (protocol.AdminPlanned, error) {
	k := l.params.Key
	out := protocol.AdminPlanned{Name: k.Description, After: k.Tags}
	if k.Reusable && (k.Preauthorized || l.s.p.Kind == kindHeadscale) {
		out.Warnings = append(out.Warnings, protocol.AdminWarning{Code: protocol.AdminWarnOpenKey})
	}
	if len(k.Tags) == 0 {
		out.Warnings = append(out.Warnings, protocol.AdminWarning{Code: protocol.AdminWarnUntagged})
	}
	return out, nil
}

func lookKey(ctx context.Context, l *looker, id string) (protocol.AdminPlanned, error) {
	k, err := l.key(ctx, id)
	if err != nil {
		return protocol.AdminPlanned{}, err
	}
	return planKey(k, l.ownKey), nil
}

// planKey says what it does to revoke a key.
func planKey(k protocol.AdminKey, own string) protocol.AdminPlanned {
	out := protocol.AdminPlanned{ID: k.ID, Name: k.Description}
	if out.Name == "" {
		out.Name = k.ID
	}
	switch {
	case k.ID == own:
		out.Skip = protocol.AdminSkipOwnKey
	case k.Revoked != 0 || k.Invalid:
		out.Skip = protocol.AdminSkipUnchanged
	case k.Type == "auth" && k.Reusable:
		out.Warnings = []protocol.AdminWarning{{Code: protocol.AdminWarnReusable}}
	case k.Type != "auth":
		out.Warnings = []protocol.AdminWarning{{Code: protocol.AdminWarnProgram}}
	}
	return out
}
