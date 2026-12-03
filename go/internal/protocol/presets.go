package protocol

// Presets are proxies for control servers that can be used for any account.
// No password is ever in these calls or answers: one comes in with
// MethodAccountControl, and the layer copies it. They are in no snapshot.
const (
	MethodProxyPresets      = "proxy_presets.list"       // {} -> ProxyPresets
	MethodProxyPresetSave   = "proxy_presets.save"       // ProxyPresetSaveParams -> ProxyPresets
	MethodProxyPresetRemove = "proxy_presets.remove"     // ProxyPresetParams -> ProxyPresets
	MethodProxyPresetUse    = "account.use_proxy_preset" // ProxyPresetUseParams -> {}; restarts a running tailscaled
)

// ProxyPresetSaveParams makes a preset of the proxy that an account has
// stored, with its password.
type ProxyPresetSaveParams struct {
	ID string `json:"id"`
	// Name is the proxy's host and port if it is empty.
	Name string `json:"name,omitempty"`
}

type ProxyPresetParams struct {
	Preset string `json:"preset"` // its ID
}

// ProxyPresetUseParams gives an account a copy. A later change or removal of
// the preset does not change the account.
type ProxyPresetUseParams struct {
	ID     string `json:"id"`
	Preset string `json:"preset"`
}

type ProxyPresets struct {
	Presets []ProxyPreset `json:"presets"`
	// Problem says why some could not be read. The others can be used.
	Problem string `json:"problem,omitempty"`
}

type ProxyPreset struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Proxy    string `json:"proxy"`              // an address without its password
	Password bool   `json:"password,omitempty"` // there is one
}
