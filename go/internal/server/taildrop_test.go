package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/ipc"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/client/local"
	"tailscale.com/tailcfg"
)

// Like server_test.go: the real tailscaled and a test control server. Files go
// between the accounts of one layer, each into its own folder.

// nodes makes connected accounts in one network that allows file sharing.
// That needs one user for all, and testcontrol gives every node the
// capability "file-sharing". A device that is not "online" is refused.
func nodes(t *testing.T, names ...string) (string, *layer, *conn, []protocol.Account) {
	t.Helper()
	ctl, url := control(t)
	ctl.AllNodesSameUser, ctl.AllOnline = true, true
	root := tempRoot(t)
	l := start(t, root)
	c := connect(t, root)
	all := make([]protocol.Account, len(names))
	for n, name := range names {
		all[n] = c.add(name, url)
		// Never the real downloads folder.
		c.must(protocol.MethodTaildropFolder, protocol.TaildropFolderParams{ID: all[n].ID, Folder: t.TempDir()}, nil)
		c.start(all[n].ID)
		c.must(protocol.MethodAccountLogin, protocol.LoginParams{ID: all[n].ID, AuthKey: "any"}, nil)
	}
	for n := range all {
		all[n] = c.until("it can send to the others", all[n].ID, func(a protocol.Account) bool {
			return up(a) && len(a.Peers) == len(names)-1 && !slices.ContainsFunc(a.Peers, func(p protocol.Node) bool {
				return p.Taildrop != protocol.TaildropAvailable
			})
		})
	}
	return root, l, c, all
}

// bigFile writes random bytes, which cannot be taken for each other.
// scaled makes the files of the tests that watch a transfer longer when
// TAILSOCKS_TEST_BIG_SCALE says so. A hosted CI runner sends 512 MB over the
// loopback in a few seconds, and these tests must act while it is underway.
func scaled(size int64) int64 {
	if n, err := strconv.Atoi(os.Getenv("TAILSOCKS_TEST_BIG_SCALE")); err == nil && n > 1 {
		return size * int64(n)
	}
	return size
}

func bigFile(t *testing.T, path string, size int64) string {
	t.Helper()
	f, err := os.Create(path)
	if err == nil {
		_, err = io.CopyN(f, rand.NewChaCha8([32]byte{byte(size), byte(len(path))}), size)
		f.Close()
	}
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func sum(t *testing.T, path string) string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (c *conn) send(from, to protocol.Account, files ...string) []string {
	c.t.Helper()
	var r protocol.TaildropSendResult
	c.must(protocol.MethodTaildropSend, protocol.TaildropSendParams{ID: from.ID, Node: to.Self.ID, Files: files}, &r)
	if len(r.Sends) != len(files) {
		c.t.Fatalf("%d sends for %d files", len(r.Sends), len(files))
	}
	return r.Sends
}

func sendOf(a protocol.Account, id string) protocol.Send {
	for _, s := range a.Taildrop.Sends {
		if s.ID == id {
			return s
		}
	}
	return protocol.Send{}
}

func (c *conn) untilSend(from protocol.Account, id, state string) protocol.Send {
	c.t.Helper()
	return sendOf(c.until("the send is "+state, from.ID, func(a protocol.Account) bool {
		s := sendOf(a, id)
		if s.State != state && (s.State == protocol.SendFailed || s.State == protocol.SendDone) && state != protocol.SendFailed {
			c.t.Fatalf("the send is %+v, want %s", s, state)
		}
		return s.State == state
	}), id)
}

// underway waits until a part was sent, and makes sure that it is only a part.
func (c *conn) underway(from protocol.Account, id string) {
	c.t.Helper()
	s := sendOf(c.until("a part is sent", from.ID, func(a protocol.Account) bool {
		s := sendOf(a, id)
		if s.State == protocol.SendFailed || s.State == protocol.SendCanceled {
			c.t.Fatalf("it is over before a part is sent: %+v", s)
		}
		return s.State == protocol.SendSending && !s.Busy && s.Sent > 1<<20 || s.State == protocol.SendDone
	}), id)
	if s.State == protocol.SendDone || s.Sent >= s.Size {
		c.t.Fatalf("too late, it is %+v", s)
	}
}

func (c *conn) untilReceived(a protocol.Account, n int) []protocol.ReceivedFile {
	c.t.Helper()
	return c.until(fmt.Sprintf("%d files are there", n), a.ID, func(a protocol.Account) bool {
		good := 0
		for _, f := range a.Taildrop.Received {
			if f.Error == "" {
				good++
			}
		}
		return good == n && a.Taildrop.Waiting == 0
	}).Taildrop.Received
}

// wantFolder checks that the account's folder has exactly these names, so also
// no half files.
func wantFolder(t *testing.T, a protocol.Account, want ...string) {
	t.Helper()
	entries, err := os.ReadDir(a.Taildrop.Folder)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, e.Name())
	}
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("%s has %q, want %q", a.Name, got, want)
	}
}

