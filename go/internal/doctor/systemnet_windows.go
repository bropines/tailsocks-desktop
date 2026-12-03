package doctor

import (
	"errors"
	"net/netip"
	"runtime"
	"unsafe"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"golang.org/x/sys/windows"
)

// noRoute are the errors that certainly mean that there is no way.
var noRoute = []error{windows.WSAENETUNREACH, windows.WSAEHOSTUNREACH}

const dnsFrom = protocol.DNSFromAdapters

// siteLocal has the servers fec0:0:0:ffff::1 to ::3, which Windows names for
// adapters without any.
var siteLocal = netip.MustParsePrefix("fec0::/10")

func systemDNS() (all []protocol.SystemDNS, err error) {
	const flags = windows.GAA_FLAG_SKIP_UNICAST | windows.GAA_FLAG_SKIP_ANYCAST | windows.GAA_FLAG_SKIP_MULTICAST
	size := uint32(16 << 10) // as Windows advises
	var buf []byte
	for range 5 { // adapters may be added meanwhile
		buf = make([]byte, size)
		first := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0]))
		err = windows.GetAdaptersAddresses(windows.AF_UNSPEC, flags, 0, first, &size)
		if err == nil {
			for a := first; a != nil; a = a.Next {
				if a.OperStatus == windows.IfOperStatusUp && a.IfType != windows.IF_TYPE_SOFTWARE_LOOPBACK {
					all = append(all, adapterDNS(a))
				}
			}
			runtime.KeepAlive(buf)
			return all, nil
		}
		if errors.Is(err, windows.ERROR_NO_DATA) { // there are no adapters
			return nil, nil
		}
		if !errors.Is(err, windows.ERROR_BUFFER_OVERFLOW) {
			break
		}
	}
	return nil, err
}

func adapterDNS(a *windows.IpAdapterAddresses) protocol.SystemDNS {
	d := protocol.SystemDNS{Source: windows.UTF16PtrToString(a.FriendlyName), Servers: []string{}}
	for s := a.FirstDnsServerAddress; s != nil; s = s.Next {
		if addr, ok := netip.AddrFromSlice(s.Address.IP()); ok && !siteLocal.Contains(addr.Unmap()) {
			d.Servers = append(d.Servers, addr.Unmap().String())
		}
	}
	return d
}
