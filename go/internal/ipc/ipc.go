// Package ipc is the local channel between tailsocksd and its clients: a Unix
// socket in a 0700 folder, or a named pipe of the current Windows user. There
// is no TCP. Other processes of the same user are trusted; other users are not.
package ipc

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

// maxUnixPath is macOS's limit of 104 bytes with the final NUL; Linux has 108.
const maxUnixPath = 103

func checkUnixPath(path string) error {
	if len(path) > maxUnixPath {
		return fmt.Errorf("the socket path is %d bytes long, at most %d are possible: %s", len(path), maxUnixPath, path)
	}
	return nil
}

// shortID makes names of fixed length from a folder's path.
func shortID(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:6])
}
