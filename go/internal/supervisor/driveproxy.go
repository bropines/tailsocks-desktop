package supervisor

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/taildrive"
)

// The WebDAV proxy lets other programs of this computer use the folders that
// other devices share. Its handler began as Android's appctr/drive.go and
// appctr/drive_local.go (commit c2224f4be8167e51864d451da36895bbd815b58b).
//
// Who can use it: any program that knows its password, as this device. Other
// users of this computer can connect to 127.0.0.1 too, so there is no way
// without a password (it is optional on Android). It is random, is only in a
// file of its own, and is checked before anything else is. A web page does not
// know it, so it needs no guesses from Origin or Host, which Android makes.
//
// What it reaches: only the Taildrive of this account's tailscaled, through
// dialDrive, whatever address a request names. From a device on, tailscaled
// hands all headers to that device. So the password never leaves here
// (forward, keepsPassword), and a device cannot ask for it (checkAnswer). What
// is allowed on a device is up to the tailnet's rules.
//
// Two more protections are on until the user turns them off, see driveRules:
//   - A redirect from a device becomes an error. If redirects are allowed, a
//     program gets the status, Location and Refresh as the device sent them.
//     It may then connect there itself: around Taildrive, the exit node and
//     the kill switch. A careless one also sends its password there, which
//     nothing here can prevent. The proxy itself never follows one: it only
//     has a Transport. In other answers Location says where something new is,
//     and is never changed.
//   - Browsers also get drivePolicy. Without it, only the device's own policy
//     is left, which is never changed.
//
// The rest has no switch. The Destination of a request always gets Taildrive's
// address and no login. One that cannot be read is left out.
//
// Who else could connect: with userspace networking a tailnet reaches
// 127.0.0.1. The port is one of account.AllPorts, so every policy closes it,
// and Serve and the list of open ports refuse it. There is no setting to open
// it. It is recorded first, and only opened once every running daemon follows
// its new policy (Config.Follows, closeAndWait), also by a new layer. It stays
// the account's, and closed, while the proxy is off. It is in the settings,
// and starting the account does not open it, so it does not depend on the
// options of a launch.
//
// It is a part of the layer: without one it is closed. While its account is
// stopped it stays open and refuses everything, so that nobody else can get its
// port, and then the password from a program that still tries.

const (
	driveProxyUser = DefaultProxyUser // as on Android
	// The answer to a request begins after the request was sent. So this
	// is no limit for the size of a file.
	driveProxyAnswer = time.Minute
	driveProxyIdle   = 4 // connections to tailscaled

	// drivePolicy is what this core's PeerAPI sends to browsers
	// (ipnlocal/peerapi.go); a test compares them. Without it, in a browser
	// that knows the password, a page in a shared folder could use all the
	// other folders too. Other programs ignore it.
	drivePolicy = `default-src 'none'; frame-ancestors 'none'; script-src 'none'; script-src-elem 'none'; script-src-attr 'none'; style-src 'unsafe-inline'`
)

// driveRules are the user's. With the zero value both protections are on.
type driveRules struct {
	readOnly  bool
	redirects bool // a device may redirect programs
	anyPages  bool // without drivePolicy
}

// driveWant is what an open proxy was opened with. Keep it comparable.
type driveWant struct {
	port  int
	auth  string
	rules driveRules
}

// driveProxy is an Instance's. Its state is in Instance.driveState.
type driveProxy struct {
	op sync.Mutex // one change at a time; taken before Instance.op

	mu     sync.Mutex
	left   bool // it stays closed
	server *driveServer
	want   driveWant // of server
	again  *time.Timer

	// In tests: instead of closeAndWait, which takes a second, and of
	// restartDelay.
	closeFirst func() error
	delay      func(failures int) time.Duration
}

type driveServer struct {
	http     *http.Server
	upstream *http.Transport
	ln       net.Listener
}

// close also ends what is going on. After it the port is free: http.Close
// alone may not know ln yet.
func (s *driveServer) close() {
	s.ln.Close()
	s.http.Close()
	s.upstream.CloseIdleConnections()
}

