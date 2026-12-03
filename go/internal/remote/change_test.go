package remote

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/remote/remotetest"
)

// The cases are from Android's remote_guard_test.go, remote_level_test.go and
// RemoteClientTest.kt.

func pairedDevice(t *testing.T, change func(d *remotetest.Device)) (*remotetest.Device, *tailnet, *Client) {
	t.Helper()
	d, n, c := newDevice(t)
	d.Do(func(d *remotetest.Device) {
		d.Paired = true
		change(d)
	})
	return d, n, c
}

func exitNodeTo(value, was string, guarded bool) protocol.RemoteChangeParams {
	return protocol.RemoteChangeParams{Node: device, What: protocol.RemoteSetExitNode, Value: value, Was: was, Guarded: guarded}
}

func settingTo(key, value, was string, guarded bool) protocol.RemoteChangeParams {
	return protocol.RemoteChangeParams{Node: device, What: protocol.RemoteSetSetting, Key: key, Value: value, Was: was, Guarded: guarded}
}

// posts are the requests since the last time that can change something.
func posts(d *remotetest.Device) []string {
	return slices.DeleteFunc(d.Requests(), func(s string) bool { return strings.HasPrefix(s, "GET ") })
}

func wantPosts(t *testing.T, what string, d *remotetest.Device, want ...string) {
	t.Helper()
	if got := posts(d); !slices.Equal(got, want) {
		t.Errorf("%s: sent %q, want %q", what, got, want)
	}
}

func TestGuardedChangeIsConfirmed(t *testing.T) {
	d, _, c := pairedDevice(t, func(*remotetest.Device) {})
	out, err := c.Change(t.Context(), remotetest.Token, exitNodeTo("nEXIT1", "", true))
	want := protocol.RemoteGuard{ID: "g1", Key: "exit_node", Left: 60, After: 5}
	if err != nil || out.Guard == nil || *out.Guard != want || out.Unguarded {
		t.Fatalf("got %+v, %v", out, err)
	}
	wantPosts(t, "the change", d, `POST /v1/exit-node {"id":"nEXIT1","guard":true}`)
	s, err := c.Status(t.Context(), device, remotetest.Token)
	if err != nil || s.Guard == nil || s.Guard.Left != 42 || s.Guard.After != 5 {
		t.Errorf("the status has %+v, %v", s, err)
	}

	err = c.Confirm(t.Context(), device, remotetest.Token, "g1")
	wantCode(t, "at once", err, protocol.RemoteTooEarly, false)
	if after := AsRefusal(err).After; after != 5 {
		t.Errorf("after %d", after)
	}
	d.Settle()
	wantCode(t, "another one", c.Confirm(t.Context(), device, remotetest.Token, "g2"), protocol.RemoteNoGuard, false)
	wantPosts(t, "what can't be confirmed", d)
	if err := c.Confirm(t.Context(), device, remotetest.Token, "g1"); err != nil {
		t.Error(err)
	}
	if got := d.Requests(); !slices.Equal(got, []string{"GET /v1/status", `POST /v1/confirm {"id":"g1"}`}) {
		t.Errorf("a confirmation sent %q", got)
	}
	wantCode(t, "once more", c.Confirm(t.Context(), device, remotetest.Token, "g1"), protocol.RemoteNoGuard, false)
	d.Revert()
	if got := d.Value("exit_node"); got != "nEXIT1" {
		t.Errorf("the exit node is %q", got)
	}
}

