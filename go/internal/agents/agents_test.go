package agents

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/integ"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// fakeHost has two accounts. during runs inside of each call of a tool.
type fakeHost struct {
	calls  []string
	during func()

	// For changes, see change_test.go.
	accounts      []protocol.Account
	tailcat       *protocol.Tailcat
	params        []string
	turns         int
	free          bool // a change was made without its turn
	busy          bool
	generation    uint64
	atTurn        func()
	err           error
	logs          []protocol.LogLine
	exposure      protocol.Exposure
	driveShares   protocol.DriveShares
	driveList     protocol.DriveList
	servePlan     protocol.ServePlan
	drivePlan     protocol.DriveSharePlan
	tailcatPlan   protocol.TailcatPlan
	nodeOptions   protocol.NodeOptions
	networks      protocol.Networks
	adminProfiles protocol.AdminProfiles
	adminPolicy   protocol.AdminPolicy
}

func (h *fakeHost) Turn(context.Context, string) (func(), bool) {
	if h.busy {
		return nil, false
	}
	h.turns++
	if h.atTurn != nil {
		h.atTurn()
	}
	return func() { h.turns-- }, true
}

func (h *fakeHost) Generation(string) uint64 { return h.generation }

func (h *fakeHost) Tailcat() *protocol.Tailcat { return h.tailcat }

func (h *fakeHost) Accounts() []protocol.Account {
	if h.accounts != nil {
		return slices.Clone(h.accounts)
	}
	return []protocol.Account{
		{ID: "a1", Name: "home", Process: protocol.ProcessRunning, State: "Running", User: "first@example.com"},
		{ID: "a2", Name: "work", Process: protocol.ProcessRunning, State: "Running", User: "second@example.com"},
	}
}

func (h *fakeHost) Call(_ context.Context, method string, params any) (any, error) {
	h.calls = append(h.calls, method)
	b, _ := json.Marshal(params)
	h.params = append(h.params, string(b))
	h.free = h.turns == 0
	if h.during != nil {
		h.during()
	}
	if h.err != nil {
		return nil, h.err
	}
	switch method {
	case protocol.MethodAccountLive:
		return protocol.Live{Process: "secretstate"}, nil
	case protocol.MethodTaildropSend:
		return protocol.TaildropSendResult{Sends: []string{"S1"}}, nil
	case protocol.MethodCheck:
		return protocol.CheckResult{Checks: []protocol.Check{
			{Name: "all", State: protocol.CheckOK, Text: "about everything"}, {Name: "one", State: protocol.CheckOK, Account: "a1"},
			{Name: "two", State: protocol.CheckOK, Account: "a2"},
		}}, nil
	case protocol.MethodAccountExposure:
		return h.exposure, nil
	case protocol.MethodAccountServePlan:
		return h.servePlan, nil
	case protocol.MethodDriveSharePlan:
		return h.drivePlan, nil
	case protocol.MethodTailcatAsk:
		return h.tailcatPlan, nil
	case protocol.MethodDriveShares:
		return h.driveShares, nil
	case protocol.MethodDriveList:
		return h.driveList, nil
	case protocol.MethodNodeOptions:
		return h.nodeOptions, nil
	case protocol.MethodAccountNetworks:
		return h.networks, nil
	case protocol.MethodAdminProfiles:
		return h.adminProfiles, nil
	case protocol.MethodAdminPolicyRead:
		return h.adminPolicy, nil
	}
	return protocol.LogsResult{Lines: h.logs}, nil
}

func exists(id string) bool { return id == "a1" || id == "a2" }

func code(err error) string {
	var p *protocol.Error
	if errors.As(err, &p) {
		return p.Code
	}
	return ""
}

func create(t *testing.T, k *Keeper, p protocol.AgentCreateParams) protocol.AgentCreated {
	t.Helper()
	if p.Name == "" {
		p.Name = "agent"
	}
	if p.Level == "" {
		p.Level = protocol.AgentRead
	}
	out, err := k.Create(p, exists)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// call returns the code of the error, or "".
func call(k *Keeper, h *fakeHost, secret, tool, args string) (code, text string) {
	r := k.Call(context.Background(), nil, h, protocol.AgentCallParams{Token: secret, Tool: tool, Arguments: json.RawMessage(args)})
	var answer struct {
		Error *failure `json:"error"`
	}
	if err := json.Unmarshal([]byte(r.Text), &answer); err != nil {
		return "not JSON", r.Text
	}
	if answer.Error == nil {
		return "", r.Text
	}
	return answer.Error.Code, r.Text
}

func want(t *testing.T, k *Keeper, secret, wanted string) {
	t.Helper()
	h := &fakeHost{}
	got, text := call(k, h, secret, "get_live_state", `{"account":"a1"}`)
	if got != wanted {
		t.Errorf("the call: %q, want %q: %s", got, wanted, text)
	}
	if (wanted == "") != (len(h.calls) == 1) {
		t.Errorf("%q: the layer was asked for %q", wanted, h.calls)
	}
	if _, err := k.List(secret); code(err) != wanted {
		t.Errorf("the list: %v, want %q", err, wanted)
	}
}

// Nothing works without a valid token, not even the list of the tools.
func TestToken(t *testing.T) {
	root := t.TempDir()
	k := Open(root, func() {})
	want(t, k, "", protocol.CodeAgentToken) // also without any token
	one := create(t, k, protocol.AgentCreateParams{})
	if len(one.Token) != len(protocol.AgentTokenPrefix)+64 {
		t.Errorf("the token has %d characters", len(one.Token))
	}
	want(t, k, one.Token, "")
	want(t, k, "", protocol.CodeAgentToken)
	want(t, k, one.Token[:len(one.Token)-1], protocol.CodeAgentToken)
	want(t, k, one.Token+"0", protocol.CodeAgentToken)
	want(t, k, hashOf(one.Token), protocol.CodeAgentToken) // what the file has
	if two := create(t, k, protocol.AgentCreateParams{Name: "two"}); two.Token == one.Token || two.ID == one.ID {
		t.Error("two tokens are the same")
	}

	// The same after a restart, and only the hash is there.
	want(t, Open(root, func() {}), one.Token, "")
	for _, name := range []string{"agents.json", "agents-journal.json"} {
		b, err := os.ReadFile(filepath.Join(root, name))
		if err != nil || strings.Contains(string(b), one.Token[len(protocol.AgentTokenPrefix):]) {
			t.Errorf("%s: %v, %s", name, err, b)
		}
		info, err := os.Stat(filepath.Join(root, name))
		if err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
			t.Errorf("%s: %v, %v", name, info.Mode(), err)
		}
	}
	for _, v := range []any{k.Page(), k.View()} {
		b, err := json.Marshal(v)
		if err != nil || strings.Contains(string(b), one.Token) || strings.Contains(string(b), hashOf(one.Token)) {
			t.Errorf("%T has a part of the token: %v, %s", v, err, b)
		}
	}
	if err := k.Revoke(one.ID); err != nil {
		t.Fatal(err)
	}
	want(t, k, one.Token, protocol.CodeAgentToken)
	want(t, Open(root, func() {}), one.Token, protocol.CodeAgentToken)
	if err := k.End(); err != nil || k.View().Tokens != 0 {
		t.Errorf("%v, %+v", err, k.View())
	}
}