// DriveProxyChange changes only the fields that are present.
type DriveProxyChange struct {
	On, ReadOnly                  *bool
	AllowRedirects, AllowAnyPages *bool
	NewPort, NewPassword          bool
}

func (i *Instance) driveProxyDir() string { return filepath.Join(i.cfg.Dir(i.acc.ID), "drive-proxy") }

// cleanDriveProxy is like cleanProxyAuth: each password has a file, whose name
// is random and is in the settings.
func (i *Instance) cleanDriveProxy(keep string) error {
	files, err := os.ReadDir(i.driveProxyDir())
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	errs := []error{err}
	for _, f := range files {
		if f.Name() != keep {
			errs = append(errs, os.Remove(filepath.Join(i.driveProxyDir(), f.Name())))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("an old password of the WebDAV proxy could not be deleted: %w", err)
	}
	return nil
}

func (i *Instance) driveProxyPassword(auth string) (string, error) {
	if auth == "" {
		return "", fmt.Errorf("%w: the WebDAV proxy has no password yet", ErrState)
	}
	password, err := account.ReadSecret(i.driveProxyDir(), auth)
	if err == nil && password == "" {
		err = errors.New("its file is missing")
	}
	if err != nil {
		return "", fmt.Errorf("the password of the WebDAV proxy cannot be read, make a new one: %w", err)
	}
	return password, nil
}

// DriveProxyLogin returns the password, for a user who asks to see or copy it.
func (i *Instance) DriveProxyLogin() (protocol.ProxyAuth, error) {
	i.webdav.op.Lock()
	defer i.webdav.op.Unlock()
	password, err := i.driveProxyPassword(i.settings().DriveAuth)
	if err != nil {
		return protocol.ProxyAuth{}, err
	}
	return protocol.ProxyAuth{User: driveProxyUser, Password: password}, nil
}

// SetDriveProxy records the change and then makes it so. freePort is only
// called for a new port.
func (i *Instance) SetDriveProxy(c DriveProxyChange, freePort func() (int, error), record func(account.Settings) error) error {
	i.webdav.op.Lock()
	defer i.webdav.op.Unlock()
	var old account.Settings
	var left error
	err := i.SetSettings(func(s *account.Settings) (err error) {
		old = *s
		if c.On != nil {
			s.DriveOn = account.OnlyTrue(*c.On)
		}
		if c.ReadOnly != nil {
			s.DriveReadOnly = *c.ReadOnly
		}
		if c.AllowRedirects != nil {
			s.DriveRedirects = account.OnlyTrue(*c.AllowRedirects)
		}
		if c.AllowAnyPages != nil {
			s.DriveAnyPages = account.OnlyTrue(*c.AllowAnyPages)
		}
		if c.NewPort || bool(s.DriveOn) && s.DrivePort == 0 {
			if s.DrivePort, err = freePort(); err != nil {
				return err
			}
		}
		if c.NewPassword || bool(s.DriveOn) && s.DriveAuth == "" {
			s.DriveAuth = rand.Text()
		}
		return nil
	}, func(s account.Settings) error {
		if s.DriveAuth == old.DriveAuth {
			return record(s)
		}
		// This changes nothing, but fails if the account was removed
		// meanwhile. Then its folder must not come back.
		if err := record(old); err != nil {
			return err
		}
		err := account.WriteSecret(i.driveProxyDir(), s.DriveAuth, rand.Text())
		if err == nil {
			err = record(s)
		}
		if err != nil {
			return errors.Join(err, i.cleanDriveProxy(old.DriveAuth))
		}
		left = i.cleanDriveProxy(s.DriveAuth)
		return nil
	})
	// Also after an error: the change may be recorded, although not every
	// policy could be written. Then nothing is opened below either.
	return errors.Join(err, left, i.applyDriveProxy())
}

// OpenDriveProxy is for a new layer, if the user wants the proxy. It does not
// wait: the state says what becomes of it.
func (i *Instance) OpenDriveProxy() {
	if i.settings().DriveOn {
		go i.tryDriveProxy(1)
	}
}

// tryDriveProxy tries again only after errDriveFollows, and only as often as
// tailscaled is started again: the Start of its account may be replacing that
// daemon right now.
func (i *Instance) tryDriveProxy(attempt int) {
	d := &i.webdav
	d.op.Lock()
	defer d.op.Unlock()
	err := i.applyDriveProxy() // nothing if it is off or open by now
	d.mu.Lock()
	defer d.mu.Unlock()
	if err == nil || d.left {
		return
	}
	i.logf("%v", err)
	if errors.Is(err, errDriveFollows) && attempt <= account.DefaultRestarts {
		delay := restartDelay
		if d.delay != nil {
			delay = d.delay
		}
		d.again = time.AfterFunc(delay(attempt), func() { i.tryDriveProxy(attempt + 1) })
	}
}

// applyDriveProxy opens or closes the proxy as the settings say. It needs
// webdav.op.
func (i *Instance) applyDriveProxy() error {
	s, d := i.settings(), &i.webdav
	want := driveWant{s.DrivePort, s.DriveAuth, driveRules{s.DriveReadOnly, bool(s.DriveRedirects), bool(s.DriveAnyPages)}}
	d.mu.Lock()
	if d.left || bool(s.DriveOn) && d.server != nil && d.want == want {
		d.mu.Unlock()
		return nil
	}
	old := d.server
	d.server = nil
	d.mu.Unlock()
	if old != nil {
		old.close()
	}
	if !s.DriveOn {
		i.setDriveProxy(protocol.DriveProxyOff, "")
		return nil
	}
	i.setDriveProxy(protocol.DriveProxyStarting, "")
	server, err := i.openDriveProxy(want)
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.left {
		if server != nil {
			server.close()
		}
		return nil
	}
	if err != nil {
		err = fmt.Errorf("the WebDAV proxy is closed: %w", err)
		i.setDriveProxy(protocol.DriveProxyFailed, err.Error())
		return err
	}
	d.server, d.want = server, want
	i.setDriveProxy(protocol.DriveProxyOpen, "") // before it can say that it has ended
	go i.serveDriveProxy(server)
	return nil
}

func (i *Instance) serveDriveProxy(server *driveServer) {
	err := server.http.Serve(server.ln)
	d := &i.webdav
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.server == server { // nobody has closed it
		server.close()
		d.server = nil
		i.logf("the WebDAV proxy has ended: %v", err)
		i.setDriveProxy(protocol.DriveProxyFailed, fmt.Sprintf("the WebDAV proxy has ended: %v", err))
	}
}

// leaveDriveProxy closes it for good. It never waits for a change.
func (i *Instance) leaveDriveProxy() {
	d := &i.webdav
	d.mu.Lock()
	defer d.mu.Unlock()
	d.left = true
	if d.again != nil {
		d.again.Stop()
	}
	if d.server != nil {
		d.server.close()
		d.server = nil
	}
}

func (i *Instance) setDriveProxy(state, problem string) {
	i.update(func(*protocol.Account) {
		i.driveState = protocol.DriveProxy{State: state, Problem: problem}
	})
}

// addDriveProxy needs mu.
func (i *Instance) addDriveProxy(v *protocol.Account) {
	p, s := i.driveState, i.acc.Settings
	if p.State == "" {
		p.State = protocol.DriveProxyOff
	}
	p.On, p.ReadOnly = bool(s.DriveOn), s.DriveReadOnly
	p.AllowRedirects, p.AllowAnyPages = bool(s.DriveRedirects), bool(s.DriveAnyPages)
	if s.DrivePort != 0 {
		p.Addr = addr(s.DrivePort)
	}
	v.DriveProxy = &p
}

var errDriveFollows = errors.New("it is not certain that every running tailscaled keeps its tailnet out of it")

// openDriveProxy listens, but does not serve yet.
func (i *Instance) openDriveProxy(want driveWant) (*driveServer, error) {
	password, err := i.driveProxyPassword(want.auth)
	if err != nil {
		return nil, err
	}
	if i.cfg.Follows != nil {
		// Writing a policy does not help if a daemon does not read it.
		if err := i.cfg.Follows(); err != nil {
			return nil, fmt.Errorf("%w: %w", errDriveFollows, err)
		}
	}
	if i.webdav.closeFirst != nil {
		err = i.webdav.closeFirst()
	} else {
		err = i.cfg.closeAndWait(nil, func() error { return nil })
	}
	if err != nil {
		return nil, fmt.Errorf("it is not certain that no tailnet could reach it: %w", err)
	}
	// Its error says who has the port. Listen may still fail.
	if err := portFree("port of the WebDAV proxy", want.port); err != nil {
		return nil, fmt.Errorf("%w. End that program and try again, or choose a new port", err)
	}
	ln, err := net.Listen("tcp", addr(want.port))
	if err != nil {
		return nil, err
	}
	return i.newDriveServer(ln, password, want.rules), nil
}

func (i *Instance) newDriveServer(ln net.Listener, password string, rules driveRules) *driveServer {
	login := driveProxyUser + ":" + password
	quiet := log.New(io.Discard, "", 0) // the errors have addresses and paths
	upstream := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			if err := i.needRunning(); err != nil {
				return nil, err
			}
			return dialDrive(ctx, i.lc)
		},
		DisableCompression:    true,
		MaxIdleConnsPerHost:   driveProxyIdle,
		IdleConnTimeout:       30 * time.Second,
		ResponseHeaderTimeout: driveProxyAnswer,
	}
	return &driveServer{&http.Server{
		Handler: &driveHandler{
			login: sha256.Sum256([]byte(login)), readOnly: rules.readOnly,
			proxy: &httputil.ReverseProxy{
				Transport: keepsPassword{upstream, password}, ErrorLog: quiet,
				Rewrite:        func(p *httputil.ProxyRequest) { forward(p, login) },
				ModifyResponse: func(r *http.Response) error { return checkAnswer(r, rules) },
				ErrorHandler:   i.driveProxyError,
			},
		},
		ErrorLog:                     quiet,
		DisableGeneralOptionsHandler: true, // it would not ask for the password
		// As on Android: a client that sends nothing must not stay forever,
		// but a file may take as long as it takes.
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}, upstream, ln}
}

