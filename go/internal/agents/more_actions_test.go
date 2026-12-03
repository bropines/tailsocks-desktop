package agents

import (
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func details(q protocol.AgentQuestion) string {
	var out []string
	for _, d := range q.Details {
		out = append(out, d.Key+"="+d.Value)
	}
	return strings.Join(out, " | ")
}

// ask makes a call at the level "ask" and answers yes (or no).
func ask(t *testing.T, tool, args string, h *fakeHost, answerYes bool) asked {
	t.Helper()
	k := Open(t.TempDir(), func() {})
	k.AppCame()
	one := createAt(t, k, protocol.AgentAsk)
	return callAsking(t, k, h, one.Token, tool, args, nil, func(q protocol.AgentQuestion) {
		if err := k.Answer(protocol.AgentAnswerParams{ID: q.ID, Yes: answerYes}); err != nil {
			t.Error(err)
		}
	})
}

// Funnel opens to the internet: the question names each port and each entry,
// what the layer accepts is exactly what its plan names, and no is final.
func TestFunnelQuestion(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := hostFor("set_funnel")
		h.servePlan.Opens = append(h.servePlan.Opens, protocol.ServeEntry{Address: "https://home.ts.net:8443/", Port: 8443, Internet: true})
		out := ask(t, "set_funnel", `{"account":"a1","port":443,"on":true}`, h, true)
		got := details(out.question)
		for _, want := range []string{"funnel=on", "funnel_ports=443, 8443", "serve_opens=https://home.ts.net/, https://home.ts.net:8443/"} {
			if !strings.Contains(got, want) {
				t.Errorf("the question has %q, want %q", got, want)
			}
		}
		if out.code != "" || out.question.Class != string(Risky) {
			t.Errorf("%q, class %q", out.code, out.question.Class)
		}
		last := h.params[len(h.params)-1]
		if !strings.Contains(last, `"accept":["tailnet","internet"]`) || !strings.Contains(last, `"funnel_on"`) {
			t.Errorf("sent %s", last)
		}
	})
	synctest.Test(t, func(t *testing.T) {
		h := hostFor("set_funnel")
		out := ask(t, "set_funnel", `{"account":"a1","port":443,"on":true}`, h, false)
		if out.code != "user_refused" || slices.Contains(h.calls, protocol.MethodAccountServeApply) {
			t.Errorf("a no: %q, %q", out.code, h.calls)
		}
	})
	// Turning it off needs no scary text, but it names the port too.
	synctest.Test(t, func(t *testing.T) {
		h := hostFor("set_funnel")
		h.servePlan = protocol.ServePlan{ETag: "e3", Closes: h.servePlan.Opens}
		out := ask(t, "set_funnel", `{"account":"a1","port":443,"on":false}`, h, true)
		if got := details(out.question); !strings.Contains(got, "funnel=off") || !strings.Contains(got, "funnel_ports=443") || out.code != "" {
			t.Errorf("%q: %s", out.code, got)
		}
	})
}

// A Serve entry never goes to the internet, and never with a risk that its
// question does not cover.
func TestServeRefusesWhatItDoesNotCover(t *testing.T) {
	for _, risk := range []string{protocol.ServeRiskInternet, protocol.ServeRiskElsewhere, protocol.ServeRiskProxy, protocol.ServeRiskReplaces, protocol.ServeRiskService, "future_risk"} {
		k := Open(t.TempDir(), func() {})
		one := createAt(t, k, protocol.AgentFull)
		h := hostFor("set_serve")
		h.servePlan.Risks = append(h.servePlan.Risks, risk)
		got, text := call(k, h, one.Token, "set_serve", tryouts["set_serve"])
		if got != "user_must_ask" || slices.Contains(h.calls, protocol.MethodAccountServeApply) {
			t.Errorf("%s: %q, %q: %s", risk, got, h.calls, text)
		}
	}
	// Funnel does cover the internet, but nothing else.
	for _, risk := range []string{protocol.ServeRiskElsewhere, protocol.ServeRiskProxy, protocol.ServeRiskReplaces} {
		k := Open(t.TempDir(), func() {})
		one := createAt(t, k, protocol.AgentFull)
		h := hostFor("set_funnel")
		h.servePlan.Risks = append(h.servePlan.Risks, risk)
		got, _ := call(k, h, one.Token, "set_funnel", tryouts["set_funnel"])
		if got != "user_must_ask" || slices.Contains(h.calls, protocol.MethodAccountServeApply) {
			t.Errorf("funnel with %s: %q, %q", risk, got, h.calls)
		}
	}
	// What the plan names is also what the question shows, nothing hidden.
	synctest.Test(t, func(t *testing.T) {
		h := hostFor("set_serve")
		out := ask(t, "set_serve", `{"account":"a1","port":443,"target":"3000"}`, h, true)
		if got := details(out.question); got != "serve_target=3000 | serve_opens=https://home.ts.net/" {
			t.Errorf("%q", got)
		}
	})
	// Without a target there is no plan.
	k := Open(t.TempDir(), func() {})
	one := createAt(t, k, protocol.AgentFull)
	h := hostFor("set_serve")
	if got, _ := call(k, h, one.Token, "set_serve", `{"account":"a1","port":443}`); got != "invalid_arguments" || len(h.calls) != 0 {
		t.Errorf("%q, %q", got, h.calls)
	}
}

