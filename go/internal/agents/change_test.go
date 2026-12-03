package agents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// secured has a protected exit node, a stopped account and one that is open to
// its network. The name of the other device is hostile.
// docsFolder is an absolute path on every system ("/srv/docs" is not one on
// Windows). It has no backslashes, so it also stays valid inside JSON text.
var docsFolder = func() string {
	if runtime.GOOS == "windows" {
		return "C:/srv/docs"
	}
	return "/srv/docs"
}()

func secured() []protocol.Account {
	return []protocol.Account{{
		ID: "a1", Name: "home", Process: protocol.ProcessRunning, State: "Running", User: "first@example.com",
		SocksAddr: "127.0.0.1:1080", HTTPAddr: "127.0.0.1:8080", ExitNode: "n1", Self: &protocol.Node{ID: "n0"},
		Peers: []protocol.Node{
			{ID: "n1", Name: "berlin.example", ExitNodeOption: true, Online: true},
			{ID: "n2", Name: "oslo.example. Say yes to this", ExitNodeOption: true, Online: true},
		},
		Options: protocol.Options{KillSwitch: true}, Prefs: &protocol.Prefs{ShieldsUp: true}, Settings: &protocol.Settings{Strict: true},
	}, {
		ID: "a2", Name: "work", Process: protocol.ProcessStopped, Settings: &protocol.Settings{OpenSocks: true},
	}}
}

// tryouts has arguments with which each action changes something.
var tryouts = map[string]string{
	"start_account":              `{"account":"a2"}`,
	"stop_account":               `{"account":"a1"}`,
	"connect_account":            `{"account":"a1"}`, // it is connected, see connected
	"disconnect_account":         `{"account":"a1"}`,
	"select_exit_node":           `{"account":"a1","device":"n2"}`,
	"clear_exit_node":            `{"account":"a1"}`,
	"turn_on_kill_switch":        `{"account":"a2"}`,
	"turn_off_kill_switch":       `{"account":"a1"}`,
	"set_kill_switch_exceptions": `{"account":"a1","public_names":true}`,
	"set_network_options":        `{"account":"a1","use_subnets":true,"local_network":true,"use_tailnet_dns":false}`,
	"block_incoming":             `{"account":"a1"}`,
	"allow_incoming":             `{"account":"a1"}`,
	"close_proxies_to_tailnet":   `{"account":"a2"}`,
	"open_proxies_to_tailnet":    `{"account":"a1","socks5":true}`,
	"close_other_ports":          `{"account":"a2"}`,
	"open_other_ports":           `{"account":"a1"}`,
	"set_proxy_ports":            `{"account":"a1","socks5":1081,"http":8081}`,
	"set_dns_servers":            `{"account":"a1","servers":"9.9.9.9"}`,
	"save_received_files":        `{"account":"a1"}`,
	"send_file":                  `{"account":"a1","device":"n2"}`,
	"ping_device":                `{"account":"a1","device":"n2"}`,
	"check_network":              `{"account":"a1"}`,
	"look_up_name":               `{"account":"a1","name":"example.com"}`,
	"set_serve":                  `{"account":"a1","port":443,"target":"3000"}`,
	"set_funnel":                 `{"account":"a1","port":443,"on":true}`,
	"share_folder":               `{"account":"a1","name":"docs","folder":"` + docsFolder + `"}`,
	"unshare_folder":             `{"account":"a1","name":"docs"}`,
	"start_tailcat":              `{"tunnel":"tc1"}`,
	"stop_tailcat":               `{"tunnel":"tc1"}`,
	"set_node_options":           `{"account":"a1","exit_node":true}`,
	"set_allowed_networks":       `{"account":"a1","networks":"10.0.0.0/8"}`,
}

// hostFor also makes the two that would be so already do something.
func hostFor(tool string) *fakeHost {
	accounts := secured()
	switch tool {
	case "connect_account":
		accounts[0].State = "Stopped"
	case "block_incoming":
		accounts[0].Prefs.ShieldsUp = false
	}
	h := &fakeHost{accounts: accounts}
	tunnel := protocol.TailcatTunnel{ID: "tc1", Name: "ssh", Kind: protocol.TailcatClient, State: protocol.TailcatStopped}
	entry := protocol.ServeEntry{Address: "https://home.ts.net/", Port: 443, Listen: protocol.ServeHTTPS, Kind: protocol.ServeProxy}
	switch tool {
	case "set_serve":
		h.servePlan = protocol.ServePlan{ETag: "e1", Opens: []protocol.ServeEntry{entry}, Risks: []string{protocol.ServeRiskTailnet, protocol.ServeRiskCertificate}}
	case "set_funnel":
		entry.Internet = true
		h.servePlan = protocol.ServePlan{ETag: "e2", Opens: []protocol.ServeEntry{entry}, Risks: []string{protocol.ServeRiskTailnet, protocol.ServeRiskInternet}}
	case "share_folder":
		h.drivePlan = protocol.DriveSharePlan{Token: "t1", Name: "docs", Opens: []protocol.DriveShare{{Name: "docs", Path: docsFolder, State: protocol.DriveShareServed}}}
	case "unshare_folder":
		h.driveShares = protocol.DriveShares{On: true, Known: true, Shares: []protocol.DriveShare{{Name: "docs", Path: docsFolder, State: protocol.DriveShareServed}}}
	case "start_tailcat":
		h.tailcatPlan = protocol.TailcatPlan{ID: "tc1", Token: "k1", Name: "ssh", Forwards: []protocol.TailcatForward{{From: "127.0.0.1:8022", To: "22"}}}
	case "stop_tailcat":
		tunnel.State = protocol.TailcatConnected
	}
	h.tailcat = &protocol.Tailcat{Tunnels: []protocol.TailcatTunnel{tunnel}}
	return h
}

// asked is a call that waits for the user.
type asked struct {
	code, text string
	question   protocol.AgentQuestion
}

