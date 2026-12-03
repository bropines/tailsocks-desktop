// Package update asks GitHub whether there is a newer release. It chooses
// like Android's UpdateCheck.kt and changes nothing on this computer.
package update

import (
	"bytes"
	"cmp"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/logfile"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const (
	host = "api.github.com"
	api  = "https://" + host + "/repos/bropines/tailsocks-desktop/releases"
	page = "https://github.com/bropines/tailsocks-desktop/releases/tag/"

	// The client of the layer waits longer, so it gets our reason.
	timeout      = 30 * time.Second
	maxHeader    = 64 << 10
	maxAnswer    = 4 << 20 // ten releases with notes are some 150 KB
	maxRedirects = 3
	maxWait      = 24 * time.Hour // of RetryAt, GitHub's limits are for an hour
	// In characters.
	maxText  = 300
	maxNotes = 20_000
)

// Checker asks. The zero value uses our environment and the network.
type Checker struct {
	Environ []string // for the proxy; nil is our own
	// System reads the proxy of the operating system; nil reads the real one.
	System func(ctx context.Context) (SystemProxy, error)
	// Account gives the address of the proxy of an account, or the reason why
	// there is none to use. Nil knows no accounts.
	Account func(id string) (string, error)
	// Dial replaces every connection, to GitHub or to the proxy. A test always
	// sets it, so that it reaches nobody outside of this computer.
	Dial func(ctx context.Context, network, addr string) (net.Conn, error)

	tls     *tls.Config
	timeout time.Duration
}

// Proxy says how Check would reach GitHub with this route, and asks nobody.
func (c *Checker) Proxy(ctx context.Context, route *protocol.UpdateRoute) protocol.UpdateProxy {
	p, source, err := c.decide(ctx, route)
	if err != nil {
		return protocol.UpdateProxy{Error: err.Error()}
	}
	return protocol.UpdateProxy{Proxy: shown(p), Source: source}
}

func shown(p *url.URL) string {
	if p == nil {
		return ""
	}
	return clean(p.Scheme+"://"+p.Host, maxText)
}

var (
	errElsewhere = errors.New("GitHub sends the question to another place, where it is not asked")
	errRedirects = errors.New("GitHub sends the question around too often")
)

// Check asks once. Like Android, without betas it asks for GitHub's latest
// release, and with them for the ten that were published last.
func (c *Checker) Check(ctx context.Context, params protocol.UpdateParams) (out protocol.UpdateCheck) {
	p, source, err := c.decide(ctx, params.Route)
	if err != nil {
		return protocol.UpdateCheck{Result: protocol.UpdateFailed, Error: err.Error()}
	}
	defer func() { out.Proxy, out.Source = shown(p), source }()
	failed := func(result string, err error) protocol.UpdateCheck {
		var full *url.Error
		if errors.As(err, &full) { // without our own address
			err = full.Err
		}
		return protocol.UpdateCheck{Result: result, Error: clean(err.Error(), maxText)}
	}
	ctx, cancel := context.WithTimeout(ctx, cmp.Or(c.timeout, timeout))
	defer cancel()
	tr := &http.Transport{
		Proxy:                  http.ProxyURL(p),
		DialContext:            c.Dial,
		TLSClientConfig:        c.tls,
		DisableKeepAlives:      true,
		MaxResponseHeaderBytes: maxHeader,
	}
	client := &http.Client{Transport: tr, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		switch {
		case r.URL.Scheme != "https" || !strings.EqualFold(r.URL.Host, host) || r.URL.User != nil:
			return errElsewhere
		case len(via) > maxRedirects:
			return errRedirects
		}
		return nil
	}}
	question := api + "/latest"
	if params.Betas {
		question = api + "?per_page=10"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, question, nil)
	if err != nil {
		return failed(protocol.UpdateFailed, err)
	}
	req.Header.Set("Accept", "application/vnd.github.v3+json")
	req.Header.Set("User-Agent", "TailSocks") // GitHub wants one
	res, err := client.Do(req)
	if errors.Is(err, errElsewhere) || errors.Is(err, errRedirects) {
		return failed(protocol.UpdateBroken, err)
	} else if err != nil {
		return failed(protocol.UpdateFailed, err)
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusOK:
	case res.StatusCode == http.StatusNotFound:
		// GitHub says this for a repository that does not exist, and for the
		// latest release of one that has none.
		return protocol.UpdateCheck{Result: protocol.UpdateNone}
	case limited(res):
		return protocol.UpdateCheck{Result: protocol.UpdateLimited, Status: res.StatusCode, RetryAt: retryAt(res.Header, time.Now())}
	default:
		return protocol.UpdateCheck{Result: protocol.UpdateRefused, Status: res.StatusCode, Error: clean(res.Status, maxText)}
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer+1))
	if err != nil {
		return failed(protocol.UpdateFailed, err)
	}
	if len(body) > maxAnswer {
		return failed(protocol.UpdateBroken, fmt.Errorf("the answer has more than %d MB", maxAnswer>>20))
	}
	all, err := parse(body)
	if err != nil {
		return failed(protocol.UpdateBroken, err)
	}
	found, v := newest(all, params.Betas)
	if found == nil {
		return protocol.UpdateCheck{Result: protocol.UpdateNone}
	}
	// Like Android: one that is not a version is older than any.
	if mine, ok := parseVersion(params.Version); ok && v.compare(mine) <= 0 {
		return protocol.UpdateCheck{Result: protocol.UpdateCurrent}
	}
	return protocol.UpdateCheck{Result: protocol.UpdateAvailable, Release: &protocol.Release{
		Tag:   found.tag,
		Beta:  found.isBeta(),
		Title: clean(found.title, maxText),
		Notes: notes(found.notes),
		Page:  page + url.PathEscape(found.tag),
	}}
}

