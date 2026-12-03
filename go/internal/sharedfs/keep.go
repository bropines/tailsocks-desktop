// Package sharedfs is what Taildrive serves of a shared folder: everything
// that the user may open, except the data folder of TailSocks, whose files
// have the keys, the passwords and the tokens. Others can change a shared
// folder if their network allows it. That never includes the data folder
// either, nor any folder that it is in.
//
// The path of a request proves nothing. Links in a shared folder work, and may
// lead anywhere. The same folder has more than one name: on macOS
// /System/Volumes/Data/Users is /Users, names ignore case, Windows has short
// ones, and /proc and /dev/fd have files that are already open. And whoever
// may write can rename a link between a check and what comes after it. So:
//
//   - A file is opened first. Then the system says where that open file is,
//     and this is compared with the data folder: no name, but the IDs that the
//     system has for each folder above the file. Only then is anything read,
//     written or emptied. If the system cannot say it, the file is refused.
//   - What is created or deleted is in a folder that was opened and checked in
//     the same way (os.Root), and nobody can put another one in its place.
//   - A hard link has no folder of its own. A file with more than one name is
//     compared with every file in the data folder.
//   - On Linux nothing in /proc is opened. It has the memory and the
//     environment of this user's processes, and the one of tailscaled can have
//     the password of a proxy.
//   - The data folder is the one that its path led to first. The links on the
//     way to it cannot be changed, and nor can a folder that has one inside.
//     See kept.go.
//   - Only files and folders are opened, and nothing waits for a pipe. See
//     open.go.
//   - Nothing begins after the end of the server that asks for it, see dir.go.
//
// What this cannot know: copies and backups of the data folder that are
// somewhere else, and a folder in it that an administrator has mounted at
// another place.
package sharedfs

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

// Keep are the folders of which nothing is served or changed.
type Keep struct {
	// Logf says what was refused, but not each time. It may be nil.
	Logf func(format string, a ...any)

	paths []string // as they were given, see links

	keptMu sync.Mutex
	kept   []kept // in the same order

	mu    sync.Mutex
	found int                  // how often a kept folder was found
	seen  map[string]time.Time // see outside
	told  time.Time
}

const (
	seenFor  = 2 * time.Second
	seenMost = 256

	tellEvery = time.Minute
)

var (
	errKept     = fmt.Errorf("it belongs to TailSocks: %w", fs.ErrNotExist)
	errNotKnown = errors.New("it is not known where the file is")
	errProcess  = fmt.Errorf("it belongs to a running process: %w", fs.ErrPermission)
	errMoved    = errors.New("this folder was moved or replaced, so TailSocks must be started again")
)

// NewKeep keeps root, which must always be there, and the others as soon as
// they are. It looks for all of them now, and Check says if that failed.
func NewKeep(root string, others ...string) *Keep {
	k := &Keep{paths: append([]string{root}, others...), seen: map[string]time.Time{}}
	for _, path := range k.paths {
		k.kept = append(k.kept, kept{path: path})
	}
	k.folders()
	return k
}

// Check says why nothing can be compared, so everything would be refused.
func (k *Keep) Check() error {
	_, err := k.folders()
	if err == nil {
		_, err = k.links()
	}
	if err != nil {
		return fmt.Errorf("the data folder of TailSocks cannot be told from others: %w", err)
	}
	return nil
}

// tell logs a refusal. Others can cause any number of them.
func (k *Keep) tell(path string, err error) {
	refused := func(why error) bool { return errors.Is(err, why) }
	if k.Logf == nil || !slices.ContainsFunc([]error{errKept, errNotKnown, errProcess, errMoved, errKind}, refused) {
		return
	}
	k.mu.Lock()
	now := time.Now()
	last := k.told
	if now.Sub(last) >= tellEvery {
		k.told = now
	}
	k.mu.Unlock()
	if now.Sub(last) >= tellEvery {
		k.Logf("Taildrive: a device asked for %q, which is never shared: %v. Others in the next minute are not logged", path, err)
	}
}

