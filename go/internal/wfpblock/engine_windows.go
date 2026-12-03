package wfpblock

import (
	"errors"
	"fmt"
	"sync"
	"syscall"
	"unsafe"

	"github.com/tailscale/wf"
	"golang.org/x/sys/windows"
)

// NOT CHECKED: nothing in this file has run on Windows. It is built and
// vetted for Windows; the VM test kit (not published) has the steps that try it.

// New returns the block for the tailscaled.exe at this path, on the real
// Windows Filtering Platform. Changing it needs an administrator.
func New(tailscaled string, logf func(string, ...any)) *Block {
	return &Block{
		Tailscaled:  tailscaled,
		Open:        func() (Engine, error) { return openEngine() },
		OpenReader:  func() (Reader, error) { return openReader() },
		Logf:        logf,
		OpenSession: func() (Session, error) { return openSession() },
	}
}

var (
	fwpuclnt          = windows.NewLazySystemDLL("fwpuclnt.dll")
	procEngineOpen    = fwpuclnt.NewProc("FwpmEngineOpen0")
	procEngineClose   = fwpuclnt.NewProc("FwpmEngineClose0")
	procFilterByKey   = fwpuclnt.NewProc("FwpmFilterGetByKey0")
	procSublayerByKey = fwpuclnt.NewProc("FwpmSubLayerGetByKey0")
	procProviderByKey = fwpuclnt.NewProc("FwpmProviderGetByKey0")
	procFreeMemory    = fwpuclnt.NewProc("FwpmFreeMemory0")
)

const rpcAuthnWinNT = 10 // RPC_C_AUTHN_WINNT

// reader asks Windows for one object at a time, by its ID. The answer is
// only freed, never read, so no layout of Windows' structures is needed. The
// library below can only list all filters of all programs, and gives up on
// the first one that it does not understand.
type reader struct{ h windows.Handle }

func openReader() (*reader, error) {
	for _, p := range []*windows.LazyProc{procEngineOpen, procEngineClose, procFilterByKey, procSublayerByKey, procProviderByKey, procFreeMemory} {
		if err := p.Find(); err != nil {
			return nil, err
		}
	}
	var h windows.Handle
	// No session settings: the default session is not dynamic, and this
	// one adds nothing anyway.
	if code, _, _ := procEngineOpen.Call(0, rpcAuthnWinNT, 0, 0, uintptr(unsafe.Pointer(&h))); code != 0 {
		return nil, fmt.Errorf("FwpmEngineOpen0: %w", syscall.Errno(uint32(code)))
	}
	return &reader{h}, nil
}

func (r *reader) Close() error {
	if r.h == 0 {
		return nil
	}
	code, _, _ := procEngineClose.Call(uintptr(r.h))
	r.h = 0
	if code != 0 {
		return fmt.Errorf("FwpmEngineClose0: %w", syscall.Errno(uint32(code)))
	}
	return nil
}

func (r *reader) has(p *windows.LazyProc, id string, notFound windows.Handle) (bool, error) {
	guid, err := windows.GUIDFromString(id)
	if err != nil {
		return false, fmt.Errorf("%s: %w", id, err)
	}
	var object uintptr // Windows' own memory
	code, _, _ := p.Call(uintptr(r.h), uintptr(unsafe.Pointer(&guid)), uintptr(unsafe.Pointer(&object)))
	switch {
	case code == 0:
		procFreeMemory.Call(uintptr(unsafe.Pointer(&object)))
		return true, nil
	case uint32(code) == uint32(notFound):
		return false, nil
	}
	return false, fmt.Errorf("%s %s: %w", p.Name, id, syscall.Errno(uint32(code)))
}

func (r *reader) HasProvider() (bool, error) {
	return r.has(procProviderByKey, ProviderID, windows.FWP_E_PROVIDER_NOT_FOUND)
}

func (r *reader) HasSublayer() (bool, error) {
	return r.has(procSublayerByKey, SublayerID, windows.FWP_E_SUBLAYER_NOT_FOUND)
}

func (r *reader) HasFilter(id string) (bool, error) {
	return r.has(procFilterByKey, id, windows.FWP_E_FILTER_NOT_FOUND)
}

// engine changes the objects with the library that tailscaled itself uses
// for its own, dynamic filters. Its session is not dynamic: what it adds
// stays after it is closed.
type engine struct {
	*reader
	s        *wf.Session
	provider wf.ProviderID
	sublayer wf.SublayerID
}

