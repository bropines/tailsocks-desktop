package server

import (
	"errors"
	"io/fs"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/tunservice"
)

// Whatever TUN can do to the layer's connections is another way, and what
// cannot be read is not known.
func TestAdminKnowsTheWayOfTUN(t *testing.T) {
	if way, known := (adminHost{&Server{}}).TUNWay(t.Context()); way == "" || !known {
		t.Errorf("without TUN: %q, %v", way, known)
	}
	n, a := newTestNode(t)
	a.loggedIn("http://home.lan")
	status := working()
	host := &fakeTUN{user: "1000", answer: func(tunservice.Request) string {
		return says(tunservice.Response{Status: status})
	}}
	n.service = &tun{host}
	h := adminHost{&Server{tunNode: n}}
	ways := map[string]string{}
	another := func(what string) {
		t.Helper()
		way, known := h.TUNWay(t.Context())
		if was, ok := ways[way]; ok || !known {
			t.Errorf("%s: %q, %v, like %q", what, way, known, was)
		}
		ways[way] = what
	}
	unknown := func(what string) {
		t.Helper()
		if way, known := h.TUNWay(t.Context()); known {
			t.Errorf("%s: %q", what, way)
		}
	}
	another("TUN is on")
	a.prefs.ExitNodeID = "nOnline"
	another("an exit node")
	a.prefs.ExitNodeID = "nOther"
	another("another exit node")
	status.KillSwitch = !status.KillSwitch
	another("the kill switch")
	status.Block = map[string]string{"on": "off", "off": "on"}[status.Block]
	another("the block")
	status.Block = "a new one"
	unknown("another block")
	status.Block = "off"
	a.fail["GET /prefs"], a.fail["GET /status"] = "the reason", "the reason"
	unknown("the exit node")
	status.Enabled, status.State = false, "stopped"
	another("TUN is off")
	status.Enabled, status.Owner = true, "1001"
	unknown("the TUN of another user")
	host.dialErr = errors.New("refused")
	unknown("a busy service")
	host.dialErr = fs.ErrNotExist
	another("no service")
}

// Every client hears about the checks of a profile. The first one would come
// after hours, so this sends nothing. A new layer has no yes.
func TestAdminChecksAreInTheSnapshot(t *testing.T) {
	root := tempRoot(t)
	l := start(t, root)
	c := connect(t, root)
	var profiles protocol.AdminProfiles
	c.must(protocol.MethodAdminProfileSave, protocol.AdminProfileParams{
		Name: "Test", Kind: protocol.AdminHeadscale, URL: "http://127.0.0.1:1",
	}, &profiles)
	id := profiles.Profiles[0].ID
	on := protocol.AdminChecksParams{Profile: id, On: true}
	c.wantCode(protocol.CodeAdminNoSecret, protocol.MethodAdminChecks, on)
	c.must(protocol.MethodAdminSecret, protocol.AdminSecretParams{Profile: id, Secret: "hskey-api-example"}, nil)

	waits := func(count int) {
		t.Helper()
		for limit := time.Now().Add(30 * time.Second); len(c.snap.Admin) != count; {
			if _, more := c.read(limit); !more {
				t.Fatalf("not %d: %+v", count, c.snap.Admin)
			}
		}
	}
	c.must(protocol.MethodAdminChecks, on, &profiles)
	if state := profiles.Profiles[0].Checks; state == nil || state.Stopped != "" || state.Next < time.Now().Add(5*time.Hour).Unix() {
		t.Errorf("%+v", state)
	}
	waits(1)
	if found := c.snap.Admin[0]; found != (protocol.AdminFound{Profile: id, Name: "Test"}) {
		t.Errorf("%+v", found)
	}
	c.must(protocol.MethodAdminChecks, protocol.AdminChecksParams{Profile: id}, nil)
	waits(0)

	c.must(protocol.MethodAdminChecks, on, nil)
	l.close(t)
	start(t, root)
	c = connect(t, root)
	c.must(protocol.MethodAdminProfiles, struct{}{}, &profiles)
	if state := profiles.Profiles[0].Checks; state == nil || state.Stopped != protocol.AdminStopStart || len(c.snap.Admin) != 0 {
		t.Errorf("%+v, %+v", state, c.snap.Admin)
	}
}
