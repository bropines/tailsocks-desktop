package doctor

import (
	"encoding/hex"
	"errors"
	"net/netip"
	"slices"
	"strconv"
	"strings"
)

// tailscale.com/portlist is not used. macOS 27 shows the system's list of TCP
// connections only to its own programs. Others get an empty one without an
// error, and so does netstat if they start it. portlist passes that on, and a
// busy port would look free. It also does not tell the addresses.
//
// To try whether a port is free by listening on it is no way out: it could
// take the port away from a tailscaled that is just starting.

// listener is a TCP port that somebody listens on. pid is 0 and process is ""
// if they are not known, for example for a process of another user.
type listener struct {
	addr    netip.Addr // the zero one is any
	port    int
	pid     int
	process string
}

// blocks says whether the listener may be in the way of 127.0.0.1.
func (l listener) blocks() bool {
	a := l.addr.Unmap()
	return !a.IsValid() || a.IsUnspecified() || a == netip.AddrFrom4([4]byte{127, 0, 0, 1})
}

// parseNetstat reads the output of "netstat -na -p tcp" on macOS:
//
//	tcp4       0      0  127.0.0.1.1055         *.*                    LISTEN
//
// Nothing and lines of another form are an error: a port must not look free by
// mistake.
func parseNetstat(out string) (all []listener, err error) {
	header := false
	for line := range strings.Lines(out) {
		f := strings.Fields(line)
		switch {
		case len(f) == 0 || f[0] == "Active":
			continue
		case f[0] == "Proto":
			header = true
			continue
		case !strings.HasPrefix(f[0], "tcp") || len(f) < 5:
			return nil, errors.New("netstat has an unexpected output")
		case len(f) < 6 || f[5] != "LISTEN":
			continue
		}
		dot := strings.LastIndexByte(f[3], '.')
		port, err := strconv.Atoi(f[3][dot+1:])
		if err != nil || dot < 0 {
			return nil, errors.New("netstat has an unexpected address")
		}
		l := listener{port: port}
		if host := f[3][:dot]; host != "*" {
			// Long IPv6 addresses are cut off. Then it counts as any.
			l.addr, _ = netip.ParseAddr(host)
		}
		all = append(all, l)
	}
	if !header {
		return nil, errors.New("netstat has no output that is known")
	}
	return all, nil
}

// parseLsof reads the output of "lsof -F pcn", where a letter begins each
// line.
func parseLsof(out string) (all []listener) {
	var p process
	for line := range strings.Lines(out) {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		switch value := line[1:]; line[0] {
		case 'p':
			pid, _ := strconv.Atoi(value)
			p = process{pid: pid}
		case 'c':
			p.name = value
		case 'n':
			colon := strings.LastIndexByte(value, ':')
			port, err := strconv.Atoi(value[colon+1:])
			if err != nil || colon < 0 || p.pid == 0 {
				continue
			}
			l := listener{port: port, pid: p.pid, process: p.name}
			l.addr, _ = netip.ParseAddr(strings.Trim(value[:colon], "[]")) // "*" is any
			if !slices.Contains(all, l) {
				all = append(all, l)
			}
		}
	}
	return all
}

// parseProcNet reads Linux's /proc/net/tcp or tcp6 and returns the listeners
// and the inode of each one's socket.
//
//	sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
//	 0: 0100007F:041F 00000000:0000 0A 00000000:00000000 00:00000000 00000000  1000        0 12345 1
func parseProcNet(text string) (all []listener, inodes []string, err error) {
	header, rows, _ := strings.Cut(text, "\n")
	if !strings.Contains(header, "local_address") {
		return nil, nil, errors.New("the system's list of ports has an unexpected form")
	}
	for line := range strings.Lines(rows) {
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		if len(f) < 10 {
			return nil, nil, errors.New("the system's list of ports has an unexpected line")
		}
		if f[3] != "0A" { // TCP_LISTEN
			continue
		}
		host, portText, _ := strings.Cut(f[1], ":")
		port, err := strconv.ParseUint(portText, 16, 16)
		b, hexErr := hex.DecodeString(host)
		if err := errors.Join(err, hexErr); err != nil || len(b)%4 != 0 {
			return nil, nil, errors.New("the system's list of ports has an unexpected address")
		}
		// Groups of four bytes, in the order of a little-endian processor. All
		// that we build for are such ones.
		for n := 0; n < len(b); n += 4 {
			slices.Reverse(b[n : n+4])
		}
		addr, ok := netip.AddrFromSlice(b)
		if !ok {
			return nil, nil, errors.New("the system's list of ports has an unexpected address")
		}
		all = append(all, listener{addr: addr, port: int(port)})
		inodes = append(inodes, f[9])
	}
	return all, inodes, nil
}
