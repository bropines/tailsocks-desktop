package server

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/backup"
	layerclient "github.com/bropines/tailsocks-desktop/go/internal/client"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/supervisor"
)

// agent calls a tool like "tailsocks mcp", and returns the text and whether it
// is an error.
func (c *conn) agent(token, tool, args string) (string, bool) {
	c.t.Helper()
	var r protocol.AgentResult
	c.must(protocol.MethodAgentCall, protocol.AgentCallParams{Token: token, Tool: tool, Arguments: json.RawMessage(args)}, &r)
	return r.Text, r.Error
}

// The "tailsocks mcp" from before the tokens can still run. It reads nothing,
// and shutdown still needs no hello.
func TestAgentsOldMCP(t *testing.T) {
	root := tempRoot(t)
	l := start(t, root)
	connect(t, root).add("Home", "")
	// As the old one connected.
	if c, err := layerclient.Connect(t.Context(), layerclient.Options{Root: root, Name: "mcp", NoEvents: true}); err == nil || !strings.Contains(err.Error(), "create a token") {
		if err == nil {
			c.Close()
		}
		t.Errorf("the old one: %v", err)
	}
	raw := open(t, root)
	raw.wantCode(protocol.CodeAgentToken, protocol.MethodHello, protocol.HelloParams{Protocol: protocol.Version, Client: "mcp", Brief: true})
	if strings.Contains(raw.raw.String(), "Home") {
		t.Errorf("it has read: %s", raw.raw.String())
	}
	for _, name := range []string{protocol.ClientMCP, "cli"} {
		c, err := layerclient.Connect(t.Context(), layerclient.Options{Root: root, Name: name, NoEvents: true})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		c.Close()
	}
	open(t, root).must(protocol.MethodShutdown, protocol.ShutdownParams{}, nil)
	l.wait(t)
}

// Without a yes, turning on the kill switch must neither keep what a paired
// device has not confirmed, nor start an account that has failed. The user's
// own call does both.
func TestAgentsKillSwitch(t *testing.T) {
	root := tempRoot(t)
	l := start(t, root)
	c := connect(t, root)
	changed, failed, free := c.add("Changed", ""), c.add("Failed", ""), c.add("Free", "")
	var one protocol.AgentCreated
	c.must(protocol.MethodAgentsCreate, protocol.AgentCreateParams{Name: "one", Level: protocol.AgentNormal, Allow: true}, &one)
	l.close(t)
	const record = `{"version":1,"id":"g1","key":"exit_node","right":"exit_node.set","old":{"node":"nA"},"new":{"node":"nB"},` +
		`"profile":"p1","killSwitch":1,"nodeId":"nPHONE","class":"owner","tokenSha256":"x"}`
	process := filepath.Join(l.s.cfg.Dir(failed.ID), "process.json")
	for path, text := range map[string]string{filepath.Join(l.s.cfg.Dir(changed.ID), "managed-change.json"): record, process: "{"} {
		if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, []byte(text), 0o600)); err != nil {
			t.Fatal(err)
		}
	}
	defer os.Remove(process)
	l = start(t, root)
	c = connect(t, root)
	c.must(protocol.MethodAccountStart, protocol.AccountParams{ID: failed.ID}, nil)
	// It is already shown as failed before the start, for another reason.
	c.until("its start has failed", failed.ID, func(a protocol.Account) bool {
		return a.Process == protocol.ProcessFailed && strings.Contains(a.Problem, "process.json") && !strings.Contains(a.Problem, "could not stop")
	})
	starts := func() int { return strings.Count(l.log.String(), "process.json") }
	before := starts()
	on := func(a protocol.Account, why string) {
		t.Helper()
		text, refused := c.agent(one.Token, "turn_on_kill_switch", `{"account":"`+a.ID+`"}`)
		if refused != (why != "") || !strings.Contains(text, why) {
			t.Errorf("%s: %s", a.Name, text)
		}
		now := connect(t, root)
		defer now.c.Close()
		if v := now.account(a.ID); v.Options.KillSwitch != (why == "") {
			t.Errorf("%s: the kill switch is on: %v", a.Name, v.Options.KillSwitch)
		}
	}
	on(free, "")
	on(changed, "paired device")
	on(failed, "has failed")
	now := connect(t, root)
	if v := now.account(changed.ID); v.Managed == nil || v.Managed.Change == nil {
		t.Errorf("the change is kept: %+v", v.Managed)
	}
	if n := starts(); n != before {
		t.Errorf("the failed account was started again: %d, was %d", n, before)
	}
	// The journal says that nothing was changed.
	var page protocol.AgentsPage
	c.must(protocol.MethodAgentsPage, nil, &page)
	if len(page.Events) != 3 || page.Events[0].Result != protocol.AgentFailed || page.Events[1].Result != protocol.AgentFailed {
		t.Errorf("the journal: %+v", page.Events)
	}

	yes := true
	c.must(protocol.MethodAccountOptions, protocol.OptionsParams{ID: changed.ID, KillSwitch: &yes}, nil)
	c.until("the control: the user's call ends the undo", changed.ID, func(a protocol.Account) bool { return a.Managed.Change == nil })
}

