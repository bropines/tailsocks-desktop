//go:build darwin || linux

package doctor

import (
	"runtime"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"golang.org/x/sys/unix"
)

// noRoute are the errors that certainly mean that there is no way.
var noRoute = []error{unix.ENETUNREACH, unix.EHOSTUNREACH}

var dnsFrom = map[string]string{
	"darwin": protocol.DNSFromMacFile, "linux": protocol.DNSFromFile,
}[runtime.GOOS]

// systemDNS cannot find more on macOS: the servers for single names and those
// of VPNs are only in a framework, which needs cgo.
func systemDNS() ([]protocol.SystemDNS, error) { return dnsFromFiles(resolvConf, resolvedConf) }