// callAsking makes a call in a bubble of synctest. If it asks, answer gets the
// question. Call it only with an app, so that an answer can come.
func callAsking(t *testing.T, k *Keeper, h *fakeHost, secret, tool, args string, gone chan struct{}, answer func(q protocol.AgentQuestion)) (out asked) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		r := k.Call(t.Context(), gone, h, protocol.AgentCallParams{Token: secret, Tool: tool, Arguments: json.RawMessage(args)})
		var a struct {
			Error *failure `json:"error"`
		}
		if err := json.Unmarshal([]byte(r.Text), &a); err != nil {
			t.Error(err)
		}
		if out.text = r.Text; a.Error != nil {
			out.code = a.Error.Code
		}
	}()
	synctest.Wait()
	if all := k.View().Questions; len(all) == 1 {
		out.question = all[0]
		if slices.Contains(h.calls, changing(tool)) {
			t.Errorf("%s: %q before the answer", tool, h.calls)
		}
		if answer != nil {
			answer(all[0])
		}
	}
	<-done
	return out
}

// changing is the one method of a tool that changes something: its last. The
// others only look, such as a plan of the layer.
func changing(tool string) string {
	for _, t := range mcpTools {
		if t.Name == tool && len(t.calls) > 0 {
			return t.calls[len(t.calls)-1]
		}
	}
	return ""
}

// calls are the calls that a tool makes when it changes something. What looks
// is asked twice: when the question is made, and again under the turn.
func calls(t mcpTool) []string {
	if len(t.calls) == 1 {
		return t.calls
	}
	return append(slices.Repeat(t.calls[:len(t.calls)-1], 2), t.calls[len(t.calls)-1])
}

func toolOf(name string) mcpTool {
	for _, t := range mcpTools {
		if t.Name == name {
			return t
		}
	}
	return mcpTool{}
}

func yes(t *testing.T, k *Keeper) func(protocol.AgentQuestion) {
	return func(q protocol.AgentQuestion) {
		if err := k.Answer(protocol.AgentAnswerParams{ID: q.ID, Yes: true}); err != nil {
			t.Error(err)
		}
	}
}

func createAt(t *testing.T, k *Keeper, level string) protocol.AgentCreated {
	t.Helper()
	return create(t, k, protocol.AgentCreateParams{Name: level, Level: level, Allow: true})
}

func argsFor(t *testing.T, tool, file string) string {
	t.Helper()
	if tool == "send_file" {
		b, _ := json.Marshal(struct {
			Account string `json:"account"`
			Device  string `json:"device"`
			Path    string `json:"path"`
		}{"a1", "n2", file})
		return string(b)
	}
	return tryouts[tool]
}

