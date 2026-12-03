package admin

// Downloading policy templates, as Android does (TemplateSource.kt, a9dae8cc),
// but only when the user clicks. The set comes through the way of the profile
// that asked (its account, or its SOCKS5 proxy), is checked by policy
// .ReadRemoteSet, and is only data: it adds templates to the list, and every
// text that one makes still goes through a review before it is saved.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/policy"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const (
	updateTimeout = 90 * time.Second
	cachedSetFile = "policy-templates.json"
)

// templateStore has the downloaded set, and how the last download went.
type templateStore struct {
	mu        sync.Mutex
	loaded    bool
	set       *policy.RemoteSet
	checkedAt int64
	updatedAt int64
	problem   string
	running   sync.Mutex // one download at a time
}

// templateCache is the set on disk: the exact bytes that were checked.
type templateCache struct {
	CheckedAt int64             `json:"checked_at"`
	UpdatedAt int64             `json:"updated_at"`
	Error     string            `json:"error,omitempty"`
	Index     string            `json:"index,omitempty"`
	Files     map[string]string `json:"files,omitempty"`
}

func (c *Console) indexURL() string {
	if c.templatesURL != "" {
		return c.templatesURL
	}
	return policy.TemplatesIndexURL
}

// readCache loads the kept set, checked again as if it were new. Whatever is
// wrong with it, the built-in templates are all there is then. It needs
// templates.mu.
func (c *Console) readCache(builtin []*policy.Template) {
	t := &c.templates
	if t.loaded {
		return
	}
	t.loaded = true
	raw, err := os.ReadFile(filepath.Join(c.dir, cachedSetFile))
	if err != nil {
		return
	}
	var kept templateCache
	if json.Unmarshal(raw, &kept) != nil {
		t.problem = "the kept templates could not be read"
		return
	}
	t.checkedAt, t.updatedAt, t.problem = kept.CheckedAt, kept.UpdatedAt, kept.Error
	if kept.Index == "" {
		return
	}
	files := map[string][]byte{}
	for name, text := range kept.Files {
		files[name] = []byte(text)
	}
	set, err := policy.ReadRemoteSet([]byte(kept.Index), "", func(name string, _ int) ([]byte, error) {
		if raw, ok := files[name]; ok {
			return raw, nil
		}
		return nil, errors.New("it is not kept")
	}, builtin)
	if err != nil {
		t.problem = "the kept templates could not be read: " + err.Error()
		return
	}
	t.set = set
}

// templateList is the built-in templates, with the downloaded ones in the
// place of those of a lower version, and after them.
func (c *Console) templateList() ([]*policy.Template, error) {
	builtin, err := policy.Templates()
	if err != nil {
		return nil, err
	}
	c.templates.mu.Lock()
	defer c.templates.mu.Unlock()
	c.readCache(builtin)
	if c.templates.set == nil {
		return builtin, nil
	}
	return policy.MergeTemplates(builtin, c.templates.set.Templates), nil
}

// remoteView is how the last download went, or nil if there was none.
func (c *Console) remoteView(used int) *protocol.AdminPolicyTemplatesRemote {
	t := &c.templates
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.checkedAt == 0 && t.problem == "" {
		return nil
	}
	return &protocol.AdminPolicyTemplatesRemote{
		URL: c.indexURL(), CheckedAt: t.checkedAt, UpdatedAt: t.updatedAt, Error: t.problem, Used: used,
	}
}

