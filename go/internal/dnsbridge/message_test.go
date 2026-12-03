package dnsbridge

import (
	"bytes"
	"testing"
)

func TestServFail(t *testing.T) {
	q := query(0xABCD, "host.ts.net", 1232)
	got := servFail(q)
	if got == nil || got[0] != 0xAB || got[1] != 0xCD || rcode(got) != rcodeServFail {
		t.Fatalf("%x", got)
	}
	if end := questionEnd(q); !bytes.Equal(got[headerLen:], q[headerLen:end]) {
		t.Errorf("the question is not kept: %x", got)
	}
	if got[2]&0x80 == 0 || got[3]&0x80 == 0 || got[2]&1 == 0 {
		t.Errorf("QR, RA and RD: %x", got[2:4])
	}
	for _, junk := range [][]byte{nil, []byte("hi"), q[:headerLen+3], reply(q, 1)} {
		if servFail(junk) != nil {
			t.Errorf("%x is answered, but is no query", junk)
		}
	}
}

func TestUDPSize(t *testing.T) {
	for edns, want := range map[int]int{0: 512, 100: 512, 512: 512, 1232: 1232, 4096: 4096, 65535: 4096} {
		if got := udpSize(query(1, "a.b.c", edns)); got != want {
			t.Errorf("EDNS %d: %d, want %d", edns, got, want)
		}
	}
	if udpSize([]byte{1, 2, 3}) != 512 {
		t.Error("junk")
	}
	if got := udpSize(query(1, "a.b.c", 1232)[:30]); got != 512 {
		t.Errorf("a cut query: %d", got)
	}
}

func TestFitUDPNeverGrows(t *testing.T) {
	q := query(1, "a.b.c", 0)
	small := reply(q, 2)
	if !bytes.Equal(fitUDP(small, q), small) {
		t.Error("a small answer is changed")
	}
	if got := fitUDP(reply(q, 50), q); !truncated(got) || len(got) >= 512 {
		t.Errorf("%x", got)
	}
	junk := bytes.Repeat([]byte{0x80}, 600)
	junk[5] = 1 // one question, which is no name
	if got := fitUDP(junk, q); rcode(got) != rcodeServFail {
		t.Errorf("an answer that cannot be read: %x", got)
	}
}
