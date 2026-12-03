package managed

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/integ"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// The cases are those of Android's appctr/remote_level_test.go, and those of
// what is stricter here.

func (r *rig) set(from, token, key, value string) reply {
	return r.call(from, "POST", "/v1/settings", token, fmt.Sprintf(`{"key":%q,"value":%q}`, key, value))
}

func (r *rig) value(key string) string {
	r.host.mu.Lock()
	defer r.host.mu.Unlock()
	return r.host.values[key].Text
}

func (r *rig) settingsOf(from, token string, change func(*http.Request)) map[string]settingAnswer {
	r.t.Helper()
	a := r.callWith(from, "GET", "/v1/settings", token, "", change)
	var got struct{ Settings []settingAnswer }
	if err := json.Unmarshal([]byte(a.raw), &got); err != nil || a.status != 200 {
		r.t.Fatalf("the settings: %d %s, %v", a.status, a.raw, err)
	}
	out := map[string]settingAnswer{}
	for _, s := range got.Settings {
		out[s.Key] = s
	}
	return out
}

func (r *rig) allowFull() {
	r.t.Helper()
	if err := r.m.SetFull(true, r.m.Page("").Offers.Full); err != nil {
		r.t.Fatal(err)
	}
}

// Only these, only these values, and some only one way, at each level.
func TestSettings(t *testing.T) {
	for _, full := range []bool{false, true} {
		r, token := changing(t)
		guest := r.pair(friend)
		level := "basic"
		if full {
			r.allowFull()
			level = "full"
		}
		if a := r.call(phone, "GET", "/v1/status", token, ""); a.body["level"] != level {
			t.Errorf("the level: %s", a.raw)
		}
		needs := map[bool]string{false: "needs_full", true: ""}[full]
		for _, tt := range []struct{ key, value, word string }{
			{KeyDNS, "false", ""}, {KeyDNS, "true", ""}, {KeyRoutes, "true", ""}, {KeyRoutes, "false", ""},
			{KeyLAN, "false", ""}, {KeyLAN, "true", "forbidden"},
			{KeyOfferExit, "false", ""}, {KeyOfferExit, "true", needs},
			{KeyOfferNets, "", ""}, {KeyOfferNets, "192.168.5.0/24", needs},
			{"full_control", "true", "forbidden"},
			{"kill_switch", "false", "forbidden"}, {"tun_mode", "true", "forbidden"}, {"auto_start", "true", "forbidden"},
			{"exit_node", "nB", "forbidden"}, {"device_class", "tv", "forbidden"}, {"app_version", "true", "forbidden"},
			{"taildrive_enabled", "false", "forbidden"}, {"shields_up", "false", "forbidden"}, {"", "", "forbidden"},
			{KeyDNS, "", "bad_request"}, {KeyDNS, "1", "bad_request"}, {KeyOfferExit, "TRUE", "bad_request"},
			{KeyOfferNets, "0.0.0.0/0", "bad_request"}, {KeyOfferNets, "10.0.0.0/8,::/0", "bad_request"},
			{KeyOfferNets, "10.0.0.1", "bad_request"}, {KeyOfferNets, "10.0.0.0/8;x", "bad_request"},
			{KeyOfferNets, strings.Repeat("10.0.0.0/8,", 100) + "10.0.0.0/8", "bad_request"},
		} {
			// Each from the same values, so every change is a real one.
			r.host.set(func() {
				r.host.values = newSettings().values
				r.host.values[tt.key] = map[string]Value{"true": {Text: "false"}, "false": {Text: "true"}}[tt.value]
				if tt.key == KeyOfferNets && tt.value == "" {
					r.host.values[tt.key] = Value{Text: "10.0.0.0/8"}
				}
				r.host.writes = nil
			})
			what := fmt.Sprintf("full %v, %s=%s", full, tt.key, tt.value)
			if a := r.set(friend, guest, tt.key, tt.value); !a.is(403, "forbidden") {
				t.Errorf("%s: a guest: %d %s", what, a.status, a.raw)
			}
			a := r.set(phone, token, tt.key, tt.value)
			if tt.word != "" {
				if a.status/100 != 4 || a.body["error"] != tt.word || len(r.host.writes) > 0 {
					t.Errorf("%s: %d %s, want %s; %+v", what, a.status, a.raw, tt.word, r.host.writes)
				}
				continue
			}
			less := tt.key == KeyOfferExit && tt.value == "false" || tt.key == KeyOfferNets && tt.value == ""
			if !a.is(200, "") || r.value(tt.key) != tt.value || (a.body["guard"] == nil) != less || (r.m.View().Change == nil) != less {
				t.Errorf("%s: %d %s, it is %q", what, a.status, a.raw, r.value(tt.key))
			}
			if n := r.m.View().Notices[0]; n.Op != protocol.ManagedSetting || n.Detail != tt.key+"="+tt.value || !n.OK {
				t.Errorf("%s: the notice: %+v", what, n)
			}
			if c := r.m.View().Change; c != nil {
				old := c.Old
				if err := r.m.Undo(t.Context(), c.ID); err != nil || r.value(tt.key) != old || old == tt.value {
					t.Errorf("%s: undone to %q, not to %q: %v", what, r.value(tt.key), old, err)
				}
			}
		}
	}
}

