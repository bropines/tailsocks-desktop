package account

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// ReadSecret reads a secret from its own file in an account's folder. It is ""
// if there is none.
func ReadSecret(dir, name string) (string, error) {
	b, err := os.ReadFile(filepath.Join(dir, name))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	return string(b), err
}

// WriteSecret stores a secret in a file that only the user can read. An empty
// value deletes it.
func WriteSecret(dir, name, value string) error {
	path := filepath.Join(dir, name)
	if value == "" {
		if err := os.Remove(path); !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return WriteFile(path, []byte(value))
}
