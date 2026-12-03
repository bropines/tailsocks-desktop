package admin

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/mail"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// Invitations to a tailnet, and to one device of it. The rules are those of
// Android's UserChanges.kt, and the requests those of its TailscaleBackend.kt
// (c2224f4b). Tailscale only lets a user's own token invite others, and refuses
// an OAuth client.
//
// Whoever has the link of an invitation can accept it. It is in the lists of
// the API, but never in ours: only in the answer that has made it. An email
// address is in the question and in our lists, but the journal only has its
// domain.
const scopeInvites = "device_invites"

var (
	tsInvites = reads(scopeUsers, "/api/v2/tailnet/{}/user-invites")
	tsShares  = reads(scopeInvites, "/api/v2/device/{}/device-invites")

	tsCreateInvite = changes(scopeUsers, http.MethodPost, "/api/v2/tailnet/{}/user-invites")
	tsResendInvite = changes(scopeUsers, http.MethodPost, "/api/v2/user-invites/{}/resend")
	tsDeleteInvite = changes(scopeUsers, http.MethodDelete, "/api/v2/user-invites/{}")
	tsCreateShare  = changes(scopeInvites, http.MethodPost, "/api/v2/device/{}/device-invites")
	tsResendShare  = changes(scopeInvites, http.MethodPost, "/api/v2/device-invites/{}/resend")
	tsDeleteShare  = changes(scopeInvites, http.MethodDelete, "/api/v2/device-invites/{}")
)

var inviteActions = []string{
	protocol.AdminInviteCreate, protocol.AdminInviteResend, protocol.AdminInviteDelete,
	protocol.AdminShareCreate, protocol.AdminShareResend, protocol.AdminShareDelete,
}

func init() {
	add := func(action string, targets int, check func(*protocol.AdminChangeParams) error,
		look func(context.Context, *looker, string) (protocol.AdminPlanned, error), unchecked, gone bool,
	) {
		addKind(action, kind{
			targets: targets, check: check, look: look, unchecked: unchecked, gone: gone,
			apply: applyInvite, journal: withoutEmails,
		})
	}
	add(protocol.AdminInviteCreate, 0, checkInvite, lookNewInvite, true, false)
	add(protocol.AdminInviteResend, 1, checkNothing, lookInvite, true, false)
	add(protocol.AdminInviteDelete, 1, checkNothing, lookInvite, false, true)
	add(protocol.AdminShareCreate, 1, checkNewShare, lookNewShare, true, false)
	add(protocol.AdminShareResend, 1, checkShare, lookShare, true, false)
	add(protocol.AdminShareDelete, 1, checkShare, lookShare, false, true)
}

var anyEmail = regexp.MustCompile(`[^\s@<>"',;:()]+@([^\s@<>"',;:()]+)`)

// withoutEmails leaves the domain of an email address.
func withoutEmails(text string) string { return anyEmail.ReplaceAllString(text, "***@$1") }

// checkEmail also allows none.
func checkEmail(p *protocol.AdminChangeParams) error {
	if p.Value = strings.TrimSpace(p.Value); p.Value == "" {
		return nil
	}
	a, err := mail.ParseAddress(p.Value)
	if err != nil || a.Address != p.Value || len(p.Value) > 254 || clean(p.Value) != p.Value || !anyEmail.MatchString(p.Value) ||
		strings.ContainsAny(p.Value, " \"") {
		return errors.New("this is no email address") // without repeating it
	}
	return nil
}

func checkInvite(p *protocol.AdminChangeParams) error {
	if len(p.Values) != 1 {
		return errors.New("an invitation needs one role")
	}
	if !slices.Contains(roles, p.Values[0]) {
		return errors.New("there is no such role that can be given")
	}
	return checkEmail(p)
}

func checkNewShare(p *protocol.AdminChangeParams) error {
	p.Values = slices.Clone(p.Values)
	slices.Sort(p.Values)
	p.Values = slices.Compact(p.Values)
	for _, value := range p.Values {
		if value != protocol.AdminAllowMany && value != protocol.AdminAllowExit {
			return errors.New("an invitation to a device cannot allow this")
		}
	}
	return checkEmail(p)
}

func checkShare(p *protocol.AdminChangeParams) error {
	if !validID(p.Value) {
		return errors.New("the device of the invitation is no ID")
	}
	return nil
}

// decodeArray is decodeList for an answer that is the list itself.
func decodeArray[T any](res *response, what string) (out []T, unread int, err error) {
	body := strings.TrimSpace(string(res.body))
	if body == "" {
		return nil, 0, nil
	}
	if body[0] != '[' {
		return nil, 0, unclear(what)
	}
	return decodeList[T](&response{body: []byte(`{"all":` + body + `}`)}, "all")
}

