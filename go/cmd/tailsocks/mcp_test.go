package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/agents"
	"github.com/bropines/tailsocks-desktop/go/internal/integ"
	"github.com/bropines/tailsocks-desktop/go/internal/ipc"
	"github.com/bropines/tailsocks-desktop/go/internal/layertest"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const mcpTestLimit = 20 * time.Second

// mcpWrongToken has the right form, but no layer has ever made it.
var mcpWrongToken = protocol.AgentTokenPrefix + strings.Repeat("0a", 32)

// mcpLayer is a layer with made up data. answer gets every request but hello.
// If it returns false, the connection ends without an answer.
type mcpLayer struct {
	t        *testing.T
	accounts []protocol.Account
	tailcat  *protocol.Tailcat
	answer   func(r protocol.Request) (result any, err *protocol.Error, ok bool)
	conns    sync.WaitGroup
	// The real tokens and tools. Without old, the layer knows them.
	keeper *agents.Keeper
	token  protocol.AgentCreated
	old    bool
}

// mcpHost is what the real tools call.
type mcpHost struct {
	l       *mcpLayer
	dropped *bool
}

func (h mcpHost) Accounts() []protocol.Account { return slices.Clone(h.l.accounts) }

func (h mcpHost) Tailcat() *protocol.Tailcat { return h.l.tailcat }

func (h mcpHost) Turn(context.Context, string) (func(), bool) { return func() {}, true }

func (h mcpHost) Generation(string) uint64 { return 1 }

func (h mcpHost) Call(_ context.Context, method string, params any) (any, error) {
	// Every other method could change something.
	if !slices.Contains([]string{
		protocol.MethodLogs, protocol.MethodCheck, protocol.MethodAccountTraffic, protocol.MethodAccountSuggest,
		protocol.MethodAccountLive, protocol.MethodAccountExposure, protocol.MethodAccountLock,
		protocol.MethodDriveShares, protocol.MethodDriveList, protocol.MethodNodeOptions,
		protocol.MethodAccountNetworks, protocol.MethodAdminProfiles, protocol.MethodAdminPolicyRead,
	}, method) {
		h.l.t.Errorf("the layer was asked for %q", method)
	}
	result, refused, ok := h.l.answer(protocol.Request{Method: method, Params: must(json.Marshal(params))})
	if !ok {
		*h.dropped = true
		return nil, io.ErrUnexpectedEOF
	}
	if refused != nil {
		return nil, refused
	}
	return result, nil
}

// agent answers the only two calls that "tailsocks mcp" may make.
func (l *mcpLayer) agent(r protocol.Request) (result any, refused *protocol.Error, ok bool) {
	if l.old {
		l.t.Errorf("a layer without tokens was asked for %q", r.Method)
	}
	switch r.Method {
	case protocol.MethodAgentTools:
		var p protocol.AgentParams
		if err := json.Unmarshal(r.Params, &p); err != nil {
			l.t.Error(err)
		}
		tools, err := l.keeper.List(p.Token)
		refused, _ = err.(*protocol.Error)
		return tools, refused, true
	case protocol.MethodAgentCall:
		var p protocol.AgentCallParams
		if err := json.Unmarshal(r.Params, &p); err != nil {
			l.t.Error(err)
		}
		dropped := false
		answer := l.keeper.Call(l.t.Context(), nil, mcpHost{l, &dropped}, p)
		return answer, nil, !dropped
	}
	l.t.Errorf("the layer was asked for %q", r.Method)
	return nil, nil, false
}

// mcpUse makes the token the one of the programs that start from now on, and
// of those that run.
func mcpUse(t *testing.T, token string) {
	t.Setenv("TAILSOCKS_MCP_TOKEN", token)
	t.Setenv("TAILSOCKS_MCP_TOKEN_FILE", "")
}

// serve returns a function that ends the layer. Its token can only read.
func (l *mcpLayer) serve(root string) (end func()) {
	l.t.Helper()
	if l.keeper == nil {
		l.keeper = agents.Open(l.t.TempDir(), func() {})
		l.token = must(l.keeper.Create(protocol.AgentCreateParams{Name: "test", Level: protocol.AgentRead}, nil))
		mcpUse(l.t, l.token.Token)
	}
	path, err := ipc.Path(must(filepath.EvalSymlinks(root)), "layer")
	if err != nil {
		l.t.Fatal(err)
	}
	ln, err := ipc.Listen(path)
	if err != nil {
		l.t.Fatal(err)
	}
	l.conns.Go(func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			l.conns.Go(func() { l.client(conn) })
		}
	})
	end = sync.OnceFunc(func() {
		ln.Close()
		l.conns.Wait()
	})
	l.t.Cleanup(end)
	return end
}

