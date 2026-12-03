package admin

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/netip"
	"net/url"
	"slices"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/policy"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const (
	maxNames   = 2000 // of one kind, for a form
	maxReached = 500  // devices in one answer
	// For each device, if there are many.
	maxReachedRules = 3
	maxMatches      = 200
)

var tsPreviewPolicy = asks(scopePolicy, "/api/v2/tailnet/{}/acl/preview")

// PolicyNames is for forms. What is missing can still be typed.
func (c *Console) PolicyNames(ctx context.Context, p protocol.AdminPolicyParams) (out protocol.AdminPolicyNames, err error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	if err := checkPolicySize(p.Text); err != nil {
		return out, bad(err)
	}
	s, err := c.session(p.Profile)
	if err != nil {
		return out, err
	}
	t, devices, missing := s.policyLists(ctx)
	out.Missing = missing
	f, issue := parsePolicy(p.Text)
	tags := map[string]bool{}
	if out.Issue = issue; issue == nil {
		m := f.Model()
		names := func(all []policy.NamedList) (names []string) {
			for _, one := range all {
				names = append(names, one.Name)
			}
			return names
		}
		out.Groups, out.IPSets = firstNames(&out, names(m.Groups)), firstNames(&out, names(m.IPSets))
		for _, tag := range names(m.TagOwners) {
			tags[tag] = true
		}
		var hosts, postures []string
		for _, host := range m.Hosts {
			hosts = append(hosts, host.Name)
		}
		for _, posture := range m.Postures {
			postures = append(postures, posture.Name)
		}
		out.Hosts, out.Postures = firstNames(&out, hosts), firstNames(&out, postures)
	}
	for _, d := range devices {
		for _, tag := range d.Tags {
			tags[tag] = true
		}
		out.Devices = append(out.Devices, protocol.AdminPolicyDevice{ID: d.ID, Name: d.Name})
	}
	slices.SortStableFunc(out.Devices, func(a, b protocol.AdminPolicyDevice) int { return strings.Compare(a.Name, b.Name) })
	out.Devices = firstNames(&out, out.Devices)
	out.Tags = firstNames(&out, slices.Sorted(maps.Keys(tags)))
	var users []string
	for _, u := range t.Users {
		if u.Login != "" {
			users = append(users, u.Login)
		}
	}
	slices.Sort(users)
	out.Users = firstNames(&out, users)
	return out, nil
}

func firstNames[T any](out *protocol.AdminPolicyNames, all []T) []T {
	out.More = out.More || len(all) > maxNames
	return all[:min(len(all), maxNames)]
}

// PolicyReach never asks the server about access.
func (c *Console) PolicyReach(ctx context.Context, p protocol.AdminPolicyReachParams) (out protocol.AdminPolicyReach, err error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	if err := checkPolicySize(p.Text); err != nil {
		return out, bad(err)
	}
	s, err := c.session(p.Profile)
	if err != nil {
		return out, err
	}
	t, _, missing := s.policyLists(ctx)
	out.Missing = missing
	for _, aspect := range policy.NotEvaluated() {
		out.NotEvaluated = append(out.NotEvaluated, string(aspect))
	}
	q := policy.Query{To: endpointOf(p.To), Port: p.Port, Proto: p.Proto, SSHUser: p.SSHUser}
	if p.From != nil {
		q.From = endpointOf(*p.From)
		out.Answers = []protocol.AdminPolicyAnswer{answerView(policy.CanReach(p.Text, t, q).Policy)}
		return out, nil
	}
	all, known := policy.WhoCanReach(p.Text, t, q)
	if out.Unknown = !known; !known {
		return out, nil
	}
	for n, one := range all {
		if p.To.Kind == protocol.AdminPolicyEndDevice && one.DeviceID == p.To.Value {
			continue // itself
		}
		view := answerView(one.Access)
		if len(view.Rules) > maxReachedRules {
			view.Rules, view.More = view.Rules[:maxReachedRules], true
		}
		view.Device = &protocol.AdminPolicyDevice{ID: one.DeviceID, Name: t.Devices[n].Name}
		out.Answers = append(out.Answers, view)
	}
	order := map[string]int{string(policy.Yes): 0, string(policy.No): 2}
	place := func(a protocol.AdminPolicyAnswer) int {
		if n, ok := order[a.Answer]; ok {
			return n
		}
		return 1
	}
	slices.SortStableFunc(out.Answers, func(a, b protocol.AdminPolicyAnswer) int {
		return cmp.Or(place(a)-place(b), strings.Compare(a.Device.Name, b.Device.Name))
	})
	out.Unlisted = max(len(out.Answers)-maxReached, 0)
	out.Answers = out.Answers[:len(out.Answers)-out.Unlisted]
	return out, nil
}

func endpointOf(e protocol.AdminPolicyEnd) policy.Endpoint {
	return policy.Endpoint{Kind: policy.EndpointKind(e.Kind), Value: strings.TrimSpace(e.Value)}
}

func answerView(a policy.Access) protocol.AdminPolicyAnswer {
	out := protocol.AdminPolicyAnswer{
		Answer: string(a.Answer), Reasons: notes(a.Reasons), SSHCheck: a.SSHCheck, More: a.More,
	}
	for _, r := range a.Rules {
		section, _, _ := strings.Cut(strings.TrimPrefix(string(r.Path), "/"), "/")
		out.Rules = append(out.Rules, protocol.AdminPolicyRule{
			Section: section, Line: r.Line, Answer: string(r.Answer), Reasons: notes(r.Reasons),
		})
	}
	return out
}

