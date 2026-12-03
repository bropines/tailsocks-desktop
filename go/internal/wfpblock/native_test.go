package wfpblock

import (
	"bytes"
	"errors"
	"net/netip"
	"runtime"
	"slices"
	"testing"
	"unicode/utf16"
	"unsafe"

	"github.com/bropines/tailsocks-desktop/go/internal/hev"
	"tailscale.com/tsconst"
)

// The numbers are those of Windows' headers for 64-bit systems.
func TestNativeLayout(t *testing.T) {
	if err := checkNative(); err != nil {
		t.Skipf("NOT CHECKED: %v", err)
	}
	var (
		b  fwpBlob
		v  fwpValue
		c  fwpCondition
		f  fwpFilter
		s  fwpSession
		at = func(got uintptr, want uintptr, what string) {
			t.Helper()
			if got != want {
				t.Errorf("%s: %d, want %d", what, got, want)
			}
		}
	)
	at(unsafe.Sizeof(guid{}), 16, "a GUID")
	at(unsafe.Sizeof(b), 16, "a blob")
	at(unsafe.Offsetof(b.data), 8, "a blob's data")
	at(unsafe.Sizeof(v), 16, "a value")
	at(unsafe.Offsetof(v.value), 8, "a value's value")
	at(unsafe.Sizeof(c), 40, "a condition")
	at(unsafe.Offsetof(c.match), 16, "a condition's match")
	at(unsafe.Offsetof(c.value), 24, "a condition's value")

	at(unsafe.Sizeof(f), 200, "a filter")
	for what, got := range map[string][2]uintptr{
		"display":      {unsafe.Offsetof(f.display), 16},
		"flags":        {unsafe.Offsetof(f.flags), 32},
		"provider":     {unsafe.Offsetof(f.provider), 40},
		"providerData": {unsafe.Offsetof(f.providerData), 48},
		"layer":        {unsafe.Offsetof(f.layer), 64},
		"sublayer":     {unsafe.Offsetof(f.sublayer), 80},
		"weight":       {unsafe.Offsetof(f.weight), 96},
		"numConds":     {unsafe.Offsetof(f.numConds), 112},
		"conds":        {unsafe.Offsetof(f.conds), 120},
		"action":       {unsafe.Offsetof(f.action), 128},
		"context":      {unsafe.Offsetof(f.context), 152},
		"reserved":     {unsafe.Offsetof(f.reserved), 168},
		"id":           {unsafe.Offsetof(f.id), 176},
		"effective":    {unsafe.Offsetof(f.effective), 184},
	} {
		at(got[0], got[1], "a filter's "+what)
	}
	at(unsafe.Offsetof(f.action.callout), 4, "an action's callout")

	at(unsafe.Sizeof(s), 72, "a session")
	for what, got := range map[string][2]uintptr{
		"display":    {unsafe.Offsetof(s.display), 16},
		"flags":      {unsafe.Offsetof(s.flags), 32},
		"wait":       {unsafe.Offsetof(s.wait), 36},
		"processID":  {unsafe.Offsetof(s.processID), 40},
		"sid":        {unsafe.Offsetof(s.sid), 48},
		"username":   {unsafe.Offsetof(s.username), 56},
		"kernelMode": {unsafe.Offsetof(s.kernelMode), 64},
	} {
		at(got[0], got[1], "a session's "+what)
	}
}

// pointed is what a value points to.
func pointed[T any](v fwpValue) T { return **(**T)(unsafe.Pointer(&v.value)) }

