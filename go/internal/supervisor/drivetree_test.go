package supervisor

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/taildrive"
	"tailscale.com/tailcfg"
)

func TestDriveMeasure(t *testing.T) {
	f := newFakeDrive(t)
	f.i.op.Lock() // as in DriveList
	defer f.i.op.Unlock()
	measure := func(path ...string) (protocol.DriveMeasure, error) {
		return f.i.DriveMeasure(context.Background(), protocol.DriveMeasureParams{Path: path})
	}
	m, err := measure("nas", "docs")
	// Its only file has no size.
	want := protocol.DriveMeasure{Tree: protocol.DriveTree{Folders: 1, Skipped: 1}, Limits: taildrive.Limits}
	if err != nil || m != want || f.requests() != "PROPFIND /me@example.com/nas/docs" {
		t.Errorf("%+v, %v, want %+v; asked for %q", m, err, want, f.requests())
	}
	for _, path := range [][]string{nil, {"nas"}, {"nas", ".."}} {
		if _, err := measure(path...); !errors.Is(err, taildrive.ErrPath) {
			t.Errorf("%q: %v", path, err)
		}
		_, err := f.i.DriveDownload(protocol.DriveDownloadParams{Path: path, Tree: &protocol.DriveTree{}})
		if !errors.Is(err, taildrive.ErrPath) {
			t.Errorf("downloading %q: %v", path, err)
		}
	}
	f.change(func() { f.code = http.StatusBadGateway })
	if m, err := measure("nas", "docs"); err != nil || m.Problem != protocol.DriveOffline || m.Reason == "" {
		t.Errorf("a device that is offline: %+v, %v", m, err)
	}
	f.change(func() { f.status.Self.CapMap = tailcfg.NodeCapMap{} })
	if m, err := measure("nas", "docs"); err != nil || m.Problem != protocol.DriveNotAllowed || f.requests() != "" {
		t.Errorf("no attribute: %+v, %v, asked for %q", m, err, f.requests())
	}
}

func TestDriveDownloadTree(t *testing.T) {
	f := newFakeDrive(t)
	download := func(tree protocol.DriveTree) protocol.DriveDownload {
		t.Helper()
		id, err := f.i.DriveDownload(protocol.DriveDownloadParams{Path: []string{"nas", "docs"}, Tree: &tree})
		if err != nil {
			t.Fatal(err)
		}
		return f.wait(t, id)
	}
	if d := download(protocol.DriveTree{Folders: 1}); d.State != protocol.DownloadDone || d.Tree.Folders != 1 || d.Saved == "" {
		t.Errorf("%+v with %+v", d, d.Tree)
	}
	if d := download(protocol.DriveTree{}); d.State != protocol.DownloadFailed || d.Saved != "" {
		t.Errorf("more than was agreed to: %+v", d)
	}
}