type driveHandler struct {
	login    [sha256.Size]byte // of "user:password"
	readOnly bool
	proxy    http.Handler
}

func (h *driveHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	user, password, _ := r.BasicAuth()
	got := sha256.Sum256([]byte(user + ":" + password))
	if subtle.ConstantTimeCompare(got[:], h.login[:]) != 1 {
		w.Header().Set("WWW-Authenticate", `Basic realm="TailSocks Taildrive", charset="UTF-8"`)
		http.Error(w, "The user name or the password is missing or wrong.", http.StatusUnauthorized)
		return
	}
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, "PROPFIND":
	case http.MethodPut, http.MethodDelete, "MKCOL", "COPY", "MOVE", "PROPPATCH", "LOCK", "UNLOCK":
		if h.readOnly {
			http.Error(w, "This WebDAV proxy of TailSocks is read-only.", http.StatusForbidden)
			return
		}
	default: // also CONNECT, with which a proxy would connect anywhere
		http.Error(w, "This WebDAV proxy of TailSocks does not do that.", http.StatusMethodNotAllowed)
		return
	}
	r.Header.Del("Upgrade") // a connection must stay HTTP
	h.proxy.ServeHTTP(onlyAnswer{w}, r)
}

// onlyAnswer leaves out what may come before an answer, such as 103 with its
// own headers. ReverseProxy would pass that on without checkAnswer.
type onlyAnswer struct{ http.ResponseWriter }

