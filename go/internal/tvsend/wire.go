// Package tvsend sends a login key to TailSocks on a TV that shows a code for
// that. It is the sender of Android's appctr/setup_send.go, with its part of
// setup_wire.go and setup_net.go, at the commit
// c2224f4be8167e51864d451da36895bbd815b58b: the codes, the bundle, its sealing,
// the addresses, the order of the ways and the times are the same. What this
// protects from, and what not, is in docs/TV-SIGNIN.md.
//
// No error, status or log of it has a key, a code or a control server. Only
// the status has the check digits, which the user has to compare.
package tvsend

import (
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/hpke"
	"crypto/sha256"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"unicode"
	"unicode/utf8"

	"tailscale.com/util/testenv"
)

const (
	prefix   = "TSP2:"
	prefixV1 = "TSP1:"

	keyLen    = 32
	secretLen = 16
	// fixedLen is a code without its addresses: the key, the secret, and two
	// bytes more. In a TSP2 code they are the region of the relay, and in a
	// TSP1 code the port.
	fixedLen = keyLen + secretLen + 2
	maxAddrs = 3

	minPort   = 1024
	portBase  = 49152 // of a TSP2 code: the dynamic ports
	portCount = 16384
)

// Why a text is no code that can be used.
var (
	ErrNotCode   = errors.New("this is not the code of a TV")
	ErrVersion   = errors.New("the code is from a newer version of TailSocks")
	ErrMalformed = errors.New("the code of the TV is damaged")
)

var loopback atomic.Bool

// AllowLoopback is only for tests, whose TV is on this computer. Elsewhere it
// panics.
func AllowLoopback(on bool) {
	testenv.AssertInTest()
	loopback.Store(on)
}

// Code is what a TV shows. It has a secret, so never write it anywhere.
type Code struct {
	version int
	raw     []byte // all of it, which the keys of the sealing depend on
	addrs   []netip.Addr
	port    uint16
	relay   uint16
}

// digits[n] is how many base-36 digits a code with n addresses has.
var digits = func() (d [maxAddrs + 1]int) {
	for n := range d {
		top := new(big.Int).Lsh(big.NewInt(1), uint(8*(fixedLen+4*n)))
		d[n] = len(top.Sub(top, big.NewInt(1)).Text(36))
	}
	return d
}()

// portOf is the port of a TV with a TSP2 code, which follows from its key.
func portOf(pub []byte) uint16 {
	sum := sha256.Sum256(append([]byte("tsp2 port\x00"), pub...))
	return portBase + binary.BigEndian.Uint16(sum[:])%portCount
}

// lanAddr is an IPv4 address of a home or an office: private or link-local.
// So it is none of a tailnet, of the internet or of this computer.
func lanAddr(a netip.Addr) bool {
	if !a.Is4() {
		return false
	}
	if a.IsLoopback() {
		return loopback.Load()
	}
	return a.IsPrivate() || a.IsLinkLocalUnicast()
}

// Parse refuses everything that a TV does not show.
func Parse(text string) (*Code, error) {
	if len(text) > 4*len(prefix)+4*digits[maxAddrs] {
		return nil, ErrNotCode
	}
	text = strings.TrimSpace(text)
	// Before the case changes: with Unicode, other letters would become these.
	if strings.ContainsFunc(text, func(r rune) bool { return r >= utf8.RuneSelf }) {
		return nil, ErrNotCode
	}
	text = strings.ToUpper(text)
	version := 2
	body, ok := strings.CutPrefix(text, prefix)
	if !ok {
		version = 1
		if body, ok = strings.CutPrefix(text, prefixV1); !ok {
			if otherVersion(text) {
				return nil, ErrVersion
			}
			return nil, ErrNotCode
		}
	}
	n := slices.Index(digits[:], len(body))
	if n < 0 || n == 0 && version == 1 {
		return nil, ErrMalformed
	}
	// SetString would also take a sign.
	if strings.ContainsFunc(body, func(r rune) bool { return (r < '0' || r > '9') && (r < 'A' || r > 'Z') }) {
		return nil, ErrMalformed
	}
	size := fixedLen + 4*n
	v, ok := new(big.Int).SetString(body, 36)
	if !ok || v.BitLen() > 8*size {
		return nil, ErrMalformed
	}
	c := &Code{version: version, raw: v.FillBytes(make([]byte, size))}
	two := binary.BigEndian.Uint16(c.raw[keyLen+secretLen:])
	switch {
	case version == 1:
		if c.port = two; c.port < minPort {
			return nil, ErrMalformed
		}
	case n == 0 && two == 0:
		return nil, ErrMalformed
	default:
		c.relay = two
		if n > 0 {
			c.port = portOf(c.key())
		}
	}
	for at := fixedLen; at < size; at += 4 {
		a := netip.AddrFrom4([4]byte(c.raw[at : at+4]))
		if !lanAddr(a) || slices.Contains(c.addrs, a) {
			return nil, ErrMalformed
		}
		c.addrs = append(c.addrs, a)
	}
	return c, nil
}