// Without a status after the change nothing is confirmed, and the device takes
// the change back.
func TestNothingIsConfirmedWithoutAnAnswer(t *testing.T) {
	for what, reply := range map[string]remotetest.Reply{
		"no answer":       {},
		"busy":            {Status: 503, Body: `{"error":"unavailable"}`},
		"another device":  {Status: 200, Body: `{"nodeId":"nOTHER","you":{"class":"owner"},"guard":{"id":"g1","left":42}}`},
		"no such change":  {Status: 200, Body: `{"nodeId":"` + device + `","you":{"class":"owner"}}`},
		"the time is up":  {Status: 200, Body: `{"nodeId":"` + device + `","you":{"class":"owner"},"guard":{"id":"g1","left":0}}`},
		"it is too early": {Status: 200, Body: `{"nodeId":"` + device + `","you":{"class":"owner"},"guard":{"id":"g1","left":42,"after":3}}`},
	} {
		d, _, c := pairedDevice(t, func(*remotetest.Device) {})
		if _, err := c.Change(t.Context(), remotetest.Token, settingTo("tun_mode", "true", "false", true)); err != nil {
			t.Fatal(err)
		}
		wantPosts(t, "always guarded", d, `POST /v1/settings {"key":"tun_mode","value":"true"}`)
		d.Settle()
		d.Do(func(d *remotetest.Device) { d.Script["GET /v1/status"] = []remotetest.Reply{reply} })
		err := c.Confirm(t.Context(), device, remotetest.Token, "g1")
		if err == nil || AsRefusal(err).Unknown {
			t.Errorf("%s: %v", what, err)
		}
		wantPosts(t, what, d)
		d.Revert()
		if got := d.Value("tun_mode"); got != "false" {
			t.Errorf("%s: the mode is %q", what, got)
		}
	}
	// Whether a confirmation arrived is not known without its answer.
	d, _, c := pairedDevice(t, func(d *remotetest.Device) { d.Script["POST /v1/confirm"] = []remotetest.Reply{{}} })
	if _, err := c.Change(t.Context(), remotetest.Token, exitNodeTo("nEXIT1", "", true)); err != nil {
		t.Fatal(err)
	}
	d.Settle()
	posts(d)
	wantCode(t, "a lost confirmation", c.Confirm(t.Context(), device, remotetest.Token, "g1"), protocol.RemoteUnreachable, true)
	wantPosts(t, "a lost confirmation", d, `POST /v1/confirm {"id":"g1"}`)
}

func TestOneGuardedChangeAtATime(t *testing.T) {
	d, _, c := pairedDevice(t, func(*remotetest.Device) {})
	change := func(p protocol.RemoteChangeParams) (protocol.RemoteChanged, error) {
		return c.Change(t.Context(), remotetest.Token, p)
	}
	if _, err := change(exitNodeTo("nEXIT1", "", true)); err != nil {
		t.Fatal(err)
	}
	_, err := change(settingTo("accept_dns", "true", "false", true))
	wantCode(t, "another setting", err, protocol.RemoteGuardPending, false)
	if d.Value("accept_dns") != "false" {
		t.Error("it was changed")
	}
	if out, err := change(exitNodeTo("nEXIT2", "nEXIT1", true)); err != nil || out.Guard == nil || out.Guard.ID != "g2" {
		t.Errorf("the same one again: %+v, %v", out, err)
	}
	d.Revert()
	if got := d.Value("exit_node"); got != "" {
		t.Errorf("it went back to %q, not to the value before both", got)
	}
}

// A lost or a strange answer is not "no": it may have been done, and it is
// never asked for again.
func TestChangeWithoutAClearAnswer(t *testing.T) {
	for _, r := range []struct {
		reply remotetest.Reply
		code  string
	}{
		{remotetest.Reply{}, protocol.RemoteUnreachable},
		{remotetest.Reply{Status: 200, Body: "<html>"}, protocol.RemoteGarbled},
		{remotetest.Reply{Status: 500, Body: `{"error":"failed"}`}, protocol.RemoteFailed},
		{remotetest.Reply{Status: 502, Body: `{"error":"failed"}`}, protocol.RemoteGarbled},
	} {
		d, _, c := pairedDevice(t, func(d *remotetest.Device) { d.Script["POST /v1/settings"] = []remotetest.Reply{r.reply} })
		_, err := c.Change(t.Context(), remotetest.Token, settingTo("accept_dns", "true", "false", true))
		wantCode(t, r.reply.Body, err, r.code, true)
		wantPosts(t, r.reply.Body, d, `POST /v1/settings {"key":"accept_dns","value":"true","guard":true}`)
	}

	// The device's app has not answered, but the guard is there in any case.
	_, _, c := pairedDevice(t, func(d *remotetest.Device) { d.Pending = true })
	out, err := c.Change(t.Context(), remotetest.Token, exitNodeTo("nEXIT1", "", true))
	wantCode(t, "pending", err, protocol.RemotePending, true)
	if out.Guard == nil || out.Guard.ID != "g1" || out.Unguarded {
		t.Errorf("pending: %+v", out)
	}

	// Nobody may believe that a change goes back if it does not.
	_, _, c = pairedDevice(t, func(d *remotetest.Device) { d.Unarmed = true })
	out, err = c.Change(t.Context(), remotetest.Token, exitNodeTo("nEXIT1", "", true))
	if err != nil || out.Guard != nil || !out.Unguarded {
		t.Errorf("without a guard: %+v, %v", out, err)
	}
	// An empty answer is a plain yes.
	_, _, c = pairedDevice(t, func(d *remotetest.Device) {
		d.Script["POST /v1/settings"] = []remotetest.Reply{{Status: 200}}
	})
	if out, err = c.Change(t.Context(), remotetest.Token, settingTo("auto_start", "true", "false", false)); err != nil || out.Unguarded {
		t.Errorf("an empty answer: %+v, %v", out, err)
	}
}