// Everything that Windows reads, as it reads it. Above all the security
// descriptor has exactly its own length.
func TestNativeFilter(t *testing.T) {
	if err := checkNative(); err != nil {
		t.Skipf("NOT CHECKED: %v", err)
	}
	app, sd := []byte("the ID of a program"), bytes.Repeat([]byte{7}, 49)
	bytesOf := func(c Cond) ([]byte, error) {
		switch {
		case c.Field == App && c.Path == lookupExe:
			return app, nil
		case c.Field == User && c.SDDL == LookupUser:
			return sd, nil
		}
		return nil, errors.New("a wrong condition")
	}
	fs := Lookup(lookupExe, 0x0006008001000000, servers("192.168.1.1", "10.0.0.53", "fd00::53"))
	if len(fs) != 2 {
		t.Fatalf("%d filters", len(fs))
	}
	for _, f := range fs {
		var p runtime.Pinner
		defer p.Unpin()
		n, err := native(&p, f, bytesOf)
		if err != nil {
			t.Fatal(err)
		}
		runtime.GC() // what nothing holds would be gone
		for _, id := range []struct {
			got  guid
			want string
		}{{n.key, f.ID}, {*n.provider, ProviderID}, {n.sublayer, SublayerID}} {
			if want, err := parseGUID(id.want); err != nil || id.got != want {
				t.Errorf("%s: %+v, %v", id.want, id.got, err)
			}
		}
		name := utf16.Encode([]rune(f.Name))
		if got := unsafe.Slice(n.display.name, len(name)+1); !slices.Equal(got[:len(name)], name) || got[len(name)] != 0 {
			t.Errorf("the name is %q", string(utf16.Decode(got)))
		}
		if n.layer != nativeLayers[f.Layer] || n.flags != 0 || n.action.kind != 0x1002 || n.action.callout != (guid{}) ||
			n.context != [2]uint64{} || n.reserved != nil || n.providerData != (fwpBlob{}) || n.display.description != nil {
			t.Errorf("%s: %+v", f.Name, *n)
		}
		if n.weight.kind != fwpUint64 || pointed[uint64](n.weight) != weightLookup {
			t.Errorf("%s: the weight %+v", f.Name, n.weight)
		}

		got := unsafe.Slice(n.conds, n.numConds)
		if len(got) != len(f.Conds) {
			t.Fatalf("%s: %d conditions, want %d", f.Name, len(got), len(f.Conds))
		}
		for i, c := range f.Conds {
			v := got[i].value
			if got[i].field != nativeFields[c.Field] || got[i].match != 0 {
				t.Errorf("%s, condition %d: %+v", f.Name, i, got[i])
			}
			ok := false
			switch c.Field {
			case App, User:
				blob := pointed[fwpBlob](v)
				want, kind := app, uint32(fwpByteBlob)
				if c.Field == User {
					want, kind = sd, fwpSecurity
				}
				ok = v.kind == kind && int(blob.size) == len(want) && bytes.Equal(unsafe.Slice(blob.data, len(want)), want)
			case Interface:
				ok = v.kind == fwpUint64 && pointed[uint64](v) == c.LUID
			case Protocol:
				ok = v == fwpValue{fwpUint8, uintptr(c.Num)}
			case RemotePort:
				ok = v == fwpValue{fwpUint16, 53}
			case RemoteAddr:
				switch c.Net.Addr().String() {
				case "192.168.1.1":
					ok = v == fwpValue{fwpUint32, 0xc0a80101}
				case "10.0.0.53":
					ok = v == fwpValue{fwpUint32, 0x0a000035}
				case "fd00::53":
					ok = v.kind == fwpByteArray16 && pointed[[16]byte](v) == netip.MustParseAddr("fd00::53").As16()
				}
			}
			if !ok {
				t.Errorf("%s, condition %d for the field %d: %+v", f.Name, i, c.Field, v)
			}
		}
	}
}

