package dnsbridge

import "encoding/binary"

// Just enough of RFC 1035 to answer for a resolver that is not there, and to
// cut an answer that does not fit into a UDP packet. Nothing is cached or
// rewritten: every real answer comes from the account's own resolver.

const (
	headerLen = 12
	// classicUDP is the size every client can take without EDNS0.
	classicUDP = 512
	// maxUDP is the most that is ever sent in one packet, whatever the client
	// says it can take: the path to it may not carry more.
	maxUDP = 4096

	flagQR = 0x8000
	flagTC = 0x0200
	flagRD = 0x0100
	flagRA = 0x0080

	rcodeServFail = 2
	typeOPT       = 41
)

// skipName returns the offset after the name that starts at off, or -1. A
// compression pointer ends a name.
func skipName(msg []byte, off int) int {
	for hops := 0; off < len(msg) && hops < 128; hops++ {
		n := int(msg[off])
		switch {
		case n == 0:
			return off + 1
		case n&0xC0 == 0xC0:
			if off+2 > len(msg) {
				return -1
			}
			return off + 2
		case n&0xC0 != 0:
			return -1
		}
		off += 1 + n
	}
	return -1
}

// questionEnd returns the offset after the question section, or -1.
func questionEnd(msg []byte) int {
	if len(msg) < headerLen {
		return -1
	}
	off := headerLen
	for range binary.BigEndian.Uint16(msg[4:]) {
		if off = skipName(msg, off); off < 0 || off+4 > len(msg) {
			return -1
		}
		off += 4
	}
	return off
}

// servFail makes the answer "SERVFAIL" to a query, with its question. It
// returns nil if the query is not one that anybody could answer.
func servFail(query []byte) []byte {
	end := questionEnd(query)
	if end < 0 || binary.BigEndian.Uint16(query[2:])&flagQR != 0 {
		return nil
	}
	out := make([]byte, end)
	copy(out, query[:end])
	flags := binary.BigEndian.Uint16(query[2:])
	// Keep the opcode and RD, which the client may check, and set the rest.
	flags = flags&(0x7800|flagRD) | flagQR | flagRA | rcodeServFail
	binary.BigEndian.PutUint16(out[2:], flags)
	binary.BigEndian.PutUint16(out[6:], 0)  // answers
	binary.BigEndian.PutUint16(out[8:], 0)  // authorities
	binary.BigEndian.PutUint16(out[10:], 0) // additionals
	return out
}

// udpSize is how much of an answer the client takes in one packet: 512 bytes,
// or what its OPT record says (RFC 6891), but never less than 512 and never
// more than maxUDP.
func udpSize(query []byte) int {
	off := questionEnd(query)
	if off < 0 {
		return classicUDP
	}
	records := int(binary.BigEndian.Uint16(query[6:])) + int(binary.BigEndian.Uint16(query[8:]))
	for range records {
		if off = skipName(query, off); off < 0 || off+10 > len(query) {
			return classicUDP
		}
		rdlen := int(binary.BigEndian.Uint16(query[off+8:]))
		off += 10 + rdlen
		if off > len(query) {
			return classicUDP
		}
	}
	for range binary.BigEndian.Uint16(query[10:]) {
		if off = skipName(query, off); off < 0 || off+10 > len(query) {
			return classicUDP
		}
		if binary.BigEndian.Uint16(query[off:]) == typeOPT {
			return min(max(int(binary.BigEndian.Uint16(query[off+2:])), classicUDP), maxUDP)
		}
		off += 10 + int(binary.BigEndian.Uint16(query[off+8:]))
		if off > len(query) {
			return classicUDP
		}
	}
	return classicUDP
}

// fitUDP returns the answer as it can go into one packet. One that is too
// long becomes its header and question with TC set, so that the client asks
// again over TCP.
func fitUDP(answer, query []byte) []byte {
	if len(answer) <= udpSize(query) {
		return answer
	}
	end := questionEnd(answer)
	if end < 0 {
		return servFail(query)
	}
	out := make([]byte, end)
	copy(out, answer[:end])
	binary.BigEndian.PutUint16(out[2:], binary.BigEndian.Uint16(out[2:])|flagTC)
	binary.BigEndian.PutUint16(out[6:], 0)
	binary.BigEndian.PutUint16(out[8:], 0)
	binary.BigEndian.PutUint16(out[10:], 0)
	return out
}