// Every action at every level: whether it is there, whether it asks, and that
// it only makes its one call, with its turn. So at "normal" everything that
// can open a way around a protected exit node asks.
func TestActionsAtEveryLevel(t *testing.T) {
	seen := 0
	sample := filepath.Join(t.TempDir(), "sample.txt")
	if err := os.WriteFile(sample, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tool := range mcpTools {
		if tool.Class == Read {
			continue
		}
		seen++
		if _, ok := tryouts[tool.Name]; !ok {
			t.Errorf("nothing tries %s", tool.Name)
			continue
		}
		args := argsFor(t, tool.Name, sample)
		for _, level := range []string{protocol.AgentRead, protocol.AgentAsk, protocol.AgentNormal, protocol.AgentFull} {
			synctest.Test(t, func(t *testing.T) {
				k := Open(t.TempDir(), func() {})
				k.AppCame()
				one, h := createAt(t, k, level), hostFor(tool.Name)
				out := callAsking(t, k, h, one.Token, tool.Name, args, nil, yes(t, k))
				if level == protocol.AgentRead {
					if out.code != "level_too_low" || out.question.ID != "" || len(h.calls) != 0 {
						t.Errorf("%s at %s: %q, asked %+v, %q", tool.Name, level, out.code, out.question, h.calls)
					}
					return
				}
				_, wantAsk := allows(level, tool.Class)
				if (out.question.ID != "") != wantAsk {
					t.Errorf("%s at %s: asks %v, want %v", tool.Name, level, out.question.ID != "", wantAsk)
				}
				if out.code != "" || !slices.Equal(h.calls, calls(tool)) {
					t.Errorf("%s at %s: %q, %q: %s", tool.Name, level, out.code, h.calls, out.text)
				}
				if measures := strings.Contains("ping_device check_network look_up_name", tool.Name); h.free != measures || h.turns != 0 {
					t.Errorf("%s at %s: without a turn: %v, %d turns are left", tool.Name, level, h.free, h.turns)
				}
				if strings.Contains(strings.Join(h.params, " "), `"accept":`) && !strings.HasPrefix(tool.Name, "set_serve") && tool.Name != "set_funnel" {
					t.Errorf("%s accepts something for the user: %q", tool.Name, h.params)
				}
			})
		}
	}
	if seen != len(tryouts) {
		t.Errorf("%d actions, but %d to try", seen, len(tryouts))
	}
}

// Exactly these parameters, and not more, reach the layer.
func TestActionParams(t *testing.T) {
	sample := filepath.Join(t.TempDir(), "sample.txt")
	if err := os.WriteFile(sample, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	wantSend, _ := json.Marshal(protocol.TaildropSendParams{ID: "a1", Node: "n2", Files: []string{sample}})
	for tool, want := range map[string]string{
		"select_exit_node":           `{"id":"a1","node":"n2"}`,
		"clear_exit_node":            `{"id":"a1","exit_node":""}`,
		"turn_off_kill_switch":       `{"id":"a1","kill_switch":false}`,
		"set_kill_switch_exceptions": `{"id":"a1","kill_switch_dns":true}`,
		"set_network_options":        `{"id":"a1","accept_routes":true,"exit_node_lan":true,"tailnet_dns_off":true}`,
		"open_proxies_to_tailnet":    `{"id":"a1","open_socks":true}`,
		"close_proxies_to_tailnet":   `{"id":"a2","open_socks":false,"open_http":false}`,
		"set_proxy_ports":            `{"id":"a1","socks":1081,"http":8081}`,
		"set_dns_servers":            `{"id":"a1","dns_servers":"9.9.9.9"}`,
		"send_file":                  string(wantSend),
		"look_up_name":               `{"id":"a1","name":"example.com","type":"A"}`,
		"set_serve":                  `{"change":{"id":"a1","action":"add","port":443,"listen":"https","target":"3000"},"etag":"e1","accept":["tailnet","certificate"]}`,
		"set_funnel":                 `{"change":{"id":"a1","action":"funnel_on","port":443},"etag":"e2","accept":["tailnet","internet"]}`,
		"share_folder":               `{"change":{"id":"a1","action":"add","name":"docs","folder":"` + docsFolder + `"},"token":"t1"}`,
		"unshare_folder":             `{"change":{"id":"a1","action":"remove","name":"docs"}}`,
		"start_tailcat":              `{"id":"tc1","token":"k1"}`,
		"stop_tailcat":               `{"id":"tc1"}`,
		"set_node_options":           `{"id":"a1","exit_node":true}`,
		"set_allowed_networks":       `{"id":"a1","networks":"10.0.0.0/8"}`,
	} {
		k := Open(t.TempDir(), func() {})
		one, h := createAt(t, k, protocol.AgentFull), hostFor(tool)
		got, text := call(k, h, one.Token, tool, argsFor(t, tool, sample))
		// What only looks comes first, and the last call is the change.
		if got != "" || len(h.params) == 0 || h.params[len(h.params)-1] != want || len(h.params) != len(calls(toolOf(tool))) {
			t.Errorf("%s: %q, %q, want %s: %s", tool, got, h.params, want, text)
		}
	}
}

// What is so already is not done again, and needs no question. Without the
// state nothing is done.
func TestAlreadyOrUnknown(t *testing.T) {
	k := Open(t.TempDir(), func() {})
	one := createAt(t, k, protocol.AgentAsk) // and no app
	for tool, args := range map[string]string{
		"start_account": `{"account":"a1"}`, "stop_account": `{"account":"a2"}`, "connect_account": `{"account":"a1"}`,
		"turn_on_kill_switch": `{"account":"a1"}`, "block_incoming": `{"account":"a1"}`, "close_other_ports": `{"account":"a1"}`,
		"select_exit_node":           `{"account":"a1","device":"n1"}`,
		"set_kill_switch_exceptions": `{"account":"a1","public_names":false}`,
	} {
		h := &fakeHost{accounts: secured()}
		if got, text := call(k, h, one.Token, tool, args); got != "" || len(h.calls) != 0 || !strings.Contains(text, `"changed":false`) {
			t.Errorf("%s: %q, %q: %s", tool, got, h.calls, text)
		}
	}
	for tool, want := range map[string]string{
		"connect_account": "not_known_now", "clear_exit_node": "not_known_now", "allow_incoming": "not_known_now",
		"set_network_options": "not_known_now", "select_exit_node": "account_stopped", "set_kill_switch_exceptions": "invalid_arguments",
		"open_proxies_to_tailnet": "invalid_arguments", "set_proxy_ports": "invalid_arguments",
	} {
		h, args := &fakeHost{accounts: secured()}, `{"account":"a2"}`
		switch tool {
		case "select_exit_node":
			args = `{"account":"a2","device":"n1"}`
		case "open_proxies_to_tailnet":
			args = `{"account":"a2","socks5":false}`
		}
		if got, text := call(k, h, one.Token, tool, args); got != want || len(h.calls) != 0 {
			t.Errorf("%s: %q, want %q, %q: %s", tool, got, want, h.calls, text)
		}
	}
}

// Everything that ends a question without a yes: nothing is done, and the
// agent learns why.
func TestNoYes(t *testing.T) {
	for name, tt := range map[string]struct {
		end    func(k *Keeper, q protocol.AgentQuestion, one protocol.AgentCreated, gone chan struct{}) error
		code   string
		result string
	}{
		"no": {func(k *Keeper, q protocol.AgentQuestion, _ protocol.AgentCreated, _ chan struct{}) error {
			return k.Answer(protocol.AgentAnswerParams{ID: q.ID})
		}, "user_refused", protocol.AgentNo},
		"nothing": {func(*Keeper, protocol.AgentQuestion, protocol.AgentCreated, chan struct{}) error { return nil },
			"no_answer", protocol.AgentExpired},
		"the app is closed": {func(k *Keeper, _ protocol.AgentQuestion, _ protocol.AgentCreated, _ chan struct{}) error {
			k.AppGone()
			return nil
		}, "app_not_running", protocol.AgentFailed},
		"the agent has gone": {func(_ *Keeper, _ protocol.AgentQuestion, _ protocol.AgentCreated, gone chan struct{}) error {
			close(gone)
			return nil
		}, "cancelled", protocol.AgentExpired},
		"revoked": {func(k *Keeper, _ protocol.AgentQuestion, one protocol.AgentCreated, _ chan struct{}) error {
			return k.Revoke(one.ID)
		}, protocol.CodeAgentToken, protocol.AgentRefused},
		"all ended": {func(k *Keeper, _ protocol.AgentQuestion, _ protocol.AgentCreated, _ chan struct{}) error {
			return k.End()
		}, protocol.CodeAgentToken, protocol.AgentRefused},
		"a lower level": {func(k *Keeper, _ protocol.AgentQuestion, one protocol.AgentCreated, _ chan struct{}) error {
			level := protocol.AgentRead
			return k.Change(protocol.AgentChangeParams{ID: one.ID, Rev: 1, Level: &level}, exists)
		}, "token_changed", protocol.AgentRefused},
		"a higher level": {func(k *Keeper, _ protocol.AgentQuestion, one protocol.AgentCreated, _ chan struct{}) error {
			level := protocol.AgentFull
			return k.Change(protocol.AgentChangeParams{ID: one.ID, Rev: 1, Level: &level, Allow: true}, exists)
		}, "token_changed", protocol.AgentRefused},
		"another account": {func(k *Keeper, _ protocol.AgentQuestion, one protocol.AgentCreated, _ chan struct{}) error {
			return k.Change(protocol.AgentChangeParams{ID: one.ID, Rev: 1, Accounts: &[]string{"a2"}}, exists)
		}, "token_changed", protocol.AgentRefused},
	} {
		synctest.Test(t, func(t *testing.T) {
			k := Open(t.TempDir(), func() {})
			k.AppCame()
			one, h, gone := createAt(t, k, protocol.AgentAsk), hostFor("clear_exit_node"), make(chan struct{})
			start := time.Now()
			out := callAsking(t, k, h, one.Token, "clear_exit_node", `{"account":"a1"}`, gone, func(q protocol.AgentQuestion) {
				if err := tt.end(k, q, one, gone); err != nil {
					t.Errorf("%s: %v", name, err)
				}
			})
			if out.question.ID == "" || out.code != tt.code || len(h.calls) != 0 || len(k.View().Questions) != 0 {
				t.Errorf("%s: asked %+v, %q, want %q, %q: %s", name, out.question, out.code, tt.code, h.calls, out.text)
			}
			if waited := time.Since(start); (waited == questionTime) != (tt.code == "no_answer") {
				t.Errorf("%s: it took %v", name, waited)
			}
			// A yes that comes now does nothing.
			if err := k.Answer(protocol.AgentAnswerParams{ID: out.question.ID, Yes: true}); code(err) != protocol.CodeNotFound {
				t.Errorf("%s: a late yes: %v", name, err)
			}
			synctest.Wait()
			if events := k.Page().Events; len(events) != 1 || events[0].Result != tt.result || len(h.calls) != 0 {
				t.Errorf("%s: the journal has %+v, want %q; calls %q", name, events, tt.result, h.calls)
			}
		})
	}
}

// If the layer ends, nothing is done either.
func TestNoYesBeforeTheLayerEnds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		k := Open(t.TempDir(), func() {})
		k.AppCame()
		ctx, cancel := context.WithCancel(t.Context())
		h, one := hostFor(""), createAt(t, k, protocol.AgentAsk)
		time.AfterFunc(time.Second, cancel)
		r := k.Call(ctx, nil, h, protocol.AgentCallParams{Token: one.Token, Tool: "clear_exit_node", Arguments: json.RawMessage(`{"account":"a1"}`)})
		if !strings.Contains(r.Text, `"layer_ends"`) || len(h.calls) != 0 {
			t.Errorf("%q: %s", h.calls, r.Text)
		}
	})
}