// What a device sees is what it may do, and an older one sees what it knows.
func TestSettingsShown(t *testing.T) {
	r, token := changing(t)
	guest := r.pair(friend)
	s := r.settingsOf(phone, token, nil)
	for key, want := range map[string]settingAnswer{
		KeyDNS:       {Kind: "bool", Writable: true, Value: "true", Guard: "always"},
		KeyRoutes:    {Kind: "bool", Writable: true, Value: "false", Guard: "always"},
		KeyLAN:       {Kind: "bool", Writable: true, Value: "true", Guard: "always", Only: "false"},
		KeyOfferExit: {Kind: "bool", Writable: true, Value: "true", Only: "false", Needs: "full"},
		KeyOfferNets: {Kind: "cidrs", Writable: true, Value: "10.0.0.0/8", Needs: "full"},
		keyFull:      {Kind: "bool", Writable: true, Value: "false", Only: "false"},
		keyClass:     {Kind: "text"}, keyAppVersion: {Kind: "text", Value: "0.9"},
	} {
		if want.Key = key; s[key] != want {
			t.Errorf("%s: %+v, not %+v", key, s[key], want)
		}
	}
	if len(s) != len(settings) {
		t.Errorf("the settings: %+v", s)
	}
	for key, one := range r.settingsOf(friend, guest, nil) {
		if one.Writable || one.Only+one.Needs+one.Guard != "" {
			t.Errorf("a guest can change %s: %+v", key, one)
		}
	}
	old := r.settingsOf(phone, token, func(q *http.Request) { q.Header.Del("X-Tailsocks-Remote") })
	for key, one := range old {
		if one.Writable || one.Only+one.Needs+one.Guard != "" {
			t.Errorf("an old phone is told that it can change %s: %+v", key, one)
		}
	}
	if len(old) != len(firstSettings) {
		t.Errorf("an old phone sees %+v", old)
	}
	r.allowFull()
	s = r.settingsOf(phone, token, nil)
	if s[KeyOfferExit].Only+s[KeyOfferExit].Needs+s[KeyOfferNets].Needs != "" || s[keyFull].Value != "true" {
		t.Errorf("with full control: %+v", s)
	}
	r.host.set(func() { delete(r.host.values, KeyDNS) })
	if got := r.settingsOf(phone, token, nil)[KeyDNS]; got.Error == "" || got.Writable {
		t.Errorf("not known: %+v", got)
	}
	r.host.set(func() { r.host.readErr = errors.New("busy") })
	r.want("nothing is known", r.call(phone, "GET", "/v1/settings", token, ""), 503, "unavailable")
}

