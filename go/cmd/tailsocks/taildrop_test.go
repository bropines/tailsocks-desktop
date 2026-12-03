package main

import (
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/client"
	"github.com/bropines/tailsocks-desktop/go/internal/layertest"
	"github.com/bropines/tailsocks-desktop/go/internal/proc"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func TestFindDevice(t *testing.T) {
	nodes := []protocol.Node{
		{ID: "n1", Name: "phone.a.ts.net"}, {ID: "n2", Name: "phone.b.ts.net"}, {ID: "n3", Name: "tv.a.ts.net"},
	}
	for name, want := range map[string]string{"n2": "n2", "PHONE.a.ts.net.": "n1", "Tv": "n3"} {
		n, err := findDevice(nodes, name)
		check(t, name, n.ID, want, err)
	}
	_, err := findDevice(nodes, "phone")
	check(t, "phone", "", "", err, "n1", "n2")
	_, err = findDevice(nodes, "x")
	check(t, "x", "", "", err, "no device")
}

func TestReceivedText(t *testing.T) {
	text := receivedText(protocol.Taildrop{
		Folder: "/f", Problem: "full\x1b[2J", Waiting: 2,
		Incoming: []protocol.IncomingFile{{Name: "in‮", Size: -1, Received: 1500, Stalled: true}},
		Received: []protocol.ReceivedFile{
			{Name: "a\nb", From: "phone", Size: 12, Path: "/f/a"},
			{Name: "lost", Error: "the reason", Note: "the note"},
		},
	})
	for _, want := range []string{
		"Folder: /f\n", "wait: 2. Problem: full?[2J", "Incoming: in? from ?, 1.5 kB of ?, nothing arrives",
		"a?b", "12 B", "lost: the reason", "lost: the note", "not received",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("%q is not in:\n%s", want, text)
		}
	}
	for n, want := range map[int64]string{0: "0 B", 999: "999 B", 1000: "1.0 kB", 2500000: "2.5 MB", 3e15: "3000.0 TB"} {
		if got := bytesText(n); got != want {
			t.Errorf("bytesText(%d) = %q, want %q", n, got, want)
		}
	}
}

// taildropCLI has two accounts that can send to each other. Files never go to
// the real downloads folder.
func taildropCLI(t *testing.T) (c *cli, layer *exec.Cmd, one, two, folder string) {
	t.Helper()
	control, url := layertest.Control(t)
	control.AllNodesSameUser, control.AllOnline = true, true
	c = newCLI(t)
	layer = startLayer(t, c)
	folder = t.TempDir()
	key := filepath.Join(t.TempDir(), "key")
	if err := os.WriteFile(key, []byte("any"), 0o600); err != nil {
		t.Fatal(err)
	}
	ids := []string{c.add("one", url), c.add("two", url)}
	for _, id := range ids {
		dir := folder
		if id == ids[0] {
			dir = t.TempDir()
		}
		a := &app{ctx: t.Context(), opt: c.o}
		l, err := a.connect()
		if err != nil {
			t.Fatal(err)
		}
		if err := a.call(l, protocol.MethodTaildropFolder, protocol.TaildropFolderParams{ID: id, Folder: dir}, nil); err != nil {
			t.Fatal(err)
		}
		l.Close()
		c.ok([]string{"start", id})
		c.ok([]string{"login", id, "--auth-key-file", key}, "connected")
	}
	for _, id := range ids {
		waitPeers(t, c, id, 1)
	}
	return c, layer, ids[0], ids[1], folder
}

