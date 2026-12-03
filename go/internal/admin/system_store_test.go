package admin

import (
	"errors"
	"strings"
	"testing"
)

type fakePasswordStore struct {
	values  map[string]string
	refused bool
}

func (f *fakePasswordStore) Get(id string) (string, error) {
	if f.refused {
		return "", errors.New("store refused")
	}
	value, ok := f.values[id]
	if !ok {
		return "", ErrNotFound
	}
	return value, nil
}
func (f *fakePasswordStore) Set(id, value string) error {
	if f.refused {
		return errors.New("store refused")
	}
	if f.values == nil {
		f.values = make(map[string]string)
	}
	f.values[id] = value
	return nil
}
func (f *fakePasswordStore) Delete(id string) error {
	if f.refused {
		return errors.New("store refused")
	}
	delete(f.values, id)
	return nil
}

func TestPasswordStoreEncoding(t *testing.T) {
	for _, value := range []string{"test-only", "a b\n\"c", "пример"} {
		got, err := decodeStoreSecret(encodeStoreSecret(value))
		if err != nil || got != value {
			t.Fatal("encoding failed")
		}
	}
	if _, err := decodeStoreSecret("not base64!"); err == nil {
		t.Fatal("invalid entry accepted")
	}
}
func TestPasswordStoreFake(t *testing.T) {
	f := &fakePasswordStore{}
	if err := f.Set("p1", "made-up"); err != nil {
		t.Fatal(err)
	}
	if got, err := f.Get("p1"); err != nil || got != "made-up" {
		t.Fatal("failed to retrieve entry")
	}
	if err := f.Delete("p1"); err != nil {
		t.Fatal(err)
	}
	if got, err := f.Get("p1"); got != "" || !errors.Is(err, ErrNotFound) {
		t.Fatal("entry was not deleted")
	}
	if err := f.Delete("p1"); err != nil {
		t.Fatal("missing delete failed")
	}
	f.refused = true
	if _, err := f.Get("p1"); err == nil || !strings.Contains(err.Error(), "refused") {
		t.Fatal("refusal was hidden")
	}
}

func TestCredentialBlob(t *testing.T) {
	const value = "пароль test"
	blob, err := credentialBlob(value)
	if err != nil || string(blob) != value {
		t.Fatal("credential blob does not preserve UTF-8")
	}
	if _, err := credentialBlob(strings.Repeat("a", 2561)); err == nil {
		t.Fatal("oversized blob accepted")
	}
}

func TestStoreValue(t *testing.T) {
	if checkStoreValue("") == nil {
		t.Fatal("empty entry accepted")
	}
	if checkStoreValue("made-up") != nil {
		t.Fatal("valid entry rejected")
	}
}
