package admin

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// The API keys of a Headscale itself. The requests are those of
// HeadscaleV1Api.kt in Android (a9dae8cc), in all versions from 0.25 on.
var (
	hsServerKeys      = reads("", "/api/v1/apikey")
	hsCreateServerKey = changes("", http.MethodPost, "/api/v1/apikey")
	hsEndServerKey    = changes("", http.MethodPost, "/api/v1/apikey/expire")
)

func init() {
	addKind(protocol.AdminServerKeyCreate, kind{check: checkNewServerKey, look: lookNewServerKey, apply: applyNewServerKey})
	addKind(protocol.AdminServerKeyEnd, kind{targets: 1, check: checkNothing, look: lookServerKey, apply: applyEndServerKey})
}

const (
	maxServerKeyDays = 365 // the most that Android offers
	// The server's clock says when a key has ended, and ours can be behind it.
	clocksDiffer = time.Minute
)

// listedKey is what a list shows: 12 characters from 0.28 on, and 7 of an
// older key, to which the newer servers add the stars.
var listedKey = regexp.MustCompile(`^(?:hskey-api-([A-Za-z0-9_-]{12})-\*\*\*|([A-Za-z0-9_-]{7})(?:\*\*\*)?)$`)

// serverKeyID is the part of a key in a list that also ends it, or "".
func serverKeyID(listed string) string {
	m := listedKey.FindStringSubmatch(listed)
	if m == nil {
		return ""
	}
	return m[1] + m[2] // one of them is empty
}

func (h headscale) serverKeys(ctx context.Context) (all []protocol.AdminServerKey, unread int, err error) {
	res, err := h.s.read(ctx, hsServerKeys, request{})
	if err != nil {
		return nil, 0, err
	}
	answers, unread, err := decodeList[struct {
		Prefix   string `json:"prefix"`
		Expires  string `json:"expiration"`
		Created  string `json:"createdAt"`
		LastSeen string `json:"lastSeen"`
	}](res, "apiKeys")
	for _, a := range answers {
		id := serverKeyID(a.Prefix)
		if id == "" {
			unread++
			continue
		}
		all = append(all, protocol.AdminServerKey{
			Prefix: id, Created: unix(a.Created), Expires: unix(a.Expires), LastSeen: unix(a.LastSeen),
		})
	}
	return all, unread, err
}

func readServerKeys(ctx context.Context, b backend) ([]protocol.AdminServerKey, int, error) {
	h, ok := b.(headscale)
	if !ok {
		return nil, 0, unsupported("only a Headscale has API keys of its own")
	}
	return h.serverKeys(ctx)
}

// ownServerKey is the ID of the one that the profile uses, or "" if that is
// not certain.
func (s *session) ownServerKey(all []protocol.AdminServerKey) string {
	id := serverKeyID(keyID(s.p.Kind, s.secret))
	if id == "" || countKey(all, id) != 1 {
		return ""
	}
	return id
}

func countKey(all []protocol.AdminServerKey, id string) (n int) {
	for _, k := range all {
		if k.Prefix == id {
			n++
		}
	}
	return n
}

// ServerKeys answers from memory unless a new list is wanted.
func (c *Console) ServerKeys(ctx context.Context, p protocol.AdminListParams) (out protocol.AdminServerKeys, err error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	s, err := c.session(p.Profile)
	if err != nil {
		return out, err
	}
	all, info, err := list(ctx, s, protocol.AdminPartServerKeys, maxAge(p.Refresh), readServerKeys)
	if err != nil {
		return out, err
	}
	own := s.ownServerKey(all)
	out = protocol.AdminServerKeys{List: info, Keys: slices.Clone(all), OwnKnown: own != ""}
	for n := range out.Keys {
		out.Keys[n].Own = own != "" && out.Keys[n].Prefix == own
	}
	return out, nil
}

func lookServerKey(ctx context.Context, l *looker, id string) (out protocol.AdminPlanned, err error) {
	all, _, err := readServerKeys(ctx, l.b)
	if err != nil {
		return out, err
	}
	n := slices.IndexFunc(all, func(k protocol.AdminServerKey) bool { return k.Prefix == id })
	if n < 0 {
		return out, missing("this key is not there any more")
	}
	out = protocol.AdminPlanned{ID: id, Name: id}
	soon := l.s.c.now().Add(clocksDiffer).Unix()
	switch own := l.s.ownServerKey(all); {
	case own == id:
		out.Skip = protocol.AdminSkipOwnKey
	case own == "" || countKey(all, id) != 1:
		out.Skip = protocol.AdminSkipMaybeOwnKey
	case all[n].Expires != 0 && all[n].Expires <= soon:
		out.Skip = protocol.AdminSkipUnchanged
	default:
		out.Warnings = warnings(protocol.AdminWarnProgram)
	}
	return out, nil
}

// Of the errors of the server, only this one says that nothing was done.
var noServerKey = regexp.MustCompile(`^the server answered 500: record not found$`)

func applyEndServerKey(ctx context.Context, b backend, c *change) (string, error) {
	h, ok := b.(headscale)
	if !ok {
		return "", unsupported(c.params.Action)
	}
	if _, err := h.s.write(ctx, hsEndServerKey, request{body: fields{"prefix": c.ID}}); err != nil {
		return "", onlySure(err, noServerKey, "")
	}
	return "", nil
}

func checkNewServerKey(p *protocol.AdminChangeParams) error {
	if p.Days < 1 || p.Days > maxServerKeyDays {
		return fmt.Errorf("a key of the server can be valid from 1 to %d days", maxServerKeyDays)
	}
	return nil
}

func lookNewServerKey(_ context.Context, l *looker, _ string) (protocol.AdminPlanned, error) {
	return protocol.AdminPlanned{
		Name: l.s.p.base(), After: []string{strconv.Itoa(l.params.Days)}, Warnings: warnings(protocol.AdminWarnServerKey),
	}, nil
}

// oldServerKey has no prefix by which session.clean would hide it. It is made
// before 0.28. Its second part is longer than this.
var oldServerKey = regexp.MustCompile(`[A-Za-z0-9_-]{7}\.[A-Za-z0-9_-]{24,}`)

func applyNewServerKey(ctx context.Context, b backend, c *change) (string, error) {
	h, ok := b.(headscale)
	if !ok {
		return "", unsupported(c.params.Action)
	}
	end := h.s.c.now().Add(time.Duration(c.params.Days) * 24 * time.Hour)
	res, err := h.s.write(ctx, hsCreateServerKey, request{body: fields{"expiration": end.UTC().Format(time.RFC3339)}})
	if err != nil {
		// No error of the server says for sure that there is no new key.
		return "", onlySure(err, nil, "")
	}
	answer, err := decode[struct {
		Key string `json:"apiKey"`
	}](res, "the new key")
	if err != nil {
		return "", keyLost()
	}
	return createdKey(answer.Key)
}
