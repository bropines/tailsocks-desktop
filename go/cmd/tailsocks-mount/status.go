package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/davfs"
)

// How long a disconnect waits for files to be closed and their changes sent.
const drainLimit = 10 * time.Second

// Most a log may grow to before it starts again; the old one is kept once.
const maxLog = 1 << 20

// modeOf is the permission bits of an entry: none to write where nothing may
// be changed.
func modeOf(e davfs.Entry) uint32 {
	switch {
	case e.Dir && e.ReadOnly:
		return 0o555
	case e.Dir:
		return 0o777
	case e.ReadOnly:
		return 0o444
	}
	return 0o666
}

// status is what tailsocks-mount says after "mounted", when its output is
// closed: a small file that the app reads. Times are Unix milliseconds.
type status struct {
	// Failed is the last change that the server refused or that did not
	// reach it, with the reason.
	Failed   string `json:"failed,omitempty"`
	FailedAt int64  `json:"failed_at,omitempty"`
	// Refused is why the last "Disconnect" did not disconnect.
	Refused   string `json:"refused,omitempty"`
	RefusedAt int64  `json:"refused_at,omitempty"`
}

// reporter keeps the status file and a log of every failure beside it. A
// reporter without a path only logs nowhere: the app did not ask.
type reporter struct {
	mu   sync.Mutex
	path string
	now  func() time.Time
	st   status
	log  io.WriteCloser
}

func newReporter(path string) (*reporter, error) {
	r := &reporter{path: path, now: time.Now}
	if path == "" {
		return r, nil
	}
	logPath := path + ".log"
	if info, err := os.Stat(logPath); err == nil && info.Size() > maxLog {
		if err := os.Rename(logPath, logPath+".old"); err != nil {
			return nil, err
		}
	}
	log, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, err
	}
	r.log = log
	if err := r.save(); err != nil { // drops what an earlier run said
		log.Close()
		return nil, err
	}
	return r, nil
}

// save writes the whole status at once, so that the app never reads half.
// Call it with mu held, or before the reporter is shared.
func (r *reporter) save() error {
	if r.path == "" {
		return nil
	}
	data, err := json.Marshal(r.st)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(r.path), filepath.Base(r.path)+".*")
	if err != nil {
		return err
	}
	_, err = tmp.Write(data)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), r.path)
	}
	if err != nil {
		os.Remove(tmp.Name())
	}
	return err
}

// write logs a line and saves the status. If that fails, the log says so;
// if the log fails too, nothing more can be done.
func (r *reporter) write(line string) {
	if r.log != nil {
		fmt.Fprintf(r.log, "%s %s\n", r.now().Format(time.RFC3339), line)
	}
	if err := r.save(); err != nil && r.log != nil {
		fmt.Fprintf(r.log, "%s the status for the app was not saved: %v\n", r.now().Format(time.RFC3339), err)
	}
}

// failed is davfs.FS.Failed.
func (r *reporter) failed(op, path string, err error) {
	why := err.Error()
	if !strings.Contains(why, path) {
		why = path + ": " + why
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.st.Failed, r.st.FailedAt = op+": "+why, r.now().UnixMilli()
	r.write("failed: " + r.st.Failed)
}

// refused says why a disconnect did not happen.
func (r *reporter) refused(why string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.st.Refused, r.st.RefusedAt = why, r.now().UnixMilli()
	r.write("not disconnected: " + why)
}

// close removes the status: the drive is gone. The log stays.
func (r *reporter) close() {
	if r.path != "" {
		os.Remove(r.path)
	}
	if r.log != nil {
		r.log.Close()
	}
}

// names lists a few paths as Windows shows them.
func names(paths []string) string {
	const most = 3
	shown := paths
	if len(shown) > most {
		shown = shown[:most]
	}
	out := make([]string, len(shown))
	for i, p := range shown {
		out[i] = strings.ReplaceAll(p, "/", `\`)
	}
	text := strings.Join(out, ", ")
	if len(paths) > most {
		text += fmt.Sprintf(" and %d more", len(paths)-most)
	}
	return text
}

// refusal is why a disconnect may not happen now, or "" when it may: files
// are open, or their changes are not sent yet.
func refusal(open, unsent []string) string {
	switch {
	case len(unsent) > 0:
		return fmt.Sprintf("changes of %d file(s) are not sent yet: %s", len(unsent), names(unsent))
	case len(open) > 0:
		return fmt.Sprintf("%d file(s) are still open: %s", len(open), names(open))
	}
	return ""
}

// drain waits for open files and their changes, and says what still keeps
// the drive, or "" when it may be removed.
func drain(fs *davfs.FS, limit time.Duration) string {
	return refusal(fs.WaitIdle(limit))
}