// localClient speaks with the account's tailscaled without the layer.
func localClient(t *testing.T, l *layer, id string) *local.Client {
	t.Helper()
	path, err := ipc.Path(l.s.cfg.Root, id)
	if err != nil {
		t.Fatal(err)
	}
	return &local.Client{
		Socket: path, UseSocketOnly: true,
		Dial: func(ctx context.Context, _, _ string) (net.Conn, error) { return ipc.Dial(ctx, path) },
	}
}

func TestTaildrop(t *testing.T) {
	t.Parallel()
	root, l, c, all := nodes(t, "one", "two", "three")
	one, two, three := all[0], all[1], all[2]
	dir := t.TempDir()
	write := func(name, content string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		err := os.MkdirAll(filepath.Dir(path), 0o700)
		if err == nil {
			err = os.WriteFile(path, []byte(content), 0o600)
		}
		if err != nil {
			t.Fatal(err)
		}
		return path
	}

	// Many files, the same name with another content, and odd names. Two
	// accounts send at once, and two receive.
	names := []string{"notes..txt", "..hidden", "пример 👋.txt", "a b%20c&d=e+#.txt", "-rf", "x.tar.gz", "desktop.ini"}
	files := []string{write("a.txt", "one"), write(filepath.Join("other", "a.txt"), "two"), write("empty", "")}
	for _, name := range names {
		files = append(files, write(name, "content of "+name))
	}
	ids := c.send(one, two, files...)
	back := c.send(two, three, files[0])
	for _, id := range ids {
		if s := c.untilSend(one, id, protocol.SendDone); s.Sent != s.Size || s.Error != "" {
			t.Errorf("wrong entry: %+v", s)
		}
	}
	c.untilSend(two, back[0], protocol.SendDone)
	c.untilReceived(two, len(files))
	// tailscaled may name the sender after the file is saved. It must come.
	got := c.until("all senders are known", two.ID, func(a protocol.Account) bool {
		return !slices.ContainsFunc(a.Taildrop.Received, func(f protocol.ReceivedFile) bool { return f.From == "" })
	}).Taildrop.Received
	wantFolder(t, two, append([]string{"a.txt", "a (1).txt", "empty"}, names...)...)
	for _, f := range got {
		if f.From != one.Self.Name {
			t.Errorf("%s came from %q, want %q", f.Name, f.From, one.Self.Name)
		}
		if b, err := os.ReadFile(f.Path); err != nil || slices.Contains(names, f.Name) && string(b) != "content of "+f.Name {
			t.Errorf("%s has %q, %v", f.Path, b, err)
		}
	}
	for name, want := range map[string]string{"a.txt": "one", "a (1).txt": "two", "empty": ""} {
		if b, err := os.ReadFile(filepath.Join(two.Taildrop.Folder, name)); err != nil || string(b) != want {
			t.Errorf("%s has %q, %v", name, b, err)
		}
	}
	c.untilReceived(three, 1)
	wantFolder(t, three, "a.txt")
	wantFolder(t, one)

	// What cannot be sent.
	if msg := c.wantCode(protocol.CodeBadRequest, protocol.MethodTaildropSend, protocol.TaildropSendParams{
		ID: one.ID, Node: two.Self.ID, Files: []string{files[0], dir},
	}); !strings.Contains(msg, "folder") {
		t.Errorf("the error for a folder is %q", msg)
	}
	c.wantCode(protocol.CodeBadRequest, protocol.MethodTaildropSend, protocol.TaildropSendParams{ID: one.ID, Node: two.Self.ID})
	c.wantCode(protocol.CodeState, protocol.MethodTaildropSend, protocol.TaildropSendParams{ID: one.ID, Node: "nNone", Files: files[:1]})
	c.wantCode(protocol.CodeNotFound, protocol.MethodTaildropSave, protocol.AccountParams{ID: "none"})
	if runtime.GOOS != "windows" { // it cannot have such a file
		bad := write("what:now", "x")
		if s := c.untilSend(one, c.send(one, two, bad)[0], protocol.SendFailed); !strings.Contains(s.Error, "rename the file") {
			t.Errorf("the error for a name is %q", s.Error)
		}
	}

	// A file that comes without the layer waits. The daemons go on, so use
	// the sender's directly.
	client := localClient(t, l, one.ID)
	l.close(t)
	if err := client.PushFile(t.Context(), tailcfg.StableNodeID(two.Self.ID), 5, "late.txt", strings.NewReader("later")); err != nil {
		t.Fatal(err)
	}
	before := one.PID
	wantFolder(t, two, append([]string{"a.txt", "a (1).txt", "empty"}, names...)...)
	l = start(t, root)
	c = connect(t, root)
	late := c.untilReceived(two, len(files)+1)[0]
	if b, err := os.ReadFile(late.Path); late.Name != "late.txt" || err != nil || string(b) != "later" {
		t.Errorf("the late file: %+v, %q, %v", late, b, err)
	}
	if a := c.until("one is up", one.ID, up); a.PID != before {
		t.Errorf("the daemon is another one: %d, was %d", a.PID, before)
	}

	// The folder is missing while a file comes.
	old := two.Taildrop.Folder
	if err := os.Rename(old, old+".away"); err != nil {
		t.Fatal(err)
	}
	c.untilSend(one, c.send(one, two, write("wait.txt", "wait"))[0], protocol.SendDone)
	w := c.until("the problem", two.ID, func(a protocol.Account) bool { return a.Taildrop.Problem != "" && a.Taildrop.Waiting == 1 })
	if !strings.Contains(w.Taildrop.Problem, old) {
		t.Errorf("the problem is %q", w.Taildrop.Problem)
	}
	if _, err := os.Stat(old); err == nil {
		t.Error("the folder was made again")
	}
	if err := os.Rename(old+".away", old); err != nil {
		t.Fatal(err)
	}
	c.must(protocol.MethodTaildropSave, protocol.AccountParams{ID: two.ID}, nil)
	c.untilReceived(two, len(files)+2)
}

