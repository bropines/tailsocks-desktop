package supervisor

import (
	"context"
	"fmt"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg/nodecap"
)

// The state is read as in appctr/netmapcache.go of the Android app, commit
// c2224f4b.
//
// Unlike there, the old map is deleted here. With TS_USE_CACHED_NETMAP=false
// tailscaled says that it deletes the map once the next one comes
// (setNetMapLocked), but discardDiskCacheLocked only knows a cache that was
// used since the start, and then there is none.

const clearNetmapCache = "clear-netmap-cache" // a debug action of the LocalAPI

// NetmapCache only looks, and does not wait for other operations.
func (i *Instance) NetmapCache(ctx context.Context) (protocol.NetmapCache, error) {
	if err := i.needRunning(); err != nil {
		return protocol.NetmapCache{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	st, err := i.lc.StatusWithoutPeers(ctx)
	if err != nil {
		return protocol.NetmapCache{}, err
	}
	c := netmapCache(st)
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.acc.Options.NetmapCacheOff {
		c.Problem = i.cacheProblem
	}
	return c, nil
}

func netmapCache(st *ipnstate.Status) protocol.NetmapCache {
	if st.Self == nil || !st.Self.InNetworkMap {
		return protocol.NetmapCache{}
	}
	return protocol.NetmapCache{
		Known: true, Allowed: st.Self.HasCap(nodecap.CacheNetworkMaps), WithoutControl: !st.Self.Online,
	}
}

// SetNetmapCache restarts a running tailscaled.
func (i *Instance) SetNetmapCache(off bool, record func(account.Options) error) error {
	return i.SetOptions(func(o *account.Options) { o.NetmapCacheOff = off }, record)
}

// ClearNetmapCache asks tailscaled to delete its saved maps. Its answer does
// not say whether that worked.
func (i *Instance) ClearNetmapCache(ctx context.Context) error {
	i.op.Lock()
	defer i.op.Unlock()
	if err := i.needRunning(); err != nil {
		return err
	}
	return i.askToClear(ctx)
}

func (i *Instance) askToClear(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	if err := i.lc.DebugAction(ctx, clearNetmapCache); err != nil {
		return fmt.Errorf("tailscaled could not be asked to delete its saved network map: %w", err)
	}
	return nil
}

// dropNetmapCache is for each connection to a tailscaled. Without a saved map
// it changes nothing. It does not need op: stopping the account ends ctx.
func (i *Instance) dropNetmapCache(ctx context.Context, options account.Options) {
	if !options.NetmapCacheOff {
		return
	}
	problem := ""
	if err := i.askToClear(ctx); err != nil {
		if ctx.Err() != nil {
			return
		}
		i.logf("%v", err)
		problem = err.Error()
	}
	i.mu.Lock()
	i.cacheProblem = problem
	i.mu.Unlock()
}
