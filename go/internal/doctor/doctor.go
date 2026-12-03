// Package doctor checks whether TailSocks is set up well.
//
// A check only looks: it creates, changes and locks nothing, opens no port and
// sends nothing. Other Tailscale clients are found by their processes, files
// and Windows service, and nothing speaks with them. The checks run at the same
// time, and one that hangs does not stop the others. What could not be checked
// is "unknown", never "ok".
//
// macOS's permission for the local network is not checked. There is no way to
// read it, and to try out the local network would ask the user for it.
package doctor

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/proc"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/version"
)

const (
	timeout  = 8 * time.Second // of all checks together
	minSpace = 200 << 20       // the logs alone may need some megabytes per account

	// patched is at the end of our tailscaled's long version, see
	// build-daemon.sh. Another tailscaled ignores the kill switch.
	patched = "-tailsocks"
)

// Input is what the layer knows.
type Input struct {
	Root          string
	Tailscaled    string // the program
	LayerVersion  string
	ClientVersion string
	Accounts      []Account
}

type Account struct {
	protocol.Account
	// Daemon returns the running tailscaled, or the zero ID if there is none.
	Daemon func() (proc.ID, error)
	// Version asks the running tailscaled.
	Version func(ctx context.Context) (string, error)
	// Shares asks it which folders it shares.
	Shares func(ctx context.Context) protocol.DriveShares
}

// Runner runs the checks. A check that hangs is never started twice.
type Runner struct {
	mu      sync.Mutex
	running map[string]*job
}

type job struct {
	done   chan struct{}
	result []protocol.Check // valid after done
}

type check struct {
	name string
	run  func(ctx context.Context) []protocol.Check
}

// Run returns the results in a fixed order.
func (r *Runner) Run(ctx context.Context, in Input) []protocol.Check {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	want, _, _ := strings.Cut(version.Short(), "-")
	return r.run(ctx, []check{
		{"layer", func(context.Context) []protocol.Check { return one(layer(in.LayerVersion, in.ClientVersion)) }},
		{"tailscaled", func(ctx context.Context) []protocol.Check { return one(program(ctx, in.Tailscaled, want)) }},
		{"daemon", func(ctx context.Context) []protocol.Check { return daemons(ctx, in.Accounts, want) }},
		{"rights", func(context.Context) []protocol.Check { return one(rights(in.Root)) }},
		{"write", func(context.Context) []protocol.Check { return one(writable(in.Root)) }},
		{"space", func(context.Context) []protocol.Check { return one(space(freeSpace(in.Root))) }},
		{"place", func(context.Context) []protocol.Check { return one(place(in.Root)) }},
		{"ports", func(ctx context.Context) []protocol.Check { return ports(ctx, in.Accounts) }},
		{"tailscale", func(context.Context) []protocol.Check { return others(in.Accounts) }},
		{"clock", func(context.Context) []protocol.Check { return clock(in.Accounts) }},
		{"byedpi", func(context.Context) []protocol.Check { return byeDPI(in.Accounts) }},
		{"lan", func(context.Context) []protocol.Check { return lan(in.Accounts) }},
		{"dpi", func(context.Context) []protocol.Check {
			list, err := processes()
			return dpi(in.Accounts, list, err)
		}},
		{"shares", func(ctx context.Context) []protocol.Check { return shares(ctx, in.Accounts) }},
	})
}

func one(c protocol.Check) []protocol.Check { return []protocol.Check{c} }

func (r *Runner) run(ctx context.Context, checks []check) (all []protocol.Check) {
	jobs := make([]*job, len(checks))
	for n, c := range checks {
		jobs[n] = r.start(ctx, c)
	}
	for n, j := range jobs {
		select {
		case <-j.done: // also if ctx is done too
			all = append(all, j.result...)
			continue
		default:
		}
		select {
		case <-j.done:
			all = append(all, j.result...)
		case <-ctx.Done():
			all = append(all, found(checks[n].name, "check-not-finished", nil))
		}
	}
	return all
}

