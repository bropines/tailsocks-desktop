package server

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/tunservice"
)

// tunGate turns the layer's way to the TUN service off if it is exactly "0":
// a developer's override, which nothing of TailSocks sets. TUN is an
// experimental feature now, and the app decides whether to show it: it asks
// the service only while its switch is on, or to find out whether a service
// is installed (tun.status, which then only finds no socket or pipe). The
// command line asks only when it is told to. The layer itself never asks,
// except at the start of a TailCat tunnel, see tailcatTUN.
const tunGate = "TAILSOCKS_TUN_PREVIEW"

const (
	tunStatusLimit = 5 * time.Second
	// Less than the clients wait for an answer. "off" can take longer. The
	// service then goes on, and its status says how it ends.
	tunChangeLimit = 50 * time.Second
)

// TUNHost is the way to the TUN service.
type TUNHost interface {
	// Dial connects to the service as the user of this process, and never
	// in the way that is for administrators. If there is no socket or pipe,
	// the error is fs.ErrNotExist.
	Dial(ctx context.Context) (net.Conn, error)
	// User is whom the service then sees: a UID or SID.
	User() (string, error)
}

// tun talks to the service. With the override the methods for TUN have none,
// and so nothing that could connect to it. Only the start of a TailCat tunnel
// then asks for the service's state, see tailcatTUN. It can change nothing.
// It keeps no state: each call asks the service.
type tun struct{ host TUNHost }

// newTUN returns nil with the override, see tunGate. A nil host is the real
// service, and a nil environ our own environment.
func newTUN(host TUNHost, environ []string) *tun {
	if !tunPreview(environ) {
		return nil
	}
	if host == nil {
		host = tunHost{}
	}
	return &tun{host}
}

func tunPreview(environ []string) bool {
	if environ == nil {
		environ = os.Environ()
	}
	on := true
	for _, v := range environ {
		if name, value, _ := strings.Cut(v, "="); name == tunGate {
			on = value != "0"
		}
	}
	return on
}

// tunInstalled is a TUNHost that can tell whether the service is installed,
// also when it does not run. Without it that is not known.
type tunInstalled interface {
	Installed() (bool, error)
}

// capabilities stay the same until the layer ends.
func (s *Server) capabilities() []string {
	all := []string{protocol.CapabilityAgents}
	if s.tun != nil {
		all = append(all, protocol.CapabilityTUN)
	}
	return all
}

func init() {
	handle(protocol.MethodTUNStatus, func(s *Server, ctx context.Context, _ empty) (any, error) {
		if s.tun == nil {
			return nil, errNoTUN()
		}
		return s.tun.status(ctx, tunStatusLimit), nil
	})
	handle(protocol.MethodTUNOn, func(s *Server, ctx context.Context, _ empty) (any, error) {
		return s.tun.change(ctx, tunservice.Request{Method: tunservice.MethodOn})
	})
	// Off asks for nothing before it and waits for no other call, so it works
	// whatever the state is and whatever else hangs.
	handle(protocol.MethodTUNOff, func(s *Server, ctx context.Context, _ empty) (any, error) {
		return s.tun.change(ctx, tunservice.Request{Method: tunservice.MethodOff})
	})
	handle(protocol.MethodTUNSettings, func(s *Server, ctx context.Context, p protocol.TUNSettingsParams) (any, error) {
		if p == (protocol.TUNSettingsParams{}) {
			return nil, bad("%s: nothing to change", protocol.MethodTUNSettings)
		}
		return s.tun.change(ctx, tunservice.Request{
			Method: tunservice.MethodSettings, KillSwitch: p.KillSwitch, OnFailure: p.OnFailure,
			BeforeRoutes: p.BeforeRoutes, ControlLookup: p.ControlLookup,
		})
	})
}

func init() {
	handle(protocol.MethodTUNHevOn, func(s *Server, ctx context.Context, p protocol.TUNHevParams) (any, error) {
		if s.tun == nil {
			return nil, errNoTUN()
		}
		r, err := s.hevRequest(p)
		if err != nil {
			return nil, err
		}
		return s.tun.change(ctx, tunservice.Request{Method: tunservice.MethodHevOn, Hev: &r})
	})
	handle(protocol.MethodTUNHevOff, func(s *Server, ctx context.Context, _ empty) (any, error) {
		return s.tun.change(ctx, tunservice.Request{Method: tunservice.MethodHevOff})
	})
}

