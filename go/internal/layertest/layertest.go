// Package layertest runs the real tailsocksd and tailscaled in tests, against
// Tailscale's own test control server, all on localhost.
package layertest

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/client"
	"github.com/bropines/tailsocks-desktop/go/internal/integ"
	"github.com/bropines/tailsocks-desktop/go/internal/lock"
	"github.com/bropines/tailsocks-desktop/go/internal/proc"
	"tailscale.com/tstest/integration"
	"tailscale.com/tstest/integration/testcontrol"
	"tailscale.com/types/logger"
)

// The new tailsocksd and tailsocks, with a tailscaled next to them. Main sets
// them.
var Program, CLI string

// Main is for TestMain.
func Main(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) int {
	flag.Parse()
	if testing.Short() {
		// Every test that uses the layer skips itself (Options, Control), so
		// there is nothing to build, and no tailscaled is needed.
		return m.Run()
	}
	dir, err := os.MkdirTemp("", "layertest")
	if err == nil {
		defer os.RemoveAll(dir)
		err = build(dir)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return m.Run()
}

func build(dir string) error {
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	Program = filepath.Join(dir, "tailsocksd"+ext)
	CLI = filepath.Join(dir, "tailsocks"+ext)
	for _, path := range []string{Program, CLI} {
		pkg := "github.com/bropines/tailsocks-desktop/go/cmd/" + strings.TrimSuffix(filepath.Base(path), ext)
		if out, err := exec.Command("go", "build", "-o", path, pkg).CombinedOutput(); err != nil {
			return fmt.Errorf("go build %s: %w\n%s", pkg, err, out)
		}
	}
	real := os.Getenv("TAILSOCKS_TAILSCALED")
	if real == "" {
		real = filepath.Join("..", "..", "..", "build", "bin", runtime.GOOS+"-"+runtime.GOARCH, "tailscaled"+ext)
	}
	real, err := filepath.Abs(real)
	if err != nil {
		return err
	}
	b, err := os.ReadFile(real)
	if err != nil {
		return fmt.Errorf("%w; run scripts/build-daemon.sh or set TAILSOCKS_TAILSCALED", err)
	}
	if runtime.GOOS != "windows" {
		// Leave the router alone. tailsocksd does not pass TS_ variables on.
		b = fmt.Appendf(nil, "#!/bin/sh\nTS_DISABLE_PORTMAPPER=1 exec '%s' \"$@\"\n", real)
	}
	return os.WriteFile(filepath.Join(dir, "tailscaled"+ext), b, 0o700)
}

// Options are those of a new data folder. At the end its layer and daemons are
// ended in any case.
func Options(t *testing.T) client.Options {
	t.Helper()
	integ.Need(t)
	root := t.TempDir()
	o := client.Options{Root: root, Program: Program, Name: "test"}
	t.Cleanup(func() {
		if t.Failed() {
			b, err := os.ReadFile(filepath.Join(root, "tailsocksd.log"))
			t.Logf("layer log (%v):\n%s", err, b)
			logs, _ := filepath.Glob(filepath.Join(root, "accounts", "*", "logs", "tailscaled.log"))
			for _, path := range logs {
				b, err := os.ReadFile(path)
				t.Logf("%s (%v):\n%s", path, err, b[max(0, len(b)-8192):])
			}
		}
		if err := end(t, o); err != nil {
			t.Errorf("a layer still runs in %s: %v", root, err)
		}
		// A layer that could not be ended in a good way. The folder's name is
		// unique and is in the arguments of the layer and of its daemons.
		if runtime.GOOS != "windows" && exec.Command("pkill", "-KILL", "-f", "--", root).Run() == nil {
			t.Error("some processes had to be killed")
		}
	})
	return o
}

// end ends the layer and then every daemon that it left.
func end(t *testing.T, o client.Options) error {
	var err error
	for limit := time.Now().Add(20 * time.Second); time.Now().Before(limit); time.Sleep(50 * time.Millisecond) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second) // t.Context is done
		err = client.Shutdown(ctx, o, false)
		cancel()
		f, lockErr := lock.Take(filepath.Join(o.Root, "lock"))
		if lockErr == nil { // then there is certainly no layer
			f.Close()
			err = nil
			break
		}
		err = errors.Join(err, lockErr)
	}
	files, _ := filepath.Glob(filepath.Join(o.Root, "accounts", "*", "process.json"))
	for _, f := range files {
		var id proc.ID
		b, readErr := os.ReadFile(f)
		if readErr == nil {
			readErr = json.Unmarshal(b, &id)
		}
		if readErr == nil && id.PID > 0 {
			readErr = id.Stop(5 * time.Second)
		}
		if readErr != nil {
			t.Errorf("stopping the daemon of %s: %v", f, readErr)
		}
	}
	return err
}

// Control starts a control server. Set its options before the first login.
func Control(t *testing.T) (*testcontrol.Server, string) {
	t.Helper()
	integ.Need(t)
	c := &testcontrol.Server{DERPMap: integration.RunDERPAndSTUN(t, logger.Discard, "127.0.0.1"), Logf: logger.Discard}
	c.HTTPTestServer = httptest.NewUnstartedServer(c)
	c.HTTPTestServer.Start()
	t.Cleanup(c.HTTPTestServer.Close)
	return c, c.HTTPTestServer.URL
}
