package server

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/redact"
	"github.com/bropines/tailsocks-desktop/go/internal/supervisor"
	"github.com/bropines/tailsocks-desktop/go/internal/tunservice"
	"tailscale.com/client/local"
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
)

const (
	tunReadLimit = 10 * time.Second
	// With the question to the service and the end of a logout it stays below
	// what the clients wait.
	tunNodeLimit = 15 * time.Second
	// TUN runs a little before its tailscaled answers.
	tunReadyLimit = 5 * time.Second
)

// TUNNodeHost is the way to the LocalAPI of TUN's tailscaled, as the user of
// this process. It must never lead to another tailscaled.
type TUNNodeHost interface {
	DialNode(ctx context.Context) (net.Conn, error)
}

// tunNode is the client of TUN's tailscaled. It keeps no state: each call asks
// the service who the owner is and whether TUN runs, and then tailscaled,
// which decides itself who may write (patch 82).
type tunNode struct {
	service *tun
	lc      *local.Client
	op      chan struct{} // one change at a time
	wait    time.Duration // for tailscaled to answer, see ready
}

// noTUNNode is for tests that have only a service.
type noTUNNode struct{}

func (noTUNNode) DialNode(context.Context) (net.Conn, error) {
	return nil, errors.New("this service has no tailscaled")
}

// newTUNNode returns nil with the override, like newTUN.
func newTUNNode(service *tun, host TUNNodeHost) *tunNode {
	if service == nil {
		return nil
	}
	return &tunNode{service: service, lc: tunClient(nodeHost(service.host, host)), op: make(chan struct{}, 1), wait: tunReadyLimit}
}

// nodeHost: a nil host is the real tailscaled, but only of the real service.
// No other service speaks for it.
func nodeHost(service TUNHost, host TUNNodeHost) TUNNodeHost {
	if host != nil {
		return host
	}
	if real, ok := service.(tunHost); ok {
		return real
	}
	return noTUNNode{}
}

// tunClient can only use host. Upstream's client would otherwise look for
// the official app on macOS, send its token and fall back to other sockets.
func tunClient(host TUNNodeHost) *local.Client {
	dial := func(ctx context.Context, _, _ string) (net.Conn, error) {
		c, err := host.DialNode(ctx)
		if err != nil {
			// Not as a net.OpError: for that one, upstream's client asks
			// systemd about the official client's service.
			return nil, fmt.Errorf("cannot connect to TUN's tailscaled: %w", err)
		}
		return c, nil
	}
	return &local.Client{
		Dial: dial,
		// Each request has its own connection, so none stays open and none
		// is left from an earlier owner. There is no proxy.
		Transport:     &http.Transport{DialContext: dial, DisableKeepAlives: true},
		Socket:        tunDaemonSocket,
		UseSocketOnly: true,
		OmitAuth:      true,
	}
}

func init() {
	handle(protocol.MethodTUNNode, func(s *Server, ctx context.Context, _ empty) (any, error) {
		if s.tunNode == nil {
			return nil, errNoTUN()
		}
		if err := s.tunNode.mine(ctx); err != nil {
			return nil, err
		}
		return s.tunNode.read(ctx), nil
	})
	handle(protocol.MethodTUNLogin, func(s *Server, ctx context.Context, p protocol.TUNLoginParams) (any, error) {
		return empty{}, s.tunNode.login(ctx, p)
	})
	handle(protocol.MethodTUNConnect, func(s *Server, ctx context.Context, p protocol.TUNConnectParams) (any, error) {
		return empty{}, s.tunNode.connect(ctx, p)
	})
	handle(protocol.MethodTUNExitNode, func(s *Server, ctx context.Context, p protocol.TUNExitNodeParams) (any, error) {
		return empty{}, s.tunNode.exitNode(ctx, p)
	})
	handle(protocol.MethodTUNLogout, func(s *Server, ctx context.Context, _ empty) (any, error) {
		unconfirmed, err := s.tunNode.logout(ctx)
		return protocol.LogoutResult{Unconfirmed: unconfirmed}, err
	})
}