// Whatever is not exactly a filter of a lookup is refused. Nothing is left
// out: without one of its conditions a permit would match more.
func TestNativeRefuses(t *testing.T) {
	if err := checkNative(); err != nil {
		t.Skipf("NOT CHECKED: %v", err)
	}
	good := func(Cond) ([]byte, error) { return []byte{1}, nil }
	lookup := func() Filter { return Lookup(lookupExe, ethernet, servers("192.168.1.1"))[0] }
	var p runtime.Pinner
	defer p.Unpin()
	if _, err := native(&p, lookup(), good); err != nil {
		t.Fatalf("CONTROL: %v", err)
	}
	for what, change := range map[string]func(*Filter){
		"it stays":                func(f *Filter) { f.Life = Persistent },
		"it blocks":               func(f *Filter) { f.Permit = false },
		"another layer":           func(f *Filter) { f.Layer = AcceptV4 },
		"no condition":            func(f *Filter) { f.Conds = nil },
		"an unknown field":        func(f *Filter) { f.Conds = append(f.Conds, Cond{Field: Loopback}) },
		"a bad ID":                func(f *Filter) { f.ID = "{1}" },
		"a range of addresses":    func(f *Filter) { f.Conds = append(f.Conds, addr(RemoteAddr, netip.MustParsePrefix("10.0.0.0/8"))) },
		"IPv6 in the IPv4 filter": func(f *Filter) { f.Conds = append(f.Conds, addr(RemoteAddr, netip.MustParsePrefix("fd00::1/128"))) },
		"no address":              func(f *Filter) { f.Conds = append(f.Conds, Cond{Field: RemoteAddr}) },
		"a strange protocol":      func(f *Filter) { f.Conds = append(f.Conds, num(Protocol, 256+protoUDP)) },
	} {
		f := lookup()
		change(&f)
		if n, err := native(&p, f, good); err == nil {
			t.Errorf("%s: %+v", what, *n)
		}
	}
	for what, bytesOf := range map[string]func(Cond) ([]byte, error){
		"Windows says no": func(Cond) ([]byte, error) { return []byte{1}, errors.New("Windows says no") },
		"it is empty":     func(Cond) ([]byte, error) { return nil, nil },
	} {
		for _, field := range []Field{App, User} {
			_, err := native(&p, lookup(), func(c Cond) ([]byte, error) {
				if c.Field == field {
					return bytesOf(c)
				}
				return good(c)
			})
			if err == nil {
				t.Errorf("the field %d, %s: no error", field, what)
			}
		}
	}
}

// Both adapters' IDs reach Windows in braces: hev's is kept without them for
// its configuration, ours has them (PC run, 03.12: "Invalid class string").
func TestAdapterGUID(t *testing.T) {
	for in, want := range map[string]string{
		hev.WindowsGUID:                          "{6d2a3f4e-8b1c-4e5a-9f07-2b8c1d4e6a53}",
		tsconst.OwnWintunGUID:                    "{41d98d7b-c65f-455c-a362-07d09fce08fc}",
		"{6D2A3F4E-8B1C-4E5A-9F07-2B8C1D4E6A53}": "{6d2a3f4e-8b1c-4e5a-9f07-2b8c1d4e6a53}",
	} {
		got, err := AdapterGUID(in)
		if err != nil || got != want {
			t.Errorf("%q: %q, %v; want %q", in, got, err, want)
			continue
		}
		// The same bytes as the form without braces.
		a, err1 := parseGUID(got)
		b, err2 := parseGUID(in)
		if err1 != nil || err2 != nil || a != b {
			t.Errorf("%q: %v %v %v %v", in, a, b, err1, err2)
		}
	}
	for _, bad := range []string{"", "{}", "{6d2a3f4e-8b1c-4e5a-9f07-2b8c1d4e6a53", "6d2a3f4e8b1c-4e5a-9f07-2b8c1d4e6a53-",
		"{{6d2a3f4e-8b1c-4e5a-9f07-2b8c1d4e6a5}}", "6d2a3f4e-8b1c-4e5a-9f07-2b8c1d4e6a5g", "TailSocksHev"} {
		if got, err := AdapterGUID(bad); err == nil {
			t.Errorf("%q accepted as %q", bad, got)
		}
	}
}