// start starts a check, or returns the one that still runs.
func (r *Runner) start(ctx context.Context, c check) *job {
	r.mu.Lock()
	defer r.mu.Unlock()
	if j := r.running[c.name]; j != nil {
		return j
	}
	j := &job{done: make(chan struct{})}
	if r.running == nil {
		r.running = map[string]*job{}
	}
	r.running[c.name] = j
	go func() {
		defer func() {
			if p := recover(); p != nil { // it must not end the layer
				j.result = one(found(c.name, "check-failed", args{"reason": fmt.Sprint(p)}))
			}
			r.mu.Lock()
			delete(r.running, c.name)
			r.mu.Unlock()
			close(j.done)
		}()
		j.result = c.run(ctx)
	}()
	return j
}

type args map[string]string

func reason(err error) args { return args{"reason": err.Error()} }

func layer(own, client string) protocol.Check {
	a := args{"version": own, "client": client}
	if client == "" {
		return found("layer", "layer-unknown", a)
	}
	if own == client {
		return found("layer", "layer-ok", a)
	}
	order, ok := compare(own, client)
	switch {
	case !ok || order == 0: // such as "dev", or 1.0 and 1.0-beta
		return found("layer", "layer-unknown", a)
	case order < 0:
		return found("layer", "layer-old", a)
	}
	return found("layer", "layer-new", a)
}

// compare compares the numbers of versions such as 1.2.3 and 1.2.3-beta.
func compare(a, b string) (order int, ok bool) {
	numbers := func(s string) (n []int, ok bool) {
		s, _, _ = strings.Cut(s, "-")
		for _, part := range strings.Split(s, ".") {
			i, err := strconv.Atoi(part)
			if err != nil {
				return nil, false
			}
			n = append(n, i)
		}
		return n, true
	}
	x, okX := numbers(a)
	y, okY := numbers(b)
	if !okX || !okY || len(x) != len(y) {
		return 0, false
	}
	return slices.Compare(x, y), true
}

// program runs tailscaled only to let it print its version.
func program(ctx context.Context, path, want string) protocol.Check {
	c := exec.CommandContext(ctx, path, "--version")
	c.WaitDelay = time.Second
	proc.Detach(c) // no console window on Windows
	out, err := c.Output()
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, errNotExist) {
		return found("tailscaled", "tailscaled-missing", args{"path": path})
	}
	if err != nil {
		return found("tailscaled", "tailscaled-unknown", reason(err))
	}
	return programVersion(string(out), want)
}

func programVersion(out, want string) protocol.Check {
	lines := strings.Split(strings.ReplaceAll(out, "\r", ""), "\n")
	short, long := strings.TrimSpace(lines[0]), ""
	for _, l := range lines {
		if v, ok := strings.CutPrefix(strings.TrimSpace(l), "long version: "); ok {
			long = v
		}
	}
	switch {
	case short == "" || long == "":
		return found("tailscaled", "tailscaled-unknown", args{"reason": "unexpected answer to --version"})
	case !strings.HasSuffix(long, patched):
		return found("tailscaled", "tailscaled-other", args{"version": long})
	case short != want:
		return found("tailscaled", "tailscaled-version", args{"version": short, "wanted": want})
	}
	return found("tailscaled", "tailscaled-ok", args{"version": short})
}

// daemons finds a tailscaled that still runs from before an update. Two
// versions with the same number but other patches look the same.
func daemons(ctx context.Context, accounts []Account, want string) (all []protocol.Check) {
	results := make([]*protocol.Check, len(accounts))
	var wg sync.WaitGroup
	for n, a := range accounts {
		if a.Process != protocol.ProcessRunning {
			continue
		}
		wg.Go(func() {
			v, err := a.Version(ctx)
			c := daemonVersion(v, err, want)
			c.Account = a.ID
			results[n] = &c
		})
	}
	wg.Wait()
	for _, c := range results {
		if c != nil {
			all = append(all, *c)
		}
	}
	return all
}

func daemonVersion(v string, err error, want string) protocol.Check {
	short, _, _ := strings.Cut(v, "-")
	switch {
	case err != nil:
		return found("daemon", "daemon-unknown", reason(err))
	case !strings.HasSuffix(v, patched):
		return found("daemon", "daemon-other", args{"version": v})
	case short != want:
		return found("daemon", "daemon-version", args{"version": short, "wanted": want})
	}
	return found("daemon", "daemon-ok", args{"version": short})
}

