package tunwin

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"

	"github.com/bropines/tailsocks-desktop/go/internal/netask"
	"golang.org/x/sys/windows"
)

// NOT CHECKED: nothing in this file has run on Windows.

var _ LookupHost = Windows{}

// Networks reads each adapter's own settings, so what TUN set on its adapter
// is never taken for another's.
func (Windows) Networks(tunnel uint64) (links []netask.Link, dns map[int][]netip.Addr, routes []netask.Route, err error) {
	dns = map[int][]netip.Addr{}
	metrics := map[uint64][2]uint64{} // by adapter, for IPv4 and IPv6
	var buf []uint64                  // aligned for the entries
	size := uint32(64 << 10)
	for range 4 {
		buf = make([]uint64, size/8+1)
		err = windows.GetAdaptersAddresses(windows.AF_UNSPEC, 0, 0, (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0])), &size)
		if !errors.Is(err, windows.ERROR_BUFFER_OVERFLOW) {
			break
		}
	}
	if err != nil {
		return nil, nil, nil, fmt.Errorf("the network adapters: %w", err)
	}
	for a := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0])); a != nil; a = a.Next {
		l := netask.Link{Name: windows.UTF16PtrToString(a.FriendlyName), Index: int(a.IfIndex), LUID: a.Luid,
			Tunnel: tunnel != 0 && a.Luid == tunnel}
		if l.Index == 0 {
			l.Index = int(a.Ipv6IfIndex)
		}
		l.Real = a.OperStatus == windows.IfOperStatusUp && isCard(a)
		for u := a.FirstUnicastAddress; u != nil; u = u.Next {
			if ip, ok := address(u.Address.IP()); ok {
				l.Addrs = append(l.Addrs, ip)
			}
		}
		for d := a.FirstDnsServerAddress; d != nil; d = d.Next {
			if ip, ok := address(d.Address.IP()); ok {
				dns[l.Index] = append(dns[l.Index], ip)
			}
		}
		metrics[a.Luid] = [2]uint64{uint64(a.Ipv4Metric), uint64(a.Ipv6Metric)}
		links = append(links, l)
	}
	runtime.KeepAlive(buf) // the entries point into it

	var table *windows.MibIpForwardTable2
	if err := windows.GetIpForwardTable2(windows.AF_UNSPEC, &table); err != nil {
		return nil, nil, nil, fmt.Errorf("the routes: %w", err)
	}
	defer windows.FreeMibTable(unsafe.Pointer(table))
	index := map[uint64]int{}
	for _, l := range links {
		index[l.LUID] = l.Index
	}
	for _, row := range table.Rows() {
		var to netip.Addr
		v := 0
		switch p := &row.DestinationPrefix.Prefix; p.Family {
		case windows.AF_INET:
			to = netip.AddrFrom4((*windows.RawSockaddrInet4)(unsafe.Pointer(p)).Addr)
		case windows.AF_INET6:
			to, v = netip.AddrFrom16((*windows.RawSockaddrInet6)(unsafe.Pointer(p)).Addr), 1
		default:
			continue
		}
		dst, err := to.Prefix(int(row.DestinationPrefix.PrefixLength))
		if err != nil {
			return nil, nil, nil, fmt.Errorf("a route: %w", err)
		}
		// An adapter that is not in the list has no number, and its default
		// route is not certain to be that of a card.
		routes = append(routes, netask.Route{Dst: dst, Index: index[row.InterfaceLuid],
			Metric: uint64(row.Metric) + metrics[row.InterfaceLuid][v]})
	}
	return links, dns, routes, nil
}

func address(ip net.IP) (netip.Addr, bool) {
	a, ok := netip.AddrFromSlice(ip)
	return a.Unmap(), ok
}

// isCard reports whether Windows says that this is hardware with a connector,
// and it is Ethernet or Wi-Fi. A VPN's adapter, Hyper-V's vEthernet and a
// mobile modem are not.
func isCard(a *windows.IpAdapterAddresses) bool {
	const hardware, connector = 1 << 0, 1 << 2 // InterfaceAndOperStatusFlags
	if a.IfType != windows.IF_TYPE_ETHERNET_CSMACD && a.IfType != windows.IF_TYPE_IEEE80211 {
		return false
	}
	row := windows.MibIfRow2{InterfaceLuid: a.Luid}
	if err := windows.GetIfEntry2Ex(windows.MibIfEntryNormalWithoutStatistics, &row); err != nil {
		return false
	}
	return row.InterfaceAndOperStatusFlags&(hardware|connector) == hardware|connector
}

var procLogonUser = windows.NewLazySystemDLL("advapi32.dll").NewProc("LogonUserW")

// localService returns a token of LocalService. Only a service that runs as
// the system gets one, without a password (LogonUser's documentation).
func localService() (windows.Token, error) {
	const logon32LogonService, logon32ProviderDefault = 5, 0
	if err := procLogonUser.Find(); err != nil {
		return 0, err
	}
	user, err := windows.UTF16PtrFromString("LocalService")
	if err != nil {
		return 0, err
	}
	domain, err := windows.UTF16PtrFromString("NT AUTHORITY")
	if err != nil {
		return 0, err
	}
	var token windows.Token
	ok, _, err := procLogonUser.Call(uintptr(unsafe.Pointer(user)), uintptr(unsafe.Pointer(domain)), 0,
		logon32LogonService, logon32ProviderDefault, uintptr(unsafe.Pointer(&token)))
	if ok == 0 {
		return 0, fmt.Errorf("the rights of LocalService: %w", err)
	}
	return token, nil
}

// RunLookup starts the program without a console, as Launch does: LocalService
// may not use the console of the service. Go adds only SystemRoot to the
// empty environment, which Windows' sockets need.
func (Windows) RunLookup(ctx context.Context, path string, question []byte) ([]byte, error) {
	token, err := localService()
	if err != nil {
		return nil, err
	}
	defer token.Close()
	c := exec.CommandContext(ctx, path)
	c.Dir, c.Env = filepath.Dir(path), []string{}
	c.SysProcAttr = &syscall.SysProcAttr{Token: syscall.Token(token), CreationFlags: windows.DETACHED_PROCESS}
	return netask.Run(c, question)
}
