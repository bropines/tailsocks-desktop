//go:build !windows

package tunmac

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/proc"
)

const exe = ProgramDir + "/tailscaled"

// appleMain is Apple's main ruleset as "pfctl -s rules" prints it.
const appleMain = "scrub-anchor \"com.apple/*\" all fragment reassemble\nanchor \"com.apple/*\" all\n"

// mac is a Mac with pf. calls has what was done to it, in order: every start,
// stop and run of a program, and every pfctl call that changes something.
// commands has every pfctl call as it was made. Nothing here runs a program.
type mac struct {
	mu       sync.Mutex
	calls    []string
	commands []string

	// files
	owners map[string]Owner
	links  map[string]string

	// processes
	pid      int
	alive    map[int]bool
	launched []Command    // by Launch; the first one is process 1
	ran      []Command    // by Run
	procs    []macProcess // of other programs
	names    map[string]string
	boot     string
	env      []string

	listErr, launchErr, identifyErr, aliveErr, stopErr, bootErr error
	cleanupOut                                                  string
	cleanupErr                                                  error

	// who has the block's group
	groupName          string   // a group with its number
	groupUsers         []string // local accounts with it as their primary group
	moreGroups         []string // further groups of every account
	groupErr, usersErr error

	// pf
	enabled   bool
	tokens    []string // the references that programs hold
	next      int
	main      string   // the main ruleset
	anchor    string   // our anchor, as pfctl prints it
	hevAnchor string   // that of TUN via hev
	others    []string // other anchors below com.apple
	noList    bool     // ours is missing from the list of anchors
	skip      []string // interfaces and groups that pf skips
	fail      map[string]error
	noToken   bool // "pfctl -E" does not print one
}

func newMac() *mac {
	return &mac{alive: map[int]bool{}, owners: map[string]Owner{}, links: map[string]string{},
		names: map[string]string{"501": "ann", "502": "ben"}, boot: "boot-1", main: appleMain, next: 1000,
		env: []string{"PATH=/usr/bin:/bin", "TS_DEBUG_FAKE=1", "PORT=1", "HOME=/var/root"}}
}

func (m *mac) did(format string, a ...any) { m.calls = append(m.calls, fmt.Sprintf(format, a...)) }

func (m *mac) took() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := strings.Join(m.calls, ", ")
	m.calls = nil
	return s
}

func (m *mac) change(f func()) {
	m.mu.Lock()
	defer m.mu.Unlock()
	f()
}

// PFCtl acts like pfctl, as far as it is remembered: see the notes at
// anchorMissing and in docs/TUN-TESTS.md.
func (m *mac) PFCtl(_ context.Context, stdin string, args ...string) (string, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cmd := strings.Join(args, " ")
	m.commands = append(m.commands, cmd)
	const noise = "No ALTQ support in kernel\nALTQ related functions disabled\n"
	if err := m.fail[cmd]; err != nil {
		return "", noise + "pfctl: " + err.Error() + "\n", errors.New("exit status 1")
	}
	switch {
	case cmd == "-s info":
		status := "Disabled"
		if m.enabled {
			status = "Enabled for 0 days 00:00:07"
		}
		return "Status: " + status + "           Debug: Urgent\n\nState Table                          Total             Rate\n", noise, nil
	case cmd == "-s rules":
		return m.main, noise, nil
	case cmd == "-a com.apple -s Anchors":
		names := append([]string{"200.AirDrop", "250.ApplicationFirewall"}, m.others...)
		if m.anchor != "" && !m.noList {
			names = append(names, "000.TailSocks")
		}
		if m.hevAnchor != "" {
			names = append(names, hevAnchorName)
		}
		slices.Sort(names)
		return "  com.apple/" + strings.Join(names, "\n  com.apple/") + "\n", noise, nil
	case cmd == "-v -s Interfaces":
		out := ""
		for _, name := range []string{"ALL", "en0", "lo0", "utun100", TunName, "utun843"} {
			if slices.Contains(m.skip, name) {
				name += " (skip)"
			}
			out += name + "\n"
		}
		return out, noise, nil
	case cmd == "-a "+Anchor+" -s rules":
		if m.anchor == "" {
			return "", noise + "pfctl: DIOCGETRULES: Invalid argument\n", errors.New("exit status 1")
		}
		return m.anchor, noise, nil
	case cmd == "-a "+Anchor+" -f -":
		var rules []string
		for _, line := range strings.Split(stdin, "\n") {
			if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
				rules = append(rules, line)
			}
		}
		m.anchor = strings.Join(rules, "\n")
		switch {
		case len(rules) == 0:
			m.did("unload")
		case strings.Contains(m.anchor, "192.168.0.0/16"):
			m.did("load with the LAN")
		default:
			m.did("load")
		}
		return "", noise + "pfctl: Use of -f option, could result in flushing of rules\npresent in the main ruleset added by the system at startup.\n", nil
	case cmd == "-a "+parent+"/"+hevAnchorName+" -s rules":
		if m.hevAnchor == "" {
			return "", noise + "pfctl: DIOCGETRULES: Invalid argument\n", errors.New("exit status 1")
		}
		return m.hevAnchor, noise, nil
	case cmd == "-a "+parent+"/"+hevAnchorName+" -f -":
		var rules []string
		for _, line := range strings.Split(stdin, "\n") {
			if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
				rules = append(rules, line)
			}
		}
		m.hevAnchor = strings.Join(rules, "\n")
		m.did("load hev %d", len(rules))
		return "", noise, nil
	case cmd == "-E":
		m.enabled = true
		m.did("enable")
		if m.noToken {
			return "", noise + "pf enabled\n", nil
		}
		m.next++
		m.tokens = append(m.tokens, fmt.Sprint(m.next))
		return "", noise + "pf enabled\nToken : " + fmt.Sprint(m.next) + "\n", nil
	case cmd == "-s References":
		out := "TOKENS:\nPID      Process Name                 TOKEN                    TIMESTAMP\n"
		for _, t := range m.tokens {
			out += "311      pfctl                        " + t + "     0 days 00:00:07\n"
		}
		return out, noise, nil
	case len(args) == 2 && args[0] == "-X":
		at := slices.Index(m.tokens, args[1])
		if at < 0 {
			return "", noise + "pfctl: DIOCSTOPREF: Invalid argument\n", errors.New("exit status 1")
		}
		m.tokens = slices.Delete(m.tokens, at, at+1)
		m.did("release")
		if len(m.tokens) == 0 {
			m.enabled = false
		}
		return "", noise + "disable request successful. 0 more pf enable reference(s) remaining, pf still enabled.\n", nil
	}
	panic("the code calls pfctl in a way that the tests do not know: pfctl " + cmd)
}