// otherVersion: "TSP", one to three digits, and a colon.
func otherVersion(text string) bool {
	rest, ok := strings.CutPrefix(text, "TSP")
	if !ok {
		return false
	}
	number, _, ok := strings.Cut(rest, ":")
	return ok && number != "" && len(number) <= 3 && strings.Trim(number, "0123456789") == ""
}

func (c *Code) key() []byte    { return c.raw[:keyLen] }
func (c *Code) secret() []byte { return c.raw[keyLen : keyLen+secretLen] }

// ID is the name of the session, which the TV shows too. It is no secret.
func (c *Code) ID() string {
	sum := sha256.Sum256(append([]byte("tsp1 id\x00"), c.key()...))
	return base32.StdEncoding.EncodeToString(sum[:5])[:5]
}

// Addresses are those of the TV in its local network. There may be none.
func (c *Code) Addresses() (out []string) {
	for _, a := range c.addrs {
		out = append(out, netip.AddrPortFrom(a, c.port).String())
	}
	return out
}

// Relay is the number of the relay, or 0 for none.
func (c *Code) Relay() uint16 { return c.relay }

// RelayKeys are those of the tunnel to the TV, as texts of package key. Both
// ends derive them from the code. Nothing of the sealing rests on them.
type RelayKeys struct {
	Node string // the private key of the TV's end
	PSK  string
}

func (c *Code) RelayKeys() (k RelayKeys, err error) {
	seed, err := hkdf.Key(sha256.New, c.secret(), c.key(), "TailSocks setup v2 relay", 64)
	if err != nil {
		return k, err
	}
	defer clear(seed)
	seed[0] &= 248 // as every Curve25519 key is stored
	seed[31] = seed[31]&127 | 64
	return RelayKeys{"privkey:" + hex.EncodeToString(seed[:32]), "psk:" + hex.EncodeToString(seed[32:])}, nil
}

const (
	bundleVersion = 1
	// padBlock hides how long the parts of a bundle are.
	padBlock     = 256
	maxKey       = 512
	maxServer    = 255
	maxNameRunes = 32
	maxNameBytes = 96
)

// Bundle is what is sent. It has no fields of its own to print.
type Bundle struct {
	Key    []byte
	Server string // "" keeps the one of the TV
	Name   string // of this computer, for the screen of the TV
}

// Why a bundle is not sent.
var (
	ErrKey    = errors.New("the key must have 1 to 512 characters: only Latin letters, digits and signs, and no spaces")
	ErrAPI    = errors.New("this is an access token for the API. The TV needs an auth key")
	ErrServer = errors.New("the control server must be an address such as https://example.com, without a password, a question mark or a #")
)

// Check says why the bundle cannot be sent.
func (b Bundle) Check() error {
	switch {
	case !keyOK(b.Key):
		return ErrKey
	case strings.HasPrefix(string(b.Key), "tskey-api-"): // KeyField in Android's core/KeySetup.kt
		return ErrAPI
	}
	return CheckServer(b.Server)
}

// CheckServer allows none.
func CheckServer(s string) error {
	if !serverOK(s) {
		return ErrServer
	}
	return nil
}

func printable(s []byte) bool {
	return !slices.ContainsFunc(s, func(c byte) bool { return c < 0x21 || c > 0x7e })
}

func keyOK(key []byte) bool { return len(key) > 0 && len(key) <= maxKey && printable(key) }

