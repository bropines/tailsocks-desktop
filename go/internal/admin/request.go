package admin

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/logfile"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const (
	requestTimeout = 20 * time.Second
	maxHeader      = 64 << 10
	maxAnswer      = 16 << 20
	maxRedirects   = 3
	maxText        = 300 // of one text from outside, in characters

	// Only of reads, see RetryPolicy in Android's TailscaleBackend.kt. There
	// the longest wait for a server's limit is 30 s, which is too long for a
	// client that waits for our answer.
	maxAttempts = 3
	firstDelay  = 500 * time.Millisecond
	longestWait = 10 * time.Second
)

// endpoint is one kind of request. There is no other way to send one, and
// whether it changes something is decided here and not by its method.
type endpoint struct {
	method, path string // each {} is one escaped part
	change       bool
	scope        string // what a Tailscale OAuth client needs for it
}

// endpoints has all of them, for the test that looks at each one.
var endpoints []*endpoint

func reads(scope, path string) *endpoint {
	return add(&endpoint{http.MethodGet, path, false, scope})
}

// changes are never sent for a profile that is read-only, and never twice.
func changes(scope, method, path string) *endpoint {
	return add(&endpoint{method, path, true, scope})
}

func add(e *endpoint) *endpoint {
	endpoints = append(endpoints, e)
	return e
}

// getToken is a POST that changes nothing.
var getToken = add(&endpoint{http.MethodPost, "/api/v2/oauth/token", false, ""})

type request struct {
	args  []string // for each {}
	query url.Values
	body  any  // as JSON, or url.Values as a form, or hujson, or nil
	open  bool // without the secret
	// hide is a URL in the body that no error may show, see hideURL.
	hide string
	// header has more headers, or others. Never the secret.
	header map[string]string
}

type response struct {
	status int
	header http.Header
	body   []byte
}

// failure is why a request did not do what it should. Its text has no secret.
type failure struct {
	code, text string
	status     int
	wait       time.Duration // how long the server wants us to wait
	// unsure: it was sent, or a part of it, and the server did not say that
	// it did nothing. Only important for a change.
	unsure  bool
	request string // the server's ID for it
}

func (f *failure) Error() string { return f.text }

// Unwrap makes it an error of the protocol.
func (f *failure) Unwrap() error { return &protocol.Error{Code: f.code, Message: f.text} }

func codeOf(err error) string {
	var f *failure
	if errors.As(err, &f) {
		return f.code
	}
	return protocol.CodeFailed
}

func isMissing(err error) bool { return codeOf(err) == protocol.CodeAdminMissing }

// clean makes a text from outside safe to show, in one line.
func clean(s string) string {
	r := []rune(logfile.Clean([]byte(s)))
	if len(r) > maxText {
		return string(r[:maxText]) + "…"
	}
	return string(r)
}

var idText = regexp.MustCompile(`^[A-Za-z0-9_:@*.-]{1,200}$`)

// validID is for what becomes a part of a path.
func validID(id string) bool { return idText.MatchString(id) && id != "." && id != ".." }

// tokens has the access token of an OAuth client. It is only here.
type tokens struct {
	mu    sync.Mutex // held while a new one is asked for
	token string
	renew time.Time
}

func (t *tokens) forget() {
	// Whoever asks for one now also sees that the session has ended.
	if t.mu.TryLock() {
		t.token = ""
		t.mu.Unlock()
	}
}

// bearer is what authorizes a request. For an OAuth client it is a token that
// is valid for an hour. There is a new one a minute before its end.
func (s *session) bearer(ctx context.Context) (string, error) {
	if s.p.Kind != kindOAuth {
		return s.secret, nil
	}
	s.tokens.mu.Lock()
	defer s.tokens.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if s.tokens.token != "" && s.c.now().Before(s.tokens.renew) {
		return s.tokens.token, nil
	}
	res, err := s.retry(ctx, getToken, request{open: true, body: url.Values{
		"client_id":     {cmp.Or(s.p.ClientID, keyID(s.p.Kind, s.secret))},
		"client_secret": {s.secret},
		"grant_type":    {"client_credentials"},
	}}, "")
	if err != nil {
		var f *failure
		if errors.As(err, &f) && (f.status == 400 || f.status == 403) {
			f.code = protocol.CodeAdminUnauthorized // the client, not its rights
		}
		return "", err
	}
	var answer struct {
		Token   string `json:"access_token"`
		Seconds int64  `json:"expires_in"`
	}
	if json.Unmarshal(res.body, &answer) != nil { // its error may show the token
		return "", unclear("the OAuth token")
	}
	token, err := checkSecret(answer.Token)
	if err != nil || token == "" {
		return "", unclear("the OAuth token")
	}
	seconds := answer.Seconds
	if seconds <= 0 || seconds > 24*3600 {
		seconds = 3600
	}
	s.tokens.token, s.tokens.renew = token, s.c.now().Add(time.Duration(max(seconds-60, 30))*time.Second)
	return token, nil
}

