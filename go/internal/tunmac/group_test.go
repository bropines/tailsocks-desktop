//go:build !windows

package tunmac

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/tunservice"
)

// The block lets out root's sockets with our group. So nothing is started,
// and no block counts as set up, unless the group is certainly ours alone.
func TestGroupMustBeOursAlone(t *testing.T) {
	for name, c := range map[string]struct {
		set   func(m *mac)
		owner string
		want  string
		block bool // Block knows it too, without an owner
	}{
		"a group has the number":          {func(m *mac) { m.groupName = "games" }, "501", `the group "games" has this number`, true},
		"groups cannot be asked":          {func(m *mac) { m.groupErr = errors.New("no directory") }, "501", "not known whether a group", true},
		"an account has it":               {func(m *mac) { m.groupUsers = []string{"svc"} }, "501", `["svc"]`, true},
		"accounts cannot be listed":       {func(m *mac) { m.usersErr = errors.New("dscl: exit status 1") }, "501", "not known whether an account", true},
		"the owner is in it":              {func(m *mac) { m.moreGroups = []string{"842842"} }, "501", "the owner of TUN (user 501) is in it", false},
		"the owner's groups are unknown":  {func(m *mac) {}, "777", "groups of the owner of TUN (user 777) are not known", false},
		"both a group and the owner's in": {func(m *mac) { m.groupName, m.moreGroups = "x", []string{"842842"} }, "501", `the group "x"`, true},
	} {
		s, m, _ := newSystem(t)
		c.set(m)
		if _, err := s.Start(c.owner, true, false); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: Start: %v", name, err)
		}
		if calls := m.took(); calls != "" {
			t.Errorf("%s: something was started: %s", name, calls)
		}
		// The rules are loaded all the same: they block everybody else.
		err := s.Block(false)
		if c.block != (err != nil && strings.Contains(err.Error(), c.want)) {
			t.Errorf("%s: Block: %v", name, err)
		}
		if m.anchor == "" {
			t.Errorf("%s: the rules were not loaded", name)
		}
	}
	// CONTROL: nobody has it.
	s, m, _ := newSystem(t)
	_, err := s.Start("501", true, false)
	ok(t, err)
	ok(t, s.Block(false))
	if calls := m.took(); calls != "launch 1, load, enable" {
		t.Errorf("calls: %s", calls)
	}
}

// The group is taken while TUN runs: the block stays exactly as it is, and
// the reason is returned for the status. Nothing is widened or removed.
func TestGroupTakenLater(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, m, _ := newSystem(t)
		_, err := s.Start("501", true, false)
		ok(t, err)
		ok(t, s.Block(false))
		if on, _, err := s.Blocking(); !on || err != nil {
			t.Fatalf("blocking %v, %v", on, err)
		}
		rules := m.anchor
		m.took()
		for _, c := range []struct {
			set  func()
			want string
		}{
			{func() { m.groupName = "games" }, "games"},
			{func() { m.groupName, m.moreGroups = "", []string{"842842"} }, "the owner of TUN (user 501) is in it"},
			{func() { m.moreGroups, m.usersErr = nil, errors.New("no") }, "not known"},
		} {
			m.change(c.set)
			time.Sleep(groupEvery)
			on, _, err := s.Blocking()
			if !on || err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("blocking %v, %v; want it on, with %q", on, err, c.want)
			}
		}
		if calls := m.took(); calls != "" || m.anchor != rules || !m.enabled {
			t.Errorf("the block was changed: %s", calls)
		}
		m.change(func() { m.usersErr = nil })
		time.Sleep(groupEvery)
		if on, _, err := s.Blocking(); !on || err != nil {
			t.Errorf("after the group is free again: %v, %v", on, err)
		}
	})
}

// Only a certain answer frees a group that this process has found.
func TestGroupGone(t *testing.T) {
	const wheel = "name: wheel\npassword: *\ngid: 0\nusers: root \n\n"
	failed := errors.New("it failed")
	for _, c := range []struct {
		name, ours, zero string
		err, zeroErr     error
		want             bool
	}{
		{name: "deleted", zero: wheel, want: true},
		{name: "still there", ours: "name: x\npassword: *\ngid: 842842\n\n", zero: wheel},
		{name: "another text", ours: "an error", zero: wheel},
		{name: "no answer about any group"},
		{name: "another group instead of 0", zero: "name: x\ngid: 01\n"},
		{name: "it fails", err: failed, zero: wheel},
		{name: "it fails for 0", zero: wheel, zeroErr: failed},
	} {
		got := groupGone(func(gid int) (string, error) {
			if gid == 0 {
				return c.zero, c.zeroErr
			}
			return c.ours, c.err
		}, BlockGID)
		if got != c.want {
			t.Errorf("%s: gone is %v", c.name, got)
		}
	}
}

