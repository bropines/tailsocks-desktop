package server

import (
	"net"
	"strconv"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/cat"
)

// tailcatCommand is what reaches the same server from another computer, one
// command in each line. It follows TailcatConnections.command of Android's
// core/TailcatConnections.kt (a9dae8cc), and its editor reads it back, like
// our own. The proxy's user name and password belong to this computer.
// TailSocks never runs it.
func tailcatCommand(t account.Tailcat, address string) string {
	specs := strings.ReplaceAll(t.Forwards, ",", " ")
	if t.Kind == cat.Server {
		specs = strings.ReplaceAll(t.Ports, ",", " ")
	}
	var lines []string
	if all := strings.Fields(specs); len(all) > 0 {
		lines = append(lines, "tailcat forward "+address+" "+strings.Join(all, " "))
	}
	if t.Socks != 0 {
		lines = append(lines, "tailcat socks --listen="+net.JoinHostPort("127.0.0.1", strconv.Itoa(t.Socks))+" "+address)
	}
	return strings.Join(lines, "\n")
}
