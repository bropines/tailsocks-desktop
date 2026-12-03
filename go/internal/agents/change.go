package agents

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// changeTimeout is longer than what any of the calls does by itself.
const changeTimeout = time.Minute

// mcpPlan is what a call would do: one call of the layer, with its checked
// parameters, and what the user must know about it.
type mcpPlan struct {
	account protocol.Account
	turn    string // used instead of account.ID when there is no account (e.g. TailCat)
	method  string
	params  any
	extra   any // also part of basis when planning depends on layer reads
	details []protocol.AgentDetail
	// already says that it is so, and nothing has to be done.
	already bool
	// measures is for what changes nothing here. It needs no turn, so it never
	// makes others wait.
	measures bool
	// show makes the answer from the layer's one. Without it, the answer says
	// how the account is now.
	show func(q *mcpQuery, answer json.RawMessage) (any, error)
}

func (p *mcpPlan) turnID() string {
	if p.account.ID != "" {
		return p.account.ID
	}
	return p.turn
}

func (p *mcpPlan) add(key, value string) {
	p.details = append(p.details, protocol.AgentDetail{Key: key, Value: value})
}

// mcpMaxAsked is for the account's name and all values of one question, in
// characters. Longer ones would push its risks out of the window, and each
// snapshot has them.
const mcpMaxAsked = 400

func (p *mcpPlan) long() bool {
	n := utf8.RuneCountInString(p.account.Name)
	for _, d := range p.details {
		n += utf8.RuneCountInString(d.Value)
	}
	return n > mcpMaxAsked
}

// basis is all that the user's yes depends on. A yes counts only while it
// stays the same. generation also changes if something is changed and then
// changed back.
func (p *mcpPlan) basis(generation uint64) (string, error) {
	a := p.account
	b, err := json.Marshal([]any{
		a.ID, a.Name, a.User, a.ControlURL, a.Options, a.Settings, a.Prefs, a.ExitNode, a.SocksAddr, a.HTTPAddr,
		p.turn, p.method, p.params, p.extra, p.details, p.already, generation,
	})
	return string(b), err
}

// ErrNotEverywhere is for a change that is saved, but that not every account's
// tailscaled has for certain. Its text may be about every account.
var ErrNotEverywhere = errors.New("not confirmed everywhere")

var errBegan = &failure{Code: "unknown", Message: "The change had already begun when the user changed or ended this token. " +
	"How it ended is not shown to this token, so it is not known whether it was made."}