// What an error says about another account does not reach a token that is not
// for it.
func TestAgentsNotEverywhere(t *testing.T) {
	root := tempRoot(t)
	l := start(t, root)
	c := connect(t, root)
	a, b := c.add("Home", ""), c.add("Work", "")
	var one, all protocol.AgentCreated
	c.must(protocol.MethodAgentsCreate, protocol.AgentCreateParams{Name: "one", Level: protocol.AgentNormal, Accounts: []string{a.ID}, Allow: true}, &one)
	c.must(protocol.MethodAgentsCreate, protocol.AgentCreateParams{Name: "all", Level: protocol.AgentFull, Allow: true}, &all)
	// The policy of the other account cannot be written.
	policy := filepath.Join(l.s.cfg.Dir(b.ID), "tailnet-reach")
	if err := errors.Join(os.RemoveAll(policy), os.MkdirAll(filepath.Join(policy, "x"), 0o700)); err != nil {
		t.Fatal(err)
	}
	args := `{"account":"` + a.ID + `"}`
	if text, failed := c.agent(one.Token, "close_other_ports", args); !failed || !strings.Contains(text, "not_confirmed") || strings.Contains(text, b.ID) {
		t.Errorf("one account: %s", text)
	}
	if text, failed := c.agent(all.Token, "open_other_ports", args); !failed || !strings.Contains(text, b.ID) {
		t.Errorf("the control, all accounts: %s", text)
	}
}

// The real layer, whose accounts never start.
func TestAgents(t *testing.T) {
	root := tempRoot(t)
	l := start(t, root)
	c := connect(t, root)
	a, b := c.add("Home", ""), c.add("Work", "")
	if c.snap.Agents == nil || c.snap.Agents.Tokens != 0 {
		t.Errorf("the snapshot says %+v", c.snap.Agents)
	}
	if text, failed := c.agent("", "list_accounts", `{}`); !failed || strings.Contains(text, "Home") {
		t.Errorf("without a token: %s", text)
	}
	c.wantCode(protocol.CodeAgentToken, protocol.MethodAgentTools, protocol.AgentParams{})

	var one protocol.AgentCreated
	c.must(protocol.MethodAgentsCreate, protocol.AgentCreateParams{Name: "one", Level: protocol.AgentRead, Accounts: []string{a.ID}}, &one)
	text, failed := c.agent(one.Token, "list_accounts", `{}`)
	if failed || !strings.Contains(text, a.ID) || strings.Contains(text, b.ID) {
		t.Errorf("the account of the token: %s", text)
	}
	if text, failed := c.agent(one.Token, "get_live_state", `{"account":"Home"}`); failed || !strings.Contains(text, `"user_wants_it_to_run":false`) {
		t.Errorf("a tool that asks the layer: %s", text)
	}
	if text, failed := c.agent(one.Token, "read_logs", `{"account":"Work"}`); !failed || !strings.Contains(text, "unknown_account") {
		t.Errorf("another account: %s", text)
	}
	c.wantCode(protocol.CodeNotFound, protocol.MethodAgentsCreate, protocol.AgentCreateParams{Name: "two", Level: protocol.AgentRead, Accounts: []string{"none"}})

	// A backup has none of it, and restoring one brings nothing back.
	var file protocol.BackupFile
	c.must(protocol.MethodBackupCreate, protocol.BackupCreateParams{Password: backupPassword, App: map[string]json.RawMessage{}}, &file)
	inside, err := backup.Open(file.Data, backupPassword, supervisor.CheckProxyAuth)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := json.Marshal(inside); err != nil || strings.Contains(string(b), protocol.AgentTokenPrefix) || strings.Contains(string(b), one.ID) {
		t.Errorf("the backup has something of a token: %v", err)
	}
	c.must(protocol.MethodAgentsRevoke, protocol.AgentRevokeParams{ID: one.ID}, nil)
	var contents protocol.BackupContents
	c.must(protocol.MethodBackupInspect, protocol.BackupInspectParams{Data: file.Data, Password: backupPassword, Targets: []string{"", ""}}, &contents)
	var keep []string // each one needs an answer
	for _, change := range contents.Accounts[0].Changes {
		if change.Weaker {
			keep = append(keep, change.Key)
		}
	}
	c.must(protocol.MethodBackupRestore, protocol.BackupRestoreParams{
		Data: file.Data, Password: backupPassword, Hash: contents.Hash, Plan: contents.Accounts[0].Plan, Keep: keep,
	}, nil)
	var page protocol.AgentsPage
	c.must(protocol.MethodAgentsPage, nil, &page)
	if len(page.Tokens) != 0 || page.Agents.Tokens != 0 || len(page.Events) == 0 {
		t.Errorf("after the restore: %+v", page)
	}
	refused := func(when string) {
		t.Helper()
		if text, failed := c.agent(one.Token, "list_accounts", `{}`); !failed || !strings.Contains(text, protocol.CodeAgentToken) {
			t.Errorf("%s: %s", when, text)
		}
	}
	refused("after the restore")

	// The token was only in the answer to the one who created it.
	secret := strings.TrimPrefix(one.Token, protocol.AgentTokenPrefix)
	if n := strings.Count(c.raw.String(), secret); n != 1 {
		t.Errorf("the layer has sent the token %d times", n)
	}
	if strings.Contains(l.log.String(), secret) {
		t.Errorf("the token is in the log:\n%s", l.log)
	}
	l.close(t)
	seen := 0
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		b, err := os.ReadFile(path)
		if strings.Contains(string(b), secret) {
			t.Errorf("the token is in %s", path)
		}
		seen++
		return err
	})
	if err != nil || seen < 3 {
		t.Errorf("%d files: %v", seen, err)
	}

	start(t, root)
	c = connect(t, root)
	refused("after a restart")
}

