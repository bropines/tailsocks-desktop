package protocol

// How the app learns about new versions of itself. The layer asks GitHub,
// only at api.github.com and only when a client calls MethodUpdateCheck. It
// downloads and installs nothing. GitHub then sees the address of this
// computer or of the proxy: the question never goes through an account's exit
// node, unless the proxy is the account's.
const (
	MethodUpdateProxy = "update.proxy" // UpdateProxyParams -> UpdateProxy, asks nobody
	MethodUpdateCheck = "update.check" // UpdateParams -> UpdateCheck
)

// UpdateRoute.Mode. Empty is UpdateRouteAuto. A client must not send others.
const (
	UpdateRouteAuto    = "auto"    // the layer's proxy variables, then the proxy of the system
	UpdateRouteSystem  = "system"  // the proxy of the system only
	UpdateRouteAccount = "account" // the HTTP proxy of the account Account
	UpdateRouteDirect  = "direct"  // no proxy
	UpdateRouteCustom  = "custom"  // Address: http, https, socks5 or socks5h
)

// UpdateProxy.Source and UpdateCheck.Source: where the way came from. A client
// must accept others.
const (
	UpdateSourceEnv     = "env"
	UpdateSourceSystem  = "system"
	UpdateSourceAccount = "account"
	UpdateSourceCustom  = "custom"
	UpdateSourceDirect  = "direct" // chosen, or nothing was found
)

// UpdateRoute is how the user wants the question to reach GitHub. A route
// that cannot be used is an error, never a direct question instead.
type UpdateRoute struct {
	Mode    string `json:"mode,omitempty"`
	Account string `json:"account,omitempty"` // the ID, with UpdateRouteAccount
	Address string `json:"address,omitempty"` // with UpdateRouteCustom
}

type UpdateProxyParams struct {
	Route *UpdateRoute `json:"route,omitempty"` // nil is automatic
}

// UpdateProxy is how the next check would reach GitHub with the route.
type UpdateProxy struct {
	Proxy  string `json:"proxy,omitempty"`  // without its name and password, empty for none
	Source string `json:"source,omitempty"` // where it came from
	Error  string `json:"error,omitempty"`  // then a check asks nobody
}

type UpdateParams struct {
	Version string       `json:"version"` // of the client
	Betas   bool         `json:"betas,omitempty"`
	Route   *UpdateRoute `json:"route,omitempty"` // nil is automatic
}

// UpdateCheck.Result. A client must accept others, and then shows Error.
const (
	UpdateAvailable = "available" // Release is newer than the client
	UpdateCurrent   = "current"   // there are releases, but none is newer
	UpdateNone      = "none"      // no release, or no repository yet
	UpdateLimited   = "limited"   // GitHub answers no more questions for now
	UpdateRefused   = "refused"   // Status is another answer than expected
	UpdateBroken    = "broken"    // the answer makes no sense
	UpdateFailed    = "failed"    // no answer
)

type UpdateCheck struct {
	Result  string   `json:"result"`
	Release *Release `json:"release,omitempty"`
	Status  int      `json:"status,omitempty"`   // of HTTP
	RetryAt int64    `json:"retry_at,omitempty"` // with UpdateLimited, if it is known; seconds since 1970
	Error   string   `json:"error,omitempty"`    // the reason in words
	Proxy   string   `json:"proxy,omitempty"`    // as in UpdateProxy, what was used
	Source  string   `json:"source,omitempty"`   // the same
}

// Release has texts from GitHub, which are not to be trusted. They have no
// control characters except the line breaks in Notes, and are not long.
type Release struct {
	Tag   string `json:"tag"` // such as v1.2.0 or v1.2.0-beta.1, nothing else
	Beta  bool   `json:"beta,omitempty"`
	Title string `json:"title,omitempty"`
	Notes string `json:"notes,omitempty"` // Markdown, to be shown as plain text
	Page  string `json:"page"`            // at https://github.com, made from Tag
}
