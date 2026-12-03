package supervisor

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"regexp"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/logfile"
)

// tailscaled writes the address of an HTTP proxy to its log with the password,
// and the start of the header that has it (net/tshttpproxy). That also
// happens with a proxy of the system. Our tailscaled covers both before they
// are in the file (passwordsInLog in patches/desktop/66), and then only it may
// change the file. In the log of an older one the layer does it, and in what
// an ended one has left. It does not need to know the password.
var secretsInLog = []*regexp.Regexp{
	// Go writes "/" and "@" in a password as %XX.
	regexp.MustCompile(`://[^\s/"@:]*:([^\s/"@]*)@`),
	regexp.MustCompile(`\(auth "\w+ ([^"\n]+)"`),
}

// cover puts as many asterisks over such secrets, so that the file can be
// changed in place. It changes b and says whether it found something.
func cover(b []byte) (changed bool) {
	for _, re := range secretsInLog {
		for _, m := range re.FindAllSubmatchIndex(b, -1) {
			secret := b[m[2]:m[3]]
			if stars := bytes.Repeat([]byte("*"), len(secret)); !bytes.Equal(secret, stars) {
				copy(secret, stars)
				changed = true
			}
		}
	}
	return changed
}

func coverString(s string) string {
	b := []byte(s)
	cover(b)
	return string(b)
}

const (
	redactEvery = 2 * time.Second
	redactChunk = 1 << 20
	maxLogLine  = 64 << 10
)

// redactLog covers the secrets in a log from the offset on, and returns where
// to go on. tailscaled may append meanwhile: only bytes that are already
// there change. A line that is not complete is read again the next time.
func redactLog(path string, from int64) (int64, error) {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return from, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || fi.Size() == from {
		return from, err
	}
	if fi.Size() < from {
		from = 0 // it is another file
	}
	buf := make([]byte, redactChunk)
	for {
		n, err := f.ReadAt(buf, from)
		if err != nil && err != io.EOF {
			return from, err
		}
		part := buf[:n]
		if cover(part) {
			if _, err := f.WriteAt(part, from); err != nil {
				return from, err
			}
		}
		next := int64(bytes.LastIndexByte(part, '\n') + 1)
		if next == 0 && n > maxLogLine {
			next = int64(n - maxLogLine)
		}
		from += next
		if n < len(buf) || next == 0 {
			return from, nil
		}
	}
}

// redactLogFrom with 0 also does the part that was cut off, because a layer
// may have ended between the copy and LogRotated. The error is ErrOwned if the
// running tailscaled does all this.
func (i *Instance) redactLogFrom(at int64) (int64, error) {
	err := logfile.Alone(i.LogPath(), func() (err error) {
		if at == 0 {
			if err = i.LogRotated(); err != nil {
				return err
			}
		}
		at, err = redactLog(i.LogPath(), at)
		return err
	})
	if errors.Is(err, logfile.ErrOwned) {
		return at, err
	}
	return at, i.notCovered(i.LogPath(), err)
}

// LogRotated covers secrets in the part that was just cut off. redactLoop may
// not have seen the last lines before they were copied there. It may only be
// called in logfile.Alone, as TrimThen does.
func (i *Instance) LogRotated() error {
	path := i.LogPath() + ".1"
	_, err := redactLog(path, 0)
	return i.notCovered(path, err)
}

func (i *Instance) notCovered(path string, err error) error {
	if err != nil {
		i.logf("a proxy password may be in %s, it cannot be covered: %v", path, err)
	}
	return err
}

// redactLoop covers secrets in the log while the daemon runs, if it has any
// and does not cover them itself. forget does the rest after its end, and
// launch what an ended layer left.
func (i *Instance) redactLoop(ctx context.Context) {
	i.mu.Lock()
	auth := i.proxyAuth
	i.mu.Unlock()
	var at int64
	var err error
	for auth && err == nil {
		at, err = i.redactLogFrom(at)
		select {
		case <-ctx.Done():
			return
		case <-time.After(redactEvery):
		}
	}
}
