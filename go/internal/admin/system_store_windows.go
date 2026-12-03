package admin

import (
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	credTypeGeneric         = 1
	credPersistLocalMachine = 2
	maxCredentialBlob       = 2560
)

type credential struct {
	Flags              uint32
	Type               uint32
	TargetName         *uint16
	Comment            *uint16
	LastWritten        windows.Filetime
	CredentialBlobSize uint32
	CredentialBlob     *byte
	Persist            uint32
	AttributeCount     uint32
	Attributes         uintptr
	TargetAlias        *uint16
	UserName           *uint16
}

var (
	advapi     = windows.NewLazySystemDLL("advapi32.dll")
	credWrite  = advapi.NewProc("CredWriteW")
	credRead   = advapi.NewProc("CredReadW")
	credDelete = advapi.NewProc("CredDeleteW")
	credFree   = advapi.NewProc("CredFree")
)

type systemStore struct{}

func newSystemStore() passwordStore { return systemStore{} }
func credentialTarget(profile string) (*uint16, error) {
	return windows.UTF16PtrFromString(storeService + "/" + profile)
}
func windowsStoreError(op string, err error) error {
	if errors.Is(err, windows.ERROR_NOT_FOUND) {
		return ErrNotFound
	}
	return fmt.Errorf("password store %s failed: access refused or store unavailable", op)
}
func (systemStore) Get(profile string) (string, error) {
	target, err := credentialTarget(profile)
	if err != nil {
		return "", errors.New("invalid password store account")
	}
	var cred *credential
	ok, _, callErr := credRead.Call(uintptr(unsafe.Pointer(target)), credTypeGeneric, 0, uintptr(unsafe.Pointer(&cred)))
	if ok == 0 {
		return "", windowsStoreError("read", callErr)
	}
	defer credFree.Call(uintptr(unsafe.Pointer(cred)))
	if cred.CredentialBlobSize > maxCredentialBlob {
		return "", errors.New("password store contains an invalid entry")
	}
	return string(unsafe.Slice(cred.CredentialBlob, cred.CredentialBlobSize)), nil
}
func (systemStore) Set(profile, secret string) error {
	if err := checkStoreValue(secret); err != nil {
		return err
	}
	target, err := credentialTarget(profile)
	if err != nil {
		return errors.New("invalid password store account")
	}
	blob, err := credentialBlob(secret)
	if err != nil {
		return err
	}
	var data *byte
	if len(blob) > 0 {
		data = &blob[0]
	}
	cred := credential{Type: credTypeGeneric, TargetName: target, CredentialBlobSize: uint32(len(blob)), CredentialBlob: data, Persist: credPersistLocalMachine}
	ok, _, callErr := credWrite.Call(uintptr(unsafe.Pointer(&cred)), 0)
	if ok == 0 {
		return windowsStoreError("write", callErr)
	}
	return nil
}
func (systemStore) Delete(profile string) error {
	target, err := credentialTarget(profile)
	if err != nil {
		return errors.New("invalid password store account")
	}
	ok, _, callErr := credDelete.Call(uintptr(unsafe.Pointer(target)), credTypeGeneric, 0)
	if ok == 0 {
		if errors.Is(callErr, windows.ERROR_NOT_FOUND) {
			return nil
		}
		return windowsStoreError("delete", callErr)
	}
	return nil
}
