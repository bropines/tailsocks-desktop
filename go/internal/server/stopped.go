package server

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// ErrStopped means that the user ended TailSocks after this layer was started,
// while it waited for the folder. A user's stop is final: the layer ends
// without starting anything.
var ErrStopped = errors.New("TailSocks was stopped by the user while this layer was starting")

const stoppedName = "stopped"

func stoppedPath(root string) string { return filepath.Join(root, stoppedName) }

// recordStop writes when the user ended the layer. It comes before the lock is
// released, so a layer that waited for the lock always sees it. A later start
// is newer than the mark and so needs no removal of it.
func recordStop(root string, at time.Time) error {
	path := stoppedPath(root)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(strconv.FormatInt(at.UnixNano(), 10)+"\n"), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// stoppedSince says whether the user ended a layer after since. A missing or
// unreadable mark is "no": it only tells of a stop that was recorded.
func stoppedSince(root string, since time.Time) (bool, error) {
	b, err := os.ReadFile(stoppedPath(root))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	n, err := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
	if err != nil {
		return false, fmt.Errorf("%s: %w", stoppedPath(root), err)
	}
	return n > since.UnixNano(), nil
}
