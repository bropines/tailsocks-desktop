package supervisor

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/logfile"
	"github.com/bropines/tailsocks-desktop/go/internal/proc"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/redact"
	"tailscale.com/health"
	"tailscale.com/ipn"
	"tailscale.com/tsconst"
)

const maxHealthText = 4096

// viewHealth returns all warnings, the most severe first.
//
// Nothing is left out. The warnings that make no sense for proxies are about
// the system's DNS, routes, packet forwarding and network adapter. tailscaled
// does not touch those with --tun=userspace-networking, so it does not send
// them either. Android leaves out more, because its warnings are a banner over
// the main screen. Here they are a list, and unknown ones must be in it.
func viewHealth(s *health.State) []protocol.Health {
	var all []protocol.Health
	for code, w := range s.Warnings {
		h := protocol.Health{
			Code: string(code), Severity: string(w.Severity),
			Title: healthText(cmp.Or(w.Title, string(code))), Text: healthText(w.Text),
			Connectivity: w.ImpactsConnectivity,
		}
		if w.BrokenSince != nil && !w.BrokenSince.IsZero() {
			h.Since = w.BrokenSince.Unix()
		}
		all = append(all, h)
	}
	slices.SortFunc(all, func(a, b protocol.Health) int {
		connectivity := 0
		if a.Connectivity != b.Connectivity {
			connectivity = 1
			if a.Connectivity {
				connectivity = -1
			}
		}
		return cmp.Or(severity(a)-severity(b), connectivity, strings.Compare(a.Code, b.Code))
	})
	return all
}

// loggedOut is how tailscaled's text for login-state begins.
const loggedOut = "You are logged out."

// confirmLogin changes one warning while the account is connected. tailscaled
// says "You are logged out" for every failed request about the login, also
// while the node has its key and works with the last network map, such as
// right after a start without the internet. The error stays. It returns a
// copy, since all is the view's.
func confirmLogin(state string, all []protocol.Health) []protocol.Health {
	n := slices.IndexFunc(all, func(h protocol.Health) bool { return h.Code == tsconst.HealthWarnableLoginState })
	if n < 0 || state != ipn.Running.String() {
		return all
	}
	all = slices.Clone(all)
	all[n].Code = protocol.HealthLoginUnconfirmed
	all[n].Title = "The control server has not confirmed the login"
	all[n].Text = strings.TrimSpace("The login is kept, and TailSocks goes on with the last network map. " +
		strings.TrimSpace(strings.TrimPrefix(all[n].Text, loggedOut)))
	return all
}

// severity is lower for what is worse. An unknown one may be bad.
func severity(h protocol.Health) int {
	switch h.Severity {
	case protocol.SeverityHigh:
		return 0
	case protocol.SeverityMedium:
		return 2
	case protocol.SeverityLow:
		return 3
	}
	return 1
}

// healthText makes a text safe to show. Some come from the control server.
func healthText(s string) string {
	lines := strings.Split(strings.TrimSpace(s[:min(len(s), maxHealthText)]), "\n")
	for n, l := range lines {
		lines[n] = redact.Keys(logfile.Clean([]byte(strings.TrimSuffix(l, "\r"))))
	}
	return strings.Join(lines, "\n")
}

// clearProblem is for news from the bus. That the status cannot be read is
// still true then, and only a status that was read ends it. See refreshLoop.
func clearProblem(v *protocol.Account) {
	if !strings.HasPrefix(v.Problem, statusProblem) {
		v.Problem = ""
	}
}

// LogPath is the log of the account's tailscaled.
func (i *Instance) LogPath() string {
	return filepath.Join(i.cfg.Dir(i.acc.ID), "logs", "tailscaled.log")
}

// Daemon returns the running tailscaled, also one that has not been found
// yet. The zero ID is certainly none.
func (i *Instance) Daemon() (proc.ID, error) {
	p, err := i.find()
	return p.ID, err
}

// Version is that of the running tailscaled. It may be older than the program.
func (i *Instance) Version(ctx context.Context) (string, error) {
	if err := i.needRunning(); err != nil {
		return "", err
	}
	st, err := i.lc.StatusWithoutPeers(ctx)
	if err != nil {
		return "", err
	}
	return st.Version, nil
}

// logLimitEnv makes tailscaled keep its log as small as the layer would do, so
// that it also stays small without a layer. See patches/desktop/66.
func (i *Instance) logLimitEnv() []string {
	return []string{"TS_OWN_LOG_FILE=" + i.LogPath(), "TS_OWN_LOG_LIMIT=" + strconv.Itoa(logfile.MaxSize)}
}

// windowsLog prepares the log of tailscaled on Windows and returns what it
// needs in its environment. The other systems need nothing.
func (i *Instance) windowsLog(logs string) []string {
	if runtime.GOOS != "windows" {
		return nil
	}
	if err := noSecondLog(logs); err != nil {
		i.logf("tailscaled writes a second log that may become long: %v", err)
	}
	// Without it the lines have no time on Windows.
	return []string{"TS_DEBUG_LOG_TIME=true"}
}

// noSecondLog keeps a tailscaled.exe from writing everything a second time,
// into the folder Logs in TS_LOGS_DIR. Each day and each start make a new file
// there. It deletes old ones only then, and only above 100 MB. There is no
// option against it, but if the folder cannot be made, it goes on with the
// normal log alone (log/filelogger.New). So a file takes the folder's place.
// Ours has no second log with logLimitEnv, so this is only for an older one.
// That one also logs "failed to create local log directory", which is right.
func noSecondLog(logs string) error {
	path := filepath.Join(logs, "Logs")
	fi, err := os.Lstat(path)
	if err == nil && fi.IsDir() {
		// From an older version. No tailscaled runs now. Its lines are also in
		// our log. Other files are not ours, and then the folder stays.
		old, err := filepath.Glob(filepath.Join(path, "tailscale-service-*.txt"))
		for _, f := range old {
			err = errors.Join(err, os.Remove(f))
		}
		if err := errors.Join(err, os.Remove(path)); err != nil {
			return err
		}
	} else if err == nil {
		return nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(f, "This file keeps tailscaled from writing a second log. See tailscaled.log.")
	return errors.Join(err, f.Close())
}
