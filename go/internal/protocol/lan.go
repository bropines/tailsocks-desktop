package protocol

// The proxies of an account can also be open to the local network, only with a
// password and only at addresses that the user chose. They always listen on
// 127.0.0.1. The ports are the same there. See patch 99d and
// supervisor/lan.go.
const (
	// MethodLANAddresses says which addresses could be opened now. Only those
	// that are certainly of a local network are there. It opens nothing, so
	// whether the ports are free is only found out by MethodAccountLAN.
	MethodLANAddresses = "account.lan_addresses" // AccountParams -> LANAddresses; only looks
	// MethodAccountLAN changes it, and restarts a running tailscaled.
	MethodAccountLAN = "account.lan" // LANParams -> {}
)

// LANAddress is an address, and the interface that it must be on.
type LANAddress struct {
	Interface string `json:"interface"`
	Address   string `json:"address"`
}

// Kinds of LANOffer.
const (
	LANPhysical = "physical" // Ethernet or Wi-Fi
	LANVirtual  = "virtual"  // a bridge, hotspot, or a network of virtual machines or containers
)

type LANOffer struct {
	LANAddress
	Kind string `json:"kind"`
}

type LANAddresses struct {
	Offers []LANOffer `json:"offers"`
}

// LANParams changes only the fields that are present.
type LANParams struct {
	ID string `json:"id"`
	// Addresses opens these and no others, also if they are the same as
	// before: then they are opened again. An empty list turns it off, and the
	// other fields with it. To open something, the account must run and have a
	// password. Each address must be one of MethodLANAddresses.
	Addresses *[]LANAddress `json:"addresses,omitempty"`
	// See LAN. They need Addresses, or addresses that are there already.
	Return       *bool `json:"return,omitempty"`
	ThisComputer *bool `json:"this_computer,omitempty"`
	// Close closes these, on any interface, and takes them off the list. With
	// the last one all is off. It opens none, whatever the list is by then,
	// and must be alone: Addresses would open all that it names. Without an
	// error they are closed, also if they were not there any more. A layer
	// that does not know this field answers with CodeBadRequest and changes
	// nothing.
	Close []string `json:"close,omitempty"`
}

// LAN is missing from an account that is certainly not open to the local
// network, see Account.LANKnown. While an old tailscaled may still run, the addresses are also those
// that it was told to open. There are none if that cannot be found out.
type LAN struct {
	Addresses []LANState `json:"addresses"`
	// Return opens an address again by itself when it is back on the same
	// interface, and keeps it open over sleep and a new start. Another network
	// can give this computer the same address.
	Return bool `json:"return,omitempty"`
	// ThisComputer lets devices of the network reach the programs of this
	// computer through the proxies. They never reach TailSocks's own ports.
	ThisComputer bool `json:"this_computer,omitempty"`
	// Problem says what else is wrong, or is "".
	Problem string `json:"problem,omitempty"`
}

// States of an address. Others are like LANUnknown.
const (
	LANOpen    = "open"
	LANClosed  = "closed" // see Why
	LANUnknown = "unknown"
)

// Why an address is closed. There can be others.
const (
	LANWhyStopped   = "stopped"   // the account does not run
	LANWhyRestarted = "restarted" // a new tailscaled: the user must open it again
	LANWhyPassword  = "password"  // there is no password
	// These come from tailscaled.
	LANWhyAddress   = "address"   // it is not there, or somewhere else
	LANWhyInterface = "interface" // it is not certain that this is a local network
	LANWhyNetwork   = "network"   // another address of the interface is gone
	LANWhySleep     = "sleep"
	LANWhyPolicy    = "policy" // what must stay closed to the tailnet is not known
	LANWhyPort      = "port"   // the port cannot be opened there
)

type LANState struct {
	LANAddress
	State  string `json:"state"`
	Why    string `json:"why,omitempty"`
	Reason string `json:"reason,omitempty"` // in words
}
