package admin

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// The services that tell Tailscale about devices. Android has no page for
// them. The requests are those of Tailscale's own Go client,
// tailscale.com/client/tailscale/v2 v2.10.1, device_posture.go.
//
// The secret of such a service is in no answer of the API. Ours is only in the
// plan and in the one request.
var (
	tsPosture = reads("feature_settings", "/api/v2/tailnet/{}/posture/integrations")

	tsCreatePosture = changes("feature_settings", http.MethodPost, "/api/v2/tailnet/{}/posture/integrations")
	tsEditPosture   = changes("feature_settings", http.MethodPatch, "/api/v2/posture/integrations/{}")
	tsDeletePosture = changes("feature_settings", http.MethodDelete, "/api/v2/posture/integrations/{}")
)

var postureActions = []string{
	protocol.AdminPostureCreate, protocol.AdminPostureEdit, protocol.AdminPostureSecret, protocol.AdminPostureDelete,
}

func init() {
	one := kind{targets: 1, look: lookPosture, apply: applyPosture}
	edit, secret, gone := one, one, one
	edit.check = checkPosture
	secret.check, secret.unchecked = checkPostureSecret, true
	gone.check, gone.gone = checkNothing, true
	addKind(protocol.AdminPostureEdit, edit)
	addKind(protocol.AdminPostureSecret, secret)
	addKind(protocol.AdminPostureDelete, gone)
	addKind(protocol.AdminPostureCreate, kind{
		check: func(p *protocol.AdminChangeParams) error {
			if err := checkPosture(p); err != nil {
				return err
			}
			return checkPostureSecret(p)
		},
		look: lookNewPosture, apply: applyPosture,
	})
}

// providerText also allows new ones. The server knows them all.
var providerText = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)

func checkPosture(p *protocol.AdminChangeParams) error {
	if p.Posture == nil {
		return errors.New("it does not say what the service is like")
	}
	i := *p.Posture
	for _, text := range []*string{&i.Provider, &i.Cloud, &i.Client, &i.Tenant} {
		*text = strings.TrimSpace(*text)
		if clean(*text) != *text || strings.ContainsAny(*text, " \t") {
			return fmt.Errorf("a value can have up to %d characters, and no spaces", maxText)
		}
	}
	isNew := p.Action == protocol.AdminPostureCreate
	switch {
	case isNew && !providerText.MatchString(i.Provider):
		return errors.New("there is no such service")
	case !isNew && i.Provider != "":
		return errors.New("the service itself cannot be changed: add another one")
	}
	p.Posture = &i
	return nil
}

// checkPostureSecret never repeats it.
func checkPostureSecret(p *protocol.AdminChangeParams) (err error) {
	if p.Secret, err = checkSecret(p.Secret); err == nil && p.Secret == "" {
		err = errors.New("it needs a secret")
	}
	return err
}

type tsPostureAnswer struct {
	ID       string `json:"id"`
	Provider string `json:"provider"`
	Cloud    string `json:"cloudId"`
	Client   string `json:"clientId"`
	Tenant   string `json:"tenantId"`
	Updated  string `json:"configUpdated"`
	Status   struct {
		Synced  string `json:"lastSync"`
		Error   string `json:"error"`
		Hosts   *int   `json:"providerHostCount"`
		Matched *int   `json:"matchedCount"`
	} `json:"status"`
}

func (a tsPostureAnswer) view() (protocol.AdminIntegration, bool) {
	return protocol.AdminIntegration{
		ID: a.ID,
		AdminPostureParams: protocol.AdminPostureParams{
			Provider: clean(a.Provider), Cloud: clean(a.Cloud), Client: clean(a.Client), Tenant: clean(a.Tenant),
		},
		Updated: unix(a.Updated), Synced: unix(a.Status.Synced), Error: clean(masked(a.Status.Error)),
		Hosts: a.Status.Hosts, Matched: a.Status.Matched,
	}, validID(a.ID) && exact([]string{a.Cloud, a.Client, a.Tenant})
}

func postureOf(b backend) (tailscale, error) {
	t, ok := b.(tailscale)
	if !ok {
		return t, unsupported("Headscale cannot get data about devices from other services")
	}
	return t, nil
}

