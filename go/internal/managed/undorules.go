package managed

import (
	"errors"
	"slices"
	"strings"
)

// What an old value means can change after a device's change: an exit node
// that the user has chosen since then is not the one that the old value was
// chosen with. So a record has everything that says what its values mean, and
// these rules compare it with what tailscaled says. docs/REMOTE.md has them as
// a table. They hold before an undo is written, and once more for what
// tailscaled answers. With patch 99l tailscaled refuses a write if another
// client has changed something in between (Cond); an older one makes it, and
// then only that second check sees it.

// Around is what says what a value means. All of it is the user's, but for
// the one setting that the device has changed.
type Around struct {
	Exit    Value `json:"exit"`
	LAN     bool  `json:"lan"`
	Routes  bool  `json:"routes"`
	DNS     bool  `json:"dns"`
	Shields bool  `json:"shields"`
	// Connector is whether this computer is an app connector. The single
	// addresses that it offers are no setting then, so KeyOfferNets leaves
	// them out. Nets are all that it offers but the default routes.
	Connector bool   `json:"connector"`
	Nets      string `json:"nets"`
	// Protection is all that the kill switch allows. It is only compared.
	Protection string `json:"protection"`
}

// State is what tailscaled says at one moment.
type State struct {
	Value
	Around
	// Last is the exit node that ClearExitNode has turned off, as long as no
	// other change of the exit node came after it.
	Last Value
}

// with is what it would be with another value of the setting.
func (s State) with(key string, v Value) State {
	s.Value = v
	on := v.Text != "false"
	switch key {
	case KeyExitNode:
		s.Exit = v
	case KeyLAN:
		s.LAN = on
	case KeyRoutes:
		s.Routes = on
	case KeyDNS:
		s.DNS = on
	}
	return s
}

// sameSetting says whether nothing has changed. Values of the networks mean
// the same only with the same connector.
func sameSetting(key string, a, b State) bool {
	return same(a.Value, b.Value) && (key != KeyOfferNets || a.Connector == b.Connector)
}

var (
	errProtected = errors.New("the kill switch is on, or it is not known whether it is, so this would open a way around the exit node")

	errExitChanged = errors.New("the kill switch is on, and it is not certain that the exit node is the one from before the change, " +
		"so the old value could open a way around it. Keep the change, or change the setting yourself")
	errAroundChanged = errors.New("the kill switch is on or not known, and it is not certain that the local network, subnets and DNS " +
		"are still as they were with the old exit node. Keep the change, or choose the exit node yourself")
	errProtectionChanged = errors.New("it is not certain that the settings of the kill switch are the ones from before the change, " +
		"so the old value may be protected less. Keep the change, or change the setting yourself")
	errIncoming = errors.New("what was offered before was not reachable, because the account blocked incoming connections, or that is not known. " +
		"Now it would be. Keep the change, or choose yourself what this computer offers")
	errConnector = errors.New("it is not certain that this computer is an app connector exactly as before the change, so what it offers cannot be compared. " +
		"Addresses that the device has added may still be offered. Check them, then keep the change")
	errStillOffered = errors.New("what this computer offers was changed, but something that only the device has added is still offered. " +
		"Check it, then keep the change")
	errNotAsked = errors.New("the setting is neither the old value nor what the device asked for, and it is not known who has set it. " +
		"Check it, then keep the change")
	errInstead = errors.New("tailscaled has set another value instead")
	errTaken   = errors.New("this setting was changed meanwhile, so nothing was undone")
	errOtherID = errors.New("it is not certain that this computer is still signed in as the same device, so the old value is not used. " +
		"Keep the change, or change the setting yourself")
	errNotKnown = errors.New("it is not known yet which device this computer is, so the change is undone once the account is connected")

	errOtherProfile = errors.New("tailscaled uses another profile now. The change is undone when it uses the old one")
	errGone         = errors.New("the login of this change is gone, so there was nothing to undo")
	errUnchecked    = errors.New("an undo was just being written, and it cannot be checked what it has changed and for which login. Check the setting")
	errWhose        = errors.New("the old value is set, but it is not known whether by the undo or by somebody else, so nothing was changed")
	errWhoseIP      = errors.New("the exit node was chosen by its IP before. Now there is one with an ID, and it is not certain that it is the same. Check it")
)