// Through the real server: send_file refuses another account's token, and 3
// refusals in a row pause a token's questions.
func TestAgentsSendFileAndRefusalPause(t *testing.T) {
	root := tempRoot(t)
	start(t, root)
	user := connect(t, root)
	a, b := user.add("Home", ""), user.add("Work", "")
	var limited, asker protocol.AgentCreated
	user.must(protocol.MethodAgentsCreate, protocol.AgentCreateParams{Name: "limited", Level: protocol.AgentFull, Accounts: []string{a.ID}, Allow: true}, &limited)
	user.must(protocol.MethodAgentsCreate, protocol.AgentCreateParams{Name: "asker", Level: protocol.AgentAsk, Allow: true}, &asker)

	f := filepath.Join(t.TempDir(), "file.txt")
	if err := os.WriteFile(f, []byte("hi"), 0o600); err != nil {
		t.Fatal(err)
	}
	if text, failed := user.agent(limited.Token, "send_file", `{"account":"`+b.ID+`","device":"n1","path":`+strconvQuote(f)+`}`); !failed || !strings.Contains(text, "unknown_account") || strings.Contains(text, b.ID) {
		t.Errorf("other account: %s", text)
	}
	if text, failed := user.agent(limited.Token, "send_file", `{"account":"`+a.ID+`","device":"n1","path":`+strconvQuote(f)+`}`); !failed || !strings.Contains(text, "account_stopped") {
		t.Errorf("stopped account: %s", text)
	}

	app := connectApp(t, root)
	args := `{"account":"` + a.ID + `"}`
	for range 3 {
		_, code := agentLater(t, root, asker.Token, "close_other_ports", args)
		q := app.untilQuestions(1)[0]
		app.must(protocol.MethodAgentsAnswer, protocol.AgentAnswerParams{ID: q.ID, Yes: false}, nil)
		if got := <-code; got != "user_refused" {
			t.Fatalf("refusal: %q", got)
		}
		app.untilQuestions(0)
	}
	if text, failed := user.agent(asker.Token, "close_other_ports", args); !failed || !strings.Contains(text, "too_many_refusals") || len(app.snap.Agents.Questions) != 0 {
		t.Errorf("after 3 refusals: %s", text)
	}
}

func strconvQuote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
