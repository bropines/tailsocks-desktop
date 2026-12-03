package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/webdav"

	"github.com/bropines/tailsocks-desktop/go/internal/davfs"
)

func TestArguments(t *testing.T) {
	c, err := parse([]string{"-url", "http://127.0.0.1:20001/", "-user", "tailsocks"})
	if err != nil || c.port != "20001" || c.user != "tailsocks" {
		t.Fatalf("%+v %v", c, err)
	}
	if label(c.port) != "TailSocks-20001" || stopEvent(c.port) != `Local\TailSocks-Disk-20001` {
		t.Fatal(label(c.port), stopEvent(c.port))
	}
	for _, bad := range [][]string{
		{}, {"-url", "http://127.0.0.1/"}, {"-url", "http://127.0.0.1:1/", "extra"}, {"-password", "x"},
	} {
		if _, err := parse(bad); err == nil {
			t.Errorf("%q was taken", bad)
		}
	}
}

func TestThePasswordIsTheFirstLine(t *testing.T) {
	for in, want := range map[string]string{"secret\n": "secret", "secret\r\nmore\n": "secret", "secret": "secret"} {
		if got, err := readPassword(strings.NewReader(in)); err != nil || got != want {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
	for _, in := range []string{"", "\n", "\r\n"} {
		if _, err := readPassword(strings.NewReader(in)); err == nil {
			t.Errorf("%q was taken", in)
		}
	}
}

func TestTheLastFreeLetterIsTaken(t *testing.T) {
	const c, z, y = 1 << 2, 1 << 25, 1 << 24
	for mask, want := range map[uint32]string{0: "Z:", c: "Z:", c | z: "Y:", c | z | y: "X:", 0xFFFFFFFF &^ (1 << 3): "D:"} {
		if got, ok := freeLetter(mask); !ok || got != want {
			t.Errorf("%#x: %q", mask, got)
		}
	}
	if got, ok := freeLetter(0xFFFFFFFF); ok {
		t.Errorf("all are taken, but %q", got)
	}
}

func TestTheStatusFileIsAnArgument(t *testing.T) {
	c, err := parse([]string{"-url", "http://127.0.0.1:20001/", "-status", `C:\Temp\tailsocks-disk-20001.json`})
	if err != nil || c.status != `C:\Temp\tailsocks-disk-20001.json` {
		t.Fatalf("%+v %v", c, err)
	}
	if forceEvent("20001") != `Local\TailSocks-Disk-20001-force` {
		t.Fatal(forceEvent("20001"))
	}
}

func TestReadOnlyEntriesHaveNoWriteBits(t *testing.T) {
	for e, want := range map[davfs.Entry]uint32{
		{Dir: true}: 0o777, {Dir: true, ReadOnly: true}: 0o555, {}: 0o666, {ReadOnly: true}: 0o444,
	} {
		if got := modeOf(e); got != want {
			t.Errorf("%+v: %o", e, got)
		}
	}
}

func TestFailuresAndRefusalsGoToTheApp(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "tailsocks-disk-1.json")
	os.WriteFile(file, []byte(`{"failed":"from an earlier run"}`), 0o600)
	r, err := newReporter(file)
	if err != nil {
		t.Fatal(err)
	}
	r.now = func() time.Time { return time.UnixMilli(5000) }
	read := func() status {
		var st status
		data, err := os.ReadFile(file)
		if err != nil || json.Unmarshal(data, &st) != nil {
			t.Fatalf("%s %v", data, err)
		}
		return st
	}
	if st := read(); st != (status{}) {
		t.Fatalf("an earlier run is kept: %+v", st)
	}
	r.failed("write", "/tn/dev/s/a.txt", &davfs.StatusError{Method: "PUT", Path: "/tn/dev/s/a.txt", Code: 403})
	r.failed("delete", "/tn/dev/s/b.txt", errors.New("connection refused"))
	if st := read(); st.Failed != "delete: /tn/dev/s/b.txt: connection refused" || st.FailedAt != 5000 {
		t.Fatalf("%+v", st)
	}
	r.refused(refusal([]string{"/a", "/b"}, nil))
	if st := read(); st.Refused != `2 file(s) are still open: \a, \b` || st.RefusedAt != 5000 || st.Failed == "" {
		t.Fatalf("%+v", st)
	}
	r.close()
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("the status stays: %v", err)
	}
	log, _ := os.ReadFile(file + ".log")
	for _, want := range []string{"failed: write: PUT /tn/dev/s/a.txt: 403 Forbidden", "failed: delete: /tn/dev/s/b.txt", "not disconnected: 2 file(s)"} {
		if !strings.Contains(string(log), want) {
			t.Errorf("the log has no %q: %s", want, log)
		}
	}
	quiet, err := newReporter("")
	if err != nil {
		t.Fatal(err)
	}
	quiet.failed("write", "/x", errors.New("no")) // nowhere, and no panic
	quiet.close()
}

func TestRefusals(t *testing.T) {
	if why := refusal(nil, nil); why != "" {
		t.Fatal(why)
	}
	if why := refusal([]string{"/a"}, []string{"/a"}); why != `changes of 1 file(s) are not sent yet: \a` {
		t.Fatal(why)
	}
	if why := refusal([]string{"/1", "/2", "/3", "/4", "/5"}, nil); why != `5 file(s) are still open: \1, \2, \3 and 2 more` {
		t.Fatal(why)
	}
}

// A disconnect waits for a file that is being closed, and refuses while one
// stays open.
func TestDrainWaitsForOpenFiles(t *testing.T) {
	mem := webdav.NewMemFS()
	f, _ := mem.OpenFile(context.Background(), "/a.txt", os.O_CREATE|os.O_WRONLY, 0o644)
	f.Write([]byte("old"))
	f.Close()
	server := httptest.NewServer(&webdav.Handler{FileSystem: mem, LockSystem: webdav.NewMemLS()})
	defer server.Close()
	c, err := davfs.NewClient(server.URL+"/", "tailsocks", "x")
	if err != nil {
		t.Fatal(err)
	}
	fs := davfs.New(c, t.TempDir())
	fs.ShareDepth = 0
	defer fs.Close()
	fh, err := fs.Open("/a.txt", true, true)
	if err != nil {
		t.Fatal(err)
	}
	fs.Write(fh, []byte("new"), 0)
	if why := drain(fs, 50*time.Millisecond); why != `changes of 1 file(s) are not sent yet: \a.txt` {
		t.Fatal(why)
	}
	go func() {
		time.Sleep(100 * time.Millisecond)
		fs.Flush(fh)
		fs.Release(fh)
	}()
	if why := drain(fs, 5*time.Second); why != "" {
		t.Fatal(why)
	}
	got, _ := mem.OpenFile(context.Background(), "/a.txt", os.O_RDONLY, 0)
	buf := make([]byte, 10)
	n, _ := got.Read(buf)
	if string(buf[:n]) != "new" {
		t.Fatalf("not sent before the drive could go: %q", buf[:n])
	}
}
