package server

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// connectApp is a connection of an app that shows the questions of agents.
func connectApp(t *testing.T, root string) *conn {
	t.Helper()
	c := open(t, root)
	var h protocol.HelloResult
	c.must(protocol.MethodHello, protocol.HelloParams{Protocol: protocol.Version, Client: "test", Events: true, Questions: true}, &h)
	c.snap = h.Snapshot
	return c
}

// untilQuestions waits until so many questions are in the snapshot.
func (c *conn) untilQuestions(n int) []protocol.AgentQuestion {
	c.t.Helper()
	for limit := time.Now().Add(20 * time.Second); c.snap.Agents == nil || len(c.snap.Agents.Questions) != n; {
		if _, ok := c.read(limit); !ok {
			c.t.Fatalf("there are no %d questions: %+v", n, c.snap.Agents)
		}
	}
	return c.snap.Agents.Questions
}

// agentLater makes a call on its own connection, and sends the code of its
// error, or "".
func agentLater(t *testing.T, root, token, tool, args string) (c *conn, code <-chan string) {
	t.Helper()
	c = connect(t, root)
	c.sendOnly(protocol.MethodAgentCall, protocol.AgentCallParams{Token: token, Tool: tool, Arguments: json.RawMessage(args)})
	out := make(chan string, 1)
	go func() {
		defer close(out)
		for {
			m, ok := c.read(time.Now().Add(30 * time.Second))
			if !ok {
				return
			}
			if m.Event != "" {
				continue
			}
			var r protocol.AgentResult
			var a struct {
				Error struct {
					Code string `json:"code"`
				} `json:"error"`
			}
			if json.Unmarshal(m.Result, &r) == nil && json.Unmarshal([]byte(r.Text), &a) == nil {
				out <- a.Error.Code
			}
			return
		}
	}()
	return c, out
}

// The real layer, with a stopped account. Its settings change without a
// tailscaled.
func TestAgentQuestions(t *testing.T) {
	root := tempRoot(t)
	start(t, root)
	user := connect(t, root)
	a, b := user.add("Home", ""), user.add("Work", "")
	var one protocol.AgentCreated
	user.must(protocol.MethodAgentsCreate, protocol.AgentCreateParams{Name: "one", Level: protocol.AgentAsk, Allow: true}, &one)
	closed := func() bool {
		t.Helper()
		now := connect(t, root) // its first snapshot is current
		defer now.c.Close()
		return now.account(a.ID).Settings.Strict
	}
	args := `{"account":"` + a.ID + `"}`

	// A client with events that shows no questions is no app.
	if text, failed := user.agent(one.Token, "close_other_ports", args); !failed || !strings.Contains(text, "app_not_running") {
		t.Errorf("without an app: %s", text)
	}
	app := connectApp(t, root)

	// If the agent goes, its question does too, and a yes comes too late.
	agent, _ := agentLater(t, root, one.Token, "close_other_ports", args)
	q := app.untilQuestions(1)[0]
	agent.c.Close()
	app.untilQuestions(0)
	app.wantCode(protocol.CodeNotFound, protocol.MethodAgentsAnswer, protocol.AgentAnswerParams{ID: q.ID, Yes: true})

	// A change of the user in between, also one that is changed back.
	_, code := agentLater(t, root, one.Token, "close_other_ports", args)
	q = app.untilQuestions(1)[0]
	for _, on := range []bool{true, false} {
		user.must(protocol.MethodAccountSettings, protocol.SettingsParams{ID: a.ID, OpenUDP: &on}, nil)
	}
	app.must(protocol.MethodAgentsAnswer, protocol.AgentAnswerParams{ID: q.ID, Yes: true}, nil)
	if got := <-code; got != "changed_meanwhile" || closed() {
		t.Errorf("after a change of the user: %q, closed: %v", got, closed())
	}
	app.untilQuestions(0)

	// One of another account, or only a look, changes nothing about it.
	_, code = agentLater(t, root, one.Token, "close_other_ports", args)
	q = app.untilQuestions(1)[0]
	on := true
	user.must(protocol.MethodAccountSettings, protocol.SettingsParams{ID: b.ID, OpenUDP: &on}, nil)
	user.must(protocol.MethodAccountLive, protocol.AccountParams{ID: a.ID}, nil)
	app.must(protocol.MethodAgentsAnswer, protocol.AgentAnswerParams{ID: q.ID, Yes: true}, nil)
	if got := <-code; got != "" || !closed() {
		t.Errorf("after a yes: %q, closed: %v", got, closed())
	}
	app.untilQuestions(0)

	// If the app goes, nothing is done.
	_, code = agentLater(t, root, one.Token, "open_other_ports", args)
	app.untilQuestions(1)
	app.c.Close()
	if got := <-code; got != "app_not_running" || !closed() {
		t.Errorf("without the app: %q, closed: %v", got, closed())
	}
}

