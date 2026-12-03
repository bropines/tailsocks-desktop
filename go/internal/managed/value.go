package managed

import "errors"

// KeyExitNode is the key of the exit node, as RemoteKeyExitNode in
// appctr/remote.go. The others are those of settings, see settings.go.
const (
	KeyExitNode   = "exit_node"
	KeyDNS        = "accept_dns"
	KeyRoutes     = "accept_routes"
	KeyLAN        = "exit_node_lan_access"
	KeyOfferExit  = "advertise_exit_node"
	KeyOfferNets  = "advertise_routes"
	keyFull       = "full_control" // is not in tailscaled
	keyClass      = "device_class"
	keyAppVersion = "app_version"
)

// Value is what a setting is. For the exit node it is everything that
// tailscaled keeps about the choice. Everything empty is none.
type Value struct {
	Node string `json:"node,omitempty"` // the ID, "auto:any" while an automatic choice has found none
	IP   string `json:"ip,omitempty"`   // of a device that tailscaled does not know yet
	Auto string `json:"auto,omitempty"` // the automatic choice, "any"
	Text string `json:"text,omitempty"` // of the other settings
}

// same says whether both are the same choice. What the automatic choice has
// found is not part of it: it changes by itself.
func same(a, b Value) bool {
	if a.Auto != "" && b.Auto != "" {
		return a.Auto == b.Auto
	}
	return a == b
}

// restored says whether got is what old was. Meanwhile tailscaled may have
// found the device that has the IP.
func restored(old, got Value) bool {
	return same(old, got) || old.IP != "" && got.Node != "" && got.IP == "" && got.Auto == ""
}

// shown is for people.
func (v Value) shown() string {
	switch {
	case v.Text != "":
		return v.Text
	case v.Auto != "":
		return "auto:" + v.Auto
	case v.IP != "":
		return v.IP
	}
	return v.Node
}

// Switch is whether the account's kill switch is on. A daemon keeps the one
// that it was started with. What is not known is not off.
type Switch int

const (
	SwitchUnknown Switch = iota
	SwitchOff
	SwitchOn
)

// weaker says whether a change could let traffic or names go around the exit
// node: without one, to the local network, to subnets behind other devices,
// or to other DNS servers. Which those are is not known, so with DNS it is
// any change.
func weaker(key string, from, to Value) bool {
	switch key {
	case KeyExitNode:
		return from != Value{} && to == Value{}
	case KeyLAN, KeyRoutes:
		return from != to && to.Text != "false"
	case KeyDNS:
		return from != to
	case KeyOfferExit, KeyOfferNets: // only for the traffic of other devices
		return false
	}
	return true
}

// ErrStopped is of a Host whose account does not run.
var ErrStopped = errors.New("the account does not run")
