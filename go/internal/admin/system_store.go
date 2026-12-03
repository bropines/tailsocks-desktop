package admin

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// ErrNotFound means the store confirmed that no entry exists.
var ErrNotFound = errors.New("password store entry not found")

// storeExit is a tool that ended with a code. silent: it wrote nothing to
// stdout and stderr. stderr is cut and cleaned, and never holds the secret.
type storeExit struct {
	code   int
	silent bool
	stderr string
}

func (e storeExit) Error() string { return "password store command failed" }

// cleanStderr keeps a short printable line of a tool's complaint.
func cleanStderr(b []byte) string {
	s := strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f {
			return ' '
		}
		return r
	}, string(b))
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 200 {
		s = string(r[:200]) + "..."
	}
	return s
}

const storeService = "io.github.bropines.tailsocks-desktop"

// passwordStore is independent of the volatile session cache. Its errors must
// never contain command input or output, which can include a secret.
type passwordStore interface {
	Get(profile string) (string, error)
	Set(profile, secret string) error
	Delete(profile string) error
}

type commandRunner func(input string, name string, args ...string) (string, error)

func runStoreCommand(input string, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Stdin = strings.NewReader(input)
	out, err := cmd.Output()
	var exited *exec.ExitError
	if errors.As(err, &exited) {
		return "", storeExit{code: exited.ExitCode(), silent: len(exited.Stderr) == 0 && len(out) == 0, stderr: cleanStderr(exited.Stderr)}
	}
	return string(out), err
}

func storeError(operation string, err error) error {
	if errors.Is(err, exec.ErrNotFound) {
		return fmt.Errorf("password store %s: system tool is not installed", operation)
	}
	return fmt.Errorf("password store %s failed: entry missing, store locked, or access refused", operation)
}

// Encoding permits binary and whitespace in command output, and makes a
// missing entry distinct from an empty value.
func encodeStoreSecret(secret string) string {
	return base64.StdEncoding.EncodeToString([]byte(secret))
}
func decodeStoreSecret(encoded string) (string, error) {
	b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil {
		return "", errors.New("password store contains an invalid entry")
	}
	return string(b), nil
}

// Windows credential blobs contain UTF-8 bytes, not UTF-16 text.
func credentialBlob(secret string) ([]byte, error) {
	if len(secret) > 2560 {
		return nil, errors.New("password store entry is too long")
	}
	return []byte(secret), nil
}

func checkStoreValue(secret string) error {
	if secret == "" {
		return errors.New("password store entry cannot be empty")
	}
	return nil
}
