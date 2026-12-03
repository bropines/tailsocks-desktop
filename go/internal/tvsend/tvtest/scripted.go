package tvtest

import (
	"crypto/ecdh"
	"crypto/hpke"
	"io"
	"net"
	"net/netip"
	"strconv"
	"sync/atomic"
	"testing"
)

// What a TV can say, see setup_wire.go.
const (
	Held        = setupSaysHeld
	Taken       = setupSaysTaken
	Unsupported = setupSaysUnsupported
	Closed      = setupSaysClosed
	Confirmed   = setupSaysConfirmed
	Rejected    = setupSaysRejected
	Expired     = setupSaysExpired
	Cancelled   = setupSaysCancelled
)

// Scripted is a TV that opens the request and then says what a test wants. Its
// Code is for 127.0.0.1 and, if wanted, a relay.
type Scripted struct {
	Code   string
	Opened atomic.Int32 // requests that were really for it
	Conns  atomic.Int32
	Bytes  atomic.Int64 // all that came, whether it was a request or not

	t    testing.TB
	priv hpke.PrivateKey
	raw  []byte
	ln   net.Listener
	say  func(c net.Conn, reply func(kind byte) []byte)
}

// NewScripted calls say for each request, and closes the connection after it.
func NewScripted(t testing.TB, region uint16, say func(c net.Conn, reply func(kind byte) []byte)) *Scripted {
	t.Helper()
	setupLoopbackOK.Store(true)
	s := &Scripted{t: t, say: say}
	// The port follows from the key, so one that is in use needs another key.
	for range 50 {
		priv, err := hpke.DHKEM(ecdh.X25519()).GenerateKey()
		if err != nil {
			t.Fatal(err)
		}
		pub := priv.PublicKey().Bytes()
		ln, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(int(setupPortOf(pub)))))
		if err != nil {
			continue
		}
		s.priv, s.ln = priv, ln
		s.Code, s.raw = encodeSetupCode(pub, make([]byte, setupSecretLen), region, []netip.Addr{netip.MustParseAddr("127.0.0.1")})
		t.Cleanup(s.Close)
		go func() {
			for {
				c, err := ln.Accept()
				if err != nil {
					return
				}
				go s.Serve(c)
			}
		}()
		return s
	}
	t.Fatal("no port is free")
	return nil
}

// Close ends the listener. Connections stay.
func (s *Scripted) Close() { s.ln.Close() }

type counted struct {
	net.Conn
	n *atomic.Int64
}

func (c counted) Read(b []byte) (int, error) {
	n, err := c.Conn.Read(b)
	c.n.Add(int64(n))
	return n, err
}

// Serve is also for a connection that came another way.
func (s *Scripted) Serve(conn net.Conn) {
	defer conn.Close()
	s.Conns.Add(1)
	c := counted{conn, &s.Bytes}
	header, sealed, _, err := readSetupRequest(c)
	if err != nil {
		return
	}
	plain, x, err := openSetupRequest(s.priv, setupInfo(2, s.raw), header, sealed)
	if err != nil {
		return
	}
	if _, err := parseSetupBundle(plain); err != nil {
		s.t.Errorf("a bundle that a TV cannot use: %v", err)
	}
	s.Opened.Add(1)
	s.say(conn, x.reply)
}

// Says answers with these one after the other.
func Says(kinds ...byte) func(net.Conn, func(byte) []byte) {
	return func(c net.Conn, reply func(byte) []byte) {
		for _, kind := range kinds {
			c.Write(reply(kind))
		}
	}
}

// Silent answers nothing until the other side ends the connection.
func Silent(c net.Conn, _ func(byte) []byte) { io.Copy(io.Discard, c) }