func (w onlyAnswer) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w onlyAnswer) WriteHeader(code int) {
	if code >= 200 {
		w.ResponseWriter.WriteHeader(code)
	}
}

// keepsPassword sees a request as it is sent, after everything that changes
// it. If the password is still in its address or headers, the request is
// refused. It must not go without that header: "If" is a condition. What is
// in the body is not searched.
type keepsPassword struct {
	next     http.RoundTripper
	password string
}

var errDrivePassword = errors.New("the request has the password of this proxy in its address or in a header that a device would get, so it was not sent")

func (k keepsPassword) RoundTrip(r *http.Request) (*http.Response, error) {
	query, _ := url.QueryUnescape(r.URL.RawQuery)
	sent := []string{r.URL.String(), r.URL.Path, query}
	for _, headers := range []http.Header{r.Header, r.Trailer} {
		for name, values := range headers {
			sent = append(append(sent, name), values...)
		}
	}
	// The names of headers do not keep their case.
	all := strings.ToLower(strings.Join(sent, "\n"))
	basic := base64.StdEncoding.EncodeToString([]byte(driveProxyUser + ":" + k.password))
	if strings.Contains(all, strings.ToLower(k.password)) || strings.Contains(all, strings.ToLower(basic)) {
		if r.Body != nil {
			r.Body.Close()
		}
		return nil, errDrivePassword
	}
	return k.next.RoundTrip(r)
}

