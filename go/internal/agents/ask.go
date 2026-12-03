package agents

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const (
	// questionTime is also long enough for somebody who only sees the
	// notification. Many clients wait for less: then the question ends too.
	questionTime = 2 * time.Minute
	// maxRefusals in a row by the user of one token's questions pause new
	// questions for that token for refusalPause.
	maxRefusals  = 3
	refusalPause = 2 * time.Minute
	// An agent cannot flood the user: it waits for the answer to its question
	// before it can ask another one.
	maxQuestions = 3 // of all agents
)

type refusalState struct {
	count int
	until time.Time
}

// question ends with whatever comes first, see Keeper.settle.
type question struct {
	view  protocol.AgentQuestion
	token string
	rev   int64
	end   chan ending // with room for one
}

type ending string

const (
	answeredYes  ending = "yes"
	answeredNo   ending = "no"
	noAnswer     ending = "no_answer"
	noApp        ending = "no_app"
	agentLeft    ending = "agent_left"
	layerEnds    ending = "layer_ends"
	tokenChanged ending = "token_changed"
)

// failures are the endings that are no yes. After each nothing was done.
var failures = map[ending]*failure{
	answeredNo: {Code: "user_refused", Message: "The user said no, so nothing was done. Do not ask for the same again, unless the user wants it."},
	noAnswer:   {Code: "no_answer", Message: "The user did not answer in time, so nothing was done."},
	noApp: {Code: "app_not_running", Message: "This needs the user's yes in the TailSocks app, but the app does not run, so nothing was done. " +
		"This server never starts it. Ask the user to open it."},
	agentLeft:    {Code: "cancelled", Message: "The call was cancelled before the user had answered, so nothing was done."},
	layerEnds:    {Code: "layer_ends", Message: "The background program of TailSocks ended before the user had answered, so nothing was done."},
	tokenChanged: {Code: "token_changed", Message: "The user has changed this token or it has ended, so nothing was done. Call this again."},
}

// settle ends a question that still waits. Only the first caller decides how,
// and everything that can end one comes here.
func (k *Keeper) settle(id string, how ending) (found bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	found = k.settleLocked(func(q *question) bool { return q.view.ID == id }, how)
	k.publish()
	return found
}

func (k *Keeper) settleLocked(which func(q *question) bool, how ending) (found bool) {
	k.questions = slices.DeleteFunc(k.questions, func(q *question) bool {
		if !which(q) {
			return false
		}
		q.end <- how
		k.recordAnswerLocked(q.token, how)
		found = true
		return true
	})
	return found
}

func (k *Keeper) recordAnswerLocked(tokenID string, how ending) {
	switch how {
	case answeredYes:
		delete(k.refusals, tokenID)
	case answeredNo:
		if k.refusals == nil {
			k.refusals = map[string]refusalState{}
		}
		r := k.refusals[tokenID]
		r.count++
		if r.count >= maxRefusals {
			r.count = 0
			r.until = k.now().Add(refusalPause)
		}
		k.refusals[tokenID] = r
	}
}

// dropQuestions ends those whose token is not what it was. It needs mu.
func (k *Keeper) dropQuestions() {
	k.settleLocked(func(q *question) bool {
		return k.problem != nil || !slices.ContainsFunc(k.tokens, func(t token) bool {
			return t.ID == q.token && t.Rev == q.rev && !t.Ended
		})
	}, tokenChanged)
}

// Answer is the user's, for one question. It counts once.
func (k *Keeper) Answer(p protocol.AgentAnswerParams) error {
	how := answeredNo
	if p.Yes {
		how = answeredYes
	}
	found := k.settle(p.ID, how)
	k.changed()
	if !found {
		return &protocol.Error{Code: protocol.CodeNotFound, Message: "this question has already ended, so nothing was done because of the answer"}
	}
	return nil
}

// AppCame is for each connection of an app that shows the questions, and
// AppGone is for its end.
func (k *Keeper) AppCame() {
	k.mu.Lock()
	k.apps++
	k.mu.Unlock()
}

func (k *Keeper) AppGone() {
	k.mu.Lock()
	k.apps--
	if k.apps == 0 {
		k.settleLocked(func(*question) bool { return true }, noApp)
		k.publish()
	}
	k.mu.Unlock()
}

// ask waits for the user's yes to exactly this. gone is closed when the agent
// does not wait any more.
func (k *Keeper) ask(ctx context.Context, gone <-chan struct{}, may access, view protocol.AgentQuestion) error {
	q := &question{view: view, token: may.id, rev: may.rev, end: make(chan ending, 1)}
	q.view.ID, q.view.Agent, q.view.Until = newID(), may.name, k.now().Add(questionTime).Unix()
	k.mu.Lock()
	var refused error
	if r, ok := k.refusals[may.id]; ok && !r.until.IsZero() {
		if k.now().Before(r.until) {
			refused = &failure{
				Code: "too_many_refusals",
				Message: fmt.Sprintf("The user said no to %d questions in a row, so this token gets no new questions until %s. Nothing was done.",
					maxRefusals, r.until.UTC().Format(time.RFC3339)),
			}
		} else {
			delete(k.refusals, may.id)
		}
	}
	switch {
	case refused != nil:
	case k.apps == 0:
		refused = failures[noApp]
	case slices.ContainsFunc(k.questions, func(o *question) bool { return o.token == may.id }):
		refused = &failure{Code: "too_many_questions", Message: "The user has not answered your last question yet, so nothing was done. Wait for that answer first."}
	case len(k.questions) >= maxQuestions:
		refused = &failure{Code: "too_many_questions", Message: "Too many questions of agents already wait for the user, so nothing was done. Try again later."}
	default:
		k.questions = append(k.questions, q)
		k.dropQuestions() // the token may have changed since the check
		k.publish()
	}
	k.mu.Unlock()
	if refused != nil {
		return refused
	}
	k.changed()
	defer k.changed()
	timer := time.NewTimer(questionTime)
	defer timer.Stop()
	how := noAnswer
	select {
	case how = <-q.end:
		q.end <- how // for below
	case <-timer.C:
	case <-gone:
		how = agentLeft
	case <-ctx.Done():
		how = layerEnds
	}
	k.settle(q.view.ID, how) // if something else was first, that counts
	if how = <-q.end; how != answeredYes {
		return failures[how]
	}
	return nil
}