func TestUsersWithGroup(t *testing.T) {
	const list = "_www                    70\nann                     20\nnobody                  -2\nroot                    0\nsvc                     842842\nGuest User     842842\n"
	if names, err := usersWithGroup(list, 842842); err != nil || !slices.Equal(names, []string{"svc", "Guest User"}) {
		t.Errorf("%q, %v", names, err)
	}
	if names, err := usersWithGroup(list, 842); err != nil || names != nil {
		t.Errorf("a number that only begins the same: %q, %v", names, err)
	}
	for name, out := range map[string]string{
		"nothing":            "",
		"only empty lines":   "\n\n",
		"a line with a name": "ann 20\nbroken\n",
		"no number":          "ann staff\n",
		"an error text":      "<dscl_cmd> DS Error: -14136 (eDSRecordNotFound)\n",
	} {
		if names, err := usersWithGroup(out, 842842); err == nil {
			t.Errorf("%s: read as %q", name, names)
		}
	}
}

// What a client sees in the status: the limits from the start, rules of
// another program before ours as "unknown" with the rules, and a group that
// is taken while TUN runs as the reason beside a block that stays.
func TestStatusSaysWhatIsNotKnown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, m, _ := newSystem(t)
		ann, root := tunservice.Peer{ID: "501"}, tunservice.Peer{ID: "0", Admin: true}
		svc, err := tunservice.Open(t.TempDir(), s, t.Logf)
		ok(t, err)
		defer svc.Close()
		status := func() tunservice.Status {
			synctest.Wait()
			return svc.Status()
		}
		// Before anybody owns TUN or has turned it on.
		if st := status(); !slices.Equal(st.Limits, s.BlockLimits()) || len(st.Limits) != 10 ||
			!slices.Contains(st.Limits, "not_at_boot") || !slices.Contains(st.Limits, "other_programs_can_end_it") ||
			!slices.Contains(st.Limits, "root_with_our_group") {
			t.Errorf("limits %q", st.Limits)
		}
		ok(t, svc.Take(root, "501"))
		ok(t, svc.Settings(ann, ptr(true), nil))
		ok(t, svc.On(ann))
		if st := status(); st.State != tunservice.StateRunning || st.Block != tunservice.BlockOn {
			t.Fatalf("status %+v", st)
		}

		m.change(func() { m.main = "pass out quick on en0 all\n" + appleMain })
		time.Sleep(6 * time.Second)
		if st := status(); st.Block != tunservice.BlockUnknown || st.BlockCode != tunservice.BlockOtherProgram || !strings.Contains(st.BlockNote+st.Warning, "pass out quick on en0 all") {
			t.Errorf("rules of another program come first: status %+v", st)
		}
		if m.anchor == "" || !strings.HasPrefix(m.main, "pass out quick on en0 all") {
			t.Error("our rules were dropped, or the other program's were changed")
		}
		m.change(func() { m.main = appleMain })
		time.Sleep(2 * time.Second)
		if st := status(); st.Block != tunservice.BlockOn || st.BlockCode != "" {
			t.Fatalf("the block did not come back: %+v", st)
		}

		rules := m.anchor
		m.took()
		m.change(func() { m.groupName = "games" })
		time.Sleep(groupEvery + 6*time.Second)
		if st := status(); st.Block != tunservice.BlockOn || !strings.Contains(st.BlockNote, "games") || st.State != tunservice.StateRunning {
			t.Errorf("the group was taken: status %+v", st)
		}
		if calls := m.took(); calls != "" || m.anchor != rules {
			t.Errorf("the block was changed: %s", calls)
		}
		// tailscaled ends: no new one is started with a group that is not
		// ours alone, the reason is shown, and the block stays.
		m.change(func() { clear(m.alive) })
		time.Sleep(2 * time.Minute)
		st := status()
		if st.State != tunservice.StateFailed || !strings.Contains(st.Problem, "games") || len(m.launched) != 1 {
			t.Errorf("after the end of tailscaled: status %+v, %d starts", st, len(m.launched))
		}
		if calls := m.took(); strings.Contains(calls, "unload") || strings.Contains(calls, "release") || m.anchor == "" || !m.enabled {
			t.Errorf("the block is gone: %s", calls)
		}
		onlyOurs(t, m)
	})
}
