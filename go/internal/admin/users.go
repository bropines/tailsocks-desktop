package admin

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// The changes of users. The rules are those of Android's UserRules.kt,
// UserChanges.kt and SafeChangeRunner.kt (c2224f4b).
func init() {
	for _, action := range []string{protocol.AdminUserApprove, protocol.AdminUserSuspend, protocol.AdminUserRestore} {
		addKind(action, kind{targets: several, check: checkNothing, look: lookUser})
	}
	addKind(protocol.AdminUserDelete, kind{targets: several, check: checkNothing, look: lookUser, gone: true})
	addKind(protocol.AdminUserRole, kind{targets: 1, check: checkRole, look: lookUser})
	addKind(protocol.AdminUserRename, kind{targets: 1, check: checkUserName, look: lookUser})
	addKind(protocol.AdminUserCreate, kind{check: checkUserName, look: lookNew})
}

// Only Tailscale's website can make another user the owner.
var (
	roles      = []string{"admin", "network-admin", "it-admin", "billing-admin", "auditor", "member"}
	powerRoles = []string{"owner", "admin", "network-admin", "it-admin"}
)

func checkRole(p *protocol.AdminChangeParams) error {
	if !slices.Contains(roles, p.Value) {
		return fmt.Errorf("there is no role %.40q that can be given", p.Value)
	}
	return nil
}

// userText leaves the rest to the server, but the name is also in an address.
var userText = regexp.MustCompile(`^[^\s\pC/\\?#%]{1,100}$`)

func checkUserName(p *protocol.AdminChangeParams) error {
	p.Value = strings.TrimSpace(p.Value)
	if !userText.MatchString(p.Value) || p.Value == "." || p.Value == ".." {
		return errors.New("a user's name has up to 100 characters, and no space or any of / \\ ? # %")
	}
	return nil
}

func lookUser(ctx context.Context, l *looker, id string) (protocol.AdminPlanned, error) {
	u, err := l.user(ctx, id)
	if err != nil {
		return protocol.AdminPlanned{}, err
	}
	out := planUser(l.params, u, l.mine.isUser(u, l.ownUser))
	if l.s.p.Kind == kindToken && l.ownUser == "" && out.Skip == "" && l.params.Action != protocol.AdminUserApprove {
		out.Warnings = append(out.Warnings, protocol.AdminWarning{Code: protocol.AdminWarnMaybeSelf})
	}
	return out, nil
}

// lookNew is for a new user. The server says if there already is one.
func lookNew(_ context.Context, l *looker, _ string) (protocol.AdminPlanned, error) {
	return protocol.AdminPlanned{Name: l.params.Value}, nil
}

// planUser says what a change would do to a user. own is see AdminUser.Own.
func planUser(p protocol.AdminChangeParams, u protocol.AdminUser, own bool) protocol.AdminPlanned {
	out := protocol.AdminPlanned{ID: u.ID, Name: u.Login}
	if out.Name == "" {
		out.Name = u.Name
	}
	if out.Name == "" {
		out.Name = u.ID
	}
	switch {
	case own:
		out.Skip = protocol.AdminSkipOwnUser
	case u.Type == "shared":
		out.Skip = protocol.AdminSkipExternal
	case u.Role == "owner":
		out.Skip = protocol.AdminSkipOwner
	}
	if out.Skip != "" {
		return out
	}
	devices := func() {
		if u.Devices != nil && *u.Devices > 0 {
			out.Warnings = append(out.Warnings, protocol.AdminWarning{Code: protocol.AdminWarnDevices, Count: *u.Devices})
		}
	}
	unchanged := false
	switch p.Action {
	case protocol.AdminUserApprove:
		unchanged = u.Status != "needs-approval"
	case protocol.AdminUserSuspend:
		unchanged = u.Status == "suspended"
		devices()
	case protocol.AdminUserRestore:
		unchanged = u.Status != "suspended"
	case protocol.AdminUserDelete:
		devices()
	case protocol.AdminUserRename:
		out.Before, out.After = []string{u.Login}, []string{p.Value}
		unchanged = u.Login == p.Value
	case protocol.AdminUserRole:
		out.Before, out.After = []string{u.Role}, []string{p.Value}
		unchanged = u.Role == p.Value
		was, will := slices.Contains(powerRoles, u.Role), slices.Contains(powerRoles, p.Value)
		if will && !was {
			out.Warnings = append(out.Warnings, protocol.AdminWarning{Code: protocol.AdminWarnPower})
		}
		if was && !will {
			out.Warnings = append(out.Warnings, protocol.AdminWarning{Code: protocol.AdminWarnNoPower})
		}
	}
	if unchanged {
		out.Skip, out.Warnings = protocol.AdminSkipUnchanged, nil
	}
	return out
}
