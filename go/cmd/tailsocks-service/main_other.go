//go:build !linux && !windows && !darwin

package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "the TUN service exists only for Linux, Windows and macOS so far")
	os.Exit(1)
}