// hevRequest is what the service needs to know of the account. Its proxy
// password goes to the service, which only root can read; it is no auth key.
func (s *Server) hevRequest(p protocol.TUNHevParams) (tunservice.HevRequest, error) {
	i, err := s.instance(p.ID)
	if err != nil {
		return tunservice.HevRequest{}, err
	}
	var a account.Account
	s.mu.Lock()
	for _, x := range s.store.List() {
		if x.ID == p.ID {
			a = x
		}
	}
	s.mu.Unlock()
	if a.ID == "" {
		return tunservice.HevRequest{}, notFound(p.ID)
	}
	if a.Options.ByeDPIPort != 0 {
		// ciadpi carries the control connection and binds to no interface,
		// so it would loop into the tunnel: nothing leaks, nothing works.
		return tunservice.HevRequest{}, bad("TUN via hev does not work with ByeDPI in the same account: turn ByeDPI off first")
	}
	r := tunservice.HevRequest{Account: a.ID, Name: a.Name, Port: a.SocksPort, LAN: p.LAN, Tailscaled: s.opt.Tailscaled}
	if a.Options.ProxyAuth != "" {
		auth, err := i.ProxyAuth()
		if err != nil {
			return tunservice.HevRequest{}, err
		}
		r.User, r.Password = auth.User, auth.Password
	}
	return r, nil
}

func errNoTUN() error {
	return &protocol.Error{Code: protocol.CodeState, Message: tunGate + "=0 in the environment of the layer turns its way to the TUN service off. " +
		`If that service runs here, its owner can turn TUN off with "tailsocks-service off"`}
}

func tunError(code, format string, a ...any) *protocol.Error {
	return &protocol.Error{Code: code, Message: fmt.Sprintf(format, a...)}
}

// change works on nil too, see newTUN.
func (t *tun) change(ctx context.Context, r tunservice.Request) (any, error) {
	if t == nil {
		return nil, errNoTUN()
	}
	if _, e := t.call(ctx, tunChangeLimit, r); e != nil {
		return nil, e
	}
	return empty{}, nil
}

// call sends one request. The error's code says whether it may have been done.
func (t *tun) call(ctx context.Context, limit time.Duration, r tunservice.Request) (resp tunservice.Response, e *protocol.Error) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	c, err := t.host.Dial(ctx)
	if errors.Is(err, fs.ErrNotExist) {
		return resp, tunError(protocol.CodeTUNAbsent, "the TUN service is not installed or does not run: %v", err)
	}
	if err != nil {
		// Also a refused connection. The service may be gone and have left
		// its socket, but macOS may refuse one to a busy service too.
		return resp, tunError(protocol.CodeTUNNoConnect, "cannot connect to the TUN service: %v", err)
	}
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	resp, err = tunservice.Call(c, r) // it closes c
	switch {
	case resp.Error != nil:
		// With another version there is an err as well, and it helps more.
		msg := resp.Error.Message
		if err != nil {
			msg = fmt.Sprintf("%v (%s)", err, msg)
		}
		return resp, tunError(protocol.CodeTUNService+resp.Error.Code, "%s", msg)
	case err != nil && ctx.Err() != nil:
		return resp, tunError(protocol.CodeTUNUnclear, "the TUN service did not answer in time: %v", ctx.Err())
	case err != nil:
		// "off" works with every version, but what it answered cannot be read
		// for certain.
		return resp, tunError(protocol.CodeTUNUnclear, "%v", err)
	}
	return resp, nil
}

func (t *tun) status(ctx context.Context, limit time.Duration) protocol.TUN {
	out := protocol.TUN{Service: protocol.TUNUnknown}
	if user, err := t.host.User(); err == nil {
		out.You = user
	}
	out.Commands = tunCommands(runtime.GOOS, out.You)
	resp, e := t.call(ctx, limit, tunservice.Request{Method: tunservice.MethodStatus})
	switch {
	case e != nil:
		out.Problem = e.Message
		if e.Code == protocol.CodeTUNAbsent {
			out.Service = protocol.TUNAbsent
		}
		out.Installed = t.installed()
	case resp.Status == nil || resp.Status.State == "" || resp.Status.Block == "":
		out.Problem = "the TUN service did not say what its state is"
	default:
		out.Service = protocol.TUNAnswers
		// If the service gets a new field, this does not compile, so that it
		// cannot be forgotten here.
		status := protocol.TUNStatus(*resp.Status)
		out.Status, out.Owner = &status, tunOwner(status.Owner, out.You)
	}
	return out
}

