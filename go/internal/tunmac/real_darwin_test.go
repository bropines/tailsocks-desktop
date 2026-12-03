package tunmac

import (
	"flag"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/vmonly"
)

// These tests call pfctl and change pf. Each one first asks vm, which lets it
// run only with the flag, as root, in a VM that has the marker file and is
// not the VM of the exit node spike. Everywhere else they are skipped and
// call nothing. docs/TUN-TESTS.md has the steps and their results.

var (
	vmChanges = flag.Bool(vmonly.Flag, false, "also run the tests that change macOS; only in a disposable test VM")
	vmPeer    = flag.String("tailsocks-vm-peer", "", "IP:PORT of a TCP listener outside the VM, such as on the computer that runs it")
)

const dialEnv = "TAILSOCKS_VM_DIAL"

func vm(t *testing.T) *PF {
	t.Helper()
	if r := vmonly.MacRefusal(*vmChanges, os.Getuid() == 0); r != "" {
		t.Skip("NOT CHECKED: " + r)
	}
	h := NewHost()
	return NewPF(h, t.TempDir(), h.Boot)
}

// TestVMOutputs shows what pfctl really prints, which the parsers here only
// know from memory. Run it first: if it fails, the block cannot work.
func TestVMOutputs(t *testing.T) {
	p := vm(t)
	for _, args := range [][]string{{"-s", "info"}, {"-s", "rules"}, {"-s", "References"}, {"-a", Anchor, "-s", "rules"}, {"-a", parent, "-s", "Anchors"}} {
		out, stderr, err := p.run.PFCtl(t.Context(), "", args...)
		t.Logf("pfctl %s: error %v\nstdout:\n%s\nstderr:\n%s", strings.Join(args, " "), err, out, stderr)
	}
	info, _, err := p.pfctl("", "-s", "info")
	ok(t, err)
	if _, known := parseInfo(info); !known {
		t.Error("parseInfo does not understand pfctl -s info")
	}
	main, _, err := p.pfctl("", "-s", "rules")
	ok(t, err)
	if referenced, before := parseMain(main); !referenced {
		t.Errorf("the main ruleset of this VM does not look into %s; rules before: %q", reference, before)
	}
	// Our anchor is not there yet: that must read as "no rules", not fail.
	st, err := p.State()
	ok(t, err)
	if !st.Empty || st.Rules {
		t.Errorf("a missing anchor reads as %+v", st)
	}
}

// TestVMBlock loads and removes the block and compares everything that is
// not ours before and after.
func TestVMBlock(t *testing.T) {
	p := vm(t)
	snapshot := func() (main, references string, enabled bool) {
		t.Helper()
		main, _, err := p.pfctl("", "-s", "rules")
		ok(t, err)
		references, _, err = p.pfctl("", "-s", "References")
		ok(t, err)
		info, _, err := p.pfctl("", "-s", "info")
		ok(t, err)
		enabled, _ = parseInfo(info)
		// The time stamps of the references change.
		var tokens []string
		for _, line := range strings.Split(references, "\n") {
			if f := strings.Fields(line); len(f) >= 3 {
				tokens = append(tokens, f[2])
			}
		}
		return main, strings.Join(tokens, " "), enabled
	}
	main, references, enabled := snapshot()
	t.Cleanup(func() { p.Remove() })
	for _, lan := range []bool{false, true, false} {
		ok(t, p.Install(lan))
		st, err := p.State()
		ok(t, err)
		if !st.On() || st.LAN != lan {
			t.Fatalf("after Install(%v): %+v", lan, st)
		}
		out, _, _ := p.pfctl("", "-a", Anchor, "-s", "rules")
		t.Logf("our rules as pf prints them:\n%s", out)
	}
	if _, now, _ := snapshot(); len(strings.Fields(now)) != len(strings.Fields(references))+1 {
		t.Errorf("we hold not exactly one reference: before %q, now %q", references, now)
	}
	// Another program flushes our anchor: seen, and repaired.
	_, _, err := p.pfctl("", "-a", Anchor, "-F", "rules")
	ok(t, err)
	if st, err := p.State(); err != nil || st.On() {
		t.Errorf("after a flush of our anchor: %+v, %v", st, err)
	}
	ok(t, p.Install(false))
	ok(t, p.Remove())
	st, err := p.State()
	ok(t, err)
	if st.On() || !st.Empty {
		t.Errorf("after Remove: %+v", st)
	}
	if main2, references2, enabled2 := snapshot(); main2 != main || references2 != references || enabled2 != enabled {
		t.Errorf("what is not ours changed:\nmain ruleset before:\n%s\nafter:\n%s\nreferences %q, then %q; enabled %v, then %v",
			main, main2, references, references2, enabled, enabled2)
	}
}

