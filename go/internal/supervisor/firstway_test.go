package supervisor

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
)

// A new account is there with the password of its proxy, or nothing of it is,
// whenever the layer ends and whatever fails.
func TestAddNewWithAPassword(t *testing.T) {
	const proxy, secret = "http://me@proxy.lan:3128", "a secret of this test"
	run := func(root string) (account.Account, error) {
		cfg, store := restoreConfig(t, root), openStore(t, root)
		a, err := store.Prepare("New", "", idle)
		if err != nil {
			t.Fatal(err)
		}
		a.Options.ControlProxy = proxy
		exists := func(string) bool { return len(store.List()) > 0 }
		return a, cfg.AddNew(a, secret, exists, store.Insert)
	}
	var steps []string
	root, copies := t.TempDir(), map[string]string{}
	atStep(t, func(step string) error {
		steps = append(steps, step)
		copies[step] = copyOf(t, root)
		return nil
	})
	a, err := run(root)
	if want := []string{"note", "folder", "control password", "record", "clean"}; err != nil || !slices.Equal(steps, want) {
		t.Fatalf("%v, the steps are %q, want %q", err, steps, want)
	}
	for _, step := range steps {
		got := nextLayer(t, copies[step])
		if step != "clean" {
			if len(got) != 0 {
				t.Errorf("after a crash before %q there is %+v", step, got)
			}
			continue
		}
		if len(got) != 1 || got[0].account.Options.ControlProxy != proxy || got[0].state.ControlProxyPassword != secret ||
			got[0].account.Enabled || got[0].account.Ports() != a.Ports() {
			t.Errorf("after a crash before %q there is %+v", step, got)
		}
	}
	for _, fails := range steps[:len(steps)-1] {
		atStep(t, func(step string) error {
			if step == fails {
				return errStep
			}
			return nil
		})
		root := t.TempDir()
		if _, err := run(root); !errors.Is(err, errStep) {
			t.Errorf("%s: %v", fails, err)
		}
		if left, _ := os.ReadDir(filepath.Join(root, "accounts")); len(left) != 0 {
			t.Errorf("%s: a folder is still there", fails)
		}
		if got := nextLayer(t, root); len(got) != 0 {
			t.Errorf("%s: there is %+v", fails, got)
		}
	}
}
