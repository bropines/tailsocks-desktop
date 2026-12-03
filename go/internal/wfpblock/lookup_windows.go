package wfpblock

import (
	"bytes"
	"errors"
	"fmt"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// NOT CHECKED: nothing in this file has run on Windows. TestVMLookup tries it.

var (
	procFilterAdd = fwpuclnt.NewProc("FwpmFilterAdd0")
	procAppID     = fwpuclnt.NewProc("FwpmGetAppIdFromFileName0")
)

// lookupSession is the Session of one lookup. Windows deletes its filters
// when it is closed or this process ends: from Microsoft's description of
// dynamic sessions, NOT CHECKED, like tunnelSession. Its filters do not go
// through wf, see native.go.
type lookupSession struct{ h windows.Handle }

func openSession() (*lookupSession, error) {
	if err := checkNative(); err != nil {
		return nil, err
	}
	for _, p := range []*windows.LazyProc{procEngineOpen, procEngineClose, procFilterAdd, procAppID, procFreeMemory} {
		if err := p.Find(); err != nil {
			return nil, err
		}
	}
	var pin runtime.Pinner
	defer pin.Unpin()
	s := &fwpSession{display: fwpDisplayData{name: nativeText(&pin, ProviderName+": one lookup")}, flags: fwpSessionDynamic}
	var h windows.Handle
	if code, _, _ := procEngineOpen.Call(0, rpcAuthnWinNT, 0, uintptr(unsafe.Pointer(s)), uintptr(unsafe.Pointer(&h))); code != 0 {
		return nil, fmt.Errorf("FwpmEngineOpen0: %w", syscall.Errno(uint32(code)))
	}
	return &lookupSession{h}, nil
}

// Close can be tried again after an error.
func (l *lookupSession) Close() error {
	if l.h == 0 {
		return nil
	}
	if code, _, _ := procEngineClose.Call(uintptr(l.h)); code != 0 {
		return fmt.Errorf("FwpmEngineClose0: %w", syscall.Errno(uint32(code)))
	}
	l.h = 0
	return nil
}

func (l *lookupSession) AddFilter(f Filter) error {
	var pin runtime.Pinner
	defer pin.Unpin()
	n, err := native(&pin, f, nativeBytes)
	if err != nil {
		return err
	}
	var id uint64
	// Without a security descriptor for the filter itself it gets the usual
	// one, as with wf.
	if code, _, _ := procFilterAdd.Call(uintptr(l.h), uintptr(unsafe.Pointer(n)), 0, uintptr(unsafe.Pointer(&id))); code != 0 {
		return fmt.Errorf("FwpmFilterAdd0: %w", syscall.Errno(uint32(code)))
	}
	return nil
}

func nativeBytes(c Cond) ([]byte, error) {
	if c.Field == User {
		return securityDescriptor(c.SDDL)
	}
	return appID(c.Path)
}

// appID returns a copy of the ID that Windows makes for a program. The file
// must exist.
func appID(path string) ([]byte, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	var blob *fwpBlob // Windows' own memory
	if code, _, _ := procAppID.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&blob))); code != 0 {
		return nil, fmt.Errorf("FwpmGetAppIdFromFileName0: %w", syscall.Errno(uint32(code)))
	}
	if blob == nil {
		return nil, errors.New("FwpmGetAppIdFromFileName0 returned nothing")
	}
	defer procFreeMemory.Call(uintptr(unsafe.Pointer(&blob)))
	if blob.data == nil {
		return nil, errors.New("FwpmGetAppIdFromFileName0 returned nothing")
	}
	return bytes.Clone(unsafe.Slice(blob.data, blob.size)), nil
}

// securityDescriptor returns the self-relative form, which is one piece of
// memory, with exactly its own length. That form is what Windows needs here.
func securityDescriptor(sddl string) ([]byte, error) {
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return nil, err
	}
	control, _, err := sd.Control()
	if err != nil {
		return nil, err
	}
	if control&windows.SE_SELF_RELATIVE == 0 {
		return nil, errors.New("the security descriptor is not self-relative")
	}
	return bytes.Clone(unsafe.Slice((*byte)(unsafe.Pointer(sd)), sd.Length())), nil
}