// It stays expired, also if the clock goes back.
func TestExpired(t *testing.T) {
	root := t.TempDir()
	k := Open(root, func() {})
	now := time.Unix(1_790_000_000, 0)
	k.now = func() time.Time { return now }
	one := create(t, k, protocol.AgentCreateParams{Lifetime: 60})
	want(t, k, one.Token, "")
	now = now.Add(60 * time.Second)
	want(t, k, one.Token, protocol.CodeAgentToken)
	now = now.Add(-time.Hour)
	want(t, k, one.Token, protocol.CodeAgentToken)
	k = Open(root, func() {})
	k.now = func() time.Time { return now }
	want(t, k, one.Token, protocol.CodeAgentToken)
	if p := k.Page(); len(p.Tokens) != 1 || !p.Tokens[0].Expired {
		t.Errorf("the page: %+v", p.Tokens)
	}
}

// What happens to the token while a tool runs counts for its answer: none of
// what it has read leaves, not even the name of the account.
func TestDuringACall(t *testing.T) {
	for name, tt := range map[string]struct {
		change func(k *Keeper, one protocol.AgentCreated) error
		code   string
	}{
		"revoked": {func(k *Keeper, one protocol.AgentCreated) error { return k.Revoke(one.ID) }, protocol.CodeAgentToken},
		"all":     {func(k *Keeper, _ protocol.AgentCreated) error { return k.End() }, protocol.CodeAgentToken},
		"expired": {func(k *Keeper, _ protocol.AgentCreated) error {
			k.now = func() time.Time { return time.Now().Add(time.Hour) }
			return nil
		}, protocol.CodeAgentToken},
		"other account": {func(k *Keeper, one protocol.AgentCreated) error {
			return k.Change(protocol.AgentChangeParams{ID: one.ID, Rev: 1, Accounts: &[]string{"a2"}}, exists)
		}, "token_changed"},
	} {
		k := Open(t.TempDir(), func() {})
		one := create(t, k, protocol.AgentCreateParams{Lifetime: 60})
		h := &fakeHost{during: func() {
			if err := tt.change(k, one); err != nil {
				t.Error(err)
			}
		}}
		got, text := call(k, h, one.Token, "get_live_state", `{"account":"a1"}`)
		if got != tt.code || len(h.calls) != 1 || strings.Contains(text, "secretstate") || strings.Contains(text, "home") || strings.Contains(text, `"a1"`) {
			t.Errorf("%s: %q after %q: %s", name, got, h.calls, text)
		}
	}
}

// Other accounts do not exist for a token, also not in errors and checks.
func TestAccounts(t *testing.T) {
	k := Open(t.TempDir(), func() {})
	one := create(t, k, protocol.AgentCreateParams{Accounts: []string{"a1", "a1"}})
	for _, args := range []string{`{"account":"a2"}`, `{"account":"work"}`, `{"account":"none"}`} {
		h := &fakeHost{}
		got, text := call(k, h, one.Token, "get_live_state", args)
		if got != "unknown_account" || len(h.calls) != 0 || strings.Contains(text, `"work"`) || strings.Contains(text, `"a2"`) {
			t.Errorf("%s: %q after %q: %s", args, got, h.calls, text)
		}
	}
	for _, tool := range []string{"list_accounts", "check_setup"} {
		got, text := call(k, &fakeHost{}, one.Token, tool, `{}`)
		if got != "" || !strings.Contains(text, `"a1"`) || strings.Contains(text, `"a2"`) ||
			strings.Contains(text, "second@") || strings.Contains(text, "about everything") {
			t.Errorf("%s: %q: %s", tool, got, text)
		}
	}
	h := &fakeHost{}
	if got, text := call(k, h, one.Token, "read_logs", `{"log":"layer"}`); got != "not_for_this_token" || len(h.calls) != 0 {
		t.Errorf("the log of the layer: %q after %q: %s", got, h.calls, text)
	}
	if got, text := call(k, &fakeHost{}, one.Token, "get_live_state", `{}`); got != "" || !strings.Contains(text, `"a1"`) {
		t.Errorf("the only account of the token: %q: %s", got, text)
	}
	// CONTROL: one for all accounts has both.
	all := create(t, k, protocol.AgentCreateParams{Name: "all"})
	if got, text := call(k, &fakeHost{}, all.Token, "check_setup", `{}`); got != "" || !strings.Contains(text, "about everything") || !strings.Contains(text, `"a2"`) {
		t.Errorf("%q: %s", got, text)
	}
	if _, err := k.Create(protocol.AgentCreateParams{Name: "x", Level: protocol.AgentRead, Accounts: []string{"a3"}}, exists); code(err) != protocol.CodeNotFound {
		t.Errorf("an account that does not exist: %v", err)
	}
}

