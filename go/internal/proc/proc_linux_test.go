package proc

import (
	"io/fs"
	"os"
	"slices"
	"testing"
	"time"
)

// The same with the real /proc: what Identify records, and what AliveAs finds
// out about a record of an older layer.
func TestLinuxBoot(t *testing.T) {
	_, id := startChild(t)
	// Right after the start the system can still show an empty command line
	// (seen on a loaded CI runner). It is only the test that must wait for it.
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if _, err := arguments(id.PID); err == nil {
			break
		}
	}
	boot, err := BootID()
	if err != nil || boot == "" || id.Boot != boot {
		t.Fatalf("the boot is %q, %v, recorded in %+v", boot, err, id)
	}
	old := ID{PID: id.PID, Started: id.Started}
	for _, ours := range []bool{true, false} {
		got, alive, err := old.AliveAs(func(args []string) bool {
			if !slices.Equal(args, os.Args[:1]) {
				t.Errorf("the arguments are %q, want %q", args, os.Args[:1])
			}
			return ours
		})
		if want := map[bool]ID{true: id, false: old}[ours]; got != want || alive != ours || err != nil {
			t.Errorf("ours %v: %+v, %v, %v, want %+v", ours, got, alive, err, want)
		}
	}
}

type entry string

func (e entry) Name() string               { return string(e) }
func (e entry) IsDir() bool                { return true }
func (e entry) Type() fs.FileMode          { return fs.ModeDir }
func (e entry) Info() (fs.FileInfo, error) { return nil, nil }

// A zombie main thread with other threads left still holds the sockets.
func TestOthersRun(t *testing.T) {
	for _, c := range []struct {
		tasks []fs.DirEntry
		want  bool
	}{{nil, false}, {[]fs.DirEntry{entry("42")}, false}, {[]fs.DirEntry{entry("42"), entry("43")}, true}} {
		if got := othersRun(c.tasks, 42); got != c.want {
			t.Errorf("%v: %v, want %v", c.tasks, got, c.want)
		}
	}
}