// PolicyTemplatesUpdate downloads the published templates. It changes no
// policy, and it needs the profile's secret only as every request of it does.
func (c *Console) PolicyTemplatesUpdate(ctx context.Context, p protocol.AdminPolicyTemplatesParams) (out protocol.AdminPolicyTemplatesUpdate, err error) {
	s, err := c.session(p.Profile)
	if err != nil {
		return out, err
	}
	t := &c.templates
	if !t.running.TryLock() {
		return out, &failure{code: protocol.CodeState, text: "the templates are being downloaded already"}
	}
	defer t.running.Unlock()
	ctx, cancel := context.WithTimeout(ctx, updateTimeout)
	defer cancel()
	builtin, err := policy.Templates()
	if err != nil {
		return out, err
	}
	now := c.now().Unix()
	fail := func(err error) (protocol.AdminPolicyTemplatesUpdate, error) {
		text := clean(err.Error())
		t.mu.Lock()
		t.checkedAt, t.problem = now, text
		t.mu.Unlock()
		c.keepTemplates() // the failure is kept too, with the old set
		return out, err
	}
	index, err := s.getPublic(ctx, c.indexURL(), 64<<10)
	if err != nil {
		return fail(err)
	}
	u, err := url.Parse(c.indexURL())
	if err != nil {
		return fail(err)
	}
	base := u.JoinPath("..").String()
	if !strings.HasSuffix(base, "/") {
		base += "/"
	}
	set, err := policy.ReadRemoteSet(index, base, func(file string, limit int) ([]byte, error) {
		return s.getPublic(ctx, file, limit)
	}, builtin)
	if err != nil {
		return fail(fmt.Errorf("the published templates are not used: %w", err))
	}
	kept := map[string]bool{}
	for _, b := range builtin {
		kept[b.ID] = true
	}
	for _, d := range set.Templates {
		if kept[d.ID] {
			out.Newer++
		} else {
			out.Added++
		}
	}
	for _, sk := range set.Skipped {
		out.Skipped = append(out.Skipped, protocol.AdminPolicyTemplateSkip{File: clean(sk.File), Reason: clean(sk.Reason)})
	}
	t.mu.Lock()
	t.set, t.checkedAt, t.updatedAt, t.problem, t.loaded = set, now, now, "", true
	t.mu.Unlock()
	if err := c.keepTemplates(); err != nil {
		out.NotKept = clean(err.Error())
	}
	return out, nil
}

// keepTemplates writes the set and the note on how the last download went.
func (c *Console) keepTemplates() error {
	t := &c.templates
	t.mu.Lock()
	kept := templateCache{CheckedAt: t.checkedAt, UpdatedAt: t.updatedAt, Error: t.problem}
	if t.set != nil {
		kept.Index, kept.Files = string(t.set.Index), map[string]string{}
		for name, raw := range t.set.Files {
			kept.Files[name] = string(raw)
		}
	}
	t.mu.Unlock()
	b, err := json.Marshal(kept)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(c.dir, 0o700); err != nil {
		return err
	}
	return account.WriteFile(filepath.Join(c.dir, cachedSetFile), b)
}

// getPublic reads one https page that is not the profile's server. It goes the
// profile's way (see wayTo), sends no secret, and follows nothing: a page that
// moves is an error. Never a direct connection if the way is through a proxy.
func (s *session) getPublic(ctx context.Context, raw string, limit int) ([]byte, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Hostname() == "" {
		return nil, &failure{code: protocol.CodeAdminInvalid, text: "templates are only downloaded over https"}
	}
	select {
	case s.c.slots <- struct{}{}:
		defer func() { <-s.c.slots }()
	case <-ctx.Done():
		return nil, &failure{code: protocol.CodeAdminNoAnswer, text: "too many other requests did not end in time"}
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	defer context.AfterFunc(s.ctx, cancel)()
	if !s.c.sameTUN(ctx) {
		return nil, otherWay()
	}
	w, err := s.c.allowTo(ctx, s, &endpoint{method: http.MethodGet}, raw)
	if err != nil {
		var f *failure
		if errors.As(err, &f) && f.code == protocol.CodeAdminAsk {
			f.text = "downloading goes straight from this computer, around the exit node that a kill switch protects: connect the profile through an account, or turn that kill switch off"
		}
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, &failure{code: protocol.CodeAdminInvalid, text: "the address is not valid"}
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "TailSocks")
	res, err := s.transport(w, false).RoundTrip(req)
	if err != nil {
		return nil, s.noAnswer(err, "", false)
	}
	defer res.Body.Close()
	name := u.Path[strings.LastIndex(u.Path, "/")+1:]
	if res.StatusCode != http.StatusOK {
		return nil, &failure{code: protocol.CodeAdminServer, status: res.StatusCode, text: fmt.Sprintf("%s: HTTP %d", clean(name), res.StatusCode)}
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, int64(limit)+1))
	if err != nil {
		return nil, s.noAnswer(err, "", true)
	}
	if len(body) > limit {
		return nil, &failure{code: protocol.CodeAdminUnclear, text: fmt.Sprintf("%s is over %d bytes", clean(name), limit)}
	}
	return body, nil
}
