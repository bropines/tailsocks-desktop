// Package agents decides what AI agents may do, and does it. See docs/MCP.md.
//
// An agent has a token. Its level and accounts say which of the tools it may
// use, and each tool has a class. All of that is checked here, in the layer,
// for every call, so it does not matter what "tailsocks mcp" does.
package agents

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/remote"
)

// The file only has the SHA-256 of each token. What gives an agent a right is
// on disk first, or it does not exist. What takes one away is true at once,
// and must not come back: if the file cannot be replaced, it is written over
// or deleted. If even that fails, the answer and the page say so. A file that
// cannot be read never means "no tokens": every agent is refused until the
// user ends all of them.

const (
	storeVersion = 1
	maxName      = 64
	maxTokens    = 50
	maxLifetime  = 10 * 365 * 24 * 60 * 60 // seconds
	tokenBytes   = 32                      // from crypto/rand
)

type token struct {
	ID       string   `json:"id"`
	Rev      int64    `json:"rev"` // grows with every change
	Name     string   `json:"name"`
	Level    string   `json:"level"`
	Accounts []string `json:"accounts,omitempty"`
	Created  int64    `json:"created"`
	Expires  int64    `json:"expires,omitempty"`
	// Ended stays if it has expired, also if the clock goes back.
	Ended bool   `json:"ended,omitempty"`
	Hash  string `json:"sha256"`
}

type data struct {
	Version int     `json:"version"`
	Tokens  []token `json:"tokens"`
}

// Keeper has the tokens and the journal.
type Keeper struct {
	path    string
	changed func() // called without locks
	now     func() time.Time
	// hide returns the filter for texts. It is not cheap to make, so only the
	// first call of an agent makes it.
	hide func() func(string) string

	// view is for snapshots, which must not wait for the disk.
	view atomic.Pointer[protocol.Agents]

	mu      sync.Mutex
	tokens  []token
	problem error // every agent is refused
	unsaved error // old rights may come back
	missing error // the tokens that are left end with this layer
	replace func(path string, b []byte) (replaced bool, err error)
	journal journal
	// See ask.go.
	questions []*question
	apps      int // connections that show them
	refusals  map[string]refusalState
}

// Open never fails. If the file cannot be read, every agent is refused.
func Open(root string, changed func()) *Keeper {
	k := &Keeper{
		path: filepath.Join(root, "agents.json"), changed: changed, now: time.Now, hide: sync.OnceValue(mcpFilter),
		replace: account.WriteDurable,
	}
	k.journal.open(filepath.Join(root, "agents-journal.json"))
	b, err := os.ReadFile(k.path)
	if err == nil {
		k.tokens, err = decode(b)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		k.problem = fmt.Errorf("the tokens of the AI agents cannot be read, so every agent is refused. End all of them and create new ones: %w", err)
	}
	k.publish()
	return k
}

func decode(b []byte) ([]token, error) {
	var d data
	if err := json.Unmarshal(b, &d); err != nil {
		return nil, errors.New("the file is damaged") // never a part of it
	}
	if d.Version != storeVersion {
		return nil, fmt.Errorf("its version is %d, not %d", d.Version, storeVersion)
	}
	seen := map[string]bool{}
	for _, t := range d.Tokens {
		hash, err := hex.DecodeString(t.Hash)
		// An unknown level is from a newer version: that token may do nothing.
		if t.ID == "" || seen[t.ID] || t.Level == "" || t.Expires < 0 || err != nil || len(hash) != sha256.Size ||
			slices.Contains(t.Accounts, "") {
			return nil, errors.New("the file is damaged")
		}
		seen[t.ID] = true
	}
	return d.Tokens, nil
}

// publish needs mu, except in Open.
func (k *Keeper) publish() {
	v := &protocol.Agents{Tokens: len(k.tokens)}
	if k.problem != nil {
		v.Problem = k.problem.Error()
	}
	if err := errors.Join(k.unsaved, k.missing); err != nil {
		v.Unsaved = strings.ReplaceAll(err.Error(), "\n", ". ")
	}
	for _, q := range k.questions {
		v.Questions = append(v.Questions, q.view)
	}
	k.view.Store(v)
}

// View never waits.
func (k *Keeper) View() *protocol.Agents { return k.view.Load() }

