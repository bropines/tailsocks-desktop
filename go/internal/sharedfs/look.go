package sharedfs

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// longPath is how a real path begins on Windows.
const longPath = `\\?\`

// shown is for comparing two paths that people see.
func shown(path string) string {
	path = strings.TrimPrefix(path, longPath)
	if filepath.Separator == '\\' {
		path = strings.ToLower(path)
	}
	return path
}

// Look is what is true of a folder now.
type Look struct {
	// Real is where it is, if it is reached through a link. Otherwise it is
	// empty.
	Real string
	// Ours: it is the data folder of TailSocks, or in it.
	Ours bool
	// Data: the data folder is in it, which is never shared.
	Data bool
	// Home: it is the user's home folder, or that is in it.
	Home bool
	// System: it is a folder of the system, is in one, or has one in it.
	System bool
}

// Look checks a folder that shall be shared. Its error is about the folder: it
// is not there, is none, or cannot be read. If the folder is on something that
// does not answer, such as a lost network drive, this can wait for ever.
func (k *Keep) Look(path string) (l Look, err error) {
	f, err := open(context.Background(), path, os.O_RDONLY)
	if err != nil {
		return l, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return l, err
	}
	if !fi.IsDir() {
		return l, errors.New("it is not a folder")
	}
	if _, err := f.Readdirnames(1); err != nil && !errors.Is(err, io.EOF) {
		return l, err
	}
	switch err := k.check(f); {
	case errors.Is(err, errKept):
		l.Ours = true
		return l, nil
	case err != nil:
		return l, err
	}
	if l.Data, err = k.holds(fi); err != nil {
		return l, err
	}
	real, realErr := realName(path)
	if realErr == nil && shown(real) != shown(filepath.Clean(path)) {
		l.Real = strings.TrimPrefix(real, longPath)
	}
	// What cannot be found out is not there, such as a folder of another
	// system in these lists. Each of them is only a warning.
	home, err := os.UserHomeDir()
	if err == nil {
		l.Home = holds(fi, home)
	}
	for _, dir := range systemFolders() {
		system, err := os.Stat(dir)
		if err != nil {
			continue
		}
		l.System = l.System || holds(fi, dir) || holds(system, path)
	}
	return l, nil
}

// holds says whether a path is this folder or in it.
func holds(folder os.FileInfo, path string) bool {
	fi, err := os.Stat(path)
	if err != nil {
		return false
	}
	if os.SameFile(fi, folder) {
		return true
	}
	real, err := realName(path)
	if err != nil {
		return false
	}
	in, err := above(real, func(fi os.FileInfo) bool { return os.SameFile(fi, folder) })
	return in && err == nil
}

// Gone says whether an error of Look means that the folder is not there. It
// can come back, such as one on a USB stick.
func Gone(err error) bool { return errors.Is(err, fs.ErrNotExist) }
