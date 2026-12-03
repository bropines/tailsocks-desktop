package wfpblock

import (
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"unicode/utf16"
	"unsafe"
)

// The filters of a lookup go to Windows without the wf library, which cannot
// add a condition for a user: it converts the security descriptor with
// ToSelfRelative, which refuses the form that every way to make one from text
// returns, and for the other form it passes the length of the wrong one, so
// Windows would read past the end. All other filters use wf.
//
// These are Windows' structures from fwpmtypes.h and fwptypes.h, as they are
// on 64-bit systems. They are here and not in a file for Windows, so that
// the sizes and what they contain are tested everywhere.

type guid struct {
	a    uint32
	b, c uint16
	d    [8]byte
}

// parseGUID takes the form of the IDs in rules.go.
func parseGUID(s string) (g guid, err error) {
	b, err := hex.DecodeString(strings.ReplaceAll(strings.Trim(s, "{}"), "-", ""))
	if err != nil || len(b) != 16 {
		return g, fmt.Errorf("%q is not an ID", s)
	}
	g = guid{binary.BigEndian.Uint32(b), binary.BigEndian.Uint16(b[4:]), binary.BigEndian.Uint16(b[6:]), [8]byte(b[8:])}
	return g, nil
}

// AdapterGUID returns an adapter's ID in the form that Windows' parsers
// (windows.GUIDFromString, CLSIDFromString) need: in braces. It takes the
// ID with or without them. hev's configuration has it without, and
// TunnelLUID once passed that on: "Invalid class string" (PC run, 03.12).
func AdapterGUID(s string) (string, error) {
	bare := s
	if strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}") {
		bare = s[1 : len(s)-1]
	}
	if len(bare) != 36 {
		return "", fmt.Errorf("%q is not an adapter's ID", s)
	}
	for i, r := range bare {
		dash := i == 8 || i == 13 || i == 18 || i == 23
		if dash != (r == '-') || !dash && !strings.ContainsRune("0123456789abcdefABCDEF", r) {
			return "", fmt.Errorf("%q is not an adapter's ID", s)
		}
	}
	return "{" + strings.ToLower(bare) + "}", nil
}

type fwpDisplayData struct{ name, description *uint16 }

// fwpSession is FWPM_SESSION0.
type fwpSession struct {
	key        guid
	display    fwpDisplayData
	flags      uint32
	wait       uint32
	processID  uint32
	sid        uintptr
	username   *uint16
	kernelMode int32
}

// fwpBlob is FWP_BYTE_BLOB.
type fwpBlob struct {
	size uint32
	data *byte
}

// fwpValue is FWP_VALUE0 and FWP_CONDITION_VALUE0. Up to 32 bits are in value
// itself, and for the rest it is a pointer.
type fwpValue struct {
	kind  uint32
	value uintptr
}

// fwpCondition is FWPM_FILTER_CONDITION0.
type fwpCondition struct {
	field guid
	match uint32
	value fwpValue
}

// fwpFilter is FWPM_FILTER0.
type fwpFilter struct {
	key             guid
	display         fwpDisplayData
	flags           uint32
	provider        *guid
	providerData    fwpBlob
	layer, sublayer guid
	weight          fwpValue
	numConds        uint32
	conds           *fwpCondition
	action          struct {
		kind    uint32
		callout guid
	}
	context   [2]uint64
	reserved  *guid
	id        uint64
	effective fwpValue
}

const (
	fwpUint8       = 1
	fwpUint16      = 2
	fwpUint32      = 3
	fwpUint64      = 4
	fwpByteArray16 = 11
	fwpByteBlob    = 12
	fwpSecurity    = 14 // FWP_SECURITY_DESCRIPTOR_TYPE, also a blob

	fwpMatchEqual     = 0
	fwpActionPermit   = 0x1002 // it also ends the search in the sublayer
	fwpSessionDynamic = 1
)

var (
	nativeFields = map[Field]guid{
		App:        {0xd78e1e87, 0x8644, 0x4ea5, [8]byte{0x94, 0x37, 0xd8, 0x09, 0xec, 0xef, 0xc9, 0x71}},
		User:       {0xaf043a0a, 0xb34d, 0x4f86, [8]byte{0x97, 0x9c, 0xc9, 0x03, 0x71, 0xaf, 0x6e, 0x66}},
		Interface:  {0x4cd62a49, 0x59c3, 0x4969, [8]byte{0xb7, 0xf3, 0xbd, 0xa5, 0xd3, 0x28, 0x90, 0xa4}},
		Protocol:   {0x3971ef2b, 0x623e, 0x4f9a, [8]byte{0x8c, 0xb1, 0x6e, 0x79, 0xb8, 0x06, 0xb9, 0xa7}},
		RemotePort: {0xc35a604d, 0xd22b, 0x4e1a, [8]byte{0x91, 0xb4, 0x68, 0xf6, 0x74, 0xee, 0x67, 0x4b}},
		RemoteAddr: {0xb235ae9a, 0x1d64, 0x49b8, [8]byte{0xa4, 0x4c, 0x5f, 0xf3, 0xd9, 0x09, 0x50, 0x45}},
	}
	nativeLayers = map[Layer]guid{
		ConnectV4: {0xc38d57d1, 0x05a7, 0x4c33, [8]byte{0x90, 0x4f, 0x7f, 0xbc, 0xee, 0xe6, 0x0e, 0x82}},
		ConnectV6: {0x4a72393b, 0x319f, 0x44bc, [8]byte{0x84, 0xc3, 0xba, 0x54, 0xdc, 0xb3, 0xb6, 0xb4}},
	}
)

