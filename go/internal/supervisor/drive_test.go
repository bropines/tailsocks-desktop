package supervisor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/taildrive"
	"github.com/bropines/tailsocks-desktop/go/internal/taildrop"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg"
	"tailscale.com/tailcfg/nodecap"
)

// fakeDrive is a tailscaled with a status and a Taildrive, which its LocalAPI
// connects to.
type fakeDrive struct {
	i      *Instance
	mu     sync.Mutex
	status ipnstate.Status
	self   string // the address of "Dial-Self", or "" to connect
	dav    string // where its Taildrive listens
	code   int    // of Taildrive's answer
	asked  []string
}

func newFakeDrive(t *testing.T) *fakeDrive {
	t.Helper()
	f := &fakeDrive{code: http.StatusMultiStatus, status: ipnstate.Status{
		BackendState: "Running", CurrentTailnet: &ipnstate.TailnetStatus{Name: "me@example.com"},
		Self: &ipnstate.PeerStatus{InNetworkMap: true, CapMap: tailcfg.NodeCapMap{nodecap.TaildriveAccess: nil}},
	}}
	dav := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.asked = append(f.asked, r.Method+" "+r.URL.Path)
		code := f.code
		f.mu.Unlock()
		switch {
		case r.Method == http.MethodGet:
			io.WriteString(w, "the file")
		case code != http.StatusMultiStatus:
			w.WriteHeader(code)
		default:
			w.WriteHeader(code)
			fmt.Fprintf(w, `<D:multistatus xmlns:D="DAV:"><D:response><D:href>%s/a.txt</D:href></D:response></D:multistatus>`,
				strings.TrimSuffix(r.URL.EscapedPath(), "/"))
		}
	}))
	t.Cleanup(dav.Close)
	f.dav = dav.Listener.Addr().String()

	mux := http.NewServeMux()
	mux.HandleFunc("/localapi/v0/status", func(w http.ResponseWriter, _ *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		json.NewEncoder(w).Encode(f.status)
	})
	mux.HandleFunc("/localapi/v0/dial", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		self, to := f.self, f.dav
		f.mu.Unlock()
		if got := r.Header.Get("Dial-Host") + ":" + r.Header.Get("Dial-Port"); got != "100.100.100.100:8080" {
			t.Errorf("tailscaled shall connect to %s", got)
		}
		if self != "" {
			w.Header().Set("Dial-Self", "true")
			w.Header().Set("Dial-Addr", self)
			return
		}
		out, err := net.Dial("tcp", to)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer out.Close()
		w.Header().Set("Upgrade", "ts-dial")
		w.Header().Set("Connection", "upgrade")
		w.WriteHeader(http.StatusSwitchingProtocols)
		in, buffered, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer in.Close()
		buffered.Flush()
		done := make(chan struct{}, 2)
		go func() { io.Copy(in, out); done <- struct{}{} }()
		go func() { io.Copy(out, buffered); done <- struct{}{} }()
		<-done
	})
	api := httptest.NewServer(mux)
	t.Cleanup(api.Close)

	downloads := t.TempDir()
	cfg := &Config{
		Root: t.TempDir(), Logf: func(string, ...any) {}, OnChange: func() {},
		Downloads: func() (string, error) { return downloads, nil },
	}
	i, err := New(cfg, account.Account{ID: "0123456789ab"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(i.drop.Close)
	i.lc.Dial = func(ctx context.Context, _, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "tcp", api.Listener.Addr().String())
	}
	i.view.Process, i.view.State = protocol.ProcessRunning, "Running"
	i.view.Peers = []protocol.Node{
		{ID: "n1", Name: "nas.example.ts.net"}, {ID: "n2", Name: "pc.example.ts.net", Online: true},
		{ID: "n3", Name: "pc.other.ts.net"},
	}
	f.i = i
	return f
}

func (f *fakeDrive) change(change func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = nil
	change()
}

// requests are those of Taildrive since the last change.
func (f *fakeDrive) requests() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return strings.Join(f.asked, ", ")
}