// Full control needs the user's "yes" to exactly that. A device can only give
// it up, which is at once and undoes what needed it.
func TestFullControl(t *testing.T) {
	r, token := changing(t)
	r.host.set(func() { r.host.values[KeyOfferExit] = Value{Text: "false"} })
	r.want("at first", r.set(phone, token, KeyOfferExit, "true"), 403, "needs_full")
	if !r.logged("denied op_needs_full: settings.set") {
		t.Errorf("the journal: %q", r.ops())
	}
	offers := r.m.Page("").Offers
	for _, said := range []protocol.ManagedRights{{}, offers.Same, offers.GuestExit} {
		if err := r.m.SetFull(true, said); !errors.Is(err, errOtherRights) || r.m.View().Full {
			t.Errorf("on without its question: %v", err)
		}
	}
	r.want("on from a device", r.set(phone, token, keyFull, "true"), 403, "forbidden")

	end := map[string]func(r *rig, token string){
		"here": func(r *rig, _ string) {
			if err := r.m.SetFull(false, protocol.ManagedRights{}); err != nil {
				t.Error(err)
			}
		},
		"from the device": func(r *rig, token string) { r.want("off", r.set(phone, token, keyFull, "false"), 200, "") },
	}
	for name, off := range end {
		r, token := changing(t)
		r.host.set(func() { r.host.values[KeyOfferExit] = Value{Text: "false"} })
		r.allowFull()
		r.restart()
		r.want("with full control", r.set(phone, token, KeyOfferExit, "true"), 200, "")
		off(r, token)
		r.settled(name)
		if r.value(KeyOfferExit) != "false" || !r.logged("reverted right_ended: advertise_exit_node") || r.m.View().Full {
			t.Errorf("%s: %q, %q", name, r.value(KeyOfferExit), r.ops())
		}
		r.want("after it", r.set(phone, token, KeyOfferExit, "true"), 403, "needs_full")
		r.restart()
		r.want("after a restart", r.set(phone, token, KeyOfferExit, "true"), 403, "needs_full")
	}
	// It ends with the pairings.
	r.allowFull()
	if err := r.m.End(); err != nil || r.m.View().Full {
		t.Errorf("after the end: %v, %+v", err, r.m.View())
	}
	<-r.served
	r.m.On()
	r.serve()
}

// With the kill switch, or if it is not known, a device changes nothing that
// could move traffic or names away from the exit node, also if it needs no
// confirmation. Undoing what the user had chosen with it is right.
func TestKillSwitchSettings(t *testing.T) {
	integ.Need(t)
	for _, sw := range []Switch{SwitchOn, SwitchUnknown, SwitchOff} {
		for _, tt := range []struct {
			key, from, to string
			weaker        bool
		}{
			{KeyDNS, "true", "false", true}, {KeyDNS, "false", "true", true},
			{KeyRoutes, "false", "true", true}, {KeyRoutes, "true", "false", false},
			{KeyLAN, "true", "false", false},
			{KeyOfferExit, "true", "false", false}, {KeyOfferExit, "false", "true", false},
			{KeyOfferNets, "", "10.0.0.0/8", false},
		} {
			r, token := changing(t)
			r.allowFull()
			r.host.set(func() { r.host.sw, r.host.values[tt.key] = sw, Value{Text: tt.from} })
			a := r.set(phone, token, tt.key, tt.to)
			what := fmt.Sprintf("%v, %s: %s to %s", sw, tt.key, tt.from, tt.to)
			if tt.weaker && sw != SwitchOff {
				if !a.is(403, "forbidden") || r.value(tt.key) != tt.from || !r.logged("denied kill_switch: "+tt.key) {
					t.Errorf("%s: %d %s, %q", what, a.status, a.raw, r.value(tt.key))
				}
				continue
			}
			r.want(what, a, 200, "")
			c := r.m.View().Change
			if c == nil {
				continue
			}
			// LAN and routes become weaker with the undo, which the user had
			// chosen: but only if the kill switch is certainly the same.
			err := r.m.Undo(t.Context(), c.ID)
			back := weaker(tt.key, Value{Text: tt.to}, Value{Text: tt.from})
			if undone := !back || sw != SwitchUnknown; undone != (err == nil) || undone != (r.value(tt.key) == tt.from) {
				t.Errorf("%s: undone %v, %q", what, err, r.value(tt.key))
			}
		}
	}
	r, token := changing(t)
	r.want("the local network off", r.set(phone, token, KeyLAN, "false"), 200, "")
	r.host.set(func() { r.host.sw = SwitchOn }) // not through TailSocks
	r.clock.advance(guardTime)
	if err := r.m.Undo(t.Context(), r.m.View().Change.ID); !errors.Is(err, errProtected) || r.value(KeyLAN) != "false" {
		t.Errorf("it was opened around the new kill switch: %v", err)
	}
	if !weaker("something new", Value{}, Value{}) {
		t.Error("an unknown key is safe")
	}
}