// above calls f for the folders that a real path is in, the nearest first,
// until it returns true.
func above(real string, f func(fi os.FileInfo) bool) (bool, error) {
	if !filepath.IsAbs(real) { // such as "socket:[1]"
		return false, errNotKnown
	}
	for dir := filepath.Dir(real); ; dir = filepath.Dir(dir) {
		fi, err := os.Stat(dir)
		switch {
		case err == nil:
			if f(fi) {
				return true, nil
			}
		case !errors.Is(err, fs.ErrPermission):
			return false, fmt.Errorf("%w: %w", errNotKnown, err)
		}
		// One that may not be looked at is not ours: those can be.
		if dir == filepath.Dir(dir) {
			return false, nil
		}
	}
}

// outside is nil if a real path, which may be a folder, is in no kept one.
//
// What is in a folder is usually asked for together, so a folder that was
// outside stays so for a moment. There is no link in its real path, and only
// somebody who moves the data folder there could change that. Nothing here
// does.
func (k *Keep) outside(real string, fi os.FileInfo) error {
	k.mu.Lock()
	found := k.found
	k.mu.Unlock()
	kept, err := k.folders()
	if err != nil {
		return err
	}
	if fi.IsDir() && same(fi, kept) {
		return errKept
	}
	dir, now := filepath.Dir(real), time.Now()
	k.mu.Lock()
	seen := k.seen[dir]
	k.mu.Unlock()
	if now.Before(seen.Add(seenFor)) {
		return nil
	}
	in, err := above(real, func(fi os.FileInfo) bool { return same(fi, kept) })
	if err != nil {
		return err
	}
	if in {
		return errKept
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.found != found {
		return nil // this compared it with fewer folders
	}
	if len(k.seen) >= seenMost {
		clear(k.seen)
	}
	k.seen[dir] = now
	return nil
}

// check is nil if an open file or folder is nothing that is kept.
func (k *Keep) check(f *os.File) error {
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	if err := notSpecial(f); err != nil {
		return err
	}
	real, err := realOf(f)
	if err != nil {
		if k.elsewhere(f) {
			return nil
		}
		return fmt.Errorf("%w: %w", errNotKnown, err)
	}
	if err := k.outside(real, fi); err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return nil
	}
	names, err := namesOf(f, fi)
	if err != nil {
		return err
	}
	if names > 1 {
		return k.notLinked(fi)
	}
	return nil
}

// notLinked is nil if a file has no name in a kept folder.
func (k *Keep) notLinked(fi os.FileInfo) error {
	all, err := k.folders()
	if err != nil {
		return err
	}
	for _, f := range all {
		err := filepath.WalkDir(f.real, func(at string, d fs.DirEntry, err error) error {
			if err == nil && d.Type().IsRegular() {
				var other os.FileInfo
				if other, err = d.Info(); err == nil && os.SameFile(fi, other) {
					return errKept
				}
			}
			if errors.Is(err, fs.ErrNotExist) && at != f.real {
				return nil // it has just gone
			}
			return err
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// checkName is check for what must not be opened, only to say that it is
// there. fi is of what the path leads to.
func (k *Keep) checkName(path string, fi os.FileInfo) error {
	real, err := realName(path)
	if err != nil {
		if k.elsewhereAt(path) {
			return nil
		}
		return fmt.Errorf("%w: %w", errNotKnown, err)
	}
	return k.outside(real, fi)
}

// holds says whether a folder is a kept one, or whether one is in it.
func (k *Keep) holds(folder os.FileInfo) (bool, error) {
	kept, err := k.folders()
	if err != nil || same(folder, kept) {
		return err == nil, err
	}
	return anyIn(folder, kept)
}

// parent opens the folder of a path, in which something is created, renamed or
// deleted.
func (k *Keep) parent(path string) (*os.Root, error) {
	r, err := openRoot(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	f, err := r.Open(".")
	if err == nil {
		err = errors.Join(k.check(f), f.Close())
	}
	if err != nil {
		r.Close()
		return nil, err
	}
	return r, nil
}

// free is nil if what is called name in r may be replaced, moved or deleted.
// It may be nothing. A link is not what it leads to, but the links on the way
// to a kept folder must stay.
func (k *Keep) free(r *os.Root, name string) error {
	fi, err := r.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil || !fi.IsDir() && !mayBeLink(fi) {
		return err
	}
	held := false
	if fi.IsDir() {
		held, err = k.holds(fi)
	}
	if err == nil && !held {
		held, err = k.holdsLink(fi)
	}
	if err == nil && held {
		err = errKept
	}
	return err
}
