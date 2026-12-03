package admin

import (
	"errors"
	"strings"
)

type systemStore struct{ run commandRunner }

func newSystemStore() passwordStore { return systemStore{run: runStoreCommand} }

// security's interactive parser supports backslash escapes inside quotes.
func securityQuote(value string) (string, error) {
	if strings.ContainsAny(value, "\"\r\n\x00") {
		return "", errors.New("password store cannot accept a quote, newline, or NUL")
	}
	return `"` + strings.ReplaceAll(value, `\`, `\\`) + `"`, nil
}
func (s systemStore) command(operation, profile, secret string) (string, error) {
	account, err := securityQuote(profile)
	if err != nil {
		return "", err
	}
	raw, err := s.run("login-keychain\n", "/usr/bin/security", "-i", "-q")
	if err != nil {
		return "", storeError("login keychain", err)
	}
	path := strings.TrimSpace(raw)
	path = strings.Trim(path, `"`)
	keychain, err := securityQuote(path)
	if err != nil || path == "" {
		return "", errors.New("password store: login keychain is unavailable")
	}
	command := operation + " -a " + account + " -s " + storeService
	if operation == "add-generic-password" {
		if _, err := securityQuote(secret); err != nil {
			return "", err
		}
		command += " -U -w " + encodeStoreSecret(secret)
	} else if operation == "find-generic-password" {
		command += " -w"
	}
	command += " " + keychain + "\n"
	out, err := s.run(command, "/usr/bin/security", "-i", "-q")
	if err != nil {
		var status storeExit
		if operation != "add-generic-password" && errors.As(err, &status) && status.code == 44 {
			return "", ErrNotFound
		}
		return "", storeError(operation, err)
	}
	return out, nil
}
func (s systemStore) Get(profile string) (string, error) {
	out, err := s.command("find-generic-password", profile, "")
	if err != nil {
		return "", err
	}
	return decodeStoreSecret(out)
}
func (s systemStore) Set(profile, secret string) error {
	if err := checkStoreValue(secret); err != nil {
		return err
	}
	_, err := s.command("add-generic-password", profile, secret)
	return err
}
func (s systemStore) Delete(profile string) error {
	_, err := s.command("delete-generic-password", profile, "")
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}