// Taildrive: the question has every folder that the layer opens, not only the
// one that was named, and never the home folder, a system folder or the data
// folder.
func TestShareFolder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := hostFor("share_folder")
		h.drivePlan.Opens = append(h.drivePlan.Opens, protocol.DriveShare{Name: "old", Path: "/srv/old", Real: "/mnt/old"})
		out := ask(t, "share_folder", tryouts["share_folder"], h, true)
		if got := details(out.question); got != "drive_name=docs | drive_folder=docs: "+docsFolder+"; old: /srv/old (/mnt/old)" || out.code != "" {
			t.Errorf("%q: %s", out.code, got)
		}
	})
	for name, share := range map[string]protocol.DriveShare{
		"home": {Name: "me", Path: "/home/me", Home: true}, "system": {Name: "etc", Path: "/etc", System: true},
		"data": {Name: "data", Path: "/data", Data: true}, "ours": {Name: "ours", Path: "/x", State: protocol.DriveShareOurs},
	} {
		k := Open(t.TempDir(), func() {})
		one := createAt(t, k, protocol.AgentFull)
		h := hostFor("share_folder")
		h.drivePlan.Opens = append(h.drivePlan.Opens, share)
		if got, _ := call(k, h, one.Token, "share_folder", tryouts["share_folder"]); got != "user_must_ask" || slices.Contains(h.calls, protocol.MethodDriveShareApply) {
			t.Errorf("%s: %q, %q", name, got, h.calls)
		}
	}
	k := Open(t.TempDir(), func() {})
	one := createAt(t, k, protocol.AgentFull)
	h := hostFor("share_folder")
	if got, _ := call(k, h, one.Token, "share_folder", `{"account":"a1","name":"docs","folder":"relative/dir"}`); got != "invalid_arguments" || len(h.calls) != 0 {
		t.Errorf("a relative path: %q, %q", got, h.calls)
	}
}

// What is so already is not done, and what is not known is not "already".
func TestSlice3AlreadyOrUnknown(t *testing.T) {
	k := Open(t.TempDir(), func() {})
	one := createAt(t, k, protocol.AgentAsk) // and no app: any question would end
	same := func(tool string, edit func(h *fakeHost)) {
		t.Helper()
		h := hostFor(tool)
		edit(h)
		got, text := call(k, h, one.Token, tool, tryouts[tool])
		if got != "" || !strings.Contains(text, `"changed":false`) || slices.Contains(h.calls, changing(tool)) {
			t.Errorf("%s: %q, %q: %s", tool, got, h.calls, text)
		}
	}
	same("set_serve", func(h *fakeHost) { h.servePlan = protocol.ServePlan{ETag: "e"} })
	same("set_funnel", func(h *fakeHost) { h.servePlan = protocol.ServePlan{ETag: "e"} })
	same("unshare_folder", func(h *fakeHost) { h.driveShares.Shares = nil })
	same("start_tailcat", func(h *fakeHost) { h.tailcat.Tunnels[0].State = protocol.TailcatServing })
	same("stop_tailcat", func(h *fakeHost) { h.tailcat.Tunnels[0].State = protocol.TailcatStopped })
	same("set_node_options", func(h *fakeHost) { h.nodeOptions.ExitNode = true })
	same("set_allowed_networks", func(h *fakeHost) { h.accounts[0].Options.KillSwitchAllow = "10.0.0.0/8" })
	// Not known is never done.
	h := hostFor("unshare_folder")
	h.driveShares.Known = false
	if got, _ := call(k, h, one.Token, "unshare_folder", tryouts["unshare_folder"]); got != "not_known_now" || slices.Contains(h.calls, protocol.MethodDriveShareApply) {
		t.Errorf("unknown shares: %q, %q", got, h.calls)
	}
	h = hostFor("stop_tailcat")
	h.tailcat = nil
	if got, _ := call(k, h, one.Token, "stop_tailcat", tryouts["stop_tailcat"]); got != "not_known_now" || len(h.calls) != 0 {
		t.Errorf("unknown tunnels: %q, %q", got, h.calls)
	}
	for tool, args := range map[string]string{
		"start_tailcat": `{"tunnel":"nope"}`, "stop_tailcat": `{"tunnel":"nope"}`,
		"set_node_options":     `{"account":"a1"}`,
		"set_allowed_networks": `{"account":"a1","networks":"not a network"}`,
	} {
		h := hostFor(tool)
		want := "unknown_tunnel"
		if !strings.Contains(tool, "tailcat") {
			want = "invalid_arguments"
		}
		if got, _ := call(k, h, one.Token, tool, args); got != want || slices.Contains(h.calls, changing(tool)) {
			t.Errorf("%s: %q, want %q, %q", tool, got, want, h.calls)
		}
	}
}

