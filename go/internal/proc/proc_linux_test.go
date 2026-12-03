package proc

import (
	"os"
	"slices"
	"testing"
)

// The same with the real /proc: what Identify records, and what AliveAs finds
// out about a record of an older layer.
func TestLinuxBoot(t *testing.T) {
	_, id := startChild(t)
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