func (l *mcpLayer) client(conn net.Conn) {
	defer conn.Close()
	for in := bufio.NewScanner(conn); in.Scan(); {
		var r protocol.Request
		if err := json.Unmarshal(in.Bytes(), &r); err != nil {
			l.t.Errorf("the layer got %q: %v", in.Text(), err)
			return
		}
		var result any
		var refused *protocol.Error
		ok := true
		if r.Method == protocol.MethodHello {
			var p protocol.HelloParams
			if err := json.Unmarshal(r.Params, &p); err != nil || p.Client != protocol.ClientMCP || p.Events {
				l.t.Errorf("hello: %+v, %v", p, err)
			}
			hello := protocol.HelloResult{Protocol: protocol.Version, Snapshot: protocol.Snapshot{Accounts: l.accounts}}
			if !l.old {
				hello.Capabilities = []string{protocol.CapabilityAgents}
			}
			result = hello
		} else {
			result, refused, ok = l.agent(r)
		}
		if !ok {
			return
		}
		m := protocol.Message{ID: r.ID, Error: refused}
		if refused == nil {
			m.Result = must(json.Marshal(result))
		}
		if _, err := conn.Write(append(must(json.Marshal(m)), '\n')); err != nil {
			return
		}
	}
}

// mcpClient speaks with "tailsocks mcp" through pipes.
type mcpClient struct {
	t      *testing.T
	in     *io.PipeWriter
	lines  chan string
	code   chan int
	errOut bytes.Buffer    // valid after code
	all    strings.Builder // everything that came
	ids    int
}

func startMCP(t *testing.T, root string) (m *mcpClient, interrupt func()) {
	ctx, cancel := context.WithCancel(t.Context())
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	m = &mcpClient{t: t, in: inW, lines: make(chan string, 100), code: make(chan int, 1)}
	go func() {
		defer close(m.lines)
		s := bufio.NewScanner(outR)
		s.Buffer(nil, 1<<20)
		for s.Scan() {
			m.lines <- s.Text()
		}
	}()
	go func() {
		code := run(ctx, []string{"--root", root, "mcp"}, inR, outW, &m.errOut)
		outW.Close()
		m.code <- code
	}()
	t.Cleanup(func() {
		cancel()
		inW.Close()
		outR.Close()
	})
	return m, cancel
}

func (m *mcpClient) send(line string) {
	m.t.Helper()
	if _, err := io.WriteString(m.in, line+"\n"); err != nil {
		m.t.Fatal(err)
	}
}

type mcpReply struct {
	Version string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *rpcError       `json:"error"`
}

func (m *mcpClient) next() (r mcpReply) {
	m.t.Helper()
	select {
	case line, ok := <-m.lines:
		if !ok {
			m.t.Fatal("the output ended")
		}
		m.all.WriteString(line + "\n")
		if err := json.Unmarshal([]byte(line), &r); err != nil || r.Version != "2.0" || (r.Result == nil) == (r.Error == nil) {
			m.t.Fatalf("this is no answer: %v: %.500s", err, line)
		}
	case <-time.After(mcpTestLimit):
		m.t.Fatal("there is no answer")
	}
	return r
}

func (m *mcpClient) initialize() {
	m.t.Helper()
	m.send(`{"jsonrpc":"2.0","id":"init","method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`)
	if r := m.next(); r.Error != nil || string(r.ID) != `"init"` {
		m.t.Fatalf("initialize: %+v", r)
	}
	m.send(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
}

// decode returns the answer of a tool.
func (m *mcpClient) decode(r mcpReply) (answer any, isError bool) {
	m.t.Helper()
	var result mcpResult
	if err := json.Unmarshal(r.Result, &result); err != nil || len(result.Content) != 1 || result.Content[0].Type != "text" {
		m.t.Fatalf("this is no result of a tool: %v: %s, %+v", err, r.Result, r.Error)
	}
	if err := json.Unmarshal([]byte(result.Content[0].Text), &answer); err != nil {
		m.t.Fatal(err)
	}
	for _, key := range []string{"notice", "untrusted_fields"} {
		if at(answer, key) == nil {
			m.t.Errorf("%s is missing: %v", key, answer)
		}
	}
	return answer, result.IsError
}

func (m *mcpClient) try(tool, args string) (answer any, isError bool) {
	m.t.Helper()
	m.ids++
	m.send(fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, m.ids, tool, args))
	r := m.next()
	if string(r.ID) != fmt.Sprint(m.ids) {
		m.t.Fatalf("the answer to %d has the ID %s", m.ids, r.ID)
	}
	return m.decode(r)
}

func (m *mcpClient) call(tool, args string) any {
	m.t.Helper()
	answer, isError := m.try(tool, args)
	if isError {
		m.t.Fatalf("%s %s: %v", tool, args, at(answer, "error"))
	}
	return answer
}

// fails wants an error with this code and this number of choices.
func (m *mcpClient) fails(tool, args, code string, choices int) any {
	m.t.Helper()
	answer, isError := m.try(tool, args)
	list, _ := at(answer, "error", "choices").([]any)
	if !isError || at(answer, "error", "code") != code || at(answer, "error", "message") == nil || len(list) != choices || at(answer, "result") != nil {
		m.t.Errorf("%s %s: got %v, want %s with %d choices", tool, args, answer, code, choices)
	}
	return answer
}

// close ends the input, and wants a normal end without any other output.
func (m *mcpClient) close() {
	m.t.Helper()
	m.in.Close()
	m.ended()
}

func (m *mcpClient) ended() {
	m.t.Helper()
	select {
	case code := <-m.code:
		if code != 0 || m.errOut.Len() > 0 {
			m.t.Errorf("it ended with %d: %s", code, &m.errOut)
		}
	case <-time.After(mcpTestLimit):
		m.t.Fatal("it did not end")
	}
	for line := range m.lines {
		m.t.Errorf("an answer that nobody wants: %.500s", line)
	}
}