// policyPreviewer is a backend that can say what its server would do.
type policyPreviewer interface {
	askPolicy(ctx context.Context, text, ask, subject string) ([]policy.PreviewMatch, error)
}

// PolicyPreview never works out anything itself.
func (c *Console) PolicyPreview(ctx context.Context, p protocol.AdminPolicyReachParams) (out protocol.AdminPolicyPreview, err error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	if err := checkPolicySize(p.Text); err != nil {
		return out, bad(err)
	}
	s, err := c.session(p.Profile)
	if err != nil {
		return out, err
	}
	b, err := s.backend(ctx)
	if err != nil {
		return out, err
	}
	server, ok := b.(policyPreviewer)
	if !ok {
		return out, &failure{
			code: protocol.CodeAdminUnsupported, text: "Headscale cannot say who can reach whom. Nothing was sent",
		}
	}
	subject, err := s.previewSubject(ctx, p)
	if err != nil {
		return out, err
	}
	matches, err := server.askPolicy(ctx, p.Text, p.Ask, subject)
	if err != nil {
		return out, err
	}
	out = protocol.AdminPolicyPreview{Ask: p.Ask, For: subject, More: len(matches) > maxMatches}
	for _, m := range matches[:min(len(matches), maxMatches)] {
		out.More = out.More || len(m.Users) > maxValues || len(m.Ports) > maxValues
		out.Matches = append(out.Matches, protocol.AdminPolicyMatch{Users: cleanAll(m.Users), Ports: cleanAll(m.Ports), Line: m.Line})
	}
	return out, nil
}

// previewSubject is a login, or an address with a port.
func (s *session) previewSubject(ctx context.Context, p protocol.AdminPolicyReachParams) (string, error) {
	end := p.To
	switch {
	case p.Ask == protocol.AdminPolicyAskUser && p.From != nil:
		end = *p.From
	case p.Ask != protocol.AdminPolicyAskIPPort:
		return "", bad(errors.New("the server cannot be asked this"))
	case p.Port < 1 || p.Port > 65535:
		return "", bad(errors.New("the server can only be asked about one port"))
	}
	end.Value = strings.TrimSpace(end.Value)
	var device *policy.Device
	if end.Kind == protocol.AdminPolicyEndDevice {
		_, devices, missing := s.policyLists(ctx)
		n := slices.IndexFunc(devices, func(d protocol.AdminDevice) bool { return d.ID == end.Value && end.Value != "" })
		if n < 0 {
			text := "there is no such device"
			for _, list := range missing {
				if list.Code == "devices" && list.Detail != "" {
					text = list.Detail
				}
			}
			return "", bad(errors.New(text))
		}
		device = new(policyDevice(devices[n]))
	}
	switch {
	case p.Ask == protocol.AdminPolicyAskUser && device != nil:
		if len(device.Tags) > 0 || device.User == "" {
			return "", bad(errors.New("this device has no owner, so the server cannot be asked about it"))
		}
		return device.User, nil
	case p.Ask == protocol.AdminPolicyAskUser && end.Kind == protocol.AdminPolicyEndUser && end.Value != "":
		return end.Value, nil
	case p.Ask == protocol.AdminPolicyAskIPPort && device != nil:
		if len(device.Addresses) == 0 {
			return "", bad(errors.New("the address of this device is not known"))
		}
		return policy.PreviewAddress(deviceAddress(*device), p.Port), nil
	case p.Ask == protocol.AdminPolicyAskIPPort && end.Kind == protocol.AdminPolicyEndAddress && isIP(end.Value):
		return policy.PreviewAddress(end.Value, p.Port), nil
	}
	return "", bad(errors.New("the server cannot be asked this"))
}

func isIP(s string) bool {
	_, err := netip.ParseAddr(s)
	return err == nil
}

// askPolicy follows Android's TailscaleBackend.kt (c2224f4b). A match that
// cannot be read is an error: without it, the rest would look complete. The
// words are those of the server, so they are not safe to show.
func (t tailscale) askPolicy(ctx context.Context, text, ask, subject string) ([]policy.PreviewMatch, error) {
	res, err := t.s.read(ctx, tsPreviewPolicy, request{
		args: []string{t.tailnet()}, body: hujson(text), query: url.Values{"type": {ask}, "previewFor": {subject}},
	})
	if err != nil {
		return nil, err
	}
	answer, err := decode[struct {
		Matches json.RawMessage `json:"matches"`
		Type    string          `json:"type"`
		For     string          `json:"previewFor"`
	}](res, "the answer about the policy")
	if err != nil {
		return nil, err
	}
	var matches []struct {
		Users []string `json:"users"`
		Ports []string `json:"ports"`
		Line  int      `json:"lineNumber"`
	}
	switch {
	case answer.Type != "" && answer.Type != ask, answer.For != "" && answer.For != subject,
		answer.Matches == nil && answer.Type == "" && answer.For == "",
		answer.Matches != nil && json.Unmarshal(answer.Matches, &matches) != nil:
		return nil, unclear("the answer about the policy")
	}
	var out []policy.PreviewMatch
	for _, m := range matches {
		if len(m.Users) == 0 && len(m.Ports) == 0 {
			return nil, unclear("the answer about the policy")
		}
		out = append(out, policy.PreviewMatch{Users: m.Users, Ports: m.Ports, Line: m.Line})
	}
	return out, nil
}
