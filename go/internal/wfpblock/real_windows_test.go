package wfpblock

import (
	"bytes"
	"encoding/binary"
	"errors"
	"flag"
	"net"
	"os"
	"slices"
	"testing"
	"time"
	"unicode/utf16"
	"unsafe"

	"github.com/bropines/tailsocks-desktop/go/internal/vmonly"
	"github.com/tailscale/wf"
	"golang.org/x/sys/windows"
)

// These tests are for the kit of the VM test kit (not published) TestReal* only read.
// TestVM* change the Windows Filtering Platform and need the flag, the test
// VM's marker and an administrator.

var (
	vmChanges = flag.Bool(vmonly.Flag, false, "also run the tests that change Windows; only in the disposable test VM")
	vmPeer    = flag.String("tailsocks-vm-peer", "", "IP:PORT of a TCP listener on the other test VM")
)

const (
	someProgram = `C:\Windows\System32\whoami.exe`
	ourAdapter  = "{41D98D7B-C65F-455C-A362-07D09FCE08FC}" // tsconst.OwnWintunGUID of patch 80
	noAdapter   = "{6ee4a6a5-6e1b-4b2e-9d0c-3b7d2c1f0a11}"
)

func TestRealState(t *testing.T) {
	s, err := New(someProgram, t.Logf).State()
	if err != nil {
		t.Skipf("NOT CHECKED: this user cannot read the Windows Filtering Platform: %v", err)
	}
	t.Logf("the block is %v (%d objects present, %d missing, tunnel open: %v)", s, s.Present, len(s.Missing), s.Tunnel)
}

func TestRealTunnelLUID(t *testing.T) {
	luid, ok, err := TunnelLUID(ourAdapter)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("our tunnel: number %#x, there: %v", luid, ok)
	// Windows must say "no such adapter" in a way that is not an error.
	if luid, ok, err := TunnelLUID(noAdapter); err != nil || ok {
		t.Errorf("an adapter that does not exist: %#x, %v, %v", luid, ok, err)
	}
}

// What native.go has of its own is the same as in the wf library, and Windows
// accepts the length of the security descriptor. This adds no filter.
func TestRealNative(t *testing.T) {
	for field, want := range map[Field]wf.FieldID{
		App: wf.FieldALEAppID, User: wf.FieldALEUserID, Interface: wf.FieldIPLocalInterface,
		Protocol: wf.FieldIPProtocol, RemotePort: wf.FieldIPRemotePort, RemoteAddr: wf.FieldIPRemoteAddress,
	} {
		if g := nativeFields[field]; windows.GUID(want) != (windows.GUID{Data1: g.a, Data2: g.b, Data3: g.c, Data4: g.d}) {
			t.Errorf("the field %d: %+v, want %v", field, g, want)
		}
	}
	for layer, g := range nativeLayers {
		if windows.GUID(wfLayers[layer]) != (windows.GUID{Data1: g.a, Data2: g.b, Data3: g.c, Data4: g.d}) {
			t.Errorf("%v: %+v, want %v", layer, g, wfLayers[layer])
		}
	}
	g, err := parseGUID(ProviderID)
	if want, werr := windows.GUIDFromString(ProviderID); err != nil || werr != nil ||
		want != (windows.GUID{Data1: g.a, Data2: g.b, Data3: g.c, Data4: g.d}) {
		t.Errorf("%s: %+v, want %v: %v, %v", ProviderID, g, want, err, werr)
	}

	b, err := securityDescriptor(LookupUser)
	if err != nil {
		t.Fatal(err)
	}
	words := make([]uint64, (len(b)+7)/8) // aligned
	copied := unsafe.Slice((*byte)(unsafe.Pointer(&words[0])), len(b))
	copy(copied, b)
	sd := (*windows.SECURITY_DESCRIPTOR)(unsafe.Pointer(&words[0]))
	if !sd.IsValid() || int(sd.Length()) != len(b) {
		t.Errorf("%d bytes, Windows says %d, valid %v", len(b), sd.Length(), sd.IsValid())
	}

	id, err := appID(someProgram)
	if err != nil {
		t.Fatal(err)
	}
	want, err := wf.AppID(someProgram)
	if err != nil {
		t.Fatal(err)
	}
	var text []byte
	for _, u := range append(utf16.Encode([]rune(want)), 0) {
		text = binary.LittleEndian.AppendUint16(text, u)
	}
	if !bytes.Equal(id, text) {
		t.Errorf("the ID of %s is %q, want %q", someProgram, id, text)
	}
}