func unclear(what string) error {
	return &failure{code: protocol.CodeAdminUnclear, text: what + " could not be understood"}
}

// read sends what changes nothing. It may be sent more than once.
func (s *session) read(ctx context.Context, e *endpoint, r request) (*response, error) {
	if e.change {
		return nil, fmt.Errorf("%s is a change", e.path) // a mistake in the code
	}
	for again := false; ; again = true {
		token, err := s.authorization(ctx, r)
		if err != nil {
			return nil, err
		}
		res, err := s.retry(ctx, e, r, token)
		if again || !s.expired(err, token) {
			return res, err
		}
	}
}

func (s *session) authorization(ctx context.Context, r request) (string, error) {
	if r.open {
		return "", nil
	}
	return s.bearer(ctx)
}

// expired says that an OAuth client's token has become invalid, and then
// forgets it, so that the next request gets a new one.
func (s *session) expired(err error, token string) bool {
	if s.p.Kind != kindOAuth || token == "" || codeOf(err) != protocol.CodeAdminUnauthorized {
		return false
	}
	s.tokens.mu.Lock()
	defer s.tokens.mu.Unlock()
	if s.tokens.token == token {
		s.tokens.token = ""
	}
	return true
}

// write sends one change once. Only apply calls it.
func (s *session) write(ctx context.Context, e *endpoint, r request) (*response, error) {
	if !e.change {
		return nil, fmt.Errorf("%s is no change", e.path) // a mistake in the code
	}
	token, err := s.authorization(ctx, r)
	if err != nil {
		return nil, notSent(err)
	}
	res, err := s.send(ctx, e, r, token)
	s.expired(err, token)
	return res, err
}

// notSent is about something that came before the change itself.
func notSent(err error) error {
	var f *failure
	if errors.As(err, &f) {
		g := *f
		g.unsure = false
		return &g
	}
	return err
}

// retry sends a read again if there is no answer, or none that says something
// about it.
func (s *session) retry(ctx context.Context, e *endpoint, r request, token string) (*response, error) {
	if e.change {
		return nil, fmt.Errorf("%s is a change", e.path) // a mistake in the code
	}
	delay := firstDelay
	for n := 1; ; n++ {
		res, err := s.send(ctx, e, r, token)
		var f *failure
		if err == nil || n == maxAttempts || inBackground(ctx) || ctx.Err() != nil || !errors.As(err, &f) {
			return res, err
		}
		wait := delay
		switch {
		case f.code == protocol.CodeAdminNoAnswer, f.status >= 502 && f.status <= 504:
		case f.status == http.StatusTooManyRequests && f.wait <= longestWait:
			wait = cmp.Or(f.wait, delay)
		default:
			return nil, err
		}
		if s.c.sleep(ctx, wait) != nil {
			return nil, err
		}
		delay *= 2
	}
}

// address has the parts of r in the path of e.
func (s *session) address(e *endpoint, r request) (*url.URL, error) {
	parts := strings.Split(e.path, "{}")
	if len(parts) != len(r.args)+1 {
		return nil, fmt.Errorf("%s has %d parts, not %d", e.path, len(parts)-1, len(r.args))
	}
	path := parts[0]
	for n, arg := range r.args {
		if arg == "" || arg == "." || arg == ".." {
			return nil, &failure{code: protocol.CodeAdminInvalid, text: "this ID or name cannot be sent"}
		}
		path += url.PathEscape(arg) + parts[n+1]
	}
	if len(r.query) > 0 {
		path += "?" + r.query.Encode()
	}
	return url.Parse(s.p.base() + path)
}

func origin(u *url.URL) string {
	port := cmp.Or(u.Port(), map[string]string{"http": "80", "https": "443"}[u.Scheme])
	return strings.ToLower(u.Scheme+"://"+u.Hostname()) + ":" + port
}

