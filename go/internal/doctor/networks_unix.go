//go:build darwin || linux

package doctor

import (
	"runtime"

	"tailscale.com/net/routetable"
)

// osRoutes reads all of Linux's tables: NetBird and Tailscale have their own.
func osRoutes() (out []osRoute, err error) {
	const all = 100_000
	list, err := routetable.Get(all)
	if err != nil {
		return nil, err
	}
	for _, r := range list {
		p := r.Dst.Prefix
		if r.Interface == "" || !p.IsValid() {
			continue
		}
		// On macOS routetable gives an IPv6 route without a mask, for example
		// one to a single address, 32 bits: a huge network.
		if runtime.GOOS == "darwin" && p.Addr().Is6() && p.Bits() == 32 {
			continue
		}
		out = append(out, osRoute{r.Interface, p})
	}
	return out, nil
}
