//go:build !windows

package ipc

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"syscall"
)

// Dir returns the private folder for the sockets of the installation whose
// data is in root. It is short, because socket paths are limited.
func Dir(root string) (string, error) {
	base := os.Getenv("XDG_RUNTIME_DIR")
	if base == "" {
		base = os.TempDir()
	}
	dir := filepath.Join(base, "tailsocks-"+shortID(root))
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return "", err
	}
	// The folder may be in a shared /tmp, so make sure that it is ours.
	fi, err := os.Lstat(dir)
	if err != nil {
		return "", err
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || !fi.IsDir() || int(st.Uid) != os.Getuid() || fi.Mode().Perm() != 0o700 {
		return "", fmt.Errorf("%s is not a private folder of this user (mode %v)", dir, fi.Mode())
	}
	return dir, nil
}

// Path returns the address called name, such as "layer" or an account's ID.
func Path(root, name string) (string, error) {
	dir, err := Dir(root)
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, name+".sock")
	return path, checkUnixPath(path)
}

// Listen listens on path. The caller must already hold the installation's
// lock: a socket that a dead process left is replaced.
func Listen(path string) (net.Listener, error) {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	ln, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		ln.Close()
		return nil, err
	}
	return ln, nil
}

func Dial(ctx context.Context, path string) (net.Conn, error) {
	var d net.Dialer
	return d.DialContext(ctx, "unix", path)
}