// serverOK: only ASCII, so that no letter looks like another one.
func serverOK(s string) bool {
	if s == "" {
		return true
	}
	if len(s) > maxServer || !printable([]byte(s)) {
		return false
	}
	u, err := url.Parse(s)
	if err != nil {
		return false
	}
	return (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" &&
		u.User == nil && u.Opaque == "" && u.RawQuery == "" && !u.ForceQuery && u.Fragment == ""
}

// CleanName makes a name that fits on one line of the TV.
func CleanName(name string) string {
	var sb strings.Builder
	runes := 0
	for _, r := range strings.TrimSpace(name) {
		if r == utf8.RuneError || !unicode.IsPrint(r) {
			continue
		}
		if runes == maxNameRunes || sb.Len()+utf8.RuneLen(r) > maxNameBytes {
			break
		}
		sb.WriteRune(r)
		runes++
	}
	return strings.TrimSpace(sb.String())
}

// encode lays a bundle out:
//
//	version (1) | key length (2) | key | server length (1) | server |
//	name length (1) | name | zeros up to a multiple of padBlock
func (b Bundle) encode() ([]byte, error) {
	if err := b.Check(); err != nil {
		return nil, err
	}
	name := CleanName(b.Name)
	n := 1 + 2 + len(b.Key) + 1 + len(b.Server) + 1 + len(name)
	out := make([]byte, 0, (n+padBlock-1)/padBlock*padBlock)
	out = append(out, bundleVersion)
	out = binary.BigEndian.AppendUint16(out, uint16(len(b.Key)))
	out = append(out, b.Key...)
	out = append(out, byte(len(b.Server)))
	out = append(out, b.Server...)
	out = append(out, byte(len(name)))
	out = append(out, name...)
	return out[:cap(out)], nil
}

const (
	magic        = "TSP1" // the version of the request, which has not changed
	headerLen    = len(magic) + keyLen + 2
	sealOverhead = 16 // of ChaCha20-Poly1305
	tagLen       = 16
	replyLen     = 1 + tagLen
)

// What a TV says. The first four are answers to the request, and the others
// are its end. Each only counts at its own place.
const (
	saysHeld        byte = 0x01
	saysTaken       byte = 0x02
	saysUnsupported byte = 0x03
	saysClosed      byte = 0x04
	saysConfirmed   byte = 0x11
	saysRejected    byte = 0x12
	saysExpired     byte = 0x13
	saysCancelled   byte = 0x14
)

// exchange checks the answers to one request.
type exchange struct {
	replyKey []byte
	digest   [sha256.Size]byte // of the request
	digits   string            // to compare with those of the TV
}

// seal makes the request. Its error means that no TV has such a key.
func (c *Code) seal(plain []byte) ([]byte, *exchange, error) {
	pk, err := hpke.DHKEM(ecdh.X25519()).NewPublicKey(c.key())
	if err != nil {
		return nil, nil, err
	}
	info := append(fmt.Appendf(nil, "TailSocks setup v%d\x00", c.version), c.raw...)
	enc, sender, err := hpke.NewSender(pk, hpke.HKDFSHA256(), hpke.ChaCha20Poly1305(), info)
	if err != nil {
		return nil, nil, err
	}
	request := append([]byte(magic), enc...)
	request = binary.BigEndian.AppendUint16(request, uint16(len(plain)+sealOverhead))
	if len(request) != headerLen {
		return nil, nil, errors.New("the key has another length")
	}
	sealed, err := sender.Seal(request, plain)
	if err != nil {
		return nil, nil, err
	}
	request = append(request, sealed...)

	x := &exchange{digest: sha256.Sum256(request)}
	if x.replyKey, err = sender.Export("tsp1 reply", sha256.Size); err != nil {
		return nil, nil, err
	}
	digitsKey, err := sender.Export("tsp1 check code", sha256.Size)
	if err != nil {
		return nil, nil, err
	}
	mac := hmac.New(sha256.New, digitsKey)
	mac.Write(x.digest[:])
	x.digits = fmt.Sprintf("%06d", binary.BigEndian.Uint64(mac.Sum(nil))%1_000_000)
	return request, x, nil
}

// check returns what the TV says, if it is the TV and may say that now.
func (x *exchange) check(reply []byte, allowed ...byte) (byte, bool) {
	if len(reply) != replyLen {
		return 0, false
	}
	mac := hmac.New(sha256.New, x.replyKey)
	mac.Write(reply[:1])
	mac.Write(x.digest[:])
	if !hmac.Equal(reply[1:], mac.Sum(nil)[:tagLen]) {
		return 0, false
	}
	return reply[0], slices.Contains(allowed, reply[0])
}
