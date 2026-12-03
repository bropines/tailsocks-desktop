package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// The settings of a tailnet. The rules are those of Android's AdminModels.kt,
// SettingsChanges.kt and ChangeClassifier.kt (c2224f4b).
const settingsPath = "/api/v2/tailnet/{}/settings"

const (
	settingPolicyOutside = "aclsExternallyManagedOn"
	settingPolicyLink    = "aclsExternalLink"
	settingKeyDays       = "devicesKeyDurationDays"
	settingOtherTailnets = "usersRoleAllowedToJoinExternalTailnets"
	settingFlowLogs      = "networkFlowLoggingOn"
)

var (
	tsSettings = reads("feature_settings", settingsPath)

	// Each is sent alone, and they need different scopes.
	setFeature    = changes("feature_settings", http.MethodPatch, settingsPath)
	setNetworking = changes("networking_settings", http.MethodPatch, settingsPath)
	setFlowLogs   = changes("logs:network", http.MethodPatch, settingsPath)
	setPolicy     = changes("policy_file", http.MethodPatch, settingsPath)
)

// setting is one that we know. Without texts it is a bool, or has a check.
type setting struct {
	name  string
	send  *endpoint
	texts []string // from the safest one on, if warn is there
	check func(string) error
	// warn is for the change to a value that opens or collects more. For a
	// bool, that is warnAt.
	warn, warnAt string
}

var settings = []setting{
	{name: "devicesApprovalOn", send: setFeature, warn: protocol.AdminWarnOpens, warnAt: "false"},
	{name: "usersApprovalOn", send: setFeature, warn: protocol.AdminWarnOpens, warnAt: "false"},
	{name: settingKeyDays, send: setFeature, check: checkKeyDays, warn: protocol.AdminWarnOpens},
	{
		name: settingOtherTailnets, send: setFeature, texts: []string{"none", "admin", "member"},
		warn: protocol.AdminWarnOpens,
	},
	{name: "devicesAutoUpdatesOn", send: setFeature},
	{
		name: "routeSelection", send: setFeature,
		texts: []string{"active-passive-failover", "regional-routing", "regional-routing-failover"},
	},
	{name: "postureIdentityCollectionOn", send: setFeature, warn: protocol.AdminWarnCollects, warnAt: "true"},
	{name: settingFlowLogs, send: setFlowLogs, warn: protocol.AdminWarnCollects, warnAt: "true"},
	{name: "httpsEnabled", send: setNetworking, warn: protocol.AdminWarnPublic, warnAt: "true"},
	{name: settingPolicyOutside, send: setPolicy, warn: protocol.AdminWarnPolicyOwner},
	{name: settingPolicyLink, send: setPolicy, check: checkPolicyLink},
}

func init() {
	addKind(protocol.AdminSettingSet, kind{targets: 1, check: checkSetting, look: lookSetting, apply: applySetting})
}

func findSetting(name string) *setting {
	n := slices.IndexFunc(settings, func(s setting) bool { return s.name == name })
	if n < 0 {
		return nil
	}
	return &settings[n]
}

func checkKeyDays(value string) error {
	if n, err := strconv.Atoi(value); err != nil || n < 1 || n > 180 || strconv.Itoa(n) != value {
		return errors.New("a key can be valid from 1 to 180 days")
	}
	return nil
}

func checkPolicyLink(value string) error {
	u, err := url.Parse(value)
	if value != "" && (err != nil || !strings.EqualFold(u.Scheme, "https") || u.Hostname() == "" || u.User != nil ||
		clean(value) != value || strings.ContainsAny(value, " \t")) {
		return errors.New("the link must be an https address, or empty")
	}
	return nil
}

func checkSetting(p *protocol.AdminChangeParams) error {
	s := findSetting(p.Targets[0])
	if s == nil {
		return fmt.Errorf("there is no setting %.60q that can be changed", p.Targets[0])
	}
	p.Value = strings.TrimSpace(p.Value)
	switch {
	case s.check != nil:
		return s.check(p.Value)
	case s.texts == nil:
		return checkBool(p.Value)
	case !slices.Contains(s.texts, p.Value):
		return fmt.Errorf("%s cannot be %.60q", s.name, p.Value)
	}
	return nil
}