// TestVMLookup adds the real filters of a lookup. It is NOT CHECKED that they
// let only LocalService out: for that see docs/TUN-TESTS.md.
func TestVMLookup(t *testing.T) {
	if r := vmonly.Refusal(*vmChanges, windows.GetCurrentProcessToken().IsElevated()); r != "" {
		t.Skip("NOT CHECKED: " + r)
	}
	var luid uint64
	all, err := net.InterfaceAddrs()
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range all {
		if n, ok := a.(*net.IPNet); ok && luid == 0 && n.IP.IsGlobalUnicast() {
			luid = luidTo(t, n.IP)
		}
	}
	if luid == 0 {
		t.Fatal("no adapter has an address")
	}
	b := New(someProgram, t.Logf)
	if s, err := b.State(); err != nil || !s.Off() {
		t.Fatalf("something of the block is there before the test: %v, %v. Take it away with: tailsocks-service reset", s, err)
	}
	t.Cleanup(func() {
		if err := b.Remove(); err != nil {
			t.Errorf("Remove: %v", err)
		}
		if s, err := b.State(); err != nil || !s.Off() {
			t.Errorf("AFTER THE TEST THE BLOCK IS NOT OFF: %v, %v. Run: tailsocks-service reset", s, err)
		}
	})
	open := func() {
		t.Helper()
		if err := errors.Join(b.Install(), b.OpenLookup(someProgram, luid, servers("192.0.2.53", "198.51.100.53", "2001:db8::53"))); err != nil {
			t.Fatal(err)
		}
		r, err := b.OpenReader()
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		for _, id := range LookupIDs() {
			if there, err := r.HasFilter(id); err != nil || !there {
				t.Fatalf("the filter %s is there: %v, %v", id, there, err)
			}
		}
	}
	gone := func(when string, on bool) {
		t.Helper()
		if s, err := b.State(); err != nil || s.Lookup || s.On() != on {
			t.Errorf("%s: %v, the lookup's filters are there: %v, %v", when, s, s.Lookup, err)
		}
	}
	open()
	if err := b.CloseLookup(); err != nil {
		t.Error(err)
	}
	gone("after CloseLookup", true)

	// Only the end of the session, without deleting anything.
	open()
	if err := b.closeSession(); err != nil {
		t.Fatal(err)
	}
	gone("after the end of the session", true)

	open()
	if err := b.Install(); err != nil {
		t.Errorf("Install during a lookup: %v", err)
	}
	gone("after Install", true)
	open()
	if err := b.Remove(); err != nil {
		t.Errorf("Remove during a lookup: %v", err)
	}
	gone("after Remove", false)

	// The open question: does Windows let another session delete the filters
	// of a dynamic one that is still open? Our service does not need it for a
	// lookup, but "reset" beside a service that hangs does, and SetTunnel
	// always does. So it is a failure if not.
	for what, f := range map[string]func(*Block) error{"Install": (*Block).Install, "Remove": (*Block).Remove} {
		open()
		if err := f(New(someProgram, t.Logf)); err != nil {
			t.Errorf("%s in another session CANNOT delete the filters of the open dynamic one: %v", what, err)
		}
		gone("after another session's "+what, what == "Install")
		if err := b.closeSession(); err != nil {
			t.Errorf("after another session's %s: %v", what, err)
		}
	}
}

// luidTo returns the number of the adapter that has this local address.
func luidTo(t *testing.T, local net.IP) uint64 {
	t.Helper()
	size := uint32(64 << 10)
	buf := make([]uint64, size/8+1)
	first := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0]))
	if err := windows.GetAdaptersAddresses(windows.AF_UNSPEC, 0, 0, first, &size); err != nil {
		t.Fatal(err)
	}
	for a := first; a != nil; a = a.Next {
		for u := a.FirstUnicastAddress; u != nil; u = u.Next {
			if u.Address.IP().Equal(local) {
				return a.Luid
			}
		}
	}
	t.Fatalf("no adapter has the address %v", local)
	return 0
}

