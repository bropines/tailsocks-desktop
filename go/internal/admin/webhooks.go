package admin

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// The webhooks of a tailnet. The rules are those of Android's
// WebhookChanges.kt and AdminModels.kt (c2224f4b).
//
// The URL of a webhook is like a password with services such as Slack. Only
// its host is ever shown, or in the journal or an error.
var (
	tsWebhooks = reads("webhooks", "/api/v2/tailnet/{}/webhooks")

	tsCreateWebhook = changes("webhooks", http.MethodPost, "/api/v2/tailnet/{}/webhooks")
	tsEditWebhook   = changes("webhooks", http.MethodPatch, "/api/v2/webhooks/{}")
	tsDeleteWebhook = changes("webhooks", http.MethodDelete, "/api/v2/webhooks/{}")
	tsTestWebhook   = changes("webhooks", http.MethodPost, "/api/v2/webhooks/{}/test")
	tsRotateWebhook = changes("webhooks", http.MethodPost, "/api/v2/webhooks/{}/rotate")
)

var webhookActions = []string{
	protocol.AdminWebhookCreate, protocol.AdminWebhookRotate, protocol.AdminWebhookEvents, protocol.AdminWebhookTest,
	protocol.AdminWebhookDelete,
}

func init() {
	one := kind{targets: 1, check: checkNothing, look: lookWebhook, apply: applyWebhook}
	unchecked, gone, events := one, one, one
	unchecked.unchecked, gone.gone, events.check = true, true, checkEvents
	addKind(protocol.AdminWebhookRotate, unchecked)
	addKind(protocol.AdminWebhookTest, unchecked)
	addKind(protocol.AdminWebhookDelete, gone)
	addKind(protocol.AdminWebhookEvents, events)
	addKind(protocol.AdminWebhookCreate, kind{check: checkWebhook, look: lookNewWebhook, apply: applyWebhook})
}

