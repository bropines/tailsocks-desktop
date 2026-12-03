package admin

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/policy"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn"
)

// What the server says about this computer's access, see
// protocol.AdminPolicyServer. The questions are those of Android's
// PolicyPipeline.access (a9dae8cc). Here there can be several own devices, what
// somebody gains is shown too, and an answer that is not complete is not known.
// PolicyAfter is only here.

const (
	// Android asks about one device: what its user can reach, and who can
	// reach it on these ports. This is for two devices, with two texts each.
	maxServerAsks = 6

	// Of one answer. With more, it would take too long to compare them.
	maxServerWords = 500
	maxServerSize  = 64 << 10
	// Devices and words in one list for the window.
	maxServerShown = 20

	// After that, the answers no longer count as known.
	answersAge = planAge
)

var serverPorts = []int{22, 443}

// serverLists are those of policyLists.
type serverLists struct {
	tailnet *policy.Tailnet
	devices []protocol.AdminDevice
	missing []protocol.AdminPolicyNote
}

// serverAnswers belong to a review, and so to its text, version and profile.
type serverAnswers struct {
	view protocol.AdminPolicyServer
	at   time.Time
	// bound is another one for other questions, or another way to the server.
	bound string
	// expected are the answers about the new text, or nil without one.
	expected []*policy.Preview
}

// serverQuestions asks nothing. It only has devices that the server itself
// lists, so it never gets the login or address of another tailnet.
func (s *session) serverQuestions(ctx context.Context, lists serverLists) (out protocol.AdminPolicyServer) {
	why := func(code, detail string) {
		out.Reasons = append(out.Reasons, protocol.AdminPolicyNote{Code: code, Detail: detail})
	}
	add := func(account, ask, subject, problem string) {
		if subject != "" && slices.ContainsFunc(out.Asks, func(a protocol.AdminPolicyServerAsk) bool { return a.Ask == ask && a.For == subject }) {
			return // two accounts of the same user
		}
		out.Asks = append(out.Asks, protocol.AdminPolicyServerAsk{
			Account: account, Ask: ask, For: subject, Result: protocol.AdminPolicyServerUnknown, Error: problem,
		})
	}
	unread := false
	for _, a := range s.c.mine(ctx, s.p).accounts {
		if a.Self == nil || a.Self.ID == "" {
			if a.State != ipn.NeedsLogin.String() { // that one has no device
				why(protocol.AdminPolicyWhyAccount, a.Name)
			}
			continue
		}
		n := slices.IndexFunc(lists.devices, func(d protocol.AdminDevice) bool { return sameNode(s.p, d, *a.Self) })
		if n < 0 {
			unread = unread || lists.tailnet.Devices == nil
			continue
		}
		d := policyDevice(lists.devices[n])
		switch {
		case len(d.Tags) > 0: // it has no user
		case d.User == "":
			add(a.Name, protocol.AdminPolicyAskUser, "", "the server does not say whose device this is")
		default:
			add(a.Name, protocol.AdminPolicyAskUser, d.User, "")
		}
		address := deviceAddress(d)
		if !isIP(address) {
			add(a.Name, protocol.AdminPolicyAskIPPort, "", "the address of this device is not known")
			continue
		}
		for _, port := range serverPorts {
			add(a.Name, protocol.AdminPolicyAskIPPort, policy.PreviewAddress(address, port), "")
		}
	}
	if unread {
		detail := ""
		for _, list := range lists.missing {
			if list.Code == "devices" {
				detail = list.Detail
			}
		}
		why(protocol.AdminPolicyWhyDevices, detail)
	}
	if more := len(out.Asks) - maxServerAsks; more > 0 {
		out.Asks = out.Asks[:maxServerAsks]
		why(protocol.AdminPolicyWhyLimit, strconv.Itoa(more))
	}
	return out
}

// deviceAddress is its IPv4 address if it has one, or "".
func deviceAddress(d policy.Device) string {
	if len(d.Addresses) == 0 {
		return ""
	}
	n := slices.IndexFunc(d.Addresses, func(a string) bool { return !strings.Contains(a, ":") })
	address, _, _ := strings.Cut(d.Addresses[max(n, 0)], "/")
	return address
}