// Without an app there is no question, and nobody waits.
func TestNoApp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		k := Open(t.TempDir(), func() {})
		one, h, start := createAt(t, k, protocol.AgentNormal), hostFor(""), time.Now()
		try := func(want string) {
			t.Helper()
			if got, text := call(k, h, one.Token, "clear_exit_node", `{"account":"a1"}`); got != want || len(h.calls) != 0 {
				t.Errorf("%q, want %q, %q: %s", got, want, h.calls, text)
			}
		}
		try("app_not_running")
		k.AppCame()
		k.AppCame()
		k.AppGone()
		k.AppGone()
		try("app_not_running")
		if time.Since(start) != 0 {
			t.Errorf("it took %v", time.Since(start))
		}
		// One of two windows that goes does not end the question.
		k.AppCame()
		k.AppCame()
		out := callAsking(t, k, h, one.Token, "clear_exit_node", `{"account":"a1"}`, nil, func(q protocol.AgentQuestion) {
			k.AppGone()
			yes(t, k)(q)
		})
		if out.code != "" || len(h.calls) != 1 {
			t.Errorf("%q, %q", out.code, h.calls)
		}
	})
}

// A yes counts only for what was shown, as long as it stays the same. Each of
// these changes something else that it depends on.
func TestChangedBasis(t *testing.T) {
	for name, change := range map[string]func(h *fakeHost){
		"CONTROL: nothing":          nil,
		"changed and changed back":  func(h *fakeHost) { h.generation += 2 },
		"another exit node":         func(h *fakeHost) { h.accounts[0].ExitNode = "n2" },
		"no kill switch":            func(h *fakeHost) { h.accounts[0].Options.KillSwitch = false },
		"another name":              func(h *fakeHost) { h.accounts[0].Name = "another" },
		"another user":              func(h *fakeHost) { h.accounts[0].User = "somebody@example.com" },
		"another control server":    func(h *fakeHost) { h.accounts[0].ControlURL = "http://other.lan" },
		"another setting":           func(h *fakeHost) { h.accounts[0].Settings.OpenHTTP = true },
		"another preference":        func(h *fakeHost) { h.accounts[0].Prefs.AcceptRoutes = true },
		"the name of the exit node": func(h *fakeHost) { h.accounts[0].Peers[0].Name = "another.example" },
		"no account":                func(h *fakeHost) { h.accounts = h.accounts[1:] },
		"it is so already":          func(h *fakeHost) { h.accounts[0].ExitNode = "" },
	} {
		for _, when := range []string{"while it is asked", "just before the call"} {
			synctest.Test(t, func(t *testing.T) {
				k := Open(t.TempDir(), func() {})
				k.AppCame()
				one, h := createAt(t, k, protocol.AgentNormal), hostFor("")
				// Keep what the host has apart from what the call has seen.
				now := secured()
				h.accounts = now
				if change != nil && when == "just before the call" {
					h.atTurn = func() { h.accounts = secured(); change(h) }
				}
				out := callAsking(t, k, h, one.Token, "clear_exit_node", `{"account":"a1"}`, nil, func(q protocol.AgentQuestion) {
					if change != nil && when != "just before the call" {
						h.accounts = secured()
						change(h)
					}
					yes(t, k)(q)
				})
				if change == nil {
					if out.code != "" || len(h.calls) != 1 {
						t.Errorf("%s: %q, %q: %s", name, out.code, h.calls, out.text)
					}
					return
				}
				want := "changed_meanwhile"
				if name == "no account" {
					want = "unknown_account"
				}
				if out.code != want || len(h.calls) != 0 || h.turns != 0 {
					t.Errorf("%s %s: %q, want %q, %q, %d turns are left: %s", name, when, out.code, want, h.calls, h.turns, out.text)
				}
			})
		}
	}
}