// What the user was told has changed meanwhile, or can't be: nothing is sent.
func TestChangeThatWouldBeAnother(t *testing.T) {
	for _, c := range []struct {
		what   string
		p      protocol.RemoteChangeParams
		change func(d *remotetest.Device)
		code   string
	}{
		{"another exit node", exitNodeTo("nEXIT1", "nEXIT2", true), nil, protocol.RemoteStale},
		{"another value", settingTo("accept_dns", "true", "true", true), nil, protocol.RemoteStale},
		{"a guard that was not told", exitNodeTo("nEXIT1", "", false), nil, protocol.RemoteStale},
		{"a guard that isn't there", exitNodeTo("nEXIT1", "", true), func(d *remotetest.Device) { d.First = true }, protocol.RemoteStale},
		{"the same of a setting", settingTo("accept_dns", "true", "false", true), func(d *remotetest.Device) { d.First = true }, protocol.RemoteStale},
		{"a guard that a setting never has", settingTo("auto_start", "true", "false", true), nil, protocol.RemoteStale},
		{"not a device", exitNodeTo("../x", "", true), nil, protocol.RemoteBadValue},
		{"not a switch's", settingTo("accept_dns", "maybe", "false", true), nil, protocol.RemoteBadValue},
		{"a default route", settingTo("advertise_routes", "0.0.0.0/0", "", false), func(d *remotetest.Device) { d.Full = true }, protocol.RemoteBadValue},
		{"an unknown setting", settingTo("root_mode", "true", "false", false), nil, protocol.RemoteNotSupported},
		{"not in the first version", settingTo("tun_mode", "true", "false", true), func(d *remotetest.Device) { d.First = true }, protocol.RemoteNotSupported},
		{"a guest", settingTo("accept_dns", "true", "false", true), func(d *remotetest.Device) { d.Class = "guest" }, protocol.RemoteForbidden},
		{"needs full control", settingTo("advertise_exit_node", "true", "false", false), nil, protocol.RemoteNeedsFull},
		{"a list that can only be cleared", settingTo("advertise_routes", "10.0.0.0/8", "", false), nil, protocol.RemoteNeedsFull},
		{"the files are closed", settingTo("taildrive_enabled", "true", "false", false), func(d *remotetest.Device) { d.Full = true }, protocol.RemoteFilesClosed},
		{"only on there", settingTo("full_control", "true", "false", false), nil, protocol.RemoteLocalOnly},
		{"an unknown change", protocol.RemoteChangeParams{Node: device, What: "stop"}, nil, protocol.RemoteNotSupported},
		{"a restart by a guest", protocol.RemoteChangeParams{Node: device, What: protocol.RemoteReconnect}, func(d *remotetest.Device) { d.Class = "guest" }, protocol.RemoteForbidden},
		{"reconnect relays by a guest", protocol.RemoteChangeParams{Node: device, What: protocol.RemoteReconnectRelays}, func(d *remotetest.Device) { d.Class = "guest" }, protocol.RemoteForbidden},
		{"reconnect relays in the first version", protocol.RemoteChangeParams{Node: device, What: protocol.RemoteReconnectRelays}, func(d *remotetest.Device) { d.First = true }, protocol.RemoteNotSupported},
		{"ask vpn permission", protocol.RemoteChangeParams{Node: device, What: protocol.RemoteAskPermission, Key: "vpn"}, nil, protocol.RemoteBadValue},
		{"ask unknown permission", protocol.RemoteChangeParams{Node: device, What: protocol.RemoteAskPermission, Key: "camera"}, nil, protocol.RemoteBadValue},
		{"permission by a guest", protocol.RemoteChangeParams{Node: device, What: protocol.RemoteAskPermission, Key: "storage"}, func(d *remotetest.Device) { d.Class = "guest" }, protocol.RemoteForbidden},
		{"permission in the first version", protocol.RemoteChangeParams{Node: device, What: protocol.RemoteAskPermission, Key: "storage"}, func(d *remotetest.Device) { d.First = true }, protocol.RemoteNotSupported},
		{"elevate bad length", protocol.RemoteChangeParams{Node: device, What: protocol.RemoteAskFullRights, Value: "123"}, func(d *remotetest.Device) { d.Class = "guest" }, protocol.RemoteBadValue},
		{"elevate as owner", protocol.RemoteChangeParams{Node: device, What: protocol.RemoteAskFullRights, Value: "3600"}, nil, protocol.RemoteForbidden},
		{"elevate when disabled", protocol.RemoteChangeParams{Node: device, What: protocol.RemoteAskFullRights, Value: "3600"}, func(d *remotetest.Device) { d.Class, d.NoElevation = "guest", true }, protocol.RemoteForbidden},
		{"elevate when already elevated", protocol.RemoteChangeParams{Node: device, What: protocol.RemoteAskFullRights, Value: "3600"}, func(d *remotetest.Device) { d.Class, d.Elevated = "guest", map[string]any{"left": 60} }, protocol.RemoteForbidden},
		{"elevate in the first version", protocol.RemoteChangeParams{Node: device, What: protocol.RemoteAskFullRights, Value: "3600"}, func(d *remotetest.Device) { d.Class, d.First = "guest", true }, protocol.RemoteNotSupported},
		{"identify in the first version", protocol.RemoteChangeParams{Node: device, What: protocol.RemoteIdentify}, func(d *remotetest.Device) { d.First = true }, protocol.RemoteNotSupported},
		{"delete invalid file", protocol.RemoteChangeParams{Node: device, What: protocol.RemoteDeleteFile, Key: "../x"}, nil, protocol.RemoteBadValue},
		{"delete hidden file", protocol.RemoteChangeParams{Node: device, What: protocol.RemoteDeleteFile, Key: ".secret"}, nil, protocol.RemoteBadValue},
		{"delete partial file", protocol.RemoteChangeParams{Node: device, What: protocol.RemoteDeleteFile, Key: "a.partial"}, nil, protocol.RemoteBadValue},
		{"delete file by guest", protocol.RemoteChangeParams{Node: device, What: protocol.RemoteDeleteFile, Key: "a.txt"}, func(d *remotetest.Device) { d.Class = "guest" }, protocol.RemoteForbidden},
		{"save_received by guest", protocol.RemoteChangeParams{Node: device, What: protocol.RemoteSaveReceived}, func(d *remotetest.Device) { d.Class = "guest" }, protocol.RemoteForbidden},
		{"save_received in the first version", protocol.RemoteChangeParams{Node: device, What: protocol.RemoteSaveReceived}, func(d *remotetest.Device) { d.First = true }, protocol.RemoteNotSupported},
		{"reset receive by guest", protocol.RemoteChangeParams{Node: device, What: protocol.RemoteResetReceive}, func(d *remotetest.Device) { d.Class = "guest" }, protocol.RemoteForbidden},
		{"reset receive in the first version", protocol.RemoteChangeParams{Node: device, What: protocol.RemoteResetReceive}, func(d *remotetest.Device) { d.First = true }, protocol.RemoteNotSupported},
		{"storage_send bad path", protocol.RemoteChangeParams{Node: device, What: protocol.RemoteFetchFile, Key: "relative/file"}, func(d *remotetest.Device) { d.Full, d.Files = true, true }, protocol.RemoteBadValue},
		{"storage_send by guest", protocol.RemoteChangeParams{Node: device, What: protocol.RemoteFetchFile, Key: "/storage/emulated/0/a.txt"}, func(d *remotetest.Device) { d.Class, d.Full, d.Files = "guest", true, true }, protocol.RemoteForbidden},
		{"storage_send basic", protocol.RemoteChangeParams{Node: device, What: protocol.RemoteFetchFile, Key: "/storage/emulated/0/a.txt"}, func(d *remotetest.Device) { d.Files = true }, protocol.RemoteNeedsFull},
		{"storage_send files closed", protocol.RemoteChangeParams{Node: device, What: protocol.RemoteFetchFile, Key: "/storage/emulated/0/a.txt"}, func(d *remotetest.Device) { d.Full = true }, protocol.RemoteFilesClosed},
		{"storage_send in the first version", protocol.RemoteChangeParams{Node: device, What: protocol.RemoteFetchFile, Key: "/storage/emulated/0/a.txt"}, func(d *remotetest.Device) { d.First, d.Full, d.Files = true, true, true }, protocol.RemoteNotSupported},
		{"share_add bad name", protocol.RemoteChangeParams{Node: device, What: protocol.RemoteAddShare, Key: "bad-name!", Value: "/storage/emulated/0/Music"}, func(d *remotetest.Device) { d.Full, d.Files = true, true }, protocol.RemoteBadValue},
		{"share_add bad path", protocol.RemoteChangeParams{Node: device, What: protocol.RemoteAddShare, Key: "music", Value: "/storage/../etc"}, func(d *remotetest.Device) { d.Full, d.Files = true, true }, protocol.RemoteBadValue},
		{"share_add basic", protocol.RemoteChangeParams{Node: device, What: protocol.RemoteAddShare, Key: "music", Value: "/storage/emulated/0/Music"}, func(d *remotetest.Device) { d.Files = true }, protocol.RemoteNeedsFull},
		{"share_add files closed", protocol.RemoteChangeParams{Node: device, What: protocol.RemoteAddShare, Key: "music", Value: "/storage/emulated/0/Music"}, func(d *remotetest.Device) { d.Full = true }, protocol.RemoteFilesClosed},
		{"share_remove bad name", protocol.RemoteChangeParams{Node: device, What: protocol.RemoteRemoveShare, Key: "a/b"}, func(d *remotetest.Device) { d.Files = true }, protocol.RemoteBadValue},
		{"share_remove files closed", protocol.RemoteChangeParams{Node: device, What: protocol.RemoteRemoveShare, Key: "music"}, nil, protocol.RemoteFilesClosed},
	} {
		d, _, client := pairedDevice(t, func(d *remotetest.Device) {
			if c.change != nil {
				c.change(d)
			}
		})
		_, err := client.Change(t.Context(), remotetest.Token, c.p)
		wantCode(t, c.what, err, c.code, false)
		wantPosts(t, c.what, d)
	}
}

