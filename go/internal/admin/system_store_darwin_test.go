package admin

import (
	"errors"
	"strings"
	"testing"
)

func TestSecurityUsesStdin(t *testing.T) {
	const secret = "made-up-secret"
	var input string
	s := systemStore{run: func(in, name string, args ...string) (string, error) {
		if name != "/usr/bin/security" || strings.Join(args, " ") != "-i -q" {
			t.Fatal("unexpected command")
		}
		for _, arg := range args {
			if strings.Contains(arg, secret) || strings.Contains(arg, encodeStoreSecret(secret)) {
				t.Fatal("secret in arguments")
			}
		}
		if in == "login-keychain\n" {
			return `"/tmp/login keychain"`, nil
		}
		input = in
		return "", nil
	}}
	if err := s.Set("p1", secret); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(input, encodeStoreSecret(secret)) || !strings.Contains(input, `"/tmp/login keychain"`) {
		t.Fatal("missing input or login keychain")
	}
	for _, bad := range []string{"quote\"", "line\n", "line\r"} {
		if err := s.Set("p1", bad); err == nil {
			t.Fatal("unsafe input accepted")
		}
	}
	s.run = func(string, string, ...string) (string, error) { return secret, errors.New(secret) }
	if err := s.Set("p1", secret); err == nil || strings.Contains(err.Error(), secret) {
		t.Fatal("secret leaked in error")
	}
}

func TestSecurityReadAndDelete(t *testing.T) {
	s := systemStore{run: func(input, name string, args ...string) (string, error) {
		if name != "/usr/bin/security" || strings.Join(args, " ") != "-i -q" {
			t.Fatal("incorrect invocation")
		}
		if input == "login-keychain\n" {
			return `"/tmp/login"`, nil
		}
		if !strings.Contains(input, `-a "p1" -s `+storeService) || !strings.Contains(input, `"/tmp/login"`) {
			t.Fatal("wrong account or keychain")
		}
		switch {
		case strings.HasPrefix(input, "find-generic-password "):
			return encodeStoreSecret("made-up") + "\n", nil
		case strings.HasPrefix(input, "delete-generic-password "):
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
}

func TestSecurityMissingAndRefused(t *testing.T) {
	for _, tc := range []struct {
		err     error
		missing bool
	}{
		{storeExit{code: 44}, true}, {storeExit{code: 1}, false}, {errors.New("locked"), false},
	} {
		s := systemStore{run: func(input, _ string, _ ...string) (string, error) {
			if input == "login-keychain\n" {
				return `"/tmp/login"`, nil
			}
			return "", tc.err
		}}
		_, err := s.Get("p1")
		if errors.Is(err, ErrNotFound) != tc.missing || err == nil {
			t.Fatal("incorrect lookup result")
		}
		err = s.Delete("p1")
		if (err == nil) != tc.missing {
			t.Fatal("incorrect delete result")
		}
	}
}
