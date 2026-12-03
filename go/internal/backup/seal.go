// Package backup is the encrypted file with the settings, see docs/BACKUP.md:
// its format, what may be in it, and what its restore would change. It touches
// no files and changes nothing.
package backup

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"runtime/debug"
	"sync"
	"unicode/utf8"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/chacha20poly1305"
	"golang.org/x/text/unicode/norm"
)

// The file is a header, which can be read without the password, and then the
// encrypted contents. The whole header is authenticated too.
//
//	magic     the text below
//	version   1 byte
//	kdf       1 byte, 1 is Argon2id (version 0x13)
//	cipher    1 byte, 1 is XChaCha20-Poly1305
//	time      4 bytes, big endian like the next one
//	memory    4 bytes, in KiB
//	threads   1 byte
//	salt      16 bytes
//	nonce     24 bytes
const (
	magic     = "TailSocks Desktop backup\n"
	version   = 1
	argon2id  = 1
	xchacha20 = 1
	saltSize  = 16

	versionAt = len(magic)
	timeAt    = versionAt + 3
	memoryAt  = timeAt + 4
	threadsAt = memoryAt + 4
	saltAt    = threadsAt + 1
	nonceAt   = saltAt + saltSize
	headerEnd = nonceAt + chacha20poly1305.NonceSizeX
)

type params struct {
	time, memory uint32
	threads      uint8
}

var own = params{time: 3, memory: 64 << 10, threads: 4}

// check is called before anything is calculated: a file must not make the
// layer work or use memory without limits. There is also nothing weaker than
// what this version writes.
func (p params) check() error {
	if p.time < own.time || p.time > 10 || p.memory < own.memory || p.memory > 256<<10 || p.threads < 1 || p.threads > 8 {
		return refused("its parameters for the password (time %d, memory %d KiB, threads %d) are not accepted", p.time, p.memory, p.threads)
	}
	return nil
}

func refused(format string, a ...any) error {
	return &protocol.Error{Code: protocol.CodeBackupFile, Message: "the backup is refused: " + fmt.Sprintf(format, a...)}
}

var (
	derive = argon2.IDKey // changed in tests
	// One at a time: each one needs all of its memory.
	deriving sync.Mutex
)

func key(password string, salt []byte, p params) []byte {
	deriving.Lock()
	defer deriving.Unlock()
	defer debug.FreeOSMemory() // it is needed rarely, and then it is most of what the layer has
	return derive([]byte(password), salt, p.time, p.memory, p.threads, chacha20poly1305.KeySize)
}

// normal is one form for each password, whatever the keyboard or the system
// makes of it.
func normal(password string) (string, error) {
	if password == "" || !utf8.ValidString(password) {
		return "", &protocol.Error{Code: protocol.CodeBadRequest, Message: "the password of a backup must not be empty, and must be text"}
	}
	return norm.NFC.String(password), nil
}

// Hash names one file.
func Hash(file []byte) string {
	sum := sha256.Sum256(file)
	return hex.EncodeToString(sum[:])
}

// authenticated is what nobody can change without the password, besides the
// contents: all of the header.
func authenticated(file []byte) []byte { return file[:headerEnd] }

func seal(plain []byte, password string) ([]byte, error) {
	password, err := normal(password)
	if err != nil {
		return nil, err
	}
	if size := headerEnd + len(plain) + chacha20poly1305.Overhead; size > protocol.MaxBackup {
		return nil, fmt.Errorf("the backup would have %d bytes, and only %d are possible", size, protocol.MaxBackup)
	}
	file := make([]byte, headerEnd, headerEnd+len(plain)+chacha20poly1305.Overhead)
	copy(file, magic)
	file[versionAt], file[versionAt+1], file[versionAt+2] = version, argon2id, xchacha20
	binary.BigEndian.PutUint32(file[timeAt:], own.time)
	binary.BigEndian.PutUint32(file[memoryAt:], own.memory)
	file[threadsAt] = own.threads
	rand.Read(file[saltAt:headerEnd]) // the salt and the nonce
	aead, err := chacha20poly1305.NewX(key(password, file[saltAt:nonceAt], own))
	if err != nil {
		return nil, err
	}
	return aead.Seal(file, file[nonceAt:headerEnd], plain, authenticated(file)), nil
}

func unseal(file []byte, password string) ([]byte, error) {
	password, err := normal(password)
	if err != nil {
		return nil, err
	}
	if len(file) > protocol.MaxBackup {
		return nil, refused("it is larger than %d bytes", protocol.MaxBackup)
	}
	switch {
	case bytes.HasPrefix(file, []byte(magic)):
	case len(file) == 0, bytes.HasPrefix([]byte(magic), file):
		return nil, refused("it is cut off")
	case !utf8.Valid(file):
		// Android's file has no mark: it begins with random bytes.
		return nil, &protocol.Error{Code: protocol.CodeBackupForeign, Message: "this is no backup of TailSocks Desktop. If it is from the Android app, it cannot be used here: log in anew on this computer"}
	default:
		return nil, refused("it is no encrypted backup of TailSocks Desktop")
	}
	if len(file) == versionAt {
		return nil, refused("it is cut off")
	}
	if v := file[versionAt]; v != version {
		return nil, refused("it has format %d, and this TailSocks only reads %d", v, version)
	}
	if len(file) < headerEnd+chacha20poly1305.Overhead {
		return nil, refused("it is cut off")
	}
	if file[versionAt+1] != argon2id || file[versionAt+2] != xchacha20 {
		return nil, refused("its encryption is not known here")
	}
	p := params{binary.BigEndian.Uint32(file[timeAt:]), binary.BigEndian.Uint32(file[memoryAt:]), file[threadsAt]}
	if err := p.check(); err != nil {
		return nil, err
	}
	aead, err := chacha20poly1305.NewX(key(password, file[saltAt:nonceAt], p))
	if err != nil {
		return nil, err
	}
	plain, err := aead.Open(nil, file[nonceAt:headerEnd], file[headerEnd:], authenticated(file))
	if err != nil {
		return nil, &protocol.Error{Code: protocol.CodeBackupPassword, Message: "the password is wrong, or the backup was changed or cut off"}
	}
	return plain, nil
}

var errSame = errors.New("it is not written as TailSocks writes it")