// tsInviteAnswer is of both kinds. LinkURL is only for a new one.
type tsInviteAnswer struct {
	ID       string `json:"id"`
	Email    string `json:"email"`
	Sent     string `json:"lastEmailSentAt"`
	LinkURL  string `json:"inviteUrl"`
	Role     string `json:"role"`
	Created  string `json:"created"`
	Multi    *bool  `json:"multiUse"`
	Exit     *bool  `json:"allowExitNode"`
	Accepted *bool  `json:"accepted"`
	By       struct {
		Login string `json:"loginName"`
	} `json:"acceptedBy"`
}

type inviteView struct{ tsInviteAnswer }

func (a inviteView) view() (protocol.AdminInvite, bool) {
	return protocol.AdminInvite{
		ID: a.ID, Email: clean(masked(a.Email)), Role: clean(a.Role), Sent: unix(a.Sent),
	}, validID(a.ID)
}

type shareView struct{ tsInviteAnswer }

func (a shareView) view() (protocol.AdminShare, bool) {
	return protocol.AdminShare{
		ID: a.ID, Email: clean(masked(a.Email)), Created: unix(a.Created), Sent: unix(a.Sent),
		Accepted: a.Accepted, By: clean(masked(a.By.Login)), Multi: a.Multi, Exit: a.Exit,
	}, validID(a.ID)
}

func invitesOf(b backend) (tailscale, error) {
	t, ok := b.(tailscale)
	if !ok {
		return t, unsupported("Headscale has no invitations")
	}
	return t, nil
}

func readInvites(ctx context.Context, b backend) ([]protocol.AdminInvite, int, error) {
	t, err := invitesOf(b)
	if err != nil {
		return nil, 0, err
	}
	res, err := t.s.read(ctx, tsInvites, request{args: []string{t.tailnet()}})
	if err != nil {
		return nil, 0, err
	}
	answers, unread, err := decodeArray[inviteView](res, "the list of invitations")
	all, unread := views(answers, unread)
	return all, unread, err
}

func readShares(ctx context.Context, b backend, device string) ([]protocol.AdminShare, int, error) {
	t, err := invitesOf(b)
	if err != nil {
		return nil, 0, err
	}
	res, err := t.s.read(ctx, tsShares, request{args: []string{device}})
	if err != nil {
		return nil, 0, err
	}
	answers, unread, err := decodeArray[shareView](res, "the list of invitations")
	all, unread := views(answers, unread)
	return all, unread, err
}

func (c *Console) Invites(ctx context.Context, p protocol.AdminListParams) (out protocol.AdminInvites, err error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	s, err := c.session(p.Profile)
	if err != nil {
		return out, err
	}
	out.Invites, out.List, err = list(ctx, s, "invites", maxAge(p.Refresh), readInvites)
	return out, err
}

// Shares are the invitations to one device. They do not stay in memory.
func (c *Console) Shares(ctx context.Context, p protocol.AdminOneParams) (out protocol.AdminShares, err error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	if !validID(p.ID) {
		return out, bad(errors.New("the device is no ID"))
	}
	s, err := c.session(p.Profile)
	if err != nil {
		return out, err
	}
	b, err := s.backend(ctx)
	if err != nil {
		return out, err
	}
	out.At = c.now().Unix()
	all, unread, err := readShares(ctx, b, p.ID)
	if err != nil {
		return protocol.AdminShares{}, err
	}
	out.Unread = unread + max(len(all)-maxEntries, 0)
	out.Shares = append([]protocol.AdminShare{}, all[:min(len(all), maxEntries)]...)
	return out, nil
}

func sends(email string) []protocol.AdminWarning {
	if email == "" {
		return warnings(protocol.AdminWarnAnyoneLink)
	}
	return warnings(protocol.AdminWarnSendsEmail)
}

func lookNewInvite(_ context.Context, l *looker, _ string) (protocol.AdminPlanned, error) {
	out := protocol.AdminPlanned{Name: l.params.Value, After: slices.Clone(l.params.Values), Warnings: sends(l.params.Value)}
	if l.params.Values[0] != "member" {
		out.Warnings = append(out.Warnings, protocol.AdminWarning{Code: protocol.AdminWarnInviteRole})
	}
	return out, nil
}

// found is the place of an invitation in its list.
func found[T any](all []T, unread int, err error, is func(T) bool) (one T, _ error) {
	if err != nil {
		return one, err
	}
	n := slices.IndexFunc(all, is)
	if n < 0 && unread > 0 {
		return one, unclear("the list of invitations") // it may be one of those
	}
	if n < 0 {
		return one, missing("this invitation is not there any more")
	}
	return all[n], nil
}