// at returns a part of decoded JSON by its keys and indexes, or nil.
func at(v any, path ...any) any {
	for _, p := range path {
		switch p := p.(type) {
		case string:
			object, _ := v.(map[string]any)
			v = object[p]
		case int:
			list, _ := v.([]any)
			if p >= len(list) {
				return nil
			}
			v = list[p]
		}
	}
	return v
}

func wantAt(t *testing.T, v any, want any, path ...any) {
	t.Helper()
	if got := at(v, path...); got != want {
		t.Errorf("%v is %v, want %v", path, got, want)
	}
}

func TestMCPProtocol(t *testing.T) {
	m, _ := startMCP(t, t.TempDir())
	step := func(line, id string, code int) (r mcpReply) {
		t.Helper()
		m.send(line)
		r = m.next()
		got := 0
		if r.Error != nil {
			got = r.Error.Code
		}
		if string(r.ID) != id || got != code {
			t.Errorf("%.200s: got ID %s and error %d, want %s and %d", line, r.ID, got, id, code)
		}
		return r
	}
	long := `{"jsonrpc":"2.0","id":1,"method":"ping","params":"` + strings.Repeat("x", mcpMaxMessage) + `"}`
	ping := `{"jsonrpc":"2.0","id":"p-1","method":"ping"}`

	step(`{"jsonrpc":"2.0","id":1,"method":"server/discover","params":{"_meta":{}}}`, "1", rpcNoMethod)
	step(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`, "2", rpcInvalid)
	step(`{"jsonrpc":"2.0","id":3,"method":"initialize"}`, "3", rpcBadParams)
	step(ping, `"p-1"`, 0)
	m.initialize()
	step(`{"jsonrpc":"2.0","id":4,"method":`, "null", rpcNotJSON)
	step(`tskey-auth-not-json`, "null", rpcNotJSON)
	step(`["tskey-auth-batch"]`, "null", rpcInvalid)
	step(`"tskey-auth-text"`, "null", rpcInvalid)
	step(`{"id":5,"method":"ping"}`, "5", rpcInvalid)
	step(`{"jsonrpc":"2.0","id":6}`, "6", rpcInvalid)
	step(`{"jsonrpc":"2.0","id":7,"method":8}`, "7", rpcInvalid)
	step(`{"jsonrpc":"2.0","id":{},"method":"ping"}`, "null", rpcInvalid)
	step(long, "null", rpcInvalid)
	step(`{"jsonrpc":"2.0","id":9,"method":"tskey-auth-method"}`, "9", rpcNoMethod)
	step(`{"jsonrpc":"2.0","id":10,"method":"tools/call"}`, "10", rpcBadParams)
	step(`{"jsonrpc":"2.0","id":11,"method":"tools/call","params":{"arguments":{}}}`, "11", rpcBadParams)
	// None of these gets an answer: the next one is that to the ping.
	for _, line := range []string{
		"", "\r", `{"jsonrpc":"2.0","method":"notifications/unknown"}`, `{"jsonrpc":"2.0","method":"tools/list"}`,
		`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":99}}`,
		`{"jsonrpc":"2.0","method":"notifications/cancelled"}`,
		`{"jsonrpc":"2.0","id":12,"result":{}}`,
	} {
		m.send(line)
	}
	step(ping+"\r", `"p-1"`, 0)
	if strings.Contains(m.all.String(), "tskey") {
		t.Errorf("a part of a message was repeated: %s", &m.all)
	}
	m.close()

	m, interrupt := startMCP(t, t.TempDir())
	m.initialize()
	interrupt() // the input is still open
	m.ended()
}

func TestMCPVersion(t *testing.T) {
	for wanted, want := range map[string]string{
		"2026-07-28": "2025-11-25", "2025-11-25": "2025-11-25", "2025-06-18": "2025-06-18",
		"2025-03-26": "2024-11-05", "2024-11-05": "2024-11-05", "2024-10-07": "2024-11-05",
	} {
		if got := mcpVersion(wanted); got != want {
			t.Errorf("%s becomes %s, want %s", wanted, got, want)
		}
	}
}

// list returns the tools that the token may use.
func (m *mcpClient) list() []any {
	m.t.Helper()
	m.send(`{"jsonrpc":"2.0","id":"list","method":"tools/list","params":{}}`)
	r := m.next()
	var list any
	if err := json.Unmarshal(r.Result, &list); err != nil {
		m.t.Fatalf("%v: %+v", err, r.Error)
	}
	tools, _ := at(list, "tools").([]any)
	return tools
}

func TestMCPTools(t *testing.T) {
	root := t.TempDir()
	end := (&mcpLayer{t: t, accounts: mcpNetwork()[:1]}).serve(root)
	m, _ := startMCP(t, root)
	m.initialize()
	tools := m.list()
	var names []string
	for _, tool := range tools {
		names = append(names, fmt.Sprint(at(tool, "name")))
		wantAt(t, tool, true, "annotations", "readOnlyHint")
		wantAt(t, tool, false, "annotations", "destructiveHint")
		wantAt(t, tool, "object", "inputSchema", "type")
		wantAt(t, tool, false, "inputSchema", "additionalProperties")
		if text, _ := at(tool, "description").(string); len(text) < 50 || len(text) > 500 {
			t.Errorf("%v has the description %q", names[len(names)-1], text)
		}
	}
	// These names stay: users may have allowed them in their clients.
	want := []string{
		"list_accounts", "get_health", "list_devices", "get_exit_nodes", "get_exit_node_protection",
		"get_device_path", "list_file_transfers", "read_logs", "check_setup",
		"get_live_state", "get_exposure", "get_tailnet_lock",
		"get_serve", "list_taildrive", "list_tailcat", "get_node_options",
		"get_allowed_networks", "get_login_proxy", "get_admin_profiles", "get_policy",
	}
	if !slices.Equal(names, want) {
		t.Errorf("got %q, want %q", names, want)
	}
	wantAt(t, tools[0], float64(0), "inputSchema", "properties", "offset", "default")
	wantAt(t, tools[0], float64(0), "inputSchema", "properties", "offset", "minimum")
	wantAt(t, tools[5], "device", "inputSchema", "required", 0)

	m.fails("tskey-auth-tool", `{}`, "unknown_tool", 0)
	// The arguments are never repeated.
	for _, tt := range [][2]string{
		{"list_devices", `{"tskey-auth-name":1}`}, {"list_devices", `["tskey-auth-list"]`},
		{"list_devices", `{"limit":0}`}, {"list_devices", `{"limit":201}`}, {"list_devices", `{"limit":1.5}`},
		{"list_devices", `{"offset":-1}`}, {"list_devices", `{"online":"tskey-auth-online"}`},
		{"list_devices", `{"account":5}`}, {"list_accounts", `{"account":"tskey-auth-account"}`},
		{"list_file_transfers", `{"direction":"tskey-auth-direction"}`},
		{"get_device_path", `{}`}, {"get_device_path", `{"device":""}`},
	} {
		m.fails(tt[0], tt[1], "invalid_arguments", 0)
	}
	for _, args := range []string{`{}`, `null`, `{"limit":5.0,"account":null,"name":""}`} {
		m.call("list_devices", args)
	}
	end()
	m.fails("list_devices", `{}`, "layer_not_running", 0)
	if strings.Contains(m.all.String(), "tskey") {
		t.Errorf("an argument was repeated: %s", &m.all)
	}
	m.close()

	// tools/list shows send_file only at levels that may use it.
	for _, level := range []string{protocol.AgentRead, protocol.AgentAsk, protocol.AgentNormal, protocol.AgentFull} {
		l := &mcpLayer{t: t, accounts: mcpNetwork()[:1]}
		l.keeper = agents.Open(t.TempDir(), func() {})
		l.token = must(l.keeper.Create(protocol.AgentCreateParams{Name: level, Level: level, Allow: true}, nil))
		mcpUse(t, l.token.Token)
		r := t.TempDir()
		l.serve(r)
		mc, _ := startMCP(t, r)
		mc.initialize()
		var listed []string
		for _, tool := range mc.list() {
			listed = append(listed, fmt.Sprint(at(tool, "name")))
		}
		if slices.Contains(listed, "send_file") != (level != protocol.AgentRead) {
			t.Errorf("%s: tools/list=%v", level, listed)
		}
		if level == protocol.AgentRead {
			mc.fails("send_file", `{"device":"n1","path":"/tmp/x"}`, "level_too_low", 0)
		}
		mc.close()
	}
}

// The layer may be off, come, go away in a call, and come back.
func TestMCPLayer(t *testing.T) {
	root := t.TempDir()
	mcpUse(t, mcpWrongToken)
	m, _ := startMCP(t, root)
	m.initialize()
	m.fails("list_accounts", `{}`, "layer_not_running", 0)
	if files, err := os.ReadDir(root); err != nil || len(files) != 0 {
		t.Errorf("it made %v, %v", files, err)
	}

	l := &mcpLayer{t: t}
	end := l.serve(root)
	m.fails("list_devices", `{}`, "no_accounts", 0)
	wantAt(t, m.call("list_accounts", `{}`), float64(0), "result", "page", "total")
	end()
	m.fails("list_accounts", `{}`, "layer_not_running", 0)

	l = &mcpLayer{t: t, answer: func(protocol.Request) (any, *protocol.Error, bool) { return nil, nil, false }}
	l.serve(root)
	// Nobody knows how far it came, so it is not "not done".
	answer := m.fails("check_setup", `{}`, "unknown", 0)
	if text := fmt.Sprint(at(answer, "error", "message")); strings.Contains(text, "nothing was done") || !strings.Contains(text, "not known") {
		t.Errorf("a call that was sent: %s", text)
	}
	wantAt(t, m.call("list_accounts", `{}`), float64(0), "result", "page", "total")
	m.close()
}

func TestMCPCancel(t *testing.T) {
	root := t.TempDir()
	asked, release := make(chan string, 10), make(chan struct{})
	l := &mcpLayer{t: t, answer: func(r protocol.Request) (any, *protocol.Error, bool) {
		asked <- r.Method
		<-release
		return protocol.CheckResult{}, nil, true
	}}
	l.serve(root)
	// Before the end of the layer, which waits for this.
	t.Cleanup(sync.OnceFunc(func() { close(release) }))
	m, _ := startMCP(t, root)
	m.initialize()
	start := func(id string) {
		t.Helper()
		m.send(`{"jsonrpc":"2.0","id":` + id + `,"method":"tools/call","params":{"name":"check_setup"}}`)
		select {
		case <-asked:
		case <-time.After(mcpTestLimit):
			t.Fatal("the layer was not asked")
		}
	}
	start(`1`)
	m.send(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"check_setup"}}`)
	if r := m.next(); r.Error == nil || r.Error.Code != rpcInvalid {
		t.Errorf("the same ID again: %+v", r)
	}
	start(`"1"`) // this is another ID
	m.send(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":1,"reason":"no"}}`)
	start(`1`) // now it is free
	m.send(`{"jsonrpc":"2.0","id":2,"method":"ping"}`)
	if r := m.next(); string(r.ID) != "2" {
		t.Errorf("a call that was cancelled has an answer: %+v", r)
	}
	m.close() // with two open calls, which get no answer
}

