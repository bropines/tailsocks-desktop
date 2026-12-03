//go:build !windows

package main

import "errors"

// run always fails: macOS and Linux mount the proxy with their own WebDAV
// clients, see crates/tailsocks-app/src/disk.
func run(func(string)) error {
	return errors.New("tailsocks-mount is only for Windows")
}