// The user's stop comes after an agent's change that has begun, and not in
// between. An agent does not wait in line, so it holds up nobody.
func TestAgentTurn(t *testing.T) {
	root := tempRoot(t)
	l := start(t, root)
	user := connect(t, root)
	a, b := user.add("Home", ""), user.add("Work", "")
	host := agentHost{l.s}
	release, ok := host.Turn(t.Context(), a.ID)
	if !ok {
		t.Fatal("there is no turn")
	}
	before := host.Generation(a.ID)
	stopped := make(chan struct{})
	other := connect(t, root)
	other.sendOnly(protocol.MethodAccountStop, protocol.AccountParams{ID: a.ID})
	go func() {
		defer close(stopped)
		for m, ok := other.read(time.Now().Add(20 * time.Second)); ok && m.Event != ""; {
			m, ok = other.read(time.Now().Add(20 * time.Second))
		}
	}()
	// Neither another account nor what only looks waits for it.
	user.must(protocol.MethodAccountStop, protocol.AccountParams{ID: b.ID}, nil)
	user.must(protocol.MethodAccountLive, protocol.AccountParams{ID: a.ID}, nil)
	select {
	case <-stopped:
		t.Error("the stop did not wait for the change")
	case <-time.After(50 * time.Millisecond):
	}
	release()
	select {
	case <-stopped:
	case <-time.After(20 * time.Second):
		t.Fatal("the stop never came")
	}
	if after := host.Generation(a.ID); after == before {
		t.Error("the stop has changed nothing that a question depends on")
	}

	done := l.s.turns.user(l.s, protocol.Request{Method: protocol.MethodAccountStart, Params: json.RawMessage(`{"id":"` + a.ID + `"}`)})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, ok := host.Turn(ctx, a.ID); ok {
		t.Error("an agent has the turn while the user changes the account")
	}
	done()
	if release, ok = host.Turn(ctx, a.ID); !ok {
		t.Fatal("the turn was not given back")
	}

	// The same for a change of a paired device, which waits no longer than it
	// may, and changes what a question depends on.
	if l.s.cfg.Turn == nil {
		t.Fatal("paired devices do not take the turn")
	}
	if _, ok := l.s.cfg.Turn(ctx, a.ID); ok {
		t.Error("a paired device changes the account during an agent's change")
	}
	release()
	before = host.Generation(a.ID)
	if done, ok = l.s.cfg.Turn(ctx, a.ID); !ok {
		t.Fatal("a paired device does not get the turn")
	}
	if _, ok := host.Turn(ctx, a.ID); ok {
		t.Error("an agent has the turn while a paired device changes the account")
	}
	done()
	if host.Generation(a.ID) == before {
		t.Error("the change of a paired device changes nothing that a question depends on")
	}
	if release, ok = host.Turn(ctx, a.ID); !ok {
		t.Fatal("the paired device has not given the turn back")
	}
	release()
}

// Everything that may change an account counts, also a call that is new. What
// must never wait does not.
func TestChangedAccount(t *testing.T) {
	for method, want := range map[string]string{
		protocol.MethodAccountStop: "a1", protocol.MethodAccountStart: "a1", protocol.MethodAccountSet: "a1",
		protocol.MethodAccountOptions: "a1", protocol.MethodAccountPrefs: "a1", protocol.MethodAccountSettings: "a1",
		protocol.MethodAccountUseExitNode: "a1", protocol.MethodAccountPorts: "a1", protocol.MethodAccountControl: "a1",
		protocol.MethodAccountLogout: "a1", protocol.MethodAccountRemove: "a1", protocol.MethodAccountRename: "a1",
		"account.something_new":   "a1",
		protocol.MethodManagedSet: "", protocol.MethodManagedEnd: "", protocol.MethodShutdown: "",
		protocol.MethodAccountLive: "", protocol.MethodAgentCall: "", protocol.MethodAgentsRevoke: "",
		// Asked for all the time, so each would end every question.
		protocol.MethodAccountSpeed: "", protocol.MethodAccountHistory: "", protocol.MethodAccountTraffic: "",
	} {
		if got := changedAccount(protocol.Request{Method: method, Params: json.RawMessage(`{"id":"a1"}`)}); got != want {
			t.Errorf("%s: %q, want %q", method, got, want)
		}
	}
	for method, params := range map[string]string{
		protocol.MethodBackupRestore:     `{"target":"a1"}`,
		protocol.MethodAccountServeApply: `{"change":{"id":"a1"}}`,
		protocol.MethodDriveShareApply:   `{"change":{"id":"a1"}}`,
	} {
		if got := changedAccount(protocol.Request{Method: method, Params: json.RawMessage(params)}); got != "a1" {
			t.Errorf("%s: %q", method, got)
		}
	}
	for method, want := range map[string]string{
		protocol.MethodTailcatStop: tailcatTurn, protocol.MethodTailcatStart: tailcatTurn,
		protocol.MethodTailcatSave: tailcatTurn, "tailcat.something_new": tailcatTurn,
		protocol.MethodTailcatGet: "", protocol.MethodTailcatAsk: "", protocol.MethodTailcatLog: "",
	} {
		if got := turnTarget(&Server{}, protocol.Request{Method: method}); got != want {
			t.Errorf("%s: %q, want %q", method, got, want)
		}
	}
	for method := range looksOnly {
		if handlers[method] == nil {
			t.Errorf("there is no call %s", method)
		}
	}
}
