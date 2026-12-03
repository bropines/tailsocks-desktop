package protocol

// MethodAdminServerKeys has the API keys of a Headscale itself. Each of them
// can do everything there. None is ever whole, except for a new one in the
// answer that made it, see AdminApplied.Secret.
const MethodAdminServerKeys = "admin.server_keys" // AdminListParams -> AdminServerKeys

// Their changes. They are never for the key that the profile uses.
const (
	AdminServerKeyCreate = "server_key.create" // no target, Days
	AdminServerKeyEnd    = "server_key.end"    // one target
)

// More of the codes in admin.go and adminpages.go, for these keys.
const (
	AdminSkipMaybeOwnKey = "maybe_own_key"    // nobody knows which key the profile uses
	AdminWarnServerKey   = "server_key_power" // it can do everything
	AdminWaitServerKey   = "server_key_expiry"
	AdminPartServerKeys  = "server_keys"
	AdminUnsureOwnKey    = "own_key" // nobody knows which key the profile uses
	AdminUnsureExpiry    = "expiry"  // the server does not say when it ends, or one of them
)

type AdminServerKeys struct {
	List AdminListed      `json:"list"`
	Keys []AdminServerKey `json:"keys"`
	// OwnKnown: exactly one of them is certainly the profile's. Otherwise none
	// can be ended.
	OwnKnown bool `json:"own_known,omitempty"`
}

// AdminServerKey: a time that is missing is not known.
type AdminServerKey struct {
	Prefix   string `json:"prefix"` // its ID, which is no secret
	Created  int64  `json:"created,omitempty"`
	Expires  int64  `json:"expires,omitempty"`
	LastSeen int64  `json:"last_seen,omitempty"`
	Own      bool   `json:"own,omitempty"` // the profile uses it
}

// Changes of a device that waits. They have no target: what they are for is in
// AdminChangeParams.Register.
const (
	AdminDeviceRegister = "device.register" // lets a waiting device in, for Register.User
	AdminDeviceRefuse   = "device.refuse"   // from 0.29 on
)

// AdminWarning.Code of these changes.
const (
	AdminWarnOtherServer = "register_other_server" // the link is for another address than the profile
	AdminWarnAnyServer   = "register_any_server"   // without a link, nobody knows whose key it is
	AdminWarnAnyDevice   = "register_any_device"   // the server says nothing about a waiting device
)

// AdminRegister is a device that waits. The link is only data: nobody opens
// it, and the layer reads only the key and the server in it. It is never in a
// file, a log or an answer.
type AdminRegister struct {
	// Link is what the device shows, the command of Headscale for it, or only
	// the key.
	Link string `json:"link"`
	User string `json:"user,omitempty"` // an ID, only for "device.register"
}

// AdminRegistering is what the question is about.
type AdminRegistering struct {
	Server string `json:"server"`         // of the profile
	Link   string `json:"link,omitempty"` // the server in the link, if there is a link
	Key    string `json:"key"`            // only its end
	User   string `json:"user,omitempty"` // the name
}