// send sends one request, and follows a read to another page of the same
// server. Nothing else is followed.
func (s *session) send(ctx context.Context, e *endpoint, r request, token string) (*response, error) {
	u, err := s.address(e, r)
	if err != nil {
		return nil, err
	}
	for n := 0; ; n++ {
		res, err := s.sendTo(ctx, e, r, u, token)
		if err != nil {
			return nil, err
		}
		if res.status < 300 {
			return res, nil
		}
		place := res.header.Get("Location")
		if res.status >= 400 || place == "" {
			if r.hide != "" { // before anything cuts it
				res.body = []byte(hideURL(message(res.body), r.hide))
			}
			return nil, s.refused(e, res, token)
		}
		next, err := u.Parse(place)
		// 307 and 308 say that nothing was done yet. After the others, a
		// change may have been made.
		redirect := &failure{
			code: protocol.CodeAdminRedirect, status: res.status,
			unsure: res.status != http.StatusTemporaryRedirect && res.status != http.StatusPermanentRedirect,
		}
		switch {
		case err != nil:
			redirect.text = "the server sends the request to a place that is no address"
		case origin(next) != origin(u) || next.User != nil:
			redirect.text = "the server sends the request to " + s.clean(next.Scheme+"://"+next.Host, token) +
				". It was not followed, so the token or key was not sent there. If this is the right server, change the address in the profile"
		case e.method != http.MethodGet:
			redirect.text = "the server sends the request to another page, and only reading is followed. Check the address in the profile"
		case n == maxRedirects:
			redirect.text = "the server sends the request around too often"
		default:
			u = next
			continue
		}
		return nil, redirect
	}
}

// sendTo is the only place that sends a secret, and only to the server of the
// profile.
func (s *session) sendTo(ctx context.Context, e *endpoint, r request, u *url.URL, token string) (*response, error) {
	base, err := url.Parse(s.p.base())
	if err != nil || origin(u) != origin(base) {
		return nil, &failure{code: protocol.CodeAdminRedirect, text: "this is not the server of the profile"}
	}
	var body io.Reader
	contentType := ""
	switch b := r.body.(type) {
	case nil:
	case url.Values:
		body, contentType = strings.NewReader(b.Encode()), "application/x-www-form-urlencoded"
	case hujson:
		body, contentType = strings.NewReader(string(b)), typeHuJSON
	default:
		text, err := json.Marshal(b)
		if err != nil {
			return nil, err
		}
		body, contentType = bytes.NewReader(text), "application/json"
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
	// As late as possible: a kill switch may just have been turned on.
	w, err := s.c.allow(ctx, s, e)
	if err != nil {
		return nil, err
	}
	var connected atomic.Bool
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		GotConn: func(httptrace.GotConnInfo) { connected.Store(true) },
	})
	req, err := http.NewRequestWithContext(ctx, e.method, u.String(), body)
	if err != nil {
		return nil, &failure{code: protocol.CodeAdminInvalid, text: "the request is not valid"}
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "TailSocks")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	for name, value := range r.header {
		req.Header.Set(name, value)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := s.transport(w, e.change).RoundTrip(req) // unlike a Client it follows nothing
	if err != nil {
		return nil, s.noAnswer(err, token, connected.Load())
	}
	defer res.Body.Close()
	out := &response{status: res.StatusCode, header: res.Header}
	if out.body, err = io.ReadAll(io.LimitReader(res.Body, maxAnswer+1)); err != nil {
		if out.status >= 400 {
			out.body = nil // the status says enough
			return out, nil
		}
		return nil, s.noAnswer(err, token, true)
	}
	if len(out.body) > maxAnswer {
		return nil, &failure{
			code: protocol.CodeAdminUnclear, unsure: true,
			text: fmt.Sprintf("the answer has more than %d MB", maxAnswer>>20),
		}
	}
	return out, nil
}

// allow says which way a request may take right now.
func (c *Console) allow(ctx context.Context, s *session, e *endpoint) (way, error) {
	return c.allowTo(ctx, s, e, "")
}

// allowTo is allow for an address that is not the profile's, see wayTo.
func (c *Console) allowTo(ctx context.Context, s *session, e *endpoint, target string) (way, error) {
	accounts := c.host.Accounts()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.sessions[s.p.ID] != s {
		return way{}, &failure{code: protocol.CodeAdminChanged, text: "the profile has changed meanwhile"}
	}
	if e.change && (!s.p.Writable || inBackground(ctx)) {
		return way{}, readOnly()
	}
	w, err := c.wayTo(s.p, accounts, target)
	if err != nil {
		return w, &failure{code: protocol.CodeState, text: clean(err.Error())}
	}
	if !sameWay(ctx, s.p, w, accounts) {
		return w, otherWay()
	}
	if w.ask != nil && c.allowed[s.p.ID] != w.ask.Key {
		return w, &failure{code: protocol.CodeAdminAsk, text: "this request needs your answer first: how the profile connects is risky now"}
	}
	return w, nil
}

func readOnly() error {
	return &failure{code: protocol.CodeAdminReadOnly, text: "this profile is read-only, so nothing was sent"}
}

// clean also hides keys that are not ours: in an error, a server can repeat
// one that it has just made, and errors are in the journal.
func (s *session) clean(text, token string) string {
	for _, secret := range []string{s.secret, token, s.password, url.QueryEscape(s.password), url.PathEscape(s.password)} {
		if len(secret) >= 8 {
			text = strings.ReplaceAll(text, secret, "***")
		}
	}
	if s.p.Kind == kindHeadscale {
		text = oldServerKey.ReplaceAllString(text, "***")
	}
	return clean(anyKey.ReplaceAllString(text, "$1-***"))
}

