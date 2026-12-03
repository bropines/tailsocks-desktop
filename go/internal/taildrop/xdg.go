package taildrop

import (
	"path/filepath"
	"strings"
)

// xdgDownloads reads the downloads folder from xdg-user-dirs' file, which is
// made of lines such as XDG_DOWNLOAD_DIR="$HOME/Downloads". Here and not in
// system_linux.go, so that its test runs everywhere.
func xdgDownloads(dirs, home string) string {
	for line := range strings.Lines(dirs) {
		value, ok := strings.CutPrefix(strings.TrimSpace(line), "XDG_DOWNLOAD_DIR=")
		if !ok {
			continue
		}
		value = strings.Trim(value, `"`)
		if rest, ok := strings.CutPrefix(value, "$HOME/"); ok {
			value = filepath.Join(home, rest)
		}
		// The home folder itself means that there is none.
		if filepath.IsAbs(value) && filepath.Clean(value) != filepath.Clean(home) {
			return filepath.Clean(value)
		}
	}
	return filepath.Join(home, "Downloads")
}