func TestChangesWithoutAGuard(t *testing.T) {
	// The first version takes any new field for an error.
	d, _, c := pairedDevice(t, func(d *remotetest.Device) { d.First = true })
	for _, p := range []protocol.RemoteChangeParams{exitNodeTo("nEXIT1", "", false), settingTo("accept_dns", "true", "false", false)} {
		if out, err := c.Change(t.Context(), remotetest.Token, p); err != nil || out != (protocol.RemoteChanged{}) {
			t.Errorf("%s: %+v, %v", p.What, out, err)
		}
	}
	wantPosts(t, "the first version", d, `POST /v1/exit-node {"id":"nEXIT1"}`, `POST /v1/settings {"key":"accept_dns","value":"true"}`)

	d, _, c = pairedDevice(t, func(d *remotetest.Device) { d.Full = true })
	p := settingTo("advertise_routes", " 10.1.2.3/8, 10.0.0.0/8\n192.168.5.0/24", "", false)
	if _, err := c.Change(t.Context(), remotetest.Token, p); err != nil {
		t.Error(err)
	}
	if _, err := c.Change(t.Context(), remotetest.Token, protocol.RemoteChangeParams{Node: device, What: protocol.RemoteReconnect}); err != nil {
		t.Error(err)
	}
	if _, err := c.Change(t.Context(), remotetest.Token, protocol.RemoteChangeParams{Node: device, What: protocol.RemoteReconnectRelays}); err != nil {
		t.Error(err)
	}
	out, err := c.Change(t.Context(), remotetest.Token, protocol.RemoteChangeParams{Node: device, What: protocol.RemoteIdentify})
	if err != nil || out.Shown != "waiting" {
		t.Errorf("identify: %+v, %v", out, err)
	}
	wantPosts(t, "full control", d, `POST /v1/settings {"key":"advertise_routes","value":"10.0.0.0/8,192.168.5.0/24"}`,
		`POST /v1/actions {"action":"reconnect"}`, `POST /v1/actions {"action":"reconnect_relays"}`, "POST /v1/identify {}")

	// A refusal or lost answer on reconnect_relays is not repeated.
	d.Do(func(d *remotetest.Device) { d.RelaysErr = "relays are busy" })
	_, err = c.Change(t.Context(), remotetest.Token, protocol.RemoteChangeParams{Node: device, What: protocol.RemoteReconnectRelays})
	wantCode(t, "relays refused", err, protocol.RemoteRefused, false)
	d.Do(func(d *remotetest.Device) {
		d.RelaysErr = ""
		d.Script["POST /v1/actions"] = []remotetest.Reply{{}}
	})
	_, err = c.Change(t.Context(), remotetest.Token, protocol.RemoteChangeParams{Node: device, What: protocol.RemoteReconnectRelays})
	wantCode(t, "relays lost", err, protocol.RemoteUnreachable, true)
	wantPosts(t, "relays once each", d, `POST /v1/actions {"action":"reconnect_relays"}`, `POST /v1/actions {"action":"reconnect_relays"}`)

	// Permission request: shown, refused, or lost answer (sent once).
	out, err = c.Change(t.Context(), remotetest.Token, protocol.RemoteChangeParams{Node: device, What: protocol.RemoteAskPermission, Key: "storage"})
	if err != nil || out.Shown != "shown" {
		t.Errorf("permission: %+v, %v", out, err)
	}
	d.Do(func(d *remotetest.Device) {
		d.Script["POST /v1/permissions/request"] = []remotetest.Reply{{}, {Status: 409, Body: `{"error":"refused","message":"no page"}`}}
	})
	_, err = c.Change(t.Context(), remotetest.Token, protocol.RemoteChangeParams{Node: device, What: protocol.RemoteAskPermission, Key: "notifications"})
	wantCode(t, "permission lost", err, protocol.RemoteUnreachable, true)
	_, err = c.Change(t.Context(), remotetest.Token, protocol.RemoteChangeParams{Node: device, What: protocol.RemoteAskPermission, Key: "notifications"})
	wantCode(t, "permission refused", err, protocol.RemoteRefused, false)
	wantPosts(t, "permission once each", d,
		`POST /v1/permissions/request {"permission":"storage"}`,
		`POST /v1/permissions/request {"permission":"notifications"}`,
		`POST /v1/permissions/request {"permission":"notifications"}`,
	)

	// Guest asking for full rights: notified, refused, or lost answer (sent once).
	_, _, guest := pairedDevice(t, func(d *remotetest.Device) { d.Class = "guest" })
	out, err = guest.Change(t.Context(), remotetest.Token, protocol.RemoteChangeParams{Node: device, What: protocol.RemoteAskFullRights, Value: "3600"})
	if err != nil || out.Shown != "notified" {
		t.Errorf("elevate: %+v, %v", out, err)
	}
	_, _, guestLost := pairedDevice(t, func(d *remotetest.Device) {
		d.Class = "guest"
		d.Script["POST /v1/elevate/request"] = []remotetest.Reply{{}, {Status: 429, Body: `{"error":"slow_down"}`}}
	})
	_, err = guestLost.Change(t.Context(), remotetest.Token, protocol.RemoteChangeParams{Node: device, What: protocol.RemoteAskFullRights, Value: "0"})
	wantCode(t, "elevate lost", err, protocol.RemoteUnreachable, true)
	_, err = guestLost.Change(t.Context(), remotetest.Token, protocol.RemoteChangeParams{Node: device, What: protocol.RemoteAskFullRights, Value: "900"})
	wantCode(t, "elevate slow_down", err, protocol.RemoteSlowDown, false)
}