// TestTaildropBig sends more than any buffer holds and watches this process,
// which is the layer, while it sends and receives. Never parallel: the memory
// is that of all tests that run.
func TestTaildropBig(t *testing.T) {
	_, l, c, all := nodes(t, "one", "two")
	one, two := all[0], all[1]
	size := scaled(200 << 20)
	big := bigFile(t, filepath.Join(t.TempDir(), "big.bin"), size)
	want := sum(t, big)

	debug.FreeOSMemory()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	base, peak := m.HeapAlloc, uint64(0)
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		for {
			select {
			case <-stop:
				return
			case <-time.After(5 * time.Millisecond):
				var m runtime.MemStats
				runtime.ReadMemStats(&m)
				peak = max(peak, m.HeapAlloc)
			}
		}
	}()
	id := c.send(one, two, big)[0]
	speed, incoming, looked := int64(0), false, false
	// A transfer does not hold the account's lock: a rename must not wait.
	c.underway(one, id)
	began := time.Now()
	c.must(protocol.MethodAccountRename, protocol.RenameParams{ID: one.ID, Name: "renamed"}, nil)
	if s := sendOf(l.s.instances[one.ID].View(), id); s.State != protocol.SendSending {
		t.Errorf("the rename has waited for the transfer (%v): %+v", time.Since(began), s)
	}
	for sendOf(c.account(one.ID), id).State != protocol.SendDone {
		looked = true
		speed = max(speed, sendOf(c.account(one.ID), id).Speed)
		for _, f := range c.account(two.ID).Taildrop.Incoming {
			incoming = incoming || f.Name == "big.bin" && f.Received > 0 && f.From == one.Self.Name
		}
		c.until("a change", one.ID, func(a protocol.Account) bool {
			s := sendOf(a, id)
			return s.State != protocol.SendSending || s.Sent > 0
		})
		if s := sendOf(c.account(one.ID), id); s.State == protocol.SendFailed {
			t.Fatalf("it failed: %+v", s)
		}
		c.read(time.Now().Add(5 * time.Second))
	}
	f := c.untilReceived(two, 1)[0]
	close(stop)
	<-stopped
	if got := sum(t, f.Path); got != want || f.Size != size {
		t.Errorf("the file has %s and %d bytes, want %s", got, f.Size, want)
	}
	wantFolder(t, two, "big.bin")
	// On a fast computer (a hosted CI runner) 200 MB over the loopback can be
	// done before the first look, and then there was nothing to see. That is
	// not a failure of the transfer, but it is said, not hidden.
	if !looked {
		t.Logf("NOT CHECKED: the transfer was done before the first look, so its speed and incoming list were not seen")
	} else if speed == 0 || !incoming {
		t.Errorf("no progress was seen: speed %d, incoming %v", speed, incoming)
	}
	t.Logf("heap: %d KB before, %d KB at most; speed %d MB/s", base>>10, peak>>10, speed>>20)
	if peak > base+50<<20 {
		t.Errorf("the layer used up to %d MB, %d MB before", peak>>20, base>>20)
	}
}