func TestVMBlock(t *testing.T) {
	if r := vmonly.Refusal(*vmChanges, windows.GetCurrentProcessToken().IsElevated()); r != "" {
		t.Skip("NOT CHECKED: " + r)
	}
	if *vmPeer == "" {
		t.Fatal("-tailsocks-vm-peer=IP:PORT is needed: a TCP listener on the other test VM")
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var local net.IP
	dial := func() error {
		c, err := net.DialTimeout("tcp", *vmPeer, 3*time.Second)
		if err == nil {
			local = c.LocalAddr().(*net.TCPAddr).IP
			c.Close()
		}
		return err
	}
	mustReach := func(when string) {
		t.Helper()
		if err := dial(); err != nil {
			t.Fatalf("%s the peer must be reachable: %v", when, err)
		}
	}
	mustNotReach := func(when string) {
		t.Helper()
		if err := dial(); err == nil {
			t.Fatalf("%s a connection to the peer went through", when)
		} else {
			t.Logf("%s: blocked (%v)", when, err)
		}
	}
	state := func(b *Block) State {
		t.Helper()
		s, err := b.State()
		if err != nil {
			t.Fatal(err)
		}
		return s
	}

	other := New(someProgram, t.Logf)
	if s := state(other); !s.Off() {
		t.Fatalf("something of the block is there before the test: %v. Take it away with: tailsocks-service reset", s)
	}
	mustReach("CONTROL, before the block:")
	tunnel := luidTo(t, local)
	loop, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer loop.Close()
	t.Cleanup(func() {
		if err := other.Remove(); err != nil {
			t.Errorf("Remove: %v", err)
		}
		if s, err := other.State(); err != nil || !s.Off() {
			t.Errorf("AFTER THE TEST THE BLOCK IS NOT OFF: %v, %v. Run: tailsocks-service reset", s, err)
		}
		if err := dial(); err != nil {
			t.Errorf("CONTROL, after Remove: the peer is not reachable: %v", err)
		}
	})

	// Only another program is let out: this one is blocked.
	if err := other.Install(); err != nil {
		t.Fatal(err)
	}
	if s := state(other); !s.On() || s.Tunnel {
		t.Fatalf("after Install: %v, tunnel %v", s, s.Tunnel)
	}
	mustNotReach("the block is on, this program is not tailscaled:")
	if c, err := net.DialTimeout("tcp", loop.Addr().String(), 3*time.Second); err != nil {
		t.Errorf("loopback is blocked: %v", err)
	} else {
		c.Close()
	}
	// Does Windows' list show all of our filters? Removing those of another
	// version depends on it.
	e, err := other.Open()
	if err != nil {
		t.Fatal(err)
	}
	listed, err := e.OwnFilters()
	e.Close()
	if err != nil {
		t.Errorf("the list of all filters cannot be read: %v", err)
	}
	for _, f := range Base(someProgram) {
		if !slices.Contains(listed, f.ID) {
			t.Errorf("the list of all filters does not show %q: such a filter of another version would not be found", f.Name)
		}
	}
	if err := other.Install(); err != nil || !state(other).On() { // again
		t.Fatalf("the second Install: %v", err)
	}

	// The program by its path: now this test is "tailscaled".
	if err := New(self, t.Logf).Install(); err != nil {
		t.Fatal(err)
	}
	mustReach("the block names this program:")
	// Windows takes the filter for strayed connections, and it does not stop
	// one whose next hop is the adapter of its own address. That it stops the
	// others needs weak host sends: docs/TUN-TESTS.md.
	if _, err := New(self, t.Logf).SetTunnel(tunnel); err != nil {
		t.Fatal(err)
	}
	mustReach("this program, in the tunnel:")
	if _, err := New(self, t.Logf).SetTunnel(0); err != nil {
		t.Fatal(err)
	}
	if err := other.Install(); err != nil {
		t.Fatal(err)
	}
	mustNotReach("the block names another program again:")

	// The tunnel by its adapter: the one that leads to the peer stands in.
	if warn, err := other.SetTunnel(tunnel); err != nil {
		t.Fatal(err)
	} else if warn != "" {
		t.Errorf("passing on through the tunnel could not be opened: %s", warn)
	}
	if !state(other).Tunnel {
		t.Error("the state does not show the open tunnel")
	}
	mustReach("the adapter is the tunnel:")
	if _, err := other.SetTunnel(tunnel + 1<<24); err != nil { // the next adapter's number
		t.Fatal(err)
	}
	mustNotReach("another adapter is the tunnel:")
	if _, err := other.SetTunnel(0); err != nil {
		t.Fatal(err)
	}
	mustNotReach("the tunnel is closed:")

	// Someone deletes a filter of ours.
	e, err = other.Open()
	if err != nil {
		t.Fatal(err)
	}
	var block Filter
	for _, f := range Base(someProgram) {
		if !f.Permit && f.Life == Persistent && f.Layer == ConnectV4 {
			block = f
		}
	}
	err = e.DeleteFilter(block.ID)
	e.Close()
	if err != nil {
		t.Fatal(err)
	}
	if s := state(other); s.On() || s.Off() || len(s.Missing) != 1 || s.Missing[0] != block.Name {
		t.Errorf("after one filter was deleted: %v, missing %q", s, s.Missing)
	}
	if host, _, _ := net.SplitHostPort(*vmPeer); net.ParseIP(host).To4() != nil {
		mustReach("CONTROL, the IPv4 block is deleted:")
	}
	if err := other.Install(); err != nil || !state(other).On() {
		t.Fatalf("the repair: %v", err)
	}
	mustNotReach("the block is repaired:")
}