func openEngine() (*engine, error) {
	p, err := windows.GUIDFromString(ProviderID)
	if err != nil {
		return nil, err
	}
	sl, err := windows.GUIDFromString(SublayerID)
	if err != nil {
		return nil, err
	}
	r, err := openReader()
	if err != nil {
		return nil, err
	}
	s, err := wf.New(&wf.Options{Name: ProviderName, Dynamic: false})
	if err != nil {
		r.Close()
		return nil, err
	}
	return &engine{r, s, wf.ProviderID(p), wf.SublayerID(sl)}, nil
}

func (e *engine) Close() error { return errors.Join(e.s.Close(), e.reader.Close()) }

// is reports whether err is this code of Windows.
func is(err error, code windows.Handle) bool {
	var errno syscall.Errno
	return errors.As(err, &errno) && uint32(errno) == uint32(code)
}

// gone turns "it does not exist" into success.
func gone(err error, code windows.Handle) error {
	if is(err, code) {
		return nil
	}
	return err
}

// The provider names no service: Windows would turn its filters off whenever
// that service does not run, and the block must hold exactly then.
func (e *engine) AddProvider() error {
	return e.s.AddProvider(&wf.Provider{
		ID: e.provider, Name: ProviderName, Persistent: true,
		Description: "Blocks traffic that does not use the TailSocks tunnel. Remove with: tailsocks-service reset",
	})
}

// The sublayer has the highest weight, so that no other program's sublayer
// decides before it. A block cannot be undone by a later sublayer.
func (e *engine) AddSublayer() error {
	return e.s.AddSublayer(&wf.Sublayer{
		ID: e.sublayer, Name: SublayerName, Persistent: true, Provider: e.provider, Weight: 0xffff,
	})
}

func (e *engine) DeleteSublayer() error {
	return gone(e.s.DeleteSublayer(e.sublayer), windows.FWP_E_SUBLAYER_NOT_FOUND)
}

func (e *engine) DeleteProvider() error {
	return gone(e.s.DeleteProvider(e.provider), windows.FWP_E_PROVIDER_NOT_FOUND)
}

func (e *engine) DeleteFilter(id string) error {
	guid, err := windows.GUIDFromString(id)
	if err != nil {
		return err
	}
	return gone(e.s.DeleteRule(wf.RuleID(guid)), windows.FWP_E_FILTER_NOT_FOUND)
}

var wfLayers = [layers]wf.LayerID{
	ConnectV4: wf.LayerALEAuthConnectV4,
	ConnectV6: wf.LayerALEAuthConnectV6,
	AcceptV4:  wf.LayerALEAuthRecvAcceptV4,
	AcceptV6:  wf.LayerALEAuthRecvAcceptV6,
	ForwardV4: wf.LayerIPForwardV4,
	ForwardV6: wf.LayerIPForwardV6,
}

func (e *engine) AddFilter(f Filter) error {
	if f.Life == OneLookup {
		return errors.New("such a filter is only for its own session")
	}
	r, err := newRule(f, e.provider, e.sublayer)
	if err != nil {
		return err
	}
	if f.Life == UntilRestart {
		// The tunnel's filters belong to a session of this process that
		// Windows ends with the process, also after a crash, and then it
		// deletes them itself: nothing of ours has to run for the tunnel's
		// number to be closed again. tailscaled ends with the service too,
		// so the tunnel is of no use by then. The filters that block are not
		// in this session and stay.
		s, err := tunnelSession()
		if err != nil {
			return fmt.Errorf("the session for the tunnel's filters: %w", err)
		}
		return s.AddRule(r)
	}
	return e.s.AddRule(r)
}

func newRule(f Filter, provider wf.ProviderID, sublayer wf.SublayerID) (*wf.Rule, error) {
	guid, err := windows.GUIDFromString(f.ID)
	if err != nil {
		return nil, err
	}
	r := &wf.Rule{
		ID: wf.RuleID(guid), Name: f.Name,
		Layer: wfLayers[f.Layer], Sublayer: sublayer, Provider: provider,
		Weight: f.Weight, Action: wf.ActionBlock,
		// Windows refuses a filter that is both.
		Persistent: f.Life == Persistent, BootTime: f.Life == BootTime,
	}
	if f.Permit {
		// A permit of ours does not keep another program's sublayer, such
		// as the Windows firewall, from blocking.
		r.Action = wf.ActionPermit
	}
	for _, c := range f.Conds {
		m, err := match(c)
		if err != nil {
			return nil, err
		}
		r.Conditions = append(r.Conditions, m)
	}
	return r, nil
}