func (s *session) noAnswer(err error, token string, sent bool) error {
	text := s.clean(err.Error(), token)
	switch {
	case s.ctx.Err() != nil:
		text = "the profile has changed meanwhile"
	case errors.Is(err, context.DeadlineExceeded):
		text = "the server did not answer in time"
	case errors.Is(err, context.Canceled):
		text = "the request was cancelled"
	}
	return &failure{code: protocol.CodeAdminNoAnswer, text: text, unsure: sent}
}

// refused is a status from 300 on as an error, with the server's words. It
// follows errorFor in Android's TailscaleBackend.kt and HeadscaleHttp.kt.
func (s *session) refused(e *endpoint, res *response, token string) error {
	words := s.clean(message(res.body), token)
	f := &failure{status: res.status, request: s.clean(res.header.Get("X-Tailscale-Request-Id"), token)}
	text := "the server answered " + strconv.Itoa(res.status)
	switch {
	case res.status == 400 || res.status == 422:
		f.code = protocol.CodeAdminInvalid
	case res.status == 401:
		f.code = protocol.CodeAdminUnauthorized
	case res.status == 402:
		f.code = protocol.CodeAdminPlan
	case res.status == 403:
		f.code = protocol.CodeAdminForbidden
		if s.p.Kind == kindOAuth && e.scope != "" {
			scope := e.scope
			if !e.change {
				scope += ":read"
			}
			text += ", the OAuth client may need the scope " + scope
		}
	case res.status == 404:
		f.code = protocol.CodeAdminMissing
	case res.status == 409 || res.status == 412:
		f.code = protocol.CodeAdminConflict
	case res.status == 429:
		f.code, f.wait = protocol.CodeAdminLimited, retryAfter(res.header, s.c.now())
		if f.wait > 0 {
			text += ", try again in " + f.wait.Round(time.Second).String()
		}
	case res.status >= 500:
		f.code, f.unsure = protocol.CodeAdminServer, true
		// Up to 0.29, Headscale says it like this if something is not there,
		// or if it refuses a value.
		if code, ok := gatewayCode(res.body); s.p.Kind == kindHeadscale && res.status == 500 && words != "" {
			switch {
			case notFound.MatchString(words):
				f.code, f.unsure = protocol.CodeAdminMissing, false
			case ok && code != 0:
				f.code, f.unsure = protocol.CodeAdminInvalid, false
			}
		}
	default:
		f.code, f.unsure = protocol.CodeAdminUnclear, true
	}
	if words != "" {
		text += ": " + words
	}
	f.text = text
	return f
}

var notFound = regexp.MustCompile(`(?i)record not found|not found|no such`)

// gatewayCode is the code in Headscale's {"code": 2, "message": "..."}.
func gatewayCode(body []byte) (code int, ok bool) {
	var answer struct {
		Code *int `json:"code"`
	}
	if json.Unmarshal(body, &answer) != nil || answer.Code == nil {
		return 0, false
	}
	return *answer.Code, true
}

// message finds the server's words in any of its errors: those of Tailscale,
// of Headscale's old gateway and of its new API (RFC 9457), or plain text.
func message(body []byte) string {
	body = bytes.TrimSpace(body)
	var all map[string]json.RawMessage
	if json.Unmarshal(body, &all) != nil {
		line, _, _ := strings.Cut(string(body), "\n")
		if strings.HasPrefix(line, "<") {
			return "" // a web page
		}
		return line
	}
	text := ""
	for _, name := range []string{"message", "detail", "error_description", "title", "error"} {
		if json.Unmarshal(all[name], &text) == nil && strings.TrimSpace(text) != "" {
			break
		}
		text = ""
	}
	var details []struct {
		Message string `json:"message"`
	}
	parts := []string{}
	if json.Unmarshal(all["errors"], &details) == nil {
		for _, detail := range details {
			if detail.Message != "" {
				parts = append(parts, detail.Message)
			}
		}
	}
	if len(parts) == 0 {
		return text
	}
	return strings.TrimPrefix(text+": "+strings.Join(parts, "; "), ": ")
}

// retryAfter is 0 if the server does not say it, or says something impossible.
func retryAfter(h http.Header, now time.Time) time.Duration {
	text := strings.TrimSpace(h.Get("Retry-After"))
	wait := time.Duration(0)
	if seconds, err := strconv.ParseInt(text, 10, 32); err == nil {
		wait = time.Duration(seconds) * time.Second
	} else if at, err := http.ParseTime(text); err == nil {
		wait = at.Sub(now)
	}
	if wait < 0 || wait > 24*time.Hour {
		return 0
	}
	return wait
}