// A token can only do more, or for longer, if the user has agreed to that, and
// only as the user has seen it.
func TestWider(t *testing.T) {
	k := Open(t.TempDir(), func() {})
	one := create(t, k, protocol.AgentCreateParams{Accounts: []string{"a1"}, Lifetime: 60})
	rev := func() int64 { return k.Page().Tokens[0].Rev }
	zero, longer, shorter, none, both := int64(0), int64(600), int64(30), []string{}, []string{"a1", "a2"}
	for name, p := range map[string]protocol.AgentChangeParams{
		"no end": {Lifetime: &zero}, "a later end": {Lifetime: &longer}, "all accounts": {Accounts: &none}, "one more": {Accounts: &both},
	} {
		p.ID, p.Rev = one.ID, rev()
		before := k.Page().Tokens[0]
		if err := k.Change(p, exists); code(err) != protocol.CodeBadRequest {
			t.Errorf("%s: %v", name, err)
		}
		after := k.Page().Tokens[0]
		if after.Rev != before.Rev || after.Expires != before.Expires || !slices.Equal(after.Accounts, before.Accounts) {
			t.Errorf("%s: %+v became %+v", name, before, after)
		}
	}
	if err := k.Change(protocol.AgentChangeParams{ID: one.ID, Rev: rev(), Lifetime: &shorter}, exists); err != nil {
		t.Errorf("less needs no question: %v", err)
	}
	p := protocol.AgentChangeParams{ID: one.ID, Rev: rev() - 1, Accounts: &none, Allow: true}
	if err := k.Change(p, exists); code(err) != protocol.CodeState {
		t.Errorf("an old question: %v", err)
	}
	p.Rev++
	if err := k.Change(p, exists); err != nil || len(k.Page().Tokens[0].Accounts) != 0 {
		t.Errorf("%v, %+v", err, k.Page().Tokens[0])
	}
	// An unknown level is from a newer version, and each known one is more.
	if !wider(token{Level: "newer"}, token{Level: protocol.AgentRead}) {
		t.Error("from an unknown level to a known one needs no question")
	}
	level := "newer"
	if err := k.Change(protocol.AgentChangeParams{ID: one.ID, Rev: rev(), Level: &level, Allow: true}, exists); code(err) != protocol.CodeBadRequest {
		t.Errorf("an unknown level: %v", err)
	}
}