// mine returns an error unless the service says that this user is the owner
// and that TUN runs. tailscaled checks the user again: this is for a clear
// answer, and so that nothing talks to a tailscaled that is not the service's.
func (n *tunNode) mine(ctx context.Context) error {
	resp, e := n.service.call(ctx, tunStatusLimit, tunservice.Request{Method: tunservice.MethodStatus})
	switch {
	case e != nil && e.Code == protocol.CodeTUNUnclear:
		// Only the question is unclear: nothing was changed.
		return tunError(protocol.CodeTUNNoConnect, "%s", e.Message)
	case e != nil:
		return e
	case resp.Status == nil || resp.Status.State == "" || resp.Status.Block == "":
		return tunError(protocol.CodeTUNNotRunning, "the TUN service did not say what its state is, so its tailscaled is not asked")
	}
	user, err := n.service.host.User()
	if err != nil {
		user = ""
	}
	switch owner := tunOwner(resp.Status.Owner, user); owner {
	case protocol.TUNOwnerYou:
	case protocol.TUNOwnerNone:
		return tunError(protocol.CodeTUNNotOwner, "TUN has no owner yet, an administrator must choose one")
	case protocol.TUNOwnerOther:
		return tunError(protocol.CodeTUNNotOwner, "TUN belongs to user %s, and only the owner may use its account", resp.Status.Owner)
	default:
		return tunError(protocol.CodeTUNNotOwner, "it is not known whether TUN belongs to this user: %v", err)
	}
	if resp.Status.State != tunservice.StateRunning {
		return tunError(protocol.CodeTUNNotRunning, "TUN does not run, its state is %s", resp.Status.State)
	}
	return nil
}

// change runs f alone, after it is certain that tailscaled answers. Until
// then nothing was done. If the connection is lost after that, it is not
// known: without the service's block, for example, tailscaled ends instead of
// using an exit node. It works on nil too.
func (n *tunNode) change(ctx context.Context, f func(ctx context.Context) error) error {
	if n == nil {
		return errNoTUN()
	}
	select {
	case n.op <- struct{}{}:
		defer func() { <-n.op }()
	case <-ctx.Done():
		return ctx.Err()
	}
	if err := n.mine(ctx); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, tunNodeLimit)
	defer cancel()
	if err := n.ready(ctx); err != nil {
		return tunError(protocol.CodeTUNNoConnect, "%v", err)
	}
	err := f(ctx)
	var lost *url.Error
	switch {
	case local.IsAccessDeniedError(err):
		return tunError(protocol.CodeTUNNotOwner, "TUN's tailscaled does not allow this: %v", err)
	case errors.As(err, &lost):
		return tunError(protocol.CodeTUNUnclear, "%v", err)
	}
	return err
}