// serverBound is for these questions, this computer, and the way to the server
// right now. Without known, nobody may be asked, as the way is not certain.
func (s *session) serverBound(ctx context.Context, asks []protocol.AdminPolicyServerAsk) (bound string, known bool) {
	way, err := s.c.agreedWay(s)
	tun, knownTUN := s.c.host.TUNWay(ctx)
	parts := []any{s.p.ID, way, tun, err == nil, knownTUN}
	for _, a := range s.c.mine(ctx, s.p).accounts {
		self := []string{a.ID, a.User}
		if a.Self != nil {
			self = append(append(self, a.Self.ID), slices.Sorted(slices.Values(a.Self.IPs))...)
		}
		parts = append(parts, self)
	}
	for _, ask := range asks {
		parts = append(parts, []string{ask.Ask, ask.For})
	}
	b, err2 := json.Marshal(parts)
	if err2 != nil {
		panic(err2) // a mistake in the code
	}
	return hash(string(b)), err == nil && knownTUN
}

// askServer asks with both texts. An error of one question is a part of the
// answer.
func (s *session) askServer(ctx context.Context, b backend, lists serverLists, before, after string) serverAnswers {
	out := serverAnswers{at: s.c.now()}
	server, ok := b.(policyPreviewer)
	if !ok {
		out.view = serverUnknown(protocol.AdminPolicyWhyUnsupported)
		return out
	}
	out.view = s.serverQuestions(ctx, lists)
	var known bool
	if out.bound, known = s.serverBound(ctx, out.view.Asks); !known {
		out.view = serverUnknown(protocol.AdminPolicyWhyWay)
		return out
	}
	out.expected = make([]*policy.Preview, len(out.view.Asks))
	for n := range out.view.Asks {
		ask := &out.view.Asks[n]
		if ask.For == "" {
			continue
		}
		old, err := askWhole(ctx, server, before, ask)
		if err == nil {
			// Android does not send the new text either if the first one fails.
			out.expected[n], err = askWhole(ctx, server, after, ask)
		}
		if err != nil {
			ask.Error = clean(err.Error())
			continue
		}
		compareAnswers(ask, old, out.expected[n], before, after, lists)
	}
	out.view.Result = serverResult(&out.view)
	return out
}

func serverUnknown(code string) protocol.AdminPolicyServer {
	return protocol.AdminPolicyServer{
		Result: protocol.AdminPolicyServerUnknown, Reasons: []protocol.AdminPolicyNote{{Code: code}},
	}
}

// askWhole only returns an answer that can be compared. If a part of it were
// missing, something that is lost could be in that part.
func askWhole(ctx context.Context, server policyPreviewer, text string, ask *protocol.AdminPolicyServerAsk) (*policy.Preview, error) {
	matches, err := server.askPolicy(ctx, text, ask.Ask, ask.For)
	if err != nil {
		return nil, err
	}
	// Only these are compared, so nothing else has to stay in memory.
	words, size := map[string]bool{}, 0
	for _, m := range matches {
		list := m.Users
		if ask.Ask == protocol.AdminPolicyAskUser {
			list = m.Ports
		}
		if len(list) == 0 || slices.Contains(list, "") {
			return nil, unclear("a part of the answer about the policy")
		}
		for _, word := range list {
			if !words[word] {
				words[word], size = true, size+len(word)
			}
		}
	}
	if len(words) > maxServerWords || size > maxServerSize {
		return nil, errors.New("the answer is too long to compare it here")
	}
	out := &policy.Preview{Kind: policy.PreviewKind(ask.Ask), For: ask.For}
	all := slices.Sorted(maps.Keys(words))
	if ask.Ask == protocol.AdminPolicyAskUser {
		out.Matches = []policy.PreviewMatch{{Ports: all}}
	} else {
		out.Matches = []policy.PreviewMatch{{Users: all}}
	}
	return out, nil
}