// forward makes the request that tailscaled gets, and perhaps a device. login
// is the user name and the password as they are in an address.
func forward(p *httputil.ProxyRequest, login string) {
	host := net.JoinHostPort(taildrive.Host, taildrive.Port)
	p.Out.URL.Scheme, p.Out.URL.Host, p.Out.URL.User, p.Out.Host = "http", host, nil, host
	for _, secret := range []string{"Authorization", "Proxy-Authorization", "Cookie"} {
		p.Out.Header.Del(secret)
	}
	// Where a file is moved or copied to is a full address, which begins like
	// the proxy's and may have its login in it. An unreadable one could too.
	// If there are more, only the first one counts, and it may be empty.
	to := p.Out.Header.Get("Destination")
	p.Out.Header.Del("Destination")
	if to != "" {
		if u, err := url.Parse(to); err == nil && u.Opaque == "" {
			u.Scheme, u.Host, u.User = "http", host, nil
			p.Out.Header.Set("Destination", u.String())
		}
	}
	// Others can have addresses like the proxy's too, such as "If".
	for _, values := range p.Out.Header {
		for n := range values {
			values[n] = strings.ReplaceAll(values[n], login+"@", "")
		}
	}
}

var (
	errDriveRedirect = errors.New("the device wanted to send this program to another address, which TailSocks does not allow")
	errDriveSwitch   = errors.New("the device wanted something else than HTTP")
)

// checkAnswer does not trust the device that answers.
func checkAnswer(r *http.Response, rules driveRules) error {
	r.Header.Del("WWW-Authenticate") // only we may ask for a password
	r.Header.Del("Set-Cookie")
	if !rules.redirects {
		r.Header.Del("Refresh")
	}
	if !rules.anyPages {
		// Next to the device's own one, which must stay: browsers follow both.
		r.Header.Add("Content-Security-Policy", drivePolicy)
	}
	switch {
	case r.StatusCode < 200:
		return errDriveSwitch
	case !rules.redirects && r.StatusCode >= 300 && r.StatusCode < 400 && r.StatusCode != http.StatusNotModified:
		return errDriveRedirect
	case r.StatusCode == http.StatusUnauthorized:
		// Otherwise a program would think that its own password is wrong.
		r.StatusCode, r.Status = http.StatusForbidden, ""
	}
	if rules.readOnly && r.Request.Method == http.MethodOptions {
		r.Header.Set("Allow", "OPTIONS, GET, HEAD, PROPFIND")
		r.Header.Set("DAV", "1") // without locks programs expect no changes
	}
	return nil
}

// driveProxyError says why there is no answer. Only a program with the
// password gets that far, and nothing is logged.
func (i *Instance) driveProxyError(w http.ResponseWriter, r *http.Request, err error) {
	if r.Context().Err() != nil {
		panic(http.ErrAbortHandler) // only to return would be a success
	}
	code := http.StatusBadGateway
	switch {
	case errors.Is(err, errDrivePassword):
		code = http.StatusBadRequest
	case !errors.Is(err, errDriveRedirect) && !errors.Is(err, errDriveSwitch):
		// Without drive:access tailscaled only closes the connection.
		ctx, cancel := context.WithTimeout(r.Context(), callTimeout)
		defer cancel()
		if _, why := i.driveRoot(ctx); why != nil {
			code, err = http.StatusServiceUnavailable, why
		}
	}
	http.Error(w, "TailSocks: "+err.Error(), code)
}