// What only allows less is done for good, also next to another open change.
// For the same setting it is a part of that change, with the same end.
func TestForGood(t *testing.T) {
	r, token := changing(t)
	other := r.pair(tablet)
	r.allowFull()
	r.want("an open change", r.choose(phone, token, "nB"), 200, "")
	if a := r.set(tablet, other, KeyOfferExit, "false"); !a.is(200, "") || a.body["guard"] != nil {
		t.Errorf("for good: %s", a.raw)
	}
	r.want("another one that waits", r.set(tablet, other, KeyDNS, "false"), 409, "guard_pending")
	if err := r.m.Undo(t.Context(), r.m.View().Change.ID); err != nil || r.value(KeyOfferExit) != "false" {
		t.Errorf("it was undone with the other one: %v", err)
	}

	r.host.set(func() { r.host.values[KeyOfferNets] = Value{Text: "10.0.0.0/8"} })
	r.want("more networks", r.set(phone, token, KeyOfferNets, "192.168.5.0/24,10.0.0.0/8"), 200, "")
	r.want("none, from another device", r.set(tablet, other, KeyOfferNets, ""), 409, "guard_pending")
	if a := r.set(phone, token, KeyOfferNets, ""); !a.is(200, "") || a.body["guard"] == nil {
		t.Errorf("none: %d %s", a.status, a.raw)
	}
	r.clock.advance(guardTime)
	r.settled("the networks")
	if got := r.value(KeyOfferNets); got != "10.0.0.0/8" {
		t.Errorf("the networks: %q", got)
	}

	r.host.set(func() { r.host.onWrite = func() error { return errors.New("no") } })
	r.want("refused", r.set(phone, token, KeyOfferNets, ""), 409, "refused")
	if n := r.m.View().Notices[0]; n.OK || n.Detail != "advertise_routes=" {
		t.Errorf("the notice: %+v", n)
	}
	// And everything is checked again for it too.
	r.host.set(func() { r.host.onWrite = nil })
	r.host.op <- struct{}{}
	asked := 0
	r.host.set(func() {
		r.host.writes = nil
		r.host.onWhoIs = func() {
			if asked++; asked == 2 {
				go func() { r.m.mu.Lock(); r.m.store.remove("nPHONE"); r.m.mu.Unlock(); <-r.host.op }()
			}
		}
	})
	r.want("removed meanwhile", r.set(phone, token, KeyOfferNets, ""), 401, "unauthorized")
	if len(r.host.writes) > 0 {
		t.Errorf("the writes: %+v", r.host.writes)
	}
}

func TestNetworks(t *testing.T) {
	for text, want := range map[string]string{
		"": "", " ": "", "192.168.5.7/24": "192.168.5.0/24",
		" 192.168.5.7/24 ,10.0.0.0/8,192.168.5.0/24": "10.0.0.0/8,192.168.5.0/24", "fd00::1/64": "fd00::/64",
	} {
		if got, ok := networks(text); !ok || got != want {
			t.Errorf("%q: %q, %v", text, got, ok)
		}
	}
	var many []netip.Prefix
	for n := range maxNets + 1 {
		many = append(many, netip.PrefixFrom(netip.AddrFrom4([4]byte{10, byte(n), 0, 0}), 16))
	}
	if _, ok := networks(Networks(many[:maxNets])); !ok {
		t.Error("so many are fine")
	}
	if _, ok := networks(Networks(many)); ok {
		t.Error("too many")
	}
}

// The relays are reconnected by an owner, and nothing else exists: above all
// nothing that would restart the account.
func TestActions(t *testing.T) {
	r, token := changing(t)
	guest := r.pair(friend)
	action := func(from, token, name string) reply {
		return r.call(from, "POST", "/v1/actions", token, fmt.Sprintf(`{"action":%q}`, name))
	}
	r.want("a guest", action(friend, guest, "reconnect_relays"), 403, "forbidden")
	for _, name := range []string{"reconnect", "restart", "stop", "save_received", "receive_folder_default", ""} {
		r.want(name, action(phone, token, name), 403, "forbidden")
	}
	if !r.logged("denied action_unknown: reconnect") || r.host.relays != 0 {
		t.Errorf("%q, %d", r.ops(), r.host.relays)
	}
	for range 3 { // at most every 5 seconds
		r.want("the relays", action(phone, token, "reconnect_relays"), 200, "")
	}
	if r.host.relays != 1 || !r.logged("action reconnect_relays") {
		t.Errorf("%d times, %q", r.host.relays, r.ops())
	}
	r.m.relays = newLimiter(1e6, 1e6)
	r.host.set(func() { r.host.relaysErr = errors.New("not running") })
	if a := action(phone, token, "reconnect_relays"); !a.is(409, "refused") || r.m.View().Notices[0].OK {
		t.Errorf("a failure: %s", a.raw)
	}
	r.host.set(func() { r.host.stopped = true })
	r.want("a stopped account", action(phone, token, "reconnect_relays"), 503, "unavailable")
}
