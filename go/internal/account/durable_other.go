//go:build !windows

package account

import (
	"errors"
	"os"
)

// Here the folder is what has to be synced, see syncDir.
func renameDurable(from, to string) error { return os.Rename(from, to) }
func removeDurable(path string) error     { return os.Remove(path) }

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	return errors.Join(d.Sync(), d.Close())
}
