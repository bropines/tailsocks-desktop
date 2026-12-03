package server

import (
	"context"
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/doctor"
	"github.com/bropines/tailsocks-desktop/go/internal/logfile"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/redact"
	"github.com/bropines/tailsocks-desktop/go/internal/routecheck"
	"tailscale.com/hostinfo"
	"tailscale.com/util/dnsname"
)

const (
	trimEvery   = 10 * time.Second
	logWait     = 20 * time.Second // less than the clients wait for an answer
	logPoll     = 500 * time.Millisecond
	reportLines = 50 // of each log
)

// LogPath is the layer's own log in its data folder.
func LogPath(root string) string { return filepath.Join(root, "tailsocksd.log") }

func init() {
	handle(protocol.MethodLogs, func(s *Server, ctx context.Context, p protocol.LogsParams) (any, error) {
		return s.logs(ctx, p)
	})
	handle(protocol.MethodCheck, func(s *Server, ctx context.Context, p protocol.CheckParams) (any, error) {
		return protocol.CheckResult{Checks: s.check(ctx, p, s.snapshot())}, nil
	})
	handle(protocol.MethodReport, func(s *Server, ctx context.Context, p protocol.CheckParams) (any, error) {
		return s.report(ctx, p), nil
	})
}

// trimLogs keeps all logs small until the layer ends, apart from those that
// their daemon keeps small. An older daemon goes on writing meanwhile.
func (s *Server) trimLogs() {
	failed := map[string]string{} // to log each error only once
	for {
		logs := map[string]func() error{LogPath(s.opt.Root): nil}
		var watched []func()
		s.mu.Lock()
		for _, i := range s.instances {
			logs[i.LogPath()] = i.LogRotated
			logs[i.ByeDPILog()] = nil
			watched = append(watched, i.Watched)
		}
		s.mu.Unlock()
		for _, f := range watched {
			f() // it has no timer of its own
		}
		for path, rotated := range logs {
			if err := logfile.TrimThen(path, logfile.MaxSize, rotated); err == nil {
				delete(failed, path)
			} else if failed[path] != err.Error() {
				failed[path] = err.Error()
				s.opt.Logf("%v", err)
			}
		}
		select {
		case <-s.ctx.Done():
			return
		case <-time.After(trimEvery):
		}
	}
}

// logs only opens the log of the layer or of an account that exists.
func (s *Server) logs(ctx context.Context, p protocol.LogsParams) (r protocol.LogsResult, err error) {
	if p.Before != nil && p.After != nil || p.Wait && p.After == nil {
		return r, bad("%s: only one of before and after is possible, and wait needs after", protocol.MethodLogs)
	}
	path := LogPath(s.opt.Root)
	if p.ID != "" {
		i, err := s.instance(p.ID)
		if err != nil {
			return r, err
		}
		path = i.LogPath()
	}
	hide := hider(s.snapshot())
	for end := time.Now().Add(logWait); ; {
		r, err = logfile.Read(path, p, hide)
		if err != nil || !p.Wait || len(r.Lines) > 0 || r.More || r.Gap || !time.Now().Before(end) {
			return r, err
		}
		select {
		case <-ctx.Done():
			return r, nil
		case <-time.After(logPoll):
		}
	}
}

func (s *Server) check(ctx context.Context, p protocol.CheckParams, snap protocol.Snapshot) []protocol.Check {
	in := doctor.Input{
		Root: s.opt.Root, Tailscaled: s.opt.Tailscaled,
		LayerVersion: s.opt.Version, ClientVersion: p.ClientVersion,
	}
	for _, a := range snap.Accounts {
		if i, err := s.instance(a.ID); err == nil { // it may have just been removed
			in.Accounts = append(in.Accounts, doctor.Account{
				Account: a, Daemon: i.Daemon, Version: i.Version,
				Shares: func(ctx context.Context) protocol.DriveShares { return i.DriveShares(ctx, false) },
			})
		}
	}
	return s.checks.Run(ctx, in)
}

// hider knows the private values of the accounts as they are now. Those from
// before, for example of another tailnet, are hidden only by their form.
func hider(snap protocol.Snapshot) *redact.Filter {
	known := map[string]string{}
	// tailscaled writes both into its log, and they are often a person's name.
	if u, err := user.Current(); err == nil {
		// On Windows it is COMPUTER\user.
		if name := u.Username[strings.LastIndexByte(u.Username, '\\')+1:]; name != "root" {
			known[name] = "[user]"
		}
	}
	if name, err := os.Hostname(); err == nil && name != "localhost" {
		known[name] = "[this device]"
		known[dnsname.FirstLabel(name)] = "[this device]"
	}
	if home, err := os.UserHomeDir(); err == nil && len(home) > 4 { // not "/root" or "/"
		known[home] = "~"
	}
	for _, a := range snap.Accounts {
		known[a.User] = "[user]"
		if a.Self != nil {
			device, domain, _ := strings.Cut(a.Self.Name, ".")
			known[device], known[domain] = "[this device]", "[tailnet name]"
		}
		if a.Prefs != nil {
			known[a.Prefs.Hostname] = "[this device]"
		}
		if u, err := url.Parse(a.ControlURL); err == nil && public(u.Hostname()) {
			known[u.Hostname()] = "[control server]"
		}
	}
	return redact.New(known)
}