func TestTaildrop(t *testing.T) {
	c, _, one, two, folder := taildropCLI(t)
	to := c.account(two).Self.ID
	dir := t.TempDir()
	t.Chdir(dir)
	for name, content := range map[string]string{"a.txt": "one", "-b.txt": "two"} {
		if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	c.fails(exitUsage, []string{"send", one, to}, "missing")
	c.fails(exitFailed, []string{"send", one, "nobody", "a.txt"}, "no device")
	c.fails(exitFailed, []string{"send", one, to, "a.txt", dir}, "folder")
	c.fails(exitFailed, []string{"send", one, to, "missing.txt"}, "no such file")
	c.ok([]string{"received", two}, folder, "No files")

	c.ok([]string{"send", one, to, "a.txt", "--", "-b.txt"}, "a.txt: sent to ", "-b.txt: sent to ", "3 B")
	var r struct {
		Folder   string                  `json:"folder"`
		Incoming []protocol.IncomingFile `json:"incoming"`
		Received []protocol.ReceivedFile `json:"received"`
	}
	for end := time.Now().Add(20 * time.Second); len(r.Received) < 2; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("the files did not come: %+v", r)
		}
		if err := json.Unmarshal([]byte(c.ok([]string{"received", "--json", two})), &r); err != nil {
			t.Fatal(err)
		}
	}
	if r.Folder != folder || r.Incoming == nil || r.Received[1].Path != filepath.Join(folder, "a.txt") {
		t.Errorf("received --json: %+v", r)
	}
	c.ok([]string{"received", two}, folder, "a.txt", "-b.txt")
}

// TestCrashWhileSending kills the real tailsocksd in the middle.
func TestCrashWhileSending(t *testing.T) {
	c, layer, one, two, folder := taildropCLI(t)
	big := filepath.Join(t.TempDir(), "big.bin")
	f, err := os.Create(big)
	if err == nil {
		err = f.Truncate(1 << 30) // zeros, and it takes no room
	}
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	before := []int{c.account(one).PID, c.account(two).PID}

	lines, stop := c.background("send", one, c.account(two).Self.ID, big)
	go func() { // its end is expected
		for range lines {
		}
	}()
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		s := c.account(one).Taildrop.Sends
		if len(s) == 1 && s[0].State == protocol.SendSending && s[0].Sent > 1<<20 && s[0].Sent < s[0].Size {
			break
		}
		if time.Now().After(end) || len(s) == 1 && s[0].State != protocol.SendSending && s[0].State != protocol.SendQueued {
			t.Fatalf("not in the middle: %+v", s)
		}
	}
	if err := layer.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if code := stop(); code == 0 {
		t.Error("the send command did not fail")
	}
	if files, err := os.ReadDir(folder); err != nil || len(files) != 0 {
		t.Errorf("after the crash the folder has %v, %v", files, err)
	}

	// The next one goes on with the same daemons, and says what happened.
	c.ok([]string{"up", one}, "connected")
	s := c.account(one).Taildrop.Sends
	if len(s) != 1 || s[0].State != protocol.SendFailed || !strings.Contains(s[0].Error, "ended") {
		t.Fatalf("after the crash: %+v", s)
	}
	waitPeers(t, c, two, 1)
	if now := []int{c.account(one).PID, c.account(two).PID}; !slices.Equal(now, before) {
		t.Errorf("the daemons are %v, were %v", now, before)
	}
	c.ok([]string{"send", one, c.account(two).Self.ID, big}, "big.bin: sent")
	for end := time.Now().Add(30 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		if files, err := os.ReadDir(folder); err == nil && len(files) == 1 && files[0].Name() == "big.bin" {
			break
		} else if time.Now().After(end) {
			t.Fatalf("the folder has %v, %v", files, err)
		}
	}
	in, err := os.Open(filepath.Join(folder, "big.bin"))
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	if n, err := io.Copy(io.Discard, in); err != nil || n != 1<<30 {
		t.Errorf("the file has %d bytes, %v", n, err)
	}
}

// startLayer starts the layer so that the test can kill it.
func startLayer(t *testing.T, c *cli) *exec.Cmd {
	t.Helper()
	layer := exec.Command(c.o.Program, "--root", c.o.Root, "--background")
	proc.Detach(layer)
	if err := layer.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan struct{})
	go func() {
		layer.Wait()
		close(ended)
	}()
	t.Cleanup(func() {
		layer.Process.Kill()
		<-ended
	})
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		l, err := client.Connect(t.Context(), c.o)
		if err == nil {
			l.Close()
			return layer
		}
		if time.Now().After(end) {
			t.Fatal(err)
		}
	}
}