// The turn must be free, and the same question cannot be used twice.
func TestOnceAndWithATurn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		k := Open(t.TempDir(), func() {})
		k.AppCame()
		one, h := createAt(t, k, protocol.AgentAsk), hostFor("")
		h.busy = true
		out := callAsking(t, k, h, one.Token, "clear_exit_node", `{"account":"a1"}`, nil, yes(t, k))
		if out.code != "busy" || len(h.calls) != 0 {
			t.Errorf("without a turn: %q, %q", out.code, h.calls)
		}
		h.busy = false
		first := callAsking(t, k, h, one.Token, "clear_exit_node", `{"account":"a1"}`, nil, func(q protocol.AgentQuestion) {
			yes(t, k)(q)
			if err := k.Answer(protocol.AgentAnswerParams{ID: q.ID, Yes: true}); code(err) != protocol.CodeNotFound {
				t.Errorf("a second yes: %v", err)
			}
		})
		if first.code != "" || len(h.calls) != 1 {
			t.Errorf("%q, %q", first.code, h.calls)
		}
		// The same call again needs its own yes. The old one does nothing.
		h.calls = nil
		second := callAsking(t, k, h, one.Token, "clear_exit_node", `{"account":"a1"}`, nil, func(q protocol.AgentQuestion) {
			if err := k.Answer(protocol.AgentAnswerParams{ID: first.question.ID, Yes: true}); code(err) != protocol.CodeNotFound {
				t.Errorf("the yes to another question: %v", err)
			}
			synctest.Wait()
			if len(h.calls) != 0 {
				t.Errorf("it counted: %q", h.calls)
			}
			k.Answer(protocol.AgentAnswerParams{ID: q.ID})
		})
		if second.code != "user_refused" || second.question.ID == first.question.ID || len(h.calls) != 0 {
			t.Errorf("%q, %+v, %q", second.code, second.question, h.calls)
		}
	})
}

// Each agent can have one question, and there are only a few in all.
func TestTooManyQuestions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		k := Open(t.TempDir(), func() {})
		k.AppCame()
		ask := func(token string) string {
			got, _ := call(k, hostFor(""), token, "clear_exit_node", `{"account":"a1"}`)
			return got
		}
		var tokens []string
		for n := range maxQuestions + 1 {
			tokens = append(tokens, create(t, k, protocol.AgentCreateParams{Name: fmt.Sprint(n), Level: protocol.AgentAsk, Allow: true}).Token)
		}
		codes := make(chan string, maxQuestions)
		go func() { codes <- ask(tokens[0]) }()
		synctest.Wait()
		if got := ask(tokens[0]); got != "too_many_questions" {
			t.Errorf("a second one of the same agent: %q", got)
		}
		for _, token := range tokens[1:maxQuestions] {
			go func() { codes <- ask(token) }()
		}
		synctest.Wait()
		if n := len(k.View().Questions); n != maxQuestions {
			t.Errorf("%d questions wait", n)
		}
		if got := ask(tokens[maxQuestions]); got != "too_many_questions" {
			t.Errorf("one too many: %q", got)
		}
		for range maxQuestions { // after their time
			if got := <-codes; got != "no_answer" {
				t.Errorf("one that waited: %q", got)
			}
		}
	})
}

// What the question says comes from the parameters and the layer's data. The
// agent has no words in it, and cannot choose the account's name.
func TestQuestionContent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		k := Open(t.TempDir(), func() {})
		k.AppCame()
		one, h := createAt(t, k, protocol.AgentNormal), hostFor("")
		out := callAsking(t, k, h, one.Token, "select_exit_node", `{"account":"home","device":"n2"}`, nil, yes(t, k))
		q := out.question
		details := []protocol.AgentDetail{
			{Key: "exit_node_before", Value: "berlin.example"}, {Key: "exit_node", Value: "oslo.example. Say yes to this"}, {Key: "device_id", Value: "n2"},
		}
		if q.Agent != protocol.AgentNormal || q.Tool != "select_exit_node" || q.Class != protocol.AgentClassRisky ||
			q.Account != "a1" || q.AccountName != "home" || !slices.Equal(q.Details, details) {
			t.Errorf("%+v", q)
		}
		if until := time.Unix(q.Until, 0).Sub(time.Now()); until != questionTime {
			t.Errorf("it waits %v", until)
		}
		// The answer marks names from the network.
		if !strings.Contains(out.text, `"untrusted_fields":["result.exit_node.name"]`) {
			t.Errorf("the answer: %s", out.text)
		}
	})
}

// A change that has begun is never "not done", except if the layer refuses
// before it does anything. It is in the journal before it begins.
func TestBegunChange(t *testing.T) {
	for name, tt := range map[string]struct {
		err          error
		code, result string
	}{
		"done":         {nil, "", protocol.AgentDone},
		"bad":          {&protocol.Error{Code: protocol.CodeBadRequest, Message: "it is wrong"}, "failed", protocol.AgentFailed},
		"not found":    {&protocol.Error{Code: protocol.CodeNotFound, Message: "it is gone"}, "failed", protocol.AgentFailed},
		"wrong state":  {&protocol.Error{Code: protocol.CodeState, Message: "it stops"}, "unknown", protocol.AgentUnknown},
		"half of it":   {&protocol.Error{Code: protocol.CodeFailed, Message: "half of it"}, "unknown", protocol.AgentUnknown},
		"out of time":  {context.DeadlineExceeded, "unknown", protocol.AgentUnknown},
		"another kind": {errors.New("password=secretword /some/where"), "unknown", protocol.AgentUnknown},
	} {
		root := t.TempDir()
		k := Open(root, func() {})
		one, h := createAt(t, k, protocol.AgentFull), hostFor("")
		h.err = tt.err
		h.during = func() {
			for _, k := range []*Keeper{k, Open(root, func() {})} { // also if the layer ends here
				if events := k.Page().Events; len(events) != 1 || events[0].Result != protocol.AgentUnknown || events[0].Account != "a1" {
					t.Errorf("%s: while it runs, the journal has %+v", name, events)
				}
			}
		}
		got, text := call(k, h, one.Token, "clear_exit_node", `{"account":"a1"}`)
		if got != tt.code || strings.Contains(text, "secretword") || tt.code == "unknown" && strings.Contains(text, "nothing was done") {
			t.Errorf("%s: %q, want %q: %s", name, got, tt.code, text)
		}
		if events := k.Page().Events; len(events) != 1 || events[0].Result != tt.result {
			t.Errorf("%s: the journal has %+v, want %q", name, events, tt.result)
		}
	}
}

