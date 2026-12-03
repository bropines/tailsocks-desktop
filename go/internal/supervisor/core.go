package supervisor

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
)

// Which tailscaled a daemon runs.
//
// Daemons outlive the layer, so after an update that changes tailscaled the
// accounts would go on with the old one, without its fixes, until somebody
// restarts them. On Android an update replaces the process. So a new layer
// starts a daemon again, once, if it runs another tailscaled program than the
// layer's own.
//
// The same program is the same content: the SHA-256 of the file, written to
// process.json when the daemon is started. A copy somewhere else or the same
// build installed again is the same; another file at the same path is not.
// Reading the file (about 24 MB) takes some tens of milliseconds. It is read
// when the first account needs it, and again only if the file's identity,
// size or time have changed, which each start looks at. It is never read
// with an instance's lock or the server's.
//
// The record is of what was really started: the file is looked at before and
// after the start, and if it is not the same file both times, nobody knows
// which one the system took, and the record says nothing. A record that says
// nothing (also one of an older layer) counts as another program, so the next
// layer starts that daemon again, once. A file whose content changes without
// its size and time is not noticed.
//
// If this layer cannot read its own tailscaled, it does not guess: a daemon
// that runs stays, and its account says that fixes may be missing.
//
// It cannot go round in circles. The check is made only when a layer finds a
// daemon that it did not start: at its own start, and never for an account
// that is stopped. The daemon that it starts instead has the layer's own
// program in its record. Only the layer that holds the folder's lock does
// this, so two layers never undo each other at the same time. A layer from
// before this check leaves a newer daemon alone. An older layer that has the
// check starts the daemon again with its own, older tailscaled, once: whoever
// starts a layer gets that layer's tailscaled, and nothing starts layers by
// turns.
//
// What it costs the user is in restartedForCore.

// restartedForCore is the account's reason while it is started again. The
// login of an account that was logging in must be begun again, and a file
// that was arriving must be sent again. Sends had ended with the old layer.
const restartedForCore = "tailscaled is started again once, because TailSocks has another tailscaled program now; connections break for a moment"

// coreSeen is the program's content, and the file that had it.
type coreSeen struct {
	sum string
	fi  fs.FileInfo
}

func sameFile(a, b fs.FileInfo) bool {
	return os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}

// core is the content of the tailscaled that a start would run now. Never
// call it with an instance's lock: it may read the whole file.
func (c *Config) core() (string, error) {
	c.coreMu.Lock()
	defer c.coreMu.Unlock()
	now, err := os.Stat(c.Tailscaled)
	if err != nil {
		return "", err
	}
	if c.coreSeen != nil && sameFile(c.coreSeen.fi, now) {
		return c.coreSeen.sum, nil
	}
	c.coreSeen = nil
	f, err := os.Open(c.Tailscaled)
	if err != nil {
		return "", err
	}
	defer f.Close()
	read, err := f.Stat()
	if err != nil {
		return "", err
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	after, err := os.Stat(c.Tailscaled) // the path again: it may lead to another file now
	if err != nil {
		return "", err
	}
	if !sameFile(read, after) {
		return "", errors.New("the tailscaled program was changed while it was read")
	}
	c.coreSeen = &coreSeen{hex.EncodeToString(h.Sum(nil)), read}
	return c.coreSeen.sum, nil
}

// startedCore is for the record of a daemon that was just started: before is
// what core gave right before the start. It returns "" with the reason if it
// is not certain which program runs.
func (c *Config) startedCore(before string, err error) (core, note string) {
	if err == nil {
		var now string
		if now, err = c.core(); err == nil && now != before {
			err = errors.New("the tailscaled program was replaced while this one started")
		}
	}
	if err != nil {
		return "", coreUnknown(err)
	}
	return before, ""
}

// otherCore says whether a daemon with this record must be started again. If
// that cannot be known, it must not, and note says why.
func (c *Config) otherCore(recorded string) (other bool, note string) {
	own, err := c.core()
	if err != nil {
		return false, coreUnknown(err)
	}
	return recorded != own, ""
}

func coreUnknown(err error) string {
	return fmt.Sprintf("it is not known whether this account runs the tailscaled of this TailSocks, so fixes of an update may be missing. "+
		"Stop and start the account to be sure. The reason: %v", err)
}

// short is enough of a program's content for a log.
func short(core string) string {
	return core[:min(len(core), 12)]
}
