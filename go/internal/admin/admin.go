// Package admin is the admin console: it reads and changes a tailnet through
// the admin API of Tailscale or of a Headscale.
//
// A new page needs: its requests (reads, changes, see request.go), a list (see
// lists.go), and for its changes one entry in kinds (see plan.go). Profiles,
// secrets, the way to the server, read-only, the question before a change and
// the journal then work by themselves.
//
// It carries over the behaviour of Android's admin console (c2224f4b,
// app/src/main/java/io/github/bropines/tailscaled/admin and
// appctr/adminhttp.go).
package admin

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// Host is what the console needs from the layer.
type Host interface {
	// Accounts are those of the snapshot, in a new slice. It is fast.
	Accounts() []protocol.Account
	// TUN is the device of TUN, or nil if there is none.
	TUN(ctx context.Context) *TUN
	// TUNWay is another text whenever TUN may take the layer's own connections
	// another way, or no way. known is false if that is not certain.
	TUNWay(ctx context.Context) (way string, known bool)
	// Dial connects through the proxy of an account, and never around it.
	Dial(ctx context.Context, account, addr string) (net.Conn, error)
	// Regions are the DERP regions that a connected account uses now. It only
	// asks the account's tailscaled, which sends nothing for it.
	Regions(ctx context.Context, account string) ([]Region, error)
}

// TUN is its device as an account without an ID. Self or Prefs is missing if it
// is not known whether there is such a device or an exit node.
type TUN struct {
	protocol.Account
	// AnyServer: it is not known which server it belongs to. An empty
	// ControlURL would mean Tailscale.
	AnyServer bool
}

type Console struct {
	dir     string
	host    Host
	secrets Secrets
	kept    *keptSecrets // the same as secrets
	journal journal
	environ []string // for the proxy; nil is our own
	slots   chan struct{}

	// Changed, if it is set, hears about each change of Found. Set it before
	// anything else.
	Changed func()

	checking sync.Mutex // one check in the background at a time

	// templates are the downloaded ones, see templatesremote.go. templatesURL
	// is another index in tests.
	templates    templateStore
	templatesURL string

	// In tests: every direct connection, TLS, the clock, waiting and timers.
	dial  func(ctx context.Context, network, addr string) (net.Conn, error)
	tls   *tls.Config
	now   func() time.Time
	sleep func(ctx context.Context, d time.Duration) error
	after func(d time.Duration, f func()) (stop func() bool)

	mu       sync.Mutex // never held during a request
	loaded   bool
	profiles []Profile
	allowed  map[string]string // profile -> the key of the question with a yes
	sessions map[string]*session
	lists    map[listKey]*listEntry
	plans    map[string]*plan // the last one of each profile
	checks   map[string]*checks
}

// maxRequests run at the same time.
const maxRequests = 4