// A file that cannot be read is not "no tokens", and not "all allowed".
func TestDamaged(t *testing.T) {
	hash := hashOf("x")
	for _, content := range []string{
		"", "{", "null", "[]", `{"version":2,"tokens":[]}`, `{"tokens":[]}`,
		`{"version":1,"tokens":[{"id":"t1","level":"read","sha256":""}]}`,
		`{"version":1,"tokens":[{"id":"t1","level":"","sha256":"` + hash + `"}]}`,
		`{"version":1,"tokens":[{"id":"t1","level":"read","accounts":[""],"sha256":"` + hash + `"}]}`,
		`{"version":1,"tokens":[{"id":"t1","level":"read","sha256":"` + hash + `"},{"id":"t1","level":"read","sha256":"` + hash + `"}]}`,
	} {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, "agents.json"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		k := Open(root, func() {})
		want(t, k, "x", protocol.CodeAgentStorage)
		want(t, k, "", protocol.CodeAgentStorage)
		if k.View().Problem == "" {
			t.Errorf("%q: nothing says that it cannot be read", content)
		}
		if _, err := k.Create(protocol.AgentCreateParams{Name: "x", Level: protocol.AgentRead}, exists); code(err) != protocol.CodeAgentStorage {
			t.Errorf("%q: a new token: %v", content, err)
		}
		if b, _ := os.ReadFile(filepath.Join(root, "agents.json")); string(b) != content {
			t.Errorf("%q became %q by itself", content, b)
		}
		if err := k.End(); err != nil || k.View().Problem != "" { // this always works
			t.Errorf("%q: %v, %+v", content, err, k.View())
		}
		want(t, k, create(t, k, protocol.AgentCreateParams{}).Token, "")
	}
	// CONTROL: a whole file with an unknown level can be read, but its token
	// may do nothing.
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "agents.json"), []byte(`{"version":1,"tokens":[{"id":"t1","level":"newer","sha256":"`+hash+`"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	h := &fakeHost{}
	if got, text := call(Open(root, func() {}), h, "x", "list_accounts", `{}`); got != "level_too_low" || len(h.calls) != 0 {
		t.Errorf("an unknown level: %q: %s", got, text)
	}
}

// What takes a right away is true at once and does not come back, also if no
// new file can be made.
func TestRevokeWithoutNewFile(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("NOT CHECKED: the folder cannot be made read-only here")
	}
	root := t.TempDir()
	k := Open(root, func() {})
	one := create(t, k, protocol.AgentCreateParams{})
	if err := os.Chmod(root, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(root, 0o700) })
	if _, err := k.Create(protocol.AgentCreateParams{Name: "two", Level: protocol.AgentRead}, exists); err == nil || k.View().Tokens != 1 {
		t.Errorf("a token that could not be saved exists: %v", err)
	}
	if err := k.Revoke(one.ID); err != nil {
		t.Errorf("the old file can be written over: %v", err)
	}
	want(t, k, one.Token, protocol.CodeAgentToken)
	want(t, Open(root, func() {}), one.Token, protocol.CodeAgentToken)
}

// If nothing can be written at all, the answer says what may come back.
func TestRevokeNotSaved(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("NOT CHECKED: the file cannot be made read-only here")
	}
	root := t.TempDir()
	k := Open(root, func() {})
	one := create(t, k, protocol.AgentCreateParams{})
	path := filepath.Join(root, "agents.json")
	if err := errors.Join(os.Chmod(path, 0o400), os.Chmod(root, 0o500)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(root, 0o700) })
	if err := k.Revoke(one.ID); err == nil || !strings.Contains(err.Error(), "may come back") || k.View().Unsaved == "" {
		t.Errorf("%v, %+v", err, k.View())
	}
	want(t, k, one.Token, protocol.CodeAgentToken)
	if err := os.Chmod(root, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := k.End(); err != nil || k.View().Unsaved != "" {
		t.Errorf("again: %v, %+v", err, k.View())
	}
	want(t, Open(root, func() {}), one.Token, protocol.CodeAgentToken)
}

// Once the new file is in place, it is true, also if it may not last. Then the
// answer or the page says that old rights may come back.
func TestNotDurable(t *testing.T) {
	root := t.TempDir()
	k := Open(root, func() {})
	one := create(t, k, protocol.AgentCreateParams{})
	k.replace = func(path string, b []byte) (bool, error) {
		replaced, err := account.WriteDurable(path, b)
		return replaced, errors.Join(err, errors.New("the folder could not be synced"))
	}
	two, err := k.Create(protocol.AgentCreateParams{Name: "two", Level: protocol.AgentRead}, exists)
	if err != nil || !strings.Contains(k.View().Unsaved, "power cut") {
		t.Errorf("a new token: %v, %+v", err, k.View())
	}
	for _, k := range []*Keeper{k, Open(root, func() {})} {
		want(t, k, two.Token, "")
	}
	if err := k.Revoke(one.ID); err == nil || !strings.Contains(err.Error(), "power cut") || !strings.Contains(k.View().Unsaved, "synced") {
		t.Errorf("a revoked one: %v, %+v", err, k.View())
	}
	want(t, k, one.Token, protocol.CodeAgentToken)
	k.replace = account.WriteDurable
	if err := k.Revoke(two.ID); err != nil || k.View().Unsaved != "" {
		t.Errorf("again: %v, %+v", err, k.View())
	}
}

// If the file can only be deleted, the tokens that are left end with the
// layer, and that is said.
func TestOnlyDeleted(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("NOT CHECKED: the file cannot be made read-only here")
	}
	root := t.TempDir()
	k := Open(root, func() {})
	one, two := create(t, k, protocol.AgentCreateParams{}), create(t, k, protocol.AgentCreateParams{Name: "two"})
	k.replace = func(string, []byte) (bool, error) { return false, errors.New("the disk is full") }
	if err := os.Chmod(k.path, 0o400); err != nil {
		t.Fatal(err)
	}
	if err := k.Revoke(one.ID); err == nil || !strings.Contains(k.View().Unsaved, "until TailSocks is restarted") ||
		strings.Contains(k.View().Unsaved, "may come back") {
		t.Errorf("%v, %+v", err, k.View())
	}
	want(t, k, two.Token, "")
	if _, err := os.Stat(k.path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the control: the file is still there: %v", err)
	}
	k.replace = account.WriteDurable
	name := "three"
	if err := k.Change(protocol.AgentChangeParams{ID: two.ID, Rev: 1, Name: &name}, exists); err != nil || k.View().Unsaved != "" {
		t.Errorf("saved again: %v, %+v", err, k.View())
	}
	want(t, Open(root, func() {}), two.Token, "")
}

// Each kind of secret that TailSocks has, as an error could repeat it. Every
// text of an answer goes through one of these three filters, and the log of
// the layer through read_logs.
func TestKindsOfSecrets(t *testing.T) {
	const random = "Zx7Qk2Vb9Lm4Rt6Yw1Pn8Sd3Hf5Jg0Kc7Bv2Nq9XzMe4"
	for kind, tt := range map[string]struct{ text, secret string }{
		"TailCat address":           {"tcomFw" + random, random},
		"TailCat pre-shared key":    {"psk:" + random, random},
		"TailCat private key":       {"privkey:" + random, random},
		"pairing link":              {"tsremote:1?c=918273&h=pc&n=nSelf", "918273"},
		"pairing code":              {`{"code":"918273"}`, "918273"},
		"code of a TV":              {"TSP2:0A1B2C3D4E5F", "0A1B2C3D4E5F"},
		"old code of a TV":          {"tsp1:0a1b2c3d4e5f", "0a1b2c3d4e5f"},
		"API token":                 {"tskey-api-kAbc1CNTRL-" + random, random},
		"OAuth secret":              {"tskey-client-kAbc1CNTRL-" + random, random},
		"auth key":                  {"tskey-auth-kAbc1CNTRL-short", "short"},
		"token of Headscale":        {"hskey-api-abcdefghijkl-short", "short"},
		"proxy with a password":     {"socks5://myname:mypassword@127.0.0.1:1080", "mypassword"},
		"login link":                {"https://login.tailscale.com/a/0f1e2d3c", "0f1e2d3c"},
		"login link without https":  {"login.tailscale.com/a/0f1e2d3c", "0f1e2d3c"},
		"login link of Headscale":   {"http://headscale.lan:8080/register/0f1e2d3c4b", "0f1e2d3c4b"},
		"token of an agent":         {protocol.AgentTokenPrefix + random, random},
		"header with a credential":  {"Authorization: Bearer opaquevalue", "opaquevalue"},
		"password of the WebDAV":    {"password=opaquevalue", "opaquevalue"},
		"private key of a Tailnet":  {"nlpriv:" + random, random},
		"pairing link in an answer": {`{"qr":"tsremote:1?c=918273&n=nSelf"}`, "918273"},
	} {
		k := Open(t.TempDir(), func() {})
		x := mcpText{hide: k.hide()}
		line := "it failed: " + tt.text + " (again)"
		if !strings.Contains(line, tt.secret) {
			t.Fatalf("%s: this checks nothing", kind)
		}
		for filter, f := range map[string]func(string) string{"name": x.name, "text": x.text, "log": x.logLine} {
			if got := f(line); strings.Contains(got, tt.secret) || !strings.Contains(got, "it failed") {
				t.Errorf("%s, %s: %q", kind, filter, got)
			}
		}
		one := create(t, k, protocol.AgentCreateParams{})
		h := &fakeHost{logs: []protocol.LogLine{{Text: line}}}
		if code, text := call(k, h, one.Token, "read_logs", `{"log":"layer"}`); code != "" || strings.Contains(text, tt.secret) || !strings.Contains(text, "it failed") {
			t.Errorf("%s in the log of the layer: %q, %s", kind, code, text)
		}
	}
}

// Each tool has exactly one class, and only calls what is on this list. No
// agent can reach the tokens, or the questions and secrets of TailSocks.
func TestTools(t *testing.T) {
	allowed := map[string]Class{
		protocol.MethodLogs: Read, protocol.MethodCheck: Read, protocol.MethodAccountTraffic: Read,
		protocol.MethodAccountSuggest: Read, protocol.MethodAccountLive: Read,
		protocol.MethodAccountExposure: Read, protocol.MethodAccountLock: Read,
		protocol.MethodDriveShares: Read, protocol.MethodDriveList: Read,
		protocol.MethodNodeOptions: Read, protocol.MethodAccountNetworks: Read,
		protocol.MethodAdminProfiles: Read, protocol.MethodAdminPolicyRead: Read,
	}
	// Moving one to a lower class gives agents something without a question.
	type action struct {
		class  Class
		method string
	}
	actions := map[string]action{
		"start_account":              {Risky, protocol.MethodAccountStart},
		"stop_account":               {Risky, protocol.MethodAccountStop},
		"connect_account":            {Risky, protocol.MethodAccountSet},
		"disconnect_account":         {Risky, protocol.MethodAccountSet},
		"select_exit_node":           {Risky, protocol.MethodAccountUseExitNode},
		"clear_exit_node":            {Risky, protocol.MethodAccountSet},
		"turn_on_kill_switch":        {Normal, protocol.MethodAccountOptions},
		"turn_off_kill_switch":       {Risky, protocol.MethodAccountOptions},
		"set_kill_switch_exceptions": {Risky, protocol.MethodAccountOptions},
		"set_network_options":        {Risky, protocol.MethodAccountPrefs},
		"block_incoming":             {Normal, protocol.MethodAccountPrefs},
		"allow_incoming":             {Risky, protocol.MethodAccountPrefs},
		"close_proxies_to_tailnet":   {Normal, protocol.MethodAccountSettings},
		"open_proxies_to_tailnet":    {Risky, protocol.MethodAccountSettings},
		"close_other_ports":          {Normal, protocol.MethodAccountSettings},
		"open_other_ports":           {Risky, protocol.MethodAccountSettings},
		"set_proxy_ports":            {Risky, protocol.MethodAccountPorts},
		"set_dns_servers":            {Risky, protocol.MethodAccountControl},
		"save_received_files":        {Normal, protocol.MethodTaildropSave},
		"send_file":                  {Risky, protocol.MethodTaildropSend},
		"ping_device":                {Normal, protocol.MethodAccountPing},
		"check_network":              {Normal, protocol.MethodAccountNetcheck},
		"look_up_name":               {Risky, protocol.MethodAccountDNSQuery},
		// Slice 3. The first method only looks (a plan of the layer), the last
		// one changes. All of them are Risky: none may be moved down.
		"set_serve":            {Risky, protocol.MethodAccountServePlan + " " + protocol.MethodAccountServeApply},
		"set_funnel":           {Risky, protocol.MethodAccountServePlan + " " + protocol.MethodAccountServeApply},
		"share_folder":         {Risky, protocol.MethodDriveSharePlan + " " + protocol.MethodDriveShareApply},
		"unshare_folder":       {Risky, protocol.MethodDriveShares + " " + protocol.MethodDriveShareApply},
		"start_tailcat":        {Risky, protocol.MethodTailcatAsk + " " + protocol.MethodTailcatStart},
		"stop_tailcat":         {Risky, protocol.MethodTailcatStop},
		"set_node_options":     {Risky, protocol.MethodNodeOptions + " " + protocol.MethodSetNodeOptions},
		"set_allowed_networks": {Risky, protocol.MethodAccountAllow},
	}
	names, used := map[string]bool{}, map[string]bool{}
	for _, tool := range mcpTools {
		if names[tool.Name] {
			t.Errorf("there are two tools %s", tool.Name)
		}
		names[tool.Name] = true
		if (tool.run != nil) == (tool.plan != nil) || (tool.Class == Read) != (tool.run != nil) {
			t.Errorf("%s of the class %q: it must either only read, or have a plan", tool.Name, tool.Class)
		}
		if tool.Annotations.ReadOnly != (tool.Class == Read) || tool.Annotations.Destructive != (tool.Class == Risky) {
			t.Errorf("%s of the class %q says %+v", tool.Name, tool.Class, tool.Annotations)
		}
		if tool.Class != Read {
			if got := (action{tool.Class, strings.Join(tool.calls, " ")}); got != actions[tool.Name] {
				t.Errorf("%s is %+v, want %+v", tool.Name, got, actions[tool.Name])
			}
			continue
		}
		for _, method := range tool.calls {
			used[method] = true
			if class, ok := allowed[method]; !ok || class != tool.Class {
				t.Errorf("%s may call %s", tool.Name, method)
			}
		}
	}
	for name := range actions {
		if !names[name] {
			t.Errorf("there is no tool %s", name)
		}
	}
	for method := range allowed {
		if !used[method] {
			t.Errorf("no tool calls %s", method)
		}
	}
	// A tool without a class may be used by nobody, and says the worst.
	may := func(level string, class Class) bool {
		ok, _ := allows(level, class)
		return ok
	}
	for _, l := range levels {
		if may(l.name, "") || may(l.name, "new") {
			t.Errorf("%s allows a tool without a class", l.name)
		}
	}
	worst := annotations("", false)
	if may("", Read) || may("newer", Read) || worst.ReadOnly || !worst.Destructive {
		t.Error("what is unknown is not refused")
	}
	// tools/list shows send_file only at levels that may use it.
	for _, level := range []string{protocol.AgentRead, protocol.AgentAsk, protocol.AgentNormal, protocol.AgentFull} {
		k := Open(t.TempDir(), func() {})
		one := create(t, k, protocol.AgentCreateParams{Name: level, Level: level, Allow: true})
		list, err := k.List(one.Token)
		if err != nil {
			t.Fatal(err)
		}
		has := strings.Contains(string(list.Tools), `"send_file"`)
		if has != (level != protocol.AgentRead) {
			t.Errorf("tools/list at %s: has send_file=%v", level, has)
		}
	}
}

// Every level with every class.
func TestLevels(t *testing.T) {
	const no, yes, ask = "no", "yes", "ask"
	for level, want := range map[string][3]string{
		protocol.AgentRead: {yes, no, no}, protocol.AgentAsk: {yes, ask, ask},
		protocol.AgentNormal: {yes, yes, ask}, protocol.AgentFull: {yes, yes, yes}, "newer": {no, no, no},
	} {
		for n, class := range []Class{Read, Normal, Risky} {
			ok, asks := allows(level, class)
			got := map[[2]bool]string{{false, false}: no, {true, true}: ask, {true, false}: yes}[[2]bool{ok, asks}]
			if got != want[n] {
				t.Errorf("%s with %s: %q, want %q", level, class, got, want[n])
			}
		}
	}
}

// A tool cannot call what it does not name, such as a new call.
func TestOnlyNamedCalls(t *testing.T) {
	for _, method := range []string{
		"new.method", protocol.MethodAccountStart, protocol.MethodAgentsCreate, protocol.MethodAgentsChange,
		protocol.MethodAccountProxyAuth, protocol.MethodManagedSet, protocol.MethodShutdown,
	} {
		h := &fakeHost{}
		q := &mcpQuery{ctx: t.Context(), host: h, tool: mcpTool{Name: "test", calls: []string{protocol.MethodAccountLive}}}
		if err := q.call(method, nil, nil); err == nil || len(h.calls) != 0 {
			t.Errorf("%s: %v, %q", method, err, h.calls)
		}
		if err := q.call(protocol.MethodAccountLive, nil, &protocol.Live{}); err != nil || len(h.calls) != 1 { // CONTROL
			t.Errorf("%v, %q", err, h.calls)
		}
	}
}

// The journal says who did what, and has nothing that the agent wrote.
func TestJournal(t *testing.T) {
	integ.Need(t)
	root := t.TempDir()
	k := Open(root, func() {})
	one := create(t, k, protocol.AgentCreateParams{})
	for range 3 {
		call(k, &fakeHost{}, one.Token, "get_live_state", `{"account":"a1"}`)
	}
	call(k, &fakeHost{}, one.Token, "get_live_state", `{"account":"privateargument"}`)
	call(k, &fakeHost{}, one.Token, "privatetool", `{}`)
	call(k, &fakeHost{}, "privatetoken", "privatetool", `{}`)
	for _, k := range []*Keeper{k, Open(root, func() {})} {
		p := k.Page()
		var got []string
		for _, e := range p.Events {
			got = append(got, strings.Join([]string{e.Name, e.Tool, e.Account, e.Result}, " "))
		}
		wanted := []string{" unknown  refused", "agent unknown  refused", "agent get_live_state  failed", "agent get_live_state a1 done"}
		if p.EventsProblem != "" || !slices.Equal(got, wanted) {
			t.Errorf("%s: %q", p.EventsProblem, got)
		}
		if last := p.Tokens[0].LastCall; last == nil || last.Tool != "unknown" {
			t.Errorf("the last call: %+v", last)
		}
	}
	if n := k.Page().Events[3].Count; n != 3 {
		t.Errorf("the same call counts as %d", n)
	}
	b, err := os.ReadFile(filepath.Join(root, "agents-journal.json"))
	if err != nil || strings.Contains(string(b), "private") {
		t.Errorf("the file: %v, %s", err, b)
	}

	// Reads and measurements push out no change, also after a restart, and
	// more changes push out none that has not ended.
	about := func(tool string) protocol.AgentEvent {
		return protocol.AgentEvent{Tool: tool, Result: protocol.AgentUnknown, Count: 1}
	}
	k.journal.begin(about("not ended"), true) // such as before a crash
	k.journal.finish(k.journal.begin(about("ended"), true), protocol.AgentDone)
	kept := func(when string, ended bool) {
		t.Helper()
		for _, k := range []*Keeper{k, Open(root, func() {})} {
			counts := map[string]int{}
			for _, e := range k.Page().Events {
				if counts[e.Tool]++; e.Tool == "not ended" && e.Result != protocol.AgentUnknown || e.Tool == "ended" && e.Result != protocol.AgentDone {
					t.Errorf("%s: %+v", when, e)
				}
			}
			if counts["not ended"] != 1 || (counts["ended"] == 1) != ended || len(k.Page().Events) > 2*maxEvents {
				t.Errorf("%s: the journal has %v", when, counts)
			}
		}
	}
	for n := range maxEvents + 10 { // two that are never the same as the last
		call(k, &fakeHost{}, one.Token, []string{"get_live_state", "list_accounts"}[n%2], `{"account":"a1"}`)
	}
	if n := len(k.Page().Events); n != maxEvents+2 {
		t.Errorf("%d events", n)
	}
	kept("after reads", true)
	for range maxEvents + 10 {
		k.journal.finish(k.journal.begin(about("ping"), false), protocol.AgentDone)
	}
	kept("after measurements", true)
	for range maxEvents + 10 {
		k.journal.finish(k.journal.begin(about("change"), true), protocol.AgentDone)
	}
	kept("after changes", false)
	// One that is damaged is shown, and decides nothing.
	if err := os.WriteFile(filepath.Join(root, "agents-journal.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	k = Open(root, func() {})
	if p := k.Page(); p.EventsProblem == "" || len(p.Events) != 0 {
		t.Errorf("a damaged journal: %+v", p)
	}
	want(t, k, one.Token, "")
}

func TestNames(t *testing.T) {
	k := Open(t.TempDir(), func() {})
	one := create(t, k, protocol.AgentCreateParams{})
	for _, name := range []string{"", " ", strings.Repeat("x", maxName+1), "a‮b", "a\nb", one.Token, strings.ToUpper(one.Token)} {
		if _, err := k.Create(protocol.AgentCreateParams{Name: name, Level: protocol.AgentRead}, exists); code(err) != protocol.CodeBadRequest {
			t.Errorf("%.20q: %v", name, err)
		}
	}
	if _, err := k.Create(protocol.AgentCreateParams{Name: "agent", Level: protocol.AgentRead}, exists); code(err) != protocol.CodeState {
		t.Errorf("the same name again: %v", err)
	}
	for _, lifetime := range []int64{-1, maxLifetime + 1} {
		if _, err := k.Create(protocol.AgentCreateParams{Name: "x", Level: protocol.AgentRead, Lifetime: lifetime}, exists); code(err) != protocol.CodeBadRequest {
			t.Errorf("%d seconds: %v", lifetime, err)
		}
	}
	if _, err := k.Create(protocol.AgentCreateParams{Name: "x"}, exists); code(err) != protocol.CodeBadRequest {
		t.Errorf("without a level: %v", err)
	}
}

func TestWho(t *testing.T) {
	for _, tt := range []struct {
		entry protocol.ServeEntry
		want  string
	}{
		{protocol.ServeEntry{}, "the tailnet"},
		{protocol.ServeEntry{Internet: true}, "the internet"},
		{protocol.ServeEntry{Unused: true}, "nobody"},
		{protocol.ServeEntry{Unused: true, Internet: true}, "Funnel is still on"},
		{protocol.ServeEntry{Service: "svc:web"}, "approved"},
		{protocol.ServeEntry{Fixed: protocol.ServeService}, "approved"},
	} {
		if got := mcpWho(tt.entry); !strings.Contains(got, tt.want) {
			t.Errorf("%+v: %q, want %q", tt.entry, got, tt.want)
		}
	}
}

func TestPortCount(t *testing.T) {
	for list, want := range map[string]int{"": 0, " , ": 0, "22": 1, "22, udp:53,": 2} {
		if got := portCount(list); got != want {
			t.Errorf("%q: %d, want %d", list, got, want)
		}
	}
}

// Each read tool in slice 3 hides planted secrets, never exposes tokens/keys/
// passwords/addresses, respects the token's accounts, and keeps unknown as
// unknown.
func TestSlice3ReadRedactionAndAccess(t *testing.T) {
	const (
		keySecret = "tskey-auth-kSecret12345-PlantedSecretVal"
		mcpSecret = "tsmcp-PlantedAgentSecretToken0123456789abcdef"
		tcAddr    = "tcomFwPlantedTailCatSecretAddress0123456789abcdef"
		pskSecret = "psk:PlantedTailCatPSKSecret0123456789"
		pwSecret  = "PlantedProxyPass99"
		urlSecret = "https://headscale-secret-url.example:8443"
		clientID  = "kOAuthClientIdSecret123"
		askKey    = "ask-key-secret-value"
	)
	k := Open(t.TempDir(), func() {})
	all := create(t, k, protocol.AgentCreateParams{Name: "all", Level: protocol.AgentRead})
	limited := create(t, k, protocol.AgentCreateParams{Name: "limited", Level: protocol.AgentRead, Accounts: []string{"a1"}})

	h := &fakeHost{
		accounts: []protocol.Account{
			{
				ID: "a1", Name: "home", Process: protocol.ProcessRunning, State: "Running",
				ControlURL: urlSecret,
				Options: protocol.Options{
					ControlProxy:         "socks5://myuser:" + pwSecret + "@127.0.0.1:1080",
					ControlProxyPassword: true,
					KillSwitch:           true,
				},
				ControlProxyInUse:   new("http://user:" + pwSecret + "@127.0.0.1:3128"),
				ControlProxyIgnored: []string{"socks5://ignored:" + pwSecret + "@127.0.0.1:1081"},
			},
			{ID: "a2", Name: "work", Process: protocol.ProcessRunning, State: "Running"},
		},
		tailcat: &protocol.Tailcat{
			Problem: "fail " + pskSecret + " and " + tcAddr,
			Tunnels: []protocol.TailcatTunnel{{
				ID: "tc1", Name: "tun " + keySecret, Kind: protocol.TailcatServer, State: protocol.TailcatServing,
				Problem: "warn " + pskSecret, Address: true, Keys: 2, Access: protocol.TailcatListed,
			}},
		},
		exposure: protocol.Exposure{
			ServeProblem: "serve err " + keySecret,
			Serve: &protocol.Serve{
				Host: "node.ts.net", HTTPS: true,
				PausedProblem: "paused err " + mcpSecret,
				Entries: []protocol.ServeEntry{{
					Port: 443, Listen: protocol.ServeHTTPS, Kind: protocol.ServeProxy,
					Host: "node.ts.net", Path: "/a/" + pwSecret, Target: "http://u:" + pwSecret + "@localhost:3000",
					Cert: "node.ts.net",
				}},
			},
		},
		driveShares: protocol.DriveShares{
			On: true, Known: true, Reason: "reason " + keySecret,
			Shares: []protocol.DriveShare{{
				Name: "docs " + keySecret, Path: "/tmp/share/password=" + pwSecret,
				State: protocol.DriveShareServed, Reason: "share err " + mcpSecret,
			}},
		},
		driveList: protocol.DriveList{
			Reason:  "list err " + keySecret,
			Entries: []protocol.DriveEntry{{Name: "file-" + keySecret + ".txt", Size: 10}},
		},
		nodeOptions: protocol.NodeOptions{
			Profile: true, Known: true,
			Tags:           []string{"tag:a", keySecret},
			TagsNow:        []string{"tag:a", mcpSecret},
			RelayAddresses: []string{"198.51.100.10:40000", "password=" + pwSecret},
			SSHUser:        "password=" + pwSecret,
		},
		networks: protocol.Networks{
			FoundError: "net err " + keySecret,
			Allowed:    []protocol.Network{{Network: "10.0.0.0/8", Program: "prog " + mcpSecret}},
		},
		adminProfiles: protocol.AdminProfiles{
			Profiles: []protocol.AdminProfile{{
				ID: "p1", Name: "corp", Kind: protocol.AdminOAuth, Writable: true, Secret: true,
				URL: urlSecret, ClientID: clientID, Proxy: "socks5://127.0.0.1:1080",
				SocksAddress: "127.0.0.1:9050", SocksUser: "u", SocksPassword: true,
				Problem: "adm err " + keySecret, Ask: &protocol.AdminAsk{Key: askKey},
			}},
		},
		adminPolicy: protocol.AdminPolicy{
			Text:  "{\n\t// " + keySecret + "\n\t\"acls\": [{\"action\": \"accept\", \"src\": [\"alice@example.com\"], \"dst\": [\"100.64.0.1:*\"]}]\n}\n// " + mcpSecret,
			Rev:   "rev1",
			Place: protocol.AdminPolicyTailscale,
		},
	}

	secrets := []string{keySecret, mcpSecret, tcAddr, pskSecret, pwSecret, urlSecret, clientID, askKey}
	for _, tc := range []struct {
		tool, args string
		wantPart   string
	}{
		{"get_serve", `{"account":"a1"}`, `"port":443`},
		{"list_taildrive", `{"account":"a1"}`, `"sharing_on":true`},
		{"list_tailcat", `{}`, `"has_address":true`},
		{"get_node_options", `{"account":"a1"}`, `"has_profile":true`},
		{"get_allowed_networks", `{"account":"a1"}`, `"10.0.0.0/8"`},
		{"get_login_proxy", `{"account":"a1"}`, `"has_password":true`},
		{"get_admin_profiles", `{}`, `"kind":"tailscale_oauth"`},
		{"get_policy", `{"profile":"p1"}`, `alice@example.com`},
	} {
		code, text := call(k, h, all.Token, tc.tool, tc.args)
		if code != "" || !strings.Contains(text, tc.wantPart) {
			t.Fatalf("%s: code=%q, want %q in %s", tc.tool, code, tc.wantPart, text)
		}
		for _, sec := range secrets {
			if strings.Contains(text, sec) {
				t.Errorf("%s leaked secret %q: %s", tc.tool, sec, text)
			}
		}
	}

	// Token account restrictions.
	for _, tool := range []string{"list_tailcat", "get_admin_profiles", "get_policy"} {
		args := `{}`
		if tool == "get_policy" {
			args = `{"profile":"p1"}`
		}
		if code, text := call(k, h, limited.Token, tool, args); code != "not_for_this_token" {
			t.Errorf("%s with limited token: got %q: %s", tool, code, text)
		}
	}
	for _, tool := range []string{"get_serve", "list_taildrive", "get_node_options", "get_allowed_networks", "get_login_proxy"} {
		if code, text := call(k, h, limited.Token, tool, `{"account":"a2"}`); code != "unknown_account" || strings.Contains(text, "work") {
			t.Errorf("%s for other account: got %q: %s", tool, code, text)
		}
	}

	// Unknown is never off or empty.
	hUnknown := &fakeHost{accounts: []protocol.Account{{ID: "a1", Name: "home", Process: protocol.ProcessStopped}}}
	if code, text := call(k, hUnknown, all.Token, "list_tailcat", `{}`); code != "not_known_now" {
		t.Errorf("nil tailcat: %q: %s", code, text)
	}
	if code, text := call(k, hUnknown, all.Token, "get_serve", `{"account":"a1"}`); code != "" || !strings.Contains(text, `"serve":null`) || !strings.Contains(text, `"entries":null`) {
		t.Errorf("nil serve: %q: %s", code, text)
	}
	if code, text := call(k, hUnknown, all.Token, "get_login_proxy", `{"account":"a1"}`); code != "" || !strings.Contains(text, `"in_use":null`) {
		t.Errorf("nil in_use: %q: %s", code, text)
	}
	if code, text := call(k, hUnknown, all.Token, "list_taildrive", `{"account":"a1","scope":"own"}`); code != "" || !strings.Contains(text, `"known":false`) || !strings.Contains(text, `"shares":null`) {
		t.Errorf("unknown drive shares: %q: %s", code, text)
	}

	// Taildrive path checks and get_policy profile resolution.
	if code, text := call(k, h, all.Token, "list_taildrive", `{"account":"a1","scope":"own","path":"dev/share"}`); code != "invalid_arguments" {
		t.Errorf("path with own scope: %q: %s", code, text)
	}
	if code, text := call(k, h, all.Token, "list_taildrive", `{"account":"a1","path":"dev/../etc"}`); code != "invalid_arguments" {
		t.Errorf("bad path: %q: %s", code, text)
	}
	if code, text := call(k, h, all.Token, "get_policy", `{}`); code != "" || !strings.Contains(text, `"id":"p1"`) {
		t.Errorf("only policy profile: %q: %s", code, text)
	}
	h.adminProfiles.Profiles = append(h.adminProfiles.Profiles, protocol.AdminProfile{ID: "p2", Name: "corp", Kind: protocol.AdminHeadscale})
	if code, text := call(k, h, all.Token, "get_policy", `{}`); code != "profile_needed" {
		t.Errorf("multiple profiles: %q: %s", code, text)
	}
	if code, text := call(k, h, all.Token, "get_policy", `{"profile":"corp"}`); code != "ambiguous_profile" {
		t.Errorf("ambiguous profile: %q: %s", code, text)
	}
}
