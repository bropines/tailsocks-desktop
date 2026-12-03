package supervisor

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/remote/remotetest"
)

func TestRemoteStatus(t *testing.T) {
	r := newRemoteRig(t)
	refusedWith(t, "not paired", r.i.RemoteStatus(t.Context(), tv).Refused, protocol.RemoteNotPaired)
	if r.device.Requests() != nil {
		t.Error("a device was asked without a pairing")
	}
	r.pair(t)
	r.i.op.Lock() // an operation such as a login does not stop it
	defer r.i.op.Unlock()
	got := r.i.RemoteStatus(t.Context(), tv)
	if got.Refused != nil || got.Status == nil || got.Status.Class != "owner" || got.Status.Model != "Example TV" {
		t.Fatalf("got %+v, %+v", got.Status, got.Refused)
	}
	text := r.i.RemoteText(t.Context(), protocol.RemoteTextParams{Node: tv, Log: true})
	refusedWith(t, "the files are closed", text.Refused, protocol.RemoteFilesClosed)
	r.device.Do(func(d *remotetest.Device) { d.Full, d.Files = true, true })
	text = r.i.RemoteText(t.Context(), protocol.RemoteTextParams{Node: tv, Log: true})
	if text.Refused != nil || len(text.Lines) != 2 || text.Hidden != 17 {
		t.Errorf("the log: %+v, %+v", text, text.Refused)
	}
	asked := r.device.Requests()
	if want := []string{"GET /v1/status", "GET /v1/status", "GET /v1/status", "GET /v1/diag/log"}; !slices.Equal(asked, want) {
		t.Errorf("asked %q", asked)
	}
	b, err := json.Marshal([]any{got, text, r.i.View()})
	if err != nil || strings.Contains(string(b)+r.log(), remotetest.Token) {
		t.Errorf("the token is in an answer or the log: %v", err)
	}

	r.device.Do(func(d *remotetest.Device) {
		d.Waiting = []map[string]any{{"name": "a.txt", "size": 7, "modTime": 123}}
		d.Roots = []map[string]any{{"kind": "primary", "name": "Internal", "path": "/storage/emulated/0", "free": 10, "total": 20}}
	})
	files := r.i.RemoteFiles(t.Context(), tv)
	if files.Refused != nil || len(files.Files) != 1 || files.Files[0].Name != "a.txt" {
		t.Errorf("files: %+v, %+v", files, files.Refused)
	}
	st := r.i.RemoteStorage(t.Context(), protocol.RemoteStorageParams{Node: tv})
	if st.Refused != nil || len(st.Roots) != 1 || st.Roots[0].Path != "/storage/emulated/0" {
		t.Errorf("storage: %+v, %+v", st, st.Refused)
	}
}

// A token that the device does not accept is never sent again. Every other
// refusal keeps it.
func TestRemoteTokenAfterARefusal(t *testing.T) {
	for _, c := range []struct {
		reply remotetest.Reply
		until time.Duration // the pairing, or 0 for an owner's
		code  string
		left  int
	}{
		{remotetest.Reply{Status: http.StatusUnauthorized}, 0, protocol.RemoteUnauthorized, 0},
		{remotetest.Reply{Status: http.StatusUnauthorized}, time.Hour, protocol.RemoteUnauthorized, 0},
		{remotetest.Reply{Status: http.StatusUnauthorized}, -time.Hour, protocol.RemoteExpired, 0},
		{remotetest.Reply{Status: http.StatusServiceUnavailable}, 0, protocol.RemoteUnavailable, 1},
		{remotetest.Reply{Status: http.StatusForbidden}, -time.Hour, protocol.RemoteForbidden, 1},
		{remotetest.Reply{}, 0, protocol.RemoteUnreachable, 1},
	} {
		r := newRemoteRig(t)
		r.pair(t)
		tailnet, err := r.i.remoteTailnet(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		record, err := r.i.pairings.Get(tv, tailnet.id)
		if err != nil {
			t.Fatal(err)
		}
		if c.until != 0 {
			record.Until = time.Now().Add(c.until).Unix()
		}
		if err := r.i.pairings.Put(record); err != nil {
			t.Fatal(err)
		}
		r.device.Do(func(d *remotetest.Device) { d.Script["GET /v1/status"] = []remotetest.Reply{c.reply} })
		refusedWith(t, c.code, r.i.RemoteStatus(t.Context(), tv).Refused, c.code)
		if n := r.i.View().RemotePaired; n != c.left {
			t.Errorf("%s: %d pairings are left, want %d", c.code, n, c.left)
		}
	}
}