// TestTaildropBreaks ends transfers in the middle in every way. They are tried
// again, and in the end each file is there once.
func TestTaildropBreaks(t *testing.T) {
	root, l, c, all := nodes(t, "one", "two")
	one, two := all[0], all[1]
	big := bigFile(t, filepath.Join(t.TempDir(), "big.bin"), scaled(512<<20))
	want := sum(t, big)
	retry := func(id string) {
		t.Helper()
		c.must(protocol.MethodTaildropRetry, protocol.TaildropSendID{ID: one.ID, Send: id}, nil)
		c.until("it is tried again", one.ID, func(a protocol.Account) bool {
			s := sendOf(a, id).State
			return s != protocol.SendFailed && s != protocol.SendCanceled
		})
	}

	// Canceled by the user.
	id := c.send(one, two, big)[0]
	c.underway(one, id)
	c.must(protocol.MethodTaildropCancel, protocol.TaildropSendID{ID: one.ID, Send: id}, nil)
	if s := c.untilSend(one, id, protocol.SendCanceled); s.Error != "" {
		t.Errorf("after the cancel: %+v", s)
	}
	wantFolder(t, two)

	// The sending account is stopped. That does not wait for the transfer.
	retry(id)
	c.underway(one, id)
	began := time.Now()
	c.must(protocol.MethodAccountStop, protocol.AccountParams{ID: one.ID}, nil)
	if s := sendOf(l.s.instances[one.ID].View(), id); s.State != protocol.SendCanceled || s.Error == "" {
		t.Errorf("after the stop (%v): %+v", time.Since(began), s)
	}
	c.until("one is stopped", one.ID, func(a protocol.Account) bool { return a.Process == protocol.ProcessStopped })
	c.wantCode(protocol.CodeState, protocol.MethodTaildropRetry, protocol.TaildropSendID{ID: one.ID, Send: id})
	c.must(protocol.MethodAccountStart, protocol.AccountParams{ID: one.ID}, nil)
	ready := func(what string) {
		t.Helper()
		c.until(what, one.ID, func(a protocol.Account) bool {
			return up(a) && len(a.Peers) == 1 && a.Peers[0].Taildrop == protocol.TaildropAvailable
		})
	}
	ready("one is up again")

	// The receiver dies in the middle.
	retry(id)
	c.underway(one, id)
	kill(t, c.account(two.ID).PID)
	s := c.untilSend(one, id, protocol.SendFailed)
	if s.Error == "" {
		t.Errorf("after the receiver's end: %+v", s)
	}
	t.Logf("the receiver died: %s", s.Error)
	wantFolder(t, two)
	c.until("two is up again", two.ID, func(a protocol.Account) bool { return a.PID != two.PID && up(a) })

	// The layer ends in the middle, and its file is as after a crash.
	retry(id)
	c.underway(one, id)
	state := filepath.Join(l.s.cfg.Dir(one.ID), "taildrop.json")
	crashed, err := os.ReadFile(state)
	if err != nil || !strings.Contains(string(crashed), `"sending"`) {
		t.Fatalf("the transfer is not recorded: %v, %s", err, crashed)
	}
	l.close(t)
	if err := os.WriteFile(state, crashed, 0o600); err != nil {
		t.Fatal(err)
	}
	wantFolder(t, two)
	l = start(t, root)
	c = connect(t, root)
	if s := sendOf(c.account(one.ID), id); s.State != protocol.SendFailed || s.Error == "" {
		t.Errorf("after the layer's end: %+v", s)
	}
	ready("one is found again")

	retry(id)
	c.untilSend(one, id, protocol.SendDone)
	f := c.untilReceived(two, 1)
	n := slices.IndexFunc(f, func(f protocol.ReceivedFile) bool { return f.Error == "" })
	if got := sum(t, f[n].Path); got != want {
		t.Errorf("the file has %s, want %s", got, want)
	}
	wantFolder(t, two, "big.bin")

	// The account is logged out.
	id = c.send(one, two, big)[0]
	c.underway(one, id)
	c.must(protocol.MethodAccountLogout, protocol.AccountParams{ID: one.ID}, nil)
	if s := sendOf(l.s.instances[one.ID].View(), id); s.State != protocol.SendCanceled || s.Error == "" {
		t.Errorf("after the logout: %+v", s)
	}

	// Nothing is left of the halves that the layer made, and the account can
	// be removed with its folder.
	for _, a := range all {
		c.must(protocol.MethodAccountStop, protocol.AccountParams{ID: a.ID}, nil)
		c.must(protocol.MethodAccountRemove, protocol.AccountParams{ID: a.ID}, nil)
		if _, err := os.Stat(l.s.cfg.Dir(a.ID)); !os.IsNotExist(err) {
			t.Errorf("the folder of %s is still there: %v", a.Name, err)
		}
	}
	wantFolder(t, two, "big.bin")
}