var (
	providers = []string{"", "slack", "mattermost", "googlechat", "discord"}
	// eventText also allows new ones, which a webhook may already have.
	eventText = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]{0,79}$`)
)

func checkEvents(p *protocol.AdminChangeParams) error {
	p.Values = slices.Clone(p.Values)
	slices.Sort(p.Values)
	p.Values = slices.Compact(p.Values)
	switch {
	case len(p.Values) == 0:
		return errors.New("a webhook needs at least one event")
	case slices.ContainsFunc(p.Values, func(s string) bool { return !eventText.MatchString(s) }):
		return errors.New("an event has a name that none can have")
	}
	return checkCount(len(p.Values))
}

// checkWebhook: Tailscale only sends to these ports. No error repeats the URL.
func checkWebhook(p *protocol.AdminChangeParams) error {
	p.Value = strings.TrimSpace(p.Value)
	u, err := url.Parse(p.Value)
	switch {
	case err != nil || u.Hostname() == "" || len(p.Value) > 2048 || strings.ContainsFunc(p.Value, func(r rune) bool { return r <= ' ' || r == 0x7f }):
		return errors.New("this is no address of a webhook")
	case !strings.EqualFold(u.Scheme, "https"):
		return errors.New("the address must begin with https://")
	case u.User != nil:
		return errors.New("the address must not have a name or password before the host")
	case !slices.Contains([]string{"", "443", "80"}, u.Port()):
		return errors.New("Tailscale only sends to the ports 443 and 80")
	case !strings.ContainsAny(u.Hostname(), ".:"):
		return errors.New("Tailscale cannot reach a host without a domain")
	case !slices.Contains(providers, p.Provider):
		return fmt.Errorf("there is no service %.40q", p.Provider)
	}
	return checkEvents(p)
}

// webhookHost is all that may be shown of a webhook's URL, or "".
func webhookHost(s string) string {
	u, err := url.Parse(s)
	if err != nil {
		return ""
	}
	return clean(u.Hostname())
}

type tsWebhookAnswer struct {
	ID       string   `json:"endpointId"`
	URL      string   `json:"endpointUrl"`
	Provider string   `json:"providerType"`
	Creator  string   `json:"creatorLoginName"`
	Created  string   `json:"created"`
	Events   []string `json:"subscriptions"`
}

// view has neither the URL nor the secret.
func (a tsWebhookAnswer) view() (protocol.AdminWebhook, bool) {
	events := notNil(a.Events)
	slices.Sort(events)
	return protocol.AdminWebhook{
		ID: a.ID, Host: webhookHost(a.URL), Provider: clean(a.Provider), Creator: clean(a.Creator),
		Created: unix(a.Created), Events: events,
	}, validID(a.ID) && exact(events)
}

func readWebhooks(ctx context.Context, b backend) ([]protocol.AdminWebhook, int, error) {
	t, ok := b.(tailscale)
	if !ok {
		return nil, 0, unsupported("Headscale has no webhooks")
	}
	res, err := t.s.read(ctx, tsWebhooks, request{args: []string{t.tailnet()}})
	if err != nil {
		return nil, 0, err
	}
	answers, unread, err := decodeList[tsWebhookAnswer](res, "webhooks")
	all, unread := views(answers, unread)
	return all, unread, err
}

func (c *Console) Webhooks(ctx context.Context, p protocol.AdminListParams) (out protocol.AdminWebhooks, err error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	s, err := c.session(p.Profile)
	if err != nil {
		return out, err
	}
	out.Webhooks, out.List, err = list(ctx, s, "webhooks", maxAge(p.Refresh), readWebhooks)
	return out, err
}

func warnings(codes ...string) (out []protocol.AdminWarning) {
	for _, code := range codes {
		out = append(out, protocol.AdminWarning{Code: code})
	}
	return out
}

func lookNewWebhook(_ context.Context, l *looker, _ string) (protocol.AdminPlanned, error) {
	return protocol.AdminPlanned{
		Name: webhookHost(l.params.Value), After: slices.Clone(l.params.Values),
		Warnings: warnings(protocol.AdminWarnSends),
	}, nil
}

func lookWebhook(ctx context.Context, l *looker, id string) (protocol.AdminPlanned, error) {
	all, unread, err := readWebhooks(ctx, l.b)
	if err != nil {
		return protocol.AdminPlanned{}, err
	}
	n := slices.IndexFunc(all, func(w protocol.AdminWebhook) bool { return w.ID == id })
	if n < 0 && unread > 0 {
		return protocol.AdminPlanned{}, unclear("the list of webhooks") // it may be one of those
	}
	if n < 0 {
		return protocol.AdminPlanned{}, missing("this webhook is not there any more")
	}
	w := all[n]
	out := protocol.AdminPlanned{ID: w.ID, Name: w.Host}
	if out.Name == "" {
		out.Name = w.ID
	}
	switch l.params.Action {
	case protocol.AdminWebhookEvents:
		out.Before, out.After = w.Events, slices.Clone(l.params.Values)
		if slices.Equal(out.Before, out.After) {
			out.Skip = protocol.AdminSkipUnchanged
		}
	case protocol.AdminWebhookRotate:
		out.Warnings = warnings(protocol.AdminWarnOldSecret)
	}
	return out, nil
}

func applyWebhook(ctx context.Context, b backend, c *change) (string, error) {
	t, ok := b.(tailscale)
	if !ok {
		return "", unsupported("Headscale has no webhooks")
	}
	r := request{args: []string{c.ID}}
	e := tsDeleteWebhook
	switch c.params.Action {
	case protocol.AdminWebhookCreate:
		body := fields{"endpointUrl": c.params.Value, "subscriptions": c.params.Values}
		if c.params.Provider != "" {
			body["providerType"] = c.params.Provider
		}
		e, r = tsCreateWebhook, request{args: []string{t.tailnet()}, body: body, hide: c.params.Value}
	case protocol.AdminWebhookRotate:
		e = tsRotateWebhook
	case protocol.AdminWebhookEvents:
		e, r.body = tsEditWebhook, fields{"subscriptions": c.params.Values}
	case protocol.AdminWebhookTest:
		e = tsTestWebhook
	}
	res, err := t.s.write(ctx, e, r)
	if err != nil || e != tsCreateWebhook && e != tsRotateWebhook {
		return "", err
	}
	lost := &failure{
		code: protocol.CodeAdminUnclear, unsure: true,
		text: "the server may have made the secret, but did not send it. Look for the webhook in the list, and make a new secret for it",
	}
	answer, err := decode[struct {
		Secret string `json:"secret"`
	}](res, "the new secret")
	if err != nil {
		return "", lost
	}
	secret, err := createdKey(answer.Secret)
	if err != nil {
		return "", lost
	}
	return secret, nil
}

var anyURL = regexp.MustCompile(`(?i)https?:(//|\\/\\/)\S+`)

// hideURL is for a server that repeats our URL in an error, as a whole or in
// parts.
func hideURL(text, secret string) string {
	parts := []string{secret}
	if u, err := url.Parse(secret); err == nil {
		parts = append(parts, u.RequestURI(), u.EscapedPath(), u.Path, u.RawQuery, u.Fragment)
		for _, part := range strings.FieldsFunc(u.Path+"/"+u.RawQuery, func(r rune) bool { return strings.ContainsRune("/&=", r) }) {
			parts = append(parts, part)
		}
	}
	text = anyURL.ReplaceAllString(text, "***")
	for _, part := range parts {
		if len(part) >= 6 {
			text = strings.ReplaceAll(text, part, "***")
		}
	}
	return text
}
