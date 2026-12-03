package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// The policy's requests. They follow Android's TailscaleBackend.kt, PolicyApi.kt,
// HeadscaleV1Backend.kt and HeadscaleV2Backend.kt (c2224f4b).
const (
	scopePolicy   = "policy_file"
	scopeSettings = "feature_settings"

	typeHuJSON = "application/hujson"
)

var (
	tsPolicy         = reads(scopePolicy, "/api/v2/tailnet/{}/acl")
	tsPolicySettings = reads(scopeSettings, "/api/v2/tailnet/{}/settings")
	tsCheckPolicy    = asks(scopePolicy, "/api/v2/tailnet/{}/acl/validate")
	tsSavePolicy     = changes(scopePolicy, http.MethodPost, "/api/v2/tailnet/{}/acl")

	hsPolicy      = reads("", "/api/v1/policy")
	hsCheckPolicy = asks("", "/api/v1/policy/check") // from 0.29
	hsSavePolicy  = changes("", http.MethodPut, "/api/v1/policy")
)

// asks is a POST that changes nothing, like getToken.
func asks(scope, path string) *endpoint {
	return add(&endpoint{http.MethodPost, path, false, scope})
}

// hujson is a body that is sent as it is.
type hujson string

func (v version) checksPolicy() bool { return v.from(29) }

func (t tailscale) owner() *session { return t.s }

// policy has the place that the settings say. Without the right to read them
// it is not known, but the policy can still be read.
func (t tailscale) policy(ctx context.Context) (policyVersion, error) {
	return t.policyAt(ctx, protocol.AdminPolicyTailscale, protocol.AdminPolicyElsewhere)
}

func (t tailscale) policyAt(ctx context.Context, here, elsewhere string) (policyVersion, error) {
	res, err := t.s.read(ctx, tsPolicy, request{args: []string{t.tailnet()}, header: map[string]string{"Accept": typeHuJSON}})
	if err != nil {
		return policyVersion{}, err
	}
	place := protocol.AdminPolicyUnknown
	if settings, err := t.s.read(ctx, tsPolicySettings, request{args: []string{t.tailnet()}}); err == nil {
		var answer struct {
			Elsewhere *bool `json:"aclsExternallyManagedOn"`
		}
		if json.Unmarshal(settings.body, &answer) == nil && answer.Elsewhere != nil {
			place = here
			if *answer.Elsewhere {
				place = elsewhere
			}
		}
	}
	return newPolicyVersion(string(res.body), res.header.Get("ETag"), place)
}

// checkPolicy: the answer is also 200 if the policy is refused, and then it
// says why. If it cannot be read, it is 400.
func (t tailscale) checkPolicy(ctx context.Context, text string) (protocol.AdminPolicyCheck, error) {
	res, err := t.s.read(ctx, tsCheckPolicy, request{args: []string{t.tailnet()}, body: hujson(text)})
	if codeOf(err) == protocol.CodeAdminInvalid {
		return refusedPolicy(err.Error()), nil
	}
	if err != nil {
		return protocol.AdminPolicyCheck{}, err
	}
	return policyAnswer(res.body), nil
}

func refusedPolicy(messages ...string) protocol.AdminPolicyCheck {
	return protocol.AdminPolicyCheck{Result: protocol.AdminPolicyCheckRefused, Messages: cleanAll(messages)}
}

// policyAnswer takes everything that is not clearly a yes for a no.
func policyAnswer(body []byte) protocol.AdminPolicyCheck {
	body = bytes.TrimSpace(body)
	if len(body) == 0 {
		return protocol.AdminPolicyCheck{Result: protocol.AdminPolicyCheckOK}
	}
	var answer map[string]json.RawMessage
	if json.Unmarshal(body, &answer) != nil || answer == nil {
		return refusedPolicy(string(body[:min(len(body), 4*maxText)]))
	}
	var messages []string
	var message string
	if raw, ok := answer["message"]; ok {
		if json.Unmarshal(raw, &message) != nil {
			return refusedPolicy(string(raw))
		}
		if strings.TrimSpace(message) != "" {
			messages = append(messages, message)
		}
	}
	if raw := bytes.TrimSpace(answer["data"]); len(raw) > 0 && !bytes.Equal(raw, []byte("null")) {
		var data []json.RawMessage
		if json.Unmarshal(raw, &data) != nil {
			return refusedPolicy(append(messages, string(raw))...)
		}
		for _, one := range data {
			messages = append(messages, policyDetail(one)...)
		}
	}
	if len(messages) == 0 {
		return protocol.AdminPolicyCheck{Result: protocol.AdminPolicyCheckOK}
	}
	return refusedPolicy(messages...)
}

