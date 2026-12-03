package client_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/client"
	"github.com/bropines/tailsocks-desktop/go/internal/ipc"
	"github.com/bropines/tailsocks-desktop/go/internal/layertest"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/server"
)

func TestMain(m *testing.M) { layertest.Main(m) }

func start(t *testing.T, o client.Options) *client.Client {
	t.Helper()
	c, err := client.Start(t.Context(), o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c
}

func want(t *testing.T, what string, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Errorf("%s: got %v, want %v", what, err, want)
	}
}

// watchEnd returns why watching ends.
func watchEnd(t *testing.T, c *client.Client) error {
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	return c.Watch(ctx, func(protocol.Snapshot) bool { return false })
}

// The client and the layer must find each other however the folder is written.
func TestAddress(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "data")
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(root, link); err != nil {
		t.Skip(err) // Windows may not allow it
	}
	t.Chdir(dir)
	first := ""
	for _, r := range []string{root, link, "data", root + string(filepath.Separator)} {
		got, err := client.Options{Root: r}.Address()
		if err != nil {
			t.Fatal(err)
		}
		abs, err := filepath.Abs(r) // as Start gives it to the layer
		if err != nil {
			t.Fatal(err)
		}
		folder, err := server.Folder(abs)
		if err != nil {
			t.Fatal(err)
		}
		layer, err := ipc.Path(folder, "layer")
		if err != nil {
			t.Fatal(err)
		}
		if first == "" {
			first = got
		}
		if got != layer || got != first {
			t.Errorf("%s: the client uses %s, the layer %s, the first was %s", r, got, layer, first)
		}
	}
}

func TestNotRunning(t *testing.T) {
	o := layertest.Options(t)
	none := o
	none.Root = filepath.Join(o.Root, "none")
	_, err := client.Connect(t.Context(), none)
	want(t, "without a folder", err, client.ErrNotRunning)
	if _, err := os.Stat(none.Root); !os.IsNotExist(err) {
		t.Errorf("connecting made the folder: %v", err)
	}
	_, err = client.Connect(t.Context(), o)
	want(t, "without a layer", err, client.ErrNotRunning)
	want(t, "Shutdown without a layer", client.Shutdown(t.Context(), o, true), client.ErrNotRunning)

	// A crash, which leaves the socket.
	layer := exec.Command(layertest.Program, "--root", o.Root)
	if err := layer.Start(); err != nil {
		t.Fatal(err)
	}
	var c *client.Client
	for limit := time.Now().Add(20 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		if c, err = client.Connect(t.Context(), o); err == nil {
			break
		}
		if time.Now().After(limit) {
			layer.Process.Kill()
			t.Fatal(err)
		}
	}
	defer c.Close()
	layer.Process.Kill()
	layer.Wait()
	want(t, "Watch after a crash", watchEnd(t, c), client.ErrLost)
	want(t, "Call after a crash", c.Call(t.Context(), protocol.MethodAccountAdd, protocol.AddParams{Name: "x"}, nil), client.ErrLost)
	_, err = client.Connect(t.Context(), o)
	want(t, "Connect after a crash", err, client.ErrNotRunning)
	start(t, o)
}

func TestStart(t *testing.T) {
	o := layertest.Options(t)
	const n = 5
	clients, errs := make([]*client.Client, n), make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { clients[i], errs[i] = client.Start(t.Context(), o) })
	}
	wg.Wait()
	for _, c := range clients {
		if c != nil {
			defer c.Close()
		}
	}
	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
	log, err := os.ReadFile(filepath.Join(o.Root, "tailsocksd.log"))
	if got := strings.Count(string(log), "listening on "); got != 1 {
		t.Errorf("%d layers have listened, want 1: %v", got, err)
	}

	// Calls at the same time get their own answers, and every client sees all
	// accounts.
	for i, c := range clients {
		for j := range n {
			wg.Go(func() {
				var a protocol.Account
				name := fmt.Sprintf("%d-%d", i, j)
				if err := c.Call(t.Context(), protocol.MethodAccountAdd, protocol.AddParams{Name: name}, &a); err != nil || a.Name != name {
					t.Errorf("adding %s: got %q, %v", name, a.Name, err)
				}
			})
		}
	}
	wg.Wait()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	for _, c := range clients {
		if err := c.Watch(ctx, func(s protocol.Snapshot) bool { return len(s.Accounts) == n*n }); err != nil {
			t.Errorf("the accounts did not come: %v", err)
		}
	}
	var e *protocol.Error
	err = clients[0].Call(t.Context(), protocol.MethodAccountStart, protocol.AccountParams{ID: "none"}, nil)
	if !errors.As(err, &e) || e.Code != protocol.CodeNotFound {
		t.Errorf("a refused call: %v", err)
	}

	// The layer ends on purpose. The next one starts although the old one may
	// still be ending.
	if err := client.Shutdown(t.Context(), o, false); err != nil {
		t.Fatal(err)
	}
	next := start(t, o)
	for _, c := range clients {
		want(t, "Watch", watchEnd(t, c), client.ErrShutdown)
		want(t, "Call", c.Call(t.Context(), protocol.MethodAccountAdd, protocol.AddParams{Name: "x"}, nil), client.ErrShutdown)
	}
	if got := len(next.Snapshot().Accounts); got != n*n {
		t.Errorf("the next layer has %d accounts, want %d", got, n*n)
	}
}

func TestStartFails(t *testing.T) {
	o := layertest.Options(t)
	if err := os.WriteFile(filepath.Join(o.Root, "accounts.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Start(t.Context(), o); err == nil || !strings.Contains(err.Error(), "accounts.json") {
		t.Errorf("the layer's own reason is missing: %v", err)
	}
	o.Program = filepath.Join(o.Root, "none")
	_, err := client.Start(t.Context(), o)
	// Unix says the file does not exist, Windows that no program is found
	// there (a path without an extension).
	if !errors.Is(err, os.ErrNotExist) && !errors.Is(err, exec.ErrNotFound) {
		t.Errorf("without tailsocksd: got %v, want a missing program", err)
	}
}

func TestVersion(t *testing.T) {
	o := layertest.Options(t)
	c := start(t, o)
	_, err := client.ConnectVersion(t.Context(), o, protocol.Version+1)
	want(t, "another version", err, client.ErrVersion)
	if c.Version() == "" {
		t.Error("the layer has no version")
	}
}

// A layer that hangs must not hang its clients.
func TestNoAnswer(t *testing.T) {
	o := client.Options{Root: t.TempDir(), Program: layertest.Program}
	path, err := o.Address()
	if err != nil {
		t.Fatal(err)
	}
	ln, err := ipc.Listen(path)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	began := time.Now()
	for what, f := range map[string]func(context.Context) error{
		"Connect":  func(ctx context.Context) error { _, err := client.Connect(ctx, o); return err },
		"Start":    func(ctx context.Context) error { _, err := client.Start(ctx, o); return err },
		"Shutdown": func(ctx context.Context) error { return client.Shutdown(ctx, o, false) },
	} {
		ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
		want(t, what, f(ctx), context.DeadlineExceeded)
		cancel()
	}
	if d := time.Since(began); d > 5*time.Second {
		t.Errorf("that took %v", d)
	}
}
