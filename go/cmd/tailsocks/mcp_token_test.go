package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// noTools wants that tools/list has no tool and says why.
func (m *mcpClient) noTools(why string) {
	m.t.Helper()
	m.send(`{"jsonrpc":"2.0","id":"list","method":"tools/list"}`)
	if r := m.next(); r.Error == nil || r.Error.Code != rpcNoAccess || !strings.Contains(strings.ToLower(r.Error.Message), why) {
		m.t.Errorf("tools/list without access: %+v, %s", r.Error, r.Result)
	}
}

// What somebody sees who used it before there were tokens.
func TestMCPNeedsToken(t *testing.T) {
	root := t.TempDir()
	l := &mcpLayer{t: t, accounts: mcpNetwork()}
	l.serve(root)
	mcpUse(t, "")
	m, _ := startMCP(t, root)
	m.initialize()
	for _, token := range []string{"", mcpWrongToken, "not-a-token", l.token.Token[:20]} {
		mcpUse(t, token)
		m.noTools("create a token in tailsocks")
		answer := m.fails("list_accounts", `{}`, protocol.CodeAgentToken, 0)
		text := fmt.Sprint(at(answer, "error", "message"))
		for _, part := range []string{"Settings", "TAILSOCKS_MCP_TOKEN", "TAILSOCKS_MCP_TOKEN_FILE"} {
			if !strings.Contains(text, part) {
				t.Errorf("it does not say how to get a token: %s", text)
			}
		}
	}
	// A new one is used at once, and so is its end.
	mcpUse(t, l.token.Token)
	m.call("list_accounts", `{}`)
	if err := l.keeper.Revoke(l.token.ID); err != nil {
		t.Fatal(err)
	}
	m.fails("list_accounts", `{}`, protocol.CodeAgentToken, 0)
	m.noTools("deleted")
	if all := m.all.String(); strings.Contains(all, protocol.AgentTokenPrefix) || strings.Contains(all, "not-a-token") {
		t.Errorf("a part of a token is in the output: %s", all)
	}
	m.close()
}

// Nothing is done through a layer that does not know tokens.
func TestMCPOldLayer(t *testing.T) {
	root := t.TempDir()
	l := &mcpLayer{t: t, accounts: mcpNetwork(), old: true}
	l.serve(root) // it fails the test if it is asked for anything
	m, _ := startMCP(t, root)
	m.initialize()
	m.noTools("too old")
	answer := m.fails("list_accounts", `{}`, "layer_old", 0)
	if strings.Contains(fmt.Sprint(answer), "me@example.com") {
		t.Errorf("an old layer shows something: %v", answer)
	}
	m.close()
	var out, errOut bytes.Buffer
	if code := run(t.Context(), []string{"--root", root, "mcp", "--check"}, nil, &out, &errOut); code == 0 || !strings.Contains(out.String(), "too old") {
		t.Errorf("%d: %s%s", code, &out, &errOut)
	}
}

func TestMCPTokenFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "token")
	use := func(content string, mode os.FileMode) (string, string, error) {
		t.Helper()
		if err := errors.Join(os.WriteFile(path, []byte(content), 0o600), os.Chmod(path, mode)); err != nil {
			t.Fatal(err)
		}
		return mcpToken()
	}
	t.Setenv("TAILSOCKS_MCP_TOKEN", "")
	t.Setenv("TAILSOCKS_MCP_TOKEN_FILE", path)
	if _, _, err := mcpToken(); err == nil || strings.Contains(err.Error(), path) {
		t.Errorf("without the file: %v", err)
	}
	if token, warning, err := use(mcpWrongToken+"\r\n", 0o600); token != mcpWrongToken || warning != "" || err != nil {
		t.Errorf("a good file: %d characters, %q, %v", len(token), warning, err)
	}
	if runtime.GOOS != "windows" { // it is used, but the user is told
		for _, mode := range []os.FileMode{0o640, 0o604, 0o620} {
			if token, warning, err := use(mcpWrongToken, mode); token != mcpWrongToken || !strings.Contains(warning, "chmod 600") || err != nil {
				t.Errorf("%o: %d characters, %q, %v", mode, len(token), warning, err)
			}
		}
	}
	for _, content := range []string{"", "secretcontent", mcpWrongToken + "0", mcpWrongToken + " " + mcpWrongToken} {
		if token, _, err := use(content, 0o600); token != "" || err == nil || strings.Contains(err.Error(), "secretcontent") || strings.Contains(err.Error(), "0a0a") {
			t.Errorf("%d characters: %d, %v", len(content), len(token), err)
		}
	}
	t.Setenv("TAILSOCKS_MCP_TOKEN_FILE", t.TempDir())
	if _, _, err := mcpToken(); err == nil || !strings.Contains(err.Error(), "not a normal file") {
		t.Errorf("a folder: %v", err)
	}
	t.Setenv("TAILSOCKS_MCP_TOKEN", mcpWrongToken)
	if _, _, err := mcpToken(); err == nil || !strings.Contains(err.Error(), "both") || strings.Contains(err.Error(), "0a0a") {
		t.Errorf("both: %v", err)
	}
}

// Not even a valid token works as an argument, and it is never repeated.
func TestMCPTokenArgument(t *testing.T) {
	root := t.TempDir()
	mcpUse(t, "")
	for _, args := range [][]string{
		{"mcp", "--token", "secretvalue"}, {"mcp", "--token=secretvalue"}, {"mcp", "-token", "secretvalue"},
		{"mcp", mcpWrongToken}, {"mcp", "--check", strings.ToUpper(mcpWrongToken)}, {"mcp", "--other=" + mcpWrongToken},
		{"--token", mcpWrongToken, "mcp"}, {"--root", mcpWrongToken, "mcp"},
	} {
		var out, errOut bytes.Buffer
		code := run(context.Background(), append([]string{"--root", root}, args...), strings.NewReader(""), &out, &errOut)
		text := out.String() + errOut.String()
		if code != exitUsage || !strings.Contains(text, "must not be an argument") || !strings.Contains(text, "TAILSOCKS_MCP_TOKEN") ||
			strings.Contains(text, "secretvalue") || strings.Contains(strings.ToLower(text), "0a0a") {
			t.Errorf("%d: %d: %s", len(args), code, text)
		}
	}
	// CONTROL: without one it starts, and ends with its input.
	if code := run(context.Background(), []string{"--root", root, "mcp"}, strings.NewReader(""), new(bytes.Buffer), new(bytes.Buffer)); code != 0 {
		t.Errorf("without a token as an argument: %d", code)
	}
}

func TestMCPCheck(t *testing.T) {
	root := t.TempDir()
	check := func(want int, parts ...string) {
		t.Helper()
		var out, errOut bytes.Buffer
		code := run(t.Context(), []string{"--root", root, "mcp", "--check"}, nil, &out, &errOut)
		text := out.String() + errOut.String()
		for _, part := range parts {
			if !strings.Contains(text, part) {
				t.Errorf("no %q in: %s", part, text)
			}
		}
		if code != want || strings.Contains(text, protocol.AgentTokenPrefix) {
			t.Errorf("%d, want %d: %s", code, want, text)
		}
	}
	mcpUse(t, "")
	check(exitFailed, "there is no token", "TailSocks is off")
	l := &mcpLayer{t: t, accounts: mcpNetwork()}
	l.serve(root)
	check(0, `"test" is valid`, `level "read"`, "all accounts", "never expires", "Everything works")
	mcpUse(t, mcpWrongToken)
	check(exitFailed, "wrong, or the user has deleted it")
	mcpUse(t, "")
	check(exitFailed, "there is no token", "it runs")
}