// What is sent is what is asked, as the layer reads it.
func TestSlice3QuestionHasWhatIsSent(t *testing.T) {
	for name, tt := range map[string]struct{ tool, args, params, details string }{
		"networks": {"set_allowed_networks", `{"account":"a1","networks":"192.168.1.5; 10.0.0.0/8 10.0.0.0/8"}`,
			`{"id":"a1","networks":"192.168.1.5/32,10.0.0.0/8"}`, "networks_before= | networks=192.168.1.5/32,10.0.0.0/8"},
		"two options": {"set_node_options", `{"account":"a1","exit_node":true,"routes":"192.168.1.0/24, 10.1.0.0/16","tags":"tag:b,tag:a","relay":"40000"}`,
			`{"id":"a1","exit_node":true,"routes":"10.1.0.0/16,192.168.1.0/24","tags":"tag:b,tag:a","relay":"40000"}`,
			"node_exit_node=on | node_routes=10.1.0.0/16,192.168.1.0/24 | node_tags=tag:b,tag:a | node_relay=40000"},
		"tailcat": {"start_tailcat", `{"tunnel":"ssh"}`, `{"id":"tc1","token":"k1"}`, "tailcat_name=ssh | tailcat_forwards=127.0.0.1:8022 -> 22"},
		"unshare": {"unshare_folder", `{"account":"a1","name":" Docs "}`, `{"change":{"id":"a1","action":"remove","name":"docs"}}`, "drive_name=docs | drive_folder=" + docsFolder},
	} {
		synctest.Test(t, func(t *testing.T) {
			h := hostFor(tt.tool)
			h.accounts[0].Options.KillSwitchAllow = ""
			out := ask(t, tt.tool, tt.args, h, true)
			if got := details(out.question); out.code != "" || got != tt.details || h.params[len(h.params)-1] != tt.params {
				t.Errorf("%s: %q, asked %q, sent %q", name, out.code, got, h.params)
			}
		})
	}
}

// Tokens for some accounts only: what belongs to no account, or to another
// one, is not for them.
func TestSlice3Accounts(t *testing.T) {
	k := Open(t.TempDir(), func() {})
	limited := create(t, k, protocol.AgentCreateParams{Name: "limited", Level: protocol.AgentFull, Accounts: []string{"a1"}, Allow: true})
	for _, tool := range []string{"set_serve", "set_funnel", "share_folder", "unshare_folder", "set_node_options", "set_allowed_networks"} {
		h := hostFor(tool)
		args := strings.Replace(tryouts[tool], `"a1"`, `"a2"`, 1)
		h.accounts = append(h.accounts, protocol.Account{ID: "a2", Name: "work", Process: protocol.ProcessRunning, State: "Running"})
		if got, text := call(k, h, limited.Token, tool, args); got != "unknown_account" || len(h.calls) != 0 || strings.Contains(text, "work") {
			t.Errorf("%s: %q, %q: %s", tool, got, h.calls, text)
		}
	}
	for _, tool := range []string{"start_tailcat", "stop_tailcat"} {
		h := hostFor(tool)
		if got, _ := call(k, h, limited.Token, tool, tryouts[tool]); got != "not_for_this_token" || len(h.calls) != 0 {
			t.Errorf("%s: %q, %q", tool, got, h.calls)
		}
	}
}

// A TailCat question and its answer never have an address, a key or a
// pre-shared key, also not those that the layer's plan carries.
func TestSlice3TailcatSecrets(t *testing.T) {
	const addr, psk, pass = "tcomFwPlantedTailCatSecretAddress0123456789abcdef", "psk:PlantedTailCatPSKSecret0123456789", "PlantedProxyPass99"
	synctest.Test(t, func(t *testing.T) {
		h := hostFor("start_tailcat")
		h.tailcatPlan.Relays = []string{addr + ".relay.example:443"}
		h.tailcatPlan.Site, h.tailcatPlan.Proxy = psk, "http://u:"+pass+"@proxy.lan:3128"
		h.tailcatPlan.Protected = []string{"home"}
		out := ask(t, "start_tailcat", tryouts["start_tailcat"], h, true)
		all := out.text + details(out.question)
		for _, secret := range []string{addr, psk, pass} {
			if strings.Contains(all, secret) {
				t.Errorf("%q leaked: %s", secret, all)
			}
		}
		if !strings.Contains(details(out.question), "tailcat_protected=home") {
			t.Errorf("%s", details(out.question))
		}
	})
}

// "none" empties the list, and it is shown as it is sent.
func TestSlice3NoNetworks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := hostFor("set_allowed_networks")
		h.accounts[0].Options.KillSwitchAllow = "10.0.0.0/8"
		out := ask(t, "set_allowed_networks", `{"account":"a1","networks":"none"}`, h, true)
		if got := details(out.question); out.code != "" || got != "networks_before=10.0.0.0/8 | networks=" || h.params[len(h.params)-1] != `{"id":"a1","networks":""}` {
			t.Errorf("%q: %s, sent %q", out.code, got, h.params)
		}
	})
}
