package doctor

import (
	"net"
	"net/netip"
	"unsafe"

	"golang.org/x/sys/windows"
)

func osRoutes() (out []osRoute, err error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	names := map[uint32]string{}
	for _, i := range ifaces {
		names[uint32(i.Index)] = i.Name
	}
	var table *windows.MibIpForwardTable2
	if err := windows.GetIpForwardTable2(windows.AF_UNSPEC, &table); err != nil {
		return nil, err
	}
	defer windows.FreeMibTable(unsafe.Pointer(table))
	for _, r := range table.Rows() {
		var ip netip.Addr
		switch to := &r.DestinationPrefix.Prefix; to.Family {
		case windows.AF_INET:
			ip = netip.AddrFrom4((*windows.RawSockaddrInet4)(unsafe.Pointer(to)).Addr)
		case windows.AF_INET6:
			ip = netip.AddrFrom16((*windows.RawSockaddrInet6)(unsafe.Pointer(to)).Addr)
		}
		p := netip.PrefixFrom(ip, int(r.DestinationPrefix.PrefixLength))
		if name := names[r.InterfaceIndex]; name != "" && p.IsValid() {
			out = append(out, osRoute{name, p})
		}
	}
	return out, nil
}