func (f *fakeDrive) wait(t *testing.T, id string) (found protocol.DriveDownload) {
	t.Helper()
	until(t, f.i, "the end of the download", func(v protocol.Account) bool {
		for _, d := range v.Drive.Downloads {
			if d.ID == id && d.State != protocol.DownloadQueued && d.State != protocol.DownloadLoading {
				found = d
				return true
			}
		}
		return false
	})
	return found
}

func (f *fakeDrive) list(path ...string) (protocol.DriveList, error) {
	return f.i.DriveList(context.Background(), protocol.DriveListParams{Path: path})
}

func TestDriveGoesThroughItsOwnTailscaled(t *testing.T) {
	f := newFakeDrive(t)
	// A login or a stop does not wait for it, and it does not wait for them.
	f.i.op.Lock()
	defer f.i.op.Unlock()
	for _, tt := range []struct {
		tailnet string
		path    []string
		want    string
	}{
		{"me@example.com", nil, "PROPFIND /me@example.com"},
		{"me@example.com", []string{"nas", "my docs"}, "PROPFIND /me@example.com/nas/my docs"},
		{"", nil, "PROPFIND /"}, // as with a control server that gives no name
		{"", []string{"nas"}, "PROPFIND /nas"},
	} {
		f.change(func() { f.status.CurrentTailnet.Name = tt.tailnet })
		l, err := f.list(tt.path...)
		if err != nil || len(l.Entries) != 1 || l.Entries[0].Name != "a.txt" || l.Problem != "" {
			t.Errorf("%q: %+v, %v", tt.path, l, err)
		}
		if got := f.requests(); got != tt.want {
			t.Errorf("%q: asked for %q, want %q", tt.path, got, tt.want)
		}
	}
}

// The address would belong to somebody else.
func TestDriveNeverConnectsByItself(t *testing.T) {
	f := newFakeDrive(t)
	var other sync.WaitGroup
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	connected := false
	other.Go(func() {
		if c, err := ln.Accept(); err == nil {
			connected = true
			c.Close()
		}
	})
	f.change(func() { f.self = ln.Addr().String() })
	if l, err := f.list(); !errors.Is(err, errDriveAround) {
		t.Errorf("%+v, %v", l, err)
	}
	ln.Close()
	other.Wait()
	if connected {
		t.Error("it connected around tailscaled")
	}
}

func TestDriveProblems(t *testing.T) {
	f := newFakeDrive(t)
	check := func(what, want string, path ...string) {
		t.Helper()
		l, err := f.list(path...)
		if err != nil || l.Problem != want || l.Reason == "" || l.Entries == nil || len(l.Entries) != 0 {
			t.Errorf("%s: %+v, %v, want %s", what, l, err, want)
		}
		nobody := want == protocol.DriveNotAllowed || want == protocol.DriveNotConnected
		if got := f.requests(); nobody != (got == "") {
			t.Errorf("%s: Taildrive was asked for %q", what, got)
		}
	}
	f.change(func() { f.code = http.StatusForbidden })
	check("no grant", protocol.DriveDenied, "pc", "docs")
	f.change(func() { f.code = http.StatusBadGateway })
	check("a device that is offline", protocol.DriveOffline, "nas")
	check("one of two with this name is online", protocol.DriveUnreachable, "pc")
	check("a device with its whole name", protocol.DriveOffline, "pc.other.ts.net")
	check("nothing is known about it", protocol.DriveUnreachable, "gone")

	f.change(func() { f.status.Self.CapMap = tailcfg.NodeCapMap{nodecap.TaildriveShare: nil} })
	check("no attribute", protocol.DriveNotAllowed)
	f.change(func() { f.status.Self.InNetworkMap = false })
	check("no network map", protocol.DriveNotConnected)
	f.change(func() { f.status.BackendState = "Stopped" })
	check("disconnected", protocol.DriveNotConnected)
	if _, err := f.list("nas", ".."); !errors.Is(err, taildrive.ErrPath) {
		t.Errorf("a path that goes up: %v", err)
	}
	f.i.update(func(v *protocol.Account) { v.Process = protocol.ProcessStopped })
	if _, err := f.list(); !errors.Is(err, ErrState) {
		t.Errorf("a stopped account: %v", err)
	}
}