// write needs mu. replaced is as for account.WriteDurable.
func (k *Keeper) write(tokens []token) (b []byte, replaced bool, err error) {
	b, err = json.MarshalIndent(data{storeVersion, append([]token{}, tokens...)}, "", "\t")
	if err == nil {
		replaced, err = k.replace(k.path, b)
	}
	return b, replaced, err
}

// powerCut is for what is in its place, but maybe not for good.
func powerCut(why error) error {
	return fmt.Errorf("this is true now, but after a power cut the old rights may come back. Try again: %w", why)
}

// give saves what gives a right, and only then it is true. It needs mu. Once
// the new file is in place, it is true: the next layer would believe it, so
// "nothing was changed" would be wrong, and a new token must be shown. Then
// the view has the problem.
func (k *Keeper) give(tokens []token) error {
	_, replaced, err := k.write(tokens)
	if !replaced && err != nil {
		return fmt.Errorf("nothing was changed, because it could not be saved: %w", err)
	}
	k.tokens, k.unsaved, k.missing = tokens, nil, nil
	if err != nil {
		k.unsaved = powerCut(err)
	}
	k.dropQuestions()
	return nil
}

// take makes what takes a right away true at once, and then saves it. It
// needs mu.
func (k *Keeper) take(tokens []token) error {
	k.tokens, k.missing = tokens, nil
	k.dropQuestions()
	b, replaced, err := k.write(tokens)
	switch {
	case err == nil:
	case replaced:
		err = powerCut(err)
	default:
		err = k.overwrite(b, err)
	}
	k.unsaved = err
	return errors.Join(k.unsaved, k.missing)
}

// overwrite does without a new file. One that is only written in part cannot
// be read, so it lets nobody in. Without a file there are no tokens, so those
// that are left end with this layer.
func (k *Keeper) overwrite(b []byte, why error) error {
	if f, err := os.OpenFile(k.path, os.O_WRONLY|os.O_TRUNC, 0); err == nil {
		_, err = f.Write(b)
		if errors.Join(err, f.Sync(), f.Close()) == nil {
			return nil
		}
	}
	removed, err := account.RemoveDurable(k.path)
	if removed && len(k.tokens) > 0 {
		k.missing = fmt.Errorf("the file of the tokens could only be deleted, so the tokens that are left work until TailSocks is restarted, "+
			"and then no more. Change one of them to save them again: %w", why)
	}
	switch {
	case removed && err != nil:
		return powerCut(err)
	case removed:
		return nil
	}
	return fmt.Errorf("this is true now, but it could not be saved, so the old rights may come back after a restart of TailSocks. Try again: %w", why)
}

func newID() string {
	var b [8]byte
	rand.Read(b[:]) // never fails
	return hex.EncodeToString(b[:])
}

func newToken() (secret, hash string) {
	var b [tokenBytes]byte
	rand.Read(b[:]) // never fails
	secret = protocol.AgentTokenPrefix + hex.EncodeToString(b[:])
	return secret, hashOf(secret)
}