var errNoEmail = errors.New("nobody got an email with this invitation, so it cannot be sent again. Delete it and make a new one")

func lookInvite(ctx context.Context, l *looker, id string) (protocol.AdminPlanned, error) {
	all, unread, err := readInvites(ctx, l.b)
	i, err := found(all, unread, err, func(i protocol.AdminInvite) bool { return i.ID == id })
	if err != nil {
		return protocol.AdminPlanned{}, err
	}
	out := protocol.AdminPlanned{ID: i.ID, Name: cmp.Or(i.Email, i.ID)}
	if l.params.Action == protocol.AdminInviteResend {
		if i.Email == "" {
			return out, bad(errNoEmail)
		}
		out.Warnings = sends(i.Email)
	}
	return out, nil
}

func lookNewShare(ctx context.Context, l *looker, id string) (protocol.AdminPlanned, error) {
	d, err := l.device(ctx, id)
	if err != nil {
		return protocol.AdminPlanned{}, err
	}
	out := protocol.AdminPlanned{ID: d.ID, Name: d.Name}
	if d.External {
		out.Skip = protocol.AdminSkipExternal
		return out, nil
	}
	out.Warnings = sends(l.params.Value)
	if l.params.Value != "" {
		out.After = []string{l.params.Value}
	}
	if slices.Contains(l.params.Values, protocol.AdminAllowMany) {
		out.Warnings = append(out.Warnings, protocol.AdminWarning{Code: protocol.AdminWarnManyAccept})
	}
	if slices.Contains(l.params.Values, protocol.AdminAllowExit) {
		out.Warnings = append(out.Warnings, protocol.AdminWarning{Code: protocol.AdminWarnShareExit})
	}
	return out, nil
}

func lookShare(ctx context.Context, l *looker, id string) (protocol.AdminPlanned, error) {
	all, unread, err := readShares(ctx, l.b, l.params.Value)
	i, err := found(all, unread, err, func(i protocol.AdminShare) bool { return i.ID == id })
	if err != nil {
		return protocol.AdminPlanned{}, err
	}
	out := protocol.AdminPlanned{ID: i.ID, Name: cmp.Or(i.Email, i.By, i.ID)}
	switch accepted := i.Accepted == nil || *i.Accepted; {
	case l.params.Action == protocol.AdminShareDelete && accepted:
		out.Warnings = warnings(protocol.AdminWarnAccepted)
	case l.params.Action == protocol.AdminShareDelete:
	case i.Email == "":
		return out, bad(errNoEmail)
	case i.Accepted != nil && *i.Accepted:
		return out, bad(errors.New("this invitation was already accepted"))
	default:
		out.Warnings = sends(i.Email)
	}
	return out, nil
}

func applyInvite(ctx context.Context, b backend, c *change) (string, error) {
	t, err := invitesOf(b)
	if err != nil {
		return "", err
	}
	e, r := tsDeleteShare, request{args: []string{c.ID}}
	new := fields{}
	switch c.params.Action {
	case protocol.AdminInviteDelete:
		e = tsDeleteInvite
	case protocol.AdminInviteResend:
		e = tsResendInvite
	case protocol.AdminShareResend:
		e = tsResendShare
	case protocol.AdminInviteCreate:
		e, r.args = tsCreateInvite, []string{t.tailnet()}
		new["role"] = c.params.Values[0]
	case protocol.AdminShareCreate:
		e = tsCreateShare
		new["multiUse"] = slices.Contains(c.params.Values, protocol.AdminAllowMany)
		new["allowExitNode"] = slices.Contains(c.params.Values, protocol.AdminAllowExit)
	}
	if len(new) == 0 {
		_, err := t.s.write(ctx, e, r)
		return "", err
	}
	if c.params.Value != "" {
		new["email"] = c.params.Value
	}
	r.body = []fields{new}
	res, err := t.s.write(ctx, e, r)
	if err != nil {
		return "", err
	}
	return newLink(res, c.params.Value != "")
}

// newLink is "" if there is only an email. Otherwise nobody could accept the
// invitation without its link.
func newLink(res *response, emailed bool) (string, error) {
	lost := &failure{
		code: protocol.CodeAdminUnclear, unsure: true,
		text: "the server may have made the invitation, but did not send its link. Look for it in the list, and delete it",
	}
	var answers []tsInviteAnswer
	if json.Unmarshal(res.body, &answers) != nil || len(answers) != 1 {
		return "", lost
	}
	link, err := createdKey(answers[0].LinkURL)
	u, parsed := url.Parse(link)
	switch {
	case answers[0].LinkURL == "" && emailed:
		return "", nil
	case err != nil || parsed != nil || u.Scheme != "https" || u.Hostname() == "":
		return "", lost
	}
	return link, nil
}
