//go:build !windows

package tunmac

import (
	"fmt"
	"io/fs"
	"path/filepath"
)

// Owner is what the service needs to know about a file or folder.
type Owner struct {
	UID  uint32
	Mode fs.FileMode // with the type, as os.Lstat gives it
}

// checkChain returns an error unless only root can replace the program at
// path: the file, its folder and every folder above it up to "/" must belong
// to root and be writable by nobody else. path must be absolute and have no
// symbolic links left in it (the caller resolves them first), so that what is
// checked is what is run.
//
// On macOS this rules out /Applications, which every member of the group
// "admin" can change without a password, and a user's own folders.
//
// Not checked: access lists beyond the mode bits. Only the owner can set them,
// and the owner is root.
func checkChain(path string, lstat func(string) (Owner, error)) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return fmt.Errorf("%s is not a full, plain path", path)
	}
	for p, first := path, true; ; p, first = filepath.Dir(p), false {
		o, err := lstat(p)
		if err != nil {
			return err
		}
		kind := o.Mode.Type()
		switch {
		case kind&fs.ModeSymlink != 0:
			return fmt.Errorf("%s is a symbolic link", p)
		case first && kind != 0:
			return fmt.Errorf("%s is not a file", p)
		case !first && kind != fs.ModeDir:
			return fmt.Errorf("%s is not a folder", p)
		case o.UID != 0:
			return fmt.Errorf("%s belongs to user %d, not to root", p, o.UID)
		case o.Mode.Perm()&0o022 != 0:
			return fmt.Errorf("%s can be changed by others than root (mode %04o)", p, o.Mode.Perm())
		}
		if p == "/" || p == filepath.Dir(p) {
			return nil
		}
	}
}
