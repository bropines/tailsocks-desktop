package admin

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// Letting in or refusing a device that waits at a Headscale. The formats and
// requests are those of RegistrationLink.kt, HeadscaleV1Api.kt and
// HeadscaleChanges.kt in Android (a9dae8cc). Here the whole text must fit.
var (
	hsRegister    = changes("", http.MethodPost, "/api/v1/auth/register") // from 0.29
	hsRegisterOld = changes("", http.MethodPost, "/api/v1/node/register")
	hsRefuse      = changes("", http.MethodPost, "/api/v1/auth/reject")
)

func init() {
	addKind(protocol.AdminDeviceRegister, kind{check: checkRegister, look: lookRegister, apply: applyRegister})
	addKind(protocol.AdminDeviceRefuse, kind{check: checkRegister, look: lookRegister, apply: applyRefuse})
}

// registersByAuth: the keys have a prefix, and a device can be refused.
func (v version) registersByAuth() bool { return v.from(29) }

const (
	newKeyPrefix = "hskey-authreq-"
	maxLink      = 1000
	shownOfKey   = 8 // as many characters as in Android

	aKey = `((?:` + newKeyPrefix + `)?[A-Za-z0-9_-]{24})`
)

var (
	onlyKey = regexp.MustCompile(`^` + aKey + `$`)
	// The path of the server itself can come first.
	keyInPath = regexp.MustCompile(`^((?:/[A-Za-z0-9._~-]+)*)/register/(?:confirm/)?` + aKey + `$`)
	// The commands that Headscale shows for it. Their user is not used.
	keyInCommand = regexp.MustCompile(`^headscale (?:nodes|auth) register (?:--user[ =]\S+ )?--(?:key|auth-id)[ =]` +
		aKey + `(?: --user[ =]\S+)?$`)
)

// registration is what a link says. server is empty if there is no link.
type registration struct{ key, server string }

// readWaiting never repeats the text in its error.
func readWaiting(text string) (w registration, err error) {
	none := errors.New("this is no registration link or key of a Headscale: it is like " +
		"https://headscale.example.com/register/… and has nothing else in it")
	if len(text) > maxLink || strings.ContainsFunc(text, func(r rune) bool { return r > '~' }) {
		return w, none
	}
	line := strings.Join(strings.Fields(text), " ")
	line = strings.TrimPrefix(line, "To authenticate, visit: ") // as "tailscale up" shows it
	if m := onlyKey.FindStringSubmatch(line); m != nil {
		return registration{key: m[1]}, nil
	}
	if m := keyInCommand.FindStringSubmatch(line); m != nil {
		return registration{key: m[1]}, nil
	}
	u, err := url.Parse(line)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Hostname() == "" || u.User != nil ||
		strings.ContainsAny(line, "?#") {
		return w, none
	}
	m := keyInPath.FindStringSubmatch(u.EscapedPath())
	if m == nil {
		return w, none
	}
	return registration{m[2], strings.ToLower(u.Scheme+"://"+u.Host) + m[1]}, nil
}

// sameAddress says that two addresses of servers are the same one. One server
// can have several, so others are not certainly another server.
func sameAddress(a, b string) bool {
	u, errA := url.Parse(a)
	v, errB := url.Parse(b)
	return errA == nil && errB == nil && origin(u) == origin(v) && strings.Trim(u.Path, "/") == strings.Trim(v.Path, "/")
}

func checkRegister(p *protocol.AdminChangeParams) error {
	if p.Register == nil {
		return errors.New("it does not say which device waits")
	}
	if _, err := readWaiting(p.Register.Link); err != nil {
		return err
	}
	switch registers := p.Action == protocol.AdminDeviceRegister; {
	case registers && !validID(p.Register.User):
		return errors.New("choose the user whose device it will be")
	case !registers && p.Register.User != "":
		return errors.New("a device is refused without a user")
	}
	return nil
}

// registerUser needs a name that is certainly only of this user: the server
// takes no ID.
func (h headscale) registerUser(ctx context.Context, id string) (string, error) {
	all, unread, err := h.oldUsers(ctx)
	if err != nil {
		return "", err
	}
	n := slices.IndexFunc(all, func(u hsUserAnswer) bool { return u.ID == id })
	if n < 0 {
		return "", missing("this user is not there any more")
	}
	name := all[n].Login
	if unread > 0 || name == "" || !exact([]string{name}) ||
		slices.ContainsFunc(all, func(u hsUserAnswer) bool { return u.ID != id && strings.EqualFold(u.Login, name) }) {
		return "", unsupported("it takes only a user's name, and this user has none that is certainly nobody else's")
	}
	return name, nil
}

