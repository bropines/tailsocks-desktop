package supervisor

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/integ"
	"github.com/bropines/tailsocks-desktop/go/internal/lock"
	"github.com/bropines/tailsocks-desktop/go/internal/logfile"
)

// A tailscaled that limits its log covers passwords itself. To write into its
// files would damage them, so the layer only does it once it has ended.
func TestOwnedLogIsNotCovered(t *testing.T) {
	integ.Need(t)
	const line = "using proxy \"http://me:s3cret@proxy.lan:3128\"\n"
	i := &Instance{cfg: &Config{Root: t.TempDir(), Logf: t.Logf}, acc: account.Account{ID: "0123456789ab"}, proxyAuth: true}
	path := i.LogPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{path, path + ".1"} {
		if err := os.WriteFile(p, []byte(line), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	check := func(what, want string) {
		t.Helper()
		for _, p := range []string{path, path + ".1"} {
			if b, err := os.ReadFile(p); err != nil || string(b) != want {
				t.Errorf("%s, %s: %q, %v", what, filepath.Base(p), b, err)
			}
		}
	}
	owner, err := lock.Log(path)
	if err != nil {
		t.Fatal(err)
	}
	if at, err := i.redactLogFrom(0); at != 0 || !errors.Is(err, logfile.ErrOwned) {
		t.Errorf("%d, %v", at, err)
	}
	done := make(chan struct{})
	go func() {
		i.redactLoop(t.Context())
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(10 * redactEvery):
		t.Error("redactLoop goes on looking at the log")
	}
	check("with an owner", line)

	owner.Close()
	if at, err := i.redactLogFrom(0); at != int64(len(line)) || err != nil {
		t.Errorf("after its end: %d, %v", at, err)
	}
	check("after its end", strings.ReplaceAll(line, "s3cret", "******"))
}

func TestLogLimitEnv(t *testing.T) {
	i := &Instance{cfg: &Config{Root: "root"}, acc: account.Account{ID: "0123456789ab"}}
	want := []string{"TS_OWN_LOG_FILE=" + i.LogPath(), "TS_OWN_LOG_LIMIT=5242880"}
	if got := i.logLimitEnv(); !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
}