func hashOf(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

func bad(format string, a ...any) error {
	return &protocol.Error{Code: protocol.CodeBadRequest, Message: fmt.Sprintf(format, a...)}
}

func stateError(message string) error {
	return &protocol.Error{Code: protocol.CodeState, Message: message}
}

func checkName(name string) (string, error) {
	clean := remote.Clean(name, maxName)
	if clean == "" || clean != strings.TrimSpace(name) {
		return "", bad("the name must have 1 to %d normal characters", maxName)
	}
	// Somebody may paste a token into the wrong field.
	if strings.Contains(strings.ToLower(name), protocol.AgentTokenPrefix) {
		return "", bad("the name must not be a token")
	}
	return clean, nil
}

func checkAccounts(wanted []string, exists func(id string) bool) ([]string, error) {
	out := slices.Clone(wanted)
	slices.Sort(out)
	out = slices.Compact(out)
	for _, id := range out {
		if !exists(id) {
			return nil, &protocol.Error{Code: protocol.CodeNotFound, Message: fmt.Sprintf("there is no account %.40q", id)}
		}
	}
	return out, nil
}

func (k *Keeper) end(lifetime int64) (int64, error) {
	if lifetime < 0 || lifetime > maxLifetime {
		return 0, bad("the time until it expires is wrong")
	}
	if lifetime == 0 {
		return 0, nil
	}
	return k.now().Unix() + lifetime, nil
}

// Create returns the token. Nothing else ever does.
func (k *Keeper) Create(p protocol.AgentCreateParams, exists func(id string) bool) (out protocol.AgentCreated, err error) {
	t := token{ID: newID(), Rev: 1, Level: p.Level}
	if t.Name, err = checkName(p.Name); err != nil {
		return out, err
	}
	if rankOf(p.Level) < 0 {
		return out, bad("there is no such level")
	}
	if p.Level != protocol.AgentRead && !p.Allow {
		return out, bad("this level allows more than reading, and the user has not agreed to that")
	}
	if t.Accounts, err = checkAccounts(p.Accounts, exists); err != nil {
		return out, err
	}
	if t.Expires, err = k.end(p.Lifetime); err != nil {
		return out, err
	}
	t.Created = k.now().Unix()
	secret, hash := newToken()
	t.Hash = hash
	k.mu.Lock()
	switch {
	case k.problem != nil:
		err = &protocol.Error{Code: protocol.CodeAgentStorage, Message: k.problem.Error()}
	case len(k.tokens) >= maxTokens:
		err = stateError(fmt.Sprintf("there are %d tokens already; delete one first", maxTokens))
	case slices.ContainsFunc(k.tokens, func(o token) bool { return o.Name == t.Name }):
		err = stateError("another token has this name")
	default:
		err = k.give(append(slices.Clone(k.tokens), t))
	}
	k.publish()
	k.mu.Unlock()
	k.changed()
	if err != nil {
		return out, err
	}
	return protocol.AgentCreated{ID: t.ID, Token: secret}, nil
}

// wider reports whether a token can do more as now than as old, or for longer.
func wider(old, now token) bool {
	if rankOf(now.Level) > rankOf(old.Level) {
		return true
	}
	if len(old.Accounts) > 0 {
		if len(now.Accounts) == 0 {
			return true
		}
		for _, id := range now.Accounts {
			if !slices.Contains(old.Accounts, id) {
				return true
			}
		}
	}
	return old.Ended && !now.Ended || old.Expires != 0 && (now.Expires == 0 || now.Expires > old.Expires)
}

func (k *Keeper) Change(p protocol.AgentChangeParams, exists func(id string) bool) error {
	k.mu.Lock()
	err := k.change(p, exists)
	k.publish()
	k.mu.Unlock()
	k.changed()
	return err
}

func (k *Keeper) change(p protocol.AgentChangeParams, exists func(id string) bool) (err error) {
	if k.problem != nil {
		return &protocol.Error{Code: protocol.CodeAgentStorage, Message: k.problem.Error()}
	}
	if p.Name == nil && p.Level == nil && p.Accounts == nil && p.Lifetime == nil {
		return bad("%s: nothing to change", protocol.MethodAgentsChange)
	}
	at := k.find(p.ID)
	if at < 0 {
		return noToken()
	}
	old := k.tokens[at]
	if old.Rev != p.Rev {
		return stateError("this token has been changed meanwhile, so nothing was done. Look at it again")
	}
	now := old
	now.Rev++
	if p.Name != nil {
		if now.Name, err = checkName(*p.Name); err != nil {
			return err
		}
		if slices.ContainsFunc(k.tokens, func(o token) bool { return o.ID != old.ID && o.Name == now.Name }) {
			return stateError("another token has this name")
		}
	}
	if p.Level != nil {
		if now.Level = *p.Level; rankOf(now.Level) < 0 {
			return bad("there is no such level")
		}
	}
	if p.Accounts != nil {
		if now.Accounts, err = checkAccounts(*p.Accounts, exists); err != nil {
			return err
		}
	}
	if p.Lifetime != nil {
		if now.Expires, err = k.end(*p.Lifetime); err != nil {
			return err
		}
		now.Ended = false
	}
	all := slices.Clone(k.tokens)
	all[at] = now
	if !wider(old, now) {
		return k.take(all)
	}
	if !p.Allow {
		return bad("the token could do more than now, and the user has not agreed to that")
	}
	return k.give(all)
}

func noToken() error {
	return &protocol.Error{Code: protocol.CodeNotFound, Message: "there is no such token"}
}

func (k *Keeper) find(id string) int {
	return slices.IndexFunc(k.tokens, func(t token) bool { return t.ID == id })
}

// Revoke ends a token for good.
func (k *Keeper) Revoke(id string) (err error) {
	k.mu.Lock()
	delete(k.refusals, id)
	if at := k.find(id); at >= 0 {
		err = k.take(slices.Delete(slices.Clone(k.tokens), at, at+1))
	} else if err = noToken(); k.unsaved != nil {
		err = k.take(k.tokens) // again
	}
	k.publish()
	k.mu.Unlock()
	k.changed()
	return err
}

// End ends all of them, also those of a file that cannot be read.
func (k *Keeper) End() error {
	k.mu.Lock()
	clear(k.refusals)
	err := k.take(nil)
	if err == nil {
		k.problem = nil
	}
	k.publish()
	k.mu.Unlock()
	k.changed()
	return err
}

// access is what a token may do at one moment.
type access struct {
	id, name, level string
	rev             int64
	accounts        []string
	expires         int64
}

func (a access) account(id string) bool {
	return len(a.accounts) == 0 || slices.Contains(a.accounts, id)
}

const getToken = " The user can create a token in TailSocks, under Settings, AI agents (MCP), and give it to your program: " +
	"in the environment variable TAILSOCKS_MCP_TOKEN, or in a file that TAILSOCKS_MCP_TOKEN_FILE names. Never ask for it in the chat."

// check says what the token may do now. It always looks at all of them.
func (k *Keeper) check(secret string) (access, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.checkLocked(secret)
}

func (k *Keeper) checkLocked(secret string) (access, error) {
	if k.problem != nil {
		return access{}, &failure{Code: protocol.CodeAgentStorage, Message: k.problem.Error()}
	}
	if secret == "" {
		return access{}, &failure{Code: protocol.CodeAgentToken, Message: "There is no token, and nothing works without one." + getToken}
	}
	hash, found := []byte(hashOf(secret)), -1
	for n, t := range k.tokens {
		if subtle.ConstantTimeCompare(hash, []byte(t.Hash)) == 1 {
			found = n
		}
	}
	if found < 0 {
		return access{}, &failure{Code: protocol.CodeAgentToken, Message: "This token is wrong, or the user has deleted it." + getToken}
	}
	t := k.tokens[found]
	a := access{t.ID, t.Name, t.Level, t.Rev, slices.Clone(t.Accounts), t.Expires}
	if !t.Ended && t.Expires != 0 && k.now().Unix() >= t.Expires {
		all := slices.Clone(k.tokens)
		all[found].Ended = true
		t.Ended = true
		k.take(all) // the problem is in the view
		k.publish()
	}
	if t.Ended {
		return a, &failure{Code: protocol.CodeAgentToken, Message: "This token has expired. The user can extend it or create a new one." + getToken}
	}
	return a, nil
}

// still fails unless the token is valid and nothing about it has changed.
func (k *Keeper) still(secret string, a access) error {
	now, err := k.check(secret)
	if err != nil {
		return err
	}
	if now.id != a.id || now.rev != a.rev {
		return &failure{Code: "token_changed", Message: "The user has changed this token during the call. Call this again."}
	}
	return nil
}

func (k *Keeper) event(a access, tool, account, result string) protocol.AgentEvent {
	return protocol.AgentEvent{
		At: k.now().Unix(), Token: a.id, Name: a.name, Tool: tool, Account: account, Result: result, Count: 1,
	}
}

func (k *Keeper) note(a access, tool, account, result string) {
	k.mu.Lock()
	k.journal.add(k.event(a, tool, account, result))
	k.mu.Unlock()
}

func (k *Keeper) Page() protocol.AgentsPage {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.publish()
	p := protocol.AgentsPage{Agents: *k.view.Load(), Tokens: []protocol.AgentToken{}}
	p.Events, p.EventsProblem = k.journal.list()
	for _, t := range k.tokens {
		v := protocol.AgentToken{
			ID: t.ID, Rev: t.Rev, Name: t.Name, Level: t.Level, Accounts: t.Accounts, Created: t.Created,
			Expires: t.Expires, Expired: t.Ended || t.Expires != 0 && k.now().Unix() >= t.Expires,
		}
		if at := slices.IndexFunc(p.Events, func(e protocol.AgentEvent) bool { return e.Token == t.ID }); at >= 0 {
			v.LastCall = new(p.Events[at])
		}
		p.Tokens = append(p.Tokens, v)
	}
	return p
}