// limited knows both of GitHub's limits. It may use 403 for them, which also
// has other meanings.
func limited(res *http.Response) bool {
	return res.StatusCode == http.StatusTooManyRequests || res.StatusCode == http.StatusForbidden &&
		(res.Header.Get("X-RateLimit-Remaining") == "0" || res.Header.Get("Retry-After") != "")
}

// retryAt is 0 if GitHub does not say it, or says something impossible.
func retryAt(h http.Header, now time.Time) int64 {
	wait, err := strconv.ParseInt(h.Get("Retry-After"), 10, 64)
	if err != nil {
		reset, err := strconv.ParseInt(h.Get("X-RateLimit-Reset"), 10, 64)
		if err != nil || reset < now.Unix() {
			return 0
		}
		wait = reset - now.Unix()
	}
	if wait <= 0 || wait > int64(maxWait/time.Second) {
		return 0
	}
	return now.Unix() + wait
}

type release struct {
	tag, title, notes string
	prerelease, draft bool
}

// isBeta (alphas too) believes either sign: GitHub's mark or the name.
func (r *release) isBeta() bool {
	v, ok := parseVersion(r.tag)
	return r.prerelease || ok && v.stage != stageRelease
}

// parse reads one release or a list of them. Like Android it passes over
// entries that are not releases, but an answer that has nothing else is not
// the same as no releases.
func parse(body []byte) ([]release, error) {
	var entries []json.RawMessage
	body = bytes.TrimSpace(body)
	switch {
	case !json.Valid(body):
		return nil, errors.New("the answer is not valid JSON")
	case body[0] != '[':
		entries = append(entries, body)
	default:
		if err := json.Unmarshal(body, &entries); err != nil {
			return nil, err
		}
	}
	var out []release
	for _, entry := range entries {
		var o map[string]any
		if json.Unmarshal(entry, &o) != nil {
			continue
		}
		var r release
		if r.tag, _ = o["tag_name"].(string); r.tag == "" {
			continue
		}
		r.title, _ = o["name"].(string)
		r.notes, _ = o["body"].(string)
		r.prerelease, _ = o["prerelease"].(bool)
		r.draft, _ = o["draft"].(bool)
		out = append(out, r)
	}
	if len(entries) > 0 && len(out) == 0 {
		return nil, errors.New("the answer has no release")
	}
	return out, nil
}

// newest is the highest version, not the one that was published last. Drafts
// and tags that are not versions do not count.
func newest(all []release, betas bool) (found *release, highest version) {
	for i := range all {
		r := &all[i]
		v, ok := parseVersion(r.tag)
		if !ok || r.draft || r.isBeta() && !betas {
			continue
		}
		if found == nil || v.compare(highest) > 0 {
			found, highest = r, v
		}
	}
	return found, highest
}

// clean makes a text from outside safe to show, in one line.
func clean(s string, limit int) string {
	return shorten(logfile.Clean([]byte(s)), limit)
}

func notes(s string) string {
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	for i, line := range lines {
		lines[i] = logfile.Clean([]byte(line))
	}
	return shorten(strings.TrimSpace(strings.Join(lines, "\n")), maxNotes)
}

func shorten(s string, limit int) string {
	if r := []rune(s); len(r) > limit {
		return string(r[:limit]) + "…"
	}
	return s
}