func readPosture(ctx context.Context, b backend) ([]protocol.AdminIntegration, int, error) {
	t, err := postureOf(b)
	if err != nil {
		return nil, 0, err
	}
	res, err := t.s.read(ctx, tsPosture, request{args: []string{t.tailnet()}})
	if err != nil {
		return nil, 0, err
	}
	answers, unread, err := decodeList[tsPostureAnswer](res, "integrations")
	all, unread := views(answers, unread)
	return all, unread, err
}

func (c *Console) Posture(ctx context.Context, p protocol.AdminListParams) (out protocol.AdminPosture, err error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	s, err := c.session(p.Profile)
	if err != nil {
		return out, err
	}
	out.Integrations, out.List, err = list(ctx, s, "posture", maxAge(p.Refresh), readPosture)
	return out, err
}

func postureValues(p protocol.AdminPostureParams) [][2]string {
	return [][2]string{{"cloudId", p.Cloud}, {"clientId", p.Client}, {"tenantId", p.Tenant}}
}

func shownPosture(p protocol.AdminPostureParams) (out []string) {
	for _, v := range postureValues(p) {
		if v[1] != "" {
			out = append(out, v[0]+"="+v[1])
		}
	}
	return out
}

func lookNewPosture(_ context.Context, l *looker, _ string) (protocol.AdminPlanned, error) {
	return protocol.AdminPlanned{
		Name: l.params.Posture.Provider, After: shownPosture(*l.params.Posture),
		Warnings: warnings(protocol.AdminWarnCollects),
	}, nil
}

func lookPosture(ctx context.Context, l *looker, id string) (protocol.AdminPlanned, error) {
	all, unread, err := readPosture(ctx, l.b)
	if err != nil {
		return protocol.AdminPlanned{}, err
	}
	n := slices.IndexFunc(all, func(i protocol.AdminIntegration) bool { return i.ID == id })
	if n < 0 && unread > 0 {
		return protocol.AdminPlanned{}, unclear("the list of services") // it may be one of those
	}
	if n < 0 {
		return protocol.AdminPlanned{}, missing("this service is not there any more")
	}
	i := all[n]
	out := protocol.AdminPlanned{ID: i.ID, Name: i.Provider}
	if out.Name == "" {
		out.Name = i.ID
	}
	switch l.params.Action {
	case protocol.AdminPostureDelete:
		out.Warnings = warnings(protocol.AdminWarnChecksEnd)
	case protocol.AdminPostureEdit:
		new := *l.params.Posture
		out.Before, out.After = shownPosture(i.AdminPostureParams), shownPosture(new)
		if slices.Equal(out.Before, out.After) {
			out.Skip = protocol.AdminSkipUnchanged
			return out, nil
		}
		is := postureValues(new)
		for n, was := range postureValues(i.AdminPostureParams) {
			if was[1] != "" && is[n][1] == "" {
				// Tailscale's client cannot say that either.
				return out, bad(fmt.Errorf("%s cannot be removed: add the service again without it", was[0]))
			}
		}
		if i.Cloud != new.Cloud || i.Tenant != new.Tenant {
			out.Warnings = warnings(protocol.AdminWarnSecretMoves)
		}
	}
	return out, nil
}

func applyPosture(ctx context.Context, b backend, c *change) (string, error) {
	t, err := postureOf(b)
	if err != nil {
		return "", err
	}
	// Not even a server that repeats the secret in an error shows it.
	e, r, body := tsDeletePosture, request{args: []string{c.ID}, hide: c.params.Secret}, fields{}
	switch c.params.Action {
	case protocol.AdminPostureCreate:
		e, r.args = tsCreatePosture, []string{t.tailnet()}
		body["provider"] = c.params.Posture.Provider
	case protocol.AdminPostureEdit, protocol.AdminPostureSecret:
		e = tsEditPosture
	}
	if c.params.Posture != nil {
		for _, v := range postureValues(*c.params.Posture) {
			if v[1] != "" {
				body[v[0]] = v[1]
			}
		}
	}
	if c.params.Secret != "" {
		body["clientSecret"] = c.params.Secret
	}
	if e != tsDeletePosture {
		r.body = body
	}
	_, err = t.s.write(ctx, e, r)
	return "", err
}