// policyDetail is one failed test: for whom, and what is wrong.
func policyDetail(raw json.RawMessage) (out []string) {
	var one struct {
		User     string   `json:"user"`
		Errors   []string `json:"errors"`
		Warnings []string `json:"warnings"`
	}
	if json.Unmarshal(raw, &one) == nil {
		for _, text := range append(one.Errors, one.Warnings...) {
			if one.User != "" {
				text = one.User + ": " + text
			}
			out = append(out, text)
		}
	}
	if len(out) == 0 {
		out = []string{string(raw)}
	}
	return out
}

func quotedETag(etag string) string {
	if strings.HasPrefix(etag, `"`) || strings.HasPrefix(etag, "W/") {
		return etag
	}
	return `"` + etag + `"`
}

func (t tailscale) savePolicy(ctx context.Context, text, etag string) error {
	if etag == "" {
		return unsupported(protocol.AdminPolicySave)
	}
	_, err := t.s.write(ctx, tsSavePolicy, request{
		args: []string{t.tailnet()}, body: hujson(text),
		header: map[string]string{"Accept": typeHuJSON, "If-Match": quotedETag(etag)},
	})
	return err
}

// hsDefaultPolicy is what a Headscale without a policy does.
const hsDefaultPolicy = "{\n\t// Headscale default policy. Allows all communication.\n\t\"acls\": [\n" +
	"\t\t{\"action\": \"accept\", \"src\": [\"*\"], \"dst\": [\"*:*\"]},\n\t],\n}\n"

func (h headscale) owner() *session { return h.s }

func (h headscale) policy(ctx context.Context) (policyVersion, error) {
	if h.newer {
		v, err := tailscale{h.s}.policyAt(ctx, protocol.AdminPolicyDatabase, protocol.AdminPolicyFile)
		return h.inFile(v), err
	}
	res, err := h.s.read(ctx, hsPolicy, request{})
	place := protocol.AdminPolicyUnknown
	if isMissing(err) && strings.Contains(strings.ToLower(err.Error()), "policy not found") {
		if strings.Contains(strings.ToLower(err.Error()), "database") {
			place = protocol.AdminPolicyDatabase
		}
		return h.old("", place)
	}
	if err != nil {
		return policyVersion{}, err
	}
	answer, err := decode[struct {
		Policy  *string `json:"policy"`
		Updated string  `json:"updatedAt"`
	}](res, "the policy")
	if err != nil {
		return policyVersion{}, err
	}
	if answer.Policy == nil {
		return policyVersion{}, unclear("the policy")
	}
	// Only one in the database has the time of its last change.
	if unix(answer.Updated) != 0 {
		place = protocol.AdminPolicyDatabase
	}
	return h.old(*answer.Policy, place)
}

// old is a version of the older API, which has no ETag. Before a save, the
// text is read once more instead. A moment between the two stays unguarded.
func (h headscale) old(text, place string) (policyVersion, error) {
	isDefault := strings.TrimSpace(text) == ""
	if isDefault {
		text = hsDefaultPolicy
	}
	v, err := newPolicyVersion(text, quotedETag(hash(text)), place)
	v.isDefault, v.unguarded = isDefault, true
	return h.inFile(v), err
}

func (h headscale) inFile(v policyVersion) policyVersion {
	h.s.policies.mu.Lock()
	defer h.s.policies.mu.Unlock()
	if h.s.policies.inFile {
		v.place = protocol.AdminPolicyFile
	}
	return v
}

func (h headscale) checkPolicy(ctx context.Context, text string) (protocol.AdminPolicyCheck, error) {
	if !h.v.checksPolicy() {
		return protocol.AdminPolicyCheck{Result: protocol.AdminPolicyCheckNone}, nil
	}
	_, err := h.s.read(ctx, hsCheckPolicy, request{body: fields{"policy": text}})
	var f *failure
	switch {
	case err == nil:
		return protocol.AdminPolicyCheck{Result: protocol.AdminPolicyCheckOK}, nil
	// It also answers 500, for example if a user in the policy is "not found".
	case errors.As(err, &f) && (f.code == protocol.CodeAdminInvalid || f.code == protocol.CodeAdminMissing && f.status == 500):
		return refusedPolicy(f.text), nil
	}
	return protocol.AdminPolicyCheck{}, err
}

func (h headscale) savePolicy(ctx context.Context, text, etag string) error {
	var err error
	if h.newer {
		err = tailscale{h.s}.savePolicy(ctx, text, etag)
	} else {
		_, err = h.s.write(ctx, hsSavePolicy, request{body: fields{"policy": text}})
	}
	// Both APIs say it like this if the policy is in a file.
	if codeOf(err) == protocol.CodeAdminInvalid && strings.Contains(strings.ToLower(err.Error()), "update is disabled") {
		h.s.policies.mu.Lock()
		h.s.policies.inFile = true
		h.s.policies.mu.Unlock()
		return &failure{
			code: protocol.CodeAdminUnsupported,
			text: "nothing was changed: this Headscale has its policy in a file, so it can only be changed there",
		}
	}
	return err
}