func (m *mac) Lstat(path string) (Owner, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if o, ok := m.owners[path]; ok {
		return o, nil
	}
	if path == exe {
		return Owner{Mode: 0o755}, nil
	}
	return Owner{Mode: fs.ModeDir | 0o755}, nil
}

func (m *mac) Resolve(path string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if to, ok := m.links[path]; ok {
		return to, nil
	}
	return path, nil
}

func (m *mac) MkdirAll(path string, mode fs.FileMode) error { return os.MkdirAll(path, mode) }
func (m *mac) Environ() []string                            { return m.env }

func (m *mac) Launch(c Command) (proc.ID, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.launchErr != nil {
		return proc.ID{}, m.launchErr
	}
	m.pid++
	m.alive[m.pid] = true
	m.launched = append(m.launched, c)
	m.did("launch %d", m.pid)
	return proc.ID{PID: m.pid, Started: "t"}, nil
}

func (m *mac) Run(_ context.Context, c Command) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.did("run %s", c.Args[0])
	m.ran = append(m.ran, c)
	return []byte(m.cleanupOut), m.cleanupErr
}

func (m *mac) Identify(pid int) (proc.ID, error) {
	return proc.ID{PID: pid, Started: "t"}, m.identifyErr
}

func (m *mac) Alive(id proc.ID) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	other := slices.ContainsFunc(m.procs, func(p macProcess) bool { return p.PID == id.PID })
	return m.alive[id.PID] || other, m.aliveErr
}

func (m *mac) Stop(id proc.ID, _ time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.did("stop %d", id.PID)
	if m.stopErr == nil {
		delete(m.alive, id.PID)
		m.procs = slices.DeleteFunc(m.procs, func(p macProcess) bool { return p.PID == id.PID })
	}
	return m.stopErr
}

// Processes has launchd, the other programs and what Launch started.
func (m *mac) Processes() ([]macProcess, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	all := append([]macProcess{{PID: 1, Root: true, Name: "launchd"}}, m.procs...)
	for n, c := range m.launched {
		if pid := n + 1; m.alive[pid] {
			all = append(all, macProcess{PID: pid, Root: true, Name: "tailscaled", Path: c.Path, Args: append([]string{c.Path}, c.Args...)})
		}
	}
	return all, m.listErr
}

func (m *mac) GroupName(gid int) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if gid != BlockGID {
		return "staff", nil
	}
	return m.groupName, m.groupErr
}

func (m *mac) LocalUsersWithGroup(int) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.groupUsers, m.usersErr
}

// UserGroups knows the accounts that have a name.
func (m *mac) UserGroups(uid string) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.names[uid] == "" {
		return nil, errors.New("no such user")
	}
	return append([]string{"20", "80"}, m.moreGroups...), nil
}

func (m *mac) Account(uid string) (string, error) { return m.names[uid], nil }
func (m *mac) Boot() (string, error)              { return m.boot, m.bootErr }

type logs struct {
	mu    sync.Mutex
	lines []string
}

func (l *logs) logf(format string, a ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, fmt.Sprintf(format, a...))
}

func (l *logs) took() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	s := strings.Join(l.lines, "\n")
	l.lines = nil
	return s
}

// newSystem returns a System with the real PF on the fake Mac.
func newSystem(t *testing.T) (*System, *mac, *logs) {
	m, l, dir := newMac(), &logs{}, t.TempDir()
	return NewSystem(exe, dir, m, NewPF(m, dir, m.Boot), l.logf), m, l
}

func want(t *testing.T, m *mac, calls string) {
	t.Helper()
	synctest.Wait()
	if got := m.took(); got != calls {
		t.Fatalf("calls: %s\nwant:  %s", got, calls)
	}
}

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func ptr[T any](v T) *T { return &v }

// onlyOurs fails if any pfctl call could change what is not ours: the main
// ruleset, another anchor, or whether pf is enabled for everyone.
func onlyOurs(t *testing.T, m *mac) {
	t.Helper()
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, cmd := range m.commands {
		args := strings.Fields(cmd)
		changes := slices.Contains(args, "-f") || slices.Contains(args, "-F")
		switch {
		case slices.Contains(args, "-d") || slices.Contains(args, "-e"):
			t.Errorf("pf was turned on or off for everyone: pfctl %s", cmd)
		case changes && !strings.HasPrefix(cmd, "-a "+Anchor+" "):
			t.Errorf("rules outside our anchor were changed: pfctl %s", cmd)
		case slices.Contains(args, "-X") && !strings.HasPrefix(args[1], "10"): // ours are 1001 and up

			t.Errorf("a reference that is not ours was released: pfctl %s", cmd)
		}
	}
}