// lookRegister asks nothing about the device, because no Headscale says
// anything about one that waits.
func lookRegister(ctx context.Context, l *looker, _ string) (out protocol.AdminPlanned, err error) {
	h, ok := l.b.(headscale)
	if !ok {
		return out, unsupported("only a Headscale registers devices like this")
	}
	w, err := readWaiting(l.params.Register.Link)
	if err != nil {
		return out, bad(err)
	}
	if prefixed := strings.HasPrefix(w.key, newKeyPrefix); prefixed != h.v.registersByAuth() {
		text := "this Headscale is " + clean(h.v.raw) + ", and the key is of one before 0.29"
		if prefixed {
			text = "this Headscale is " + clean(h.v.raw) + ", and the key is of one from 0.29 on"
		}
		return out, &failure{code: protocol.CodeAdminUnsupported, text: text}
	}
	server := l.s.p.base()
	about := &protocol.AdminRegistering{Server: server, Link: w.server, Key: "…" + w.key[len(w.key)-shownOfKey:]}
	out = protocol.AdminPlanned{Name: server, Register: about}
	if l.params.Action == protocol.AdminDeviceRegister {
		if about.User, err = h.registerUser(ctx, l.params.Register.User); err != nil {
			return protocol.AdminPlanned{}, err
		}
		out.After = []string{about.User}
	}
	switch {
	case w.server == "":
		out.Warnings = warnings(protocol.AdminWarnAnyServer)
	case !sameAddress(w.server, server):
		out.Warnings = warnings(protocol.AdminWarnOtherServer)
	}
	out.Warnings = append(out.Warnings, warnings(protocol.AdminWarnAnyDevice)...)
	return out, nil
}

// A server can let the device in and fail after that, such as with its routes.
// So of its errors, only this one says that nothing was done.
var notWaiting = regexp.MustCompile(`^the server answered 500: node not found in registration cache$`)

// onlySure takes every other 5xx for a result that is not known. It also hides
// the key that the change was about.
func onlySure(err error, sure *regexp.Regexp, key string) error {
	var f *failure
	if !errors.As(err, &f) {
		return err
	}
	g := *f
	if key != "" {
		g.text = strings.ReplaceAll(g.text, key, "***")
	}
	if g.status >= 500 {
		if g.unsure = sure == nil || !sure.MatchString(g.text); g.unsure {
			g.code = protocol.CodeAdminServer
		}
	}
	return &g
}

func applyRegister(ctx context.Context, b backend, c *change) (string, error) {
	h, w, err := registering(b, c)
	if err != nil {
		return "", err
	}
	user, e := c.Register.User, hsRegister
	r := request{body: fields{"user": user, "authId": w.key}, hide: w.key}
	if !h.v.registersByAuth() {
		e, r = hsRegisterOld, request{query: url.Values{"user": {user}, "key": {w.key}}, body: fields{}, hide: w.key}
	}
	res, err := h.s.write(ctx, e, r)
	if err != nil {
		return "", onlySure(err, notWaiting, w.key)
	}
	unsure := func(text string) error {
		return &failure{code: protocol.CodeAdminUnclear, unsure: true, text: text}
	}
	answer, err := decode[struct {
		Node hsNodeAnswer `json:"node"`
	}](res, "the new device")
	if err != nil || !validID(answer.Node.ID) {
		return "", unsure("the server may have let the device in, but did not say which one. Look at the devices")
	}
	d, _ := answer.Node.view()
	c.made = &d
	if owner := answer.Node.User; owner == nil || owner.Login != user || len(answer.Node.tags()) > 0 {
		return "", unsure("the server has let the device in, but does not say that it belongs only to this user. " +
			"Look at its owner and tags, and delete it if they are not right")
	}
	return "", nil
}

func applyRefuse(ctx context.Context, b backend, c *change) (string, error) {
	h, w, err := registering(b, c)
	if err != nil {
		return "", err
	}
	_, err = h.s.write(ctx, hsRefuse, request{body: fields{"authId": w.key}, hide: w.key})
	if err != nil {
		return "", onlySure(err, notWaiting, w.key)
	}
	return "", nil
}

// registering was already checked, so its errors are mistakes in the code.
func registering(b backend, c *change) (h headscale, w registration, err error) {
	h, ok := b.(headscale)
	if !ok || c.Register == nil || c.params.Register == nil {
		return h, w, unsupported(c.params.Action)
	}
	w, err = readWaiting(c.params.Register.Link)
	return h, w, err
}
