package supervisor

import (
	"sync"
	"testing"

	win "golang.org/x/sys/windows"
)

// unwritable makes it impossible to write, replace or delete the file, as a
// virus scanner can: it is open, and others may only read it. The mode of a
// folder stops nobody on Windows.
func unwritable(t *testing.T, path string) (undo func()) {
	t.Helper()
	name, err := win.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := win.CreateFile(name, win.GENERIC_READ, win.FILE_SHARE_READ, nil, win.OPEN_EXISTING, win.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	undo = sync.OnceFunc(func() { win.CloseHandle(h) })
	t.Cleanup(undo)
	return undo
}