// checkNative is called before anything of this goes to Windows.
func checkNative() error {
	if unsafe.Sizeof(uintptr(0)) != 8 || binary.NativeEndian.Uint16([]byte{1, 0}) != 1 {
		return errors.New("the lookup needs a 64-bit Windows")
	}
	return nil
}

// native returns f for FwpmFilterAdd0. p pins all that it points to: it is
// valid until p.Unpin. bytesOf returns what only Windows can make, of exactly
// the length that Windows has to read: the ID of the program of an App
// condition, and the security descriptor of a User condition.
func native(p *runtime.Pinner, f Filter, bytesOf func(Cond) ([]byte, error)) (*fwpFilter, error) {
	if err := checkNative(); err != nil {
		return nil, err
	}
	layer, ok := nativeLayers[f.Layer]
	if f.Life != OneLookup || !f.Permit || !ok || len(f.Conds) == 0 {
		return nil, fmt.Errorf("%q is not a filter of a lookup", f.Name)
	}
	key, err1 := parseGUID(f.ID)
	provider, err2 := parseGUID(ProviderID)
	sublayer, err3 := parseGUID(SublayerID)
	if err := errors.Join(err1, err2, err3); err != nil {
		return nil, err
	}
	conds := make([]fwpCondition, len(f.Conds))
	for i, c := range f.Conds {
		field, ok := nativeFields[c.Field]
		if !ok {
			return nil, fmt.Errorf("a lookup has no condition for the field %d", c.Field)
		}
		v, err := nativeValue(p, c, f.Layer.V6(), bytesOf)
		if err != nil {
			return nil, err
		}
		conds[i] = fwpCondition{field, fwpMatchEqual, v}
	}
	n := &fwpFilter{
		key: key, display: fwpDisplayData{name: nativeText(p, f.Name)}, provider: &provider,
		layer: layer, sublayer: sublayer,
		// As 64 bits it is the weight itself. As 8 bits it would only be
		// its upper part.
		weight:   fwpValue{fwpUint64, pinned(p, &f.Weight)},
		numConds: uint32(len(conds)), conds: &conds[0],
	}
	n.action.kind = fwpActionPermit
	p.Pin(&provider)
	p.Pin(&conds[0])
	p.Pin(n)
	return n, nil
}

func nativeValue(p *runtime.Pinner, c Cond, v6 bool, bytesOf func(Cond) ([]byte, error)) (v fwpValue, err error) {
	switch c.Field {
	case App, User:
		b, err := bytesOf(c)
		if err == nil && len(b) == 0 {
			err = errors.New("it is empty")
		}
		if err != nil {
			return v, fmt.Errorf("%s%s: %w", c.Path, c.SDDL, err)
		}
		p.Pin(&b[0])
		kind := uint32(fwpByteBlob)
		if c.Field == User {
			kind = fwpSecurity
		}
		return fwpValue{kind, pinned(p, &fwpBlob{uint32(len(b)), &b[0]})}, nil
	case Interface:
		luid := c.LUID
		return fwpValue{fwpUint64, pinned(p, &luid)}, nil
	case Protocol:
		if c.Num > 0xff {
			return v, fmt.Errorf("%d is not a protocol", c.Num)
		}
		return fwpValue{fwpUint8, uintptr(c.Num)}, nil
	case RemotePort:
		return fwpValue{fwpUint16, uintptr(c.Num)}, nil
	case RemoteAddr:
		ip := c.Net.Addr()
		if !c.Net.IsSingleIP() || ip.Is6() != v6 || ip.Is4In6() {
			return v, fmt.Errorf("%v is not one address for this layer", c.Net)
		}
		if ip.Is4() {
			b := ip.As4()
			return fwpValue{fwpUint32, uintptr(binary.BigEndian.Uint32(b[:]))}, nil // a number, not bytes of the network
		}
		b := ip.As16()
		return fwpValue{fwpByteArray16, pinned(p, &b)}, nil
	}
	return v, fmt.Errorf("a lookup has no condition for the field %d", c.Field)
}

func pinned[T any](p *runtime.Pinner, v *T) uintptr {
	p.Pin(v)
	return uintptr(unsafe.Pointer(v))
}

// nativeText returns s with a zero at its end.
func nativeText(p *runtime.Pinner, s string) *uint16 {
	u := append(utf16.Encode([]rune(s)), 0)
	p.Pin(&u[0])
	return &u[0]
}