func TestChoices(t *testing.T) {
	d, _, c := pairedDevice(t, func(*remotetest.Device) {})
	d.Set("auto_start", "true")
	d.Set("taildrive_enabled", "true")
	d.Set("exit_node", "nGONE") // it is not in the tailnet any more
	p, err := c.Choices(t.Context(), device, remotetest.Token)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Guarded || len(p.ExitNodes) != 2 || !p.ExitNodes[0].Suggested || p.Current == nil || p.Current.ID != "nGONE" {
		t.Errorf("got %+v", p)
	}
	if _, err := c.Change(t.Context(), remotetest.Token, exitNodeTo("", "nGONE", true)); err != nil {
		t.Errorf("leaving an exit node that is gone: %v", err)
	}
	got := map[string]string{}
	for _, s := range p.Settings {
		got[s.Key] = strings.TrimSpace(fmt.Sprint(s.Value, " ", s.Lock, map[bool]string{true: " one-way"}[s.OneWay],
			map[bool]string{true: " clear"}[s.ClearOnly], map[bool]string{true: " guarded"}[s.Guarded]))
	}
	for key, want := range map[string]string{
		"accept_dns":          "false  guarded",
		"tun_mode":            "false  guarded",
		"auto_reconnect":      "false  one-way",
		"auto_start":          "true off_at_device",
		"advertise_exit_node": "false needs_full",
		"advertise_routes":    "one-way clear",
		"taildrive_enabled":   "true files_closed",
		"full_control":        "false on_at_device",
	} {
		if got[key] != want {
			t.Errorf("%s: %q, want %q", key, got[key], want)
		}
	}
	if len(got) != len(settings) {
		t.Errorf("%d settings: %v", len(got), got)
	}

	// Rows that we have no words for are left out, and one that the device
	// could not read is neither on nor off.
	d.Do(func(d *remotetest.Device) {
		d.Script["GET /v1/settings"] = []remotetest.Reply{{Status: 200, Body: `{"settings":[
			{"key":"warp_drive","kind":"bool","writable":true,"value":"true"},
			{"key":"accept_routes","kind":"dial","writable":true,"value":"7"},
			{"key":"tun_mode","kind":"bool","writable":true,"value":"","error":"unavailable"},
			{"key":"accept_dns","kind":"bool","writable":true,"value":"1"},
			{"key":"exit_node_lan_access","kind":"bool","writable":false,"value":"true"}
		]}`}}
	})
	p, err = c.Choices(t.Context(), device, remotetest.Token)
	want := []protocol.RemoteSetting{
		{Key: "accept_dns", Kind: "bool", Lock: "unknown"},
		{Key: "exit_node_lan_access", Kind: "bool", Value: "true", Lock: "read_only"},
		{Key: "tun_mode", Kind: "bool", Lock: "unknown"},
	}
	if err != nil || !slices.Equal(p.Settings, want) {
		t.Errorf("got %+v, %v", p.Settings, err)
	}

	for _, class := range []string{"owner", "guest"} {
		_, _, c := pairedDevice(t, func(d *remotetest.Device) { d.First, d.Class = true, class })
		p, err := c.Choices(t.Context(), device, remotetest.Token)
		if err != nil || p.Guarded || len(p.Settings) != 3 {
			t.Errorf("the first version: %+v, %v", p, err)
		}
		for _, s := range p.Settings {
			if s.Guarded || (s.Lock == protocol.RemoteLockOwnerOnly) != (class == "guest") {
				t.Errorf("the first version for the %s: %+v", class, s)
			}
		}
	}
}

func TestNetworks(t *testing.T) {
	for text, want := range map[string]string{
		"192.168.5.0/24, 10.0.0.0/8": "192.168.5.0/24,10.0.0.0/8",
		"fd7a:115c:a1e0::/48":        "fd7a:115c:a1e0::/48",
		"10.1.1.1/8,10.0.0.0/8":      "10.0.0.0/8",
		"  ":                         "",
	} {
		if got, ok := networks(text); !ok || got != want {
			t.Errorf("%q: %q, %v", text, got, ok)
		}
	}
	many := make([]string, 17)
	for n := range many {
		many[n] = fmt.Sprintf("10.%d.0.0/16", n)
	}
	for _, text := range []string{
		"192.168.5.0", "192.168.5.0/33", "0.0.0.0/0", "::/0", "router/24", strings.Join(many, ","), strings.Repeat(" ", 1025),
	} {
		if got, ok := networks(text); ok {
			t.Errorf("%q: %q", text, got)
		}
	}
}
