package remote

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/remote/remotetest"
)

func parseStatus(t *testing.T, text string) *status {
	t.Helper()
	var s status
	if err := json.Unmarshal([]byte(text), &s); err != nil {
		t.Fatal(err)
	}
	return &s
}

// denied is why an op is denied, or "absent".
func denied(v *protocol.RemoteStatus, op string) string {
	at := slices.IndexFunc(v.Ops, func(o protocol.RemoteOp) bool { return o.Op == op })
	if at < 0 {
		return "absent"
	}
	return v.Ops[at].Denied
}

func TestStatusExample(t *testing.T) {
	want := &protocol.RemoteStatus{
		State: "Running", Version: "1.104.1", AppVersion: "4.11.0",
		ExitNode: &protocol.RemoteExitNode{ID: "nFRAexitCNTRL", Name: "exit-frankfurt", Place: "Frankfurt, Germany", Online: true},
		Class:    "owner", Left: -1, Level: "basic",
		Ops: []protocol.RemoteOp{
			{Op: "exit_node.set"}, {Op: "settings.set"}, {Op: "action"},
			{Op: "identify"}, {Op: "permission.request"},
			{Op: "files"}, {Op: "files.delete"}, {Op: "folders"},
		},
		Caps:  []string{"report", "permissions", "oneway", "suggest", "can", "device", "guard", "identify"},
		Model: "Xiaomi MiTV-MOOQ1", Android: "11", Mode: "proxy", KeyExpiry: 1799539200,
		Advertise: &protocol.RemoteAdvertise{ExitNode: true, Routes: []protocol.RemoteRoute{{Network: "192.168.5.0/24", Approved: true}}},
		Guard:     &protocol.RemoteGuard{ID: "g7Jk2", Key: "exit_node", Left: 42},
	}
	if got := parseStatus(t, remotetest.Status).view(); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

// What is new is left out, and what is not known is not guessed.
func TestStatusOfAnotherVersion(t *testing.T) {
	v := parseStatus(t, `{
		"backendState": "Running", "telemetry": {"cores": [1]},
		"you": {"class": "owner", "left": -9, "can": ["status", "teleport"]},
		"caps": ["can", "device", "files", "advertise", "holograms"], "level": "ultra", "files": "ajar",
		"device": {"model": "X\u0007‮", "mode": "warp", "keyExpiry": -1, "ram": 4096},
		"advertise": {"routes": [{"cidr": "nonsense"}]},
		"exitNode": {"id": "../x", "name": "y"}
	}`).view()
	want := &protocol.RemoteStatus{
		State: "Running", Class: "owner", Left: -1, Model: "X", Advertise: &protocol.RemoteAdvertise{},
		// "can" lists none of them.
		Ops: []protocol.RemoteOp{
			{Op: "exit_node.set", Denied: "forbidden"},
			{Op: "settings.set", Denied: "forbidden"},
			{Op: "action", Denied: "forbidden"},
			{Op: "files", Denied: "forbidden"},
			{Op: "files.delete", Denied: "forbidden"},
		},
		Caps: []string{"can", "device", "files", "advertise"},
	}
	if !reflect.DeepEqual(v, want) {
		t.Errorf("got %+v, want %+v", v, want)
	}

	// The first version says nothing about itself, so nothing new is believed.
	for class, other := range map[string]string{"owner": "", "guest": "forbidden"} {
		v := parseStatus(t, `{"you": {"class": "`+class+`", "can": ["settings.set"]}, "level": "full", "files": "open"}`).view()
		if v.Level != "" || v.Files != "" || v.Left != -1 {
			t.Errorf("%s: %+v", class, v)
		}
		for op, want := range map[string]string{
			"exit_node.set": "", "settings.set": other, "action": other,
			"identify": "absent", "diag.log": "absent", "diag.report": "absent",
		} {
			if got := denied(v, op); got != want {
				t.Errorf("%s of the first version, %s: %q, want %q", class, op, got, want)
			}
		}
	}

	// Long lists and texts have an end.
	long, err := json.Marshal(map[string]any{
		"you": map[string]any{"class": "owner", "left": int64(1) << 60}, "backendState": strings.Repeat("я", 999),
		"health": slices.Repeat([]string{strings.Repeat("x", 999)}, 99), "caps": []string{"advertise"},
		"advertise": map[string]any{"routes": slices.Repeat([]any{map[string]any{"cidr": "10.0.0.0/8"}}, 99)},
	})
	if err != nil {
		t.Fatal(err)
	}
	v = parseStatus(t, string(long)).view()
	if len(v.Health) != maxHealth || len(v.Health[0]) != 300 || len(v.Advertise.Routes) != maxRoutes || v.Left != maxSeconds || len([]rune(v.State)) != 32 {
		t.Errorf("%d warnings, %d networks, %d seconds, the state %q", len(v.Health), len(v.Advertise.Routes), v.Left, v.State)
	}
}

// Who may do what, with and without the device's own list.
func TestWhatIsAllowed(t *testing.T) {
	for _, class := range []string{"owner", "guest"} {
		for _, full := range []bool{false, true} {
			for _, files := range []bool{false, true} {
				d := &remotetest.Device{Node: device, Class: class, Full: full, Files: files, Paired: true}
				_, _, c := serve(t, d)
				v, err := c.Status(t.Context(), device, remotetest.Token)
				if err != nil {
					t.Fatal(err)
				}
				log, settings := "", ""
				switch {
				case class == "guest":
					log, settings = protocol.RemoteForbidden, protocol.RemoteForbidden
				case !files:
					log = protocol.RemoteFilesClosed
				case !full:
					log = protocol.RemoteNeedsFull
				}
				what := fmt.Sprint(class, ", full control ", full, ", files ", files)
				for op, want := range map[string]string{
					"exit_node.set": "", "identify": "", "settings.set": settings, "action": settings, "diag.log": log, "diag.report": log,
				} {
					if got := denied(v, op); got != want {
						t.Errorf("%s, %s: %q, want %q", what, op, got, want)
					}
				}
				// Without its list, the same follows from the class and the switches.
				s := parseStatus(t, `{"you": {"class": "`+class+`"}, "caps": ["can", "diag", "files"],
					"level": "`+map[bool]string{false: "basic", true: "full"}[full]+`", "files": "`+map[bool]string{false: "closed", true: "open"}[files]+`"}`)
				if got := denied(s.view(), "diag.log"); got != log {
					t.Errorf("%s, without a list: %q, want %q", what, got, log)
				}

				// What is denied is not even asked for.
				d.Requests()
				text, err := c.Text(t.Context(), device, remotetest.Token, true)
				asked := d.Requests()
				if log != "" {
					wantCode(t, what, err, log, false)
					if !slices.Equal(asked, []string{"GET /v1/status"}) {
						t.Errorf("%s: asked %q", what, asked)
					}
				} else if err != nil || !slices.Equal(text.Lines, []string{"one", "two[31m"}) || text.Hidden != 17 || len(asked) != 2 {
					t.Errorf("%s: %+v, %v, asked %q", what, text, err, asked)
				}
			}
		}
	}
	// Permissions and elevated guest rights from status.app / status.you.elevated.
	for _, class := range []string{"owner", "guest"} {
		d := &remotetest.Device{
			Node: device, Class: class, Paired: true,
			Permissions: []map[string]any{
				{"id": "storage", "state": "missing", "ask": true},
				{"id": "vpn", "state": "missing", "ask": true},
				{"id": "custom", "state": "missing", "ask": true},
				{"id": "notifications", "state": "granted", "ask": true},
				{"id": "battery", "state": "weird", "ask": true},
			},
			AskedPerm: map[string]any{"id": "storage", "result": "notified", "age": 12},
		}
		if class == "guest" {
			d.Elevated = map[string]any{"left": 900, "full": true, "noFiles": true}
		}
		_, _, c := serve(t, d)
		v, err := c.Status(t.Context(), device, remotetest.Token)
		if err != nil {
			t.Fatal(err)
		}
		wantPerms := []protocol.RemotePermission{
			{ID: "storage", State: "missing", Ask: class == "owner"},
			{ID: "notifications", State: "granted"},
			{ID: "battery", State: "unknown", Ask: class == "owner"},
			{ID: "vpn", State: "missing"}, // vpn is never askable
		}
		if !slices.Equal(v.Permissions, wantPerms) {
			t.Errorf("%s permissions: got %+v, want %+v", class, v.Permissions, wantPerms)
		}
		if v.Asked == nil || v.Asked.ID != "storage" || v.Asked.Result != "notified" || v.Asked.Age != 12 {
			t.Errorf("%s asked: %+v", class, v.Asked)
		}
		if class == "guest" && (v.RightsLeft != 900 || !v.RightsFull || !v.RightsNoFiles) {
			t.Errorf("guest elevated: %+v", v)
		}
	}
	d2 := &remotetest.Device{Node: device, Class: "owner", Full: true, Files: true, Paired: true}
	_, _, c := serve(t, d2)
	text, err := c.Text(t.Context(), device, remotetest.Token, false)
	if err != nil || !slices.Equal(text.Lines, []string{"--- TAILSOCKS DIAGNOSTICS ---", "Mode: proxy"}) {
		t.Errorf("the report: %+v, %v", text, err)
	}
	d2.Do(func(d *remotetest.Device) { d.First = true })
	_, err = c.Text(t.Context(), device, remotetest.Token, false)
	wantCode(t, "the first version", err, protocol.RemoteNotSupported, false)

	// Receive, saved, folders, folder_count and fetch in status: cleaned and
	// gated by class and the device's files switch.
	for _, tc := range []struct {
		name        string
		class       string
		full, files bool
		wantFolders bool
		wantReset   bool
	}{
		{"owner open", "owner", true, true, true, true},
		{"owner files closed", "owner", true, false, false, true},
		{"guest open", "guest", true, true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d3 := &remotetest.Device{
				Node: device, Class: tc.class, Full: tc.full, Files: tc.files, Paired: true,
				Receive: map[string]any{"state": "needs_access", "folder": "Download/Clip\nX", "reset": true, "free": -5, "waiting": 2},
				Saved: []map[string]any{
					{"name": "one.txt\x00", "size": 12, "time": 100, "folder": "Download/Taildrop"},
					{"name": "", "size": 5, "time": 101},
				},
				Shares: []map[string]any{
					{"name": "media", "path": "/storage/emulated/0/Movies"},
				},
				Fetch: map[string]any{"id": "f1", "name": "clip.mp4", "size": 42, "state": "sending", "age": 0},
			}
			_, _, c := serve(t, d3)
			v, err := c.Status(t.Context(), device, remotetest.Token)
			if err != nil {
				t.Fatal(err)
			}
			if v.Receive == nil || v.Receive.State != "needs_access" || v.Receive.Folder != "Download/ClipX" ||
				v.Receive.Free != -1 || v.Receive.Waiting != 2 || v.Receive.Reset != tc.wantReset {
				t.Errorf("receive: %+v", v.Receive)
			}
			if len(v.Saved) != 1 || v.Saved[0].Name != "one.txt" || v.Saved[0].Size != 12 {
				t.Errorf("saved: %+v", v.Saved)
			}
			if v.FolderCount != 1 || (len(v.Folders) > 0) != tc.wantFolders {
				t.Errorf("folders: count=%d folders=%+v", v.FolderCount, v.Folders)
			}
			if v.Fetch == nil || v.Fetch.ID != "f1" || v.Fetch.Name != "clip.mp4" || v.Fetch.State != "sending" {
				t.Errorf("fetch: %+v", v.Fetch)
			}
		})
	}
}

func TestStatusIsOfThisDevice(t *testing.T) {
	d, _, c := newDevice(t)
	d.Do(func(d *remotetest.Device) { d.Paired = true })
	for body, code := range map[string]string{
		`<html>`: protocol.RemoteGarbled,
		`{"nodeId":"nOTHER","you":{"class":"owner"}}`:        protocol.RemoteNotTailSocks,
		`{"nodeId":"` + device + `","you":{"class":"root"}}`: protocol.RemoteGarbled,
	} {
		d.Do(func(d *remotetest.Device) {
			d.Script["GET /v1/status"] = []remotetest.Reply{{Status: 200, Body: body}}
		})
		_, err := c.Status(t.Context(), device, remotetest.Token)
		wantCode(t, body, err, code, false)
	}
	_, err := c.Status(t.Context(), device, "another-token")
	wantCode(t, "another token", err, protocol.RemoteUnauthorized, false)
}