// public says whether a host name may tell somebody else something. Tailscale's
// own servers and names in the local network do not.
func public(host string) bool {
	if ip, err := netip.ParseAddr(host); err == nil {
		return !redact.Local(ip)
	}
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if !strings.Contains(host, ".") {
		return false // also ""
	}
	for _, local := range []string{".local", ".lan", ".internal", ".home.arpa", ".localhost", ".tailscale.com"} {
		if strings.HasSuffix(host, local) {
			return false
		}
	}
	return true
}

// report has no names of accounts, only numbers and IDs, which are random.
func (s *Server) report(ctx context.Context, p protocol.CheckParams) protocol.ReportResult {
	snap := s.snapshot()
	hide := hider(snap)
	var out strings.Builder
	add := func(format string, a ...any) {
		for line := range strings.Lines(fmt.Sprintf(format, a...)) {
			out.WriteString(hide.Hide(logfile.Clean([]byte(strings.TrimRight(line, "\r\n")))) + "\n")
		}
	}
	asked := make(chan map[string]facts, 1)
	go func() { asked <- s.askAll(ctx, snap) }()
	checks := s.check(ctx, p, snap)
	known := <-asked
	add("TailSocks report. Private data is hidden, but please read it before you share it.")
	add("Service %s, program %s, %s", s.opt.Version, p.ClientVersion, runtime.Version())
	add("System: %s %s, %s", runtime.GOOS, hostinfo.GetOSVersion(), runtime.GOARCH)
	add("Time: %s", time.Now().UTC().Format(time.RFC3339))
	for _, line := range reportSystem(doctor.SystemNetwork()) {
		add("%s", line)
	}
	// Its text has the real addresses, and the hiding above is done per line.
	add("\n%s", routecheck.Text(s.routeFacts(ctx, snap)))
	names := map[string]string{"": "service"}
	for n, a := range snap.Accounts {
		name := fmt.Sprintf("account %d", n+1)
		names[a.ID] = name
		add("\n== %s (%s)", name, a.ID)
		add("Process: %s, state: %s, devices: %d", a.Process, a.State, len(a.Peers))
		add("Own control server: %s, exit node selected: %s", yes(a.ControlURL != ""), yes(a.ExitNode != ""))
		add("Kill switch: %s, its DNS option: %s, its CGNAT option: %s",
			yes(a.Options.KillSwitch), yes(a.Options.KillSwitchDNS), yes(a.Options.KillSwitchCGNAT))
		if list := a.Options.KillSwitchAllow; list != "" { // which ones is private
			add("Networks that it allows: %d", strings.Count(list, ",")+1)
		}
		if a.Prefs != nil {
			add("Accepts routes: %s, blocks incoming connections: %s", yes(a.Prefs.AcceptRoutes), yes(a.Prefs.ShieldsUp))
		}
		for _, line := range reportFacts(a, known[a.ID]) {
			add("%s", line)
		}
		if a.Problem != "" {
			add("Problem: %s", a.Problem)
		}
		for _, h := range a.Health {
			since := ""
			if h.Since != 0 {
				since = ", since " + time.Unix(h.Since, 0).UTC().Format(time.RFC3339)
			}
			add("Warning %s (%s%s): %s: %s", h.Code, h.Severity, since, h.Title, h.Text)
		}
	}
	add("\n== Checks")
	for _, c := range checks {
		about := ""
		if c.Account != "" {
			about = names[c.Account] + ": "
		}
		add("[%s] %s: %s%s", c.State, c.Name, about, c.Text)
	}
	for _, id := range append([]string{""}, ids(snap)...) {
		add("\n== The last lines of the log of %s", names[id])
		r, err := s.logs(ctx, protocol.LogsParams{ID: id})
		if err != nil {
			add("It cannot be read: %v", err)
		}
		for _, l := range r.Lines[max(0, len(r.Lines)-reportLines):] {
			out.WriteString(l.Private() + "\n")
		}
		if r.Unfinished != nil {
			out.WriteString(r.Unfinished.Private() + "\n")
		}
		if len(r.Lines) == 0 && r.Unfinished == nil && err == nil {
			add("There are none.")
		}
	}
	return protocol.ReportResult{Text: out.String()}
}

func ids(snap protocol.Snapshot) (all []string) {
	for _, a := range snap.Accounts {
		all = append(all, a.ID)
	}
	return all
}