// mcpNetwork are a connected account and two stopped ones with the same name.
func mcpNetwork(peers ...protocol.Node) []protocol.Account {
	return []protocol.Account{{
		ID: "a1", Name: "home", Process: protocol.ProcessRunning, State: "Running", User: "me@example.com",
		SocksAddr: "127.0.0.1:1080", HTTPAddr: "127.0.0.1:8080",
		Self: &protocol.Node{ID: "n0", Name: "mine.example", IPs: []string{"100.64.0.1"}, Online: true}, Peers: peers,
		Prefs: &protocol.Prefs{},
	}, {
		ID: "a2", Name: "work", Process: protocol.ProcessStopped, Options: protocol.Options{KillSwitch: true},
	}, {
		ID: "a3", Name: "work", Process: protocol.ProcessStopped,
	}}
}

// TestMCPNoSecrets puts secrets everywhere into the layer's data, also where
// they should never be.
func TestMCPNoSecrets(t *testing.T) {
	home := filepath.Join(t.TempDir(), "somebody-home")
	if err := os.Mkdir(home, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	real := must(filepath.EvalSymlinks(home))
	const link = "https://control.example.com/a/loginsecret"
	const proxy = "http://me:proxysecret@proxy.example.com:3128"
	dirty := strings.Join([]string{
		"go to", link, "or", proxy, "with\ntskey-auth-keysecret", "privkey:beefbeef", "password=passsecret",
		"Bearer tokensecret", home + "/dir/file", real + "/dir/file", "/other" + real + "/file", "\x1b[31m\u202e",
	}, " ")
	secrets := []string{
		"loginsecret", "proxysecret", "keysecret", "beefbeef", "passsecret", "tokensecret", "rawsecret", "somebody-home",
		"\x1b", "\\u001b", "\u202e", "\\u202e",
		// Not secrets, but the CLI does not show these either.
		"owner@example.com", "203.0.113.7", "192.0.2.0",
		// Of what is shared, and of the Tailnet Lock.
		"privatedetail", "198.18.0.0", "100.64.9.9", "tlpub:", "nodekey:",
	}
	const name = "tskey-auth-keysecret\x1b\u202e"

	berlin := protocol.Node{
		ID: "n1", Name: "berlin.example " + name, OS: name, IPs: []string{"100.64.0.2", name}, Online: true,
		ExitNodeOption: true, Owner: "owner@example.com", Tags: []string{name}, App: name, Shared: name,
	}
	accounts := mcpNetwork(berlin, protocol.Node{ID: "n2", Name: link})
	a := &accounts[0]
	a.Name += " " + name
	a.ControlURL, a.LoginURL, a.Problem, a.ExitNode = proxy, link, dirty, "n1"
	a.ControlProxyInUse, a.ControlProxyIgnored = new(proxy), []string{proxy}
	a.Options = protocol.Options{
		KillSwitch: true, KillSwitchAllow: "192.0.2.0/24,10.0.0.0/8", ControlProxy: proxy, ProxyAuth: true, DNSServers: name,
	}
	a.KillSwitch = &protocol.KillSwitch{Blocking: true}
	a.ControlProblem = &protocol.ControlProblem{Reason: dirty, Since: 1}
	a.Reach = &protocol.Reach{State: name, Reason: dirty}
	a.Settings = &protocol.Settings{Strict: true, OpenPorts: "privatedetail, udp:1"}
	a.ReachStopped = &protocol.ReachStopped{Reason: dirty, NotSaved: dirty}
	a.Health = []protocol.Health{{Code: name, Severity: name, Title: dirty, Text: dirty}}
	a.Taildrop = &protocol.Taildrop{
		Folder: home, Problem: dirty, Waiting: 2,
		Incoming: []protocol.IncomingFile{{Name: name, From: name, Size: -1, Received: 3}},
		Received: []protocol.ReceivedFile{{Name: name, From: name, Path: home + "/x", Error: dirty, Note: dirty, At: 1}},
		Sends:    []protocol.Send{{Name: "old"}, {Name: name, NodeName: name, State: name, Error: dirty, Reason: dirty}},
	}

	var refuse atomic.Bool
	l := &mcpLayer{t: t, accounts: accounts}
	l.answer = func(r protocol.Request) (any, *protocol.Error, bool) {
		if refuse.Load() {
			return nil, &protocol.Error{Code: protocol.CodeState, Message: dirty}, true
		}
		switch r.Method {
		case protocol.MethodAccountTraffic:
			return protocol.Traffic{Devices: []protocol.DeviceTraffic{
				{ID: "n1", Path: protocol.PathDirect, Addr: "203.0.113.7:41641", Rx: 5},
				{ID: "n2", Path: protocol.PathRelay, Addr: name},
			}}, nil, true
		case protocol.MethodAccountSuggest:
			return nil, &protocol.Error{Code: name, Message: dirty}, true
		case protocol.MethodAccountLive:
			return protocol.Live{
				At: 1, Wanted: true, Process: name, State: name, Started: 1, Problem: dirty,
				Network: &protocol.LiveNetwork{Relay: name, Direct: 2, Rx: 5},
			}, nil, true
		case protocol.MethodAccountExposure:
			const private = "privatedetail"
			return protocol.Exposure{
				ServeProblem: dirty, NodeProblem: dirty,
				Serve: &protocol.Serve{Host: private, PausedProblem: private, Entries: []protocol.ServeEntry{{
					Address: private, Listen: name, Kind: name, Target: private, Port: 443, Host: private, Path: private,
					Internet: true, OwnProxy: true, Fixed: private, Cert: private, Service: name,
				}}, Paused: []protocol.PausedServe{{Entry: protocol.ServeEntry{Address: private, Target: private}}},
					Services: &protocol.HostedServices{List: []protocol.HostedService{{Name: private, IPs: []string{"100.64.9.9"}}}}},
				Node: &protocol.ExposedNode{Routes: []string{"198.18.0.0/15"}, RoutesWaiting: []string{"198.18.0.0/15"}, More: []string{name}},
			}, nil, true
		case protocol.MethodAccountLock:
			device := protocol.LockDevice{ID: "n7", Name: name, IPs: []string{"100.64.9.9"}, Key: "nodekey:privatedetail"}
			return protocol.Lock{
				State: protocol.LockOn, Key: "tlpub:privatedetail", NodeKey: "nodekey:privatedetail",
				Keys: []protocol.LockKey{{Key: "tlpub:privatedetail"}}, Waiting: []protocol.LockDevice{device},
				Refused: []protocol.LockDevice{device}, More: 3,
			}, nil, true
		case protocol.MethodCheck:
			return protocol.CheckResult{Checks: []protocol.Check{
				{Name: "fine", State: protocol.CheckOK, Text: "fine"},
				{Name: name, State: protocol.CheckProblem, Code: name, Text: dirty, Advice: dirty, Account: "a1", Args: map[string]string{"path": dirty}},
			}}, nil, true
		}
		return protocol.LogsResult{Lines: []protocol.LogLine{
			{Text: "rawsecret", Hidden: "shown"}, {Text: dirty}, {Text: "normal"},
		}, Unfinished: &protocol.LogLine{Text: "rawsecret", Hidden: dirty}}, nil, true
	}
	root := t.TempDir()
	l.serve(root)
	m, _ := startMCP(t, root)
	m.initialize()

	// What is needed is still there.
	list := m.call("list_accounts", `{}`)
	wantAt(t, list, "me@example.com", "result", "accounts", 0, "user")
	wantAt(t, list, "100.64.0.1", "result", "accounts", 0, "address")
	wantAt(t, list, "selected", "result", "accounts", 0, "exit_node", "status")
	wantAt(t, list, "online", "result", "accounts", 0, "exit_node", "device")
	wantAt(t, list, true, "result", "accounts", 0, "own_control_server")
	wantAt(t, m.call("check_setup", `{}`), "problem", "result", "checks", 0, "state")
	about := func(answer any) any {
		t.Helper()
		wantAt(t, answer, "a1", "account", "id")
		return answer
	}
	wantAt(t, about(m.call("get_health", `{"account":"a1"}`)), "cannot be reached", "result", "control_server", "state")
	devices := about(m.call("list_devices", `{"account":"a1"}`))
	wantAt(t, devices, "n1", "result", "devices", 1, "id")
	wantAt(t, devices, "100.64.0.2", "result", "devices", 1, "addresses", 0)
	exits := about(m.call("get_exit_nodes", `{"account":"a1"}`))
	wantAt(t, exits, "unknown", "result", "suggestion", "status")
	if at(exits, "result", "suggestion", "reason") == nil {
		t.Error("there is no reason why nothing is suggested")
	}
	protection := about(m.call("get_exit_node_protection", `{"account":"a1"}`))
	wantAt(t, protection, true, "result", "kill_switch")
	wantAt(t, protection, float64(2), "result", "options_of_the_kill_switch", "allowed_networks")
	path := about(m.call("get_device_path", `{"account":"a1","device":"n1"}`))
	wantAt(t, path, "direct", "result", "path")
	wantAt(t, path, float64(5), "result", "received_bytes")
	about(m.call("get_device_path", `{"account":"a1","device":"n2"}`))
	files := about(m.call("list_file_transfers", `{"account":"a1"}`))
	wantAt(t, files, float64(4), "result", "page", "total")
	wantAt(t, files, "outgoing", "result", "files", 1, "direction")
	wantAt(t, files, "old", "result", "files", 2, "name")
	logs := about(m.call("read_logs", `{"account":"a1"}`))
	wantAt(t, logs, "shown", "result", "lines", 0)
	wantAt(t, logs, "normal", "result", "lines", 2)
	layer := m.call("read_logs", `{"log":"layer"}`)
	wantAt(t, layer, "layer", "result", "log")
	wantAt(t, layer, nil, "account")
	live := about(m.call("get_live_state", `{"account":"a1"}`))
	wantAt(t, live, true, "result", "user_wants_it_to_run")
	wantAt(t, live, float64(2), "result", "network", "devices_reached_directly")
	exposure := about(m.call("get_exposure", `{"account":"a1"}`))
	wantAt(t, exposure, float64(443), "result", "shared", 0, "port")
	wantAt(t, exposure, "the internet", "result", "shared", 0, "who_can_reach_it")
	wantAt(t, exposure, float64(1), "result", "device", "subnets_that_are_not_active")
	wantAt(t, exposure, float64(2), "result", "proxies_and_ports", "ports_that_stay_open")
	wantAt(t, exposure, false, "result", "proxies_and_ports", "in_force")
	lock := about(m.call("get_tailnet_lock", `{"account":"a1"}`))
	wantAt(t, lock, float64(1), "result", "trusted_keys")
	wantAt(t, lock, "n7", "result", "locked_out", 0, "id")
	wantAt(t, lock, float64(2), "result", "page", "total")

	refuse.Store(true)
	for _, tool := range []string{"get_live_state", "get_exposure", "get_tailnet_lock"} {
		about(m.fails(tool, `{"account":"a1"}`, "not_possible_now", 0))
	}
	about(m.fails("get_device_path", `{"account":"a1","device":"n1"}`, "not_possible_now", 0))
	m.fails("get_health", `{"account":"tskey-auth-keysecret"}`, "unknown_account", 3)
	m.close()
	for _, s := range secrets {
		if all := m.all.String(); strings.Contains(all, s) {
			at := strings.Index(all, s)
			t.Errorf("%q is in the output: …%s", s, all[max(0, at-200):at+len(s)])
		}
	}
}

func TestMCPAccounts(t *testing.T) {
	root := t.TempDir()
	(&mcpLayer{t: t, accounts: mcpNetwork(
		protocol.Node{ID: "n1", Name: "twin.example"}, protocol.Node{ID: "n2", Name: "TWIN.other"},
	)}).serve(root)
	m, _ := startMCP(t, root)
	m.initialize()
	needed := 0
	for _, tool := range m.list() {
		if at(tool, "inputSchema", "properties", "account") != nil {
			args := `{}`
			if at(tool, "inputSchema", "required") != nil {
				args = `{"device":"n1"}`
			}
			m.fails(fmt.Sprint(at(tool, "name")), args, "account_needed", 3)
			needed++
		}
	}
	if needed < 10 {
		t.Errorf("only %d tools need an account", needed)
	}
	answer := m.fails("get_health", `{"account":"work"}`, "ambiguous_account", 2)
	wantAt(t, answer, "a2", "error", "choices", 0, "id")
	m.fails("get_health", `{"account":"Home"}`, "unknown_account", 3)
	m.fails("read_logs", `{"log":"layer","account":"home"}`, "invalid_arguments", 0)
	wantAt(t, m.call("get_health", `{"account":"home"}`), "a1", "account", "id")
	answer = m.fails("get_device_path", `{"account":"home","device":"twin"}`, "ambiguous_device", 2)
	wantAt(t, answer, "a1", "account", "id")
	m.fails("get_device_path", `{"account":"home","device":"none"}`, "unknown_device", 0)

	// Unknown is neither off nor empty.
	wantAt(t, m.fails("list_devices", `{"account":"a2"}`, "account_stopped", 0), "a2", "account", "id")
	m.fails("get_exit_nodes", `{"account":"a2"}`, "account_stopped", 0)
	m.fails("list_file_transfers", `{"account":"a2"}`, "not_known_now", 0)
	health := m.call("get_health", `{"account":"a2"}`)
	wantAt(t, health, false, "result", "tailscaled_answers")
	wantAt(t, health, nil, "result", "warnings")
	wantAt(t, health, nil, "result", "page", "total")
	wantAt(t, health, "unknown", "result", "control_server", "state")
	wantAt(t, m.call("get_health", `{"account":"a1"}`), float64(0), "result", "page", "total")
	protection := m.call("get_exit_node_protection", `{"account":"a2"}`)
	wantAt(t, protection, true, "result", "kill_switch")
	wantAt(t, protection, "unknown", "result", "now")
	wantAt(t, protection, "unknown", "result", "exit_node", "status")
	wantAt(t, m.call("get_exit_node_protection", `{"account":"a3"}`), "off", "result", "now")
	wantAt(t, m.call("get_exit_node_protection", `{"account":"a1"}`), "none", "result", "exit_node", "status")
	m.close()
}

// Every entry can be had, and none twice.
func TestMCPPages(t *testing.T) {
	const devices = 450
	var peers []protocol.Node
	for n := range devices {
		peers = append(peers, protocol.Node{ID: fmt.Sprintf("n%d", n+1), Name: fmt.Sprintf("device-%d.", n+1) + strings.Repeat("é", 500), Online: n%2 == 0})
	}
	// The layer's log has 12 lines in two parts, and one that is not finished.
	var lines []protocol.LogLine
	for n := range 12 {
		lines = append(lines, protocol.LogLine{Text: fmt.Sprintf("line %d", n)})
	}
	pos := func(offset int64) protocol.LogPos { return protocol.LogPos{File: "f", Offset: offset} }
	l := &mcpLayer{t: t, accounts: mcpNetwork(peers...)[:1]}
	l.answer = func(r protocol.Request) (any, *protocol.Error, bool) {
		var p protocol.LogsParams
		if err := json.Unmarshal(r.Params, &p); err != nil || p.ID != "a1" {
			t.Errorf("%s: %v", r.Params, err)
		}
		switch {
		case p.Before == nil:
			return protocol.LogsResult{Lines: lines[5:], Unfinished: &protocol.LogLine{Text: "line 12"}, Start: pos(50), End: pos(120), More: true}, nil, true
		case *p.Before == pos(120):
			return protocol.LogsResult{Lines: lines[5:], Start: pos(50), End: pos(120), More: true}, nil, true
		case *p.Before == pos(50):
			return protocol.LogsResult{Lines: lines[:5], Start: pos(0), End: pos(50)}, nil, true
		}
		return protocol.LogsResult{Gap: true}, nil, true
	}
	root := t.TempDir()
	l.serve(root)
	m, _ := startMCP(t, root)
	m.initialize()

	seen := 0
	for offset, pages := 0, 0; ; pages++ {
		answer := m.call("list_devices", fmt.Sprintf(`{"limit":200,"offset":%d}`, offset))
		wantAt(t, answer, float64(devices+1), "result", "page", "total") // this computer too
		list, _ := at(answer, "result", "devices").([]any)
		for _, d := range list {
			wantAt(t, d, fmt.Sprintf("n%d", seen), "id")
			name, _ := at(d, "name").(string)
			if seen > 0 && !strings.HasSuffix(name, mcpCut) {
				t.Fatalf("the name is not cut: %q", name)
			}
			seen++
		}
		if b := must(json.Marshal(list)); len(b) > mcpMaxList+2 || len(list) == 0 {
			t.Fatalf("%d entries have %d bytes", len(list), len(b))
		}
		next, more := at(answer, "result", "page", "next_offset").(float64)
		if left, _ := at(answer, "left_out").([]any); len(left) == 0 {
			t.Error("the answer does not say what is left out")
		}
		if !more {
			break
		}
		if offset = int(next); offset != seen || pages > devices {
			t.Fatalf("the next offset is %d after %d entries", offset, seen)
		}
	}
	if seen != devices+1 {
		t.Errorf("got %d devices, want %d", seen, devices+1)
	}
	wantAt(t, m.call("list_devices", `{"name":"DEVICE-45","limit":1}`), float64(2), "result", "page", "total") // 45 and 450
	wantAt(t, m.call("list_devices", `{"online":false}`), float64(devices/2), "result", "page", "total")
	wantAt(t, m.call("list_devices", `{"offset":1000}`), nil, "result", "page", "next_offset")

	var got []string
	before := ""
	for range 20 {
		answer := m.call("read_logs", fmt.Sprintf(`{"lines":3,"before":%q}`, before))
		list, _ := at(answer, "result", "lines").([]any)
		var part []string
		for _, line := range list {
			part = append(part, fmt.Sprint(line))
		}
		got = append(part, got...)
		if before, _ = at(answer, "result", "next_before").(string); before == "" {
			break
		}
	}
	var want []string
	for n := range 13 {
		want = append(want, fmt.Sprintf("line %d", n))
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	for _, place := range []string{"x", "-1-50-f", "0--1-f", "0-50-", "0-99999999999999999999-f"} {
		m.fails("read_logs", fmt.Sprintf(`{"before":%q}`, place), "invalid_arguments", 0)
	}
	m.fails("read_logs", `{"before":"0-7-old"}`, "log_rotated", 0)
	m.close()
}

// The program itself, as a client starts it.
func TestMCPProgram(t *testing.T) {
	integ.Need(t)
	root := t.TempDir()
	(&mcpLayer{t: t, accounts: mcpNetwork()}).serve(root)
	ctx, cancel := context.WithTimeout(t.Context(), mcpTestLimit)
	defer cancel()
	c := exec.CommandContext(ctx, layertest.CLI, "mcp", "--root", root)
	var errOut bytes.Buffer
	c.Stderr = &errOut
	in := must(c.StdinPipe())
	out := bufio.NewScanner(must(c.StdoutPipe()))
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	for _, step := range [][2]string{
		{`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`, `"2025-06-18"`},
		{`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"list_accounts"}}`, `me@example.com`},
	} {
		if _, err := io.WriteString(in, step[0]+"\n"); err != nil {
			t.Error(err)
		}
		if !out.Scan() || !strings.Contains(out.Text(), step[1]) {
			t.Errorf("%s: got %q, %v", step[0], out.Text(), out.Err())
		}
	}
	in.Close()
	if out.Scan() {
		t.Errorf("there is more output: %q", out.Text())
	}
	if err := c.Wait(); err != nil || errOut.Len() > 0 {
		t.Errorf("it ended with %v: %s", err, &errOut)
	}
}
