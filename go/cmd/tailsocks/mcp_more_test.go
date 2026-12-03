package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// mcpMoreLayer answers with what is in these, which a test changes between
// the calls.
func mcpMoreLayer(t *testing.T) (m *mcpClient, live *protocol.Live, exposure *protocol.Exposure, lock *protocol.Lock) {
	live, exposure, lock = new(protocol.Live), new(protocol.Exposure), new(protocol.Lock)
	l := &mcpLayer{t: t, accounts: mcpNetwork()[:1]}
	l.answer = func(r protocol.Request) (any, *protocol.Error, bool) {
		switch r.Method {
		case protocol.MethodAccountLive:
			return *live, nil, true
		case protocol.MethodAccountExposure:
			return *exposure, nil, true
		}
		return *lock, nil, true
	}
	root := t.TempDir()
	l.serve(root)
	m, _ = startMCP(t, root)
	m.initialize()
	return m, live, exposure, lock
}

func leftOut(answer any) string { return fmt.Sprint(at(answer, "left_out")) }

// Unknown is neither off nor empty.
func TestMCPMoreUnknown(t *testing.T) {
	m, _, exposure, lock := mcpMoreLayer(t)
	answer := m.call("get_live_state", `{}`)
	wantAt(t, answer, "unknown", "result", "tailscaled_state")
	wantAt(t, answer, nil, "result", "network")
	wantAt(t, answer, nil, "result", "running_since")
	if !strings.Contains(leftOut(answer), "not known") {
		t.Errorf("nothing says that the traffic is not known: %v", answer)
	}

	answer = m.call("get_exposure", `{}`)
	for _, key := range []string{"shared", "page", "device", "proxies_and_ports"} {
		wantAt(t, answer, nil, "result", key)
	}
	wantAt(t, answer, false, "result", "shared_is_complete")
	for _, part := range []string{"Serve and Funnel is not known", "as a device is not known"} {
		if !strings.Contains(leftOut(answer), part) {
			t.Errorf("no %q in %v", part, answer)
		}
	}
	// Known and empty is something else.
	exposure.Serve, exposure.Node = &protocol.Serve{}, &protocol.ExposedNode{}
	answer = m.call("get_exposure", `{}`)
	wantAt(t, answer, float64(0), "result", "page", "total")
	wantAt(t, answer, true, "result", "shared_is_complete")
	wantAt(t, answer, false, "result", "device", "tailscale_ssh")
	exposure.Serve.Fixed, exposure.Node.ShieldsUp = "unknown_parts", true
	answer = m.call("get_exposure", `{}`)
	wantAt(t, answer, false, "result", "shared_is_complete")
	for _, part := range []string{"does not understand", "Incoming connections are blocked"} {
		if !strings.Contains(leftOut(answer), part) {
			t.Errorf("no %q in %v", part, answer)
		}
	}

	for _, state := range []string{"", "new", protocol.LockOff, protocol.LockUnavailable} {
		lock.State = state
		answer = m.call("get_tailnet_lock", `{}`)
		want := state
		if state == "" || state == "new" {
			want = "unknown"
		}
		wantAt(t, answer, want, "result", "state")
		for _, key := range []string{"this_device_is_signed", "this_device_can_sign", "trusted_keys", "locked_out", "page"} {
			wantAt(t, answer, nil, "result", key)
		}
	}
	lock.State = protocol.LockOn
	answer = m.call("get_tailnet_lock", `{}`)
	wantAt(t, answer, false, "result", "this_device_is_signed")
	wantAt(t, answer, float64(0), "result", "page", "total")
	m.close()
}

// What users of the tools rely on, as in the package agents.
const (
	mcpMaxMore = 20
	mcpMaxList = 40 << 10
	mcpCut     = " [cut]"
)

