package admin

import (
	"context"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func writable(t *testing.T) *console {
	c := newConsole(t, protocol.AdminProfileParams{Kind: kindToken, Writable: true})
	for id, name := range map[string]string{"nA": "a", "nB": "b", "nC": "c"} {
		c.api.ok("GET /api/v2/device/"+id, `{"nodeId":"`+id+`","name":"`+name+`.example.ts.net","tags":["tag:x"]}`)
	}
	c.api.ok("GET /api/v2/tailnet/-/devices", `{"devices":[
		{"nodeId":"nA","name":"a.example.ts.net","tags":["tag:x"]},
		{"nodeId":"nB","name":"b.example.ts.net","tags":["tag:x"]},
		{"nodeId":"nC","name":"c.example.ts.net","tags":["tag:x"]}]}`)
	return c
}

func changesOf(paths []string) (out []string) {
	for _, p := range paths {
		if !strings.HasPrefix(p, "GET ") {
			out = append(out, p)
		}
	}
	return out
}

func results(a protocol.AdminApplied) (out []string) {
	for _, r := range a.Results {
		out = append(out, r.ID+" "+r.Result)
	}
	return out
}

func TestChangeIsPreviewedCheckedAndInTheJournal(t *testing.T) {
	c := writable(t)
	c.api.on("GET /api/v2/device/nA",
		answer{status: 200, body: `{"nodeId":"nA","name":"a.example.ts.net"}`},
		answer{status: 200, body: `{"nodeId":"nA","name":"a.example.ts.net"}`},
		answer{status: 200, body: `{"nodeId":"nA","name":"new.example.ts.net"}`})
	c.api.on("POST /api/v2/device/nA/name", answer{status: 200, body: "{}"})
	preview := c.preview(protocol.AdminChangeParams{Action: protocol.AdminDeviceRename, Targets: []string{"nA"}, Value: " new "})
	same(t, "the preview", preview.Targets, []protocol.AdminPlanned{
		{ID: "nA", Name: "a.example.ts.net", Before: []string{"a"}, After: []string{"new"}},
	})
	if got := changesOf(c.api.paths()); got != nil {
		t.Fatalf("the preview has changed something: %v", got)
	}
	done := c.apply(preview.Plan)
	same(t, "the result", done, protocol.AdminApplied{Results: []protocol.AdminResult{
		{ID: "nA", Name: "a.example.ts.net", Result: protocol.AdminDone, Checked: true},
	}})
	c.api.mu.Lock()
	for _, a := range c.api.asked {
		if a.method == "POST" && a.body != `{"name":"new"}` {
			t.Errorf("%+v", a)
		}
	}
	c.api.mu.Unlock()
	same(t, "changes", changesOf(c.api.paths()), []string{"POST /api/v2/device/nA/name"})
	same(t, "the journal", c.Journal(), protocol.AdminJournal{Entries: []protocol.AdminEntry{{
		At: c.clock.Unix(), Profile: "Test", Action: protocol.AdminDeviceRename, Target: "a.example.ts.net", ID: "nA",
		Before: "a", After: "new", Result: protocol.AdminDone,
	}}})

	_, err := c.Apply(context.Background(), protocol.AdminApplyParams{Profile: c.id, Plan: preview.Plan})
	wantCode(t, err, protocol.CodeAdminChanged)
	if got := changesOf(c.api.paths()); got != nil {
		t.Errorf("a plan was used twice: %v", got)
	}
}

// The result of a change without an answer is not known. It is never sent
// again, and the others are not sent at all.
func TestUnknownResultEndsThePlan(t *testing.T) {
	for _, bad := range []answer{{cut: true}, {status: 502}, {status: 503}} {
		c := writable(t)
		c.api.on("DELETE /api/v2/device/nB", bad)
		for _, id := range []string{"nA", "nC"} {
			c.api.ok("DELETE /api/v2/device/"+id, "")
		}
		preview := c.preview(protocol.AdminChangeParams{
			Action: protocol.AdminDeviceDelete, Targets: []string{"nC", "nA", "nB", "nA"},
		})
		if len(preview.Targets) != 3 {
			t.Fatalf("%+v", preview)
		}
		c.api.paths()
		// "nA" is accepted, but still there.
		first := c.apply(preview.Plan)
		same(t, "the server does not show it", results(first), []string{"nA unknown", "nB not_sent", "nC not_sent"})

		preview = c.preview(protocol.AdminChangeParams{Action: protocol.AdminDeviceDelete, Targets: []string{"nB", "nC"}})
		c.api.paths()
		second := c.apply(preview.Plan)
		same(t, "no answer", results(second), []string{"nB unknown", "nC not_sent"})
		if second.Left != 0 || second.Results[0].Checked || second.Results[0].Error == "" {
			t.Errorf("%+v", second)
		}
		same(t, "changes", changesOf(c.api.paths()), []string{"DELETE /api/v2/device/nB"})
		if e := c.Journal().Entries; len(e) != 2 || e[0].ID != "nB" || e[0].Result != protocol.AdminUnknown || e[0].Error == "" {
			t.Errorf("%+v", e)
		}
		_, err := c.Apply(context.Background(), protocol.AdminApplyParams{Profile: c.id, Plan: preview.Plan})
		wantCode(t, err, protocol.CodeAdminChanged)
	}
}

func TestEachTargetHasItsResult(t *testing.T) {
	c := writable(t)
	tagged := `{"nodeId":"nB","name":"b.example.ts.net","tags":["tag:x","tag:y"]}`
	c.api.on("POST /api/v2/device/nA/tags", answer{status: 400, body: `{"message":"not this one"}`})
	c.api.ok("POST /api/v2/device/nB/tags", "{}")
	preview := c.preview(protocol.AdminChangeParams{
		Action: protocol.AdminDeviceAddTags, Targets: []string{"nA", "nB", "nGONE"}, Values: []string{"y", "tag:y"},
	})
	same(t, "the dry run", preview.Targets, []protocol.AdminPlanned{
		{ID: "nA", Name: "a.example.ts.net", Before: []string{"tag:x"}, After: []string{"tag:x", "tag:y"}},
		{ID: "nB", Name: "b.example.ts.net", Before: []string{"tag:x"}, After: []string{"tag:x", "tag:y"}},
		{ID: "nGONE", Name: "nGONE", Skip: protocol.AdminSkipGone},
	})
	first := c.apply(preview.Plan)
	same(t, "one", results(first), []string{"nA failed"})
	if first.Left != 1 || !strings.Contains(first.Results[0].Error, "not this one") {
		t.Errorf("%+v", first)
	}
	c.api.on("GET /api/v2/device/nB",
		answer{status: 200, body: `{"nodeId":"nB","name":"b.example.ts.net","tags":["tag:x"]}`},
		answer{status: 200, body: tagged})
	second := c.apply(preview.Plan)
	same(t, "two", results(second), []string{"nB done"})
	if second.Left != 0 || !second.Results[0].Checked {
		t.Errorf("%+v", second)
	}
}

func TestWhatHasChangedIsNotSent(t *testing.T) {
	c := writable(t)
	remove := protocol.AdminChangeParams{Action: protocol.AdminDeviceDelete, Targets: []string{"nA"}}
	apply := func(plan string) protocol.AdminResult {
		t.Helper()
		c.api.paths()
		result := c.apply(plan).Results[0]
		if got := changesOf(c.api.paths()); got != nil || result.Result != protocol.AdminNotSent {
			t.Errorf("%+v, %v", result, got)
		}
		return result
	}
	plan := c.preview(remove).Plan
	c.api.ok("GET /api/v2/device/nA", `{"nodeId":"nA","name":"other.example.ts.net"}`)
	if r := apply(plan); r.Code != protocol.CodeAdminChanged {
		t.Errorf("%+v", r)
	}
	// This computer has selected it as its exit node since the question.
	plan = c.preview(remove).Plan
	c.host.set(protocol.Account{
		ID: "one", Name: "Home", ExitNode: "nA", Self: &protocol.Node{ID: "nSelf"}, Prefs: &protocol.Prefs{},
	})
	if r := apply(plan); r.Code != protocol.CodeAdminChanged {
		t.Errorf("%+v", r)
	}

	// Too old, and replaced by another question.
	apply2 := func(plan string) {
		t.Helper()
		_, err := c.Apply(context.Background(), protocol.AdminApplyParams{Profile: c.id, Plan: plan})
		wantCode(t, err, protocol.CodeAdminChanged)
	}
	old := c.preview(remove).Plan
	c.later(planAge + time.Second)
	apply2(old)
	old = c.preview(remove).Plan
	c.preview(remove)
	apply2(old)
	apply2("")

	// Without the journal nothing is sent.
	plan = c.preview(remove).Plan
	if err := os.MkdirAll(c.Console.journal.path, 0o700); err != nil {
		t.Fatal(err)
	}
	if r := apply(plan); r.Code != codeJournal {
		t.Errorf("%+v", r)
	}
}

func TestOnlyOneChangeAtATime(t *testing.T) {
	c := writable(t)
	plan := c.preview(protocol.AdminChangeParams{Action: protocol.AdminDeviceDelete, Targets: []string{"nA"}}).Plan
	s, err := c.session(c.id)
	if err != nil {
		t.Fatal(err)
	}
	s.change.Lock()
	_, err = c.Apply(context.Background(), protocol.AdminApplyParams{Profile: c.id, Plan: plan})
	s.change.Unlock()
	wantCode(t, err, protocol.CodeState)
	if len(changesOf(c.api.paths())) != 0 {
		t.Error("it was sent")
	}
}

func TestJournalAfterACrash(t *testing.T) {
	j := journal{path: t.TempDir() + "/admin/journal.jsonl"}
	entry := protocol.AdminEntry{Action: "x", Target: "a", Result: protocol.AdminUnknown}
	if err := j.write(journalLine{"1", entry}); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(j.path, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(`{"change":"2","act`); err != nil { // half a line
		t.Fatal(err)
	}
	f.Close()
	done := entry
	done.Target, done.Result = "b", protocol.AdminDone
	for _, line := range []journalLine{{"3", entry}, {"3", done}} {
		if err := j.write(line); err != nil {
			t.Fatal(err)
		}
	}
	all, damaged, err := j.read()
	if err != nil || damaged != 1 {
		t.Errorf("%d damaged, %v", damaged, err)
	}
	same(t, "the journal", all, []journalLine{{"1", entry}, {"3", done}})

	// Only the newest ones stay.
	if err := j.trim(); err != nil {
		t.Fatal(err)
	}
	if all, _, _ := j.read(); len(all) != 2 {
		t.Errorf("a small journal was cut to %d", len(all))
	}
	big, lines := done, ""
	big.Error = strings.Repeat("x", journalSize/journalEntries)
	for n := range journalEntries + 5 {
		lines += text(t, journalLine{"c" + strconv.Itoa(n), big}) + "\n"
	}
	if err := os.WriteFile(j.path, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := j.trim(); err != nil {
		t.Fatal(err)
	}
	all, damaged, err = j.read()
	if err != nil || damaged != 0 || len(all) != journalEntries || all[0].Change != "c5" {
		t.Errorf("%d entries, %d damaged, %v", len(all), damaged, err)
	}
}

func device(change func(*protocol.AdminDevice)) protocol.AdminDevice {
	yes := true
	d := protocol.AdminDevice{
		ID: "nA", Name: "a.example.ts.net", Authorized: &yes, IPs: []string{"100.64.0.1"},
		Advertised: &[]string{"10.0.0.0/24", "0.0.0.0/0", "::/0"}, Enabled: &[]string{"0.0.0.0/0", "::/0"},
	}
	if change != nil {
		change(&d)
	}
	return d
}

func codes(p protocol.AdminPlanned) (out []string) {
	for _, w := range p.Warnings {
		out = append(out, strings.TrimSpace(w.Code+" "+w.Account))
	}
	return out
}

func TestRulesOfDevices(t *testing.T) {
	now := time.Date(2026, 10, 9, 0, 0, 0, 0, time.UTC)
	tags := func(all ...string) func(*protocol.AdminDevice) {
		return func(d *protocol.AdminDevice) { d.Tags = all }
	}
	for _, tt := range []struct {
		name, action, kind string
		value              []string
		device             protocol.AdminDevice
		skip               string
		after, warnings    []string
	}{
		{name: "another tailnet", action: protocol.AdminDeviceDelete, skip: "external",
			device: device(func(d *protocol.AdminDevice) { d.External = true })},
		{name: "approved", action: protocol.AdminDeviceApprove, device: device(nil), skip: "unchanged"},
		{name: "approve", action: protocol.AdminDeviceApprove,
			device: device(func(d *protocol.AdminDevice) { d.Authorized = new(bool) })},
		{name: "approve what is not known", action: protocol.AdminDeviceApprove,
			device: device(func(d *protocol.AdminDevice) { d.Authorized = nil })},
		{name: "expired", action: protocol.AdminDeviceExpire, skip: "unchanged",
			device: device(func(d *protocol.AdminDevice) { d.KeyExpiry = now.Unix() - 1 })},
		{name: "add", action: protocol.AdminDeviceAddTags, value: []string{"tag:b"}, device: device(tags("tag:a")),
			after: []string{"tag:a", "tag:b"}},
		{name: "add the same", action: protocol.AdminDeviceAddTags, value: []string{"tag:a"}, device: device(tags("tag:a")),
			skip: "unchanged", after: []string{"tag:a"}},
		{name: "the first tag", action: protocol.AdminDeviceAddTags, value: []string{"tag:a"}, device: device(nil),
			after: []string{"tag:a"}, warnings: []string{"loses_owner"}},
		{name: "remove the last tag", action: protocol.AdminDeviceRemoveTags, value: []string{"tag:a"},
			device: device(tags("tag:a")), skip: "last_tag"},
		{name: "set none", action: protocol.AdminDeviceSetTags, device: device(tags("tag:a")), warnings: []string{"no_tags"}},
		{name: "set none in Headscale", action: protocol.AdminDeviceSetTags, kind: kindHeadscale,
			device: device(tags("tag:a")), skip: "last_tag"},
		{name: "another order", action: protocol.AdminDeviceSetTags, value: []string{"tag:b", "tag:a"},
			device: device(tags("tag:a", "tag:b")), skip: "unchanged", after: []string{"tag:b", "tag:a"}},
		{name: "a route", action: protocol.AdminDeviceRoutes, value: []string{"0.0.0.0/0", "::/0", "10.0.0.0/24"},
			device: device(nil), after: []string{"0.0.0.0/0", "::/0", "10.0.0.0/24"}},
		{name: "no exit node", action: protocol.AdminDeviceRoutes, device: device(nil), warnings: []string{"exit_off"}},
		{name: "an exit node", action: protocol.AdminDeviceRoutes, value: []string{"0.0.0.0/0", "::/0"},
			device: device(func(d *protocol.AdminDevice) { d.Enabled = &[]string{} }),
			after:  []string{"0.0.0.0/0", "::/0"}, warnings: []string{"exit_on"}},
		{name: "unknown routes", action: protocol.AdminDeviceRoutes, skip: "routes",
			device: device(func(d *protocol.AdminDevice) { d.Enabled, d.Advertised = nil, nil })},
	} {
		p := protocol.AdminChangeParams{Action: tt.action, Values: tt.value}
		got := planDevice(p, mine{p: Profile{Kind: tt.kind}}, tt.device, now)
		if got.Skip != tt.skip {
			t.Errorf("%s: %+v", tt.name, got)
		}
		same(t, tt.name, got.After, tt.after)
		same(t, tt.name, codes(got), tt.warnings)
	}
}

func TestWarnsAboutThisComputer(t *testing.T) {
	self, exit := protocol.Node{ID: "nA", IPs: []string{"100.64.0.1"}}, protocol.Node{ID: "nB", IPs: []string{"100.64.0.2"}}
	home := protocol.Account{Name: "Home", Self: &self, ExitNode: "nB", Peers: []protocol.Node{exit}, Prefs: &protocol.Prefs{}}
	stopped := protocol.Account{Name: "Work"}
	login := protocol.Account{Name: "New", State: "NeedsLogin"}
	other := home
	other.Name, other.ControlURL = "Lab", "http://headscale.lan"
	c := &Console{host: &fakeHost{accounts: []protocol.Account{home, stopped, login, other}}}
	second := device(func(d *protocol.AdminDevice) { d.ID, d.IPs = "nB", []string{"100.64.0.2"} })
	for _, action := range []string{
		protocol.AdminDeviceDelete, protocol.AdminDeviceExpire, protocol.AdminDeviceUnapprove, protocol.AdminDeviceRoutes,
	} {
		p := protocol.AdminChangeParams{Action: action}
		m := c.mine(context.Background(), Profile{Kind: kindToken})
		found := codes(planDevice(p, m, device(nil), time.Now()))
		if action == protocol.AdminDeviceRoutes {
			found = found[1:] // "exit_off"
		}
		same(t, action, found, []string{"this_device Home", "unsure Work"})
		found = codes(planDevice(p, m, second, time.Now()))
		if action == protocol.AdminDeviceRoutes {
			found = found[1:]
		}
		same(t, action, found, []string{"exit_node Home", "unsure Work"})
	}
	// Each Headscale has the same IDs, so there is more to compare.
	m := c.mine(context.Background(), Profile{Kind: kindHeadscale})
	if m.own(device(nil)) != "Lab" || m.exit(second) != "Lab" {
		t.Errorf("%+v", m)
	}
	// Nobody knows which server TUN belongs to, so it can be any.
	for _, kind := range []string{kindToken, kindHeadscale} {
		for any, want := range map[bool]bool{true: true, false: kind == kindToken} {
			c := &Console{host: &fakeHost{tun: &TUN{protocol.Account{Name: "TUN"}, any}}}
			found := codes(protocol.AdminPlanned{Warnings: c.mine(context.Background(), Profile{Kind: kind}).warnings(second)})
			if warns := len(found) == 1 && found[0] == "unsure TUN"; warns != want {
				t.Errorf("%s, any server %v: %v", kind, any, found)
			}
		}
	}
	elsewhere := device(func(d *protocol.AdminDevice) { d.IPs = []string{"100.64.9.9"} })
	if name := m.own(elsewhere); name != "" {
		t.Errorf("another device is %q", name)
	}
}

func TestParametersOfChanges(t *testing.T) {
	long := strings.Repeat("x", 101)
	for _, p := range []protocol.AdminChangeParams{
		{Action: "device.unknown", Targets: []string{"nA"}},
		{Action: protocol.AdminDeviceDelete},
		{Action: protocol.AdminDeviceDelete, Targets: []string{".."}},
		{Action: protocol.AdminDeviceDelete, Targets: []string{"a/b"}},
		{Action: protocol.AdminDeviceRename, Targets: []string{"nA", "nB"}, Value: "x"},
		{Action: protocol.AdminDeviceRename, Targets: []string{"nA"}},
		{Action: protocol.AdminDeviceRename, Targets: []string{"nA"}, Value: "Bad Name"},
		{Action: protocol.AdminDeviceRename, Targets: []string{"nA"}, Value: "-x"},
		{Action: protocol.AdminDeviceAddTags, Targets: []string{"nA"}},
		{Action: protocol.AdminDeviceAddTags, Targets: []string{"nA"}, Values: []string{"tag:a b"}},
		{Action: protocol.AdminDeviceRoutes, Targets: []string{"nA"}, Values: []string{"10.0.0.1"}},
		{Action: protocol.AdminUserRole, Targets: []string{"u"}, Value: "owner"},
		{Action: protocol.AdminUserCreate, Targets: []string{"u"}, Value: "x"},
		{Action: protocol.AdminUserCreate, Value: "a/b"},
		{Action: protocol.AdminUserCreate, Value: long},
		{Action: protocol.AdminKeyCreate},
		{Action: protocol.AdminKeyCreate, Key: &protocol.AdminNewKey{Days: 91}},
		{Action: protocol.AdminKeyCreate, Key: &protocol.AdminNewKey{}},
		{Action: protocol.AdminKeyCreate, Key: &protocol.AdminNewKey{Days: 1, Description: "a_b"}},
		{Action: protocol.AdminKeyCreate, Key: &protocol.AdminNewKey{Days: 1, Description: long[:51]}},
		{Action: protocol.AdminKeyCreate, Key: &protocol.AdminNewKey{Days: 1, Tags: []string{"a"}, User: "1"}},
	} {
		if _, err := checkChange(&p); err == nil {
			t.Errorf("%s is accepted", text(t, p))
		}
	}
	routes := protocol.AdminChangeParams{Action: protocol.AdminDeviceRoutes, Targets: []string{"nA"}, Values: []string{"::/0", "10.0.0.0/8"}}
	if _, err := checkChange(&routes); err != nil {
		t.Error(err)
	}
	same(t, "both kinds of addresses", routes.Values, []string{"10.0.0.0/8", "0.0.0.0/0", "::/0"})
}

func TestRulesOfUsersAndKeys(t *testing.T) {
	two := 2
	for _, tt := range []struct {
		user          protocol.AdminUser
		own           bool
		action, value string
		skip          string
		warnings      []string
	}{
		{user: protocol.AdminUser{}, own: true, action: protocol.AdminUserDelete, skip: "own_user"},
		{user: protocol.AdminUser{Type: "shared"}, action: protocol.AdminUserSuspend, skip: "external"},
		{user: protocol.AdminUser{Role: "owner"}, action: protocol.AdminUserRole, value: "member", skip: "owner"},
		{user: protocol.AdminUser{Status: "active"}, action: protocol.AdminUserApprove, skip: "unchanged"},
		{user: protocol.AdminUser{Status: "needs-approval"}, action: protocol.AdminUserApprove},
		{user: protocol.AdminUser{Status: "suspended"}, action: protocol.AdminUserSuspend, skip: "unchanged"},
		{user: protocol.AdminUser{Status: "suspended"}, action: protocol.AdminUserRestore},
		{user: protocol.AdminUser{Devices: &two}, action: protocol.AdminUserDelete, warnings: []string{"user_devices"}},
		{user: protocol.AdminUser{Role: "member"}, action: protocol.AdminUserRole, value: "admin", warnings: []string{"power"}},
		{user: protocol.AdminUser{Role: "it-admin"}, action: protocol.AdminUserRole, value: "auditor", warnings: []string{"no_power"}},
	} {
		tt.user.ID = "u"
		got := planUser(protocol.AdminChangeParams{Action: tt.action, Value: tt.value}, tt.user, tt.own)
		if got.Skip != tt.skip || got.Name != "u" {
			t.Errorf("%s: %+v", tt.action, got)
		}
		same(t, tt.action, codes(got), tt.warnings)
	}
	for _, tt := range []struct {
		key      protocol.AdminKey
		skip     string
		warnings []string
	}{
		{key: protocol.AdminKey{ID: "kOWN", Type: "api"}, skip: "own_key"},
		{key: protocol.AdminKey{ID: "k", Type: "auth", Revoked: 1}, skip: "unchanged"},
		{key: protocol.AdminKey{ID: "k", Type: "auth", Invalid: true}, skip: "unchanged"},
		{key: protocol.AdminKey{ID: "k", Type: "auth"}},
		{key: protocol.AdminKey{ID: "k", Type: "auth", Reusable: true}, warnings: []string{"reusable_key"}},
		{key: protocol.AdminKey{ID: "k", Type: "client"}, warnings: []string{"program_key"}},
	} {
		got := planKey(tt.key, "kOWN")
		if got.Skip != tt.skip {
			t.Errorf("%+v", got)
		}
		same(t, tt.key.Type, codes(got), tt.warnings)
	}
}