// compareAnswers fills in the result. Each answer is read with its own text.
func compareAnswers(ask *protocol.AdminPolicyServerAsk, old, now *policy.Preview, oldText, nowText string, lists serverLists) {
	lost := policy.ComparePreviews(*old, *now, oldText, nowText, lists.tailnet)
	gained := policy.ComparePreviews(*now, *old, nowText, oldText, lists.tailnet)
	ask.Rewritten = !lost.Lost() && !gained.Lost() && (lost.Rewritten || gained.Rewritten)
	ask.Lost, ask.Gained = reachView(&lost, lists), reachView(&gained, lists)
	switch {
	case ask.Lost != nil:
		ask.Result = protocol.AdminPolicyServerLost
	case ask.Gained != nil:
		ask.Result = protocol.AdminPolicyServerWider
	default:
		ask.Result = protocol.AdminPolicyServerSame
	}
}

func reachView(l *policy.PreviewLoss, lists serverLists) *protocol.AdminPolicyServerReach {
	if !l.Lost() {
		return nil
	}
	out := &protocol.AdminPolicyServerReach{}
	if len(l.Wildcard) > 0 {
		out.Wildcard = l.Wildcard.String()
	}
	out.More = max(len(l.Devices)-maxServerShown, 0) + max(len(l.Unresolved)-maxServerShown, 0)
	for _, d := range l.Devices[:min(len(l.Devices), maxServerShown)] {
		view := protocol.AdminPolicyServerDevice{Name: d.DeviceID, Ports: d.Ports.String()}
		n := slices.IndexFunc(lists.devices, func(have protocol.AdminDevice) bool { return have.ID == d.DeviceID })
		if n >= 0 {
			view.Name = cmp.Or(lists.devices[n].Name, d.DeviceID)
		}
		if len(d.Kept) > 0 {
			view.Both = d.Kept.String()
		}
		out.Devices = append(out.Devices, view)
	}
	out.Words = cleanAll(l.Unresolved[:min(len(l.Unresolved), maxServerShown)])
	return out
}

// serverCount is how many questions have this result. Any result that is not
// known here counts as unknown.
func serverCount(s *protocol.AdminPolicyServer, result string) (n int) {
	for _, ask := range s.Asks {
		switch ask.Result {
		case protocol.AdminPolicyServerLost, protocol.AdminPolicyServerWider, protocol.AdminPolicyServerSame:
		default:
			ask.Result = protocol.AdminPolicyServerUnknown
		}
		if ask.Result == result {
			n++
		}
	}
	return n
}

func serverResult(s *protocol.AdminPolicyServer) string {
	switch {
	case serverCount(s, protocol.AdminPolicyServerLost) > 0:
		return protocol.AdminPolicyServerLost
	case len(s.Reasons) > 0 || serverCount(s, protocol.AdminPolicyServerUnknown) > 0:
		return protocol.AdminPolicyServerUnknown
	case len(s.Asks) == 0:
		return protocol.AdminPolicyServerAbsent
	case serverCount(s, protocol.AdminPolicyServerWider) > 0:
		return protocol.AdminPolicyServerWider
	}
	return protocol.AdminPolicyServerSame
}

// serverWarnings are for the question before the save. Android's question has
// one, too, for what is lost and for what it could not check, and every save
// there needs a phrase to be typed. Here, what is lost or not known needs its
// own yes.
func serverWarnings(s *protocol.AdminPolicyServer) (out []protocol.AdminWarning) {
	if s == nil {
		return []protocol.AdminWarning{{Code: protocol.AdminWarnPolicyServerUnknown}}
	}
	if n := serverCount(s, protocol.AdminPolicyServerLost); n > 0 {
		out = append(out, protocol.AdminWarning{Code: protocol.AdminWarnPolicyServerLost, Count: n})
	}
	wider := 0
	for _, ask := range s.Asks {
		if ask.Gained != nil {
			wider++
		}
	}
	switch result := serverResult(s); {
	case len(s.Reasons) > 0, serverCount(s, protocol.AdminPolicyServerUnknown) > 0:
		out = append(out, protocol.AdminWarning{Code: protocol.AdminWarnPolicyServerUnknown})
	case result == protocol.AdminPolicyServerAbsent:
		out = append(out, protocol.AdminWarning{Code: protocol.AdminWarnPolicyServerAbsent})
	}
	if wider > 0 {
		out = append(out, protocol.AdminWarning{Code: protocol.AdminWarnPolicyServerWider, Count: wider})
	}
	var again []string
	for _, ask := range s.Asks {
		if canAskAgain(&ask) {
			again = append(again, ask.For)
		}
	}
	if len(again) > 0 {
		out = append(out, protocol.AdminWarning{Code: protocol.AdminWarnPolicyServerAfter, Account: strings.Join(again, ", ")})
	}
	return out
}

