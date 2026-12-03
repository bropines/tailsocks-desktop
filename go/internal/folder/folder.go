// Package folder knows where TailSocks keeps its data.
package folder

import (
	"os"
	"path/filepath"
)

// Default is the user's own data folder.
func Default() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "TailSocks"), nil
}
