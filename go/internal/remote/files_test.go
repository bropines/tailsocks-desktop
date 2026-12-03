package remote

import (
	"slices"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/remote/remotetest"
)

func TestFilesAndStorage(t *testing.T) {
	d, _, c := pairedDevice(t, func(d *remotetest.Device) {
		d.Full = true
		d.Files = true
		d.Waiting = []map[string]any{
			{"name": "photo.jpg", "size": 2048, "modTime": 1700000100},
			{"name": "../escape", "size": 10, "modTime": 1},
			{"name": ".hidden", "size": 10, "modTime": 1},
			{"name": "part.partial", "size": 10, "modTime": 1},
		}
		d.Roots = []map[string]any{
			{"kind": "primary", "name": "Internal storage", "path": "/storage/emulated/0", "free": 1000, "total": 5000},
			{"kind": "weird", "name": "USB\nDrive", "path": "/mnt/usb", "free": -4, "total": 2000},
			{"kind": "primary", "name": "Bad", "path": "../bad", "free": 1, "total": 1},
		}
		d.StorageLimited = true
		d.StoragePage = 3
		d.StorageEntries = map[string][]map[string]any{
			"/storage/emulated/0": {
				{"name": "Download", "dir": true, "size": 999, "time": 10},
				{"name": "clip.mp4", "dir": false, "size": 4096, "time": 20},
				{"name": ".nomedia", "dir": false, "size": 1, "time": 10},
				{"name": "notes.txt", "dir": false, "size": 55, "time": 30},
			},
		}
	})

	files, err := c.Files(t.Context(), device, remotetest.Token)
	if err != nil {
		t.Fatal(err)
	}
	wantFiles := []protocol.RemoteFile{{Name: "photo.jpg", Size: 2048, ModTime: 1700000100}}
	if !slices.Equal(files, wantFiles) {
		t.Fatalf("files: got %+v, want %+v", files, wantFiles)
	}

	// Roots listing, plus entry filtering & pagination.
	roots, err := c.Storage(t.Context(), remotetest.Token, protocol.RemoteStorageParams{Node: device})
	if err != nil || len(roots.Roots) != 2 || roots.Roots[1].Kind != "volume" || roots.Roots[1].Free != 0 {
		t.Fatalf("roots: %+v, %v", roots, err)
	}
	page1, err := c.Storage(t.Context(), remotetest.Token, protocol.RemoteStorageParams{Node: device, Path: "/storage/emulated/0"})
	if err != nil || !page1.Truncated || !page1.Limited || len(page1.Entries) != 2 || page1.NextOffset != 3 {
		t.Fatalf("page1: %+v, %v", page1, err)
	}
	if page1.Entries[0].Name != "Download" || !page1.Entries[0].Dir || page1.Entries[0].Size != 0 || page1.Entries[1].Name != "clip.mp4" {
		t.Fatalf("page1 entries: %+v", page1.Entries)
	}
	page2, err := c.Storage(t.Context(), remotetest.Token, protocol.RemoteStorageParams{Node: device, Path: "/storage/emulated/0", Offset: 3})
	if err != nil || page2.Truncated || len(page2.Entries) != 1 || page2.Entries[0].Name != "notes.txt" {
		t.Fatalf("page2: %+v, %v", page2, err)
	}
	d.Requests()

	// Invalid inputs are stopped locally without contacting the device.
	for _, bad := range []protocol.RemoteStorageParams{
		{Node: device, Path: "relative"},
		{Node: device, Path: "/storage/../etc"},
		{Node: device, Path: `/storage\bad`},
		{Node: device, Offset: 1},
		{Node: device, Path: "/storage/emulated/0", Offset: -1},
		{Node: device, Path: "/storage/emulated/0", Offset: maxStorageOffset + 1},
	} {
		_, err := c.Storage(t.Context(), remotetest.Token, bad)
		wantCode(t, bad.Path, err, protocol.RemoteBadValue, false)
	}
	if reqs := d.Requests(); len(reqs) != 0 {
		t.Fatalf("bad storage queries contacted device: %q", reqs)
	}

	// Lost answer on read-only Storage is unreachable, NOT Unknown.
	d.Do(func(d *remotetest.Device) { d.Script["POST /v1/storage/list"] = []remotetest.Reply{{}} })
	_, err = c.Storage(t.Context(), remotetest.Token, protocol.RemoteStorageParams{Node: device})
	wantCode(t, "storage list lost", err, protocol.RemoteUnreachable, false)

	// Files switch closed blocks storage, while waiting inbox still lists for guests.
	d.Do(func(d *remotetest.Device) { d.Files = false })
	_, err = c.Storage(t.Context(), remotetest.Token, protocol.RemoteStorageParams{Node: device})
	wantCode(t, "storage files closed", err, protocol.RemoteFilesClosed, false)
	d.Do(func(d *remotetest.Device) { d.Class = "guest"; d.Files = true })
	if _, err := c.Files(t.Context(), device, remotetest.Token); err != nil {
		t.Fatalf("guest inbox: %v", err)
	}
	_, err = c.Storage(t.Context(), remotetest.Token, protocol.RemoteStorageParams{Node: device})
	wantCode(t, "storage guest", err, protocol.RemoteForbidden, false)
}