// Every locked out device and every entry can be had, and none twice.
func TestMCPMorePages(t *testing.T) {
	m, _, exposure, lock := mcpMoreLayer(t)
	lock.State, lock.More = protocol.LockOn, 5
	exposure.Node, exposure.Serve = &protocol.ExposedNode{}, &protocol.Serve{}
	for n := range 5 {
		d := protocol.LockDevice{ID: fmt.Sprintf("n%d", n), Name: "x"}
		if n < 3 {
			lock.Waiting = append(lock.Waiting, d)
		} else {
			lock.Refused = append(lock.Refused, d)
		}
		exposure.Serve.Entries = append(exposure.Serve.Entries, protocol.ServeEntry{Port: uint16(n)})
	}
	for n := range mcpMaxMore + 2 {
		exposure.Node.More = append(exposure.Node.More, fmt.Sprintf("thing%d", n))
	}
	for _, tt := range []struct{ tool, list, key string }{
		{"get_tailnet_lock", "locked_out", "id"}, {"get_exposure", "shared", "port"},
	} {
		var got []string
		for offset := 0; offset < 5; offset += 2 {
			answer := m.call(tt.tool, fmt.Sprintf(`{"limit":2,"offset":%d}`, offset))
			wantAt(t, answer, float64(5), "result", "page", "total")
			list, _ := at(answer, "result", tt.list).([]any)
			for _, entry := range list {
				got = append(got, strings.TrimPrefix(fmt.Sprint(at(entry, tt.key)), "n"))
			}
		}
		if text := strings.Join(got, " "); text != "0 1 2 3 4" {
			t.Errorf("%s: got %s", tt.tool, text)
		}
	}
	answer := m.call("get_tailnet_lock", `{}`)
	wantAt(t, answer, "it has no signature", "result", "locked_out", 2, "reason")
	wantAt(t, answer, "its signature is not accepted", "result", "locked_out", 3, "reason")
	if !strings.Contains(leftOut(answer), "5 more devices are locked out") {
		t.Errorf("the rest is not named: %v", answer)
	}
	answer = m.call("get_exposure", `{}`)
	more, _ := at(answer, "result", "device", "more").([]any)
	if len(more) != mcpMaxMore || !strings.Contains(leftOut(answer), "2 more things") {
		t.Errorf("%d things: %v", len(more), leftOut(answer))
	}
	m.close()
}

func TestMCPSlice3ReadTools(t *testing.T) {
	l := &mcpLayer{
		t:        t,
		accounts: mcpNetwork()[:1],
		tailcat:  &protocol.Tailcat{Tunnels: []protocol.TailcatTunnel{{ID: "tc1", Name: "ssh", Kind: protocol.TailcatClient, State: protocol.TailcatStopped}}},
	}
	l.answer = func(r protocol.Request) (any, *protocol.Error, bool) {
		switch r.Method {
		case protocol.MethodAccountExposure:
			return protocol.Exposure{Serve: &protocol.Serve{Host: "pc.ts.net", HTTPS: true}}, nil, true
		case protocol.MethodDriveShares:
			return protocol.DriveShares{Known: true, On: true}, nil, true
		case protocol.MethodDriveList:
			return protocol.DriveList{Entries: []protocol.DriveEntry{{Name: "nas", Folder: true}}}, nil, true
		case protocol.MethodNodeOptions:
			return protocol.NodeOptions{Known: true, ExitNode: true}, nil, true
		case protocol.MethodAccountNetworks:
			return protocol.Networks{Allowed: []protocol.Network{{Network: "10.0.0.0/8"}}}, nil, true
		case protocol.MethodAdminProfiles:
			return protocol.AdminProfiles{Profiles: []protocol.AdminProfile{{ID: "p1", Name: "main", Kind: protocol.AdminToken}}}, nil, true
		case protocol.MethodAdminPolicyRead:
			return protocol.AdminPolicy{Text: "{}\n", Rev: "r1", Place: protocol.AdminPolicyTailscale}, nil, true
		}
		return nil, &protocol.Error{Code: protocol.CodeBadRequest, Message: "unexpected " + r.Method}, true
	}
	root := t.TempDir()
	l.serve(root)
	m, _ := startMCP(t, root)
	m.initialize()

	wantAt(t, m.call("get_serve", `{}`), true, "result", "serve", "https")
	wantAt(t, m.call("list_taildrive", `{}`), "nas", "result", "others", "entries", 0, "name")
	wantAt(t, m.call("list_tailcat", `{}`), "ssh", "result", "tunnels", 0, "name")
	wantAt(t, m.call("get_node_options", `{}`), true, "result", "offer_exit_node")
	wantAt(t, m.call("get_allowed_networks", `{}`), "10.0.0.0/8", "result", "allowed", 0, "network")
	wantAt(t, m.call("get_login_proxy", `{}`), "system", "result", "configured_mode")
	wantAt(t, m.call("get_admin_profiles", `{}`), "main", "result", "profiles", 0, "name")
	wantAt(t, m.call("get_policy", `{}`), "{}\n", "result", "text")
	m.close()
}