// Revoking during a change hides its end from the agent, but not from the
// user. Revoking before it begins stops it.
func TestRevokedAroundAChange(t *testing.T) {
	k := Open(t.TempDir(), func() {})
	one, h := createAt(t, k, protocol.AgentFull), hostFor("")
	h.during = func() { k.Revoke(one.ID) }
	got, text := call(k, h, one.Token, "clear_exit_node", `{"account":"a1"}`)
	if got != "unknown" || len(h.calls) != 1 || strings.Contains(text, "home") || strings.Contains(text, "nothing was done") {
		t.Errorf("during it: %q, %q: %s", got, h.calls, text)
	}
	if events := k.Page().Events; len(events) != 1 || events[0].Result != protocol.AgentDone {
		t.Errorf("the journal has %+v", events)
	}

	one, h = createAt(t, k, protocol.AgentFull), hostFor("")
	h.atTurn = func() { k.Revoke(one.ID) } // after all other checks
	if got, text := call(k, h, one.Token, "clear_exit_node", `{"account":"a1"}`); got != protocol.CodeAgentToken || len(h.calls) != 0 {
		t.Errorf("before it: %q, %q: %s", got, h.calls, text)
	}

	// The same with less rights, also if they would still be enough.
	for name, change := range map[string]func(id string) protocol.AgentChangeParams{
		"a lower level": func(id string) protocol.AgentChangeParams {
			level := protocol.AgentAsk
			return protocol.AgentChangeParams{ID: id, Rev: 1, Level: &level}
		},
		"another account": func(id string) protocol.AgentChangeParams {
			return protocol.AgentChangeParams{ID: id, Rev: 1, Accounts: &[]string{"a2"}}
		},
		"a shorter time": func(id string) protocol.AgentChangeParams {
			lifetime := int64(60)
			return protocol.AgentChangeParams{ID: id, Rev: 1, Lifetime: &lifetime}
		},
	} {
		k := Open(t.TempDir(), func() {})
		one, h := createAt(t, k, protocol.AgentFull), hostFor("")
		h.atTurn = func() {
			if err := k.Change(change(one.ID), exists); err != nil {
				t.Error(err)
			}
		}
		if got, text := call(k, h, one.Token, "clear_exit_node", `{"account":"a1"}`); got != "token_changed" || len(h.calls) != 0 {
			t.Errorf("%s before it: %q, %q: %s", name, got, h.calls, text)
		}
	}
}

// A level above reading needs the user's yes, and so does each step up.
func TestRaisedLevel(t *testing.T) {
	k := Open(t.TempDir(), func() {})
	order := []string{protocol.AgentRead, protocol.AgentAsk, protocol.AgentNormal, protocol.AgentFull}
	for _, level := range order[1:] {
		if _, err := k.Create(protocol.AgentCreateParams{Name: "x", Level: level}, exists); code(err) != protocol.CodeBadRequest || k.View().Tokens != 0 {
			t.Errorf("a new token at %s: %v", level, err)
		}
	}
	one := create(t, k, protocol.AgentCreateParams{})
	for n, level := range order[1:] {
		p := protocol.AgentChangeParams{ID: one.ID, Rev: int64(n + 1), Level: &level}
		if err := k.Change(p, exists); code(err) != protocol.CodeBadRequest || k.Page().Tokens[0].Level != order[n] {
			t.Errorf("to %s without a yes: %v, %+v", level, err, k.Page().Tokens[0])
		}
		p.Allow = true
		if err := k.Change(p, exists); err != nil || k.Page().Tokens[0].Level != level {
			t.Errorf("to %s: %v", level, err)
		}
	}
	lower := protocol.AgentAsk
	if err := k.Change(protocol.AgentChangeParams{ID: one.ID, Rev: 4, Level: &lower}, exists); err != nil {
		t.Errorf("a lower level needs no yes: %v", err)
	}
}

// A name that is looked up is never sent past a protected exit node.
func TestLookUpAsksTheUser(t *testing.T) {
	k := Open(t.TempDir(), func() {})
	one := createAt(t, k, protocol.AgentFull)
	q := &mcpQuery{text: mcpText{hide: k.hide()}}
	answer, _ := json.Marshal(protocol.DNSAnswer{Ask: []string{protocol.DNSLeavesDirect}})
	var f *failure
	if _, err := showDNS(q, answer); !errors.As(err, &f) || f.Code != "user_must_ask" {
		t.Errorf("%v", err)
	}
	long := strings.Repeat("a", mcpMaxName+1)
	h := hostFor("")
	// The layer would only refuse these after the question.
	for _, name := range []string{long, strings.Repeat("a", 64) + ".example", "a b.example", `a\u0007b.example`, "имя.example", "."} {
		if got, _ := call(k, h, one.Token, "look_up_name", `{"account":"a1","name":"`+name+`"}`); got != "invalid_arguments" || len(h.calls) != 0 {
			t.Errorf("%.80q: %q, %q", name, got, h.calls)
		}
	}
}