// ready waits until tailscaled answers. It only reads, so it may ask again.
func (n *tunNode) ready(ctx context.Context) error {
	for end := time.Now().Add(n.wait); ; {
		_, err := n.lc.StatusWithoutPeers(ctx)
		if err == nil || !time.Now().Before(end) {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// tunServer makes addresses of the same server equal.
func tunServer(address string) string {
	address = strings.TrimRight(address, "/")
	if address == "" || ipn.IsLoginServerSynonym(address) {
		return ipn.DefaultControlURL
	}
	return address
}

// login always sets the server, so that a login never goes to Tailscale just
// because none was chosen, and needServer can tell the two apart.
func (n *tunNode) login(ctx context.Context, p protocol.TUNLoginParams) error {
	if n == nil {
		return errNoTUN()
	}
	if p.ControlURL == nil || *p.ControlURL == "" {
		return bad("%s: control_url is missing. For Tailscale's own server it is %q", protocol.MethodTUNLogin, protocol.TUNTailscale)
	}
	server := *p.ControlURL
	if server == protocol.TUNTailscale {
		server = ipn.DefaultControlURL
	} else if err := account.CheckControlURL(server); err != nil {
		return bad("%v", err)
	}
	err := n.change(ctx, func(ctx context.Context) error {
		if _, err := supervisor.FinishLogout(ctx, n.lc); err != nil {
			return err
		}
		l, err := supervisor.ReadLogin(ctx, n.lc)
		// A key without a saved profile is also another server's. This comes
		// before the error, so that it helps while TUN is connected too.
		if l.Prefs != nil && (l.Profile.ID != "" || l.Status.HaveNodeKey) && tunServer(l.Prefs.ControlURL) != tunServer(server) {
			return fmt.Errorf("%w: TUN is logged in to another control server, %s. Log out first", supervisor.ErrState, tunServer(l.Prefs.ControlURL))
		}
		if err != nil {
			return err
		}
		l.Prepare("", server)
		if err := n.lc.Start(ctx, ipn.Options{AuthKey: p.AuthKey, UpdatePrefs: l.Prefs}); err != nil {
			return err
		}
		return l.Interactive(ctx, n.lc, p.AuthKey)
	})
	return withoutKey(err, p.AuthKey)
}

// withoutKey is for whatever tailscaled may answer.
func withoutKey(err error, key string) error {
	if err == nil || key == "" || !strings.Contains(err.Error(), key) {
		return err
	}
	e := *asError(err)
	e.Message = strings.ReplaceAll(e.Message, key, "[auth key]")
	return &e
}

func (n *tunNode) connect(ctx context.Context, p protocol.TUNConnectParams) error {
	if n == nil {
		return errNoTUN()
	}
	if p.Connected == nil {
		return bad("%s: connected is missing", protocol.MethodTUNConnect)
	}
	return n.change(ctx, func(ctx context.Context) error {
		if *p.Connected {
			finished, err := supervisor.FinishLogout(ctx, n.lc)
			if err != nil {
				return err
			}
			if finished {
				return fmt.Errorf("%w: TUN was logged out; log in again", supervisor.ErrState)
			}
			if err := n.needServer(ctx); err != nil {
				return err
			}
		}
		var mp ipn.MaskedPrefs
		mp.WantRunning, mp.WantRunningSet = *p.Connected, true
		_, err := n.lc.EditPrefs(ctx, &mp)
		return err
	})
}

// needServer is like the one of an account: without a profile and without a
// server that a login has set, connecting would go to Tailscale.
func (n *tunNode) needServer(ctx context.Context) error {
	profile, _, err := n.lc.ProfileStatus(ctx)
	if err != nil {
		return err
	}
	prefs, err := n.lc.GetPrefs(ctx)
	if err != nil {
		return err
	}
	if profile.ID == "" && prefs.ControlURL == "" {
		return fmt.Errorf("%w: log in first", supervisor.ErrState)
	}
	return nil
}

// exitNode leaves the order of the choice and the block to tailscaled and the
// service (patch 84). No exit node can always be chosen.
func (n *tunNode) exitNode(ctx context.Context, p protocol.TUNExitNodeParams) error {
	if n == nil {
		return errNoTUN()
	}
	if p.ID == nil && p.AllowLAN == nil {
		return bad("%s: nothing to change", protocol.MethodTUNExitNode)
	}
	return n.change(ctx, func(ctx context.Context) error {
		if p.ID == nil || *p.ID != "" {
			profile, _, err := n.lc.ProfileStatus(ctx)
			if err != nil {
				return err
			}
			if profile.ID == "" {
				return fmt.Errorf("%w: log in first, tailscaled does not save this before the login", supervisor.ErrState)
			}
		}
		var mp ipn.MaskedPrefs
		if p.ID != nil && *p.ID != "" {
			st, err := n.lc.Status(ctx)
			if err == nil {
				err = supervisor.Connected(st)
			}
			if err == nil {
				err = supervisor.CheckExitNode(st, *p.ID)
			}
			if err != nil {
				return err
			}
		}
		if p.ID != nil {
			supervisor.SelectExitNode(&mp, *p.ID)
		}
		if p.AllowLAN != nil {
			mp.ExitNodeAllowLANAccess, mp.ExitNodeAllowLANAccessSet = *p.AllowLAN, true
		}
		_, err := n.lc.EditPrefs(ctx, &mp)
		return err
	})
}

// logout deletes the profile with its choice of the exit node. tailscaled then
// says that none is selected, and the service ends its block, unless it had
// lost the exit node before. After an error the profile is there, and so is
// the block.
func (n *tunNode) logout(ctx context.Context) (unconfirmed string, err error) {
	err = n.change(ctx, func(ctx context.Context) error {
		st, err := n.lc.StatusWithoutPeers(ctx)
		if err != nil {
			return err
		}
		profile, _, err := n.lc.ProfileStatus(ctx)
		if err != nil {
			return err
		}
		switch {
		case st.HaveNodeKey:
			unconfirmed, err = supervisor.Logout(ctx, n.lc, profile.ID)
			return err
		case profile.ID != "":
			// Without a key there is nothing to tell the server, but this
			// profile would keep a login to another one away.
			return supervisor.DeleteProfile(ctx, n.lc, profile.ID)
		}
		return fmt.Errorf("%w: TUN is already logged out", supervisor.ErrState)
	})
	return unconfirmed, err
}

// read asks for each part by itself. What fails stays unknown, with a reason.
func (n *tunNode) read(ctx context.Context) protocol.TUNNode {
	ctx, cancel := context.WithTimeout(ctx, tunReadLimit)
	defer cancel()
	out := protocol.TUNNode{Profile: protocol.TUNUnknown, Exit: protocol.TUNExit{Status: protocol.TUNUnknown}}
	failed := func(what string, err error) {
		if out.Problem != "" {
			out.Problem += "; "
		}
		out.Problem += redact.Keys(fmt.Sprintf("%s: %v", what, err))
	}
	st, err := n.lc.StatusWithoutPeers(ctx)
	if err == nil && st.BackendState == ipn.Running.String() {
		st, err = n.lc.Status(ctx) // the devices are only current now
	}
	if err != nil {
		st = nil
		failed("the state is not known", err)
	} else {
		fillTUNStatus(&out, st)
	}
	prefs, err := n.lc.GetPrefs(ctx)
	if err != nil {
		prefs = nil
		failed("the settings are not known", err)
	} else {
		out.Exit = tunExit(prefs, st)
	}
	profile, _, err := n.lc.ProfileStatus(ctx)
	switch {
	case err != nil:
		failed("whether it is logged in is not known", err)
	case profile.ID != "":
		out.Profile = protocol.TUNProfileSaved
	default:
		out.Profile = protocol.TUNProfileNone
	}
	if prefs != nil && (out.Profile == protocol.TUNProfileSaved || prefs.ControlURL != "") {
		server := tunServer(prefs.ControlURL)
		if server == ipn.DefaultControlURL {
			server = ""
		}
		out.ControlURL = &server
	}
	if out.ExitNodes != nil && len(*out.ExitNodes) > 0 {
		// It only compares what tailscaled knows already. Without an answer
		// none is suggested.
		if found, err := n.lc.SuggestExitNode(ctx); err == nil {
			for i := range *out.ExitNodes {
				e := &(*out.ExitNodes)[i]
				e.Suggested = e.Online && e.ID == string(found.ID)
			}
		}
	}
	return out
}

func fillTUNStatus(out *protocol.TUNNode, st *ipnstate.Status) {
	out.State = st.BackendState
	running := st.BackendState == ipn.Running.String()
	if !running {
		out.LoginURL = st.AuthURL
	}
	if st.Self != nil && len(st.TailscaleIPs) > 0 {
		self := supervisor.ViewNode(st.Self)
		out.Self, out.User = &self, st.User[st.Self.UserID].LoginName
	}
	if st.CurrentTailnet != nil {
		out.Tailnet = st.CurrentTailnet.Name
	}
	health := []string{} // the control server's words may be in it
	for _, text := range st.Health {
		health = append(health, redact.Keys(text))
	}
	out.Health = &health
	if !running {
		return
	}
	nodes := []protocol.TUNExitNode{}
	for _, p := range st.Peer {
		if p.ExitNodeOption {
			v := supervisor.ViewNode(p)
			nodes = append(nodes, protocol.TUNExitNode{ID: v.ID, Name: v.Name, Online: v.Online})
		}
	}
	slices.SortFunc(nodes, func(a, b protocol.TUNExitNode) int {
		return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(a.ID, b.ID))
	})
	out.ExitNodes = &nodes
}

// tunExit needs the prefs. Without a status, or while tailscaled is not
// connected, it is not known whether the node can be used.
func tunExit(prefs *ipn.Prefs, st *ipnstate.Status) protocol.TUNExit {
	lan := prefs.ExitNodeAllowLANAccess
	exit := protocol.TUNExit{Status: protocol.TUNExitNone, AllowLAN: &lan}
	id := string(prefs.ExitNodeID)
	if id == "" && !prefs.ExitNodeIP.IsValid() && !prefs.AutoExitNode.IsSet() {
		return exit
	}
	exit.Status, exit.Peer = protocol.TUNExitSelected, protocol.TUNUnknown
	if id == "" || strings.HasPrefix(id, "auto:") { // selected in another way, and not resolved yet
		return exit
	}
	exit.ID = id
	if st == nil || st.BackendState != ipn.Running.String() {
		return exit
	}
	exit.Peer = protocol.TUNPeerGone
	for _, p := range st.Peer {
		if string(p.ID) != id {
			continue
		}
		exit.Name = supervisor.ViewNode(p).Name
		switch {
		case !p.ExitNodeOption:
		case p.Online:
			exit.Peer = protocol.TUNPeerOnline
		default:
			exit.Peer = protocol.TUNPeerOffline
		}
	}
	return exit
}