// TestDriveDownloadAll: one that is refused or fails does not stop the others.
func TestDriveDownloadAll(t *testing.T) {
	f := newFakeDrive(t)
	folder := t.TempDir()
	all := func(folder string) (protocol.DriveDownloadAllResult, error) {
		return f.i.DriveDownloadAll(protocol.DriveDownloadAllParams{Folder: folder, Items: []protocol.DriveDownloadItem{
			{Path: []string{"nas", "docs", "a.txt"}},
			{Path: []string{"nas", "docs", "..", "secret"}},
			{Path: []string{"nas", "docs", ".."}, Tree: &protocol.DriveTree{}},
			{Path: []string{"nas"}},
			{Path: []string{"nas", "docs", "b.txt"}},
		}})
	}
	r, err := all(folder)
	if err != nil || len(r.Items) != 5 {
		t.Fatalf("%+v, %v", r, err)
	}
	for n, item := range r.Items {
		begun := n == 0 || n == 4
		if begun != (item.Download != "") || begun != (item.Error == "") {
			t.Errorf("item %d: %+v", n, item)
		}
		if begun {
			if d := f.wait(t, item.Download); d.State != protocol.DownloadDone || d.Folder != folder {
				t.Errorf("item %d: %+v", n, d)
			}
		}
	}
	f.change(func() {})
	before := len(f.i.View().Drive.Downloads)
	if _, err := all(folder + "-gone"); !errors.Is(err, taildrop.ErrFolder) {
		t.Errorf("without the folder: %v", err)
	}
	if n := len(f.i.View().Drive.Downloads); n != before || f.requests() != "" {
		t.Errorf("without the folder there are %d downloads, not %d, and it asked for %q", n, before, f.requests())
	}
	f.i.update(func(v *protocol.Account) { v.Process = protocol.ProcessStopped })
	if _, err := all(folder); !errors.Is(err, ErrState) {
		t.Errorf("a stopped account: %v", err)
	}
	if err := f.i.SetDownloads(protocol.DriveSettingsParams{AtOnce: 1}); err != nil || f.i.View().Drive.AtOnce != 1 {
		t.Errorf("the settings of a stopped account: %v", err)
	}
}

func TestDriveDownload(t *testing.T) {
	f := newFakeDrive(t)
	download := func(path ...string) (string, error) {
		return f.i.DriveDownload(protocol.DriveDownloadParams{Path: path})
	}
	for _, path := range [][]string{nil, {"nas", "docs"}, {"nas", "docs", "..", "a.txt"}, {"nas", "docs", "a/b"}} {
		if _, err := download(path...); !errors.Is(err, taildrive.ErrPath) {
			t.Errorf("%q: %v", path, err)
		}
	}
	id, err := download("nas", "docs", "a.txt")
	if err != nil {
		t.Fatal(err)
	}
	done, asked := f.wait(t, id), f.requests()
	if done.State != protocol.DownloadDone || done.Loaded != 8 || asked != "GET /me@example.com/nas/docs/a.txt" {
		t.Errorf("%+v, asked for %q", done, asked)
	}

	// What is not allowed any more when it begins is not downloaded.
	f.change(func() { f.status.Self.CapMap = nil })
	if id, err = download("nas", "docs", "b.txt"); err != nil {
		t.Fatal(err)
	}
	if d := f.wait(t, id); d.Problem != protocol.DriveNotAllowed || f.requests() != "" {
		t.Errorf("%+v, asked for %q", d, f.requests())
	}
	f.i.update(func(v *protocol.Account) { v.Process = protocol.ProcessStopped })
	if _, err := download("nas", "docs", "a.txt"); !errors.Is(err, ErrState) {
		t.Errorf("a stopped account: %v", err)
	}
}