func rights(root string) protocol.Check {
	open, foreign, err := openFiles(root)
	switch {
	case len(open) > 0:
		return found("rights", "rights-open", args{"path": few(open)})
	case len(foreign) > 0:
		return found("rights", "rights-owner", args{"path": few(foreign)})
	case err != nil:
		return found("rights", "rights-unknown", reason(err))
	}
	return found("rights", "rights-ok", nil)
}

// few joins the first paths, so that a long list stays readable.
func few(paths []string) string {
	const most = 3
	if len(paths) > most {
		return strings.Join(paths[:most], ", ") + fmt.Sprintf(" (+%d)", len(paths)-most)
	}
	return strings.Join(paths, ", ")
}

func writable(root string) protocol.Check {
	for _, dir := range []string{root, filepath.Join(root, "accounts")} {
		if ok, err := canWrite(dir); err != nil {
			return found("write", "write-unknown", reason(err))
		} else if !ok {
			return found("write", "write-no", args{"path": dir})
		}
	}
	return found("write", "write-ok", nil)
}

// CanWrite says whether this user may make files in a folder, by its rights.
func CanWrite(dir string) (bool, error) { return canWrite(dir) }

func space(free uint64, err error) protocol.Check {
	if err != nil {
		return found("space", "space-unknown", reason(err))
	}
	a := args{"free": strconv.FormatUint(free>>20, 10)}
	if free < minSpace {
		return found("space", "space-low", a)
	}
	return found("space", "space-ok", a)
}

func place(root string) protocol.Check {
	if name := cloud(root); name != "" {
		return found("place", "place-cloud", args{"name": name})
	}
	kind, err := network(root)
	switch {
	case err != nil:
		return found("place", "place-unknown", reason(err))
	case kind != "":
		return found("place", "place-network", args{"name": kind})
	}
	return found("place", "place-ok", nil)
}

// cloud knows only the usual names of folders of OneDrive and iCloud Drive.
func cloud(root string) string {
	path := "/" + strings.ToLower(filepath.ToSlash(root)) + "/"
	switch {
	case strings.Contains(path, "/library/mobile documents/"):
		return "iCloud Drive"
	case strings.Contains(path, "/library/cloudstorage/onedrive"),
		strings.Contains(path, "/onedrive/"), strings.Contains(path, "/onedrive - "):
		return "OneDrive"
	case strings.Contains(path, "/iclouddrive/"): // on Windows
		return "iCloud Drive"
	}
	return ""
}

func ports(ctx context.Context, accounts []Account) (all []protocol.Check) {
	if len(accounts) == 0 {
		return nil
	}
	list, complete, err := listeners(ctx)
	if err != nil {
		return one(found("ports", "ports-unknown", reason(err)))
	}
	for _, a := range accounts {
		daemon, err := a.Daemon()
		for _, addr := range []string{a.SocksAddr, a.HTTPAddr} {
			if addr == "" {
				continue // the HTTP proxy is off and listens nowhere
			}
			_, port, _ := net.SplitHostPort(addr)
			c := portUse(port, list, complete, daemon.PID, err)
			c.Account = a.ID
			all = append(all, c)
		}
	}
	return all
}

// portUse says who uses a port of an account. daemon is the PID of its
// tailscaled, or 0 if there is none. Without complete the list has only the
// processes of this user, such as that tailscaled.
func portUse(port string, list []listener, complete bool, daemon int, daemonErr error) protocol.Check {
	listens := func(l listener) bool { return l.blocks() && strconv.Itoa(l.port) == port }
	a := args{"port": port}
	i := slices.IndexFunc(list, listens)
	if i < 0 {
		switch {
		case daemonErr != nil:
			a["reason"] = daemonErr.Error()
			return found("ports", "port-account-unknown", a)
		case daemon != 0:
			return found("ports", "port-missing", a)
		case !complete:
			return found("ports", "port-others-unknown", a)
		}
		return found("ports", "port-free", a)
	}
	// Two programs may have the same port at different addresses.
	if j := slices.IndexFunc(list, func(l listener) bool { return listens(l) && daemon != 0 && l.pid == daemon }); j >= 0 {
		return found("ports", "port-ours", a)
	}
	if j := slices.IndexFunc(list, func(l listener) bool { return listens(l) && (l.pid != 0 || l.process != "") }); j >= 0 {
		i = j
	}
	p := list[i]
	switch {
	case daemonErr != nil:
		a["reason"] = daemonErr.Error()
		return found("ports", "port-account-unknown", a)
	case p.pid == 0 && daemon != 0:
		return found("ports", "port-user-unknown", a) // maybe our own
	case p.pid == 0 && p.process == "":
		return found("ports", "port-busy-unknown", a)
	}
	a["process"] = p.process
	if a["process"] == "" {
		a["process"] = "?"
	}
	if p.pid != 0 {
		a["process"] += fmt.Sprintf(" (PID %d)", p.pid)
	}
	return found("ports", "port-busy", a)
}

