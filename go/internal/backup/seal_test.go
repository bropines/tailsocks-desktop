package backup

import (
	"bytes"
	"encoding/binary"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// code is that of the error, or "".
func code(err error) string {
	var e *protocol.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// quick replaces Argon2id. The key does not depend on the parameters, so only
// the authentication of the header notices that they were changed. It returns
// how often a key was made.
func quick(t *testing.T) *int {
	calls := new(int)
	old := derive
	t.Cleanup(func() { derive = old })
	derive = func(password, _ []byte, _, _ uint32, _ uint8, size uint32) []byte {
		*calls++
		return bytes.Repeat([]byte{byte(len(password))}, int(size))
	}
	return calls
}

// The real Argon2id.
func TestSealAndUnseal(t *testing.T) {
	const composed, decomposed = "пароль й é", "пароль й é"
	plain := []byte("the marker of the contents")
	file, err := seal(plain, composed)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(file, []byte("marker")) || bytes.Contains(file, []byte("пароль")) {
		t.Error("the file can be read without the password")
	}
	for _, password := range []string{composed, decomposed} {
		if got, err := unseal(file, password); err != nil || !bytes.Equal(got, plain) {
			t.Errorf("%q: %q, %v", password, got, err)
		}
	}
	if _, err := unseal(file, composed+" "); code(err) != protocol.CodeBackupPassword {
		t.Errorf("with a wrong password: %v", err)
	}
	again, err := seal(plain, composed)
	if err != nil || bytes.Equal(file[saltAt:nonceAt], again[saltAt:nonceAt]) || bytes.Equal(file[nonceAt:headerEnd], again[nonceAt:headerEnd]) {
		t.Errorf("two files have the same salt or nonce: %v", err)
	}
}

func TestPasswordIsNeverEmpty(t *testing.T) {
	calls := quick(t)
	for _, password := range []string{"", "\xff"} {
		if _, err := seal(nil, password); code(err) != protocol.CodeBadRequest {
			t.Errorf("seal with %q: %v", password, err)
		}
		if _, err := unseal(nil, password); code(err) != protocol.CodeBadRequest {
			t.Errorf("unseal with %q: %v", password, err)
		}
	}
	if *calls != 0 {
		t.Error("a key was made")
	}
}

// Each byte counts, and the key is always the same here. So it is the
// authentication that refuses a changed header, and not another key.
func TestEveryChangeIsNoticed(t *testing.T) {
	quick(t)
	file, err := seal([]byte("the contents"), "secret")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := unseal(file, "secret"); err != nil {
		t.Fatalf("CONTROL: the whole file: %v", err)
	}
	for at := range file {
		changed := slices.Clone(file)
		changed[at] ^= 1
		if plain, err := unseal(changed, "secret"); code(err) == "" || plain != nil {
			t.Errorf("byte %d: %q, %v", at, plain, err)
		}
	}
	// These are accepted values, so nothing else can refuse them.
	for what, change := range map[string]func(file []byte){
		"time":    func(f []byte) { binary.BigEndian.PutUint32(f[timeAt:], own.time+1) },
		"memory":  func(f []byte) { binary.BigEndian.PutUint32(f[memoryAt:], own.memory+1) },
		"threads": func(f []byte) { f[threadsAt]-- },
		"salt":    func(f []byte) { f[saltAt]++ },
	} {
		changed := slices.Clone(file)
		change(changed)
		if _, err := unseal(changed, "secret"); code(err) != protocol.CodeBackupPassword {
			t.Errorf("%s: %v", what, err)
		}
	}
	for size := range file {
		if plain, err := unseal(file[:size], "secret"); code(err) == "" || plain != nil {
			t.Errorf("cut off after %d bytes: %q, %v", size, plain, err)
		}
	}
	if _, err := unseal(append(slices.Clone(file), 0), "secret"); code(err) != protocol.CodeBackupPassword {
		t.Errorf("with one more byte: %v", err)
	}
}

// All of this is refused before a key is made.
func TestRefusedBeforeTheCalculation(t *testing.T) {
	calls := quick(t)
	file, err := seal([]byte("the contents"), "secret")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := unseal(file, "secret"); err != nil || *calls != 2 {
		t.Fatalf("CONTROL: %d keys, %v", *calls, err)
	}
	number := func(at int, n uint32) func([]byte) []byte {
		return func(f []byte) []byte { binary.BigEndian.PutUint32(f[at:], n); return f }
	}
	one := func(at int, n byte) func([]byte) []byte {
		return func(f []byte) []byte { f[at] = n; return f }
	}
	for _, tt := range []struct {
		what, reason string
		change       func([]byte) []byte
	}{
		{"no time", "parameters", number(timeAt, 0)},
		{"much time", "parameters", number(timeAt, 1<<32-1)},
		{"no memory", "parameters", number(memoryAt, 0)},
		{"weaker than ours", "parameters", number(memoryAt, own.memory-1)},
		{"4 TiB of memory", "parameters", number(memoryAt, 1<<32-1)},
		{"no threads", "parameters", one(threadsAt, 0)},
		{"many threads", "parameters", one(threadsAt, 255)},
		{"a newer format", "format 2", one(versionAt, 2)},
		{"another kdf", "encryption", one(versionAt+1, 2)},
		{"another cipher", "encryption", one(versionAt+2, 2)},
		{"too large", "larger than", func(f []byte) []byte { return append(f, make([]byte, protocol.MaxBackup)...) }},
		{"only the header", "cut off", func(f []byte) []byte { return f[:headerEnd] }},
		{"nothing", "cut off", func(f []byte) []byte { return nil }},
		{"the export", "no encrypted backup", func([]byte) []byte { return []byte(`{"type":"tailsocks-desktop-settings"}`) }},
	} {
		_, err := unseal(tt.change(slices.Clone(file)), "secret")
		if code(err) != protocol.CodeBackupFile || !strings.Contains(err.Error(), tt.reason) {
			t.Errorf("%s: %v", tt.what, err)
		}
	}
	// Salt, IV and what is encrypted, as Android writes it.
	phone := bytes.Repeat([]byte{0xfe, 0x01, 0x80}, 100)
	if _, err := unseal(phone, "secret"); code(err) != protocol.CodeBackupForeign || !strings.Contains(err.Error(), "log in anew") {
		t.Errorf("from the phone: %v", err)
	}
	if *calls != 2 {
		t.Errorf("%d keys were made for files that are refused", *calls-2)
	}
	if _, err := seal(make([]byte, protocol.MaxBackup), "secret"); err == nil || *calls != 2 {
		t.Errorf("a file that nobody could read again: %v", err)
	}
}
