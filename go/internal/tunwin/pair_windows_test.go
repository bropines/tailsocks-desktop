package tunwin

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/bropines/tailsocks-desktop/go/internal/ipc"
	"github.com/bropines/tailsocks-desktop/go/internal/vmonly"
	"github.com/tailscale/go-winio"
	"golang.org/x/sys/windows"
	"tailscale.com/safesocket"
)

// Can another user serve an instance of one of our pipes? These two tests run
// at the same time, as two users of the test VM, because a token with fewer
// rights is not another user: see step 4a of the VM test kit (not published) They change
// nothing but pipes, which end with their programs. Without their flags they
// are skipped.
//
// With kit 5 another user did serve an instance of a pipe as tailscaled made
// it then, although the prefix of its name is kept for administrators. Patch
// 99c takes that right away.

var (
	holdFor  = flag.Duration("tailsocks-vm-hold", 0, "TestPairHold: keep the pipes for so long")
	pairPipe = flag.String("tailsocks-vm-pipe", "", "TestPairInstance: "+pairProtected+", or the pipe of the real tailscaled")
	pairUser = flag.String("tailsocks-vm-user-pipe", "", "TestPairInstance: the pipe for proxy accounts, which TestPairHold prints")
)

const (
	pairProtected = `\\.\pipe\ProtectedPrefix\Administrators\TailSocks\test-daemon`
	pairOrdinary  = `\\.\pipe\tailsocks-test-daemon` // the control
	// What upstream's tailscaled gives to its pipe, so that the control does
	// not change with ours.
	pairWeakSDDL = "D:P(A;;GWGR;;;BU)(A;;GWGR;;;SY)"
	pairHello    = "hello from the holder"
)

// TestPairHold is the administrator's side. It answers one line on each
// connection, so the other side sees whether an ordinary client works.
func TestPairHold(t *testing.T) {
	if *holdFor <= 0 {
		t.Skip("NOT CHECKED: it needs -tailsocks-vm-hold")
	}
	if r := vmonly.Refusal(*vmChanges, Elevated()); r != "" {
		t.Skip("NOT CHECKED: " + r)
	}
	// As the layer and the tailscaled of a proxy account make theirs.
	userPipe, err := ipc.Path(`C:\TailSocks-test`, "pair")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []struct {
		path   string
		listen func(string) (net.Listener, error)
	}{
		{pairProtected, safesocket.Listen}, // as tailscaled makes it for TUN
		{pairOrdinary, func(path string) (net.Listener, error) { return listen(path, pairWeakSDDL) }},
		{userPipe, ipc.Listen},
	} {
		ln, err := p.listen(p.path)
		if err != nil {
			t.Fatalf("%s: %v", p.path, err)
		}
		defer safesocket.ClosePipeListener(ln)
		go func() {
			for {
				c, err := ln.Accept()
				if err != nil {
					return
				}
				go pairAnswer(c)
			}
		}()
	}
	t.Logf("the pipes are there for %v. Pass this to the other user: -tailsocks-vm-user-pipe=%s", *holdFor, userPipe)
	fmt.Printf("USER PIPE: %s\n", userPipe) // at once, unlike t.Logf
	time.Sleep(*holdFor)
}

func pairAnswer(c net.Conn) {
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	if line, err := bufio.NewReader(c).ReadString('\n'); err == nil {
		fmt.Fprintf(c, "%s: %s", pairHello, line)
		bufio.NewReader(c).ReadByte() // until the client has read it and closes
	}
}

