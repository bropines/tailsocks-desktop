package admin

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

type linuxStore struct{ run commandRunner }

// secretToolError is a visible reason. A missing tool says what to install; a
// refusal carries the tool's own words, without the secret.
func secretToolError(operation string, err error, secrets ...string) error {
	var status storeExit
	if errors.As(err, &status) && status.stderr != "" {
		text := status.stderr
		for _, secret := range secrets {
			if secret != "" {
				text = strings.ReplaceAll(text, secret, "***")
			}
		}
		return fmt.Errorf("password store %s failed: %s", operation, text)
	}
	if errors.Is(err, exec.ErrNotFound) {
		return fmt.Errorf("password store %s: secret-tool is not installed (install libsecret-tools)", operation)
	}
	return storeError(operation, err)
}

// toolNoEntry: secret-tool lookup and clear end with 1 and write nothing when no
// entry matches. Any other failure is a refusal.
func toolNoEntry(err error) bool {
	var status storeExit
	return errors.As(err, &status) && status.code == 1 && status.silent
}

func (s linuxStore) Get(profile string) (string, error) {
	out, err := s.run("", "secret-tool", "lookup", "service", storeService, "account", profile)
	if err != nil {
		if toolNoEntry(err) {
			return "", ErrNotFound
		}
		return "", secretToolError("read", err)
	}
	if strings.TrimSpace(out) == "" {
		return "", ErrNotFound
	}
	return decodeStoreSecret(out)
}
func (s linuxStore) Set(profile, secret string) error {
	if err := checkStoreValue(secret); err != nil {
		return err
	}
	encoded := encodeStoreSecret(secret)
	_, err := s.run(encoded, "secret-tool", "store", "--label=TailSocks Desktop", "service", storeService, "account", profile)
	if err != nil {
		return secretToolError("write", err, secret, encoded)
	}
	return nil
}
func (s linuxStore) Delete(profile string) error {
	_, err := s.run("", "secret-tool", "clear", "service", storeService, "account", profile)
	if err != nil {
		if toolNoEntry(err) {
			return nil
		}
		return secretToolError("delete", err)
	}
	return nil
}