// mayBecome says why an undo must not lead, or must not have led, from now to
// next.
func (r *record) mayBecome(now, next State, sw Switch) error {
	a, exit := r.Around, r.Key == KeyExitNode
	switch {
	case offersMore(r.Key, now.Value, next.Value) && !next.Shields && (a == nil || a.Shields):
		return errIncoming
	case sw == SwitchOff:
	case weaker(r.Key, now.Value, next.Value):
		switch {
		case sw != SwitchOn || r.Switch != SwitchOn: // it was not chosen with it
			return errProtected
		case exit && !same(r.Old, next.Value):
			return errProtected
		case !exit && (a == nil || !same(a.Exit, next.Exit)):
			return errExitChanged
		case a == nil || a.Protection != next.Protection:
			return errProtectionChanged
		}
	case exit && now.Value != (Value{}):
		switch {
		case a == nil || next.LAN && !a.LAN || next.Routes && !a.Routes || next.DNS != a.DNS:
			return errAroundChanged
		case a.Protection != next.Protection:
			return errProtectionChanged
		}
	}
	return nil
}

// opens says whether an undo opens something. Then the next layer must be
// certain to look at it again.
func opens(key string, from, to Value, sw Switch) bool {
	return offersMore(key, from, to) || sw != SwitchOff && weaker(key, from, to)
}

func nets(v Value) []string {
	if v.Text == "" {
		return nil
	}
	return strings.Split(v.Text, ",")
}

// offersMore is about what other devices can reach through this computer.
func offersMore(key string, from, to Value) bool {
	switch key {
	case KeyOfferExit:
		return from != to && to.Text != "false"
	case KeyOfferNets:
		had := nets(from)
		return slices.ContainsFunc(nets(to), func(n string) bool { return !slices.Contains(had, n) })
	}
	return false
}

type owner int

const (
	ofNobody owner = iota // it is not known, and the error says why
	ofBefore
	ofDevice
	ofUser
)

// proof is why an ID stands for an old value that was an IP.
type proof int

const (
	unproven proof = iota
	hasIP          // its node has the IP
	answered       // tailscaled has answered it when the IP was written
)

// from says whose value there is now.
func (r *record) from(now State, how proof) (owner, error) {
	if r.Key == KeyOfferNets && (r.Around == nil || r.Around.Connector != now.Connector) {
		if r.Around != nil && r.Around.Nets == now.Nets {
			return ofBefore, nil // nothing is left out of these
		}
		return ofNobody, errConnector
	}
	again := r.Undoing && restored(r.Old, now.Value)
	switch {
	case same(r.Old, now.Value) || again && how == answered:
		return ofBefore, nil
	case r.ours(now.Value):
		return ofDevice, nil
	case again && how == hasIP:
		return ofBefore, nil
	case again:
		return ofNobody, errWhoseIP
	case !r.Made:
		return ofNobody, errNotAsked
	case r.Key == KeyOfferNets && r.stillOffers(now.Value):
		return ofNobody, errStillOffered
	}
	return ofUser, nil
}

// stillOffers says whether there is a network that only the device has added.
func (r *record) stillOffers(now Value) bool {
	had, is := nets(r.Old), nets(now)
	for _, v := range []*Value{&r.New, r.Before, r.Instead} {
		if v == nil {
			continue
		}
		if slices.ContainsFunc(nets(*v), func(n string) bool { return !slices.Contains(had, n) && slices.Contains(is, n) }) {
			return true
		}
	}
	return false
}
