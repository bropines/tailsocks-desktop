package admin

import (
	"errors"
	"os/exec"
	"strings"
	"testing"
)

func TestSecretToolUsesStdin(t *testing.T) {
	const secret = "made-up-secret"
	s := linuxStore{run: func(input, name string, args ...string) (string, error) {
		if name != "secret-tool" || args[0] != "store" || input != encodeStoreSecret(secret) {
			t.Fatal("incorrect invocation")
		}
		if strings.Contains(strings.Join(args, " "), secret) || strings.Contains(strings.Join(args, " "), input) {
			t.Fatal("secret in arguments")
		}
		return "", nil
	}}
	if err := s.Set("p1", secret); err != nil {
		t.Fatal(err)
	}
	s.run = func(string, string, ...string) (string, error) { return secret, errors.New(secret) }
	if _, err := s.Get("p1"); err == nil || strings.Contains(err.Error(), secret) {
		t.Fatal("secret leaked in error")
	}
}

func TestSecretToolReadAndDelete(t *testing.T) {
	s := linuxStore{run: func(input, name string, args ...string) (string, error) {
		if input != "" || name != "secret-tool" || len(args) != 5 || args[1] != "service" || args[2] != storeService || args[3] != "account" || args[4] != "p1" {
			t.Fatal("incorrect invocation")
		}
		switch args[0] {
		case "lookup":
			return encodeStoreSecret("made-up"), nil
		case "clear":
			return "", nil
		default:
			t.Fatal("unexpected operation")
		}
		return "", nil
	}}
	if value, err := s.Get("p1"); err != nil || value != "made-up" {
		t.Fatal("lookup failed")
	}
	if err := s.Delete("p1"); err != nil {
		t.Fatal(err)
	}
	s.run = func(string, string, ...string) (string, error) { return "", errors.New("locked") }
	if err := s.Delete("p1"); err == nil {
		t.Fatal("refusal was hidden")
	}
}

func TestSecretToolMissingAndRefused(t *testing.T) {
	const secret = "made-up-secret"
	run := func(err error) linuxStore {
		return linuxStore{run: func(string, string, ...string) (string, error) { return "", err }}
	}
	// Exit 1 with nothing written: no such entry.
	s := run(storeExit{code: 1, silent: true})
	if _, err := s.Get("p1"); !errors.Is(err, ErrNotFound) {
		t.Fatal("missing entry not reported")
	}
	if err := s.Delete("p1"); err != nil {
		t.Fatal("deleting a missing entry failed")
	}
	// Exit 1 with a complaint, or another code: a refusal with its reason.
	for _, e := range []error{storeExit{code: 1, stderr: "Cannot autolaunch D-Bus"}, storeExit{code: 2, silent: true, stderr: "locked " + secret}} {
		s = run(e)
		if _, err := s.Get("p1"); err == nil || errors.Is(err, ErrNotFound) {
			t.Fatal("refusal treated as missing")
		}
		if err := s.Delete("p1"); err == nil {
			t.Fatal("refusal hidden on delete")
		}
		if err := s.Set("p1", secret); err == nil || strings.Contains(err.Error(), secret) {
			t.Fatal("refusal hidden or secret in error")
		}
	}
	s = run(storeExit{code: 1, stderr: "Cannot autolaunch D-Bus"})
	if _, err := s.Get("p1"); err == nil || !strings.Contains(err.Error(), "D-Bus") {
		t.Fatal("reason missing")
	}
	s = run(&exec.Error{Name: "secret-tool", Err: exec.ErrNotFound})
	if _, err := s.Get("p1"); err == nil || !strings.Contains(err.Error(), "libsecret-tools") {
		t.Fatal("missing tool not explained")
	}
}