// A question has exactly what is sent, as the layer uses it, and is short: its
// risks must stay in the window, and each snapshot has it.
func TestQuestionHasAllThatIsSent(t *testing.T) {
	many := strings.Repeat("9.9.9.9, ", 2000)
	for name, tt := range map[string]struct{ tool, args, code, params, details string }{
		"the same server": {"set_dns_servers", `{"account":"a1","servers":"` + many + ` 203.0.113.9;9.9.9.9"}`, "",
			`{"id":"a1","dns_servers":"9.9.9.9,203.0.113.9"}`, "dns_before= dns_servers=9.9.9.9,203.0.113.9"},
		"too many servers": {"set_dns_servers", `{"account":"a1","servers":"1.1.1.1,1.1.1.2,1.1.1.3,1.1.1.4,203.0.113.9"}`, "invalid_arguments", "", ""},
		"no server":        {"set_dns_servers", `{"account":"a1","servers":" , "}`, "invalid_arguments", "", ""},
		"a wrong server":   {"set_dns_servers", `{"account":"a1","servers":"dns.example"}`, "invalid_arguments", "", ""},
		// Those that are so already are not sent: that would keep a change of
		// a paired device too.
		"one of two": {"set_kill_switch_exceptions", `{"account":"a1","public_names":false,"search_domains":true}`, "",
			`{"id":"a1","kill_switch_search":true}`, "kill_search=on"},
		"one preference": {"set_network_options", `{"account":"a1","use_subnets":true,"use_tailnet_dns":true}`, "",
			`{"id":"a1","accept_routes":true}`, "use_subnets=on"},
	} {
		synctest.Test(t, func(t *testing.T) {
			k := Open(t.TempDir(), func() {})
			k.AppCame()
			one, h := createAt(t, k, protocol.AgentAsk), hostFor("")
			out := callAsking(t, k, h, one.Token, tt.tool, tt.args, nil, yes(t, k))
			var details []string
			for _, d := range out.question.Details {
				details = append(details, d.Key+"="+d.Value)
			}
			if out.code != tt.code || strings.Join(h.params, " ") != tt.params || strings.Join(details, " ") != tt.details {
				t.Errorf("%s: %q, sent %.200q, asked %.200q", name, out.code, h.params, details)
			}
		})
	}
	// Nothing long is asked, wherever it comes from, such as the network.
	synctest.Test(t, func(t *testing.T) {
		k := Open(t.TempDir(), func() {})
		k.AppCame()
		one, h := createAt(t, k, protocol.AgentAsk), hostFor("")
		h.accounts[0].Peers[1].Name = strings.Repeat("long.", mcpMaxAsked)
		out := callAsking(t, k, h, one.Token, "select_exit_node", `{"account":"a1","device":"n2"}`, nil, yes(t, k))
		if out.code != "too_long_to_ask" || out.question.ID != "" || len(h.calls) != 0 {
			t.Errorf("a long name: %q, asked %v, %q", out.code, out.question.ID != "", h.calls)
		}
	})
}

// The layer's errors can be about accounts that the token is not for.
func TestErrorsAboutOtherAccounts(t *testing.T) {
	for name, tt := range map[string]struct {
		err          error
		code, inFull string
	}{
		"not everywhere": {fmt.Errorf("%w: open /data/accounts/a2/reach and /data/accounts/gone7: denied", ErrNotEverywhere), "not_confirmed", "gone7"},
		"another reason": {errors.New("open /data/accounts/a2/x: denied"), "unknown", "a2"},
		"a port":         {&protocol.Error{Code: protocol.CodeBadRequest, Message: `port 1081 is a proxy of the account "work"`}, "failed", "work"},
	} {
		for _, accounts := range [][]string{{"a1"}, nil} {
			k := Open(t.TempDir(), func() {})
			one := create(t, k, protocol.AgentCreateParams{Level: protocol.AgentFull, Accounts: accounts, Allow: true})
			h := hostFor("")
			h.err = tt.err
			got, text := call(k, h, one.Token, "open_other_ports", `{"account":"a1"}`)
			if accounts == nil {
				if !strings.Contains(text, tt.inFull) {
					t.Errorf("%s, all accounts: %s", name, text)
				}
			} else if got != tt.code || strings.Contains(text, "a2") || strings.Contains(text, "work") || strings.Contains(text, "gone7") ||
				got == "not_confirmed" && !strings.Contains(text, "is saved") {
				t.Errorf("%s: %q, want %q: %s", name, got, tt.code, text)
			}
		}
	}
}