var tunnel struct {
	sync.Mutex
	s *wf.Session
}

// tunnelSession is opened once and never closed: its end is the end of this
// process. NOT CHECKED: that Windows deletes its filters then is from
// Microsoft's description of dynamic sessions, see the VM test kit (not published)
func tunnelSession() (*wf.Session, error) {
	tunnel.Lock()
	defer tunnel.Unlock()
	if tunnel.s == nil {
		s, err := wf.New(&wf.Options{Name: ProviderName + ": the tunnel", Dynamic: true})
		if err != nil {
			return nil, err
		}
		tunnel.s = s
	}
	return tunnel.s, nil
}

func match(c Cond) (*wf.Match, error) {
	m := &wf.Match{Op: wf.MatchTypeEqual}
	switch c.Field {
	case App:
		id, err := wf.AppID(c.Path)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", c.Path, err)
		}
		m.Field, m.Value = wf.FieldALEAppID, id
	case Loopback:
		m.Field, m.Op, m.Value = wf.FieldFlags, wf.MatchTypeFlagsAllSet, wf.ConditionFlagIsLoopback
	case NotLoopback:
		m.Field, m.Op, m.Value = wf.FieldFlags, wf.MatchTypeFlagsNoneSet, wf.ConditionFlagIsLoopback
	case Protocol:
		m.Field, m.Value = wf.FieldIPProtocol, wf.IPProto(c.Num)
	case LocalPort:
		m.Field, m.Value = wf.FieldIPLocalPort, c.Num
	case RemotePort:
		m.Field, m.Value = wf.FieldIPRemotePort, c.Num
	case LocalAddr, RemoteAddr:
		m.Field = wf.FieldIPLocalAddress
		if c.Field == RemoteAddr {
			m.Field = wf.FieldIPRemoteAddress
		}
		m.Value = c.Net
		if c.Net.IsSingleIP() {
			m.Value = c.Net.Addr()
		}
	case Interface:
		m.Field, m.Value = wf.FieldIPLocalInterface, c.LUID
	case OutInterface:
		m.Field, m.Value = wf.FieldIPForwardInterface, c.LUID
	case NotNextHop:
		m.Field, m.Op, m.Value = wf.FieldIPNexthopInterface, wf.MatchTypeNotEqual, c.LUID
	default: // also User, see native.go
		return nil, fmt.Errorf("unknown field %d", c.Field)
	}
	return m, nil
}

// OwnFilters lists all filters of the computer and keeps ours. If the library
// cannot read another program's filter, this fails.
func (e *engine) OwnFilters() ([]string, error) {
	rules, err := e.s.Rules()
	if err != nil {
		return nil, err
	}
	var ours []string
	for _, r := range rules {
		if r.Provider == e.provider {
			ours = append(ours, guidString(windows.GUID(r.ID)))
		}
	}
	return ours, nil
}

// guidString is the form of the IDs in rules.go.
func guidString(g windows.GUID) string {
	return fmt.Sprintf("{%08x-%04x-%04x-%x-%x}", g.Data1, g.Data2, g.Data3, g.Data4[:2], g.Data4[2:])
}

// TunnelLUID returns the number of the adapter with this ID, which is how
// Windows names our tunnel in a filter. ok is false if there is none now.
func TunnelLUID(adapterGUID string) (luid uint64, ok bool, err error) {
	id, err := AdapterGUID(adapterGUID)
	if err != nil {
		return 0, false, err
	}
	guid, err := windows.GUIDFromString(id)
	if err != nil {
		return 0, false, err
	}
	if err := procGUIDToLUID.Find(); err != nil {
		return 0, false, err
	}
	code, _, _ := procGUIDToLUID.Call(uintptr(unsafe.Pointer(&guid)), uintptr(unsafe.Pointer(&luid)))
	switch windows.Errno(code) {
	case 0:
		return luid, luid != 0, nil
	case windows.ERROR_INVALID_PARAMETER, windows.ERROR_NOT_FOUND, windows.ERROR_FILE_NOT_FOUND:
		return 0, false, nil // this is how it says that there is no such adapter
	}
	return 0, false, fmt.Errorf("ConvertInterfaceGuidToLuid: %w", windows.Errno(code))
}

var procGUIDToLUID = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("ConvertInterfaceGuidToLuid")