// readSettings returns only what the server says. A value of another type is
// not known.
func readSettings(ctx context.Context, b backend) ([]protocol.AdminSetting, int, error) {
	var t tailscale
	switch b := b.(type) {
	case tailscale:
		t = b
	case headscale:
		if !b.newer {
			return nil, 0, unsupported("the settings of a Headscale are in its configuration file, and only 0.30 and newer show some of them")
		}
		t = tailscale{b.s}
	}
	res, err := t.s.read(ctx, tsSettings, request{args: []string{t.tailnet()}})
	if err != nil {
		return nil, 0, err
	}
	answer, err := decode[map[string]json.RawMessage](res, "the settings")
	if err != nil || answer == nil {
		return nil, 0, unclear("the settings")
	}
	_, isHeadscale := b.(headscale)
	var out []protocol.AdminSetting
	unread := 0
	for _, s := range settings {
		raw := answer[s.name]
		if isNull(raw) {
			continue
		}
		value, ok := s.value(raw)
		switch {
		case !ok:
			unread++
		// Headscale only has fixed values for the others, see Android's
		// HeadscaleV2Backend.kt. Nor does 0 say how long a key is valid.
		case isHeadscale && s.name != settingPolicyOutside && (s.name != settingKeyDays || value == "0"):
		default:
			out = append(out, protocol.AdminSetting{Name: s.name, Value: value})
		}
	}
	return out, unread, nil
}

func (s *setting) value(raw json.RawMessage) (string, bool) {
	var b bool
	var n int
	var text string
	switch {
	case s.name == settingKeyDays:
		return encodedText(&n, raw)
	case s.texts == nil && s.check == nil:
		return encodedText(&b, raw)
	}
	err := json.Unmarshal(raw, &text)
	return text, err == nil && clean(text) == text
}

func encodedText[T any](to *T, raw json.RawMessage) (string, bool) {
	err := json.Unmarshal(raw, to)
	return fmt.Sprint(*to), err == nil
}

func (c *Console) Settings(ctx context.Context, p protocol.AdminListParams) (out protocol.AdminSettings, err error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	s, err := c.session(p.Profile)
	if err != nil {
		return out, err
	}
	out.Settings, out.List, err = list(ctx, s, "settings", maxAge(p.Refresh), readSettings)
	return out, err
}

func lookSetting(ctx context.Context, l *looker, name string) (protocol.AdminPlanned, error) {
	all, _, err := readSettings(ctx, l.b)
	if err != nil {
		return protocol.AdminPlanned{}, err
	}
	before := unknownValue
	for _, s := range all {
		if s.Name == name {
			before = s.Value
		}
	}
	return planSetting(findSetting(name), before, l.params.Value), nil
}

// planSetting also warns if the old value is not known.
func planSetting(s *setting, before, after string) protocol.AdminPlanned {
	out := protocol.AdminPlanned{ID: s.name, Name: s.name, Before: []string{before}, After: []string{after}}
	if before == after {
		out.Skip = protocol.AdminSkipUnchanged
		return out
	}
	warns := s.warn != ""
	switch {
	case s.name == settingKeyDays:
		was, err := strconv.Atoi(before)
		will, _ := strconv.Atoi(after) // checkKeyDays
		warns = err != nil || will > was
	case s.name == settingOtherTailnets:
		was := slices.Index(s.texts, before)
		warns = slices.Index(s.texts, after) > was && after != s.texts[0]
	case s.warnAt != "":
		warns = after == s.warnAt
	}
	if warns {
		out.Warnings = []protocol.AdminWarning{{Code: s.warn}}
	}
	return out
}

func applySetting(ctx context.Context, b backend, c *change) (string, error) {
	t, ok := b.(tailscale)
	if !ok {
		return "", unsupported("the settings of a Headscale can only be changed in its configuration file")
	}
	s := findSetting(c.ID)
	var value any = c.params.Value
	switch {
	case s.name == settingKeyDays:
		value, _ = strconv.Atoi(c.params.Value) // checkKeyDays
	case s.texts == nil && s.check == nil:
		value = c.params.Value == "true"
	}
	_, err := t.s.write(ctx, s.send, request{args: []string{t.tailnet()}, body: fields{s.name: value}})
	return "", err
}
