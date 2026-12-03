package proc

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

// These are only used on Linux. They are built for all systems, so that their
// tests also run there.

// readBootID never returns "" without an error: that would be no boot ID.
func readBootID(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("the system's boot ID is not known: %w", err)
	}
	id := strings.TrimSpace(string(b))
	if id == "" {
		return "", errors.New("the system's boot ID is not known: " + path + " is empty")
	}
	return id, nil
}

// readArguments reads a cmdline file. It is empty for a thread of the kernel,
// but for a moment also for any process that is ending. So that says nothing.
func readArguments(path string) ([]string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(b) == 0 {
		return nil, errors.New(path + " is empty")
	}
	return strings.Split(strings.TrimSuffix(string(b), "\x00"), "\x00"), nil
}