func New(root string, host Host, environ []string) *Console {
	dir := filepath.Join(root, "admin")
	kept := newKeptSecrets(newSystemStore())
	return &Console{
		dir: dir, host: host, environ: environ,
		secrets: kept, kept: kept,
		journal:  journal{path: filepath.Join(dir, "journal.jsonl")},
		slots:    make(chan struct{}, maxRequests),
		dial:     (&net.Dialer{Timeout: connectTimeout}).DialContext,
		now:      time.Now,
		sleep:    sleep,
		after:    func(d time.Duration, f func()) func() bool { return time.AfterFunc(d, f).Stop },
		checks:   map[string]*checks{},
		allowed:  map[string]string{},
		sessions: map[string]*session{},
		lists:    map[listKey]*listEntry{},
		plans:    map[string]*plan{},
	}
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// session is a profile with its secret, as they are now. After a change of
// either of them, or after "remove", there is a new one, and this one ends
// with all that it knew.
type session struct {
	c      *Console
	p      Profile
	secret string
	// password is the one of its SOCKS5 proxy, only to hide it in errors.
	password string
	ctx      context.Context // ends with it
	end      context.CancelFunc

	conns  conns
	tokens tokens
	server server
	own    own

	policies policies

	change  sync.Mutex   // one change at a time
	log     sync.Mutex   // one log is read at a time
	changed atomic.Int64 // grows with each change, see outdated

	mu    sync.Mutex
	plain bool // see tailscale.devices
	fetch map[string]*fetch
}

// session returns the profile's one, which needs a secret.
func (c *Console) session(id string) (*session, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.load(); err != nil {
		return nil, err
	}
	n := slices.IndexFunc(c.profiles, func(p Profile) bool { return p.ID == id })
	if n < 0 {
		return nil, noProfile(id)
	}
	if s := c.sessions[id]; s != nil {
		return s, nil
	}
	secret, err := c.secrets.Get(id)
	if err != nil {
		return nil, err
	}
	if secret == "" {
		return nil, &failure{code: protocol.CodeAdminNoSecret, text: "the token or key of this profile is not known: enter it"}
	}
	password, err := c.secrets.Get(socksSecret(id))
	if err != nil {
		return nil, err
	}
	s := &session{c: c, p: c.profiles[n], secret: secret, password: password, fetch: map[string]*fetch{}}
	s.ctx, s.end = context.WithCancel(context.Background())
	c.sessions[id] = s
	return s, nil
}

// forget ends the profile's session and drops everything that came from it.
// It needs mu.
func (c *Console) forget(id string) {
	if s := c.sessions[id]; s != nil {
		s.end()
		s.conns.close()
		s.tokens.forget()
		delete(c.sessions, id)
	}
	for key := range c.lists {
		if key.profile == id {
			delete(c.lists, key)
		}
	}
	c.endChecks(id)
	delete(c.plans, id)
	delete(c.allowed, id)
}

// Profiles asks no server.
func (c *Console) Profiles() (protocol.AdminProfiles, error) {
	accounts := c.host.Accounts()
	c.mu.Lock()
	defer c.mu.Unlock()
	out := protocol.AdminProfiles{Profiles: []protocol.AdminProfile{}, Lasting: c.secrets.Lasting()}
	if err := c.load(); err != nil {
		return out, err
	}
	for _, p := range c.profiles {
		view := protocol.AdminProfile{
			ID: p.ID, Name: p.Name, Kind: p.Kind, URL: p.URL, Tailnet: p.Tailnet, ClientID: p.ClientID,
			Writable: p.Writable, Via: p.Via, SocksAddress: p.SocksAddress, SocksUser: p.SocksUser,
			KeepSecret: p.Keep,
		}
		secret, err := c.secrets.Get(p.ID)
		view.Secret = secret != ""
		if p.SocksUser != "" {
			password, passwordErr := c.secrets.Get(socksSecret(p.ID))
			view.SocksPassword, err = password != "", errors.Join(err, passwordErr)
		}
		way, wayErr := c.way(p, accounts)
		view.Proxy = way.shown
		if err = errors.Join(err, wayErr); err != nil {
			view.Problem = clean(err.Error())
		} else if way.ask != nil && c.allowed[p.ID] != way.ask.Key {
			view.Ask = way.ask
		}
		view.Checks = c.checksView(p, way, wayErr, accounts)
		out.Profiles = append(out.Profiles, view)
	}
	return out, nil
}

// Save makes or replaces a profile.
func (c *Console) Save(params protocol.AdminProfileParams) (protocol.AdminProfiles, error) {
	p, err := Profile{
		ID: params.Profile, Name: params.Name, Kind: params.Kind, URL: params.URL, Tailnet: params.Tailnet,
		ClientID: params.ClientID, Writable: params.Writable, Via: params.Via,
		SocksAddress: params.SocksAddress, SocksUser: params.SocksUser,
	}.check()
	if err != nil {
		return protocol.AdminProfiles{}, bad(err)
	}
	if p.Via == viaSocks && p.SocksAddress == "" {
		return protocol.AdminProfiles{}, bad(noSocksAddress())
	}
	isAccount := func(a protocol.Account) bool { return a.ID == p.Via }
	if p.Via != "" && p.Via != viaSocks && !slices.ContainsFunc(c.host.Accounts(), isAccount) {
		return protocol.AdminProfiles{}, bad(errors.New("the account for the connection is not there"))
	}
	left, err := c.save(p, params.KeepSecret)
	if err != nil {
		return protocol.AdminProfiles{}, err
	}
	return c.withLeft(left)
}

// withLeft is Profiles with the warning of a delete that did not work.
func (c *Console) withLeft(left string) (protocol.AdminProfiles, error) {
	out, err := c.Profiles()
	out.Left = left
	return out, err
}

// leftText says what the user has to delete by hand. The store's reason has no
// secret in it.
func leftText(what, id string, err error) string {
	return fmt.Sprintf("%s could not be deleted: %s; remove the entries %s/%s and %s/%s from the system's password store by hand",
		what, clean(err.Error()), storeService, id, storeService, socksSecret(id))
}

// save stores the profile. keep is the setting of F130; nil changes nothing,
// which is what an older client means by not sending it.
func (c *Console) save(p Profile, keep *bool) (left string, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.load(); err != nil {
		return "", err
	}
	all := slices.Clone(c.profiles)
	if p.ID == "" {
		if len(all) >= maxProfiles {
			return "", bad(errors.New("there are too many admin profiles"))
		}
		p.ID = strings.ToLower(rand.Text())
		p.Keep = keep != nil && *keep // there is no secret yet
		return "", c.store(append(all, p))
	}
	n := slices.IndexFunc(all, func(q Profile) bool { return q.ID == p.ID })
	if n < 0 {
		return "", noProfile(p.ID)
	}
	p.Checks = all[n].Checks && all[n].sameServer(p)
	// First, so that the old secret never belongs to a new server. If the
	// profile then cannot be stored, it has to be entered again.
	// A stored secret that cannot be deleted is a warning: it is bound to its
	// server and is not used for another one.
	var stale error
	if !all[n].sameServer(p) {
		stale = errors.Join(stale, c.secrets.Delete(p.ID))
	}
	if all[n].Via == viaSocks && !all[n].sameSocks(p) {
		stale = errors.Join(stale, c.secrets.Delete(socksSecret(p.ID)))
	}
	if stale != nil {
		left = leftText("the stored secret that no longer fits the profile", p.ID, stale)
	}
	p.Keep = all[n].Keep
	if keep != nil {
		p.Keep = *keep
	}
	if p.Keep && !all[n].Keep {
		// What the memory has now goes to the store. If that fails, the
		// setting stays off and no half of it stays behind.
		if err := c.kept.keepOn(p); err != nil {
			return "", errors.Join(err, c.kept.keepOff(p))
		}
	} else if !p.Keep && all[n].Keep {
		// The setting is off even if the entry cannot be deleted.
		if err := c.kept.keepOff(all[n]); err != nil {
			left = leftText("the stored secret of the profile, which no longer keeps it,", p.ID, errors.Join(stale, err))
		}
	}
	c.forget(p.ID)
	all[n] = p
	return left, c.store(all)
}

// Remove also removes the secret. The journal stays.
func (c *Console) Remove(id string) (protocol.AdminProfiles, error) {
	var left string
	remove := func() error {
		c.mu.Lock()
		defer c.mu.Unlock()
		if err := c.load(); err != nil {
			return err
		}
		n := slices.IndexFunc(c.profiles, func(p Profile) bool { return p.ID == id })
		if n < 0 {
			return noProfile(id)
		}
		// The store never blocks a removal: a failure is a warning.
		if err := errors.Join(c.secrets.Delete(id), c.secrets.Delete(socksSecret(id))); err != nil {
			left = leftText("the stored secret of the removed profile", id, err)
		}
		c.forget(id)
		return c.store(slices.Delete(slices.Clone(c.profiles), n, n+1))
	}
	if err := remove(); err != nil {
		return protocol.AdminProfiles{}, err
	}
	return c.withLeft(left)
}

// SetSecret ends what runs with the old secret.
func (c *Console) SetSecret(id, secret string) (protocol.AdminProfiles, error) {
	secret, err := checkSecret(secret)
	if err != nil {
		return protocol.AdminProfiles{}, bad(err)
	}
	set := func() error {
		c.mu.Lock()
		defer c.mu.Unlock()
		if err := c.load(); err != nil {
			return err
		}
		if !slices.ContainsFunc(c.profiles, func(p Profile) bool { return p.ID == id }) {
			return noProfile(id)
		}
		c.forget(id)
		if secret == "" {
			return c.secrets.Delete(id)
		}
		return c.secrets.Set(id, secret)
	}
	if err := set(); err != nil {
		return protocol.AdminProfiles{}, err
	}
	return c.Profiles()
}

// Allow is the user's yes. It is only for the question as it is right now.
func (c *Console) Allow(id, key string) (protocol.AdminProfiles, error) {
	accounts := c.host.Accounts()
	allow := func() error {
		c.mu.Lock()
		defer c.mu.Unlock()
		if err := c.load(); err != nil {
			return err
		}
		n := slices.IndexFunc(c.profiles, func(p Profile) bool { return p.ID == id })
		if n < 0 {
			return noProfile(id)
		}
		way, err := c.way(c.profiles[n], accounts)
		if err != nil {
			return err
		}
		if way.ask == nil || way.ask.Key != key {
			return &failure{code: protocol.CodeAdminChanged, text: "the question has changed, so this is no answer to it"}
		}
		c.allowed[id] = key
		return nil
	}
	if err := allow(); err != nil {
		return protocol.AdminProfiles{}, err
	}
	return c.Profiles()
}
