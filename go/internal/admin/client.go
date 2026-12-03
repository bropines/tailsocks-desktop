package admin

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// A new OAuth client. The rules are those of OAuthScopes in Android's
// KeyRules.kt, and of its KeyChanges.kt and ChangeClassifier.kt (a9dae8cc). It
// is sent once, and its secret is only in that one answer.
var tsCreateClient = changes("oauth_keys", http.MethodPost, "/api/v2/tailnet/{}/keys")

func init() {
	addKind(protocol.AdminClientCreate, kind{check: checkNewClient, look: lookNewClient, apply: applyNewClient})
}

// Whoever can change these can also get other rights, or take them from
// others.
var powerful = []string{scopeAll, "oauth_keys", "federated_keys", "api_access_tokens", scopePolicy, scopeUsers}

// clientScopes returns exactly what will be sent, in the order of the list.
// Nothing that is not in the list is ever sent, or left out without an error.
func clientScopes(asked []string) (out []string, err error) {
	write, read := map[string]bool{}, map[string]bool{}
	for _, scope := range asked {
		name, isRead := strings.CutSuffix(scope, onlyRead)
		n := slices.IndexFunc(areas, func(a protocol.AdminScope) bool { return a.Scope == name })
		switch {
		case n < 0 && name != scopeAll:
			return nil, fmt.Errorf("there is no scope %.60q", scope)
		case isRead:
			read[name] = true
		case n >= 0 && areas[n].ReadOnly:
			return nil, fmt.Errorf("%s can only be read", name)
		default:
			write[name] = true
		}
	}
	switch {
	case write[scopeAll]:
		return []string{scopeAll}, nil
	case read[scopeAll]:
		out = append(out, scopeAll+onlyRead)
	}
	for _, a := range areas {
		switch {
		case write[a.Scope]:
			out = append(out, a.Scope)
		case read[a.Scope] && !read[scopeAll]:
			out = append(out, a.Scope+onlyRead)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("an OAuth client needs at least one scope")
	}
	return out, nil
}

func checkNewClient(p *protocol.AdminChangeParams) error {
	if p.Client == nil {
		return errors.New("it does not say what the new OAuth client is like")
	}
	c := *p.Client
	c.Description = strings.TrimSpace(c.Description)
	if c.Description == "" || len(c.Description) > maxKeyDescription || !descriptionText.MatchString(c.Description) {
		return fmt.Errorf("an OAuth client needs a description with up to %d letters, digits, spaces and -", maxKeyDescription)
	}
	var err error
	if c.Scopes, err = clientScopes(c.Scopes); err != nil {
		return err
	}
	if c.Tags, err = parseTags(c.Tags); err != nil {
		return err
	}
	needsTags := func(scope string) bool { return scope == scopeAll || scope == scopeDevices || scope == scopeKeys }
	if len(c.Tags) == 0 && slices.ContainsFunc(c.Scopes, needsTags) {
		return errors.New("an OAuth client that can change devices or auth keys needs at least one tag")
	}
	p.Client = &c
	return nil
}

func lookNewClient(_ context.Context, l *looker, _ string) (protocol.AdminPlanned, error) {
	c := l.params.Client
	out := protocol.AdminPlanned{
		Name: c.Description, After: slices.Concat(c.Scopes, c.Tags), Warnings: warnings(protocol.AdminWarnClientForever),
	}
	writes := slices.DeleteFunc(slices.Clone(c.Scopes), func(s string) bool { return strings.HasSuffix(s, onlyRead) })
	if len(writes) > 0 {
		out.Warnings = append(out.Warnings, protocol.AdminWarning{Code: protocol.AdminWarnClientWrites, Count: len(writes)})
	}
	if slices.ContainsFunc(writes, func(s string) bool { return slices.Contains(powerful, s) }) {
		out.Warnings = append(out.Warnings, warnings(protocol.AdminWarnClientPower)...)
	}
	return out, nil
}

func applyNewClient(ctx context.Context, b backend, c *change) (string, error) {
	t, ok := b.(tailscale)
	if !ok {
		return "", unsupported("Headscale has no OAuth clients")
	}
	asked := c.params.Client
	body := fields{"keyType": "client", "description": asked.Description, "scopes": asked.Scopes}
	if len(asked.Tags) > 0 {
		body["tags"] = asked.Tags
	}
	res, err := t.s.write(ctx, tsCreateClient, request{args: []string{t.tailnet()}, body: body})
	if err != nil {
		return "", err
	}
	unsure := func(text string) error {
		return &failure{code: protocol.CodeAdminUnclear, unsure: true, text: text}
	}
	lost := unsure("the server may have made the OAuth client, but did not send its secret. Look for it in the list of keys, and revoke it")
	// By itself, so that nothing else in the answer can cost the secret.
	answer, err := decode[struct {
		Key string `json:"key"`
	}](res, "the secret")
	if err != nil {
		return "", lost
	}
	secret, err := createdKey(answer.Key)
	if err != nil {
		return "", lost
	}
	made, err := decode[struct {
		Type   *string   `json:"keyType"`
		Scopes *[]string `json:"scopes"`
		Tags   *[]string `json:"tags"`
	}](res, "the new OAuth client")
	other := func(got *[]string, want []string) bool { return got != nil && !sameSet(*got, want) }
	if err != nil || made.Type != nil && *made.Type != "client" || other(made.Scopes, asked.Scopes) || other(made.Tags, asked.Tags) {
		return secret, unsure("the server has made something, but it may not be the OAuth client that you asked for. " +
			"Look at its rights and tags in the list of keys, and revoke it if they are not right")
	}
	return secret, nil
}
