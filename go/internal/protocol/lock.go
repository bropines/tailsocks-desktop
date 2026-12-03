package protocol

// Tailnet Lock: devices of the tailnet are only reachable if a device with a
// trusted key has signed their keys. The control server alone cannot add one.
// Turning it on or off and changing the trusted keys is not possible here, and
// no disablement secret is ever accepted, kept or sent.
const (
	MethodAccountLock = "account.lock" // AccountParams -> Lock; changes nothing

	// LockSignParams -> {}; signs the key of a device that waits for it. It
	// lets that device into the tailnet, so the user must be asked first.
	MethodAccountLockSign = "account.lock_sign"
)

// Lock.State. A client must accept others, and then nothing is known.
const (
	LockOn = "on"
	// LockOff only means that tailscaled checks no signatures. It says the same
	// if the tailnet has the lock, but tailscaled could not get its data.
	LockOff = "off"
	// LockUnavailable is like LockOff, but the control server also does not
	// offer the lock to this device. Headscale does not have it.
	LockUnavailable = "unavailable"
)

// Lock is what tailscaled says. Names in it are not to be trusted. All keys in
// it are public ones, as "tailscale lock" writes them.
type Lock struct {
	State string `json:"state"`
	// Key is this device's own key for signing ("tlpub:"), also without the
	// lock, and NodeKey the one that others sign ("nodekey:").
	Key     string `json:"key,omitempty"`
	NodeKey string `json:"node_key,omitempty"`

	// The rest is only there with LockOn.
	Signed  bool      `json:"signed,omitempty"`  // this device may connect to others
	Trusted bool      `json:"trusted,omitempty"` // Key is in Keys, so this device can sign
	Keys    []LockKey `json:"keys,omitempty"`
	// Waiting are devices without a signature, and Refused have one that
	// tailscaled does not accept. It drops both. Only Waiting can be signed.
	Waiting []LockDevice `json:"waiting,omitempty"`
	Refused []LockDevice `json:"refused,omitempty"`
	// More is how many of them are left out, because there are too many.
	More int `json:"more,omitempty"`
}

type LockKey struct {
	Key   string `json:"key"`
	Votes uint   `json:"votes"`
	Own   bool   `json:"own,omitempty"`      // of this device
	Auth  bool   `json:"auth_key,omitempty"` // it belongs to an auth key, not to a device
}

type LockDevice struct {
	ID   string   `json:"id"` // stable node ID
	Name string   `json:"name"`
	IPs  []string `json:"ips,omitempty"`
	Key  string   `json:"key"` // "nodekey:"
}

// LockSignParams has both the device and its key, as the user has seen them.
// Nothing is signed if tailscaled knows another key for the device now.
type LockSignParams struct {
	ID   string `json:"id"`   // of the account
	Node string `json:"node"` // LockDevice.ID
	Key  string `json:"key"`  // LockDevice.Key
}