// installed is nil if it is not known. Only asked when the service does not
// answer: one that answers is installed.
func (t *tun) installed() *bool {
	i, ok := t.host.(tunInstalled)
	if !ok {
		return nil
	}
	yes, err := i.Installed()
	if err != nil {
		return nil
	}
	return &yes
}

func tunOwner(owner, you string) string {
	switch {
	case owner == "":
		return protocol.TUNOwnerNone
	case you == "":
		return protocol.TUNOwnerUnknown
	case owner == you:
		return protocol.TUNOwnerYou
	}
	return protocol.TUNOwnerOther
}

// tunCommands are for an administrator to run by hand. There is no installer
// yet, so the first ones are the steps of the test plans, for the folder with
// the test files. The paths must be those of the service; the tests compare
// what can be compared. Those for Windows are for cmd, not for PowerShell.
func tunCommands(system, you string) []protocol.TUNCommand {
	var service, lastWay string
	var install, stop []string
	switch system {
	case "linux":
		service = "sudo /usr/lib/tailsocks/tailsocks-service"
		install = []string{
			"sudo install -d /usr/lib/tailsocks",
			"sudo install tailscaled tailsocks-service tailsocks-lookup hev-socks5-tunnel /usr/lib/tailsocks/",
			"sudo install -m 644 tailsocks-tun.service tailsocks-block.service /etc/systemd/system/",
			"sudo systemctl daemon-reload",
			"sudo systemctl enable tailsocks-block.service tailsocks-tun.service",
			"sudo systemctl start tailsocks-tun.service",
		}
		stop = []string{"sudo systemctl stop tailsocks-tun.service"}
		lastWay = "sudo nft delete table inet tailsocks_block"
	case "darwin":
		const dir, label = "/Library/PrivilegedHelperTools/TailSocks", "io.github.bropines.tailsocks-desktop.tun"
		service = "sudo " + dir + "/tailsocks-service"
		install = []string{
			"sudo install -d -o root -g wheel -m 755 " + dir,
			"sudo install -o root -g wheel -m 755 tailscaled tailsocks-service hev-socks5-tunnel " + dir + "/",
			`sudo install -d -o root -g wheel -m 700 "/Library/Application Support/TailSocks/tun"`,
			"sudo install -o root -g wheel -m 644 " + label + ".plist /Library/LaunchDaemons/",
			"sudo launchctl bootstrap system /Library/LaunchDaemons/" + label + ".plist",
		}
		stop = []string{"sudo launchctl bootout system/" + label}
		lastWay = "sudo pfctl -a 'com.apple/000.TailSocks' -F all"
	case "windows":
		const dir = `C:\Program Files\TailSocks`
		service = `"` + dir + `\tailsocks-service.exe"`
		install = []string{
			`mkdir "` + dir + `"`,
			`copy bin\*.exe "` + dir + `\"`,
			`copy bin\wintun.dll "` + dir + `\"`,
			`sc.exe create TailSocksTUN binPath= "\"` + dir + `\tailsocks-service.exe\" run" start= demand DisplayName= "TailSocks TUN"`,
			service + " event-source add",
			"sc.exe start TailSocksTUN",
		}
		stop = []string{"sc.exe stop TailSocksTUN"}
	default:
		return nil
	}
	commands := []protocol.TUNCommand{{Name: protocol.TUNInstall, Lines: install}}
	add := func(name string, lines ...string) {
		commands = append(commands, protocol.TUNCommand{Name: name, Lines: lines})
	}
	if you != "" {
		add(protocol.TUNTake, service+" take "+you)
	}
	if system != "windows" { // its tailscaled has no SSH server
		add(protocol.TUNSSHOn, service+" ssh on")
		add(protocol.TUNSSHOff, service+" ssh off")
	}
	add(protocol.TUNReset, append(slices.Clone(stop), service+" reset")...)
	if lastWay != "" { // Windows has no command of its own that does it
		add(protocol.TUNLastWay, lastWay)
	}
	return commands
}