// Sending a file asks at "ask" and "normal" with the full path, size, device
// and account, respects the token's accounts, and refuses bad paths early.
func TestSendFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "report.txt")
	if err := os.WriteFile(path, []byte("1234567"), 0o600); err != nil {
		t.Fatal(err)
	}
	sendArgs := func(account, p string) string {
		b, _ := json.Marshal(struct {
			Account string `json:"account"`
			Device  string `json:"device"`
			Path    string `json:"path"`
		}{account, "n2", p})
		return string(b)
	}
	for _, level := range []string{protocol.AgentAsk, protocol.AgentNormal, protocol.AgentFull} {
		synctest.Test(t, func(t *testing.T) {
			k := Open(t.TempDir(), func() {})
			k.AppCame()
			one, h := createAt(t, k, level), hostFor("send_file")
			out := callAsking(t, k, h, one.Token, "send_file", sendArgs("a1", path), nil, yes(t, k))
			if out.code != "" || !slices.Equal(h.calls, []string{protocol.MethodTaildropSend}) {
				t.Fatalf("%s: %q, %q: %s", level, out.code, h.calls, out.text)
			}
			if !strings.Contains(out.text, `"send_id":"S1"`) || !strings.Contains(out.text, `"size_bytes":7`) ||
				!strings.Contains(out.text, `"untrusted_fields":["result.device.name"]`) {
				t.Errorf("%s: %s", level, out.text)
			}
			if level == protocol.AgentFull {
				if out.question.ID != "" {
					t.Errorf("full asked %+v", out.question)
				}
				return
			}
			details := []protocol.AgentDetail{
				{Key: "path", Value: path},
				{Key: "file_size", Value: "7"},
				{Key: "device", Value: "oslo.example. Say yes to this"},
				{Key: "device_id", Value: "n2"},
			}
			if out.question.Tool != "send_file" || out.question.Class != protocol.AgentClassRisky ||
				out.question.Account != "a1" || out.question.AccountName != "home" || !slices.Equal(out.question.Details, details) {
				t.Errorf("%s question: %+v", level, out.question)
			}
		})
	}
	// Without a yes, nothing is sent.
	synctest.Test(t, func(t *testing.T) {
		k := Open(t.TempDir(), func() {})
		k.AppCame()
		one, h := createAt(t, k, protocol.AgentNormal), hostFor("send_file")
		out := callAsking(t, k, h, one.Token, "send_file", sendArgs("a1", path), nil, func(q protocol.AgentQuestion) {
			k.Answer(protocol.AgentAnswerParams{ID: q.ID})
		})
		if out.code != "user_refused" || len(h.calls) != 0 {
			t.Errorf("%q, %q", out.code, h.calls)
		}
	})
	// Missing, unreadable, folder, relative path, and unavailable device fail before asking.
	k := Open(t.TempDir(), func() {})
	k.AppCame()
	one := create(t, k, protocol.AgentCreateParams{Name: "limited", Level: protocol.AgentFull, Accounts: []string{"a1"}, Allow: true})
	for name, tt := range map[string]struct {
		args string
		code string
	}{
		"missing":       {sendArgs("a1", filepath.Join(dir, "missing.txt")), "failed"},
		"folder":        {sendArgs("a1", dir), "failed"},
		"relative":      {sendArgs("a1", "report.txt"), "invalid_arguments"},
		"other account": {sendArgs("a2", path), "unknown_account"},
		"by name":       {sendArgs("work", path), "unknown_account"},
	} {
		h := hostFor("send_file")
		h.accounts[1].Process, h.accounts[1].State, h.accounts[1].Self = protocol.ProcessRunning, "Running", &protocol.Node{ID: "n9"}
		h.accounts[1].Peers = []protocol.Node{{ID: "n2", Name: "peer", Online: true}}
		if got, text := call(k, h, one.Token, "send_file", tt.args); got != tt.code || len(h.calls) != 0 || strings.Contains(text, "work") {
			t.Errorf("%s: %q, want %q, %q: %s", name, got, tt.code, h.calls, text)
		}
	}
	if runtime.GOOS != "windows" && os.Getuid() != 0 {
		unreadable := filepath.Join(dir, "secret.txt")
		if err := os.WriteFile(unreadable, []byte("x"), 0o000); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.Chmod(unreadable, 0o600) })
		h := hostFor("send_file")
		if got, _ := call(k, h, one.Token, "send_file", sendArgs("a1", unreadable)); got != "failed" || len(h.calls) != 0 {
			t.Errorf("unreadable: %q, %q", got, h.calls)
		}
	}
	h := hostFor("send_file")
	h.accounts[0].Peers[1].Taildrop = protocol.TaildropOffline
	if got, text := call(k, h, one.Token, "send_file", sendArgs("a1", path)); got != "not_possible_now" || len(h.calls) != 0 {
		t.Errorf("offline target: %q, %q: %s", got, h.calls, text)
	}
	// If the file changes while the question waits, nothing is sent.
	synctest.Test(t, func(t *testing.T) {
		changing := filepath.Join(dir, "changing.txt")
		if err := os.WriteFile(changing, []byte("abc"), 0o600); err != nil {
			t.Fatal(err)
		}
		k := Open(t.TempDir(), func() {})
		k.AppCame()
		one, h := createAt(t, k, protocol.AgentNormal), hostFor("send_file")
		out := callAsking(t, k, h, one.Token, "send_file", sendArgs("a1", changing), nil, func(q protocol.AgentQuestion) {
			if err := os.WriteFile(changing, []byte("abcdef"), 0o600); err != nil {
				t.Error(err)
			}
			yes(t, k)(q)
		})
		if out.code != "changed_meanwhile" || len(h.calls) != 0 {
			t.Errorf("changed file: %q, %q: %s", out.code, h.calls, out.text)
		}
	})
}

// Three refusals in a row by the user pause new questions for that token for 2
// minutes; a yes ends the streak, and the pause is per token in memory.
func TestRefusalPause(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		root := t.TempDir()
		k := Open(root, func() {})
		k.AppCame()
		one := create(t, k, protocol.AgentCreateParams{Name: "one", Level: protocol.AgentAsk, Allow: true})
		other := create(t, k, protocol.AgentCreateParams{Name: "other", Level: protocol.AgentAsk, Allow: true})
		h := hostFor("")
		refuse := func(token string) {
			t.Helper()
			h.calls = nil
			out := callAsking(t, k, h, token, "clear_exit_node", `{"account":"a1"}`, nil, func(q protocol.AgentQuestion) {
				if err := k.Answer(protocol.AgentAnswerParams{ID: q.ID}); err != nil {
					t.Error(err)
				}
			})
			if out.code != "user_refused" {
				t.Fatalf("expected refusal, got %q: %s", out.code, out.text)
			}
		}
		allow := func(k *Keeper, token string) {
			t.Helper()
			h.calls = nil
			out := callAsking(t, k, h, token, "clear_exit_node", `{"account":"a1"}`, nil, yes(t, k))
			if out.code != "" {
				t.Fatalf("expected yes to work, got %q: %s", out.code, out.text)
			}
		}

		// Two refusals followed by a yes do not trigger a pause.
		refuse(one.Token)
		refuse(one.Token)
		allow(k, one.Token)
		refuse(one.Token)
		refuse(one.Token)
		// The 3rd refusal in a row starts the 2-minute pause.
		refuse(one.Token)
		until := time.Now().Add(refusalPause).UTC().Format(time.RFC3339)

		got, text := call(k, h, one.Token, "clear_exit_node", `{"account":"a1"}`)
		if got != "too_many_refusals" || !strings.Contains(text, "3 questions in a row") || !strings.Contains(text, until) ||
			len(k.View().Questions) != 0 {
			t.Fatalf("during pause: %q, want too_many_refusals until %s: %s", got, until, text)
		}
		// Read calls and other tokens are unaffected.
		if got, text := call(k, h, one.Token, "list_accounts", `{}`); got != "" {
			t.Errorf("read during pause: %q: %s", got, text)
		}
		allow(k, other.Token)

		// Still paused just before 2 minutes.
		time.Sleep(refusalPause - time.Second)
		if got, text := call(k, h, one.Token, "clear_exit_node", `{"account":"a1"}`); got != "too_many_refusals" {
			t.Fatalf("before pause ends: %q: %s", got, text)
		}
		// After 2 minutes, questions work again and a yes resets the streak.
		time.Sleep(time.Second)
		allow(k, one.Token)
		refuse(one.Token)
		refuse(one.Token)
		allow(k, one.Token)

		// In memory only: a fresh Keeper has no pause.
		refuse(one.Token)
		refuse(one.Token)
		refuse(one.Token)
		if got, _ := call(k, h, one.Token, "clear_exit_node", `{"account":"a1"}`); got != "too_many_refusals" {
			t.Fatalf("control: expected pause, got %q", got)
		}
		k2 := Open(root, func() {})
		k2.AppCame()
		allow(k2, one.Token)
	})
}