// canAskAgain: without an answer from before the save, there is nothing to
// compare the next one with.
func canAskAgain(ask *protocol.AdminPolicyServerAsk) bool {
	return ask.For != "" && ask.Error == ""
}

// serverStill says if the answers of a review can still be shown as such. If
// they are about something else now, nothing can be saved with them.
func (s *session) serverStill(ctx context.Context, b backend, answers *serverAnswers) ([]protocol.AdminWarning, error) {
	if _, ok := b.(policyPreviewer); !ok {
		return nil, nil // it was never asked, and that is a warning
	}
	if !s.sameServerBound(ctx, answers) {
		return nil, &failure{
			code: protocol.CodeAdminChanged,
			text: "this computer, or the way to the server, is not the one from the check any more, or that is not known. " +
				"Nothing was sent, so check the text again",
		}
	}
	if s.c.now().Sub(answers.at) > answersAge {
		return []protocol.AdminWarning{{Code: protocol.AdminWarnPolicyServerOld}}, nil
	}
	return nil, nil
}

func (s *session) sameServerBound(ctx context.Context, answers *serverAnswers) bool {
	t, devices, missing := s.policyLists(ctx)
	now := s.serverQuestions(ctx, serverLists{t, devices, missing})
	bound, _ := s.serverBound(ctx, now.Asks)
	return bound == answers.bound
}

func (p *policies) setSaved(r *policyReview) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.saved = r
}

// takeSaved returns it only once.
func (p *policies) takeSaved(id string) *policyReview {
	p.mu.Lock()
	defer p.mu.Unlock()
	r := p.saved
	if r == nil || id == "" || r.id != id {
		return nil
	}
	p.saved = nil
	return r
}

// PolicyAfter asks with the text that the server has now. It takes nothing
// from before the save but what is expected.
func (c *Console) PolicyAfter(ctx context.Context, p protocol.AdminPolicyAfterParams) (out protocol.AdminPolicyServer, err error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	s, err := c.session(p.Profile)
	if err != nil {
		return out, err
	}
	r := s.policies.takeSaved(p.Review)
	if r == nil || s.c.now().Sub(r.at) > reviewAge {
		return serverUnknown(protocol.AdminPolicyWhyNoSave), nil
	}
	b, err := s.backend(ctx)
	if err != nil {
		return out, err
	}
	server, ok := b.(policyPreviewer)
	if !ok {
		return serverUnknown(protocol.AdminPolicyWhyUnsupported), nil
	}
	_, now, err := s.policyNow(ctx, b)
	if err != nil {
		return out, fmt.Errorf("the policy could not be read again: %w", err)
	}
	unknown := func(code string) (protocol.AdminPolicyServer, error) {
		out := serverUnknown(code)
		out.Rev = now.rev()
		return out, nil
	}
	if now.text != r.text && !sameMeaning(now.text, r.text) {
		return unknown(protocol.AdminPolicyWhyVersion)
	}
	t, devices, missing := s.policyLists(ctx)
	lists := serverLists{t, devices, missing}
	out = s.serverQuestions(ctx, lists)
	bound, known := s.serverBound(ctx, out.Asks)
	if !known || bound != r.server.bound || len(out.Asks) != len(r.server.expected) {
		return unknown(protocol.AdminPolicyWhyChanged)
	}
	out.Rev = now.rev()
	before := false
	for n := range out.Asks {
		ask, expected := &out.Asks[n], r.server.expected[n]
		if expected == nil {
			before = true
			continue
		}
		answer, err := askWhole(ctx, server, now.text, ask)
		if err != nil {
			ask.Error = clean(err.Error())
			continue
		}
		compareAnswers(ask, expected, answer, r.text, now.text, lists)
	}
	if before {
		out.Reasons = append(out.Reasons, protocol.AdminPolicyNote{Code: protocol.AdminPolicyWhyBefore})
	}
	out.Result = serverResult(&out)
	return out, nil
}
