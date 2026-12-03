package protocol

// MethodAccountLive says what an account does right now, next to what the user
// wants. It only looks, and takes at most some seconds. Ask for it only while
// somebody sees the answer.
const MethodAccountLive = "account.live" // AccountParams -> Live

type Live struct {
	At int64 `json:"at"` // Unix time
	// Wanted says that the user wants the account to run. A crash does not
	// change it.
	Wanted bool `json:"wanted"`
	// Process and State are as in Account.
	Process string `json:"process"`
	State   string `json:"state,omitempty"`
	// Started is when the process of tailscaled was started, as a Unix time.
	// 0 is not known, or there is none.
	Started int64 `json:"started,omitempty"`
	// Network is only there while the account is connected. Problem says why
	// it is missing then.
	Network *LiveNetwork `json:"network,omitempty"`
	Problem string       `json:"problem,omitempty"`
}

// LiveNetwork counts the devices that something was sent to lately, by the way
// to them, see DeviceTraffic.
type LiveNetwork struct {
	// Relay is the code of the relay through which other devices reach this
	// one, or "" if tailscaled has chosen none. It may still be without a
	// connection to it: then there is a warning in Account.Health.
	Relay     string `json:"relay,omitempty"`
	Direct    int    `json:"direct"`
	Relayed   int    `json:"relayed"`
	PeerRelay int    `json:"peer_relay"`
	Unknown   int    `json:"unknown"`
	// Rx and Tx are the bytes from and to all devices, as tailscaled counts
	// them. They can go back to zero, for example when a device is gone.
	Rx int64 `json:"rx"`
	Tx int64 `json:"tx"`

	RelayName string `json:"relay_name,omitempty"` // of Relay, see DeviceTraffic
}
