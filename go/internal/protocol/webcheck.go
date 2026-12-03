package protocol

// MethodAccountWebCheck opens http://DEVICE/ of another device through the
// account's own HTTP proxy, as a browser behind the proxy would. The client
// chooses only the device, never an address. No redirect is followed, and no
// page is read.
const MethodAccountWebCheck = "account.web_check" // DeviceParams -> WebCheck

// WebCheck.Result. A client must accept others, and then shows Error.
const (
	WebAnswered = "answered" // Status is the device's answer, whatever it says
	WebRefused  = "refused"  // the device was reached, but nothing listens there
	WebTimeout  = "timeout"  // no answer in time
	WebNotHTTP  = "not_http" // connected, but the answer is not HTTP
	WebFailed   = "failed"   // the proxy works, but could not connect to the device
	WebNoProxy  = "no_proxy" // the account's own proxy does not work
)

// WebCheck may have text from the device, which is not to be trusted. It has
// no control characters and is not long.
type WebCheck struct {
	URL      string `json:"url"` // what was opened
	Result   string `json:"result"`
	Status   int    `json:"status,omitempty"`   // of HTTP
	Redirect string `json:"redirect,omitempty"` // where the device wants to send us
	Error    string `json:"error,omitempty"`    // the reason in words
}