func TestFileAndStorageChanges(t *testing.T) {
	d, _, c := pairedDevice(t, func(d *remotetest.Device) {
		d.Full = true
		d.Files = true
		d.Waiting = []map[string]any{
			{"name": "inbox.txt", "size": 100, "modTime": 1700000000},
			{"name": "keep.txt", "size": 200, "modTime": 1700000001},
		}
		d.Receive = map[string]any{"state": "needs_access", "folder": "Download/Custom", "reset": true, "free": 1000, "waiting": 2}
		d.StorageEntries = map[string][]map[string]any{
			"/storage/emulated/0": {
				{"name": "Movies", "dir": true, "size": 0, "time": 10},
				{"name": "film.mkv", "dir": false, "size": 1234, "time": 20},
			},
			"/storage/emulated/0/Movies": {},
		}
	})

	if _, err := c.Change(t.Context(), remotetest.Token, protocol.RemoteChangeParams{Node: device, What: protocol.RemoteDeleteFile, Key: "inbox.txt"}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Change(t.Context(), remotetest.Token, protocol.RemoteChangeParams{Node: device, What: protocol.RemoteSaveReceived}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Change(t.Context(), remotetest.Token, protocol.RemoteChangeParams{Node: device, What: protocol.RemoteResetReceive}); err != nil {
		t.Fatal(err)
	}
	out, err := c.Change(t.Context(), remotetest.Token, protocol.RemoteChangeParams{Node: device, What: protocol.RemoteFetchFile, Key: "/storage/emulated/0/film.mkv"})
	if err != nil || out.Fetch == nil || out.Fetch.ID != "f1" || out.Fetch.Name != "film.mkv" || out.Fetch.Size != 1234 || out.Fetch.State != "sending" {
		t.Fatalf("fetch: %+v, %v", out, err)
	}
	if _, err := c.Change(t.Context(), remotetest.Token, protocol.RemoteChangeParams{Node: device, What: protocol.RemoteAddShare, Key: "movies", Value: "/storage/emulated/0/Movies"}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Change(t.Context(), remotetest.Token, protocol.RemoteChangeParams{Node: device, What: protocol.RemoteRemoveShare, Key: "movies"}); err != nil {
		t.Fatal(err)
	}
	wantPosts(t, "files & shares mutations", d,
		`POST /v1/files/delete {"name":"inbox.txt"}`,
		`POST /v1/actions {"action":"save_received"}`,
		`POST /v1/actions {"action":"receive_folder_default"}`,
		`POST /v1/storage/send {"path":"/storage/emulated/0/film.mkv"}`,
		`POST /v1/shares/add {"name":"movies","path":"/storage/emulated/0/Movies"}`,
		`POST /v1/shares/remove {"name":"movies"}`,
	)

	// Lost answer on each mutating endpoint returns Unknown: true and is sent once.
	for _, tc := range []struct {
		route string
		p     protocol.RemoteChangeParams
	}{
		{"POST /v1/files/delete", protocol.RemoteChangeParams{Node: device, What: protocol.RemoteDeleteFile, Key: "keep.txt"}},
		{"POST /v1/actions", protocol.RemoteChangeParams{Node: device, What: protocol.RemoteSaveReceived}},
		{"POST /v1/actions", protocol.RemoteChangeParams{Node: device, What: protocol.RemoteResetReceive}},
		{"POST /v1/storage/send", protocol.RemoteChangeParams{Node: device, What: protocol.RemoteFetchFile, Key: "/storage/emulated/0/film.mkv"}},
		{"POST /v1/shares/add", protocol.RemoteChangeParams{Node: device, What: protocol.RemoteAddShare, Key: "movies", Value: "/storage/emulated/0/Movies"}},
		{"POST /v1/shares/remove", protocol.RemoteChangeParams{Node: device, What: protocol.RemoteRemoveShare, Key: "movies"}},
	} {
		d.Do(func(d *remotetest.Device) { d.Script[tc.route] = []remotetest.Reply{{}} })
		_, err := c.Change(t.Context(), remotetest.Token, tc.p)
		wantCode(t, tc.p.What+" lost", err, protocol.RemoteUnreachable, true)
		if got := posts(d); len(got) != 1 {
			t.Errorf("%s lost: sent %q, want 1 POST", tc.p.What, got)
		}
	}

	// Garbled 200 OK on storage_send also marks Unknown: true.
	d.Do(func(d *remotetest.Device) {
		d.Script["POST /v1/storage/send"] = []remotetest.Reply{{Status: 200, Body: `{"id":""}`}}
	})
	_, err = c.Change(t.Context(), remotetest.Token, protocol.RemoteChangeParams{Node: device, What: protocol.RemoteFetchFile, Key: "/storage/emulated/0/film.mkv"})
	wantCode(t, "fetch garbled", err, protocol.RemoteGarbled, true)
}