// TestPairInstance is the other user's side.
func TestPairInstance(t *testing.T) {
	if *pairPipe == "" || *pairUser == "" {
		t.Skip("NOT CHECKED: it needs -tailsocks-vm-pipe and -tailsocks-vm-user-pipe")
	}
	// It has no administrator's rights, and must not have them.
	if r := vmonly.Refusal(*vmChanges, true); r != "" {
		t.Skip("NOT CHECKED: " + r)
	}
	if Elevated() {
		t.Fatal("NOT CHECKED: run it as an ordinary user, without an administrator's rights")
	}
	t.Logf("this user is %s", me(t))

	if owner := pairOwner(t, pairOrdinary, windows.GENERIC_READ|windows.GENERIC_WRITE); owner == me(t) {
		t.Fatalf("NOT CHECKED: this user made %s", pairOrdinary)
	}
	for _, a := range pairAccess {
		if err := instance(pairOrdinary, a.mask); err != nil {
			t.Fatalf("NOT CHECKED: the CONTROL failed (%s), so a refusal would prove nothing: %v", a.name, err)
		}
		t.Logf("CONTROL: this user can serve an instance of a pipe with upstream's rights (%s)", a.name)
	}

	t.Run("tailscaled", func(t *testing.T) {
		// What every client of tailscaled now asks for still works.
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		c, err := safesocket.ConnectContext(ctx, *pairPipe)
		if err != nil {
			t.Fatalf("an ordinary client cannot connect to %s: %v", *pairPipe, err)
		}
		defer c.Close()
		sec, err := pipeSecurityOf(c)
		if err != nil {
			t.Fatalf("NOT CHECKED: the access to %s: %v", *pairPipe, err)
		}
		t.Logf("%s belongs to %s: %+v", *pairPipe, sec.Owner, sec.ACEs)
		if sec.Owner == me(t) {
			t.Fatalf("NOT CHECKED: this user made %s", *pairPipe)
		}
		if err := checkDaemonPipe(sec); err != nil {
			t.Errorf("our client refuses it: %v", err)
		}
		if *pairPipe == pairProtected { // the real tailscaled speaks HTTP
			c.SetDeadline(time.Now().Add(5 * time.Second))
			fmt.Fprintln(c, "a line")
			if line, err := bufio.NewReader(c).ReadString('\n'); err != nil || line != pairHello+": a line\n" {
				t.Errorf("an ordinary client got %q, %v", line, err)
			}
		}
		pairRefused(t, *pairPipe)
	})

	// Only its user may even connect to the pipes of the layer and of proxy
	// accounts.
	t.Run("proxy accounts", func(t *testing.T) {
		c, err := winio.DialPipeAccessImpLevel(t.Context(), *pairUser, windows.GENERIC_READ, winio.PipeImpLevelIdentification)
		if err == nil {
			c.Close()
			t.Fatalf("ANOTHER USER CAN OPEN %s", *pairUser)
		}
		if !errors.Is(err, windows.ERROR_ACCESS_DENIED) { // "not found" would prove nothing
			t.Fatalf("NOT CHECKED: %s was not refused, it failed: %v", *pairUser, err)
		}
		t.Logf("%s: reading it is refused, %v", *pairUser, err)
		pairRefused(t, *pairUser)
	})
}

func pairOwner(t *testing.T, path string, access uint32) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, err := winio.DialPipeAccessImpLevel(ctx, path, access, winio.PipeImpLevelIdentification)
	if err != nil {
		t.Fatalf("NOT CHECKED: nobody serves %s, or this user cannot connect: %v", path, err)
	}
	defer c.Close()
	s, err := pipeSecurityOf(c)
	if err != nil {
		t.Fatalf("NOT CHECKED: who made %s: %v", path, err)
	}
	t.Logf("%s belongs to %s", path, s.Owner)
	return s.Owner
}

func pairRefused(t *testing.T, path string) {
	t.Helper()
	for _, a := range pairAccess {
		switch err := instance(path, a.mask); {
		case err == nil:
			t.Errorf("ANOTHER USER CAN SERVE AN INSTANCE OF %s (%s)", path, a.name)
		case errors.Is(err, windows.STATUS_ACCESS_DENIED):
			t.Logf("%s: serving an instance is refused (%s), %v", path, a.name, err)
		default:
			t.Errorf("NOT CHECKED: %s was not refused (%s), it failed: %v", path, a.name, err)
		}
	}
}

// pairAccess is what the other user asks for. GENERIC_WRITE also has other
// rights that users lack, so its refusal alone would not prove that nobody can
// serve an instance. An attacker would ask for less.
var pairAccess = []struct {
	name string
	mask uint32
}{
	{"as go-winio", windows.GENERIC_READ | windows.GENERIC_WRITE | windows.SYNCHRONIZE},
	{"only what users have", 0x12008b}, // see windowsSDDL in patch 99c
	{"only reading and writing", windows.FILE_READ_DATA | windows.FILE_WRITE_DATA | windows.SYNCHRONIZE},
}

// instance makes one more instance of a pipe that another program serves, and
// closes it at once. But for the access, it asks as go-winio does for each
// instance after the first one. With another type of pipe Windows could refuse
// it for that reason, and the control would show that.
//
// Only FILE_OPEN asks for what an attacker needs. CreateNamedPipe would also
// ask to make the pipe if it is gone, which the prefix may refuse for that
// reason alone.
func instance(path string, access uint32) error {
	name, err := windows.NewNTUnicodeString(strings.Replace(path, `\\.\`, `\??\`, 1))
	if err != nil {
		return err
	}
	oa := windows.OBJECT_ATTRIBUTES{ObjectName: name, Attributes: windows.OBJ_CASE_INSENSITIVE}
	oa.Length = uint32(unsafe.Sizeof(oa))
	var h windows.Handle
	var iosb windows.IO_STATUS_BLOCK
	timeout := int64(-50 * 10000) // 50 ms
	if err := windows.NtCreateNamedPipeFile(&h, access,
		&oa, &iosb, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, windows.FILE_OPEN, 0,
		windows.FILE_PIPE_REJECT_REMOTE_CLIENTS, 0, 0, 0xffffffff, 4096, 4096, &timeout); err != nil {
		return err
	}
	return windows.CloseHandle(h)
}
