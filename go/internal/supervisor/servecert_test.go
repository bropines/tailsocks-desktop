package supervisor

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const (
	testKey  = "-----BEGIN EC PRIVATE KEY-----\nc2VjcmV0\n-----END EC PRIVATE KEY-----\n"
	testCert = "-----BEGIN CERTIFICATE-----\ncHVibGlj\n-----END CERTIFICATE-----\n"
)

func TestServeCert(t *testing.T) {
	f := newFakeServe(t, "null")
	asked, refuse := 0, ""
	f.mux.HandleFunc("GET /localapi/v0/cert/{name}", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		asked++
		if refuse != "" {
			http.Error(w, refuse, http.StatusInternalServerError)
			return
		}
		if r.PathValue("name") != servePC || r.FormValue("type") != "pair" {
			t.Errorf("asked for %s", r.URL)
		}
		w.Write([]byte(testKey + testCert))
	})
	// It gets its log before anything of it runs.
	var logMu sync.Mutex
	var logged strings.Builder
	cfg := &Config{Root: t.TempDir(), OnChange: func() {}, Logf: func(format string, a ...any) {
		logMu.Lock()
		defer logMu.Unlock()
		fmt.Fprintf(&logged, format+"\n", a...)
	}}
	i, err := New(cfg, account.Account{ID: "0123456789ab"})
	if err != nil {
		t.Fatal(err)
	}
	i.lc.Dial = f.i.lc.Dial
	i.view.Process, i.view.State, i.view.PID = protocol.ProcessRunning, "Running", 1
	f.i = i
	dir := t.TempDir()
	path := filepath.Join(dir, "a b.pem")
	export := func(name, path string) error {
		return f.i.ServeCert(t.Context(), protocol.ServeCertParams{ID: "0123456789ab", Name: name, Path: path})
	}
	if err := export(servePC, path); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(path); string(b) != testKey+testCert || err != nil {
		t.Errorf("the file has %q, %v", b, err)
	}
	checkPrivate(t, path)
	logMu.Lock()
	if logged.Len() > 0 {
		t.Errorf("logged: %s", logged.String())
	}
	logMu.Unlock()

	// Nothing is replaced, and without a file no certificate is asked for.
	count := func() int {
		f.mu.Lock()
		defer f.mu.Unlock()
		return asked
	}
	before := count()
	link, elsewhere := filepath.Join(dir, "link"), filepath.Join(dir, "elsewhere")
	if err := os.Symlink(elsewhere, link); err != nil {
		t.Log("NOT CHECKED with links:", err) // not allowed on this Windows
		link = path
	}
	defer func() {
		if _, err := os.Lstat(elsewhere); !os.IsNotExist(err) {
			t.Errorf("there is something where the link leads: %v", err)
		}
	}()
	for _, path := range []string{path, link, dir, "a.pem", filepath.Join(dir, "a\nb"), filepath.Join(dir, "none", "a.pem"), ""} {
		if err := export(servePC, path); codeOf(err) != protocol.CodeServeFile {
			t.Errorf("%q: %v", path, err)
		}
	}
	for _, name := range []string{"", "other.example.ts.net", "../status"} {
		if err := export(name, filepath.Join(dir, "b.pem")); codeOf(err) != protocol.CodeServeChanged {
			t.Errorf("%q: %v", name, err)
		}
	}
	if n := count(); n != before {
		t.Errorf("a certificate was asked for %d times", n-before)
	}
	if b, _ := os.ReadFile(path); string(b) != testKey+testCert {
		t.Errorf("the file was changed: %q", b)
	}

	// A folder that is a link is a usual one.
	if link != path {
		linked := filepath.Join(t.TempDir(), "linked")
		if err := os.Symlink(dir, linked); err != nil {
			t.Fatal(err)
		}
		if err := export(servePC, filepath.Join(linked, "d.pem")); err != nil {
			t.Errorf("in a folder that is a link: %v", err)
		}
		checkPrivate(t, filepath.Join(dir, "d.pem"))
	}

	// After an error no file is left.
	f.mu.Lock()
	refuse = "rate limited"
	f.mu.Unlock()
	path = filepath.Join(dir, "c.pem")
	if err := export(servePC, path); err == nil || !strings.Contains(err.Error(), refuse) {
		t.Errorf("tailscaled refused, but the error is %v", err)
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Errorf("a file is left: %v", err)
	}
}

func TestServeCertNames(t *testing.T) {
	f := newFakeServe(t, serveMany)
	for _, e := range f.entries(t) {
		want := ""
		if e.Address == "pc.example.ts.net:8443" || strings.HasPrefix(e.Address, "https://pc.example.ts.net/") {
			want = servePC
		}
		if e.Cert != want {
			t.Errorf("%s has the certificate %q, want %q", e.Address, e.Cert, want)
		}
	}
	f.status.CertDomains = nil
	for _, e := range f.entries(t) {
		if e.Cert != "" {
			t.Errorf("the network has none for %s", e.Address)
		}
	}
}