// act makes one change, or only says that it is so already. The order
// matters: nobody else changes the account from turn on, so what is compared
// is still true when the call begins. begin checks the token and writes the
// journal in one step. Whatever is refused before it was not done. What comes
// after it is never reported as not done without knowing that.
func (k *Keeper) act(ctx context.Context, gone <-chan struct{}, q *mcpQuery, p protocol.AgentCallParams) (any, error) {
	q.ctx = ctx
	plan, basis, err := q.plan()
	if err != nil {
		return nil, err
	}
	_, ask := allows(q.may.level, q.tool.Class)
	if plan.already {
		if err := k.still(p.Token, q.may); err != nil {
			return nil, err
		}
		return q.after(plan, false)
	}
	if ask {
		if plan.long() {
			return nil, &failure{Code: "too_long_to_ask", Message: "What the user would have to agree to is too long for a question, so nothing was done. The user can do this in TailSocks."}
		}
		err := k.ask(ctx, gone, q.may, protocol.AgentQuestion{
			Tool: q.tool.Name, Class: string(q.tool.Class), Account: plan.account.ID, AccountName: plan.account.Name, Details: plan.details,
		})
		if err != nil {
			return nil, err
		}
	}
	if !plan.measures {
		release, ok := q.host.Turn(ctx, plan.turnID())
		if !ok {
			return nil, &failure{Code: "busy", Message: "Something else is changing this account, so nothing was done. Read the state and try again."}
		}
		defer release()
	}
	q.load()
	again, now, err := q.plan()
	if err != nil {
		return nil, err
	}
	if now != basis {
		return nil, &failure{Code: "changed_meanwhile", Message: "Something about this account has changed since this call began, so nothing was done. Read the state and call this again."}
	}
	entry, err := k.begin(p.Token, q, ask, !again.measures)
	if err != nil {
		return nil, err
	}
	q.noted = true
	var cancel context.CancelFunc
	q.ctx, cancel = context.WithTimeout(ctx, changeTimeout)
	defer cancel()
	var answer json.RawMessage
	err = q.call(again.method, again.params, &answer)
	result := protocol.AgentDone
	switch {
	case err == nil:
	case again.measures || notDone(err):
		result = protocol.AgentFailed
	default:
		result = protocol.AgentUnknown
	}
	k.finish(entry, result)
	if changed := k.still(p.Token, q.may); changed != nil {
		q.account, q.leftOut = nil, nil
		return nil, errBegan
	}
	switch {
	case errors.Is(err, ErrNotEverywhere) && len(q.may.accounts) > 0:
		return nil, &failure{Code: "not_confirmed", Message: "The change is saved, but not confirmed everywhere yet. " +
			"TailSocks tries again by itself. The details can be about other accounts, so only the user can see them, in TailSocks."}
	case result == protocol.AgentUnknown:
		return nil, &failure{Code: "unknown", Message: "TailSocks answered: " + q.text.text(err.Error()) +
			" It is not known how much of the change was made. Read the state before you try again."}
	case err != nil:
		return nil, err
	case again.show != nil:
		return again.show(q, answer)
	}
	q.load()
	return q.after(again, true)
}

// notDone knows the refusals that the layer makes before it changes anything.
func notDone(err error) bool {
	var p *protocol.Error
	return errors.As(err, &p) && (p.Code == protocol.CodeBadRequest || p.Code == protocol.CodeNotFound)
}

// plan also returns the basis. It never changes anything.
func (q *mcpQuery) plan() (*mcpPlan, string, error) {
	plan, err := q.tool.plan(q)
	if err != nil {
		return nil, "", err
	}
	basis, err := plan.basis(q.host.Generation(plan.turnID()))
	return plan, basis, err
}

// after says how the account is. It may still be on its way to that.
func (q *mcpQuery) after(plan *mcpPlan, changed bool) (any, error) {
	at := slices.IndexFunc(q.accounts, func(a protocol.Account) bool { return a.ID == plan.account.ID })
	if at < 0 {
		return struct {
			Changed bool `json:"changed"`
		}{changed}, nil
	}
	a := q.accounts[at]
	q.leave("The state can take some seconds to change. Read it again to be sure.")
	return struct {
		Changed    bool        `json:"changed"` // false if it was so already
		State      string      `json:"state"`
		ExitNode   mcpExitNode `json:"exit_node"`
		KillSwitch bool        `json:"kill_switch"`
	}{changed, q.state(a), q.exitNode(a), a.Options.KillSwitch}, nil
}

// begin is the moment from which a change counts as begun. It checks the token
// again together with writing that down, so a token that was changed or ended
// before this moment never changes anything.
func (k *Keeper) begin(secret string, q *mcpQuery, asked, change bool) (entry int64, err error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	now, err := k.checkLocked(secret)
	if err != nil {
		return 0, err
	}
	ok, ask := allows(now.level, q.tool.Class)
	if now.id != q.may.id || now.rev != q.may.rev || !ok || ask && !asked {
		return 0, failures[tokenChanged]
	}
	about := ""
	if q.account != nil {
		about = q.account.ID
	}
	return k.journal.begin(k.event(now, q.tool.Name, about, protocol.AgentUnknown), change), nil
}

func (k *Keeper) finish(entry int64, result string) {
	k.mu.Lock()
	k.journal.finish(entry, result)
	k.mu.Unlock()
}