type process struct {
	pid  int
	name string
}

func others(accounts []Account) []protocol.Check {
	ours, ourErr := map[int]bool{}, error(nil)
	for _, a := range accounts {
		id, err := a.Daemon()
		ours[id.PID] = true
		ourErr = errors.Join(ourErr, err)
	}
	list, listErr := processes()
	files, filesErr := installed()
	return otherClients(list, listErr, ours, ourErr, files, filesErr)
}

// otherClients finds other clients in the processes, which may be incomplete
// if there is an error, and in what is installed.
func otherClients(list []process, listErr error, ours map[int]bool, ourErr error, files []string, filesErr error) []protocol.Check {
	var running, unclear, netbird []string
	for _, p := range list {
		name := strings.TrimSuffix(strings.ToLower(p.name), ".exe")
		text := fmt.Sprintf("%s (PID %d)", p.name, p.pid)
		switch {
		case ours[p.pid]:
		case name == "tailscaled" && ourErr != nil:
			unclear = append(unclear, text)
		// The system cuts long names, such as that of the network extension
		// io.tailscale.ipn.macsys.network-extension.
		case name == "tailscaled", name == "tailscale", name == "tailscale-ipn",
			name == "ipnextension", strings.HasPrefix(name, "io.tailscale.ip"):
			running = append(running, text)
		case name == "netbird", name == "netbird-ui":
			netbird = append(netbird, text)
		}
	}
	var all []protocol.Check
	switch {
	case len(running) > 0:
		all = one(found("tailscale", "tailscale-running", args{"what": few(running)}))
	case len(unclear) > 0:
		all = one(found("tailscale", "tailscale-unclear", args{"what": few(unclear), "reason": ourErr.Error()}))
	case listErr != nil:
		all = one(found("tailscale", "tailscale-unknown", reason(listErr)))
	case len(files) > 0:
		all = one(found("tailscale", "tailscale-installed", args{"what": few(files)}))
	case filesErr != nil:
		all = one(found("tailscale", "tailscale-unknown", reason(filesErr)))
	default:
		all = one(found("tailscale", "tailscale-none", nil))
	}
	if len(netbird) > 0 { // only as information
		all = append(all, found("netbird", "netbird-running", args{"what": few(netbird)}))
	}
	return all
}

// clock has no check of its own: it only repeats what tailscaled says. Go
// says the first one for a certificate, and tailscaled the others.
func clock(accounts []Account) (all []protocol.Check) {
	for _, a := range accounts {
		texts := []string{a.Problem}
		for _, h := range a.Health {
			texts = append(texts, h.Text)
		}
		if slices.ContainsFunc(texts, func(s string) bool {
			s = strings.ToLower(s)
			return strings.Contains(s, "expired or is not yet valid") ||
				strings.Contains(s, "not yet valid until") || strings.Contains(s, "is your clock correct")
		}) {
			c := found("clock", "clock-maybe-wrong", nil)
			c.Account = a.ID
			all = append(all, c)
		}
	}
	return all
}

func found(name, code string, a args) protocol.Check {
	f, ok := findings[code]
	if !ok { // a test finds it
		f = finding{protocol.CheckUnknown, code, ""}
	}
	c := protocol.Check{Name: name, State: f.state, Code: code, Text: f.text, Advice: f.advice}
	if len(a) > 0 {
		c.Args = maps.Clone(a)
	}
	var pairs []string
	for k, v := range a {
		pairs = append(pairs, "{"+k+"}", v)
	}
	fill := strings.NewReplacer(pairs...)
	c.Text, c.Advice = fill.Replace(c.Text), fill.Replace(c.Advice)
	return c
}