// TestVMWhoGetsOut proves with real connections what the rules let out: a
// program of root with our group, and nobody else. It needs -tailsocks-vm-peer.
func TestVMWhoGetsOut(t *testing.T) {
	p := vm(t)
	if *vmPeer == "" {
		t.Skip("NOT CHECKED: needs -tailsocks-vm-peer=IP:PORT of a TCP listener outside the VM")
	}
	dial := func(uid, gid uint32) error {
		c := exec.Command(os.Args[0], "-test.run=^TestVMDialHelper$", "-"+vmonly.Flag)
		c.Env = append(os.Environ(), dialEnv+"="+*vmPeer)
		c.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: uid, Gid: gid}}
		out, err := c.CombinedOutput()
		t.Logf("user %d, group %d: %v %s", uid, gid, err, strings.TrimSpace(string(out)))
		return err
	}
	// CONTROL: without the block everyone gets out.
	ok(t, p.Remove())
	for _, who := range [][2]uint32{{0, 0}, {0, BlockGID}, {501, 20}} {
		if err := dial(who[0], who[1]); err != nil {
			t.Fatalf("control: without the block user %d with group %d does not reach %s: %v", who[0], who[1], *vmPeer, err)
		}
	}
	t.Cleanup(func() { p.Remove() })
	ok(t, p.Install(false))
	if err := dial(0, BlockGID); err != nil {
		t.Errorf("root with our group, as tailscaled runs, is blocked: %v", err)
	}
	for _, who := range [][2]uint32{{0, 0}, {501, 20}, {501, BlockGID}} {
		if err := dial(who[0], who[1]); err == nil {
			t.Errorf("user %d with group %d got out through the block", who[0], who[1])
		}
	}
	ok(t, p.Remove())
	if err := dial(501, 20); err != nil {
		t.Errorf("after Remove an ordinary user is still blocked: %v", err)
	}
}

// TestVMGroup makes and deletes a real group. This process must see both at
// once: macOS itself lets it remember a deleted one for minutes.
func TestVMGroup(t *testing.T) {
	vm(t)
	h, edit := NewHost(), func(args ...string) ([]byte, error) {
		return exec.Command("/usr/sbin/dseditgroup", append([]string{"-o"}, args...)...).CombinedOutput()
	}
	want := func(when, want string) {
		t.Helper()
		if name, err := h.GroupName(BlockGID); err != nil || name != want {
			t.Fatalf("%s: %q, %v", when, name, err)
		}
	}
	want("before", "")
	const group = "tailsockstest"
	if out, err := edit("create", "-i", strconv.Itoa(BlockGID), group); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	t.Cleanup(func() { edit("delete", group) })
	want("made", group)
	if out, err := edit("delete", group); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	want("deleted", "")
}

// TestVMDialHelper is the program that TestVMWhoGetsOut starts as other users.
func TestVMDialHelper(t *testing.T) {
	addr := os.Getenv(dialEnv)
	if addr == "" {
		t.Skip("only as a helper of TestVMWhoGetsOut")
	}
	c, err := net.DialTimeout("tcp", addr, 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
}