// TestTaildropShorter checks patch 03 (Android 6.6.3) with the real daemon. After a
// canceled transfer tailscaled keeps the partial file for an hour. Without the
// patch a shorter file with the same name kept the rest of it at its end, and
// nobody got an error.
func TestTaildropShorter(t *testing.T) {
	t.Parallel()
	_, _, c, all := nodes(t, "one", "two")
	one, two := all[0], all[1]
	dir := t.TempDir()
	path := bigFile(t, filepath.Join(dir, "a.bin"), 512<<20)
	id := c.send(one, two, path)[0]
	c.underway(one, id)
	c.must(protocol.MethodTaildropCancel, protocol.TaildropSendID{ID: one.ID, Send: id}, nil)
	c.untilSend(one, id, protocol.SendCanceled)
	const size = 1000
	path = bigFile(t, path, size)
	want := sum(t, path)
	c.untilSend(one, c.send(one, two, path)[0], protocol.SendDone)
	saved := 0
	for _, f := range c.untilReceived(two, 1) {
		if f.Error != "" {
			continue // the canceled one
		}
		saved++
		if f.Size != size || sum(t, f.Path) != want {
			t.Errorf("a file of %d bytes arrived as %+v", size, f)
		}
	}
	if saved != 1 {
		t.Errorf("%d files are saved, want 1", saved)
	}
}

// TestTaildropTargets needs no transfer: only the reasons must be right.
func TestTaildropTargets(t *testing.T) {
	t.Parallel()
	for want, online := range map[string]bool{protocol.TaildropOffline: false, protocol.TaildropOtherUser: true} {
		t.Run(want, func(t *testing.T) {
			ctl, url := control(t) // each node has its own user
			ctl.AllOnline = online
			root := tempRoot(t)
			start(t, root)
			c := connect(t, root)
			one, two := c.add("one", url), c.add("two", url)
			for _, a := range []protocol.Account{one, two} {
				c.start(a.ID)
				c.must(protocol.MethodAccountLogin, protocol.LoginParams{ID: a.ID, AuthKey: "any"}, nil)
			}
			a := c.until("the device is "+want, one.ID, func(a protocol.Account) bool {
				return up(a) && len(a.Peers) == 1 && a.Peers[0].Taildrop == want
			})
			file := bigFile(t, filepath.Join(t.TempDir(), "a"), 1)
			c.wantCode(protocol.CodeState, protocol.MethodTaildropSend, protocol.TaildropSendParams{
				ID: one.ID, Node: a.Peers[0].ID, Files: []string{file},
			})
		})
	}
}
