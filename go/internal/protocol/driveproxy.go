package protocol

// The WebDAV proxy with which other programs of this computer use the folders
// that other devices share (Taildrive).
const (
	// DriveProxyParams -> {}. Turning it on, letting it write, and each
	// "allow" with true need the user's agreement first.
	MethodDriveProxy = "account.drive_proxy"
	// AccountParams -> ProxyAuth, only when the user asks to see or copy it.
	MethodDriveProxyLogin = "account.drive_proxy_login"
)

// DriveProxyParams changes only the fields that are present.
type DriveProxyParams struct {
	ID string `json:"id"`
	// On with true also tries again to open one that has failed.
	On       *bool `json:"on,omitempty"`
	ReadOnly *bool `json:"read_only,omitempty"`
	// Each of these two turns a protection off.
	AllowRedirects *bool `json:"allow_redirects,omitempty"`
	AllowAnyPages  *bool `json:"allow_any_pages,omitempty"`
	// The port and the password are only replaced with these.
	NewPort     bool `json:"new_port,omitempty"`
	NewPassword bool `json:"new_password,omitempty"`
}

// States of the WebDAV proxy. Others may come.
const (
	DriveProxyOff      = "off"
	DriveProxyStarting = "starting" // it waits until no tailnet can reach its port
	DriveProxyOpen     = "open"     // what is asked only works while the account is connected
	DriveProxyFailed   = "failed"   // it is closed, see Problem
)

// DriveProxy is the state of the WebDAV proxy, without its password.
type DriveProxy struct {
	On       bool   `json:"on,omitempty"` // what the user wants
	ReadOnly bool   `json:"read_only,omitempty"`
	State    string `json:"state"`
	Addr     string `json:"addr,omitempty"` // once it has a port, also while it is off
	Problem  string `json:"problem,omitempty"`
	// A missing one is false, so its protection is on. With the first one a
	// device may send a program elsewhere. With the second one, pages from a
	// device get no policy for browsers from us.
	AllowRedirects bool `json:"allow_redirects,omitempty"`
	AllowAnyPages  bool `json:"allow_any_pages,omitempty"`
}
