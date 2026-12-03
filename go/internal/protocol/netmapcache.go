package protocol

// tailscaled can keep the last network map on the disk. After a start it then
// connects to the devices before the control server has answered. The server
// decides whether it may, and Options.NetmapCacheOff turns it off here.
// tailscaled does not say how large the saved map is.
const (
	MethodNetmapCache    = "account.netmap_cache"     // AccountParams -> NetmapCache; only looks
	MethodSetNetmapCache = "account.set_netmap_cache" // NetmapCacheParams -> {}; restarts a running tailscaled
	// MethodClearNetmapCache asks a running tailscaled to delete its saved
	// maps. It does not say whether that worked. Unless it is turned off, the
	// next map is saved again.
	MethodClearNetmapCache = "account.clear_netmap_cache" // AccountParams -> {}
)

type NetmapCache struct {
	// Known says that there is a network map. Only then the next two mean
	// something.
	Known          bool `json:"known"`
	Allowed        bool `json:"allowed,omitempty"`         // by the control server, for this device
	WithoutControl bool `json:"without_control,omitempty"` // the map is in use without its server
	// Problem says why tailscaled could not be asked to delete its saved maps,
	// although this is turned off, or is "".
	Problem string `json:"problem,omitempty"`
}

type NetmapCacheParams struct {
	ID  string `json:"id"`
	Off *bool  `json:"off"` // required
}
